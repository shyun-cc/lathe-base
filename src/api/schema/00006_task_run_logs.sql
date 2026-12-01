-- +goose Up
CREATE TABLE task_run_logs (
    id uuid primary key default uuidv7(),
    run_id uuid not null references task_runs,
    attempt_no bigint not null,
    message text not null
);


-- +goose Down
DROP TABLE task_run_logs;
