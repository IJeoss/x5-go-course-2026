package main

import (
	"os"

	"example.com/x5-go-course-2026/03/internal/handler"
	"example.com/x5-go-course-2026/03/internal/repository"
	"example.com/x5-go-course-2026/03/internal/service"
)

func main() {
	repo := &repository.MemoryRepository{}
	svc := service.New(repo)

	handler.Run(
		svc,
		envOr("NOTIFY_EMAIL_ADDRESS", "student@mephi.ru"),
		envOr("NOTIFY_PUSH_DEVICE_ID", "test-device"),
	)
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
