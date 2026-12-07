//go:build integration

// River 마이그레이션 통합 시험(BE-03, OPS-08, TEST-04).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/platform/jobs/...
package jobs_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tcalendar/backend/internal/platform/jobs"
	"tcalendar/backend/internal/testkit"
)

func logger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func tableExists(t *testing.T, pool *pgxpool.Pool, name string) bool {
	t.Helper()
	var ok bool
	err := pool.QueryRow(context.Background(),
		"SELECT to_regclass('public.' || $1) IS NOT NULL", name).Scan(&ok)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestMigrateRiver_OPS08_CreatesRiverTables(t *testing.T) {
	pool := testkit.Pool(t, testkit.TempDatabase(t))
	ctx := context.Background()
	if err := jobs.MigrateRiver(ctx, pool, logger()); err != nil {
		t.Fatalf("MigrateRiver: %v", err)
	}
	for _, name := range []string{"river_job", "river_migration", "river_leader", "river_queue"} {
		if !tableExists(t, pool, name) {
			t.Errorf("%s 테이블이 없다", name)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM river_migration").Scan(&n); err != nil || n == 0 {
		t.Fatalf("river_migration 행 수 = %d, err=%v", n, err)
	}
}

func TestMigrateRiver_OPS08_RerunChangesNothing(t *testing.T) {
	pool := testkit.Pool(t, testkit.TempDatabase(t))
	ctx := context.Background()
	if err := jobs.MigrateRiver(ctx, pool, logger()); err != nil {
		t.Fatal(err)
	}
	snapshot := func() (int, int) {
		var rows, maxVersion int
		if err := pool.QueryRow(ctx, "SELECT count(*), max(version) FROM river_migration").Scan(&rows, &maxVersion); err != nil {
			t.Fatal(err)
		}
		return rows, maxVersion
	}
	rows1, ver1 := snapshot()
	if err := jobs.MigrateRiver(ctx, pool, logger()); err != nil {
		t.Fatalf("두 번째 MigrateRiver: %v", err)
	}
	rows2, ver2 := snapshot()
	if rows1 != rows2 || ver1 != ver2 {
		t.Fatalf("river_migration (%d, v%d) -> (%d, v%d), 재실행은 변경이 없어야 한다", rows1, ver1, rows2, ver2)
	}
}

func TestMigrateRiver_OPS08_ErrorOnClosedPool(t *testing.T) {
	pool := testkit.Pool(t, testkit.TempDatabase(t))
	pool.Close()
	if err := jobs.MigrateRiver(context.Background(), pool, logger()); err == nil {
		t.Fatal("닫힌 풀에서는 오류가 기대된다")
	}
}

// goose 마이그레이션이 먼저 적용된 DB에서도 River 테이블이 충돌 없이 생긴다(OPS-08 순서).
func TestMigrateRiver_OPS08_CoexistsWithGooseTables(t *testing.T) {
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatal(err)
	}
	pool := testkit.Pool(t, dbURL)
	if err := jobs.MigrateRiver(context.Background(), pool, logger()); err != nil {
		t.Fatalf("MigrateRiver: %v", err)
	}
	if !tableExists(t, pool, "river_job") || !tableExists(t, pool, "members") {
		t.Fatal("river_job와 members가 모두 있어야 한다")
	}
}
