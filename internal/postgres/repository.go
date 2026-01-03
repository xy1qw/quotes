package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/xy1qw/quotes/internal/domain"
	"github.com/xy1qw/quotes/internal/postgres/sqlc"
)

var _ domain.QuoteRepository = (*Repository)(nil)
var _ domain.UpdateQueue = (*Repository)(nil)

type Repository struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{
		pool: pool,
		q:    sqlc.New(pool),
	}
}

func (r *Repository) CreateQuoteUpdate(ctx context.Context, base, quote string, idemKey *string) (uuid.UUID, error) {
	id := uuid.New()

	var idem pgtype.Text
	if idemKey != nil && *idemKey != "" {
		idem = pgtype.Text{String: *idemKey, Valid: true}
	}

	rowID, err := r.q.CreateQuoteUpdate(ctx, sqlc.CreateQuoteUpdateParams{
		ID:             uuidToPg(id),
		Base:           base,
		Quote:          quote,
		IdempotencyKey: idem,
	})
	if err != nil {
		return uuid.Nil, err
	}

	return pgToUUID(rowID), nil
}

func (r *Repository) ClaimPendingQuoteUpdatesBatch(ctx context.Context, limit int32) ([]domain.PendingJob, error) {
	if limit <= 0 {
		return nil, nil
	}

	rows, err := r.q.ClaimPendingQuoteUpdatesBatch(ctx, limit)
	if err != nil {
		return nil, err
	}

	out := make([]domain.PendingJob, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.PendingJob{
			ID:         pgToUUID(row.ID),
			Base:       row.Base,
			Quote:      row.Quote,
			RetryCount: row.RetryCount,
		})
	}

	return out, nil
}

func (r *Repository) MarkQuoteUpdateFailed(ctx context.Context, id uuid.UUID, msg string) error {
	return r.q.MarkQuoteUpdateFailed(ctx, sqlc.MarkQuoteUpdateFailedParams{
		ID:    uuidToPg(id),
		Error: pgtype.Text{String: msg, Valid: true},
	})
}

func (r *Repository) RequeueJob(ctx context.Context, id uuid.UUID) error {
	return r.q.RequeueJob(ctx, uuidToPg(id))
}

func (r *Repository) MarkDoneAndUpsertQuote(ctx context.Context, updateID uuid.UUID, price decimal.Decimal, fetchedAt time.Time) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := r.q.WithTx(tx)

	num := numericFromDecimal(price)

	if err := qtx.UpsertQuote(ctx, sqlc.UpsertQuoteParams{
		UpdateID:  uuidToPg(updateID),
		Price:     num,
		FetchedAt: timestamptz(fetchedAt),
	}); err != nil {
		return err
	}

	if err := qtx.MarkQuoteUpdateDone(ctx, uuidToPg(updateID)); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *Repository) GetQuoteUpdateWithResult(ctx context.Context, id uuid.UUID) (domain.QuoteUpdateWithResult, error) {
	row, err := r.q.GetQuoteUpdateWithResult(ctx, uuidToPg(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.QuoteUpdateWithResult{}, domain.ErrNotFound
		}
		return domain.QuoteUpdateWithResult{}, err
	}

	u := domain.QuoteUpdate{
		ID:        pgToUUID(row.ID),
		Base:      row.Base,
		Quote:     row.Quote,
		Status:    domain.QuoteUpdateStatus(row.Status),
		CreatedAt: row.CreatedAt.Time,
	}

	if row.StartedAt.Valid {
		t := row.StartedAt.Time
		u.StartedAt = &t
	}
	if row.FinishedAt.Valid {
		t := row.FinishedAt.Time
		u.FinishedAt = &t
	}
	if row.Error.Valid {
		s := row.Error.String
		u.Error = &s
	}

	var q *domain.Quote
	if row.Price.Valid && row.FetchedAt.Valid {
		p := numericToDecimal(row.Price)

		q = &domain.Quote{
			UpdateID:  u.ID,
			Price:     p,
			FetchedAt: row.FetchedAt.Time,
		}
	}

	return domain.QuoteUpdateWithResult{Update: u, Quote: q}, nil
}

func (r *Repository) GetLastQuoteByPair(ctx context.Context, base, quote string) (domain.LastQuote, error) {
	row, err := r.q.GetLastQuoteByPair(ctx, sqlc.GetLastQuoteByPairParams{
		Base:  base,
		Quote: quote,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.LastQuote{}, domain.ErrNotFound
		}
		return domain.LastQuote{}, err
	}

	price := numericToDecimal(row.Price)

	return domain.LastQuote{
		UpdateID:   pgToUUID(row.UpdateID),
		Price:      price,
		FetchedAt:  row.FetchedAt.Time,
		FinishedAt: row.FinishedAt.Time,
	}, nil
}

func uuidToPg(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func pgToUUID(id pgtype.UUID) uuid.UUID {
	if !id.Valid {
		return uuid.Nil
	}
	return uuid.UUID(id.Bytes)
}

func timestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

func numericFromDecimal(x decimal.Decimal) pgtype.Numeric {
	return pgtype.Numeric{
		Int:   x.Coefficient(),
		Exp:   x.Exponent(),
		Valid: true,
	}
}

func numericToDecimal(n pgtype.Numeric) decimal.Decimal {
	return decimal.NewFromBigInt(n.Int, n.Exp)
}
