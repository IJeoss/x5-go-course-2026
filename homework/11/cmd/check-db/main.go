package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	dsn := envDSN()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatalf("open: %v", err)
	}
	defer db.Close()

	// Пул — это не одно соединение. Лимиты = «сколько ключей от стеллажей выдаём».
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// sql.Open ещё не коннектится — живая проверка здесь:
	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("ping: %v (из папки student выполните docker compose up -d --wait и проверьте DATABASE_URL)", err)
	}

	var now time.Time
	if err := db.QueryRowContext(ctx, `SELECT now()`).Scan(&now); err != nil {
		log.Fatalf("select now: %v", err)
	}

	stats := db.Stats()
	fmt.Printf("ok: postgres time=%s open=%d in_use=%d idle=%d\n",
		now.Format(time.RFC3339), stats.OpenConnections, stats.InUse, stats.Idle)
}

func envDSN() string {
	if v := os.Getenv("DATABASE_URL"); v != "" {
		return v
	}
	return "postgres://postgres:postgres@127.0.0.1:55414/lesson14?sslmode=disable"
}
