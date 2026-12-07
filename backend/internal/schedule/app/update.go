package app

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// UpdateSchedule은 내 일정을 전체 단위로 수정한다(EP-44, UC-09, BR-27, BR-60). 한 트랜잭션에서
// 카테고리 잠금(Q-186) → 일정 FOR UPDATE → 입력 해석·검증 → 지워질 완료 기록 수 재계산 → 확인 값 비교 →
// 기록 삭제 → 일정·파생 값 갱신 순으로 실행한다(데이터 모델 9.2절).
//
//   - 기간이나 반복 규칙이 저장된 값과 다를 때만 BR-28 시작일 요일·겹침 검사와 BR-60 정리를 한다(Q-141, Q-221).
//     바뀌면 입력 기준 일시와 입력 시간대를 지금 입력과 소유자의 현재 시간대로 다시 정한다(Q-189). 바뀌지 않으면 저장된 값을 그대로 둔다.
//   - 지워질 기록이 1건 이상이고 confirmedClearedCompletionCount가 없거나 다르면 아무것도 지우거나 저장하지 않고
//     CompletionDeletionConfirmationRequiredError(현재 수)를 돌려준다(Q-113, Q-139). 0건이면 확인 값과 관계없이 저장한다.
//
// 없거나 남의 일정은 SCHEDULE_NOT_FOUND다. 일반 필드 수정은 마지막 저장이 남는다(Q-214).
func (s *ScheduleService) UpdateSchedule(ctx context.Context, ownerID, id uuid.UUID, in ScheduleInput, confirmedClearedCompletionCount *int) (ScheduleView, error) {
	var out ScheduleView
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		loc, err := s.ownerLocation(ctx, ownerID)
		if err != nil {
			return err
		}
		cat, unknown, err := s.ownerCategory(ctx, ownerID, in.CategoryID, true)
		if err != nil {
			return err
		}
		cur, err := s.d.Schedules.LockForUpdate(ctx, ownerID, id)
		if err != nil {
			return scheduleNotFound("lock schedule", err)
		}
		plan, verr := domain.PlanScheduleUpdate(in.toDomain(cat.ID), loc, cur)
		if unknown {
			verr = withUnknownCategory(verr)
		}
		if verr != nil {
			return verr
		}
		dates, err := s.completionDates(ctx, cur)
		if err != nil {
			return err
		}
		clear, single := plan.Cleared(cur, loc, dates)
		if n := clearedCount(clear, single); n >= 1 {
			if confirmedClearedCompletionCount == nil || *confirmedClearedCompletionCount != n {
				return domain.NewCompletionDeletionConfirmationRequiredError(n)
			}
		}
		if len(clear) > 0 {
			deleted, err := s.d.Completions.DeleteDates(ctx, ownerID, id, clear)
			if err != nil {
				return fmt.Errorf("delete completions: %w", err)
			}
			if int(deleted) != len(clear) { // 일정 행을 잠갔으므로 일어나지 않는다. 확인하지 않은 기록이 지워졌으면 되돌린다.
				return fmt.Errorf("delete completions: deleted %d, want %d", deleted, len(clear))
			}
			dates = slices.DeleteFunc(slices.Clone(dates), func(d localtime.Date) bool { return slices.Contains(clear, d) })
		}

		now := s.d.Clock.Now()
		next := applyUpdate(cur, plan, loc, dates, now)
		saved, err := s.d.Schedules.Update(ctx, next)
		if err != nil {
			return scheduleNotFound("update schedule", err)
		}
		var occ *domain.Occurrence
		if saved.Recurrence != nil {
			if o, ok := defaultOccurrence(saved, now, loc); ok {
				occ = &o
			}
		}
		out = newScheduleViewAt(saved, cat, loc, now, occ, occ != nil && slices.Contains(dates, occ.StartDate))
		return nil
	})
	if err != nil {
		return ScheduleView{}, err
	}
	return out, nil
}

func clearedCount(clear []localtime.Date, single bool) int {
	if single {
		return len(clear) + 1
	}
	return len(clear)
}

// applyUpdate는 검증을 마친 수정 입력을 일정에 반영한 새 값을 만든다. 기간·반복 규칙이 바뀌었으면 입력값으로 교체하고
// 파생 값을 다시 계산하며(남은 완료 기록 dates로 일치 수 계산), 바뀌지 않았으면 저장된 기간·반복·파생 값을 그대로 둔다.
// 완료 표시된 단일 일정이 반복 일정이 되면 완료 표시를 지운다(BR-60).
func applyUpdate(cur domain.Schedule, plan domain.UpdatePlan, loc *time.Location, dates []localtime.Date, now time.Time) domain.Schedule {
	next := cur
	next.CategoryID, next.Title, next.Memo, next.UpdatedAt = plan.Valid.CategoryID, plan.Valid.Title, plan.Valid.Memo, now
	if !plan.Changed {
		return next
	}
	next.Period, next.Recurrence = plan.Valid.Period, plan.Valid.Recurrence
	if next.Recurrence != nil {
		next.CompletedAt = nil
	}
	next.Derived = domain.ComputeDerived(next.Period, next.Recurrence, loc, dates)
	return next
}

// ValidateUpdate는 수정 검증 전용이다(EP-45, Q-112, Q-206). 저장하지 않고 BR-61로 정한 기간(반복은 첫 회차), 없는 현지 시각이
// 바뀐 곳, 규칙 위반, 지워질 완료 기록 수를 돌려준다. 위반이 있어도 오류가 아니라 결과의 Errors다.
// 지워질 수는 기간·반복 규칙을 해석할 수 있으면 다른 필드 오류와 관계없이 계산한다. 날짜 목록은 주지 않는다(Q-175).
// 없거나 남의 일정은 SCHEDULE_NOT_FOUND다.
func (s *ScheduleService) ValidateUpdate(ctx context.Context, ownerID, id uuid.UUID, in ScheduleInput) (ValidationResult, error) {
	var out ValidationResult
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		loc, err := s.ownerLocation(ctx, ownerID)
		if err != nil {
			return err
		}
		cur, err := s.d.Schedules.ByID(ctx, ownerID, id)
		if err != nil {
			return scheduleNotFound("get schedule", err)
		}
		cat, unknown, err := s.ownerCategory(ctx, ownerID, in.CategoryID, false)
		if err != nil {
			return err
		}
		plan, verr := domain.PlanScheduleUpdate(in.toDomain(cat.ID), loc, cur)
		if unknown {
			verr = withUnknownCategory(verr)
		}
		issues, err := fieldIssues(verr)
		if err != nil {
			return err
		}
		dates, err := s.completionDates(ctx, cur)
		if err != nil {
			return err
		}
		clear, single := plan.Cleared(cur, loc, dates)
		period, adjustments := resolveInputPeriod(in.Period, in.Recurrence != nil, loc)
		out = ValidationResult{
			Valid: len(issues) == 0, ResolvedPeriod: period, DstAdjustments: adjustments, Errors: issues,
			ClearedCompletionCount: clearedCount(clear, single),
		}
		return nil
	})
	if err != nil {
		return ValidationResult{}, err
	}
	return out, nil
}
