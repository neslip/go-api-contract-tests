# ADR 0001: Provider contract tests driven by OpenAPI

## Status
Accepted

## Context
`orders` depends on `carts` over HTTP. The two services are deployed
independently, and most integration incidents come from small, unannounced
contract changes: a renamed field, a new status code, an error code the
consumer does not handle.

Mocks in the consumer do not catch this: they encode what the consumer
*believes* the provider returns.

## Decision
The OpenAPI file in `api/carts.openapi.yaml` is the single source of truth.

1. **Provider tests** (`internal/contract`) send real HTTP requests to the carts
   service and validate every request and response against the spec with
   `kin-openapi`. Undocumented status codes fail (`IncludeResponseStatus`).
2. **Coverage of the contract**: the harness records every
   `(method, path, status)` it observes and fails if a documented response was
   never exercised. A spec cannot promise behavior that is not tested.
3. **Consumer tests** (`internal/orders`) stub every response the contract
   allows for the endpoints orders uses, plus a few it does not, and assert
   how each one is translated.
4. **Integration test** runs both real services over HTTP, including the
   concurrency guarantee: N concurrent orders for one cart produce exactly one
   order.
5. **Postman collection** provides the same journey as an executable smoke
   test for a deployed environment (run with newman in CI).

## Consequences
- Changing the provider's behavior requires changing the spec in the same PR,
  which makes contract changes visible in review.
- The consumer re-validates arithmetic (`subtotal`, `total`) instead of trusting
  the provider, and maps unexpected responses to `502 carts_contract_violation`.
- This is not a broker-based approach (like Pact). For two services in one
  repository, a shared spec plus strict validation is simpler and sufficient.
