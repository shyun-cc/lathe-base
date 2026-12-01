-- +goose Up
CREATE TABLE equipment_inspections (
    id uuid primary key default uuidv7(),
    dept_id uuid not null,
    note text not null,
    status smallint not null default 10 check(status in(10,20,40)),
    version bigint not null default 1
);


-- +goose Down
DROP TABLE equipment_inspections;
