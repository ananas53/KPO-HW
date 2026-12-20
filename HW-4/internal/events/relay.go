package events

import "context"

type Outbox interface {
	Pending(context.Context) (Message, bool, error)
	MarkPublished(context.Context, string) error
}

type Publisher interface {
	Publish(context.Context, Message) error
}

type Relay struct {
	outbox    Outbox
	publisher Publisher
}

func NewRelay(outbox Outbox, publisher Publisher) *Relay {
	return &Relay{outbox: outbox, publisher: publisher}
}

func (r *Relay) Step(ctx context.Context) (bool, error) {
	message, found, err := r.outbox.Pending(ctx)

	if err != nil || !found {
		return false, err
	}

	if err = r.publisher.Publish(ctx, message); err != nil {
		return false, err
	}

	// Если процесс остановится до отметки о публикации, сообщение отправится повторно.
	if err = r.outbox.MarkPublished(ctx, message.ID); err != nil {
		return false, err
	}

	return true, nil
}
