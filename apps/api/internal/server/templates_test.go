package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/tmpl"
)

func templatesServer(t *testing.T) *Server {
	t.Helper()
	ts, _ := newTplService(t)
	return &Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Templates: ts}
}

func TestTemplatesListAndPreview(t *testing.T) {
	h := templatesServer(t).Router()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/templates", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "trudovoy-dogovor") {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}

	body := `{"data":{"number":"7","position":"инженера"},"edits":{}}`
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/templates/trudovoy-dogovor/preview", strings.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	var resp struct {
		Document tmpl.Document     `json:"document"`
		Errors   map[string]string `json:"errors"`
		Missing  []string          `json:"missing"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	// An empty required field is «missing», not an error (it does not block).
	if !strings.Contains(resp.Document.Text(), "№ 7") || resp.Errors["employer.name"] != "" || !slices.Contains(resp.Missing, "employer.name") {
		t.Fatalf("unexpected preview: errors %v, missing %v", resp.Errors, resp.Missing)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/templates/nope", nil))
	if rec.Code != 404 {
		t.Fatalf("missing template: %d", rec.Code)
	}
}
