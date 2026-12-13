package server

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGracefulFinishesActiveRequest(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	free := func() { once.Do(func() { close(release) }) }
	defer free()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		io.WriteString(w, "order ready")
	})}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, srv, listener, 2*time.Second) }()
	response := make(chan error, 1)
	client := &http.Client{Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	go func() {
		res, err := client.Get("http://" + listener.Addr().String())
		if err == nil {
			body, e := io.ReadAll(res.Body)
			res.Body.Close()
			err = e
			if err == nil && (res.StatusCode != 200 || strings.TrimSpace(string(body)) != "order ready") {
				err = errors.New("incomplete response")
			}
		}
		response <- err
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("handler not started")
	}
	cancel()
	// Ждём наблюдаемого закрытия listener, затем даём активному запросу закончить.
	deadline := time.Now().Add(time.Second)
	closed := false
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", listener.Addr().String(), 20*time.Millisecond)
		if err != nil {
			closed = true
			break
		}
		conn.Close()
		time.Sleep(time.Millisecond)
	}
	if !closed {
		t.Fatal("new connections are still accepted")
	}
	select {
	case err := <-done:
		t.Fatalf("returned before active request ended: %v", err)
	default:
	}
	free()
	select {
	case err := <-response:
		if err != nil {
			t.Fatalf("request interrupted: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("request stuck")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown stuck")
	}
}

func TestDeadlineClosesConnection(t *testing.T) {
	entered, exited := make(chan struct{}), make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
		close(exited)
	})}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, srv, listener, 30*time.Millisecond) }()
	response := make(chan error, 1)
	client := &http.Client{Timeout: time.Second}
	defer client.CloseIdleConnections()
	go func() {
		res, err := client.Get("http://" + listener.Addr().String())
		if res != nil {
			res.Body.Close()
		}
		response <- err
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("handler not started")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err=%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown stuck")
	}
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Fatal("connection was not closed")
	}
	select {
	case err := <-response:
		if err == nil {
			t.Fatal("expected interrupted request")
		}
	case <-time.After(time.Second):
		t.Fatal("client stuck")
	}
}
