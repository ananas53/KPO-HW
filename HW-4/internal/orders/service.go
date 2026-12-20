package orders

import (
	"context"

	"github.com/ananas53/kpo-hw/hw-4/internal/domain"
	"github.com/ananas53/kpo-hw/hw-4/internal/events"
)

type Repository interface {
	Create(context.Context, domain.Order, events.Message) error
	Get(context.Context, string, string) (domain.Order, error)
	List(context.Context, string) ([]domain.Order, error)
	ApplyResult(context.Context, events.Result) error
}

type Service struct {
	repository Repository
}

func New(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Create(ctx context.Context, userID string, amount int64, description string) (domain.Order, error) {
	order, err := domain.NewOrder(userID, amount, description)

	if err != nil {
		return domain.Order{}, err
	}

	event, err := events.PaymentRequest(order)

	if err != nil {
		return domain.Order{}, err
	}

	if err := s.repository.Create(ctx, order, event); err != nil {
		return domain.Order{}, err
	}

	return order, nil
}

func (s *Service) Get(ctx context.Context, userID, id string) (domain.Order, error) {
	if !domain.ValidIdentifier(userID) || !domain.ValidID(id) {
		return domain.Order{}, domain.ErrInvalid
	}

	return s.repository.Get(ctx, userID, id)
}

func (s *Service) List(ctx context.Context, userID string) ([]domain.Order, error) {
	if !domain.ValidIdentifier(userID) {
		return nil, domain.ErrInvalid
	}

	return s.repository.List(ctx, userID)
}

func (s *Service) AcceptResult(ctx context.Context, data []byte) error {
	result, err := events.DecodeResult(data)

	if err != nil {
		return err
	}

	return s.repository.ApplyResult(ctx, result)
}
