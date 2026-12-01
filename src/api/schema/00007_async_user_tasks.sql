-- +goose Up
CREATE TABLE async_user_tasks (
    run_id uuid primary key references task_runs,
    published_attempt_no bigint,
    object_key text
);


-- +goose Down
DROP TABLE async_user_tasks;
