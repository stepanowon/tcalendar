//go:build integration

// 카테고리 유스케이스 통합 시험(BE-19). 실제 CategoryRepository와 TxManager(PostgreSQL)를 쓰고 이벤트 발행만 기록용 가짜다.
// 기대 동작은 BR-10, BR-13~BR-16, Q-85, Q-186, NFR-26, PRD AC-12, AC-14, AC-16에서 옮겼다. 회원·일정 행은 SQL로 직접 넣는다(DEP-04).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/schedule/app/
package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	memberpg "tcalendar/backend/internal/member/adapter/postgres"
	"tcalendar/backend/internal/platform/db"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/testkit"
)

const itPwdHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNo"

// eventSnapshot은 CategoryDeleted가 호출된 순간의 DB 상태다. tx*는 호출 ctx의 트랜잭션에서, pool*은 별도 연결에서 읽는다.
type eventSnapshot struct {
	categoryID, ownerID uuid.UUID
	at                  time.Time
	inTx                bool
	txInCategory        int // 삭제 대상 카테고리에 남은 일정(이동 뒤라면 0)
	txInDefault         int // 기본 카테고리의 일정
	txCategoryRows      int // 삭제 대상 카테고리 행(삭제 전이면 1)
	poolInCategory      int // 커밋 전이면 다른 연결에는 옛 상태가 보인다
	poolCategoryRows    int
}

type probeEvents struct {
	tx    *db.TxManager
	pool  *pgxpool.Pool
	t     *testing.T
	err   error
	snaps []eventSnapshot
}

func (p *probeEvents) CategoryDeleted(ctx context.Context, cid, owner uuid.UUID, at time.Time) error {
	s := eventSnapshot{categoryID: cid, ownerID: owner, at: at}
	if dbtx, err := p.tx.DB(ctx); err == nil {
		s.inTx = true
		s.txInCategory = scalar(p.t, dbtx, `SELECT count(*) FROM schedules WHERE category_id=$1`, cid)
		s.txInDefault = scalar(p.t, dbtx, `SELECT count(*) FROM schedules s JOIN categories c ON c.id=s.category_id WHERE c.owner_id=$1 AND c.is_default`, owner)
		s.txCategoryRows = scalar(p.t, dbtx, `SELECT count(*) FROM categories WHERE id=$1`, cid)
	}
	s.poolInCategory = scalar(p.t, p.pool, `SELECT count(*) FROM schedules WHERE category_id=$1`, cid)
	s.poolCategoryRows = scalar(p.t, p.pool, `SELECT count(*) FROM categories WHERE id=$1`, cid)
	p.snaps = append(p.snaps, s)
	return p.err
}

// scalar는 정수 1개를 돌려주는 쿼리를 실행한다. DBTX와 풀 모두 받는다.
func scalar(t *testing.T, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := q.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("조회 실패(%s): %v", sql, err)
	}
	return n
}

type itEnv struct {
	pool   *pgxpool.Pool
	tx     *db.TxManager
	cats   *schedulepg.CategoryRepository
	events *probeEvents
	svc    *app.CategoryService
	clock  time.Time
}

func newItEnv(t *testing.T) *itEnv {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 실패: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	mapper := db.NewErrorMapper()
	for _, table := range []map[string]error{schedulepg.ConstraintErrors(), memberpg.ConstraintErrors()} {
		for c, e := range table {
			if err := mapper.Register(c, e); err != nil {
				t.Fatal(err)
			}
		}
	}
	tx := db.NewTxManager(pool, mapper)
	cats := schedulepg.NewCategoryRepository(tx)
	events := &probeEvents{tx: tx, pool: pool, t: t}
	now := time.Date(2027, 3, 2, 9, 0, 0, 0, time.UTC)
	svc := app.NewCategories(app.CategoriesDeps{Tx: tx, Categories: cats, Events: events, Clock: fixedClock{now}})
	return &itEnv{pool: pool, tx: tx, cats: cats, events: events, svc: svc, clock: now}
}

// member는 활성 회원과 '기본' 카테고리를 만든다.
func (e *itEnv) member(t *testing.T, loginID string) (owner, def uuid.UUID) {
	t.Helper()
	owner = uuid.NewV7()
	at := catT0
	if _, err := e.pool.Exec(context.Background(), `
INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone, registered_at, activated_at, updated_at)
VALUES ($1, $2, 'ACTIVE', $3, $4, $5, 'Asia/Seoul', $6, $6, $6)`,
		owner, loginID, loginID+"@example.com", "시험 "+loginID, itPwdHash, at); err != nil {
		t.Fatalf("회원 삽입 실패: %v", err)
	}
	err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		c, err := e.cats.CreateDefault(ctx, uuid.NewV7(), owner, at)
		def = c.ID
		return err
	})
	if err != nil {
		t.Fatalf("기본 카테고리 생성 실패: %v", err)
	}
	return owner, def
}

func (e *itEnv) schedules(t *testing.T, owner, category uuid.UUID, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		_, err := e.pool.Exec(context.Background(), `
INSERT INTO schedules (id, owner_id, category_id, title, is_all_day, start_at, end_at, is_recurring, created_at, updated_at)
VALUES ($1, $2, $3, $4, false, $5, $6, false, $5, $5)`,
			uuid.NewV7(), owner, category, "일정", catT0, catT0.Add(time.Hour))
		if err != nil {
			t.Fatalf("일정 삽입 실패: %v", err)
		}
	}
}

func (e *itEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	return scalar(t, e.pool, sql, args...)
}

func (e *itEnv) inCategory(t *testing.T, id uuid.UUID) int {
	return e.count(t, `SELECT count(*) FROM schedules WHERE category_id=$1`, id)
}

func (e *itEnv) categoryExists(t *testing.T, id uuid.UUID) bool {
	return e.count(t, `SELECT count(*) FROM categories WHERE id=$1`, id) == 1
}

func (e *itEnv) nameOf(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), `SELECT name FROM categories WHERE id=$1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (e *itEnv) create(t *testing.T, owner uuid.UUID, name string) app.CategoryView {
	t.Helper()
	v, err := e.svc.Create(context.Background(), owner, name)
	if err != nil {
		t.Fatalf("Create(%q) 실패: %v", name, err)
	}
	return v
}

func TestCategoryIntegration_AC16_BR15_DeleteMovesSchedulesToDefaultAndPublishesOnce(t *testing.T) {
	e := newItEnv(t)
	owner, def := e.member(t, "kim01")
	otherOwner, otherDef := e.member(t, "lee01")
	work := e.create(t, owner, "Work")
	theirs := e.create(t, otherOwner, "Theirs")
	e.schedules(t, owner, work.ID, 3)
	e.schedules(t, owner, def, 1)
	e.schedules(t, otherOwner, theirs.ID, 2)

	if err := e.svc.Delete(context.Background(), owner, work.ID); err != nil {
		t.Fatal(err)
	}

	if e.categoryExists(t, work.ID) {
		t.Error("카테고리가 삭제되어야 한다")
	}
	if n := e.inCategory(t, def); n != 4 {
		t.Errorf("기본 카테고리 일정 = %d, want 4 (원래 1 + 이동 3)", n)
	}
	if n := e.count(t, `SELECT count(*) FROM schedules WHERE owner_id=$1`, owner); n != 4 {
		t.Errorf("회원 일정 총수 = %d, want 4 (삭제되지 않음)", n)
	}
	if n := e.inCategory(t, theirs.ID); n != 2 || !e.categoryExists(t, theirs.ID) || e.inCategory(t, otherDef) != 0 {
		t.Errorf("다른 회원의 데이터가 바뀌었다(theirs=%d)", n)
	}

	if len(e.events.snaps) != 1 {
		t.Fatalf("CategoryDeleted 발행 = %d회, want 1", len(e.events.snaps))
	}
	s := e.events.snaps[0]
	if s.categoryID != work.ID || s.ownerID != owner || !s.at.Equal(e.clock) {
		t.Errorf("이벤트 인자 = %+v", s)
	}
	// 발행 시점: 같은 트랜잭션, 일정 이동 뒤, 카테고리 삭제 전(BR-15, BR-16, Q-186).
	if !s.inTx {
		t.Error("이벤트가 삭제와 같은 트랜잭션 ctx에서 발행되어야 한다(ADR-08)")
	}
	if s.txInCategory != 0 || s.txInDefault != 4 {
		t.Errorf("발행 시점 트랜잭션 안: 대상 카테고리 일정 %d(want 0), 기본 일정 %d(want 4) — 이동 뒤여야 한다", s.txInCategory, s.txInDefault)
	}
	if s.txCategoryRows != 1 {
		t.Errorf("발행 시점에 카테고리 행 = %d, want 1 — 삭제 전이어야 한다", s.txCategoryRows)
	}
	// 별도 연결에서는 아직 커밋 전이라 옛 상태가 보여야 한다(같은 트랜잭션이라는 증거).
	if s.poolInCategory != 3 || s.poolCategoryRows != 1 {
		t.Errorf("발행 시점 다른 연결: 대상 카테고리 일정 %d(want 3), 행 %d(want 1)", s.poolInCategory, s.poolCategoryRows)
	}
}

func TestCategoryIntegration_AC16_Delete_EventErrorRollsEverythingBack(t *testing.T) {
	e := newItEnv(t)
	owner, def := e.member(t, "kim01")
	work := e.create(t, owner, "Work")
	e.schedules(t, owner, work.ID, 3)
	boom := errors.New("subscriber failed")
	e.events.err = boom

	err := e.svc.Delete(context.Background(), owner, work.ID)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want 이벤트 오류 전달", err)
	}
	if n := e.inCategory(t, work.ID); n != 3 {
		t.Errorf("대상 카테고리 일정 = %d, want 3 (이동이 롤백되어야 한다)", n)
	}
	if n := e.inCategory(t, def); n != 0 {
		t.Errorf("기본 카테고리 일정 = %d, want 0", n)
	}
	if !e.categoryExists(t, work.ID) {
		t.Error("카테고리가 남아 있어야 한다")
	}
	if len(e.events.snaps) != 1 {
		t.Errorf("이벤트 호출 = %d, want 1", len(e.events.snaps))
	}
}

func TestCategoryIntegration_AC16_Delete_EmptyCategory(t *testing.T) {
	e := newItEnv(t)
	owner, def := e.member(t, "kim01")
	empty := e.create(t, owner, "빈 카테고리")
	if err := e.svc.Delete(context.Background(), owner, empty.ID); err != nil {
		t.Fatal(err)
	}
	if e.categoryExists(t, empty.ID) || e.inCategory(t, def) != 0 || len(e.events.snaps) != 1 {
		t.Errorf("빈 카테고리 삭제 결과가 이상하다(이벤트 %d회)", len(e.events.snaps))
	}
}

func TestCategoryIntegration_AC12_BR10_DefaultCategoryUntouched(t *testing.T) {
	e := newItEnv(t)
	owner, def := e.member(t, "kim01")
	e.schedules(t, owner, def, 2)
	ctx := context.Background()

	_, err := e.svc.Rename(ctx, owner, def, "새 이름")
	requireCode(t, err, "DEFAULT_CATEGORY_PROTECTED")
	_, err = e.svc.DeletionImpact(ctx, owner, def)
	requireCode(t, err, "DEFAULT_CATEGORY_PROTECTED")
	err = e.svc.Delete(ctx, owner, def)
	requireCode(t, err, "DEFAULT_CATEGORY_PROTECTED")

	if got := e.nameOf(t, def); got != "기본" {
		t.Errorf("기본 카테고리 이름 = %q", got)
	}
	if e.inCategory(t, def) != 2 || len(e.events.snaps) != 0 {
		t.Errorf("일정 %d건, 이벤트 %d회 — 변하지 않아야 한다", e.inCategory(t, def), len(e.events.snaps))
	}
}

func TestCategoryIntegration_AC14_BR14_NameUniqueness(t *testing.T) {
	e := newItEnv(t)
	owner, _ := e.member(t, "kim01")
	other, _ := e.member(t, "lee01")
	ctx := context.Background()
	work := e.create(t, owner, "Work")
	home := e.create(t, owner, "Home")

	t.Run("20자는 저장된다", func(t *testing.T) {
		name := strings.Repeat("가", 20)
		v := e.create(t, owner, name)
		if e.nameOf(t, v.ID) != name {
			t.Error("20자 이름이 저장되지 않았다")
		}
	})
	t.Run("Create는 '기본'과 같은 이름을 거부한다", func(t *testing.T) {
		_, err := e.svc.Create(ctx, owner, "기본")
		requireCode(t, err, "CATEGORY_NAME_DUPLICATE")
	})
	t.Run("Create는 공백을 잘라도 같은 이름을 거부한다", func(t *testing.T) {
		_, err := e.svc.Create(ctx, owner, "  기본 ")
		requireCode(t, err, "CATEGORY_NAME_DUPLICATE")
	})
	t.Run("Create는 영문 대소문자만 다른 이름을 거부한다", func(t *testing.T) {
		_, err := e.svc.Create(ctx, owner, "WORK")
		requireCode(t, err, "CATEGORY_NAME_DUPLICATE")
		_, err = e.svc.Create(ctx, owner, "Work")
		requireCode(t, err, "CATEGORY_NAME_DUPLICATE")
	})
	t.Run("Rename은 다른 카테고리의 이름을 거부하고 이름이 그대로다", func(t *testing.T) {
		_, err := e.svc.Rename(ctx, owner, home.ID, "work")
		requireCode(t, err, "CATEGORY_NAME_DUPLICATE")
		if got := e.nameOf(t, home.ID); got != "Home" {
			t.Errorf("이름 = %q, want Home", got)
		}
	})
	t.Run("Rename은 '기본'으로 바꾸는 것도 거부한다", func(t *testing.T) {
		_, err := e.svc.Rename(ctx, owner, home.ID, "기본")
		requireCode(t, err, "CATEGORY_NAME_DUPLICATE")
	})
	t.Run("Q-85 자기 자신과 대소문자만 다른 이름으로 바꾸는 것은 허용된다", func(t *testing.T) {
		v, err := e.svc.Rename(ctx, owner, work.ID, "WORK")
		if err != nil {
			t.Fatal(err)
		}
		if v.Name != "WORK" || e.nameOf(t, work.ID) != "WORK" {
			t.Errorf("이름 = %q/%q, want WORK", v.Name, e.nameOf(t, work.ID))
		}
		// 같은 이름으로 다시 바꿔도(변화 없음) 통과한다.
		if _, err := e.svc.Rename(ctx, owner, work.ID, "WORK"); err != nil {
			t.Errorf("같은 이름 재변경: %v", err)
		}
	})
	t.Run("이름 유일성은 회원별이다", func(t *testing.T) {
		if _, err := e.svc.Create(ctx, other, "Work"); err != nil {
			t.Errorf("다른 회원은 같은 이름을 쓸 수 있다: %v", err)
		}
	})
	t.Run("검증 오류는 DB를 거치지 않는다", func(t *testing.T) {
		_, err := e.svc.Create(ctx, owner, strings.Repeat("a", 21))
		_ = requireFieldErr(t, err, "name", "LENGTH_OUT_OF_RANGE")
		_, err = e.svc.Create(ctx, owner, "   ")
		_ = requireFieldErr(t, err, "name", "REQUIRED")
	})
}

func TestCategoryIntegration_NFR26_Q94_ForeignCategoryIsNotFoundAndUntouched(t *testing.T) {
	e := newItEnv(t)
	owner, _ := e.member(t, "kim01")
	intruder, _ := e.member(t, "lee01")
	work := e.create(t, owner, "Work")
	e.schedules(t, owner, work.ID, 2)
	ctx := context.Background()

	_, err := e.svc.Rename(ctx, intruder, work.ID, "탈취")
	requireCode(t, err, "CATEGORY_NOT_FOUND")
	_, err = e.svc.DeletionImpact(ctx, intruder, work.ID)
	requireCode(t, err, "CATEGORY_NOT_FOUND")
	err = e.svc.Delete(ctx, intruder, work.ID)
	requireCode(t, err, "CATEGORY_NOT_FOUND")
	// 없는 ID도 같은 오류다.
	missing := uuid.NewV7()
	_, err = e.svc.Rename(ctx, owner, missing, "x")
	requireCode(t, err, "CATEGORY_NOT_FOUND")
	err = e.svc.Delete(ctx, owner, missing)
	requireCode(t, err, "CATEGORY_NOT_FOUND")

	if e.nameOf(t, work.ID) != "Work" || e.inCategory(t, work.ID) != 2 || len(e.events.snaps) != 0 {
		t.Error("남의 요청이 데이터를 바꿨거나 이벤트를 냈다")
	}
}

func TestCategoryIntegration_UC05_List_DefaultFirstThenCreationOrderWithCounts(t *testing.T) {
	e := newItEnv(t)
	owner, def := e.member(t, "kim01")
	other, _ := e.member(t, "lee01")
	a := e.create(t, owner, "A")
	b := e.create(t, owner, "B")
	e.create(t, other, "Z")
	e.schedules(t, owner, a.ID, 2)
	e.schedules(t, owner, def, 1)

	got, err := e.svc.List(context.Background(), owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	if got[0].ID != def || !got[0].IsDefault || got[0].Name != "기본" || got[0].ScheduleCount != 1 {
		t.Errorf("got[0] = %+v", got[0])
	}
	if got[1].ID != a.ID || got[1].ScheduleCount != 2 || got[1].Initial != "A" {
		t.Errorf("got[1] = %+v", got[1])
	}
	if got[2].ID != b.ID || got[2].ScheduleCount != 0 || got[2].IsDefault {
		t.Errorf("got[2] = %+v", got[2])
	}
	if v := e.create(t, owner, "C"); v.ScheduleCount != 0 || v.IsDefault {
		t.Errorf("Create view = %+v", v)
	}
}

func TestCategoryIntegration_Q92_DeletionImpact_CountsAndEmptyShareLists(t *testing.T) {
	e := newItEnv(t)
	owner, _ := e.member(t, "kim01")
	work := e.create(t, owner, "Work")
	e.schedules(t, owner, work.ID, 3)

	imp, err := e.svc.DeletionImpact(context.Background(), owner, work.ID)
	if err != nil {
		t.Fatal(err)
	}
	if imp.CategoryID != work.ID || imp.Name != "Work" || imp.ScheduleCount != 3 {
		t.Errorf("impact = %+v", imp)
	}
	if imp.ShareImpacts == nil || len(imp.ShareImpacts) != 0 || imp.DefaultCategorySharedWith == nil || len(imp.DefaultCategorySharedWith) != 0 {
		t.Errorf("M1은 빈 슬라이스(nil 아님)여야 한다: %+v", imp)
	}
	if !e.categoryExists(t, work.ID) || e.inCategory(t, work.ID) != 3 {
		t.Error("영향 조회는 아무것도 바꾸지 않는다")
	}
}
