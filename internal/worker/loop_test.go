package worker

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type countingProcessor struct {
	count     atomic.Int32
	maxCalls  int32
	blockChan chan struct{}
}

func (p *countingProcessor) Process(ctx context.Context) bool {
	current := p.count.Add(1)
	if p.blockChan != nil {
		<-p.blockChan
	}
	return current < p.maxCalls
}

func TestNewLoop(t *testing.T) {
	t.Run("nil processor", func(t *testing.T) {
		_, err := NewLoop(5, time.Second, nil)

		if err != ErrNilProcessor {
			t.Errorf("expected ErrNilProcessor, got %v", err)
		}
	})

	t.Run("default maxWorkers", func(t *testing.T) {
		proc := &countingProcessor{}
		loop, err := NewLoop(0, time.Second, proc)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if loop.maxWorkers != 5 {
			t.Errorf("expected default maxWorkers=5, got %d", loop.maxWorkers)
		}
	})

	t.Run("negative maxWorkers", func(t *testing.T) {
		proc := &countingProcessor{}
		loop, err := NewLoop(-1, time.Second, proc)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if loop.maxWorkers != 5 {
			t.Errorf("expected default maxWorkers=5, got %d", loop.maxWorkers)
		}
	})

	t.Run("default interval", func(t *testing.T) {
		proc := &countingProcessor{}
		loop, err := NewLoop(5, 0, proc)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if loop.interval != 5*time.Second {
			t.Errorf("expected default interval=5s, got %v", loop.interval)
		}
	})

	t.Run("negative interval", func(t *testing.T) {
		proc := &countingProcessor{}
		loop, err := NewLoop(5, -time.Second, proc)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if loop.interval != 5*time.Second {
			t.Errorf("expected default interval=5s, got %v", loop.interval)
		}
	})

	t.Run("custom values", func(t *testing.T) {
		proc := &countingProcessor{}
		loop, err := NewLoop(10, 2*time.Second, proc)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if loop.maxWorkers != 10 {
			t.Errorf("expected maxWorkers=10, got %d", loop.maxWorkers)
		}
		if loop.interval != 2*time.Second {
			t.Errorf("expected interval=2s, got %v", loop.interval)
		}
	})
}

func TestLoop_InitAndClose(t *testing.T) {
	t.Run("init starts processing", func(t *testing.T) {
		proc := &countingProcessor{maxCalls: 5}
		loop, _ := NewLoop(2, time.Hour, proc)

		ctx := context.Background()
		loop.Init(ctx)

		// Wait for processing
		time.Sleep(50 * time.Millisecond)

		loop.Close()

		if proc.count.Load() == 0 {
			t.Error("expected processor to be called at least once")
		}
	})

	t.Run("double init is no-op", func(t *testing.T) {
		proc := &countingProcessor{maxCalls: 100}
		loop, _ := NewLoop(1, time.Hour, proc)

		ctx := context.Background()
		loop.Init(ctx)
		loop.Init(ctx)

		time.Sleep(50 * time.Millisecond)
		loop.Close()

		if proc.count.Load() == 0 {
			t.Error("processor should be called")
		}
	})

	t.Run("close without init", func(t *testing.T) {
		proc := &countingProcessor{}
		loop, _ := NewLoop(1, time.Second, proc)

		loop.Close()
	})

	t.Run("graceful shutdown", func(t *testing.T) {
		blockChan := make(chan struct{})
		proc := &countingProcessor{maxCalls: 100, blockChan: blockChan}
		loop, _ := NewLoop(2, time.Hour, proc)

		ctx := context.Background()
		loop.Init(ctx)

		time.Sleep(20 * time.Millisecond)

		done := make(chan struct{})
		go func() {
			loop.Close()
			close(done)
		}()

		close(blockChan)

		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("shutdown timed out")
		}
	})
}

func TestLoop_Wake(t *testing.T) {
	t.Run("wake triggers processing", func(t *testing.T) {
		proc := &countingProcessor{maxCalls: 3}
		loop, _ := NewLoop(1, time.Hour, proc) // long interval

		ctx := context.Background()
		loop.Init(ctx)

		time.Sleep(30 * time.Millisecond)
		countAfterInit := proc.count.Load()

		loop.Wake()
		time.Sleep(30 * time.Millisecond)

		loop.Close()

		countAfterWake := proc.count.Load()
		if countAfterWake <= countAfterInit {
			t.Errorf("Wake should trigger more processing: before=%d, after=%d",
				countAfterInit, countAfterWake)
		}
	})

	t.Run("wake is non-blocking", func(t *testing.T) {
		proc := &countingProcessor{maxCalls: 1}
		loop, _ := NewLoop(1, time.Hour, proc)

		done := make(chan struct{})
		go func() {
			for i := 0; i < 100; i++ {
				loop.Wake()
			}
			close(done)
		}()

		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("Wake should not block")
		}
	})
}

func TestLoop_WorkerCount(t *testing.T) {
	t.Run("runs correct number of workers", func(t *testing.T) {
		blockChan := make(chan struct{})
		proc := &countingProcessor{maxCalls: 100, blockChan: blockChan}
		loop, _ := NewLoop(3, time.Hour, proc)

		ctx := context.Background()
		loop.Init(ctx)

		time.Sleep(30 * time.Millisecond)

		count := proc.count.Load()
		if count != 3 {
			t.Errorf("expected 3 workers started, got %d", count)
		}

		close(blockChan)
		loop.Close()
	})
}

func TestLoop_ContextCancellation(t *testing.T) {
	t.Run("respects parent context", func(t *testing.T) {
		proc := &countingProcessor{maxCalls: 1000}
		loop, _ := NewLoop(2, 10*time.Millisecond, proc)

		ctx, cancel := context.WithCancel(context.Background())
		loop.Init(ctx)

		time.Sleep(30 * time.Millisecond)

		cancel()

		done := make(chan struct{})
		go func() {
			loop.Close()
			close(done)
		}()

		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("Close should complete after context cancellation")
		}
	})
}
