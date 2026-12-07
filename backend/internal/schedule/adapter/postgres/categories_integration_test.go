//go:build integration

// 카테고리 저장소 포트와 회원 이벤트 구독 통합 시험(BE-18).
// 기대 동작은 도메인 BR-07, BR-10, BR-12~BR-15, Q-85, Q-100, PRD AC-01, AC-12, AC-13, 아키텍처 5.4·5.5절,
// 데이터 모델 3.7절·6.4절·9.2절에서 옮겼다. 도우미(setup, insertActiveMember 등)는 같은 패키지의
// category_queries_integration_test.go가 정의한다. 회원 행은 SQL로 직접 넣는다(DEP-04).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/schedule/...
package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/platform/events"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/testkit"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

type env struct {
	pool *pgxpool.Pool
	tx   *db.TxManager
	cats *schedulepg.CategoryRepository
	scs  *schedulepg.OwnerScheduleRepository
	disp *events.Dispatcher
}

// newEnv는 마이그레이션한 DB에 저장소와 디스패처를 조립한다. 구독 등록은 cmd/tcalendar의 registerSubscribers와 같다.
func newEnv(t *testing.T) *env {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 실패: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	mapper := db.NewErrorMapper()
	for c, e := range schedulepg.ConstraintErrors() {
		if err := mapper.Register(c, e); err != nil {
			t.Fatal(err)
		}
	}
	tx := db.NewTxManager(pool, mapper)
	cats := schedulepg.NewCategoryRepository(tx)
	scs := schedulepg.NewOwnerScheduleRepository(tx)
	subs := app.NewCategorySubscribers(cats, scs, fixedClock{t0})
	d := events.NewDispatcher()
	events.Subscribe(d, "schedule.category.on_member_activated", subs.OnMemberActivated)
	events.Subscribe(d, "schedule.category.on_member_withdrawn", subs.OnMemberWithdrawn)
	return &env{pool: pool, tx: tx, cats: cats, scs: scs, disp: d}
}

func (e *env) publish(t *testing.T, event any) {
	t.Helper()
	err := e.tx.InTx(context.Background(), func(ctx context.Context) error { return e.disp.Publish(ctx, event) })
	if err != nil {
		t.Fatalf("Publish(%T) 실패: %v", event, err)
	}
}

func (e *env) inTx(t *testing.T, fn func(ctx context.Context) error) error {
	t.Helper()
	return e.tx.InTx(context.Background(), fn)
}

func mustCatName(t *testing.T, s string) domain.CategoryName {
	t.Helper()
	n, err := domain.NewCategoryName(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) newCategory(t *testing.T, owner uuid.UUID, name string, at time.Time) domain.Category {
	t.Helper()
	var out domain.Category
	err := e.inTx(t, func(ctx context.Context) error {
		c, err := e.cats.Create(ctx, domain.Category{ID: uuid.NewV7(), OwnerID: owner, Name: mustCatName(t, name), CreatedAt: at})
		out = c
		return err
	})
	if err != nil {
		t.Fatalf("Create(%s) 실패: %v", name, err)
	}
	return out
}

func (e *env) defaultOf(t *testing.T, owner uuid.UUID) domain.Category {
	t.Helper()
	var out domain.Category
	err := e.inTx(t, func(ctx context.Context) error {
		c, err := e.cats.DefaultByOwner(ctx, owner)
		out = c
		return err
	})
	if err != nil {
		t.Fatalf("DefaultByOwner 실패: %v", err)
	}
	return out
}

func TestCategorySubscribers_AC01_AC12_BR10_Q100_DefaultCategoryOnActivated(t *testing.T) {
	e := newEnv(t)
	m := insertActiveMember(t, e.pool, "alice01")
	other := insertActiveMember(t, e.pool, "bob01")

	e.publish(t, memberapi.MemberActivated{MemberID: m, At: t0})
	if n := countRows(t, e.pool, `SELECT count(*) FROM categories WHERE owner_id=$1`, m); n != 1 {
		t.Fatalf("카테고리 수 = %d, want 1", n)
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM categories WHERE owner_id=$1 AND is_default AND name='기본'`, m); n != 1 {
		t.Fatalf("기본 카테고리 수 = %d, want 1", n)
	}
	c := e.defaultOf(t, m)
	if c.Name.String() != "기본" || !c.IsDefault || c.OwnerID != m || !c.CreatedAt.Equal(t0) || !c.UpdatedAt.Equal(t0) {
		t.Errorf("default = %+v", c)
	}

	// 재전달: 여전히 1개이고 같은 행이다.
	e.publish(t, memberapi.MemberActivated{MemberID: m, At: t0})
	if n := countRows(t, e.pool, `SELECT count(*) FROM categories WHERE owner_id=$1`, m); n != 1 {
		t.Errorf("재전달 후 카테고리 수 = %d, want 1", n)
	}
	if again := e.defaultOf(t, m); again.ID != c.ID {
		t.Errorf("기본 카테고리가 바뀌었다: %v -> %v", c.ID, again.ID)
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM categories WHERE owner_id=$1`, other); n != 0 {
		t.Errorf("다른 회원에게 만들어졌다: %d", n)
	}
}

func TestCategorySubscribers_AC12_RollbackOnPublisherFailure(t *testing.T) {
	e := newEnv(t)
	m := insertActiveMember(t, e.pool, "alice01")
	boom := errors.New("boom")
	err := e.inTx(t, func(ctx context.Context) error {
		if err := e.disp.Publish(ctx, memberapi.MemberActivated{MemberID: m, At: t0}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM categories WHERE owner_id=$1`, m); n != 0 {
		t.Errorf("롤백됐어야 한다: %d", n)
	}
}

func TestCategorySubscribers_BR07_WithdrawnRemovesOwnData(t *testing.T) {
	e := newEnv(t)
	a := insertActiveMember(t, e.pool, "alice01")
	b := insertActiveMember(t, e.pool, "bob01")
	e.publish(t, memberapi.MemberActivated{MemberID: a})
	e.publish(t, memberapi.MemberActivated{MemberID: b})
	aWork := e.newCategory(t, a, "Work", t0.Add(time.Minute))
	bWork := e.newCategory(t, b, "Work", t0.Add(time.Minute))
	insertSingleSchedule(t, e.pool, a, aWork.ID, "a1")
	insertSingleSchedule(t, e.pool, a, e.defaultOf(t, a).ID, "a2")
	insertRecurringScheduleWithCompletions(t, e.pool, a, aWork.ID, "a3", 2)
	insertSingleSchedule(t, e.pool, b, bWork.ID, "b1")
	bRec := insertRecurringScheduleWithCompletions(t, e.pool, b, bWork.ID, "b2", 2)

	e.publish(t, memberapi.MemberWithdrawn{MemberID: a, At: t0})

	for _, q := range []string{
		`SELECT count(*) FROM schedules WHERE owner_id=$1`,
		`SELECT count(*) FROM categories WHERE owner_id=$1`,
	} {
		if n := countRows(t, e.pool, q, a); n != 0 {
			t.Errorf("%s = %d, want 0", q, n)
		}
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM categories WHERE owner_id=$1`, b); n != 2 {
		t.Errorf("다른 회원 카테고리 = %d, want 2", n)
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM schedules WHERE owner_id=$1`, b); n != 2 {
		t.Errorf("다른 회원 일정 = %d, want 2", n)
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM schedule_completions WHERE schedule_id=$1`, bRec); n != 2 {
		t.Errorf("다른 회원 완료 기록 = %d, want 2", n)
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM schedule_completions c JOIN schedules s ON s.id=c.schedule_id WHERE s.owner_id=$1`, a); n != 0 {
		t.Errorf("탈퇴 회원 완료 기록이 남았다: %d", n)
	}
	// 탈퇴 직후 재전달도 오류 없이 끝난다(빈 상태).
	e.publish(t, memberapi.MemberWithdrawn{MemberID: a, At: t0})
}

func TestCategoryRepository_AC13_BR14_Q85_DuplicateNames(t *testing.T) {
	e := newEnv(t)
	m := insertActiveMember(t, e.pool, "alice01")
	other := insertActiveMember(t, e.pool, "bob01")
	e.publish(t, memberapi.MemberActivated{MemberID: m})
	e.newCategory(t, m, "work", t0)

	create := func(owner uuid.UUID, name string) error {
		return e.inTx(t, func(ctx context.Context) error {
			_, err := e.cats.Create(ctx, domain.Category{ID: uuid.NewV7(), OwnerID: owner, Name: mustCatName(t, name), CreatedAt: t0})
			return err
		})
	}
	cases := []struct {
		name  string
		owner uuid.UUID
		in    string
		dup   bool
	}{
		{"AC-13 대소문자만 다른 이름", m, "Work", true},
		{"앞뒤 공백은 제거된 뒤 비교", m, "  WORK  ", true},
		{"같은 이름", m, "work", true},
		{"기본과 같은 이름", m, "기본", true},
		{"BR-14 다른 회원은 같은 이름 가능", other, "Work", false},
		{"다른 이름", m, "work2", false},
		{"Q-181 비ASCII 대소문자는 구분", m, "Éa", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := create(c.owner, c.in)
			if c.dup {
				if !errors.Is(err, domain.ErrCategoryNameDuplicate) {
					t.Fatalf("err = %v, want ErrCategoryNameDuplicate", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v", err)
			}
		})
	}
	t.Run("비ASCII 대문자와 소문자는 서로 다른 이름", func(t *testing.T) {
		if err := create(m, "éa"); err != nil {
			t.Errorf("err = %v", err)
		}
	})
}

func TestCategoryRepository_Create_RoundTrip(t *testing.T) {
	e := newEnv(t)
	m := insertActiveMember(t, e.pool, "alice01")
	e.publish(t, memberapi.MemberActivated{MemberID: m})
	at := time.Date(2027, 3, 1, 10, 0, 0, 0, time.FixedZone("KST", 9*3600))
	c := e.newCategory(t, m, "  공부😀  ", at)
	if c.IsDefault || c.Name.String() != "공부😀" || c.OwnerID != m || !c.CreatedAt.Equal(at) || !c.UpdatedAt.Equal(at) {
		t.Errorf("c = %+v", c)
	}
	if c.CreatedAt.Location() != time.UTC {
		t.Errorf("시각은 UTC로 돌려준다: %v", c.CreatedAt.Location())
	}
	var got domain.Category
	if err := e.inTx(t, func(ctx context.Context) error {
		var err error
		got, err = e.cats.ByID(ctx, m, c.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got != c {
		t.Errorf("ByID = %+v, want %+v", got, c)
	}
}

func TestCategoryRepository_BR12_ByIDScoping(t *testing.T) {
	e := newEnv(t)
	a := insertActiveMember(t, e.pool, "alice01")
	b := insertActiveMember(t, e.pool, "bob01")
	mine := e.newCategory(t, a, "Mine", t0)

	cases := []struct {
		name  string
		owner uuid.UUID
		id    uuid.UUID
	}{
		{"BR-12 남의 것", b, mine.ID},
		{"없는 ID", a, uuid.NewV7()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ops := map[string]func(ctx context.Context) error{
				"ByID": func(ctx context.Context) error { _, err := e.cats.ByID(ctx, c.owner, c.id); return err },
				"LockForUpdate": func(ctx context.Context) error {
					_, err := e.cats.LockForUpdate(ctx, c.owner, c.id)
					return err
				},
				"CountSchedules": func(ctx context.Context) error {
					n, err := e.cats.CountSchedules(ctx, c.owner, c.id)
					if err == nil && n != 0 {
						t.Errorf("count = %d", n)
					}
					return nil
				},
				"Rename": func(ctx context.Context) error {
					return e.cats.Rename(ctx, domain.Category{ID: c.id, OwnerID: c.owner, Name: mustCatName(t, "X"), UpdatedAt: t0})
				},
				"Delete": func(ctx context.Context) error { return e.cats.Delete(ctx, c.owner, c.id) },
			}
			for op, fn := range ops {
				err := e.inTx(t, fn)
				if op == "CountSchedules" {
					continue
				}
				if !errors.Is(err, app.ErrNotFound) {
					t.Errorf("%s: err = %v, want ErrNotFound", op, err)
				}
			}
		})
	}
	// 남의 시도가 원본을 건드리지 않았다.
	if got := e.defaultOrNone(t, a); got {
		t.Error("기본이 없는 회원에게 기본이 생겼다")
	}
	var after domain.Category
	_ = e.inTx(t, func(ctx context.Context) error {
		var err error
		after, err = e.cats.ByID(ctx, a, mine.ID)
		return err
	})
	if after.Name.String() != "Mine" {
		t.Errorf("원본이 바뀌었다: %+v", after)
	}
}

func (e *env) defaultOrNone(t *testing.T, owner uuid.UUID) bool {
	t.Helper()
	err := e.inTx(t, func(ctx context.Context) error {
		_, err := e.cats.DefaultByOwner(ctx, owner)
		return err
	})
	if err == nil {
		return true
	}
	if !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("DefaultByOwner err = %v", err)
	}
	return false
}

func TestCategoryRepository_EP30_ListOrderAndScheduleCount(t *testing.T) {
	e := newEnv(t)
	m := insertActiveMember(t, e.pool, "alice01")
	other := insertActiveMember(t, e.pool, "bob01")
	// 기본을 가장 늦게 만들어도 목록은 기본이 먼저다.
	c1 := e.newCategory(t, m, "Beta", t0.Add(1*time.Minute))
	c2 := e.newCategory(t, m, "Alpha", t0.Add(2*time.Minute))
	e.publish(t, memberapi.MemberActivated{MemberID: m})
	e.publish(t, memberapi.MemberActivated{MemberID: other})
	def := e.defaultOf(t, m)
	insertSingleSchedule(t, e.pool, m, c1.ID, "s1")
	insertSingleSchedule(t, e.pool, m, c1.ID, "s2")
	insertSingleSchedule(t, e.pool, m, def.ID, "s3")
	insertSingleSchedule(t, e.pool, other, e.defaultOf(t, other).ID, "o1")

	var got []app.CategorySummary
	if err := e.inTx(t, func(ctx context.Context) error {
		var err error
		got, err = e.cats.ListByOwner(ctx, m)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	wantIDs := []uuid.UUID{def.ID, c1.ID, c2.ID}
	wantCounts := []int{1, 2, 0}
	if len(got) != 3 {
		t.Fatalf("len = %d", len(got))
	}
	for i := range got {
		if got[i].ID != wantIDs[i] || got[i].ScheduleCount != wantCounts[i] {
			t.Errorf("[%d] = %s(%d), want %s(%d)", i, got[i].Name, got[i].ScheduleCount, wantIDs[i], wantCounts[i])
		}
	}
	if !got[0].IsDefault || got[0].Name.String() != "기본" {
		t.Errorf("첫 항목이 기본이 아니다: %+v", got[0])
	}

	var n int
	var empty []app.CategorySummary
	_ = e.inTx(t, func(ctx context.Context) error {
		n, _ = e.cats.CountSchedules(ctx, m, c1.ID)
		empty, _ = e.cats.ListByOwner(ctx, uuid.NewV7())
		return nil
	})
	if n != 2 {
		t.Errorf("CountSchedules = %d, want 2", n)
	}
	if len(empty) != 0 {
		t.Errorf("없는 회원 목록 = %v", empty)
	}
}

func TestCategoryRepository_UC06_Rename(t *testing.T) {
	e := newEnv(t)
	m := insertActiveMember(t, e.pool, "alice01")
	e.publish(t, memberapi.MemberActivated{MemberID: m})
	c := e.newCategory(t, m, "Work", t0)
	e.newCategory(t, m, "Study", t0)
	def := e.defaultOf(t, m)
	later := t0.Add(time.Hour)

	// 대소문자만 바꾸는 자기 자신 변경은 허용(Q-85).
	if err := c.Rename(mustCatName(t, "WORK"), later); err != nil {
		t.Fatal(err)
	}
	if err := e.inTx(t, func(ctx context.Context) error { return e.cats.Rename(ctx, c) }); err != nil {
		t.Fatalf("Rename 실패: %v", err)
	}
	var got domain.Category
	_ = e.inTx(t, func(ctx context.Context) error { got, _ = e.cats.ByID(ctx, m, c.ID); return nil })
	if got.Name.String() != "WORK" || !got.UpdatedAt.Equal(later) || !got.CreatedAt.Equal(t0) {
		t.Errorf("got = %+v", got)
	}

	// 다른 카테고리 이름과 충돌.
	dup := got
	dup.Name = mustCatName(t, "study")
	err := e.inTx(t, func(ctx context.Context) error { return e.cats.Rename(ctx, dup) })
	if !errors.Is(err, domain.ErrCategoryNameDuplicate) {
		t.Errorf("err = %v, want ErrCategoryNameDuplicate", err)
	}

	// 기본은 0행이라 ErrNotFound(도메인이 먼저 막지만 저장소도 방어).
	d := def
	d.Name = mustCatName(t, "Renamed")
	d.UpdatedAt = later
	err = e.inTx(t, func(ctx context.Context) error { return e.cats.Rename(ctx, d) })
	if !errors.Is(err, app.ErrNotFound) {
		t.Errorf("기본 Rename err = %v, want ErrNotFound", err)
	}
	if again := e.defaultOf(t, m); again.Name.String() != "기본" {
		t.Errorf("기본 이름이 바뀌었다: %s", again.Name)
	}
}

func TestCategoryRepository_UC07_BR15_MoveAndDelete(t *testing.T) {
	e := newEnv(t)
	m := insertActiveMember(t, e.pool, "alice01")
	b := insertActiveMember(t, e.pool, "bob01")
	e.publish(t, memberapi.MemberActivated{MemberID: m})
	e.publish(t, memberapi.MemberActivated{MemberID: b})
	c := e.newCategory(t, m, "Work", t0)
	keep := e.newCategory(t, m, "Keep", t0)
	def := e.defaultOf(t, m)
	insertSingleSchedule(t, e.pool, m, c.ID, "w1")
	insertSingleSchedule(t, e.pool, m, c.ID, "w2")
	insertSingleSchedule(t, e.pool, m, keep.ID, "k1")
	later := t0.Add(time.Hour)

	var moved int64
	err := e.inTx(t, func(ctx context.Context) error {
		if _, err := e.cats.LockForUpdate(ctx, m, c.ID); err != nil {
			return err
		}
		var err error
		moved, err = e.cats.MoveSchedulesToDefault(ctx, m, c.ID, later)
		if err != nil {
			return err
		}
		return e.cats.Delete(ctx, m, c.ID)
	})
	if err != nil {
		t.Fatal(err)
	}
	if moved != 2 {
		t.Errorf("moved = %d, want 2", moved)
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM schedules WHERE category_id=$1`, def.ID); n != 2 {
		t.Errorf("기본으로 옮겨진 일정 = %d, want 2", n)
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM schedules WHERE category_id=$1`, keep.ID); n != 1 {
		t.Errorf("다른 카테고리 일정 = %d, want 1", n)
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM schedules WHERE updated_at=$1`, later); n != 2 {
		t.Errorf("수정 시각 갱신 = %d, want 2", n)
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM categories WHERE id=$1`, c.ID); n != 0 {
		t.Error("카테고리가 지워지지 않았다")
	}

	t.Run("빈 카테고리는 0건 이동", func(t *testing.T) {
		empty := e.newCategory(t, m, "Empty", t0)
		var n int64
		if err := e.inTx(t, func(ctx context.Context) error {
			var err error
			n, err = e.cats.MoveSchedulesToDefault(ctx, m, empty.ID, later)
			return err
		}); err != nil || n != 0 {
			t.Errorf("n=%d err=%v", n, err)
		}
	})
	t.Run("기본은 Delete가 ErrNotFound", func(t *testing.T) {
		err := e.inTx(t, func(ctx context.Context) error { return e.cats.Delete(ctx, m, def.ID) })
		if !errors.Is(err, app.ErrNotFound) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("이미 지운 카테고리 재삭제는 ErrNotFound", func(t *testing.T) {
		err := e.inTx(t, func(ctx context.Context) error { return e.cats.Delete(ctx, m, c.ID) })
		if !errors.Is(err, app.ErrNotFound) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("BR-12 남의 카테고리 일정 이동은 0건", func(t *testing.T) {
		var n int64
		_ = e.inTx(t, func(ctx context.Context) error {
			n, _ = e.cats.MoveSchedulesToDefault(ctx, b, keep.ID, later)
			return nil
		})
		if n != 0 {
			t.Errorf("n = %d", n)
		}
		if c := countRows(t, e.pool, `SELECT count(*) FROM schedules WHERE category_id=$1`, keep.ID); c != 1 {
			t.Errorf("남의 일정이 옮겨졌다: %d", c)
		}
	})
}

func TestCategoryRepository_Locks(t *testing.T) {
	e := newEnv(t)
	m := insertActiveMember(t, e.pool, "alice01")
	b := insertActiveMember(t, e.pool, "bob01")
	e.publish(t, memberapi.MemberActivated{MemberID: m})
	c1 := e.newCategory(t, m, "A", t0)
	c2 := e.newCategory(t, m, "B", t0)
	bc := e.newCategory(t, b, "A", t0)
	def := e.defaultOf(t, m)
	ids := []uuid.UUID{c2.ID, c1.ID, c1.ID, bc.ID, uuid.NewV7()}

	idsOf := func(cs []domain.Category) map[uuid.UUID]bool {
		out := map[uuid.UUID]bool{}
		for _, c := range cs {
			out[c.ID] = true
		}
		return out
	}
	assertAscending := func(t *testing.T, cs []domain.Category) {
		t.Helper()
		for i := 1; i < len(cs); i++ {
			if string(cs[i-1].ID[:]) >= string(cs[i].ID[:]) {
				t.Errorf("id 오름차순이 아니다: %v", cs)
			}
		}
	}

	err := e.inTx(t, func(ctx context.Context) error {
		shared, err := e.cats.LockShared(ctx, m, ids)
		if err != nil {
			return err
		}
		if got := idsOf(shared); len(shared) != 2 || !got[c1.ID] || !got[c2.ID] {
			t.Errorf("LockShared = %v (남의 것·없는 것·중복은 빠져야 한다)", shared)
		}
		assertAscending(t, shared)

		many, err := e.cats.LockManyForUpdate(ctx, m, ids)
		if err != nil {
			return err
		}
		if got := idsOf(many); len(many) != 2 || !got[c1.ID] || !got[c2.ID] {
			t.Errorf("LockManyForUpdate = %v", many)
		}
		assertAscending(t, many)

		all, err := e.cats.LockAllForUpdate(ctx, m)
		if err != nil {
			return err
		}
		if got := idsOf(all); len(all) != 3 || !got[def.ID] {
			t.Errorf("LockAllForUpdate = %v", all)
		}
		assertAscending(t, all)

		one, err := e.cats.LockForUpdate(ctx, m, c1.ID)
		if err != nil || one.ID != c1.ID {
			t.Errorf("LockForUpdate = %v, %v", one, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("빈 목록", func(t *testing.T) {
		err := e.inTx(t, func(ctx context.Context) error {
			for name, fn := range map[string]func() ([]domain.Category, error){
				"LockShared(빈 ids)":         func() ([]domain.Category, error) { return e.cats.LockShared(ctx, m, nil) },
				"LockManyForUpdate(빈 ids)":  func() ([]domain.Category, error) { return e.cats.LockManyForUpdate(ctx, m, []uuid.UUID{}) },
				"LockShared(남의 것만)":         func() ([]domain.Category, error) { return e.cats.LockShared(ctx, m, []uuid.UUID{bc.ID}) },
				"LockAllForUpdate(카테고리 없음)": func() ([]domain.Category, error) { return e.cats.LockAllForUpdate(ctx, uuid.NewV7()) },
			} {
				got, err := fn()
				if err != nil {
					t.Errorf("%s: err = %v", name, err)
				}
				if len(got) != 0 {
					t.Errorf("%s: %v, want 빈 목록", name, got)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestCategoryRepository_BR07_DeleteByOwner(t *testing.T) {
	e := newEnv(t)
	a := insertActiveMember(t, e.pool, "alice01")
	b := insertActiveMember(t, e.pool, "bob01")
	e.publish(t, memberapi.MemberActivated{MemberID: a})
	e.publish(t, memberapi.MemberActivated{MemberID: b})
	e.newCategory(t, a, "Work", t0)
	bc := e.newCategory(t, b, "Work", t0)
	insertSingleSchedule(t, e.pool, a, e.defaultOf(t, a).ID, "a1")
	insertSingleSchedule(t, e.pool, b, bc.ID, "b1")

	var ns, nc int64
	err := e.inTx(t, func(ctx context.Context) error {
		var err error
		if ns, err = e.scs.DeleteByOwner(ctx, a); err != nil {
			return err
		}
		nc, err = e.cats.DeleteByOwner(ctx, a)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if ns != 1 || nc != 2 {
		t.Errorf("schedules=%d categories=%d, want 1, 2", ns, nc)
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM categories WHERE owner_id=$1`, b); n != 2 {
		t.Errorf("다른 회원 카테고리 = %d", n)
	}
	if n := countRows(t, e.pool, `SELECT count(*) FROM schedules WHERE owner_id=$1`, b); n != 1 {
		t.Errorf("다른 회원 일정 = %d", n)
	}
	// 지울 것이 없어도 오류가 아니다.
	err = e.inTx(t, func(ctx context.Context) error {
		n1, err := e.scs.DeleteByOwner(ctx, a)
		if err != nil || n1 != 0 {
			t.Errorf("schedules n=%d err=%v", n1, err)
		}
		n2, err := e.cats.DeleteByOwner(ctx, a)
		if err != nil || n2 != 0 {
			t.Errorf("categories n=%d err=%v", n2, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRepositories_DEP05_NoTransaction(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	id, owner := uuid.NewV7(), uuid.NewV7()
	c := domain.Category{ID: id, OwnerID: owner, Name: mustCatName(t, "X"), CreatedAt: t0, UpdatedAt: t0}
	ops := map[string]func() error{
		"CreateDefault":          func() error { _, err := e.cats.CreateDefault(ctx, id, owner, t0); return err },
		"Create":                 func() error { _, err := e.cats.Create(ctx, c); return err },
		"ByID":                   func() error { _, err := e.cats.ByID(ctx, owner, id); return err },
		"DefaultByOwner":         func() error { _, err := e.cats.DefaultByOwner(ctx, owner); return err },
		"ListByOwner":            func() error { _, err := e.cats.ListByOwner(ctx, owner); return err },
		"CountSchedules":         func() error { _, err := e.cats.CountSchedules(ctx, owner, id); return err },
		"LockForUpdate":          func() error { _, err := e.cats.LockForUpdate(ctx, owner, id); return err },
		"LockShared":             func() error { _, err := e.cats.LockShared(ctx, owner, nil); return err },
		"LockManyForUpdate":      func() error { _, err := e.cats.LockManyForUpdate(ctx, owner, nil); return err },
		"LockAllForUpdate":       func() error { _, err := e.cats.LockAllForUpdate(ctx, owner); return err },
		"Rename":                 func() error { return e.cats.Rename(ctx, c) },
		"MoveSchedulesToDefault": func() error { _, err := e.cats.MoveSchedulesToDefault(ctx, owner, id, t0); return err },
		"Delete":                 func() error { return e.cats.Delete(ctx, owner, id) },
		"Categories.DeleteByOwner": func() error {
			_, err := e.cats.DeleteByOwner(ctx, owner)
			return err
		},
		"Schedules.DeleteByOwner": func() error { _, err := e.scs.DeleteByOwner(ctx, owner); return err },
	}
	for name, fn := range ops {
		t.Run(name, func(t *testing.T) {
			if err := fn(); !errors.Is(err, db.ErrNoTransaction) {
				t.Errorf("err = %v, want ErrNoTransaction", err)
			}
		})
	}
}

func TestCategoryRepository_CorruptStoredName(t *testing.T) {
	// 도메인 검증을 우회해 DB에 직접 넣은 21자 이름은 읽을 때 데이터 손상 오류가 된다(제약이 없다면).
	e := newEnv(t)
	m := insertActiveMember(t, e.pool, "alice01")
	// 읽기 경로의 방어 검증을 시험하려고 시험 DB에서만 길이 CHECK를 뗀다.
	if _, err := e.pool.Exec(context.Background(), `ALTER TABLE categories DROP CONSTRAINT ck_categories_name_length`); err != nil {
		t.Fatal(err)
	}
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO categories (id, owner_id, name, is_default, created_at, updated_at) VALUES ($1,$2,$3,false,$4,$4)`,
		uuid.NewV7(), m, "123456789012345678901", t0)
	if err != nil {
		t.Fatalf("손상 행 삽입 실패: %v", err)
	}
	err = e.inTx(t, func(ctx context.Context) error {
		_, err := e.cats.ListByOwner(ctx, m)
		return err
	})
	if err == nil {
		t.Error("손상된 이름을 읽었는데 오류가 없다")
	}
	err = e.inTx(t, func(ctx context.Context) error {
		_, err := e.cats.LockAllForUpdate(ctx, m)
		return err
	})
	if err == nil {
		t.Error("LockAllForUpdate도 손상 오류여야 한다")
	}
}
