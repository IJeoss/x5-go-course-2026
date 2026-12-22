package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	ordersv1 "example.com/order-service/gen/orders/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const requestTimeout = 3 * time.Second

func main() {
	if err := run(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	address := flag.String("address", "localhost:9090", "gRPC server address")
	orderID := flag.Int64("id", 1, "order ID")
	history := flag.Bool("history", false, "request order history")
	flag.Parse()

	conn, err := grpc.NewClient(
		*address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return fmt.Errorf("create grpc client: %w", err)
	}
	defer func(conn *grpc.ClientConn) {
		_ = conn.Close()
	}(conn)

	client := ordersv1.NewOrderServiceClient(conn)

	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	if token := os.Getenv("ORDER_API_TOKEN"); token != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	}

	var response proto.Message

	if *history {
		response, err = client.GetOrderHistory(ctx, &ordersv1.GetOrderHistoryRequest{Id: *orderID})
	} else {
		response, err = client.GetOrder(ctx, &ordersv1.GetOrderRequest{Id: *orderID})
	}

	if err != nil {
		return fmt.Errorf("request order %d: %w", *orderID, err)
	}

	if _, err := fmt.Println(protojson.Format(response)); err != nil {
		return fmt.Errorf("write response: %w", err)
	}

	return nil
}
