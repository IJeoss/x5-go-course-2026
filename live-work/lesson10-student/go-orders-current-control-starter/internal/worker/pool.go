package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
)

type Pool struct {
	jobs     chan int64
	stopping <-chan struct{}
	stopped  chan struct{}
	logger   *slog.Logger
}

func Start(ctx context.Context, workers, queueSize int, process func(context.Context, int64) error, logger *slog.Logger) (*Pool, error) {
	if workers <= 0 || queueSize <= 0 {
		return nil, errors.New("workers and queue size must be positive")
	}

	pool := &Pool{jobs: make(chan int64, queueSize), stopping: ctx.Done(), stopped: make(chan struct{}), logger: logger}

	var wg sync.WaitGroup
	wg.Add(workers)

	for id := 1; id <= workers; id++ {
		go func(id int) {
			defer wg.Done()
			pool.work(ctx, id, process)
		}(id)
	}

	//ожидая конца всех воркеров
	go func() {
		wg.Wait()
		close(pool.stopped)
	}()

	return pool, nil
}

func (p *Pool) TrySubmit(orderID int64) bool {
	select {
	case <-p.stopping:
		p.logger.Warn("receipt skipped: pool stopping", slog.Int64("order_id", orderID))
		return false
	default:
	}

	select {
	case p.jobs <- orderID:
		return true
	default:
		p.logger.Warn("receipt skipped: queue full", slog.Int64("order_id", orderID))
		return false
	}
}

func (p *Pool) Wait(ctx context.Context) error {
	select {
	case <-p.stopped:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Pool) work(ctx context.Context, workerID int, process func(context.Context, int64) error) {
	for {
		select {
		case <-ctx.Done():
			return
		case orderID := <-p.jobs:
			if ctx.Err() != nil {
				return
			}

			if err := process(ctx, orderID); err != nil {
				p.logger.Error("receipt processing failed", slog.Int("worker_id", workerID), slog.Int64("order_id", orderID), slog.String("error", err.Error()))
				continue
			}

			p.logger.Info("receipt processed", slog.Int("worker_id", workerID), slog.Int64("order_id", orderID))
		}
	}
}
