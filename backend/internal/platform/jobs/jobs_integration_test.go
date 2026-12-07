//go:build integration

// 작업 큐 통합 시험(BE-06, ADR-07, 아키텍처 5.5절, OPS-06).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/platform/jobs/...
package jobs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"uuid"

	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/platform/jobs"
	"tcalendar/backend/internal/testkit"
)

const waitTimeout = 15 * time.Second

// 같은 클라이언트로 시험이 끝날 때까지 남는 작업 도착 알림 채널을 쓰는 시험용 작업 인자.
type probeArgs struct {
	Tag string `json:"tag"`
}

func (probeArgs) Kind() string { return "test_probe" }

type env struct {
	pool   *pgxpool.Pool
	tx     *db.TxManager
	client *jobs.Client
	probe  chan string
	mail   chan jobs.MailArgs
}

// newEnv는 마이그레이션한 시험 DB에 시험용 워커를 등록한 클라이언트를 시작한다.
func newEnv(t *testing.T, periodic []jobs.PeriodicJob) *env {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	ctx := context.Background()
	if _, err := testkit.Migrator(t, dbURL).Up(ctx); err != nil {
		t.Fatalf("마이그레이션 Up: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	if err := jobs.MigrateRiver(ctx, pool, logger()); err != nil {
		t.Fatalf("MigrateRiver: %v", err)
	}

	e := &env{
		pool:  pool,
		tx:    db.NewTxManager(pool, db.NewErrorMapper()),
		probe: make(chan string, 16),
		mail:  make(chan jobs.MailArgs, 16),
	}
	workers := river.NewWorkers()
	river.AddWorker(workers, river.WorkFunc(func(_ context.Context, j *river.Job[probeArgs]) error {
		e.probe <- j.Args.Tag
		return nil
	}))
	river.AddWorker(workers, river.WorkFunc(func(_ context.Context, j *river.Job[jobs.MailArgs]) error {
		e.mail <- j.Args
		return nil
	}))

	client, err := jobs.NewClient(pool, workers, periodic, logger())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), waitTimeout)
		defer cancel()
		if err := client.Stop(stopCtx); err != nil {
			t.Errorf("Stop: %v", err)
		}
	})
	e.client = client
	return e
}

func (e *env) jobRows(t *testing.T, tag string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM river_job WHERE kind = 'test_probe' AND args->>'tag' = $1", tag).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func subCommitRunsJob(t *testing.T, e *env) {
	err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		return e.client.EnqueueTx(ctx, probeArgs{Tag: "committed"})
	})
	if err != nil {
		t.Fatalf("InTx: %v", err)
	}
	select {
	case got := <-e.probe:
		if got != "committed" {
			t.Fatalf("작업 인자 = %q, want committed", got)
		}
	case <-time.After(waitTimeout):
		t.Fatal("커밋한 작업이 실행되지 않았다")
	}
}

func subRollbackDoesNotRunJob(t *testing.T, e *env) {
	boom := errors.New("업무 실패")
	err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		if err := e.client.EnqueueTx(ctx, probeArgs{Tag: "rolled-back"}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("InTx 오류 = %v, want boom", err)
	}
	if n := e.jobRows(t, "rolled-back"); n != 0 {
		t.Fatalf("river_job 행 = %d, want 0", n)
	}
	select {
	case got := <-e.probe:
		t.Fatalf("되돌린 작업이 실행됐다: %q", got)
	case <-time.After(2 * time.Second):
	}
}

func subWithoutTransaction(t *testing.T, e *env) {
	err := e.client.EnqueueTx(context.Background(), probeArgs{Tag: "no-tx"})
	if !errors.Is(err, db.ErrNoTransaction) {
		t.Fatalf("err = %v, want db.ErrNoTransaction", err)
	}
	if n := e.jobRows(t, "no-tx"); n != 0 {
		t.Fatalf("river_job 행 = %d, want 0", n)
	}
}

func subMailArgs(t *testing.T, e *env) {
	want := jobs.MailArgs{MailType: "signup_verification", RecordID: uuid.NewV7(), To: "user@example.com"}
	err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		return e.client.EnqueueTx(ctx, want)
	})
	if err != nil {
		t.Fatalf("InTx: %v", err)
	}
	select {
	case got := <-e.mail:
		if got != want {
			t.Fatalf("받은 인자 = %+v, want %+v", got, want)
		}
	case <-time.After(waitTimeout):
		t.Fatal("메일 작업이 실행되지 않았다")
	}
}

func TestPeriodicJob_ADR07_RunOnStartRunsOnce(t *testing.T) {
	e := newEnv(t, []jobs.PeriodicJob{{
		Name:       "probe_periodic",
		Interval:   time.Hour,
		Args:       probeArgs{Tag: "periodic"},
		RunOnStart: true,
	}})
	select {
	case got := <-e.probe:
		if got != "periodic" {
			t.Fatalf("작업 인자 = %q, want periodic", got)
		}
	case <-time.After(waitTimeout):
		t.Fatal("RunOnStart 주기 작업이 실행되지 않았다")
	}
	select {
	case got := <-e.probe:
		t.Fatalf("주기 작업이 한 번 더 실행됐다: %q", got)
	case <-time.After(2 * time.Second):
	}
}

// 한 시험 DB와 클라이언트를 공유해 DB 생성 비용을 줄인다(시험 DB 생성이 느린 환경).
func TestEnqueueTx_ADR07(t *testing.T) {
	e := newEnv(t, nil)
	t.Run("commit runs job", func(t *testing.T) { subCommitRunsJob(t, e) })
	t.Run("rollback does not run job", func(t *testing.T) { subRollbackDoesNotRunJob(t, e) })
	t.Run("without transaction is ErrNoTransaction", func(t *testing.T) { subWithoutTransaction(t, e) })
	t.Run("OPS-06 mail args", func(t *testing.T) { subMailArgs(t, e) })
}

// 작업자 없는 등록 전용 클라이언트와 주기 작업 검증(DB 하나 공유).
func TestNewClient_ADR07(t *testing.T) {
	dbURL := testkit.TempDatabase(t)
	ctx := context.Background()
	if _, err := testkit.Migrator(t, dbURL).Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool := testkit.Pool(t, dbURL)
	if err := jobs.MigrateRiver(ctx, pool, logger()); err != nil {
		t.Fatal(err)
	}

	t.Run("invalid periodic job", func(t *testing.T) {
		for name, p := range map[string]jobs.PeriodicJob{
			"interval 0": {Name: "bad", Interval: 0, Args: probeArgs{}},
			"nil args":   {Name: "bad", Interval: time.Hour},
		} {
			if _, err := jobs.NewClient(pool, river.NewWorkers(), []jobs.PeriodicJob{p}, logger()); err == nil {
				t.Errorf("%s: 오류가 없다", name)
			}
		}
	})

	// 워커 없이 만든 클라이언트는 등록 전용이다. Start·Stop은 아무 일도 하지 않고 EnqueueTx는 동작한다.
	t.Run("insert only client enqueues", func(t *testing.T) {
		c, err := jobs.NewClient(pool, nil, nil, logger())
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		if err := c.Start(ctx); err != nil {
			t.Fatalf("Start: %v", err)
		}
		m := db.NewTxManager(pool, db.NewErrorMapper())
		if err := m.InTx(ctx, func(ctx context.Context) error { return c.EnqueueTx(ctx, probeArgs{Tag: "x"}) }); err != nil {
			t.Fatalf("EnqueueTx: %v", err)
		}
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM river_job WHERE kind = 'test_probe' AND state = 'available'").Scan(&n); err != nil || n != 1 {
			t.Fatalf("available 작업 = %d, err=%v, want 1", n, err)
		}
		if err := c.Stop(ctx); err != nil {
			t.Fatalf("Stop: %v", err)
		}
	})
}
