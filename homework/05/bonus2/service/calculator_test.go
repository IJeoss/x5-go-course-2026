package service_test

import (
	"errors"
	"testing"

	"example.com/delivery/model"
	"example.com/delivery/repository"
	"example.com/delivery/service"
)

func TestCalculator(t *testing.T) {
	tests := []struct {
		name     string
		tariff   string
		weight   int
		distance int
		want     int64
		wantErr  error
	}{
		{name: "pickup", tariff: "pickup", weight: 6_700, distance: 42, want: 45_000},
		{name: "express", tariff: "express", weight: 7_400, distance: 67, want: 331_000},
		{name: "exact kilogram", tariff: "courier", weight: 1_000, distance: 1, want: 26_500},
		{name: "partial kilogram", tariff: "courier", weight: 1_001, distance: 1, want: 31_500},
		{name: "distance limit", tariff: "pickup", weight: 4_200, distance: 50, want: 45_000},
		{name: "distance exceeded", tariff: "pickup", weight: 6_700, distance: 52, wantErr: service.ErrDistanceTooLarge},
		{name: "zero distance", tariff: "express", weight: 7_400, distance: 0, wantErr: service.ErrInvalidDistance},
		{name: "invalid weight priority", tariff: "courier", weight: 0, distance: 101, wantErr: service.ErrInvalidWeight},
	}
	calculator := service.NewCalculator(repository.Default())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order := model.Order{ID: "order-42", Tariff: tt.tariff, WeightGrams: tt.weight, DistanceKM: tt.distance}
			original := order
			got, err := calculator.Calculate(order)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Calculate() error = %v, want %v", err, tt.wantErr)
				}
				if got != 0 {
					t.Errorf("Calculate() = %d, want 0 on error", got)
				}
			} else {
				if err != nil {
					t.Fatalf("Calculate() error = %v", err)
				}
				if got != tt.want {
					t.Errorf("Calculate() = %d, want %d", got, tt.want)
				}
			}
			if order != original {
				t.Errorf("Calculate() modified order: %+v", order)
			}
		})
	}
}
