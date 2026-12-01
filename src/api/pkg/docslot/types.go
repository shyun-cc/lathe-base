package docslot

type EnumKV struct{ Key, Label string }
type ResetPeriod string

const (
	ResetMonthly ResetPeriod = "monthly"
	ResetDaily   ResetPeriod = "daily"
	ResetNone    ResetPeriod = "none"
)

type OperationSpec struct {
	Code, Label string
	Requires    []string
}
type AuditActionDef struct{ Key, Label string }
type PrintTemplateLayout struct {
	Fields       []string
	RepeatTotals bool
}
type PrintProjectionData struct {
	Header map[string]any
	Lines  []map[string]any
}
type ExportColumnDef struct{ Key, Label string }
type DocBundle struct {
	Catalog FieldCatalogSpec
	Code    CodeRuleSpec
	Perms   PermissionSpec
	Audit   AuditSpec
	Print   PrintProjectionProvider
	Export  ExportStreamProvider
	Import  ImportTemplateProvider
}
