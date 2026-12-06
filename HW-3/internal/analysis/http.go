package analysis

import (
	"context"
	"io"
	"net/http"

	"github.com/ananas53/kpo-hw/hw-3/internal/domain"
	"github.com/ananas53/kpo-hw/hw-3/internal/httpx"
)

type StoreClient struct {
	Client httpx.Client
}

func (c StoreClient) Get(ctx context.Context, id string) ([]byte, error) {
	response, err := c.Client.Do(ctx, http.MethodGet, "/artifacts/"+id, "", nil)

	if err != nil {
		return nil, err
	}

	defer response.Body.Close()

	data, err := io.ReadAll(io.LimitReader(response.Body, domain.MaxArtifactSize+1))

	if int64(len(data)) > domain.MaxArtifactSize {
		return nil, &httpx.Error{Status: 502, Code: "artifact_too_large", Message: "Store вернул слишком большой файл"}
	}

	return data, err
}

func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	httpx.Health(mux)
	mux.HandleFunc("PUT /reports/{id}", httpx.Handle(s.run))
	mux.HandleFunc("GET /reports/{id}", httpx.Handle(s.get))
	mux.HandleFunc("GET /reports", httpx.Handle(s.list))

	return mux
}

func (s *Service) run(w http.ResponseWriter, r *http.Request) error {
	var submission domain.Submission

	if err := httpx.Decode(w, r, &submission); err != nil {
		return err
	}

	if !domain.ValidID(submission.ID) || r.PathValue("id") != submission.ID ||
		!domain.ValidText(submission.Student, 120) || !domain.ValidText(submission.AssignmentID, 80) ||
		!domain.ValidText(submission.Filename, 200) || submission.CreatedAt.IsZero() {
		return httpx.BadRequest("Некорректные данные сдачи")
	}

	report, err := s.Run(r.Context(), submission)

	if err != nil {
		return err
	}

	httpx.JSON(w, 200, report)

	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")

	if !domain.ValidID(id) {
		return httpx.BadRequest("Некорректный идентификатор сдачи")
	}

	report, err := s.reports.Get(id)

	if err == domain.ErrNotFound {
		return &httpx.Error{Status: 404, Code: "not_found", Message: "Отчёт ещё не создан"}
	}

	if err != nil {
		return err
	}

	httpx.JSON(w, 200, report)

	return nil
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	assignment := r.URL.Query().Get("assignment_id")

	if !domain.ValidText(assignment, 80) {
		return httpx.BadRequest("Укажите assignment_id")
	}

	reports, err := s.reports.All()

	if err != nil {
		return err
	}

	result := make([]domain.Report, 0)

	for _, report := range reports {
		if report.AssignmentID == assignment {
			result = append(result, report)
		}
	}

	httpx.JSON(w, 200, result)

	return nil
}
