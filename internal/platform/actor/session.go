package actor

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"
	fibersession "github.com/gofiber/fiber/v3/middleware/session"
)

const (
	actorLocalKey       = "actor"
	actorSessionKey     = "actor_public_id"
	actorUsernameKey    = "actor_username"
	actorDisplayNameKey = "actor_display_name"
	actorRoleKey        = "actor_role"
	actorSuperuserKey   = "actor_superuser"
	actorCreatedAtKey   = "actor_created_at"
)

// SuperuserPublicID identifies the ephemeral break-glass session; no database account
// backs it.
const SuperuserPublicID = "break-glass"

type SessionActor struct {
	PublicID    string `json:"public_id"`
	Username    string `json:"username,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
	Role        string `json:"role,omitempty"`
	Superuser   bool   `json:"superuser,omitempty"`
	// Scopes carries a personal API token's permission allowlist. It is nil for
	// normal browser sessions and non-nil (possibly empty) for bearer tokens.
	Scopes []string `json:"scopes,omitempty"`
	// CreatedAt is when the session was established and anchors the absolute
	// lifetime. It is read back from the session payload on every request.
	CreatedAt time.Time `json:"created_at,omitempty"`
}

func (a *Actor) SetActor(c fiber.Ctx, value SessionActor) error {
	middleware := fibersession.FromContext(c)
	if middleware == nil {
		return errors.New("session middleware is not available")
	}
	if err := middleware.Regenerate(); err != nil {
		return fmt.Errorf("regenerate session: %w", err)
	}
	if value.CreatedAt.IsZero() {
		value.CreatedAt = a.now()
	}
	middleware.Set(actorCreatedAtKey, strconv.FormatInt(value.CreatedAt.UnixNano(), 10))
	middleware.Set(actorSessionKey, value.PublicID)
	middleware.Set(actorUsernameKey, value.Username)
	middleware.Set(actorDisplayNameKey, value.DisplayName)
	middleware.Set(actorRoleKey, value.Role)
	middleware.Set(actorSuperuserKey, value.Superuser)
	c.Locals(actorLocalKey, &value)
	return nil
}

// SetRequestActor attaches an actor resolved by a non-session authenticator (for example
// a bearer token); it is discarded when the request ends.
func (a *Actor) SetRequestActor(c fiber.Ctx, value SessionActor) {
	if value.CreatedAt.IsZero() {
		// A bearer token is validated by its own authenticator; the session
		// absolute lifetime only applies to browser sessions.
		value.CreatedAt = a.now()
	}
	c.Locals(actorLocalKey, &value)
}

func (a *Actor) ClearActor(c fiber.Ctx) error {
	middleware := fibersession.FromContext(c)
	if middleware == nil {
		return errors.New("session middleware is not available")
	}
	return middleware.Destroy()
}

func (a *Actor) ActorFromContext(c fiber.Ctx) *SessionActor {
	if value, ok := c.Locals(actorLocalKey).(*SessionActor); ok {
		return value
	}
	middleware := fibersession.FromContext(c)
	if middleware == nil {
		return nil
	}
	publicID, _ := middleware.Get(actorSessionKey).(string)
	if publicID == "" {
		return nil
	}
	username, _ := middleware.Get(actorUsernameKey).(string)
	displayName, _ := middleware.Get(actorDisplayNameKey).(string)
	role, _ := middleware.Get(actorRoleKey).(string)
	superuser, _ := middleware.Get(actorSuperuserKey).(bool)
	value := &SessionActor{
		PublicID:    publicID,
		Username:    username,
		DisplayName: displayName,
		Role:        role,
		Superuser:   superuser,
		CreatedAt:   sessionCreatedAt(middleware),
	}
	c.Locals(actorLocalKey, value)
	return value
}

// validatedLocalKey marks a request whose session actor was already resolved
// against the actor repository, so downstream guards skip a second round trip.
const validatedLocalKey = "actor_validated"

func (a *Actor) MarkValidated(c fiber.Ctx) {
	c.Locals(validatedLocalKey, true)
}

func (a *Actor) Validated(c fiber.Ctx) bool {
	value, ok := c.Locals(validatedLocalKey).(bool)
	return ok && value
}

// SessionExpired reports whether a session created at createdAt has exceeded its
// absolute lifetime at now. A payload without a creation time is treated as
// expired so an older session cannot outlive the policy.
func SessionExpired(createdAt, now time.Time, absolute time.Duration) bool {
	if createdAt.IsZero() {
		return true
	}
	if absolute <= 0 {
		return false
	}
	return now.After(createdAt.Add(absolute))
}

// ValidateSession rejects sessions whose absolute lifetime elapsed, whose account
// is gone, or whose account is inactive; break-glass sessions have no account and
// are trusted while the session is intact.
func (a *Actor) ValidateSession(ctx context.Context, value *SessionActor) error {
	if value == nil {
		return ErrInvalidActor
	}
	if SessionExpired(value.CreatedAt, a.now(), a.absoluteTimeout) {
		return ErrSessionExpired
	}
	if value.Superuser {
		return nil
	}
	return a.Validate(ctx, value.PublicID)
}

// RequireKnownActor reuses a validation the request middleware already did instead of
// querying the database twice.
func (a *Actor) RequireKnownActor() fiber.Handler {
	return func(c fiber.Ctx) error {
		value := a.ActorFromContext(c)
		if value == nil {
			return a.RequireAuth(c)
		}
		if a.Validated(c) {
			return c.Next()
		}
		if a.ValidateSession(c.Context(), value) != nil {
			_ = a.ClearActor(c)
			return fiber.ErrUnauthorized
		}
		a.MarkValidated(c)
		return c.Next()
	}
}

func (a *Actor) Current(c fiber.Ctx) (*SessionActor, error) {
	value := a.ActorFromContext(c)
	if value == nil {
		return nil, fiber.ErrUnauthorized
	}
	if a.Validated(c) {
		return value, nil
	}
	if err := a.ValidateSession(c.Context(), value); err != nil {
		_ = a.ClearActor(c)
		return nil, fiber.ErrUnauthorized
	}
	a.MarkValidated(c)
	return value, nil
}

func (a *Actor) RequireAuth(c fiber.Ctx) error {
	if a.ActorFromContext(c) != nil {
		return c.Next()
	}
	if c.Method() == fiber.MethodGet || c.Get("X-Inertia") == "true" {
		return c.Redirect().Status(fiber.StatusSeeOther).To("/login")
	}
	return fiber.ErrUnauthorized
}

func sessionCreatedAt(middleware *fibersession.Middleware) time.Time {
	raw, _ := middleware.Get(actorCreatedAtKey).(string)
	if raw == "" {
		return time.Time{}
	}
	nanos, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(0, nanos)
}
