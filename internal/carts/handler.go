package carts

import (
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/neslip/go-api-contract-tests/internal/platform"
)

func Register(e *echo.Echo, svc *Service) {
	h := &handler{svc: svc}
	e.POST("/carts", h.create)
	e.GET("/carts/:id", h.get)
	e.POST("/carts/:id/items", h.addItem)
	e.DELETE("/carts/:id/items/:sku", h.removeItem)
	e.POST("/carts/:id/checkout", h.checkout)
}

type handler struct {
	svc *Service
}

type createCartRequest struct {
	CustomerID string `json:"customer_id"`
	Currency   string `json:"currency"`
}

type addItemRequest struct {
	SKU       string `json:"sku"`
	Quantity  int    `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
}

type CartResponse struct {
	ID         string         `json:"id"`
	CustomerID string         `json:"customer_id"`
	Currency   string         `json:"currency"`
	Status     string         `json:"status"`
	Items      []ItemResponse `json:"items"`
	Total      int64          `json:"total"`
	Version    int            `json:"version"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

type ItemResponse struct {
	SKU       string `json:"sku"`
	Quantity  int    `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
	Subtotal  int64  `json:"subtotal"`
}

func (h *handler) create(c echo.Context) error {
	var req createCartRequest
	if err := c.Bind(&req); err != nil {
		return badRequest(c)
	}
	cart, err := h.svc.Create(c.Request().Context(), req.CustomerID, req.Currency)
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusCreated, toResponse(cart))
}

func (h *handler) get(c echo.Context) error {
	cart, err := h.svc.Get(c.Request().Context(), c.Param("id"))
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusOK, toResponse(cart))
}

func (h *handler) addItem(c echo.Context) error {
	var req addItemRequest
	if err := c.Bind(&req); err != nil {
		return badRequest(c)
	}
	cart, err := h.svc.AddItem(c.Request().Context(), c.Param("id"), req.SKU, req.Quantity, req.UnitPrice)
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusOK, toResponse(cart))
}

func (h *handler) removeItem(c echo.Context) error {
	cart, err := h.svc.RemoveItem(c.Request().Context(), c.Param("id"), c.Param("sku"))
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusOK, toResponse(cart))
}

func (h *handler) checkout(c echo.Context) error {
	cart, err := h.svc.Checkout(c.Request().Context(), c.Param("id"))
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusOK, toResponse(cart))
}

func toResponse(c Cart) CartResponse {
	items := make([]ItemResponse, 0, len(c.Items))
	for _, it := range c.Items {
		items = append(items, ItemResponse{SKU: it.SKU, Quantity: it.Quantity, UnitPrice: it.UnitPrice, Subtotal: it.Subtotal()})
	}
	return CartResponse{
		ID:         c.ID,
		CustomerID: c.CustomerID,
		Currency:   c.Currency,
		Status:     string(c.Status),
		Items:      items,
		Total:      c.Total(),
		Version:    c.Version,
		CreatedAt:  c.CreatedAt,
		UpdatedAt:  c.UpdatedAt,
	}
}

func badRequest(c echo.Context) error {
	return platform.JSONError(c, http.StatusBadRequest, "bad_request", "malformed JSON body")
}

func writeError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, ErrInvalidInput):
		return platform.JSONError(c, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	case errors.Is(err, ErrEmptyCart):
		return platform.JSONError(c, http.StatusUnprocessableEntity, "empty_cart", err.Error())
	case errors.Is(err, ErrCartNotFound):
		return platform.JSONError(c, http.StatusNotFound, "cart_not_found", err.Error())
	case errors.Is(err, ErrItemNotFound):
		return platform.JSONError(c, http.StatusNotFound, "item_not_found", err.Error())
	case errors.Is(err, ErrCartClosed):
		return platform.JSONError(c, http.StatusConflict, "cart_closed", err.Error())
	default:
		c.Logger().Error(err)
		return platform.JSONError(c, http.StatusInternalServerError, "internal", "internal error")
	}
}
