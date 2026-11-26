package carts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// Service owns an in-memory set of carts. Every mutation runs under a lock,
// so concurrent checkouts of the same cart cannot both succeed.
type Service struct {
	mu    sync.Mutex
	carts map[string]Cart
	now   func() time.Time
	newID func() string
}

func NewService() *Service {
	return &Service{
		carts: make(map[string]Cart),
		now:   func() time.Time { return time.Now().UTC() },
		newID: func() string { return "cart_" + randomHex(8) },
	}
}

func (s *Service) Create(_ context.Context, customerID, currency string) (Cart, error) {
	c, err := NewCart(s.newID(), customerID, currency, s.now())
	if err != nil {
		return Cart{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.carts[c.ID] = c
	return c.clone(), nil
}

func (s *Service) Get(_ context.Context, id string) (Cart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.carts[id]
	if !ok {
		return Cart{}, ErrCartNotFound
	}
	return c.clone(), nil
}

func (s *Service) AddItem(_ context.Context, id, sku string, quantity int, unitPrice int64) (Cart, error) {
	return s.update(id, func(c *Cart) error { return c.AddItem(sku, quantity, unitPrice, s.now()) })
}

func (s *Service) RemoveItem(_ context.Context, id, sku string) (Cart, error) {
	return s.update(id, func(c *Cart) error { return c.RemoveItem(sku, s.now()) })
}

func (s *Service) Checkout(_ context.Context, id string) (Cart, error) {
	return s.update(id, func(c *Cart) error { return c.Checkout(s.now()) })
}

func (s *Service) update(id string, fn func(*Cart) error) (Cart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.carts[id]
	if !ok {
		return Cart{}, ErrCartNotFound
	}
	next := current.clone()
	if err := fn(&next); err != nil {
		return Cart{}, err
	}
	s.carts[id] = next
	return next.clone(), nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
