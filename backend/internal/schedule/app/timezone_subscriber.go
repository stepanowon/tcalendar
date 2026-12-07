package app

import (
	"context"
	"fmt"
	"time"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// TimeZoneSubscribers는 회원 시간대 변경 이벤트를 받는 일정 구독자다(UC-03, BR-06, ADR-08).
// 발행자(member Profile.Update)의 트랜잭션 안에서 실행되므로 트랜잭션을 시작하지 않는다(DEP-05).
type TimeZoneSubscribers struct {
	schedules   Schedules
	completions Completions
	clock       Clock
}

// NewTimeZoneSubscribers는 시간대 변경 구독자를 만든다.
func NewTimeZoneSubscribers(schedules Schedules, completions Completions, clock Clock) *TimeZoneSubscribers {
	return &TimeZoneSubscribers{schedules: schedules, completions: completions, clock: clock}
}

// OnMemberTimeZoneChanged는 소유자의 시각 반복 일정을 새 시간대 기준으로 다시 계산한다(BR-06, Q-138, Q-189).
//
//  1. 시각 반복 일정을 id 오름차순으로 FOR UPDATE 잠근다(회원 행은 발행자가 이미 잠갔다, Q-186).
//  2. 일정마다 계산 시간대(base_time_zone)와 파생 값(판정 구간, 총 회차 수, 일치 완료 수)을 새 시간대로 다시 계산해 저장한다.
//
// 입력 값(input_*), 절대 시각(start_at, end_at), 요일 집합, 완료 기록은 바꾸지 않는다(Q-189). 완료 기록 중
// 새 회차 시작 일자와 어긋나는 것은 지우지 않고 일치 수에서만 빠진다. 종일 일정과 단일 일정은 대상이 아니다.
// 어느 단계든 실패하면 오류를 돌려주고, 발행자가 시간대 변경 전체를 되돌린다.
func (s *TimeZoneSubscribers) OnMemberTimeZoneChanged(ctx context.Context, e memberapi.MemberTimeZoneChanged) error {
	loc, err := time.LoadLocation(e.New)
	if err != nil {
		return fmt.Errorf("load time zone: %w", err)
	}
	schedules, err := s.schedules.LockOwnerTimedRecurring(ctx, e.MemberID)
	if err != nil {
		return fmt.Errorf("lock timed recurring schedules: %w", err)
	}
	if len(schedules) == 0 {
		return nil
	}
	records, err := s.completions.ListByOwnerTimedRecurring(ctx, e.MemberID)
	if err != nil {
		return fmt.Errorf("list completions: %w", err)
	}
	datesBySchedule := make(map[uuid.UUID][]localtime.Date, len(schedules))
	for _, c := range records {
		datesBySchedule[c.ScheduleID] = append(datesBySchedule[c.ScheduleID], c.OccurrenceDate)
	}

	now := s.clock.Now()
	for _, sch := range schedules {
		derived := domain.ComputeDerived(sch.Period, sch.Recurrence, loc, datesBySchedule[sch.ID])
		if err := s.schedules.UpdateBaseTimeZone(ctx, e.MemberID, sch.ID, derived, now); err != nil {
			return fmt.Errorf("update base time zone: %w", err)
		}
	}
	return nil
}
