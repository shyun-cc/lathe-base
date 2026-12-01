-- +goose Up
CREATE TABLE attachment_objects (
    id uuid primary key,
    sha256 bytea not null check(octet_length(sha256)=32),
    size_bytes bigint not null check(size_bytes>0),
    status smallint not null check(status in(20,40,50))
);
CREATE UNIQUE INDEX attachment_active_digest ON attachment_objects(sha256) WHERE status=20;

-- +goose Down
DROP TABLE attachment_objects;
