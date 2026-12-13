package pool

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSingleWorkerUnbuffered(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	input := orders(5)
	out, err := Run(ctx, 1, 0, input, func(context.Context, Order) (string, error) {
		return "ok", nil
	})
	if err != nil || len(out) != len(input) {
		t.Fatalf("got %d results, err=%v", len(out), err)
	}

	for i, result := range out {
		if result.OrderID != input[i].ID || result.Confirmation != "ok" || result.Err != nil {
			t.Fatalf("unexpected result at %d: %+v", i, result)
		}
	}
}

func TestRepeatedOrderIDs(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	input := []Order{{1}, {2}, {1}, {1}, {2}}
	out, err := Run(ctx, 3, 1, input, func(context.Context, Order) (string, error) {
		return "ok", nil
	})
	if err != nil || len(out) != len(input) {
		t.Fatalf("got %d results, err=%v", len(out), err)
	}

	counts := map[int]int{1: 3, 2: 2}
	for _, result := range out {
		if counts[result.OrderID] == 0 || result.Confirmation != "ok" || result.Err != nil {
			t.Fatalf("unexpected result: %+v", result)
		}
		counts[result.OrderID]--
	}
}

func TestCancelAfterStart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	out, err := Run(ctx, 1, 0, orders(3), func(ctx context.Context, order Order) (string, error) {
		if order.ID == 2 {
			cancel()
			return "", ctx.Err()
		}
		return "ok", nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	if len(out) == 0 || out[0].OrderID != 1 || out[0].Confirmation != "ok" || out[0].Err != nil {
		t.Fatalf("lost completed order: %+v", out)
	}

	for _, result := range out {
		if result.OrderID == 3 {
			t.Fatalf("unexpected result after cancel: %+v", result)
		}
	}
}
