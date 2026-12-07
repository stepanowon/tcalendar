package postgres

import (
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"tcalendar/backend/internal/schedule/adapter/postgres/sqlc"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// ---- 값 변환(pgtype) ----

func tstz(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t.UTC(), Valid: true} }

func tstzPtr(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return tstz(*t)
}

// tstzOrNull은 영값 시각을 NULL로 바꾼다.
func tstzOrNull(t time.Time) pgtype.Timestamptz {
	if t.IsZero() {
		return pgtype.Timestamptz{}
	}
	return tstz(t)
}

func pgDate(d localtime.Date) pgtype.Date {
	return pgtype.Date{Time: time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC), Valid: true}
}

// pgDateOrNull은 영값 날짜를 NULL로 바꾼다.
func pgDateOrNull(d localtime.Date) pgtype.Date {
	if d.IsZero() {
		return pgtype.Date{}
	}
	return pgDate(d)
}

func pgDates(ds []localtime.Date) []pgtype.Date {
	out := make([]pgtype.Date, len(ds))
	for i, d := range ds {
		out[i] = pgDate(d)
	}
	return out
}

// localTs는 현지 일시를 timestamp without time zone 값(벽시계)으로 바꾼다.
func localTs(l localtime.LocalDateTime) pgtype.Timestamp {
	return pgtype.Timestamp{Time: l.Wall(), Valid: true}
}

// textOrNull은 빈 문자열을 NULL로 바꾼다.
func textOrNull(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func fromDate(d pgtype.Date) localtime.Date {
	if !d.Valid {
		return localtime.Date{}
	}
	return localtime.Date{Year: d.Time.Year(), Month: d.Time.Month(), Day: d.Time.Day()}
}

func fromTstz(t pgtype.Timestamptz) time.Time {
	if !t.Valid {
		return time.Time{}
	}
	return t.Time.UTC()
}

func fromTstzPtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.UTC()
	return &v
}

// ---- 도메인 → 열 ----

// scheduleColumns는 등록·수정이 함께 쓰는 열 값이다(데이터 모델 3.8절, 5.3절, 5.4절).
// 입력 기준 일시·입력 시간대·계산 시간대는 시각 반복만 4개 함께 값이고(ck_schedules_input_local_*),
// 파생 값은 반복에만 있다.
type scheduleColumns struct {
	CategoryID             uuid.UUID
	Title                  string
	Memo                   pgtype.Text
	IsAllDay               bool
	StartAt, EndAt         pgtype.Timestamptz
	StartDate, EndDate     pgtype.Date
	RecurrenceFrequency    pgtype.Text
	RecurrenceWeekdays     pgtype.Int2
	RecurrenceUntil        pgtype.Date
	IsRecurring            bool
	InputLocalStart        pgtype.Timestamp
	InputLocalEnd          pgtype.Timestamp
	InputTimeZone          pgtype.Text
	BaseTimeZone           pgtype.Text
	SeriesLastEndAt        pgtype.Timestamptz
	SeriesLastEndDate      pgtype.Date
	OccurrenceCount        pgtype.Int4
	MatchedCompletionCount pgtype.Int4
	CompletedAt            pgtype.Timestamptz
}

func columnsOf(s domain.Schedule) scheduleColumns {
	c := scheduleColumns{
		CategoryID:  s.CategoryID,
		Title:       s.Title.String(),
		Memo:        textOrNull(s.Memo.String()),
		IsAllDay:    s.Period.AllDay,
		IsRecurring: s.Recurrence != nil,
		CompletedAt: tstzPtr(s.CompletedAt),
	}
	if s.Period.AllDay {
		c.StartDate, c.EndDate = pgDate(s.Period.StartDate), pgDate(s.Period.EndDate)
	} else {
		c.StartAt, c.EndAt = tstz(s.Period.StartAt), tstz(s.Period.EndAt)
	}
	r := s.Recurrence
	if r == nil {
		return c
	}
	c.RecurrenceFrequency = pgtype.Text{String: string(r.Frequency), Valid: true}
	if r.Frequency == domain.FrequencyWeekly {
		c.RecurrenceWeekdays = pgtype.Int2{Int16: int16(r.Weekdays.Bits()), Valid: true}
	}
	if r.End.Type == domain.EndUntilDate {
		c.RecurrenceUntil = pgDate(r.End.UntilDate)
	}
	if !s.Period.AllDay {
		c.InputLocalStart = localTs(s.Period.InputStart)
		c.InputLocalEnd = localTs(s.Period.InputEnd)
		c.InputTimeZone = textOrNull(s.Period.InputTimeZone)
		c.BaseTimeZone = textOrNull(s.Derived.BaseTimeZone)
	}
	d := s.Derived
	c.SeriesLastEndAt = tstzOrNull(d.LastEndAt)
	c.SeriesLastEndDate = pgDateOrNull(d.LastEndDate)
	if d.OccurrenceCount > 0 {
		c.OccurrenceCount = pgtype.Int4{Int32: int32(d.OccurrenceCount), Valid: true}
	}
	c.MatchedCompletionCount = pgtype.Int4{Int32: int32(d.MatchedCompletionCount), Valid: true}
	return c
}

func createParams(s domain.Schedule) sqlc.CreateScheduleParams {
	c := columnsOf(s)
	return sqlc.CreateScheduleParams{
		ID: s.ID, OwnerID: s.OwnerID, CategoryID: c.CategoryID, Title: c.Title, Memo: c.Memo, IsAllDay: c.IsAllDay,
		StartAt: c.StartAt, EndAt: c.EndAt, StartDate: c.StartDate, EndDate: c.EndDate,
		RecurrenceFrequency: c.RecurrenceFrequency, RecurrenceWeekdays: c.RecurrenceWeekdays,
		RecurrenceUntil: c.RecurrenceUntil, IsRecurring: c.IsRecurring,
		InputLocalStart: c.InputLocalStart, InputLocalEnd: c.InputLocalEnd,
		InputTimeZone: c.InputTimeZone, BaseTimeZone: c.BaseTimeZone,
		SeriesLastEndAt: c.SeriesLastEndAt, SeriesLastEndDate: c.SeriesLastEndDate,
		OccurrenceCount: c.OccurrenceCount, MatchedCompletionCount: c.MatchedCompletionCount,
		CompletedAt: c.CompletedAt, Now: s.CreatedAt,
	}
}

func updateParams(s domain.Schedule) sqlc.UpdateScheduleParams {
	c := columnsOf(s)
	return sqlc.UpdateScheduleParams{
		ID: s.ID, OwnerID: s.OwnerID, CategoryID: c.CategoryID, Title: c.Title, Memo: c.Memo, IsAllDay: c.IsAllDay,
		StartAt: c.StartAt, EndAt: c.EndAt, StartDate: c.StartDate, EndDate: c.EndDate,
		RecurrenceFrequency: c.RecurrenceFrequency, RecurrenceWeekdays: c.RecurrenceWeekdays,
		RecurrenceUntil: c.RecurrenceUntil, IsRecurring: c.IsRecurring,
		InputLocalStart: c.InputLocalStart, InputLocalEnd: c.InputLocalEnd,
		InputTimeZone: c.InputTimeZone, BaseTimeZone: c.BaseTimeZone,
		SeriesLastEndAt: c.SeriesLastEndAt, SeriesLastEndDate: c.SeriesLastEndDate,
		OccurrenceCount: c.OccurrenceCount, MatchedCompletionCount: c.MatchedCompletionCount,
		CompletedAt: c.CompletedAt, Now: s.UpdatedAt,
	}
}

// ---- 행 → 도메인 ----

// toSchedule은 sqlc 행을 도메인 일정으로 바꾼다. 저장된 값은 도메인 검증을 통과한 값이라 재검증 실패는 데이터 손상이다.
func toSchedule(r sqlc.Schedule) (domain.Schedule, error) {
	title, err := domain.NewTitle(r.Title)
	if err != nil {
		return domain.Schedule{}, fmt.Errorf("stored schedule title: %w", err)
	}
	memo, err := domain.NewMemo(r.Memo.String)
	if err != nil {
		return domain.Schedule{}, fmt.Errorf("stored schedule memo: %w", err)
	}
	s := domain.Schedule{
		ID: r.ID, OwnerID: r.OwnerID, CategoryID: r.CategoryID, Title: title, Memo: memo,
		CompletedAt: fromTstzPtr(r.CompletedAt),
		CreatedAt:   r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
	}
	if r.IsAllDay {
		s.Period = domain.SchedulePeriod{AllDay: true, StartDate: fromDate(r.StartDate), EndDate: fromDate(r.EndDate)}
	} else {
		s.Period = domain.SchedulePeriod{StartAt: fromTstz(r.StartAt), EndAt: fromTstz(r.EndAt)}
	}
	if !r.IsRecurring {
		return s, nil
	}
	rule := domain.RecurrenceRule{
		Frequency: domain.Frequency(r.RecurrenceFrequency.String),
		Weekdays:  domain.WeekdaySetFromBits(int(r.RecurrenceWeekdays.Int16)),
		End:       domain.RecurrenceEnd{Type: domain.EndNone},
	}
	if r.RecurrenceUntil.Valid {
		rule.End = domain.RecurrenceEnd{Type: domain.EndUntilDate, UntilDate: fromDate(r.RecurrenceUntil)}
	}
	s.Recurrence = &rule
	if !r.IsAllDay {
		s.Period.InputStart = localtime.FromWall(r.InputLocalStart.Time)
		s.Period.InputEnd = localtime.FromWall(r.InputLocalEnd.Time)
		s.Period.InputTimeZone = r.InputTimeZone.String
		s.Derived.BaseTimeZone = r.BaseTimeZone.String
	}
	s.Derived.LastEndAt = fromTstz(r.SeriesLastEndAt)
	s.Derived.LastEndDate = fromDate(r.SeriesLastEndDate)
	s.Derived.OccurrenceCount = int(r.OccurrenceCount.Int32)
	s.Derived.MatchedCompletionCount = int(r.MatchedCompletionCount.Int32)
	return s, nil
}

func toSchedules(op string, rows []sqlc.Schedule) ([]domain.Schedule, error) {
	out := make([]domain.Schedule, 0, len(rows))
	for _, r := range rows {
		s, err := toSchedule(r)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", op, err)
		}
		out = append(out, s)
	}
	return out, nil
}
