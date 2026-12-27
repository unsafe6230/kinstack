// Package idempotency replays the first response for a repeated JSON mutation.
// Without the header a request behaves as before; an unknown key is never
// invented for the caller.
package idempotency

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"kinstack/internal/pkg/assert"
	"kinstack/internal/pkg/publicid"
	"kinstack/internal/platform/clock"
	"kinstack/internal/platform/httperror"
	"kinstack/internal/platform/inertia"

	"github.com/gofiber/fiber/v3"
)

// Header carries the caller-chosen idempotency key.
const Header = "Idempotency-Key"

const (
	defaultTTL     = 24 * time.Hour
	maxKeyLength   = 200
	statusInFlight = 0
)

var (
	// ErrDuplicate marks a key reused with a different request payload.
	ErrDuplicate = errors.New("idempotency key reused with a different payload")
	// ErrInFlight marks a retry while the first request is still running.
	ErrInFlight = errors.New("the first request with this idempotency key is still running")
)

type Record struct {
	ID             int64
	RequestHash    string
	ResponseStatus int
	ResponseBody   string
}

type ReserveInput struct {
	PublicID    string
	Scope       string
	Key         string
	RequestHash string
	ExpiresAt   time.Time
}

type Store interface {
	// Reserve returns inserted=true only for the caller that created the key.
	Reserve(context.Context, ReserveInput) (Record, bool, error)
	Complete(context.Context, int64, int, string) error
	Release(context.Context, int64) error
}

type GuardDependency struct {
	Store Store
	TTL   time.Duration
	Now   func() time.Time
}

type Guard struct {
	store Store
	ttl   time.Duration
	now   func() time.Time
}

func NewGuard(dependency GuardDependency) *Guard {
	assert.Assert(dependency.Store != nil, "idempotency store is required")

	ttl := dependency.TTL
	if ttl <= 0 {
		ttl = defaultTTL
	}
	now := dependency.Now
	if now == nil {
		now = clock.System
	}
	return &Guard{store: dependency.Store, ttl: ttl, now: now}
}

// Do runs next only on the first request. A replay returns the stored status and
// body unchanged. Browser redirects are not replayed because their Location is
// not part of the stored body; the header is intended for JSON/API callers.
func (g *Guard) Do(c fiber.Ctx, scope, actorKey string, next func() error) error {
	if g == nil {
		return next()
	}
	key := strings.TrimSpace(c.Get(Header))
	if key == "" || len(key) > maxKeyLength || !inertia.WantsJSON(c) {
		return next()
	}
	hash := requestHash(c, actorKey)
	generated, err := publicid.New()
	if err != nil {
		return fmt.Errorf("generate idempotency public ID: %w", err)
	}
	record, inserted, err := g.store.Reserve(c.Context(), ReserveInput{
		PublicID:    generated,
		Scope:       scope,
		Key:         key,
		RequestHash: hash,
		ExpiresAt:   g.now().Add(g.ttl),
	})
	if err != nil {
		return fmt.Errorf("reserve idempotency key: %w", err)
	}
	if !inserted {
		return replay(c, record, hash)
	}
	if err := next(); err != nil {
		_ = g.store.Release(c.Context(), record.ID)
		return err
	}
	status := c.Response().StatusCode()
	if status == 0 {
		status = http.StatusOK
	}
	if err := g.store.Complete(
		c.Context(),
		record.ID,
		status,
		string(c.Response().Body()),
	); err != nil {
		return fmt.Errorf("complete idempotency key: %w", err)
	}
	return nil
}

func replay(c fiber.Ctx, record Record, hash string) error {
	if record.RequestHash != hash {
		return httperror.Response(
			c,
			fiber.StatusConflict,
			"DUPLICATE_REQUEST",
			ErrDuplicate.Error(),
		)
	}
	if record.ResponseStatus == statusInFlight {
		return httperror.Response(
			c,
			fiber.StatusConflict,
			"CONFLICT",
			ErrInFlight.Error(),
		)
	}
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return c.Status(record.ResponseStatus).SendString(record.ResponseBody)
}

func requestHash(c fiber.Ctx, actorKey string) string {
	sum := sha256.New()
	sum.Write([]byte(c.Method()))
	sum.Write([]byte{0})
	sum.Write([]byte(c.Path()))
	sum.Write([]byte{0})
	sum.Write([]byte(actorKey))
	sum.Write([]byte{0})
	sum.Write(c.Body())
	return hex.EncodeToString(sum.Sum(nil))
}
