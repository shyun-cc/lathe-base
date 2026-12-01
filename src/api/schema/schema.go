// Package schema owns the v1 migration epoch.
package schema

import (
	"context"
	"database/sql"
	"embed"
	"errors"

	"github.com/shyun-cc/shw-gf-lib/migrate"
)

//go:embed *.sql
var files embed.FS

func Up(ctx context.Context, db *sql.DB) error {
	var foreign bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname=current_schema())
 AND to_regclass(format('%I.lathe_schema_epoch',current_schema())) IS NULL`).Scan(&foreign)
	if err != nil {
		return err
	}
	if foreign {
		return errors.New("v1 requires an empty database or existing v1 schema")
	}
	runner, err := migrate.New(migrate.Config{FS: files, Dialect: migrate.DialectPostgres, DB: func() (*sql.DB, error) { return db, nil }})
	if err != nil {
		return err
	}
	return runner.Up(ctx)
}
