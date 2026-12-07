package domain_test

import (
	"testing"
	"time"
	_ "time/tzdata"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// TestSingleProgress_AC31_AC33_BR25는 단일 일정의 진행 상태 판정표를 확인한다.
func TestSingleProgress_AC31_AC33_BR25(t *testing.T) {
	utc := time.UTC
	s := be24Make(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", nil)
	cases := []struct {
		name      string
		now       string
		completed bool
		want      domain.Progress
	}{
		{"시작 1초 전", "2027-03-01T09:59:59Z", false, domain.ProgressNotStarted},
		{"시작 시각", "2027-03-01T10:00:00Z", false, domain.ProgressInProgress},
		{"종료 1초 전", "2027-03-01T10:59:59Z", false, domain.ProgressInProgress},
		{"종료 시각", "2027-03-01T11:00:00Z", false, domain.ProgressOverdue},
		{"종료 한참 뒤", "2027-04-01T00:00:00Z", false, domain.ProgressOverdue},
		{"시작 전에도 완료 표시 가능(AC-31)", "2027-03-01T09:00:00Z", true, domain.ProgressCompleted},
		{"진행 중 완료", "2027-03-01T10:30:00Z", true, domain.ProgressCompleted},
		{"기한 초과 뒤 완료", "2027-04-01T00:00:00Z", true, domain.ProgressCompleted},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := domain.SingleProgress(s.Period, c.completed, be24UTC(t, c.now), utc); got != c.want {
				t.Errorf("상태 = %s, want %s", got, c.want)
			}
		})
	}
	t.Run("viewer가 nil이면 UTC", func(t *testing.T) {
		if got := domain.SingleProgress(s.Period, false, be24UTC(t, "2027-03-01T10:00:00Z"), nil); got != domain.ProgressInProgress {
			t.Errorf("상태 = %s", got)
		}
	})
}

// TestSingleProgress_AC34_Q22_AllDayViewerZone은 종일 일정을 보는 사람의 시간대로 판정함을 확인한다.
func TestSingleProgress_AC34_Q22_AllDayViewerZone(t *testing.T) {
	seoul, ny := mustLoc(t, "Asia/Seoul"), mustLoc(t, "America/New_York")
	s := be24Make(t, seoul, "2027-01-10", "", "2027-01-10", "", nil)
	now := be24UTC(t, "2027-01-10T04:00:00Z") // 서울 01-10 13:00, 뉴욕 01-09 23:00
	if got := domain.SingleProgress(s.Period, false, now, seoul); got != domain.ProgressInProgress {
		t.Errorf("서울 = %s, want IN_PROGRESS", got)
	}
	if got := domain.SingleProgress(s.Period, false, now, ny); got != domain.ProgressNotStarted {
		t.Errorf("뉴욕 = %s, want NOT_STARTED", got)
	}
	// 경계: 서울 01-11 00:00 = 01-10 15:00Z에 기한 초과.
	if got := domain.SingleProgress(s.Period, false, be24UTC(t, "2027-01-10T14:59:59Z"), seoul); got != domain.ProgressInProgress {
		t.Errorf("서울 종료 1초 전 = %s", got)
	}
	if got := domain.SingleProgress(s.Period, false, be24UTC(t, "2027-01-10T15:00:00Z"), seoul); got != domain.ProgressOverdue {
		t.Errorf("서울 종료 시각 = %s", got)
	}
}

// TestOccurrenceProgress_AC32_AC47_AC81_BR25는 캘린더 회차별 판정을 확인한다.
func TestOccurrenceProgress_AC32_AC47_AC81_BR25(t *testing.T) {
	utc := time.UTC
	t.Run("AC-81 매일 09:00~10:00, 03-01만 완료, 현재 03-03 12:00", func(t *testing.T) {
		s := be24Make(t, utc, "2027-03-01", "09:00", "2027-03-01", "10:00", be24Rec("DAILY", ""))
		done := map[localtime.Date]bool{be24Date(2027, 3, 1): true}
		now := be24UTC(t, "2027-03-03T12:00:00Z")
		occs := s.Occurrences(be24UTC(t, "2027-03-01T00:00:00Z"), be24UTC(t, "2027-03-06T00:00:00Z"), utc)
		want := []domain.Progress{domain.ProgressCompleted, domain.ProgressOverdue, domain.ProgressOverdue, domain.ProgressNotStarted, domain.ProgressNotStarted}
		if len(occs) != len(want) {
			t.Fatalf("회차 = %v", be24Starts(occs))
		}
		for i, o := range occs {
			if got := domain.OccurrenceProgress(o, done[o.StartDate], now, utc); got != want[i] {
				t.Errorf("%s = %s, want %s", o.StartDate, got, want[i])
			}
		}
	})
	t.Run("AC-47 매주 수요일 월뷰", func(t *testing.T) {
		s := be24Make(t, utc, "2027-03-03", "10:00", "2027-03-03", "11:00", be24Rec("WEEKLY", "", "WED"))
		done := map[localtime.Date]bool{be24Date(2027, 3, 3): true}
		now := be24UTC(t, "2027-03-15T00:00:00Z")
		occs := s.Occurrences(be24UTC(t, "2027-03-01T00:00:00Z"), be24UTC(t, "2027-04-01T00:00:00Z"), utc)
		be24WantStarts(t, occs, "2027-03-03", "2027-03-10", "2027-03-17", "2027-03-24", "2027-03-31")
		want := []domain.Progress{domain.ProgressCompleted, domain.ProgressOverdue, domain.ProgressNotStarted, domain.ProgressNotStarted, domain.ProgressNotStarted}
		for i, o := range occs {
			if got := domain.OccurrenceProgress(o, done[o.StartDate], now, utc); got != want[i] {
				t.Errorf("%s = %s, want %s", o.StartDate, got, want[i])
			}
		}
	})
	t.Run("종일 회차는 viewer 시간대로 판정, viewer nil은 UTC", func(t *testing.T) {
		seoul := mustLoc(t, "Asia/Seoul")
		s := be24Make(t, seoul, "2027-01-10", "", "2027-01-10", "", be24Rec("DAILY", ""))
		occs := s.Occurrences(be24UTC(t, "2027-01-10T00:00:00Z"), be24UTC(t, "2027-01-10T01:00:00Z"), seoul)
		now := be24UTC(t, "2027-01-10T00:00:00Z")
		if got := domain.OccurrenceProgress(occs[0], false, now, seoul); got != domain.ProgressInProgress {
			t.Errorf("서울 = %s", got)
		}
		if got := domain.OccurrenceProgress(occs[0], false, now, nil); got != domain.ProgressInProgress {
			t.Errorf("nil = %s", got)
		}
		if got := domain.OccurrenceProgress(occs[0], false, be24UTC(t, "2027-01-09T23:59:00Z"), nil); got != domain.ProgressNotStarted {
			t.Errorf("UTC 01-09 23:59 = %s", got)
		}
	})
}

// TestSeriesProgress_AC42_BR26는 목록의 반복 일정 전체 판정을 확인한다.
func TestSeriesProgress_AC42_BR26(t *testing.T) {
	utc, seoul, la := time.UTC, mustLoc(t, "Asia/Seoul"), mustLoc(t, "America/Los_Angeles")
	mk := func(t *testing.T, loc *time.Location, sd, st, ed, et string, rec *domain.RecurrenceInput, done ...string) (domain.Schedule, domain.SeriesDerived) {
		s := be24Make(t, loc, sd, st, ed, et, rec)
		recs := make([]localtime.Date, 0, len(done))
		for _, d := range done {
			recs = append(recs, be24Parse(t, d))
		}
		return s, domain.ComputeDerived(s.Period, s.Recurrence, loc, recs)
	}
	rec := be24Rec("DAILY", "2027-03-03")

	cases := []struct {
		name string
		done []string
		now  string
		want domain.Progress
	}{
		{"첫 회차 시작 전", nil, "2027-03-01T09:59:59Z", domain.ProgressNotStarted},
		{"첫 회차 시작 시각", nil, "2027-03-01T10:00:00Z", domain.ProgressInProgress},
		{"마지막 회차 종료 1초 전(완료 기록 모두 있어도 진행 중)", []string{"2027-03-01", "2027-03-02", "2027-03-03"}, "2027-03-03T10:59:59Z", domain.ProgressInProgress},
		{"X: 종료 뒤 미완료 회차 있음", []string{"2027-03-01", "2027-03-02"}, "2027-03-03T11:00:00Z", domain.ProgressOverdue},
		{"Y: 종료 뒤 모든 회차 완료", []string{"2027-03-01", "2027-03-02", "2027-03-03"}, "2027-03-03T11:00:00Z", domain.ProgressCompleted},
		{"일치하지 않는 기록은 세지 않는다", []string{"2027-03-01", "2027-03-02", "2027-03-09"}, "2027-04-01T00:00:00Z", domain.ProgressOverdue},
		{"기록이 없으면 기한 초과", nil, "2027-04-01T00:00:00Z", domain.ProgressOverdue},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, d := mk(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", rec, c.done...)
			if got := domain.SeriesProgress(s.Period, *s.Recurrence, d, be24UTC(t, c.now), utc); got != c.want {
				t.Errorf("상태 = %s, want %s", got, c.want)
			}
		})
	}

	t.Run("Z: 무기한은 첫 회차 뒤 계속 진행 중", func(t *testing.T) {
		s, d := mk(t, utc, "2027-03-01", "10:00", "2027-03-01", "11:00", be24Rec("DAILY", ""), "2027-03-01")
		if got := domain.SeriesProgress(s.Period, *s.Recurrence, d, be24UTC(t, "2040-01-01T00:00:00Z"), utc); got != domain.ProgressInProgress {
			t.Errorf("상태 = %s", got)
		}
		if got := domain.SeriesProgress(s.Period, *s.Recurrence, d, be24UTC(t, "2027-02-01T00:00:00Z"), nil); got != domain.ProgressNotStarted {
			t.Errorf("시작 전 = %s", got)
		}
	})

	t.Run("종일 반복은 viewer 시간대로 판정", func(t *testing.T) {
		s, d := mk(t, seoul, "2027-03-01", "", "2027-03-01", "", be24Rec("DAILY", "2027-03-02"))
		// 서울 기준 판정 기간 = [02-28 15:00Z, 03-02 15:00Z)
		cases := []struct {
			viewer *time.Location
			now    string
			want   domain.Progress
		}{
			{seoul, "2027-02-28T14:59:59Z", domain.ProgressNotStarted},
			{seoul, "2027-02-28T15:00:00Z", domain.ProgressInProgress},
			{seoul, "2027-03-02T14:59:59Z", domain.ProgressInProgress},
			{seoul, "2027-03-02T15:00:00Z", domain.ProgressOverdue},
			{la, "2027-03-02T15:00:00Z", domain.ProgressInProgress}, // LA 판정 기간 = [03-01 08:00Z, 03-03 08:00Z)
			{la, "2027-03-01T07:59:59Z", domain.ProgressNotStarted},
			{la, "2027-03-03T08:00:00Z", domain.ProgressOverdue},
		}
		for _, c := range cases {
			if got := domain.SeriesProgress(s.Period, *s.Recurrence, d, be24UTC(t, c.now), c.viewer); got != c.want {
				t.Errorf("%s %s = %s, want %s", c.viewer, c.now, got, c.want)
			}
		}
		s2, d2 := mk(t, seoul, "2027-03-01", "", "2027-03-01", "", be24Rec("DAILY", "2027-03-02"), "2027-03-01", "2027-03-02")
		if got := domain.SeriesProgress(s2.Period, *s2.Recurrence, d2, be24UTC(t, "2027-04-01T00:00:00Z"), seoul); got != domain.ProgressCompleted {
			t.Errorf("모두 완료 = %s", got)
		}
	})

	t.Run("뉴욕 전환일 회차가 마지막이면 늘어난 종료까지 진행 중", func(t *testing.T) {
		ny := mustLoc(t, "America/New_York")
		s, d := mk(t, ny, "2027-03-13", "02:30", "2027-03-13", "04:00", be24Rec("DAILY", "2027-03-14"))
		// 마지막 회차 03-14 03:30~05:00 EDT(09:00Z). 늘어나지 않았다면 04:00 EDT(08:00Z)에 끝난다.
		if got := domain.SeriesProgress(s.Period, *s.Recurrence, d, be24UTC(t, "2027-03-14T08:30:00Z"), ny); got != domain.ProgressInProgress {
			t.Errorf("08:30Z = %s", got)
		}
		if got := domain.SeriesProgress(s.Period, *s.Recurrence, d, be24UTC(t, "2027-03-14T09:00:00Z"), ny); got != domain.ProgressOverdue {
			t.Errorf("09:00Z = %s", got)
		}
	})
}
