package pool

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrWorkers = errors.New("workers must be positive")
	ErrQueue   = errors.New("queue size must not be negative")
	ErrHandler = errors.New("handler must not be nil")
)

type Order struct{ ID int }
type Result struct {
	OrderID      int
	Confirmation string
	Err          error
}
type Handler func(context.Context, Order) (string, error)

// Run возвращает результаты в порядке завершения. Ошибка отдельного заказа
// остаётся в Result.Err; отмена всей обработки возвращается вторым значением.
// handle обязан сам реагировать на ctx: пул не может прервать чужую функцию.
func Run(ctx context.Context, workers, queueSize int, orders []Order, handle Handler) ([]Result, error) {
	if workers <= 0 {
		return nil, ErrWorkers
	}
	if queueSize < 0 {
		return nil, ErrQueue
	}
	if handle == nil {
		return nil, ErrHandler
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	jobs := make(chan Order, queueSize)
	results := make(chan Result)

	var wg sync.WaitGroup
	wg.Add(workers + 1)

	for i := 0; i < workers; i++ {
		go runWorker(ctx, jobs, results, handle, &wg)
	}

	go func() {
		defer wg.Done()
		defer close(jobs)

		for _, order := range orders {
			select {
			case <-ctx.Done():
				return
			case jobs <- order:
			}
		}
	}()

	joined := make(chan struct{})
	go func() {
		defer close(joined)
		wg.Wait()
		close(results)
	}()

	out := make([]Result, 0, len(orders))
	for result := range results {
		out = append(out, result)
	}
	<-joined

	return out, ctx.Err()
}

func runWorker(ctx context.Context, jobs <-chan Order, results chan<- Result, handle Handler, wg *sync.WaitGroup) {
	defer wg.Done()

	for {
		select {
		case <-ctx.Done():
			return
		case order, ok := <-jobs:
			if !ok || ctx.Err() != nil {
				return
			}

			confirmation, err := handle(ctx, order)
			result := Result{order.ID, confirmation, err}

			select {
			case <-ctx.Done():
				return
			case results <- result:
			}
		}
	}
}
