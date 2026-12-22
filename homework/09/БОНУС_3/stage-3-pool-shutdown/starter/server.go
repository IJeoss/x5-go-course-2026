package workerpool

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"time"
)

func NewMux(pool *Pool) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})

	mux.HandleFunc("/enqueue", func(w http.ResponseWriter, r *http.Request) {
		err := pool.Submit(func() {
			time.Sleep(50 * time.Millisecond)
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusOK)
	})

	return mux
}

func Run(
	ctx context.Context,
	srv *http.Server,
	ln net.Listener,
	drain time.Duration,
) error {
	served := make(chan error, 1)

	go func() {
		err := srv.Serve(ln)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		served <- err
	}()

	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}

	//отдельный контекст для ожидания остановки
	shutdownCtx, cancel := context.WithTimeout(context.Background(), drain)
	defer cancel()

	err := srv.Shutdown(shutdownCtx)
	if err != nil {
		err = errors.Join(err, srv.Close())
	}

	return errors.Join(err, <-served)
}
