package memory_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"

	"github.com/stretchr/testify/require"
)

func TestConcurrentAccess(t *testing.T) {
	const count = 64

	ctx := context.Background()
	repository := memory.NewOrderRepository()

	var wg sync.WaitGroup
	wg.Add(count)

	for range count {
		go func() {
			defer wg.Done()

			value, err := repository.Create(ctx, order.Order{
				Status: order.StatusNew,
			})
			if err != nil {
				t.Errorf("create order: %v", err)
				return
			}
			change := order.StatusChange{
				Status:    order.StatusProcessing,
				ChangedAt: time.Now().UTC(),
			}

			if _, err := repository.UpdateStatus(ctx, value.ID, value.Status, change); err != nil {
				t.Errorf("update order: %v", err)
				return
			}

			if _, err := repository.GetByID(ctx, value.ID); err != nil {
				t.Errorf("get order: %v", err)
			}

			if _, err := repository.List(ctx); err != nil {
				t.Errorf("list orders: %v", err)
			}
		}()
	}

	wg.Wait()

	orders, err := repository.List(ctx)
	require.NoError(t, err)
	require.Len(t, orders, count)

	for i, value := range orders {
		require.Equal(t, int64(i+1), value.ID)
		require.Equal(t, order.StatusProcessing, value.Status)
	}
}

func TestConcurrentStatusUpdate(t *testing.T) {
	ctx := context.Background()
	repository := memory.NewOrderRepository()
	now := time.Now().UTC()

	created, err := repository.Create(ctx, order.Order{Status: order.StatusNew, CreatedAt: now, History: []order.StatusChange{{Status: order.StatusNew, ChangedAt: now}}})
	require.NoError(t, err)

	results := make(chan error, 2)

	for _, status := range []order.Status{
		order.StatusProcessing,
		order.StatusCancelled,
	} {
		go func(status order.Status) {
			_, err := repository.UpdateStatus(ctx, created.ID, order.StatusNew, order.StatusChange{Status: status, ChangedAt: time.Now().UTC()})
			results <- err
		}(status)
	}

	succeeded := 0

	for range 2 {
		err := <-results
		if err == nil {
			succeeded++
		} else {
			require.ErrorIs(t, err, order.ErrStatusConflict)
		}
	}

	require.Equal(t, 1, succeeded)

	value, err := repository.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Len(t, value.History, 2)
	require.Equal(t, order.StatusNew, value.History[0].Status)
	require.Equal(t, value.Status, value.History[1].Status)
}

func TestOrderCopies(t *testing.T) {
	ctx := context.Background()
	repository := memory.NewOrderRepository()
	now := time.Now().UTC()

	input := order.Order{
		Items:      []order.Item{{Name: "Book", Quantity: 1, Price: 100}},
		TotalPrice: 100,
		Status:     order.StatusNew,
		CreatedAt:  now,
		History:    []order.StatusChange{{Status: order.StatusNew, ChangedAt: now}},
	}

	created, err := repository.Create(ctx, input)
	require.NoError(t, err)

	input.Items[0].Name = "changed input"
	created.Items[0].Name = "changed result"
	created.History[0].Status = order.StatusCancelled

	found, err := repository.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, "Book", found.Items[0].Name)
	require.Equal(t, order.StatusNew, found.History[0].Status)

	found.Items[0].Name = "changed get result"

	orders, err := repository.List(ctx)
	require.NoError(t, err)
	require.Len(t, orders, 1)
	require.Equal(t, "Book", orders[0].Items[0].Name)

	orders[0].Items[0].Name = "changed list result"

	found, err = repository.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, "Book", found.Items[0].Name)
}
