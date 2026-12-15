package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"
	"usersdb"
)

func run(id int64) error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@127.0.0.1:55414/lesson14?sslmode=disable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	store, err := usersdb.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer store.Close()
	if id < 0 {
		return fmt.Errorf("id must be positive")
	}
	if id > 0 {
		user, err := store.GetByID(ctx, id)
		if err != nil {
			return err
		}
		fmt.Printf("loaded: id=%d email=%s name=%s\n", user.ID, user.Email, user.Name)
		return nil
	}
	email := fmt.Sprintf("demo-%d@lesson.local", time.Now().UnixNano())
	user, err := store.Create(ctx, email, "Покупатель")
	if err != nil {
		return err
	}
	fmt.Printf("created: id=%d email=%s name=%s\n", user.ID, user.Email, user.Name)
	fmt.Printf("go run ./cmd/demo -id %d\n", user.ID)
	return nil
}

func main() {
	id := flag.Int64("id", 0, "read an existing user; omit to create a new user")
	flag.Parse()
	if err := run(*id); err != nil {
		log.Fatal(err)
	}
}
