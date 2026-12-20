package main

import (
	"context"
	"time"

	"github.com/ananas53/kpo-hw/hw-4/internal/bootstrap"
	"github.com/ananas53/kpo-hw/hw-4/internal/events"
	"github.com/ananas53/kpo-hw/hw-4/internal/kafka"
	"github.com/ananas53/kpo-hw/hw-4/internal/payments"
	"github.com/ananas53/kpo-hw/hw-4/internal/postgres"
	"github.com/ananas53/kpo-hw/hw-4/internal/worker"
)

func main() {
	bootstrap.Main(run)
}

func run(ctx context.Context) error {
	startup, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	pool, err := postgres.Open(startup, bootstrap.Env("DATABASE_URL", "postgres://market:market@localhost:5432/payments?sslmode=disable"))

	if err != nil {
		return err
	}

	defer pool.Close()

	if err = postgres.InitPayments(startup, pool); err != nil {
		return err
	}

	brokers := bootstrap.Brokers()
	producer, err := kafka.NewProducer(brokers)

	if err != nil {
		return err
	}

	defer producer.Close()

	service := payments.New(postgres.NewPayments(pool))
	relay := events.NewRelay(postgres.NewOutbox(pool), producer)
	consumer := kafka.NewConsumer(brokers, events.RequestsTopic, "payments-service", service.AcceptRequest)

	return bootstrap.Serve(ctx, service.Handler(), consumer.Run,
		func(ctx context.Context) {
			worker.Run(ctx, "payments-inbox", service.ProcessRequest)
		},
		func(ctx context.Context) {
			worker.Run(ctx, "payments-outbox", relay.Step)
		})
}
