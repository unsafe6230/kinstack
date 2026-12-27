-- +goose Up
-- Generic request idempotency: a repeated key inside the same scope replays
-- the first completed response, while an unfinished reservation conflicts.
CREATE TABLE idempotency_record (
    id BIGSERIAL PRIMARY KEY,
    public_id TEXT NOT NULL UNIQUE,
    scope TEXT NOT NULL,
    key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    response_status INTEGER NOT NULL DEFAULT 0,
    response_body TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT idempotency_record_scope_key_key UNIQUE (scope, key)
);

CREATE INDEX idempotency_record_expires_at_idx ON idempotency_record (expires_at);

-- +goose Down
DROP TABLE idempotency_record;
