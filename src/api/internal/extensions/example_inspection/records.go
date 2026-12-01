package inspection

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/shyun-cc/lathe-base/src/api/pkg/errcode"
)

type Record struct {
	ID      uuid.UUID `json:"id"`
	Note    string    `json:"note"`
	Status  int       `json:"status"`
	Version int64     `json:"version"`
}
type Mutation struct {
	Note    string `json:"note"`
	Version int64  `json:"version"`
}

func (m Module) List(ctx context.Context, actor uuid.UUID, after uuid.UUID) ([]Record, error) {
	s, err := m.Resolve(ctx, actor, Resource+":view")
	if err != nil {
		return nil, err
	}
	rows, err := m.DB.QueryContext(ctx, "SELECT id,note,status,version FROM equipment_inspections WHERE dept_id=$1 AND id>$2 ORDER BY id LIMIT 50", s.Department, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		var r Record
		if err = rows.Scan(&r.ID, &r.Note, &r.Status, &r.Version); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (m Module) Read(ctx context.Context, actor, id uuid.UUID) (Record, error) {
	var r Record
	s, err := m.Resolve(ctx, actor, Resource+":view")
	if err != nil {
		return r, err
	}
	err = m.DB.QueryRowContext(ctx, "SELECT id,note,status,version FROM equipment_inspections WHERE dept_id=$1 AND id=$2", s.Department, id).Scan(&r.ID, &r.Note, &r.Status, &r.Version)
	return r, err
}
func (m Module) Mutate(ctx context.Context, actor, key, id uuid.UUID, action string, in Mutation) (Record, error) {
	var r Record
	if actor == uuid.Nil || key == uuid.Nil {
		return r, errcode.InvalidInput
	}
	switch action {
	case "create", "update":
		if strings.TrimSpace(in.Note) == "" || len(in.Note) > 4096 {
			return r, errcode.InvalidInput
		}
	case "confirm", "void":
	default:
		return r, errcode.InvalidInput
	}
	s, err := m.Resolve(ctx, actor, Resource+":view", Resource+":"+action)
	if err != nil {
		return r, err
	}
	data, err := json.Marshal([]any{action, id, in, s.Department})
	if err != nil {
		return r, err
	}
	digest := sha256.Sum256(data)
	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "inspection:"+actor.String()+":"+key.String())
	if err != nil {
		return r, err
	}
	var same, live bool
	var result []byte
	err = tx.QueryRowContext(ctx, "SELECT digest=$3,result,expires_at>clock_timestamp() FROM inspection_mutations WHERE actor_id=$1 AND request_key=$2", actor, key, digest[:]).Scan(&same, &result, &live)
	if err == nil {
		if !same || !live {
			return r, errcode.PayloadConflict
		}
		err = json.Unmarshal(result, &r)
		return r, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return r, err
	}
	if action == "create" {
		err = tx.QueryRowContext(ctx, "INSERT INTO equipment_inspections(dept_id,note) VALUES($1,$2) RETURNING id,note,status,version", s.Department, in.Note).Scan(&r.ID, &r.Note, &r.Status, &r.Version)
	} else {
		err = tx.QueryRowContext(ctx, "SELECT id,note,status,version FROM equipment_inspections WHERE id=$1 AND dept_id=$2 FOR UPDATE", id, s.Department).Scan(&r.ID, &r.Note, &r.Status, &r.Version)
		if err != nil {
			return r, err
		}
		if r.Version != in.Version {
			return r, errcode.InspectionVersionConflict
		}
		if r.Status != 10 {
			return r, errcode.InspectionState
		}
		switch action {
		case "update":
			r.Note = in.Note
		case "confirm":
			r.Status = 20
		case "void":
			r.Status = 40
		}
		r.Version++
		_, err = tx.ExecContext(ctx, "UPDATE equipment_inspections SET note=$2,status=$3,version=$4 WHERE id=$1", id, r.Note, r.Status, r.Version)
	}
	if err != nil {
		return r, err
	}
	result, err = json.Marshal(r)
	if err != nil {
		return r, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO inspection_mutations VALUES($1,$2,$3,$4,clock_timestamp()+interval '48 hours')", actor, key, digest[:], string(result))
	if err != nil {
		return r, err
	}
	return r, tx.Commit()
}
