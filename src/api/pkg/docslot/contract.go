package docslot

import (
	"context"

	"github.com/google/uuid"
)

// 1. 同源版本化字段字典（统一驱动详情脱敏、打印校验、导出列头与导入解析）
type FieldDef struct {
	Key          string   // JSON/模板字段键，如 "unitPrice"
	Label        string   // 中文名，如 "含税单价"
	Kind         string   // "string" | "date" | "decimal" | "enum" | "uuid"
	Required     bool     // 导入/录入必填
	Nullable     bool     // 是否允许 NULL
	EnumValues   []EnumKV // Kind=="enum" 时的合法取值与中文名全集
	DecimalScale int      // Kind=="decimal" 时允许的最大小数位（0~4，或由关联单位动态决定）
	ViewPermCode string   // 可选字段级附加查看权限（如金额列权限；缺省空串跟随单据 :view，主表合计与明细同源裁剪）
}

type FieldCatalogSpec struct {
	DocTypeKey     string     // 如 "sales_order"
	CatalogVersion int        // 字典结构演进版本号，如 1
	HeaderFields   []FieldDef // 单据头字段清单（含 totalAmount 等受控汇总列）
	LineFields     []FieldDef // 明细行字段清单（单表单据为空）
	MaxImportRows  int        // 单次导入最大数据行数（默认 5000）
}

// 2. 单据创建取号规则（仅在 Create 事务内取号；Confirm/Reverse 严禁重新取号！）
type CodeRuleSpec struct {
	RuleKey     string      // "sales_order"
	Prefix      string      // 全局唯一 2~4 位大写字母，如 "SO"（LATHE-005 冲突门禁）
	ResetPeriod ResetPeriod // ResetMonthly("YYYYMM") | ResetDaily("YYYYMMDD") | ResetNone(Base36)
	SeqDigits   int         // 默认 3（001..999，满位自然增长为 1000）
	StartSeq    int         // 默认 1
	HasLineCode bool        // 明细行生成 <主单code><01..99>
	LineDigits  int         // 默认 2
}

// 3. 三级权限树与依赖插槽（confirm/void/reverse/export 必须各自独立授权！）
type PermissionSpec struct {
	ModuleKey    string
	ModuleName   string
	ResourceKey  string
	ResourceName string
	Operations   []OperationSpec // 如 view, create, update, confirm, void, export, print
	EntryDeps    []string        // 跨资源前置入口权限码（如流水查看必含余额查看）
}

// 4. 操作审计动作与 Diff 白名单插槽
type AuditSpec struct {
	ModuleKey     string
	Actions       []AuditActionDef
	DiffWhitelist []string // 严禁包含密码/Token/密钥/预签名URL
}

// 5. 三段式打印授权投影插槽
type PrintProjectionProvider interface {
	DocTypeKey() string
	PresetVersion() int
	DefaultPreset() PrintTemplateLayout // 内置预设版式（含多页小计 vs 整单合计仅计一次标记）
	// FetchAuthorizedProjection 内部强制执行 Authorizer.RequireScope(ctx, "<res>:view")
	// 并经统一 ProjectAuthorizedFields 过滤表头合计与明细敏感列！
	FetchAuthorizedProjection(ctx context.Context, docID uuid.UUID) (*PrintProjectionData, error)
}

// 6. 四阶段保守相等范围指纹复核流式导出插槽
type ExportStreamProvider interface {
	ExportKey() string
	RequiredPermissions() (viewPerm, exportPerm string)
	NormalizeAndValidateFilters(rawJSON []byte) (canonicalJSON []byte, err error)
	Columns(fieldMask uint64) []ExportColumnDef
	// CountBounded 计算展开后的 {有效部门ID排序全集, 本人限定标志, 字段投影掩码, 策略代数} 的 SHA-256 scopeFingerprint
	CountBounded(ctx context.Context, actorID uuid.UUID, canonicalFilters []byte) (count int64, scopeFingerprint string, err error)
	// StreamByCursor 强制按 (document_date DESC, id DESC) 稳定游标分批读取，严禁深分页 OFFSET！
	StreamByCursor(ctx context.Context, actorID uuid.UUID, canonicalFilters []byte, batchSize int, emit func(rows [][]any) error) error
	// VerifyScopeExactMatch 在领取、CAS 发布与点击下载时重算实时指纹，严格判等 liveFingerprint == origFingerprint，任一变化返回 40302 拒发！
	VerifyScopeExactMatch(ctx context.Context, actorID uuid.UUID, origFingerprint string) error
}

// 7. 两阶段预检 + 单事务 FOR SHARE 共享锁重验整批提交导入插槽
type ImportRowError struct {
	RowNo   int
	Column  string
	Message string
}

type ImportTemplateProvider interface {
	ImportKey() string
	RequiredPermission() string // 如 "sales-order:import"（前置必含 create 与 view）
	TemplateSpec() FieldCatalogSpec
	ParseAndPrecheck(ctx context.Context, actorID uuid.UUID, rows [][]string) (parsedBatch any, rowErrs []ImportRowError, err error)
	// CommitAllOrNothingTx 在单一 txCtx 内：① 复核操作者当前仍启用且持有导入/创建权限与目标部门范围；
	// ② 按 ID 升序对全部被引用基础档案执行 SELECT id, status FROM master_* WHERE id = ANY($ids) FOR SHARE（与档案停用 FOR UPDATE 串行互斥）；
	// 发现任一档案非 status=20 或唯一约束冲突，整批回滚 txCtx 并返回 rowErrs 生成回执 Excel！
	CommitAllOrNothingTx(txCtx context.Context, actorID uuid.UUID, deptID uuid.UUID, parsedBatch any) (importedCount int, rowErrs []ImportRowError, err error)
}
