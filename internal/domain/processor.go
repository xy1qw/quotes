package domain

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/xy1qw/quotes/internal/worker"
)

var _ worker.Processor = (*Processor)(nil)

type Processor struct {
	batchSize  int32
	maxRetries int16
	q          UpdateQueue
	ex         ExchangeRates

	mu  sync.Mutex
	buf []PendingJob
}

func NewProcessor(q UpdateQueue, ex ExchangeRates, batchSize int32, maxRetries int16) *Processor {
	if batchSize <= 0 {
		batchSize = 100
	}
	if maxRetries <= 0 {
		maxRetries = 3
	}
	return &Processor{q: q, ex: ex, batchSize: batchSize, maxRetries: maxRetries}
}

func (p *Processor) Process(ctx context.Context) bool {
	job, ok := p.nextJob(ctx)
	if !ok {
		return false
	}

	start := time.Now()
	pair := job.Base + "/" + job.Quote
	logger := slog.With("job_id", job.ID, "pair", pair)

	rate, err := p.ex.GetRate(ctx, job.Base, job.Quote)
	now := time.Now().UTC()

	if err != nil {
		logger.Error("job failed", "error", err, "duration", time.Since(start))
		p.handleError(ctx, logger, job)
		return true
	}

	if err := p.q.MarkDoneAndUpsertQuote(ctx, job.ID, rate, now); err != nil {
		logger.Error("db error", "error", err, "duration", time.Since(start))
		p.handleError(ctx, logger, job)
		return true
	}

	logger.Info("job completed", "rate", rate.String(), "duration", time.Since(start))
	return true
}

func (p *Processor) handleError(ctx context.Context, logger *slog.Logger, job PendingJob) {
	if job.RetryCount < p.maxRetries {
		if err := p.q.RequeueJob(ctx, job.ID); err != nil {
			logger.Error("failed to requeue job", "error", err)
		} else {
			logger.Info("job requeued for retry", "retry", job.RetryCount+1, "max", p.maxRetries)
		}
		return
	}

	if err := p.q.MarkQuoteUpdateFailed(ctx, job.ID, "max retries exceeded"); err != nil {
		logger.Error("failed to mark update as failed", "error", err)
	}
}

func (p *Processor) nextJob(ctx context.Context) (PendingJob, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.buf) > 0 {
		job := p.buf[len(p.buf)-1]
		p.buf = p.buf[:len(p.buf)-1]
		return job, true
	}

	jobs, err := p.q.ClaimPendingQuoteUpdatesBatch(ctx, p.batchSize)
	if err != nil {
		slog.Error("failed to claim pending updates", "error", err)
		return PendingJob{}, false
	}
	if len(jobs) == 0 {
		return PendingJob{}, false
	}

	slog.Debug("claimed pending jobs", "count", len(jobs))
	p.buf = jobs[1:]
	return jobs[0], true
}
