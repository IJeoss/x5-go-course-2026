package workerpool

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestMux(t *testing.T) {
	p := New(1, 1)
	mux := NewMux(p)

	started := make(chan struct{})
	release := make(chan struct{})
	releaseTasks := sync.OnceFunc(func() { close(release) })

	t.Cleanup(func() {
		releaseTasks()
		shutdown(t, p)
	})

	request := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}

	if w := request("/"); w.Code != http.StatusOK || w.Body.String() != "ok" {
		t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
	}

	if w := request("/missing"); w.Code != http.StatusNotFound {
		t.Fatalf("unexpected status: %d", w.Code)
	}

	submit(t, p, func() {
		close(started)
		<-release
	})
	waitSignal(t, started)

	//воркер занят, но https-респонс не должен ждать задачи
	response := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		response <- request("/enqueue")
	}()

	select {
	case w := <-response:
		if w.Code != http.StatusOK {
			t.Fatalf("unexpected status: %d", w.Code)
		}
	case <-time.After(testTimeout):
		t.Fatal("enqueue handler blocked")
	}

	releaseTasks()
	shutdown(t, p)

	if w := request("/enqueue"); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("unexpected status: %d", w.Code)
	}
}

func TestGracefulShutdown(t *testing.T) {
	t.Run("finish active request", func(t *testing.T) {
		checkDrain(t, testTimeout)
	})

	t.Run("shutdown timeout", func(t *testing.T) {
		checkDrain(t, 0)
	})
}

func checkDrain(t *testing.T, drain time.Duration) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()

	started := make(chan struct{})
	stopping := make(chan struct{})
	finished := make(chan struct{})
	release := make(chan struct{})
	releaseRequest := sync.OnceFunc(func() { close(release) })

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			defer close(finished)

			select {
			case <-release:
				_, _ = io.WriteString(w, "finished")
			case <-r.Context().Done():
			}
		}),
	}

	srv.RegisterOnShutdown(func() {
		close(stopping)
	})

	ctx, cancel := context.WithCancel(context.Background())

	t.Cleanup(func() {
		releaseRequest()
		cancel()
		_ = srv.Close()
		_ = ln.Close()
	})

	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, srv, ln, drain)
	}()

	type result struct {
		status int
		body   string
		err    error
	}

	response := make(chan result, 1)
	go func() {
		client := &http.Client{
			Timeout: 2 * testTimeout,
			Transport: &http.Transport{
				DisableKeepAlives: true,
			},
		}

		resp, err := client.Get("http://" + addr)
		if err != nil {
			response <- result{err: err}
			return
		}
		defer func() {
			_ = resp.Body.Close()
		}()

		body, err := io.ReadAll(resp.Body)
		response <- result{resp.StatusCode, string(body), err}
	}()

	//запрос выполняется
	waitSignal(t, started)

	cancel()
	waitSignal(t, stopping)

	//сервер больше не должен принимать новые соединения
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err == nil {
		_ = conn.Close()
		t.Fatal("listener still accepts connections")
	}

	if drain > 0 {
		select {
		case err := <-done:
			t.Fatalf("server stopped before request completed: %v", err)
		default:
		}

		releaseRequest()
	}

	select {
	case err := <-done:
		if drain == 0 {
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("expected deadline exceeded, got %v", err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
	case <-time.After(testTimeout):
		t.Fatal("server did not stop")
	}

	waitSignal(t, finished)

	select {
	case got := <-response:
		if drain > 0 {
			if got.err != nil || got.status != http.StatusOK || got.body != "finished" {
				t.Fatalf("unexpected response: %+v", got)
			}
		} else if got.err == nil {
			t.Fatal("expected interrupted connection")
		}
	case <-time.After(testTimeout):
		t.Fatal("client did not receive response")
	}
}

func TestServeError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}

	err = Run(context.Background(), &http.Server{}, ln, time.Second)

	if !errors.Is(err, net.ErrClosed) {
		t.Fatalf("expected closed listener error, got %v", err)
	}
}
