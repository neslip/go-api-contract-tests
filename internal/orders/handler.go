package orders

import (
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/neslip/go-api-contract-tests/internal/platform"
)

const HeaderIdempotencyKey = "Idempotency-Key"

func Register(e *echo.Echo, svc *Service) {
	h := &handler{svc: svc}
	e.POST("/orders", h.create)
	e.GET("/orders/:id", h.get)
}

type handler struct {
	svc *Service
}

type createOrderRequest struct {
	CartID string `json:"cart_id"`
}

type OrderResponse struct {
	ID         string         `json:"id"`
	CartID     string         `json:"cart_id"`
	CustomerID string         `json:"customer_id"`
	Currency   string         `json:"currency"`
	Status     string         `json:"status"`
	Lines      []LineResponse `json:"lines"`
	Total      int64          `json:"total"`
	CreatedAt  time.Time      `json:"created_at"`
}

type LineResponse struct {
	SKU       string `json:"sku"`
	Quantity  int    `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
	Subtotal  int64  `json:"subtotal"`
}

func (h *handler) create(c echo.Context) error {
	var req createOrderRequest
	if err := c.Bind(&req); err != nil {
		return platform.JSONError(c, http.StatusBadRequest, "bad_request", "malformed JSON body")
	}
	order, created, err := h.svc.Create(c.Request().Context(), req.CartID, c.Request().Header.Get(HeaderIdempotencyKey))
	if err != nil {
		return writeError(c, err)
	}
	status := http.StatusCreated
	if !created {
		status = http.StatusOK
	}
	return c.JSON(status, toResponse(order))
}

func (h *handler) get(c echo.Context) error {
	order, err := h.svc.Get(c.Request().Context(), c.Param("id"))
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusOK, toResponse(order))
}

func toResponse(o Order) OrderResponse {
	lines := make([]LineResponse, 0, len(o.Lines))
	for _, l := range o.Lines {
		lines = append(lines, LineResponse(l))
	}
	return OrderResponse{
		ID:         o.ID,
		CartID:     o.CartID,
		CustomerID: o.CustomerID,
		Currency:   o.Currency,
		Status:     string(o.Status),
		Lines:      lines,
		Total:      o.Total,
		CreatedAt:  o.CreatedAt,
	}
}

func writeError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, ErrInvalidInput):
		return platform.JSONError(c, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	case errors.Is(err, ErrCartNotFound):
		return platform.JSONError(c, http.StatusUnprocessableEntity, "cart_not_found", err.Error())
	case errors.Is(err, ErrEmptyCart):
		return platform.JSONError(c, http.StatusUnprocessableEntity, "empty_cart", err.Error())
	case errors.Is(err, ErrIdempotencyKeyReused):
		return platform.JSONError(c, http.StatusUnprocessableEntity, "idempotency_key_reused", err.Error())
	case errors.Is(err, ErrCartClosed):
		return platform.JSONError(c, http.StatusConflict, "cart_closed", err.Error())
	case errors.Is(err, ErrOrderNotFound):
		return platform.JSONError(c, http.StatusNotFound, "order_not_found", err.Error())
	case errors.Is(err, ErrCartsUnavailable):
		return platform.JSONError(c, http.StatusServiceUnavailable, "carts_unavailable", "carts service unavailable, retry later")
	case errors.Is(err, ErrCartContractViolation):
		c.Logger().Error(err)
		return platform.JSONError(c, http.StatusBadGateway, "carts_contract_violation", "unexpected response from carts")
	default:
		c.Logger().Error(err)
		return platform.JSONError(c, http.StatusInternalServerError, "internal", "internal error")
	}
}
