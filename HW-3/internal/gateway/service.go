package gateway

import (
	"context"
	"errors"

	"github.com/ananas53/kpo-hw/hw-3/internal/domain"
	"github.com/ananas53/kpo-hw/hw-3/internal/httpx"
)

type Artifacts interface {
	Put(context.Context, string, []byte) error
}

type Analyzer interface {
	Run(context.Context, domain.Submission) (domain.Report, error)
	Get(context.Context, string) (domain.Report, error)
	List(context.Context, string) ([]domain.Report, error)
}

type Submissions interface {
	Get(string) (domain.Submission, error)
	Put(string, domain.Submission) error
	All() ([]domain.Submission, error)
}

type Service struct {
	artifacts   Artifacts
	analyzer    Analyzer
	submissions Submissions
}

func New(artifacts Artifacts, analyzer Analyzer, submissions Submissions) *Service {
	return &Service{artifacts: artifacts, analyzer: analyzer, submissions: submissions}
}

type Result struct {
	Submission domain.Submission `json:"submission"`
	Report     *domain.Report    `json:"report"`
}

type Summary struct {
	AssignmentID string   `json:"assignment_id"`
	Total        int      `json:"total"`
	Passed       int      `json:"passed"`
	Failed       int      `json:"failed"`
	Pending      int      `json:"pending"`
	Submissions  []Result `json:"submissions"`
}

func (s *Service) Submit(ctx context.Context, submission domain.Submission, data []byte) (Result, error) {
	err := s.artifacts.Put(ctx, submission.ID, data)

	if err != nil {
		return Result{}, err
	}

	// Сдача сохраняется до анализа, чтобы её можно было учесть при сбое Analyze.
	err = s.submissions.Put(submission.ID, submission)

	if err != nil {
		return Result{}, err
	}

	report, err := s.analyzer.Run(ctx, submission)

	if err != nil {
		return Result{}, withSubmission(err, submission.ID)
	}

	return Result{Submission: submission, Report: &report}, nil
}

func withSubmission(err error, id string) error {
	var problem *httpx.Error

	if errors.As(err, &problem) {
		copy := *problem
		copy.SubmissionID = id

		return &copy
	}

	return &httpx.Error{Status: 500, Code: "analysis_error", Message: "Сдача сохранена, но анализ не завершён", SubmissionID: id}
}

func (s *Service) Submission(id string) (domain.Submission, error) {
	if !domain.ValidID(id) {
		return domain.Submission{}, httpx.BadRequest("Некорректный идентификатор сдачи")
	}

	submission, err := s.submissions.Get(id)

	if errors.Is(err, domain.ErrNotFound) {
		return domain.Submission{}, &httpx.Error{Status: 404, Code: "not_found", Message: "Сдача не найдена"}
	}

	return submission, err
}

func (s *Service) Summary(ctx context.Context, assignment string) (Summary, error) {
	if !domain.ValidText(assignment, 80) {
		return Summary{}, httpx.BadRequest("Некорректный assignment_id")
	}

	submissions, err := s.submissions.All()

	if err != nil {
		return Summary{}, err
	}

	reports, err := s.analyzer.List(ctx, assignment)

	if err != nil {
		return Summary{}, err
	}

	byID := make(map[string]domain.Report, len(reports))

	for _, report := range reports {
		byID[report.SubmissionID] = report
	}

	summary := Summary{AssignmentID: assignment, Submissions: make([]Result, 0)}

	for _, submission := range submissions {
		if submission.AssignmentID != assignment {
			continue
		}

		result := Result{Submission: submission}
		report, found := byID[submission.ID]

		if found {
			result.Report = &report

			if report.Success {
				summary.Passed++
			} else {
				summary.Failed++
			}
		} else {
			summary.Pending++
		}

		summary.Submissions = append(summary.Submissions, result)
		summary.Total++
	}

	return summary, nil
}
