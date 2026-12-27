package session

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"kinstack/config"
	applog "kinstack/internal/pkg/log"
	platformactor "kinstack/internal/platform/actor"

	"github.com/gofiber/fiber/v3"
	fibersession "github.com/gofiber/fiber/v3/middleware/session"
	"github.com/gofiber/storage/memory/v2"
)

func TestRequireKnownActorHTTPBoundary(t *testing.T) {
	actorBoundary := platformactor.NewMemoryActor("A1b2C3d4E5f6G7h8I9j0K")
	app := fiber.New()
	app.Use(NewMiddleware(NewMemoryStore(time.Minute), time.Minute))
	app.Get("/sign-in", func(c fiber.Ctx) error {
		if err := actorBoundary.SetActor(
			c,
			platformactor.SessionActor{PublicID: c.Query("actor")},
		); err != nil {
			return err
		}
		return c.SendStatus(http.StatusNoContent)
	})
	app.Get(
		"/protected",
		actorBoundary.RequireKnownActor(),
		func(c fiber.Ctx) error {
			return c.SendStatus(http.StatusOK)
		},
	)

	guestResponse, err := app.Test(httptest.NewRequest(http.MethodGet, "/protected", nil))
	if err != nil {
		t.Fatalf("guest request: %v", err)
	}
	if guestResponse.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected guest redirect, got %d", guestResponse.StatusCode)
	}

	loginResponse, err := app.Test(
		httptest.NewRequest(http.MethodGet, "/sign-in?actor=A1b2C3d4E5f6G7h8I9j0K", nil),
	)
	if err != nil {
		t.Fatalf("known actor request: %v", err)
	}
	cookies := loginResponse.Cookies()
	knownRequest := httptest.NewRequest(http.MethodGet, "/protected", nil)
	knownRequest.Header.Set("Cookie", cookiesHeader(cookies))
	knownResponse, err := app.Test(knownRequest)
	if err != nil {
		t.Fatalf("known actor protected request: %v", err)
	}
	if knownResponse.StatusCode != http.StatusOK {
		t.Fatalf("expected known actor access, got %d", knownResponse.StatusCode)
	}

	unknownLoginResponse, err := app.Test(
		httptest.NewRequest(http.MethodGet, "/sign-in?actor=usr_missing", nil),
	)
	if err != nil {
		t.Fatalf("unknown actor request: %v", err)
	}
	unknownRequest := httptest.NewRequest(http.MethodGet, "/protected", nil)
	unknownRequest.Header.Set("Cookie", cookiesHeader(unknownLoginResponse.Cookies()))
	unknownResponse, err := app.Test(unknownRequest)
	if err != nil {
		t.Fatalf("unknown actor protected request: %v", err)
	}
	if unknownResponse.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected unknown actor to be rejected, got %d", unknownResponse.StatusCode)
	}
}

func TestTwoFactorChallengeIsPreAuthAndRecoveryCodesAreOneTime(t *testing.T) {
	app := fiber.New()
	app.Use(NewMiddleware(NewMemoryStore(time.Minute), time.Minute))
	actorBoundary := platformactor.NewMemoryActor("A1b2C3d4E5f6G7h8I9j0K")
	app.Get("/challenge", func(c fiber.Ctx) error {
		if err := SetTwoFactorChallenge(c, "A1b2C3d4E5f6G7h8I9j0K"); err != nil {
			return err
		}
		if actorBoundary.ActorFromContext(c) != nil {
			t.Fatal("two-factor challenge must not establish an actor")
		}
		if actor, ok := PendingTwoFactorActor(c); !ok || actor != "A1b2C3d4E5f6G7h8I9j0K" {
			t.Fatalf("unexpected pending actor: %q %t", actor, ok)
		}
		if err := SetRecoveryCodes(c, []string{"ABCD-1234"}); err != nil {
			return err
		}
		codes, ok := ConsumeRecoveryCodes(c)
		if !ok || len(codes) != 1 || codes[0] != "ABCD-1234" {
			t.Fatalf("unexpected recovery codes: %#v %t", codes, ok)
		}
		if _, ok := ConsumeRecoveryCodes(c); ok {
			t.Fatal("recovery codes must be one-time")
		}
		return c.SendStatus(http.StatusNoContent)
	})
	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/challenge", nil))
	if err != nil || response.StatusCode != http.StatusNoContent {
		t.Fatalf("challenge session: status=%d err=%v", response.StatusCode, err)
	}
}

func cookiesHeader(cookies []*http.Cookie) string {
	header := ""
	for index, cookie := range cookies {
		if index > 0 {
			header += "; "
		}
		header += cookie.Name + "=" + cookie.Value
	}
	return header
}

// TestPendingTwoFactorActorRejectsCorruptChallenge is the storage-fault
// boundary: a session value can arrive truncated by a torn write, replaced by
// arbitrary bytes, or carrying a payload that was already expired. None of them
// may produce an actor, and none may panic.
func TestPendingTwoFactorActorRejectsCorruptChallenge(t *testing.T) {
	valid := `{"public_id":"A1b2C3d4E5f6G7h8I9j0K","issued_at":"2025-01-01T00:00:00Z"}`
	stale := `{"public_id":"A1b2C3d4E5f6G7h8I9j0K","issued_at":"2020-01-01T00:00:00Z"}`
	payloads := []string{
		"", "{}", "null", "[]", "garbage", stale,
		`{"public_id":"","issued_at":"2025-01-01T00:00:00Z"}`,
	}
	for cut := 0; cut < len(valid); cut++ {
		payloads = append(payloads, valid[:cut])
	}

	app := fiber.New()
	app.Use(NewMiddleware(NewMemoryStore(time.Minute), time.Minute))
	app.Get("/probe", func(c fiber.Ctx) error {
		middleware := fibersession.FromContext(c)
		for _, payload := range payloads {
			middleware.Set(twoFactorSessionKey, payload)
			if actor, ok := PendingTwoFactorActor(c); ok {
				t.Fatalf("corrupt challenge %q produced actor %q", payload, actor)
			}
		}
		return c.SendStatus(http.StatusNoContent)
	})
	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/probe", nil))
	if err != nil || response.StatusCode != http.StatusNoContent {
		t.Fatalf("corruption probe: status=%d err=%v", response.StatusCode, err)
	}
}

func TestCookieName(t *testing.T) {
	cases := []struct {
		secure bool
		appEnv string
		want   string
	}{
		{secure: false, appEnv: "development", want: "session_id"},
		{secure: true, appEnv: "development", want: "__Host-session_id"},
		{secure: false, appEnv: "test", want: "__Host-session_id"},
		{secure: false, appEnv: "staging", want: "__Host-session_id"},
		{secure: true, appEnv: "production", want: "__Host-session_id"},
		{secure: false, appEnv: " DEVELOPMENT ", want: "session_id"},
		{secure: false, appEnv: "", want: "__Host-session_id"},
	}
	for _, tc := range cases {
		if got := cookieName(tc.secure, tc.appEnv); got != tc.want {
			t.Errorf("cookieName(%t, %q)=%q, want %q", tc.secure, tc.appEnv, got, tc.want)
		}
	}
}

func TestSessionCookieAttributesByEnvironment(t *testing.T) {
	valkeyCfg := config.ValkeyConfig{Host: "localhost", Port: 6379}
	cases := []struct {
		name       string
		store      func() *fibersession.Store
		wantName   string
		wantSecure bool
	}{
		{
			name:       "memory-development",
			store:      func() *fibersession.Store { return NewMemoryStore(time.Minute) },
			wantName:   "session_id",
			wantSecure: false,
		},
		{
			name: "memory-secure",
			store: func() *fibersession.Store {
				return NewMemoryStoreWithCookieSecurity(time.Minute, true)
			},
			wantName:   "__Host-session_id",
			wantSecure: true,
		},
		{
			name: "store-development",
			store: func() *fibersession.Store {
				return NewStore(StoreDependency{
					Config:       valkeyCfg,
					Storage:      memory.New(),
					IdleTimeout:  time.Minute,
					CookieSecure: false,
					AppEnv:       "development",
					Log:          applog.NewWriterLogger(io.Discard),
				})
			},
			wantName:   "session_id",
			wantSecure: false,
		},
		{
			name: "store-production",
			store: func() *fibersession.Store {
				return NewStore(StoreDependency{
					Config:       valkeyCfg,
					Storage:      memory.New(),
					IdleTimeout:  time.Minute,
					CookieSecure: false,
					AppEnv:       "production",
					Log:          applog.NewWriterLogger(io.Discard),
				})
			},
			wantName:   "__Host-session_id",
			wantSecure: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := fiber.New()
			app.Use(NewMiddleware(tc.store(), time.Minute))
			app.Get("/", func(c fiber.Ctx) error {
				if err := SetFlash(c, "probe", "1"); err != nil {
					return err
				}
				return c.SendStatus(http.StatusNoContent)
			})

			resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()

			var sessionCookie *http.Cookie
			for _, cookie := range resp.Cookies() {
				if cookie.Name == tc.wantName {
					sessionCookie = cookie
				}
			}
			if sessionCookie == nil {
				t.Fatalf("missing cookie %q; got %v", tc.wantName, resp.Cookies())
			}
			if sessionCookie.Secure != tc.wantSecure {
				t.Fatalf("cookie Secure=%t, want %t", sessionCookie.Secure, tc.wantSecure)
			}
			if sessionCookie.Path != "/" {
				t.Fatalf("cookie Path=%q, want /", sessionCookie.Path)
			}
		})
	}
}
