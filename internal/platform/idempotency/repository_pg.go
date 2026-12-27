package idempotency

import (
	"context"
	"database/sql"
	"fmt"

	"kinstack/internal/pkg/assert"
	"kinstack/internal/platform/database"
	idempotencysqlc "kinstack/internal/platform/idempotency/sqlc"
)

type SQLStore struct {
	queries *idempotencysqlc.Queries
}

var _ Store = (*SQLStore)(nil)

type RepositoryDependency struct {
	DB *sql.DB
}

func NewSQLStore(dependency RepositoryDependency) (*SQLStore, error) {
	assert.Assert(dependency.DB != nil, "idempotency database is required")

	queries, err := idempotencysqlc.Prepare(context.Background(), dependency.DB)
	if err != nil {
		return nil, fmt.Errorf("prepare idempotency queries: %w", err)
	}
	return &SQLStore{queries: queries}, nil
}

func (s *SQLStore) Close() error {
	if s == nil {
		return nil
	}
	return s.queries.Close()
}

func (s *SQLStore) Reserve(
	ctx context.Context,
	input ReserveInput,
) (Record, bool, error) {
	row, err := s.queries.ReserveIdempotency(ctx, idempotencysqlc.ReserveIdempotencyParams{
		PublicID:    input.PublicID,
		Scope:       input.Scope,
		Key:         input.Key,
		RequestHash: input.RequestHash,
		ExpiresAt:   input.ExpiresAt,
	})
	if database.IsUniqueViolation(err) {
		return Record{}, false, fmt.Errorf(
			"reserve idempotency key (%s): %w",
			database.ConstraintName(err),
			err,
		)
	}
	if err != nil {
		return Record{}, false, fmt.Errorf("reserve idempotency key: %w", err)
	}
	return Record{
		ID:             row.ID,
		RequestHash:    row.RequestHash,
		ResponseStatus: int(row.ResponseStatus),
		ResponseBody:   row.ResponseBody,
	}, row.Inserted, nil
}

func (s *SQLStore) Complete(
	ctx context.Context,
	id int64,
	status int,
	body string,
) error {
	if err := s.queries.CompleteIdempotency(
		ctx,
		idempotencysqlc.CompleteIdempotencyParams{
			ID:             id,
			ResponseStatus: int32(status),
			ResponseBody:   body,
		},
	); err != nil {
		return fmt.Errorf("complete idempotency key: %w", err)
	}
	return nil
}

func (s *SQLStore) Release(ctx context.Context, id int64) error {
	if err := s.queries.DeleteIdempotency(ctx, id); err != nil {
		return fmt.Errorf("release idempotency key: %w", err)
	}
	return nil
}
