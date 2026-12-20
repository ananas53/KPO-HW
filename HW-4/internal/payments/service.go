package payments

import (
	"context"

	"github.com/ananas53/kpo-hw/hw-4/internal/domain"
	"github.com/ananas53/kpo-hw/hw-4/internal/events"
)

type Repository interface {
	Create(context.Context, string) (domain.Account, error)
	TopUp(context.Context, string, int64) (domain.Account, error)
	Get(context.Context, string) (domain.Account, error)
	SaveRequest(context.Context, events.Request) error
	ProcessRequest(context.Context) (bool, error)
}

type Service struct {
	repository Repository
}

func New(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Create(ctx context.Context, userID string) (domain.Account, error) {
	if !domain.ValidIdentifier(userID) {
		return domain.Account{}, domain.ErrInvalid
	}

	return s.repository.Create(ctx, userID)
}

func (s *Service) TopUp(ctx context.Context, userID string, amount int64) (domain.Account, error) {
	if !domain.ValidIdentifier(userID) || !domain.ValidAmount(amount) {
		return domain.Account{}, domain.ErrInvalid
	}

	return s.repository.TopUp(ctx, userID, amount)
}

func (s *Service) Balance(ctx context.Context, userID string) (domain.Account, error) {
	if !domain.ValidIdentifier(userID) {
		return domain.Account{}, domain.ErrInvalid
	}

	return s.repository.Get(ctx, userID)
}

func (s *Service) AcceptRequest(ctx context.Context, data []byte) error {
	request, err := events.DecodeRequest(data)

	if err != nil {
		return err
	}

	return s.repository.SaveRequest(ctx, request)
}

func (s *Service) ProcessRequest(ctx context.Context) (bool, error) {
	return s.repository.ProcessRequest(ctx)
}
