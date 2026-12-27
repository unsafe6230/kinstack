package bootstrap

import (
	"net/http/httptest"
	"testing"
	"time"

	"kinstack/config"
	"kinstack/internal/pkg/log"
	"kinstack/internal/platform/actor"
	"kinstack/internal/platform/audit"
	"kinstack/internal/platform/i18n"
	"kinstack/internal/platform/inertia"

	"github.com/gofiber/fiber/v3"
	fibersession "github.com/gofiber/fiber/v3/middleware/session"
	"github.com/gofiber/storage/memory/v2"
)

func newLocaleTestApp(t *testing.T) *fiber.App {
	t.Helper()

	app := fiber.New()
	store := fibersession.NewStore(fibersession.Config{
		Storage:         memory.New(),
		IdleTimeout:     30 * time.Second,
		AbsoluteTimeout: time.Minute,
	})
	cfg := config.Config{
		App: config.AppConfig{Name: "KinStack", Env: "test"},
		Log: config.LogConfig{
			Level:     "error",
			File:      true,
			Dir:       t.TempDir(),
			Name:      "test",
			MaxBackup: 1,
			MaxSize:   1,
			MaxAge:    1,
		},
	}
	dependency := GlobalMiddlewareDependency{
		App:    app,
		Config: cfg,
		Inertia: inertia.New(inertia.Dependency{
			Environment:  "test",
			SessionStore: store,
		}),
		SessionStore: store,
		Actor:        actor.NewMemoryActor(),
		Audit:        audit.NoopRecorder{},
		Log:          log.NewLogger(log.LoggerDependency{Config: cfg}),
	}
	registerContextMiddleware(dependency)
	app.Get("/locale", func(c fiber.Ctx) error {
		return c.SendString(string(i18n.FromContext(c.Context())))
	})
	return app
}

func TestContextMiddlewareResolvesRequestLocale(t *testing.T) {
	app := newLocaleTestApp(t)
	cases := []struct {
		name    string
		headers map[string]string
		want    string
	}{
		{name: "default", want: "en"},
		{
			name:    "accept language indonesian",
			headers: map[string]string{"Accept-Language": "id-ID,id;q=0.9,en;q=0.8"},
			want:    "id",
		},
		{
			name:    "accept language english",
			headers: map[string]string{"Accept-Language": "en-US,en;q=0.9"},
			want:    "en",
		},
		{
			name:    "unsupported accept language",
			headers: map[string]string{"Accept-Language": "fr-FR"},
			want:    "en",
		},
		{
			name:    "locale cookie",
			headers: map[string]string{"Cookie": "locale=id"},
			want:    "id",
		},
		{
			name: "cookie wins over header",
			headers: map[string]string{
				"Accept-Language": "en-US",
				"Cookie":          "locale=id-ID",
			},
			want: "id",
		},
		{
			name: "unsupported cookie falls back safely",
			headers: map[string]string{
				"Accept-Language": "id-ID",
				"Cookie":          "locale=fr",
			},
			want: "en",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(fiber.MethodGet, "/locale", nil)
			request.Host = "localhost:3000"
			for name, value := range tc.headers {
				request.Header.Set(name, value)
			}
			response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second})
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			defer func() { _ = response.Body.Close() }()
			body := make([]byte, 2)
			n, _ := response.Body.Read(body)
			if got := string(body[:n]); got != tc.want {
				t.Fatalf("locale = %q, want %q", got, tc.want)
			}
		})
	}
}
