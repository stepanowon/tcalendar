package domain

import (
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/domain/localtime"
)

// SeriesDerived는 반복 일정의 조회용 파생 값 자리다(데이터 모델 5.4절). BE-24가 계산해 채운다.
type SeriesDerived struct {
	// BaseTimeZone은 파생 값을 계산한 시간대(소유자 현재 시간대의 사본)다.
	BaseTimeZone string
	// LastEndAt은 마지막 회차의 종료(시각 반복, 종료일이 있을 때만)다.
	LastEndAt time.Time
	// LastEndDate는 마지막 회차의 종료 일자(종일 반복, 종료일이 있을 때만)다.
	LastEndDate localtime.Date
	// OccurrenceCount는 총 회차 수(종료일이 있을 때만)다.
	OccurrenceCount int
	// MatchedCompletionCount는 현재 회차 시작 일자 집합과 일치하는 완료 기록 수다.
	MatchedCompletionCount int
}

// Schedule은 회원이 소유한 일정이다(BR-18~BR-28). 반복 일정은 1건과 반복 규칙으로 저장하고
// 회차는 저장하지 않는다(BR-27).
type Schedule struct {
	ID         uuid.UUID
	OwnerID    uuid.UUID
	CategoryID uuid.UUID
	Title      Title
	Memo       Memo
	Period     SchedulePeriod
	// Recurrence는 반복 규칙이다. nil이면 단일 일정이다.
	Recurrence *RecurrenceRule
	// CompletedAt은 단일 일정의 완료 시각이다. nil이면 미완료다(BR-24). 반복 일정의 완료 기록은 별도다.
	CompletedAt *time.Time
	// Derived는 반복 일정의 파생 값이다. BE-24가 채운다.
	Derived   SeriesDerived
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewSchedule은 검증을 마친 입력으로 새 일정을 만든다. 파생 값은 비워 둔다.
func NewSchedule(id, ownerID uuid.UUID, v ValidatedSchedule, now time.Time) Schedule {
	return Schedule{
		ID:         id,
		OwnerID:    ownerID,
		CategoryID: v.CategoryID,
		Title:      v.Title,
		Memo:       v.Memo,
		Period:     v.Period,
		Recurrence: v.Recurrence,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

// IsRecurring는 반복 일정인지 알려 준다.
func (s Schedule) IsRecurring() bool { return s.Recurrence != nil }
