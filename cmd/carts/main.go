package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/neslip/go-api-contract-tests/internal/carts"
	"github.com/neslip/go-api-contract-tests/internal/platform"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "carts")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	e := platform.NewEcho(logger)
	carts.Register(e, carts.NewService())

	if err := platform.Run(ctx, e, ":"+platform.EnvOr("PORT", "8081"), logger); err != nil {
		logger.Error("server failed", "err", err)
		os.Exit(1)
	}
}
