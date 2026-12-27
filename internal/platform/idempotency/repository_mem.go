package idempotency

import (
	"context"
	"sync"
)

type memoryKey struct {
	scope string
	key   string
}

// MemoryStore is used by deterministic tests. It models the unique (scope, key)
// constraint with one mutex.
type MemoryStore struct {
	mu      sync.Mutex
	records map[memoryKey]Record
	nextID  int64
}

var _ Store = (*MemoryStore)(nil)

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{records: make(map[memoryKey]Record)}
}

func (s *MemoryStore) Reserve(
	ctx context.Context,
	input ReserveInput,
) (Record, bool, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	compound := memoryKey{scope: input.Scope, key: input.Key}
	if record, ok := s.records[compound]; ok {
		return record, false, nil
	}
	s.nextID++
	record := Record{ID: s.nextID, RequestHash: input.RequestHash}
	s.records[compound] = record
	return record, true, nil
}

func (s *MemoryStore) Complete(
	ctx context.Context,
	id int64,
	status int,
	body string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	for key, record := range s.records {
		if record.ID == id {
			record.ResponseStatus = status
			record.ResponseBody = body
			s.records[key] = record
			return nil
		}
	}
	return nil
}

func (s *MemoryStore) Release(ctx context.Context, id int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	for key, record := range s.records {
		if record.ID == id {
			delete(s.records, key)
			return nil
		}
	}
	return nil
}
