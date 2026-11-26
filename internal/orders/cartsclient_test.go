package orders

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Consumer-side tests: a stub provider returns each response the contract
// allows for POST /carts/{id}/checkout, plus a few it does not.
func TestCheckoutResponseMapping(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr error
	}{
		{"ok", 200, `{"id":"cart_1","customer_id":"cus_1","currency":"PYG","status":"checked_out","items":[{"sku":"A","quantity":2,"unit_price":10,"subtotal":20}],"total":20}`, nil},
		{"not found", 404, `{"error":{"code":"cart_not_found","message":"x"}}`, ErrCartNotFound},
		{"closed", 409, `{"error":{"code":"cart_closed","message":"x"}}`, ErrCartClosed},
		{"empty", 422, `{"error":{"code":"empty_cart","message":"x"}}`, ErrEmptyCart},
		{"server error", 503, ``, ErrCartsUnavailable},
		{"undocumented 422 code", 422, `{"error":{"code":"something_new","message":"x"}}`, ErrCartContractViolation},
		{"undocumented status", 418, ``, ErrCartContractViolation},
		{"broken JSON", 200, `{"id":`, ErrCartContractViolation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/carts/cart_1/checkout", r.URL.Path)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			cart, err := NewHTTPCartsClient(srv.URL, time.Second).Checkout(context.Background(), "cart_1")
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, int64(20), cart.Total)
			assert.Len(t, cart.Items, 1)
		})
	}
}

func TestCheckoutNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	_, err := NewHTTPCartsClient(srv.URL, time.Second).Checkout(context.Background(), "cart_1")
	assert.ErrorIs(t, err, ErrCartsUnavailable)
}
