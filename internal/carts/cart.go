// Package carts implements the provider service: shopping carts that can be
// checked out exactly once.
package carts

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Status string

const (
	StatusOpen       Status = "open"
	StatusCheckedOut Status = "checked_out"
)

const MaxQuantityPerLine = 99

var (
	ErrInvalidInput = errors.New("invalid input")
	ErrCartNotFound = errors.New("cart not found")
	ErrItemNotFound = errors.New("item not found")
	ErrCartClosed   = errors.New("cart is already checked out")
	ErrEmptyCart    = errors.New("cart is empty")
)

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

type Item struct {
	SKU       string
	Quantity  int
	UnitPrice int64
}

func (i Item) Subtotal() int64 { return int64(i.Quantity) * i.UnitPrice }

type Cart struct {
	ID         string
	CustomerID string
	Currency   string
	Status     Status
	Items      []Item
	Version    int
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func NewCart(id, customerID, currency string, now time.Time) (Cart, error) {
	customerID = strings.TrimSpace(customerID)
	if customerID == "" {
		return Cart{}, fmt.Errorf("%w: customer_id is required", ErrInvalidInput)
	}
	if !currencyPattern.MatchString(currency) {
		return Cart{}, fmt.Errorf("%w: currency must be an ISO 4217 code", ErrInvalidInput)
	}
	return Cart{
		ID:         id,
		CustomerID: customerID,
		Currency:   currency,
		Status:     StatusOpen,
		Items:      []Item{},
		Version:    1,
		CreatedAt:  now,
		UpdatedAt:  now,
	}, nil
}

func (c Cart) Total() int64 {
	var total int64
	for _, it := range c.Items {
		total += it.Subtotal()
	}
	return total
}

// AddItem adds a line or increments an existing one, taking the latest price.
func (c *Cart) AddItem(sku string, quantity int, unitPrice int64, now time.Time) error {
	if c.Status != StatusOpen {
		return ErrCartClosed
	}
	sku = strings.TrimSpace(sku)
	switch {
	case sku == "":
		return fmt.Errorf("%w: sku is required", ErrInvalidInput)
	case quantity < 1 || quantity > MaxQuantityPerLine:
		return fmt.Errorf("%w: quantity must be between 1 and %d", ErrInvalidInput, MaxQuantityPerLine)
	case unitPrice <= 0:
		return fmt.Errorf("%w: unit_price must be positive", ErrInvalidInput)
	}

	for i := range c.Items {
		if c.Items[i].SKU != sku {
			continue
		}
		if c.Items[i].Quantity+quantity > MaxQuantityPerLine {
			return fmt.Errorf("%w: quantity for %s would exceed %d", ErrInvalidInput, sku, MaxQuantityPerLine)
		}
		c.Items[i].Quantity += quantity
		c.Items[i].UnitPrice = unitPrice
		c.touch(now)
		return nil
	}

	c.Items = append(c.Items, Item{SKU: sku, Quantity: quantity, UnitPrice: unitPrice})
	c.touch(now)
	return nil
}

func (c *Cart) RemoveItem(sku string, now time.Time) error {
	if c.Status != StatusOpen {
		return ErrCartClosed
	}
	for i := range c.Items {
		if c.Items[i].SKU == sku {
			c.Items = append(c.Items[:i], c.Items[i+1:]...)
			c.touch(now)
			return nil
		}
	}
	return fmt.Errorf("%w: %s", ErrItemNotFound, sku)
}

// Checkout freezes the cart. It is the guard that prevents two orders from
// being created from the same cart.
func (c *Cart) Checkout(now time.Time) error {
	if c.Status != StatusOpen {
		return ErrCartClosed
	}
	if len(c.Items) == 0 {
		return ErrEmptyCart
	}
	c.Status = StatusCheckedOut
	c.touch(now)
	return nil
}

func (c *Cart) touch(now time.Time) {
	c.Version++
	c.UpdatedAt = now
}

func (c Cart) clone() Cart {
	out := c
	out.Items = append([]Item(nil), c.Items...)
	if out.Items == nil {
		out.Items = []Item{}
	}
	return out
}
