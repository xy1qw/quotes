package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/xy1qw/quotes/internal/domain"
)

type mockService struct {
	createResult uuid.UUID
	createErr    error

	getUpdateResult domain.QuoteUpdateWithResult
	getUpdateErr    error

	getLastResult domain.LastQuote
	getLastErr    error

	lastBase, lastQuote string
	lastIdemKey         *string
}

func (m *mockService) CreateUpdate(ctx context.Context, base, quote string, idemKey *string) (uuid.UUID, error) {
	m.lastBase = base
	m.lastQuote = quote
	m.lastIdemKey = idemKey
	return m.createResult, m.createErr
}

func (m *mockService) GetQuoteUpdate(ctx context.Context, updateID uuid.UUID) (domain.QuoteUpdateWithResult, error) {
	return m.getUpdateResult, m.getUpdateErr
}

func (m *mockService) GetLastQuote(ctx context.Context, base, quote string) (domain.LastQuote, error) {
	m.lastBase = base
	m.lastQuote = quote
	return m.getLastResult, m.getLastErr
}

func TestHealthz(t *testing.T) {
	h := NewQuotesHandler(&mockService{})

	resp, err := h.Healthz(context.Background(), HealthzRequestObject{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, ok := resp.(Healthz200TextResponse); !ok {
		t.Errorf("expected Healthz200TextResponse, got %T", resp)
	}
}

func TestCreateQuoteUpdate(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		id := uuid.New()
		svc := &mockService{createResult: id}
		h := NewQuotesHandler(svc)

		req := CreateQuoteUpdateRequestObject{
			Body: &CreateQuoteUpdateRequest{Base: "EUR", Quote: "USD"},
		}

		resp, err := h.CreateQuoteUpdate(ctx, req)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		r, ok := resp.(CreateQuoteUpdate202JSONResponse)
		if !ok {
			t.Fatalf("expected 202, got %T", resp)
		}
		if uuid.UUID(r.UpdateId) != id {
			t.Errorf("got ID %v, want %v", r.UpdateId, id)
		}
		if r.Status != Pending {
			t.Errorf("got status %v, want pending", r.Status)
		}
		if r.Pair != "EUR/USD" {
			t.Errorf("got pair %s, want EUR/USD", r.Pair)
		}
	})

	t.Run("nil body", func(t *testing.T) {
		h := NewQuotesHandler(&mockService{})

		req := CreateQuoteUpdateRequestObject{Body: nil}

		resp, err := h.CreateQuoteUpdate(ctx, req)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if _, ok := resp.(CreateQuoteUpdate400JSONResponse); !ok {
			t.Errorf("expected 400, got %T", resp)
		}
	})

	t.Run("service error", func(t *testing.T) {
		svc := &mockService{createErr: errors.New("db error")}
		h := NewQuotesHandler(svc)

		req := CreateQuoteUpdateRequestObject{
			Body: &CreateQuoteUpdateRequest{Base: "EUR", Quote: "USD"},
		}

		resp, err := h.CreateQuoteUpdate(ctx, req)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if _, ok := resp.(CreateQuoteUpdate500JSONResponse); !ok {
			t.Errorf("expected 500, got %T", resp)
		}
	})

	t.Run("idempotency key passed", func(t *testing.T) {
		svc := &mockService{createResult: uuid.New()}
		h := NewQuotesHandler(svc)

		key := "my-key"
		req := CreateQuoteUpdateRequestObject{
			Params: CreateQuoteUpdateParams{IdempotencyKey: &key},
			Body:   &CreateQuoteUpdateRequest{Base: "EUR", Quote: "USD"},
		}

		_, _ = h.CreateQuoteUpdate(ctx, req)

		if svc.lastIdemKey == nil || *svc.lastIdemKey != "my-key" {
			t.Errorf("idemKey not passed correctly: %v", svc.lastIdemKey)
		}
	})
}

func TestGetQuoteUpdate(t *testing.T) {
	ctx := context.Background()
	updateID := uuid.New()

	t.Run("done status returns 200", func(t *testing.T) {
		price := decimal.NewFromFloat(1.05)
		now := time.Now()
		svc := &mockService{
			getUpdateResult: domain.QuoteUpdateWithResult{
				Update: domain.QuoteUpdate{
					ID:     updateID,
					Base:   "EUR",
					Quote:  "USD",
					Status: domain.StatusDone,
				},
				Quote: &domain.Quote{
					Price:     price,
					FetchedAt: now,
				},
			},
		}
		h := NewQuotesHandler(svc)

		req := GetQuoteUpdateRequestObject{UpdateId: updateID}

		resp, err := h.GetQuoteUpdate(ctx, req)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		r, ok := resp.(GetQuoteUpdate200JSONResponse)
		if !ok {
			t.Fatalf("expected 200, got %T", resp)
		}
		if r.Status != Done {
			t.Errorf("got status %v, want done", r.Status)
		}
		if r.Price == nil || *r.Price != "1.05" {
			t.Errorf("got price %v, want 1.05", r.Price)
		}
	})

	t.Run("pending status returns 202", func(t *testing.T) {
		svc := &mockService{
			getUpdateResult: domain.QuoteUpdateWithResult{
				Update: domain.QuoteUpdate{
					ID:     updateID,
					Base:   "EUR",
					Quote:  "USD",
					Status: domain.StatusPending,
				},
			},
		}
		h := NewQuotesHandler(svc)

		req := GetQuoteUpdateRequestObject{UpdateId: updateID}

		resp, _ := h.GetQuoteUpdate(ctx, req)

		if _, ok := resp.(GetQuoteUpdate202JSONResponse); !ok {
			t.Errorf("expected 202, got %T", resp)
		}
	})

	t.Run("not found", func(t *testing.T) {
		svc := &mockService{getUpdateErr: domain.ErrNotFound}
		h := NewQuotesHandler(svc)

		req := GetQuoteUpdateRequestObject{UpdateId: updateID}

		resp, _ := h.GetQuoteUpdate(ctx, req)

		if _, ok := resp.(GetQuoteUpdate404JSONResponse); !ok {
			t.Errorf("expected 404, got %T", resp)
		}
	})

	t.Run("internal error", func(t *testing.T) {
		svc := &mockService{getUpdateErr: errors.New("db error")}
		h := NewQuotesHandler(svc)

		req := GetQuoteUpdateRequestObject{UpdateId: updateID}

		resp, _ := h.GetQuoteUpdate(ctx, req)

		if _, ok := resp.(GetQuoteUpdate500JSONResponse); !ok {
			t.Errorf("expected 500, got %T", resp)
		}
	})
}

func TestGetLastQuote(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		now := time.Now()
		svc := &mockService{
			getLastResult: domain.LastQuote{
				UpdateID:  uuid.New(),
				Price:     decimal.NewFromFloat(1.12345),
				FetchedAt: now,
			},
		}
		h := NewQuotesHandler(svc)

		req := GetLastQuoteRequestObject{Base: "eur", Quote: "usd"}

		resp, err := h.GetLastQuote(ctx, req)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		r, ok := resp.(GetLastQuote200JSONResponse)
		if !ok {
			t.Fatalf("expected 200, got %T", resp)
		}
		if r.Pair != "EUR/USD" {
			t.Errorf("got pair %s, want EUR/USD", r.Pair)
		}
		if r.Price != "1.12345" {
			t.Errorf("got price %s, want 1.12345", r.Price)
		}
	})

	t.Run("not found", func(t *testing.T) {
		svc := &mockService{getLastErr: domain.ErrNotFound}
		h := NewQuotesHandler(svc)

		req := GetLastQuoteRequestObject{Base: "EUR", Quote: "USD"}

		resp, _ := h.GetLastQuote(ctx, req)

		if _, ok := resp.(GetLastQuote404JSONResponse); !ok {
			t.Errorf("expected 404, got %T", resp)
		}
	})

	t.Run("internal error", func(t *testing.T) {
		svc := &mockService{getLastErr: errors.New("db error")}
		h := NewQuotesHandler(svc)

		req := GetLastQuoteRequestObject{Base: "EUR", Quote: "USD"}

		resp, _ := h.GetLastQuote(ctx, req)

		if _, ok := resp.(GetLastQuote500JSONResponse); !ok {
			t.Errorf("expected 500, got %T", resp)
		}
	})
}

func TestToAPIQuoteUpdate(t *testing.T) {
	id := uuid.New()
	now := time.Now()

	t.Run("with quote", func(t *testing.T) {
		errMsg := "some error"
		in := domain.QuoteUpdateWithResult{
			Update: domain.QuoteUpdate{
				ID:     id,
				Base:   "eur",
				Quote:  "usd",
				Status: domain.StatusFailed,
				Error:  &errMsg,
			},
			Quote: &domain.Quote{
				Price:     decimal.NewFromFloat(1.05),
				FetchedAt: now,
			},
		}

		result := toAPIQuoteUpdate(in)

		if result.Pair != "EUR/USD" {
			t.Errorf("pair should be uppercased: %s", result.Pair)
		}
		if result.Price == nil || *result.Price != "1.05" {
			t.Errorf("price should be 1.05: %v", result.Price)
		}
		if result.Error == nil || *result.Error != "some error" {
			t.Errorf("error should be set: %v", result.Error)
		}
	})

	t.Run("without quote", func(t *testing.T) {
		in := domain.QuoteUpdateWithResult{
			Update: domain.QuoteUpdate{
				ID:     id,
				Base:   "EUR",
				Quote:  "USD",
				Status: domain.StatusPending,
			},
		}

		result := toAPIQuoteUpdate(in)

		if result.Price != nil {
			t.Errorf("price should be nil: %v", result.Price)
		}
		if result.UpdatedAt != nil {
			t.Errorf("updatedAt should be nil: %v", result.UpdatedAt)
		}
	})

	t.Run("empty error ignored", func(t *testing.T) {
		empty := ""
		in := domain.QuoteUpdateWithResult{
			Update: domain.QuoteUpdate{
				ID:     id,
				Status: domain.StatusDone,
				Error:  &empty,
			},
		}

		result := toAPIQuoteUpdate(in)

		if result.Error != nil {
			t.Errorf("empty error should become nil: %v", result.Error)
		}
	})
}
