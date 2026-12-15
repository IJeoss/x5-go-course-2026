package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"usersdb"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	up := flag.Bool("up", false, "накатить миграции")
	down := flag.Bool("down", false, "откатить одну миграцию")
	status := flag.Bool("status", false, "статус")
	flag.Parse()

	modes := 0
	for _, enabled := range []bool{*up, *down, *status} {
		if enabled {
			modes++
		}
	}
	if modes != 1 {
		fmt.Println("usage: go run ./cmd/migrate -up | -down | -status")
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@127.0.0.1:55414/lesson14?sslmode=disable"
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	goose.SetBaseFS(usersdb.MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		log.Fatal(err)
	}

	const dir = "migrations"
	switch {
	case *up:
		if err := goose.UpContext(ctx, db, dir); err != nil {
			log.Fatal(err)
		}
		fmt.Println("up ok")
	case *down:
		if err := goose.DownContext(ctx, db, dir); err != nil {
			log.Fatal(err)
		}
		fmt.Println("down ok")
	case *status:
		if err := goose.StatusContext(ctx, db, dir); err != nil {
			log.Fatal(err)
		}
	}
}
