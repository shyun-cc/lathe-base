-- +goose Up
CREATE TABLE inspection_mutations (
    actor_id uuid NOT NULL,
    request_key uuid NOT NULL,
    digest bytea NOT NULL,
    result jsonb NOT NULL,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY(actor_id,request_key)
);

-- +goose Down
DROP TABLE inspection_mutations;
