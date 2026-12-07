package domain

import (
	"time"

	"tcalendar/backend/internal/schedule/domain/localtime"
)

// 일정 수정·상세 오류(API 설계 7장, 7.2절).
const (
	// CodeScheduleNotFound는 일정이 없거나 남의 것이다(404, BR-12, Q-94).
	CodeScheduleNotFound = "SCHEDULE_NOT_FOUND"
	// CodeCompletionDeletionConfirmationRequired는 지워질 완료 기록 수 확인이 필요하다(409, Q-139).
	CodeCompletionDeletionConfirmationRequired = "COMPLETION_DELETION_CONFIRMATION_REQUIRED"
	// CodeNotAnOccurrence는 회차 시작 일자가 회차가 아니다(422 필드 오류).
	CodeNotAnOccurrence = "NOT_AN_OCCURRENCE"
	// FieldOccurrenceStartDate는 EP-43 쿼리 필드 이름이다.
	FieldOccurrenceStartDate = "occurrenceStartDate"
)

// ErrScheduleNotFound는 일정이 없거나 남의 것(공유받은 일정 포함)이다. 구분하지 않는다(404, BR-12, BR-40, Q-94).
var ErrScheduleNotFound error = NewRuleError(CodeScheduleNotFound, KindNotFound, "schedule not found")

// CompletionDeletionConfirmationRequiredError는 수정으로 지워질 완료 기록이 1건 이상인데 확인한 수가 없거나 다르다는
// 오류다(409, BR-60, Q-113, Q-139). Count는 저장 시점에 다시 계산한 수이고 응답 확장 clearedCompletionCount가 된다.
// 모든 값은 errors.Is(err, ErrCompletionDeletionConfirmationRequired)다.
type CompletionDeletionConfirmationRequiredError struct{ count int }

// ErrCompletionDeletionConfirmationRequired는 CompletionDeletionConfirmationRequiredError의 기준 값이다.
var ErrCompletionDeletionConfirmationRequired error = CompletionDeletionConfirmationRequiredError{}

// NewCompletionDeletionConfirmationRequiredError는 현재 지워질 기록 수로 오류를 만든다.
func NewCompletionDeletionConfirmationRequiredError(count int) CompletionDeletionConfirmationRequiredError {
	return CompletionDeletionConfirmationRequiredError{count: count}
}

// Error는 오류 설명이다(기록 날짜를 담지 않는다).
func (CompletionDeletionConfirmationRequiredError) Error() string {
	return "completion deletion confirmation required"
}

// Code는 API 오류 코드다.
func (CompletionDeletionConfirmationRequiredError) Code() string {
	return CodeCompletionDeletionConfirmationRequired
}

// Kind는 항상 conflict(409)다.
func (CompletionDeletionConfirmationRequiredError) Kind() string { return KindConflict }

// Is는 모든 값을 기준 값과 같게 본다.
func (CompletionDeletionConfirmationRequiredError) Is(target error) bool {
	_, ok := target.(CompletionDeletionConfirmationRequiredError)
	return ok
}

// ClearedCompletionCount는 저장 시점에 지워질 완료 기록 수다.
func (e CompletionDeletionConfirmationRequiredError) ClearedCompletionCount() int { return e.count }

// ProblemExtensions는 응답 확장 필드 clearedCompletionCount다.
func (e CompletionDeletionConfirmationRequiredError) ProblemExtensions() map[string]any {
	return map[string]any{"clearedCompletionCount": e.count}
}

// UpdatePlan은 일정 수정 입력을 저장된 일정과 견준 결과다(UC-09, Q-221).
type UpdatePlan struct {
	// Valid는 검증을 통과한 입력이다. 오류가 있으면 영값이다.
	Valid ValidatedSchedule
	// Changed는 기간이나 반복 규칙이 저장된 값과 다른지다(BR-60이 적용되는 수정, Q-221). 해석할 수 없는 입력은 true다.
	Changed bool
	// Computable은 기간과 반복 규칙을 해석해 Period·Rule을 쓸 수 있는지다(다른 필드가 틀려도 참일 수 있다).
	Computable bool
	// Period와 Rule은 Computable일 때 입력을 해석한 값이다(Rule이 nil이면 반복 없음).
	Period SchedulePeriod
	Rule   *RecurrenceRule
}

// PlanScheduleUpdate는 수정 입력을 해석해 저장된 일정 cur와 비교하고 검증한다(BR-21, BR-22, BR-28, BR-61, Q-141, Q-221).
// 기간·반복 규칙이 바뀌지 않았으면 시작일 요일 포함과 회차 비겹침(BR-28)은 검사하지 않는다(시간대 변경 뒤 제목만 고쳐도 거부하지 않는다).
// 모든 필드 오류를 한 번에 돌려주는 방식은 ValidateScheduleInput과 같다.
func PlanScheduleUpdate(in ScheduleInput, loc *time.Location, cur Schedule) (UpdatePlan, error) {
	if loc == nil {
		return UpdatePlan{}, ErrNilLocation
	}
	plan := UpdatePlan{Changed: true}
	period, perr := NewSchedulePeriod(in.Period, loc, in.Recurrence != nil && !allDayInput(in.Period))
	var rule *RecurrenceRule
	ruleOK := true
	if in.Recurrence != nil {
		r, errs := parseRecurrence(*in.Recurrence)
		rule, ruleOK = &r, len(errs) == 0
	}
	scope := ScopeFull
	if perr == nil && ruleOK {
		plan.Computable, plan.Period, plan.Rule = true, period, rule
		plan.Changed = periodOrRuleChanged(cur, period, rule)
		if !plan.Changed {
			scope = ScopeNonPeriod
		}
	}
	v, err := ValidateScheduleInput(in, loc, ValidateOptions{Scope: scope})
	plan.Valid = v
	return plan, err
}

// periodOrRuleChanged는 해석한 기간·반복 규칙이 저장된 값과 다른지 본다. 시각은 절대 시각으로 견준다.
func periodOrRuleChanged(cur Schedule, p SchedulePeriod, rule *RecurrenceRule) bool {
	if (cur.Recurrence == nil) != (rule == nil) || (rule != nil && *cur.Recurrence != *rule) {
		return true
	}
	if cur.Period.AllDay != p.AllDay {
		return true
	}
	if p.AllDay {
		return cur.Period.StartDate != p.StartDate || cur.Period.EndDate != p.EndDate
	}
	return !cur.Period.StartAt.Equal(p.StartAt) || !cur.Period.EndAt.Equal(p.EndAt)
}

// Cleared는 이 수정으로 지워질 완료 기록이다(BR-60). dates는 반복 일정의 현재 완료 기록(회차 시작 일자)이고
// loc는 저장 때 소유자의 현재 시간대다. 기간·반복 규칙이 그대로이거나 해석할 수 없으면 아무것도 지우지 않는다.
//
//   - 반복 일정: 새 회차 시작 일자와 일치하지 않는 기록(dates). 반복을 없애면 모든 기록이다.
//   - 완료 표시된 단일 일정을 반복 일정으로 바꾸면 그 표시 1건(single)이다.
func (p UpdatePlan) Cleared(cur Schedule, loc *time.Location, dates []localtime.Date) (clear []localtime.Date, single bool) {
	if !p.Changed || !p.Computable {
		return nil, false
	}
	if cur.Recurrence == nil {
		return nil, p.Rule != nil && cur.CompletedAt != nil
	}
	return CompletionsToClear(p.Period, p.Rule, loc, dates), false
}
