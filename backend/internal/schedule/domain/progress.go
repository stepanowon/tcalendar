package domain

import (
	"time"

	"tcalendar/backend/internal/schedule/domain/localtime"
)

// Progress는 일정의 진행 상태다(도메인 4.4절 ProgressStatus). 완료만 저장하고 나머지는 계산한다.
type Progress string

// 진행 상태 값.
const (
	ProgressNotStarted Progress = "NOT_STARTED"
	ProgressInProgress Progress = "IN_PROGRESS"
	ProgressCompleted  Progress = "COMPLETED"
	ProgressOverdue    Progress = "OVERDUE"
)

// OccurrenceProgress는 단일 일정 또는 반복 회차의 진행 상태를 판정한다(BR-25).
//
//  1. 완료 표시가 있으면 완료(반복 회차는 회차 시작 일자 기록이 있는 경우)
//  2. 현재 < 시작이면 시작 전
//  3. 시작 <= 현재 < 종료이면 진행 중
//  4. 현재 >= 종료이면 기한 초과
//
// 시각 회차는 절대 시각으로, 종일 회차는 보는 회원(viewer)의 시간대에서 시작일 0시 ~ 종료일 24시로 비교한다.
func OccurrenceProgress(o Occurrence, completed bool, now time.Time, viewer *time.Location) Progress {
	if completed {
		return ProgressCompleted
	}
	if viewer == nil {
		viewer = time.UTC
	}
	start, end := o.instants(viewer)
	return progressIn(start, end, now)
}

// SingleProgress는 단일 일정의 진행 상태를 판정한다(BR-25). completed는 completed_at 유무다.
func SingleProgress(p SchedulePeriod, completed bool, now time.Time, viewer *time.Location) Progress {
	if viewer == nil {
		viewer = time.UTC
	}
	return OccurrenceProgress(singleOccurrence(p, viewer), completed, now, viewer)
}

// SeriesProgress는 목록에서 반복 일정 전체의 진행 상태를 판정한다(BR-26, 데이터 모델 5.4절).
// 판정 기간은 첫 회차 시작 ~ 마지막 회차 종료(밀린 시작만큼 늘어난 종료 포함, 무기한이면 끝 없음)다.
//
//   - 현재 < 첫 회차 시작: 시작 전
//   - 무기한이거나 현재 < 마지막 회차 종료: 진행 중(무기한은 완료·기한 초과가 되지 않는다)
//   - 그 뒤: 일치하는 완료 기록 수가 총 회차 수 이상이면 완료, 아니면 기한 초과
//
// derived는 현재 규칙 기준으로 계산한 값이어야 한다(일치하지 않는 기록은 판정에 쓰이지 않는다, BR-06).
func SeriesProgress(period SchedulePeriod, rule RecurrenceRule, derived SeriesDerived, now time.Time, viewer *time.Location) Progress {
	if viewer == nil {
		viewer = time.UTC
	}
	var first, last time.Time
	if period.AllDay {
		first = localtime.StartOfDay(period.StartDate, viewer)
		last = localtime.StartOfDay(derived.LastEndDate.AddDays(1), viewer)
	} else {
		first, last = period.StartAt, derived.LastEndAt
	}
	if now.Before(first) {
		return ProgressNotStarted
	}
	if rule.End.Type != EndUntilDate || now.Before(last) {
		return ProgressInProgress
	}
	if derived.MatchedCompletionCount >= derived.OccurrenceCount {
		return ProgressCompleted
	}
	return ProgressOverdue
}

// progressIn은 [start, end) 기간에 대한 현재 시각의 상태(완료 제외)다.
func progressIn(start, end, now time.Time) Progress {
	switch {
	case now.Before(start):
		return ProgressNotStarted
	case now.Before(end):
		return ProgressInProgress
	default:
		return ProgressOverdue
	}
}
