.PHONY: run-carts run-orders test test-contract cover lint build docker-up docker-down newman

run-carts:
	go run ./cmd/carts

run-orders:
	CARTS_URL=http://localhost:8081 go run ./cmd/orders

test:
	go test -race ./...

test-contract:
	go test -race -count=1 -v ./internal/contract/...

cover:
	go test -race -coverprofile=coverage.out -coverpkg=./internal/... ./...
	go tool cover -func=coverage.out

lint:
	golangci-lint run

build:
	CGO_ENABLED=0 go build -trimpath -o bin/ ./cmd/...

docker-up:
	docker compose up --build

docker-down:
	docker compose down

# Runs the Postman collection against the services started with `make docker-up`.
newman:
	docker run --rm --add-host=host.docker.internal:host-gateway \
		-v "$(CURDIR)/postman:/etc/newman" postman/newman:6-alpine \
		run contract-tests.postman_collection.json -e local.postman_environment.json \
		--env-var cartsUrl=http://host.docker.internal:8081 \
		--env-var ordersUrl=http://host.docker.internal:8082
