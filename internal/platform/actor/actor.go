// Package actor owns the shared authenticated-actor boundary.
package actor

import (
	"context"
	"errors"
	"strings"
	"time"

	"kinstack/internal/pkg/assert"
	"kinstack/internal/platform/clock"
)

// DefaultSessionAbsoluteTimeout bounds a browser session when the application
// does not configure a lifetime.
const DefaultSessionAbsoluteTimeout = 12 * time.Hour

type Actor struct {
	repository      Repository
	absoluteTimeout time.Duration
	now             func() time.Time
}

type Dependency struct {
	Repository Repository
	// AbsoluteTimeout caps a session's total lifetime. Zero falls back to
	// DefaultSessionAbsoluteTimeout.
	AbsoluteTimeout time.Duration
	// Now supplies the clock. Nil falls back to the system clock.
	Now func() time.Time
}

func New(d Dependency) *Actor {
	assert.Assert(d.Repository != nil, "actor repository is required")

	absoluteTimeout := d.AbsoluteTimeout
	if absoluteTimeout <= 0 {
		absoluteTimeout = DefaultSessionAbsoluteTimeout
	}
	now := d.Now
	if now == nil {
		now = clock.System
	}
	return &Actor{repository: d.Repository, absoluteTimeout: absoluteTimeout, now: now}
}

func (a *Actor) Validate(ctx context.Context, publicID string) error {
	publicID = strings.TrimSpace(publicID)
	if publicID == "" {
		return ErrInvalidActor
	}
	if err := a.repository.FindByPublicID(ctx, publicID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrInvalidActor
		}
		return err
	}
	return nil
}
