// Package tasks implements the database-backed execution lease protocol.
package tasks

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

type Queue struct{ DB *sql.DB }
type Lease struct {
	ID      uuid.UUID
	Attempt int64
}

var ErrLost = errors.New("task lease expired or superseded")

func (q Queue) Claim(ctx context.Context, key string, ttl time.Duration) (Lease, error) {
	var l Lease
	if ttl.Milliseconds() < 1 {
		return l, errors.New("positive lease duration required")
	}
	tx, err := q.DB.BeginTx(ctx, nil)
	if err != nil {
		return l, err
	}
	defer tx.Rollback()
	var enabled, external bool
	var limit int
	err = tx.QueryRowContext(ctx, "SELECT allow_execute,max_concurrency,external_effect FROM task_definitions WHERE task_key=$1 FOR UPDATE", key).Scan(&enabled, &limit, &external)
	if err != nil {
		return l, err
	}
	terminal := "abnormal"
	if external {
		terminal = "needs_check"
	}
	_, err = tx.ExecContext(ctx, `UPDATE task_runs SET status=$2,lease_expires_at=NULL WHERE task_key=$1 AND status='running' AND lease_expires_at<=clock_timestamp()`, key, terminal)
	if err != nil {
		return l, err
	}
	if enabled {
		err = tx.QueryRowContext(ctx, `UPDATE task_runs SET status='running',current_attempt_no=current_attempt_no+1,first_started_at=coalesce(first_started_at,clock_timestamp()),lease_expires_at=clock_timestamp()+$3*interval '1 millisecond'
 WHERE id=(SELECT id FROM task_runs WHERE task_key=$1 AND status='pending' ORDER BY id LIMIT 1 FOR UPDATE)
 AND (SELECT count(*) FROM task_runs WHERE task_key=$1 AND status='running')<$2 RETURNING id,current_attempt_no`, key, limit, ttl.Milliseconds()).Scan(&l.ID, &l.Attempt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return Lease{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Lease{}, err
	}
	if l.ID == uuid.Nil {
		return l, sql.ErrNoRows
	}
	return l, nil
}

const fence = "id=$1 AND current_attempt_no=$2 AND status='running' AND lease_expires_at>clock_timestamp()"

func (q Queue) write(ctx context.Context, l Lease, publication bool, query string, args ...any) error {
	tx, err := q.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT id FROM task_runs WHERE id=$1 FOR UPDATE", l.ID); err != nil {
		return err
	}
	if publication {
		if _, err = tx.ExecContext(ctx, "SELECT run_id FROM async_user_tasks WHERE run_id=$1 FOR UPDATE", l.ID); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, query, append([]any{l.ID, l.Attempt}, args...)...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrLost
	}
	return tx.Commit()
}
func (q Queue) Renew(ctx context.Context, l Lease, ttl time.Duration) error {
	if ttl.Milliseconds() < 1 {
		return errors.New("positive lease duration required")
	}
	return q.write(ctx, l, false, "UPDATE task_runs SET lease_expires_at=clock_timestamp()+$3*interval '1 millisecond' WHERE "+fence, ttl.Milliseconds())
}
func (q Queue) Log(ctx context.Context, l Lease, msg string) error {
	return q.write(ctx, l, false, "INSERT INTO task_run_logs(run_id,attempt_no,message) SELECT id,current_attempt_no,$3 FROM task_runs WHERE "+fence, msg)
}
func (q Queue) Finish(ctx context.Context, l Lease, status string) error {
	if status != "succeeded" && status != "abnormal" && status != "needs_check" {
		return errors.New("invalid terminal state")
	}
	return q.write(ctx, l, false, "UPDATE task_runs SET status=$3,lease_expires_at=NULL WHERE "+fence, status)
}
func (q Queue) Publish(ctx context.Context, l Lease) error {
	return q.write(ctx, l, true, `WITH winner AS (UPDATE task_runs SET status='succeeded',lease_expires_at=NULL WHERE `+fence+` AND clock_timestamp()<=first_started_at+interval '180 seconds' RETURNING id)
 UPDATE async_user_tasks SET published_attempt_no=$2,object_key='private-exports/'||run_id::text||'/'||$2::bigint::text||'.xlsx' WHERE run_id IN(SELECT id FROM winner)`)
}
