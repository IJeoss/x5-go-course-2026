package memory_test

import (
	"context"
	"sync"
	"testing"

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

			value.Status = order.StatusProcessing

			if _, err := repository.Update(ctx, value); err != nil {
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
