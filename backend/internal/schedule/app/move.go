package app

import (
	"context"
	"fmt"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
)

// MoveSchedule은 단일 일정을 드래그로 옮긴다(EP-47, UC-10, FR-25). 새 현지 시작만 받아 현지 길이를 유지하고,
// 한 트랜잭션에서 일정 FOR UPDATE → 이동 기간 계산(BR-61 해석, 시작 > 종료 거부) → 기간 저장 순으로 실행한다.
// 거부하면 아무것도 저장하지 않아 원래 기간이 남는다(AC-90, Q-140). DST 사전 안내는 없다.
//
// 반복 일정은 SCHEDULE_NOT_MOVABLE(BR-23), 종일 ↔ 시각 전환은 startTime의 ALL_DAY_CONVERSION_NOT_ALLOWED(Q-87)다.
// 없거나 남의 일정은 SCHEDULE_NOT_FOUND다(BR-20, Q-94). 응답은 옮긴 일정(period, progressStatus 포함)이다.
func (s *ScheduleService) MoveSchedule(ctx context.Context, ownerID, id uuid.UUID, in domain.MoveInput) (ScheduleView, error) {
	var out ScheduleView
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		loc, err := s.ownerLocation(ctx, ownerID)
		if err != nil {
			return err
		}
		cur, err := s.d.Schedules.LockForUpdate(ctx, ownerID, id)
		if err != nil {
			return scheduleNotFound("lock schedule", err)
		}
		period, err := cur.MovedPeriod(in, loc)
		if err != nil {
			return err
		}
		now := s.d.Clock.Now()
		if err := s.d.Schedules.MovePeriod(ctx, ownerID, id, period, now); err != nil {
			return scheduleNotFound("move schedule", err)
		}
		cat, unknown, err := s.ownerCategory(ctx, ownerID, &cur.CategoryID, false)
		if err != nil {
			return err
		}
		if unknown { // 외래 키가 막으므로 일어나지 않는다. 존재 여부와 달리 서버 오류다.
			return fmt.Errorf("get category of schedule: %w", ErrNotFound)
		}
		cur.Period, cur.UpdatedAt = period, now
		out = newScheduleViewAt(cur, cat, loc, now, nil, false)
		return nil
	})
	if err != nil {
		return ScheduleView{}, err
	}
	return out, nil
}
