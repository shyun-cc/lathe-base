// Package inventory serializes source documents across warehouses and line sets.
package inventory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shyun-cc/lathe-base/src/api/pkg/errcode"
	"github.com/shyun-cc/lathe-base/src/api/pkg/inventoryport"
)

var quantity = regexp.MustCompile(`^(0|[1-9][0-9]{0,14})(\.[0-9]{1,3})?$`)

type Posting func(context.Context, *sql.Tx, inventoryport.ConfirmBySourceCmd) (uuid.UUID, error)

// ConfirmTx requires READ COMMITTED. post locks the warehouse and balances and writes its ledger using tx.
func ConfirmTx(ctx context.Context, tx *sql.Tx, domain string, cmd inventoryport.ConfirmBySourceCmd, post Posting) (uuid.UUID, error) {
	doc := cmd.Doc
	if (domain != "material" && domain != "product") || (doc.PortAction != "confirm_in" && doc.PortAction != "confirm_out") || doc.UpstreamDocID == uuid.Nil || doc.UpstreamDocType == "" || cmd.WarehouseID == uuid.Nil || cmd.DocumentDate.IsZero() || cmd.ReasonCode == "" || len(cmd.Lines) == 0 {
		return uuid.Nil, errcode.InvalidInput
	}
	lines := append([]inventoryport.StockMoveLineCmd(nil), cmd.Lines...)
	sort.Slice(lines, func(i, j int) bool { return lines[i].UpstreamLineID.String() < lines[j].UpstreamLineID.String() })
	for i, line := range lines {
		if line.ItemID == uuid.Nil || line.UpstreamLineID == uuid.Nil || (i > 0 && lines[i-1].UpstreamLineID == line.UpstreamLineID) || !quantity.MatchString(line.Qty) {
			return uuid.Nil, errcode.InvalidInput
		}
		if strings.Contains(line.Qty, ".") {
			lines[i].Qty = strings.TrimSuffix(strings.TrimRight(line.Qty, "0"), ".")
		}
		if lines[i].Qty == "0" {
			return uuid.Nil, errcode.InvalidInput
		}
	}
	// Keep the entire batch identity, independent of request ordering and decimal spelling.
	cmd.Lines = lines
	type lineIdentity struct {
		Line, Item uuid.UUID
		Qty        string
	}
	identity := struct {
		Warehouse    uuid.UUID
		Date, Reason string
		Lines        []lineIdentity
	}{Warehouse: cmd.WarehouseID, Date: cmd.DocumentDate.In(time.FixedZone("Asia/Shanghai", 8*3600)).Format(time.DateOnly), Reason: cmd.ReasonCode}
	for _, line := range lines {
		identity.Lines = append(identity.Lines, lineIdentity{line.UpstreamLineID, line.ItemID, line.Qty})
	}
	payload, err := json.Marshal(identity)
	if err != nil {
		return uuid.Nil, err
	}
	key := "inv_port:" + domain + ":" + doc.UpstreamDocType + ":" + doc.UpstreamDocID.String() + ":" + doc.PortAction
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", key); err != nil {
		return uuid.Nil, err
	}
	args := []any{domain, doc.UpstreamDocType, doc.UpstreamDocID, doc.PortAction, string(payload)}
	var id uuid.UUID
	var match bool
	err = tx.QueryRowContext(ctx, `SELECT stock_document_id,payload=$5::jsonb FROM inventory_source_receipts WHERE domain=$1 AND source_type=$2 AND source_id=$3 AND action=$4`, args...).Scan(&id, &match)
	if err == nil {
		if !match {
			return uuid.Nil, errcode.PayloadConflict
		}
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, err
	}
	id, err = post(ctx, tx, cmd)
	if err != nil {
		return uuid.Nil, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO inventory_source_receipts(domain,source_type,source_id,action,payload,stock_document_id) VALUES($1,$2,$3,$4,$5,$6)", append(args, id)...)
	return id, err
}
