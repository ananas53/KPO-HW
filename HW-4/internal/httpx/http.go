package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"unicode/utf8"

	"github.com/ananas53/kpo-hw/hw-4/internal/domain"
)

type Endpoint func(http.ResponseWriter, *http.Request) error

func Handle(handler Endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := handler(w, r); err != nil {
			switch {
			case errors.Is(err, domain.ErrInvalid):
				Error(w, http.StatusBadRequest, "Некорректные данные запроса")
			case errors.Is(err, domain.ErrNotFound):
				Error(w, http.StatusNotFound, "Объект не найден")
			case errors.Is(err, domain.ErrAccountExists):
				Error(w, http.StatusConflict, "Счёт уже существует")
			case errors.Is(err, domain.ErrBalanceOverflow):
				Error(w, http.StatusConflict, "Превышен допустимый баланс")
			default:
				slog.Error("request failed", "path", r.URL.Path, "error", err)
				Error(w, http.StatusInternalServerError, "Внутренняя ошибка сервиса")
			}
		}
	}
}

func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error("write response", "error", err)
	}
}

func Error(w http.ResponseWriter, status int, message string) {
	JSON(w, status, map[string]string{"error": message})
}

func UserID(r *http.Request) (string, error) {
	values := r.Header.Values("X-User-ID")

	if len(values) != 1 {
		return "", domain.ErrInvalid
	}

	return values[0], nil
}

func Decode(w http.ResponseWriter, r *http.Request, result any) error {
	reader := http.MaxBytesReader(w, r.Body, 64<<10)
	data, err := io.ReadAll(reader)

	if err != nil || !utf8.Valid(data) {
		return domain.ErrInvalid
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	if err = decoder.Decode(result); err != nil {
		return domain.ErrInvalid
	}

	if err = decoder.Decode(new(any)); err != io.EOF {
		return domain.ErrInvalid
	}

	return nil
}

func Health(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
}
