package inventoryport

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// UpstreamDocRef 仅标识上游履约主单据与端口动作（不含行 ID！）
type UpstreamDocRef struct {
	UpstreamDocType string    // 如 "sales_shipment" 或 "work_order_report"
	UpstreamDocID   uuid.UUID // 本次发货单或报工单主 ID
	UpstreamDocCode string    // 快照单号，如 "SH202612005"
	PortAction      string    // "confirm_in" | "confirm_out"
}

type StockMoveLineCmd struct {
	// UpstreamLineID 为本次具体履约批次明细行 ID（如 sales_shipment_line.id，严禁传总订单行 ID）；
	// 服务端逐行派生唯一事件键：<UpstreamDocType>:<UpstreamDocID>:<UpstreamLineID>:<PortAction>
	UpstreamLineID uuid.UUID
	ItemID         uuid.UUID // material_id 或 product_id
	Qty            string    // decimal string > 0，精度不超过单位 decimal_places
	LotNote        string    // 选填批号文本备注（仅回查展示）
	Remark         string
}

type ConfirmBySourceCmd struct {
	WarehouseID  uuid.UUID
	DocumentDate time.Time // Asia/Shanghai 自然日
	ReasonCode   string    // 纯库存原因码，如 "pick_out" / "finished_in" / "ship_out"
	PartyID      *uuid.UUID
	DeptID       uuid.UUID
	OperatorID   uuid.UUID
	Doc          UpstreamDocRef // 主单与动作上下文
	Lines        []StockMoveLineCmd
}

// 并发互斥、幂等与防篡改规则：
//  1. 端口入口第一步先对共同业务身份 (库存域, UpstreamDocType, UpstreamDocID, PortAction) 施加事务级排他顾问锁
//     pg_advisory_xact_lock(hashtextextended("inv_port:" + domain + ":" + Doc.UpstreamDocType + ":" + Doc.UpstreamDocID + ":" + Doc.PortAction, 0))，
//     即使首次两并发调用携带不同 HTTP Idempotency-Key、不同 WarehouseID 及完全不相交的 UpstreamLineID 集合，也严格串行排队！
//  2. 获锁后立即查询该 (UpstreamDocType, UpstreamDocID, PortAction) 已提交的库存单与流水批次：
//     - 若尚不存在：继续锁仓、锁余额行，仅生成唯一 1 张库存单；
//     - 若已存在：逐项比对 (WarehouseID, DocumentDate, ReasonCode) 及排序后的完整明细集 (UpstreamLineID, ItemID, Qty)——
//     完全一致则幂等重放返回原唯一库存单 ID；任一参数或行集合不同，整单立即回滚返回 40905 冲突！
type ProductInventoryPort interface {
	ConfirmInboundBySourceTx(txCtx context.Context, cmd ConfirmBySourceCmd) (inboundDocID uuid.UUID, err error)
	ConfirmOutboundBySourceTx(txCtx context.Context, cmd ConfirmBySourceCmd) (outboundDocID uuid.UUID, err error)
	ReverseBySourceTx(txCtx context.Context, origDoc UpstreamDocRef, operatorID uuid.UUID, reason string) error
}

// MaterialInventoryPort 结构完全对称
type MaterialInventoryPort interface{ ProductInventoryPort }
