package kafka

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ananas53/kpo-hw/hw-4/internal/events"
	"github.com/ananas53/kpo-hw/hw-4/internal/worker"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Consumer struct {
	brokers []string
	topic   string
	group   string
	handle  func(context.Context, []byte) error
}

func NewConsumer(brokers []string, topic, group string, handle func(context.Context, []byte) error) *Consumer {
	return &Consumer{brokers: brokers, topic: topic, group: group, handle: handle}
}

func (c *Consumer) Run(ctx context.Context) {
	for ctx.Err() == nil {
		err := c.consume(ctx)

		if ctx.Err() != nil {
			return
		}

		slog.Warn("consumer error", "topic", c.topic, "error", err)
		worker.Wait(ctx, time.Second)
	}
}

func (c *Consumer) consume(ctx context.Context) error {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(c.brokers...),
		kgo.ConsumeTopics(c.topic),
		kgo.ConsumerGroup(c.group),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
	)

	if err != nil {
		return err
	}

	defer client.Close()

	for ctx.Err() == nil {
		fetches := client.PollRecords(ctx, 1)
		err = c.process(ctx, client, fetches)
		client.AllowRebalance()

		if err != nil {
			// После сбоя начинаем с последнего сохранённого offset.
			return err
		}
	}

	return ctx.Err()
}

func (c *Consumer) process(ctx context.Context, client *kgo.Client, fetches kgo.Fetches) error {
	if err := fetches.Err(); err != nil {
		return err
	}

	for _, record := range fetches.Records() {
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := c.handle(attempt, record.Value)
		cancel()

		if errors.Is(err, events.ErrInvalidEvent) {
			slog.Warn("invalid event", "topic", record.Topic, "offset", record.Offset)
		} else if err != nil {
			return err
		}

		// Только после сохранения сообщения или применения результата фиксируем offset.
		commit, cancel := context.WithTimeout(ctx, 5*time.Second)
		err = client.CommitRecords(commit, record)
		cancel()

		if err != nil {
			return err
		}
	}

	return nil
}
