package orders

import (
	"net/http"

	"github.com/ananas53/kpo-hw/hw-4/internal/httpx"
)

func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()

	httpx.Health(mux)
	mux.HandleFunc("POST /orders", httpx.Handle(s.create))
	mux.HandleFunc("GET /orders", httpx.Handle(s.list))
	mux.HandleFunc("GET /orders/{id}", httpx.Handle(s.get))

	return mux
}

func (s *Service) create(w http.ResponseWriter, r *http.Request) error {
	userID, err := httpx.UserID(r)

	if err != nil {
		return err
	}

	var input struct {
		Amount      int64  `json:"amount"`
		Description string `json:"description"`
	}

	if err = httpx.Decode(w, r, &input); err != nil {
		return err
	}

	order, err := s.Create(r.Context(), userID, input.Amount, input.Description)

	if err != nil {
		return err
	}

	w.Header().Set("Location", "/orders/"+order.ID)
	httpx.JSON(w, http.StatusCreated, order)

	return nil
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	userID, err := httpx.UserID(r)

	if err != nil {
		return err
	}

	orders, err := s.List(r.Context(), userID)

	if err != nil {
		return err
	}

	httpx.JSON(w, http.StatusOK, orders)

	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	userID, err := httpx.UserID(r)

	if err != nil {
		return err
	}

	order, err := s.Get(r.Context(), userID, r.PathValue("id"))

	if err != nil {
		return err
	}

	httpx.JSON(w, http.StatusOK, order)

	return nil
}
