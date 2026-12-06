package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"

	"github.com/ananas53/kpo-hw/hw-3/internal/domain"
	"github.com/ananas53/kpo-hw/hw-3/internal/httpx"
)

type StoreClient struct {
	Client httpx.Client
}

type AnalysisClient struct {
	Client httpx.Client
}

func (c StoreClient) Put(ctx context.Context, id string, data []byte) error {
	response, err := c.Client.Do(ctx, http.MethodPut, "/artifacts/"+id, "application/octet-stream", bytes.NewReader(data))

	if err != nil {
		return err
	}

	defer response.Body.Close()

	_, err = io.Copy(io.Discard, io.LimitReader(response.Body, 8<<10))

	return err
}

func (c AnalysisClient) Run(ctx context.Context, submission domain.Submission) (domain.Report, error) {
	var report domain.Report
	data, err := json.Marshal(submission)

	if err != nil {
		return report, err
	}

	response, err := c.Client.Do(ctx, http.MethodPut, "/reports/"+submission.ID, "application/json", bytes.NewReader(data))

	if err != nil {
		return report, err
	}

	err = httpx.ReadJSON(response, &report)

	return report, err
}

func (c AnalysisClient) Get(ctx context.Context, id string) (domain.Report, error) {
	var report domain.Report
	response, err := c.Client.Do(ctx, http.MethodGet, "/reports/"+id, "", nil)

	if err != nil {
		return report, err
	}

	err = httpx.ReadJSON(response, &report)

	return report, err
}

func (c AnalysisClient) List(ctx context.Context, assignment string) ([]domain.Report, error) {
	response, err := c.Client.Do(ctx, http.MethodGet, "/reports?assignment_id="+url.QueryEscape(assignment), "", nil)

	if err != nil {
		return nil, err
	}

	var reports []domain.Report
	err = httpx.ReadJSON(response, &reports)

	return reports, err
}
