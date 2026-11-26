package orders

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type CartsClient interface {
	Checkout(ctx context.Context, cartID string) (Cart, error)
}

// HTTPCartsClient maps the carts contract (status codes and error codes) to
// the consumer's errors. Anything not in the contract is a violation.
type HTTPCartsClient struct {
	baseURL string
	http    *http.Client
}

func NewHTTPCartsClient(baseURL string, timeout time.Duration) *HTTPCartsClient {
	return &HTTPCartsClient{baseURL: baseURL, http: &http.Client{Timeout: timeout}}
}

func (c *HTTPCartsClient) Checkout(ctx context.Context, cartID string) (Cart, error) {
	endpoint := c.baseURL + "/carts/" + url.PathEscape(cartID) + "/checkout"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return Cart{}, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return Cart{}, fmt.Errorf("%w: %v", ErrCartsUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Cart{}, fmt.Errorf("%w: reading body: %v", ErrCartsUnavailable, err)
	}

	switch {
	case resp.StatusCode == http.StatusOK:
		var cart Cart
		if err := json.Unmarshal(body, &cart); err != nil {
			return Cart{}, fmt.Errorf("%w: invalid JSON: %v", ErrCartContractViolation, err)
		}
		return cart, nil
	case resp.StatusCode == http.StatusNotFound:
		return Cart{}, ErrCartNotFound
	case resp.StatusCode == http.StatusConflict:
		return Cart{}, ErrCartClosed
	case resp.StatusCode == http.StatusUnprocessableEntity && errorCode(body) == "empty_cart":
		return Cart{}, ErrEmptyCart
	case resp.StatusCode >= 500:
		return Cart{}, fmt.Errorf("%w: status %d", ErrCartsUnavailable, resp.StatusCode)
	default:
		return Cart{}, fmt.Errorf("%w: unexpected status %d", ErrCartContractViolation, resp.StatusCode)
	}
}

func errorCode(body []byte) string {
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	return e.Error.Code
}
