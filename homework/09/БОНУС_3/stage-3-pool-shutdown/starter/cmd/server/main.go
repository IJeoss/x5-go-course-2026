package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"workerpool"
)

const shutdownTimeout = 10 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)

	code := run(ctx, os.Args[1:], os.Stderr)

	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("server", flag.ContinueOnError)
	flags.SetOutput(stderr)

	addr := flags.String("addr", ":8080", "адрес сервера")
	workers := flags.Int("workers", 4, "число воркеров")
	queue := flags.Int("queue", 64, "емкость очереди")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	logger := log.New(stderr, "", log.LstdFlags)

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		logger.Println("ошибка запуска HTTP:", err)
		return 1
	}

	pool := workerpool.New(*workers, *queue)

	srv := &http.Server{
		Handler:           workerpool.NewMux(pool),
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Println("HTTP слушает", ln.Addr())

	httpErr := workerpool.Run(ctx, srv, ln, shutdownTimeout)
	if httpErr != nil {
		logger.Println("ошибка HTTP:", httpErr)
	} else {
		logger.Println("HTTP остановлен")
	}

	//после остановки http завершаем принятые пулом задачи
	shutdownCtx, cancel := context.WithTimeout(
		context.Background(), shutdownTimeout,
	)
	defer cancel()

	poolErr := pool.Shutdown(shutdownCtx)
	if poolErr != nil {
		logger.Println("ошибка остановки пула:", poolErr)
	} else {
		logger.Println("пул остановлен")
	}

	if httpErr != nil || poolErr != nil {
		return 1
	}
	return 0
}
