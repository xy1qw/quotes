package domain

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type mockRepo struct {
	createErr    error
	createResult uuid.UUID

	getUpdateErr    error
	getUpdateResult QuoteUpdateWithResult

	getLastErr    error
	getLastResult LastQuote

	lastBase, lastQuote string
	lastIdemKey         *string
}

func (m *mockRepo) CreateQuoteUpdate(ctx context.Context, base, quote string, idemKey *string) (uuid.UUID, error) {
	m.lastBase = base
	m.lastQuote = quote
	m.lastIdemKey = idemKey
	return m.createResult, m.createErr
}

func (m *mockRepo) GetQuoteUpdateWithResult(ctx context.Context, id uuid.UUID) (QuoteUpdateWithResult, error) {
	return m.getUpdateResult, m.getUpdateErr
}

func (m *mockRepo) GetLastQuoteByPair(ctx context.Context, base, quote string) (LastQuote, error) {
	m.lastBase = base
	m.lastQuote = quote
	return m.getLastResult, m.getLastErr
}

type mockNotifier struct {
	wakeCount int
}

func (m *mockNotifier) Wake() {
	m.wakeCount++
}

func TestQuotesService_CreateUpdate(t *testing.T) {
	ctx := context.Background()
	expectedID := uuid.New()

	t.Run("success", func(t *testing.T) {
		repo := &mockRepo{createResult: expectedID}
		notifier := &mockNotifier{}
		svc := NewQuotesService(repo, notifier)

		id, err := svc.CreateUpdate(ctx, "EUR", "USD", nil)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if id != expectedID {
			t.Errorf("got id %v, want %v", id, expectedID)
		}
		if notifier.wakeCount != 1 {
			t.Errorf("notifier.Wake called %d times, want 1", notifier.wakeCount)
		}
		if repo.lastBase != "EUR" || repo.lastQuote != "USD" {
			t.Errorf("got base=%q quote=%q, want EUR USD", repo.lastBase, repo.lastQuote)
		}
	})

	t.Run("trims idempotency key", func(t *testing.T) {
		repo := &mockRepo{createResult: expectedID}
		svc := NewQuotesService(repo, nil)

		key := "  my-key  "
		_, _ = svc.CreateUpdate(ctx, "EUR", "USD", &key)

		if repo.lastIdemKey == nil || *repo.lastIdemKey != "my-key" {
			t.Errorf("idemKey not trimmed: got %v", repo.lastIdemKey)
		}
	})

	t.Run("empty idempotency key becomes nil", func(t *testing.T) {
		repo := &mockRepo{createResult: expectedID}
		svc := NewQuotesService(repo, nil)

		key := "   "
		_, _ = svc.CreateUpdate(ctx, "EUR", "USD", &key)

		if repo.lastIdemKey != nil {
			t.Errorf("expected nil idemKey for whitespace, got %v", repo.lastIdemKey)
		}
	})

	t.Run("repo error", func(t *testing.T) {
		repo := &mockRepo{createErr: errors.New("db error")}
		notifier := &mockNotifier{}
		svc := NewQuotesService(repo, notifier)

		id, err := svc.CreateUpdate(ctx, "EUR", "USD", nil)

		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if id != uuid.Nil {
			t.Errorf("expected uuid.Nil, got %v", id)
		}
		if notifier.wakeCount != 0 {
			t.Errorf("notifier should not be called on error")
		}
	})

	t.Run("nil notifier", func(t *testing.T) {
		repo := &mockRepo{createResult: expectedID}
		svc := NewQuotesService(repo, nil)

		id, err := svc.CreateUpdate(ctx, "EUR", "USD", nil)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if id != expectedID {
			t.Errorf("got id %v, want %v", id, expectedID)
		}
	})
}

func TestQuotesService_GetQuoteUpdate(t *testing.T) {
	ctx := context.Background()
	updateID := uuid.New()

	t.Run("success", func(t *testing.T) {
		expected := QuoteUpdateWithResult{
			Update: QuoteUpdate{ID: updateID, Status: StatusDone},
		}
		repo := &mockRepo{getUpdateResult: expected}
		svc := NewQuotesService(repo, nil)

		result, err := svc.GetQuoteUpdate(ctx, updateID)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.Update.ID != updateID {
			t.Errorf("got ID %v, want %v", result.Update.ID, updateID)
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo := &mockRepo{getUpdateErr: ErrNotFound}
		svc := NewQuotesService(repo, nil)

		_, err := svc.GetQuoteUpdate(ctx, updateID)

		if !errors.Is(err, ErrNotFound) {
			t.Errorf("expected ErrNotFound, got %v", err)
		}
	})
}

func TestQuotesService_GetLastQuote(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		expected := LastQuote{UpdateID: uuid.New()}
		repo := &mockRepo{getLastResult: expected}
		svc := NewQuotesService(repo, nil)

		result, err := svc.GetLastQuote(ctx, "EUR", "USD")

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.UpdateID != expected.UpdateID {
			t.Errorf("got %v, want %v", result.UpdateID, expected.UpdateID)
		}
		if repo.lastBase != "EUR" || repo.lastQuote != "USD" {
			t.Errorf("wrong params: base=%q quote=%q", repo.lastBase, repo.lastQuote)
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo := &mockRepo{getLastErr: ErrNotFound}
		svc := NewQuotesService(repo, nil)

		_, err := svc.GetLastQuote(ctx, "EUR", "USD")

		if !errors.Is(err, ErrNotFound) {
			t.Errorf("expected ErrNotFound, got %v", err)
		}
	})
}
