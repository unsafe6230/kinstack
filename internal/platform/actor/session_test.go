package actor

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"kinstack/internal/platform/session"

	"github.com/gofiber/fiber/v3"
)

func TestSessionExpired(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	const absolute = time.Hour

	tests := []struct {
		name      string
		createdAt time.Time
		want      bool
	}{
		{name: "fresh", createdAt: now.Add(-time.Minute), want: false},
		{name: "just under deadline", createdAt: now.Add(-time.Hour + time.Second), want: false},
		{name: "exactly at deadline", createdAt: now.Add(-time.Hour), want: false},
		{name: "just over deadline", createdAt: now.Add(-time.Hour - time.Second), want: true},
		{name: "missing creation time", createdAt: time.Time{}, want: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := SessionExpired(test.createdAt, now, absolute); got != test.want {
				t.Fatalf("SessionExpired(%s) = %v, want %v", test.createdAt, got, test.want)
			}
		})
	}
}

func TestValidateSessionRejectsExpiredAbsoluteLifetime(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	actor := New(Dependency{
		Repository:      NewMemoryRepository(SuperuserPublicID),
		AbsoluteTimeout: time.Hour,
		Now:             func() time.Time { return now },
	})

	fresh := &SessionActor{
		PublicID:  SuperuserPublicID,
		Superuser: true,
		CreatedAt: now.Add(-time.Minute),
	}
	if err := actor.ValidateSession(context.Background(), fresh); err != nil {
		t.Fatalf("fresh session rejected: %v", err)
	}

	expired := &SessionActor{
		PublicID:  SuperuserPublicID,
		Superuser: true,
		CreatedAt: now.Add(-2 * time.Hour),
	}
	if err := actor.ValidateSession(
		context.Background(),
		expired,
	); !errors.Is(
		err,
		ErrSessionExpired,
	) {
		t.Fatalf("expected expired session error, got %v", err)
	}

	missing := &SessionActor{PublicID: SuperuserPublicID, Superuser: true}
	if err := actor.ValidateSession(
		context.Background(),
		missing,
	); !errors.Is(
		err,
		ErrSessionExpired,
	) {
		t.Fatalf("missing creation time must expire, got %v", err)
	}
}

func TestSetActorStampsCreatedAtWithInjectedClock(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	boundary := New(Dependency{
		Repository: NewMemoryRepository("user-1"),
		Now:        func() time.Time { return now },
	})

	app := fiber.New()
	app.Use(session.NewMiddleware(session.NewMemoryStore(time.Minute), time.Minute))
	app.Get("/sign-in", func(c fiber.Ctx) error {
		if err := boundary.SetActor(c, SessionActor{PublicID: "user-1"}); err != nil {
			return err
		}
		actor := boundary.ActorFromContext(c)
		if actor == nil || !actor.CreatedAt.Equal(now) {
			t.Fatalf("unexpected session actor: %#v", actor)
		}
		return c.SendStatus(http.StatusNoContent)
	})

	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/sign-in", nil))
	if err != nil {
		t.Fatalf("sign-in request: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("status=%d, want %d", response.StatusCode, http.StatusNoContent)
	}
}
