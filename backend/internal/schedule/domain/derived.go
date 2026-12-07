package domain

import (
	"time"

	"tcalendar/backend/internal/schedule/domain/localtime"
)

// BaseLocalRange는 시각 일정의 기준 현지 시작·종료 일시를 계산 시간대 base로 정한다
// (BR-06, Q-225, 데이터 모델 5.3절). 회차 계산과 시간대 변경 재계산의 기준이다.
//
//   - base가 입력 시간대와 같으면 입력 현지 일시(InputStart, InputEnd) 그대로다.
//   - 다르면 입력값을 입력 시간대에서 BR-61로 정한 첫 회차의 절대 시각(StartAt, EndAt)을 base의
//     현지 일시로 바꾼 값이다.
//
// 어느 경우든 직전 기준에서 환산하지 않으므로 시간대를 여러 번 바꿔도 오차가 쌓이지 않고, 입력 시간대로
// 돌아오면 입력값이 복원된다. 매주 반복의 요일 집합은 바꾸지 않는다(BR-06). 종일 일정은 날짜 그대로
// (시작일 0시, 종료일 0시)를 돌려준다.
func BaseLocalRange(p SchedulePeriod, base *time.Location) (start, end localtime.LocalDateTime) {
	if p.AllDay {
		return localtime.LocalDateTime{Date: p.StartDate}, localtime.LocalDateTime{Date: p.EndDate}
	}
	if base == nil {
		base = time.UTC
	}
	if p.InputTimeZone != "" && p.InputTimeZone == base.String() {
		return p.InputStart, p.InputEnd
	}
	return localtime.ToLocal(p.StartAt, base), localtime.ToLocal(p.EndAt, base)
}

// ComputeDerived는 반복 일정의 조회용 파생 값을 계산한다(데이터 모델 5.4절, 아키텍처 7.3절).
// 일정 저장과 시각 반복 일정의 시간대 변경 때 다시 계산한다.
//
//   - BaseTimeZone: 시각 반복이면 baseLoc의 이름(종일·단일은 빈 값, 데이터 모델 ck_schedules_input_*).
//   - LastEndAt, LastEndDate, OccurrenceCount: 종료일이 있을 때만. 마지막 회차의 종료(밀린 시작만큼
//     늘어난 종료 포함, 시각은 LastEndAt, 종일은 LastEndDate)와 총 회차 수다. 첫 회차는 항상 회차다(Q-141).
//   - MatchedCompletionCount: 중복을 뺀 완료 기록 중 실제 회차 시작 일자와 일치하는 수(BR-06, Q-138).
//
// 반복 규칙이 없으면(단일 일정) 빈 값이다.
func ComputeDerived(period SchedulePeriod, rule *RecurrenceRule, baseLoc *time.Location, completionDates []localtime.Date) SeriesDerived {
	if rule == nil {
		return SeriesDerived{}
	}
	c := newSeriesCalc(period, *rule, baseLoc)
	var d SeriesDerived
	if !period.AllDay {
		d.BaseTimeZone = c.base.String()
	}

	if rule.End.Type == EndUntilDate {
		count, last := 1, c.d0
		c.eachStart(c.d0, rule.End.UntilDate, func(day localtime.Date) bool {
			count++
			last = day
			return true
		})
		d.OccurrenceCount = count
		o := c.occurrenceAt(last)
		if period.AllDay {
			d.LastEndDate = o.EndDateAllDay
		} else {
			d.LastEndAt = o.EndAt
		}
	}

	seen := make(map[localtime.Date]struct{}, len(completionDates))
	for _, day := range completionDates {
		if _, dup := seen[day]; dup {
			continue
		}
		seen[day] = struct{}{}
		if c.isStart(day) {
			d.MatchedCompletionCount++
		}
	}
	return d
}
