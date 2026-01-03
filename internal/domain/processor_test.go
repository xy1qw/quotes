package domain

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type mockQueue struct {
	claimResult []PendingJob
	claimErr    error
	claimLimit  int32

	markDoneErr error
	markDoneID  uuid.UUID

	markFailedErr error
	markFailedID  uuid.UUID
	markFailedMsg string

	requeueErr error
	requeueID  uuid.UUID
}

func (m *mockQueue) ClaimPendingQuoteUpdatesBatch(ctx context.Context, limit int32) ([]PendingJob, error) {
	m.claimLimit = limit
	return m.claimResult, m.claimErr
}

func (m *mockQueue) MarkDoneAndUpsertQuote(ctx context.Context, updateID uuid.UUID, price decimal.Decimal, fetchedAt time.Time) error {
	m.markDoneID = updateID
	return m.markDoneErr
}

func (m *mockQueue) MarkQuoteUpdateFailed(ctx context.Context, updateID uuid.UUID, msg string) error {
	m.markFailedID = updateID
	m.markFailedMsg = msg
	return m.markFailedErr
}

func (m *mockQueue) RequeueJob(ctx context.Context, updateID uuid.UUID) error {
	m.requeueID = updateID
	return m.requeueErr
}

type mockExchange struct {
	rate decimal.Decimal
	err  error

	lastBase, lastQuote string
}

func (m *mockExchange) GetRate(ctx context.Context, base, quote string) (decimal.Decimal, error) {
	m.lastBase = base
	m.lastQuote = quote
	return m.rate, m.err
}

func TestNewProcessor(t *testing.T) {
	t.Run("default batch size", func(t *testing.T) {
		p := NewProcessor(&mockQueue{}, &mockExchange{}, 0, 3)
		if p.batchSize != 100 {
			t.Errorf("got batchSize %d, want 100", p.batchSize)
		}
	})

	t.Run("negative batch size", func(t *testing.T) {
		p := NewProcessor(&mockQueue{}, &mockExchange{}, -5, 3)
		if p.batchSize != 100 {
			t.Errorf("got batchSize %d, want 100", p.batchSize)
		}
	})

	t.Run("custom batch size", func(t *testing.T) {
		p := NewProcessor(&mockQueue{}, &mockExchange{}, 50, 3)
		if p.batchSize != 50 {
			t.Errorf("got batchSize %d, want 50", p.batchSize)
		}
	})

	t.Run("default max retries", func(t *testing.T) {
		p := NewProcessor(&mockQueue{}, &mockExchange{}, 10, 0)
		if p.maxRetries != 3 {
			t.Errorf("got maxRetries %d, want 3", p.maxRetries)
		}
	})

	t.Run("custom max retries", func(t *testing.T) {
		p := NewProcessor(&mockQueue{}, &mockExchange{}, 10, 5)
		if p.maxRetries != 5 {
			t.Errorf("got maxRetries %d, want 5", p.maxRetries)
		}
	})
}

func TestProcessor_Process(t *testing.T) {
	ctx := context.Background()
	jobID := uuid.New()
	job := PendingJob{ID: jobID, Base: "EUR", Quote: "USD"}

	t.Run("success", func(t *testing.T) {
		queue := &mockQueue{claimResult: []PendingJob{job}}
		exchange := &mockExchange{rate: decimal.NewFromFloat(1.05)}
		proc := NewProcessor(queue, exchange, 10, 3)

		result := proc.Process(ctx)

		if !result {
			t.Error("expected true, got false")
		}
		if queue.markDoneID != jobID {
			t.Errorf("expected markDone for %v, got %v", jobID, queue.markDoneID)
		}
		if exchange.lastBase != "EUR" || exchange.lastQuote != "USD" {
			t.Errorf("wrong exchange params: %s/%s", exchange.lastBase, exchange.lastQuote)
		}
	})

	t.Run("no jobs", func(t *testing.T) {
		queue := &mockQueue{claimResult: nil}
		exchange := &mockExchange{}
		proc := NewProcessor(queue, exchange, 10, 3)

		result := proc.Process(ctx)

		if result {
			t.Error("expected false when no jobs")
		}
	})

	t.Run("exchange error requeues job", func(t *testing.T) {
		queue := &mockQueue{claimResult: []PendingJob{job}}
		exchange := &mockExchange{err: errors.New("api error")}
		proc := NewProcessor(queue, exchange, 10, 3)

		result := proc.Process(ctx)

		if !result {
			t.Error("should return true even on error")
		}
		if queue.requeueID != jobID {
			t.Errorf("expected requeue for %v, got %v", jobID, queue.requeueID)
		}
	})

	t.Run("max retries marks failed", func(t *testing.T) {
		maxRetriesJob := PendingJob{ID: jobID, Base: "EUR", Quote: "USD", RetryCount: 3}
		queue := &mockQueue{claimResult: []PendingJob{maxRetriesJob}}
		exchange := &mockExchange{err: errors.New("api error")}
		proc := NewProcessor(queue, exchange, 10, 3)

		result := proc.Process(ctx)

		if !result {
			t.Error("should return true even on error")
		}
		if queue.markFailedID != jobID {
			t.Errorf("expected markFailed for %v, got %v", jobID, queue.markFailedID)
		}
		if queue.markFailedMsg != "max retries exceeded" {
			t.Errorf("wrong error message: %s", queue.markFailedMsg)
		}
	})

	t.Run("db error requeues job", func(t *testing.T) {
		queue := &mockQueue{
			claimResult: []PendingJob{job},
			markDoneErr: errors.New("db error"),
		}
		exchange := &mockExchange{rate: decimal.NewFromFloat(1.05)}
		proc := NewProcessor(queue, exchange, 10, 3)

		result := proc.Process(ctx)

		if !result {
			t.Error("should return true even on error")
		}
		if queue.requeueID != jobID {
			t.Errorf("expected requeue for %v, got %v", jobID, queue.requeueID)
		}
	})

	t.Run("processes buffered jobs", func(t *testing.T) {
		job1 := PendingJob{ID: uuid.New(), Base: "EUR", Quote: "USD"}
		job2 := PendingJob{ID: uuid.New(), Base: "GBP", Quote: "USD"}

		queue := &mockQueue{claimResult: []PendingJob{job1, job2}}
		exchange := &mockExchange{rate: decimal.NewFromFloat(1.0)}
		proc := NewProcessor(queue, exchange, 10, 3)

		proc.Process(ctx)
		firstDone := queue.markDoneID

		queue.claimResult = nil
		proc.Process(ctx)
		secondDone := queue.markDoneID

		if firstDone != job1.ID {
			t.Errorf("first job: got %v, want %v", firstDone, job1.ID)
		}
		if secondDone != job2.ID {
			t.Errorf("second job: got %v, want %v", secondDone, job2.ID)
		}
	})
}

func TestProcessor_ClaimError(t *testing.T) {
	ctx := context.Background()

	queue := &mockQueue{claimErr: errors.New("db connection error")}
	exchange := &mockExchange{}
	proc := NewProcessor(queue, exchange, 10, 3)

	result := proc.Process(ctx)

	if result {
		t.Error("expected false on claim error")
	}
}
