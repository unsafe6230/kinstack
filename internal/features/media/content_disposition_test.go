package media

import (
	"bytes"
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	applog "kinstack/internal/pkg/log"
	"kinstack/internal/platform/actor"

	"github.com/gofiber/fiber/v3"
)

func TestContentDisposition(t *testing.T) {
	cases := map[string]string{
		"image/png":                 "inline",
		"image/jpeg":                "inline",
		"image/jpg":                 "attachment",
		"image/gif":                 "inline",
		"image/webp":                "inline",
		"application/pdf":           "inline",
		"image/svg+xml":             "attachment",
		"text/html":                 "attachment",
		"text/html; charset=utf-8":  "attachment",
		"IMAGE/PNG; charset=binary": "inline",
		" application/pdf ":         "inline",
		"application/xhtml+xml":     "attachment",
		"application/octet-stream":  "attachment",
		"":                          "attachment",
	}
	for contentType, want := range cases {
		if got := contentDisposition(contentType); got != want {
			t.Errorf("contentDisposition(%q)=%q, want %q", contentType, got, want)
		}
	}
}

type staticStorage struct{ data []byte }

func (s staticStorage) Put(context.Context, string, io.Reader, int64, string) error {
	return nil
}

func (s staticStorage) Get(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.data)), nil
}

func (s staticStorage) Delete(context.Context, string) error { return nil }

func (s staticStorage) PublicURL(key string) string { return "https://cdn.test/" + key }

func TestFileDownloadHeaders(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		want        string
	}{
		{name: "inline-png", contentType: "image/png", want: "inline"},
		{name: "inline-pdf", contentType: "application/pdf", want: "inline"},
		{name: "attachment-html", contentType: "text/html; charset=utf-8", want: "attachment"},
		{name: "attachment-svg", contentType: "image/svg+xml", want: "attachment"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repository := NewMemoryRepository(time.Now)
			repository.Seed(Asset{
				PublicID:      "asset-1",
				OwnerPublicID: "user-1",
				Filename:      "payload.bin",
				ContentType:   tc.contentType,
				SizeBytes:     4,
				ObjectKey:     "media/user-1/asset-1.bin",
			})
			service := NewService(ServiceDependency{
				Repository: repository,
				Storage:    staticStorage{data: []byte("data")},
			})
			actorBoundary := actor.New(
				actor.Dependency{Repository: actor.NewMemoryRepository("user-1")},
			)
			handler := &Handler{service: service, actor: actorBoundary, logger: applog.NoopLogger{}}
			app := fiber.New()
			app.Use(func(c fiber.Ctx) error {
				actorBoundary.SetRequestActor(c, actor.SessionActor{PublicID: "user-1"})
				return c.Next()
			})
			handler.Mount(app)

			resp, err := app.Test(httptest.NewRequest("GET", "/media/asset-1/file", nil))
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()

			if got := resp.Header.Get(fiber.HeaderXContentTypeOptions); got != "nosniff" {
				t.Fatalf("X-Content-Type-Options=%q, want nosniff", got)
			}
			disposition := resp.Header.Get(fiber.HeaderContentDisposition)
			if !strings.HasPrefix(disposition, tc.want+"; filename=") {
				t.Fatalf("Content-Disposition=%q, want %s attachment", disposition, tc.want)
			}
			if !strings.Contains(disposition, `filename="payload.bin"`) {
				t.Fatalf("Content-Disposition=%q lost the filename", disposition)
			}
		})
	}
}
