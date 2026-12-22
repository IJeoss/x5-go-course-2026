package workerpool

import (
	"context"
	"net"
	"net/http"
	"time"
)

func NewMux(pool *Pool) *http.ServeMux {
	// TODO: реализуйте маршруты из README.
	panic("TODO")
}

func Run(ctx context.Context, srv *http.Server, ln net.Listener, drain time.Duration) error {
	// TODO: реализуйте запуск сервера и остановку по контексту.
	panic("TODO")
}
