package orders

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeCarts struct {
	calls atomic.Int32
	cart  Cart
	err   error
}

func (f *fakeCarts) Checkout(context.Context, string) (Cart, error) {
	f.calls.Add(1)
	return f.cart, f.err
}

func checkedOut() Cart {
	return Cart{
		ID: "cart_1", CustomerID: "cus_1", Currency: "PYG", Status: "checked_out",
		Items: []CartItem{{SKU: "A", Quantity: 2, UnitPrice: 1000, Subtotal: 2000}, {SKU: "B", Quantity: 1, UnitPrice: 500, Subtotal: 500}},
		Total: 2500,
	}
}

func TestCreateOrder(t *testing.T) {
	svc := NewService(&fakeCarts{cart: checkedOut()})
	o, created, err := svc.Create(context.Background(), "cart_1", "")
	require.NoError(t, err)
	assert.True(t, created)
	assert.Equal(t, StatusPendingPayment, o.Status)
	assert.Equal(t, int64(2500), o.Total)
	assert.Len(t, o.Lines, 2)

	got, err := svc.Get(context.Background(), o.ID)
	require.NoError(t, err)
	assert.Equal(t, o, got)
}

func TestIdempotencyKey(t *testing.T) {
	carts := &fakeCarts{cart: checkedOut()}
	svc := NewService(carts)
	ctx := context.Background()

	first, created, err := svc.Create(ctx, "cart_1", "key-1")
	require.NoError(t, err)
	assert.True(t, created)

	replay, created, err := svc.Create(ctx, "cart_1", "key-1")
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, first.ID, replay.ID)
	assert.EqualValues(t, 1, carts.calls.Load(), "a replay must not call carts again")

	_, _, err = svc.Create(ctx, "cart_2", "key-1")
	assert.ErrorIs(t, err, ErrIdempotencyKeyReused)
}

func TestConcurrentRequestsWithSameKey(t *testing.T) {
	carts := &fakeCarts{cart: checkedOut()}
	svc := NewService(carts)

	const n = 20
	ids := make([]string, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := range n {
		go func() {
			defer wg.Done()
			o, _, err := svc.Create(context.Background(), "cart_1", "key-1")
			if assert.NoError(t, err) {
				ids[i] = o.ID
			}
		}()
	}
	wg.Wait()

	assert.EqualValues(t, 1, carts.calls.Load())
	for _, id := range ids {
		assert.Equal(t, ids[0], id)
	}
}

func TestRejectsInconsistentCart(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Cart)
	}{
		{"wrong total", func(c *Cart) { c.Total = 1 }},
		{"wrong subtotal", func(c *Cart) { c.Items[0].Subtotal = 1 }},
		{"not checked out", func(c *Cart) { c.Status = "open" }},
		{"no items", func(c *Cart) { c.Items = nil; c.Total = 0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cart := checkedOut()
			tt.mutate(&cart)
			_, _, err := NewService(&fakeCarts{cart: cart}).Create(context.Background(), "cart_1", "")
			assert.ErrorIs(t, err, ErrCartContractViolation)
		})
	}
}

func TestCreateValidation(t *testing.T) {
	_, _, err := NewService(&fakeCarts{}).Create(context.Background(), " ", "")
	assert.ErrorIs(t, err, ErrInvalidInput)
}
