package postgres

import (
	"context"
	_ "embed"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed orders.sql
var ordersSchema string

//go:embed payments.sql
var paymentsSchema string

//go:embed outbox.sql
var outboxSchema string

func Open(ctx context.Context, address string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, address)

	if err != nil {
		return nil, err
	}

	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	return pool, nil
}

func InitOrders(ctx context.Context, pool *pgxpool.Pool) error {
	return initSchema(ctx, pool, ordersSchema)
}

func InitPayments(ctx context.Context, pool *pgxpool.Pool) error {
	return initSchema(ctx, pool, paymentsSchema)
}

func initSchema(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	tx, err := pool.Begin(ctx)

	if err != nil {
		return err
	}

	defer tx.Rollback(ctx)

	if _, err = tx.Exec(ctx, schema); err != nil {
		return err
	}

	if _, err = tx.Exec(ctx, outboxSchema); err != nil {
		return err
	}

	return tx.Commit(ctx)
}
