package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ananas53/kpo-hw/hw-3/internal/analysis"
	"github.com/ananas53/kpo-hw/hw-3/internal/domain"
	"github.com/ananas53/kpo-hw/hw-3/internal/gateway"
	"github.com/ananas53/kpo-hw/hw-3/internal/httpx"
	"github.com/ananas53/kpo-hw/hw-3/internal/records"
	"github.com/ananas53/kpo-hw/hw-3/internal/store"
)

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return fallback
}

func client(name, fallback, service string, timeout time.Duration) (httpx.Client, error) {
	address := env(name, fallback)
	parsed, err := url.Parse(address)

	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return httpx.Client{}, fmt.Errorf("%s должен быть HTTP(S)-адресом сервиса без пути", name)
	}

	return httpx.Client{BaseURL: parsed.Scheme + "://" + parsed.Host, Service: service, HTTP: &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}, nil
}

func handler(service string) (http.Handler, string, error) {
	dataDir := env("DATA_DIR", "data/"+service)

	switch service {
	case "store":
		files, err := store.New(dataDir)

		if err != nil {
			return nil, "", err
		}

		return files.Handler(), env("LISTEN_ADDR", ":8081"), nil
	case "analyze":
		repository, err := records.New[domain.Report](dataDir)

		if err != nil {
			return nil, "", err
		}

		storeHTTP, err := client("STORE_URL", "http://localhost:8081", "Store", 3*time.Second)

		if err != nil {
			return nil, "", err
		}

		service := analysis.New(analysis.StoreClient{Client: storeHTTP}, repository)

		return service.Handler(), env("LISTEN_ADDR", ":8082"), nil
	case "gateway":
		repository, err := records.New[domain.Submission](dataDir)

		if err != nil {
			return nil, "", err
		}

		storeHTTP, err := client("STORE_URL", "http://localhost:8081", "Store", 4*time.Second)

		if err != nil {
			return nil, "", err
		}

		analysisHTTP, err := client("ANALYZE_URL", "http://localhost:8082", "Analyze", 8*time.Second)

		if err != nil {
			return nil, "", err
		}

		service := gateway.New(gateway.StoreClient{Client: storeHTTP}, gateway.AnalysisClient{Client: analysisHTTP}, repository)

		return service.Handler(), env("LISTEN_ADDR", ":8080"), nil
	default:
		return nil, "", fmt.Errorf("неизвестный сервис %q", service)
	}
}

func Run(service string) error {
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		_, address, err := addressFor(service)

		if err != nil {
			return err
		}

		request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+"/health", nil)

		if err != nil {
			return err
		}

		response, err := http.DefaultClient.Do(request)

		if err != nil {
			return err
		}

		response.Body.Close()

		if response.StatusCode != 200 {
			return fmt.Errorf("healthcheck: HTTP %d", response.StatusCode)
		}

		return nil
	}

	app, address, err := handler(service)

	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:              address,
		Handler:           app,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	done := make(chan error, 1)

	go func() {
		slog.Info("server started", "service", service, "address", address)
		done <- server.ListenAndServe()
	}()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		err := server.Shutdown(shutdown)

		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}

		return err
	}
}

func addressFor(service string) (string, string, error) {
	port := map[string]string{"gateway": "8080", "store": "8081", "analyze": "8082"}[service]
	listen := env("LISTEN_ADDR", ":"+port)
	_, port, err := net.SplitHostPort(listen)

	return listen, net.JoinHostPort("127.0.0.1", port), err
}
