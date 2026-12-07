package domain_test

import (
	"errors"
	"testing"
	"time"
	_ "time/tzdata"

	"tcalendar/backend/internal/schedule/domain"
)

// mustLoc은 시간대를 읽는다.
func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("시간대 %s: %v", name, err)
	}
	return loc
}

// flattenErrs는 errors.Join으로 묶인 오류를 낱개 오류로 푼다.
func flattenErrs(err error) []error {
	if err == nil {
		return nil
	}
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		var out []error
		for _, e := range j.Unwrap() {
			out = append(out, flattenErrs(e)...)
		}
		return out
	}
	return []error{err}
}

// fieldErrsOf는 오류를 필드 오류 목록으로 푼다. 필드 오류가 아닌 항목이 있으면 시험을 실패시킨다.
func fieldErrsOf(t *testing.T, err error) []domain.FieldError {
	t.Helper()
	var out []domain.FieldError
	for _, e := range flattenErrs(err) {
		var fe domain.FieldError
		if !errors.As(e, &fe) {
			t.Fatalf("필드 오류가 아닌 오류: %v", e)
		}
		if fe.Kind() != domain.KindValidation {
			t.Errorf("Kind = %q, want validation", fe.Kind())
		}
		out = append(out, fe)
	}
	return out
}

// wantFieldCodes는 오류가 정확히 "필드 -> 코드" 집합인지 확인한다. want가 비어 있으면 오류 없음이다.
func wantFieldCodes(t *testing.T, err error, want map[string]string) {
	t.Helper()
	if len(want) == 0 {
		if err != nil {
			t.Fatalf("오류가 없어야 한다: %v", err)
		}
		return
	}
	if err == nil {
		t.Fatalf("오류가 있어야 한다: %v", want)
	}
	got := map[string]string{}
	for _, fe := range fieldErrsOf(t, err) {
		if prev, dup := got[fe.Field()]; dup {
			t.Errorf("필드 %s 오류 중복: %s, %s", fe.Field(), prev, fe.Code())
		}
		got[fe.Field()] = fe.Code()
	}
	if len(got) != len(want) {
		t.Errorf("오류 = %v, want %v", got, want)
		return
	}
	for f, c := range want {
		if got[f] != c {
			t.Errorf("오류 = %v, want %v", got, want)
			return
		}
	}
}

func TestNewSchedulePeriod_AC19_BR22_TimePairAndOrder(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	cases := []struct {
		name string
		in   domain.PeriodInput
		want map[string]string
	}{
		{"시작 시간만 있으면 TIME_PAIR_INCOMPLETE",
			domain.PeriodInput{StartDate: "2027-03-01", StartTime: "10:00", EndDate: "2027-03-01"},
			map[string]string{domain.FieldPeriod: domain.CodeTimePairIncomplete}},
		{"종료 시간만 있어도 TIME_PAIR_INCOMPLETE",
			domain.PeriodInput{StartDate: "2027-03-01", EndDate: "2027-03-01", EndTime: "11:00"},
			map[string]string{domain.FieldPeriod: domain.CodeTimePairIncomplete}},
		{"시작 일자 > 종료 일자(종일) START_AFTER_END",
			domain.PeriodInput{StartDate: "2027-03-02", EndDate: "2027-03-01"},
			map[string]string{domain.FieldPeriod: domain.CodeStartAfterEnd}},
		{"시작 일자 > 종료 일자(시각) START_AFTER_END",
			domain.PeriodInput{StartDate: "2027-03-02", StartTime: "10:00", EndDate: "2027-03-01", EndTime: "11:00"},
			map[string]string{domain.FieldPeriod: domain.CodeStartAfterEnd}},
		{"같은 날 시작 시각 > 종료 시각 START_AFTER_END",
			domain.PeriodInput{StartDate: "2027-03-01", StartTime: "11:00", EndDate: "2027-03-01", EndTime: "10:59"},
			map[string]string{domain.FieldPeriod: domain.CodeStartAfterEnd}},
		{"시작 일자 누락",
			domain.PeriodInput{EndDate: "2027-03-01"},
			map[string]string{domain.FieldPeriodStartDate: domain.CodeRequired}},
		{"종료 일자 누락",
			domain.PeriodInput{StartDate: "2027-03-01"},
			map[string]string{domain.FieldPeriodEndDate: domain.CodeRequired}},
		{"날짜 형식 오류",
			domain.PeriodInput{StartDate: "2027-13-01", EndDate: "2027/03/01"},
			map[string]string{domain.FieldPeriodStartDate: domain.CodeFormatInvalid, domain.FieldPeriodEndDate: domain.CodeFormatInvalid}},
		{"시각 형식 오류는 필드별로",
			domain.PeriodInput{StartDate: "2027-03-01", StartTime: "25:00", EndDate: "2027-03-01", EndTime: "9am"},
			map[string]string{domain.FieldPeriodStartTime: domain.CodeFormatInvalid, domain.FieldPeriodEndTime: domain.CodeFormatInvalid}},
		{"시각 형식 오류와 짝 불완전이 함께",
			domain.PeriodInput{StartDate: "2027-03-01", StartTime: "25:00", EndDate: "2027-03-01"},
			map[string]string{domain.FieldPeriodStartTime: domain.CodeFormatInvalid, domain.FieldPeriod: domain.CodeTimePairIncomplete}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, recurring := range []bool{false, true} {
				_, err := domain.NewSchedulePeriod(tc.in, seoul, recurring)
				wantFieldCodes(t, err, tc.want)
			}
		})
	}
}

func TestNewSchedulePeriod_AC19_BR22_AllDayAndTimed(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")

	t.Run("시간 없는 같은 날은 종일", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(domain.PeriodInput{StartDate: "2027-03-01", EndDate: "2027-03-01"}, seoul, false)
		if err != nil {
			t.Fatal(err)
		}
		if !p.AllDay || p.StartDate.String() != "2027-03-01" || p.EndDate.String() != "2027-03-01" {
			t.Errorf("period = %+v", p)
		}
		if !p.StartAt.IsZero() || !p.EndAt.IsZero() {
			t.Errorf("종일은 절대 시각이 없다: %v %v", p.StartAt, p.EndAt)
		}
	})
	t.Run("여러 날 종일", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(domain.PeriodInput{StartDate: "2027-03-01", EndDate: "2027-03-05"}, seoul, true)
		if err != nil {
			t.Fatal(err)
		}
		if !p.AllDay || p.EndDate.String() != "2027-03-05" {
			t.Errorf("period = %+v", p)
		}
		if p.InputTimeZone != "" {
			t.Errorf("종일 반복은 입력 기준 일시가 없다: %q", p.InputTimeZone)
		}
	})
	t.Run("같은 날 시각 쌍(서울)", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(domain.PeriodInput{StartDate: "2027-03-01", StartTime: "07:00", EndDate: "2027-03-01", EndTime: "08:00"}, seoul, false)
		if err != nil {
			t.Fatal(err)
		}
		if p.AllDay {
			t.Error("시각 일정은 종일이 아니다")
		}
		wantStart := time.Date(2027, 2, 28, 22, 0, 0, 0, time.UTC)
		if !p.StartAt.Equal(wantStart) || !p.EndAt.Equal(wantStart.Add(time.Hour)) {
			t.Errorf("StartAt=%v EndAt=%v", p.StartAt, p.EndAt)
		}
		if p.Shift != 0 || p.EndShift != 0 {
			t.Errorf("서울은 밀림이 없다: %v %v", p.Shift, p.EndShift)
		}
		if p.InputTimeZone != "" {
			t.Errorf("단일 일정은 입력 기준 일시가 없다: %q", p.InputTimeZone)
		}
	})
	t.Run("길이 0 허용(시작 = 종료)", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(domain.PeriodInput{StartDate: "2027-03-01", StartTime: "07:00", EndDate: "2027-03-01", EndTime: "07:00"}, seoul, false)
		if err != nil {
			t.Fatal(err)
		}
		if !p.StartAt.Equal(p.EndAt) {
			t.Errorf("StartAt=%v EndAt=%v", p.StartAt, p.EndAt)
		}
	})
	t.Run("여러 날 시각 일정", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(domain.PeriodInput{StartDate: "2027-03-01", StartTime: "23:00", EndDate: "2027-03-03", EndTime: "01:00"}, seoul, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.EndAt.Sub(p.StartAt); got != 26*time.Hour {
			t.Errorf("길이 = %v", got)
		}
	})
	t.Run("시각 반복은 입력 기준 일시를 기억(Q-225)", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(domain.PeriodInput{StartDate: "2027-01-04", StartTime: "08:00", EndDate: "2027-01-04", EndTime: "09:30"}, seoul, true)
		if err != nil {
			t.Fatal(err)
		}
		if p.InputStart.String() != "2027-01-04T08:00" || p.InputEnd.String() != "2027-01-04T09:30" || p.InputTimeZone != "Asia/Seoul" {
			t.Errorf("입력 기준 = %v %v %q", p.InputStart, p.InputEnd, p.InputTimeZone)
		}
	})
	t.Run("시간대 없음은 프로그래밍 오류", func(t *testing.T) {
		_, err := domain.NewSchedulePeriod(domain.PeriodInput{StartDate: "2027-03-01", EndDate: "2027-03-01"}, nil, false)
		if !errors.Is(err, domain.ErrNilLocation) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestNewSchedulePeriod_AC87_Q111_BR61_DST(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	in := func(sd, st, ed, et string) domain.PeriodInput {
		return domain.PeriodInput{StartDate: sd, StartTime: st, EndDate: ed, EndTime: et}
	}

	t.Run("뉴욕 02:30~03:15 단일은 START_AFTER_END(정한 시작 03:30)", func(t *testing.T) {
		_, err := domain.NewSchedulePeriod(in("2027-03-14", "02:30", "2027-03-14", "03:15"), ny, false)
		wantFieldCodes(t, err, map[string]string{domain.FieldPeriod: domain.CodeStartAfterEnd})
		fe := fieldErrsOf(t, err)[0]
		params := fe.Params()
		if params["resolvedStart"] != "2027-03-14T03:30:00-04:00" || params["resolvedEnd"] != "2027-03-14T03:15:00-04:00" {
			t.Errorf("params = %v", params)
		}
	})
	t.Run("뉴욕 02:30~03:30 단일은 길이 0으로 허용", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(in("2027-03-14", "02:30", "2027-03-14", "03:30"), ny, false)
		if err != nil {
			t.Fatal(err)
		}
		want := time.Date(2027, 3, 14, 7, 30, 0, 0, time.UTC)
		if !p.StartAt.Equal(want) || !p.EndAt.Equal(want) {
			t.Errorf("StartAt=%v EndAt=%v, want %v", p.StartAt, p.EndAt, want)
		}
		if p.Shift != time.Hour {
			t.Errorf("Shift = %v, want 1h", p.Shift)
		}
		if p.EndShift != 0 {
			t.Errorf("EndShift = %v, want 0", p.EndShift)
		}
	})
	t.Run("뉴욕 02:30~04:00 단일은 시작만 03:30으로 밀려 길이 30분", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(in("2027-03-14", "02:30", "2027-03-14", "04:00"), ny, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.EndAt.Sub(p.StartAt); got != 30*time.Minute {
			t.Errorf("길이 = %v", got)
		}
	})
	t.Run("종료가 없는 시각이면 종료도 뒤로 정한다(EndShift)", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(in("2027-03-13", "10:00", "2027-03-14", "02:30"), ny, false)
		if err != nil {
			t.Fatal(err)
		}
		if p.EndShift != time.Hour || p.Shift != 0 {
			t.Errorf("Shift=%v EndShift=%v", p.Shift, p.EndShift)
		}
		if want := time.Date(2027, 3, 14, 7, 30, 0, 0, time.UTC); !p.EndAt.Equal(want) {
			t.Errorf("EndAt = %v, want %v", p.EndAt, want)
		}
	})
	t.Run("가을 01:30은 두 번 있는 시각이라 앞 오프셋(-04:00)", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(in("2027-11-07", "01:30", "2027-11-07", "03:00"), ny, false)
		if err != nil {
			t.Fatal(err)
		}
		if want := time.Date(2027, 11, 7, 5, 30, 0, 0, time.UTC); !p.StartAt.Equal(want) {
			t.Errorf("StartAt = %v, want %v", p.StartAt, want)
		}
		if p.Shift != 0 {
			t.Errorf("Shift = %v", p.Shift)
		}
		// 03:00 EST = 08:00Z. 절대 길이는 2시간 30분이다.
		if got := p.EndAt.Sub(p.StartAt); got != 150*time.Minute {
			t.Errorf("길이 = %v", got)
		}
	})
	t.Run("가을 01:30~01:45 단일은 앞 오프셋 둘 다", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(in("2027-11-07", "01:30", "2027-11-07", "01:45"), ny, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.EndAt.Sub(p.StartAt); got != 15*time.Minute {
			t.Errorf("길이 = %v", got)
		}
	})
	t.Run("종일은 DST 영향을 받지 않는다", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(domain.PeriodInput{StartDate: "2027-03-14", EndDate: "2027-03-14"}, ny, false)
		if err != nil {
			t.Fatal(err)
		}
		if !p.AllDay || p.Shift != 0 {
			t.Errorf("period = %+v", p)
		}
	})
}

func TestNewSchedulePeriod_AC79_Q111_RecurringOccurrenceShift(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	in := func(st, et string) domain.PeriodInput {
		return domain.PeriodInput{StartDate: "2027-03-14", StartTime: st, EndDate: "2027-03-14", EndTime: et}
	}

	t.Run("반복 02:30~04:00은 종료도 같은 폭만큼 밀어 03:30~05:00", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(in("02:30", "04:00"), ny, true)
		if err != nil {
			t.Fatal(err)
		}
		wantS := time.Date(2027, 3, 14, 7, 30, 0, 0, time.UTC)
		wantE := time.Date(2027, 3, 14, 9, 0, 0, 0, time.UTC)
		if !p.StartAt.Equal(wantS) || !p.EndAt.Equal(wantE) {
			t.Errorf("StartAt=%v EndAt=%v", p.StartAt, p.EndAt)
		}
		if p.Shift != time.Hour {
			t.Errorf("Shift = %v", p.Shift)
		}
		if p.InputStart.String() != "2027-03-14T02:30" || p.InputEnd.String() != "2027-03-14T04:00" || p.InputTimeZone != "America/New_York" {
			t.Errorf("입력 기준 = %v %v %q", p.InputStart, p.InputEnd, p.InputTimeZone)
		}
	})
	t.Run("반복은 02:30~03:15도 거부하지 않는다(회차 길이 유지)", func(t *testing.T) {
		p, err := domain.NewSchedulePeriod(in("02:30", "03:15"), ny, true)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.EndAt.Sub(p.StartAt); got != 45*time.Minute {
			t.Errorf("회차 길이 = %v, want 45m", got)
		}
	})
	t.Run("반복도 입력 자체가 시작 > 종료이면 거부", func(t *testing.T) {
		_, err := domain.NewSchedulePeriod(in("05:00", "04:00"), ny, true)
		wantFieldCodes(t, err, map[string]string{domain.FieldPeriod: domain.CodeStartAfterEnd})
		params := fieldErrsOf(t, err)[0].Params()
		if params["resolvedStart"] == nil || params["resolvedEnd"] == nil {
			t.Errorf("params = %v", params)
		}
	})
}

func TestNewSchedulePeriod_AC87_UTCAndSeoulUnaffected(t *testing.T) {
	// 같은 입력이라도 DST 없는 시간대에서는 02:30~03:15가 정상이다.
	for _, name := range []string{"Asia/Seoul", "UTC"} {
		t.Run(name, func(t *testing.T) {
			loc := mustLoc(t, name)
			p, err := domain.NewSchedulePeriod(domain.PeriodInput{StartDate: "2027-03-14", StartTime: "02:30", EndDate: "2027-03-14", EndTime: "03:15"}, loc, false)
			if err != nil {
				t.Fatal(err)
			}
			if got := p.EndAt.Sub(p.StartAt); got != 45*time.Minute || p.Shift != 0 {
				t.Errorf("길이=%v Shift=%v", got, p.Shift)
			}
		})
	}
}
