// 일정 상세·수정·수정 검증 전용·삭제(BE-27) 단위 시험. 가짜 포트로 도메인 규칙과 호출 순서를 확인한다.
// 기대 동작은 UC-09, FR-21~FR-24, BR-20, BR-27, BR-28, BR-60, Q-113, Q-139, Q-141, Q-189, Q-214, Q-217, Q-221, Q-206,
// API 설계 EP-43~EP-46, PRD AC-24~AC-27, AC-86, AC-89에서 옮겼다. 시간대는 time.Local이 아니라 이름으로 읽는다.
package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// updSchedules는 일정 저장소의 메모리 가짜다. 소유자가 다르면 ErrNotFound다.
type updSchedules struct {
	app.Schedules
	rows                           map[uuid.UUID]domain.Schedule
	byIDE, lockE, updateE, deleteE error
	updateNotFound                 bool
	locks, updates, deletes        int
	order                          *[]string
}

func (s *updSchedules) note(what string) {
	if s.order != nil {
		*s.order = append(*s.order, what)
	}
}

func (s *updSchedules) Create(_ context.Context, sc domain.Schedule) (domain.Schedule, error) {
	s.rows[sc.ID] = sc
	return sc, nil
}

func (s *updSchedules) get(owner, id uuid.UUID) (domain.Schedule, error) {
	r, ok := s.rows[id]
	if !ok || r.OwnerID != owner {
		return domain.Schedule{}, app.ErrNotFound
	}
	return r, nil
}

func (s *updSchedules) ByID(_ context.Context, owner, id uuid.UUID) (domain.Schedule, error) {
	if s.byIDE != nil {
		return domain.Schedule{}, s.byIDE
	}
	return s.get(owner, id)
}

func (s *updSchedules) LockForUpdate(_ context.Context, owner, id uuid.UUID) (domain.Schedule, error) {
	s.locks++
	s.note("lock schedule")
	if s.lockE != nil {
		return domain.Schedule{}, s.lockE
	}
	return s.get(owner, id)
}

func (s *updSchedules) Update(_ context.Context, sc domain.Schedule) (domain.Schedule, error) {
	s.note("update schedule")
	if s.updateE != nil {
		return domain.Schedule{}, s.updateE
	}
	if s.updateNotFound {
		return domain.Schedule{}, app.ErrNotFound
	}
	s.updates++
	s.rows[sc.ID] = sc
	return sc, nil
}

func (s *updSchedules) Delete(_ context.Context, owner, id uuid.UUID) error {
	if s.deleteE != nil {
		return s.deleteE
	}
	if _, err := s.get(owner, id); err != nil {
		return err
	}
	s.deletes++
	delete(s.rows, id)
	return nil
}

// updCompletions는 완료 기록 저장소의 메모리 가짜다.
type updCompletions struct {
	app.Completions
	rows               map[uuid.UUID][]localtime.Date
	listE, deleteE     error
	deleteShort        bool
	listCalls, deletes int
	order              *[]string
}

func (c *updCompletions) add(id uuid.UUID, dates ...localtime.Date) {
	c.rows[id] = append(c.rows[id], dates...)
}

func (c *updCompletions) ListBySchedule(_ context.Context, _, id uuid.UUID) ([]app.Completion, error) {
	c.listCalls++
	if c.listE != nil {
		return nil, c.listE
	}
	var out []app.Completion
	for _, d := range c.rows[id] {
		out = append(out, app.Completion{ScheduleID: id, OccurrenceDate: d})
	}
	return out, nil
}

func (c *updCompletions) DeleteDates(_ context.Context, _, id uuid.UUID, dates []localtime.Date) (int64, error) {
	if c.order != nil {
		*c.order = append(*c.order, "delete completions")
	}
	if c.deleteE != nil {
		return 0, c.deleteE
	}
	c.deletes++
	var n int64
	c.rows[id] = slices.DeleteFunc(c.rows[id], func(d localtime.Date) bool {
		if slices.Contains(dates, d) {
			n++
			return true
		}
		return false
	})
	if c.deleteShort {
		return n - 1, nil
	}
	return n, nil
}

type updEnv struct {
	svc    *app.ScheduleService
	tx     *regTx
	owners *regOwners
	cats   *regCats
	sch    *updSchedules
	comps  *updCompletions
	order  []string
	owner  uuid.UUID
	def    domain.Category
	work   domain.Category
	theirs domain.Category
}

func newUpdEnv(t *testing.T, zone string, now time.Time) *updEnv {
	t.Helper()
	loc, err := localtime.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	e := &updEnv{owner: uuid.NewV7(), tx: &regTx{}, owners: &regOwners{loc: loc}}
	e.sch = &updSchedules{rows: map[uuid.UUID]domain.Schedule{}, order: &e.order}
	e.comps = &updCompletions{rows: map[uuid.UUID][]localtime.Date{}, order: &e.order}
	other := uuid.NewV7()
	e.def = regCat(t, e.owner, "기본", true)
	e.work = regCat(t, e.owner, "Work", false)
	e.theirs = regCat(t, other, "Theirs", false)
	e.cats = &regCats{rows: []domain.Category{e.def, e.work, e.theirs, regCat(t, other, "기본", true)}}
	e.svc = app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: e.sch, Completions: e.comps, Categories: e.cats, Owners: e.owners, Clock: fixedClock{now},
	})
	return e
}

func day(m time.Month, d int) localtime.Date { return localtime.Date{Year: 2027, Month: m, Day: d} }

func intp(n int) *int { return &n }

// weeklyWed는 AC-25·AC-86·AC-89의 일정이다. 서울 2027-03-03(수) 시작 매주 수요일 10:00 ~ 11:00 무기한이다.
func weeklyWed() app.ScheduleInput {
	in := single("주간 회의", "2027-03-03", "10:00", "2027-03-03", "11:00")
	return recurring(in, "WEEKLY", []string{"WED"}, "")
}

func (e *updEnv) register(t *testing.T, in app.ScheduleInput) uuid.UUID {
	t.Helper()
	v, err := e.svc.RegisterSchedule(context.Background(), e.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	e.order = nil
	e.tx.n = 0
	return v.ID
}

func (e *updEnv) stored(id uuid.UUID) domain.Schedule { return e.sch.rows[id] }

// requireConfirmation은 err가 현재 수 n의 확인 필요 오류인지 확인한다.
func requireConfirmation(t *testing.T, err error, n int) {
	t.Helper()
	var ce domain.CompletionDeletionConfirmationRequiredError
	if !errors.Is(err, domain.ErrCompletionDeletionConfirmationRequired) || !errors.As(err, &ce) || ce.ClearedCompletionCount() != n {
		t.Fatalf("err = %v, want 확인 필요(%d)", err, n)
	}
	var ext interface{ ProblemExtensions() map[string]any }
	if !errors.As(err, &ext) || ext.ProblemExtensions()["clearedCompletionCount"] != n {
		t.Fatalf("확장 필드 = %v, want clearedCompletionCount %d", err, n)
	}
	var coded interface {
		Code() string
		Kind() string
	}
	if !errors.As(err, &coded) || coded.Code() != "COMPLETION_DELETION_CONFIRMATION_REQUIRED" || coded.Kind() != domain.KindConflict {
		t.Fatalf("코드·종류 = %v", err)
	}
}

func TestUpdateSchedule_AC25_AC86_TimeOnlyChangeKeepsCompletionsWithoutConfirmation(t *testing.T) {
	ctx := context.Background()
	e := newUpdEnv(t, zoneSeoul, regNow)
	id := e.register(t, weeklyWed())
	e.comps.add(id, day(3, 3), day(3, 10))

	in := recurring(single("주간 회의", "2027-03-03", "14:00", "2027-03-03", "15:00"), "WEEKLY", []string{"WED"}, "")
	v, err := e.svc.UpdateSchedule(ctx, e.owner, id, in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if e.comps.deletes != 0 || len(e.comps.rows[id]) != 2 {
		t.Errorf("시각만 바꾸면 기록이 그대로여야 한다: 삭제 호출 %d, 남은 %v", e.comps.deletes, e.comps.rows[id])
	}
	got := e.stored(id)
	if got.Derived.MatchedCompletionCount != 2 {
		t.Errorf("일치 완료 수 = %d, want 2", got.Derived.MatchedCompletionCount)
	}
	if sv(v.Period.Start) != "2027-03-03T14:00:00+09:00" || sv(v.Period.End) != "2027-03-03T15:00:00+09:00" {
		t.Errorf("period = %s ~ %s", sv(v.Period.Start), sv(v.Period.End))
	}
	if v.Occurrence == nil || v.Occurrence.OccurrenceStartDate != "2027-03-03" || !v.Completed {
		t.Errorf("3/3 회차는 완료로 유지된다: %+v completed=%v", v.Occurrence, v.Completed)
	}
	if e.tx.n != 1 {
		t.Errorf("InTx = %d, want 1", e.tx.n)
	}
}

func TestUpdateSchedule_BR60_Q113_Q139_AC89_ConfirmationAndRecount(t *testing.T) {
	ctx := context.Background()
	e := newUpdEnv(t, zoneSeoul, regNow)
	id := e.register(t, weeklyWed())
	e.comps.add(id, day(3, 3), day(3, 10))
	thursday := recurring(single("주간 리뷰", "2027-03-04", "10:00", "2027-03-04", "11:00"), "WEEKLY", []string{"THU"}, "")
	frozen := func(t *testing.T) {
		t.Helper()
		if e.sch.updates != 0 || e.comps.deletes != 0 || len(e.comps.rows[id]) < 2 {
			t.Fatalf("거부된 수정은 아무것도 지우거나 저장하지 않는다: 저장 %d, 삭제 호출 %d, 기록 %v", e.sch.updates, e.comps.deletes, e.comps.rows[id])
		}
		if e.stored(id).Title.String() != "주간 회의" {
			t.Fatalf("일정이 바뀌었다: %q", e.stored(id).Title.String())
		}
	}

	// 확인 값이 없으면 현재 수 2와 함께 거부한다.
	_, err := e.svc.UpdateSchedule(ctx, e.owner, id, thursday, nil)
	requireConfirmation(t, err, 2)
	frozen(t)

	// 확인 화면을 띄운 뒤 다른 기기에서 3/17을 완료 표시하면 확인한 수 2가 틀려 새 수 3으로 다시 확인받는다(AC-89).
	e.comps.add(id, day(3, 17))
	_, err = e.svc.UpdateSchedule(ctx, e.owner, id, thursday, intp(2))
	requireConfirmation(t, err, 3)
	frozen(t)

	// 0이나 다른 수도 마찬가지다.
	for _, wrong := range []int{0, 99, -1} {
		_, err = e.svc.UpdateSchedule(ctx, e.owner, id, thursday, intp(wrong))
		requireConfirmation(t, err, 3)
	}
	frozen(t)

	// 다시 확인하면 저장되고 3건이 지워진다.
	e.order = nil
	v, err := e.svc.UpdateSchedule(ctx, e.owner, id, thursday, intp(3))
	if err != nil {
		t.Fatal(err)
	}
	if len(e.comps.rows[id]) != 0 {
		t.Errorf("남은 기록 = %v", e.comps.rows[id])
	}
	got := e.stored(id)
	if got.Title.String() != "주간 리뷰" || got.Recurrence == nil || !got.Recurrence.Weekdays.HasTime(time.Thursday) || got.Recurrence.Weekdays.HasTime(time.Wednesday) {
		t.Errorf("저장된 값 = %+v", got)
	}
	if got.Derived.MatchedCompletionCount != 0 || got.Period.InputTimeZone != zoneSeoul || got.Period.InputStart.Date != (localtime.Date{Year: 2027, Month: 3, Day: 4}) {
		t.Errorf("파생·입력 기준 = %+v", got)
	}
	if v.Completed {
		t.Error("지워진 기록의 회차는 미완료다")
	}
	want := []string{"lock schedule", "delete completions", "update schedule"}
	if !slices.Equal(e.order, want) {
		t.Errorf("순서 = %v, want %v (일정 FOR UPDATE -> 기록 삭제 -> 갱신)", e.order, want)
	}
}

func TestUpdateSchedule_AC25_BR60_RemovingRecurrenceClearsAllCompletions(t *testing.T) {
	ctx := context.Background()
	e := newUpdEnv(t, zoneSeoul, regNow)
	id := e.register(t, weeklyWed())
	e.comps.add(id, day(3, 3))
	in := single("주간 회의", "2027-03-03", "10:00", "2027-03-03", "11:00")

	_, err := e.svc.UpdateSchedule(ctx, e.owner, id, in, nil)
	requireConfirmation(t, err, 1)
	v, err := e.svc.UpdateSchedule(ctx, e.owner, id, in, intp(1))
	if err != nil {
		t.Fatal(err)
	}
	got := e.stored(id)
	if got.Recurrence != nil || got.CompletedAt != nil || got.Derived != (domain.SeriesDerived{}) || len(e.comps.rows[id]) != 0 {
		t.Errorf("단일 일정이 되어 미완료여야 한다: %+v, 기록 %v", got, e.comps.rows[id])
	}
	if v.Recurrence != nil || v.Occurrence != nil || v.Completed {
		t.Errorf("view = %+v", v)
	}
}

func TestUpdateSchedule_AC86_BR60_SingleCompletedBecomingRecurringClearsMark(t *testing.T) {
	ctx := context.Background()
	e := newUpdEnv(t, zoneSeoul, regNow)
	id := e.register(t, single("검진", "2027-03-05", "10:00", "2027-03-05", "11:00"))
	done := regNow
	row := e.stored(id)
	row.CompletedAt = &done
	e.sch.rows[id] = row

	// 기간만 바꾸는 단일 수정은 완료 표시를 지우지 않으므로 확인이 필요 없다.
	moved := single("검진", "2027-03-06", "10:00", "2027-03-06", "11:00")
	if _, err := e.svc.UpdateSchedule(ctx, e.owner, id, moved, nil); err != nil || e.stored(id).CompletedAt == nil {
		t.Fatalf("err = %v, completedAt = %v", err, e.stored(id).CompletedAt)
	}

	daily := recurring(moved, "DAILY", nil, "")
	_, err := e.svc.UpdateSchedule(ctx, e.owner, id, daily, nil)
	requireConfirmation(t, err, 1)
	if e.stored(id).CompletedAt == nil || e.stored(id).Recurrence != nil {
		t.Fatal("거부된 수정은 저장되지 않는다")
	}
	v, err := e.svc.UpdateSchedule(ctx, e.owner, id, daily, intp(1))
	if err != nil {
		t.Fatal(err)
	}
	got := e.stored(id)
	if got.CompletedAt != nil || got.Recurrence == nil || got.Derived.BaseTimeZone != zoneSeoul {
		t.Errorf("저장된 값 = %+v", got)
	}
	if v.Recurrence == nil || v.Occurrence == nil || v.Completed {
		t.Errorf("view = %+v", v)
	}

	// 완료 표시가 없는 단일 일정을 반복으로 바꾸면 지울 것이 없어 확인 값과 관계없이 저장된다.
	id2 := e.register(t, single("산책", "2027-03-05", "10:00", "2027-03-05", "11:00"))
	if _, err := e.svc.UpdateSchedule(ctx, e.owner, id2, recurring(moved, "DAILY", nil, ""), nil); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateSchedule_Q139_ZeroToClearSavesRegardlessOfConfirmedValue(t *testing.T) {
	ctx := context.Background()
	e := newUpdEnv(t, zoneSeoul, regNow)
	id := e.register(t, weeklyWed())
	e.comps.add(id, day(3, 3))
	in := recurring(single("주간 회의", "2027-03-03", "09:00", "2027-03-03", "10:00"), "WEEKLY", []string{"WED"}, "")
	for _, c := range []*int{nil, intp(0), intp(7)} {
		if _, err := e.svc.UpdateSchedule(ctx, e.owner, id, in, c); err != nil {
			t.Fatalf("confirmed %v: %v", c, err)
		}
	}
	if len(e.comps.rows[id]) != 1 {
		t.Errorf("기록 = %v", e.comps.rows[id])
	}
}

func TestUpdateSchedule_Q141_Q221_UnchangedPeriodSkipsWeekdayCheckAndKeepsInputBase(t *testing.T) {
	ctx := context.Background()
	e := newUpdEnv(t, zoneSeoul, regNow)
	// 서울 2027-01-04(월) 08:00 ~ 09:00 시작 매주 월요일. 회원이 시간대를 뉴욕으로 바꾸면(BR-06, Q-138)
	// 첫 회차는 뉴욕 2027-01-03(일) 18:00이 되고 요일 집합은 월요일 그대로다.
	id := e.register(t, recurring(single("영업 회의", "2027-01-04", "08:00", "2027-01-04", "09:00"), "WEEKLY", []string{"MON"}, ""))
	e.comps.add(id, day(1, 4))
	ny, err := localtime.LoadLocation(zoneNY)
	if err != nil {
		t.Fatal(err)
	}
	e.owners.loc = ny
	row := e.stored(id)
	row.Derived = domain.ComputeDerived(row.Period, row.Recurrence, ny, e.comps.rows[id])
	e.sch.rows[id] = row
	before := row.Period

	// 제목만 고쳐 같은 기간으로 저장하면 시작일 요일 검사도 BR-60 정리도 하지 않고 입력 기준이 그대로다(Q-141, Q-189).
	same := recurring(single("영업 주간 회의", "2027-01-03", "18:00", "2027-01-03", "19:00"), "WEEKLY", []string{"MON"}, "")
	v, err := e.svc.UpdateSchedule(ctx, e.owner, id, same, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := e.stored(id)
	if got.Title.String() != "영업 주간 회의" || got.Period != before || got.Derived.BaseTimeZone != zoneNY || got.Derived.MatchedCompletionCount != 1 {
		t.Errorf("저장된 값 = %+v (입력 기준 %+v가 그대로여야 한다)", got, before)
	}
	if e.comps.deletes != 0 || len(e.comps.rows[id]) != 1 || sv(v.Period.Start) != "2027-01-03T18:00:00-05:00" {
		t.Errorf("기록·기간: 삭제 호출 %d, 기록 %v, start %s", e.comps.deletes, e.comps.rows[id], sv(v.Period.Start))
	}

	// 기간을 바꾸면 BR-28이 적용되어 일요일 시작이 요일 집합에 없으면 거부한다.
	moved := recurring(single("영업 주간 회의", "2027-01-03", "17:00", "2027-01-03", "18:00"), "WEEKLY", []string{"MON"}, "")
	_, err = e.svc.UpdateSchedule(ctx, e.owner, id, moved, intp(0))
	requireOnlyField(t, err, "recurrence.weekdays", "RECURRENCE_WEEKDAYS_INVALID")

	// 요일을 고쳐 저장하면 입력 기준이 지금 입력과 뉴욕으로 다시 정해진다(Q-189). 일요일 기록은 없어 지워지는 것은 월요일 1/4 하나다.
	fixed := recurring(single("영업 주간 회의", "2027-01-03", "17:00", "2027-01-03", "18:00"), "WEEKLY", []string{"SUN", "MON"}, "")
	_, err = e.svc.UpdateSchedule(ctx, e.owner, id, fixed, nil)
	if err != nil {
		t.Fatalf("1/4(월)은 새 회차라 지워질 기록이 없다: %v", err)
	}
	got = e.stored(id)
	if got.Period.InputTimeZone != zoneNY || got.Period.InputStart.String() != "2027-01-03T17:00" {
		t.Errorf("입력 기준 = %s %s", got.Period.InputTimeZone, got.Period.InputStart)
	}
}

func TestUpdateSchedule_BR12_Q94_CategoryChangeAndUnknownCategory(t *testing.T) {
	ctx := context.Background()
	e := newUpdEnv(t, zoneSeoul, regNow)
	id := e.register(t, weeklyWed())
	e.comps.add(id, day(3, 3))
	in := recurring(single("주간 회의", "2027-03-03", "10:00", "2027-03-03", "11:00"), "WEEKLY", []string{"WED"}, "")

	work := e.work.ID
	in.CategoryID = &work
	v, err := e.svc.UpdateSchedule(ctx, e.owner, id, in, nil)
	if err != nil || e.stored(id).CategoryID != work || v.Category.Name != "Work" || e.cats.lockCalls != 1 {
		t.Fatalf("err = %v, category = %v, view = %+v, lock = %d", err, e.stored(id).CategoryID, v.Category, e.cats.lockCalls)
	}
	if len(e.comps.rows[id]) != 1 || e.comps.deletes != 0 {
		t.Error("카테고리만 바꾸면 완료 기록은 그대로다(BR-60)")
	}

	// 카테고리를 뺀 입력은 '기본'이고, 남의 카테고리·없는 카테고리는 구분 없이 UNKNOWN_CATEGORY다.
	in.CategoryID = nil
	if _, err := e.svc.UpdateSchedule(ctx, e.owner, id, in, nil); err != nil || e.stored(id).CategoryID != e.def.ID {
		t.Fatalf("err = %v, category = %v", err, e.stored(id).CategoryID)
	}
	updates := e.sch.updates
	for name, c := range map[string]uuid.UUID{"남의 카테고리": e.theirs.ID, "없는 카테고리": uuid.NewV7()} {
		c := c
		in.CategoryID = &c
		_, err := e.svc.UpdateSchedule(ctx, e.owner, id, in, nil)
		if codes := regFieldCodes(t, err); len(codes["categoryId"]) != 1 || codes["categoryId"][0] != "UNKNOWN_CATEGORY" {
			t.Errorf("%s: %v", name, codes)
		}
	}
	if e.sch.updates != updates {
		t.Error("거부된 수정은 저장되지 않는다")
	}
}

func TestUpdateSchedule_BR21_BR22_FieldErrorsAreAllReportedAndNothingSaved(t *testing.T) {
	ctx := context.Background()
	e := newUpdEnv(t, zoneSeoul, regNow)
	id := e.register(t, weeklyWed())
	e.comps.add(id, day(3, 3))
	bad := recurring(single(" ", "2027-03-04", "11:00", "2027-03-04", "10:00"), "WEEKLY", []string{"THU"}, "")
	_, err := e.svc.UpdateSchedule(ctx, e.owner, id, bad, nil)
	codes := regFieldCodes(t, err)
	if len(codes["title"]) != 1 || len(codes["period"]) != 1 || codes["title"][0] != "REQUIRED" || codes["period"][0] != "START_AFTER_END" {
		t.Errorf("codes = %v", codes)
	}
	if e.sch.updates != 0 || e.comps.deletes != 0 || len(e.comps.rows[id]) != 1 {
		t.Error("검증 실패는 아무것도 바꾸지 않는다")
	}
}

func TestUpdateSchedule_AC87_AllDayAndDSTPeriodChange(t *testing.T) {
	ctx := context.Background()
	e := newUpdEnv(t, zoneNY, regNow)
	id := e.register(t, single("점검", "2027-03-13", "02:30", "2027-03-13", "03:15"))
	// 종일로 바꾸면 기간이 바뀌어 저장된다(단일 일정, 지울 기록 없음).
	v, err := e.svc.UpdateSchedule(ctx, e.owner, id, single("점검", "2027-03-14", "", "2027-03-15", ""), nil)
	if err != nil || !v.Period.AllDay || sv(v.Period.StartDate) != "2027-03-14" || sv(v.Period.EndDate) != "2027-03-15" {
		t.Fatalf("err = %v, period = %+v", err, v.Period)
	}
	// 없는 현지 시각 시작(2027-03-14 02:30)은 03:30으로 정해져 시작 > 종료이면 거부한다(BR-61).
	_, err = e.svc.UpdateSchedule(ctx, e.owner, id, single("점검", "2027-03-14", "02:30", "2027-03-14", "03:15"), nil)
	requireOnlyField(t, err, "period", "START_AFTER_END")
	// 종일 반복의 같은 기간 재저장은 기간·반복이 그대로라 변경으로 보지 않는다.
	rid := e.register(t, recurring(single("휴가", "2027-03-14", "", "2027-03-14", ""), "DAILY", nil, "2027-03-20"))
	e.comps.add(rid, day(3, 14), day(3, 19))
	same := recurring(single("휴가 2", "2027-03-14", "", "2027-03-14", ""), "DAILY", nil, "2027-03-20")
	if _, err := e.svc.UpdateSchedule(ctx, e.owner, rid, same, nil); err != nil || len(e.comps.rows[rid]) != 2 {
		t.Fatalf("err = %v, 기록 %v", err, e.comps.rows[rid])
	}
	// 종료일을 앞당기면 3/19 기록이 지워진다.
	shorter := recurring(single("휴가 2", "2027-03-14", "", "2027-03-14", ""), "DAILY", nil, "2027-03-16")
	_, err = e.svc.UpdateSchedule(ctx, e.owner, rid, shorter, nil)
	requireConfirmation(t, err, 1)
	if _, err := e.svc.UpdateSchedule(ctx, e.owner, rid, shorter, intp(1)); err != nil {
		t.Fatal(err)
	}
	if got := e.stored(rid); got.Derived.OccurrenceCount != 3 || got.Derived.MatchedCompletionCount != 1 || got.Derived.BaseTimeZone != "" {
		t.Errorf("derived = %+v", got.Derived)
	}
}

func TestValidateUpdate_AC86_AC89_Q206_CountsWithoutSaving(t *testing.T) {
	ctx := context.Background()
	e := newUpdEnv(t, zoneSeoul, regNow)
	id := e.register(t, weeklyWed())
	e.comps.add(id, day(3, 3), day(3, 10))
	thursday := recurring(single("주간 리뷰", "2027-03-04", "10:00", "2027-03-04", "11:00"), "WEEKLY", []string{"THU"}, "")

	res, err := e.svc.ValidateUpdate(ctx, e.owner, id, thursday)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Valid || res.ClearedCompletionCount != 2 || len(res.Errors) != 0 || len(res.DstAdjustments) != 0 ||
		res.ResolvedPeriod == nil || sv(res.ResolvedPeriod.Start) != "2027-03-04T10:00:00+09:00" {
		t.Errorf("res = %+v", res)
	}
	if e.sch.updates != 0 || e.comps.deletes != 0 || e.sch.locks != 0 || len(e.comps.rows[id]) != 2 || e.stored(id).Title.String() != "주간 회의" {
		t.Error("검증 전용은 저장하지도 잠그지도 않는다")
	}

	timeOnly := recurring(single("주간 회의", "2027-03-03", "14:00", "2027-03-03", "15:00"), "WEEKLY", []string{"WED"}, "")
	if res, err := e.svc.ValidateUpdate(ctx, e.owner, id, timeOnly); err != nil || !res.Valid || res.ClearedCompletionCount != 0 {
		t.Errorf("시각만 바꾼 수정: %+v, %v", res, err)
	}
	removed := single("주간 회의", "2027-03-03", "10:00", "2027-03-03", "11:00")
	if res, err := e.svc.ValidateUpdate(ctx, e.owner, id, removed); err != nil || res.ClearedCompletionCount != 2 {
		t.Errorf("반복 제거: %+v, %v", res, err)
	}

	// 다른 필드가 틀려도 기간·반복을 해석할 수 있으면 지워질 수를 준다. 위반은 오류가 아니라 결과의 Errors다.
	bad := thursday
	bad.Title = " "
	res, err = e.svc.ValidateUpdate(ctx, e.owner, id, bad)
	if err != nil || res.Valid || res.ClearedCompletionCount != 2 || len(res.Errors) != 1 || res.Errors[0].Field != "title" {
		t.Errorf("res = %+v, err = %v", res, err)
	}
	// 해석할 수 없는 기간이면 0이다.
	broken := thursday
	broken.Period.StartDate = "2027-3-4"
	if res, err := e.svc.ValidateUpdate(ctx, e.owner, id, broken); err != nil || res.Valid || res.ClearedCompletionCount != 0 || res.ResolvedPeriod != nil {
		t.Errorf("res = %+v, err = %v", res, err)
	}
	unknown := thursday
	other := e.theirs.ID
	unknown.CategoryID = &other
	if res, err := e.svc.ValidateUpdate(ctx, e.owner, id, unknown); err != nil || res.Valid || res.Errors[0].Code != "UNKNOWN_CATEGORY" {
		t.Errorf("res = %+v, err = %v", res, err)
	}

	// 완료 표시된 단일 일정에 매일 반복을 지정하면 1건이다(AC-86 넷째).
	sid := e.register(t, single("Y", "2027-03-05", "10:00", "2027-03-05", "11:00"))
	done := regNow
	row := e.stored(sid)
	row.CompletedAt = &done
	e.sch.rows[sid] = row
	if res, err := e.svc.ValidateUpdate(ctx, e.owner, sid, recurring(single("Y", "2027-03-05", "10:00", "2027-03-05", "11:00"), "DAILY", nil, "")); err != nil || res.ClearedCompletionCount != 1 {
		t.Errorf("res = %+v, err = %v", res, err)
	}
}

func TestValidateUpdate_AC87_Q112_ReportsDSTAdjustment(t *testing.T) {
	e := newUpdEnv(t, zoneNY, regNow)
	id := e.register(t, single("점검", "2027-03-13", "02:30", "2027-03-13", "04:00"))
	res, err := e.svc.ValidateUpdate(context.Background(), e.owner, id, single("점검", "2027-03-14", "02:30", "2027-03-14", "04:00"))
	if err != nil || !res.Valid || sv(res.ResolvedPeriod.Start) != "2027-03-14T03:30:00-04:00" || len(res.DstAdjustments) != 1 {
		t.Errorf("res = %+v, err = %v", res, err)
	}
}

func TestSchedules_AC27_NFR26_Q94_OthersScheduleIsNotFound(t *testing.T) {
	ctx := context.Background()
	e := newUpdEnv(t, zoneSeoul, regNow)
	id := e.register(t, weeklyWed())
	e.comps.add(id, day(3, 3))
	intruder := e.theirs.OwnerID
	in := weeklyWed()
	check := func(name string, err error) {
		t.Helper()
		var coded interface {
			Code() string
			Kind() string
		}
		if !errors.Is(err, domain.ErrScheduleNotFound) || !errors.As(err, &coded) || coded.Code() != "SCHEDULE_NOT_FOUND" || coded.Kind() != domain.KindNotFound {
			t.Errorf("%s: err = %v, want SCHEDULE_NOT_FOUND", name, err)
		}
	}
	for who, caller := range map[string]uuid.UUID{"남의 회원": intruder} {
		_, err := e.svc.GetSchedule(ctx, caller, id, nil)
		check(who+" 조회", err)
		_, err = e.svc.UpdateSchedule(ctx, caller, id, in, intp(0))
		check(who+" 수정", err)
		_, err = e.svc.ValidateUpdate(ctx, caller, id, in)
		check(who+" 수정 검증", err)
		check(who+" 삭제", e.svc.DeleteSchedule(ctx, caller, id))
	}
	missing := uuid.NewV7()
	_, err := e.svc.GetSchedule(ctx, e.owner, missing, nil)
	check("없는 일정 조회", err)
	check("없는 일정 삭제", e.svc.DeleteSchedule(ctx, e.owner, missing))
	if _, ok := e.sch.rows[id]; !ok || len(e.comps.rows[id]) != 1 || e.sch.updates != 0 {
		t.Error("남의 요청은 일정과 기록을 바꾸지 않는다")
	}
	if e.comps.deletes != 0 {
		t.Error("남의 일정의 기록을 지우면 안 된다")
	}
}

func TestDeleteSchedule_BR27_FR24_DeletesAndSecondIsNotFound(t *testing.T) {
	ctx := context.Background()
	e := newUpdEnv(t, zoneSeoul, regNow)
	id := e.register(t, weeklyWed())
	if err := e.svc.DeleteSchedule(ctx, e.owner, id); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.sch.rows[id]; ok || e.sch.deletes != 1 {
		t.Error("일정이 지워져야 한다")
	}
	if err := e.svc.DeleteSchedule(ctx, e.owner, id); !errors.Is(err, domain.ErrScheduleNotFound) {
		t.Errorf("두 번째 삭제 err = %v, want SCHEDULE_NOT_FOUND", err)
	}
}

func TestGetSchedule_UC09_FR22_Q217_Q170_OccurrenceDetail(t *testing.T) {
	ctx := context.Background()
	// 2027-03-02 00:00 UTC = 서울 09:00. 오늘(3/2) 00:00 이후 시작하는 첫 회차는 3/3(수)이다.
	e := newUpdEnv(t, zoneSeoul, time.Date(2027, 3, 2, 0, 0, 0, 0, time.UTC))
	id := e.register(t, weeklyWed())
	e.comps.add(id, day(3, 10))

	v, err := e.svc.GetSchedule(ctx, e.owner, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	if v.Access != app.ScheduleAccessOwner || v.Owner != nil || v.Occurrence == nil || v.Occurrence.OccurrenceStartDate != "2027-03-03" ||
		v.Occurrence.PreviousOccurrenceStartDate != nil || sv(v.Occurrence.NextOccurrenceStartDate) != "2027-03-10" || v.Completed || v.ProgressStatus != "NOT_STARTED" {
		t.Errorf("기본 회차: %+v", v)
	}
	if v.Category.Name != "기본" || v.Recurrence == nil || v.Recurrence.Frequency != "WEEKLY" || v.Memo != nil {
		t.Errorf("view = %+v", v)
	}

	v, err = e.svc.GetSchedule(ctx, e.owner, id, datep(day(3, 10)))
	if err != nil {
		t.Fatal(err)
	}
	if v.Occurrence.OccurrenceStartDate != "2027-03-10" || !v.Completed || v.ProgressStatus != "COMPLETED" ||
		sv(v.Occurrence.PreviousOccurrenceStartDate) != "2027-03-03" || sv(v.Occurrence.NextOccurrenceStartDate) != "2027-03-17" {
		t.Errorf("3/10 회차: %+v", v.Occurrence)
	}
	if sv(v.Period.Start) != "2027-03-03T10:00:00+09:00" || sv(v.Occurrence.Period.Start) != "2027-03-10T10:00:00+09:00" {
		t.Errorf("일정 기간은 첫 회차, 회차 기간은 3/10: %s, %s", sv(v.Period.Start), sv(v.Occurrence.Period.Start))
	}

	// 수요일이 아닌 날짜와 첫 회차 이전 날짜는 회차가 아니다(422 필드 오류).
	for _, d := range []localtime.Date{day(3, 4), day(3, 2)} {
		_, err = e.svc.GetSchedule(ctx, e.owner, id, datep(d))
		requireOnlyField(t, err, "occurrenceStartDate", "NOT_AN_OCCURRENCE")
	}

	// 단일 일정은 occurrenceStartDate를 쓰지 않는다.
	sid := e.register(t, single("검진", "2027-03-05", "10:00", "2027-03-05", "11:00"))
	v, err = e.svc.GetSchedule(ctx, e.owner, sid, datep(day(1, 1)))
	if err != nil || v.Occurrence != nil || v.Recurrence != nil || v.ProgressStatus != "NOT_STARTED" {
		t.Errorf("단일: %+v, %v", v, err)
	}
	if e.comps.listCalls != 4 {
		t.Errorf("완료 기록 조회 = %d, 반복 일정만 읽는다(4회)", e.comps.listCalls)
	}
}

func datep(d localtime.Date) *localtime.Date { return &d }

func TestUpdateAndGet_DEP05_Failures(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")
	thursday := recurring(single("주간 리뷰", "2027-03-04", "10:00", "2027-03-04", "11:00"), "WEEKLY", []string{"THU"}, "")
	seed := func(t *testing.T) (*updEnv, uuid.UUID) {
		e := newUpdEnv(t, zoneSeoul, regNow)
		id := e.register(t, weeklyWed())
		e.comps.add(id, day(3, 3), day(3, 10))
		return e, id
	}
	type call func(e *updEnv, id uuid.UUID) error
	calls := map[string]call{
		"수정": func(e *updEnv, id uuid.UUID) error {
			_, err := e.svc.UpdateSchedule(ctx, e.owner, id, thursday, intp(2))
			return err
		},
		"검증": func(e *updEnv, id uuid.UUID) error {
			_, err := e.svc.ValidateUpdate(ctx, e.owner, id, thursday)
			return err
		},
		"상세": func(e *updEnv, id uuid.UUID) error {
			_, err := e.svc.GetSchedule(ctx, e.owner, id, nil)
			return err
		},
		"삭제": func(e *updEnv, id uuid.UUID) error { return e.svc.DeleteSchedule(ctx, e.owner, id) },
	}
	faults := map[string]struct {
		set   func(e *updEnv)
		calls []string
	}{
		"트랜잭션 오류":     {func(e *updEnv) { e.tx.err = boom }, []string{"수정", "검증", "상세", "삭제"}},
		"소유자 시간대 오류":  {func(e *updEnv) { e.owners.err = boom }, []string{"수정", "검증", "상세"}},
		"일정 조회 오류":    {func(e *updEnv) { e.sch.byIDE = boom }, []string{"검증", "상세"}},
		"일정 잠금 오류":    {func(e *updEnv) { e.sch.lockE = boom }, []string{"수정"}},
		"완료 기록 조회 오류": {func(e *updEnv) { e.comps.listE = boom }, []string{"수정", "검증", "상세"}},
		"완료 기록 삭제 오류": {func(e *updEnv) { e.comps.deleteE = boom }, []string{"수정"}},
		"일정 저장 오류":    {func(e *updEnv) { e.sch.updateE = boom }, []string{"수정"}},
		"일정 삭제 오류":    {func(e *updEnv) { e.sch.deleteE = boom }, []string{"삭제"}},
		"기본 카테고리 오류":  {func(e *updEnv) { e.cats.defaultE = boom }, []string{"수정", "검증"}},
		"카테고리 조회 오류":  {func(e *updEnv) { e.cats.byIDE = boom }, []string{"상세"}},
	}
	for name, f := range faults {
		for _, c := range f.calls {
			t.Run(name+"/"+c, func(t *testing.T) {
				e, id := seed(t)
				f.set(e)
				err := calls[c](e, id)
				if !errors.Is(err, boom) {
					t.Fatalf("err = %v, want boom", err)
				}
				if errors.Is(err, domain.ErrScheduleNotFound) {
					t.Error("저장소 오류를 SCHEDULE_NOT_FOUND로 바꾸면 안 된다")
				}
				if c == "수정" && len(e.comps.rows[id]) != 2 && name != "일정 저장 오류" {
					t.Errorf("실패한 수정은 기록을 지우지 않는다")
				}
			})
		}
	}

	t.Run("카테고리 잠금 오류", func(t *testing.T) {
		e, id := seed(t)
		e.cats.lockE = boom
		in := thursday
		w := e.work.ID
		in.CategoryID = &w
		if _, err := e.svc.UpdateSchedule(ctx, e.owner, id, in, nil); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("지운 수가 계산한 수와 다르면 되돌린다", func(t *testing.T) {
		e, id := seed(t)
		e.comps.deleteShort = true
		_, err := e.svc.UpdateSchedule(ctx, e.owner, id, thursday, intp(2))
		if err == nil || errors.Is(err, domain.ErrCompletionDeletionConfirmationRequired) || e.sch.updates != 0 {
			t.Errorf("err = %v, updates = %d", err, e.sch.updates)
		}
	})
	t.Run("저장 중 사라진 일정은 SCHEDULE_NOT_FOUND다", func(t *testing.T) {
		e, id := seed(t)
		e.sch.updateNotFound = true
		if _, err := e.svc.UpdateSchedule(ctx, e.owner, id, thursday, intp(2)); !errors.Is(err, domain.ErrScheduleNotFound) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("일정의 카테고리가 사라졌으면 서버 오류다", func(t *testing.T) {
		e, id := seed(t)
		row := e.stored(id)
		row.CategoryID = uuid.NewV7()
		e.sch.rows[id] = row
		_, err := e.svc.GetSchedule(ctx, e.owner, id, nil)
		if err == nil || errors.Is(err, domain.ErrScheduleNotFound) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("시간대가 없으면 도메인이 거부한다", func(t *testing.T) {
		e, id := seed(t)
		e.owners.nilLoc = true
		if _, err := e.svc.UpdateSchedule(ctx, e.owner, id, thursday, nil); !errors.Is(err, domain.ErrNilLocation) {
			t.Errorf("err = %v", err)
		}
		if _, err := e.svc.ValidateUpdate(ctx, e.owner, id, thursday); !errors.Is(err, domain.ErrNilLocation) {
			t.Errorf("err = %v", err)
		}
	})
}
