-- +goose Up
CREATE TABLE task_definitions (
    task_key text primary key,
    allow_execute boolean not null default false,
    max_concurrency integer not null check(max_concurrency>0),
    external_effect boolean not null default false
);


-- +goose Down
DROP TABLE task_definitions;
