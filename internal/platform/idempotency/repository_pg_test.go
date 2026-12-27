package idempotency

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"kinstack/internal/pkg/publicid"
	"kinstack/internal/platform/database"

	_ "github.com/lib/pq"
)

func idempotencyTestStore(t *testing.T) (*SQLStore, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Skipf("PostgreSQL is unavailable: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Skipf("PostgreSQL is unavailable: %v", err)
	}
	var table string
	if err := db.QueryRowContext(ctx, `SELECT to_regclass('idempotency_record')`).
		Scan(&table); err != nil || table == "" {
		t.Skip("the idempotency migration is not applied")
	}
	store, err := NewSQLStore(RepositoryDependency{DB: db})
	if err != nil {
		t.Fatalf("build store: %v", err)
	}
	t.Cleanup(func() {
		_ = store.Close()
		_ = db.Close()
	})
	return store, db
}

func TestSQLReserveCompleteReplayAndRelease(t *testing.T) {
	store, db := idempotencyTestStore(t)
	ctx := context.Background()
	scope := fmt.Sprintf("test-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM idempotency_record WHERE scope = $1`, scope)
	})

	input := ReserveInput{
		PublicID:    publicid.MustNew(),
		Scope:       scope,
		Key:         "key-1",
		RequestHash: "hash-a",
		ExpiresAt:   time.Now().Add(time.Hour),
	}
	first, inserted, err := store.Reserve(ctx, input)
	if err != nil || !inserted {
		t.Fatalf("first reserve: inserted=%v err=%v", inserted, err)
	}
	if err := store.Complete(ctx, first.ID, 201, `{"data":{"ok":true}}`); err != nil {
		t.Fatalf("complete: %v", err)
	}

	differentHash := input
	differentHash.PublicID = publicid.MustNew()
	differentHash.RequestHash = "hash-b"
	replay, inserted, err := store.Reserve(ctx, differentHash)
	if err != nil || inserted {
		t.Fatalf("second reserve should replay: inserted=%v err=%v", inserted, err)
	}
	if replay.ID != first.ID || replay.RequestHash != "hash-a" {
		t.Fatalf("replay lost the original record: %+v", replay)
	}
	if replay.ResponseStatus != 201 || replay.ResponseBody != `{"data":{"ok":true}}` {
		t.Fatalf("replay lost the response: %+v", replay)
	}

	if err := store.Release(ctx, first.ID); err != nil {
		t.Fatalf("release: %v", err)
	}
	reinserted := input
	reinserted.PublicID = publicid.MustNew()
	_, inserted, err = store.Reserve(ctx, reinserted)
	if err != nil || !inserted {
		t.Fatalf("reserve after release should insert: inserted=%v err=%v", inserted, err)
	}
}

func TestSQLReserveClassifiesUniqueViolation(t *testing.T) {
	store, db := idempotencyTestStore(t)
	ctx := context.Background()
	scopeA := fmt.Sprintf("test-a-%d", time.Now().UnixNano())
	scopeB := fmt.Sprintf("test-b-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = db.Exec(
			`DELETE FROM idempotency_record WHERE scope IN ($1, $2)`,
			scopeA,
			scopeB,
		)
	})

	publicID := publicid.MustNew()
	if _, inserted, err := store.Reserve(ctx, ReserveInput{
		PublicID:    publicID,
		Scope:       scopeA,
		Key:         "key",
		RequestHash: "hash-a",
		ExpiresAt:   time.Now().Add(time.Hour),
	}); err != nil || !inserted {
		t.Fatalf("seed reserve: inserted=%v err=%v", inserted, err)
	}

	_, _, err := store.Reserve(ctx, ReserveInput{
		PublicID:    publicID,
		Scope:       scopeB,
		Key:         "key",
		RequestHash: "hash-b",
		ExpiresAt:   time.Now().Add(time.Hour),
	})
	if err == nil {
		t.Fatal("reusing a public ID must fail")
	}
	if !database.IsUniqueViolation(err) {
		t.Fatalf("error is not a unique violation: %v", err)
	}
	if got := database.SQLState(err); got != "23505" {
		t.Fatalf("SQLState=%q, want 23505", got)
	}
	if database.ConstraintName(err) == "" {
		t.Fatalf("constraint name was not preserved: %v", err)
	}
}
