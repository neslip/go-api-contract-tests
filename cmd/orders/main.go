package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/neslip/go-api-contract-tests/internal/orders"
	"github.com/neslip/go-api-contract-tests/internal/platform"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "orders")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cartsClient := orders.NewHTTPCartsClient(platform.EnvOr("CARTS_URL", "http://localhost:8081"), 3*time.Second)

	e := platform.NewEcho(logger)
	orders.Register(e, orders.NewService(cartsClient))

	if err := platform.Run(ctx, e, ":"+platform.EnvOr("PORT", "8082"), logger); err != nil {
		logger.Error("server failed", "err", err)
		os.Exit(1)
	}
}
