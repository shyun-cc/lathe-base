-- +goose Up
CREATE TABLE worker_heartbeats (
    instance_id uuid PRIMARY KEY,
    enabled_workers text[] NOT NULL,
    last_seen_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE worker_heartbeats;
