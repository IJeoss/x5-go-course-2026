package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

type config struct {
	databaseURL      string
	address          string
	workers          int
	queueSize        int
	shutdownTimeout  time.Duration
	jwtSecret        string
	jwtTTL           time.Duration
	authLogin        string
	authPasswordHash string
	grpcAddress      string
}

func loadConfig() (config, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return config{}, errors.New("DATABASE_URL is not set")
	}

	workers, err := positiveIntEnv("WORKER_COUNT", 4)
	if err != nil {
		return config{}, err
	}

	queueSize, err := positiveIntEnv("WORKER_QUEUE_SIZE", 32)
	if err != nil {
		return config{}, err
	}

	timeout, err := time.ParseDuration(envOrDefault("SHUTDOWN_TIMEOUT", "10s"))
	if err != nil || timeout <= 0 {
		return config{}, errors.New("SHUTDOWN_TIMEOUT must be a positive duration")
	}

	jwtTTL, err := time.ParseDuration(envOrDefault("JWT_TTL", "15m"))
	if err != nil || jwtTTL <= 0 {
		return config{}, errors.New("JWT_TTL must be a positive duration")
	}

	return config{
		databaseURL:      dsn,
		address:          envOrDefault("HTTP_ADDR", ":8080"),
		workers:          workers,
		queueSize:        queueSize,
		shutdownTimeout:  timeout,
		jwtSecret:        os.Getenv("JWT_SECRET"),
		jwtTTL:           jwtTTL,
		authLogin:        os.Getenv("AUTH_LOGIN"),
		authPasswordHash: os.Getenv("AUTH_PASSWORD_HASH"),
		grpcAddress:      envOrDefault("GRPC_ADDRESS", ":9090"),
	}, nil
}

func positiveIntEnv(key string, fallback int) (int, error) {
	value, err := strconv.Atoi(envOrDefault(key, strconv.Itoa(fallback)))
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return value, nil
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
