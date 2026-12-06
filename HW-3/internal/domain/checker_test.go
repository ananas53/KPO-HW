package domain_test

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/ananas53/kpo-hw/hw-3/internal/domain"
)

func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for name, content := range files {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func passed(checks []domain.Check) bool {
	for _, check := range checks {
		if !check.Passed {
			return false
		}
	}
	return len(checks) > 0
}

func TestGoProjectChecks(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"Go in outer directory", map[string]string{
			"project/go.mod":          "module example.org/app\ngo 1.23",
			"project/cmd/app/main.go": "package main\nfunc main() {}",
		}, true},
		{"invalid Go syntax", map[string]string{
			"go.mod": "module example.org/app", "main.go": "package main\nfunc main(",
		}, false},
		{"missing main", map[string]string{
			"go.mod": "module example.org/app", "lib.go": "package lib",
		}, false},
		{"README only", map[string]string{"README.md": "Hello"}, false},
		{"path traversal", map[string]string{"../main.go": "package main"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks := domain.Analyze(archive(t, tc.files))
			if got := passed(checks); got != tc.want {
				t.Fatalf("checks = %+v, want success=%v", checks, tc.want)
			}
		})
	}
}

func TestBrokenAndOversizedArchives(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("not a ZIP"),
		archive(t, map[string]string{"bomb.txt": string(bytes.Repeat([]byte("x"), 21<<20))})} {
		if checks := domain.Analyze(data); passed(checks) {
			t.Fatal("invalid archive passed")
		}
	}
}

func TestSubmissionValidation(t *testing.T) {
	for _, student := range []string{"", "x\xff", "name\nheader", string(bytes.Repeat([]byte("a"), 121))} {
		if _, err := domain.NewSubmission(student, "HW-3", "code.zip"); err == nil {
			t.Fatalf("invalid student accepted: %q", student)
		}
	}
	submission, err := domain.NewSubmission("Анна", "HW-3", "code.zip")
	if err != nil || !domain.ValidID(submission.ID) {
		t.Fatalf("valid submission: %+v, %v", submission, err)
	}
}
