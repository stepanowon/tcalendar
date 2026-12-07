//go:build integration

// 이벤트 발행과 트랜잭션 되돌림 통합 시험(BE-06, ADR-08, 아키텍처 5.4절).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/platform/events/...
package events_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/platform/events"
	"tcalendar/backend/internal/testkit"
)

func probeCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM event_probe").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func insertProbe(ctx context.Context, name string) error {
	tx, ok := db.TxFromContext(ctx)
	if !ok {
		return db.ErrNoTransaction
	}
	_, err := tx.Exec(ctx, "INSERT INTO event_probe (name) VALUES ($1)", name)
	return err
}

func newProbePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := testkit.Pool(t, testkit.TempDatabase(t))
	if _, err := pool.Exec(context.Background(), "CREATE TABLE event_probe (name text NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestPublish_ADR08_SubscriberErrorRollsBackWholeTransaction(t *testing.T) {
	pool := newProbePool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	boom := errors.New("두 번째 구독자 실패")

	d := events.NewDispatcher()
	events.Subscribe(d, "first", func(ctx context.Context, e memberRegistered) error {
		return insertProbe(ctx, "by-first-"+e.ID)
	})
	events.Subscribe(d, "second", func(context.Context, memberRegistered) error { return boom })

	err := m.InTx(context.Background(), func(ctx context.Context) error {
		if err := insertProbe(ctx, "before-publish"); err != nil {
			return err
		}
		return d.Publish(ctx, memberRegistered{ID: "m1"})
	})
	if !errors.Is(err, boom) {
		t.Fatalf("InTx 오류 = %v, want boom", err)
	}
	if n := probeCount(t, pool); n != 0 {
		t.Fatalf("행 수 = %d, want 0 (발행 전 행과 첫 구독자 행 모두 되돌려져야 한다)", n)
	}
}

func TestPublish_ADR08_AllSubscribersSucceedCommitsTogether(t *testing.T) {
	pool := newProbePool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())

	d := events.NewDispatcher()
	events.Subscribe(d, "first", func(ctx context.Context, e memberRegistered) error {
		return insertProbe(ctx, "by-first")
	})
	events.Subscribe(d, "second", func(ctx context.Context, e memberRegistered) error {
		return insertProbe(ctx, "by-second")
	})

	err := m.InTx(context.Background(), func(ctx context.Context) error {
		if err := insertProbe(ctx, "before-publish"); err != nil {
			return err
		}
		return d.Publish(ctx, memberRegistered{ID: "m1"})
	})
	if err != nil {
		t.Fatalf("InTx: %v", err)
	}
	if n := probeCount(t, pool); n != 3 {
		t.Fatalf("행 수 = %d, want 3", n)
	}
}
