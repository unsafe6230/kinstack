package idempotency

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryStoreReserveOnlyCreatesOnce(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	input := ReserveInput{
		PublicID:    "public-1",
		Scope:       "items.create",
		Key:         "key-1",
		RequestHash: "hash-a",
		ExpiresAt:   time.Now().Add(time.Hour),
	}

	first, inserted, err := store.Reserve(ctx, input)
	if err != nil || !inserted {
		t.Fatalf("first reserve: inserted=%v err=%v", inserted, err)
	}
	if first.ID == 0 || first.RequestHash != "hash-a" {
		t.Fatalf("unexpected first record: %+v", first)
	}

	replay, inserted, err := store.Reserve(ctx, input)
	if err != nil || inserted {
		t.Fatalf("second reserve must not insert: inserted=%v err=%v", inserted, err)
	}
	if replay.ID != first.ID || replay.RequestHash != first.RequestHash {
		t.Fatalf("second reserve returned %+v, want %+v", replay, first)
	}

	otherScope := input
	otherScope.Scope = "items.update"
	other, inserted, err := store.Reserve(ctx, otherScope)
	if err != nil || !inserted || other.ID == first.ID {
		t.Fatalf(
			"same key in another scope should insert: %+v inserted=%v err=%v",
			other,
			inserted,
			err,
		)
	}
}

func TestMemoryStoreCompleteAndRelease(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	input := ReserveInput{
		PublicID: "public-1", Scope: "s", Key: "k", RequestHash: "h",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	record, _, err := store.Reserve(ctx, input)
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if err := store.Complete(ctx, record.ID, 201, `{"ok":true}`); err != nil {
		t.Fatalf("complete: %v", err)
	}
	completed, inserted, err := store.Reserve(ctx, input)
	if err != nil || inserted {
		t.Fatalf("reserve after complete: inserted=%v err=%v", inserted, err)
	}
	if completed.ResponseStatus != 201 || completed.ResponseBody != `{"ok":true}` {
		t.Fatalf("complete was not stored: %+v", completed)
	}

	if err := store.Release(ctx, record.ID); err != nil {
		t.Fatalf("release: %v", err)
	}
	reinserted, inserted, err := store.Reserve(ctx, input)
	if err != nil || !inserted || reinserted.ID == record.ID {
		t.Fatalf(
			"reserve after release should insert a new record: %+v inserted=%v err=%v",
			reinserted,
			inserted,
			err,
		)
	}
}

func TestMemoryStoreHonorsContextCancellation(t *testing.T) {
	store := NewMemoryStore()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := store.Reserve(ctx, ReserveInput{}); err == nil {
		t.Fatal("reserve should return context cancellation")
	}
	if err := store.Complete(ctx, 1, 200, "{}"); err == nil {
		t.Fatal("complete should return context cancellation")
	}
	if err := store.Release(ctx, 1); err == nil {
		t.Fatal("release should return context cancellation")
	}
}

func TestMemoryStoreConcurrentReserveHasOneWinner(t *testing.T) {
	store := NewMemoryStore()
	input := ReserveInput{
		PublicID: "public-1", Scope: "s", Key: "k", RequestHash: "h",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	const workers = 32
	var winners atomic.Int32
	ids := make(chan int64, workers)
	var group sync.WaitGroup
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			record, inserted, err := store.Reserve(context.Background(), input)
			if err != nil {
				t.Errorf("reserve: %v", err)
				return
			}
			if inserted {
				winners.Add(1)
			}
			ids <- record.ID
		}()
	}
	group.Wait()
	close(ids)
	winner := int64(0)
	for id := range ids {
		if winner == 0 {
			winner = id
		}
		if id != winner {
			t.Fatalf("concurrent reserve returned id %d, want %d", id, winner)
		}
	}
	if got := winners.Load(); got != 1 {
		t.Fatalf("winners=%d, want 1", got)
	}
}
