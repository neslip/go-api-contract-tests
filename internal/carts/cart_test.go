package carts

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var now = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func openCart(t *testing.T) Cart {
	t.Helper()
	c, err := NewCart("cart_1", "cus_1", "PYG", now)
	require.NoError(t, err)
	return c
}

func TestNewCartValidation(t *testing.T) {
	_, err := NewCart("cart_1", " ", "PYG", now)
	assert.ErrorIs(t, err, ErrInvalidInput)
	_, err = NewCart("cart_1", "cus_1", "guarani", now)
	assert.ErrorIs(t, err, ErrInvalidInput)
}

func TestAddItemMergesLines(t *testing.T) {
	c := openCart(t)
	require.NoError(t, c.AddItem("SKU-1", 2, 1000, now))
	require.NoError(t, c.AddItem("SKU-2", 1, 500, now))
	require.NoError(t, c.AddItem("SKU-1", 1, 1200, now))

	require.Len(t, c.Items, 2)
	assert.Equal(t, 3, c.Items[0].Quantity)
	assert.Equal(t, int64(1200), c.Items[0].UnitPrice, "latest price wins")
	assert.Equal(t, int64(3*1200+500), c.Total())
	assert.Equal(t, 4, c.Version)
}

func TestAddItemValidation(t *testing.T) {
	tests := []struct {
		name  string
		sku   string
		qty   int
		price int64
	}{
		{"empty sku", "", 1, 100},
		{"zero quantity", "SKU-1", 0, 100},
		{"too many", "SKU-1", MaxQuantityPerLine + 1, 100},
		{"free item", "SKU-1", 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := openCart(t)
			assert.ErrorIs(t, c.AddItem(tt.sku, tt.qty, tt.price, now), ErrInvalidInput)
		})
	}

	c := openCart(t)
	require.NoError(t, c.AddItem("SKU-1", MaxQuantityPerLine, 100, now))
	assert.ErrorIs(t, c.AddItem("SKU-1", 1, 100, now), ErrInvalidInput)
}

func TestRemoveItem(t *testing.T) {
	c := openCart(t)
	require.NoError(t, c.AddItem("SKU-1", 1, 100, now))
	assert.ErrorIs(t, c.RemoveItem("SKU-404", now), ErrItemNotFound)
	require.NoError(t, c.RemoveItem("SKU-1", now))
	assert.Empty(t, c.Items)
}

func TestCheckout(t *testing.T) {
	c := openCart(t)
	assert.ErrorIs(t, c.Checkout(now), ErrEmptyCart)

	require.NoError(t, c.AddItem("SKU-1", 1, 100, now))
	require.NoError(t, c.Checkout(now))
	assert.Equal(t, StatusCheckedOut, c.Status)

	assert.ErrorIs(t, c.Checkout(now), ErrCartClosed)
	assert.ErrorIs(t, c.AddItem("SKU-2", 1, 100, now), ErrCartClosed)
	assert.ErrorIs(t, c.RemoveItem("SKU-1", now), ErrCartClosed)
}
