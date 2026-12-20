package events_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ananas53/kpo-hw/hw-4/internal/events"
)

type fakeOutbox struct {
	message   events.Message
	published bool
	failMark  bool
}

func (o *fakeOutbox) Pending(context.Context) (events.Message, bool, error) {
	return o.message, !o.published, nil
}

func (o *fakeOutbox) MarkPublished(context.Context, string) error {
	if o.failMark {
		return errors.New("database unavailable")
	}
	o.published = true
	return nil
}

type fakePublisher struct {
	fail bool
	sent []events.Message
}

func (p *fakePublisher) Publish(_ context.Context, message events.Message) error {
	if p.fail {
		return errors.New("broker unavailable")
	}
	p.sent = append(p.sent, message)
	return nil
}

func TestRelayRetriesWithSameEvent(t *testing.T) {
	ctx := context.Background()
	box := &fakeOutbox{message: events.Message{ID: "event-1", Key: "order-1"}}
	publisher := &fakePublisher{fail: true}
	relay := events.NewRelay(box, publisher)

	if _, err := relay.Step(ctx); err == nil || box.published {
		t.Fatal("failed publication marked as sent")
	}

	publisher.fail = false
	box.failMark = true
	if _, err := relay.Step(ctx); err == nil || box.published {
		t.Fatal("failed database update lost the pending event")
	}

	box.failMark = false
	if done, err := relay.Step(ctx); err != nil || !done || !box.published {
		t.Fatalf("retry failed: %v, %v", done, err)
	}

	if len(publisher.sent) != 2 || publisher.sent[0].ID != publisher.sent[1].ID {
		t.Fatalf("retry changed event identity: %+v", publisher.sent)
	}

	if done, err := relay.Step(ctx); err != nil || done {
		t.Fatalf("published event returned again: %v, %v", done, err)
	}
}
