//go:build integration

// 회원 포트 통합 시험(BE-34). 기대 동작은 도메인 BR-07·BR-30·BR-54, PRD AC-51·AC-72, 데이터 모델 9.1절(상대 회원 FOR SHARE)에서
// 옮겼다. member 컨텍스트의 memberapi 구현(Lookup, ActiveLocker)이 아직 없어 이 시험은 members 테이블을 SQL로 읽는
// 시험용 구현(sqlMembers)을 쓴다. 어댑터가 파사드 결과와 오류를 그대로 전달하는지, 잠금 의미가 데이터 모델과 맞는지를 확인한다.
// 실제 member 구현이 생기면 sqlMembers를 그 구현으로 바꿔 같은 시험을 돌린다.
package member_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/sharing/adapter/member"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/testkit"
)

var t0 = time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)

const pwdHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNo"

// sqlMembers는 시험용 memberapi.Lookup·ActiveLocker다. 활성 회원만, 로그인 식별자는 정확 일치로 읽는다.
type sqlMembers struct{ tx *db.TxManager }

var (
	_ memberapi.Lookup       = sqlMembers{}
	_ memberapi.ActiveLocker = sqlMembers{}
)

func (m sqlMembers) FindActiveByLoginID(ctx context.Context, loginID string) (memberapi.ActiveMember, error) {
	dbtx, err := m.tx.DB(ctx)
	if err != nil {
		return memberapi.ActiveMember{}, err
	}
	var out memberapi.ActiveMember
	err = dbtx.QueryRow(ctx, `SELECT id, login_id, display_name FROM members WHERE login_id = $1 AND status = 'ACTIVE'`, loginID).
		Scan(&out.MemberID, &out.LoginID, &out.DisplayName)
	if errors.Is(err, pgx.ErrNoRows) {
		return memberapi.ActiveMember{}, memberapi.ErrMemberNotFound
	}
	return out, err
}

func (m sqlMembers) LockActiveShared(ctx context.Context, id uuid.UUID) error {
	dbtx, err := m.tx.DB(ctx)
	if err != nil {
		return err
	}
	var status string
	err = dbtx.QueryRow(ctx, `SELECT status FROM members WHERE id = $1 FOR SHARE`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "ACTIVE") {
		return memberapi.ErrMemberNotFound
	}
	return err
}

func (m sqlMembers) DisplayNames(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]memberapi.MemberName, error) {
	dbtx, err := m.tx.DB(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := dbtx.Query(ctx, `SELECT id, coalesce(display_name, ''), status = 'WITHDRAWN' FROM members WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]memberapi.MemberName{}
	for rows.Next() {
		var n memberapi.MemberName
		if err := rows.Scan(&n.MemberID, &n.DisplayName, &n.Withdrawn); err != nil {
			return nil, err
		}
		out[n.MemberID] = n
	}
	return out, rows.Err()
}

func (sqlMembers) TimeZoneOf(context.Context, uuid.UUID) (memberapi.TimeZoneInfo, error) {
	return memberapi.TimeZoneInfo{}, errors.New("sharing은 시간대를 읽지 않는다")
}

func (sqlMembers) FindActiveByEmail(context.Context, string) (memberapi.ActiveMember, error) {
	return memberapi.ActiveMember{}, errors.New("대상 찾기는 이메일을 조회하지 않는다(BR-30)")
}

type env struct {
	pool    *pgxpool.Pool
	tx      *db.TxManager
	members *member.Members
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 Up 실패: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	tx := db.NewTxManager(pool, db.NewErrorMapper())
	sm := sqlMembers{tx: tx}
	return &env{pool: pool, tx: tx, members: member.NewMembers(sm, sm)}
}

func (e *env) insert(t *testing.T, loginID, status, name string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	var q string
	args := []any{id, loginID, name, pwdHash, t0}
	switch status {
	case "ACTIVE":
		q = `INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone, registered_at, activated_at, updated_at)
VALUES ($1, $2, 'ACTIVE', $2 || '@example.com', $3, $4, 'Asia/Seoul', $5, $5, $5)`
	case "PENDING_VERIFICATION":
		q = `INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone, registered_at, updated_at)
VALUES ($1, $2, 'PENDING_VERIFICATION', $2 || '@example.com', $3, $4, 'Asia/Seoul', $5, $5)`
	case "WITHDRAWN":
		q = `INSERT INTO members (id, login_id, status, withdrawn_at, updated_at) VALUES ($1, $2, 'WITHDRAWN', $3, $3)`
		args = []any{id, loginID, t0}
	default:
		t.Fatalf("알 수 없는 상태 %s", status)
	}
	if _, err := e.pool.Exec(context.Background(), q, args...); err != nil {
		t.Fatalf("회원 %s(%s) 삽입 실패: %v", loginID, status, err)
	}
	return id
}

func (e *env) inTx(t *testing.T, fn func(ctx context.Context) error) error {
	t.Helper()
	return e.tx.InTx(context.Background(), fn)
}

func TestMembers_AC51_AC72_BR30_FindActiveByLoginIDExactMatchOfActiveOnly(t *testing.T) {
	e := newEnv(t)
	id := e.insert(t, "kim01", "ACTIVE", "김철수")
	e.insert(t, "kim02", "PENDING_VERIFICATION", "대기")
	e.insert(t, "kim03", "WITHDRAWN", "")

	cases := []struct {
		name  string
		input string
		found bool
	}{
		{"정확 일치는 표시 이름을 준다(AC-51)", "kim01", true},
		{"부분 일치는 찾지 않는다(AC-51)", "kim", false},
		{"대소문자가 다르면 찾지 않는다", "KIM01", false},
		{"앞뒤 공백이 있으면 찾지 않는다", " kim01", false},
		{"인증 대기 회원은 찾지 않는다(AC-51)", "kim02", false},
		{"탈퇴 회원은 찾지 않는다(AC-51)", "kim03", false},
		{"이메일 입력은 찾지 않는다(AC-72)", "kim01@example.com", false},
		{"빈 입력", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got app.ActiveMember
			err := e.inTx(t, func(ctx context.Context) error {
				var err error
				got, err = e.members.FindActiveByLoginID(ctx, c.input)
				return err
			})
			if !c.found {
				if !errors.Is(err, app.ErrMemberNotFound) {
					t.Errorf("오류 = %v, 기대 ErrMemberNotFound(사유를 구분하지 않음, BR-30)", err)
				}
				return
			}
			if err != nil || got != (app.ActiveMember{ID: id, LoginID: "kim01", DisplayName: "김철수"}) {
				t.Errorf("결과 = %+v, 오류 %v", got, err)
			}
		})
	}
}

func TestMembers_BR07_BR30_LockActiveSharedBlocksWithdrawalUntilCommit(t *testing.T) {
	e := newEnv(t)
	active := e.insert(t, "kim01", "ACTIVE", "김철수")
	pending := e.insert(t, "kim02", "PENDING_VERIFICATION", "대기")
	withdrawn := e.insert(t, "kim03", "WITHDRAWN", "")

	for name, id := range map[string]uuid.UUID{"인증 대기": pending, "탈퇴": withdrawn, "없는 회원": uuid.NewV7()} {
		err := e.inTx(t, func(ctx context.Context) error { return e.members.LockActiveShared(ctx, id) })
		if !errors.Is(err, app.ErrMemberNotFound) {
			t.Errorf("%s 오류 = %v, 기대 ErrMemberNotFound", name, err)
		}
	}

	err := e.inTx(t, func(ctx context.Context) error {
		if err := e.members.LockActiveShared(ctx, active); err != nil {
			return err
		}
		// 탈퇴는 자기 회원 행을 FOR UPDATE로 잠근다(9.1절). FOR SHARE가 걸려 있으면 막히고, 다른 FOR SHARE는 통과한다.
		if !nowaitFails(t, e.pool, `SELECT 1 FROM members WHERE id = $1 FOR UPDATE NOWAIT`, active) {
			t.Error("FOR SHARE를 건 회원에 다른 연결의 FOR UPDATE(탈퇴)가 통과했다")
		}
		if nowaitFails(t, e.pool, `SELECT 1 FROM members WHERE id = $1 FOR SHARE NOWAIT`, active) {
			t.Error("FOR SHARE끼리는 막히면 안 된다")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if nowaitFails(t, e.pool, `SELECT 1 FROM members WHERE id = $1 FOR UPDATE NOWAIT`, active) {
		t.Error("커밋 뒤에도 회원 행이 잠겨 있다")
	}
}

func TestMembers_BR07_DisplayNamesShowWithdrawnWithoutName(t *testing.T) {
	e := newEnv(t)
	active := e.insert(t, "kim01", "ACTIVE", "김철수")
	withdrawn := e.insert(t, "kim03", "WITHDRAWN", "")
	var got map[uuid.UUID]app.MemberName
	err := e.inTx(t, func(ctx context.Context) error {
		var err error
		got, err = e.members.DisplayNames(ctx, []uuid.UUID{active, withdrawn, uuid.NewV7()})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[active] != (app.MemberName{DisplayName: "김철수"}) || got[withdrawn] != (app.MemberName{Withdrawn: true}) {
		t.Errorf("표시 이름 = %+v", got)
	}
}

// nowaitFails는 별도 연결에서 sql(NOWAIT)이 잠금 충돌(55P03)로 실패하는지 돌려준다.
func nowaitFails(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) bool {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, sql, args...); err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
		return true
	}
	t.Fatalf("NOWAIT 쿼리 오류가 잠금 충돌이 아니다: %v", err)
	return false
}
