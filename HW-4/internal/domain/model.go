package domain

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrInvalid         = errors.New("некорректные данные")
	ErrNotFound        = errors.New("объект не найден")
	ErrAccountExists   = errors.New("счёт уже существует")
	ErrBalanceOverflow = errors.New("превышен допустимый баланс")
)

const (
	MaxIdentifierLength  = 128
	MaxDescriptionLength = 500
)

type Status string

const (
	New       Status = "NEW"
	Finished  Status = "FINISHED"
	Cancelled Status = "CANCELLED"
)

type Account struct {
	UserID  string `json:"user_id"`
	Balance int64  `json:"balance"`
}

type Order struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
	Status      Status `json:"status"`
}

func ValidIdentifier(id string) bool {
	return id != "" && utf8.ValidString(id) && utf8.RuneCountInString(id) <= MaxIdentifierLength &&
		strings.IndexFunc(id, func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsControl(r)
		}) < 0
}

func ValidID(id string) bool {
	data, err := hex.DecodeString(id)

	return err == nil && len(data) == 16 && id == strings.ToLower(id)
}

func ValidAmount(amount int64) bool {
	return amount > 0
}

func NewOrder(userID string, amount int64, description string) (Order, error) {
	if !ValidIdentifier(userID) || !ValidAmount(amount) ||
		!utf8.ValidString(description) || strings.TrimSpace(description) == "" ||
		utf8.RuneCountInString(description) > MaxDescriptionLength ||
		strings.IndexFunc(description, unicode.IsControl) >= 0 {
		return Order{}, ErrInvalid
	}

	var id [16]byte

	if _, err := rand.Read(id[:]); err != nil {
		return Order{}, err
	}

	return Order{
		ID:          hex.EncodeToString(id[:]),
		UserID:      userID,
		Amount:      amount,
		Description: strings.TrimSpace(description),
		Status:      New,
	}, nil
}

func (s Status) Final() bool {
	return s == Finished || s == Cancelled
}
