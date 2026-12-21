package grpcapi

import (
	"context"
	"errors"
	"log/slog"

	ordersv1 "example.com/order-service/gen/orders/v1"
	"example.com/order-service/internal/order"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type OrderService interface {
	GetByID(ctx context.Context, id int64) (order.Order, error)
	History(ctx context.Context, id int64) ([]order.StatusChange, error)
}

type Server struct {
	ordersv1.UnimplementedOrderServiceServer
	service OrderService
	logger  *slog.Logger
}

func NewServer(service OrderService, logger *slog.Logger) *Server {
	return &Server{service: service, logger: logger}
}

func (s *Server) GetOrder(ctx context.Context, req *ordersv1.GetOrderRequest) (*ordersv1.GetOrderResponse, error) {
	if req.GetId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "id must be positive")
	}

	value, err := s.service.GetByID(ctx, req.GetId())
	if err != nil {
		return nil, s.mapError(ctx, err)
	}

	return &ordersv1.GetOrderResponse{Order: orderToProto(value)}, nil
}

func (s *Server) GetOrderHistory(ctx context.Context, req *ordersv1.GetOrderHistoryRequest) (*ordersv1.GetOrderHistoryResponse, error) {
	if req.GetId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "id must be positive")
	}

	history, err := s.service.History(ctx, req.GetId())
	if err != nil {
		return nil, s.mapError(ctx, err)
	}

	return &ordersv1.GetOrderHistoryResponse{History: historyToProto(history)}, nil
}

func (s *Server) mapError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	case errors.Is(err, order.ErrOrderNotFound):
		return status.Error(codes.NotFound, "order not found")
	default:
		s.logger.ErrorContext(ctx, "gRPC request failed", slog.String("error", err.Error()))
		return status.Error(codes.Internal, "internal server error")
	}
}
