//go:build integration

// migrate 실행 모드 통합 시험(BE-03, OPS-08, OPS-06, TEST-04).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./cmd/tcalendar/...
package main

import (
	"bytes"
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tcalendar/backend/internal/testkit"
)

const rolePassword = "Zq9R0lePwXyz"

// migrateTarget은 비밀번호가 있는 전용 역할이 소유한 빈 시험 DB를 만들고 그 접속 주소를 돌려준다.
// 로그에 접속 주소의 비밀번호가 새는지 보려면 사용자 이름과 다른 고유 비밀번호가 필요하다.
func migrateTarget(t *testing.T) string {
	t.Helper()
	adminURL, ok := os.LookupEnv(testkit.EnvDatabaseURL)
	if !ok || adminURL == "" {
		t.Skipf("TEST-04: %s가 없어 PostgreSQL 통합 시험을 건너뛴다", testkit.EnvDatabaseURL)
	}
	ctx := context.Background()
	role := "tc_role_" + strings.ToLower(t.Name()[len(t.Name())-6:])
	role = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, role)

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("관리 DB 연결: %v", err)
	}
	defer func() { _ = admin.Close(ctx) }()
	ident := pgx.Identifier{role}.Sanitize()
	if _, err := admin.Exec(ctx, "DROP ROLE IF EXISTS "+ident); err != nil {
		t.Fatalf("DROP ROLE: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE ROLE "+ident+" LOGIN PASSWORD '"+rolePassword+"'"); err != nil {
		t.Fatalf("CREATE ROLE: %v", err)
	}
	// 정리는 역순이므로 DB 삭제(TempDatabase) 뒤에 역할을 지운다.
	t.Cleanup(func() {
		c, err := pgx.Connect(context.Background(), adminURL)
		if err != nil {
			t.Errorf("역할 정리 연결: %v", err)
			return
		}
		defer func() { _ = c.Close(context.Background()) }()
		if _, err := c.Exec(context.Background(), "DROP ROLE IF EXISTS "+ident); err != nil {
			t.Errorf("DROP ROLE: %v", err)
		}
	})

	tempURL := testkit.TempDatabase(t)
	u, err := url.Parse(tempURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "ALTER DATABASE "+pgx.Identifier{strings.TrimPrefix(u.Path, "/")}.Sanitize()+" OWNER TO "+ident); err != nil {
		t.Fatalf("ALTER DATABASE OWNER: %v", err)
	}
	u.User = url.UserPassword(role, rolePassword)
	return u.String()
}

func queryInt(t *testing.T, pool *pgxpool.Pool, sql string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func TestRun_OPS08_MigrateAppliesGooseThenRiverAndIsIdempotent(t *testing.T) {
	dbURL := migrateTarget(t)
	env := map[string]string{"TC_ENV": "development", "TC_DATABASE_URL": dbURL}

	runMigrate := func() (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"migrate"}, lookupFrom(env), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	code, stdout1, stderr1 := runMigrate()
	if code != 0 {
		t.Fatalf("첫 migrate 종료 코드 = %d\nstdout=%s\nstderr=%s", code, stdout1, stderr1)
	}
	pool := testkit.Pool(t, dbURL)
	ctx := context.Background()

	var gooseTable, riverJob, members bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.goose_db_version') IS NOT NULL,
		to_regclass('public.river_job') IS NOT NULL, to_regclass('public.members') IS NOT NULL`).Scan(&gooseTable, &riverJob, &members); err != nil {
		t.Fatal(err)
	}
	if !gooseTable || !riverJob || !members {
		t.Fatalf("goose=%v river_job=%v members=%v, 모두 있어야 한다", gooseTable, riverJob, members)
	}
	var riverTables int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename LIKE 'river\\_%'").Scan(&riverTables); err != nil || riverTables == 0 {
		t.Fatalf("river_ 테이블 수 = %d, err=%v", riverTables, err)
	}

	gooseRows := queryInt(t, pool, "SELECT count(*) FROM goose_db_version")
	gooseVersion := queryInt(t, pool, "SELECT max(version_id) FROM goose_db_version")
	riverRows := queryInt(t, pool, "SELECT count(*) FROM river_migration")
	riverVersion := queryInt(t, pool, "SELECT max(version) FROM river_migration")

	code, stdout2, stderr2 := runMigrate()
	if code != 0 {
		t.Fatalf("두 번째 migrate 종료 코드 = %d\nstdout=%s\nstderr=%s", code, stdout2, stderr2)
	}
	if got := queryInt(t, pool, "SELECT count(*) FROM goose_db_version"); got != gooseRows {
		t.Errorf("goose_db_version 행 수 %d -> %d", gooseRows, got)
	}
	if got := queryInt(t, pool, "SELECT max(version_id) FROM goose_db_version"); got != gooseVersion {
		t.Errorf("goose 버전 %d -> %d", gooseVersion, got)
	}
	if got := queryInt(t, pool, "SELECT count(*) FROM river_migration"); got != riverRows {
		t.Errorf("river_migration 행 수 %d -> %d", riverRows, got)
	}
	if got := queryInt(t, pool, "SELECT max(version) FROM river_migration"); got != riverVersion {
		t.Errorf("river 버전 %d -> %d", riverVersion, got)
	}

	// OPS-06: 접속 주소의 비밀번호와 주소 전체가 어느 출력에도 없다.
	for name, out := range map[string]string{"stdout1": stdout1, "stderr1": stderr1, "stdout2": stdout2, "stderr2": stderr2} {
		if strings.Contains(out, rolePassword) {
			t.Errorf("%s에 비밀번호가 있다: %s", name, out)
		}
		if strings.Contains(out, dbURL) {
			t.Errorf("%s에 접속 주소가 있다", name)
		}
	}
	if !strings.Contains(stdout1, `"mode":"migrate"`) {
		t.Errorf("시작 로그가 stdout에 있어야 한다: %s", stdout1)
	}
}

func TestRun_OPS08_MigrateOnlyOnceGooseVersionsMatchFiles(t *testing.T) {
	dbURL := migrateTarget(t)
	env := map[string]string{"TC_ENV": "development", "TC_DATABASE_URL": dbURL}
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"migrate"}, lookupFrom(env), &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	got, err := testkit.Migrator(t, dbURL).GetDBVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	pending, err := testkit.Migrator(t, dbURL).HasPending(context.Background())
	if err != nil || pending {
		t.Fatalf("버전=%d pending=%v err=%v, 남은 마이그레이션이 없어야 한다", got, pending, err)
	}
}

// 단계별 실패는 종료 코드 1이고 로그에 비밀번호가 없다(OPS-08, OPS-06).
func TestRun_OPS08_MigrateStepFailuresExitWithOne(t *testing.T) {
	tests := []struct {
		name     string
		prepare  string // 마이그레이션 전에 DB에 만들어 둘 충돌 상태
		wantStep string
	}{
		{"goose 단계 실패(같은 이름 테이블이 이미 있음)", "CREATE TABLE members (x int)", `"step":"goose"`},
		{"River 단계 실패(river_migration이 다른 모양)", "CREATE TABLE river_migration (x int)", `"step":"river"`},
	}
	for _, tt := range tests {
		t.Run("OPS-08 "+tt.name, func(t *testing.T) {
			dbURL := migrateTarget(t)
			pool := testkit.Pool(t, dbURL)
			if _, err := pool.Exec(context.Background(), tt.prepare); err != nil {
				t.Fatal(err)
			}
			env := map[string]string{"TC_ENV": "development", "TC_DATABASE_URL": dbURL}
			var stdout, stderr bytes.Buffer
			if code := run(context.Background(), []string{"migrate"}, lookupFrom(env), &stdout, &stderr); code != 1 {
				t.Fatalf("code = %d, want 1\nstdout=%s", code, stdout.String())
			}
			if !strings.Contains(stdout.String(), tt.wantStep) {
				t.Errorf("로그에 %s가 있어야 한다: %s", tt.wantStep, stdout.String())
			}
			if strings.Contains(stdout.String()+stderr.String(), rolePassword) {
				t.Error("비밀번호가 출력에 있다")
			}
		})
	}
}
