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
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	ordersv1 "example.com/order-service/gen/orders/v1"
	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/grpcapi"
	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/service"
	"example.com/order-service/internal/worker"

	"google.golang.org/grpc"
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

	httpListener, err := net.Listen("tcp", cfg.address)
	if err != nil {
		return fmt.Errorf("listen HTTP: %w", err)
	}
	defer httpListener.Close()

	grpcListener, err := net.Listen("tcp", cfg.grpcAddress)
	if err != nil {
		return fmt.Errorf("listen gRPC: %w", err)
	}
	defer grpcListener.Close()

	//воркеры работают до завершения входящих запросов
	workerCtx, stopWorkers := context.WithCancel(context.Background())
	defer stopWorkers()

	pool, err := worker.Start(workerCtx, cfg.workers, cfg.queueSize, processReceipt, logger)
	if err != nil {
		return err
	}

	orderService := service.NewOrderServiceWithReceipts(repository, pool)
	router := handler.NewRouter(orderService, logger, authenticator, tokens)

	httpServer := &http.Server{Addr: cfg.address, Handler: router}
	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(grpcapi.UnaryAuth(tokens)))

	ordersv1.RegisterOrderServiceServer(grpcServer, grpcapi.NewServer(orderService, logger))

	serveDone := make(chan error, 2)

	go func() {
		logger.Info("starting HTTP server", slog.String("address", cfg.address))

		err := httpServer.Serve(httpListener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		if err != nil {
			err = fmt.Errorf("serve HTTP: %w", err)
		}

		serveDone <- err
	}()

	go func() {
		logger.Info("starting gRPC server", slog.String("address", cfg.grpcAddress))

		err := grpcServer.Serve(grpcListener)
		if errors.Is(err, grpc.ErrServerStopped) {
			err = nil
		}
		if err != nil {
			err = fmt.Errorf("serve gRPC: %w", err)
		}

		serveDone <- err
	}()

	remaining := 2
	var result error

	select {
	case <-ctx.Done():
	case result = <-serveDone:
		remaining--
	}

	stopSignals()
	logger.Info("shutdown started")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.shutdownTimeout)
	defer cancel()

	result = errors.Join(result, shutdown(shutdownCtx, httpServer, grpcServer, pool, stopWorkers))

	for range remaining {
		result = errors.Join(result, <-serveDone)
	}

	return result
}

func shutdown(ctx context.Context, httpServer *http.Server, grpcServer *grpc.Server, pool *worker.Pool, stopWorkers context.CancelFunc) error {
	var result error

	grpcDone := make(chan struct{})

	go func() {
		grpcServer.GracefulStop()
		close(grpcDone)
	}()

	if err := httpServer.Shutdown(ctx); err != nil {
		result = fmt.Errorf("shutdown HTTP: %w", err)

		//закрываем соединения при истечении таймаута
		if err := httpServer.Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("close HTTP: %w", err))
		}
	}

	select {
	case <-grpcDone:
	case <-ctx.Done():
		grpcServer.Stop()
		<-grpcDone
		result = errors.Join(result, fmt.Errorf("shutdown gRPC: %w", ctx.Err()))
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
