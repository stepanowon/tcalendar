//go:build integration

// 일정 등록과 등록 검증 전용(BE-26) 통합 시험. 실제 ScheduleRepository, CategoryRepository, TxManager(PostgreSQL)를 쓰고
// 소유자 시간대 포트만 가짜다. 기대 동작은 BR-11, BR-12, BR-21, BR-27, BR-61, Q-94, Q-112, Q-206, Q-225,
// PRD AC-18, AC-87, AC-88에서 옮겼다. 회원 행은 SQL로 직접 넣고 시간대는 이름으로 읽는다(DEP-04).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/schedule/app/
package app_test

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// regItEnv는 itEnv 위에 일정 서비스를 얹는다.
type regItEnv struct {
	*itEnv
	svc   *app.ScheduleService
	owner uuid.UUID
	def   uuid.UUID
}

// newRegItEnv는 zone 시간대의 활성 회원과 '기본' 카테고리를 만든다.
func newRegItEnv(t *testing.T, zone string) *regItEnv {
	t.Helper()
	base := newItEnv(t)
	owner, def := base.member(t, "kim01")
	if _, err := base.pool.Exec(context.Background(), `UPDATE members SET time_zone=$2 WHERE id=$1`, owner, zone); err != nil {
		t.Fatalf("시간대 설정 실패: %v", err)
	}
	loc, err := localtime.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	svc := app.NewSchedules(app.SchedulesDeps{
		Tx: base.tx, Schedules: schedulepg.NewScheduleRepository(base.tx), Categories: base.cats,
		Owners: regOwners{loc: loc}, Clock: fixedClock{base.clock},
	})
	return &regItEnv{itEnv: base, svc: svc, owner: owner, def: def}
}

func (e *regItEnv) rows(t *testing.T) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM schedules WHERE owner_id=$1`, e.owner)
}

// storedRow는 DB에 저장된 값이다. 시각은 UTC, 입력 현지 일시는 벽시계 문자열이다.
type storedRow struct {
	categoryID                  uuid.UUID
	title                       string
	memo                        *string
	isAllDay, isRecurring       bool
	startAt, endAt              *time.Time
	freq                        *string
	inputStart, inputEnd        *string
	inputTZ, baseTZ             *string
	occurrenceCount, matchedCnt *int
}

func (e *regItEnv) row(t *testing.T, id uuid.UUID) storedRow {
	t.Helper()
	var r storedRow
	err := e.pool.QueryRow(context.Background(), `
SELECT category_id, title, memo, is_all_day, is_recurring, start_at, end_at, recurrence_frequency,
       to_char(input_local_start, 'YYYY-MM-DD"T"HH24:MI'), to_char(input_local_end, 'YYYY-MM-DD"T"HH24:MI'),
       input_time_zone, base_time_zone, occurrence_count, matched_completion_count
FROM schedules WHERE id=$1`, id).Scan(&r.categoryID, &r.title, &r.memo, &r.isAllDay, &r.isRecurring, &r.startAt, &r.endAt, &r.freq,
		&r.inputStart, &r.inputEnd, &r.inputTZ, &r.baseTZ, &r.occurrenceCount, &r.matchedCnt)
	if err != nil {
		t.Fatalf("일정 행 조회 실패: %v", err)
	}
	return r
}

func TestRegisterIntegration_AC18_BR11_BR21_DefaultCategoryAndLengths(t *testing.T) {
	ctx := context.Background()
	e := newRegItEnv(t, zoneSeoul)
	in := single(strings.Repeat("가", 100), "2027-03-02", "10:00", "2027-03-02", "11:00")
	in.Memo = strings.Repeat("나", 1000)
	v, err := e.svc.RegisterSchedule(ctx, e.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	r := e.row(t, v.ID)
	if r.categoryID != e.def || len([]rune(r.title)) != 100 || r.memo == nil || len([]rune(*r.memo)) != 1000 || r.isRecurring || r.isAllDay {
		t.Errorf("행 = %+v", r)
	}
	if r.inputTZ != nil || r.baseTZ != nil || r.freq != nil {
		t.Errorf("단일 일정은 입력 기준 일시·계산 시간대·반복 규칙이 없다: %+v", r)
	}
	if v.Category.ID != e.def || v.Category.Name != "기본" {
		t.Errorf("category = %+v", v.Category)
	}
	if n := e.inCategory(t, e.def); n != 1 {
		t.Errorf("기본 카테고리 일정 = %d, want 1", n)
	}

	for name, bad := range map[string]app.ScheduleInput{
		"제목 101자":  single(strings.Repeat("가", 101), "2027-03-02", "10:00", "2027-03-02", "11:00"),
		"제목 공백만":   single("  ", "2027-03-02", "10:00", "2027-03-02", "11:00"),
		"메모 1001자": {Title: "a", Memo: strings.Repeat("나", 1001), Period: in.Period},
	} {
		if _, err := e.svc.RegisterSchedule(ctx, e.owner, bad); err == nil {
			t.Errorf("%s: 오류가 있어야 한다", name)
		}
	}
	if n := e.rows(t); n != 1 {
		t.Errorf("일정 행 = %d, want 1 (거부된 입력은 저장되지 않는다)", n)
	}
}

func TestRegisterIntegration_AC87_Q112_Q206_ValidationOnlyCreatesNoRow(t *testing.T) {
	ctx := context.Background()
	e := newRegItEnv(t, zoneNY)

	res, err := e.svc.ValidateRegistration(ctx, e.owner, single("점검", "2027-03-14", "02:30", "2027-03-14", "03:15"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Valid || res.ResolvedPeriod == nil || sv(res.ResolvedPeriod.Start) != "2027-03-14T03:30:00-04:00" ||
		len(res.Errors) != 1 || res.Errors[0].Code != "START_AFTER_END" || len(res.DstAdjustments) != 1 {
		t.Errorf("res = %+v", res)
	}
	// 저장 가능한 입력도 검증 전용은 행을 만들지 않는다.
	if res, err := e.svc.ValidateRegistration(ctx, e.owner, single("점검", "2027-03-14", "02:30", "2027-03-14", "04:00")); err != nil || !res.Valid {
		t.Errorf("res = %+v, err = %v", res, err)
	}
	if n := e.rows(t); n != 0 {
		t.Fatalf("검증 전용 뒤 일정 행 = %d, want 0", n)
	}

	// 셋째(02:30~03:15)는 등록도 거부되고 행이 없다. 첫째·둘째는 03:30 시작으로 저장된다.
	if _, err := e.svc.RegisterSchedule(ctx, e.owner, single("점검", "2027-03-14", "02:30", "2027-03-14", "03:15")); err == nil {
		t.Fatal("정한 시작이 종료보다 늦으면 거부되어야 한다")
	}
	if n := e.rows(t); n != 0 {
		t.Fatalf("거부 뒤 일정 행 = %d, want 0", n)
	}
	for end, wantEnd := range map[string]time.Time{"04:00": utc(2027, 3, 14, 8, 0), "03:30": utc(2027, 3, 14, 7, 30)} {
		v, err := e.svc.RegisterSchedule(ctx, e.owner, single("점검", "2027-03-14", "02:30", "2027-03-14", end))
		if err != nil {
			t.Fatalf("종료 %s: %v", end, err)
		}
		r := e.row(t, v.ID)
		if r.startAt == nil || !r.startAt.Equal(utc(2027, 3, 14, 7, 30)) || r.endAt == nil || !r.endAt.Equal(wantEnd) {
			t.Errorf("종료 %s: 저장 UTC = %v ~ %v, want 07:30Z ~ %v", end, r.startAt, r.endAt, wantEnd)
		}
	}
}

func TestRegisterIntegration_AC88_BR27_Q225_RecurringStoredOnceWithInputBase(t *testing.T) {
	ctx := context.Background()
	e := newRegItEnv(t, zoneNY)
	in := recurring(single("매일 점검", "2027-03-14", "02:30", "2027-03-14", "03:15"), "DAILY", nil, "2027-03-20")
	v, err := e.svc.RegisterSchedule(ctx, e.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	if n := e.rows(t); n != 1 {
		t.Fatalf("일정 행 = %d, want 1 (회차는 저장하지 않는다, BR-27)", n)
	}
	r := e.row(t, v.ID)
	if !r.isRecurring || r.freq == nil || *r.freq != "DAILY" {
		t.Errorf("반복 규칙 = %+v", r)
	}
	if r.inputStart == nil || *r.inputStart != "2027-03-14T02:30" || r.inputEnd == nil || *r.inputEnd != "2027-03-14T03:15" ||
		r.inputTZ == nil || *r.inputTZ != zoneNY || r.baseTZ == nil || *r.baseTZ != zoneNY {
		t.Errorf("입력 기준 일시 = %v ~ %v (%v), 계산 시간대 %v", sv(r.inputStart), sv(r.inputEnd), sv(r.inputTZ), sv(r.baseTZ))
	}
	if r.startAt == nil || !r.startAt.Equal(utc(2027, 3, 14, 7, 30)) || r.endAt == nil || !r.endAt.Equal(utc(2027, 3, 14, 8, 15)) {
		t.Errorf("첫 회차 UTC = %v ~ %v, want 07:30Z ~ 08:15Z (03:30~04:15 EDT)", r.startAt, r.endAt)
	}
	if r.occurrenceCount == nil || *r.occurrenceCount != 7 || r.matchedCnt == nil || *r.matchedCnt != 0 {
		t.Errorf("파생 값: 회차 수 %v, 일치 완료 %v", r.occurrenceCount, r.matchedCnt)
	}
	if sv(v.Period.Start) != "2027-03-14T03:30:00-04:00" || sv(v.Period.End) != "2027-03-14T04:15:00-04:00" || v.Occurrence == nil ||
		sv(v.Occurrence.Period.Start) != "2027-03-14T03:30:00-04:00" || sv(v.Occurrence.Period.End) != "2027-03-14T04:15:00-04:00" {
		t.Errorf("응답 = %+v / %+v", v.Period, v.Occurrence)
	}
}

// fkBypassCats는 카테고리 소유 확인을 건너뛰어 경쟁(확인 뒤 삭제·교체)을 흉내 낸다. 남의 카테고리 ID를 내 것처럼 돌려준다.
type fkBypassCats struct {
	app.Categories
	foreign domain.Category
}

func (c fkBypassCats) LockShared(context.Context, uuid.UUID, []uuid.UUID) ([]domain.Category, error) {
	return []domain.Category{c.foreign}, nil
}

func TestRegisterIntegration_BR12_Q94_ForeignCategoryIsUnknownCategoryAndNoRow(t *testing.T) {
	ctx := context.Background()
	e := newRegItEnv(t, zoneSeoul)
	_, otherDef := e.member(t, "lee01")
	in := single("회의", "2027-03-02", "10:00", "2027-03-02", "11:00")

	t.Run("남의 카테고리와 없는 카테고리는 같은 필드 오류이고 행이 없다", func(t *testing.T) {
		for _, id := range []uuid.UUID{otherDef, uuid.NewV7()} {
			in.CategoryID = &id
			_, err := e.svc.RegisterSchedule(ctx, e.owner, in)
			_ = requireFieldErr(t, err, "categoryId", "UNKNOWN_CATEGORY")
		}
		if n := e.rows(t); n != 0 {
			t.Errorf("일정 행 = %d, want 0", n)
		}
	})
	t.Run("소유 확인을 지나쳐도 FK 제약이 UNKNOWN_CATEGORY로 막는다", func(t *testing.T) {
		name, _ := domain.NewCategoryName("기본")
		svc := app.NewSchedules(app.SchedulesDeps{
			Tx: e.tx, Schedules: schedulepg.NewScheduleRepository(e.tx),
			Categories: fkBypassCats{Categories: e.cats, foreign: domain.Category{ID: otherDef, Name: name}},
			Owners:     regOwners{loc: mustLoc(t, zoneSeoul)}, Clock: fixedClock{e.clock},
		})
		id := otherDef
		in.CategoryID = &id
		_, err := svc.RegisterSchedule(ctx, e.owner, in)
		_ = requireFieldErr(t, err, "categoryId", "UNKNOWN_CATEGORY")
		if n := e.rows(t); n != 0 {
			t.Errorf("일정 행 = %d, want 0", n)
		}
	})
}

func mustLoc(t *testing.T, zone string) *time.Location {
	t.Helper()
	loc, err := localtime.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}
