package audit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"kinstack/internal/pkg/pagination"
	"kinstack/internal/platform/exportcsv"
)

func newSeededRepository() *MemoryRepository {
	repository := NewMemoryRepository()
	base := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	repository.Seed(Entry{
		OccurredAt: base,
		RequestID:  "req-read",
		ActorKey:   "actor-1",
		Action:     "http.read",
		Resource:   "/users",
		Method:     "GET",
		Status:     200,
		Outcome:    "success",
		Metadata:   map[string]string{"source": "http"},
	})
	repository.Seed(Entry{
		OccurredAt: base.Add(time.Minute),
		RequestID:  "req-mutate",
		ActorKey:   "actor-1",
		Action:     "http.mutate",
		Resource:   "/users/:publicID/active",
		Method:     "POST",
		Status:     409,
		Outcome:    "failure",
	})
	repository.Seed(Entry{
		OccurredAt: base.Add(2 * time.Minute),
		RequestID:  "req-other",
		ActorKey:   "actor-2",
		Action:     "http.read",
		Resource:   "/access",
		Method:     "GET",
		Status:     200,
		Outcome:    "success",
	})
	return repository
}

func newTestService() *Service {
	return NewService(ServiceDependency{Repository: newSeededRepository()})
}

func TestListReturnsNewestFirst(t *testing.T) {
	service := newTestService()
	props, err := service.List(context.Background(), FilterRequest{})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if props.Page.Total != 3 || len(props.Entries) != 3 {
		t.Fatalf("unexpected page: %#v", props)
	}
	if props.Entries[0].RequestID != "req-other" || props.Entries[2].RequestID != "req-read" {
		t.Fatalf("expected newest-first ordering: %#v", props.Entries)
	}
	if props.Page.PerPage != pagination.DefaultPerPage || props.Page.Page != 1 ||
		props.Page.TotalPages != 1 {
		t.Fatalf("unexpected pagination: %#v", props)
	}
}

func TestListFiltersByActorAndOutcome(t *testing.T) {
	service := newTestService()
	props, err := service.List(context.Background(), FilterRequest{
		ActorKey: "actor-1",
		Outcome:  "failure",
	})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if props.Page.Total != 1 || len(props.Entries) != 1 ||
		props.Entries[0].RequestID != "req-mutate" {
		t.Fatalf("unexpected filtered page: %#v", props)
	}
}

func TestListSearchMatchesResource(t *testing.T) {
	service := newTestService()
	props, err := service.List(context.Background(), FilterRequest{Search: "access"})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if props.Page.Total != 1 || props.Entries[0].ActorKey != "actor-2" {
		t.Fatalf("unexpected search page: %#v", props)
	}
}

func TestListPaginates(t *testing.T) {
	service := newTestService()
	props, err := service.List(context.Background(), FilterRequest{Page: 2, PerPage: 2})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if props.Page.Total != 3 || props.Page.TotalPages != 2 || props.Page.Page != 2 ||
		len(props.Entries) != 1 {
		t.Fatalf("unexpected pagination: %#v", props)
	}
}

func TestListRejectsUnknownFilters(t *testing.T) {
	service := newTestService()
	for name, request := range map[string]FilterRequest{
		"action":  {Action: "http.delete"},
		"outcome": {Outcome: "maybe"},
		"date":    {From: "01-02-2026"},
	} {
		if _, err := service.List(context.Background(), request); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%s: expected invalid input, got %v", name, err)
		}
	}
}

func TestListFiltersByDateRange(t *testing.T) {
	service := newTestService()
	props, err := service.List(context.Background(), FilterRequest{
		From: "2026-02-01",
		To:   "2026-02-01",
	})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if props.Page.Total != 3 {
		t.Fatalf("expected same-day entries, got %#v", props)
	}
	props, err = service.List(context.Background(), FilterRequest{From: "2026-02-02"})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if props.Page.Total != 0 {
		t.Fatalf("expected empty future range, got %#v", props)
	}
}

func TestListDefaultsAndClampsPerPage(t *testing.T) {
	service := newTestService()

	props, err := service.List(context.Background(), FilterRequest{})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if props.Page.PerPage != pagination.DefaultPerPage {
		t.Fatalf("expected the package default, got %d", props.Page.PerPage)
	}

	props, err = service.List(context.Background(), FilterRequest{PerPage: 10})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if props.Page.PerPage != 10 {
		t.Fatalf("explicit per_page must win, got %d", props.Page.PerPage)
	}

	props, err = service.List(
		context.Background(),
		FilterRequest{PerPage: pagination.PerPageMax + 1},
	)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if props.Page.PerPage != pagination.PerPageMax {
		t.Fatalf("per_page must clamp to the cap, got %d", props.Page.PerPage)
	}
}

func TestListEchoesRequestedDateBounds(t *testing.T) {
	service := newTestService()
	props, err := service.List(context.Background(), FilterRequest{
		From: "2026-02-01",
		To:   "2026-02-01",
	})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	// A date-only `to` is expanded to an exclusive end-of-day instant for the
	// query, but the page must keep showing the inclusive day the user picked.
	if props.Filters.To != "2026-02-01" || props.Filters.From != "2026-02-01" {
		t.Fatalf("expected requested bounds, got %#v", props.Filters)
	}

	props, err = service.List(context.Background(), FilterRequest{To: "2026-02-01T06:00:00Z"})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if props.Filters.To != "2026-02-01T06:00:00Z" {
		t.Fatalf("expected exact instant, got %q", props.Filters.To)
	}
}

func TestListMapsReasonAndStateSnapshots(t *testing.T) {
	repository := NewMemoryRepository()
	base := time.Date(2026, 2, 3, 10, 0, 0, 0, time.UTC)
	before := map[string]any{
		"status": "pending",
		"roles":  []any{map[string]any{"code": "viewer"}},
	}
	after := map[string]any{
		"status": "approved",
		"roles":  []any{map[string]any{"code": "auditor"}},
	}
	repository.Seed(Entry{
		OccurredAt:  base,
		RequestID:   "req-state",
		ActorKey:    "actor-state",
		Action:      "http.mutate",
		Resource:    "/access/roles/:code",
		Method:      "PATCH",
		Status:      200,
		Outcome:     "success",
		Reason:      "approved by finance",
		BeforeState: before,
		AfterState:  after,
	})
	repository.Seed(Entry{
		OccurredAt: base.Add(time.Minute),
		RequestID:  "req-plain",
		ActorKey:   "actor-state",
		Action:     "http.read",
		Resource:   "/audit",
		Method:     "GET",
		Status:     200,
		Outcome:    "success",
	})
	before["status"] = "mutated"
	after["roles"].([]any)[0].(map[string]any)["code"] = "mutated"

	service := NewService(ServiceDependency{Repository: repository})
	props, err := service.List(context.Background(), FilterRequest{
		ActorKey: "actor-state",
		PerPage:  10,
	})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if len(props.Entries) != 2 {
		t.Fatalf("entries=%#v", props.Entries)
	}

	byRequest := map[string]EntryDTO{}
	for _, entry := range props.Entries {
		byRequest[entry.RequestID] = entry
	}
	state := byRequest["req-state"]
	if state.Reason != "approved by finance" ||
		state.BeforeState["status"] != "pending" ||
		state.AfterState["status"] != "approved" ||
		state.BeforeState["roles"].([]any)[0].(map[string]any)["code"] != "viewer" ||
		state.AfterState["roles"].([]any)[0].(map[string]any)["code"] != "auditor" ||
		state.Metadata != nil {
		t.Fatalf("state entry DTO=%#v", state)
	}
	plain := byRequest["req-plain"]
	if plain.Reason != "" || plain.BeforeState != nil || plain.AfterState != nil ||
		plain.Metadata != nil {
		t.Fatalf("plain entry DTO=%#v", plain)
	}

	state.BeforeState["status"] = "mutated-after-list"
	state.BeforeState["roles"].([]any)[0].(map[string]any)["code"] = "mutated-after-list"
	props, err = service.List(context.Background(), FilterRequest{
		ActorKey: "actor-state",
		PerPage:  10,
	})
	if err != nil {
		t.Fatalf("list audit again: %v", err)
	}
	for _, entry := range props.Entries {
		if entry.RequestID == "req-state" &&
			(entry.BeforeState["status"] != "pending" ||
				entry.BeforeState["roles"].([]any)[0].(map[string]any)["code"] != "viewer") {
			t.Fatalf("listed state was mutated through DTO: %#v", entry)
		}
	}
}

func TestMemoryRepositoryClonesStates(t *testing.T) {
	repository := NewMemoryRepository()
	before := map[string]any{"nested": map[string]any{"status": "old"}}
	after := map[string]any{"items": []any{map[string]any{"id": 1}}}
	repository.Seed(Entry{
		OccurredAt:  time.Date(2026, 2, 4, 10, 0, 0, 0, time.UTC),
		RequestID:   "req-clone",
		ActorKey:    "actor-clone",
		Action:      "http.mutate",
		Resource:    "/users/:publicID/active",
		Method:      "POST",
		Status:      200,
		Outcome:     "success",
		Reason:      "clone check",
		BeforeState: before,
		AfterState:  after,
	})
	before["nested"].(map[string]any)["status"] = "mutated"
	after["items"].([]any)[0].(map[string]any)["id"] = 2

	page, err := repository.List(context.Background(), Query{
		Query:    pagination.Query{Page: 1, PerPage: 10},
		ActorKey: "actor-clone",
	})
	if err != nil || len(page.Entries) != 1 {
		t.Fatalf("list entries=%#v err=%v", page, err)
	}
	if page.Entries[0].Reason != "clone check" ||
		page.Entries[0].BeforeState["nested"].(map[string]any)["status"] != "old" ||
		page.Entries[0].AfterState["items"].([]any)[0].(map[string]any)["id"] != 1 {
		t.Fatalf("seeded state was mutated through caller map: %#v", page.Entries[0])
	}
	page.Entries[0].BeforeState["nested"].(map[string]any)["status"] = "list-mutated"
	page.Entries[0].AfterState["items"].([]any)[0].(map[string]any)["id"] = 99

	page, err = repository.List(context.Background(), Query{
		Query:    pagination.Query{Page: 1, PerPage: 10},
		ActorKey: "actor-clone",
	})
	if err != nil || len(page.Entries) != 1 {
		t.Fatalf("list entries=%#v err=%v", page, err)
	}
	if page.Entries[0].BeforeState["nested"].(map[string]any)["status"] != "old" ||
		page.Entries[0].AfterState["items"].([]any)[0].(map[string]any)["id"] != 1 {
		t.Fatalf("listed state was mutated through returned map: %#v", page.Entries[0])
	}
}

func TestExportRejectsUnknownFilters(t *testing.T) {
	service := newTestService()
	for name, request := range map[string]FilterRequest{
		"action":  {Action: "http.delete"},
		"outcome": {Outcome: "maybe"},
		"date":    {From: "01-02-2026"},
		"search":  {Search: strings.Repeat("x", searchLengthMax+1)},
	} {
		data, filename, err := service.Export(context.Background(), request)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%s: expected invalid input, got %v", name, err)
		}
		if len(data) != 0 || filename != "" {
			t.Fatalf("%s: rejected export leaked data=%q filename=%q", name, data, filename)
		}
	}
}

func TestExportAppliesFilters(t *testing.T) {
	service := newTestService()
	data, filename, err := service.Export(context.Background(), FilterRequest{
		ActorKey: "actor-1",
		Outcome:  "failure",
	})
	if err != nil {
		t.Fatalf("export audit: %v", err)
	}
	if filename != "audit-events.csv" {
		t.Fatalf("filename = %q", filename)
	}
	records, err := exportcsv.Reader(strings.NewReader(string(data))).ReadAll()
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("got %d records, want header + 1: %#v", len(records), records)
	}
	if records[1][2] != "req-mutate" {
		t.Fatalf("unexpected exported row: %#v", records[1])
	}
}

func TestExportPagesThroughAllEntriesInOrder(t *testing.T) {
	repository := NewMemoryRepository()
	base := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	const total = exportPageSize + 3
	for index := 0; index < total; index++ {
		repository.Seed(Entry{
			OccurredAt: base.Add(time.Duration(index) * time.Second),
			RequestID:  fmt.Sprintf("req-%04d", index),
			ActorKey:   "actor-page",
			Action:     "http.read",
			Resource:   "/audit",
			Method:     "GET",
			Status:     200,
			Outcome:    "success",
		})
	}
	service := NewService(ServiceDependency{Repository: repository})
	data, _, err := service.Export(context.Background(), FilterRequest{})
	if err != nil {
		t.Fatalf("export audit: %v", err)
	}
	records, err := exportcsv.Reader(strings.NewReader(string(data))).ReadAll()
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if len(records) != total+1 {
		t.Fatalf("got %d records, want %d", len(records), total+1)
	}
	if got := strings.Join(records[0], ","); got != strings.Join(exportHeader, ",") {
		t.Fatalf("header = %q", got)
	}
	if records[1][2] != fmt.Sprintf("req-%04d", total-1) ||
		records[total][2] != "req-0000" {
		t.Fatalf("unexpected ordering: first=%q last=%q", records[1][2], records[total][2])
	}
	if strings.Contains(string(data), "\r\n") {
		t.Fatalf("export contains CRLF line endings")
	}
}

func TestExportSerialisesSnapshotsAndNeutralisesFormulas(t *testing.T) {
	repository := NewMemoryRepository()
	base := time.Date(2026, 2, 3, 10, 0, 0, 0, time.UTC)
	repository.Seed(Entry{
		OccurredAt: base,
		RequestID:  "req-formula",
		ActorKey:   "+actor",
		Action:     "http.mutate",
		Resource:   "/access/roles/:code",
		Method:     "PATCH",
		Status:     200,
		Outcome:    "success",
		Reason:     "=HYPERLINK(\"http://evil\",\"click\")",
		BeforeState: map[string]any{
			"status": "pending",
			"nested": map[string]any{"active": false},
		},
		AfterState: map[string]any{
			"status": "approved",
		},
		Metadata: map[string]string{
			"source":  "http",
			"command": "=1+1",
		},
	})
	repository.Seed(Entry{
		OccurredAt: base.Add(time.Minute),
		RequestID:  "req-plain",
		ActorKey:   "actor-2",
		Action:     "http.read",
		Resource:   "/audit",
		Method:     "GET",
		Status:     200,
		Outcome:    "success",
		Reason:     "-1500",
	})
	service := NewService(ServiceDependency{Repository: repository})
	data, filename, err := service.Export(context.Background(), FilterRequest{})
	if err != nil {
		t.Fatalf("export audit: %v", err)
	}
	for _, bad := range []string{"\r", "\n"} {
		if strings.Contains(filename, bad) {
			t.Fatalf("unsafe filename %q", filename)
		}
	}
	records, err := exportcsv.Reader(strings.NewReader(string(data))).ReadAll()
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("got %d records: %#v", len(records), records)
	}
	if len(records[0]) != len(exportHeader) {
		t.Fatalf("header width = %d, want %d", len(records[0]), len(exportHeader))
	}
	plain := records[1]
	if plain[2] != "req-plain" || plain[9] != "-1500" {
		t.Fatalf("plain row = %#v", plain)
	}
	formula := records[2]
	if formula[2] != "req-formula" {
		t.Fatalf("formula row = %#v", formula)
	}
	if formula[0] != "1" || formula[1] != "2026-02-03T10:00:00Z" {
		t.Fatalf("id/occurred_at = %#v", formula[:2])
	}
	if formula[3] != "'+actor" {
		t.Fatalf("actor formula not neutralised: %q", formula[3])
	}
	if formula[9] != "'=HYPERLINK(\"http://evil\",\"click\")" {
		t.Fatalf("reason formula not neutralised: %q", formula[9])
	}
	if formula[10] != `{"nested":{"active":false},"status":"pending"}` {
		t.Fatalf("before_state = %q", formula[10])
	}
	if formula[11] != `{"status":"approved"}` {
		t.Fatalf("after_state = %q", formula[11])
	}
	if formula[12] != `{"command":"=1+1","source":"http"}` {
		t.Fatalf("metadata = %q", formula[12])
	}
}

type pageStubRepository struct {
	calls     int
	pages     []int
	maxLimit  int
	totalRows int
}

func (r *pageStubRepository) List(_ context.Context, query Query) (Page, error) {
	r.calls++
	r.pages = append(r.pages, query.Page)
	if query.PerPage > r.maxLimit {
		r.maxLimit = query.PerPage
	}
	entries := make([]Entry, 0, query.PerPage)
	for index := 0; index < query.PerPage; index++ {
		entries = append(entries, Entry{
			ID:         int64(index + 1),
			OccurredAt: time.Date(2026, 2, 3, 10, 0, 0, 0, time.UTC),
			RequestID:  "req-stub",
			Action:     "http.read",
			Outcome:    "success",
		})
	}
	return Page{Entries: entries, Total: r.totalRows}, nil
}

func TestExportCapsRowsAndBoundsPageQueries(t *testing.T) {
	repository := &pageStubRepository{totalRows: 100000}
	service := NewService(ServiceDependency{Repository: repository})
	data, _, err := service.Export(context.Background(), FilterRequest{})
	if err != nil {
		t.Fatalf("export audit: %v", err)
	}
	records, err := exportcsv.Reader(strings.NewReader(string(data))).ReadAll()
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if len(records) != exportRowCap+1 {
		t.Fatalf("got %d records, want %d", len(records), exportRowCap+1)
	}
	if repository.maxLimit != exportPageSize {
		t.Fatalf("page query limit = %d, want %d", repository.maxLimit, exportPageSize)
	}
	wantCalls := exportRowCap / exportPageSize
	if repository.calls != wantCalls {
		t.Fatalf("repository calls = %d, want %d", repository.calls, wantCalls)
	}
	for index, page := range repository.pages {
		if page != index+1 {
			t.Fatalf("page %d requested %d", index+1, page)
		}
	}
}
