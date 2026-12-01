-- +goose Up
CREATE TABLE lathe_schema_epoch (
    epoch text primary key default 'v1.0' check(epoch='v1.0')
);


-- +goose Down
DROP TABLE lathe_schema_epoch;
