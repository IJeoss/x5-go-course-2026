package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLimitConcurrentReleasesSlotOnCancel(t *testing.T) {
	entered, finished := make(chan struct{}), make(chan struct{})
	limited := limitConcurrent(1, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hold" {
			close(entered)
			<-r.Context().Done()
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hold" {
			defer close(finished)
		}
		limited(w, r)
	}))
	defer srv.Close()
	client := srv.Client()
	client.Timeout = 3 * time.Second

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/hold", nil)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		resp, err := client.Do(req)
		if resp != nil {
			resp.Body.Close()
		}
		done <- err
	}()

	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("handler not started")
	}

	checkStatus := func(want int) {
		t.Helper()
		resp, err := client.Get(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("status=%d, want %d", resp.StatusCode, want)
		}
	}

	checkStatus(http.StatusServiceUnavailable)
	cancel()

	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("handler not finished after cancel")
	}

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err=%v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("client stuck")
	}

	checkStatus(http.StatusOK)
}
