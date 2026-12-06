package analysis

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/ananas53/kpo-hw/hw-3/internal/domain"
)

type Artifacts interface {
	Get(context.Context, string) ([]byte, error)
}

type Reports interface {
	Get(string) (domain.Report, error)
	Put(string, domain.Report) error
	All() ([]domain.Report, error)
}

type Service struct {
	artifacts Artifacts
	reports   Reports
	mu        sync.Mutex
}

func New(artifacts Artifacts, reports Reports) *Service {
	return &Service{artifacts: artifacts, reports: reports}
}

func (s *Service) Run(ctx context.Context, submission domain.Submission) (domain.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, err := s.reports.Get(submission.ID)

	if err == nil {
		if existing.AssignmentID != submission.AssignmentID || existing.ArtifactID != submission.ID {
			return domain.Report{}, fmt.Errorf("идентификатор отчёта уже использован")
		}

		return existing, nil
	}

	if !errors.Is(err, domain.ErrNotFound) {
		return domain.Report{}, err
	}

	data, err := s.artifacts.Get(ctx, submission.ID)

	if err != nil {
		return domain.Report{}, err
	}

	report := domain.NewReport(submission, domain.Analyze(data))
	err = s.reports.Put(submission.ID, report)

	return report, err
}
