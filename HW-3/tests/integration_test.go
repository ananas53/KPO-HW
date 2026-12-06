package tests

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ananas53/kpo-hw/hw-3/internal/analysis"
	"github.com/ananas53/kpo-hw/hw-3/internal/domain"
	"github.com/ananas53/kpo-hw/hw-3/internal/gateway"
	"github.com/ananas53/kpo-hw/hw-3/internal/httpx"
	"github.com/ananas53/kpo-hw/hw-3/internal/records"
	"github.com/ananas53/kpo-hw/hw-3/internal/store"
)

type stack struct {
	url            string
	storeURL       string
	storeDown      atomic.Bool
	analysisDown   atomic.Bool
	analysisSlow   atomic.Bool
	submissions    *records.JSON[domain.Submission]
	storeDirectory string
	reportDir      string
	gatewayDir     string
}

func start(t *testing.T, root string) *stack {
	t.Helper()
	s := &stack{
		storeDirectory: filepath.Join(root, "artifacts"),
		reportDir:      filepath.Join(root, "reports"),
		gatewayDir:     filepath.Join(root, "submissions"),
	}
	files, err := store.New(s.storeDirectory)
	must(t, err)
	storeHandler := files.Handler()
	storeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.storeDown.Load() {
			httpx.JSON(w, 503, map[string]any{"error": &httpx.Error{Code: "store_unavailable", Message: "Store недоступен"}})
			return
		}
		storeHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(storeServer.Close)
	s.storeURL = storeServer.URL
	storeClient := httpx.Client{BaseURL: storeServer.URL, HTTP: &http.Client{Timeout: time.Second}, Service: "Store"}
	reports, err := records.New[domain.Report](s.reportDir)
	must(t, err)
	analyzer := analysis.New(analysis.StoreClient{Client: storeClient}, reports)
	analyzeHandler := analyzer.Handler()
	analyzeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.analysisDown.Load() {
			httpx.JSON(w, 503, map[string]any{"error": &httpx.Error{Code: "analysis_unavailable", Message: "Analyze недоступен"}})
			return
		}
		if s.analysisSlow.Load() {
			io.Copy(io.Discard, r.Body)
			select {
			case <-r.Context().Done():
			case <-time.After(time.Second):
			}
			return
		}
		analyzeHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(analyzeServer.Close)
	s.submissions, err = records.New[domain.Submission](s.gatewayDir)
	must(t, err)
	app := gateway.New(gateway.StoreClient{Client: storeClient}, gateway.AnalysisClient{Client: httpx.Client{
		BaseURL: analyzeServer.URL, HTTP: &http.Client{Timeout: 200 * time.Millisecond}, Service: "Analyze",
	}}, s.submissions)
	server := httptest.NewServer(app.Handler())
	t.Cleanup(server.Close)
	s.url = server.URL
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func artifact(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, file := range []struct{ name, content string }{
		{"go.mod", "module example.org/test\ngo 1.23"}, {"main.go", "package main\nfunc main() {}"},
	} {
		entry, err := writer.Create(file.name)
		must(t, err)
		_, err = io.WriteString(entry, file.content)
		must(t, err)
	}
	must(t, writer.Close())
	return buffer.Bytes()
}

func submit(t *testing.T, s *stack, data []byte, student string) (int, []byte) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for field, value := range map[string]string{"student": student, "assignment_id": "HW-3"} {
		must(t, writer.WriteField(field, value))
	}
	file, err := writer.CreateFormFile("file", "project.zip")
	must(t, err)
	_, err = file.Write(data)
	must(t, err)
	must(t, writer.Close())
	response, err := http.Post(s.url+"/submissions", writer.FormDataContentType(), &body)
	must(t, err)
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	must(t, err)
	return response.StatusCode, content
}

func request(t *testing.T, method, url string, want int, result any) []byte {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	must(t, err)
	response, err := http.DefaultClient.Do(req)
	must(t, err)
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	must(t, err)
	if response.StatusCode != want {
		t.Fatalf("%s %s: HTTP %d, want %d: %s", method, url, response.StatusCode, want, data)
	}
	if result != nil {
		must(t, json.Unmarshal(data, result))
	}
	return data
}

func TestEndToEndAndRestart(t *testing.T) {
	root := t.TempDir()
	s := start(t, root)
	data := artifact(t)
	status, body := submit(t, s, data, "<script>alert(1)</script>")
	if status != 201 {
		t.Fatalf("submit HTTP %d: %s", status, body)
	}
	var accepted gateway.Result
	must(t, json.Unmarshal(body, &accepted))
	if accepted.Report == nil || !accepted.Report.Success {
		t.Fatalf("expected passed report: %s", body)
	}
	id := accepted.Submission.ID
	status, body = submit(t, s, nil, "Иван")
	if status != 201 || !bytes.Contains(body, []byte(`"success":false`)) {
		t.Fatalf("empty file must create a failed report: HTTP %d: %s", status, body)
	}
	var summary gateway.Summary
	request(t, "GET", s.url+"/assignments/HW-3/reports", 200, &summary)
	if summary.Total != 2 || summary.Passed != 1 || summary.Failed != 1 {
		t.Fatalf("summary: %+v", summary)
	}
	var report domain.Report
	request(t, "GET", s.url+"/reports/"+id, 200, &report)
	if report.SubmissionID != id || !report.Success || report.CreatedAt != accepted.Report.CreatedAt {
		t.Fatalf("saved report differs from upload result: %+v", report)
	}
	download := request(t, "GET", s.storeURL+"/artifacts/"+id, 200, nil)
	if !bytes.Equal(data, download) {
		t.Fatal("download changed artifact")
	}
	page := request(t, "GET", s.url+"/?assignment=HW-3", 200, nil)
	if bytes.Contains(page, []byte("<script>alert(1)</script>")) ||
		!bytes.Contains(page, []byte("&lt;script&gt;")) {
		t.Fatal("student name not escaped in HTML")
	}
	request(t, "GET", s.url+"/ui/reports/"+id, 200, nil)
	request(t, "GET", s.url+"/openapi.yaml", 200, nil)
	restarted := start(t, root)
	request(t, "GET", restarted.url+"/reports/"+id, 200, &report)
	if report.SubmissionID != id || !report.Success || report.CreatedAt != accepted.Report.CreatedAt {
		t.Fatalf("report lost after restart: %+v", report)
	}
	download = request(t, "GET", restarted.storeURL+"/artifacts/"+id, 200, nil)
	if !bytes.Equal(data, download) {
		t.Fatal("artifact lost after restart")
	}
	request(t, "GET", restarted.url+"/assignments/HW-3/reports", 200, &summary)
	if summary.Total != 2 {
		t.Fatal("submissions lost after restart")
	}
}

func TestServiceFailuresAndRecovery(t *testing.T) {
	s := start(t, t.TempDir())
	data := artifact(t)
	s.storeDown.Store(true)
	status, _ := submit(t, s, data, "Анна")
	if status != 503 {
		t.Fatalf("store down: HTTP %d", status)
	}
	entries, err := s.submissions.All()
	must(t, err)
	if len(entries) != 0 {
		t.Fatal("store failure was reported as a saved submission")
	}
	s.storeDown.Store(false)
	s.analysisDown.Store(true)
	status, body := submit(t, s, data, "Анна")
	if status != 503 {
		t.Fatalf("analyze down: HTTP %d: %s", status, body)
	}
	var failure struct {
		Error httpx.Error `json:"error"`
	}
	must(t, json.Unmarshal(body, &failure))
	id := failure.Error.SubmissionID
	if !domain.ValidID(id) {
		t.Fatal("failure lost submission ID")
	}
	s.analysisDown.Store(false)
	var summary gateway.Summary
	request(t, "GET", s.url+"/assignments/HW-3/reports", 200, &summary)
	if summary.Pending != 1 || summary.Total != 1 {
		t.Fatalf("pending submission not in summary: %+v", summary)
	}
	request(t, "GET", s.url+"/reports/"+id, 404, nil)
	status, body = submit(t, s, data, "Анна")
	if status != 201 {
		t.Fatalf("upload after recovery: HTTP %d: %s", status, body)
	}
	var accepted gateway.Result
	must(t, json.Unmarshal(body, &accepted))
	if accepted.Submission.ID == id || accepted.Report == nil || !accepted.Report.Success {
		t.Fatalf("expected a new successful submission: %s", body)
	}
	request(t, "GET", s.url+"/assignments/HW-3/reports", 200, &summary)
	if summary.Total != 2 || summary.Passed != 1 || summary.Pending != 1 {
		t.Fatalf("recovery summary: %+v", summary)
	}
	s.analysisSlow.Store(true)
	status, body = submit(t, s, data, "Иван")
	if status != 504 || !strings.Contains(string(body), "upstream_timeout") {
		t.Fatalf("analyze timeout: HTTP %d: %s", status, body)
	}
}

func TestValidation(t *testing.T) {
	s := start(t, t.TempDir())
	status, _ := submit(t, s, artifact(t), "bad\xff")
	if status != 400 {
		t.Fatalf("invalid UTF-8: HTTP %d", status)
	}
	status, _ = submit(t, s, make([]byte, domain.MaxArtifactSize+1), "Анна")
	if status != 413 {
		t.Fatalf("oversized upload: HTTP %d", status)
	}
	request(t, "GET", s.url+"/reports/invalid", 400, nil)
	request(t, "GET", s.url+"/reports/00000000000000000000000000000000", 404, nil)
}
