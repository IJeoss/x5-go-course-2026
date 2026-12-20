package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"github.com/stretchr/testify/require"
)

func TestCreateGetList(t *testing.T) {
	repository := openTestRepository(t)
	ctx := t.Context()

	orders, err := repository.List(ctx)
	require.NoError(t, err)
	require.NotNil(t, orders)
	require.Empty(t, orders)

	input := sampleOrder()
	created, err := repository.Create(ctx, input)
	require.NoError(t, err)
	require.Positive(t, created.ID)

	input.ID = created.ID
	requireOrderEqual(t, input, created)

	found, err := repository.GetByID(ctx, created.ID)
	require.NoError(t, err)
	requireOrderEqual(t, created, found)

	second := sampleOrder()
	second.Items = []order.Item{{Name: "Monitor", Quantity: 1, Price: 1500}}
	second.TotalPrice = 1500

	another, err := repository.Create(ctx, second)
	require.NoError(t, err)
	require.Greater(t, another.ID, created.ID)

	orders, err = repository.List(ctx)
	require.NoError(t, err)
	require.Len(t, orders, 2)
	requireOrderEqual(t, created, orders[0])
	requireOrderEqual(t, another, orders[1])
}

func TestUpdateStatus(t *testing.T) {
	repository := openTestRepository(t)
	ctx := t.Context()

	created, err := repository.Create(ctx, sampleOrder())
	require.NoError(t, err)

	change := order.StatusChange{
		Status:    order.StatusProcessing,
		ChangedAt: created.CreatedAt.Add(time.Second),
	}

	updated, err := repository.UpdateStatus(ctx, created.ID, order.StatusNew, change)
	require.NoError(t, err)
	require.Equal(t, order.StatusProcessing, updated.Status)
	require.Len(t, updated.History, 2)

	found, err := repository.GetByID(ctx, created.ID)
	require.NoError(t, err)
	requireOrderEqual(t, updated, found)

	_, err = repository.UpdateStatus(ctx, created.ID, order.StatusNew, change)
	require.ErrorIs(t, err, order.ErrStatusConflict)

	found, err = repository.GetByID(ctx, created.ID)
	require.NoError(t, err)
	requireOrderEqual(t, updated, found)
}

func TestOrderNotFound(t *testing.T) {
	repository := openTestRepository(t)
	ctx := t.Context()

	_, err := repository.GetByID(ctx, 1)
	require.ErrorIs(t, err, order.ErrOrderNotFound)

	_, err = repository.UpdateStatus(ctx, 1, order.StatusNew, order.StatusChange{
		Status:    order.StatusProcessing,
		ChangedAt: time.Now().UTC(),
	})
	require.ErrorIs(t, err, order.ErrOrderNotFound)
}

func TestCreateReturnsStoredTimestamp(t *testing.T) {
	repository := openTestRepository(t)
	ctx := t.Context()

	input := sampleOrder()
	input.CreatedAt = input.CreatedAt.Add(123 * time.Nanosecond)
	input.History[0].ChangedAt = input.CreatedAt

	created, err := repository.Create(ctx, input)
	require.NoError(t, err)

	found, err := repository.GetByID(ctx, created.ID)
	require.NoError(t, err)

	require.True(t, created.CreatedAt.Equal(found.CreatedAt))
}

func openTestRepository(t *testing.T) *OrderRepository {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	repository, err := Open(t.Context(), dsn)
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, repository.Close())
	})

	//не позволяем очистить рабочую бд
	var database string
	err = repository.db.GetContext(t.Context(), &database, `SELECT current_database()`)
	require.NoError(t, err)
	require.Equal(t, "orders_test", database)

	_, err = repository.db.ExecContext(t.Context(), `
		TRUNCATE order_status_history, order_items, orders RESTART IDENTITY
	`)
	require.NoError(t, err)

	return repository
}

func TestCreateRollback(t *testing.T) {
	repository := openTestRepository(t)
	ctx := t.Context()

	input := sampleOrder()
	input.History = append(input.History, order.StatusChange{
		Status:    "invalid",
		ChangedAt: input.CreatedAt.Add(time.Second),
	})

	_, err := repository.Create(ctx, input)
	require.ErrorContains(t, err, "insert status history")

	var count int
	err = repository.db.GetContext(ctx, &count, `
		SELECT
			(SELECT COUNT(*) FROM orders) +
			(SELECT COUNT(*) FROM order_items) +
			(SELECT COUNT(*) FROM order_status_history)
	`)
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestUpdateStatusRollback(t *testing.T) {
	repository := openTestRepository(t)
	ctx := t.Context()

	created, err := repository.Create(ctx, sampleOrder())
	require.NoError(t, err)

	//имитация сбоя записи истории после апдейта заказа
	_, err = repository.db.ExecContext(ctx, `
		ALTER TABLE order_status_history
		ADD CONSTRAINT test_reject_processing
		CHECK (status <> 'processing')
	`)
	require.NoError(t, err)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), operationTimeout)
		defer cancel()

		_, err := repository.db.ExecContext(ctx, `
			ALTER TABLE order_status_history
			DROP CONSTRAINT test_reject_processing
		`)
		require.NoError(t, err)
	})

	change := order.StatusChange{
		Status:    order.StatusProcessing,
		ChangedAt: created.CreatedAt.Add(time.Second),
	}

	_, err = repository.UpdateStatus(ctx, created.ID, order.StatusNew, change)
	require.ErrorContains(t, err, "insert status history")

	found, err := repository.GetByID(ctx, created.ID)
	require.NoError(t, err)
	requireOrderEqual(t, created, found)
}

func sampleOrder() order.Order {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	return order.Order{
		Items: []order.Item{
			{Name: "Keyboard", Quantity: 2, Price: 500},
			{Name: "Mouse", Quantity: 1, Price: 300},
		},
		TotalPrice: 1300,
		Status:     order.StatusNew,
		CreatedAt:  now,
		History:    []order.StatusChange{{Status: order.StatusNew, ChangedAt: now}},
	}
}

func requireOrderEqual(t *testing.T, expected, actual order.Order) {
	t.Helper()

	require.Equal(t, expected.ID, actual.ID)
	require.Equal(t, expected.Items, actual.Items)
	require.Equal(t, expected.TotalPrice, actual.TotalPrice)
	require.Equal(t, expected.Status, actual.Status)
	require.True(t, expected.CreatedAt.Equal(actual.CreatedAt))
	require.Len(t, actual.History, len(expected.History))

	for i, change := range expected.History {
		require.Equal(t, change.Status, actual.History[i].Status)
		require.True(t, change.ChangedAt.Equal(actual.History[i].ChangedAt))
	}
}
