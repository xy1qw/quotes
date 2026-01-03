package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Notifier interface {
	Wake()
}

type QuoteRepository interface {
	CreateQuoteUpdate(ctx context.Context, base, quote string, idemKey *string) (uuid.UUID, error)
	GetQuoteUpdateWithResult(ctx context.Context, id uuid.UUID) (QuoteUpdateWithResult, error)
	GetLastQuoteByPair(ctx context.Context, base, quote string) (LastQuote, error)
}

type UpdateQueue interface {
	ClaimPendingQuoteUpdatesBatch(ctx context.Context, limit int32) ([]PendingJob, error)
	MarkDoneAndUpsertQuote(ctx context.Context, updateID uuid.UUID, price decimal.Decimal, fetchedAt time.Time) error
	MarkQuoteUpdateFailed(ctx context.Context, updateID uuid.UUID, msg string) error
	RequeueJob(ctx context.Context, updateID uuid.UUID) error
}

type ExchangeRates interface {
	GetRate(ctx context.Context, base, quote string) (decimal.Decimal, error)
}
