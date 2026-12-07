package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
)

func validInput() domain.ScheduleInput {
	return domain.ScheduleInput{
		Title:  "회의",
		Period: domain.PeriodInput{StartDate: "2027-03-01", StartTime: "10:00", EndDate: "2027-03-01", EndTime: "11:00"},
	}
}

func TestNewTitle_BR21_Q85_Length(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string // 기대 제목
		code string // "" 이면 성공
	}{
		{"1자는 허용", "a", "a", ""},
		{"100자는 허용", strings.Repeat("a", 100), strings.Repeat("a", 100), ""},
		{"101자는 거부", strings.Repeat("a", 101), "", domain.CodeLengthOutOfRange},
		{"한글 100자(300바이트)는 코드 포인트 기준으로 허용", strings.Repeat("가", 100), strings.Repeat("가", 100), ""},
		{"한글 101자는 거부", strings.Repeat("가", 101), "", domain.CodeLengthOutOfRange},
		{"이모지 100개는 코드 포인트 100이라 허용", strings.Repeat("😀", 100), strings.Repeat("😀", 100), ""},
		{"이모지 101개는 거부", strings.Repeat("😀", 101), "", domain.CodeLengthOutOfRange},
		{"앞뒤 공백은 제거 후 센다", "  " + strings.Repeat("a", 100) + "  ", strings.Repeat("a", 100), ""},
		{"안쪽 공백은 유지", " a  b ", "a  b", ""},
		{"빈 제목은 REQUIRED", "", "", domain.CodeRequired},
		{"공백만은 REQUIRED", " \t\n ", "", domain.CodeRequired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.NewTitle(tc.in)
			if tc.code == "" {
				if err != nil {
					t.Fatal(err)
				}
				if got.String() != tc.want {
					t.Errorf("제목 = %q", got.String())
				}
				return
			}
			var fe domain.FieldError
			if !errors.As(err, &fe) || fe.Code() != tc.code || fe.Field() != domain.FieldTitle {
				t.Fatalf("err = %v", err)
			}
			if tc.code == domain.CodeLengthOutOfRange {
				p := fe.Params()
				if p["min"] != 1 || p["max"] != 100 {
					t.Errorf("params = %v, want min 1 max 100", p)
				}
			}
		})
	}
}

func TestNewMemo_BR21_Length(t *testing.T) {
	cases := []struct {
		name string
		in   string
		code string
	}{
		{"빈 메모는 허용", "", ""},
		{"1,000자는 허용", strings.Repeat("a", 1000), ""},
		{"1,001자는 거부", strings.Repeat("a", 1001), domain.CodeLengthOutOfRange},
		{"한글 1,000자는 허용", strings.Repeat("가", 1000), ""},
		{"한글 1,001자는 거부", strings.Repeat("가", 1001), domain.CodeLengthOutOfRange},
		{"이모지 1,000개는 허용", strings.Repeat("😀", 1000), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := domain.NewMemo(tc.in)
			if tc.code == "" {
				if err != nil {
					t.Fatal(err)
				}
				if m.String() != tc.in || m.IsEmpty() != (tc.in == "") {
					t.Errorf("memo = %q empty=%v", m.String(), m.IsEmpty())
				}
				return
			}
			var fe domain.FieldError
			if !errors.As(err, &fe) || fe.Code() != tc.code || fe.Field() != domain.FieldMemo {
				t.Fatalf("err = %v", err)
			}
			if p := fe.Params(); p["min"] != 0 || p["max"] != 1000 {
				t.Errorf("params = %v, want min 0 max 1000", p)
			}
		})
	}
	t.Run("메모는 앞뒤 공백을 그대로 둔다", func(t *testing.T) {
		m, err := domain.NewMemo("  x  ")
		if err != nil || m.String() != "  x  " {
			t.Errorf("memo = %q err=%v", m.String(), err)
		}
	})
}

func TestValidateScheduleInput_AC18_Valid(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	cat := uuid.New()

	t.Run("단일 시각 일정", func(t *testing.T) {
		in := validInput()
		in.CategoryID = cat
		in.Memo = "메모"
		v, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if v.Title.String() != "회의" || v.Memo.String() != "메모" || v.CategoryID != cat || v.Recurrence != nil || v.Period.AllDay {
			t.Errorf("v = %+v", v)
		}
	})
	t.Run("종일 반복 일정", func(t *testing.T) {
		in := domain.ScheduleInput{
			Title:      "생일",
			Period:     domain.PeriodInput{StartDate: "2027-03-01", EndDate: "2027-03-01"},
			Recurrence: &domain.RecurrenceInput{Frequency: "YEARLY", EndType: "NONE"},
		}
		v, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if v.Recurrence == nil || v.Recurrence.Frequency != domain.FrequencyYearly || !v.Period.AllDay || v.Period.InputTimeZone != "" {
			t.Errorf("v = %+v", v)
		}
	})
	t.Run("시각 반복 일정은 입력 기준 일시를 가진다(Q-225)", func(t *testing.T) {
		in := validInput()
		in.Recurrence = &domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"MON"}, EndType: "NONE"}
		v, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if v.Period.InputTimeZone != "Asia/Seoul" || v.Period.InputStart.String() != "2027-03-01T10:00" {
			t.Errorf("period = %+v", v.Period)
		}
	})
	t.Run("시간대 없음은 프로그래밍 오류", func(t *testing.T) {
		_, err := domain.ValidateScheduleInput(validInput(), nil, domain.ValidateOptions{})
		if !errors.Is(err, domain.ErrNilLocation) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("NewSchedule은 검증된 값으로 일정을 만든다", func(t *testing.T) {
		in := validInput()
		in.CategoryID = cat
		in.Recurrence = &domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}
		v, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
		id, owner := uuid.New(), uuid.New()
		s := domain.NewSchedule(id, owner, v, now)
		if s.ID != id || s.OwnerID != owner || s.CategoryID != cat || s.Title.String() != "회의" || !s.IsRecurring() {
			t.Errorf("s = %+v", s)
		}
		if !s.CreatedAt.Equal(now) || !s.UpdatedAt.Equal(now) || s.CompletedAt != nil {
			t.Errorf("시각 = %v %v %v", s.CreatedAt, s.UpdatedAt, s.CompletedAt)
		}
		single := domain.NewSchedule(id, owner, domain.ValidatedSchedule{}, now)
		if single.IsRecurring() {
			t.Error("반복 규칙이 없으면 단일 일정")
		}
	})
}

func TestValidateScheduleInput_AC18_AllFieldErrorsAtOnce(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	in := domain.ScheduleInput{
		Title: "  ",
		Memo:  strings.Repeat("a", 1001),
		Period: domain.PeriodInput{
			StartDate: "2027-03-01", StartTime: "10:00", EndDate: "2027-03-01", // 종료 시간 없음
		},
		Recurrence: &domain.RecurrenceInput{Frequency: "HOURLY", Weekdays: []string{"XXX"}, EndType: "COUNT"},
	}
	_, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{})
	wantFieldCodes(t, err, map[string]string{
		domain.FieldTitle:               domain.CodeRequired,
		domain.FieldMemo:                domain.CodeLengthOutOfRange,
		domain.FieldPeriod:              domain.CodeTimePairIncomplete,
		domain.FieldRecurrenceFrequency: domain.CodeFormatInvalid,
		domain.FieldRecurrenceWeekdays:  domain.CodeFormatInvalid,
		domain.FieldRecurrenceEndType:   domain.CodeFormatInvalid,
	})
	// errors.As로 각 오류를 코드별로 찾을 수 있어야 한다(Join이 한 단계로 풀린다).
	for _, e := range flattenErrs(err) {
		var fe domain.FieldError
		if !errors.As(e, &fe) {
			t.Errorf("FieldError가 아님: %v", e)
		}
	}
	if len(flattenErrs(err)) != 6 {
		t.Errorf("오류 수 = %d, want 6", len(flattenErrs(err)))
	}
	// errors.Join 결과는 낱개 오류를 Unwrap() []error로 노출한다(httpx가 errors[]로 만든다).
	j, ok := err.(interface{ Unwrap() []error })
	if !ok || len(j.Unwrap()) != 6 {
		t.Errorf("한 단계로 평평하게 묶여야 한다: %T", err)
	}
}

func TestValidateScheduleInput_AC19_NestedPeriodErrorsFlattened(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	in := domain.ScheduleInput{
		Title:  "",
		Period: domain.PeriodInput{StartDate: "bad", EndDate: "", StartTime: "10:00"},
	}
	_, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{})
	wantFieldCodes(t, err, map[string]string{
		domain.FieldTitle:           domain.CodeRequired,
		domain.FieldPeriodStartDate: domain.CodeFormatInvalid,
		domain.FieldPeriodEndDate:   domain.CodeRequired,
		domain.FieldPeriod:          domain.CodeTimePairIncomplete,
	})
	j, ok := err.(interface{ Unwrap() []error })
	if !ok || len(j.Unwrap()) != 4 {
		t.Errorf("기간 오류가 제목 오류와 같은 단계로 풀려야 한다: %T", err)
	}
}

func TestValidateScheduleInput_SingleErrorIsItself(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	in := validInput()
	in.Title = ""
	_, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{})
	var fe domain.FieldError
	if !errors.As(err, &fe) || fe.Field() != domain.FieldTitle || fe.Code() != domain.CodeRequired {
		t.Fatalf("err = %v", err)
	}
	if _, ok := err.(interface{ Unwrap() []error }); ok {
		t.Error("오류가 하나면 Join으로 감싸지 않는다")
	}
}

func TestValidateScheduleInput_AC22_AC23_PeriodDependentErrors(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	t.Run("AC-22 매일 종일 2일은 겹침", func(t *testing.T) {
		in := domain.ScheduleInput{
			Title:      "x",
			Period:     domain.PeriodInput{StartDate: "2027-03-01", EndDate: "2027-03-02"},
			Recurrence: &domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"},
		}
		_, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{})
		wantFieldCodes(t, err, map[string]string{domain.FieldRecurrence: domain.CodeRecurrenceOccurrencesOverlap})
	})
	t.Run("AC-22 매일 10:00~다음 날 10:00은 허용", func(t *testing.T) {
		in := domain.ScheduleInput{
			Title:      "x",
			Period:     domain.PeriodInput{StartDate: "2027-03-01", StartTime: "10:00", EndDate: "2027-03-02", EndTime: "10:00"},
			Recurrence: &domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"},
		}
		if _, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{}); err != nil {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("AC-23 종료일 < 시작 일자", func(t *testing.T) {
		in := validInput()
		in.Recurrence = &domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: "2027-02-28"}
		_, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{})
		wantFieldCodes(t, err, map[string]string{domain.FieldRecurrenceEndUntilDay: domain.CodeRecurrenceUntilBeforeStart})
	})
	t.Run("Q-28 시작일 요일 미포함", func(t *testing.T) {
		in := validInput() // 월요일
		in.Recurrence = &domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"TUE"}, EndType: "NONE"}
		_, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{})
		wantFieldCodes(t, err, map[string]string{domain.FieldRecurrenceWeekdays: domain.CodeRecurrenceWeekdaysInvalid})
	})
	t.Run("AC-87 뉴욕 단일 02:30~03:15는 START_AFTER_END, 반복이면 허용", func(t *testing.T) {
		ny := mustLoc(t, "America/New_York")
		in := domain.ScheduleInput{
			Title:  "x",
			Period: domain.PeriodInput{StartDate: "2027-03-14", StartTime: "02:30", EndDate: "2027-03-14", EndTime: "03:15"},
		}
		_, err := domain.ValidateScheduleInput(in, ny, domain.ValidateOptions{})
		wantFieldCodes(t, err, map[string]string{domain.FieldPeriod: domain.CodeStartAfterEnd})

		in.Recurrence = &domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}
		if _, err := domain.ValidateScheduleInput(in, ny, domain.ValidateOptions{}); err != nil {
			t.Errorf("반복 회차는 길이를 유지해 허용: %v", err)
		}
	})
	t.Run("기간 오류가 있으면 기간이 필요한 반복 검사는 건너뛰되 값 오류는 보고", func(t *testing.T) {
		in := domain.ScheduleInput{
			Title:      "x",
			Period:     domain.PeriodInput{StartDate: "2027-03-05", EndDate: "2027-03-01"},
			Recurrence: &domain.RecurrenceInput{Frequency: "WEEKLY", EndType: "UNTIL_DATE", UntilDate: "2027-03-02"},
		}
		_, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{})
		wantFieldCodes(t, err, map[string]string{
			domain.FieldPeriod:             domain.CodeStartAfterEnd,
			domain.FieldRecurrenceWeekdays: domain.CodeRecurrenceWeekdaysInvalid,
		})
	})
}

func TestValidateScheduleInput_Q141_ScopeDifference(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	weekdayMiss := validInput() // 2027-03-01 월요일
	weekdayMiss.Recurrence = &domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"TUE"}, EndType: "NONE"}

	overlap := domain.ScheduleInput{
		Title:      "x",
		Period:     domain.PeriodInput{StartDate: "2027-03-01", EndDate: "2027-03-03"},
		Recurrence: &domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"},
	}
	untilBefore := validInput()
	untilBefore.Recurrence = &domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: "2027-02-01"}

	malformed := validInput()
	malformed.Recurrence = &domain.RecurrenceInput{Frequency: "WEEKLY", EndType: "NONE"} // 요일 없음

	cases := []struct {
		name     string
		in       domain.ScheduleInput
		full     map[string]string
		nonPer   map[string]string
		fullOnly bool
	}{
		{"시작일 요일 미포함은 ScopeFull만 거부", weekdayMiss,
			map[string]string{domain.FieldRecurrenceWeekdays: domain.CodeRecurrenceWeekdaysInvalid}, nil, true},
		{"겹침은 ScopeFull만 거부", overlap,
			map[string]string{domain.FieldRecurrence: domain.CodeRecurrenceOccurrencesOverlap}, nil, true},
		{"종료일 < 시작 일자는 두 범위 모두 거부", untilBefore,
			map[string]string{domain.FieldRecurrenceEndUntilDay: domain.CodeRecurrenceUntilBeforeStart},
			map[string]string{domain.FieldRecurrenceEndUntilDay: domain.CodeRecurrenceUntilBeforeStart}, false},
		{"주기·요일 조합 오류는 두 범위 모두 거부", malformed,
			map[string]string{domain.FieldRecurrenceWeekdays: domain.CodeRecurrenceWeekdaysInvalid},
			map[string]string{domain.FieldRecurrenceWeekdays: domain.CodeRecurrenceWeekdaysInvalid}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := domain.ValidateScheduleInput(tc.in, seoul, domain.ValidateOptions{Scope: domain.ScopeFull})
			wantFieldCodes(t, err, tc.full)
			// 영값 옵션은 ScopeFull이다.
			_, err = domain.ValidateScheduleInput(tc.in, seoul, domain.ValidateOptions{})
			wantFieldCodes(t, err, tc.full)
			_, err = domain.ValidateScheduleInput(tc.in, seoul, domain.ValidateOptions{Scope: domain.ScopeNonPeriod})
			wantFieldCodes(t, err, tc.nonPer)
		})
	}

	t.Run("ScopeNonPeriod도 제목·메모·기간 오류는 검사한다", func(t *testing.T) {
		in := weekdayMiss
		in.Title = ""
		_, err := domain.ValidateScheduleInput(in, seoul, domain.ValidateOptions{Scope: domain.ScopeNonPeriod})
		wantFieldCodes(t, err, map[string]string{domain.FieldTitle: domain.CodeRequired})
	})
	t.Run("ScopeNonPeriod에서 통과한 규칙은 그대로 담긴다", func(t *testing.T) {
		v, err := domain.ValidateScheduleInput(weekdayMiss, seoul, domain.ValidateOptions{Scope: domain.ScopeNonPeriod})
		if err != nil {
			t.Fatal(err)
		}
		if v.Recurrence == nil || !v.Recurrence.Weekdays.Has(domain.WeekdayTue) {
			t.Errorf("recurrence = %+v", v.Recurrence)
		}
	})
}
