package orders

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

type Service struct {
	carts CartsClient
	now   func() time.Time
	newID func() string

	mu     sync.RWMutex
	orders map[string]Order
	byKey  map[string]string

	keyLocks keyedMutex
}

func NewService(carts CartsClient) *Service {
	return &Service{
		carts:    carts,
		now:      func() time.Time { return time.Now().UTC() },
		newID:    func() string { return "ord_" + randomHex(8) },
		orders:   make(map[string]Order),
		byKey:    make(map[string]string),
		keyLocks: keyedMutex{locks: make(map[string]*sync.Mutex)},
	}
}

// Create checks out the cart and stores the order. With an idempotency key,
// a retried request returns the original order (created=false) instead of
// failing with cart_closed.
func (s *Service) Create(ctx context.Context, cartID, idempotencyKey string) (order Order, created bool, err error) {
	cartID = strings.TrimSpace(cartID)
	if cartID == "" {
		return Order{}, false, fmt.Errorf("%w: cart_id is required", ErrInvalidInput)
	}

	if idempotencyKey != "" {
		unlock := s.keyLocks.lock(idempotencyKey)
		defer unlock()
		if existing, ok := s.byIdempotencyKey(idempotencyKey); ok {
			if existing.CartID != cartID {
				return Order{}, false, ErrIdempotencyKeyReused
			}
			return existing, false, nil
		}
	}

	cart, err := s.carts.Checkout(ctx, cartID)
	if err != nil {
		return Order{}, false, err
	}
	order, err = FromCart(s.newID(), cart, s.now())
	if err != nil {
		return Order{}, false, err
	}

	s.mu.Lock()
	s.orders[order.ID] = order
	if idempotencyKey != "" {
		s.byKey[idempotencyKey] = order.ID
	}
	s.mu.Unlock()
	return order, true, nil
}

func (s *Service) Get(_ context.Context, id string) (Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.orders[id]
	if !ok {
		return Order{}, ErrOrderNotFound
	}
	return o, nil
}

func (s *Service) byIdempotencyKey(key string) (Order, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.byKey[key]
	if !ok {
		return Order{}, false
	}
	return s.orders[id], true
}

type keyedMutex struct {
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func (k *keyedMutex) lock(key string) func() {
	k.mu.Lock()
	l, ok := k.locks[key]
	if !ok {
		l = &sync.Mutex{}
		k.locks[key] = l
	}
	k.mu.Unlock()
	l.Lock()
	return l.Unlock
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
