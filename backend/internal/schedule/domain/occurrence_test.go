package domain_test

import (
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// be24Date는 날짜를 만든다.
func be24Date(y int, m time.Month, d int) localtime.Date {
	return localtime.Date{Year: y, Month: m, Day: d}
}

// be24Parse는 "YYYY-MM-DD"를 날짜로 읽는다.
func be24Parse(t *testing.T, s string) localtime.Date {
	t.Helper()
	d, err := localtime.ParseDate(s)
	if err != nil {
		t.Fatalf("날짜 %q: %v", s, err)
	}
	return d
}

// be24UTC는 RFC 3339 문자열을 절대 시각으로 읽는다.
func be24UTC(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("시각 %q: %v", s, err)
	}
	return v.UTC()
}

// be24Rec은 반복 입력을 만든다. until이 비면 무기한이다.
func be24Rec(freq, until string, days ...string) *domain.RecurrenceInput {
	r := &domain.RecurrenceInput{Frequency: freq, Weekdays: days, EndType: "NONE"}
	if until != "" {
		r.EndType, r.UntilDate = "UNTIL_DATE", until
	}
	return r
}

// be24Make는 BE-23의 검증 경로(ValidateScheduleInput -> NewSchedule)로 일정을 만들고 파생 값을 채운다.
// 시간이 비면 종일이다.
func be24Make(t *testing.T, loc *time.Location, sd, st, ed, et string, rec *domain.RecurrenceInput) domain.Schedule {
	t.Helper()
	v, err := domain.ValidateScheduleInput(domain.ScheduleInput{
		Title:      "일정",
		Period:     domain.PeriodInput{StartDate: sd, StartTime: st, EndDate: ed, EndTime: et},
		Recurrence: rec,
	}, loc, domain.ValidateOptions{})
	if err != nil {
		t.Fatalf("검증: %v", err)
	}
	s := domain.NewSchedule(uuid.New(), uuid.New(), v, time.Time{})
	if s.Recurrence != nil {
		s.Derived = domain.ComputeDerived(s.Period, s.Recurrence, loc, nil)
	}
	return s
}

// be24Starts는 회차 시작 일자 문자열 목록이다.
func be24Starts(occs []domain.Occurrence) []string {
	out := make([]string, 0, len(occs))
	for _, o := range occs {
		out = append(out, o.StartDate.String())
	}
	return out
}

func be24WantStarts(t *testing.T, occs []domain.Occurrence, want ...string) {
	t.Helper()
	if got, w := strings.Join(be24Starts(occs), ","), strings.Join(want, ","); got != w {
		t.Fatalf("회차 시작 일자 = [%s], want [%s]", got, w)
	}
}

// TestOccurrences_AC20_BR28_Q29_MonthEndClamp는 월말·윤일 보정이 그 달·그 해에만 적용됨을 확인한다(완료 조건 1).
func TestOccurrences_AC20_BR28_Q29_MonthEndClamp(t *testing.T) {
	seoul := mustLoc(t, "Asia/Seoul")
	cases := []struct {
		name       string
		start      string
		rec        *domain.RecurrenceInput
		from, to   string
		wantStarts []string
	}{
		{"매월 31일 시작", "2027-01-31", be24Rec("MONTHLY", ""),
			"2027-01-01T00:00:00Z", "2027-06-01T00:00:00Z",
			[]string{"2027-01-31", "2027-02-28", "2027-03-31", "2027-04-30", "2027-05-31"}},
		{"매년 2월 29일 시작", "2028-02-29", be24Rec("YEARLY", ""),
			"2028-01-01T00:00:00Z", "2034-01-01T00:00:00Z",
			[]string{"2028-02-29", "2029-02-28", "2030-02-28", "2031-02-28", "2032-02-29", "2033-02-28"}},
		{"매월 30일 시작(2월만 보정)", "2027-01-30", be24Rec("MONTHLY", ""),
			"2027-01-01T00:00:00Z", "2027-04-01T00:00:00Z",
			[]string{"2027-01-30", "2027-02-28", "2027-03-30"}},
		{"윤년의 매월 31일 시작", "2028-01-31", be24Rec("MONTHLY", ""),
			"2028-01-01T00:00:00Z", "2028-04-01T00:00:00Z",
			[]string{"2028-01-31", "2028-02-29", "2028-03-31"}},
	}
	for _, c := range cases {
		for _, kind := range []string{"종일", "시각"} {
			t.Run(c.name+"/"+kind, func(t *testing.T) {
				var s domain.Schedule
				if kind == "종일" {
					s = be24Make(t, seoul, c.start, "", c.start, "", c.rec)
				} else {
					s = be24Make(t, seoul, c.start, "10:00", c.start, "11:00", c.rec)
				}
				occs := s.Occurrences(be24UTC(t, c.from), be24UTC(t, c.to), seoul)
				be24WantStarts(t, occs, c.wantStarts...)
				for _, o := range occs {
					if o.AllDay != (kind == "종일") {
						t.Errorf("AllDay = %v", o.AllDay)
					}
				}
			})
		}
	}
}

// TestOccurrences_AC79_Q111_DSTShift는 DST로 없는 02:30 회차가 03:30~05:00으로 밀리고 다른 날은 그대로임을 확인한다(완료 조건 2).
func TestOccurrences_AC79_Q111_DSTShift(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	local := func(o domain.Occurrence) string {
		return o.StartAt.In(ny).Format("01-02 15:04") + "~" + o.EndAt.In(ny).Format("01-02 15:04")
	}

	t.Run("전환일 앞에서 시작한 매일 반복", func(t *testing.T) {
		s := be24Make(t, ny, "2027-03-13", "02:30", "2027-03-13", "04:00", be24Rec("DAILY", ""))
		occs := s.Occurrences(be24UTC(t, "2027-03-13T00:00:00Z"), be24UTC(t, "2027-03-17T00:00:00Z"), ny)
		be24WantStarts(t, occs, "2027-03-13", "2027-03-14", "2027-03-15", "2027-03-16")
		want := []string{"03-13 02:30~03-13 04:00", "03-14 03:30~03-14 05:00", "03-15 02:30~03-15 04:00", "03-16 02:30~03-16 04:00"}
		for i, o := range occs {
			if got := local(o); got != want[i] {
				t.Errorf("회차 %d = %s, want %s", i, got, want[i])
			}
			if wantShift := i == 1; o.Shifted != wantShift {
				t.Errorf("회차 %d Shifted = %v, want %v", i, o.Shifted, wantShift)
			}
		}
		// 밀린 회차의 길이는 그대로 1시간 30분이다.
		if d := occs[1].EndAt.Sub(occs[1].StartAt); d != 90*time.Minute {
			t.Errorf("전환일 회차 길이 = %v, want 1h30m", d)
		}
	})

	t.Run("전환일에 시작한 첫 회차", func(t *testing.T) {
		s := be24Make(t, ny, "2027-03-14", "02:30", "2027-03-14", "04:00", be24Rec("DAILY", ""))
		occs := s.Occurrences(be24UTC(t, "2027-03-14T00:00:00Z"), be24UTC(t, "2027-03-16T00:00:00Z"), ny)
		be24WantStarts(t, occs, "2027-03-14", "2027-03-15")
		if got := local(occs[0]); got != "03-14 03:30~03-14 05:00" || !occs[0].Shifted {
			t.Errorf("첫 회차 = %s, Shifted = %v", got, occs[0].Shifted)
		}
		if got := local(occs[1]); got != "03-15 02:30~03-15 04:00" || occs[1].Shifted {
			t.Errorf("둘째 회차 = %s, Shifted = %v", got, occs[1].Shifted)
		}
	})

	t.Run("DST 종료일의 두 번 있는 01:30은 앞의 것", func(t *testing.T) {
		s := be24Make(t, ny, "2027-11-06", "01:30", "2027-11-06", "01:45", be24Rec("DAILY", ""))
		occs := s.Occurrences(be24UTC(t, "2027-11-06T00:00:00Z"), be24UTC(t, "2027-11-09T00:00:00Z"), ny)
		be24WantStarts(t, occs, "2027-11-06", "2027-11-07", "2027-11-08")
		if got := occs[1].StartAt; !got.Equal(be24UTC(t, "2027-11-07T05:30:00Z")) { // 01:30 EDT(-04:00)
			t.Errorf("11-07 시작 = %s, want 05:30Z(앞의 01:30)", got.Format(time.RFC3339))
		}
		if occs[1].Shifted {
			t.Error("두 번 있는 시각은 밀린 것이 아니다")
		}
	})

	t.Run("AC-88 종료가 다음 날 같은 시각인 매일 반복의 전환일 회차", func(t *testing.T) {
		s := be24Make(t, ny, "2027-03-08", "02:30", "2027-03-09", "02:30", be24Rec("DAILY", ""))
		// 03-14 회차는 03:30 ~ 03-15 03:30 EDT, 03-15 회차는 02:30에 시작한다.
		occs := s.Occurrences(be24UTC(t, "2027-03-14T12:00:00Z"), be24UTC(t, "2027-03-15T12:00:00Z"), ny)
		got := []string{}
		for _, o := range occs {
			if o.StartDate.String() == "2027-03-14" || o.StartDate.String() == "2027-03-15" {
				got = append(got, local(o))
			}
		}
		want := []string{"03-14 03:30~03-15 03:30", "03-15 02:30~03-16 02:30"}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("회차 = %v, want %v", got, want)
		}
	})
}

// TestOccurrences_Q111_PreviousOccurrenceExtendedEnd는 구간 시작 전에 시작한 직전 회차의 늘어난 종료가 구간에 걸치면 포함함을 확인한다.
func TestOccurrences_Q111_PreviousOccurrenceExtendedEnd(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	s := be24Make(t, ny, "2027-03-08", "02:30", "2027-03-09", "02:30", be24Rec("DAILY", ""))
	// 03-14 회차 종료 = 03-15 03:30 EDT(07:30Z). 03-15 회차 시작 = 02:30 EDT(06:30Z).
	// 늘어나지 않았다면 03-14 회차는 06:30Z에 끝나 이 구간에 걸치지 않는다.
	occs := s.Occurrences(be24UTC(t, "2027-03-15T06:40:00Z"), be24UTC(t, "2027-03-15T06:50:00Z"), ny)
	be24WantStarts(t, occs, "2027-03-14", "2027-03-15")

	// 구간이 연장된 종료 뒤(07:30Z)이면 03-14 회차는 제외된다.
	occs = s.Occurrences(be24UTC(t, "2027-03-15T07:30:00Z"), be24UTC(t, "2027-03-15T07:40:00Z"), ny)
	be24WantStarts(t, occs, "2027-03-15")
}

// TestOccurrences_AC23_Q48_UntilInclusive는 종료일에 시작하는 회차까지 포함하고 그 다음 회차는 없음을 확인한다.
func TestOccurrences_AC23_Q48_UntilInclusive(t *testing.T) {
	utc := time.UTC
	t.Run("매일 22:00~다음 날 02:00, 종료일 2027-12-31", func(t *testing.T) {
		s := be24Make(t, utc, "2027-12-30", "22:00", "2027-12-31", "02:00", be24Rec("DAILY", "2027-12-31"))
		occs := s.Occurrences(be24UTC(t, "2027-12-31T00:00:00Z"), be24UTC(t, "2028-01-03T00:00:00Z"), utc)
		be24WantStarts(t, occs, "2027-12-30", "2027-12-31")
		if got := occs[1].EndAt; !got.Equal(be24UTC(t, "2028-01-01T02:00:00Z")) {
			t.Errorf("마지막 회차 종료 = %s", got.Format(time.RFC3339))
		}
	})
	t.Run("매주 월요일 종료일이 월요일", func(t *testing.T) {
		s := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", be24Rec("WEEKLY", "2027-03-15", "MON"))
		occs := s.Occurrences(be24UTC(t, "2027-01-01T00:00:00Z"), be24UTC(t, "2027-12-31T00:00:00Z"), utc)
		be24WantStarts(t, occs, "2027-03-01", "2027-03-08", "2027-03-15")
	})
	t.Run("매주 월요일 종료일이 월요일 전날", func(t *testing.T) {
		s := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", be24Rec("WEEKLY", "2027-03-14", "MON"))
		occs := s.Occurrences(be24UTC(t, "2027-01-01T00:00:00Z"), be24UTC(t, "2027-12-31T00:00:00Z"), utc)
		be24WantStarts(t, occs, "2027-03-01", "2027-03-08")
	})
	t.Run("종료일이 시작 일자와 같으면 첫 회차 하나", func(t *testing.T) {
		s := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", be24Rec("DAILY", "2027-03-01"))
		occs := s.Occurrences(be24UTC(t, "2027-01-01T00:00:00Z"), be24UTC(t, "2027-12-31T00:00:00Z"), utc)
		be24WantStarts(t, occs, "2027-03-01")
	})
	t.Run("조회 구간이 종료일 뒤이면 비어 있다", func(t *testing.T) {
		s := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", be24Rec("DAILY", "2027-03-05"))
		if occs := s.Occurrences(be24UTC(t, "2027-04-01T00:00:00Z"), be24UTC(t, "2027-05-01T00:00:00Z"), utc); len(occs) != 0 {
			t.Errorf("회차 = %v, want 없음", be24Starts(occs))
		}
	})
	t.Run("조회 구간이 첫 회차 앞이면 비어 있다", func(t *testing.T) {
		s := be24Make(t, utc, "2027-03-10", "10:00", "2027-03-10", "11:00", be24Rec("DAILY", ""))
		if occs := s.Occurrences(be24UTC(t, "2027-03-01T00:00:00Z"), be24UTC(t, "2027-03-05T00:00:00Z"), utc); len(occs) != 0 {
			t.Errorf("회차 = %v, want 없음", be24Starts(occs))
		}
	})
}

// TestOccurrences_BR29_HalfOpenBoundary는 조회 구간 [from, to)의 경계(맞닿기만 하면 제외, 길이 0은 시각 포함)를 확인한다.
func TestOccurrences_BR29_HalfOpenBoundary(t *testing.T) {
	utc := time.UTC
	timed := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", nil)
	zero := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "10:00", nil)
	allDay := be24Make(t, utc, "2027-03-01", "", "2027-03-02", "", nil)
	daily := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", be24Rec("DAILY", ""))

	cases := []struct {
		name     string
		s        domain.Schedule
		from, to string
		want     int
	}{
		{"끝 == from 이면 제외", timed, "2027-03-01T11:00:00Z", "2027-03-01T12:00:00Z", 0},
		{"끝 1초 전 from 은 포함", timed, "2027-03-01T10:59:59Z", "2027-03-01T12:00:00Z", 1},
		{"시작 == to 이면 제외", timed, "2027-03-01T09:00:00Z", "2027-03-01T10:00:00Z", 0},
		{"시작 1초 뒤 to 는 포함", timed, "2027-03-01T09:00:00Z", "2027-03-01T10:00:01Z", 1},
		{"구간이 일정을 감싸면 포함", timed, "2027-03-01T00:00:00Z", "2027-03-02T00:00:00Z", 1},
		{"일정이 구간을 감싸면 포함", timed, "2027-03-01T10:20:00Z", "2027-03-01T10:40:00Z", 1},
		{"길이 0: from == 시각 포함", zero, "2027-03-01T10:00:00Z", "2027-03-01T10:01:00Z", 1},
		{"길이 0: to == 시각 제외", zero, "2027-03-01T09:00:00Z", "2027-03-01T10:00:00Z", 0},
		{"길이 0: 시각이 from 앞이면 제외", zero, "2027-03-01T10:00:01Z", "2027-03-01T11:00:00Z", 0},
		{"종일: 끝(종료일 다음 날 0시) == from 이면 제외", allDay, "2027-03-03T00:00:00Z", "2027-03-04T00:00:00Z", 0},
		{"종일: 끝 1초 전 from 은 포함", allDay, "2027-03-02T23:59:59Z", "2027-03-04T00:00:00Z", 1},
		{"종일: 시작일 0시 == to 이면 제외", allDay, "2027-02-28T00:00:00Z", "2027-03-01T00:00:00Z", 0},
		{"반복: 끝 == from 이면 그 회차 제외", daily, "2027-03-01T11:00:00Z", "2027-03-01T23:00:00Z", 0},
		{"반복: 다음 회차 시작 == to 이면 제외", daily, "2027-03-01T12:00:00Z", "2027-03-02T10:00:00Z", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.s.Occurrences(be24UTC(t, c.from), be24UTC(t, c.to), utc)
			if len(got) != c.want {
				t.Errorf("회차 수 = %d (%v), want %d", len(got), be24Starts(got), c.want)
			}
		})
	}

	t.Run("from이 to보다 늦으면 비어 있다", func(t *testing.T) {
		if got := daily.Occurrences(be24UTC(t, "2027-03-02T00:00:00Z"), be24UTC(t, "2027-03-01T00:00:00Z"), utc); got != nil {
			t.Errorf("회차 = %v, want nil", got)
		}
	})
	t.Run("viewer가 nil이면 UTC로 본다", func(t *testing.T) {
		got := allDay.Occurrences(be24UTC(t, "2027-03-01T00:00:00Z"), be24UTC(t, "2027-03-01T01:00:00Z"), nil)
		if len(got) != 1 {
			t.Errorf("회차 수 = %d, want 1", len(got))
		}
	})
}

// TestOccurrences_BR25_AllDayViewerZone은 종일 회차를 보는 회원의 시간대 날짜 구간으로 판정함을 확인한다(Q-22).
func TestOccurrences_BR25_AllDayViewerZone(t *testing.T) {
	seoul, la, ny := mustLoc(t, "Asia/Seoul"), mustLoc(t, "America/Los_Angeles"), mustLoc(t, "America/New_York")

	t.Run("단일 종일 일정", func(t *testing.T) {
		s := be24Make(t, seoul, "2027-01-10", "", "2027-01-10", "", nil)
		cases := []struct {
			name     string
			viewer   *time.Location
			from, to string
			want     int
		}{
			// 서울 01-10 = [01-09 15:00Z, 01-10 15:00Z), 로스앤젤레스 01-10 = [01-10 08:00Z, 01-11 08:00Z)
			{"서울: 01-10 00:00Z는 포함", seoul, "2027-01-10T00:00:00Z", "2027-01-10T01:00:00Z", 1},
			{"LA: 같은 구간은 제외", la, "2027-01-10T00:00:00Z", "2027-01-10T01:00:00Z", 0},
			{"서울: 01-11 00:00Z는 제외", seoul, "2027-01-11T00:00:00Z", "2027-01-11T01:00:00Z", 0},
			{"LA: 01-11 00:00Z는 포함", la, "2027-01-11T00:00:00Z", "2027-01-11T01:00:00Z", 1},
			{"서울: 끝(15:00Z) == from 은 제외", seoul, "2027-01-10T15:00:00Z", "2027-01-10T16:00:00Z", 0},
			{"LA: 시작(08:00Z) == to 는 제외", la, "2027-01-10T07:00:00Z", "2027-01-10T08:00:00Z", 0},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				got := s.Occurrences(be24UTC(t, c.from), be24UTC(t, c.to), c.viewer)
				if len(got) != c.want {
					t.Errorf("회차 수 = %d, want %d", len(got), c.want)
				}
				for _, o := range got {
					if !o.AllDay || o.StartDate.String() != "2027-01-10" || o.EndDateAllDay.String() != "2027-01-10" {
						t.Errorf("회차 = %+v", o)
					}
				}
			})
		}
	})

	t.Run("매일 반복 종일 일정은 같은 UTC 구간에서 viewer마다 다른 회차를 돌려준다", func(t *testing.T) {
		s := be24Make(t, seoul, "2027-01-01", "", "2027-01-01", "", be24Rec("DAILY", ""))
		from, to := be24UTC(t, "2027-01-09T15:00:00Z"), be24UTC(t, "2027-01-10T15:00:00Z")
		be24WantStarts(t, s.Occurrences(from, to, seoul), "2027-01-10")
		be24WantStarts(t, s.Occurrences(from, to, la), "2027-01-09", "2027-01-10")
		be24WantStarts(t, s.Occurrences(from, to, ny), "2027-01-09", "2027-01-10")
	})

	t.Run("여러 날 종일 반복 회차가 구간에 걸친다", func(t *testing.T) {
		s := be24Make(t, seoul, "2027-03-01", "", "2027-03-03", "", be24Rec("WEEKLY", "", "MON"))
		// 03-08 회차(03-08~03-10)가 03-10 한낮(서울)에 걸친다.
		got := s.Occurrences(be24UTC(t, "2027-03-10T03:00:00Z"), be24UTC(t, "2027-03-10T04:00:00Z"), seoul)
		be24WantStarts(t, got, "2027-03-08")
		if got[0].StartDateAllDay.String() != "2027-03-08" || got[0].EndDateAllDay.String() != "2027-03-10" {
			t.Errorf("회차 기간 = %s ~ %s", got[0].StartDateAllDay, got[0].EndDateAllDay)
		}
	})

	t.Run("단일 시각 일정의 시작 일자는 viewer 시간대다", func(t *testing.T) {
		s := be24Make(t, seoul, "2027-03-01", "10:00", "2027-03-01", "11:00", nil) // 01:00Z
		from, to := be24UTC(t, "2027-02-01T00:00:00Z"), be24UTC(t, "2027-04-01T00:00:00Z")
		be24WantStarts(t, s.Occurrences(from, to, seoul), "2027-03-01")
		be24WantStarts(t, s.Occurrences(from, to, ny), "2027-02-28") // 02-28 20:00 EST
	})
}

// TestOccurrences_AC47_WeeklyMultipleWeekdays는 매주 여러 요일 반복의 회차를 확인한다.
func TestOccurrences_AC47_WeeklyMultipleWeekdays(t *testing.T) {
	utc := time.UTC
	s := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", be24Rec("WEEKLY", "", "MON", "WED", "FRI"))
	got := s.Occurrences(be24UTC(t, "2027-03-01T00:00:00Z"), be24UTC(t, "2027-03-15T00:00:00Z"), utc)
	be24WantStarts(t, got, "2027-03-01", "2027-03-03", "2027-03-05", "2027-03-08", "2027-03-10", "2027-03-12")

	t.Run("일요일과 토요일 포함", func(t *testing.T) {
		s := be24Make(t, utc, "2027-03-06", "10:00", "2027-03-06", "11:00", be24Rec("WEEKLY", "", "SUN", "SAT"))
		got := s.Occurrences(be24UTC(t, "2027-03-01T00:00:00Z"), be24UTC(t, "2027-03-15T00:00:00Z"), utc)
		be24WantStarts(t, got, "2027-03-06", "2027-03-07", "2027-03-13", "2027-03-14")
	})
}

// TestOccurrences_BR06_Q141_FirstOccurrenceKeptOutsideWeekdays는 시간대 변경 뒤 시작 요일이 집합에 없어도
// 일정 기간이 첫 회차로 남음을 확인한다(Q-141).
func TestOccurrences_BR06_Q141_FirstOccurrenceKeptOutsideWeekdays(t *testing.T) {
	seoul, ny := mustLoc(t, "Asia/Seoul"), mustLoc(t, "America/New_York")
	s := be24Make(t, seoul, "2027-01-04", "08:00", "2027-01-04", "09:00", be24Rec("WEEKLY", "", "MON"))
	s.Derived = domain.ComputeDerived(s.Period, s.Recurrence, ny, nil)

	got := s.Occurrences(be24UTC(t, "2027-01-01T00:00:00Z"), be24UTC(t, "2027-01-20T00:00:00Z"), ny)
	be24WantStarts(t, got, "2027-01-03", "2027-01-04", "2027-01-11", "2027-01-18")
	// 첫 회차는 일정의 기간 그대로(서울 01-04 08:00 = 01-03 23:00Z)이고 이후는 뉴욕 월요일 18:00(23:00Z)이다.
	for i, w := range []string{"2027-01-03T23:00:00Z", "2027-01-04T23:00:00Z", "2027-01-11T23:00:00Z", "2027-01-18T23:00:00Z"} {
		if !got[i].StartAt.Equal(be24UTC(t, w)) {
			t.Errorf("회차 %d 시작 = %s, want %s", i, got[i].StartAt.Format(time.RFC3339), w)
		}
	}

	// 서울로 돌아오면 입력값(월요일 08:00 KST)으로 복원된다.
	s.Derived = domain.ComputeDerived(s.Period, s.Recurrence, seoul, nil)
	got = s.Occurrences(be24UTC(t, "2027-01-01T00:00:00Z"), be24UTC(t, "2027-01-20T00:00:00Z"), seoul)
	be24WantStarts(t, got, "2027-01-04", "2027-01-11", "2027-01-18")
	for i, o := range got {
		if h := o.StartAt.In(seoul); h.Hour() != 8 || h.Weekday() != time.Monday {
			t.Errorf("회차 %d = %s", i, h)
		}
	}
}

// TestOccurrences_NFR13_UnboundedFarFuture는 무기한 반복도 먼 미래 구간을 구간 안에서만 계산해 돌려줌을 확인한다.
func TestOccurrences_NFR13_UnboundedFarFuture(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	cases := []struct {
		name     string
		start    string
		rec      *domain.RecurrenceInput
		from, to string
		want     []string
	}{
		{"매일", "2027-03-01", be24Rec("DAILY", ""), "5000-06-01T00:00:00Z", "5000-06-02T00:00:00Z", []string{"5000-06-01"}},
		{"매월 30일(6월)", "2027-01-30", be24Rec("MONTHLY", ""), "5000-06-29T00:00:00Z", "5000-07-01T00:00:00Z", []string{"5000-06-30"}},
		{"매월 31일(6월은 30일로 보정)", "2027-01-31", be24Rec("MONTHLY", ""), "5000-06-29T00:00:00Z", "5000-07-01T00:00:00Z", []string{"5000-06-30"}},
		{"매년 2월 29일(5000년은 평년)", "2028-02-29", be24Rec("YEARLY", ""), "5000-02-27T00:00:00Z", "5000-03-01T00:00:00Z", []string{"5000-02-28"}},
		{"매주 월요일", "2027-03-01", be24Rec("WEEKLY", "", "MON"), "5000-06-01T00:00:00Z", "5000-06-08T00:00:00Z", nil},
		{"연도 상한 매년", "9998-12-15", be24Rec("YEARLY", ""), "9998-01-01T00:00:00Z", "9999-12-31T23:59:00Z", []string{"9998-12-15", "9999-12-15"}},
		{"연도 상한 매월", "9999-11-30", be24Rec("MONTHLY", ""), "9999-01-01T00:00:00Z", "9999-12-31T23:59:00Z", []string{"9999-11-30", "9999-12-30"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := be24Make(t, ny, c.start, "10:00", c.start, "11:00", c.rec)
			got := s.Occurrences(be24UTC(t, c.from), be24UTC(t, c.to), ny)
			if c.want == nil { // 매주 월요일: 7일 구간에 정확히 하나, 월요일
				if len(got) != 1 || got[0].StartAt.In(ny).Weekday() != time.Monday {
					t.Fatalf("회차 = %v", be24Starts(got))
				}
				return
			}
			be24WantStarts(t, got, c.want...)
		})
	}
}

// TestOccurrences_BR06_BaseZoneFallback은 계산 시간대를 파생 값 -> 입력 시간대 -> UTC 순으로 정함을 확인한다.
func TestOccurrences_BR06_BaseZoneFallback(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	from, to := be24UTC(t, "2027-03-13T00:00:00Z"), be24UTC(t, "2027-03-16T00:00:00Z")
	base := be24Make(t, ny, "2027-03-13", "02:30", "2027-03-13", "04:00", be24Rec("DAILY", ""))

	t.Run("파생 값의 시간대가 없으면 입력 시간대", func(t *testing.T) {
		s := base
		s.Derived = domain.SeriesDerived{}
		got := s.Occurrences(from, to, time.UTC)
		be24WantStarts(t, got, "2027-03-13", "2027-03-14", "2027-03-15")
		if !got[1].Shifted {
			t.Error("입력 시간대(뉴욕)로 계산하면 03-14 회차는 밀린다")
		}
	})
	t.Run("읽을 수 없는 시간대는 건너뛰고 입력 시간대", func(t *testing.T) {
		s := base
		s.Derived.BaseTimeZone = "Not/AZone"
		if got := s.Occurrences(from, to, time.UTC); len(got) != 3 || !got[1].Shifted {
			t.Errorf("회차 = %v", be24Starts(got))
		}
	})
	t.Run("둘 다 읽을 수 없으면 UTC", func(t *testing.T) {
		s := base
		s.Derived.BaseTimeZone = "Not/AZone"
		s.Period.InputTimeZone = "Not/AZone"
		got := s.Occurrences(from, to, time.UTC)
		if len(got) == 0 {
			t.Fatal("회차가 없다")
		}
		for _, o := range got {
			if o.Shifted {
				t.Errorf("UTC에는 DST가 없다: %+v", o)
			}
		}
	})
}

// TestOccurrences_BR28_UnknownFrequency는 알 수 없는 주기는 첫 회차만 돌려줌을 확인한다(방어 경로).
func TestOccurrences_BR28_UnknownFrequency(t *testing.T) {
	utc := time.UTC
	s := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", be24Rec("DAILY", ""))
	r := *s.Recurrence
	r.Frequency = "BOGUS"
	s.Recurrence = &r
	got := s.Occurrences(be24UTC(t, "2027-03-01T00:00:00Z"), be24UTC(t, "2027-03-10T00:00:00Z"), utc)
	be24WantStarts(t, got, "2027-03-01")
}
