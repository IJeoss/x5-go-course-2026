package usersdb

import (
	"context"
	"errors"
	"fmt"
	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("integration: set TEST_DATABASE_URL to a disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	admin, err := sqlx.ConnectContext(ctx, "pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	schema := fmt.Sprintf("lesson14_test_%d", time.Now().UnixNano())
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	s, err := Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	goose.SetBaseFS(MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, s.DB().DB, "migrations"); err != nil {
		t.Fatal(err)
	}
	return s
}
func TestStoreCreateGetList(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	empty, err := s.List(ctx, 10)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty: %#v %v", empty, err)
	}
	u, err := s.Create(ctx, "alice@lesson.local", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	if u.ID <= 0 || u.Email != "alice@lesson.local" || u.CreatedAt.IsZero() {
		t.Fatalf("user: %+v", u)
	}
	got, err := s.GetByID(ctx, u.ID)
	if err != nil || got.Name != "Alice" {
		t.Fatalf("get: %+v %v", got, err)
	}
	list, err := s.List(ctx, 10)
	if err != nil || len(list) != 1 || list[0].ID != u.ID {
		t.Fatalf("list: %+v %v", list, err)
	}
	_, err = s.GetByID(ctx, -1)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}
func TestStoreConcurrentDuplicate(t *testing.T) {
	s := openTestStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	const n = 8
	start := make(chan struct{})
	results := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); <-start; _, err := s.Create(ctx, "same@lesson.local", "Same"); results <- err }()
	}
	close(start)
	wg.Wait()
	close(results)
	ok, dups := 0, 0
	for err := range results {
		if err == nil {
			ok++
		} else if errors.Is(err, ErrEmailTaken) {
			dups++
		} else {
			t.Errorf("unexpected: %v", err)
		}
	}
	if ok != 1 || dups != n-1 {
		t.Fatalf("success=%d duplicate=%d", ok, dups)
	}
	var count int
	if err := s.DB().GetContext(ctx, &count, "SELECT count(*) FROM users"); err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
}
func TestStoreCancelled(t *testing.T) {
	s := openTestStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Create(ctx, "cancel@lesson.local", "Cancel"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	var n int
	if err := s.DB().Get(&n, "SELECT count(*) FROM users"); err != nil || n != 0 {
		t.Fatalf("rows=%d err=%v", n, err)
	}
}
func TestMigrationsDownUp(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	if err := goose.DownContext(ctx, s.DB().DB, "migrations"); err != nil {
		t.Fatal(err)
	}
	var absent bool
	if err := s.DB().Get(&absent, "SELECT to_regclass('users') IS NULL"); err != nil || !absent {
		t.Fatalf("down: %t %v", absent, err)
	}
	if err := goose.UpContext(ctx, s.DB().DB, "migrations"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, "after@lesson.local", "After"); err != nil {
		t.Fatal(err)
	}
}
