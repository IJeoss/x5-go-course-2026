package service_test

import (
	"context"
	"math"
	"testing"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

type testRepository struct {
	orders map[int64]order.Order
	nextID int64
}

func (r *testRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	r.nextID++
	value.ID = r.nextID
	r.orders[value.ID] = value
	return value, nil
}

func (r *testRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	value, ok := r.orders[id]
	if !ok {
		return order.Order{}, order.ErrOrderNotFound
	}
	return value, nil
}

func (r *testRepository) List(_ context.Context) ([]order.Order, error) {
	result := make([]order.Order, 0, len(r.orders))
	for _, value := range r.orders {
		result = append(result, value)
	}
	return result, nil
}

func (r *testRepository) UpdateStatus(_ context.Context, id int64, expected order.Status, change order.StatusChange) (order.Order, error) {
	value, ok := r.orders[id]
	if !ok {
		return order.Order{}, order.ErrOrderNotFound
	}
	if value.Status != expected {
		return order.Order{}, order.ErrStatusConflict
	}

	value.Status = change.Status
	value.History = append(value.History, change)
	r.orders[id] = value

	return value, nil
}

func newService() *service.OrderService {
	return service.NewOrderService(&testRepository{orders: make(map[int64]order.Order)})
}

func TestCreateOrder(t *testing.T) {
	s := newService()
	ctx := context.Background()
	input := order.CreateOrderInput{Items: []order.Item{
		{Name: "Keyboard", Quantity: 2, Price: 1500},
		{Name: "Mouse", Quantity: 3, Price: 500},
	}}

	created, err := s.Create(ctx, input)
	require.NoError(t, err)
	require.Equal(t, int64(1), created.ID)
	require.Equal(t, int64(4500), created.TotalPrice)
	require.Equal(t, order.StatusNew, created.Status)
	require.False(t, created.CreatedAt.IsZero())
	require.Len(t, created.History, 1)
	require.Equal(t, order.StatusNew, created.History[0].Status)
	require.Equal(t, created.CreatedAt, created.History[0].ChangedAt)
}

func TestCreateOrderInvalid(t *testing.T) {
	tests := []struct {
		name  string
		items []order.Item
	}{
		{name: "no items"},
		{name: "empty name", items: []order.Item{{Name: "", Quantity: 1, Price: 100}}},
		{name: "blank name", items: []order.Item{{Name: "  ", Quantity: 1, Price: 100}}},
		{name: "zero quantity", items: []order.Item{{Name: "Book", Quantity: 0, Price: 100}}},
		{name: "negative quantity", items: []order.Item{{Name: "Book", Quantity: -1, Price: 100}}},
		{name: "zero price", items: []order.Item{{Name: "Book", Quantity: 1, Price: 0}}},
		{name: "negative price", items: []order.Item{{Name: "Book", Quantity: 1, Price: -1}}},
		{name: "multiplication overflow", items: []order.Item{{Name: "Book", Quantity: 2, Price: math.MaxInt64}}},
		{name: "total overflow", items: []order.Item{
			{Name: "A", Quantity: 1, Price: math.MaxInt64},
			{Name: "B", Quantity: 1, Price: 1},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newService().Create(context.Background(), order.CreateOrderInput{Items: tt.items})
			require.ErrorIs(t, err, order.ErrInvalidOrder)
		})
	}
}

func TestGetListAndHistory(t *testing.T) {
	s := newService()
	ctx := context.Background()

	created, err := s.Create(ctx, order.CreateOrderInput{Items: []order.Item{{Name: "Book", Quantity: 1, Price: 200}}})
	require.NoError(t, err)

	found, err := s.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, created, found)

	_, err = s.GetByID(ctx, 999)
	require.ErrorIs(t, err, order.ErrOrderNotFound)

	values, err := s.List(ctx)
	require.NoError(t, err)
	require.Len(t, values, 1)
	require.Equal(t, created, values[0])

	history, err := s.History(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, created.History, history)

	_, err = s.History(ctx, 999)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
}

func TestUpdateStatus(t *testing.T) {
	tests := []struct {
		name    string
		before  []order.Status
		next    order.Status
		wantErr error
	}{
		{name: "new to processing", next: order.StatusProcessing},
		{name: "new to cancelled", next: order.StatusCancelled},
		{name: "processing to completed", before: []order.Status{order.StatusProcessing}, next: order.StatusCompleted},
		{name: "processing to cancelled", before: []order.Status{order.StatusProcessing}, next: order.StatusCancelled},
		{name: "new to completed", next: order.StatusCompleted, wantErr: order.ErrInvalidStatusTransition},
		{name: "new to new", next: order.StatusNew, wantErr: order.ErrInvalidStatusTransition},
		{name: "processing to new", before: []order.Status{order.StatusProcessing}, next: order.StatusNew, wantErr: order.ErrInvalidStatusTransition},
		{name: "completed to cancelled", before: []order.Status{order.StatusProcessing, order.StatusCompleted}, next: order.StatusCancelled, wantErr: order.ErrInvalidStatusTransition},
		{name: "cancelled to processing", before: []order.Status{order.StatusCancelled}, next: order.StatusProcessing, wantErr: order.ErrInvalidStatusTransition},
		{name: "unknown status", next: order.Status("unknown"), wantErr: order.ErrInvalidStatus},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newService()
			ctx := context.Background()
			created, err := s.Create(ctx, order.CreateOrderInput{Items: []order.Item{{Name: "Book", Quantity: 1, Price: 100}}})
			require.NoError(t, err)

			for _, status := range tt.before {
				_, err = s.UpdateStatus(ctx, created.ID, status)
				require.NoError(t, err)
			}

			updated, err := s.UpdateStatus(ctx, created.ID, tt.next)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
				require.Equal(t, tt.next, updated.Status)
			}

			history, err := s.History(ctx, created.ID)
			require.NoError(t, err)

			wantLength := 1 + len(tt.before)
			if tt.wantErr == nil {
				wantLength++
			}

			require.Len(t, history, wantLength)
			require.Equal(t, order.StatusNew, history[0].Status)

			for i := 1; i < len(history); i++ {
				require.False(t, history[i].ChangedAt.Before(history[i-1].ChangedAt))
			}
		})
	}
}
