package domain

import "tcalendar/backend/internal/schedule/domain/localtime"

// OccurrenceStartingOn은 반복 일정에서 시작 일자가 d인 회차를 돌려준다(EP-43의 occurrenceStartDate, 완료 기록의 키).
// d는 계산 시간대(소유자 현재 시간대)의 회차 시작 일자다. 회차가 아니면 false다. 단일 일정은 항상 false다.
// 종일 회차의 판정과 첫 회차(요일 집합과 무관, Q-141)는 회차 계산과 같다.
func (s Schedule) OccurrenceStartingOn(d localtime.Date) (Occurrence, bool) {
	if s.Recurrence == nil {
		return Occurrence{}, false
	}
	c := newSeriesCalc(s.Period, *s.Recurrence, s.baseLocation())
	if !c.isStart(d) {
		return Occurrence{}, false
	}
	return c.occurrenceAt(d), true
}
