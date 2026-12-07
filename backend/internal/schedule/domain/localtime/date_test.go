package localtime_test

import (
	"testing"
	"time"

	"tcalendar/backend/internal/schedule/domain/localtime"
)

func mustDate(t *testing.T, y int, m time.Month, d int) localtime.Date {
	t.Helper()
	got, err := localtime.NewDate(y, m, d)
	if err != nil {
		t.Fatalf("NewDate(%d, %d, %d) 오류: %v", y, m, d, err)
	}
	return got
}

func TestDate_BR22_NewDate는_달력에_있는_날짜만_받는다(t *testing.T) {
	valid := []struct {
		name    string
		y, d    int
		m       time.Month
		wantStr string
	}{
		{"평년 2월 28일", 2027, 28, time.February, "2027-02-28"},
		{"윤년 2월 29일", 2028, 29, time.February, "2028-02-29"},
		{"400의 배수 해 2월 29일", 2000, 29, time.February, "2000-02-29"},
		{"12월 31일", 2027, 31, time.December, "2027-12-31"},
		{"1월 1일", 2027, 1, time.January, "2027-01-01"},
	}
	for _, tc := range valid {
		t.Run("유효 "+tc.name, func(t *testing.T) {
			got, err := localtime.NewDate(tc.y, tc.m, tc.d)
			if err != nil {
				t.Fatalf("오류 없어야 함: %v", err)
			}
			if got.String() != tc.wantStr {
				t.Errorf("String() = %q, want %q", got.String(), tc.wantStr)
			}
		})
	}

	invalid := []struct {
		name string
		y, d int
		m    time.Month
	}{
		{"평년 2월 29일", 2027, 29, time.February},
		{"100의 배수 평년 2월 29일", 1900, 29, time.February},
		{"13월", 2027, 1, time.Month(13)},
		{"0월", 2027, 1, time.Month(0)},
		{"0일", 2027, 0, time.March},
		{"음수 일", 2027, -1, time.March},
		{"4월 31일", 2027, 31, time.April},
		{"32일", 2027, 32, time.January},
	}
	for _, tc := range invalid {
		t.Run("거부 "+tc.name, func(t *testing.T) {
			if _, err := localtime.NewDate(tc.y, tc.m, tc.d); err == nil {
				t.Fatal("오류가 있어야 함")
			}
		})
	}
}

func TestDate_BR22_ParseDate는_YYYY_MM_DD만_받는다(t *testing.T) {
	valid := map[string]localtime.Date{
		"2027-03-14": {Year: 2027, Month: time.March, Day: 14},
		"2028-02-29": {Year: 2028, Month: time.February, Day: 29},
		"0999-01-01": {Year: 999, Month: time.January, Day: 1},
	}
	for in, want := range valid {
		t.Run("유효 "+in, func(t *testing.T) {
			got, err := localtime.ParseDate(in)
			if err != nil {
				t.Fatalf("오류 없어야 함: %v", err)
			}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}

	invalid := []string{
		"", "2027-02-29", "2027-13-01", "2027-00-10", "2027-03-00", "2027-04-31",
		"2027-3-1", "2027-03-1", "2027-3-01", " 2027-03-14", "2027-03-14 ", "2027-03-14\n",
		"2027-03-14T10:00", "2027-03-14T10:00:00Z", "2027-03-14 10:00",
		"2027/03/14", "20270314", "27-03-14", "+2027-03-14", "2027-03-+4", "2027-03-1a",
		"abcd-ef-gh", "２０２７-03-14",
	}
	for _, in := range invalid {
		t.Run("거부 "+in, func(t *testing.T) {
			if got, err := localtime.ParseDate(in); err == nil {
				t.Fatalf("오류가 있어야 함, got %+v", got)
			}
		})
	}
}

func TestDate_BR22_String과_ParseDate는_왕복한다(t *testing.T) {
	for _, in := range []string{"2027-03-14", "2028-02-29", "2027-12-31", "0099-01-05"} {
		d, err := localtime.ParseDate(in)
		if err != nil {
			t.Fatalf("ParseDate(%q): %v", in, err)
		}
		if got := d.String(); got != in {
			t.Errorf("String() = %q, want %q", got, in)
		}
	}
}

func TestDate_BR61_AddDays는_월과_연을_넘긴다(t *testing.T) {
	tests := []struct {
		name string
		from string
		n    int
		want string
	}{
		{"0일", "2027-03-14", 0, "2027-03-14"},
		{"하루 뒤", "2027-03-14", 1, "2027-03-15"},
		{"월말에서 다음 달", "2027-01-31", 1, "2027-02-01"},
		{"평년 2월 말", "2027-02-28", 1, "2027-03-01"},
		{"윤년 2월 말", "2028-02-28", 1, "2028-02-29"},
		{"윤년 2월 29일 다음", "2028-02-29", 1, "2028-03-01"},
		{"연말에서 다음 해", "2027-12-31", 1, "2028-01-01"},
		{"음수 하루 전", "2027-03-01", -1, "2027-02-28"},
		{"음수 윤년", "2028-03-01", -1, "2028-02-29"},
		{"음수 연초에서 전년", "2027-01-01", -1, "2026-12-31"},
		{"큰 양수 365일", "2027-03-14", 365, "2028-03-13"},
		{"윤년 포함 366일", "2027-03-14", 366, "2028-03-14"},
		{"큰 음수", "2027-03-14", -365, "2026-03-14"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			from, err := localtime.ParseDate(tc.from)
			if err != nil {
				t.Fatal(err)
			}
			if got := from.AddDays(tc.n).String(); got != tc.want {
				t.Errorf("%s.AddDays(%d) = %s, want %s", tc.from, tc.n, got, tc.want)
			}
		})
	}
}

func TestDate_BR22_DaysBetween은_부호를_가진다(t *testing.T) {
	a := mustDate(t, 2027, time.March, 14)
	b := mustDate(t, 2027, time.March, 17)

	if got := localtime.DaysBetween(a, b); got != 3 {
		t.Errorf("DaysBetween(a, b) = %d, want 3", got)
	}
	if got := localtime.DaysBetween(b, a); got != -3 {
		t.Errorf("DaysBetween(b, a) = %d, want -3", got)
	}
	if got := localtime.DaysBetween(a, a); got != 0 {
		t.Errorf("DaysBetween(a, a) = %d, want 0", got)
	}
	// 윤년을 걸치는 간격
	c := mustDate(t, 2028, time.March, 1)
	d := mustDate(t, 2028, time.February, 27)
	if got := localtime.DaysBetween(d, c); got != 3 {
		t.Errorf("윤년 2/27~3/1 = %d, want 3", got)
	}
	// 연을 넘기는 간격
	e := mustDate(t, 2027, time.January, 1)
	f := mustDate(t, 2028, time.January, 1)
	if got := localtime.DaysBetween(e, f); got != 365 {
		t.Errorf("2027 한 해 = %d, want 365", got)
	}
}

func TestDate_BR22_Weekday는_알려진_요일을_돌려준다(t *testing.T) {
	tests := []struct {
		date string
		want time.Weekday
	}{
		{"2027-03-14", time.Sunday}, // 뉴욕 DST 시작일
		{"2027-11-07", time.Sunday}, // 뉴욕 DST 종료일
		{"2027-02-28", time.Sunday},
		{"2028-02-29", time.Tuesday},
		{"2000-01-01", time.Saturday},
		{"2027-01-04", time.Monday}, // BR-06 예시
		{"2027-03-15", time.Monday},
	}
	for _, tc := range tests {
		t.Run(tc.date, func(t *testing.T) {
			d, err := localtime.ParseDate(tc.date)
			if err != nil {
				t.Fatal(err)
			}
			if got := d.Weekday(); got != tc.want {
				t.Errorf("Weekday() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDate_BR22_Before와_Compare는_일자_순서를_따른다(t *testing.T) {
	early := mustDate(t, 2027, time.March, 14)
	late := mustDate(t, 2027, time.March, 15)
	sameDayAgain := mustDate(t, 2027, time.March, 14)
	nextYear := mustDate(t, 2028, time.January, 1)
	nextMonth := mustDate(t, 2027, time.April, 1)

	if !early.Before(late) {
		t.Error("03-14 < 03-15 이어야 함")
	}
	if late.Before(early) {
		t.Error("03-15 < 03-14 가 아니어야 함")
	}
	if early.Before(sameDayAgain) {
		t.Error("같은 날은 Before가 아님")
	}
	if !early.Before(nextMonth) || !nextMonth.Before(nextYear) {
		t.Error("월·연 비교가 틀림")
	}

	if got := early.Compare(late); got != -1 {
		t.Errorf("Compare(앞, 뒤) = %d, want -1", got)
	}
	if got := late.Compare(early); got != 1 {
		t.Errorf("Compare(뒤, 앞) = %d, want 1", got)
	}
	if got := early.Compare(sameDayAgain); got != 0 {
		t.Errorf("Compare(같음) = %d, want 0", got)
	}
	if got := nextYear.Compare(nextMonth); got != 1 {
		t.Errorf("Compare(연 우선) = %d, want 1", got)
	}
}
