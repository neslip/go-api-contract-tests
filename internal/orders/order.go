// Package orders implements the consumer service: it turns a cart into an
// order by calling the carts API.
package orders

import (
	"errors"
	"fmt"
	"time"
)

type Status string

const StatusPendingPayment Status = "pending_payment"

var (
	ErrInvalidInput          = errors.New("invalid input")
	ErrOrderNotFound         = errors.New("order not found")
	ErrIdempotencyKeyReused  = errors.New("idempotency key reused for a different cart")
	ErrCartNotFound          = errors.New("cart not found")
	ErrCartClosed            = errors.New("cart is already checked out")
	ErrEmptyCart             = errors.New("cart is empty")
	ErrCartsUnavailable      = errors.New("carts service unavailable")
	ErrCartContractViolation = errors.New("carts response violates the contract")
)

// Cart is the consumer's view of the carts contract: only the fields orders
// relies on.
type Cart struct {
	ID         string     `json:"id"`
	CustomerID string     `json:"customer_id"`
	Currency   string     `json:"currency"`
	Status     string     `json:"status"`
	Items      []CartItem `json:"items"`
	Total      int64      `json:"total"`
}

type CartItem struct {
	SKU       string `json:"sku"`
	Quantity  int    `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
	Subtotal  int64  `json:"subtotal"`
}

type Line struct {
	SKU       string
	Quantity  int
	UnitPrice int64
	Subtotal  int64
}

type Order struct {
	ID         string
	CartID     string
	CustomerID string
	Currency   string
	Status     Status
	Lines      []Line
	Total      int64
	CreatedAt  time.Time
}

// FromCart builds an order from a checked-out cart. It re-checks the
// arithmetic instead of trusting the provider, so a broken carts release
// cannot create orders with wrong totals.
func FromCart(id string, c Cart, now time.Time) (Order, error) {
	if c.Status != "checked_out" {
		return Order{}, fmt.Errorf("%w: expected status checked_out, got %q", ErrCartContractViolation, c.Status)
	}
	if len(c.Items) == 0 {
		return Order{}, fmt.Errorf("%w: checked out cart has no items", ErrCartContractViolation)
	}

	lines := make([]Line, 0, len(c.Items))
	var total int64
	for _, it := range c.Items {
		if it.Subtotal != int64(it.Quantity)*it.UnitPrice {
			return Order{}, fmt.Errorf("%w: subtotal mismatch for %s", ErrCartContractViolation, it.SKU)
		}
		total += it.Subtotal
		lines = append(lines, Line(it))
	}
	if total != c.Total {
		return Order{}, fmt.Errorf("%w: total %d does not match lines %d", ErrCartContractViolation, c.Total, total)
	}

	return Order{
		ID:         id,
		CartID:     c.ID,
		CustomerID: c.CustomerID,
		Currency:   c.Currency,
		Status:     StatusPendingPayment,
		Lines:      lines,
		Total:      total,
		CreatedAt:  now,
	}, nil
}
