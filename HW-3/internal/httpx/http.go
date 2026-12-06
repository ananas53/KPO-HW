package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
)

type Error struct {
	Status       int    `json:"-"`
	Code         string `json:"code"`
	Message      string `json:"message"`
	SubmissionID string `json:"submission_id,omitempty"`
}

func (e *Error) Error() string { return e.Message }

type Endpoint func(http.ResponseWriter, *http.Request) error

func Handle(next Endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := next(w, r); err != nil {
			var problem *Error

			if !errors.As(err, &problem) {
				slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
				problem = &Error{Status: 500, Code: "internal_error", Message: "Внутренняя ошибка сервиса"}
			}

			JSON(w, problem.Status, map[string]any{"error": problem})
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

func Decode(w http.ResponseWriter, r *http.Request, result any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(result); err != nil {
		return BadRequest("Ожидается корректный JSON")
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		return BadRequest("После JSON обнаружены лишние данные")
	}

	return nil
}

func BadRequest(message string) error {
	return &Error{Status: 400, Code: "invalid_request", Message: message}
}

func Health(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, 200, map[string]string{"status": "ok"})
	})
}

type Client struct {
	BaseURL string
	HTTP    *http.Client
	Service string
}

func (c Client) Do(ctx context.Context, method, path, contentType string, body io.Reader) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)

	if err != nil {
		return nil, err
	}

	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}

	response, err := c.HTTP.Do(request)

	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			return nil, &Error{Status: 504, Code: "upstream_timeout", Message: "Истекло время ожидания " + c.Service}
		}

		return nil, &Error{Status: 503, Code: "upstream_unavailable", Message: "Недоступен сервис " + c.Service}
	}

	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return response, nil
	}

	defer response.Body.Close()

	if response.StatusCode == 404 {
		return nil, &Error{Status: 404, Code: "not_found", Message: "Объект не найден в " + c.Service}
	}

	var payload struct {
		Error *Error `json:"error"`
	}

	if json.NewDecoder(io.LimitReader(response.Body, 16<<10)).Decode(&payload) == nil &&
		payload.Error != nil && response.StatusCode >= 500 {
		payload.Error.Status = response.StatusCode

		return nil, payload.Error
	}

	return nil, &Error{Status: 502, Code: "upstream_error",
		Message: fmt.Sprintf("Сервис %s вернул ошибку HTTP %d", c.Service, response.StatusCode)}
}

func ReadJSON(response *http.Response, result any) error {
	defer response.Body.Close()

	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(result); err != nil {
		return &Error{Status: 502, Code: "invalid_upstream_response", Message: "Сервис вернул некорректный ответ"}
	}

	return nil
}
