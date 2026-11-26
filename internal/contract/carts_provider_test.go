package contract

import (
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/neslip/go-api-contract-tests/internal/carts"
	"github.com/neslip/go-api-contract-tests/internal/platform"
)

const cartsSpec = "../../api/carts.openapi.yaml"

func newCartsProvider() http.Handler {
	e := platform.NewEcho(slog.New(slog.NewTextHandler(io.Discard, nil)))
	carts.Register(e, carts.NewService())
	return e
}

func TestCartsProviderContract(t *testing.T) {
	h := newHarness(t, cartsSpec, newCartsProvider())

	newCart := func() string {
		res := h.do(http.MethodPost, "/carts", map[string]any{"customer_id": "cus_1", "currency": "PYG"})
		require.Equal(t, http.StatusCreated, res.Status)
		return res.str("id")
	}
	item := func(sku string, qty int, price int64) map[string]any {
		return map[string]any{"sku": sku, "quantity": qty, "unit_price": price}
	}

	t.Run("create cart", func(t *testing.T) {
		res := h.do(http.MethodPost, "/carts", map[string]any{"customer_id": "cus_1", "currency": "PYG"})
		assert.Equal(t, http.StatusCreated, res.Status)
		assert.Equal(t, "open", res.str("status"))
		assert.Empty(t, res.Body["items"])

		res = h.doInvalid(http.MethodPost, "/carts", `{"customer_id":`)
		assert.Equal(t, http.StatusBadRequest, res.Status)
		assert.Equal(t, "bad_request", res.errorCode())

		res = h.doInvalid(http.MethodPost, "/carts", map[string]any{"customer_id": "cus_1", "currency": "guarani"})
		assert.Equal(t, http.StatusUnprocessableEntity, res.Status)
		assert.Equal(t, "invalid_input", res.errorCode())
	})

	t.Run("get cart", func(t *testing.T) {
		id := newCart()
		res := h.do(http.MethodGet, "/carts/"+id, nil)
		assert.Equal(t, http.StatusOK, res.Status)
		assert.Equal(t, id, res.str("id"))

		res = h.do(http.MethodGet, "/carts/cart_missing", nil)
		assert.Equal(t, http.StatusNotFound, res.Status)
		assert.Equal(t, "cart_not_found", res.errorCode())
	})

	t.Run("add item", func(t *testing.T) {
		id := newCart()
		h.do(http.MethodPost, "/carts/"+id+"/items", item("SKU-1", 2, 1000))
		res := h.do(http.MethodPost, "/carts/"+id+"/items", item("SKU-2", 1, 500))
		assert.Equal(t, http.StatusOK, res.Status)
		assert.EqualValues(t, 2500, res.Body["total"])

		res = h.doInvalid(http.MethodPost, "/carts/"+id+"/items", `not json`)
		assert.Equal(t, http.StatusBadRequest, res.Status)

		res = h.doInvalid(http.MethodPost, "/carts/"+id+"/items", item("SKU-1", 0, 1000))
		assert.Equal(t, http.StatusUnprocessableEntity, res.Status)
		assert.Equal(t, "invalid_input", res.errorCode())

		res = h.do(http.MethodPost, "/carts/cart_missing/items", item("SKU-1", 1, 1000))
		assert.Equal(t, http.StatusNotFound, res.Status)
	})

	t.Run("remove item", func(t *testing.T) {
		id := newCart()
		h.do(http.MethodPost, "/carts/"+id+"/items", item("SKU-1", 1, 1000))

		res := h.do(http.MethodDelete, "/carts/"+id+"/items/SKU-404", nil)
		assert.Equal(t, http.StatusNotFound, res.Status)
		assert.Equal(t, "item_not_found", res.errorCode())

		res = h.do(http.MethodDelete, "/carts/"+id+"/items/SKU-1", nil)
		assert.Equal(t, http.StatusOK, res.Status)
		assert.EqualValues(t, 0, res.Body["total"])
	})

	t.Run("checkout", func(t *testing.T) {
		id := newCart()

		res := h.do(http.MethodPost, "/carts/"+id+"/checkout", nil)
		assert.Equal(t, http.StatusUnprocessableEntity, res.Status)
		assert.Equal(t, "empty_cart", res.errorCode())

		h.do(http.MethodPost, "/carts/"+id+"/items", item("SKU-1", 1, 1000))
		res = h.do(http.MethodPost, "/carts/"+id+"/checkout", nil)
		assert.Equal(t, http.StatusOK, res.Status)
		assert.Equal(t, "checked_out", res.str("status"))

		res = h.do(http.MethodPost, "/carts/"+id+"/checkout", nil)
		assert.Equal(t, http.StatusConflict, res.Status)
		assert.Equal(t, "cart_closed", res.errorCode())

		res = h.do(http.MethodPost, "/carts/"+id+"/items", item("SKU-2", 1, 1000))
		assert.Equal(t, http.StatusConflict, res.Status)

		res = h.do(http.MethodDelete, "/carts/"+id+"/items/SKU-1", nil)
		assert.Equal(t, http.StatusConflict, res.Status)

		res = h.do(http.MethodPost, "/carts/cart_missing/checkout", nil)
		assert.Equal(t, http.StatusNotFound, res.Status)
	})

	h.assertFullCoverage()
}
