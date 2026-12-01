package inventory

import (
	"context"
	"database/sql"
	"errors"
	"github.com/google/uuid"
	"github.com/shyun-cc/lathe-base/src/api/pkg/errcode"
	"github.com/shyun-cc/lathe-base/src/api/pkg/inventoryport"
)

// Port binds one inventory domain's posting and reversal handlers to the upstream transaction.
type Port struct {
	Domain  string
	Post    Posting
	Reverse func(context.Context, *sql.Tx, inventoryport.UpstreamDocRef, uuid.UUID, string) error
}

var _ inventoryport.ProductInventoryPort = Port{}
var _ inventoryport.MaterialInventoryPort = Port{}
var errMissingTx = errors.New("inventory port requires the upstream transaction")

func (p Port) confirm(ctx context.Context, cmd inventoryport.ConfirmBySourceCmd, action string) (uuid.UUID, error) {
	tx, ok := inventoryport.Transaction(ctx)
	if !ok {
		return uuid.Nil, errMissingTx
	}
	if cmd.Doc.PortAction != action {
		return uuid.Nil, errcode.InvalidInput
	}
	return ConfirmTx(ctx, tx, p.Domain, cmd, p.Post)
}
func (p Port) ConfirmInboundBySourceTx(ctx context.Context, cmd inventoryport.ConfirmBySourceCmd) (uuid.UUID, error) {
	return p.confirm(ctx, cmd, "confirm_in")
}
func (p Port) ConfirmOutboundBySourceTx(ctx context.Context, cmd inventoryport.ConfirmBySourceCmd) (uuid.UUID, error) {
	return p.confirm(ctx, cmd, "confirm_out")
}
func (p Port) ReverseBySourceTx(ctx context.Context, doc inventoryport.UpstreamDocRef, actor uuid.UUID, reason string) error {
	tx, ok := inventoryport.Transaction(ctx)
	if !ok {
		return errMissingTx
	}
	return p.Reverse(ctx, tx, doc, actor, reason)
}
