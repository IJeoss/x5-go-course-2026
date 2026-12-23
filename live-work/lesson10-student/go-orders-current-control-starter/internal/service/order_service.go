package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"example.com/order-service/internal/order"
)

type ReceiptQueue interface {
	TrySubmit(orderID int64) bool
}

type OrderService struct {
	repository order.Repository
	receipts   ReceiptQueue
}

func NewOrderService(repository order.Repository) *OrderService {
	return NewOrderServiceWithReceipts(repository, nil)
}

func NewOrderServiceWithReceipts(repository order.Repository, receipts ReceiptQueue) *OrderService {
	return &OrderService{repository: repository, receipts: receipts}
}

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
	if len(input.Items) == 0 {
		return order.Order{}, fmt.Errorf("%w: empty items", order.ErrInvalidOrder)
	}

	var total int64
	for _, item := range input.Items {
		if strings.TrimSpace(item.Name) == "" || item.Quantity <= 0 || item.Price <= 0 {
			return order.Order{}, fmt.Errorf("%w: invalid item", order.ErrInvalidOrder)
		}

		//идиоматично ли прописывать макс инт64 как 2^63-1 [0b1<<63-1]
		if item.Price > math.MaxInt64/int64(item.Quantity) {
			return order.Order{}, fmt.Errorf("%w: total price overflow", order.ErrInvalidOrder)
		}

		subtotal := item.Price * int64(item.Quantity)
		if total > math.MaxInt64-subtotal {
			return order.Order{}, fmt.Errorf("%w: total price overflow", order.ErrInvalidOrder)
		}
		total += subtotal
	}

	now := time.Now().UTC()
	value := order.Order{Items: input.Items, TotalPrice: total, Status: order.StatusNew, CreatedAt: now, History: []order.StatusChange{{Status: order.StatusNew, ChangedAt: now}}}
	created, err := s.repository.Create(ctx, value)
	if err != nil {
		return order.Order{}, err
	}

	//задача в очереди лишь после сохранения заказа
	if s.receipts != nil {
		s.receipts.TrySubmit(created.ID)
	}

	return created, nil
}

func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	return s.repository.List(ctx)
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {

	switch status {
	case order.StatusNew, order.StatusProcessing, order.StatusCompleted, order.StatusCancelled:
	default:
		return order.Order{}, order.ErrInvalidStatus
	}

	value, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return order.Order{}, err
	}
	switch value.Status {
	case order.StatusNew:
		if status != order.StatusProcessing && status != order.StatusCancelled {
			return order.Order{}, order.ErrInvalidStatusTransition
		}
	case order.StatusProcessing:
		if status != order.StatusCompleted && status != order.StatusCancelled {
			return order.Order{}, order.ErrInvalidStatusTransition
		}
	default:
		return order.Order{}, order.ErrInvalidStatusTransition
	}
	change := order.StatusChange{Status: status, ChangedAt: time.Now().UTC()}
	return s.repository.UpdateStatus(ctx, id, value.Status, change)
}

func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	value, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return value.History, nil
}
