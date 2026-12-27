package audit

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRecordRoundTripsReasonAndStateSnapshotsWithCloneIsolation(t *testing.T) {
	recorder := New(NewMemoryRepository())
	ctx := context.Background()

	before := map[string]any{
		"status": "pending",
		"roles":  []any{"viewer", map[string]any{"code": "audit.view"}},
	}
	after := map[string]any{
		"status": "approved",
		"count":  2,
	}
	metadata := map[string]string{"source": "test"}
	event := Event{
		OccurredAt:  time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC),
		RequestID:   "req-reason",
		ActorKey:    "actor-state",
		Action:      "http.mutate",
		Resource:    "/access/roles/:code",
		Method:      http.MethodPatch,
		Status:      http.StatusOK,
		Outcome:     OutcomeSuccess,
		Reason:      "  approved by finance  ",
		BeforeState: before,
		AfterState:  after,
		Metadata:    metadata,
	}
	if err := recorder.Record(ctx, event); err != nil {
		t.Fatal(err)
	}

	before["status"] = "mutated"
	before["roles"].([]any)[0] = "mutated"
	before["roles"].([]any)[1].(map[string]any)["code"] = "mutated"
	after["status"] = "mutated"
	metadata["source"] = "mutated"

	assertStoredState := func(stage string, item Event) {
		t.Helper()
		if item.Reason != "approved by finance" {
			t.Fatalf("%s: reason=%q", stage, item.Reason)
		}
		if item.BeforeState["status"] != "pending" || item.AfterState["status"] != "approved" {
			t.Fatalf("%s: states=%#v -> %#v", stage, item.BeforeState, item.AfterState)
		}
		roles, ok := item.BeforeState["roles"].([]any)
		if !ok || len(roles) != 2 || roles[0] != "viewer" {
			t.Fatalf("%s: roles=%#v", stage, item.BeforeState["roles"])
		}
		nested, ok := roles[1].(map[string]any)
		if !ok || nested["code"] != "audit.view" {
			t.Fatalf("%s: nested role=%#v", stage, roles[1])
		}
		if item.Metadata["source"] != "test" {
			t.Fatalf("%s: metadata=%#v", stage, item.Metadata)
		}
	}

	items, err := recorder.List(ctx, ListQuery{ActorKey: "actor-state", Limit: 10})
	if err != nil || len(items) != 1 {
		t.Fatalf("list audit events=%#v err=%v", items, err)
	}
	assertStoredState("first list", items[0])

	items[0].BeforeState["status"] = "mutated-again"
	items[0].BeforeState["roles"].([]any)[1].(map[string]any)["code"] = "mutated-again"
	items[0].AfterState["status"] = "mutated-again"

	items, err = recorder.List(ctx, ListQuery{ActorKey: "actor-state", Limit: 10})
	if err != nil || len(items) != 1 {
		t.Fatalf("second list audit events=%#v err=%v", items, err)
	}
	assertStoredState("second list", items[0])
}

func TestRecordAllowsAbsentReasonAndStates(t *testing.T) {
	recorder := New(NewMemoryRepository())
	ctx := context.Background()
	if err := recorder.Record(ctx, Event{
		RequestID: "req-empty",
		ActorKey:  "actor-empty",
		Action:    "http.read",
		Resource:  "/audit",
		Method:    http.MethodGet,
		Status:    http.StatusOK,
		Outcome:   OutcomeSuccess,
	}); err != nil {
		t.Fatal(err)
	}
	items, err := recorder.List(ctx, ListQuery{ActorKey: "actor-empty", Limit: 10})
	if err != nil || len(items) != 1 {
		t.Fatalf("list audit events=%#v err=%v", items, err)
	}
	if items[0].Reason != "" || items[0].BeforeState != nil || items[0].AfterState != nil {
		t.Fatalf("absent fields should stay empty: %#v", items[0])
	}
}

func TestRecordRejectsReasonLongerThanLimit(t *testing.T) {
	recorder := New(NewMemoryRepository())
	ctx := context.Background()
	base := Event{
		ActorKey: "actor-limit",
		Action:   "http.mutate",
		Resource: "/users/:publicID/active",
		Method:   http.MethodPost,
		Status:   http.StatusOK,
		Outcome:  OutcomeSuccess,
	}

	valid := base
	valid.Reason = "  " + strings.Repeat("a", 2000) + "  "
	if err := recorder.Record(ctx, valid); err != nil {
		t.Fatalf("2000-character reason should be accepted after trimming: %v", err)
	}

	invalid := base
	invalid.Reason = strings.Repeat("a", 2001)
	if err := recorder.Record(ctx, invalid); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("overlong reason error=%v, want ErrInvalidEvent", err)
	}

	items, err := recorder.List(ctx, ListQuery{ActorKey: "actor-limit", Limit: 10})
	if err != nil || len(items) != 1 {
		t.Fatalf("rejected event should not be stored: %#v err=%v", items, err)
	}
}

func TestMemoryRepositoryClonesStatesOnInsertAndList(t *testing.T) {
	repository := NewMemoryRepository()
	ctx := context.Background()
	before := map[string]any{"nested": map[string]any{"status": "old"}}
	after := map[string]any{"items": []any{map[string]any{"id": 1}}}
	inserted, err := repository.Insert(ctx, AuditRecord{
		OccurredAt:  time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC),
		RequestID:   "req-clone",
		Action:      ActionHTTPMutate,
		Outcome:     OutcomeSuccess,
		Reason:      "direct",
		BeforeState: before,
		AfterState:  after,
	})
	if err != nil {
		t.Fatal(err)
	}
	before["nested"].(map[string]any)["status"] = "mutated"
	after["items"].([]any)[0].(map[string]any)["id"] = 2
	inserted.BeforeState["nested"].(map[string]any)["status"] = "mutated"

	records, err := repository.List(ctx, RepositoryQuery{Limit: 10})
	if err != nil || len(records) != 1 {
		t.Fatalf("list records=%#v err=%v", records, err)
	}
	if records[0].Reason != "direct" ||
		records[0].BeforeState["nested"].(map[string]any)["status"] != "old" ||
		records[0].AfterState["items"].([]any)[0].(map[string]any)["id"] != 1 {
		t.Fatalf("inserted state was mutated through caller map: %#v", records[0])
	}
	records[0].BeforeState["nested"].(map[string]any)["status"] = "list-mutated"
	records[0].AfterState["items"].([]any)[0].(map[string]any)["id"] = 99

	records, err = repository.List(ctx, RepositoryQuery{Limit: 10})
	if err != nil || len(records) != 1 {
		t.Fatalf("list records=%#v err=%v", records, err)
	}
	if records[0].BeforeState["nested"].(map[string]any)["status"] != "old" ||
		records[0].AfterState["items"].([]any)[0].(map[string]any)["id"] != 1 {
		t.Fatalf("listed state was mutated through returned map: %#v", records[0])
	}
}
