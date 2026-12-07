// 드래그 이동·완료 표시(BE-28) 단위 시험. 가짜 포트로 도메인 규칙과 호출 순서를 확인한다.
// 기대 동작은 UC-10, UC-11, FR-25, FR-26, BR-20, BR-22~BR-24, BR-61, Q-87, Q-111, Q-140, 데이터 모델 9.2절,
// PRD AC-28, AC-29, AC-31, AC-32, AC-80, AC-90에서 옮겼다. 시간대는 time.Local이 아니라 이름으로 읽는다.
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

// mvSchedules는 BE-27의 가짜에 이동·완료 쓰기를 더한다.
type mvSchedules struct {
	*updSchedules
	moves, completes, counts int
	counted                  []int
	moveE, completeE, countE error
	moveNotFound             bool
}

func (s *mvSchedules) MovePeriod(_ context.Context, owner, id uuid.UUID, p domain.SchedulePeriod, now time.Time) error {
	s.moves++
	s.note("move period")
	if s.moveE != nil {
		return s.moveE
	}
	if s.moveNotFound {
		return app.ErrNotFound
	}
	r, err := s.get(owner, id)
	if err != nil {
		return err
	}
	r.Period, r.UpdatedAt = p, now
	s.rows[id] = r
	return nil
}

func (s *mvSchedules) SetCompletedAt(_ context.Context, owner, id uuid.UUID, at *time.Time, now time.Time) error {
	s.completes++
	s.note("set completed_at")
	if s.completeE != nil {
		return s.completeE
	}
	r, err := s.get(owner, id)
	if err != nil {
		return err
	}
	r.CompletedAt, r.UpdatedAt = at, now
	s.rows[id] = r
	return nil
}

func (s *mvSchedules) SetMatchedCompletionCount(_ context.Context, owner, id uuid.UUID, n int, now time.Time) error {
	s.counts++
	s.counted = append(s.counted, n)
	s.note("set matched count")
	if s.countE != nil {
		return s.countE
	}
	r, err := s.get(owner, id)
	if err != nil {
		return err
	}
	r.Derived.MatchedCompletionCount, r.UpdatedAt = n, now
	s.rows[id] = r
	return nil
}

// mvCompletions는 BE-27의 가짜에 표시·해제를 더한다.
type mvCompletions struct {
	*updCompletions
	sets, clears int
	setE, clearE error
}

func (c *mvCompletions) Set(_ context.Context, _, id uuid.UUID, d localtime.Date, _ time.Time) (bool, error) {
	c.sets++
	if c.order != nil {
		*c.order = append(*c.order, "set completion")
	}
	if c.setE != nil {
		return false, c.setE
	}
	if slices.Contains(c.rows[id], d) {
		return false, nil
	}
	c.add(id, d)
	return true, nil
}

func (c *mvCompletions) Clear(_ context.Context, _, id uuid.UUID, d localtime.Date) (bool, error) {
	c.clears++
	if c.order != nil {
		*c.order = append(*c.order, "clear completion")
	}
	if c.clearE != nil {
		return false, c.clearE
	}
	if !slices.Contains(c.rows[id], d) {
		return false, nil
	}
	c.rows[id] = slices.DeleteFunc(c.rows[id], func(x localtime.Date) bool { return x == d })
	return true, nil
}

type mvEnv struct {
	*updEnv
	ms *mvSchedules
	mc *mvCompletions
}

func newMvEnv(t *testing.T, zone string, now time.Time) *mvEnv {
	t.Helper()
	e := newUpdEnv(t, zone, now)
	m := &mvEnv{updEnv: e, ms: &mvSchedules{updSchedules: e.sch}, mc: &mvCompletions{updCompletions: e.comps}}
	e.svc = app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: m.ms, Completions: m.mc, Categories: e.cats, Owners: e.owners, Clock: fixedClock{now},
	})
	return m
}

func mvMove(date, tm string) domain.MoveInput {
	return domain.MoveInput{StartDate: date, StartTime: tm}
}

func requireRuleCode(t *testing.T, err error, want error, code, kind string) {
	t.Helper()
	var coded interface {
		Code() string
		Kind() string
	}
	if !errors.Is(err, want) || !errors.As(err, &coded) || coded.Code() != code || coded.Kind() != kind {
		t.Fatalf("err = %v, want %s (%s)", err, code, kind)
	}
}

func TestMoveSchedule_AC28_BR23_KeepsLocalLength(t *testing.T) {
	ctx := context.Background()
	e := newMvEnv(t, zoneSeoul, regNow)
	id := e.register(t, single("출장", "2027-03-03", "10:00", "2027-03-04", "12:00"))
	v, err := e.svc.MoveSchedule(ctx, e.owner, id, mvMove("2027-03-05", "10:00"))
	if err != nil {
		t.Fatal(err)
	}
	if sv(v.Period.Start) != "2027-03-05T10:00:00+09:00" || sv(v.Period.End) != "2027-03-06T12:00:00+09:00" {
		t.Errorf("응답 period = %s ~ %s", sv(v.Period.Start), sv(v.Period.End))
	}
	if v.ProgressStatus != "NOT_STARTED" || v.Recurrence != nil || v.Access != app.ScheduleAccessOwner || v.Category.Name != "기본" {
		t.Errorf("view = %+v", v)
	}
	got := e.stored(id).Period
	if !got.StartAt.Equal(utc(2027, 3, 5, 1, 0)) || !got.EndAt.Equal(utc(2027, 3, 6, 3, 0)) {
		t.Errorf("저장된 기간 = %v ~ %v", got.StartAt, got.EndAt)
	}
	if e.tx.n != 1 {
		t.Errorf("트랜잭션 %d개, want 1(DEP-05)", e.tx.n)
	}
	if want := []string{"lock schedule", "move period"}; !slices.Equal(e.order, want) {
		t.Errorf("호출 순서 = %v, want %v", e.order, want)
	}
}

func TestMoveSchedule_AC90_Q140_RejectionKeepsOriginalPeriod(t *testing.T) {
	ctx := context.Background()
	e := newMvEnv(t, zoneNY, regNow)
	a := e.register(t, single("A", "2027-03-13", "02:30", "2027-03-13", "04:00"))
	b := e.register(t, single("B", "2027-03-13", "02:30", "2027-03-13", "03:15"))
	beforeB := e.stored(b)

	va, err := e.svc.MoveSchedule(ctx, e.owner, a, mvMove("2027-03-14", "02:30"))
	if err != nil {
		t.Fatal(err)
	}
	if sv(va.Period.Start) != "2027-03-14T03:30:00-04:00" || sv(va.Period.End) != "2027-03-14T04:00:00-04:00" {
		t.Errorf("A = %s ~ %s, want 03:30 ~ 04:00", sv(va.Period.Start), sv(va.Period.End))
	}

	_, err = e.svc.MoveSchedule(ctx, e.owner, b, mvMove("2027-03-14", "02:30"))
	if got := regFieldCodes(t, err); !slices.Equal(got["period"], []string{"START_AFTER_END"}) {
		t.Fatalf("B err = %v, want period START_AFTER_END", err)
	}
	if e.ms.moves != 1 {
		t.Errorf("MovePeriod %d번, want 1(A만)", e.ms.moves)
	}
	if after := e.stored(b); after.Period != beforeB.Period || !after.UpdatedAt.Equal(beforeB.UpdatedAt) {
		t.Errorf("거부된 이동이 B를 바꿨다: %+v -> %+v", beforeB.Period, after.Period)
	}
}

func TestMoveSchedule_AC80_BR61_DSTCrossingKeepsWallTimes(t *testing.T) {
	e := newMvEnv(t, zoneNY, regNow)
	id := e.register(t, single("야간", "2027-03-13", "22:00", "2027-03-14", "04:00"))
	v, err := e.svc.MoveSchedule(context.Background(), e.owner, id, mvMove("2027-03-12", "22:00"))
	if err != nil {
		t.Fatal(err)
	}
	if sv(v.Period.Start) != "2027-03-12T22:00:00-05:00" || sv(v.Period.End) != "2027-03-13T04:00:00-05:00" {
		t.Errorf("period = %s ~ %s", sv(v.Period.Start), sv(v.Period.End))
	}
}

func TestMoveSchedule_Q87_AllDayMoveAndConversionRejected(t *testing.T) {
	ctx := context.Background()
	e := newMvEnv(t, zoneSeoul, regNow)
	allDay := e.register(t, single("휴가", "2027-03-03", "", "2027-03-05", ""))
	timed := e.register(t, single("회의", "2027-03-03", "10:00", "2027-03-03", "11:00"))

	v, err := e.svc.MoveSchedule(ctx, e.owner, allDay, mvMove("2027-03-10", ""))
	if err != nil {
		t.Fatal(err)
	}
	if !v.Period.AllDay || sv(v.Period.StartDate) != "2027-03-10" || sv(v.Period.EndDate) != "2027-03-12" {
		t.Errorf("종일 period = %+v", v.Period)
	}

	_, err = e.svc.MoveSchedule(ctx, e.owner, allDay, mvMove("2027-03-11", "10:00"))
	if got := regFieldCodes(t, err); !slices.Equal(got["startTime"], []string{"ALL_DAY_CONVERSION_NOT_ALLOWED"}) {
		t.Errorf("종일 → 시각 err = %v", err)
	}
	_, err = e.svc.MoveSchedule(ctx, e.owner, timed, mvMove("2027-03-11", ""))
	if got := regFieldCodes(t, err); !slices.Equal(got["startTime"], []string{"ALL_DAY_CONVERSION_NOT_ALLOWED"}) {
		t.Errorf("시각 → 종일 err = %v", err)
	}
	if e.ms.moves != 1 {
		t.Errorf("MovePeriod %d번, want 1", e.ms.moves)
	}
}

func TestMoveSchedule_AC29_BR23_RecurringIsNotMovable(t *testing.T) {
	e := newMvEnv(t, zoneSeoul, regNow)
	id := e.register(t, weeklyWed())
	before := e.stored(id)
	_, err := e.svc.MoveSchedule(context.Background(), e.owner, id, mvMove("2027-03-10", "10:00"))
	requireRuleCode(t, err, domain.ErrScheduleNotMovable, "SCHEDULE_NOT_MOVABLE", domain.KindRule)
	if e.ms.moves != 0 || e.stored(id).Period != before.Period {
		t.Error("반복 일정은 바뀌지 않는다")
	}
}

func TestMoveAndCompletion_AC27_NFR26_Q94_OthersScheduleIsNotFound(t *testing.T) {
	ctx := context.Background()
	e := newMvEnv(t, zoneSeoul, regNow)
	one := e.register(t, single("회의", "2027-03-03", "10:00", "2027-03-03", "11:00"))
	rec := e.register(t, weeklyWed())
	intruder, missing := e.theirs.OwnerID, uuid.NewV7()
	before := e.stored(one)

	for _, call := range map[string]func(owner, id uuid.UUID) error{
		"이동": func(o, i uuid.UUID) error {
			_, err := e.svc.MoveSchedule(ctx, o, i, mvMove("2027-03-04", "10:00"))
			return err
		},
		"단일 완료": func(o, i uuid.UUID) error {
			_, err := e.svc.SetScheduleCompletion(ctx, o, i, true)
			return err
		},
		"회차 완료": func(o, i uuid.UUID) error {
			_, err := e.svc.SetOccurrenceCompletion(ctx, o, i, day(3, 3), true)
			return err
		},
	} {
		for _, c := range map[string]struct{ owner, id uuid.UUID }{
			"남의 일정": {intruder, one}, "남의 반복 일정": {intruder, rec}, "없는 일정": {e.owner, missing},
		} {
			requireRuleCode(t, call(c.owner, c.id), domain.ErrScheduleNotFound, "SCHEDULE_NOT_FOUND", domain.KindNotFound)
		}
	}
	if e.ms.moves+e.ms.completes+e.ms.counts+e.mc.sets+e.mc.clears != 0 || e.stored(one).Period != before.Period || e.stored(one).CompletedAt != nil {
		t.Error("남의 요청은 아무것도 바꾸지 않는다")
	}
}

func TestSetScheduleCompletion_AC31_BR24_MarkAndClearAreIdempotent(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC) // 2027-03-01 09:00 KST
	e := newMvEnv(t, zoneSeoul, now)
	id := e.register(t, single("회의", "2027-03-05", "10:00", "2027-03-05", "11:00"))

	st, err := e.svc.SetScheduleCompletion(ctx, e.owner, id, true)
	if err != nil || !st.Completed || st.ProgressStatus != "COMPLETED" || st.OccurrenceStartDate != nil {
		t.Fatalf("완료 st = %+v, err = %v (시작 전 일정도 완료할 수 있다)", st, err)
	}
	first := e.stored(id).CompletedAt
	if first == nil || !first.Equal(now) {
		t.Fatalf("completed_at = %v", first)
	}
	again, err := e.svc.SetScheduleCompletion(ctx, e.owner, id, true)
	if err != nil || again != st || e.ms.completes != 1 {
		t.Errorf("같은 요청 반복: %+v, err = %v, 저장 %d번(want 1)", again, err, e.ms.completes)
	}
	st, err = e.svc.SetScheduleCompletion(ctx, e.owner, id, false)
	if err != nil || st.Completed || st.ProgressStatus != "NOT_STARTED" || e.stored(id).CompletedAt != nil {
		t.Errorf("해제 st = %+v, err = %v, 현재 시각으로 시작 전을 다시 판정한다", st, err)
	}
	st, err = e.svc.SetScheduleCompletion(ctx, e.owner, id, false)
	if err != nil || st.Completed || e.ms.completes != 2 {
		t.Errorf("해제 반복: %+v, err = %v, 저장 %d번(want 2)", st, err, e.ms.completes)
	}
}

func TestSetScheduleCompletion_BR25_ClearedPastScheduleIsOverdue(t *testing.T) {
	now := time.Date(2027, 3, 6, 0, 0, 0, 0, time.UTC)
	e := newMvEnv(t, zoneSeoul, now)
	id := e.register(t, single("회의", "2027-03-05", "10:00", "2027-03-05", "11:00"))
	if _, err := e.svc.SetScheduleCompletion(context.Background(), e.owner, id, true); err != nil {
		t.Fatal(err)
	}
	st, err := e.svc.SetScheduleCompletion(context.Background(), e.owner, id, false)
	if err != nil || st.ProgressStatus != "OVERDUE" {
		t.Errorf("st = %+v, err = %v, want OVERDUE", st, err)
	}
}

func TestSetCompletion_AC32_BR24_TargetMismatch(t *testing.T) {
	ctx := context.Background()
	e := newMvEnv(t, zoneSeoul, regNow)
	one := e.register(t, single("회의", "2027-03-05", "10:00", "2027-03-05", "11:00"))
	rec := e.register(t, weeklyWed())

	_, err := e.svc.SetScheduleCompletion(ctx, e.owner, rec, true)
	requireRuleCode(t, err, domain.ErrCompletionTargetMismatch, "COMPLETION_TARGET_MISMATCH", domain.KindRule)
	_, err = e.svc.SetOccurrenceCompletion(ctx, e.owner, one, day(3, 5), true)
	requireRuleCode(t, err, domain.ErrCompletionTargetMismatch, "COMPLETION_TARGET_MISMATCH", domain.KindRule)
	if e.ms.completes+e.mc.sets != 0 {
		t.Error("대상이 맞지 않으면 저장하지 않는다")
	}
}

func TestSetOccurrenceCompletion_AC32_BR24_OnlyThatOccurrenceAndIdempotent(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 3, 3, 3, 0, 0, 0, time.UTC) // 2027-03-03 12:00 KST
	e := newMvEnv(t, zoneSeoul, now)
	id := e.register(t, recurring(single("운동", "2027-03-01", "10:00", "2027-03-01", "11:00"), "DAILY", nil, "2027-03-05"))

	st, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, id, day(3, 3), true)
	if err != nil || !st.Completed || st.ProgressStatus != "COMPLETED" || st.OccurrenceStartDate == nil || *st.OccurrenceStartDate != day(3, 3) {
		t.Fatalf("st = %+v, err = %v", st, err)
	}
	if !slices.Equal(e.comps.rows[id], []localtime.Date{day(3, 3)}) {
		t.Errorf("기록 = %v, 3/3만 남아야 한다", e.comps.rows[id])
	}
	if got := e.stored(id).Derived.MatchedCompletionCount; got != 1 {
		t.Errorf("일치 완료 수 = %d, want 1", got)
	}
	if want := []string{"lock schedule", "set completion", "set matched count"}; !slices.Equal(e.order[len(e.order)-3:], want) {
		t.Errorf("호출 순서 = %v, want ... %v (일정 잠금 먼저, 데이터 모델 9.2절)", e.order, want)
	}

	again, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, id, day(3, 3), true)
	if err != nil || again.Completed != st.Completed || again.ProgressStatus != st.ProgressStatus || len(e.comps.rows[id]) != 1 || e.ms.counts != 1 {
		t.Errorf("같은 요청 반복: %+v, err = %v, 기록 %v, 수 갱신 %d번(want 1)", again, err, e.comps.rows[id], e.ms.counts)
	}

	// 다른 회차의 상태는 각자 계산된다(3/4는 아직 시작 전이라 완료가 아니다).
	other, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, id, day(3, 4), false)
	if err != nil || other.Completed || other.ProgressStatus != "NOT_STARTED" {
		t.Errorf("3/4 해제 = %+v, err = %v", other, err)
	}

	st, err = e.svc.SetOccurrenceCompletion(ctx, e.owner, id, day(3, 3), false)
	if err != nil || st.Completed || st.ProgressStatus != "OVERDUE" {
		t.Errorf("3/3 해제 = %+v, err = %v, want 기한 초과(현재 12:00, 회차는 10~11시)", st, err)
	}
	if len(e.comps.rows[id]) != 0 || e.stored(id).Derived.MatchedCompletionCount != 0 {
		t.Errorf("해제 뒤 기록 = %v, 수 = %d", e.comps.rows[id], e.stored(id).Derived.MatchedCompletionCount)
	}
}

func TestSetOccurrenceCompletion_AC32_NotAnOccurrence(t *testing.T) {
	ctx := context.Background()
	e := newMvEnv(t, zoneSeoul, regNow)
	id := e.register(t, weeklyWed())
	for name, d := range map[string]localtime.Date{
		"요일이 아닌 날짜": day(3, 4), "첫 회차 이전": day(2, 24), "목요일": day(3, 18),
	} {
		_, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, id, d, true)
		if got := regFieldCodes(t, err); !slices.Equal(got["occurrenceStartDate"], []string{"NOT_AN_OCCURRENCE"}) {
			t.Errorf("%s(%s): err = %v", name, d, err)
		}
	}
	// 같은 주 수요일 3/17은 회차라 받는다.
	if _, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, id, day(3, 17), true); err != nil {
		t.Errorf("3/17 err = %v", err)
	}
	if len(e.comps.rows[id]) != 1 || e.mc.sets != 1 {
		t.Errorf("기록 = %v, Set %d번", e.comps.rows[id], e.mc.sets)
	}
}

func TestSetOccurrenceCompletion_BR06_MatchedCountIgnoresStaleRecords(t *testing.T) {
	// 규칙에 일치하지 않는 기록이 남아 있어도 일치 수는 실제 회차 시작 일자만 센다(BR-06, Q-138).
	ctx := context.Background()
	e := newMvEnv(t, zoneSeoul, regNow)
	id := e.register(t, weeklyWed())
	e.comps.add(id, day(3, 4)) // 회차가 아닌 옛 기록
	if _, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, id, day(3, 10), true); err != nil {
		t.Fatal(err)
	}
	if got := e.stored(id).Derived.MatchedCompletionCount; got != 1 {
		t.Errorf("일치 완료 수 = %d, want 1", got)
	}
}

func TestMoveAndCompletion_DEP05_Failures(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")
	type call func(e *mvEnv, one, rec uuid.UUID) error
	calls := map[string]call{
		"이동": func(e *mvEnv, one, _ uuid.UUID) error {
			_, err := e.svc.MoveSchedule(ctx, e.owner, one, mvMove("2027-03-04", "10:00"))
			return err
		},
		"단일 완료": func(e *mvEnv, one, _ uuid.UUID) error {
			_, err := e.svc.SetScheduleCompletion(ctx, e.owner, one, true)
			return err
		},
		"회차 완료": func(e *mvEnv, _, rec uuid.UUID) error {
			_, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, rec, day(3, 3), true)
			return err
		},
		"회차 해제": func(e *mvEnv, _, rec uuid.UUID) error {
			e.comps.add(rec, day(3, 3))
			_, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, rec, day(3, 3), false)
			return err
		},
	}
	faults := map[string]struct {
		set   func(e *mvEnv)
		calls []string
	}{
		"트랜잭션 오류":     {func(e *mvEnv) { e.tx.err = boom }, []string{"이동", "단일 완료", "회차 완료", "회차 해제"}},
		"소유자 시간대 오류":  {func(e *mvEnv) { e.owners.err = boom }, []string{"이동", "단일 완료", "회차 완료", "회차 해제"}},
		"일정 잠금 오류":    {func(e *mvEnv) { e.sch.lockE = boom }, []string{"이동", "단일 완료", "회차 완료", "회차 해제"}},
		"이동 저장 오류":    {func(e *mvEnv) { e.ms.moveE = boom }, []string{"이동"}},
		"완료 시각 저장 오류": {func(e *mvEnv) { e.ms.completeE = boom }, []string{"단일 완료"}},
		"기록 추가 오류":    {func(e *mvEnv) { e.mc.setE = boom }, []string{"회차 완료"}},
		"기록 삭제 오류":    {func(e *mvEnv) { e.mc.clearE = boom }, []string{"회차 해제"}},
		"기록 조회 오류":    {func(e *mvEnv) { e.comps.listE = boom }, []string{"회차 완료", "회차 해제"}},
		"일치 수 저장 오류":  {func(e *mvEnv) { e.ms.countE = boom }, []string{"회차 완료", "회차 해제"}},
		"카테고리 조회 오류":  {func(e *mvEnv) { e.cats.byIDE = boom }, []string{"이동"}},
	}
	for name, f := range faults {
		for _, c := range f.calls {
			t.Run(name+"/"+c, func(t *testing.T) {
				e := newMvEnv(t, zoneSeoul, regNow)
				one := e.register(t, single("회의", "2027-03-03", "10:00", "2027-03-03", "11:00"))
				rec := e.register(t, weeklyWed())
				f.set(e)
				err := calls[c](e, one, rec)
				if !errors.Is(err, boom) || errors.Is(err, domain.ErrScheduleNotFound) {
					t.Fatalf("err = %v, want boom(SCHEDULE_NOT_FOUND 아님)", err)
				}
			})
		}
	}

	notFound := map[string]func(e *mvEnv){
		"이동 중 사라진 일정":      func(e *mvEnv) { e.ms.moveNotFound = true },
		"완료 표시 중 사라진 일정":   func(e *mvEnv) { e.ms.completeE = app.ErrNotFound },
		"일치 수 저장 중 사라진 일정": func(e *mvEnv) { e.ms.countE = app.ErrNotFound },
	}
	for name, set := range notFound {
		t.Run(name, func(t *testing.T) {
			e := newMvEnv(t, zoneSeoul, regNow)
			one := e.register(t, single("회의", "2027-03-03", "10:00", "2027-03-03", "11:00"))
			rec := e.register(t, weeklyWed())
			set(e)
			var err error
			switch name {
			case "이동 중 사라진 일정":
				err = calls["이동"](e, one, rec)
			case "완료 표시 중 사라진 일정":
				err = calls["단일 완료"](e, one, rec)
			default:
				err = calls["회차 완료"](e, one, rec)
			}
			if !errors.Is(err, domain.ErrScheduleNotFound) {
				t.Errorf("err = %v, want SCHEDULE_NOT_FOUND", err)
			}
		})
	}

	t.Run("일정의 카테고리가 사라졌으면 서버 오류다", func(t *testing.T) {
		e := newMvEnv(t, zoneSeoul, regNow)
		one := e.register(t, single("회의", "2027-03-03", "10:00", "2027-03-03", "11:00"))
		row := e.stored(one)
		row.CategoryID = uuid.NewV7()
		e.sch.rows[one] = row
		if err := calls["이동"](e, one, one); err == nil || errors.Is(err, domain.ErrScheduleNotFound) {
			t.Errorf("err = %v", err)
		}
	})
}
