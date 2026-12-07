package domain_test

import (
	"testing"
	"time"
	_ "time/tzdata"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// TestBaseLocalRange_BR06_Q225_SeoulNewYork는 시간대 변경 때 기준 현지 일시를 입력 기준 일시에서 환산함을 확인한다(완료 조건 3).
func TestBaseLocalRange_BR06_Q225_SeoulNewYork(t *testing.T) {
	seoul, ny, london := mustLoc(t, "Asia/Seoul"), mustLoc(t, "America/New_York"), mustLoc(t, "Europe/London")
	s := be24Make(t, seoul, "2027-01-04", "08:00", "2027-01-04", "09:00", be24Rec("WEEKLY", "", "MON"))

	at := func(d localtime.Date, h int) localtime.LocalDateTime {
		return localtime.LocalDateTime{Date: d, Hour: h}
	}
	wantSeoulS, wantSeoulE := at(be24Date(2027, 1, 4), 8), at(be24Date(2027, 1, 4), 9)

	st, en := domain.BaseLocalRange(s.Period, ny)
	if want := at(be24Date(2027, 1, 3), 18); st != want {
		t.Errorf("뉴욕 기준 시작 = %v, want %v", st, want)
	}
	if want := at(be24Date(2027, 1, 3), 19); en != want {
		t.Errorf("뉴욕 기준 종료 = %v, want %v", en, want)
	}
	if got := st.Date.Weekday(); got != time.Sunday {
		t.Errorf("뉴욕 기준 요일 = %v, want Sunday", got)
	}
	// 요일 집합은 바뀌지 않는다.
	if !s.Recurrence.Weekdays.Has(domain.WeekdayMon) || s.Recurrence.Weekdays.Len() != 1 {
		t.Errorf("요일 집합이 바뀌었다: %v", s.Recurrence.Weekdays.Weekdays())
	}

	// 서울로 돌아오면 입력값 복원.
	if st, en = domain.BaseLocalRange(s.Period, seoul); st != wantSeoulS || en != wantSeoulE {
		t.Errorf("서울 복원 = %v ~ %v", st, en)
	}
	// 런던을 거쳐도 오차가 쌓이지 않는다(항상 입력 기준 일시에서 환산).
	if st, _ = domain.BaseLocalRange(s.Period, london); st != at(be24Date(2027, 1, 3), 23) {
		t.Errorf("런던 기준 시작 = %v", st)
	}
	if st, en = domain.BaseLocalRange(s.Period, seoul); st != wantSeoulS || en != wantSeoulE {
		t.Errorf("런던 뒤 서울 복원 = %v ~ %v", st, en)
	}

	t.Run("종일은 날짜 그대로", func(t *testing.T) {
		a := be24Make(t, seoul, "2027-01-04", "", "2027-01-05", "", be24Rec("WEEKLY", "", "MON"))
		st, en := domain.BaseLocalRange(a.Period, ny)
		if st.Date != be24Date(2027, 1, 4) || en.Date != be24Date(2027, 1, 5) || st.Hour != 0 || en.Hour != 0 {
			t.Errorf("종일 기준 = %v ~ %v", st, en)
		}
	})
	t.Run("base가 nil이면 UTC", func(t *testing.T) {
		st, _ := domain.BaseLocalRange(s.Period, nil)
		if st != at(be24Date(2027, 1, 3), 23) {
			t.Errorf("UTC 기준 시작 = %v", st)
		}
	})
}

// TestBaseLocalRange_BR06_Q225_NewYorkSeoulNewYork는 데이터 모델 5.7절의 뉴욕 -> 서울 -> 뉴욕 검산이다.
func TestBaseLocalRange_BR06_Q225_NewYorkSeoulNewYork(t *testing.T) {
	seoul, ny := mustLoc(t, "Asia/Seoul"), mustLoc(t, "America/New_York")
	s := be24Make(t, ny, "2027-03-14", "02:30", "2027-03-14", "04:00", be24Rec("DAILY", "2027-03-20"))

	if !s.Period.StartAt.Equal(be24UTC(t, "2027-03-14T07:30:00Z")) || !s.Period.EndAt.Equal(be24UTC(t, "2027-03-14T09:00:00Z")) {
		t.Fatalf("첫 회차 = %s ~ %s", s.Period.StartAt, s.Period.EndAt)
	}
	st, en := domain.BaseLocalRange(s.Period, seoul)
	if (st != localtime.LocalDateTime{Date: be24Date(2027, 3, 14), Hour: 16, Minute: 30}) || (en != localtime.LocalDateTime{Date: be24Date(2027, 3, 14), Hour: 18}) {
		t.Errorf("서울 기준 = %v ~ %v", st, en)
	}
	st, en = domain.BaseLocalRange(s.Period, ny)
	if (st != localtime.LocalDateTime{Date: be24Date(2027, 3, 14), Hour: 2, Minute: 30}) || (en != localtime.LocalDateTime{Date: be24Date(2027, 3, 14), Hour: 4}) {
		t.Errorf("뉴욕 복원 = %v ~ %v", st, en)
	}

	// 서울 기준 파생 값: 03-20 18:00 KST = 09:00Z, 뉴욕 기준: 03-20 04:00 EDT = 08:00Z. 회차 수는 7로 같다.
	for _, c := range []struct {
		loc  *time.Location
		last string
	}{{ny, "2027-03-20T08:00:00Z"}, {seoul, "2027-03-20T09:00:00Z"}} {
		d := domain.ComputeDerived(s.Period, s.Recurrence, c.loc, nil)
		if d.OccurrenceCount != 7 || !d.LastEndAt.Equal(be24UTC(t, c.last)) || d.BaseTimeZone != c.loc.String() {
			t.Errorf("%s 파생 값 = %+v", c.loc, d)
		}
	}
}

// TestComputeDerived_BR26_Q182는 총 회차 수, 마지막 회차 종료, 일치하는 완료 기록 수를 확인한다(데이터 모델 5.4절).
func TestComputeDerived_BR26_Q182(t *testing.T) {
	utc, ny, seoul := time.UTC, mustLoc(t, "America/New_York"), mustLoc(t, "Asia/Seoul")
	dates := func(t *testing.T, ss ...string) []localtime.Date {
		out := make([]localtime.Date, 0, len(ss))
		for _, s := range ss {
			out = append(out, be24Parse(t, s))
		}
		return out
	}

	t.Run("단일 일정은 빈 값", func(t *testing.T) {
		s := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", nil)
		if d := domain.ComputeDerived(s.Period, nil, utc, nil); d != (domain.SeriesDerived{}) {
			t.Errorf("파생 값 = %+v", d)
		}
	})

	cases := []struct {
		name          string
		loc           *time.Location
		sd, st        string
		ed, et        string
		rec           *domain.RecurrenceInput
		completions   []string
		wantCount     int
		wantLastEndAt string // 빈 값이면 없음
		wantLastDate  string
		wantMatched   int
		wantBase      string
	}{
		{"시각 매일 종료일 지정(전환일 포함, 마지막 종료는 03-20 04:00 EDT)", ny, "2027-03-14", "02:30", "2027-03-14", "04:00",
			be24Rec("DAILY", "2027-03-20"), []string{"2027-03-14", "2027-03-20", "2027-03-13", "2027-03-21", "2027-03-15", "2027-03-15"},
			7, "2027-03-20T08:00:00Z", "", 3, "America/New_York"},
		{"마지막 회차가 전환일이면 늘어난 종료", ny, "2027-03-13", "02:30", "2027-03-13", "04:00",
			be24Rec("DAILY", "2027-03-14"), nil,
			2, "2027-03-14T09:00:00Z", "", 0, "America/New_York"},
		{"무기한은 회차 수와 마지막 종료가 없다", utc, "2027-03-01", "10:00", "2027-03-01", "11:00",
			be24Rec("DAILY", ""), []string{"2027-03-01", "2027-03-02", "2030-01-01"},
			0, "", "", 3, "UTC"},
		{"종일 매주 종료일 지정은 마지막 종료 일자", utc, "2027-03-01", "", "2027-03-02", "",
			be24Rec("WEEKLY", "2027-03-15", "MON"), []string{"2027-03-08", "2027-03-09"},
			3, "", "2027-03-16", 1, ""},
		{"매월 31일 보정", utc, "2027-01-31", "10:00", "2027-01-31", "11:00",
			be24Rec("MONTHLY", "2027-04-30"), []string{"2027-02-28", "2027-02-27", "2027-03-31", "2027-04-30", "2027-04-29"},
			4, "2027-04-30T11:00:00Z", "", 3, "UTC"},
		{"매주 월·수", utc, "2027-03-01", "10:00", "2027-03-01", "11:00",
			be24Rec("WEEKLY", "2027-03-10", "MON", "WED"), []string{"2027-03-03", "2027-03-02", "2027-03-10"},
			4, "2027-03-10T11:00:00Z", "", 2, "UTC"},
		{"매년 2월 29일", utc, "2028-02-29", "10:00", "2028-02-29", "11:00",
			be24Rec("YEARLY", "2032-02-29"), []string{"2029-02-28", "2029-03-01", "2032-02-29", "2028-02-29"},
			5, "2032-02-29T11:00:00Z", "", 3, "UTC"},
		{"종료일 == 시작 일자이면 첫 회차 하나", utc, "2027-03-01", "10:00", "2027-03-01", "11:00",
			be24Rec("DAILY", "2027-03-01"), []string{"2027-03-01"},
			1, "2027-03-01T11:00:00Z", "", 1, "UTC"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := be24Make(t, c.loc, c.sd, c.st, c.ed, c.et, c.rec)
			d := domain.ComputeDerived(s.Period, s.Recurrence, c.loc, dates(t, c.completions...))
			if d.OccurrenceCount != c.wantCount || d.MatchedCompletionCount != c.wantMatched || d.BaseTimeZone != c.wantBase {
				t.Errorf("파생 값 = %+v", d)
			}
			if c.wantLastEndAt == "" != d.LastEndAt.IsZero() || (c.wantLastEndAt != "" && !d.LastEndAt.Equal(be24UTC(t, c.wantLastEndAt))) {
				t.Errorf("LastEndAt = %v, want %q", d.LastEndAt, c.wantLastEndAt)
			}
			if got := d.LastEndDate.String(); c.wantLastDate == "" && !d.LastEndDate.IsZero() || c.wantLastDate != "" && got != c.wantLastDate {
				t.Errorf("LastEndDate = %v, want %q", d.LastEndDate, c.wantLastDate)
			}
		})
	}

	t.Run("BR-06 시간대 변경 뒤 일치하지 않는 기록은 세지 않는다", func(t *testing.T) {
		s := be24Make(t, seoul, "2027-01-04", "08:00", "2027-01-04", "09:00", be24Rec("WEEKLY", "", "MON"))
		recs := dates(t, "2027-01-03", "2027-01-04", "2027-01-12")
		if d := domain.ComputeDerived(s.Period, s.Recurrence, ny, recs); d.MatchedCompletionCount != 2 { // 01-03(첫 회차), 01-04(월)
			t.Errorf("뉴욕 일치 수 = %d, want 2", d.MatchedCompletionCount)
		}
		if d := domain.ComputeDerived(s.Period, s.Recurrence, seoul, recs); d.MatchedCompletionCount != 1 { // 01-04
			t.Errorf("서울 일치 수 = %d, want 1", d.MatchedCompletionCount)
		}
	})
	t.Run("base가 nil이면 UTC", func(t *testing.T) {
		s := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", be24Rec("DAILY", "2027-03-02"))
		if d := domain.ComputeDerived(s.Period, s.Recurrence, nil, nil); d.BaseTimeZone != "UTC" || d.OccurrenceCount != 2 {
			t.Errorf("파생 값 = %+v", d)
		}
	})
	t.Run("알 수 없는 주기는 첫 회차만", func(t *testing.T) {
		s := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", be24Rec("DAILY", "2027-03-09"))
		r := *s.Recurrence
		r.Frequency = "BOGUS"
		d := domain.ComputeDerived(s.Period, &r, utc, dates(t, "2027-03-01", "2027-03-02"))
		if d.OccurrenceCount != 1 || d.MatchedCompletionCount != 1 {
			t.Errorf("파생 값 = %+v", d)
		}
	})
}
