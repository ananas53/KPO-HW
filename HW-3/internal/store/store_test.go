package store_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ananas53/kpo-hw/hw-3/internal/store"
)

func TestArtifactIsImmutable(t *testing.T) {
	files, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	handler := files.Handler()
	id := "00000000000000000000000000000001"
	for _, tc := range []struct {
		content string
		status  int
	}{{"first", 201}, {"first", 201}, {"second", 409}} {
		request := httptest.NewRequest(http.MethodPut, "/artifacts/"+id, strings.NewReader(tc.content))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != tc.status {
			t.Fatalf("write %q: HTTP %d: %s", tc.content, response.Code, response.Body.String())
		}
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/artifacts/"+id, nil))
	if response.Code != 200 || response.Body.String() != "first" {
		t.Fatalf("artifact was overwritten: HTTP %d, %q", response.Code, response.Body.String())
	}
}
