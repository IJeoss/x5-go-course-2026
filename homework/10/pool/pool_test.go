package pool

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

func orders(n int) []Order {
	out := make([]Order, n)
	for i := range out {
		out[i].ID = i + 1
	}
	return out
}

func TestResults(t *testing.T) {
	for _, q := range []int{0, 2} {
		t.Run(fmt.Sprint(q), func(t *testing.T) {
			wantErr := errors.New("warehouse unavailable")
			out, err := Run(context.Background(), 3, q, orders(10), func(ctx context.Context, o Order) (string, error) {
				if o.ID == 3 {
					return "", wantErr
				}
				return fmt.Sprintf("confirmed-%d", o.ID), nil
			})
			if err != nil || len(out) != 10 {
				t.Fatalf("got %d results, err=%v", len(out), err)
			}
			seen := map[int]bool{}
			for _, r := range out {
				if r.OrderID < 1 || r.OrderID > 10 || seen[r.OrderID] {
					t.Fatalf("unexpected/duplicate result: %+v", r)
				}
				seen[r.OrderID] = true
				if r.OrderID == 3 {
					if !errors.Is(r.Err, wantErr) {
						t.Fatalf("lost order error: %v", r.Err)
					}
				} else if r.Err != nil || r.Confirmation != fmt.Sprintf("confirmed-%d", r.OrderID) {
					t.Fatalf("bad result: %+v", r)
				}
			}
		})
	}
}

// Барьер заставляет трёх работников войти в handle одновременно.
// Проверяем фактическую работу, не скорость конкретного компьютера.
func TestParallelLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan struct{}, 20)
	release := make(chan struct{})
	defer close(release)
	done := make(chan error, 1)
	var active, peak atomic.Int32
	go func() {
		_, err := Run(ctx, 3, 2, orders(20), func(ctx context.Context, o Order) (string, error) {
			n := active.Add(1)
			defer active.Add(-1)
			for old := peak.Load(); n > old; old = peak.Load() {
				if peak.CompareAndSwap(old, n) {
					break
				}
			}
			entered <- struct{}{}
			select {
			case <-release:
				return "ok", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		})
		done <- err
	}()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for i := 0; i < 3; i++ {
		select {
		case <-entered:
		case err := <-done:
			t.Fatalf("pool returned before starting 3 workers: %v", err)
		case <-timer.C:
			t.Fatal("three workers did not start concurrently")
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err=%v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pool did not join canceled workers")
	}
	if peak.Load() != 3 || active.Load() != 0 {
		t.Fatalf("peak=%d active=%d", peak.Load(), active.Load())
	}
}

func TestCanceledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var called atomic.Int32
	_, err := Run(ctx, 2, 1, orders(10), func(context.Context, Order) (string, error) { called.Add(1); return "", nil })
	if !errors.Is(err, context.Canceled) || called.Load() != 0 {
		t.Fatalf("err=%v called=%d", err, called.Load())
	}
}

func TestDeadlineAndJoin(t *testing.T) {
	// Несколько отмен подряд проверяют, что callbacks не остаются работать.
	for i := 0; i < 10; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
		var active atomic.Int32
		_, err := Run(ctx, 4, 1, orders(100), func(ctx context.Context, o Order) (string, error) {
			active.Add(1)
			defer active.Add(-1)
			<-ctx.Done()
			return "", ctx.Err()
		})
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || active.Load() != 0 {
			t.Fatalf("err=%v active=%d", err, active.Load())
		}
	}
}

func TestValidationAndEmpty(t *testing.T) {
	h := func(context.Context, Order) (string, error) { return "ok", nil }
	for _, tc := range []struct {
		workers, queue int
		h              Handler
		want           error
	}{
		{0, 0, h, ErrWorkers}, {-1, 0, h, ErrWorkers}, {1, -1, h, ErrQueue}, {1, 0, nil, ErrHandler},
	} {
		_, err := Run(context.Background(), tc.workers, tc.queue, nil, tc.h)
		if !errors.Is(err, tc.want) {
			t.Fatalf("got %v want %v", err, tc.want)
		}
	}
	out, err := Run(context.Background(), 2, 0, nil, h)
	if err != nil || len(out) != 0 {
		t.Fatalf("empty: %v %v", out, err)
	}
}
