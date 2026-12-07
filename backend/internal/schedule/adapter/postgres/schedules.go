package postgres

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/schedule/adapter/postgres/sqlc"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
)

// ScheduleRepository는 app.Schedules의 PostgreSQL 구현이다.
type ScheduleRepository struct{ tx *db.TxManager }

// NewScheduleRepository는 일정 저장소를 만든다.
func NewScheduleRepository(tx *db.TxManager) *ScheduleRepository { return &ScheduleRepository{tx: tx} }

var _ app.Schedules = (*ScheduleRepository)(nil)

func (r *ScheduleRepository) one(ctx context.Context, op string,
	get func(*sqlc.Queries) (sqlc.Schedule, error)) (domain.Schedule, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return domain.Schedule{}, fmt.Errorf("%s: %w", op, err)
	}
	row, err := get(q)
	if err != nil {
		return domain.Schedule{}, wrap(op, err)
	}
	s, err := toSchedule(row)
	if err != nil {
		return domain.Schedule{}, fmt.Errorf("%s: %w", op, err)
	}
	return s, nil
}

// Create는 일정을 저장한다. 남의 카테고리는 fk_schedules_category_owner 위반으로 올라가
// 트랜잭션 경계가 UNKNOWN_CATEGORY 필드 오류로 바꾼다(BR-12, Q-94).
func (r *ScheduleRepository) Create(ctx context.Context, s domain.Schedule) (domain.Schedule, error) {
	return r.one(ctx, "create schedule", func(q *sqlc.Queries) (sqlc.Schedule, error) {
		return q.CreateSchedule(ctx, createParams(s))
	})
}

// ByID는 소유자 범위로 일정을 읽는다.
func (r *ScheduleRepository) ByID(ctx context.Context, ownerID, id uuid.UUID) (domain.Schedule, error) {
	return r.one(ctx, "get schedule", func(q *sqlc.Queries) (sqlc.Schedule, error) {
		return q.GetSchedule(ctx, sqlc.GetScheduleParams{ID: id, OwnerID: ownerID})
	})
}

// SharedByID는 공유 범위 카테고리의 일정을 읽는다. 범위 밖이거나 없으면 app.ErrNotFound다.
func (r *ScheduleRepository) SharedByID(ctx context.Context, categoryIDs []uuid.UUID, id uuid.UUID) (domain.Schedule, error) {
	if len(categoryIDs) == 0 {
		return domain.Schedule{}, app.ErrNotFound
	}
	return r.one(ctx, "get shared schedule", func(q *sqlc.Queries) (sqlc.Schedule, error) {
		return q.GetSharedSchedule(ctx, sqlc.GetSharedScheduleParams{ID: id, CategoryIds: categoryIDs})
	})
}

// LockForUpdate는 일정 행에 FOR UPDATE를 걸고 읽는다.
func (r *ScheduleRepository) LockForUpdate(ctx context.Context, ownerID, id uuid.UUID) (domain.Schedule, error) {
	return r.one(ctx, "lock schedule", func(q *sqlc.Queries) (sqlc.Schedule, error) {
		return q.LockScheduleForUpdate(ctx, sqlc.LockScheduleForUpdateParams{ID: id, OwnerID: ownerID})
	})
}

// Update는 일정 전체를 저장한다.
func (r *ScheduleRepository) Update(ctx context.Context, s domain.Schedule) (domain.Schedule, error) {
	return r.one(ctx, "update schedule", func(q *sqlc.Queries) (sqlc.Schedule, error) {
		return q.UpdateSchedule(ctx, updateParams(s))
	})
}

// exec는 조건부 변경 하나를 실행하고 0행이면 app.ErrNotFound로 돌려준다.
func (r *ScheduleRepository) exec(ctx context.Context, op string, run func(*sqlc.Queries) (int64, error)) error {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	n, err := run(q)
	return expectOne(op, n, err)
}

// Delete는 일정을 지운다. 완료 기록은 연쇄 삭제다.
func (r *ScheduleRepository) Delete(ctx context.Context, ownerID, id uuid.UUID) error {
	return r.exec(ctx, "delete schedule", func(q *sqlc.Queries) (int64, error) {
		return q.DeleteSchedule(ctx, sqlc.DeleteScheduleParams{ID: id, OwnerID: ownerID})
	})
}

// MovePeriod는 단일 일정의 기간만 바꾼다.
func (r *ScheduleRepository) MovePeriod(ctx context.Context, ownerID, id uuid.UUID, p domain.SchedulePeriod, now time.Time) error {
	arg := sqlc.MoveSchedulePeriodParams{ID: id, OwnerID: ownerID, IsAllDay: p.AllDay, Now: now}
	if p.AllDay {
		arg.StartDate, arg.EndDate = pgDate(p.StartDate), pgDate(p.EndDate)
	} else {
		arg.StartAt, arg.EndAt = tstz(p.StartAt), tstz(p.EndAt)
	}
	return r.exec(ctx, "move schedule period", func(q *sqlc.Queries) (int64, error) {
		return q.MoveSchedulePeriod(ctx, arg)
	})
}

// SetCompletedAt은 단일 일정의 완료 시각을 저장한다(nil이면 해제).
func (r *ScheduleRepository) SetCompletedAt(ctx context.Context, ownerID, id uuid.UUID, completedAt *time.Time, now time.Time) error {
	return r.exec(ctx, "set schedule completed_at", func(q *sqlc.Queries) (int64, error) {
		return q.SetScheduleCompletedAt(ctx, sqlc.SetScheduleCompletedAtParams{
			ID: id, OwnerID: ownerID, CompletedAt: tstzPtr(completedAt), Now: now,
		})
	})
}

// SetMatchedCompletionCount는 반복 일정의 일치 완료 기록 수를 저장한다.
func (r *ScheduleRepository) SetMatchedCompletionCount(ctx context.Context, ownerID, id uuid.UUID, count int, now time.Time) error {
	return r.exec(ctx, "set matched completion count", func(q *sqlc.Queries) (int64, error) {
		return q.UpdateScheduleMatchedCompletionCount(ctx, sqlc.UpdateScheduleMatchedCompletionCountParams{
			ID: id, OwnerID: ownerID, MatchedCompletionCount: int32(count), Now: now,
		})
	})
}

// LockOwnerTimedRecurring은 소유자의 시각 반복 일정을 id 오름차순으로 잠그고 읽는다.
func (r *ScheduleRepository) LockOwnerTimedRecurring(ctx context.Context, ownerID uuid.UUID) ([]domain.Schedule, error) {
	const op = "lock owner timed recurring schedules"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rows, err := q.LockOwnerTimedRecurringSchedulesForUpdate(ctx, ownerID)
	if err != nil {
		return nil, wrap(op, err)
	}
	return toSchedules(op, rows)
}

// UpdateBaseTimeZone은 시각 반복 일정의 계산 시간대와 파생 값만 바꾼다.
func (r *ScheduleRepository) UpdateBaseTimeZone(ctx context.Context, ownerID, id uuid.UUID, d domain.SeriesDerived, now time.Time) error {
	arg := sqlc.UpdateScheduleBaseTimeZoneParams{
		ID: id, OwnerID: ownerID, BaseTimeZone: d.BaseTimeZone,
		SeriesLastEndAt:        tstzOrNull(d.LastEndAt),
		MatchedCompletionCount: int32(d.MatchedCompletionCount),
		Now:                    now,
	}
	if d.OccurrenceCount > 0 {
		arg.OccurrenceCount = pgtype.Int4{Int32: int32(d.OccurrenceCount), Valid: true}
	}
	return r.exec(ctx, "update schedule base time zone", func(q *sqlc.Queries) (int64, error) {
		return q.UpdateScheduleBaseTimeZone(ctx, arg)
	})
}

// ---- 목록·캘린더 조회 ----

// listFilter는 세 정렬 쿼리가 공유하는 조건을 sqlc 값으로 바꾼 것이다.
type listFilter struct {
	statuses                      []string
	cursorID                      pgtype.UUID
	cursorStart, cursorEnd        pgtype.Timestamptz
	today                         pgtype.Date
	periodStart, periodEnd        pgtype.Timestamptz
	periodStartDate, periodEndDay pgtype.Date
}

func newListFilter(q app.ScheduleListQuery) listFilter {
	f := listFilter{today: pgDate(q.Today)}
	if len(q.Statuses) > 0 {
		f.statuses = q.Statuses
	}
	if c := q.Cursor; c != nil {
		f.cursorID = pgtype.UUID{Bytes: c.ID, Valid: true}
		f.cursorStart = tstz(c.Start)
		f.cursorEnd = tstzPtr(c.End)
	}
	if p := q.Period; p != nil {
		f.periodStart, f.periodEnd = tstz(p.Start), tstz(p.End)
		f.periodStartDate, f.periodEndDay = pgDate(p.StartDate), pgDate(p.EndDate)
	}
	return f
}

// listRow는 세 정렬 쿼리의 행 모양이다(열 구성이 같다).
type listRow = sqlc.ListSchedulesStartAscRow

func (r *ScheduleRepository) queryList(ctx context.Context, q *sqlc.Queries, in app.ScheduleListQuery) ([]listRow, error) {
	f := newListFilter(in)
	switch in.Sort {
	case app.SortStartAsc, "":
		return q.ListSchedulesStartAsc(ctx, sqlc.ListSchedulesStartAscParams{
			Statuses: f.statuses, CursorID: f.cursorID, CursorStart: f.cursorStart, CursorEnd: f.cursorEnd,
			TimeZone: in.TimeZone, Today: f.today, Now: in.Now, CategoryIds: in.CategoryIDs,
			PeriodStart: f.periodStart, PeriodEnd: f.periodEnd,
			PeriodStartDate: f.periodStartDate, PeriodEndDate: f.periodEndDay,
		})
	case app.SortStartDesc:
		rows, err := q.ListSchedulesStartDesc(ctx, sqlc.ListSchedulesStartDescParams{
			Statuses: f.statuses, CursorID: f.cursorID, CursorStart: f.cursorStart, CursorEnd: f.cursorEnd,
			TimeZone: in.TimeZone, Today: f.today, Now: in.Now, CategoryIds: in.CategoryIDs,
			PeriodStart: f.periodStart, PeriodEnd: f.periodEnd,
			PeriodStartDate: f.periodStartDate, PeriodEndDate: f.periodEndDay,
		})
		out := make([]listRow, len(rows))
		for i, row := range rows {
			out[i] = listRow(row)
		}
		return out, err
	case app.SortEndAsc:
		rows, err := q.ListSchedulesEndAsc(ctx, sqlc.ListSchedulesEndAscParams{
			Statuses: f.statuses, CursorID: f.cursorID, CursorStart: f.cursorStart, CursorEnd: f.cursorEnd,
			TimeZone: in.TimeZone, Today: f.today, Now: in.Now, CategoryIds: in.CategoryIDs,
			PeriodStart: f.periodStart, PeriodEnd: f.periodEnd,
			PeriodStartDate: f.periodStartDate, PeriodEndDate: f.periodEndDay,
		})
		out := make([]listRow, len(rows))
		for i, row := range rows {
			out[i] = listRow(row)
		}
		return out, err
	default:
		return nil, fmt.Errorf("unknown schedule sort %q", in.Sort)
	}
}

// List는 일정 목록 한 쪽을 읽는다(최대 ScheduleListLimit+1건).
func (r *ScheduleRepository) List(ctx context.Context, in app.ScheduleListQuery) ([]app.ScheduleListItem, error) {
	const op = "list schedules"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rows, err := r.queryList(ctx, q, in)
	if err != nil {
		return nil, wrap(op, err)
	}
	out := make([]app.ScheduleListItem, 0, len(rows))
	for _, row := range rows {
		s, err := toSchedule(sqlc.Schedule{
			ID: row.ID, OwnerID: row.OwnerID, CategoryID: row.CategoryID, Title: row.Title, Memo: row.Memo,
			IsAllDay: row.IsAllDay, StartAt: row.StartAt, EndAt: row.EndAt, StartDate: row.StartDate, EndDate: row.EndDate,
			RecurrenceFrequency: row.RecurrenceFrequency, RecurrenceWeekdays: row.RecurrenceWeekdays,
			RecurrenceUntil: row.RecurrenceUntil, IsRecurring: row.IsRecurring,
			InputLocalStart: row.InputLocalStart, InputLocalEnd: row.InputLocalEnd,
			InputTimeZone: row.InputTimeZone, BaseTimeZone: row.BaseTimeZone,
			SeriesLastEndAt: row.SeriesLastEndAt, SeriesLastEndDate: row.SeriesLastEndDate,
			OccurrenceCount: row.OccurrenceCount, MatchedCompletionCount: row.MatchedCompletionCount,
			RangeEndAt: row.RangeEndAt, RangeEndDate: row.RangeEndDate, CompletedAt: row.CompletedAt,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", op, err)
		}
		out = append(out, app.ScheduleListItem{
			Schedule:       s,
			SortStart:      row.SortStart.UTC(),
			SortEnd:        fromTstzPtr(row.SortEnd),
			ProgressStatus: row.ProgressStatus,
		})
	}
	return out, nil
}

// CalendarCandidates는 기간과 겹칠 수 있는 후보 일정을 읽는다.
func (r *ScheduleRepository) CalendarCandidates(ctx context.Context, in app.CalendarQuery) ([]domain.Schedule, error) {
	const op = "list calendar schedule candidates"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rows, err := q.ListCalendarScheduleCandidates(ctx, sqlc.ListCalendarScheduleCandidatesParams{
		CategoryIds:     in.CategoryIDs,
		PeriodStart:     in.Period.Start.UTC(),
		PeriodEnd:       in.Period.End.UTC(),
		PeriodStartDate: pgDate(in.Period.StartDate),
		PeriodEndDate:   pgDate(in.Period.EndDate),
	})
	if err != nil {
		return nil, wrap(op, err)
	}
	return toSchedules(op, rows)
}

// ---- 필터 선택지 ----

// OwnerCategoryOptions는 소유자의 카테고리 선택지다.
func (r *ScheduleRepository) OwnerCategoryOptions(ctx context.Context, ownerID uuid.UUID) ([]app.CategoryOption, error) {
	const op = "list owner category options"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rows, err := q.ListOwnerCategoryOptions(ctx, ownerID)
	if err != nil {
		return nil, wrap(op, err)
	}
	out := make([]app.CategoryOption, len(rows))
	for i, row := range rows {
		out[i] = app.CategoryOption{ID: row.ID, OwnerID: row.OwnerID, Name: row.Name, IsDefault: row.IsDefault}
	}
	return out, nil
}

// CategoryOptionsByIDs는 공유받은 카테고리 선택지다. 없는 ID는 빠진다.
func (r *ScheduleRepository) CategoryOptionsByIDs(ctx context.Context, ids []uuid.UUID) ([]app.CategoryOption, error) {
	const op = "list category options by ids"
	if len(ids) == 0 {
		return nil, nil
	}
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rows, err := q.ListCategoryOptionsByIDs(ctx, ids)
	if err != nil {
		return nil, wrap(op, err)
	}
	out := make([]app.CategoryOption, len(rows))
	for i, row := range rows {
		out[i] = app.CategoryOption{ID: row.ID, OwnerID: row.OwnerID, Name: row.Name, IsDefault: row.IsDefault}
	}
	return out, nil
}
