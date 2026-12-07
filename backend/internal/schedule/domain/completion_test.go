package domain_test

import (
	"slices"
	"testing"
	"time"
	_ "time/tzdata"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// TestCompletionsToClear_AC25_AC86_BR60는 기간·반복 규칙 수정 때 지워질 완료 기록을 확인한다(완료 조건 4).
func TestCompletionsToClear_AC25_AC86_BR60(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	records := func(t *testing.T, ss ...string) []localtime.Date {
		out := make([]localtime.Date, 0, len(ss))
		for _, s := range ss {
			out = append(out, be24Parse(t, s))
		}
		return out
	}
	// 수정 전: 2027-03-03(수) 매주 수요일 10:00~11:00, 3/3과 3/10 회차 완료.
	existing := records(t, "2027-03-03", "2027-03-10")

	cases := []struct {
		name       string
		sd, st     string
		ed, et     string
		rec        *domain.RecurrenceInput
		completion []string
		want       []string
	}{
		{"시각만 바꿈(AC-25, AC-86)", "2027-03-03", "14:00", "2027-03-03", "15:00", be24Rec("WEEKLY", "", "WED"), nil, nil},
		{"시작을 목요일로 바꿈", "2027-03-04", "10:00", "2027-03-04", "11:00", be24Rec("WEEKLY", "", "THU"), nil, []string{"2027-03-03", "2027-03-10"}},
		{"요일을 추가하면 기존 기록은 유지", "2027-03-03", "10:00", "2027-03-03", "11:00", be24Rec("WEEKLY", "", "WED", "THU"), nil, nil},
		{"종료일이 기록 앞이면 뒤 기록만 삭제", "2027-03-03", "10:00", "2027-03-03", "11:00", be24Rec("WEEKLY", "2027-03-09", "WED"), nil, []string{"2027-03-10"}},
		{"주기를 매일로 바꾸면 기록은 모두 유지", "2027-03-03", "10:00", "2027-03-03", "11:00", be24Rec("DAILY", ""), nil, nil},
		{"시작 일자가 기록 뒤로 이동", "2027-03-11", "10:00", "2027-03-11", "11:00", be24Rec("DAILY", ""), nil, []string{"2027-03-03", "2027-03-10"}},
		{"중복과 순서는 정리", "2027-03-04", "10:00", "2027-03-04", "11:00", be24Rec("WEEKLY", "", "THU"),
			[]string{"2027-03-10", "2027-03-03", "2027-03-10", "2027-03-04"}, []string{"2027-03-03", "2027-03-10"}},
		{"기록이 없으면 지울 것이 없다", "2027-03-04", "10:00", "2027-03-04", "11:00", be24Rec("WEEKLY", "", "THU"), []string{}, nil},
		{"종일로 바꿔도 시작 일자가 같으면 유지", "2027-03-03", "", "2027-03-03", "", be24Rec("WEEKLY", "", "WED"), nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := be24Make(t, ny, c.sd, c.st, c.ed, c.et, c.rec)
			recs := existing
			if c.completion != nil {
				recs = records(t, c.completion...)
			}
			got := domain.CompletionsToClear(s.Period, s.Recurrence, ny, recs)
			if !slices.Equal(got, records(t, c.want...)) && (len(got) != 0 || len(c.want) != 0) {
				t.Errorf("지울 기록 = %v, want %v", got, c.want)
			}
			// 일치 수와 지울 수는 서로 보완이다(중복 제외).
			uniq := map[localtime.Date]struct{}{}
			for _, d := range recs {
				uniq[d] = struct{}{}
			}
			if d := domain.ComputeDerived(s.Period, s.Recurrence, ny, recs); d.MatchedCompletionCount+len(got) != len(uniq) {
				t.Errorf("일치 %d + 삭제 %d != 기록 %d", d.MatchedCompletionCount, len(got), len(uniq))
			}
		})
	}

	t.Run("반복을 없애면 모든 기록(AC-25 셋째)", func(t *testing.T) {
		s := be24Make(t, ny, "2027-03-03", "10:00", "2027-03-03", "11:00", nil)
		got := domain.CompletionsToClear(s.Period, nil, ny, records(t, "2027-03-10", "2027-03-03", "2027-03-10"))
		if want := records(t, "2027-03-03", "2027-03-10"); !slices.Equal(got, want) {
			t.Errorf("지울 기록 = %v, want %v", got, want)
		}
	})
	t.Run("시간대가 달라 시작 일자가 바뀌어도 새 기준으로 판정", func(t *testing.T) {
		// 서울 입력 2027-01-04 08:00 매주 월요일을 뉴욕 시간대로 저장하면 입력값이 새 기준이 된다.
		seoul := mustLoc(t, "Asia/Seoul")
		s := be24Make(t, seoul, "2027-01-04", "08:00", "2027-01-04", "09:00", be24Rec("WEEKLY", "", "MON"))
		got := domain.CompletionsToClear(s.Period, s.Recurrence, seoul, records(t, "2027-01-04", "2027-01-03"))
		if want := records(t, "2027-01-03"); !slices.Equal(got, want) {
			t.Errorf("지울 기록 = %v, want %v", got, want)
		}
	})
	t.Run("nil 규칙이고 기록이 없으면 빈 결과", func(t *testing.T) {
		if got := domain.CompletionsToClear(domain.SchedulePeriod{}, nil, time.UTC, nil); len(got) != 0 {
			t.Errorf("지울 기록 = %v", got)
		}
	})
}
