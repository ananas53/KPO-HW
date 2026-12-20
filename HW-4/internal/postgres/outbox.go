package postgres

import (
	"context"
	"errors"

	"github.com/ananas53/kpo-hw/hw-4/internal/events"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Outbox struct {
	pool *pgxpool.Pool
}

func NewOutbox(pool *pgxpool.Pool) *Outbox {
	return &Outbox{pool: pool}
}

func enqueue(ctx context.Context, tx pgx.Tx, event events.Message) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO outbox (event_id, topic, message_key, payload)
		VALUES ($1, $2, $3, $4)
	`, event.ID, event.Topic, event.Key, event.Value)

	return err
}

func (o *Outbox) Pending(ctx context.Context) (events.Message, bool, error) {
	var message events.Message

	err := o.pool.QueryRow(ctx, `
		SELECT event_id, topic, message_key, payload
		FROM outbox
		WHERE published_at IS NULL
		ORDER BY created_at, event_id
		LIMIT 1
	`).Scan(&message.ID, &message.Topic, &message.Key, &message.Value)

	if errors.Is(err, pgx.ErrNoRows) {
		return events.Message{}, false, nil
	}

	return message, err == nil, err
}

func (o *Outbox) MarkPublished(ctx context.Context, id string) error {
	_, err := o.pool.Exec(ctx, `
		UPDATE outbox SET published_at = now()
		WHERE event_id = $1 AND published_at IS NULL
	`, id)

	return err
}
