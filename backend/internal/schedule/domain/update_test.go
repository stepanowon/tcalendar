package domain_test

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// updSchedule은 입력을 검증해 일정으로 만든다(등록과 같은 경로, 시간대 loc의 현지 입력).
func updSchedule(t *testing.T, in domain.ScheduleInput, loc *time.Location) domain.Schedule {
	t.Helper()
	v, err := domain.ValidateScheduleInput(in, loc, domain.ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	s := domain.NewSchedule(uuid.NewV7(), uuid.NewV7(), v, now)
	s.Derived = domain.ComputeDerived(s.Period, s.Recurrence, loc, nil)
	return s
}

func updInput(sd, st, ed, et string, rec *domain.RecurrenceInput) domain.ScheduleInput {
	return domain.ScheduleInput{
		Title: "일정", CategoryID: uuid.NewV7(), Period: domain.PeriodInput{StartDate: sd, StartTime: st, EndDate: ed, EndTime: et}, Recurrence: rec,
	}
}

func weekly(days ...string) *domain.RecurrenceInput {
	return &domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: days, EndType: "NONE"}
}

func weeklyUntil(until string) *domain.RecurrenceInput {
	return &domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"WED"}, EndType: "UNTIL_DATE", UntilDate: until}
}

func daily(until string) *domain.RecurrenceInput {
	if until == "" {
		return &domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}
	}
	return &domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: until}
}

func dd(t *testing.T, s string) localtime.Date {
	t.Helper()
	d, err := localtime.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestPlanScheduleUpdate_Q221_Q141는 기간·반복 규칙 변경 판정과 그에 따른 검증 범위를 확인한다.
func TestPlanScheduleUpdate_Q221_Q141(t *testing.T) {
	for _, zone := range []string{"Asia/Seoul", "America/New_York", "UTC"} {
		loc := mustLoc(t, zone)
		cur := updSchedule(t, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", weekly("WED")), loc)
		allDay := updSchedule(t, updInput("2027-03-03", "", "2027-03-04", "", weeklyUntil("2027-03-24")), loc)
		single := updSchedule(t, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", nil), loc)
		cases := []struct {
			name    string
			cur     domain.Schedule
			in      domain.ScheduleInput
			changed bool
		}{
			{"제목·메모만(같은 기간, 같은 규칙)", cur, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", weekly("WED")), false},
			{"시각만 바꿈", cur, updInput("2027-03-03", "14:00", "2027-03-03", "15:00", weekly("WED")), true},
			{"종료 시각만 바꿈", cur, updInput("2027-03-03", "10:00", "2027-03-03", "12:00", weekly("WED")), true},
			{"요일 변경", cur, updInput("2027-03-04", "10:00", "2027-03-04", "11:00", weekly("THU")), true},
			{"요일 집합 추가", cur, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", weekly("WED", "FRI")), true},
			{"주기 변경", cur, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", daily("")), true},
			{"종료 조건 변경", cur, updInput("2027-03-03", "10:00", "2027-03-03", "11:00",
				&domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"WED"}, EndType: "UNTIL_DATE", UntilDate: "2027-04-01"}), true},
			{"반복 제거", cur, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", nil), true},
			{"반복 추가", single, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", daily("")), true},
			{"단일 일정 같은 기간", single, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", nil), false},
			{"단일 일정 기간 변경", single, updInput("2027-03-04", "10:00", "2027-03-04", "11:00", nil), true},
			{"종일에서 시각으로", allDay, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", weeklyUntil("2027-03-24")), true},
			{"시각에서 종일로", single, updInput("2027-03-03", "", "2027-03-03", "", nil), true},
			{"종일 같은 기간", allDay, updInput("2027-03-03", "", "2027-03-04", "", weeklyUntil("2027-03-24")), false},
			{"종일 종료일 변경", allDay, updInput("2027-03-03", "", "2027-03-05", "", weeklyUntil("2027-03-24")), true},
			{"종일 시작일 변경", allDay, updInput("2027-03-10", "", "2027-03-11", "", weeklyUntil("2027-03-24")), true},
		}
		for _, c := range cases {
			t.Run(zone+"/"+c.name, func(t *testing.T) {
				plan, err := domain.PlanScheduleUpdate(c.in, loc, c.cur)
				if err != nil {
					t.Fatal(err)
				}
				if plan.Changed != c.changed || !plan.Computable {
					t.Errorf("Changed = %v, Computable = %v, want %v, true", plan.Changed, plan.Computable, c.changed)
				}
				if plan.Valid.Title.String() != "일정" {
					t.Errorf("검증된 입력이 없다: %+v", plan.Valid)
				}
			})
		}
	}
}

func TestPlanScheduleUpdate_Q141_WeekdayCheckOnlyWhenChanged(t *testing.T) {
	// 서울 월요일 시작 일정이 뉴욕 일요일 18:00이 된 뒤 같은 기간·규칙으로 저장(제목만 수정)하면 요일 검사를 하지 않는다.
	seoul, ny := mustLoc(t, "Asia/Seoul"), mustLoc(t, "America/New_York")
	cur := updSchedule(t, updInput("2027-01-04", "08:00", "2027-01-04", "09:00", weekly("MON")), seoul)
	cur.Derived = domain.ComputeDerived(cur.Period, cur.Recurrence, ny, nil)

	same := updInput("2027-01-03", "18:00", "2027-01-03", "19:00", weekly("MON"))
	plan, err := domain.PlanScheduleUpdate(same, ny, cur)
	if err != nil || plan.Changed {
		t.Fatalf("제목만 수정: Changed = %v, err = %v", plan.Changed, err)
	}
	moved := updInput("2027-01-03", "17:00", "2027-01-03", "18:00", weekly("MON"))
	plan, err = domain.PlanScheduleUpdate(moved, ny, cur)
	var fe interface{ Code() string }
	if !plan.Changed || !errors.As(err, &fe) || fe.Code() != "RECURRENCE_WEEKDAYS_INVALID" {
		t.Fatalf("기간을 바꾸면 요일 검사를 한다: Changed = %v, err = %v", plan.Changed, err)
	}
	// 제목이 틀리고 기간이 그대로면 제목 오류만 낸다(요일 오류를 더하지 않는다).
	bad := same
	bad.Title = " "
	_, err = domain.PlanScheduleUpdate(bad, ny, cur)
	if codes := collectCodes(err); err == nil || len(codes) != 1 || codes[0] != "REQUIRED" {
		t.Errorf("err = %v, codes = %v, want [REQUIRED]", err, codes)
	}
}

func collectCodes(err error) []string {
	var out []string
	var walk func(error)
	walk = func(e error) {
		if j, ok := e.(interface{ Unwrap() []error }); ok {
			for _, x := range j.Unwrap() {
				walk(x)
			}
			return
		}
		var c interface{ Code() string }
		if errors.As(e, &c) {
			out = append(out, c.Code())
		}
	}
	walk(err)
	return out
}

func TestPlanScheduleUpdate_UncomputableInputIsChangedAndFullyValidated(t *testing.T) {
	loc := mustLoc(t, "Asia/Seoul")
	cur := updSchedule(t, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", weekly("WED")), loc)
	cases := map[string]domain.ScheduleInput{
		"기간 형식 오류":    updInput("2027-3-3", "10:00", "2027-03-03", "11:00", weekly("WED")),
		"시각 하나만":      updInput("2027-03-03", "10:00", "2027-03-03", "", weekly("WED")),
		"반복 요일 조합 오류": updInput("2027-03-03", "10:00", "2027-03-03", "11:00", &domain.RecurrenceInput{Frequency: "DAILY", Weekdays: []string{"MON"}, EndType: "NONE"}),
		"반복 규칙 형식 오류": updInput("2027-03-03", "10:00", "2027-03-03", "11:00", &domain.RecurrenceInput{Frequency: "HOURLY", EndType: "NONE"}),
	}
	for name, in := range cases {
		plan, err := domain.PlanScheduleUpdate(in, loc, cur)
		if err == nil || !plan.Changed || plan.Computable {
			t.Errorf("%s: err = %v, Changed = %v, Computable = %v", name, err, plan.Changed, plan.Computable)
		}
		if clear, single := plan.Cleared(cur, loc, []localtime.Date{dd(t, "2027-03-03")}); clear != nil || single {
			t.Errorf("%s: 해석할 수 없으면 지우지 않는다: %v %v", name, clear, single)
		}
	}
	if _, err := domain.PlanScheduleUpdate(updInput("2027-03-03", "10:00", "2027-03-03", "11:00", nil), nil, cur); !errors.Is(err, domain.ErrNilLocation) {
		t.Errorf("err = %v, want ErrNilLocation", err)
	}
}

// TestUpdatePlanCleared_BR60_AC25_AC86은 수정으로 지워질 기록을 확인한다.
func TestUpdatePlanCleared_BR60_AC25_AC86(t *testing.T) {
	for _, zone := range []string{"Asia/Seoul", "America/New_York"} {
		loc := mustLoc(t, zone)
		cur := updSchedule(t, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", weekly("WED")), loc)
		dates := []localtime.Date{dd(t, "2027-03-03"), dd(t, "2027-03-10")}
		plan := func(in domain.ScheduleInput) domain.UpdatePlan {
			p, err := domain.PlanScheduleUpdate(in, loc, cur)
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		t.Run(zone+"/시각만 바꾸면 없다", func(t *testing.T) {
			clear, single := plan(updInput("2027-03-03", "14:00", "2027-03-03", "15:00", weekly("WED"))).Cleared(cur, loc, dates)
			if len(clear) != 0 || single {
				t.Errorf("clear = %v, single = %v", clear, single)
			}
		})
		t.Run(zone+"/그대로면 없다", func(t *testing.T) {
			clear, single := plan(updInput("2027-03-03", "10:00", "2027-03-03", "11:00", weekly("WED"))).Cleared(cur, loc, []localtime.Date{dd(t, "2027-03-04")})
			if len(clear) != 0 || single {
				t.Errorf("바뀌지 않은 수정은 일치하지 않는 기록도 지우지 않는다(Q-141): %v", clear)
			}
		})
		t.Run(zone+"/목요일로 바꾸면 2건", func(t *testing.T) {
			clear, _ := plan(updInput("2027-03-04", "10:00", "2027-03-04", "11:00", weekly("THU"))).Cleared(cur, loc, dates)
			if len(clear) != 2 || clear[0] != dd(t, "2027-03-03") || clear[1] != dd(t, "2027-03-10") {
				t.Errorf("clear = %v", clear)
			}
		})
		t.Run(zone+"/반복 제거는 모두", func(t *testing.T) {
			clear, single := plan(updInput("2027-03-03", "10:00", "2027-03-03", "11:00", nil)).Cleared(cur, loc, dates)
			if len(clear) != 2 || single {
				t.Errorf("clear = %v, single = %v", clear, single)
			}
		})
		t.Run(zone+"/완료된 단일 일정이 반복이 되면 표시 1건", func(t *testing.T) {
			one := updSchedule(t, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", nil), loc)
			done := time.Date(2027, 3, 3, 1, 0, 0, 0, time.UTC)
			p, err := domain.PlanScheduleUpdate(updInput("2027-03-03", "10:00", "2027-03-03", "11:00", daily("")), loc, one)
			if err != nil {
				t.Fatal(err)
			}
			if clear, single := p.Cleared(one, loc, nil); len(clear) != 0 || single {
				t.Errorf("미완료 단일 일정은 지울 것이 없다: %v %v", clear, single)
			}
			one.CompletedAt = &done
			if clear, single := p.Cleared(one, loc, nil); len(clear) != 0 || !single {
				t.Errorf("clear = %v, single = %v, want 표시 1건", clear, single)
			}
			// 단일 → 단일은 기간이 바뀌어도 표시를 지우지 않는다.
			p, err = domain.PlanScheduleUpdate(updInput("2027-03-05", "10:00", "2027-03-05", "11:00", nil), loc, one)
			if err != nil {
				t.Fatal(err)
			}
			if clear, single := p.Cleared(one, loc, nil); len(clear) != 0 || single {
				t.Errorf("clear = %v, single = %v", clear, single)
			}
		})
	}
}

// TestOccurrenceStartingOn은 회차 시작 일자로 회차를 찾는다(EP-43, Q-141).
func TestOccurrenceStartingOn_EP43_Q141(t *testing.T) {
	for _, zone := range []string{"Asia/Seoul", "America/New_York"} {
		loc := mustLoc(t, zone)
		wed := updSchedule(t, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", weekly("MON", "WED")), loc)
		if o, ok := wed.OccurrenceStartingOn(dd(t, "2027-03-08")); !ok || o.StartDate != dd(t, "2027-03-08") || o.StartAt.IsZero() {
			t.Errorf("%s: 3/8(월) 회차 = %+v, %v", zone, o, ok)
		}
		if _, ok := wed.OccurrenceStartingOn(dd(t, "2027-03-09")); ok {
			t.Errorf("%s: 3/9(화)는 회차가 아니다", zone)
		}
		if _, ok := wed.OccurrenceStartingOn(dd(t, "2027-03-01")); ok {
			t.Errorf("%s: 첫 회차 이전은 회차가 아니다", zone)
		}
		// 첫 회차는 요일 집합과 무관하게 회차다(Q-141).
		sun := updSchedule(t, updInput("2027-03-07", "10:00", "2027-03-07", "11:00", weekly("MON", "SUN")), loc)
		sun.Recurrence.Weekdays = domain.NewWeekdaySet(domain.Weekday("MON"))
		if _, ok := sun.OccurrenceStartingOn(dd(t, "2027-03-07")); !ok {
			t.Errorf("%s: 첫 회차는 항상 회차다", zone)
		}
		allDay := updSchedule(t, updInput("2027-03-03", "", "2027-03-04", "", weeklyUntil("2027-03-24")), loc)
		if o, ok := allDay.OccurrenceStartingOn(dd(t, "2027-03-10")); !ok || !o.AllDay || o.EndDateAllDay != dd(t, "2027-03-11") {
			t.Errorf("%s: 종일 회차 = %+v, %v", zone, o, ok)
		}
		if _, ok := allDay.OccurrenceStartingOn(dd(t, "2027-03-31")); ok {
			t.Errorf("%s: 종료일 뒤는 회차가 아니다", zone)
		}
		one := updSchedule(t, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", nil), loc)
		if _, ok := one.OccurrenceStartingOn(dd(t, "2027-03-03")); ok {
			t.Errorf("%s: 단일 일정은 회차 조회 대상이 아니다", zone)
		}
	}
}

func TestCompletionDeletionConfirmationRequiredError_Q139(t *testing.T) {
	err := domain.NewCompletionDeletionConfirmationRequiredError(3)
	if err.ClearedCompletionCount() != 3 || err.Code() != "COMPLETION_DELETION_CONFIRMATION_REQUIRED" || err.Kind() != domain.KindConflict || err.Error() == "" {
		t.Errorf("err = %+v", err)
	}
	if ext := err.ProblemExtensions(); ext["clearedCompletionCount"] != 3 || len(ext) != 1 {
		t.Errorf("확장 = %v", ext)
	}
	if !errors.Is(err, domain.ErrCompletionDeletionConfirmationRequired) || errors.Is(domain.ErrScheduleNotFound, domain.ErrCompletionDeletionConfirmationRequired) {
		t.Error("errors.Is 판별이 틀렸다")
	}
	nf, ok := domain.ErrScheduleNotFound.(interface {
		Code() string
		Kind() string
	})
	if !ok || nf.Code() != "SCHEDULE_NOT_FOUND" || nf.Kind() != domain.KindNotFound {
		t.Errorf("ErrScheduleNotFound = %v", domain.ErrScheduleNotFound)
	}
}
