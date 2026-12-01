package tasks

import (
	"context"
	"database/sql"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"github.com/shyun-cc/lathe-base/src/api/pkg/errcode"
)

// Heartbeat records the exact tasks this worker process can execute.
func (q Queue) Heartbeat(ctx context.Context, id uuid.UUID, keys []string) error {
	_, err := q.DB.ExecContext(ctx, `INSERT INTO worker_heartbeats VALUES($1,$2,clock_timestamp())
 ON CONFLICT(instance_id) DO UPDATE SET enabled_workers=excluded.enabled_workers,last_seen_at=excluded.last_seen_at`, id, keys)
	return err
}
func (q Queue) Submit(ctx context.Context, key string) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.DB.QueryRowContext(ctx, `INSERT INTO task_runs(task_key) SELECT task_key FROM task_definitions WHERE task_key=$1 AND allow_execute
 AND EXISTS(SELECT 1 FROM worker_heartbeats WHERE $1=ANY(enabled_workers) AND last_seen_at>=clock_timestamp()-interval '60 seconds') RETURNING id`, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = errcode.WorkerUnavailable
	}
	return id, err
}

// Poll invokes handle under a new lease. Long-running handlers renew the lease and finalize through Queue.
func (q Queue) Poll(ctx context.Context, key string, ttl time.Duration, handle func(context.Context, Lease) error) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	worker, cancel := context.WithCancel(ctx)
	defer cancel()
	heartbeat := make(chan error, 1)
	if err = q.Heartbeat(worker, id, []string{key}); err != nil {
		return err
	}
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-worker.Done():
				return
			case <-ticker.C:
				if e := q.Heartbeat(worker, id, []string{key}); e != nil {
					heartbeat <- e
					cancel()
					return
				}
			}
		}
	}()
	for {
		l, e := q.Claim(worker, key, ttl)
		if e == nil {
			e = handle(worker, l)
		}
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			select {
			case cause := <-heartbeat:
				return cause
			default:
				return e
			}
		}
		select {
		case <-worker.Done():
			select {
			case cause := <-heartbeat:
				return cause
			default:
				return worker.Err()
			}
		case <-time.After(time.Second + time.Duration(rand.IntN(200))*time.Millisecond):
		}
	}
}
