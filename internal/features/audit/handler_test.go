package audit

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	applog "kinstack/internal/pkg/log"
	"kinstack/internal/platform/exportcsv"

	"github.com/gofiber/fiber/v3"
)

func newExportTestApp(t *testing.T) *fiber.App {
	t.Helper()
	handler := &Handler{
		service: NewService(ServiceDependency{Repository: newSeededRepository()}),
		logger:  applog.NoopLogger{},
	}
	app := fiber.New()
	handler.Mount(app)
	return app
}

func TestExportHandlerDownloadsCSV(t *testing.T) {
	app := newExportTestApp(t)
	request := httptest.NewRequest(
		http.MethodGet,
		"/audit/export?actor_key=actor-1&outcome=failure",
		nil,
	)
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if response.StatusCode != fiber.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.StatusCode, body)
	}
	if got := response.Header.Get(fiber.HeaderContentType); got != "text/csv; charset=utf-8" {
		t.Fatalf("content-type = %q", got)
	}
	disposition := response.Header.Get(fiber.HeaderContentDisposition)
	if !strings.HasPrefix(disposition, "attachment;") ||
		!strings.Contains(disposition, `filename="audit-events.csv"`) {
		t.Fatalf("content-disposition = %q", disposition)
	}
	records, err := exportcsv.Reader(strings.NewReader(string(body))).ReadAll()
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if len(records) != 2 || records[1][2] != "req-mutate" {
		t.Fatalf("records = %#v", records)
	}
}

func TestExportHandlerRejectsInvalidFilterWithoutPanicking(t *testing.T) {
	app := newExportTestApp(t)
	for _, target := range []string{
		"/audit/export?action=http.delete",
		"/audit/export?outcome=maybe",
		"/audit/export?from=01-02-2026",
		"/audit/export?search=" + strings.Repeat("x", searchLengthMax+1),
	} {
		t.Run(target, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, target, nil)
			request.Header.Set("Accept", "application/json")
			response, err := app.Test(request)
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			defer func() { _ = response.Body.Close() }()
			body, _ := io.ReadAll(response.Body)
			if response.StatusCode != fiber.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422: %s", response.StatusCode, body)
			}
			if !strings.Contains(string(body), `"error"`) ||
				!strings.Contains(string(body), ErrInvalidInput.Error()) {
				t.Fatalf("expected a clear JSON error, got %s", body)
			}
		})
	}
}
