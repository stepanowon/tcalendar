package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

const (
	tzSeoul = "Asia/Seoul"
	tzNY    = "America/New_York"
)

func tzLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// tzFakeSchedules는 구독자가 쓰는 메서드만 구현한다. 나머지는 app.Schedules를 내장해 호출되면 패닉한다.
type tzFakeSchedules struct {
	app.Schedules
	calls     *[]string
	locked    []domain.Schedule
	lockErr   error
	updateErr error
	lockOwner uuid.UUID
	updates   []tzUpdate
}

type tzUpdate struct {
	owner, id uuid.UUID
	derived   domain.SeriesDerived
	now       time.Time
}

func (f *tzFakeSchedules) LockOwnerTimedRecurring(_ context.Context, owner uuid.UUID) ([]domain.Schedule, error) {
	*f.calls = append(*f.calls, "lock")
	f.lockOwner = owner
	return f.locked, f.lockErr
}

func (f *tzFakeSchedules) UpdateBaseTimeZone(_ context.Context, owner, id uuid.UUID, d domain.SeriesDerived, now time.Time) error {
	*f.calls = append(*f.calls, "update")
	f.updates = append(f.updates, tzUpdate{owner, id, d, now})
	return f.updateErr
}

type tzFakeCompletions struct {
	app.Completions
	calls   *[]string
	records []app.Completion
	err     error
}

func (f *tzFakeCompletions) ListByOwnerTimedRecurring(context.Context, uuid.UUID) ([]app.Completion, error) {
	*f.calls = append(*f.calls, "list")
	return f.records, f.err
}

func tzUnitSchedule(t *testing.T, owner uuid.UUID, title string) domain.Schedule {
	t.Helper()
	seoul := tzLoc(t, tzSeoul)
	v, err := domain.ValidateScheduleInput(domain.ScheduleInput{
		Title: title, CategoryID: uuid.NewV7(),
		Period:     domain.PeriodInput{StartDate: "2027-03-15", StartTime: "08:00", EndDate: "2027-03-15", EndTime: "09:00"},
		Recurrence: &domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"MON"}, EndType: "UNTIL_DATE", UntilDate: "2027-04-05"},
	}, seoul, domain.ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return domain.NewSchedule(uuid.NewV7(), owner, v, time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC))
}

func TestTimeZoneSubscriber_AC08_BR06_Q138_RecalculatesEachScheduleInNewZone(t *testing.T) {
	owner := uuid.NewV7()
	a, b := tzUnitSchedule(t, owner, "A"), tzUnitSchedule(t, owner, "B")
	now := time.Date(2027, 3, 12, 0, 0, 0, 0, time.UTC)

	var calls []string
	scheds := &tzFakeSchedules{calls: &calls, locked: []domain.Schedule{a, b}}
	comps := &tzFakeCompletions{calls: &calls, records: []app.Completion{
		{ScheduleID: a.ID, OccurrenceDate: localtime.Date{Year: 2027, Month: 3, Day: 14}}, // 뉴욕 첫 회차(일치)
		{ScheduleID: a.ID, OccurrenceDate: localtime.Date{Year: 2027, Month: 3, Day: 16}}, // 어긋남
		{ScheduleID: b.ID, OccurrenceDate: localtime.Date{Year: 2027, Month: 3, Day: 22}}, // 일치
	}}
	sub := app.NewTimeZoneSubscribers(scheds, comps, fixedClock{now})

	err := sub.OnMemberTimeZoneChanged(context.Background(),
		memberapi.MemberTimeZoneChanged{MemberID: owner, Old: tzSeoul, New: tzNY, At: now})
	if err != nil {
		t.Fatalf("오류: %v", err)
	}
	if want := []string{"lock", "list", "update", "update"}; !slices.Equal(calls, want) {
		t.Errorf("호출 순서 = %v, 기대 %v(잠금 → 완료 기록 → 일정별 저장)", calls, want)
	}
	if scheds.lockOwner != owner || len(scheds.updates) != 2 {
		t.Fatalf("잠금 소유자 %v, 저장 %d건", scheds.lockOwner, len(scheds.updates))
	}
	wantMatched := map[uuid.UUID]int{a.ID: 1, b.ID: 1}
	for i, u := range scheds.updates {
		if u.id != []uuid.UUID{a.ID, b.ID}[i] {
			t.Errorf("저장 순서가 잠근 순서(id 순)와 다르다")
		}
		if u.owner != owner || !u.now.Equal(now) {
			t.Errorf("소유자/시각 = %v/%v", u.owner, u.now)
		}
		d := u.derived
		if d.BaseTimeZone != tzNY || d.OccurrenceCount != 5 || d.MatchedCompletionCount != wantMatched[u.id] ||
			!d.LastEndAt.Equal(time.Date(2027, 4, 6, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("파생 값 = %+v", d)
		}
	}
}

func TestTimeZoneSubscriber_BR06_NoSchedulesSkipsCompletionRead(t *testing.T) {
	var calls []string
	sub := app.NewTimeZoneSubscribers(&tzFakeSchedules{calls: &calls}, &tzFakeCompletions{calls: &calls}, fixedClock{})
	if err := sub.OnMemberTimeZoneChanged(context.Background(), memberapi.MemberTimeZoneChanged{MemberID: uuid.NewV7(), New: tzNY}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []string{"lock"}) {
		t.Errorf("호출 = %v, 기대 [lock]", calls)
	}
}

func TestTimeZoneSubscriber_ADR08_FailuresAreWrappedAndStopProcessing(t *testing.T) {
	owner := uuid.NewV7()
	boom := errors.New("boom")
	cases := []struct {
		name      string
		zone      string
		lockErr   error
		listErr   error
		updateErr error
		wantCalls []string
		wantIs    error
	}{
		{name: "알 수 없는 시간대", zone: "Mars/Olympus", wantCalls: nil},
		{name: "잠금 실패", zone: tzNY, lockErr: boom, wantCalls: []string{"lock"}, wantIs: boom},
		{name: "완료 기록 읽기 실패", zone: tzNY, listErr: boom, wantCalls: []string{"lock", "list"}, wantIs: boom},
		{name: "저장 실패는 첫 건에서 멈춘다", zone: tzNY, updateErr: boom, wantCalls: []string{"lock", "list", "update"}, wantIs: boom},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var calls []string
			scheds := &tzFakeSchedules{
				calls: &calls, lockErr: c.lockErr, updateErr: c.updateErr,
				locked: []domain.Schedule{tzUnitSchedule(t, owner, "A"), tzUnitSchedule(t, owner, "B")},
			}
			comps := &tzFakeCompletions{calls: &calls, err: c.listErr}
			sub := app.NewTimeZoneSubscribers(scheds, comps, fixedClock{})
			err := sub.OnMemberTimeZoneChanged(context.Background(), memberapi.MemberTimeZoneChanged{MemberID: owner, New: c.zone})
			if err == nil {
				t.Fatal("오류가 없다")
			}
			if c.wantIs != nil && !errors.Is(err, c.wantIs) {
				t.Errorf("원인이 감싸지 않았다: %v", err)
			}
			if !slices.Equal(calls, c.wantCalls) {
				t.Errorf("호출 = %v, 기대 %v", calls, c.wantCalls)
			}
		})
	}
}
