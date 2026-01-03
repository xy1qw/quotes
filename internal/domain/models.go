package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type QuoteUpdateStatus string

const (
	StatusPending    QuoteUpdateStatus = "pending"
	StatusInProgress QuoteUpdateStatus = "in_progress"
	StatusDone       QuoteUpdateStatus = "done"
	StatusFailed     QuoteUpdateStatus = "failed"
)

type QuoteUpdate struct {
	ID             uuid.UUID
	Base           string
	Quote          string
	IdempotencyKey *string

	Status     QuoteUpdateStatus
	CreatedAt  time.Time
	StartedAt  *time.Time
	FinishedAt *time.Time
	Error      *string
}

type Quote struct {
	UpdateID  uuid.UUID
	Price     decimal.Decimal
	FetchedAt time.Time
}

type QuoteUpdateWithResult struct {
	Update QuoteUpdate
	Quote  *Quote
}

type PendingJob struct {
	ID         uuid.UUID
	Base       string
	Quote      string
	RetryCount int16
}

type LastQuote struct {
	UpdateID   uuid.UUID
	Price      decimal.Decimal
	FetchedAt  time.Time
	FinishedAt time.Time
}
