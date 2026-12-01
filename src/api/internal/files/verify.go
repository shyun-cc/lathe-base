// Package files finalizes bounded image uploads using immutable candidate keys.
package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"sort"

	"github.com/google/uuid"
	"github.com/shyun-cc/lathe-base/src/api/pkg/errcode"
)

type Storage interface {
	Open(context.Context, string) (io.ReadCloser, error)
	Put(context.Context, string, io.Reader) error
	// Discard queues deletion of an unreferenced candidate.
	Discard(context.Context, string) error
}
type Service struct {
	DB    *sql.DB
	Store Storage
}
type Ticket struct {
	ID, Owner uuid.UUID
	Purpose   string
}
type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (t Ticket) state(ctx context.Context, q queryer, lock bool) (int, uuid.NullUUID, error) {
	var status int
	var obj uuid.NullUUID

	if lock {
		if err := q.QueryRowContext(ctx, "SELECT id FROM attachment_uploads WHERE id=$1 FOR UPDATE", t.ID).Scan(&obj); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				err = errcode.InvalidAttachment
			}
			return 0, uuid.NullUUID{}, err
		}
	}
	err := q.QueryRowContext(ctx, "SELECT status,object_id FROM attachment_uploads WHERE id=$1 AND owner_id=$2 AND purpose=$3 AND expires_at>clock_timestamp()", t.ID, t.Owner, t.Purpose).Scan(&status, &obj)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (status != 10 && status != 20) {
		err = errcode.InvalidAttachment
	}
	return status, obj, err
}
func (s Service) Verify(ctx context.Context, t Ticket) (uuid.UUID, error) {
	status, original, err := t.state(ctx, s.DB, false)
	if err != nil || status == 20 {
		return original.UUID, err
	}
	reader, err := s.Store.Open(ctx, "uploads/"+t.ID.String())
	if err != nil {
		return uuid.Nil, err
	}
	const limit = 16 << 20
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	reader.Close()
	if err != nil {
		return uuid.Nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if len(data) > limit || err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 16000000 {
		return uuid.Nil, errcode.InvalidAttachment
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return uuid.Nil, errcode.InvalidAttachment
	}
	digest := sha256.Sum256(data)
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	key := "objects/" + id.String()
	if err = s.Store.Put(ctx, key, bytes.NewReader(data)); err != nil {
		return uuid.Nil, err
	}
	discard := true
	defer func() {
		if discard {
			_ = s.Store.Discard(context.WithoutCancel(ctx), key)
		}
	}()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback()
	status, original, err = t.state(ctx, tx, true)
	if err != nil || status == 20 {
		return original.UUID, err
	}
	var object uuid.UUID
	err = tx.QueryRowContext(ctx, `INSERT INTO attachment_objects(id,sha256,size_bytes,status) VALUES($1,$2,$3,20)
 ON CONFLICT(sha256) WHERE status=20 DO UPDATE SET sha256=excluded.sha256 RETURNING id`, id, digest[:], len(data)).Scan(&object)
	if err != nil {
		return uuid.Nil, err
	}
	err = tx.QueryRowContext(ctx, `UPDATE attachment_uploads SET object_id=$2,status=20 WHERE id=$1 AND status=10 AND expires_at>clock_timestamp() RETURNING object_id`, t.ID, object).Scan(&object)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, errcode.InvalidAttachment
	}
	if err != nil {
		return uuid.Nil, err
	}
	// Preserve a potentially committed candidate on ambiguous commit.
	discard = object != id
	if err = tx.Commit(); err != nil {
		return uuid.Nil, err
	}
	return object, nil
}

// BindAllTx is called after the host is locked. It locks every ticket before
// locking any object. The host writes its references and commits the same tx.
func BindAllTx(ctx context.Context, tx *sql.Tx, tickets []Ticket) (map[uuid.UUID]uuid.UUID, error) {
	ordered := append([]Ticket(nil), tickets...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID.String() < ordered[j].ID.String() })
	objects := map[uuid.UUID]uuid.UUID{}
	ids := []uuid.UUID{}
	for _, t := range ordered {
		if _, ok := objects[t.ID]; ok {
			return nil, errcode.InvalidAttachment
		}
		status, obj, err := t.state(ctx, tx, true)
		if err != nil {
			return nil, err
		}
		if status != 20 {
			return nil, errcode.InvalidAttachment
		}
		objects[t.ID] = obj.UUID
		ids = append(ids, obj.UUID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	for i, id := range ids {
		if i > 0 && id == ids[i-1] {
			continue
		}
		var available uuid.UUID
		err := tx.QueryRowContext(ctx, "SELECT id FROM attachment_objects WHERE id=$1 AND status=20 FOR UPDATE", id).Scan(&available)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errcode.InvalidAttachment
		}
		if err != nil {
			return nil, err
		}
	}
	for _, t := range ordered {
		var id uuid.UUID
		err := tx.QueryRowContext(ctx, "UPDATE attachment_uploads SET status=30 WHERE id=$1 AND status=20 AND expires_at>clock_timestamp() RETURNING id", t.ID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errcode.InvalidAttachment
		}
		if err != nil {
			return nil, err
		}
	}
	return objects, nil
}
func (t Ticket) BindTx(ctx context.Context, tx *sql.Tx) (uuid.UUID, error) {
	objects, err := BindAllTx(ctx, tx, []Ticket{t})
	return objects[t.ID], err
}
