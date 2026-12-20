package domain_test

import (
	"testing"

	"github.com/ananas53/kpo-hw/hw-4/internal/domain"
)

func TestNewOrder(t *testing.T) {
	order, err := domain.NewOrder("anna", 1500, "Книга")
	if err != nil || !domain.ValidID(order.ID) || order.Status != domain.New {
		t.Fatalf("new order: %+v, %v", order, err)
	}

	for _, tc := range []struct {
		user        string
		amount      int64
		description string
	}{
		{"", 1, "Книга"},
		{"bad\xff", 1, "Книга"},
		{"two users", 1, "Книга"},
		{"anna", 0, "Книга"},
		{"anna", -1, "Книга"},
		{"anna", 1, ""},
		{"anna", 1, "bad\xff"},
	} {
		if _, err := domain.NewOrder(tc.user, tc.amount, tc.description); err == nil {
			t.Fatalf("accepted invalid order: %+v", tc)
		}
	}
}
