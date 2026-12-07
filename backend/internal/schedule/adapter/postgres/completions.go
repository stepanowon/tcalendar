package postgres

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/schedule/adapter/postgres/sqlc"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// CompletionRepository는 app.Completions의 PostgreSQL 구현이다.
// 완료 기록에는 소유자 열이 없어 모든 쿼리가 일정과 조인하거나 EXISTS로 소유자를 확인한다(데이터 모델 3.9절).
type CompletionRepository struct{ tx *db.TxManager }

// NewCompletionRepository는 완료 기록 저장소를 만든다.
func NewCompletionRepository(tx *db.TxManager) *CompletionRepository {
	return &CompletionRepository{tx: tx}
}

var _ app.Completions = (*CompletionRepository)(nil)

// completionRow는 완료 기록을 읽는 세 쿼리의 행 모양이다.
type completionRow = sqlc.ListScheduleCompletionsRow

func toCompletions(rows []completionRow) []app.Completion {
	out := make([]app.Completion, len(rows))
	for i, r := range rows {
		out[i] = app.Completion{ScheduleID: r.ScheduleID, OccurrenceDate: fromDate(r.OccurrenceDate), CompletedAt: r.CompletedAt.UTC()}
	}
	return out
}

// ListBySchedule은 일정의 완료 기록을 회차 시작 일자 순으로 읽는다.
func (r *CompletionRepository) ListBySchedule(ctx context.Context, ownerID, scheduleID uuid.UUID) ([]app.Completion, error) {
	const op = "list schedule completions"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rows, err := q.ListScheduleCompletions(ctx, sqlc.ListScheduleCompletionsParams{ScheduleID: scheduleID, OwnerID: ownerID})
	if err != nil {
		return nil, wrap(op, err)
	}
	return toCompletions(rows), nil
}

// ListByOwnerTimedRecurring은 소유자의 시각 반복 일정 전체의 완료 기록을 읽는다.
func (r *CompletionRepository) ListByOwnerTimedRecurring(ctx context.Context, ownerID uuid.UUID) ([]app.Completion, error) {
	const op = "list owner timed recurring completions"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rows, err := q.ListOwnerTimedRecurringScheduleCompletions(ctx, ownerID)
	if err != nil {
		return nil, wrap(op, err)
	}
	out := make([]completionRow, len(rows))
	for i, row := range rows {
		out[i] = completionRow(row)
	}
	return toCompletions(out), nil
}

// ListForCalendar는 후보 반복 일정의 완료 기록을 읽는다.
func (r *CompletionRepository) ListForCalendar(ctx context.Context, in app.CalendarCompletionQuery) ([]app.Completion, error) {
	const op = "list calendar completions"
	if len(in.ScheduleIDs) == 0 {
		return nil, nil
	}
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rows, err := q.ListCalendarScheduleCompletions(ctx, sqlc.ListCalendarScheduleCompletionsParams{
		ScheduleIds: in.ScheduleIDs, CategoryIds: in.CategoryIDs,
		PeriodStartDate: pgDate(in.Period.StartDate), PeriodEndDate: pgDate(in.Period.EndDate),
	})
	if err != nil {
		return nil, wrap(op, err)
	}
	out := make([]completionRow, len(rows))
	for i, row := range rows {
		out[i] = completionRow(row)
	}
	return toCompletions(out), nil
}

// Set은 회차를 완료로 표시한다. 새로 만들었으면 true다.
func (r *CompletionRepository) Set(ctx context.Context, ownerID, scheduleID uuid.UUID, date localtime.Date, now time.Time) (bool, error) {
	const op = "set schedule completion"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return false, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.InsertScheduleCompletion(ctx, sqlc.InsertScheduleCompletionParams{
		ScheduleID: scheduleID, OwnerID: ownerID, OccurrenceDate: pgDate(date), Now: now,
	})
	if err != nil {
		return false, fmt.Errorf("%s: %w", op, err)
	}
	return n > 0, nil
}

// Clear는 회차 완료를 해제한다. 지웠으면 true다.
func (r *CompletionRepository) Clear(ctx context.Context, ownerID, scheduleID uuid.UUID, date localtime.Date) (bool, error) {
	const op = "clear schedule completion"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return false, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.DeleteScheduleCompletion(ctx, sqlc.DeleteScheduleCompletionParams{
		ScheduleID: scheduleID, OwnerID: ownerID, OccurrenceDate: pgDate(date),
	})
	if err != nil {
		return false, fmt.Errorf("%s: %w", op, err)
	}
	return n > 0, nil
}

// DeleteDates는 지정한 회차 시작 일자의 기록을 지우고 건수를 돌려준다.
func (r *CompletionRepository) DeleteDates(ctx context.Context, ownerID, scheduleID uuid.UUID, dates []localtime.Date) (int64, error) {
	const op = "delete schedule completions by dates"
	if len(dates) == 0 {
		return 0, nil
	}
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.DeleteScheduleCompletionsByDates(ctx, sqlc.DeleteScheduleCompletionsByDatesParams{
		ScheduleID: scheduleID, OwnerID: ownerID, OccurrenceDates: pgDates(dates),
	})
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return n, nil
}

// DeleteAll은 일정의 완료 기록 전체를 지운다.
func (r *CompletionRepository) DeleteAll(ctx context.Context, ownerID, scheduleID uuid.UUID) (int64, error) {
	const op = "delete all schedule completions"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.DeleteAllScheduleCompletions(ctx, sqlc.DeleteAllScheduleCompletionsParams{ScheduleID: scheduleID, OwnerID: ownerID})
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return n, nil
}
