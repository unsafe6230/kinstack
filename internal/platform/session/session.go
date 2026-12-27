// Package session configures Fiber session transport and request-scoped state.
package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"kinstack/config"
	"kinstack/internal/pkg/assert"
	"kinstack/internal/pkg/log"
	"kinstack/internal/platform/clock"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/extractors"
	fibersession "github.com/gofiber/fiber/v3/middleware/session"
	"github.com/gofiber/storage/valkey"
)

const (
	twoFactorSessionKey     = "two_factor_challenge"
	recoveryCodesSessionKey = "recovery_codes"
	twoFactorChallengeTTL   = 10 * time.Minute
)

type twoFactorChallenge struct {
	PublicID string    `json:"public_id"`
	IssuedAt time.Time `json:"issued_at"`
}

type StoreDependency struct {
	Config       config.ValkeyConfig
	Storage      fiber.Storage
	IdleTimeout  time.Duration
	CookieSecure bool
	AppEnv       string
	Log          *log.Logger
}

// cookieName picks the session cookie name. A __Host- cookie must be Secure,
// Path=/ and domain-less, which a plain-http development server cannot satisfy:
// the browser would drop it, so development keeps the unprefixed name.
func cookieName(secure bool, appEnv string) string {
	if secure || !strings.EqualFold(strings.TrimSpace(appEnv), "development") {
		return "__Host-session_id"
	}
	return "session_id"
}

func NewValkeyStorage(cfg config.ValkeyConfig) fiber.Storage {
	assert.Assert(cfg.Host != "", "valkey host is required")
	assert.Assert(cfg.Port > 0, "valkey port is required")

	return valkey.New(valkey.Config{
		InitAddress: []string{fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)},
		Password:    cfg.Password,
		SelectDB:    cfg.Database,
	})
}

func NewStore(d StoreDependency) *fibersession.Store {
	assert.Assert(d.Config.Host != "", "valkey host is required")
	assert.Assert(d.Config.Port > 0, "valkey port is required")
	assert.Assert(d.Log != nil, "logger is required")

	storage := d.Storage
	if storage == nil {
		storage = NewValkeyStorage(d.Config)
	}
	name := cookieName(d.CookieSecure, d.AppEnv)
	store := fibersession.NewStore(fibersession.Config{
		Storage:        storage,
		IdleTimeout:    d.IdleTimeout,
		Extractor:      extractors.FromCookie(name),
		CookiePath:     "/",
		CookieHTTPOnly: true,
		CookieSameSite: "Lax",
		CookieSecure:   d.CookieSecure || strings.HasPrefix(name, "__Host-"),
	})
	d.Log.Infow("Session configured with Valkey storage")
	return store
}

func NewMemoryStore(idleTimeout time.Duration) *fibersession.Store {
	return NewMemoryStoreWithCookieSecurity(idleTimeout, false)
}

func NewMemoryStoreWithCookieSecurity(
	idleTimeout time.Duration,
	cookieSecure bool,
) *fibersession.Store {
	name := cookieName(cookieSecure, "development")
	return fibersession.NewStore(fibersession.Config{
		IdleTimeout:    idleTimeout,
		Extractor:      extractors.FromCookie(name),
		CookiePath:     "/",
		CookieHTTPOnly: true,
		CookieSameSite: "Lax",
		CookieSecure:   cookieSecure || strings.HasPrefix(name, "__Host-"),
	})
}

func NewMiddleware(store *fibersession.Store, idleTimeout time.Duration) fiber.Handler {
	assert.Assert(store != nil, "session store is required")

	return mustSessionMiddleware(store, idleTimeout)
}

func mustSessionMiddleware(store *fibersession.Store, idleTimeout time.Duration) fiber.Handler {
	handler, _ := fibersession.NewWithStore(fibersession.Config{
		Store:       store,
		IdleTimeout: idleTimeout,
	})
	return handler
}

// SetTwoFactorChallenge replaces the session with a short-lived pre-authentication
// challenge; no actor is exposed until it is completed.
func SetTwoFactorChallenge(c fiber.Ctx, publicID string) error {
	publicID = strings.TrimSpace(publicID)
	middleware := fibersession.FromContext(c)
	if middleware == nil || publicID == "" {
		return errors.New("session middleware is not available")
	}
	if err := middleware.Regenerate(); err != nil {
		return fmt.Errorf("regenerate two-factor session: %w", err)
	}
	encoded, err := json.Marshal(twoFactorChallenge{PublicID: publicID, IssuedAt: clock.System()})
	if err != nil {
		return fmt.Errorf("encode two-factor challenge: %w", err)
	}
	middleware.Set(twoFactorSessionKey, string(encoded))
	return nil
}

func PendingTwoFactorActor(c fiber.Ctx) (string, bool) {
	middleware := fibersession.FromContext(c)
	if middleware == nil {
		return "", false
	}
	raw, _ := middleware.Get(twoFactorSessionKey).(string)
	var challenge twoFactorChallenge
	if raw == "" || json.Unmarshal([]byte(raw), &challenge) != nil ||
		strings.TrimSpace(challenge.PublicID) == "" ||
		challenge.IssuedAt.Before(clock.System().Add(-twoFactorChallengeTTL)) {
		if raw != "" {
			middleware.Delete(twoFactorSessionKey)
		}
		return "", false
	}
	return challenge.PublicID, true
}

func ClearTwoFactorChallenge(c fiber.Ctx) {
	if middleware := fibersession.FromContext(c); middleware != nil {
		middleware.Delete(twoFactorSessionKey)
	}
}

// SetRecoveryCodes holds one-time plaintext codes that are only available right after
// setup or rotation.
func SetRecoveryCodes(c fiber.Ctx, codes []string) error {
	middleware := fibersession.FromContext(c)
	if middleware == nil {
		return errors.New("session middleware is not available")
	}
	encoded, err := json.Marshal(codes)
	if err != nil {
		return fmt.Errorf("encode recovery codes: %w", err)
	}
	middleware.Set(recoveryCodesSessionKey, string(encoded))
	return nil
}

func ConsumeRecoveryCodes(c fiber.Ctx) ([]string, bool) {
	middleware := fibersession.FromContext(c)
	if middleware == nil {
		return nil, false
	}
	raw, _ := middleware.Get(recoveryCodesSessionKey).(string)
	middleware.Delete(recoveryCodesSessionKey)
	var codes []string
	if raw == "" || json.Unmarshal([]byte(raw), &codes) != nil || len(codes) == 0 {
		return nil, false
	}
	return codes, true
}

// CurrentID is a credential: never persist or expose it directly.
func CurrentID(c fiber.Ctx) string {
	middleware := fibersession.FromContext(c)
	if middleware == nil {
		return ""
	}
	return middleware.ID()
}

// flashSessionPrefix namespaces one-time values that must survive exactly one redirect.
const flashSessionPrefix = "flash:"

func SetFlash(c fiber.Ctx, key, value string) error {
	middleware := fibersession.FromContext(c)
	if middleware == nil {
		return errors.New("session middleware is not available")
	}
	middleware.Set(flashSessionPrefix+key, value)
	return nil
}

func ConsumeFlash(c fiber.Ctx, key string) (string, bool) {
	middleware := fibersession.FromContext(c)
	if middleware == nil {
		return "", false
	}
	value, _ := middleware.Get(flashSessionPrefix + key).(string)
	middleware.Delete(flashSessionPrefix + key)
	return value, value != ""
}
