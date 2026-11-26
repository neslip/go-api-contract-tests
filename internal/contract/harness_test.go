package contract

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/stretchr/testify/require"
)

// harness sends real HTTP requests to a provider and validates every
// exchange against an OpenAPI document. It also records which documented
// responses were observed, so the suite can fail on untested contract.
type harness struct {
	t      *testing.T
	srv    *httptest.Server
	doc    *openapi3.T
	router routers.Router

	mu       sync.Mutex
	observed map[string]bool
}

func newHarness(t *testing.T, specPath string, handler http.Handler) *harness {
	t.Helper()
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromFile(specPath)
	require.NoError(t, err)
	require.NoError(t, doc.Validate(context.Background()), "the contract itself must be valid OpenAPI")

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	doc.Servers = openapi3.Servers{{URL: srv.URL}}

	router, err := gorillamux.NewRouter(doc)
	require.NoError(t, err)

	return &harness{t: t, srv: srv, doc: doc, router: router, observed: map[string]bool{}}
}

type exchange struct {
	Status int
	Body   map[string]any
}

func (e exchange) str(key string) string {
	v, _ := e.Body[key].(string)
	return v
}

func (e exchange) errorCode() string {
	errObj, _ := e.Body["error"].(map[string]any)
	code, _ := errObj["code"].(string)
	return code
}

// do performs a request whose payload is valid per the contract. Both the
// request and the response are validated.
func (h *harness) do(method, path string, body any) exchange {
	h.t.Helper()
	return h.send(method, path, body, true)
}

// doInvalid performs a request that intentionally violates the request
// schema (to exercise 400/422). Only the response is validated.
func (h *harness) doInvalid(method, path string, body any) exchange {
	h.t.Helper()
	return h.send(method, path, body, false)
}

func (h *harness) send(method, path string, body any, validateRequest bool) exchange {
	h.t.Helper()
	ctx := context.Background()

	var raw []byte
	switch b := body.(type) {
	case nil:
	case string:
		raw = []byte(b)
	default:
		var err error
		raw, err = json.Marshal(b)
		require.NoError(h.t, err)
	}

	newReq := func() *http.Request {
		req, err := http.NewRequestWithContext(ctx, method, h.srv.URL+path, bytes.NewReader(raw))
		require.NoError(h.t, err)
		if raw != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req
	}

	validationReq := newReq()
	route, params, err := h.router.FindRoute(validationReq)
	require.NoError(h.t, err, "%s %s is not in the contract", method, path)

	input := &openapi3filter.RequestValidationInput{
		Request:    validationReq,
		PathParams: params,
		Route:      route,
		Options:    &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
	}
	if validateRequest {
		require.NoError(h.t, openapi3filter.ValidateRequest(ctx, input), "request violates the contract")
	}

	resp, err := http.DefaultClient.Do(newReq())
	require.NoError(h.t, err)
	defer func() { _ = resp.Body.Close() }()
	respBody, err := io.ReadAll(resp.Body)
	require.NoError(h.t, err)

	respInput := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: input,
		Status:                 resp.StatusCode,
		Header:                 resp.Header,
		Body:                   io.NopCloser(bytes.NewReader(respBody)),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	}
	require.NoError(h.t, openapi3filter.ValidateResponse(ctx, respInput),
		"response %d for %s %s violates the contract: %s", resp.StatusCode, method, path, respBody)

	h.mu.Lock()
	h.observed[key(route.Method, route.Path, resp.StatusCode)] = true
	h.mu.Unlock()

	var parsed map[string]any
	if len(respBody) > 0 {
		require.NoError(h.t, json.Unmarshal(respBody, &parsed))
	}
	return exchange{Status: resp.StatusCode, Body: parsed}
}

// assertFullCoverage fails if any documented (operation, status) pair was
// never observed during the test.
func (h *harness) assertFullCoverage() {
	h.t.Helper()
	var missing []string
	for path, item := range h.doc.Paths.Map() {
		for method, op := range item.Operations() {
			for status := range op.Responses.Map() {
				if status == "default" {
					continue
				}
				var code int
				_, _ = fmt.Sscanf(status, "%d", &code)
				if !h.observed[key(method, path, code)] {
					missing = append(missing, fmt.Sprintf("%s %s -> %s", method, path, status))
				}
			}
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		h.t.Errorf("documented responses never exercised:\n  %s", strings.Join(missing, "\n  "))
	}
}

func key(method, path string, status int) string {
	return fmt.Sprintf("%s %s %d", strings.ToUpper(method), path, status)
}
