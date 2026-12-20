package gateway

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"github.com/ananas53/kpo-hw/hw-4/internal/httpx"
)

func New(ordersURL, paymentsURL string) (http.Handler, error) {
	orders, err := proxy(ordersURL)

	if err != nil {
		return nil, err
	}

	payments, err := proxy(paymentsURL)

	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()

	httpx.Health(mux)
	mux.Handle("/orders", orders)
	mux.Handle("/orders/", orders)
	mux.Handle("/accounts", payments)
	mux.Handle("/accounts/", payments)

	return mux, nil
}

func proxy(address string) (*httputil.ReverseProxy, error) {
	target, err := url.Parse(address)

	if err != nil || target.Host == "" ||
		(target.Scheme != "http" && target.Scheme != "https") {
		return nil, fmt.Errorf("некорректный адрес сервиса")
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 10 * time.Second
	proxy.Transport = transport

	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) {
		httpx.Error(w, http.StatusBadGateway, "Сервис недоступен")
	}

	return proxy, nil
}
