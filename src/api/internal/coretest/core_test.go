package coretest

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shyun-cc/lathe-base/src/api/internal/files"
	"github.com/shyun-cc/lathe-base/src/api/internal/inventory"
	"github.com/shyun-cc/lathe-base/src/api/internal/tasks"
	"github.com/shyun-cc/lathe-base/src/api/pkg/errcode"
	"github.com/shyun-cc/lathe-base/src/api/pkg/inventoryport"
	"github.com/shyun-cc/lathe-base/src/api/schema"
)

func database(t *testing.T) *sql.DB {
	dsn := os.Getenv("LATHE_CORE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LATHE_CORE_TEST_DATABASE_URL to an isolated v1 test database")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err = schema.Up(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	return db
}
func exec(t *testing.T, db *sql.DB, s string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), s, args...); err != nil {
		t.Fatal(err)
	}
}
func TestLease(t *testing.T) {
	db := database(t)
	ctx := t.Context()
	key := uuid.NewString()
	q := tasks.Queue{DB: db}
	exec(t, db, "INSERT INTO task_definitions VALUES($1,true,1,true)", key)
	exec(t, db, "INSERT INTO task_runs(task_key) VALUES($1),($1)", key)
	type result struct {
		l tasks.Lease
		e error
	}
	out := make(chan result, 2)
	for range 2 {
		go func() { l, e := q.Claim(ctx, key, time.Minute); out <- result{l, e} }()
	}
	var winner tasks.Lease
	wins := 0
	for range 2 {
		r := <-out
		if r.e == nil {
			wins++
			winner = r.l
		} else if !errors.Is(r.e, sql.ErrNoRows) {
			t.Fatal(r.e)
		}
	}
	if wins != 1 {
		t.Fatalf("claims %d", wins)
	}
	exec(t, db, "INSERT INTO async_user_tasks(run_id) VALUES($1)", winner.ID)
	if err := q.Log(ctx, winner, "claimed"); err != nil {
		t.Fatal(err)
	}
	if err := q.Renew(ctx, winner, time.Minute); err != nil {
		t.Fatal(err)
	}
	exec(t, db, "UPDATE task_runs SET first_started_at=clock_timestamp()-interval '181 seconds' WHERE id=$1", winner.ID)
	if err := q.Publish(ctx, winner); !errors.Is(err, tasks.ErrLost) {
		t.Fatalf("late publish %v", err)
	}
	exec(t, db, "UPDATE task_runs SET lease_expires_at=clock_timestamp() WHERE id=$1", winner.ID)
	for _, err := range []error{q.Log(ctx, winner, "late"), q.Finish(ctx, winner, "succeeded"), q.Renew(ctx, winner, time.Minute)} {
		if !errors.Is(err, tasks.ErrLost) {
			t.Fatalf("expired write %v", err)
		}
	}
	next, err := q.Claim(ctx, key, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var state string
	if err = db.QueryRow("SELECT status FROM task_runs WHERE id=$1", winner.ID).Scan(&state); err != nil || state != "needs_check" {
		t.Fatal(state, err)
	}
	exec(t, db, "INSERT INTO async_user_tasks(run_id) VALUES($1)", next.ID)
	if err = q.Publish(ctx, next); err != nil {
		t.Fatal(err)
	}
}

type memoryStore struct {
	data    []byte
	mu      sync.Mutex
	objects map[string][]byte
}

func (s *memoryStore) Open(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.data)), nil
}
func (s *memoryStore) Put(_ context.Context, key string, r io.Reader) error {
	p, err := io.ReadAll(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = p
	return err
}
func (s *memoryStore) Discard(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	return nil
}
func TestConcurrentVerifyBind(t *testing.T) {
	db := database(t)
	ctx := t.Context()
	ticket := files.Ticket{ID: uuid.New(), Owner: uuid.New(), Purpose: "inspection"}
	exec(t, db, "INSERT INTO attachment_uploads(id,owner_id,purpose,expires_at) VALUES($1,$2,$3,clock_timestamp()+interval '1 hour')", ticket.ID, ticket.Owner, ticket.Purpose)
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	s := files.Service{DB: db, Store: &memoryStore{data: b.Bytes(), objects: map[string][]byte{}}}
	type result struct {
		id  uuid.UUID
		err error
	}
	out := make(chan result, 2)
	for range 2 {
		go func() { id, err := s.Verify(ctx, ticket); out <- result{id, err} }()
	}
	a, bis := <-out, <-out
	if a.err != nil || bis.err != nil || a.id != bis.id {
		t.Fatal(a, bis)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = ticket.BindTx(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Verify(ctx, ticket); !errors.Is(err, errcode.InvalidAttachment) {
		t.Fatal(err)
	}
}
func TestInventoryCommonIdentity(t *testing.T) {
	db := database(t)
	ctx := t.Context()
	cmd := inventoryport.ConfirmBySourceCmd{WarehouseID: uuid.New(), DocumentDate: time.Now(), ReasonCode: "finished_in", Doc: inventoryport.UpstreamDocRef{UpstreamDocType: "inspection", UpstreamDocID: uuid.New(), PortAction: "confirm_in"}, Lines: []inventoryport.StockMoveLineCmd{{ItemID: uuid.New(), Qty: "1.250", UpstreamLineID: uuid.New()}}}
	other := cmd
	other.WarehouseID = uuid.New()
	other.Lines = []inventoryport.StockMoveLineCmd{{ItemID: uuid.New(), Qty: "2", UpstreamLineID: uuid.New()}}
	type result struct {
		id  uuid.UUID
		cmd inventoryport.ConfirmBySourceCmd
		err error
	}
	run := func(c inventoryport.ConfirmBySourceCmd) result {
		tx, e := db.BeginTx(ctx, nil)
		if e != nil {
			return result{err: e}
		}
		defer tx.Rollback()
		id, e := inventory.ConfirmTx(ctx, tx, "product", c, func(context.Context, *sql.Tx, inventoryport.ConfirmBySourceCmd) (uuid.UUID, error) {
			return uuid.New(), nil
		})
		if e == nil {
			e = tx.Commit()
		}
		return result{id, c, e}
	}
	out := make(chan result, 2)
	go func() { out <- run(cmd) }()
	go func() { out <- run(other) }()
	a, b := <-out, <-out
	if a.err != nil {
		a, b = b, a
	}
	if a.err != nil || !errors.Is(b.err, errcode.PayloadConflict) {
		t.Fatal(a.err, b.err)
	}
	if replay := run(a.cmd); replay.id != a.id || replay.err != nil {
		t.Fatal(replay)
	}
}

func TestWorkerCapability(t *testing.T) {
	db := database(t)
	ctx := t.Context()
	key := uuid.NewString()
	q := tasks.Queue{DB: db}
	exec(t, db, "INSERT INTO task_definitions VALUES($1,true,1,false)", key)
	if _, err := q.Submit(ctx, key); !errors.Is(err, errcode.WorkerUnavailable) {
		t.Fatal(err)
	}
	if err := q.Heartbeat(ctx, uuid.New(), []string{key}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Submit(ctx, key); err != nil {
		t.Fatal(err)
	}
}
