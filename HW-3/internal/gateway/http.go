package gateway

import (
	"bytes"
	"errors"
	"html/template"
	"io"
	"net/http"
	"strings"

	"github.com/ananas53/kpo-hw/hw-3/api"
	"github.com/ananas53/kpo-hw/hw-3/internal/domain"
	"github.com/ananas53/kpo-hw/hw-3/internal/httpx"
	"github.com/ananas53/kpo-hw/hw-3/web"
)

func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	httpx.Health(mux)
	mux.HandleFunc("POST /submissions", httpx.Handle(s.submit))
	mux.HandleFunc("GET /reports/{id}", httpx.Handle(s.report))
	mux.HandleFunc("GET /assignments/{assignment}/reports", httpx.Handle(s.summary))
	mux.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		data, _ := api.Files.ReadFile("openapi.yaml")
		w.Write(data)
	})
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /ui/reports/{id}", s.page)

	return mux
}

func (s *Service) submit(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, domain.MaxArtifactSize+(64<<10))

	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var limit *http.MaxBytesError

		if errors.As(err, &limit) {
			return &httpx.Error{Status: 413, Code: "request_too_large", Message: "Размер запроса превышает допустимый"}
		}

		return httpx.BadRequest("Ожидается multipart/form-data с файлом")
	}

	defer r.MultipartForm.RemoveAll()

	// Повторяющиеся поля отклоняются, чтобы не выбирать одно значение произвольно.
	if len(r.MultipartForm.File["file"]) != 1 {
		return httpx.BadRequest("Приложите ровно один файл в поле file")
	}

	for _, field := range []string{"student", "assignment_id"} {
		if len(r.MultipartForm.Value[field]) != 1 {
			return httpx.BadRequest("Укажите ровно одно значение поля " + field)
		}
	}

	file, header, err := r.FormFile("file")

	if err != nil {
		return httpx.BadRequest("Не удалось прочитать файл")
	}

	defer file.Close()

	if strings.ContainsAny(header.Filename, "/\\") {
		return httpx.BadRequest("Имя файла должно быть без пути")
	}

	submission, err := domain.NewSubmission(r.FormValue("student"), r.FormValue("assignment_id"),
		header.Filename)

	if err != nil {
		return httpx.BadRequest("Укажите студента, задание и имя файла; текст должен быть в UTF-8")
	}

	data, err := io.ReadAll(io.LimitReader(file, domain.MaxArtifactSize+1))

	if err != nil {
		return httpx.BadRequest("Не удалось прочитать содержимое файла")
	}

	if int64(len(data)) > domain.MaxArtifactSize {
		return &httpx.Error{Status: 413, Code: "artifact_too_large", Message: "Файл превышает 10 МиБ"}
	}

	result, err := s.Submit(r.Context(), submission, data)

	if err != nil {
		return err
	}

	w.Header().Set("Location", "/reports/"+submission.ID)
	httpx.JSON(w, 201, result)

	return nil
}

func (s *Service) report(w http.ResponseWriter, r *http.Request) error {
	submission, err := s.Submission(r.PathValue("id"))

	if err != nil {
		return err
	}

	report, err := s.analyzer.Get(r.Context(), submission.ID)

	if err != nil {
		return err
	}

	httpx.JSON(w, 200, report)

	return nil
}

func (s *Service) summary(w http.ResponseWriter, r *http.Request) error {
	summary, err := s.Summary(r.Context(), r.PathValue("assignment"))

	if err != nil {
		return err
	}

	httpx.JSON(w, 200, summary)

	return nil
}

var reportPage = template.Must(template.ParseFS(web.Files, "reports.html"))

func (s *Service) page(w http.ResponseWriter, r *http.Request) {
	data := struct {
		Assignment string
		Summary    *Summary
		Report     *domain.Report
		Error      string
	}{Assignment: r.URL.Query().Get("assignment")}
	var err error

	if id := r.PathValue("id"); id != "" {
		var submission domain.Submission
		submission, err = s.Submission(id)

		if err == nil {
			var report domain.Report
			report, err = s.analyzer.Get(r.Context(), submission.ID)
			data.Report = &report
		}
	} else if data.Assignment != "" {
		var summary Summary
		summary, err = s.Summary(r.Context(), data.Assignment)
		data.Summary = &summary
	}

	status := http.StatusOK

	if err != nil {
		var problem *httpx.Error

		if errors.As(err, &problem) {
			status, data.Error = problem.Status, problem.Message
		} else {
			status, data.Error = 500, "Не удалось загрузить данные"
		}

		data.Report, data.Summary = nil, nil
	}

	var output bytes.Buffer

	if err := reportPage.Execute(&output, data); err != nil {
		http.Error(w, "Не удалось показать отчёт", 500)

		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(output.Bytes())
}
