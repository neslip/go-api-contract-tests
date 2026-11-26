package contract

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/neslip/go-api-contract-tests/internal/orders"
	"github.com/neslip/go-api-contract-tests/internal/platform"
)

type client struct {
	t    *testing.T
	base string
}

func (c client) call(method, path string, body any, headers map[string]string) (int, map[string]any) {
	c.t.Helper()
	var raw io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(c.t, err)
		raw = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, raw)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer func() { _ = resp.Body.Close() }()

	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func newOrdersServer(t *testing.T, cartsURL string) client {
	e := platform.NewEcho(slog.New(slog.NewTextHandler(io.Discard, nil)))
	orders.Register(e, orders.NewService(orders.NewHTTPCartsClient(cartsURL, 2*time.Second)))
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)
	return client{t: t, base: srv.URL}
}

func errCode(body map[string]any) string {
	errObj, _ := body["error"].(map[string]any)
	code, _ := errObj["code"].(string)
	return code
}

// TestCartsToOrders runs both real services over HTTP: orders consumes the
// carts contract exactly as it would in production.
func TestCartsToOrders(t *testing.T) {
	cartsSrv := httptest.NewServer(newCartsProvider())
	t.Cleanup(cartsSrv.Close)
	carts := client{t: t, base: cartsSrv.URL}
	ordersAPI := newOrdersServer(t, cartsSrv.URL)

	newFilledCart := func() string {
		status, cart := carts.call(http.MethodPost, "/carts", map[string]any{"customer_id": "cus_1", "currency": "PYG"}, nil)
		require.Equal(t, http.StatusCreated, status)
		id := cart["id"].(string)
		carts.call(http.MethodPost, "/carts/"+id+"/items", map[string]any{"sku": "SKU-1", "quantity": 2, "unit_price": 1000}, nil)
		carts.call(http.MethodPost, "/carts/"+id+"/items", map[string]any{"sku": "SKU-2", "quantity": 1, "unit_price": 500}, nil)
		return id
	}

	t.Run("creates an order and freezes the cart", func(t *testing.T) {
		cartID := newFilledCart()
		status, order := ordersAPI.call(http.MethodPost, "/orders", map[string]any{"cart_id": cartID}, nil)
		require.Equal(t, http.StatusCreated, status)
		assert.EqualValues(t, 2500, order["total"])
		assert.Equal(t, "pending_payment", order["status"])
		assert.Len(t, order["lines"], 2)

		_, cart := carts.call(http.MethodGet, "/carts/"+cartID, nil, nil)
		assert.Equal(t, "checked_out", cart["status"])

		status, body := ordersAPI.call(http.MethodPost, "/orders", map[string]any{"cart_id": cartID}, nil)
		assert.Equal(t, http.StatusConflict, status)
		assert.Equal(t, "cart_closed", errCode(body))

		status, fetched := ordersAPI.call(http.MethodGet, "/orders/"+order["id"].(string), nil, nil)
		assert.Equal(t, http.StatusOK, status)
		assert.Equal(t, order["id"], fetched["id"])
	})

	t.Run("idempotency key turns a retry into a replay", func(t *testing.T) {
		cartID := newFilledCart()
		headers := map[string]string{orders.HeaderIdempotencyKey: "retry-" + cartID}

		status, first := ordersAPI.call(http.MethodPost, "/orders", map[string]any{"cart_id": cartID}, headers)
		require.Equal(t, http.StatusCreated, status)
		status, replay := ordersAPI.call(http.MethodPost, "/orders", map[string]any{"cart_id": cartID}, headers)
		require.Equal(t, http.StatusOK, status)
		assert.Equal(t, first["id"], replay["id"])
	})

	t.Run("concurrent orders for the same cart: exactly one wins", func(t *testing.T) {
		cartID := newFilledCart()
		const n = 10
		statuses := make([]int, n)
		var wg sync.WaitGroup
		wg.Add(n)
		for i := range n {
			go func() {
				defer wg.Done()
				statuses[i], _ = ordersAPI.call(http.MethodPost, "/orders", map[string]any{"cart_id": cartID}, nil)
			}()
		}
		wg.Wait()

		created := 0
		for _, s := range statuses {
			if s == http.StatusCreated {
				created++
			} else {
				assert.Equal(t, http.StatusConflict, s)
			}
		}
		assert.Equal(t, 1, created)
	})

	t.Run("provider errors are translated", func(t *testing.T) {
		status, body := ordersAPI.call(http.MethodPost, "/orders", map[string]any{"cart_id": "cart_missing"}, nil)
		assert.Equal(t, http.StatusUnprocessableEntity, status)
		assert.Equal(t, "cart_not_found", errCode(body))

		_, empty := carts.call(http.MethodPost, "/carts", map[string]any{"customer_id": "cus_1", "currency": "PYG"}, nil)
		status, body = ordersAPI.call(http.MethodPost, "/orders", map[string]any{"cart_id": empty["id"]}, nil)
		assert.Equal(t, http.StatusUnprocessableEntity, status)
		assert.Equal(t, "empty_cart", errCode(body))

		status, _ = ordersAPI.call(http.MethodGet, "/orders/ord_missing", nil, nil)
		assert.Equal(t, http.StatusNotFound, status)
	})

	t.Run("carts down", func(t *testing.T) {
		down := httptest.NewServer(http.NotFoundHandler())
		down.Close()
		api := newOrdersServer(t, down.URL)
		status, body := api.call(http.MethodPost, "/orders", map[string]any{"cart_id": "cart_1"}, nil)
		assert.Equal(t, http.StatusServiceUnavailable, status)
		assert.Equal(t, "carts_unavailable", errCode(body))
	})
}
