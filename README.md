# go-api-contract-tests

[![ci](https://github.com/neslip/go-api-contract-tests/actions/workflows/ci.yml/badge.svg)](https://github.com/neslip/go-api-contract-tests/actions/workflows/ci.yml)

Two small Go services built with Echo, `carts` (provider) and `orders`
(consumer), and the test layers that keep their HTTP contract honest:
OpenAPI-validated provider tests with **contract coverage**, consumer tests
against every documented response, a real two-service integration test, and a
Postman collection run with newman in CI.

All data is synthetic. This is an original reference implementation, not code
extracted from any company project.

## Architecture

```mermaid
flowchart LR
    Client -->|"POST /orders + Idempotency-Key"| Orders
    Orders -->|"POST /carts/{id}/checkout"| Carts
    Spec["api/carts.openapi.yaml"] -.->|validates| ProviderTests[Provider contract tests]
    ProviderTests -->|real HTTP| Carts
    ConsumerTests[Consumer tests] -->|stubbed responses| Orders
    Integration[Integration test] -->|real HTTP| Orders
```

- `carts`: create carts, add or remove items, and **check out at most once**.
  Checkout is the guard that prevents two orders from one cart.
- `orders`: creates an order from a cart by calling checkout. Supports
  `Idempotency-Key`, so a client retry returns the original order (`200`)
  instead of `409 cart_closed`.

## Test layers

| Layer | Where | What it proves |
|---|---|---|
| Domain unit tests | `internal/carts`, `internal/orders` | Business rules, limits, idempotency, concurrent requests with one key |
| Provider contract | `internal/contract/carts_provider_test.go` | Every real request and response matches the OpenAPI spec; undocumented statuses fail; **every documented status is exercised** |
| Consumer contract | `internal/orders/cartsclient_test.go` | Each response carts may return is mapped correctly; unknown responses become `502 carts_contract_violation` |
| Integration | `internal/contract/carts_orders_integration_test.go` | Both services over HTTP; 10 concurrent orders for one cart produce exactly one |
| Smoke / E2E | `postman/` + newman in CI | The same journey against running containers |

The contract coverage check is the interesting part: if someone documents a
new response in the spec without a test that triggers it, CI fails with

```
documented responses never exercised:
  GET /carts/{id} -> 500
```

See [ADR 0001](docs/adr/0001-contract-tests-with-openapi.md) for the reasoning.

## Run

```bash
make test             # all Go tests with -race
make test-contract    # contract + integration tests, verbose
make docker-up        # carts on :8081, orders on :8082
make newman           # Postman collection against the running services
```

Without Docker:

```bash
make run-carts        # terminal 1
make run-orders       # terminal 2
```

## Try it

```bash
CART=$(curl -s localhost:8081/carts -H 'content-type: application/json' \
  -d '{"customer_id":"cus_1","currency":"PYG"}' | jq -r .id)

curl -s localhost:8081/carts/$CART/items -H 'content-type: application/json' \
  -d '{"sku":"SKU-1","quantity":2,"unit_price":1000}'

curl -s localhost:8082/orders -H 'content-type: application/json' \
  -H "Idempotency-Key: order-$CART" -d "{\"cart_id\":\"$CART\"}"
```

## Layout

```
cmd/carts, cmd/orders     Service entrypoints
internal/carts            Provider: domain, service, Echo handlers
internal/orders           Consumer: domain, carts HTTP client, service, handlers
internal/contract         OpenAPI harness, provider and integration tests
internal/platform         Shared Echo bootstrap and error envelope
api/                      OpenAPI contracts
postman/                  Collection and environment for newman
```

## License

MIT, see [LICENSE](LICENSE).
