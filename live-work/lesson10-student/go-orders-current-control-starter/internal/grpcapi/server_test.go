package grpcapi_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	ordersv1 "example.com/order-service/gen/orders/v1"
	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/grpcapi"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const (
	bufferSize = 1 << 20
	testSecret = "0123456789abcdef0123456789abcdef"
)

func newTestClient(t *testing.T) (ordersv1.OrderServiceClient, *service.OrderService, string) {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	orderService := service.NewOrderService(memory.NewOrderRepository())

	tokens, err := auth.NewTokenManager(testSecret, time.Minute)
	require.NoError(t, err)

	token, err := tokens.Issue("student")
	require.NoError(t, err)

	listener := bufconn.Listen(bufferSize)
	server := grpc.NewServer(grpc.UnaryInterceptor(grpcapi.UnaryAuth(tokens)))

	ordersv1.RegisterOrderServiceServer(server, grpcapi.NewServer(orderService, logger))

	go func() {
		_ = server.Serve(listener)
	}()

	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = conn.Close()
	})

	return ordersv1.NewOrderServiceClient(conn), orderService, token
}

func TestOrderRPC(t *testing.T) {
	client, orderService, token := newTestClient(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	value, err := orderService.Create(ctx, order.CreateOrderInput{
		Items: []order.Item{{Name: "Book", Quantity: 2, Price: 100}},
	})
	require.NoError(t, err)

	_, err = orderService.UpdateStatus(ctx, value.ID, order.StatusProcessing)
	require.NoError(t, err)

	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)

	response, err := client.GetOrder(ctx, &ordersv1.GetOrderRequest{Id: value.ID})
	require.NoError(t, err)

	got := response.GetOrder()
	require.Equal(t, value.ID, got.GetId())
	require.EqualValues(t, 200, got.GetTotalPrice())
	require.Equal(t, ordersv1.OrderStatus_ORDER_STATUS_PROCESSING, got.GetStatus())
	require.True(t, value.CreatedAt.Equal(got.GetCreatedAt().AsTime()))

	require.Len(t, got.GetItems(), 1)
	require.Equal(t, "Book", got.GetItems()[0].GetName())
	require.EqualValues(t, 2, got.GetItems()[0].GetQuantity())
	require.EqualValues(t, 100, got.GetItems()[0].GetPrice())

	history, err := client.GetOrderHistory(ctx, &ordersv1.GetOrderHistoryRequest{Id: value.ID})
	require.NoError(t, err)
	require.Len(t, history.GetHistory(), 2)

	require.Equal(t, ordersv1.OrderStatus_ORDER_STATUS_NEW, history.GetHistory()[0].GetStatus())
	require.Equal(t, ordersv1.OrderStatus_ORDER_STATUS_PROCESSING, history.GetHistory()[1].GetStatus())
}

func TestOrderRPCErrors(t *testing.T) {
	client, _, token := newTestClient(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)

	_, err := client.GetOrder(ctx, &ordersv1.GetOrderRequest{Id: 0})
	require.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = client.GetOrder(ctx, &ordersv1.GetOrderRequest{Id: 999})
	require.Equal(t, codes.NotFound, status.Code(err))

	_, err = client.GetOrderHistory(ctx, &ordersv1.GetOrderHistoryRequest{Id: -1})
	require.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = client.GetOrderHistory(ctx, &ordersv1.GetOrderHistoryRequest{Id: 999})
	require.Equal(t, codes.NotFound, status.Code(err))
}

func TestOrderRPCRequiresJWT(t *testing.T) {
	client, _, _ := newTestClient(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := client.GetOrder(ctx, &ordersv1.GetOrderRequest{Id: 1})
	require.Equal(t, codes.Unauthenticated, status.Code(err))

	_, err = client.GetOrderHistory(ctx, &ordersv1.GetOrderHistoryRequest{Id: 1})
	require.Equal(t, codes.Unauthenticated, status.Code(err))

	for _, header := range []string{"Bearer invalid", "Basic invalid", "Bearer"} {
		requestCtx := metadata.AppendToOutgoingContext(ctx, "authorization", header)

		_, err := client.GetOrder(requestCtx, &ordersv1.GetOrderRequest{Id: 1})
		require.Equal(t, codes.Unauthenticated, status.Code(err))
	}
}
