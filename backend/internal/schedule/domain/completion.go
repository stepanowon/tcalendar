package domain

import (
	"slices"
	"time"

	"tcalendar/backend/internal/schedule/domain/localtime"
)

// CompletionsToClear는 기간이나 반복 규칙을 수정할 때 지워질 완료 기록(회차 시작 일자)을 돌려준다(BR-60).
// 새 규칙으로 계산한 회차 시작 일자와 일치하지 않는 기록이 지워지며, 중복은 하나로 보고 오름차순이다.
//
//   - 시각만 바꾼 수정: 회차 시작 일자가 그대로라 빈 결과다(AC-25, AC-86).
//   - 시작 요일·일자를 바꾼 수정: 새 회차 시작 일자와 일치하지 않는 기록이다.
//   - newRule이 nil(반복을 없애 단일 일정): 모든 기록이다.
//
// newPeriod와 newRule은 저장하려는 새 값이고 newBase는 그 저장 때 소유자의 현재 시간대다
// (저장하면 입력 시간대 = 계산 시간대가 된다, 데이터 모델 5.3절). 기록 수 확인(Q-113, Q-139)은
// 호출한 쪽이 이 결과의 길이로 한다. 이전 일정 값은 필요하지 않다.
func CompletionsToClear(newPeriod SchedulePeriod, newRule *RecurrenceRule, newBase *time.Location, completionDates []localtime.Date) []localtime.Date {
	var calc seriesCalc
	if newRule != nil {
		calc = newSeriesCalc(newPeriod, *newRule, newBase)
	}
	seen := make(map[localtime.Date]struct{}, len(completionDates))
	var out []localtime.Date
	for _, d := range completionDates {
		if _, dup := seen[d]; dup {
			continue
		}
		seen[d] = struct{}{}
		if newRule == nil || !calc.isStart(d) {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, localtime.Date.Compare)
	return out
}
