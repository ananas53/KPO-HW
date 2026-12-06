package records_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/ananas53/kpo-hw/hw-3/internal/domain"
	"github.com/ananas53/kpo-hw/hw-3/internal/records"
)

func TestRecordPersistenceAndDetachedReads(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "records")
	repository, err := records.New[domain.Submission](directory)
	if err != nil {
		t.Fatal(err)
	}
	submission, err := domain.NewSubmission("Анна", "HW-3", "file.zip")
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.Put(submission.ID, submission); err != nil {
		t.Fatal(err)
	}
	reopened, err := records.New[domain.Submission](directory)
	if err != nil {
		t.Fatal(err)
	}
	read, err := reopened.Get(submission.ID)
	if err != nil || read.Student != "Анна" {
		t.Fatalf("read: %+v, %v", read, err)
	}
	read.Student = "Changed"
	stored, err := reopened.Get(submission.ID)
	if err != nil || stored.Student != "Анна" {
		t.Fatalf("read changed stored data: %+v, %v", stored, err)
	}
	if _, err := reopened.Get("../../outside"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("path traversal accepted: %v", err)
	}
}
