package main

import (
	"context"

	"github.com/ananas53/kpo-hw/hw-4/internal/bootstrap"
	"github.com/ananas53/kpo-hw/hw-4/internal/gateway"
)

func main() {
	bootstrap.Main(run)
}

func run(ctx context.Context) error {
	handler, err := gateway.New(
		bootstrap.Env("ORDERS_URL", "http://localhost:8081"),
		bootstrap.Env("PAYMENTS_URL", "http://localhost:8082"),
	)

	if err != nil {
		return err
	}

	return bootstrap.Serve(ctx, handler)
}
