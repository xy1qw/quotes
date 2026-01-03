package worker

import (
	"context"
	"errors"
	"sync"
	"time"
)

var ErrNilProcessor = errors.New("WorkerLoop: processor is nil")

type Processor interface {
	Process(ctx context.Context) bool
}

type Loop struct {
	maxWorkers int
	processor  Processor
	interval   time.Duration

	cancel context.CancelFunc
	signal chan struct{}
	wg     sync.WaitGroup
}

func NewLoop(maxWorkers int, interval time.Duration, processor Processor) (*Loop, error) {
	if processor == nil {
		return nil, ErrNilProcessor
	}

	if maxWorkers <= 0 {
		maxWorkers = 5
	}

	if interval <= 0 {
		interval = 5 * time.Second
	}

	return &Loop{
		maxWorkers: maxWorkers,
		signal:     make(chan struct{}, 1),
		processor:  processor,
		interval:   interval,
	}, nil
}

func (l *Loop) Init(parentCtx context.Context) {
	if l.cancel != nil {
		return
	}

	ctx, cancel := context.WithCancel(parentCtx)
	l.cancel = cancel

	l.wg.Go(func() {
		l.supervisor(ctx)
	})

	l.Wake()
}

func (l *Loop) Close() {
	if l.cancel != nil {
		l.cancel()
	}

	l.wg.Wait()
}

func (l *Loop) Wake() {
	select {
	case l.signal <- struct{}{}:
	default:
	}
}

func (l *Loop) supervisor(ctx context.Context) {
	timer := time.NewTimer(l.interval)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			l.Wake()
		case <-l.signal:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}

			l.runWorkers(ctx)

			timer.Reset(l.interval)
		}
	}
}

func (l *Loop) runWorkers(ctx context.Context) {
	var wg sync.WaitGroup

	for i := 0; i < l.maxWorkers; i++ {
		wg.Go(func() { l.worker(ctx) })
	}

	wg.Wait()
}

func (l *Loop) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			if !l.processor.Process(ctx) {
				return
			}
		}
	}
}

