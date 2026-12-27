-- +goose Up
-- An audit trail that records what changed without why or the state around the
-- change cannot reconstruct a disputed decision. Reason explains the intent;
-- before_state and after_state capture the snapshots needed to replay it.
ALTER TABLE audit_events ADD COLUMN reason TEXT NOT NULL DEFAULT '';
ALTER TABLE audit_events ADD COLUMN before_state JSONB;
ALTER TABLE audit_events ADD COLUMN after_state JSONB;

-- +goose Down
ALTER TABLE audit_events DROP COLUMN IF EXISTS after_state;
ALTER TABLE audit_events DROP COLUMN IF EXISTS before_state;
ALTER TABLE audit_events DROP COLUMN IF EXISTS reason;
