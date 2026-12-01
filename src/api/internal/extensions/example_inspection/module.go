// Package inspection demonstrates registering a scoped single-table document.
package inspection

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/shyun-cc/lathe-base/src/api/pkg/docslot"
	"github.com/shyun-cc/lathe-base/src/api/pkg/errcode"
)

const Resource = "equipment-inspection"
const Path = "/api/platform/equipment-inspections"
const Prefix = "EI"

type Scope struct {
	Department  uuid.UUID
	Fingerprint string
}

// Resolve checks the session, permission, and current department. For interactive reads actor is derived from ctx.
type Resolve func(ctx context.Context, actor uuid.UUID, permissions ...string) (Scope, error)
type Module struct {
	DB      *sql.DB
	Resolve Resolve
}

var _ docslot.PrintProjectionProvider = Module{}
var _ docslot.ExportStreamProvider = Module{}

func (m Module) DocTypeKey() string { return "equipment_inspection" }
func (m Module) ExportKey() string  { return m.DocTypeKey() }
func (m Module) PresetVersion() int { return 1 }
func (m Module) DefaultPreset() docslot.PrintTemplateLayout {
	return docslot.PrintTemplateLayout{Fields: []string{"note"}}
}
func (m Module) FetchAuthorizedProjection(ctx context.Context, id uuid.UUID) (*docslot.PrintProjectionData, error) {
	scope, err := m.Resolve(ctx, uuid.Nil, Resource+":view", Resource+":print")
	if err != nil {
		return nil, err
	}
	var note string
	if err = m.DB.QueryRowContext(ctx, "SELECT note FROM equipment_inspections WHERE id=$1 AND dept_id=$2", id, scope.Department).Scan(&note); err != nil {
		return nil, err
	}
	return &docslot.PrintProjectionData{Header: map[string]any{"note": note}}, nil
}
func (m Module) RequiredPermissions() (string, string) {
	return Resource + ":view", Resource + ":export"
}
func (m Module) NormalizeAndValidateFilters(raw []byte) ([]byte, error) {
	var filters map[string]any
	if err := json.Unmarshal(raw, &filters); err != nil || filters == nil || len(filters) != 0 {
		return nil, errcode.InvalidInput
	}
	return []byte("{}"), nil
}
func (m Module) Columns(mask uint64) []docslot.ExportColumnDef {
	return []docslot.ExportColumnDef{{Key: "note", Label: "检验记录"}}
}
func (m Module) exportScope(ctx context.Context, actor uuid.UUID) (Scope, error) {
	return m.Resolve(ctx, actor, Resource+":view", Resource+":export")
}
func (m Module) CountBounded(ctx context.Context, actor uuid.UUID, filters []byte) (int64, string, error) {
	if !bytes.Equal(filters, []byte("{}")) {
		return 0, "", errcode.InvalidInput
	}
	scope, err := m.exportScope(ctx, actor)
	if err != nil {
		return 0, "", err
	}
	var count int64
	err = m.DB.QueryRowContext(ctx, "SELECT count(*) FROM (SELECT 1 FROM equipment_inspections WHERE dept_id=$1 LIMIT 100001) bounded", scope.Department).Scan(&count)
	if err == nil && count > 100000 {
		err = errcode.ExportLimit
	}
	return count, scope.Fingerprint, err
}
func (m Module) VerifyScopeExactMatch(ctx context.Context, actor uuid.UUID, original string) error {
	scope, err := m.exportScope(ctx, actor)
	if err != nil {
		return err
	}
	if original == "" || scope.Fingerprint != original {
		return errcode.ScopeChanged
	}
	return nil
}
func (m Module) StreamByCursor(ctx context.Context, actor uuid.UUID, filters []byte, size int, emit func([][]any) error) error {
	if size < 1 || size > 5000 || !bytes.Equal(filters, []byte("{}")) {
		return errcode.InvalidInput
	}
	scope, err := m.exportScope(ctx, actor)
	if err != nil {
		return err
	}
	var after uuid.UUID
	for {
		rows, err := m.DB.QueryContext(ctx, "SELECT id,note FROM equipment_inspections WHERE dept_id=$1 AND id>$2 ORDER BY id LIMIT $3", scope.Department, after, size)
		if err != nil {
			return err
		}
		var batch [][]any
		for rows.Next() {
			var note string
			if err := rows.Scan(&after, &note); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, []any{note})
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		if err := emit(batch); err != nil {
			return err
		}
		if len(batch) < size {
			return nil
		}
	}
}
func (m Module) Bundle() docslot.DocBundle {
	ops := []docslot.OperationSpec{{Code: "view"}}
	for _, op := range []string{"create", "update", "confirm", "void", "export", "print"} {
		ops = append(ops, docslot.OperationSpec{Code: op, Requires: []string{"view"}})
	}
	return docslot.DocBundle{
		Catalog: docslot.FieldCatalogSpec{DocTypeKey: m.DocTypeKey(), CatalogVersion: 1, HeaderFields: []docslot.FieldDef{{Key: "note", Label: "检验记录", Kind: "string", Required: true}}},
		Code:    docslot.CodeRuleSpec{RuleKey: m.DocTypeKey(), Prefix: Prefix, ResetPeriod: docslot.ResetMonthly, SeqDigits: 3, StartSeq: 1},
		Perms:   docslot.PermissionSpec{ModuleKey: "biz-docs", ResourceKey: Resource, Operations: ops},
		Audit:   docslot.AuditSpec{ModuleKey: "biz-docs", DiffWhitelist: []string{"note", "status"}}, Print: m, Export: m,
	}
}
