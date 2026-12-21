// @title Orders API
// @version 1.0
// @description Сервис заказов с хранением
// @BasePath /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Введите Bearer и JWT через пробел
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/service"
	"example.com/order-service/internal/worker"
)

const receiptDelay = time.Second

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(logger); err != nil {
		logger.Error("application stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}

	logger.Info("application stopped")
}

func run(logger *slog.Logger) (runErr error) {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	tokens, err := auth.NewTokenManager(cfg.jwtSecret, cfg.jwtTTL)
	if err != nil {
		return err
	}

	authenticator, err := auth.NewAuthenticator(cfg.authLogin, cfg.authPasswordHash, tokens)
	if err != nil {
		return err
	}

	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	repository, err := postgres.Open(ctx, cfg.databaseURL)
	if err != nil {
		return fmt.Errorf("open order repository: %w", err)
	}

	defer func() {
		if err := repository.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("close database: %w", err))
		}
	}()

	//воркеры работают до завершения http-запросов
	workerCtx, stopWorkers := context.WithCancel(context.Background())
	defer stopWorkers()

	pool, err := worker.Start(workerCtx, cfg.workers, cfg.queueSize, processReceipt, logger)
	if err != nil {
		return err
	}

	orderService := service.NewOrderServiceWithReceipts(repository, pool)
	router := handler.NewRouter(orderService, logger, authenticator, tokens)

	server := &http.Server{Addr: cfg.address, Handler: router}

	shutdownDone := make(chan error, 1)

	go func() {
		<-ctx.Done()

		logger.Info("shutdown started")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.shutdownTimeout)
		defer cancel()

		shutdownDone <- shutdown(shutdownCtx, server, pool, stopWorkers)
	}()

	logger.Info("starting HTTP server",
		slog.String("address", cfg.address),
		slog.Int("workers", cfg.workers),
		slog.Int("queue_size", cfg.queueSize),
	)

	serveErr := server.ListenAndServe()
	stopSignals()

	shutdownErr := <-shutdownDone

	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return errors.Join(fmt.Errorf("serve HTTP: %w", serveErr), shutdownErr)
	}

	return shutdownErr
}

func shutdown(ctx context.Context, server *http.Server, pool *worker.Pool, stopWorkers context.CancelFunc) error {
	var result error

	if err := server.Shutdown(ctx); err != nil {
		result = fmt.Errorf("shutdown HTTP: %w", err)

		//закрываем соединения при истечении таймаута
		if err := server.Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("close HTTP: %w", err))
		}
	}

	stopWorkers()

	if err := pool.Wait(ctx); err != nil {
		result = errors.Join(result, fmt.Errorf("stop workers: %w", err))
	}

	return result
}

func processReceipt(ctx context.Context, _ int64) error {
	timer := time.NewTimer(receiptDelay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
