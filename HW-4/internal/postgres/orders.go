package postgres

import (
	"context"
	"errors"

	"github.com/ananas53/kpo-hw/hw-4/internal/domain"
	"github.com/ananas53/kpo-hw/hw-4/internal/events"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Orders struct {
	pool *pgxpool.Pool
}

func NewOrders(pool *pgxpool.Pool) *Orders {
	return &Orders{pool: pool}
}

func (r *Orders) Create(ctx context.Context, order domain.Order, event events.Message) error {
	tx, err := r.pool.Begin(ctx)

	if err != nil {
		return err
	}

	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO orders (id, user_id, amount, description, status)
		VALUES ($1, $2, $3, $4, $5)
	`, order.ID, order.UserID, order.Amount, order.Description, order.Status)

	if err != nil {
		return err
	}

	// Заказ и событие на оплату сохраняются вместе.
	if err = enqueue(ctx, tx, event); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func scanOrder(row pgx.Row) (domain.Order, error) {
	var order domain.Order

	err := row.Scan(&order.ID, &order.UserID, &order.Amount, &order.Description, &order.Status)

	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, domain.ErrNotFound
	}

	return order, err
}

func (r *Orders) Get(ctx context.Context, userID, id string) (domain.Order, error) {
	return scanOrder(r.pool.QueryRow(ctx, `
		SELECT id, user_id, amount, description, status
		FROM orders WHERE id = $1 AND user_id = $2
	`, id, userID))
}

func (r *Orders) List(ctx context.Context, userID string) ([]domain.Order, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, amount, description, status
		FROM orders WHERE user_id = $1 ORDER BY id
	`, userID)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	orders := make([]domain.Order, 0)

	for rows.Next() {
		order, err := scanOrder(rows)

		if err != nil {
			return nil, err
		}

		orders = append(orders, order)
	}

	return orders, rows.Err()
}

func (r *Orders) ApplyResult(ctx context.Context, result events.Result) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE orders SET status = $1
		WHERE id = $2 AND user_id = $3 AND amount = $4 AND status = 'NEW'
	`, result.Status, result.OrderID, result.UserID, result.Amount)

	if err != nil {
		return err
	}

	if tag.RowsAffected() == 1 {
		return nil
	}

	// Повтор уже применённого результата безопасен.
	order, err := r.Get(ctx, result.UserID, result.OrderID)

	if errors.Is(err, domain.ErrNotFound) {
		return events.ErrInvalidEvent
	}

	if err != nil {
		return err
	}

	if order.Amount != result.Amount || order.Status != result.Status {
		return events.ErrInvalidEvent
	}

	return nil
}
