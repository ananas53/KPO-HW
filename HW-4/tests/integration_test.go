package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ananas53/kpo-hw/hw-4/internal/domain"
	"github.com/ananas53/kpo-hw/hw-4/internal/events"
	"github.com/ananas53/kpo-hw/hw-4/internal/kafka"
)

type client struct {
	base string
	http *http.Client
}

func integrationClient(t *testing.T) client {
	t.Helper()
	base := os.Getenv("MARKET_API")

	if base == "" {
		t.Skip("MARKET_API is required for integration tests")
	}

	return client{base: base, http: &http.Client{Timeout: 10 * time.Second}}
}

func uniqueUser(t *testing.T) string {
	t.Helper()
	order, err := domain.NewOrder("test", 1, "test")
	if err != nil {
		t.Fatal(err)
	}
	return "test-" + order.ID
}

func (c client) request(method, path, user string, body any) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("X-User-ID", user)
	req.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	return response.StatusCode, data, err
}

func (c client) check(t *testing.T, status int, method, path, user string, body, dest any) {
	t.Helper()
	got, data, err := c.request(method, path, user, body)
	if err != nil || got != status {
		t.Fatalf("%s %s: HTTP %d want %d, %s, error %v", method, path, got, status, data, err)
	}
	if dest != nil {
		if err := json.Unmarshal(data, dest); err != nil {
			t.Fatal(err)
		}
	}
}

func (c client) order(t *testing.T, user string, amount int64) domain.Order {
	t.Helper()
	var order domain.Order
	c.check(t, 201, "POST", "/orders", user, map[string]any{"amount": amount, "description": "Книга"}, &order)
	if order.Status != domain.New || !domain.ValidID(order.ID) || order.UserID != user || order.Amount != amount {
		t.Fatalf("invalid created order: %+v", order)
	}
	return order
}

func (c client) waitOrder(t *testing.T, order domain.Order) domain.Order {
	t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		var result domain.Order
		c.check(t, 200, "GET", "/orders/"+order.ID, order.UserID, nil, &result)
		if result.Status.Final() {
			return result
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("order did not finish: %s", order.ID)
	return domain.Order{}
}

func (c client) balance(t *testing.T, user string) int64 {
	t.Helper()
	var account domain.Account
	c.check(t, 200, "GET", "/accounts/balance", user, nil, &account)
	if account.UserID != user {
		t.Fatalf("invalid account: %+v", account)
	}
	return account.Balance
}

func publish(t *testing.T, p *kafka.Producer, message events.Message) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := p.Publish(ctx, message); err != nil {
		t.Fatal(err)
	}
}

func repeatRequest(t *testing.T, p *kafka.Producer, order domain.Order) {
	t.Helper()
	message, err := events.PaymentRequest(order)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, p, message)
	var request events.Request
	if err := json.Unmarshal(message.Value, &request); err != nil {
		t.Fatal(err)
	}
	request.EventID += ":duplicate"
	message.ID = request.EventID
	message.Value, err = json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, p, message)
}

func TestOrderFlowAndDuplicateEvents(t *testing.T) {
	c := integrationClient(t)
	user := uniqueUser(t)
	other := uniqueUser(t)
	c.check(t, 400, "POST", "/accounts", "", nil, nil)
	c.check(t, 404, "GET", "/accounts/balance", user, nil, nil)
	c.check(t, 201, "POST", "/accounts", user, nil, nil)
	c.check(t, 409, "POST", "/accounts", user, nil, nil)
	c.check(t, 400, "POST", "/accounts/top-up", user, map[string]int64{"amount": -1}, nil)
	c.check(t, 200, "POST", "/accounts/top-up", user, map[string]int64{"amount": 5000}, nil)
	c.check(t, 400, "POST", "/orders", user, map[string]any{"amount": 0, "description": "test"}, nil)
	if c.balance(t, user) != 5000 {
		t.Fatal("incorrect initial balance")
	}
	var empty []domain.Order
	c.check(t, 200, "GET", "/orders", user, nil, &empty)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected empty array: %+v", empty)
	}
	order := c.order(t, user, 2000)
	if got := c.waitOrder(t, order); got.Status != domain.Finished {
		t.Fatalf("expected paid order: %+v", got)
	}
	c.check(t, 404, "GET", "/orders/"+order.ID, other, nil, nil)
	c.check(t, 400, "GET", "/orders/invalid", user, nil, nil)

	brokers := os.Getenv("KAFKA_BROKERS")
	if brokers == "" {
		t.Fatal("KAFKA_BROKERS is required")
	}
	producer, err := kafka.NewProducer(strings.Split(brokers, ","))
	if err != nil {
		t.Fatal(err)
	}
	defer producer.Close()

	repeatRequest(t, producer, order)
	result, err := events.PaymentResult(events.Request{
		OrderID: order.ID, UserID: user, Amount: order.Amount,
	}, domain.Finished)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, producer, result)

	// Один раздел топика: следующий завершённый заказ служит проверкой обработки предыдущих событий.
	if got := c.waitOrder(t, c.order(t, user, 100)); got.Status != domain.Finished {
		t.Fatalf("barrier order failed: %+v", got)
	}
	if balance := c.balance(t, user); balance != 2900 {
		t.Fatalf("duplicate payment changed balance: %d", balance)
	}

	failed := c.order(t, user, 5000)
	if c.waitOrder(t, failed).Status != domain.Cancelled {
		t.Fatal("insufficient funds must cancel the order")
	}
	c.check(t, 200, "POST", "/accounts/top-up", user, map[string]int64{"amount": 5000}, nil)
	repeatRequest(t, producer, failed)
	if c.waitOrder(t, c.order(t, user, 100)).Status != domain.Finished {
		t.Fatal("barrier order failed after top-up")
	}
	if balance := c.balance(t, user); balance != 7800 {
		t.Fatalf("cancelled payment was retried after top-up: %d", balance)
	}
	if c.waitOrder(t, c.order(t, other, 100)).Status != domain.Cancelled {
		t.Fatal("order without account must be cancelled")
	}
	var orders []domain.Order
	c.check(t, 200, "GET", "/orders", user, nil, &orders)
	if len(orders) != 4 {
		t.Fatalf("expected 4 orders, got %d", len(orders))
	}
	for _, order := range orders {
		if order.UserID != user {
			t.Fatal("foreign order in list")
		}
	}
}

func TestConcurrentOrdersAndTopUps(t *testing.T) {
	c := integrationClient(t)
	user := uniqueUser(t)
	c.check(t, 201, "POST", "/accounts", user, nil, nil)
	c.check(t, 200, "POST", "/accounts/top-up", user, map[string]int64{"amount": 5000}, nil)

	const count = 20
	orders := make(chan domain.Order, count)
	failures := make(chan error, count*2)
	var group sync.WaitGroup

	for i := 0; i < count; i++ {
		group.Add(2)
		go func() {
			defer group.Done()
			status, data, err := c.request("POST", "/accounts/top-up", user, map[string]int64{"amount": 100})
			if err != nil || status != 200 {
				failures <- fmt.Errorf("top-up HTTP %d: %s, %v", status, data, err)
			}
		}()
		go func() {
			defer group.Done()
			status, data, err := c.request("POST", "/orders", user, map[string]any{"amount": 1000, "description": "Тетрадь"})
			if err != nil || status != 201 {
				failures <- fmt.Errorf("order HTTP %d: %s, %v", status, data, err)
				return
			}
			var order domain.Order
			if err := json.Unmarshal(data, &order); err != nil {
				failures <- err
				return
			}
			orders <- order
		}()
	}
	group.Wait()
	close(orders)
	close(failures)
	for err := range failures {
		t.Error(err)
	}
	if t.Failed() {
		t.FailNow()
	}

	var paid int64
	for order := range orders {
		if c.waitOrder(t, order).Status == domain.Finished {
			paid += order.Amount
		}
	}
	want := int64(5000+count*100) - paid
	if actual := c.balance(t, user); want < 0 || actual != want {
		t.Fatalf("incorrect balance: got %d, want %d, paid %d", actual, want, paid)
	}
}

func TestBalanceOverflow(t *testing.T) {
	c := integrationClient(t)
	user := uniqueUser(t)
	c.check(t, 201, "POST", "/accounts", user, nil, nil)
	const maxBalance int64 = 9223372036854775807
	c.check(t, 200, "POST", "/accounts/top-up", user, map[string]int64{"amount": maxBalance}, nil)
	c.check(t, 409, "POST", "/accounts/top-up", user, map[string]int64{"amount": 1}, nil)
	if balance := c.balance(t, user); balance != maxBalance {
		t.Fatalf("overflow changed balance: %d", balance)
	}
}
