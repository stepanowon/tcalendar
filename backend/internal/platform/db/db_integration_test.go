//go:build integration

// DB 접근 기반 통합 시험(BE-03, TEST-03, TEST-04).
// 근거: ADR-09, 아키텍처 7.4절, DEP-05, CODE-06, Q-185, Q-239, OPS-08.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/platform/db/...
package db_test

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	dbmigrations "tcalendar/backend/db"
	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/testkit"
)

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

// newPool은 시험 DB에 platform/db.NewPool로 연 풀을 돌려준다.
func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := db.NewPool(context.Background(), testkit.TempDatabase(t))
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// newMigratedPool은 마이그레이션까지 적용한 시험 DB의 풀을 돌려준다.
func newMigratedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 Up 실패: %v", err)
	}
	pool, err := db.NewPool(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func count(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func setupCounter(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "CREATE TABLE tx_probe (v int NOT NULL)"); err != nil {
		t.Fatalf("CREATE TABLE: %v", err)
	}
}

func insertProbe(ctx context.Context, m *db.TxManager, v int) error {
	conn, err := m.DB(ctx)
	if err != nil {
		return err
	}
	_, err = conn.Exec(ctx, "INSERT INTO tx_probe (v) VALUES ($1)", v)
	return err
}

// ---------------------------------------------------------------------
// Q-185 세션 시간대
// ---------------------------------------------------------------------

func TestNewPool_Q185_SessionTimeZoneIsUTC(t *testing.T) {
	pool := newPool(t)
	var tz string
	if err := pool.QueryRow(context.Background(), "SHOW TimeZone").Scan(&tz); err != nil {
		t.Fatal(err)
	}
	if tz != "UTC" {
		t.Fatalf("SHOW TimeZone = %q, want UTC", tz)
	}
}

// 서버·DB 기본 시간대가 UTC가 아니고 주소에도 timezone이 없어도 NewPool의 세션은 UTC다.
func TestNewPool_Q185_UTCRegardlessOfDatabaseDefault(t *testing.T) {
	tempURL := testkit.TempDatabase(t)
	u, err := url.Parse(tempURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Del("timezone")
	u.RawQuery = q.Encode()
	bare := u.String()

	ctx := context.Background()
	admin := testkit.Pool(t, tempURL)
	if _, err := admin.Exec(ctx, `DO $$ BEGIN EXECUTE format('ALTER DATABASE %I SET timezone TO ''Asia/Seoul''', current_database()); END $$`); err != nil {
		t.Fatalf("ALTER DATABASE: %v", err)
	}

	// 대조군: 설정 없이 연 풀은 DB 기본값(Asia/Seoul)을 따른다.
	plain, err := pgxpool.New(ctx, bare)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(plain.Close)
	var plainTZ string
	if err := plain.QueryRow(ctx, "SHOW TimeZone").Scan(&plainTZ); err != nil {
		t.Fatal(err)
	}
	if plainTZ != "Asia/Seoul" {
		t.Skipf("대조군이 DB 기본 시간대를 따르지 않아 시험 전제가 성립하지 않는다: %q", plainTZ)
	}

	pool, err := db.NewPool(ctx, bare)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(pool.Close)
	var tz string
	if err := pool.QueryRow(ctx, "SHOW TimeZone").Scan(&tz); err != nil {
		t.Fatal(err)
	}
	if tz != "UTC" {
		t.Fatalf("SHOW TimeZone = %q, want UTC", tz)
	}
}

func TestNewPool_Q185_EveryPooledConnectionIsUTC(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	var conns []*pgxpool.Conn
	for range 3 {
		c, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
		var tz string
		if err := c.QueryRow(ctx, "SHOW TimeZone").Scan(&tz); err != nil {
			t.Fatal(err)
		}
		if tz != "UTC" {
			t.Errorf("연결 %d의 시간대 = %q", len(conns), tz)
		}
	}
	for _, c := range conns {
		c.Release()
	}
}

// ---------------------------------------------------------------------
// DEP-05 트랜잭션 관리자
// ---------------------------------------------------------------------

func TestTxManager_DEP05_CommitsOnSuccess(t *testing.T) {
	pool := newPool(t)
	setupCounter(t, pool)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	if err := m.InTx(context.Background(), func(ctx context.Context) error { return insertProbe(ctx, m, 1) }); err != nil {
		t.Fatalf("InTx: %v", err)
	}
	if n := count(t, pool, "tx_probe"); n != 1 {
		t.Fatalf("커밋 뒤 행 수 = %d, want 1", n)
	}
}

func TestTxManager_DEP05_RollsBackOnError(t *testing.T) {
	pool := newPool(t)
	setupCounter(t, pool)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	boom := errors.New("boom")
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		if err := insertProbe(ctx, m, 1); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("InTx 오류 = %v, want boom", err)
	}
	if n := count(t, pool, "tx_probe"); n != 0 {
		t.Fatalf("롤백 뒤 행 수 = %d, want 0", n)
	}
}

func TestTxManager_DEP05_NoRetryForPlainError(t *testing.T) {
	pool := newPool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	calls := 0
	err := m.InTx(context.Background(), func(context.Context) error {
		calls++
		return errors.New("plain")
	})
	if err == nil || calls != 1 {
		t.Fatalf("err=%v calls=%d, want 오류와 호출 1회", err, calls)
	}
}

func TestTxManager_DEP05_NestedInTxJoinsOuterTransaction(t *testing.T) {
	pool := newPool(t)
	setupCounter(t, pool)
	m := db.NewTxManager(pool, db.NewErrorMapper())

	var outerTx, innerTx, afterTx int64
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		q, err := m.DB(ctx)
		if err != nil {
			return err
		}
		if err := q.QueryRow(ctx, "SELECT txid_current()").Scan(&outerTx); err != nil {
			return err
		}
		if err := m.InTx(ctx, func(ctx context.Context) error {
			qi, err := m.DB(ctx)
			if err != nil {
				return err
			}
			return qi.QueryRow(ctx, "SELECT txid_current()").Scan(&innerTx)
		}); err != nil {
			return err
		}
		return q.QueryRow(ctx, "SELECT txid_current()").Scan(&afterTx)
	})
	if err != nil {
		t.Fatalf("InTx: %v", err)
	}
	if outerTx == 0 || outerTx != innerTx || outerTx != afterTx {
		t.Fatalf("txid 바깥=%d 안쪽=%d 이후=%d, 모두 같아야 한다", outerTx, innerTx, afterTx)
	}
}

func TestTxManager_DEP05_NestedErrorRollsBackWholeTransaction(t *testing.T) {
	pool := newPool(t)
	setupCounter(t, pool)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	boom := errors.New("inner boom")
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		if err := insertProbe(ctx, m, 1); err != nil {
			return err
		}
		return m.InTx(ctx, func(ctx context.Context) error {
			if err := insertProbe(ctx, m, 2); err != nil {
				return err
			}
			return boom
		})
	})
	if !errors.Is(err, boom) {
		t.Fatalf("InTx 오류 = %v", err)
	}
	if n := count(t, pool, "tx_probe"); n != 0 {
		t.Fatalf("행 수 = %d, 바깥 포함 전체가 롤백되어야 한다", n)
	}
}

func TestTxManager_DEP05_NestedSuccessCommitsAll(t *testing.T) {
	pool := newPool(t)
	setupCounter(t, pool)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		if err := insertProbe(ctx, m, 1); err != nil {
			return err
		}
		return m.InTx(ctx, func(ctx context.Context) error { return insertProbe(ctx, m, 2) })
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, "tx_probe"); n != 2 {
		t.Fatalf("행 수 = %d, want 2", n)
	}
}

func TestTxManager_DEP05_DBOutsideTransactionFails(t *testing.T) {
	pool := newPool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	q, err := m.DB(context.Background())
	if !errors.Is(err, db.ErrNoTransaction) {
		t.Fatalf("err = %v, want ErrNoTransaction", err)
	}
	if q != nil {
		t.Error("트랜잭션 밖에서 DBTX를 돌려주면 안 된다")
	}
}

func TestTxManager_DEP05_DBContextDoesNotLeakAfterCommit(t *testing.T) {
	pool := newPool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	var inner context.Context
	if err := m.InTx(context.Background(), func(ctx context.Context) error {
		inner = ctx
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// 끝난 트랜잭션의 ctx로 쓰면 오류가 나야 한다(닫힌 트랜잭션을 조용히 쓰지 않는다).
	if q, err := m.DB(inner); err == nil {
		if _, execErr := q.Exec(context.Background(), "SELECT 1"); execErr == nil {
			t.Fatal("끝난 트랜잭션에서 쿼리가 성공했다")
		}
	}
}

func TestTxManager_DEP05_IsolationLevelIsReadCommitted(t *testing.T) {
	pool := newPool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	var level string
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		q, err := m.DB(ctx)
		if err != nil {
			return err
		}
		return q.QueryRow(ctx, "SHOW transaction_isolation").Scan(&level)
	})
	if err != nil {
		t.Fatal(err)
	}
	if level != "read committed" {
		t.Fatalf("transaction_isolation = %q", level)
	}
}

func TestTxManager_DEP05_SessionTimeZoneIsUTCInTransaction(t *testing.T) {
	pool := newPool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	var tz string
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		q, err := m.DB(ctx)
		if err != nil {
			return err
		}
		return q.QueryRow(ctx, "SHOW TimeZone").Scan(&tz)
	})
	if err != nil || tz != "UTC" {
		t.Fatalf("tz=%q err=%v", tz, err)
	}
}

func TestTxManager_DEP05_BeginFailureIsReturned(t *testing.T) {
	pool := newPool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	pool.Close()
	calls := 0
	err := m.InTx(context.Background(), func(context.Context) error { calls++; return nil })
	if err == nil {
		t.Fatal("닫힌 풀에서 오류가 기대된다")
	}
	if calls != 0 {
		t.Fatalf("fn 호출 = %d, 트랜잭션을 못 열면 호출하지 않는다", calls)
	}
}

func TestTxManager_DEP05_CommitFailureIsReturned(t *testing.T) {
	pool := newMigratedPool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	// 지연 가능 제약이 없어도, 취소된 ctx에서의 커밋 실패 경로를 확인한다.
	ctx, cancel := context.WithCancel(context.Background())
	err := m.InTx(ctx, func(ctx context.Context) error {
		cancel()
		return nil
	})
	if err == nil {
		t.Fatal("ctx 취소 뒤 커밋은 오류여야 한다")
	}
}

// ---------------------------------------------------------------------
// Q-239, CODE-06 실제 제약 위반 매핑
// ---------------------------------------------------------------------

var (
	errLoginIDTaken   = errors.New("login id taken")
	errMemberNotFound = errors.New("member not found")
)

const insertMemberSQL = `INSERT INTO members (login_id, status, email, display_name, password_hash, time_zone, registered_at)
VALUES ($1, 'PENDING_VERIFICATION', $2, 'n', '$argon2id$x', 'UTC', '2027-03-01T09:00:00Z')`

func newMemberMapper(t *testing.T) *db.ErrorMapper {
	t.Helper()
	m := db.NewErrorMapper()
	for c, e := range map[string]error{
		"uq_members_login_id":         errLoginIDTaken,
		"fk_mail_send_records_member": errMemberNotFound,
	} {
		if err := m.Register(c, e); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func TestTxManager_Q239_RegisteredUniqueViolationBecomesDomainError(t *testing.T) {
	pool := newMigratedPool(t)
	m := db.NewTxManager(pool, newMemberMapper(t))
	insert := func() error {
		return m.InTx(context.Background(), func(ctx context.Context) error {
			q, err := m.DB(ctx)
			if err != nil {
				return err
			}
			_, err = q.Exec(ctx, insertMemberSQL, "dup_user", "a@example.com")
			return err
		})
	}
	if err := insert(); err != nil {
		t.Fatalf("첫 가입: %v", err)
	}
	err := insert()
	if !errors.Is(err, errLoginIDTaken) {
		t.Fatalf("err = %v, errLoginIDTaken 기대", err)
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code != "23505" {
		t.Errorf("원인 SQLSTATE = %s", pg.Code)
	}
	if n := count(t, pool, "members"); n != 1 {
		t.Fatalf("회원 수 = %d, want 1", n)
	}
}

func TestTxManager_Q239_UnregisteredCheckViolationIsUnmapped(t *testing.T) {
	pool := newMigratedPool(t)
	m := db.NewTxManager(pool, newMemberMapper(t))
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		q, err := m.DB(ctx)
		if err != nil {
			return err
		}
		// login_id 형식 위반(ck_members_login_id_format, 23514). 등록하지 않았다.
		_, err = q.Exec(ctx, insertMemberSQL, "BAD!", "a@example.com")
		return err
	})
	if !errors.Is(err, db.ErrUnmappedConstraint) {
		t.Fatalf("err = %v, ErrUnmappedConstraint 기대", err)
	}
	var co codeOnly
	if errors.As(err, &co) {
		t.Errorf("미등록 제약 오류가 Code()를 가졌다: %v", err)
	}
}

func TestTxManager_Q239_ForeignKeyViolationMapped(t *testing.T) {
	pool := newMigratedPool(t)
	m := db.NewTxManager(pool, newMemberMapper(t))
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		q, err := m.DB(ctx)
		if err != nil {
			return err
		}
		_, err = q.Exec(ctx,
			`INSERT INTO mail_send_records (member_id, kind, recorded_at)
			 VALUES ('018f0000-0000-7000-8000-000000000001', 'SIGNUP_VERIFICATION', '2027-03-01T09:00:00Z')`)
		return err
	})
	if !errors.Is(err, errMemberNotFound) {
		t.Fatalf("err = %v, errMemberNotFound 기대", err)
	}
}

func TestTxManager_Q239_RegisteredCheckViolationMapped(t *testing.T) {
	pool := newMigratedPool(t)
	mapper := db.NewErrorMapper()
	errBadLogin := errors.New("bad login id")
	if err := mapper.Register("ck_members_login_id_format", errBadLogin); err != nil {
		t.Fatal(err)
	}
	m := db.NewTxManager(pool, mapper)
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		q, err := m.DB(ctx)
		if err != nil {
			return err
		}
		_, err = q.Exec(ctx, insertMemberSQL, "BAD!", "a@example.com")
		return err
	})
	if !errors.Is(err, errBadLogin) {
		t.Fatalf("err = %v, errBadLogin 기대", err)
	}
}

// ---------------------------------------------------------------------
// ADR-09, 7.4절 재시도
// ---------------------------------------------------------------------

func TestTxManager_ADR09_SerializationFailureRetriedOnceThenSucceeds(t *testing.T) {
	pool := newPool(t)
	setupCounter(t, pool)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	calls := 0
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		calls++
		if err := insertProbe(ctx, m, calls); err != nil {
			return err
		}
		if calls == 1 {
			return &pgconn.PgError{Code: "40001"}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("InTx: %v", err)
	}
	if calls != 2 {
		t.Fatalf("fn 호출 = %d, want 2", calls)
	}
	// 첫 시도는 롤백되고 두 번째 시도만 남는다.
	var v int
	if n := count(t, pool, "tx_probe"); n != 1 {
		t.Fatalf("행 수 = %d, want 1", n)
	}
	if err := pool.QueryRow(context.Background(), "SELECT v FROM tx_probe").Scan(&v); err != nil || v != 2 {
		t.Fatalf("남은 행 v=%d err=%v, 두 번째 시도의 값(2)이어야 한다", v, err)
	}
}

func TestTxManager_ADR09_RetriesUseFreshTransaction(t *testing.T) {
	pool := newPool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	var ids []int64
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		q, err := m.DB(ctx)
		if err != nil {
			return err
		}
		var id int64
		if err := q.QueryRow(ctx, "SELECT txid_current()").Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
		if len(ids) == 1 {
			return &pgconn.PgError{Code: "40P01"}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] == ids[1] {
		t.Fatalf("재시도는 새 트랜잭션이어야 한다: %v", ids)
	}
}

func TestTxManager_ADR09_PersistentRetryableErrorBecomesConcurrentModification(t *testing.T) {
	for _, code := range []string{"40001", "40P01"} {
		t.Run("ADR-09 "+code, func(t *testing.T) {
			pool := newPool(t)
			setupCounter(t, pool)
			m := db.NewTxManager(pool, db.NewErrorMapper())
			calls := 0
			err := m.InTx(context.Background(), func(ctx context.Context) error {
				calls++
				if err := insertProbe(ctx, m, calls); err != nil {
					return err
				}
				return &pgconn.PgError{Code: code}
			})
			if !errors.Is(err, db.ErrConcurrentModification) {
				t.Fatalf("err = %v, ErrConcurrentModification 기대", err)
			}
			if calls != 2 {
				t.Fatalf("fn 호출 = %d, 정확히 2회여야 한다(최초 + 재시도 1회)", calls)
			}
			if n := count(t, pool, "tx_probe"); n != 0 {
				t.Fatalf("행 수 = %d, 모두 롤백되어야 한다", n)
			}
		})
	}
}

func TestTxManager_ADR09_WrappedRetryableErrorIsRetried(t *testing.T) {
	pool := newPool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	calls := 0
	err := m.InTx(context.Background(), func(context.Context) error {
		calls++
		if calls == 1 {
			return errors.Join(errors.New("저장 실패"), &pgconn.PgError{Code: "40001"})
		}
		return nil
	})
	if err != nil || calls != 2 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestTxManager_ADR09_NestedRetryableErrorRetriedOnlyAtTopLevel(t *testing.T) {
	pool := newPool(t)
	setupCounter(t, pool)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	outer, inner := 0, 0
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		outer++
		if err := insertProbe(ctx, m, outer); err != nil {
			return err
		}
		return m.InTx(ctx, func(context.Context) error {
			inner++
			if inner == 1 {
				return &pgconn.PgError{Code: "40001"}
			}
			return nil
		})
	})
	if err != nil {
		t.Fatalf("InTx: %v", err)
	}
	// 안쪽이 스스로 재시도하면 바깥 호출은 1회로 끝난다. 최상위에서만 재시도하므로 둘 다 2회다.
	if outer != 2 || inner != 2 {
		t.Fatalf("outer=%d inner=%d, 둘 다 2회여야 한다", outer, inner)
	}
	if n := count(t, pool, "tx_probe"); n != 1 {
		t.Fatalf("행 수 = %d, 재시도한 바깥 시도의 1행만 남아야 한다", n)
	}
}

func TestTxManager_ADR09_NestedPersistentFailureCountsOncePerTopLevelAttempt(t *testing.T) {
	pool := newPool(t)
	m := db.NewTxManager(pool, db.NewErrorMapper())
	outer, inner := 0, 0
	err := m.InTx(context.Background(), func(ctx context.Context) error {
		outer++
		return m.InTx(ctx, func(context.Context) error {
			inner++
			return &pgconn.PgError{Code: "40P01"}
		})
	})
	if !errors.Is(err, db.ErrConcurrentModification) {
		t.Fatalf("err = %v", err)
	}
	if outer != 2 || inner != 2 {
		t.Fatalf("outer=%d inner=%d, 둘 다 2회여야 한다", outer, inner)
	}
}

// 실제 교착(40P01)을 두 트랜잭션으로 만든다. 첫 시도에서만 서로 엇갈려 잠그고,
// PostgreSQL이 한쪽을 중단하면 그쪽만 재시도해 둘 다 성공한다.
func TestTxManager_ADR09_RealDeadlockRetriedOnce(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "CREATE TABLE lock_probe (id int PRIMARY KEY, v int NOT NULL); INSERT INTO lock_probe VALUES (1, 0), (2, 0)"); err != nil {
		t.Fatal(err)
	}
	m := db.NewTxManager(pool, db.NewErrorMapper())

	var held sync.WaitGroup // 두 트랜잭션이 각자 첫 행을 잠갔다
	held.Add(2)
	var mu sync.Mutex
	attempts := map[int]int{}

	worker := func(first, second int) error {
		return m.InTx(ctx, func(ctx context.Context) error {
			mu.Lock()
			attempts[first]++
			attempt := attempts[first]
			mu.Unlock()
			q, err := m.DB(ctx)
			if err != nil {
				return err
			}
			if _, err := q.Exec(ctx, "UPDATE lock_probe SET v = v + 1 WHERE id = $1", first); err != nil {
				return err
			}
			if attempt == 1 {
				held.Done()
				held.Wait()
			}
			_, err = q.Exec(ctx, "UPDATE lock_probe SET v = v + 1 WHERE id = $1", second)
			return err
		})
	}

	errs := make(chan error, 2)
	go func() { errs <- worker(1, 2) }()
	go func() { errs <- worker(2, 1) }()
	for range 2 {
		select {
		case err := <-errs:
			if err != nil {
				t.Errorf("worker 오류: %v", err)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("교착 시험이 끝나지 않았다")
		}
	}
	total := attempts[1] + attempts[2]
	if total != 3 {
		t.Fatalf("총 시도 = %d(%v), 교착으로 한쪽만 1회 재시도해 3이어야 한다", total, attempts)
	}
	var sum int
	if err := pool.QueryRow(ctx, "SELECT sum(v) FROM lock_probe").Scan(&sum); err != nil || sum != 4 {
		t.Fatalf("sum=%d err=%v, 두 트랜잭션의 갱신 4건이 모두 반영되어야 한다", sum, err)
	}
}

// ---------------------------------------------------------------------
// panic
// ---------------------------------------------------------------------

func TestTxManager_CODE06_PanicRollsBackAndRepanics(t *testing.T) {
	pool := newPool(t)
	setupCounter(t, pool)
	m := db.NewTxManager(pool, db.NewErrorMapper())

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_ = m.InTx(context.Background(), func(ctx context.Context) error {
			if err := insertProbe(ctx, m, 1); err != nil {
				return err
			}
			panic("의도한 panic")
		})
	}()
	if recovered != "의도한 panic" {
		t.Fatalf("recover = %v, 같은 panic 값이어야 한다", recovered)
	}
	if n := count(t, pool, "tx_probe"); n != 0 {
		t.Fatalf("행 수 = %d, panic 시 롤백되어야 한다", n)
	}
	// 풀에 연결이 반환되어 이어서 쓸 수 있다.
	if err := m.InTx(context.Background(), func(ctx context.Context) error { return insertProbe(ctx, m, 2) }); err != nil {
		t.Fatalf("panic 뒤 InTx: %v", err)
	}
	if n := count(t, pool, "tx_probe"); n != 1 {
		t.Fatalf("행 수 = %d, want 1", n)
	}
}

// ---------------------------------------------------------------------
// OPS-08 goose 마이그레이션
// ---------------------------------------------------------------------

func lastMigrationVersion(t *testing.T, fsys fs.FS) int64 {
	t.Helper()
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		t.Fatal(err)
	}
	var last int64
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		prefix, _, _ := strings.Cut(name, "_")
		v, err := strconv.ParseInt(prefix, 10, 64)
		if err != nil {
			t.Fatalf("마이그레이션 파일명 %q: %v", name, err)
		}
		last = max(last, v)
	}
	if last == 0 {
		t.Fatal("마이그레이션 파일이 없다")
	}
	return last
}

func TestMigrate_OPS08_AppliesAllAndIsIdempotent(t *testing.T) {
	fsys, err := fs.Sub(dbmigrations.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	want := lastMigrationVersion(t, fsys)
	pool := newPool(t)
	ctx := context.Background()

	if err := db.Migrate(ctx, pool, fsys, discardLogger()); err != nil {
		t.Fatalf("첫 Migrate: %v", err)
	}
	var version int64
	if err := pool.QueryRow(ctx, "SELECT max(version_id) FROM goose_db_version WHERE is_applied").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != want {
		t.Fatalf("goose 버전 = %d, 마지막 파일 %d", version, want)
	}
	if n := count(t, pool, "members"); n != 0 { // 마이그레이션이 만든 테이블이 있다
		t.Fatalf("members 행 수 = %d", n)
	}
	rows := count(t, pool, "goose_db_version")

	if err := db.Migrate(ctx, pool, fsys, discardLogger()); err != nil {
		t.Fatalf("두 번째 Migrate: %v", err)
	}
	if got := count(t, pool, "goose_db_version"); got != rows {
		t.Fatalf("goose_db_version 행 수 %d -> %d, 재실행은 변경이 없어야 한다", rows, got)
	}
}

func TestMigrate_OPS08_MatchesTestkitMigrator(t *testing.T) {
	fsys, err := fs.Sub(dbmigrations.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	dbURL := testkit.TempDatabase(t)
	pool, err := db.NewPool(context.Background(), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(context.Background(), pool, fsys, discardLogger()); err != nil {
		t.Fatal(err)
	}
	got, err := testkit.Migrator(t, dbURL).GetDBVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := lastMigrationVersion(t, fsys); got != want {
		t.Fatalf("goose 버전 = %d, want %d", got, want)
	}
}

func TestMigrate_OPS08_ErrorsAreReturned(t *testing.T) {
	fsys, err := fs.Sub(dbmigrations.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("마이그레이션 파일 없음", func(t *testing.T) {
		pool := newPool(t)
		if err := db.Migrate(context.Background(), pool, fstest.MapFS{}, discardLogger()); err == nil {
			t.Fatal("오류가 기대된다")
		}
	})
	t.Run("닫힌 풀", func(t *testing.T) {
		pool := newPool(t)
		pool.Close()
		if err := db.Migrate(context.Background(), pool, fsys, discardLogger()); err == nil {
			t.Fatal("오류가 기대된다")
		}
	})
	t.Run("잘못된 SQL", func(t *testing.T) {
		pool := newPool(t)
		bad := fstest.MapFS{"00001_bad.sql": {Data: []byte("-- +goose Up\nTHIS IS NOT SQL;\n")}}
		if err := db.Migrate(context.Background(), pool, bad, discardLogger()); err == nil {
			t.Fatal("오류가 기대된다")
		}
	})
}
