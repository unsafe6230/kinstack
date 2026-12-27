package bootstrap

import (
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"testing"

	"kinstack/config"
	"kinstack/internal/pkg/debug"
	"kinstack/internal/pkg/log"

	"github.com/gofiber/fiber/v3"
)

func TestTrustProxyConfigFollowsDeployment(t *testing.T) {
	if got := trustProxyConfig(config.AppConfig{Env: "development"}); got != nil {
		t.Fatalf("development must not trust forwarded headers: %+v", got)
	}

	production := trustProxyConfig(
		config.AppConfig{Env: "production", TrustedProxies: []string{"203.0.113.7"}},
	)
	if production == nil || !production.Loopback || !production.Private {
		t.Fatalf("production must trust loopback and private peers: %+v", production)
	}
	if len(production.Proxies) != 1 || production.Proxies[0] != "203.0.113.7" {
		t.Fatalf("configured proxy missing: %+v", production.Proxies)
	}

	staging := trustProxyConfig(
		config.AppConfig{Env: "staging", TrustedProxies: []string{"10.1.2.3"}},
	)
	if staging == nil {
		t.Fatal("an explicit trusted proxy must enable forwarded headers outside production")
	}
}

func TestErrorTraceEnabled(t *testing.T) {
	cases := []struct {
		name string
		env  string
		flag string
		want bool
	}{
		{name: "development with one", env: "development", flag: "1", want: true},
		{name: "development with true", env: "development", flag: "true", want: true},
		{name: "development with yes", env: "development", flag: " YES ", want: true},
		{name: "development without flag", env: "development", flag: "", want: false},
		{name: "development with zero", env: "development", flag: "0", want: false},
		{name: "production with flag", env: "production", flag: "1", want: false},
		{name: "staging with flag", env: "staging", flag: "true", want: false},
		{name: "test with flag", env: "test", flag: "1", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("APP_ERROR_TRACE", tc.flag)

			if got := errorTraceEnabled(config.AppConfig{Env: tc.env}); got != tc.want {
				t.Fatalf(
					"errorTraceEnabled(env=%q, flag=%q)=%v want %v",
					tc.env,
					tc.flag,
					got,
					tc.want,
				)
			}
		})
	}
}

// captureViews records the props of the last render so tests can inspect the
// page contract without booting the real document shell.
type captureViews struct {
	name  string
	props any
}

func (v *captureViews) Load() error {
	return nil
}

func (v *captureViews) Render(_ io.Writer, name string, binding any, _ ...string) error {
	v.name = name
	v.props = binding

	return nil
}

func newErrorTestApp(views *captureViews, env string, stack []debug.StackFrame) *fiber.App {
	app := fiber.New(fiber.Config{
		Views: views,
		ErrorHandler: requestErrorHandler(FiberAppDependency{
			Config: config.Config{App: config.AppConfig{Env: env}},
			Log:    log.NewWriterLogger(io.Discard),
		}),
	})
	app.Get("/boom", func(c fiber.Ctx) error {
		if stack != nil {
			c.Locals("recoverer_stack_trace", stack)
		}

		return errors.New("boom")
	})

	return app
}

func TestErrorResponseIncludesTraceInDevelopmentWhenOptedIn(t *testing.T) {
	t.Setenv("APP_ERROR_TRACE", "true")
	views := &captureViews{}
	app := newErrorTestApp(
		views,
		"development",
		[]debug.StackFrame{{Function: "boom", File: "boom.go", Line: 42}},
	)

	response, err := app.Test(httptest.NewRequest("GET", "/boom", nil))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != fiber.StatusInternalServerError {
		t.Fatalf("status=%d", response.StatusCode)
	}
	if views.name != "errors/server" {
		t.Fatalf("component=%q", views.name)
	}
	props, ok := views.props.(fiber.Map)
	if !ok {
		t.Fatalf("props type=%T", views.props)
	}
	trace, present := props["trace"]
	if !present {
		t.Fatalf("trace must be present in development props: %+v", props)
	}
	frames, ok := trace.([]debug.StackFrame)
	if !ok || len(frames) != 1 || frames[0].Function != "boom" {
		t.Fatalf("unexpected trace prop: %#v", trace)
	}
}

func TestErrorResponseOmitsTraceInDevelopmentWithoutOptIn(t *testing.T) {
	t.Setenv("APP_ERROR_TRACE", "")
	views := &captureViews{}
	app := newErrorTestApp(views, "development", []debug.StackFrame{{Function: "boom"}})

	response, err := app.Test(httptest.NewRequest("GET", "/boom", nil))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer func() { _ = response.Body.Close() }()

	props, ok := views.props.(fiber.Map)
	if !ok {
		t.Fatalf("props type=%T", views.props)
	}
	if _, present := props["trace"]; present {
		t.Fatalf("trace must be absent without opt-in: %+v", props)
	}
}

func TestErrorResponseOmitsTraceInProductionEvenWhenOptedIn(t *testing.T) {
	t.Setenv("APP_ERROR_TRACE", "1")
	views := &captureViews{}
	app := newErrorTestApp(views, "production", []debug.StackFrame{{Function: "boom"}})

	response, err := app.Test(httptest.NewRequest("GET", "/boom", nil))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer func() { _ = response.Body.Close() }()

	props, ok := views.props.(fiber.Map)
	if !ok {
		t.Fatalf("props type=%T", views.props)
	}
	if _, present := props["trace"]; present {
		t.Fatalf("trace must be absent in production: %+v", props)
	}
}

func TestErrorResponseJSONOmitsTrace(t *testing.T) {
	t.Setenv("APP_ERROR_TRACE", "1")
	views := &captureViews{}
	app := newErrorTestApp(views, "development", []debug.StackFrame{{Function: "boom"}})

	request := httptest.NewRequest("GET", "/boom", nil)
	request.Header.Set("Accept", "application/json")
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer func() { _ = response.Body.Close() }()

	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	errorBody, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("error envelope missing: %+v", body)
	}
	if _, present := errorBody["trace"]; present {
		t.Fatalf("JSON envelope must not include trace: %+v", errorBody)
	}
	if _, present := body["trace"]; present {
		t.Fatalf("JSON envelope must not include trace: %+v", body)
	}
	if views.name != "" {
		t.Fatalf("JSON error must not render a page: %q", views.name)
	}
}
