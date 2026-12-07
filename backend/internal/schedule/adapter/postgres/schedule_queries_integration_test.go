//go:build integration

// 일정 저장·완료 sqlc 쿼리 통합 시험(DB-07, TEST-03, TEST-04).
// 기대 동작은 데이터 모델(docs/6-erd.md) 3.8~3.9절·4.5절·5.3~5.7절·9.2절(일정 등록·수정, 완료 표시·해제,
// 드래그 이동, 시간대 변경)과 BR-20·BR-24·BR-27·BR-60, NFR-26, Q-94, Q-139, Q-182, Q-189에서 옮겼다.
// 회원 행은 pool.Exec(insertActiveMember), 카테고리는 DB-06 쿼리(createDefault, createCategory)로 준비한다.
// 도우미 setup·execRows·requireNoRows·requirePgError·countRows·inTx·sortedIDs는
// category_queries_integration_test.go에 있다. 모든 업무 시각은 고정 UTC 리터럴이다(Q-185).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/schedule/...
package postgres_test

import (
	"context"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tcalendar/backend/internal/schedule/adapter/postgres/sqlc"
)

// 데이터 모델 5.7절 검산 일정: 뉴욕 회원이 매일 02:30 ~ 04:00, 시작 2027-03-14(DST 시작일), 종료일 2027-03-20.
var (
	nyInputStart = time.Date(2027, 3, 14, 2, 30, 0, 0, time.UTC) // timestamp(시간대 없음) 값
	nyInputEnd   = time.Date(2027, 3, 14, 4, 0, 0, 0, time.UTC)
	nyStartAt    = time.Date(2027, 3, 14, 7, 30, 0, 0, time.UTC) // 02:30이 없어 03:30 EDT(Q-111 (2))
	nyEndAt      = time.Date(2027, 3, 14, 9, 0, 0, 0, time.UTC)
	nyLastEndNY  = time.Date(2027, 3, 20, 8, 0, 0, 0, time.UTC) // 1·3단계: 03-20 04:00 EDT
	nyLastEndKR  = time.Date(2027, 3, 20, 9, 0, 0, 0, time.UTC) // 2단계: 03-20 18:00 KST
)

const (
	tzNewYork = "America/New_York"
	tzSeoul   = "Asia/Seoul"
)

// ---------------------------------------------------------------------
// 값 도우미
// ---------------------------------------------------------------------

func tstz(tm time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: tm, Valid: true} }
func tsLocal(tm time.Time) pgtype.Timestamp {
	return pgtype.Timestamp{Time: tm, Valid: true}
}
func pdate(y int, m time.Month, d int) pgtype.Date {
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}
func txt(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
func i4(n int32) pgtype.Int4   { return pgtype.Int4{Int32: n, Valid: true} }
func i2(n int16) pgtype.Int2   { return pgtype.Int2{Int16: n, Valid: true} }

func eqTstz(t *testing.T, label string, got pgtype.Timestamptz, want time.Time) {
	t.Helper()
	if !got.Valid || !got.Time.Equal(want) {
		t.Errorf("%s = %v(valid %v), 기대 %v", label, got.Time, got.Valid, want)
	}
}

func eqTs(t *testing.T, label string, got pgtype.Timestamp, want time.Time) {
	t.Helper()
	if !got.Valid || !got.Time.Equal(want) {
		t.Errorf("%s = %v(valid %v), 기대 %v", label, got.Time, got.Valid, want)
	}
}

func eqDate(t *testing.T, label string, got, want pgtype.Date) {
	t.Helper()
	if got.Valid != want.Valid || (want.Valid && !got.Time.Equal(want.Time)) {
		t.Errorf("%s = %v(valid %v), 기대 %v(valid %v)", label, got.Time, got.Valid, want.Time, want.Valid)
	}
}

// ---------------------------------------------------------------------
// 일정 매개변수(데이터 모델 3.8절 CHECK를 만족하는 값)
// ---------------------------------------------------------------------

// singleTimed는 단일 시각 일정 t0 ~ t0+1h다.
func singleTimed(owner, category uuid.UUID, title string) sqlc.CreateScheduleParams {
	return sqlc.CreateScheduleParams{
		ID: uuid.NewV7(), OwnerID: owner, CategoryID: category, Title: title,
		StartAt: tstz(t0), EndAt: tstz(t0.Add(time.Hour)), Now: t0,
	}
}

// singleAllDay는 단일 종일 일정 2027-03-02 ~ 2027-03-03이다.
func singleAllDay(owner, category uuid.UUID, title string) sqlc.CreateScheduleParams {
	return sqlc.CreateScheduleParams{
		ID: uuid.NewV7(), OwnerID: owner, CategoryID: category, Title: title, IsAllDay: true,
		StartDate: pdate(2027, 3, 2), EndDate: pdate(2027, 3, 3), Now: t0,
	}
}

// nyDailyRecurring은 데이터 모델 5.7절 1단계(뉴욕 등록) 값의 시각 반복 일정이다.
func nyDailyRecurring(owner, category uuid.UUID, title string) sqlc.CreateScheduleParams {
	return sqlc.CreateScheduleParams{
		ID: uuid.NewV7(), OwnerID: owner, CategoryID: category, Title: title,
		StartAt: tstz(nyStartAt), EndAt: tstz(nyEndAt),
		RecurrenceFrequency: txt("DAILY"), RecurrenceUntil: pdate(2027, 3, 20), IsRecurring: true,
		InputLocalStart: tsLocal(nyInputStart), InputLocalEnd: tsLocal(nyInputEnd),
		InputTimeZone: txt(tzNewYork), BaseTimeZone: txt(tzNewYork),
		SeriesLastEndAt: tstz(nyLastEndNY), OccurrenceCount: i4(7), MatchedCompletionCount: i4(0),
		Now: t0,
	}
}

// weeklyTimedOpenEnded는 서울에서 등록한 매주 월요일 08:00 ~ 09:00 무기한 시각 반복 일정이다(파생 값은 일치 수만).
func weeklyTimedOpenEnded(owner, category uuid.UUID, title string) sqlc.CreateScheduleParams {
	local := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	start := time.Date(2027, 1, 3, 23, 0, 0, 0, time.UTC) // 2027-01-04 08:00 KST
	return sqlc.CreateScheduleParams{
		ID: uuid.NewV7(), OwnerID: owner, CategoryID: category, Title: title,
		StartAt: tstz(start), EndAt: tstz(start.Add(time.Hour)),
		RecurrenceFrequency: txt("WEEKLY"), RecurrenceWeekdays: i2(2), IsRecurring: true,
		InputLocalStart: tsLocal(local), InputLocalEnd: tsLocal(local.Add(time.Hour)),
		InputTimeZone: txt(tzSeoul), BaseTimeZone: txt(tzSeoul),
		MatchedCompletionCount: i4(0), Now: t0,
	}
}

// allDayDailyRecurring은 종일 매일 반복 2027-03-01 ~ 2027-03-07(7회)이다.
func allDayDailyRecurring(owner, category uuid.UUID, title string) sqlc.CreateScheduleParams {
	return sqlc.CreateScheduleParams{
		ID: uuid.NewV7(), OwnerID: owner, CategoryID: category, Title: title, IsAllDay: true,
		StartDate: pdate(2027, 3, 1), EndDate: pdate(2027, 3, 1),
		RecurrenceFrequency: txt("DAILY"), RecurrenceUntil: pdate(2027, 3, 7), IsRecurring: true,
		SeriesLastEndDate: pdate(2027, 3, 7), OccurrenceCount: i4(7), MatchedCompletionCount: i4(0),
		Now: t0,
	}
}

func createSchedule(t *testing.T, q *sqlc.Queries, p sqlc.CreateScheduleParams) sqlc.Schedule {
	t.Helper()
	s, err := q.CreateSchedule(context.Background(), p)
	if err != nil {
		t.Fatalf("CreateSchedule(%s) 실패: %v", p.Title, err)
	}
	return s
}

func getSchedule(t *testing.T, q *sqlc.Queries, id, owner uuid.UUID) sqlc.Schedule {
	t.Helper()
	s, err := q.GetSchedule(context.Background(), sqlc.GetScheduleParams{ID: id, OwnerID: owner})
	if err != nil {
		t.Fatalf("GetSchedule 실패: %v", err)
	}
	return s
}

func completeOccurrence(t *testing.T, q *sqlc.Queries, id, owner uuid.UUID, d pgtype.Date, now time.Time) {
	t.Helper()
	n, err := q.InsertScheduleCompletion(context.Background(), sqlc.InsertScheduleCompletionParams{
		OccurrenceDate: d, Now: now, ScheduleID: id, OwnerID: owner,
	})
	execRows(t, "InsertScheduleCompletion", 1, n, err)
}

func completionDates(t *testing.T, q *sqlc.Queries, id, owner uuid.UUID) []time.Time {
	t.Helper()
	rows, err := q.ListScheduleCompletions(context.Background(), sqlc.ListScheduleCompletionsParams{ScheduleID: id, OwnerID: owner})
	if err != nil {
		t.Fatalf("ListScheduleCompletions 실패: %v", err)
	}
	if rows == nil {
		t.Error("ListScheduleCompletions가 nil을 돌려줬다(emit_empty_slices 기대)")
	}
	ds := make([]time.Time, len(rows))
	for i, r := range rows {
		ds[i] = r.OccurrenceDate.Time
	}
	return ds
}

func dates(ds ...pgtype.Date) []time.Time {
	out := make([]time.Time, len(ds))
	for i, d := range ds {
		out[i] = d.Time
	}
	return out
}

// tryLockNoWait는 다른 연결에서 일정 행을 FOR UPDATE NOWAIT로 잠가 본다. 이미 잠겨 있으면 55P03이다.
func tryLockNoWait(pool *pgxpool.Pool, id uuid.UUID) error {
	_, err := pool.Exec(context.Background(), `SELECT 1 FROM schedules WHERE id = $1 FOR UPDATE NOWAIT`, id)
	return err
}

// ---------------------------------------------------------------------
// 등록·단건 조회·잠금
// ---------------------------------------------------------------------

func TestScheduleQueries_CreateGetLock(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	lee := insertActiveMember(t, pool, "lee01")
	def := createDefault(t, q, kim, t0)
	leeDef := createDefault(t, q, lee, t0)

	t.Run("UC-08 단일 시각 일정: 값 저장, range_end_at = end_at, 입력값·파생 값 NULL", func(t *testing.T) {
		p := singleTimed(kim, def.ID, "회의")
		p.Memo = txt("3층")
		s := createSchedule(t, q, p)
		if s.ID != p.ID || s.OwnerID != kim || s.CategoryID != def.ID || s.Title != "회의" || s.Memo.String != "3층" || s.IsAllDay || s.IsRecurring {
			t.Errorf("CreateSchedule = %+v", s)
		}
		eqTstz(t, "range_end_at", s.RangeEndAt, t0.Add(time.Hour))
		if s.InputLocalStart.Valid || s.InputTimeZone.Valid || s.BaseTimeZone.Valid || s.MatchedCompletionCount.Valid || s.CompletedAt.Valid {
			t.Errorf("단일 일정의 입력값·파생 값·완료가 NULL이 아니다: %+v", s)
		}
		if !s.CreatedAt.Equal(t0) || !s.UpdatedAt.Equal(t0) {
			t.Errorf("created_at/updated_at = %v/%v, 기대 %v", s.CreatedAt, s.UpdatedAt, t0)
		}
	})

	t.Run("Q-182 Q-189 시각 반복 일정: 입력 기준 일시·시간대·파생 값 저장, range_end_at = series_last_end_at", func(t *testing.T) {
		s := createSchedule(t, q, nyDailyRecurring(kim, def.ID, "운동"))
		eqTs(t, "input_local_start", s.InputLocalStart, nyInputStart)
		eqTs(t, "input_local_end", s.InputLocalEnd, nyInputEnd)
		if s.InputTimeZone.String != tzNewYork || s.BaseTimeZone.String != tzNewYork || s.RecurrenceFrequency.String != "DAILY" {
			t.Errorf("시간대·주기 = %+v", s)
		}
		eqTstz(t, "start_at", s.StartAt, nyStartAt)
		eqTstz(t, "series_last_end_at", s.SeriesLastEndAt, nyLastEndNY)
		eqTstz(t, "range_end_at", s.RangeEndAt, nyLastEndNY)
		if s.OccurrenceCount.Int32 != 7 || !s.MatchedCompletionCount.Valid || s.MatchedCompletionCount.Int32 != 0 {
			t.Errorf("occurrence_count/matched = %v/%v", s.OccurrenceCount, s.MatchedCompletionCount)
		}
	})

	t.Run("종일 반복 일정: range_end_date = series_last_end_date", func(t *testing.T) {
		s := createSchedule(t, q, allDayDailyRecurring(kim, def.ID, "독서"))
		eqDate(t, "range_end_date", s.RangeEndDate, pdate(2027, 3, 7))
		if s.RangeEndAt.Valid || s.InputLocalStart.Valid {
			t.Errorf("종일 반복의 range_end_at/입력값이 NULL이 아니다: %+v", s)
		}
	})

	t.Run("BR-12 남의 카테고리로 등록은 fk_schedules_category_owner 위반", func(t *testing.T) {
		_, err := q.CreateSchedule(ctx, singleTimed(kim, leeDef.ID, "남의 카테고리"))
		requirePgError(t, err, "23503", "fk_schedules_category_owner")
	})

	t.Run("Q-189 시각 반복인데 입력값이 없으면 ck_schedules_input_local_*", func(t *testing.T) {
		p := nyDailyRecurring(kim, def.ID, "입력값 없음")
		p.InputLocalStart, p.InputLocalEnd, p.InputTimeZone, p.BaseTimeZone = pgtype.Timestamp{}, pgtype.Timestamp{}, pgtype.Text{}, pgtype.Text{}
		_, err := q.CreateSchedule(ctx, p)
		requirePgError(t, err, "23514", "ck_schedules_input_local_presence", "ck_schedules_input_local_all_or_none")
	})

	s := createSchedule(t, q, singleTimed(kim, def.ID, "단건"))

	t.Run("BR-20 NFR-26 Q-94 GetSchedule: 소유자는 1행, 남·없는 ID는 ErrNoRows", func(t *testing.T) {
		got := getSchedule(t, q, s.ID, kim)
		if got.ID != s.ID || got.Title != "단건" {
			t.Errorf("GetSchedule = %+v", got)
		}
		_, err := q.GetSchedule(ctx, sqlc.GetScheduleParams{ID: s.ID, OwnerID: lee})
		requireNoRows(t, "남의 일정 조회", err)
		_, err = q.GetSchedule(ctx, sqlc.GetScheduleParams{ID: uuid.NewV7(), OwnerID: kim})
		requireNoRows(t, "없는 일정 조회", err)
	})

	t.Run("9.2절 LockScheduleForUpdate: 행을 잠그고, 남의 일정은 ErrNoRows", func(t *testing.T) {
		inTx(t, pool, func(tq *sqlc.Queries) {
			got, err := tq.LockScheduleForUpdate(ctx, sqlc.LockScheduleForUpdateParams{ID: s.ID, OwnerID: kim})
			if err != nil || got.ID != s.ID {
				t.Fatalf("LockScheduleForUpdate = %+v, %v", got, err)
			}
			requirePgError(t, tryLockNoWait(pool, s.ID), "55P03", "")
		})
		inTx(t, pool, func(tq *sqlc.Queries) {
			_, err := tq.LockScheduleForUpdate(ctx, sqlc.LockScheduleForUpdateParams{ID: s.ID, OwnerID: lee})
			requireNoRows(t, "남의 일정 잠금", err)
			if err := tryLockNoWait(pool, s.ID); err != nil {
				t.Errorf("남의 소유자 ID로 잠금을 시도했는데 행이 잠겼다: %v", err)
			}
		})
	})
}

// ---------------------------------------------------------------------
// 다른 소유자 ID로는 모두 0행(BR-20, NFR-26, Q-94)
// ---------------------------------------------------------------------

func TestScheduleQueries_BR20_OtherOwnerZeroRows(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	lee := insertActiveMember(t, pool, "lee01")
	def := createDefault(t, q, kim, t0)
	createDefault(t, q, lee, t0)
	t1 := t0.Add(time.Hour)

	single := createSchedule(t, q, singleTimed(kim, def.ID, "단일"))
	rec := createSchedule(t, q, nyDailyRecurring(kim, def.ID, "반복"))
	completeOccurrence(t, q, rec.ID, kim, pdate(2027, 3, 14), t0)

	t.Run("UpdateSchedule은 ErrNoRows", func(t *testing.T) {
		_, err := q.UpdateSchedule(ctx, sqlc.UpdateScheduleParams{
			CategoryID: def.ID, Title: "탈취", StartAt: tstz(t1), EndAt: tstz(t1), Now: t1, ID: single.ID, OwnerID: lee,
		})
		requireNoRows(t, "남의 일정 전체 갱신", err)
	})
	t.Run("DeleteSchedule은 0행", func(t *testing.T) {
		n, err := q.DeleteSchedule(ctx, sqlc.DeleteScheduleParams{ID: single.ID, OwnerID: lee})
		execRows(t, "DeleteSchedule(남)", 0, n, err)
	})
	t.Run("MoveSchedulePeriod는 0행", func(t *testing.T) {
		n, err := q.MoveSchedulePeriod(ctx, sqlc.MoveSchedulePeriodParams{
			StartAt: tstz(t1), EndAt: tstz(t1.Add(time.Hour)), Now: t1, ID: single.ID, OwnerID: lee,
		})
		execRows(t, "MoveSchedulePeriod(남)", 0, n, err)
	})
	t.Run("SetScheduleCompletedAt은 0행", func(t *testing.T) {
		n, err := q.SetScheduleCompletedAt(ctx, sqlc.SetScheduleCompletedAtParams{CompletedAt: tstz(t1), Now: t1, ID: single.ID, OwnerID: lee})
		execRows(t, "SetScheduleCompletedAt(남)", 0, n, err)
	})
	t.Run("회차 완료 삽입·삭제·날짜 삭제·전체 삭제는 0행, 목록은 빈 목록", func(t *testing.T) {
		n, err := q.InsertScheduleCompletion(ctx, sqlc.InsertScheduleCompletionParams{
			OccurrenceDate: pdate(2027, 3, 15), Now: t1, ScheduleID: rec.ID, OwnerID: lee,
		})
		execRows(t, "InsertScheduleCompletion(남)", 0, n, err)
		n, err = q.DeleteScheduleCompletion(ctx, sqlc.DeleteScheduleCompletionParams{
			ScheduleID: rec.ID, OccurrenceDate: pdate(2027, 3, 14), OwnerID: lee,
		})
		execRows(t, "DeleteScheduleCompletion(남)", 0, n, err)
		n, err = q.DeleteScheduleCompletionsByDates(ctx, sqlc.DeleteScheduleCompletionsByDatesParams{
			ScheduleID: rec.ID, OccurrenceDates: []pgtype.Date{pdate(2027, 3, 14)}, OwnerID: lee,
		})
		execRows(t, "DeleteScheduleCompletionsByDates(남)", 0, n, err)
		n, err = q.DeleteAllScheduleCompletions(ctx, sqlc.DeleteAllScheduleCompletionsParams{ScheduleID: rec.ID, OwnerID: lee})
		execRows(t, "DeleteAllScheduleCompletions(남)", 0, n, err)
		if got := completionDates(t, q, rec.ID, lee); len(got) != 0 {
			t.Errorf("남의 소유자 ID로 완료 기록 목록이 보인다: %v", got)
		}
	})
	t.Run("matched_completion_count·시간대 갱신은 0행", func(t *testing.T) {
		n, err := q.UpdateScheduleMatchedCompletionCount(ctx, sqlc.UpdateScheduleMatchedCompletionCountParams{
			MatchedCompletionCount: 1, Now: t1, ID: rec.ID, OwnerID: lee,
		})
		execRows(t, "UpdateScheduleMatchedCompletionCount(남)", 0, n, err)
		n, err = q.UpdateScheduleBaseTimeZone(ctx, sqlc.UpdateScheduleBaseTimeZoneParams{
			BaseTimeZone: tzSeoul, SeriesLastEndAt: tstz(nyLastEndKR), OccurrenceCount: i4(7), MatchedCompletionCount: 1,
			Now: t1, ID: rec.ID, OwnerID: lee,
		})
		execRows(t, "UpdateScheduleBaseTimeZone(남)", 0, n, err)
	})
	t.Run("남의 시도 뒤 소유자 행·완료 기록은 그대로", func(t *testing.T) {
		got := getSchedule(t, q, single.ID, kim)
		if got.Title != "단일" || got.CompletedAt.Valid || !got.UpdatedAt.Equal(t0) {
			t.Errorf("단일 일정이 바뀌었다: %+v", got)
		}
		eqTstz(t, "단일 start_at", got.StartAt, t0)
		r := getSchedule(t, q, rec.ID, kim)
		if r.BaseTimeZone.String != tzNewYork || r.MatchedCompletionCount.Int32 != 0 || !r.UpdatedAt.Equal(t0) {
			t.Errorf("반복 일정이 바뀌었다: %+v", r)
		}
		if got := completionDates(t, q, rec.ID, kim); !slices.Equal(got, dates(pdate(2027, 3, 14))) {
			t.Errorf("완료 기록 = %v, 기대 [2027-03-14]", got)
		}
	})
}

// ---------------------------------------------------------------------
// 전체 갱신(UC-09, BR-60, Q-139, Q-189)
// ---------------------------------------------------------------------

func TestScheduleQueries_UpdateSchedule(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	def := createDefault(t, q, kim, t0)
	work := createCategory(t, q, uuid.NewV7(), kim, "Work", t0)
	t1 := t0.Add(time.Hour)
	t2 := t0.Add(2 * time.Hour)

	s := createSchedule(t, q, singleTimed(kim, def.ID, "단일"))

	// 단일 → 시각 반복(기간·반복 규칙 저장): 입력 기준 일시·시간대와 파생 값을 함께 쓴다(5.3절).
	toRecurring := sqlc.UpdateScheduleParams{
		CategoryID: work.ID, Title: "반복으로", Memo: txt("메모"),
		StartAt: tstz(nyStartAt), EndAt: tstz(nyEndAt),
		RecurrenceFrequency: txt("DAILY"), RecurrenceUntil: pdate(2027, 3, 20), IsRecurring: true,
		InputLocalStart: tsLocal(nyInputStart), InputLocalEnd: tsLocal(nyInputEnd),
		InputTimeZone: txt(tzNewYork), BaseTimeZone: txt(tzNewYork),
		SeriesLastEndAt: tstz(nyLastEndNY), OccurrenceCount: i4(7), MatchedCompletionCount: i4(0),
		Now: t1, ID: s.ID, OwnerID: kim,
	}

	t.Run("BR-60 단일 → 반복에 completed_at을 남기면 ck_schedules_completed_single", func(t *testing.T) {
		p := toRecurring
		p.CompletedAt = tstz(t0)
		_, err := q.UpdateSchedule(ctx, p)
		requirePgError(t, err, "23514", "ck_schedules_completed_single")
	})

	t.Run("Q-189 전체 갱신이 입력 기준 일시·파생 값·카테고리·메모를 저장하고 created_at은 유지", func(t *testing.T) {
		got, err := q.UpdateSchedule(ctx, toRecurring)
		if err != nil {
			t.Fatalf("UpdateSchedule 실패: %v", err)
		}
		if got.CategoryID != work.ID || got.Title != "반복으로" || got.Memo.String != "메모" || !got.IsRecurring || got.RecurrenceFrequency.String != "DAILY" {
			t.Errorf("UpdateSchedule = %+v", got)
		}
		eqTstz(t, "start_at", got.StartAt, nyStartAt)
		eqTstz(t, "end_at", got.EndAt, nyEndAt)
		eqDate(t, "recurrence_until", got.RecurrenceUntil, pdate(2027, 3, 20))
		eqTs(t, "input_local_start", got.InputLocalStart, nyInputStart)
		eqTs(t, "input_local_end", got.InputLocalEnd, nyInputEnd)
		if got.InputTimeZone.String != tzNewYork || got.BaseTimeZone.String != tzNewYork {
			t.Errorf("input/base_time_zone = %v/%v", got.InputTimeZone, got.BaseTimeZone)
		}
		eqTstz(t, "series_last_end_at", got.SeriesLastEndAt, nyLastEndNY)
		eqTstz(t, "range_end_at", got.RangeEndAt, nyLastEndNY)
		if got.OccurrenceCount.Int32 != 7 || got.MatchedCompletionCount.Int32 != 0 || !got.MatchedCompletionCount.Valid {
			t.Errorf("occurrence_count/matched = %v/%v", got.OccurrenceCount, got.MatchedCompletionCount)
		}
		if !got.CreatedAt.Equal(t0) || !got.UpdatedAt.Equal(t1) {
			t.Errorf("created_at/updated_at = %v/%v, 기대 %v/%v", got.CreatedAt, got.UpdatedAt, t0, t1)
		}
		if again := getSchedule(t, q, s.ID, kim); !again.UpdatedAt.Equal(t1) || again.InputTimeZone.String != tzNewYork {
			t.Errorf("다시 읽은 값 = %+v", again)
		}
	})

	completeOccurrence(t, q, s.ID, kim, pdate(2027, 3, 14), t1)
	toSingleAllDay := sqlc.UpdateScheduleParams{
		CategoryID: def.ID, Title: "종일로", IsAllDay: true,
		StartDate: pdate(2027, 3, 5), EndDate: pdate(2027, 3, 6),
		Now: t2, ID: s.ID, OwnerID: kim,
	}

	t.Run("BR-60 완료 기록이 남은 반복 → 단일은 fk_schedule_completions_schedule 위반", func(t *testing.T) {
		_, err := q.UpdateSchedule(ctx, toSingleAllDay)
		requirePgError(t, err, "23503", "fk_schedule_completions_schedule")
	})

	t.Run("BR-60 완료 기록 전체 삭제 뒤 반복 → 단일 종일: 입력값·반복 파생 값 NULL, range_end_date = end_date", func(t *testing.T) {
		n, err := q.DeleteAllScheduleCompletions(ctx, sqlc.DeleteAllScheduleCompletionsParams{ScheduleID: s.ID, OwnerID: kim})
		execRows(t, "DeleteAllScheduleCompletions", 1, n, err)
		got, err := q.UpdateSchedule(ctx, toSingleAllDay)
		if err != nil {
			t.Fatalf("UpdateSchedule(단일 종일) 실패: %v", err)
		}
		if got.IsRecurring || !got.IsAllDay || got.StartAt.Valid || got.InputLocalStart.Valid || got.InputTimeZone.Valid ||
			got.BaseTimeZone.Valid || got.SeriesLastEndAt.Valid || got.OccurrenceCount.Valid || got.MatchedCompletionCount.Valid || got.Memo.Valid {
			t.Errorf("단일 종일 전환 뒤 = %+v", got)
		}
		eqDate(t, "range_end_date", got.RangeEndDate, pdate(2027, 3, 6))
		if !got.UpdatedAt.Equal(t2) {
			t.Errorf("updated_at = %v, 기대 %v", got.UpdatedAt, t2)
		}
	})

	t.Run("UC-12 DeleteSchedule: 1행, 완료 기록은 ON DELETE CASCADE", func(t *testing.T) {
		r := createSchedule(t, q, allDayDailyRecurring(kim, def.ID, "지울 반복"))
		completeOccurrence(t, q, r.ID, kim, pdate(2027, 3, 1), t1)
		completeOccurrence(t, q, r.ID, kim, pdate(2027, 3, 2), t1)
		n, err := q.DeleteSchedule(ctx, sqlc.DeleteScheduleParams{ID: r.ID, OwnerID: kim})
		execRows(t, "DeleteSchedule", 1, n, err)
		_, err = q.GetSchedule(ctx, sqlc.GetScheduleParams{ID: r.ID, OwnerID: kim})
		requireNoRows(t, "삭제한 일정 조회", err)
		if c := countRows(t, pool, `SELECT count(*) FROM schedule_completions WHERE schedule_id = $1`, r.ID); c != 0 {
			t.Errorf("완료 기록 %d건이 남았다", c)
		}
		n, err = q.DeleteSchedule(ctx, sqlc.DeleteScheduleParams{ID: r.ID, OwnerID: kim})
		execRows(t, "DeleteSchedule(두 번째)", 0, n, err)
	})
}

// ---------------------------------------------------------------------
// 드래그 이동(UC-10, BR-23, 데이터 모델 9.2절: 소유자·단일 일정 조건부 갱신)
// ---------------------------------------------------------------------

func TestScheduleQueries_MoveSchedulePeriod(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	def := createDefault(t, q, kim, t0)
	t1 := t0.Add(time.Hour)
	newStart := time.Date(2027, 3, 3, 1, 0, 0, 0, time.UTC)

	timed := createSchedule(t, q, singleTimed(kim, def.ID, "시각"))
	allDay := createSchedule(t, q, singleAllDay(kim, def.ID, "종일"))
	rec := createSchedule(t, q, nyDailyRecurring(kim, def.ID, "반복"))

	t.Run("단일 시각 일정은 1행, start_at/end_at·range_end_at·updated_at 갱신", func(t *testing.T) {
		n, err := q.MoveSchedulePeriod(ctx, sqlc.MoveSchedulePeriodParams{
			StartAt: tstz(newStart), EndAt: tstz(newStart.Add(time.Hour)), Now: t1, ID: timed.ID, OwnerID: kim,
		})
		execRows(t, "MoveSchedulePeriod(시각)", 1, n, err)
		got := getSchedule(t, q, timed.ID, kim)
		eqTstz(t, "start_at", got.StartAt, newStart)
		eqTstz(t, "end_at", got.EndAt, newStart.Add(time.Hour))
		eqTstz(t, "range_end_at", got.RangeEndAt, newStart.Add(time.Hour))
		if !got.UpdatedAt.Equal(t1) || got.Title != "시각" {
			t.Errorf("드래그 뒤 = %+v", got)
		}
	})

	t.Run("단일 종일 일정은 1행, start_date/end_date 갱신", func(t *testing.T) {
		n, err := q.MoveSchedulePeriod(ctx, sqlc.MoveSchedulePeriodParams{
			StartDate: pdate(2027, 3, 10), EndDate: pdate(2027, 3, 11), Now: t1, ID: allDay.ID, OwnerID: kim, IsAllDay: true,
		})
		execRows(t, "MoveSchedulePeriod(종일)", 1, n, err)
		got := getSchedule(t, q, allDay.ID, kim)
		eqDate(t, "start_date", got.StartDate, pdate(2027, 3, 10))
		eqDate(t, "range_end_date", got.RangeEndDate, pdate(2027, 3, 11))
	})

	t.Run("BR-23 반복 일정은 0행이고 그대로", func(t *testing.T) {
		n, err := q.MoveSchedulePeriod(ctx, sqlc.MoveSchedulePeriodParams{
			StartAt: tstz(newStart), EndAt: tstz(newStart.Add(time.Hour)), Now: t1, ID: rec.ID, OwnerID: kim,
		})
		execRows(t, "MoveSchedulePeriod(반복)", 0, n, err)
		got := getSchedule(t, q, rec.ID, kim)
		eqTstz(t, "반복 start_at", got.StartAt, nyStartAt)
		if !got.UpdatedAt.Equal(t0) {
			t.Errorf("반복 일정 updated_at이 바뀌었다: %v", got.UpdatedAt)
		}
	})

	t.Run("종류가 다른 이동(시각 일정을 종일로)은 0행", func(t *testing.T) {
		n, err := q.MoveSchedulePeriod(ctx, sqlc.MoveSchedulePeriodParams{
			StartDate: pdate(2027, 3, 10), EndDate: pdate(2027, 3, 10), Now: t1, ID: timed.ID, OwnerID: kim, IsAllDay: true,
		})
		execRows(t, "MoveSchedulePeriod(종류 불일치)", 0, n, err)
	})
}

// ---------------------------------------------------------------------
// 완료 표시·해제(UC-11, BR-24, 데이터 모델 5.5절·9.2절)
// ---------------------------------------------------------------------

func TestScheduleQueries_SingleCompletedAt(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	def := createDefault(t, q, kim, t0)
	t1 := t0.Add(time.Hour)
	t2 := t0.Add(2 * time.Hour)

	s := createSchedule(t, q, singleTimed(kim, def.ID, "단일"))
	rec := createSchedule(t, q, allDayDailyRecurring(kim, def.ID, "반복"))

	t.Run("BR-24 단일 일정 완료 표시: completed_at = 넘긴 시각", func(t *testing.T) {
		n, err := q.SetScheduleCompletedAt(ctx, sqlc.SetScheduleCompletedAtParams{CompletedAt: tstz(t1), Now: t1, ID: s.ID, OwnerID: kim})
		execRows(t, "SetScheduleCompletedAt(표시)", 1, n, err)
		got := getSchedule(t, q, s.ID, kim)
		eqTstz(t, "completed_at", got.CompletedAt, t1)
		if !got.UpdatedAt.Equal(t1) {
			t.Errorf("updated_at = %v, 기대 %v", got.UpdatedAt, t1)
		}
	})

	t.Run("BR-24 해제는 completed_at = NULL", func(t *testing.T) {
		n, err := q.SetScheduleCompletedAt(ctx, sqlc.SetScheduleCompletedAtParams{Now: t2, ID: s.ID, OwnerID: kim})
		execRows(t, "SetScheduleCompletedAt(해제)", 1, n, err)
		if got := getSchedule(t, q, s.ID, kim); got.CompletedAt.Valid || !got.UpdatedAt.Equal(t2) {
			t.Errorf("해제 뒤 = %+v", got)
		}
	})

	t.Run("BR-24 반복 일정에는 0행, completed_at은 NULL 유지", func(t *testing.T) {
		n, err := q.SetScheduleCompletedAt(ctx, sqlc.SetScheduleCompletedAtParams{CompletedAt: tstz(t1), Now: t1, ID: rec.ID, OwnerID: kim})
		execRows(t, "SetScheduleCompletedAt(반복)", 0, n, err)
		if got := getSchedule(t, q, rec.ID, kim); got.CompletedAt.Valid {
			t.Errorf("반복 일정 completed_at = %v", got.CompletedAt)
		}
	})
}

func TestScheduleQueries_OccurrenceCompletions(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	def := createDefault(t, q, kim, t0)
	t1 := t0.Add(time.Hour)
	t2 := t0.Add(2 * time.Hour)

	rec := createSchedule(t, q, allDayDailyRecurring(kim, def.ID, "반복"))
	single := createSchedule(t, q, singleTimed(kim, def.ID, "단일"))
	d1, d2, d3, d4 := pdate(2027, 3, 1), pdate(2027, 3, 2), pdate(2027, 3, 3), pdate(2027, 3, 4)

	t.Run("BR-24 회차 완료 삽입은 1행, completed_at = $now, is_recurring = true", func(t *testing.T) {
		completeOccurrence(t, q, rec.ID, kim, d1, t1)
		var at time.Time
		var isRec bool
		err := pool.QueryRow(ctx, `SELECT completed_at, is_recurring FROM schedule_completions WHERE schedule_id = $1 AND occurrence_date = $2`,
			rec.ID, d1).Scan(&at, &isRec)
		if err != nil || !at.Equal(t1) || !isRec {
			t.Errorf("완료 기록 = %v/%v, %v", at, isRec, err)
		}
	})

	t.Run("9.2절 같은 회차 중복 삽입은 ON CONFLICT DO NOTHING: 오류 없이 0행, 1건·첫 시각 유지", func(t *testing.T) {
		n, err := q.InsertScheduleCompletion(ctx, sqlc.InsertScheduleCompletionParams{OccurrenceDate: d1, Now: t2, ScheduleID: rec.ID, OwnerID: kim})
		execRows(t, "InsertScheduleCompletion(중복)", 0, n, err)
		if c := countRows(t, pool, `SELECT count(*) FROM schedule_completions WHERE schedule_id = $1 AND occurrence_date = $2`, rec.ID, d1); c != 1 {
			t.Errorf("중복 뒤 행 수 = %d, 기대 1", c)
		}
		if c := countRows(t, pool, `SELECT count(*) FROM schedule_completions WHERE schedule_id = $1 AND completed_at = $2`, rec.ID, t1); c != 1 {
			t.Error("중복 삽입이 completed_at을 덮어썼다")
		}
	})

	t.Run("BR-60 단일 일정·없는 일정에는 회차 완료 0행", func(t *testing.T) {
		n, err := q.InsertScheduleCompletion(ctx, sqlc.InsertScheduleCompletionParams{OccurrenceDate: d1, Now: t1, ScheduleID: single.ID, OwnerID: kim})
		execRows(t, "InsertScheduleCompletion(단일)", 0, n, err)
		n, err = q.InsertScheduleCompletion(ctx, sqlc.InsertScheduleCompletionParams{OccurrenceDate: d1, Now: t1, ScheduleID: uuid.NewV7(), OwnerID: kim})
		execRows(t, "InsertScheduleCompletion(없음)", 0, n, err)
	})

	t.Run("목록은 회차 시작 일자 오름차순", func(t *testing.T) {
		completeOccurrence(t, q, rec.ID, kim, d4, t1)
		completeOccurrence(t, q, rec.ID, kim, d3, t1)
		completeOccurrence(t, q, rec.ID, kim, d2, t1)
		if got := completionDates(t, q, rec.ID, kim); !slices.Equal(got, dates(d1, d2, d3, d4)) {
			t.Errorf("목록 = %v, 기대 [03-01 03-02 03-03 03-04]", got)
		}
	})

	t.Run("BR-24 회차 완료 해제: 1행, 다시 하면 0행", func(t *testing.T) {
		p := sqlc.DeleteScheduleCompletionParams{ScheduleID: rec.ID, OccurrenceDate: d2, OwnerID: kim}
		n, err := q.DeleteScheduleCompletion(ctx, p)
		execRows(t, "DeleteScheduleCompletion", 1, n, err)
		n, err = q.DeleteScheduleCompletion(ctx, p)
		execRows(t, "DeleteScheduleCompletion(두 번째)", 0, n, err)
	})

	t.Run("Q-139 날짜 목록 삭제는 있는 것만 지운 수를 돌려준다", func(t *testing.T) {
		n, err := q.DeleteScheduleCompletionsByDates(ctx, sqlc.DeleteScheduleCompletionsByDatesParams{
			ScheduleID: rec.ID, OccurrenceDates: []pgtype.Date{d1, d2, d3}, OwnerID: kim,
		})
		execRows(t, "DeleteScheduleCompletionsByDates", 2, n, err)
		if got := completionDates(t, q, rec.ID, kim); !slices.Equal(got, dates(d4)) {
			t.Errorf("남은 목록 = %v, 기대 [03-04]", got)
		}
	})

	t.Run("BR-60 전체 삭제는 남은 수를 돌려주고 목록은 빈 목록", func(t *testing.T) {
		completeOccurrence(t, q, rec.ID, kim, d1, t1)
		n, err := q.DeleteAllScheduleCompletions(ctx, sqlc.DeleteAllScheduleCompletionsParams{ScheduleID: rec.ID, OwnerID: kim})
		execRows(t, "DeleteAllScheduleCompletions", 2, n, err)
		if got := completionDates(t, q, rec.ID, kim); len(got) != 0 {
			t.Errorf("전체 삭제 뒤 목록 = %v", got)
		}
	})

	t.Run("BR-26 matched_completion_count 갱신: 반복 1행, 단일 0행, occurrence_count 초과는 CHECK 위반", func(t *testing.T) {
		n, err := q.UpdateScheduleMatchedCompletionCount(ctx, sqlc.UpdateScheduleMatchedCompletionCountParams{
			MatchedCompletionCount: 3, Now: t2, ID: rec.ID, OwnerID: kim,
		})
		execRows(t, "UpdateScheduleMatchedCompletionCount", 1, n, err)
		if got := getSchedule(t, q, rec.ID, kim); got.MatchedCompletionCount.Int32 != 3 || !got.UpdatedAt.Equal(t2) || got.OccurrenceCount.Int32 != 7 {
			t.Errorf("갱신 뒤 = matched %v, occurrence %v, updated_at %v", got.MatchedCompletionCount, got.OccurrenceCount, got.UpdatedAt)
		}
		n, err = q.UpdateScheduleMatchedCompletionCount(ctx, sqlc.UpdateScheduleMatchedCompletionCountParams{
			MatchedCompletionCount: 1, Now: t2, ID: single.ID, OwnerID: kim,
		})
		execRows(t, "UpdateScheduleMatchedCompletionCount(단일)", 0, n, err)
		if got := getSchedule(t, q, single.ID, kim); got.MatchedCompletionCount.Valid {
			t.Errorf("단일 일정 matched_completion_count = %v", got.MatchedCompletionCount)
		}
		_, err = q.UpdateScheduleMatchedCompletionCount(ctx, sqlc.UpdateScheduleMatchedCompletionCountParams{
			MatchedCompletionCount: 8, Now: t2, ID: rec.ID, OwnerID: kim,
		})
		requirePgError(t, err, "23514", "ck_schedules_matched_completion_count")
	})
}

// ---------------------------------------------------------------------
// 시간대 변경(UC-03, BR-06, Q-138, Q-189, 데이터 모델 5.6절·5.7절·9.2절)
// ---------------------------------------------------------------------

func TestScheduleQueries_Q189_TimeZoneChange(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	lee := insertActiveMember(t, pool, "lee01")
	def := createDefault(t, q, kim, t0)
	leeDef := createDefault(t, q, lee, t0)
	t1 := t0.Add(time.Hour)
	t2 := t0.Add(2 * time.Hour)

	// 시각 반복 2건을 id 역순으로 만들어 잠금 결과가 등록 순서가 아니라 id 순인지 본다.
	ids := sortedIDs(2)
	pB := weeklyTimedOpenEnded(kim, def.ID, "주간")
	pB.ID = ids[1]
	b := createSchedule(t, q, pB)
	pA := nyDailyRecurring(kim, def.ID, "뉴욕 매일")
	pA.ID = ids[0]
	a := createSchedule(t, q, pA)

	allDayRec := createSchedule(t, q, allDayDailyRecurring(kim, def.ID, "종일 반복"))
	single := createSchedule(t, q, singleTimed(kim, def.ID, "단일"))
	leeRec := createSchedule(t, q, nyDailyRecurring(lee, leeDef.ID, "남의 반복"))

	completeOccurrence(t, q, a.ID, kim, pdate(2027, 3, 15), t0)
	completeOccurrence(t, q, a.ID, kim, pdate(2027, 3, 14), t0)
	completeOccurrence(t, q, b.ID, kim, pdate(2027, 1, 4), t0)
	completeOccurrence(t, q, allDayRec.ID, kim, pdate(2027, 3, 1), t0)
	completeOccurrence(t, q, leeRec.ID, lee, pdate(2027, 3, 14), t0)

	t.Run("9.2절 소유자의 시각 반복 일정만 id 오름차순으로 잠긴다", func(t *testing.T) {
		inTx(t, pool, func(tq *sqlc.Queries) {
			rows, err := tq.LockOwnerTimedRecurringSchedulesForUpdate(ctx, kim)
			if err != nil {
				t.Fatalf("LockOwnerTimedRecurringSchedulesForUpdate 실패: %v", err)
			}
			got := make([]uuid.UUID, len(rows))
			for i, r := range rows {
				got[i] = r.ID
			}
			if !slices.Equal(got, []uuid.UUID{a.ID, b.ID}) {
				t.Errorf("잠근 일정 = %v, 기대 [%v %v](id 순)", got, a.ID, b.ID)
			}
			for _, id := range []uuid.UUID{a.ID, b.ID} {
				requirePgError(t, tryLockNoWait(pool, id), "55P03", "")
			}
			for label, id := range map[string]uuid.UUID{"종일 반복": allDayRec.ID, "단일": single.ID, "남의 반복": leeRec.ID} {
				if err := tryLockNoWait(pool, id); err != nil {
					t.Errorf("%s 일정이 잠겼다: %v", label, err)
				}
			}
		})
		inTx(t, pool, func(tq *sqlc.Queries) {
			rows, err := tq.LockOwnerTimedRecurringSchedulesForUpdate(ctx, uuid.NewV7())
			if err != nil || rows == nil || len(rows) != 0 {
				t.Errorf("일정 없는 회원 = %v, %v (빈 목록 기대)", rows, err)
			}
		})
	})

	t.Run("5.6절 (4) 소유자의 시각 반복 일정 완료 기록만 (일정 id, 일자) 순", func(t *testing.T) {
		rows, err := q.ListOwnerTimedRecurringScheduleCompletions(ctx, kim)
		if err != nil {
			t.Fatalf("ListOwnerTimedRecurringScheduleCompletions 실패: %v", err)
		}
		type key struct {
			id uuid.UUID
			d  time.Time
		}
		var got []key
		for _, r := range rows {
			got = append(got, key{r.ScheduleID, r.OccurrenceDate.Time})
		}
		want := []key{
			{a.ID, pdate(2027, 3, 14).Time}, {a.ID, pdate(2027, 3, 15).Time}, {b.ID, pdate(2027, 1, 4).Time},
		}
		if !slices.Equal(got, want) {
			t.Errorf("완료 기록 = %v, 기대 %v", got, want)
		}
	})

	// keepInput은 Q-189(입력 기준 일시·입력 시간대·첫 회차 기간 불변)와 반복 규칙·완료 기록 불변을 본다.
	keepInput := func(t *testing.T, got sqlc.Schedule) {
		t.Helper()
		eqTs(t, "input_local_start", got.InputLocalStart, nyInputStart)
		eqTs(t, "input_local_end", got.InputLocalEnd, nyInputEnd)
		if got.InputTimeZone.String != tzNewYork {
			t.Errorf("input_time_zone = %v, 기대 %s", got.InputTimeZone, tzNewYork)
		}
		eqTstz(t, "start_at", got.StartAt, nyStartAt)
		eqTstz(t, "end_at", got.EndAt, nyEndAt)
		eqDate(t, "recurrence_until", got.RecurrenceUntil, pdate(2027, 3, 20))
		if got.RecurrenceFrequency.String != "DAILY" || got.Title != "뉴욕 매일" || !got.CreatedAt.Equal(t0) {
			t.Errorf("반복 규칙·제목·created_at이 바뀌었다: %+v", got)
		}
		if ds := completionDates(t, q, a.ID, kim); !slices.Equal(ds, dates(pdate(2027, 3, 14), pdate(2027, 3, 15))) {
			t.Errorf("완료 기록 = %v", ds)
		}
	}

	t.Run("5.7절 2단계 서울로 변경: base_time_zone·파생 값만 바뀌고 입력값·기간은 그대로", func(t *testing.T) {
		n, err := q.UpdateScheduleBaseTimeZone(ctx, sqlc.UpdateScheduleBaseTimeZoneParams{
			BaseTimeZone: tzSeoul, SeriesLastEndAt: tstz(nyLastEndKR), OccurrenceCount: i4(7), MatchedCompletionCount: 2,
			Now: t1, ID: a.ID, OwnerID: kim,
		})
		execRows(t, "UpdateScheduleBaseTimeZone(서울)", 1, n, err)
		got := getSchedule(t, q, a.ID, kim)
		keepInput(t, got)
		if got.BaseTimeZone.String != tzSeoul || got.OccurrenceCount.Int32 != 7 || got.MatchedCompletionCount.Int32 != 2 || !got.UpdatedAt.Equal(t1) {
			t.Errorf("서울 변경 뒤 = base %v, occurrence %v, matched %v, updated_at %v",
				got.BaseTimeZone, got.OccurrenceCount, got.MatchedCompletionCount, got.UpdatedAt)
		}
		eqTstz(t, "series_last_end_at", got.SeriesLastEndAt, nyLastEndKR)
		eqTstz(t, "range_end_at(생성 컬럼)", got.RangeEndAt, nyLastEndKR)
	})

	t.Run("5.7절 3단계 뉴욕으로 되돌림: 1단계 파생 값 복원, 입력값 그대로", func(t *testing.T) {
		n, err := q.UpdateScheduleBaseTimeZone(ctx, sqlc.UpdateScheduleBaseTimeZoneParams{
			BaseTimeZone: tzNewYork, SeriesLastEndAt: tstz(nyLastEndNY), OccurrenceCount: i4(7), MatchedCompletionCount: 2,
			Now: t2, ID: a.ID, OwnerID: kim,
		})
		execRows(t, "UpdateScheduleBaseTimeZone(뉴욕)", 1, n, err)
		got := getSchedule(t, q, a.ID, kim)
		keepInput(t, got)
		if got.BaseTimeZone.String != tzNewYork || !got.UpdatedAt.Equal(t2) {
			t.Errorf("뉴욕 복귀 뒤 = base %v, updated_at %v", got.BaseTimeZone, got.UpdatedAt)
		}
		eqTstz(t, "range_end_at", got.RangeEndAt, nyLastEndNY)
	})

	t.Run("무기한 시각 반복: series_last_end_at·occurrence_count NULL 유지, base_time_zone만 변경", func(t *testing.T) {
		n, err := q.UpdateScheduleBaseTimeZone(ctx, sqlc.UpdateScheduleBaseTimeZoneParams{
			BaseTimeZone: tzNewYork, MatchedCompletionCount: 1, Now: t1, ID: b.ID, OwnerID: kim,
		})
		execRows(t, "UpdateScheduleBaseTimeZone(무기한)", 1, n, err)
		got := getSchedule(t, q, b.ID, kim)
		if got.BaseTimeZone.String != tzNewYork || got.InputTimeZone.String != tzSeoul || got.SeriesLastEndAt.Valid || got.RangeEndAt.Valid || got.OccurrenceCount.Valid {
			t.Errorf("무기한 반복 변경 뒤 = %+v", got)
		}
		eqTstz(t, "start_at", got.StartAt, pB.StartAt.Time)
	})

	t.Run("5.6절 종일 반복·단일 일정·남의 일정은 대상 아님(0행, 그대로)", func(t *testing.T) {
		for label, c := range map[string]struct{ id, owner uuid.UUID }{
			"종일 반복": {allDayRec.ID, kim}, "단일": {single.ID, kim}, "남의 반복": {leeRec.ID, kim},
		} {
			n, err := q.UpdateScheduleBaseTimeZone(ctx, sqlc.UpdateScheduleBaseTimeZoneParams{
				BaseTimeZone: tzSeoul, MatchedCompletionCount: 0, Now: t1, ID: c.id, OwnerID: c.owner,
			})
			execRows(t, "UpdateScheduleBaseTimeZone("+label+")", 0, n, err)
		}
		if got := getSchedule(t, q, allDayRec.ID, kim); got.BaseTimeZone.Valid || !got.UpdatedAt.Equal(t0) {
			t.Errorf("종일 반복이 바뀌었다: %+v", got)
		}
		if got := getSchedule(t, q, single.ID, kim); got.BaseTimeZone.Valid || !got.UpdatedAt.Equal(t0) {
			t.Errorf("단일 일정이 바뀌었다: %+v", got)
		}
		if got := getSchedule(t, q, leeRec.ID, lee); got.BaseTimeZone.String != tzNewYork || !got.UpdatedAt.Equal(t0) {
			t.Errorf("남의 일정이 바뀌었다: %+v", got)
		}
	})
}
