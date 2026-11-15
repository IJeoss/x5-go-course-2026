package service_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"example.com/delivery/service"
)

func TestOrderPriceError(t *testing.T) {
	tests := []struct {
		name   string
		reason error
		target error
	}{
		{name: "invalid weight", reason: service.ErrInvalidWeight, target: service.ErrInvalidWeight},
		{name: "wrapped unknown tariff", reason: fmt.Errorf("tariff lookup: %w", service.ErrUnknownTariff), target: service.ErrUnknownTariff},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := &service.OrderPriceError{OrderID: "order-42", Tariff: "courier", Err: tt.reason}
			for _, part := range []string{err.OrderID, err.Tariff, tt.reason.Error()} {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error message %q does not contain %q", err.Error(), part)
				}
			}
			if !errors.Is(err, tt.target) {
				t.Errorf("errors.Is(%v, %v) = false", err, tt.target)
			}

			var priceErr *service.OrderPriceError
			wrapped := fmt.Errorf("calculation failed: %w", err)
			if !errors.As(wrapped, &priceErr) {
				t.Fatal("wrapped error does not contain OrderPriceError")
			}
			if priceErr.OrderID != "order-42" || priceErr.Tariff != "courier" {
				t.Errorf("unexpected error context: %+v", priceErr)
			}
		})
	}
}
