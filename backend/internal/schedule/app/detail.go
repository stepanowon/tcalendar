package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// scheduleNotFound는 저장소의 ErrNotFound를 SCHEDULE_NOT_FOUND로 바꾼다(BR-12, Q-94). 그 외 오류는 op로 감싼다.
func scheduleNotFound(op string, err error) error {
	if errors.Is(err, ErrNotFound) {
		return domain.ErrScheduleNotFound
	}
	return fmt.Errorf("%s: %w", op, err)
}

// completionDates는 반복 일정의 완료 기록 일자(회차 시작 일자)다. 단일 일정은 읽지 않고 nil이다.
func (s *ScheduleService) completionDates(ctx context.Context, sch domain.Schedule) ([]localtime.Date, error) {
	if sch.Recurrence == nil {
		return nil, nil
	}
	rows, err := s.d.Completions.ListBySchedule(ctx, sch.OwnerID, sch.ID)
	if err != nil {
		return nil, fmt.Errorf("list completions: %w", err)
	}
	dates := make([]localtime.Date, len(rows))
	for i, r := range rows {
		dates[i] = r.OccurrenceDate
	}
	return dates, nil
}

// GetSchedule은 내 일정의 상세를 읽는다(EP-43, UC-09, FR-22). 반복 일정은 occurrenceStartDate(소유자 시간대의 회차 시작 일자)의
// 회차를 보이고, 없으면 Q-217의 기본 회차를 보인다. 회차가 아니면 occurrenceStartDate 필드 오류 NOT_AN_OCCURRENCE다.
// 단일 일정은 occurrenceStartDate를 쓰지 않는다. 내 일정이 아니면 보는 회원의 ACTIVE 공유 범위에서 찾아 SHARED_READ_ONLY로 돌려주고(BE-39),
// 범위 밖이거나 없는 일정은 SCHEDULE_NOT_FOUND다(BR-20, BR-40, Q-94).
func (s *ScheduleService) GetSchedule(ctx context.Context, ownerID, id uuid.UUID, occurrenceStartDate *localtime.Date) (ScheduleView, error) {
	var out ScheduleView
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		loc, err := s.ownerLocation(ctx, ownerID)
		if err != nil {
			return err
		}
		sch, err := s.d.Schedules.ByID(ctx, ownerID, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				v, serr := s.getSharedSchedule(ctx, ownerID, id, loc, occurrenceStartDate)
				out = v
				return serr
			}
			return scheduleNotFound("get schedule", err)
		}
		cat, unknown, err := s.ownerCategory(ctx, ownerID, &sch.CategoryID, false)
		if err != nil {
			return err
		}
		if unknown { // 외래 키가 막으므로 일어나지 않는다. 존재 여부와 달리 서버 오류다.
			return fmt.Errorf("get category of schedule: %w", ErrNotFound)
		}
		dates, err := s.completionDates(ctx, sch)
		if err != nil {
			return err
		}
		now := s.d.Clock.Now()
		var occ *domain.Occurrence
		if sch.Recurrence != nil {
			o, ok := s.pickOccurrence(sch, occurrenceStartDate, now, loc)
			if occurrenceStartDate != nil && !ok {
				return domain.NewFieldError(domain.FieldOccurrenceStartDate, domain.CodeNotAnOccurrence, nil)
			}
			if ok {
				occ = &o
			}
		}
		out = newScheduleViewAt(sch, cat, loc, now, occ, occ != nil && slices.Contains(dates, occ.StartDate))
		return nil
	})
	if err != nil {
		return ScheduleView{}, err
	}
	return out, nil
}

// pickOccurrence는 보여 줄 회차를 정한다. 날짜가 있으면 그 날짜에 시작하는 회차, 없으면 기본 회차다(Q-217).
func (s *ScheduleService) pickOccurrence(sch domain.Schedule, date *localtime.Date, now time.Time, loc *time.Location) (domain.Occurrence, bool) {
	if date != nil {
		return sch.OccurrenceStartingOn(*date)
	}
	return defaultOccurrence(sch, now, loc)
}

// DeleteSchedule은 내 일정을 지운다(EP-46, UC-09, FR-24). 반복 일정은 모든 회차와 완료 기록이 함께 지워진다(BR-27).
// 없거나 남의 일정(공유받은 일정 포함)은 SCHEDULE_NOT_FOUND다(AC-27, Q-94).
func (s *ScheduleService) DeleteSchedule(ctx context.Context, ownerID, id uuid.UUID) error {
	return s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.d.Schedules.Delete(ctx, ownerID, id); err != nil {
			return scheduleNotFound("delete schedule", err)
		}
		return nil
	})
}
