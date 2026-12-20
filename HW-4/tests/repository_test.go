package tests

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/ananas53/kpo-hw/hw-4/internal/domain"
	"github.com/ananas53/kpo-hw/hw-4/internal/events"
	"github.com/ananas53/kpo-hw/hw-4/internal/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func isolatedDB(t *testing.T, name string, init func(context.Context, *pgxpool.Pool) error) *pgxpool.Pool {
	t.Helper()
	address := os.Getenv(name)
	if address == "" {
		t.Skip(name + " is required for database tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	base, err := postgres.Open(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(base.Close)

	order, err := domain.NewOrder("test", 1, "test")
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_" + order.ID
	if _, err = base.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := base.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	config, err := pgxpool.ParseConfig(address)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err = init(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestPaymentTransactionRollback(t *testing.T) {
	pool := isolatedDB(t, "PAYMENTS_DATABASE_URL", postgres.InitPayments)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	order, err := domain.NewOrder("anna", 50, "test")
	if err != nil {
		t.Fatal(err)
	}
	repository := postgres.NewPayments(pool)
	if _, err = repository.Create(ctx, "anna"); err != nil {
		t.Fatal(err)
	}
	if _, err = repository.TopUp(ctx, "anna", 100); err != nil {
		t.Fatal(err)
	}
	message, err := events.PaymentRequest(order)
	if err != nil {
		t.Fatal(err)
	}
	request, err := events.DecodeRequest(message.Value)
	if err != nil {
		t.Fatal(err)
	}
	if err = repository.SaveRequest(ctx, request); err != nil {
		t.Fatal(err)
	}
	result, err := events.PaymentResult(request, domain.Finished)
	if err != nil {
		t.Fatal(err)
	}

	// Коллизия в Outbox вызывает ошибку уже после UPDATE баланса.
	_, err = pool.Exec(ctx, `INSERT INTO outbox (event_id,topic,message_key,payload) VALUES ($1,$2,$3,$4)`,
		result.ID, result.Topic, result.Key, result.Value)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repository.ProcessRequest(ctx); err == nil {
		t.Fatal("expected transaction failure")
	}
	account, err := repository.Get(ctx, "anna")
	if err != nil || account.Balance != 100 {
		t.Fatalf("debit survived rollback: %+v, %v", account, err)
	}
	var pending int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM inbox WHERE processed_at IS NULL`).Scan(&pending)
	if err != nil || pending != 1 {
		t.Fatalf("inbox not pending: %d, %v", pending, err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM outbox WHERE event_id=$1`, result.ID); err != nil {
		t.Fatal(err)
	}
	if done, err := repository.ProcessRequest(ctx); err != nil || !done {
		t.Fatalf("retry failed: %v, %v", done, err)
	}
	request.EventID += ":duplicate"
	if err = repository.SaveRequest(ctx, request); err != nil {
		t.Fatal(err)
	}
	if done, err := repository.ProcessRequest(ctx); err != nil || done {
		t.Fatalf("duplicate payment was queued: %v, %v", done, err)
	}
	account, err = repository.Get(ctx, "anna")
	if err != nil || account.Balance != 50 {
		t.Fatalf("wrong balance after retry: %+v, %v", account, err)
	}
	var count int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM outbox`).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("duplicate payment result: %d, %v", count, err)
	}
}

func TestOrderAndOutboxAreAtomic(t *testing.T) {
	pool := isolatedDB(t, "ORDERS_DATABASE_URL", postgres.InitOrders)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	repository := postgres.NewOrders(pool)
	order, err := domain.NewOrder("anna", 50, "test")
	if err != nil {
		t.Fatal(err)
	}
	message, err := events.PaymentRequest(order)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO outbox (event_id,topic,message_key,payload) VALUES ($1,$2,$3,$4)`,
		message.ID, message.Topic, message.Key, message.Value)
	if err != nil {
		t.Fatal(err)
	}
	if err = repository.Create(ctx, order, message); err == nil {
		t.Fatal("expected outbox insert failure")
	}
	if _, err = repository.Get(ctx, order.UserID, order.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("order survived rollback: %v", err)
	}
}

func TestConcurrentDatabasePayments(t *testing.T) {
	pool := isolatedDB(t, "PAYMENTS_DATABASE_URL", postgres.InitPayments)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	repository := postgres.NewPayments(pool)
	if _, err := repository.Create(ctx, "anna"); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.TopUp(ctx, "anna", 500); err != nil {
		t.Fatal(err)
	}
	const count = 20
	for i := 0; i < count; i++ {
		order, err := domain.NewOrder("anna", 100, "test")
		if err != nil {
			t.Fatal(err)
		}
		message, err := events.PaymentRequest(order)
		if err != nil {
			t.Fatal(err)
		}
		request, err := events.DecodeRequest(message.Value)
		if err != nil {
			t.Fatal(err)
		}
		if err = repository.SaveRequest(ctx, request); err != nil {
			t.Fatal(err)
		}
	}
	var group sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < count; i++ {
		group.Add(2)
		go func() {
			defer group.Done()
			<-start
			if _, err := repository.TopUp(ctx, "anna", 20); err != nil {
				t.Error(err)
			}
		}()
		go func() {
			defer group.Done()
			<-start
			if _, err := repository.ProcessRequest(ctx); err != nil {
				t.Error(err)
			}
		}()
	}
	close(start)
	group.Wait()
	for {
		done, err := repository.ProcessRequest(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !done {
			break
		}
	}
	var paid, processed int64
	err := pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE result_status='FINISHED'),
		       count(*) FILTER (WHERE processed_at IS NOT NULL)
		FROM inbox
	`).Scan(&paid, &processed)
	if err != nil || processed != count {
		t.Fatalf("not all payments processed: %d, %v", processed, err)
	}
	account, err := repository.Get(ctx, "anna")
	want := int64(500+count*20) - paid*100
	if err != nil || want < 0 || account.Balance != want {
		t.Fatalf("incorrect balance: %+v, want %d, %v", account, want, err)
	}
}
