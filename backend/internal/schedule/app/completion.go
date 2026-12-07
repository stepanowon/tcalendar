package app

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// CompletionState는 완료 표시·해제 뒤의 상태다(EP-48, EP-49).
type CompletionState struct {
	// OccurrenceStartDate는 반복 일정 회차의 시작 일자다. 단일 일정은 nil이다.
	OccurrenceStartDate *localtime.Date
	Completed           bool
	// ProgressStatus는 현재 시각으로 판정한 진행 상태다(BR-25).
	ProgressStatus string
}

// SetScheduleCompletion은 단일 일정의 완료를 표시하거나 해제한다(EP-48, UC-11, FR-26, BR-24).
// completed 값으로 정하므로 같은 요청을 반복해도 같은 결과이고 이미 같은 상태면 저장하지 않는다
// (완료 시각은 처음 표시한 시각이 남는다). 시작 전 일정도 완료할 수 있고 해제하면 현재 시각으로 다시 판정한다.
// 반복 일정은 COMPLETION_TARGET_MISMATCH(EP-49를 쓴다), 없거나 남의 일정은 SCHEDULE_NOT_FOUND다.
func (s *ScheduleService) SetScheduleCompletion(ctx context.Context, ownerID, id uuid.UUID, completed bool) (CompletionState, error) {
	var out CompletionState
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		loc, err := s.ownerLocation(ctx, ownerID)
		if err != nil {
			return err
		}
		cur, err := s.d.Schedules.LockForUpdate(ctx, ownerID, id)
		if err != nil {
			return scheduleNotFound("lock schedule", err)
		}
		if cur.Recurrence != nil {
			return domain.ErrCompletionTargetMismatch
		}
		now := s.d.Clock.Now()
		if completed != (cur.CompletedAt != nil) {
			var at *time.Time
			if completed {
				at = &now
			}
			if err := s.d.Schedules.SetCompletedAt(ctx, ownerID, id, at, now); err != nil {
				return scheduleNotFound("set completed_at", err)
			}
		}
		out = CompletionState{
			Completed:      completed,
			ProgressStatus: string(domain.SingleProgress(cur.Period, completed, now, loc)),
		}
		return nil
	})
	if err != nil {
		return CompletionState{}, err
	}
	return out, nil
}

// SetOccurrenceCompletion은 반복 일정 회차의 완료를 표시하거나 해제한다(EP-49, UC-11, FR-26, BR-24).
// date는 소유자 시간대의 회차 시작 일자이며 그 날짜에 시작하는 회차가 없으면 occurrenceStartDate 필드의
// NOT_AN_OCCURRENCE다. 일정 FOR UPDATE → 회차 확인 → 기록 추가·삭제 → 일치 완료 수 갱신 순으로 실행한다
// (데이터 모델 9.2절). 같은 요청을 반복해도 같은 결과다. 단일 일정은 COMPLETION_TARGET_MISMATCH(EP-48을 쓴다)다.
func (s *ScheduleService) SetOccurrenceCompletion(ctx context.Context, ownerID, id uuid.UUID, date localtime.Date, completed bool) (CompletionState, error) {
	var out CompletionState
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		loc, err := s.ownerLocation(ctx, ownerID)
		if err != nil {
			return err
		}
		cur, err := s.d.Schedules.LockForUpdate(ctx, ownerID, id)
		if err != nil {
			return scheduleNotFound("lock schedule", err)
		}
		if cur.Recurrence == nil {
			return domain.ErrCompletionTargetMismatch
		}
		occ, ok := cur.OccurrenceStartingOn(date)
		if !ok {
			return domain.NewFieldError(domain.FieldOccurrenceStartDate, domain.CodeNotAnOccurrence, nil)
		}
		now := s.d.Clock.Now()
		changed := false
		if completed {
			changed, err = s.d.Completions.Set(ctx, ownerID, id, date, now)
		} else {
			changed, err = s.d.Completions.Clear(ctx, ownerID, id, date)
		}
		if err != nil {
			return fmt.Errorf("set occurrence completion: %w", err)
		}
		if changed {
			dates, err := s.completionDates(ctx, cur)
			if err != nil {
				return err
			}
			derived := domain.ComputeDerived(cur.Period, cur.Recurrence, loc, dates)
			if err := s.d.Schedules.SetMatchedCompletionCount(ctx, ownerID, id, derived.MatchedCompletionCount, now); err != nil {
				return scheduleNotFound("set matched completion count", err)
			}
		}
		out = CompletionState{
			OccurrenceStartDate: &date,
			Completed:           completed,
			ProgressStatus:      string(domain.OccurrenceProgress(occ, completed, now, loc)),
		}
		return nil
	})
	if err != nil {
		return CompletionState{}, err
	}
	return out, nil
}
