-- +goose Up
CREATE TABLE inventory_source_receipts (
    domain text not null check(domain in('material','product')),
    source_type text not null,
    source_id uuid not null,
    action text not null check(action in('confirm_in','confirm_out')),
    payload jsonb not null,
    stock_document_id uuid not null,
    primary key(domain,source_type,source_id,action)
);


-- +goose Down
DROP TABLE inventory_source_receipts;
