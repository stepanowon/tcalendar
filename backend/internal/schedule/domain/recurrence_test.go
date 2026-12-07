package domain_test

import (
	"errors"
	"testing"
	"time"
	_ "time/tzdata"

	"tcalendar/backend/internal/schedule/domain"
)

// recPeriod는 반복 일정용 기간을 만든다(recurring = true). 시간이 비면 종일이다.
func recPeriod(t *testing.T, loc *time.Location, sd, st, ed, et string) domain.SchedulePeriod {
	t.Helper()
	p, err := domain.NewSchedulePeriod(domain.PeriodInput{StartDate: sd, StartTime: st, EndDate: ed, EndTime: et}, loc, true)
	if err != nil {
		t.Fatalf("기간: %v", err)
	}
	return p
}

func TestNewRecurrenceRule_AC22_BR28_Overlap(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	mon := []string{"MON"}
	cases := []struct {
		name         string
		sd, st       string
		ed, et       string
		freq         string
		weekdays     []string
		wantOverlap  bool
		wantPeriodOK bool
	}{
		// 매일
		{"AC-22 매일 03-01~03-02 종일은 겹침", "2027-03-01", "", "2027-03-02", "", "DAILY", nil, true, true},
		{"매일 같은 날 종일은 허용", "2027-03-01", "", "2027-03-01", "", "DAILY", nil, false, true},
		{"AC-22 매일 03-01 10:00~03-02 10:00은 맞닿음이라 허용", "2027-03-01", "10:00", "2027-03-02", "10:00", "DAILY", nil, false, true},
		{"AC-22 매일 03-01 10:00~03-02 10:01은 겹침", "2027-03-01", "10:00", "2027-03-02", "10:01", "DAILY", nil, true, true},
		{"매일 하루 안 시각은 허용", "2027-03-01", "10:00", "2027-03-01", "23:59", "DAILY", nil, false, true},
		// 매주 요일 하나
		{"매주(월) 종일 7일(03-01~03-07)은 허용", "2027-03-01", "", "2027-03-07", "", "WEEKLY", mon, false, true},
		{"매주(월) 종일 8일(03-01~03-08)은 겹침", "2027-03-01", "", "2027-03-08", "", "WEEKLY", mon, true, true},
		{"매주(월) 8일짜리 시각(03-01 10:00~03-09 10:00)은 겹침", "2027-03-01", "10:00", "2027-03-09", "10:00", "WEEKLY", mon, true, true},
		{"매주(월) 7일 맞닿음(03-01 10:00~03-08 10:00)은 허용", "2027-03-01", "10:00", "2027-03-08", "10:00", "WEEKLY", mon, false, true},
		// 매주 여러 요일: 월·목은 가장 짧은 간격이 3일
		{"매주(월·목) 종일 3일은 허용", "2027-03-01", "", "2027-03-03", "", "WEEKLY", []string{"MON", "THU"}, false, true},
		{"매주(월·목) 종일 4일은 겹침", "2027-03-01", "", "2027-03-04", "", "WEEKLY", []string{"MON", "THU"}, true, true},
		// 월요일 + 일요일은 간격 1일(일 -> 월)
		{"매주(일·월) 종일 2일은 겹침", "2027-03-01", "", "2027-03-02", "", "WEEKLY", []string{"SUN", "MON"}, true, true},
		{"매주(월~일 전부) 종일 하루는 허용", "2027-03-01", "", "2027-03-01", "", "WEEKLY", []string{"SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"}, false, true},
		// 매월: 가장 짧은 간격 28일(비윤년 2월 1일 -> 3월 1일)
		{"매월 종일 28일(03-01~03-28)은 허용", "2027-03-01", "", "2027-03-28", "", "MONTHLY", nil, false, true},
		{"매월 종일 29일(03-01~03-29)은 겹침", "2027-03-01", "", "2027-03-29", "", "MONTHLY", nil, true, true},
		{"매월 시각 28일 맞닿음(03-01 10:00~03-29 10:00)은 허용", "2027-03-01", "10:00", "2027-03-29", "10:00", "MONTHLY", nil, false, true},
		{"매월 시각 28일 + 1분은 겹침", "2027-03-01", "10:00", "2027-03-29", "10:01", "MONTHLY", nil, true, true},
		// 매년: 가장 짧은 간격 365일
		{"매년 종일 365일(2027-01-01~12-31)은 허용", "2027-01-01", "", "2027-12-31", "", "YEARLY", nil, false, true},
		{"매년 종일 366일(2027-01-01~2028-01-01)은 겹침", "2027-01-01", "", "2028-01-01", "", "YEARLY", nil, true, true},
		{"매년 시각 365일 맞닿음은 허용", "2027-01-01", "10:00", "2028-01-01", "10:00", "YEARLY", nil, false, true},
		{"매년 시각 365일 + 1분은 겹침", "2027-01-01", "10:00", "2028-01-01", "10:01", "YEARLY", nil, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := recPeriod(t, seoul, tc.sd, tc.st, tc.ed, tc.et)
			_, err := domain.NewRecurrenceRule(domain.RecurrenceInput{Frequency: tc.freq, Weekdays: tc.weekdays, EndType: "NONE"}, p)
			if tc.wantOverlap {
				wantFieldCodes(t, err, map[string]string{domain.FieldRecurrence: domain.CodeRecurrenceOccurrencesOverlap})
				return
			}
			if err != nil {
				t.Fatalf("허용되어야 한다: %v", err)
			}
		})
	}
}

func TestNewRecurrenceRule_Q111_OverlapUsesRuleLocalTimeNotDST(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	// 매일 02:30 ~ 다음 날 02:30은 현지 시각 24시간이라 허용이다(전환일 절대 시간 길이는 보지 않는다).
	p := recPeriod(t, ny, "2027-03-13", "02:30", "2027-03-14", "02:30")
	if _, err := domain.NewRecurrenceRule(domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}, p); err != nil {
		t.Errorf("현지 24시간은 허용: %v", err)
	}
	// 전환일 회차 02:30 ~ 04:00이 03:30 ~ 05:00으로 밀려도 BR-28 위반이 아니다.
	p = recPeriod(t, ny, "2027-03-14", "02:30", "2027-03-14", "04:00")
	if _, err := domain.NewRecurrenceRule(domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}, p); err != nil {
		t.Errorf("DST로 밀린 회차는 겹침이 아니다: %v", err)
	}
	// 가을 전환일(25시간)에도 현지 24시간 회차는 허용이다.
	p = recPeriod(t, ny, "2027-11-07", "00:00", "2027-11-08", "00:00")
	if _, err := domain.NewRecurrenceRule(domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}, p); err != nil {
		t.Errorf("가을 전환일: %v", err)
	}
}

func TestNewRecurrenceRule_AC23_Q70_UntilBeforeStart(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	// 2027-03-10 수요일 기준
	allDay := recPeriod(t, seoul, "2027-03-10", "", "2027-03-10", "")
	timed := recPeriod(t, seoul, "2027-03-10", "10:00", "2027-03-10", "11:00")
	cases := []struct {
		name  string
		p     domain.SchedulePeriod
		until string
		ok    bool
	}{
		{"AC-23 종일 종료일 < 시작 일자", allDay, "2027-03-09", false},
		{"AC-23 시각 종료일 < 시작 일자", timed, "2027-03-09", false},
		{"종일 종료일 = 시작 일자는 허용", allDay, "2027-03-10", true},
		{"시각 종료일 = 시작 일자는 허용(시작 일자 기준 Q-48)", timed, "2027-03-10", true},
		{"종료일 > 시작 일자는 허용", timed, "2027-03-11", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, err := domain.NewRecurrenceRule(domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: tc.until}, tc.p)
			if tc.ok {
				if err != nil {
					t.Fatal(err)
				}
				if r.End.Type != domain.EndUntilDate || r.End.UntilDate.String() != tc.until {
					t.Errorf("End = %+v", r.End)
				}
				return
			}
			wantFieldCodes(t, err, map[string]string{domain.FieldRecurrenceEndUntilDay: domain.CodeRecurrenceUntilBeforeStart})
		})
	}

	t.Run("여러 날 일정은 종료 일자가 아니라 시작 일자와 비교", func(t *testing.T) {
		p := recPeriod(t, seoul, "2027-03-10", "", "2027-03-12", "")
		if _, err := domain.NewRecurrenceRule(domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"WED"}, EndType: "UNTIL_DATE", UntilDate: "2027-03-11"}, p); err != nil {
			t.Errorf("종료일 03-11 >= 시작 03-10 이므로 허용: %v", err)
		}
	})
	t.Run("시각 반복은 입력 시작 일자와 비교(UTC 일자가 아님)", func(t *testing.T) {
		// 서울 03-10 07:00은 UTC 03-09 22:00이다.
		p := recPeriod(t, seoul, "2027-03-10", "07:00", "2027-03-10", "08:00")
		if _, err := domain.NewRecurrenceRule(domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: "2027-03-10"}, p); err != nil {
			t.Errorf("현지 시작 일자와 같으므로 허용: %v", err)
		}
	})
}

func TestNewRecurrenceRule_BR28_Q28_Q88_WeekdaysAndValues(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	// 2027-03-01은 월요일
	p := recPeriod(t, seoul, "2027-03-01", "", "2027-03-01", "")
	cases := []struct {
		name string
		in   domain.RecurrenceInput
		want map[string]string
	}{
		{"WEEKLY 시작일 요일 포함은 허용", domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"MON", "FRI"}, EndType: "NONE"}, nil},
		{"WEEKLY 요일 중복은 하나로", domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"MON", "MON"}, EndType: "NONE"}, nil},
		{"WEEKLY 요일 없음", domain.RecurrenceInput{Frequency: "WEEKLY", EndType: "NONE"},
			map[string]string{domain.FieldRecurrenceWeekdays: domain.CodeRecurrenceWeekdaysInvalid}},
		{"WEEKLY 빈 배열", domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{}, EndType: "NONE"},
			map[string]string{domain.FieldRecurrenceWeekdays: domain.CodeRecurrenceWeekdaysInvalid}},
		{"Q-28 WEEKLY 시작일(월) 요일 미포함", domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"TUE", "WED"}, EndType: "NONE"},
			map[string]string{domain.FieldRecurrenceWeekdays: domain.CodeRecurrenceWeekdaysInvalid}},
		{"DAILY에 요일 있음", domain.RecurrenceInput{Frequency: "DAILY", Weekdays: []string{"MON"}, EndType: "NONE"},
			map[string]string{domain.FieldRecurrenceWeekdays: domain.CodeRecurrenceWeekdaysInvalid}},
		{"MONTHLY에 요일 있음", domain.RecurrenceInput{Frequency: "MONTHLY", Weekdays: []string{"MON"}, EndType: "NONE"},
			map[string]string{domain.FieldRecurrenceWeekdays: domain.CodeRecurrenceWeekdaysInvalid}},
		{"YEARLY에 요일 있음", domain.RecurrenceInput{Frequency: "YEARLY", Weekdays: []string{"MON"}, EndType: "NONE"},
			map[string]string{domain.FieldRecurrenceWeekdays: domain.CodeRecurrenceWeekdaysInvalid}},
		{"주기 없음", domain.RecurrenceInput{EndType: "NONE"},
			map[string]string{domain.FieldRecurrenceFrequency: domain.CodeRequired}},
		{"잘못된 주기(소문자)", domain.RecurrenceInput{Frequency: "daily", EndType: "NONE"},
			map[string]string{domain.FieldRecurrenceFrequency: domain.CodeFormatInvalid}},
		{"잘못된 주기(HOURLY)", domain.RecurrenceInput{Frequency: "HOURLY", EndType: "NONE"},
			map[string]string{domain.FieldRecurrenceFrequency: domain.CodeFormatInvalid}},
		{"잘못된 요일 값", domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"MON", "FUNDAY"}, EndType: "NONE"},
			map[string]string{domain.FieldRecurrenceWeekdays: domain.CodeFormatInvalid}},
		{"종료 조건 없음", domain.RecurrenceInput{Frequency: "DAILY"},
			map[string]string{domain.FieldRecurrenceEndType: domain.CodeRequired}},
		{"잘못된 종료 조건", domain.RecurrenceInput{Frequency: "DAILY", EndType: "COUNT"},
			map[string]string{domain.FieldRecurrenceEndType: domain.CodeFormatInvalid}},
		{"NONE인데 종료일 있음", domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE", UntilDate: "2027-04-01"},
			map[string]string{domain.FieldRecurrenceEndUntilDay: domain.CodeFormatInvalid}},
		{"UNTIL_DATE인데 종료일 없음", domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE"},
			map[string]string{domain.FieldRecurrenceEndUntilDay: domain.CodeRequired}},
		{"UNTIL_DATE 종료일 형식 오류", domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: "2027-02-30"},
			map[string]string{domain.FieldRecurrenceEndUntilDay: domain.CodeFormatInvalid}},
		{"여러 오류가 한 번에", domain.RecurrenceInput{Frequency: "XX", Weekdays: []string{"ZZZ"}, EndType: "UNTIL_DATE"},
			map[string]string{
				domain.FieldRecurrenceFrequency:   domain.CodeFormatInvalid,
				domain.FieldRecurrenceWeekdays:    domain.CodeFormatInvalid,
				domain.FieldRecurrenceEndUntilDay: domain.CodeRequired,
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := domain.NewRecurrenceRule(tc.in, p)
			wantFieldCodes(t, err, tc.want)
		})
	}

	t.Run("검증된 규칙의 값", func(t *testing.T) {
		r, err := domain.NewRecurrenceRule(domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"FRI", "MON"}, EndType: "NONE"}, p)
		if err != nil {
			t.Fatal(err)
		}
		if r.Frequency != domain.FrequencyWeekly || r.End.Type != domain.EndNone || r.Weekdays.Len() != 2 {
			t.Errorf("rule = %+v", r)
		}
		if !r.Weekdays.Has(domain.WeekdayMon) || !r.Weekdays.Has(domain.WeekdayFri) || r.Weekdays.Has(domain.WeekdayTue) {
			t.Errorf("weekdays = %v", r.Weekdays.Weekdays())
		}
	})
	t.Run("시작일 요일 위반과 겹침이 함께 보고된다", func(t *testing.T) {
		long := recPeriod(t, seoul, "2027-03-01", "", "2027-03-09", "")
		_, err := domain.NewRecurrenceRule(domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"TUE"}, EndType: "UNTIL_DATE", UntilDate: "2027-02-01"}, long)
		wantFieldCodes(t, err, map[string]string{
			domain.FieldRecurrenceEndUntilDay: domain.CodeRecurrenceUntilBeforeStart,
			domain.FieldRecurrenceWeekdays:    domain.CodeRecurrenceWeekdaysInvalid,
			domain.FieldRecurrence:            domain.CodeRecurrenceOccurrencesOverlap,
		})
	})
}

func TestWeekdaySet_BR28_BitsAndHelpers(t *testing.T) {
	// 데이터 모델 5.3절: 일 1, 월 2, 화 4, 수 8, 목 16, 금 32, 토 64
	want := map[domain.Weekday]int{
		domain.WeekdaySun: 1, domain.WeekdayMon: 2, domain.WeekdayTue: 4, domain.WeekdayWed: 8,
		domain.WeekdayThu: 16, domain.WeekdayFri: 32, domain.WeekdaySat: 64,
	}
	for w, bits := range want {
		if got := domain.NewWeekdaySet(w).Bits(); got != bits {
			t.Errorf("%s bits = %d, want %d", w, got, bits)
		}
		parsed, ok := domain.ParseWeekday(string(w))
		if !ok || parsed != w {
			t.Errorf("ParseWeekday(%s) = %v %v", w, parsed, ok)
		}
	}
	if _, ok := domain.ParseWeekday("mon"); ok {
		t.Error("소문자는 알 수 없는 값")
	}
	for i, w := range []time.Weekday{time.Sunday, time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday} {
		set := domain.NewWeekdaySet(domain.WeekdayOf(w))
		if set.Bits() != 1<<i || !set.HasTime(w) {
			t.Errorf("WeekdayOf(%v): bits=%d", w, set.Bits())
		}
		if set.HasTime((w + 1) % 7) {
			t.Errorf("다른 요일이 포함됨: %v", w)
		}
	}
	s := domain.WeekdaySetFromBits(0xFF)
	if s.Bits() != 0x7F || s.Len() != 7 {
		t.Errorf("범위 밖 비트는 버린다: bits=%d len=%d", s.Bits(), s.Len())
	}
	if got := domain.NewWeekdaySet(domain.WeekdayFri, domain.WeekdayMon, "BAD").Weekdays(); len(got) != 2 || got[0] != domain.WeekdayMon || got[1] != domain.WeekdayFri {
		t.Errorf("Weekdays = %v", got)
	}
	empty := domain.NewWeekdaySet()
	if got := empty.Weekdays(); got == nil || len(got) != 0 {
		t.Errorf("빈 집합은 빈 슬라이스(null 아님): %#v", got)
	}
	if empty.Has("BAD") || domain.NewWeekdaySet(domain.WeekdayMon).Has("BAD") {
		t.Error("모르는 요일은 포함되지 않는다")
	}
	if domain.Frequency("").Valid() || !domain.FrequencyYearly.Valid() {
		t.Error("Frequency.Valid")
	}
}

func TestNewRecurrenceRule_Q141_ErrorsAreFieldErrors(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	p := recPeriod(t, seoul, "2027-03-01", "", "2027-03-02", "")
	_, err := domain.NewRecurrenceRule(domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}, p)
	var fe domain.FieldError
	if !errors.As(err, &fe) || fe.Code() != domain.CodeRecurrenceOccurrencesOverlap || fe.Field() != "recurrence" || fe.Kind() != domain.KindValidation {
		t.Errorf("err = %v", err)
	}
}
