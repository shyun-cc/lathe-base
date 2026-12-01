package inventoryport

import (
	"context"
	"database/sql"
)

type transactionKey struct{}

// WithTransaction carries the upstream owner's transaction into an inventory port.
func WithTransaction(ctx context.Context, tx *sql.Tx) context.Context {
	return context.WithValue(ctx, transactionKey{}, tx)
}
func Transaction(ctx context.Context) (*sql.Tx, bool) {
	tx, ok := ctx.Value(transactionKey{}).(*sql.Tx)
	return tx, ok && tx != nil
}
