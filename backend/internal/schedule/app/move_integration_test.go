//go:build integration

// 드래그 이동과 완료 표시·해제(BE-28) 통합 시험. 실제 ScheduleRepository, CompletionRepository, CategoryRepository,
// TxManager(PostgreSQL)를 쓰고 소유자 시간대 포트만 가짜다. 기대 동작은 UC-10, UC-11, BR-20, BR-23, BR-24, BR-61,
// Q-87, Q-111, Q-140, NFR-26, Q-94, 데이터 모델 9.2절, PRD AC-28, AC-29, AC-31, AC-32, AC-80, AC-90에서 옮겼다.
// 시간대는 이름으로 읽는다(DEP-04).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/schedule/app/
package app_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
)

func timeAt(t *testing.T, zone string, y int, m time.Month, d, h, mi int) time.Time {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(y, m, d, h, mi, 0, 0, loc)
}

func TestMoveIntegration_AC28_AC80_AC90_Q140_PeriodStoredAndRejectedMoveKeepsRow(t *testing.T) {
	ctx := context.Background()
	t.Run("AC-28 서울 3/3 10:00~3/4 12:00을 3/5로", func(t *testing.T) {
		e := newUpdItEnv(t, zoneSeoul)
		v, err := e.svc.RegisterSchedule(ctx, e.owner, single("출장", "2027-03-03", "10:00", "2027-03-04", "12:00"))
		if err != nil {
			t.Fatal(err)
		}
		out, err := e.svc.MoveSchedule(ctx, e.owner, v.ID, mvMove("2027-03-05", "10:00"))
		if err != nil {
			t.Fatal(err)
		}
		r := e.row(t, v.ID)
		if r.startAt == nil || !r.startAt.Equal(timeAt(t, zoneSeoul, 2027, 3, 5, 10, 0)) || !r.endAt.Equal(timeAt(t, zoneSeoul, 2027, 3, 6, 12, 0)) ||
			sv(out.Period.Start) != "2027-03-05T10:00:00+09:00" || sv(out.Period.End) != "2027-03-06T12:00:00+09:00" {
			t.Errorf("행 = %+v, 응답 = %+v", r, out.Period)
		}
	})
	t.Run("AC-80 뉴욕 3/13 22:00~3/14 04:00을 3/12로", func(t *testing.T) {
		e := newUpdItEnv(t, zoneNY)
		v, err := e.svc.RegisterSchedule(ctx, e.owner, single("야간", "2027-03-13", "22:00", "2027-03-14", "04:00"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.MoveSchedule(ctx, e.owner, v.ID, mvMove("2027-03-12", "22:00")); err != nil {
			t.Fatal(err)
		}
		r := e.row(t, v.ID)
		if !r.startAt.Equal(timeAt(t, zoneNY, 2027, 3, 12, 22, 0)) || !r.endAt.Equal(timeAt(t, zoneNY, 2027, 3, 13, 4, 0)) {
			t.Errorf("행 = %v ~ %v", r.startAt, r.endAt)
		}
		if d := r.endAt.Sub(*r.startAt); d != 6*time.Hour {
			t.Errorf("절대 길이 = %v, want 6h", d)
		}
	})
	t.Run("AC-90 뉴욕 A는 03:30~04:00, B는 거부되고 원래 기간이 남는다", func(t *testing.T) {
		e := newUpdItEnv(t, zoneNY)
		a, err := e.svc.RegisterSchedule(ctx, e.owner, single("A", "2027-03-13", "02:30", "2027-03-13", "04:00"))
		if err != nil {
			t.Fatal(err)
		}
		b, err := e.svc.RegisterSchedule(ctx, e.owner, single("B", "2027-03-13", "02:30", "2027-03-13", "03:15"))
		if err != nil {
			t.Fatal(err)
		}
		before := e.row(t, b.ID)
		if _, err := e.svc.MoveSchedule(ctx, e.owner, a.ID, mvMove("2027-03-14", "02:30")); err != nil {
			t.Fatal(err)
		}
		ra := e.row(t, a.ID)
		if !ra.startAt.Equal(timeAt(t, zoneNY, 2027, 3, 14, 3, 30)) || !ra.endAt.Equal(timeAt(t, zoneNY, 2027, 3, 14, 4, 0)) {
			t.Errorf("A = %v ~ %v", ra.startAt, ra.endAt)
		}
		_, err = e.svc.MoveSchedule(ctx, e.owner, b.ID, mvMove("2027-03-14", "02:30"))
		if got := regFieldCodes(t, err); !slices.Equal(got["period"], []string{"START_AFTER_END"}) {
			t.Fatalf("B err = %v", err)
		}
		if after := e.row(t, b.ID); !after.startAt.Equal(*before.startAt) || !after.endAt.Equal(*before.endAt) {
			t.Errorf("거부된 이동이 기간을 바꿨다: %v ~ %v", after.startAt, after.endAt)
		}
	})
}

func TestMoveIntegration_AC29_Q87_RecurringAndConversionKeepRows(t *testing.T) {
	ctx := context.Background()
	e := newUpdItEnv(t, zoneSeoul)
	rec, err := e.svc.RegisterSchedule(ctx, e.owner, wedInput())
	if err != nil {
		t.Fatal(err)
	}
	allDay, err := e.svc.RegisterSchedule(ctx, e.owner, single("휴가", "2027-03-03", "", "2027-03-05", ""))
	if err != nil {
		t.Fatal(err)
	}
	timed, err := e.svc.RegisterSchedule(ctx, e.owner, single("회의", "2027-03-03", "10:00", "2027-03-03", "11:00"))
	if err != nil {
		t.Fatal(err)
	}
	beforeRec := e.row(t, rec.ID)

	if _, err := e.svc.MoveSchedule(ctx, e.owner, rec.ID, mvMove("2027-03-10", "10:00")); !errors.Is(err, domain.ErrScheduleNotMovable) {
		t.Errorf("반복 이동 err = %v, want SCHEDULE_NOT_MOVABLE", err)
	}
	if _, err := e.svc.MoveSchedule(ctx, e.owner, allDay.ID, mvMove("2027-03-10", "10:00")); err == nil {
		t.Error("종일 → 시각 전환은 거부되어야 한다")
	}
	if _, err := e.svc.MoveSchedule(ctx, e.owner, timed.ID, mvMove("2027-03-10", "")); err == nil {
		t.Error("시각 → 종일 전환은 거부되어야 한다")
	}
	out, err := e.svc.MoveSchedule(ctx, e.owner, allDay.ID, mvMove("2027-03-10", ""))
	if err != nil || sv(out.Period.StartDate) != "2027-03-10" || sv(out.Period.EndDate) != "2027-03-12" {
		t.Fatalf("종일 이동 = %+v, err = %v", out.Period, err)
	}
	r := e.row(t, allDay.ID)
	if !r.isAllDay || r.startAt != nil {
		t.Errorf("종일 행 = %+v", r)
	}
	if after := e.row(t, rec.ID); after.startAt == nil || !after.startAt.Equal(*beforeRec.startAt) {
		t.Errorf("반복 일정이 바뀌었다: %+v", after)
	}
}

func TestCompletionIntegration_AC31_BR24_SingleMarkAndClear(t *testing.T) {
	ctx := context.Background()
	e := newUpdItEnv(t, zoneSeoul) // 현재 2027-03-01 시계(regItEnv 시계) 기준 3/5 일정은 시작 전이다.
	v, err := e.svc.RegisterSchedule(ctx, e.owner, single("회의", "2027-03-05", "10:00", "2027-03-05", "11:00"))
	if err != nil {
		t.Fatal(err)
	}
	completedAt := func() *time.Time {
		var at *time.Time
		if err := e.pool.QueryRow(ctx, `SELECT completed_at FROM schedules WHERE id=$1`, v.ID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	for i := range 2 {
		st, err := e.svc.SetScheduleCompletion(ctx, e.owner, v.ID, true)
		if err != nil || !st.Completed || st.ProgressStatus != "COMPLETED" || completedAt() == nil {
			t.Fatalf("완료 %d번째: %+v, %v", i+1, st, err)
		}
	}
	for i := range 2 {
		st, err := e.svc.SetScheduleCompletion(ctx, e.owner, v.ID, false)
		if err != nil || st.Completed || st.ProgressStatus != "NOT_STARTED" || completedAt() != nil {
			t.Fatalf("해제 %d번째: %+v, %v", i+1, st, err)
		}
	}
	rec, err := e.svc.RegisterSchedule(ctx, e.owner, wedInput())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SetScheduleCompletion(ctx, e.owner, rec.ID, true); !errors.Is(err, domain.ErrCompletionTargetMismatch) {
		t.Errorf("반복 일정 단일 완료 err = %v", err)
	}
	if _, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, v.ID, day(3, 5), true); !errors.Is(err, domain.ErrCompletionTargetMismatch) {
		t.Errorf("단일 일정 회차 완료 err = %v", err)
	}
}

func TestCompletionIntegration_AC32_BR24_OnlyOneOccurrenceRecordedAndCountUpdated(t *testing.T) {
	for _, zone := range []string{zoneSeoul, zoneNY} {
		t.Run(zone, func(t *testing.T) {
			ctx := context.Background()
			e := newUpdItEnv(t, zone)
			v, err := e.svc.RegisterSchedule(ctx, e.owner, recurring(single("운동", "2027-03-01", "10:00", "2027-03-01", "11:00"), "DAILY", nil, "2027-03-05"))
			if err != nil {
				t.Fatal(err)
			}
			for i := range 2 {
				st, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, v.ID, day(3, 3), true)
				if err != nil || !st.Completed || st.ProgressStatus != "COMPLETED" || st.OccurrenceStartDate == nil || st.OccurrenceStartDate.String() != "2027-03-03" {
					t.Fatalf("완료 %d번째: %+v, %v", i+1, st, err)
				}
			}
			if got := e.completionDates(t, v.ID); !slices.Equal(got, []string{"2027-03-03"}) {
				t.Errorf("기록 = %v, 3/3만 남아야 한다", got)
			}
			if r := e.row(t, v.ID); r.matchedCnt == nil || *r.matchedCnt != 1 {
				t.Errorf("일치 완료 수 = %v, want 1", r.matchedCnt)
			}

			_, err = e.svc.SetOccurrenceCompletion(ctx, e.owner, v.ID, day(3, 6), true)
			if got := regFieldCodes(t, err); !slices.Equal(got["occurrenceStartDate"], []string{"NOT_AN_OCCURRENCE"}) {
				t.Errorf("종료일 뒤 날짜 err = %v", err)
			}
			_, err = e.svc.SetOccurrenceCompletion(ctx, e.owner, v.ID, day(2, 28), true)
			if got := regFieldCodes(t, err); !slices.Equal(got["occurrenceStartDate"], []string{"NOT_AN_OCCURRENCE"}) {
				t.Errorf("시작 전 날짜 err = %v", err)
			}
			if got := e.completionDates(t, v.ID); !slices.Equal(got, []string{"2027-03-03"}) {
				t.Errorf("거부된 요청이 기록을 바꿨다: %v", got)
			}

			if _, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, v.ID, day(3, 3), false); err != nil {
				t.Fatal(err)
			}
			if got := e.completionDates(t, v.ID); len(got) != 0 {
				t.Errorf("해제 뒤 기록 = %v", got)
			}
			if r := e.row(t, v.ID); r.matchedCnt == nil || *r.matchedCnt != 0 {
				t.Errorf("해제 뒤 일치 완료 수 = %v, want 0", r.matchedCnt)
			}
		})
	}
}

func TestCompletionIntegration_AC27_NFR26_Q94_OthersAreNotFoundAndNothingChanges(t *testing.T) {
	ctx := context.Background()
	e := newUpdItEnv(t, zoneSeoul)
	other, _ := e.member(t, "lee01")
	rec, err := e.svc.RegisterSchedule(ctx, e.owner, wedInput())
	if err != nil {
		t.Fatal(err)
	}
	one, err := e.svc.RegisterSchedule(ctx, e.owner, single("회의", "2027-03-05", "10:00", "2027-03-05", "11:00"))
	if err != nil {
		t.Fatal(err)
	}
	beforeOne := e.row(t, one.ID)
	check := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, domain.ErrScheduleNotFound) {
			t.Errorf("%s: err = %v, want SCHEDULE_NOT_FOUND", name, err)
		}
	}
	_, err = e.svc.MoveSchedule(ctx, other, one.ID, mvMove("2027-03-06", "10:00"))
	check("남의 이동", err)
	_, err = e.svc.SetScheduleCompletion(ctx, other, one.ID, true)
	check("남의 단일 완료", err)
	_, err = e.svc.SetOccurrenceCompletion(ctx, other, rec.ID, day(3, 3), true)
	check("남의 회차 완료", err)
	_, err = e.svc.MoveSchedule(ctx, e.owner, uuid.NewV7(), mvMove("2027-03-06", "10:00"))
	check("없는 일정 이동", err)
	if after := e.row(t, one.ID); !after.startAt.Equal(*beforeOne.startAt) || len(e.completionDates(t, rec.ID)) != 0 {
		t.Error("남의 요청이 데이터를 바꿨다")
	}
}

func TestCompletionIntegration_DataModel92_ConcurrentMarksKeepCountConsistent(t *testing.T) {
	ctx := context.Background()
	e := newUpdItEnv(t, zoneSeoul)
	v, err := e.svc.RegisterSchedule(ctx, e.owner, recurring(single("운동", "2027-03-01", "10:00", "2027-03-01", "11:00"), "DAILY", nil, "2027-03-31"))
	if err != nil {
		t.Fatal(err)
	}
	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.svc.SetOccurrenceCompletion(ctx, e.owner, v.ID, day(3, 1+i), true)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("동시 완료 %d: %v", i, err)
		}
	}
	if got := e.completionDates(t, v.ID); len(got) != n {
		t.Errorf("기록 %d건, want %d", len(got), n)
	}
	// 일정 행을 잠가 직렬화하므로 마지막 저장이 실제 기록 수와 같다.
	if r := e.row(t, v.ID); r.matchedCnt == nil || *r.matchedCnt != n {
		t.Errorf("일치 완료 수 = %v, want %d", r.matchedCnt, n)
	}
}
