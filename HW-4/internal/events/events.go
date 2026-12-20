package events

import (
	"encoding/json"
	"errors"
	"unicode/utf8"

	"github.com/ananas53/kpo-hw/hw-4/internal/domain"
)

const (
	RequestsTopic = "payment.requests"
	ResultsTopic  = "payment.results"
)

var ErrInvalidEvent = errors.New("некорректное событие")

type Request struct {
	EventID string `json:"event_id"`
	OrderID string `json:"order_id"`
	UserID  string `json:"user_id"`
	Amount  int64  `json:"amount"`
}

type Result struct {
	EventID string        `json:"event_id"`
	OrderID string        `json:"order_id"`
	UserID  string        `json:"user_id"`
	Amount  int64         `json:"amount"`
	Status  domain.Status `json:"status"`
}

type Message struct {
	ID    string
	Topic string
	Key   string
	Value []byte
}

func (r Request) Valid() bool {
	return domain.ValidIdentifier(r.EventID) && domain.ValidID(r.OrderID) &&
		domain.ValidIdentifier(r.UserID) && domain.ValidAmount(r.Amount)
}

func (r Result) Valid() bool {
	return domain.ValidIdentifier(r.EventID) && domain.ValidID(r.OrderID) &&
		domain.ValidIdentifier(r.UserID) && domain.ValidAmount(r.Amount) && r.Status.Final()
}

func PaymentRequest(order domain.Order) (Message, error) {
	request := Request{
		EventID: order.ID + ":request",
		OrderID: order.ID,
		UserID:  order.UserID,
		Amount:  order.Amount,
	}

	data, err := json.Marshal(request)

	return Message{ID: request.EventID, Topic: RequestsTopic, Key: request.OrderID, Value: data}, err
}

func PaymentResult(request Request, status domain.Status) (Message, error) {
	result := Result{
		EventID: request.OrderID + ":result",
		OrderID: request.OrderID,
		UserID:  request.UserID,
		Amount:  request.Amount,
		Status:  status,
	}

	data, err := json.Marshal(result)

	return Message{ID: result.EventID, Topic: ResultsTopic, Key: result.OrderID, Value: data}, err
}

func DecodeRequest(data []byte) (Request, error) {
	var request Request

	if !utf8.Valid(data) || json.Unmarshal(data, &request) != nil || !request.Valid() {
		return Request{}, ErrInvalidEvent
	}

	return request, nil
}

func DecodeResult(data []byte) (Result, error) {
	var result Result

	if !utf8.Valid(data) || json.Unmarshal(data, &result) != nil || !result.Valid() {
		return Result{}, ErrInvalidEvent
	}

	return result, nil
}
