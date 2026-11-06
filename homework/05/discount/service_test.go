package discount

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidatePercent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		percent int
		wantErr error
	}{
		{"zero", 0, nil},
		{"ten", 10, nil},
		{"hundred", 100, nil},
		{"negative", -1, ErrInvalidPercent},
		{"above_hundred", 101, ErrInvalidPercent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePercent(tt.percent)
			assert.Equal(t, tt.wantErr, err)
		})
	}
}

func TestApplyValid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		price   int
		percent int
		want    int
	}{
		{"regular", 200, 25, 150},
		{"no_discount", 200, 0, 200},
		{"full_discount", 200, 100, 0},
		{"zero_price", 0, 50, 0},
		{"leet_price", 1337, 42, 775},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Apply(tt.price, tt.percent)
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestApplyInvalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		price   int
		percent int
		wantErr error
	}{
		{"negative_price", -100, 10, ErrNegativePrice},
		{"negative_percent", 100, -1, ErrInvalidPercent},
		{"percent_over_100", 100, 777, ErrInvalidPercent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Apply(tt.price, tt.percent)
			assert.Equal(t, tt.wantErr, err)
			assert.Equal(t, 0, got)
		})
	}
}

func TestFinalPriceValid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		items []Item
		want  int
	}{
		{"nil_items", nil, 0},
		{"empty_items", []Item{}, 0},
		{"single_item", []Item{{Price: 120, DiscountPercent: 25}}, 90},
		{"multiple_items",
			[]Item{
				{Price: 250, DiscountPercent: 20},
				{Price: 160, DiscountPercent: 25},
				{Price: 90, DiscountPercent: 0}}, 410},
		{"round_each_item",
			[]Item{
				{Price: 99, DiscountPercent: 50},
				{Price: 99, DiscountPercent: 50},
			}, 98},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FinalPrice(tt.items)
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFinalPriceInvalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		items   []Item
		wantErr error
	}{
		{"negative_price", []Item{{Price: -50, DiscountPercent: 10}}, ErrNegativePrice},
		{"invalid_percent", []Item{{Price: 100, DiscountPercent: -5}}, ErrInvalidPercent},
		{"invalid_after_valid", []Item{
			{Price: 200, DiscountPercent: 25},
			{Price: 100, DiscountPercent: 101},
		}, ErrInvalidPercent,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FinalPrice(tt.items)
			assert.Equal(t, tt.wantErr, err)
			assert.Equal(t, 0, got)
		})
	}
}
