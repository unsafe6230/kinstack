-- name: ReserveIdempotency :one
INSERT INTO idempotency_record (
    public_id, scope, key, request_hash, expires_at
) VALUES (
    sqlc.arg('public_id'), sqlc.arg('scope'), sqlc.arg('key'),
    sqlc.arg('request_hash'), sqlc.arg('expires_at')
)
ON CONFLICT (scope, key) DO UPDATE SET key = EXCLUDED.key
RETURNING id, public_id, request_hash, response_status, response_body,
          (xmax = 0) AS inserted;

-- name: CompleteIdempotency :exec
UPDATE idempotency_record
SET response_status = sqlc.arg('response_status'),
    response_body = sqlc.arg('response_body')
WHERE id = sqlc.arg('id');

-- name: DeleteIdempotency :exec
DELETE FROM idempotency_record WHERE id = sqlc.arg('id');

-- name: DeleteExpiredIdempotency :execrows
DELETE FROM idempotency_record WHERE expires_at < now();
