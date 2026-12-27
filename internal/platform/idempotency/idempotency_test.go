package idempotency

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kinstack/internal/pkg/publicid"
	"kinstack/internal/platform/httperror"

	"github.com/gofiber/fiber/v3"
)

type envelope struct {
	Error httperror.Problem `json:"error"`
}

func newApp(guard *Guard, runs *int) *fiber.App {
	app := fiber.New()
	app.Post("/items", func(c fiber.Ctx) error {
		return guard.Do(c, "items.create", "user-1", func() error {
			*runs++
			return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": fiber.Map{"n": *runs}})
		})
	})
	return app
}

func post(t *testing.T, app *fiber.App, key, body string) (*http.Response, string) {
	t.Helper()
	request := httptestRequest(t, body, key)
	response, err := app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, string(raw)
}

func postStatus(t *testing.T, app *fiber.App, key, body string) int {
	t.Helper()
	response, _ := post(t, app, key, body)
	return response.StatusCode
}

func TestRepeatedKeyReplaysFirstResponse(t *testing.T) {
	runs := 0
	app := newApp(NewGuard(GuardDependency{Store: NewMemoryStore()}), &runs)

	first, firstBody := post(t, app, "key-1", `{"name":"a"}`)
	if first.StatusCode != fiber.StatusCreated {
		t.Fatalf("first status=%d", first.StatusCode)
	}
	if got := first.Header.Get("Content-Type"); !strings.Contains(got, "application/json") {
		t.Fatalf("first content-type=%q", got)
	}
	second, secondBody := post(t, app, "key-1", `{"name":"a"}`)
	if second.StatusCode != fiber.StatusCreated {
		t.Fatalf("replay status=%d", second.StatusCode)
	}
	if secondBody != firstBody {
		t.Fatalf("replay body=%q, want %q", secondBody, firstBody)
	}
	if got := second.Header.Get("Content-Type"); !strings.Contains(got, "application/json") {
		t.Fatalf("replay content-type=%q", got)
	}
	if runs != 1 {
		t.Fatalf("handler ran %d times, want 1", runs)
	}
}

func TestSameKeyDifferentPayloadConflicts(t *testing.T) {
	runs := 0
	app := newApp(NewGuard(GuardDependency{Store: NewMemoryStore()}), &runs)
	postStatus(t, app, "key-2", `{"name":"a"}`)
	response, body := post(t, app, "key-2", `{"name":"b"}`)
	if response.StatusCode != fiber.StatusConflict {
		t.Fatalf("status=%d, want 409", response.StatusCode)
	}
	var payload envelope
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode conflict body %q: %v", body, err)
	}
	if payload.Error.Code != "DUPLICATE_REQUEST" || payload.Error.Kind != httperror.KindConflict {
		t.Fatalf("unexpected conflict payload: %+v", payload.Error)
	}
	if runs != 1 {
		t.Fatalf("handler ran %d times, want 1", runs)
	}
}

// stuckStore keeps a reservation in flight by accepting Complete without
// persisting the response.
type stuckStore struct {
	*MemoryStore
}

func (s *stuckStore) Complete(context.Context, int64, int, string) error {
	return nil
}

func TestReplayWhileInFlightConflicts(t *testing.T) {
	runs := 0
	app := newApp(
		NewGuard(GuardDependency{Store: &stuckStore{MemoryStore: NewMemoryStore()}}),
		&runs,
	)
	if status := postStatus(t, app, "key-3", `{"name":"a"}`); status != fiber.StatusCreated {
		t.Fatalf("first status=%d", status)
	}
	response, body := post(t, app, "key-3", `{"name":"a"}`)
	if response.StatusCode != fiber.StatusConflict {
		t.Fatalf("in-flight status=%d, want 409", response.StatusCode)
	}
	var payload envelope
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode conflict body %q: %v", body, err)
	}
	if payload.Error.Code != "CONFLICT" || payload.Error.Kind != httperror.KindConflict {
		t.Fatalf("unexpected in-flight payload: %+v", payload.Error)
	}
	if runs != 1 {
		t.Fatalf("handler ran %d times, want 1", runs)
	}
}

func TestMissingOversizedOrNonJSONKeyPassesThrough(t *testing.T) {
	cases := []struct {
		name    string
		key     string
		accept  string
		inertia string
	}{
		{name: "missing key"},
		{name: "blank key", key: "   "},
		{name: "oversized key", key: strings.Repeat("a", 201)},
		{name: "browser accept", key: "key-browser", accept: "text/html"},
		{name: "inertia visit", key: "key-inertia", inertia: "true"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runs := 0
			app := newApp(NewGuard(GuardDependency{Store: NewMemoryStore()}), &runs)
			for range 2 {
				request := httptestRequest(t, `{"name":"a"}`, tc.key)
				if tc.accept != "" {
					request.Header.Set("Accept", tc.accept)
				}
				if tc.inertia != "" {
					request.Header.Set("X-Inertia", tc.inertia)
				}
				response, err := app.Test(request)
				if err != nil {
					t.Fatal(err)
				}
				response.Body.Close()
				if response.StatusCode != fiber.StatusCreated {
					t.Fatalf("status=%d", response.StatusCode)
				}
			}
			if runs != 2 {
				t.Fatalf("runs=%d, want 2", runs)
			}
		})
	}
}

func TestErrorPathReleasesReservation(t *testing.T) {
	runs := 0
	store := NewMemoryStore()
	app := fiber.New()
	app.Post("/items", func(c fiber.Ctx) error {
		return NewGuard(GuardDependency{Store: store}).Do(
			c,
			"items.create",
			"user-1",
			func() error {
				runs++
				if runs == 1 {
					return fiber.NewError(fiber.StatusUnprocessableEntity, "rejected")
				}
				return c.Status(fiber.StatusCreated).JSON(fiber.Map{"ok": true})
			},
		)
	})

	if status := postStatus(
		t,
		app,
		"key-retry",
		`{"name":"a"}`,
	); status != fiber.StatusUnprocessableEntity {
		t.Fatalf("first status=%d, want 422", status)
	}
	if status := postStatus(t, app, "key-retry", `{"name":"a"}`); status != fiber.StatusCreated {
		t.Fatalf("retry status=%d, want 201", status)
	}
	if status := postStatus(t, app, "key-retry", `{"name":"a"}`); status != fiber.StatusCreated {
		t.Fatalf("replay status=%d, want 201", status)
	}
	if runs != 2 {
		t.Fatalf("runs=%d, want 2", runs)
	}
}

func TestGuardScopesKeysSeparately(t *testing.T) {
	runsA, runsB := 0, 0
	store := NewMemoryStore()
	app := fiber.New()
	app.Post("/items", func(c fiber.Ctx) error {
		return NewGuard(GuardDependency{Store: store}).Do(
			c,
			"items.create",
			"user-1",
			func() error {
				runsA++
				return c.SendStatus(fiber.StatusCreated)
			},
		)
	})
	app.Post("/other", func(c fiber.Ctx) error {
		return NewGuard(GuardDependency{Store: store}).Do(
			c,
			"other.create",
			"user-1",
			func() error {
				runsB++
				return c.SendStatus(fiber.StatusCreated)
			},
		)
	})
	for range 2 {
		if response, err := app.Test(httptestRequest(t, `{"name":"a"}`, "shared-key")); err != nil {
			t.Fatal(err)
		} else {
			response.Body.Close()
		}
		request := httptest.NewRequest(http.MethodPost, "/other", strings.NewReader(`{"name":"a"}`))
		request.Header.Set("Accept", "application/json")
		request.Header.Set(Header, "shared-key")
		response, err := app.Test(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
	}
	if runsA != 1 || runsB != 1 {
		t.Fatalf("runsA=%d runsB=%d, want 1 each", runsA, runsB)
	}
}

func TestGuardIsOptional(t *testing.T) {
	called := false
	var guard *Guard
	if err := guard.Do(
		nil,
		"",
		"",
		func() error { called = true; return nil },
	); err != nil || !called {
		t.Fatalf("nil guard should pass through: %v %v", err, called)
	}
}

func TestGuardRejectsNilStore(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewGuard should panic without a store")
		}
	}()
	NewGuard(GuardDependency{})
}

type captureStore struct {
	input ReserveInput
}

func (s *captureStore) Reserve(
	_ context.Context,
	input ReserveInput,
) (Record, bool, error) {
	s.input = input
	return Record{ID: 1}, true, nil
}

func (s *captureStore) Complete(context.Context, int64, int, string) error {
	return nil
}

func (s *captureStore) Release(context.Context, int64) error {
	return nil
}

func TestGuardReserveUsesClockTTLAndPublicID(t *testing.T) {
	store := &captureStore{}
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	guard := NewGuard(GuardDependency{
		Store: store,
		TTL:   2 * time.Hour,
		Now:   func() time.Time { return now },
	})
	app := fiber.New()
	app.Post("/items", func(c fiber.Ctx) error {
		return guard.Do(c, "items.create", "user-1", func() error {
			return c.SendStatus(fiber.StatusCreated)
		})
	})
	request := httptestRequest(t, `{"name":"a"}`, "  key-trimmed  ")
	response, err := app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != fiber.StatusCreated {
		t.Fatalf("status=%d", response.StatusCode)
	}
	if !publicid.IsValid(store.input.PublicID) {
		t.Fatalf("public id %q is not valid", store.input.PublicID)
	}
	if store.input.Scope != "items.create" || store.input.Key != "key-trimmed" {
		t.Fatalf("unexpected reserve input: %+v", store.input)
	}
	if !store.input.ExpiresAt.Equal(now.Add(2 * time.Hour)) {
		t.Fatalf("expires_at=%v, want %v", store.input.ExpiresAt, now.Add(2*time.Hour))
	}
	if len(store.input.RequestHash) != 64 {
		t.Fatalf("request hash length=%d, want 64", len(store.input.RequestHash))
	}
}

func TestGuardDefaultTTL(t *testing.T) {
	store := &captureStore{}
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	guard := NewGuard(GuardDependency{Store: store, Now: func() time.Time { return now }})
	app := fiber.New()
	app.Post("/items", func(c fiber.Ctx) error {
		return guard.Do(c, "s", "u", func() error { return c.SendStatus(fiber.StatusOK) })
	})
	response, err := app.Test(httptestRequest(t, `{}`, "key"))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if !store.input.ExpiresAt.Equal(now.Add(24 * time.Hour)) {
		t.Fatalf("expires_at=%v, want default 24h TTL", store.input.ExpiresAt)
	}
}

type errorStore struct {
	err error
}

func (s *errorStore) Reserve(context.Context, ReserveInput) (Record, bool, error) {
	return Record{}, false, s.err
}

func (s *errorStore) Complete(context.Context, int64, int, string) error {
	return s.err
}

func (s *errorStore) Release(context.Context, int64) error {
	return s.err
}

func TestGuardPropagatesStoreErrors(t *testing.T) {
	storeErr := errors.New("store unavailable")
	runs := 0
	app := fiber.New()
	app.Post("/items", func(c fiber.Ctx) error {
		return NewGuard(GuardDependency{Store: &errorStore{err: storeErr}}).Do(
			c,
			"s",
			"u",
			func() error {
				runs++
				return nil
			},
		)
	})
	request := httptestRequest(t, `{}`, "key")
	response, err := app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != fiber.StatusInternalServerError {
		t.Fatalf("status=%d, want 500", response.StatusCode)
	}
	if runs != 0 {
		t.Fatalf("handler ran %d times, want 0", runs)
	}
}
