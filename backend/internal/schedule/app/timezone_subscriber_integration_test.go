//go:build integration

// 시간대 변경 구독자 통합 시험(BE-29, UC-03). 실제 PostgreSQL 저장소, 실제 events.Dispatcher, 실제 member/app.Profile.Update
// 경로 위에서 MemberTimeZoneChanged 발행 → 일정 구독자 재계산을 확인한다. 기대 동작은 BR-06, Q-138, Q-141, Q-189,
// PRD AC-08에서 옮겼다. 시간대는 이름으로만 쓴다(호스트 TZ와 무관). 기대 값은 손으로 계산한 절대 시각이다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/schedule/app/
package app_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
	"uuid"

	memberpg "tcalendar/backend/internal/member/adapter/postgres"
	memberapi "tcalendar/backend/internal/member/api"
	memberapp "tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/events"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

var errTzProbe = errors.New("시험용 구독자 실패")

// tzEventsAdapter는 조립 루트의 member 이벤트 어댑터와 같은 일을 한다(app 포트 → member/api 이벤트 발행).
type tzEventsAdapter struct{ d *events.Dispatcher }

func (a tzEventsAdapter) MemberTimeZoneChanged(ctx context.Context, id uuid.UUID, oldTZ, newTZ string, at time.Time) error {
	return a.d.Publish(ctx, memberapi.MemberTimeZoneChanged{MemberID: id, Old: oldTZ, New: newTZ, At: at})
}

type tzEnv struct {
	*itEnv
	scheds  *schedulepg.ScheduleRepository
	comps   *schedulepg.CompletionRepository
	profile *memberapp.Profile
	cat     uuid.UUID
	owner   uuid.UUID
	now     time.Time
}

// newTzEnv는 DB, 실제 Dispatcher(일정 구독자 등록), 실제 Profile을 만든다. failAfter가 true이면 일정 구독자 뒤에 실패하는 구독자를 둔다.
func newTzEnv(t *testing.T, failAfter bool) *tzEnv {
	t.Helper()
	base := newItEnv(t)
	owner, cat := base.member(t, "tzowner")
	e := &tzEnv{
		itEnv: base, owner: owner, cat: cat,
		scheds: schedulepg.NewScheduleRepository(base.tx),
		comps:  schedulepg.NewCompletionRepository(base.tx),
		now:    time.Date(2027, 3, 10, 0, 0, 0, 0, time.UTC),
	}
	later := e.now.Add(48 * time.Hour)
	sub := app.NewTimeZoneSubscribers(e.scheds, e.comps, fixedClock{later})
	d := events.NewDispatcher()
	events.Subscribe(d, "schedule.on_member_time_zone_changed", sub.OnMemberTimeZoneChanged)
	if failAfter {
		events.Subscribe(d, "probe.fail", func(context.Context, memberapi.MemberTimeZoneChanged) error { return errTzProbe })
	}
	e.profile = memberapp.NewProfile(memberapp.ProfileDeps{
		Tx: base.tx, Members: memberpg.NewMemberRepository(base.tx), Events: tzEventsAdapter{d: d}, Clock: fixedClock{later},
	})
	return e
}

func tzDate(y int, m time.Month, d int) localtime.Date {
	return localtime.Date{Year: y, Month: m, Day: d}
}

// addSchedule은 소유자 시간대 기준으로 검증·계산해 일정을 저장한다(ValidateScheduleInput → NewSchedule → ComputeDerived → Create).
func (e *tzEnv) addSchedule(t *testing.T, owner, cat uuid.UUID, zone string, in domain.ScheduleInput) domain.Schedule {
	t.Helper()
	loc := tzLoc(t, zone)
	v, err := domain.ValidateScheduleInput(in, loc, domain.ValidateOptions{})
	if err != nil {
		t.Fatalf("ValidateScheduleInput(%s) 실패: %v", in.Title, err)
	}
	s := domain.NewSchedule(uuid.NewV7(), owner, v, e.now)
	s.Derived = domain.ComputeDerived(s.Period, s.Recurrence, loc, nil)
	var out domain.Schedule
	if err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		out, err = e.scheds.Create(ctx, s)
		return err
	}); err != nil {
		t.Fatalf("일정 저장 실패(%s): %v", in.Title, err)
	}
	return out
}

// complete는 회차 완료 기록을 넣고 일치 수를 count로 저장한다(등록 시점의 값, 데이터 모델 5.4절).
func (e *tzEnv) complete(t *testing.T, owner, id uuid.UUID, matched int, dates ...localtime.Date) {
	t.Helper()
	if err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		for _, d := range dates {
			if _, err := e.comps.Set(ctx, owner, id, d, e.now); err != nil {
				return err
			}
		}
		return e.scheds.SetMatchedCompletionCount(ctx, owner, id, matched, e.now)
	}); err != nil {
		t.Fatalf("완료 기록 저장 실패: %v", err)
	}
}

func (e *tzEnv) changeTimeZone(owner uuid.UUID, zone string) error {
	_, err := e.profile.Update(context.Background(), owner, memberapp.ProfileUpdate{TimeZone: &zone})
	return err
}

type tzDerivedRow struct {
	BaseTimeZone *string
	LastEndAt    *time.Time
	Count        *int
	Matched      *int
}

func (e *tzEnv) derived(t *testing.T, id uuid.UUID) tzDerivedRow {
	t.Helper()
	var r tzDerivedRow
	err := e.pool.QueryRow(context.Background(),
		`SELECT base_time_zone, series_last_end_at, occurrence_count, matched_completion_count FROM schedules WHERE id = $1`, id).
		Scan(&r.BaseTimeZone, &r.LastEndAt, &r.Count, &r.Matched)
	if err != nil {
		t.Fatalf("파생 값 조회 실패: %v", err)
	}
	return r
}

// wantDerived는 파생 값을 비교한다. count가 0이면 NULL(종료일 없음)을 기대한다.
func (e *tzEnv) wantDerived(t *testing.T, id uuid.UUID, zone string, last time.Time, count, matched int) {
	t.Helper()
	r := e.derived(t, id)
	if r.BaseTimeZone == nil || *r.BaseTimeZone != zone {
		t.Errorf("base_time_zone = %v, 기대 %s", r.BaseTimeZone, zone)
	}
	if last.IsZero() {
		if r.LastEndAt != nil {
			t.Errorf("series_last_end_at = %v, 기대 NULL", r.LastEndAt)
		}
	} else if r.LastEndAt == nil || !r.LastEndAt.Equal(last) {
		t.Errorf("series_last_end_at = %v, 기대 %v", r.LastEndAt, last)
	}
	switch {
	case count == 0 && r.Count != nil:
		t.Errorf("occurrence_count = %d, 기대 NULL", *r.Count)
	case count != 0 && (r.Count == nil || *r.Count != count):
		t.Errorf("occurrence_count = %v, 기대 %d", r.Count, count)
	}
	if r.Matched == nil || *r.Matched != matched {
		t.Errorf("matched_completion_count = %v, 기대 %d", r.Matched, matched)
	}
}

// rowJSON은 일정 행 전체(drop에 적은 열 제외)를 JSON 문자열로 읽는다. 바뀌지 않아야 하는 열의 비교에 쓴다.
func (e *tzEnv) rowJSON(t *testing.T, id uuid.UUID, drop ...string) string {
	t.Helper()
	if drop == nil {
		drop = []string{}
	}
	var s string
	if err := e.pool.QueryRow(context.Background(),
		`SELECT (to_jsonb(s) - $2::text[])::text FROM schedules s WHERE id = $1`, id, drop).Scan(&s); err != nil {
		t.Fatalf("행 조회 실패: %v", err)
	}
	return s
}

func (e *tzEnv) completionsJSON(t *testing.T) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(),
		`SELECT coalesce(jsonb_agg(to_jsonb(c) ORDER BY schedule_id, occurrence_date)::text, '[]') FROM schedule_completions c`).Scan(&s); err != nil {
		t.Fatalf("완료 기록 조회 실패: %v", err)
	}
	return s
}

func (e *tzEnv) memberTimeZone(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), `SELECT time_zone FROM members WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func tzPeriod(sd, st, ed, et string) domain.PeriodInput {
	return domain.PeriodInput{StartDate: sd, StartTime: st, EndDate: ed, EndTime: et}
}

func tzInput(cat uuid.UUID, title string, p domain.PeriodInput, r *domain.RecurrenceInput) domain.ScheduleInput {
	return domain.ScheduleInput{Title: title, CategoryID: cat, Period: p, Recurrence: r}
}

// 파생 값에 속하는 열(재계산 대상). 생성 열 range_end_at은 series_last_end_at을 따라 바뀐다(데이터 모델 5.6절).
var tzDerivedColumns = []string{"base_time_zone", "series_last_end_at", "occurrence_count", "matched_completion_count", "range_end_at", "updated_at"}

// tzFixture는 서울 회원의 일정 묶음이다. 매주 월요일 08:00~09:00(서울) 반복은 2027-03-15(월)에 시작하고 2027-04-05까지다.
type tzFixture struct {
	weekly, open, allDay, single, other domain.Schedule
	otherOwner                          uuid.UUID
}

func (e *tzEnv) seoulFixture(t *testing.T) tzFixture {
	t.Helper()
	var f tzFixture
	weekly := &domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"MON"}, EndType: "UNTIL_DATE", UntilDate: "2027-04-05"}
	f.weekly = e.addSchedule(t, e.owner, e.cat, tzSeoul, tzInput(e.cat, "주간 회의", tzPeriod("2027-03-15", "08:00", "2027-03-15", "09:00"), weekly))
	f.open = e.addSchedule(t, e.owner, e.cat, tzSeoul, tzInput(e.cat, "무기한", tzPeriod("2027-03-15", "08:00", "2027-03-15", "09:00"),
		&domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"MON"}, EndType: "NONE"}))
	f.allDay = e.addSchedule(t, e.owner, e.cat, tzSeoul, tzInput(e.cat, "종일 반복", tzPeriod("2027-03-15", "", "2027-03-15", ""),
		&domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: "2027-03-20"}))
	f.single = e.addSchedule(t, e.owner, e.cat, tzSeoul, tzInput(e.cat, "단일", tzPeriod("2027-03-15", "08:00", "2027-03-15", "09:00"), nil))

	// 다른 회원의 시각 반복 일정은 건드리지 않는다.
	f.otherOwner, _ = e.member(t, "tzother")
	otherCat := e.categoryOf(t, f.otherOwner)
	f.other = e.addSchedule(t, f.otherOwner, otherCat, tzSeoul, tzInput(otherCat, "남의 반복", tzPeriod("2027-03-15", "08:00", "2027-03-15", "09:00"), weekly))

	// 완료 기록: 서울 기준 회차 시작 3/15, 3/22는 일치, 3/14(일)·3/16(화)은 서울 회차가 아니다 → 일치 2건.
	e.complete(t, e.owner, f.weekly.ID, 2, tzDate(2027, 3, 14), tzDate(2027, 3, 15), tzDate(2027, 3, 16), tzDate(2027, 3, 22))
	e.complete(t, e.owner, f.open.ID, 1, tzDate(2027, 3, 15))
	return f
}

func (e *tzEnv) categoryOf(t *testing.T, owner uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM categories WHERE owner_id = $1 AND is_default`, owner).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// 서울 → 뉴욕: 첫 회차 2027-03-15 08:00 KST = 3/14 23:00Z = 3/14 19:00 EDT(DST 3/14 02:00 시작)이다.
// 기준 현지 시작일이 일요일 3/14로 바뀌고, 요일 집합(월)은 그대로이므로 회차는 3/14(첫 회차, Q-141), 3/15, 3/22, 3/29, 4/5의 5개다.
// 마지막 회차는 4/5 19:00~20:00 EDT = 4/5 23:00Z~4/6 00:00Z다. 서울 기준은 3/15, 22, 29, 4/5의 4개, 마지막 종료 4/5 00:00Z였다.
// 완료 기록 3/14, 3/15, 3/22는 뉴욕 회차와 일치(3건), 3/16은 어긋난다.
func TestTimeZoneIT_AC08_BR06_Q138_SeoulToNewYorkRecalculatesDerivedValues(t *testing.T) {
	e := newTzEnv(t, false)
	f := e.seoulFixture(t)

	e.wantDerived(t, f.weekly.ID, tzSeoul, time.Date(2027, 4, 5, 0, 0, 0, 0, time.UTC), 4, 2) // 준비 확인
	untouchedAllDay := e.rowJSON(t, f.allDay.ID)
	untouchedSingle := e.rowJSON(t, f.single.ID)
	untouchedOther := e.rowJSON(t, f.other.ID)

	if err := e.changeTimeZone(e.owner, tzNY); err != nil {
		t.Fatalf("시간대 변경 실패: %v", err)
	}
	if got := e.memberTimeZone(t, e.owner); got != tzNY {
		t.Fatalf("members.time_zone = %s", got)
	}

	t.Run("종료일 있는 반복: 판정 구간·총 회차 수·일치 완료 수가 새 기준이다", func(t *testing.T) {
		e.wantDerived(t, f.weekly.ID, tzNY, time.Date(2027, 4, 6, 0, 0, 0, 0, time.UTC), 5, 3)
	})
	t.Run("무기한 반복: base_time_zone만 바뀌고 종료 값은 NULL, 일치 수는 다시 센다", func(t *testing.T) {
		// 완료 3/15(월)는 뉴욕에서도 회차(첫 회차 3/14 다음 월요일)다.
		e.wantDerived(t, f.open.ID, tzNY, time.Time{}, 0, 1)
	})
	t.Run("종일 반복·단일·다른 회원의 일정 행은 그대로다", func(t *testing.T) {
		for name, c := range map[string]struct {
			id   uuid.UUID
			want string
		}{
			"종일": {f.allDay.ID, untouchedAllDay}, "단일": {f.single.ID, untouchedSingle}, "다른 회원": {f.other.ID, untouchedOther},
		} {
			if got := e.rowJSON(t, c.id); got != c.want {
				t.Errorf("%s 행이 바뀌었다:\n전 %s\n후 %s", name, c.want, got)
			}
		}
		if r := e.derived(t, f.other.ID); r.BaseTimeZone == nil || *r.BaseTimeZone != tzSeoul {
			t.Errorf("다른 회원 일정 base_time_zone = %v", r.BaseTimeZone)
		}
	})
}

// 뉴욕 → 서울: 일치하던 완료 기록이 어긋나 일치 수에서 빠진다(지우지 않는다).
// 뉴욕 일요일 20:00~21:00 반복, 첫 회차 2027-03-14(EDT 20:00 = 3/15 00:00Z = 3/15 09:00 KST 월).
// 서울 기준 첫 회차는 월요일 3/15이고 이후는 일요일 3/21, 3/28이다. 뉴욕 회차 3/14는 서울 회차가 아니다.
func TestTimeZoneIT_AC08_BR06_Q138_NewYorkToSeoulDropsMismatchedCompletionsFromCount(t *testing.T) {
	e := newTzEnv(t, false)
	if err := e.changeTimeZone(e.owner, tzNY); err != nil {
		t.Fatal(err)
	}
	s := e.addSchedule(t, e.owner, e.cat, tzNY, tzInput(e.cat, "일요 모임", tzPeriod("2027-03-14", "20:00", "2027-03-14", "21:00"),
		&domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"SUN"}, EndType: "UNTIL_DATE", UntilDate: "2027-03-28"}))
	// 뉴욕 회차 3/14, 3/21, 3/28 → 3건 일치.
	e.complete(t, e.owner, s.ID, 3, tzDate(2027, 3, 14), tzDate(2027, 3, 21), tzDate(2027, 3, 28))
	e.wantDerived(t, s.ID, tzNY, time.Date(2027, 3, 29, 1, 0, 0, 0, time.UTC), 3, 3)

	if err := e.changeTimeZone(e.owner, tzSeoul); err != nil {
		t.Fatalf("시간대 변경 실패: %v", err)
	}
	// 서울 회차: 3/15(첫), 3/21, 3/28. 마지막 종료는 3/28 일요일 10:00 KST = 3/28 01:00Z(뉴욕 기준은 3/29 01:00Z였다).
	e.wantDerived(t, s.ID, tzSeoul, time.Date(2027, 3, 28, 1, 0, 0, 0, time.UTC), 3, 2)
	if n := scalar(t, e.pool, `SELECT count(*) FROM schedule_completions WHERE schedule_id = $1`, s.ID); n != 3 {
		t.Errorf("완료 기록 %d건, 기대 3건(어긋난 기록도 지우지 않는다)", n)
	}
}

// 입력값·절대 시각·요일·완료 기록은 바뀌지 않고, 입력 시간대로 돌아오면 파생 값이 복원된다.
func TestTimeZoneIT_Q189_InputsAbsoluteTimesAndCompletionsStayAndRoundTripRestores(t *testing.T) {
	e := newTzEnv(t, false)
	f := e.seoulFixture(t)
	ids := []uuid.UUID{f.weekly.ID, f.open.ID}
	beforeRows := make(map[uuid.UUID]string, len(ids))
	beforeDerived := make(map[uuid.UUID]tzDerivedRow, len(ids))
	for _, id := range ids {
		beforeRows[id] = e.rowJSON(t, id, tzDerivedColumns...)
		beforeDerived[id] = e.derived(t, id)
	}
	beforeCompletions := e.completionsJSON(t)

	check := func(step string) {
		t.Helper()
		for _, id := range ids {
			if got := e.rowJSON(t, id, tzDerivedColumns...); got != beforeRows[id] {
				t.Errorf("%s: 입력·절대 시각·요일 열이 바뀌었다:\n전 %s\n후 %s", step, beforeRows[id], got)
			}
		}
		if got := e.completionsJSON(t); got != beforeCompletions {
			t.Errorf("%s: 완료 기록이 바뀌었다:\n전 %s\n후 %s", step, beforeCompletions, got)
		}
	}

	if err := e.changeTimeZone(e.owner, tzNY); err != nil {
		t.Fatal(err)
	}
	check("서울→뉴욕")
	if reflect.DeepEqual(e.derived(t, f.weekly.ID), beforeDerived[f.weekly.ID]) {
		t.Fatal("파생 값이 바뀌지 않았다(시험 준비 오류)")
	}

	if err := e.changeTimeZone(e.owner, tzSeoul); err != nil {
		t.Fatal(err)
	}
	check("뉴욕→서울")
	for _, id := range ids {
		if got := e.derived(t, id); !reflect.DeepEqual(got, beforeDerived[id]) {
			t.Errorf("입력 시간대로 돌아왔는데 파생 값이 복원되지 않았다: %+v, 기대 %+v", got, beforeDerived[id])
		}
	}
}

// 시각 반복 일정이 없는 회원의 시간대 변경은 아무 일정도 건드리지 않고 성공한다.
func TestTimeZoneIT_AC08_BR06_NoTimedRecurringSchedulesChangesOnlyMember(t *testing.T) {
	e := newTzEnv(t, false)
	single := e.addSchedule(t, e.owner, e.cat, tzSeoul, tzInput(e.cat, "단일", tzPeriod("2027-03-15", "08:00", "2027-03-15", "09:00"), nil))
	before := e.rowJSON(t, single.ID)
	if err := e.changeTimeZone(e.owner, tzNY); err != nil {
		t.Fatalf("시간대 변경 실패: %v", err)
	}
	if got := e.rowJSON(t, single.ID); got != before {
		t.Errorf("단일 일정이 바뀌었다:\n전 %s\n후 %s", before, got)
	}
	if got := e.memberTimeZone(t, e.owner); got != tzNY {
		t.Errorf("members.time_zone = %s", got)
	}
}

// 구독자(또는 그 뒤 구독자)가 실패하면 시간대 변경과 일정 재계산이 함께 되돌아간다(ADR-08, 아키텍처 5.5절).
func TestTimeZoneIT_BR06_ADR08_SubscriberFailureRollsBackTimeZoneChange(t *testing.T) {
	e := newTzEnv(t, true)
	f := e.seoulFixture(t)
	beforeWeekly := e.rowJSON(t, f.weekly.ID)
	beforeCompletions := e.completionsJSON(t)

	err := e.changeTimeZone(e.owner, tzNY)
	if !errors.Is(err, errTzProbe) {
		t.Fatalf("Update 오류 = %v, 기대 구독자 오류", err)
	}
	if got := e.memberTimeZone(t, e.owner); got != tzSeoul {
		t.Errorf("members.time_zone = %s, 기대 롤백된 %s", got, tzSeoul)
	}
	if got := e.rowJSON(t, f.weekly.ID); got != beforeWeekly {
		t.Errorf("일정 재계산이 롤백되지 않았다:\n전 %s\n후 %s", beforeWeekly, got)
	}
	if got := e.completionsJSON(t); got != beforeCompletions {
		t.Errorf("완료 기록이 바뀌었다")
	}
}
