package audit

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestSQLRepositoryReadsReasonAndStateSnapshots(t *testing.T) {
	dsn := os.Getenv("KINSTACK_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("DATABASE_URL is not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Skipf("PostgreSQL is unavailable: %v", err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Skipf("PostgreSQL is unavailable: %v", err)
	}
	var table string
	if err := db.QueryRowContext(ctx, `SELECT to_regclass('audit_events')`).
		Scan(&table); err != nil ||
		table == "" {
		t.Skip("audit events migration is not applied")
	}

	actor := fmt.Sprintf("actor-feature-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM audit_events WHERE actor_key = $1`, actor)
	})
	if _, err := db.ExecContext(ctx, `
		INSERT INTO audit_events (
			occurred_at, request_id, actor_key, action, resource, method,
			status, outcome, reason, before_state, after_state, metadata
		) VALUES
			(now(), 'req-state', $1, 'http.mutate', '/users/:publicID/active', 'POST',
			 200, 'success', 'approved by finance',
			 '{"status":"pending","nested":{"active":false}}'::jsonb,
			 '{"status":"approved","nested":{"active":true}}'::jsonb,
			 '{}'::jsonb),
			(now(), 'req-empty', $1, 'http.read', '/audit', 'GET',
			 200, 'success', '', NULL, NULL, '{}'::jsonb)
	`, actor); err != nil {
		t.Fatalf("insert audit events: %v", err)
	}

	repository, err := NewSQLRepository(RepositoryDependency{DB: db})
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()
	page, err := repository.List(ctx, Query{ActorKey: actor})
	if err != nil {
		t.Fatalf("list audit events: %v", err)
	}
	if page.Total != 2 || len(page.Entries) != 2 {
		t.Fatalf("page=%#v", page)
	}
	byRequest := map[string]Entry{}
	for _, entry := range page.Entries {
		byRequest[entry.RequestID] = entry
	}
	state := byRequest["req-state"]
	if state.Reason != "approved by finance" ||
		state.BeforeState["status"] != "pending" ||
		state.AfterState["status"] != "approved" ||
		state.BeforeState["nested"].(map[string]any)["active"] != false ||
		state.AfterState["nested"].(map[string]any)["active"] != true {
		t.Fatalf("state entry=%#v", state)
	}
	plain := byRequest["req-empty"]
	if plain.Reason != "" || plain.BeforeState != nil || plain.AfterState != nil {
		t.Fatalf("empty entry=%#v", plain)
	}
}
