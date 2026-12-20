package payments

import (
	"net/http"

	"github.com/ananas53/kpo-hw/hw-4/internal/httpx"
)

func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()

	httpx.Health(mux)
	mux.HandleFunc("POST /accounts", httpx.Handle(s.create))
	mux.HandleFunc("POST /accounts/top-up", httpx.Handle(s.topUp))
	mux.HandleFunc("GET /accounts/balance", httpx.Handle(s.balance))

	return mux
}

func (s *Service) create(w http.ResponseWriter, r *http.Request) error {
	userID, err := httpx.UserID(r)

	if err != nil {
		return err
	}

	account, err := s.Create(r.Context(), userID)

	if err != nil {
		return err
	}

	httpx.JSON(w, http.StatusCreated, account)

	return nil
}

func (s *Service) topUp(w http.ResponseWriter, r *http.Request) error {
	userID, err := httpx.UserID(r)

	if err != nil {
		return err
	}

	var input struct {
		Amount int64 `json:"amount"`
	}

	if err = httpx.Decode(w, r, &input); err != nil {
		return err
	}

	account, err := s.TopUp(r.Context(), userID, input.Amount)

	if err != nil {
		return err
	}

	httpx.JSON(w, http.StatusOK, account)

	return nil
}

func (s *Service) balance(w http.ResponseWriter, r *http.Request) error {
	userID, err := httpx.UserID(r)

	if err != nil {
		return err
	}

	account, err := s.Balance(r.Context(), userID)

	if err != nil {
		return err
	}

	httpx.JSON(w, http.StatusOK, account)

	return nil
}
