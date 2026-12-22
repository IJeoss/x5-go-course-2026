package workerpool

import (
	"context"
	"errors"
	"sync"
)

var ErrPoolClosed = errors.New("workerpool: pool closed")

// Pool выполняет задачи фиксированным числом воркеров.
// Создавайте пул через New; нулевое значение использовать не требуется.
type Pool struct {
	jobs    chan func()
	stop    chan struct{}
	done    chan struct{}
	once    sync.Once
	senders sync.RWMutex
	workers sync.WaitGroup
}

func New(workers, queue int) *Pool {
	workers = max(1, workers)

	p := &Pool{jobs: make(chan func(), max(0, queue)), stop: make(chan struct{}), done: make(chan struct{})}

	p.workers.Add(workers)

	for range workers {
		go func() {
			defer p.workers.Done()

			for task := range p.jobs {
				task()
			}
		}()
	}

	return p
}

func (p *Pool) Submit(task func()) error {
	p.senders.RLock()
	defer p.senders.RUnlock()

	//после остановки jobs, может быть закрыт
	select {
	case <-p.stop:
		return ErrPoolClosed
	default:
	}

	select {
	case <-p.stop:
		return ErrPoolClosed
	case p.jobs <- task:
		return nil
	}
}

func (p *Pool) Shutdown(ctx context.Context) error {
	p.once.Do(func() {
		close(p.stop)
		go p.drain()
	})

	select {
	case <-p.done:
		return nil
	case <-ctx.Done():
		//если пул уже завершился, остановка успешна уже
		select {
		case <-p.done:
			return nil
		default:
			return ctx.Err()
		}
	}
}

func (p *Pool) drain() {
	//ожидание выхода всех отправителей перед закрытием jobs
	p.senders.Lock()
	close(p.jobs)
	p.senders.Unlock()

	p.workers.Wait()
	close(p.done)
}
