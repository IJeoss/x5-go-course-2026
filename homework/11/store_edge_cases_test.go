package usersdb

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestStoreListLimits(t *testing.T) {
	s := openTestStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for i := range 101 {
		email := fmt.Sprintf("user%d@lesson.local", i)
		if _, err := s.Create(ctx, email, "User"); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		limit int
		want  int
	}{
		{-1, 50},
		{0, 50},
		{1, 1},
		{50, 50},
		{100, 100},
		{101, 50},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("limit=%d", tt.limit), func(t *testing.T) {
			users, err := s.List(ctx, tt.limit)
			if err != nil {
				t.Fatal(err)
			}
			if len(users) != tt.want {
				t.Fatalf("got %d users, want %d", len(users), tt.want)
			}

			for i := 1; i < len(users); i++ {
				if users[i-1].ID >= users[i].ID {
					t.Fatalf("unexpected id order: %d, %d",
						users[i-1].ID, users[i].ID)
				}
			}
		})
	}
}

func TestStoreCreateAfterDuplicate(t *testing.T) {
	s := openTestStore(t)

	//с одним соединением незакрытая транзакция заблокирует следующий запрос
	s.DB().SetMaxOpenConns(1)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	email := "alice@lesson.local"
	if _, err := s.Create(ctx, email, "Alice"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Create(ctx, email, "Duplicate"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("got %v, want ErrEmailTaken", err)
	}

	if _, err := s.Create(ctx, "bob@lesson.local", "Bob"); err != nil {
		t.Fatalf("create after rollback: %v", err)
	}

	users, err := s.List(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 {
		t.Fatalf("got %d users, want 2", len(users))
	}
}
