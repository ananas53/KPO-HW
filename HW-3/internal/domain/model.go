package domain

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxArtifactSize int64 = 10 << 20

var (
	ErrNotFound = errors.New("объект не найден")
	ErrInvalid  = errors.New("некорректные данные")
)

type Submission struct {
	ID           string    `json:"id"`
	Student      string    `json:"student"`
	AssignmentID string    `json:"assignment_id"`
	Filename     string    `json:"filename"`
	CreatedAt    time.Time `json:"created_at"`
}

type Check struct {
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Details string `json:"details"`
}

type Report struct {
	SubmissionID string    `json:"submission_id"`
	ArtifactID   string    `json:"artifact_id"`
	AssignmentID string    `json:"assignment_id"`
	Status       string    `json:"status"`
	Success      bool      `json:"success"`
	Checks       []Check   `json:"checks"`
	CreatedAt    time.Time `json:"created_at"`
}

func ValidText(value string, maxLength int) bool {
	return utf8.ValidString(value) && strings.TrimSpace(value) != "" &&
		utf8.RuneCountInString(value) <= maxLength &&
		strings.IndexFunc(value, unicode.IsControl) < 0
}

func ValidID(id string) bool {
	raw, err := hex.DecodeString(id)

	return err == nil && len(raw) == 16 && id == strings.ToLower(id)
}

func NewSubmission(student, assignment, filename string) (Submission, error) {
	student = strings.TrimSpace(student)
	assignment = strings.TrimSpace(assignment)

	if !ValidText(student, 120) || !ValidText(assignment, 80) || !ValidText(filename, 200) {
		return Submission{}, ErrInvalid
	}

	var id [16]byte
	_, err := rand.Read(id[:])

	if err != nil {
		return Submission{}, err
	}

	return Submission{
		ID:           hex.EncodeToString(id[:]),
		Student:      student,
		AssignmentID: assignment,
		Filename:     filename,
		CreatedAt:    time.Now().UTC(),
	}, nil
}

func NewReport(submission Submission, checks []Check) Report {
	success := len(checks) > 0

	for _, check := range checks {
		success = success && check.Passed
	}

	status := "failed"

	if success {
		status = "passed"
	}

	return Report{
		SubmissionID: submission.ID,
		ArtifactID:   submission.ID,
		AssignmentID: submission.AssignmentID,
		Status:       status,
		Success:      success,
		Checks:       checks,
		CreatedAt:    time.Now().UTC(),
	}
}
