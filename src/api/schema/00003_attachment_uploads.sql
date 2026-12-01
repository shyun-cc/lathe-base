-- +goose Up
CREATE TABLE attachment_uploads (
    id uuid primary key default uuidv7(),
    owner_id uuid not null,
    purpose text not null,
    expires_at timestamptz not null,
    status smallint not null default 10 check(status in(10,20,30,40)),
    object_id uuid references attachment_objects,
    check((status=10 and object_id is null) or (status in(20,30) and object_id is not null) or status=40)
);


-- +goose Down
DROP TABLE attachment_uploads;
