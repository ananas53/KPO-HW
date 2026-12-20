package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
)

func Env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return fallback
}

func Brokers() []string {
	return strings.Split(Env("KAFKA_BROKERS", "localhost:9092"), ",")
}

func Main(run func(context.Context) error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error

	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		err = healthcheck()
	} else {
		err = run(ctx)
	}

	if err != nil {
		slog.Error("service stopped", "error", err)
		os.Exit(1)
	}
}

func healthcheck() error {
	_, port, err := net.SplitHostPort(Env("LISTEN_ADDR", ":8080"))

	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Get("http://127.0.0.1:" + port + "/health")

	if err != nil {
		return err
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: HTTP %d", response.StatusCode)
	}

	return nil
}

func Serve(ctx context.Context, handler http.Handler, workers ...func(context.Context)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var group sync.WaitGroup

	for _, run := range workers {
		group.Add(1)

		go func() {
			defer group.Done()
			run(ctx)
		}()
	}

	server := &http.Server{
		Addr:              Env("LISTEN_ADDR", ":8080"),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	done := make(chan error, 1)

	go func() {
		slog.Info("server started", "address", server.Addr)
		done <- server.ListenAndServe()
	}()

	var err error

	select {
	case err = <-done:
	case <-ctx.Done():
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		err = server.Shutdown(shutdown)
		stop()

		if err != nil {
			_ = server.Close()
		}
	}

	cancel()
	group.Wait()

	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}

	return err
}
