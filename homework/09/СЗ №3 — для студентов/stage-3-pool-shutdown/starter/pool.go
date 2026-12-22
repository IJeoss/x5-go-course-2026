package workerpool

import (
	"context"
	"errors"
)

var ErrPoolClosed = errors.New("workerpool: pool closed")

// Pool выполняет задачи фиксированным числом воркеров.
// Создавайте пул через New; нулевое значение использовать не требуется.
type Pool struct {
	// TODO: определите необходимое состояние пула.
}

func New(workers, queue int) *Pool {
	// TODO: создайте пул согласно контракту в README.
	panic("TODO")
}

func (p *Pool) Submit(task func()) error {
	// TODO: реализуйте приём задачи.
	panic("TODO")
}

func (p *Pool) Shutdown(ctx context.Context) error {
	// TODO: реализуйте остановку и ожидание завершения.
	panic("TODO")
}
