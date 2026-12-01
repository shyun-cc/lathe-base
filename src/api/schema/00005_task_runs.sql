-- +goose Up
CREATE TABLE task_runs (
    id uuid primary key default uuidv7(),
    task_key text not null references task_definitions,
    status text not null default 'pending' check(status in('pending','running','succeeded','abnormal','needs_check')),
    current_attempt_no bigint not null default 0,
    first_started_at timestamptz,
    lease_expires_at timestamptz,
    check((status='running')=(lease_expires_at is not null))
);
CREATE INDEX task_claim_queue ON task_runs(task_key,status,id);

-- +goose Down
DROP TABLE task_runs;
