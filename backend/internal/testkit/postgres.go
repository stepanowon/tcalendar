package testkit

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"io/fs"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // database/sql 드라이버 "pgx"(goose Provider용)
	"github.com/pressly/goose/v3"

	"tcalendar/backend/db"
)

// EnvDatabaseURL은 통합 시험이 시험용 DB를 만들 관리 DB 접속 주소를 담는 환경 변수다
// (예: postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable).
// 값이 없으면 DB가 필요한 시험은 건너뛴다(TEST-04, Q-247).
const EnvDatabaseURL = "TC_TEST_DATABASE_URL"

// tempDatabasePrefix는 시험용 DB 이름의 접두사다. 남은 DB를 찾아 지울 때 쓴다.
const tempDatabasePrefix = "tc_test_"

// TempDatabase는 고유 이름의 빈 DB를 만들고 그 접속 주소를 돌려준다.
// 돌려준 주소는 관리 DB 주소에서 경로만 바꾸고 timezone=UTC를 더한 것이다(Q-185).
// 시험이 끝나면 t.Cleanup에서 남은 연결을 끊고 DB를 지운다(DROP DATABASE ... WITH (FORCE)).
// Pool·OpenSQL이 등록한 연결 종료가 먼저 실행된다(Cleanup은 등록 역순).
func TempDatabase(t testing.TB) string {
	t.Helper()
	adminURL, ok := os.LookupEnv(EnvDatabaseURL)
	if !ok || adminURL == "" {
		t.Skipf("TEST-04: %s가 없어 PostgreSQL 통합 시험을 건너뛴다", EnvDatabaseURL)
	}
	base, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("testkit: %s 해석 실패: %v", EnvDatabaseURL, err)
	}

	name := tempDatabasePrefix + randomHex(t, 8)
	ident := pgx.Identifier{name}.Sanitize()
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("testkit: 관리 DB 연결 실패: %v", err)
	}
	_, err = admin.Exec(ctx, "CREATE DATABASE "+ident)
	_ = admin.Close(ctx)
	if err != nil {
		t.Fatalf("testkit: CREATE DATABASE %s 실패: %v", name, err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		conn, err := pgx.Connect(ctx, adminURL)
		if err != nil {
			t.Errorf("testkit: DB %s 정리용 연결 실패: %v", name, err)
			return
		}
		defer func() { _ = conn.Close(ctx) }()
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+ident+" WITH (FORCE)"); err != nil {
			t.Errorf("testkit: DROP DATABASE %s 실패: %v", name, err)
		}
	})

	u := *base
	u.Path = "/" + name
	u.RawPath = ""
	q := u.Query()
	q.Set("timezone", "UTC")
	u.RawQuery = q.Encode()
	return u.String()
}

// OpenSQL은 pgx stdlib 드라이버로 *sql.DB를 열고 시험이 끝나면 닫는다(goose Provider 입력).
func OpenSQL(t testing.TB, dbURL string) *sql.DB {
	t.Helper()
	sqlDB, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("testkit: sql.Open 실패: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := sqlDB.PingContext(context.Background()); err != nil {
		t.Fatalf("testkit: DB 연결 확인 실패: %v", err)
	}
	return sqlDB
}

// Migrator는 db.Migrations(goose SQL 마이그레이션, 데이터 모델 10.1절)를 대상 DB에 적용하는
// goose Provider를 만든다. 적용(Up/Down)은 호출한 시험이 정한다.
func Migrator(t testing.TB, dbURL string) *goose.Provider {
	t.Helper()
	fsys, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		t.Fatalf("testkit: migrations 하위 FS 실패: %v", err)
	}
	p, err := goose.NewProvider(goose.DialectPostgres, OpenSQL(t, dbURL), fsys)
	if err != nil {
		t.Fatalf("testkit: goose Provider 생성 실패: %v", err)
	}
	return p
}

// Pool은 대상 DB의 pgx 연결 풀을 열고 시험이 끝나면 닫는다.
func Pool(t testing.TB, dbURL string) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("testkit: pgxpool 생성 실패: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("testkit: 풀 연결 확인 실패: %v", err)
	}
	return pool
}

func randomHex(t testing.TB, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("testkit: 무작위 값 생성 실패: %v", err)
	}
	return hex.EncodeToString(b)
}
