package localtime_test

import (
	"errors"
	"testing"
	"time"

	"tcalendar/backend/internal/schedule/domain/localtime"
)

func TestErrors_BR22_오류는_errors_Is로_구분된다(t *testing.T) {
	if _, err := localtime.ParseDate("2027-02-29"); !errors.Is(err, localtime.ErrInvalidDate) {
		t.Errorf("ParseDate 오류 = %v, want ErrInvalidDate", err)
	}
	if _, err := localtime.NewDate(2027, time.February, 29); !errors.Is(err, localtime.ErrInvalidDate) {
		t.Errorf("NewDate 오류 = %v, want ErrInvalidDate", err)
	}
	if _, err := localtime.ParseLocalDateTime("2027-03-14T25:00"); !errors.Is(err, localtime.ErrInvalidLocalDateTime) {
		t.Errorf("ParseLocalDateTime 오류 = %v, want ErrInvalidLocalDateTime", err)
	}
	if _, err := localtime.ParseLocalDateTime("2027-02-30T10:00"); !errors.Is(err, localtime.ErrInvalidLocalDateTime) {
		t.Errorf("날짜 오류 = %v, want ErrInvalidLocalDateTime", err)
	}
	for _, name := range []string{"", "Local", "Mars/Base"} {
		if _, err := localtime.LoadLocation(name); !errors.Is(err, localtime.ErrInvalidLocation) {
			t.Errorf("LoadLocation(%q) 오류 = %v, want ErrInvalidLocation", name, err)
		}
	}
}

func TestDate_BR22_연도_범위와_영값(t *testing.T) {
	for _, y := range []int{0, -1, 10000} {
		if _, err := localtime.NewDate(y, time.January, 1); err == nil {
			t.Errorf("연도 %d는 거부해야 함", y)
		}
	}
	if _, err := localtime.NewDate(1, time.January, 1); err != nil {
		t.Errorf("연도 1은 허용: %v", err)
	}
	if _, err := localtime.NewDate(9999, time.December, 31); err != nil {
		t.Errorf("연도 9999는 허용: %v", err)
	}
	if !(localtime.Date{}).IsZero() {
		t.Error("영값은 IsZero")
	}
	if mustDate(t, 2027, time.March, 14).IsZero() {
		t.Error("값이 있는 날짜는 IsZero가 아님")
	}
	if _, err := localtime.ParseDate("0000-01-01"); err == nil {
		t.Error("0000년은 거부")
	}
}

func TestParseTimeOfDay_BR22_HH_mm_엄격(t *testing.T) {
	h, m, err := localtime.ParseTimeOfDay("23:59")
	if err != nil || h != 23 || m != 59 {
		t.Errorf("23:59 -> %d, %d, %v", h, m, err)
	}
	h, m, err = localtime.ParseTimeOfDay("00:00")
	if err != nil || h != 0 || m != 0 {
		t.Errorf("00:00 -> %d, %d, %v", h, m, err)
	}
	for _, in := range []string{"", "24:00", "12:60", "1:30", "01:5", "0130", "01-30", "01:30:00", "aa:bb", "+1:30", "01:+5", " 1:30"} {
		if _, _, err := localtime.ParseTimeOfDay(in); !errors.Is(err, localtime.ErrInvalidTime) {
			t.Errorf("ParseTimeOfDay(%q) 오류 = %v, want ErrInvalidTime", in, err)
		}
	}
}

func TestNewLocalDateTime_BR22_시분_범위(t *testing.T) {
	d := mustDate(t, 2027, time.March, 14)
	got, err := localtime.NewLocalDateTime(d, 2, 30)
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != "2027-03-14T02:30" || got.TimeOfDay() != "02:30" {
		t.Errorf("String/TimeOfDay = %s / %s", got.String(), got.TimeOfDay())
	}
	for _, hm := range [][2]int{{-1, 0}, {24, 0}, {0, -1}, {0, 60}} {
		if _, err := localtime.NewLocalDateTime(d, hm[0], hm[1]); !errors.Is(err, localtime.ErrInvalidTime) {
			t.Errorf("NewLocalDateTime(%d, %d) 오류 = %v, want ErrInvalidTime", hm[0], hm[1], err)
		}
	}
}

func TestLocalDateTime_Q111_벽시계_계산(t *testing.T) {
	in := ldt(t, "2027-03-14T02:30")

	wall := in.Wall()
	if wall.Location() != time.UTC || wall.Hour() != 2 || wall.Minute() != 30 || wall.Day() != 14 {
		t.Errorf("Wall = %v", wall)
	}
	if got := localtime.FromWall(wall.Add(45 * time.Second)); got != in {
		t.Errorf("FromWall은 초를 버림: %+v", got)
	}

	tests := []struct {
		name string
		add  time.Duration
		want string
	}{
		{"1시간 반", 90 * time.Minute, "2027-03-14T04:00"},
		{"자정 넘김", 22 * time.Hour, "2027-03-15T00:30"},
		{"음수", -3 * time.Hour, "2027-03-13T23:30"},
		{"분 미만은 버림", 59 * time.Second, "2027-03-14T02:30"},
		{"0", 0, "2027-03-14T02:30"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := in.AddWall(tc.add).String(); got != tc.want {
				t.Errorf("AddWall(%v) = %s, want %s", tc.add, got, tc.want)
			}
		})
	}
}

func TestLocalDateTime_BR22_Compare(t *testing.T) {
	base := ldt(t, "2027-03-14T02:30")
	tests := []struct {
		other string
		want  int
	}{
		{"2027-03-14T02:30", 0},
		{"2027-03-14T02:31", -1},
		{"2027-03-14T03:00", -1},
		{"2027-03-15T00:00", -1},
		{"2027-03-14T02:29", 1},
		{"2027-03-14T01:59", 1},
		{"2027-03-13T23:59", 1},
	}
	for _, tc := range tests {
		t.Run(tc.other, func(t *testing.T) {
			if got := base.Compare(ldt(t, tc.other)); got != tc.want {
				t.Errorf("Compare(%s) = %d, want %d", tc.other, got, tc.want)
			}
		})
	}
}

func TestDayRange_BR29_Q86_하루_구간은_반_열린_구간이다(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	start, end := localtime.DayRange(mustDate(t, 2027, time.March, 14), ny)
	if want := mustUTC(t, "2027-03-14T05:00:00Z"); !start.Equal(want) {
		t.Errorf("start = %s, want %s", start, want)
	}
	if want := mustUTC(t, "2027-03-15T04:00:00Z"); !end.Equal(want) {
		t.Errorf("end = %s, want %s", end, want)
	}
	// 정확히 끝 시각은 다음 날 구간의 시작과 같다(겹치지 않고 빈틈도 없다).
	nextStart, _ := localtime.DayRange(mustDate(t, 2027, time.March, 15), ny)
	if !end.Equal(nextStart) {
		t.Errorf("다음 날 시작 %s != 끝 %s", nextStart, end)
	}
}

func TestPeriodRange_BR29_Q86_종료일을_포함한다(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	start, end := localtime.PeriodRange(mustDate(t, 2027, time.March, 1), mustDate(t, 2027, time.March, 31), seoul)
	if want := mustUTC(t, "2027-02-28T15:00:00Z"); !start.Equal(want) {
		t.Errorf("start = %s, want %s", start, want)
	}
	// 3/31 칸까지 포함하므로 끝은 4/1 00:00 KST.
	if want := mustUTC(t, "2027-03-31T15:00:00Z"); !end.Equal(want) {
		t.Errorf("end = %s, want %s", end, want)
	}

	// DST 전환을 걸치는 기간: 뉴욕 3/13~3/14는 24 + 23시간.
	ny := mustLoc(t, "America/New_York")
	s2, e2 := localtime.PeriodRange(mustDate(t, 2027, time.March, 13), mustDate(t, 2027, time.March, 14), ny)
	if got := e2.Sub(s2); got != 47*time.Hour {
		t.Errorf("뉴욕 3/13~3/14 길이 = %v, want 47h", got)
	}
}
