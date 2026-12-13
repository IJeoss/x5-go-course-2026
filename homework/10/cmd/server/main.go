package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"lesson13/server"
)

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	timeout := flag.Duration("shutdown-timeout", 5*time.Second, "time to finish active requests")
	flag.Parse()
	if *timeout <= 0 {
		return fmt.Errorf("shutdown-timeout must be positive")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("GET /orders/slow", limitConcurrent(3, slowOrder))
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	log.Printf("listening=%s pid=%d", listener.Addr(), os.Getpid())
	if err := server.Run(ctx, srv, listener, *timeout); err != nil {
		return err
	}
	log.Print("server stopped gracefully")
	return nil
}

func slowOrder(w http.ResponseWriter, r *http.Request) {
	delay := 3 * time.Second
	if value := r.URL.Query().Get("delay"); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed < 0 || parsed > 30*time.Second {
			http.Error(w, "delay must be between 0s and 30s", http.StatusBadRequest)
			return
		}
		delay = parsed
	}
	log.Print("order started")
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-r.Context().Done():
		log.Print("order canceled")
		return
	case <-timer.C:
		log.Print("order finished")
		fmt.Fprintln(w, "order ready")
	}
}

func limitConcurrent(limit int, next http.HandlerFunc) http.HandlerFunc {
	sema := make(chan struct{}, limit)

	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case sema <- struct{}{}:
			defer func() { <-sema }()
		default:
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}

		next(w, r)
	}
}
