package postgres

import (
	"context"
	"errors"

	"github.com/ananas53/kpo-hw/hw-4/internal/domain"
	"github.com/ananas53/kpo-hw/hw-4/internal/events"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const numericValueOutOfRange = "22003"

type Payments struct {
	pool *pgxpool.Pool
}

func NewPayments(pool *pgxpool.Pool) *Payments {
	return &Payments{pool: pool}
}

func scanAccount(row pgx.Row) (domain.Account, error) {
	var account domain.Account

	err := row.Scan(&account.UserID, &account.Balance)

	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Account{}, domain.ErrNotFound
	}

	return account, err
}

func (r *Payments) Create(ctx context.Context, userID string) (domain.Account, error) {
	account, err := scanAccount(r.pool.QueryRow(ctx, `
		INSERT INTO accounts (user_id) VALUES ($1)
		ON CONFLICT (user_id) DO NOTHING
		RETURNING user_id, balance
	`, userID))

	if errors.Is(err, domain.ErrNotFound) {
		return domain.Account{}, domain.ErrAccountExists
	}

	return account, err
}

func (r *Payments) Get(ctx context.Context, userID string) (domain.Account, error) {
	return scanAccount(r.pool.QueryRow(ctx, `
		SELECT user_id, balance FROM accounts WHERE user_id = $1
	`, userID))
}

func (r *Payments) TopUp(ctx context.Context, userID string, amount int64) (domain.Account, error) {
	account, err := scanAccount(r.pool.QueryRow(ctx, `
		UPDATE accounts SET balance = balance + $2
		WHERE user_id = $1
		RETURNING user_id, balance
	`, userID, amount))

	var databaseError *pgconn.PgError

	if errors.As(err, &databaseError) && databaseError.Code == numericValueOutOfRange {
		return domain.Account{}, domain.ErrBalanceOverflow
	}

	return account, err
}

func (r *Payments) SaveRequest(ctx context.Context, request events.Request) error {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO inbox (event_id, order_id, user_id, amount)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT DO NOTHING
	`, request.EventID, request.OrderID, request.UserID, request.Amount)

	if err != nil {
		return err
	}

	if tag.RowsAffected() == 1 {
		return nil
	}

	var samePayment bool
	err = r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM inbox WHERE order_id = $1 AND user_id = $2 AND amount = $3
		) AND NOT EXISTS (
			SELECT 1 FROM inbox WHERE event_id = $4 AND order_id <> $1
		)
	`, request.OrderID, request.UserID, request.Amount, request.EventID).Scan(&samePayment)

	if err != nil {
		return err
	}

	if !samePayment {
		return events.ErrInvalidEvent
	}

	return nil
}

func (r *Payments) ProcessRequest(ctx context.Context) (bool, error) {
	tx, err := r.pool.Begin(ctx)

	if err != nil {
		return false, err
	}

	defer tx.Rollback(ctx)

	var request events.Request
	err = tx.QueryRow(ctx, `
		SELECT event_id, order_id, user_id, amount
		FROM inbox
		WHERE processed_at IS NULL
		ORDER BY received_at, event_id
		LIMIT 1 FOR UPDATE SKIP LOCKED
	`).Scan(&request.EventID, &request.OrderID, &request.UserID, &request.Amount)

	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	// Условие проверяется в той же операции, что и изменение баланса.
	tag, err := tx.Exec(ctx, `
		UPDATE accounts SET balance = balance - $2
		WHERE user_id = $1 AND balance >= $2
	`, request.UserID, request.Amount)

	if err != nil {
		return false, err
	}

	status := domain.Cancelled

	if tag.RowsAffected() == 1 {
		status = domain.Finished
	}

	event, err := events.PaymentResult(request, status)

	if err != nil {
		return false, err
	}

	if err = enqueue(ctx, tx, event); err != nil {
		return false, err
	}

	_, err = tx.Exec(ctx, `
		UPDATE inbox SET processed_at = now(), result_status = $2
		WHERE event_id = $1
	`, request.EventID, status)

	if err != nil {
		return false, err
	}

	// Списание, результат и исходящее событие фиксируются атомарно.
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}

	return true, nil
}
