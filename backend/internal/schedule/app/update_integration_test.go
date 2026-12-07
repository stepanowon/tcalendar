//go:build integration

// 일정 상세·수정·수정 검증 전용·삭제(BE-27) 통합 시험. 실제 ScheduleRepository, CompletionRepository, CategoryRepository,
// TxManager(PostgreSQL)를 쓰고 소유자 시간대 포트만 가짜다. 기대 동작은 UC-09, BR-20, BR-27, BR-60, Q-113, Q-139, Q-189,
// NFR-26, Q-94, 데이터 모델 9.2절, PRD AC-25, AC-27, AC-86, AC-89에서 옮겼다. 시간대는 이름으로 읽는다(DEP-04).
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
	"uuid"

	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

type updItEnv struct {
	*regItEnv
	comps *schedulepg.CompletionRepository
}

func newUpdItEnv(t *testing.T, zone string) *updItEnv {
	t.Helper()
	e := newRegItEnv(t, zone)
	comps := schedulepg.NewCompletionRepository(e.tx)
	e.svc = app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: schedulepg.NewScheduleRepository(e.tx), Completions: comps, Categories: e.cats,
		Owners: regOwners{loc: mustLoc(t, zone)}, Clock: fixedClock{e.clock},
	})
	return &updItEnv{regItEnv: e, comps: comps}
}

// complete는 회차를 완료로 표시한다(BE-28의 방식: 일정 행을 잠근 뒤 기록을 넣는다).
func (e *updItEnv) complete(t *testing.T, id uuid.UUID, dates ...localtime.Date) {
	t.Helper()
	sched := schedulepg.NewScheduleRepository(e.tx)
	err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		if _, err := sched.LockForUpdate(ctx, e.owner, id); err != nil {
			return err
		}
		for _, d := range dates {
			if _, err := e.comps.Set(ctx, e.owner, id, d, e.clock); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("완료 표시 실패: %v", err)
	}
}

func (e *updItEnv) completionDates(t *testing.T, id uuid.UUID) []string {
	t.Helper()
	var out []string
	err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		rows, err := e.comps.ListBySchedule(ctx, e.owner, id)
		for _, r := range rows {
			out = append(out, r.OccurrenceDate.String())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func wedInput() app.ScheduleInput {
	return recurring(single("주간 회의", "2027-03-03", "10:00", "2027-03-03", "11:00"), "WEEKLY", []string{"WED"}, "")
}

func thursdayInput() app.ScheduleInput {
	return recurring(single("주간 리뷰", "2027-03-04", "10:00", "2027-03-04", "11:00"), "WEEKLY", []string{"THU"}, "")
}

func TestUpdateIntegration_AC25_AC86_AC89_BR60_Q139_ConfirmationAndRecountAgainstDB(t *testing.T) {
	for _, zone := range []string{zoneSeoul, zoneNY} {
		t.Run(zone, func(t *testing.T) {
			ctx := context.Background()
			e := newUpdItEnv(t, zone)
			first, second, third := localtime.Date{Year: 2027, Month: 3, Day: 3}, localtime.Date{Year: 2027, Month: 3, Day: 10}, localtime.Date{Year: 2027, Month: 3, Day: 17}
			v, err := e.svc.RegisterSchedule(ctx, e.owner, wedInput())
			if err != nil {
				t.Fatal(err)
			}
			id := v.ID
			e.complete(t, id, first, second)

			// 시각만 바꾸면 확인 없이 저장되고 기록 2건이 유지된다. 일치 완료 수도 2다(AC-25, AC-86).
			timeOnly := recurring(single("주간 회의", "2027-03-03", "14:00", "2027-03-03", "15:00"), "WEEKLY", []string{"WED"}, "")
			if _, err := e.svc.UpdateSchedule(ctx, e.owner, id, timeOnly, nil); err != nil {
				t.Fatal(err)
			}
			r := e.row(t, id)
			if got := e.completionDates(t, id); !slices.Equal(got, []string{"2027-03-03", "2027-03-10"}) ||
				r.matchedCnt == nil || *r.matchedCnt != 2 || r.inputStart == nil || *r.inputStart != "2027-03-03T14:00" {
				t.Fatalf("기록 %v, 행 %+v", got, r)
			}

			// 목요일로 바꾸려면 확인이 필요하다. 거부되면 아무것도 바뀌지 않는다.
			before := e.row(t, id)
			_, err = e.svc.UpdateSchedule(ctx, e.owner, id, thursdayInput(), nil)
			requireConfirmation(t, err, 2)
			// 확인 화면을 띄운 뒤 다른 기기에서 3/17을 완료하면 확인한 수 2가 틀려 3으로 다시 확인받는다(AC-89).
			e.complete(t, id, third)
			_, err = e.svc.UpdateSchedule(ctx, e.owner, id, thursdayInput(), intp(2))
			requireConfirmation(t, err, 3)
			if after := e.row(t, id); after.title != before.title || after.startAt == nil || !after.startAt.Equal(*before.startAt) {
				t.Fatalf("거부된 수정이 일정을 바꿨다: %+v", after)
			}
			if got := e.completionDates(t, id); len(got) != 3 {
				t.Fatalf("거부된 수정이 기록을 지웠다: %v", got)
			}

			if _, err := e.svc.UpdateSchedule(ctx, e.owner, id, thursdayInput(), intp(3)); err != nil {
				t.Fatal(err)
			}
			r = e.row(t, id)
			if got := e.completionDates(t, id); len(got) != 0 || r.title != "주간 리뷰" || r.matchedCnt == nil || *r.matchedCnt != 0 ||
				r.inputTZ == nil || *r.inputTZ != zone || r.inputStart == nil || *r.inputStart != "2027-03-04T10:00" || r.baseTZ == nil || *r.baseTZ != zone {
				t.Fatalf("기록 %v, 행 %+v", got, r)
			}
		})
	}
}

func TestUpdateIntegration_AC25_AC86_BR60_RemovingRecurrenceClearsAllAndSingleMarkIsCleared(t *testing.T) {
	ctx := context.Background()
	e := newUpdItEnv(t, zoneSeoul)
	v, err := e.svc.RegisterSchedule(ctx, e.owner, recurring(single("주간 회의", "2027-03-03", "10:00", "2027-03-03", "11:00"), "WEEKLY", []string{"WED"}, "2027-03-31"))
	if err != nil {
		t.Fatal(err)
	}
	e.complete(t, v.ID, localtime.Date{Year: 2027, Month: 3, Day: 3}, localtime.Date{Year: 2027, Month: 3, Day: 10})
	removed := single("주간 회의", "2027-03-03", "10:00", "2027-03-03", "11:00")

	res, err := e.svc.ValidateUpdate(ctx, e.owner, v.ID, removed)
	if err != nil || !res.Valid || res.ClearedCompletionCount != 2 {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if got := e.completionDates(t, v.ID); len(got) != 2 {
		t.Fatalf("검증 전용이 기록을 지웠다: %v", got)
	}
	if _, err := e.svc.UpdateSchedule(ctx, e.owner, v.ID, removed, nil); !errors.Is(err, domain.ErrCompletionDeletionConfirmationRequired) {
		t.Fatalf("err = %v", err)
	}
	out, err := e.svc.UpdateSchedule(ctx, e.owner, v.ID, removed, intp(2))
	if err != nil {
		t.Fatal(err)
	}
	r := e.row(t, v.ID)
	if got := e.completionDates(t, v.ID); len(got) != 0 || r.isRecurring || r.freq != nil || r.inputTZ != nil || r.baseTZ != nil || r.occurrenceCount != nil ||
		out.Recurrence != nil || out.Completed {
		t.Errorf("기록 %v, 행 %+v, 응답 %+v", got, r, out)
	}

	// 완료 표시된 단일 일정에 매일 반복을 지정하면 표시 1건이 지워진다(AC-86 넷째).
	y, err := e.svc.RegisterSchedule(ctx, e.owner, single("Y", "2027-03-05", "10:00", "2027-03-05", "11:00"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE schedules SET completed_at = $2 WHERE id = $1`, y.ID, e.clock); err != nil {
		t.Fatal(err)
	}
	daily := recurring(single("Y", "2027-03-05", "10:00", "2027-03-05", "11:00"), "DAILY", nil, "")
	if _, err := e.svc.UpdateSchedule(ctx, e.owner, y.ID, daily, nil); !errors.Is(err, domain.ErrCompletionDeletionConfirmationRequired) {
		t.Fatalf("err = %v", err)
	}
	if _, err := e.svc.UpdateSchedule(ctx, e.owner, y.ID, daily, intp(1)); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM schedules WHERE id=$1 AND completed_at IS NULL AND is_recurring`, y.ID); n != 1 {
		t.Error("완료 표시가 지워진 반복 일정이어야 한다")
	}
}

func TestUpdateIntegration_Q141_Q189_TitleOnlyEditAfterTimeZoneChangeKeepsInputBase(t *testing.T) {
	ctx := context.Background()
	e := newUpdItEnv(t, zoneSeoul)
	v, err := e.svc.RegisterSchedule(ctx, e.owner, recurring(single("영업 회의", "2027-01-04", "08:00", "2027-01-04", "09:00"), "WEEKLY", []string{"MON"}, ""))
	if err != nil {
		t.Fatal(err)
	}
	// 시간대 변경(UC-03)이 한 재계산을 SQL로 흉내 낸다: 계산 시간대만 뉴욕이 되고 입력값은 그대로다(BE-29).
	if _, err := e.pool.Exec(ctx, `UPDATE schedules SET base_time_zone=$2 WHERE id=$1`, v.ID, zoneNY); err != nil {
		t.Fatal(err)
	}
	ny := newUpdSvc(t, e, zoneNY)
	same := recurring(single("영업 주간 회의", "2027-01-03", "18:00", "2027-01-03", "19:00"), "WEEKLY", []string{"MON"}, "")
	if _, err := ny.UpdateSchedule(ctx, e.owner, v.ID, same, nil); err != nil {
		t.Fatalf("제목만 고치는 수정은 요일 검사를 하지 않는다: %v", err)
	}
	r := e.row(t, v.ID)
	if r.title != "영업 주간 회의" || r.inputTZ == nil || *r.inputTZ != zoneSeoul || r.inputStart == nil || *r.inputStart != "2027-01-04T08:00" || r.baseTZ == nil || *r.baseTZ != zoneNY {
		t.Errorf("입력 기준이 바뀌었다: %+v", r)
	}
	// 기간을 바꾸면 그때 입력과 현재 시간대로 다시 정해진다(Q-189).
	moved := recurring(single("영업 주간 회의", "2027-01-03", "17:00", "2027-01-03", "18:00"), "WEEKLY", []string{"SUN", "MON"}, "")
	if _, err := ny.UpdateSchedule(ctx, e.owner, v.ID, moved, nil); err != nil {
		t.Fatal(err)
	}
	if r := e.row(t, v.ID); r.inputTZ == nil || *r.inputTZ != zoneNY || r.inputStart == nil || *r.inputStart != "2027-01-03T17:00" {
		t.Errorf("입력 기준 = %+v", r)
	}
}

func newUpdSvc(t *testing.T, e *updItEnv, zone string) *app.ScheduleService {
	t.Helper()
	return app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: schedulepg.NewScheduleRepository(e.tx), Completions: e.comps, Categories: e.cats,
		Owners: regOwners{loc: mustLoc(t, zone)}, Clock: fixedClock{e.clock},
	})
}

func TestScheduleIntegration_AC27_NFR26_Q94_OthersAreNotFoundAndDataIsKept(t *testing.T) {
	ctx := context.Background()
	e := newUpdItEnv(t, zoneSeoul)
	other, _ := e.member(t, "lee01")
	v, err := e.svc.RegisterSchedule(ctx, e.owner, wedInput())
	if err != nil {
		t.Fatal(err)
	}
	e.complete(t, v.ID, localtime.Date{Year: 2027, Month: 3, Day: 3})

	check := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, domain.ErrScheduleNotFound) {
			t.Errorf("%s: err = %v, want SCHEDULE_NOT_FOUND", name, err)
		}
	}
	_, err = e.svc.GetSchedule(ctx, other, v.ID, nil)
	check("조회", err)
	_, err = e.svc.UpdateSchedule(ctx, other, v.ID, thursdayInput(), intp(1))
	check("수정", err)
	_, err = e.svc.ValidateUpdate(ctx, other, v.ID, thursdayInput())
	check("수정 검증", err)
	check("삭제", e.svc.DeleteSchedule(ctx, other, v.ID))
	check("없는 일정 삭제", e.svc.DeleteSchedule(ctx, e.owner, uuid.NewV7()))
	if r := e.row(t, v.ID); r.title != "주간 회의" || len(e.completionDates(t, v.ID)) != 1 {
		t.Errorf("남의 요청이 일정을 바꿨다: %+v", r)
	}
}

func TestDeleteIntegration_BR27_FR24_RecurringScheduleAndCompletionsAreDeleted(t *testing.T) {
	ctx := context.Background()
	e := newUpdItEnv(t, zoneSeoul)
	v, err := e.svc.RegisterSchedule(ctx, e.owner, wedInput())
	if err != nil {
		t.Fatal(err)
	}
	e.complete(t, v.ID, localtime.Date{Year: 2027, Month: 3, Day: 3}, localtime.Date{Year: 2027, Month: 3, Day: 10})
	if err := e.svc.DeleteSchedule(ctx, e.owner, v.ID); err != nil {
		t.Fatal(err)
	}
	if n := e.rows(t); n != 0 {
		t.Errorf("일정 행 = %d, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM schedule_completions WHERE schedule_id=$1`, v.ID); n != 0 {
		t.Errorf("완료 기록 = %d, want 0", n)
	}
	if err := e.svc.DeleteSchedule(ctx, e.owner, v.ID); !errors.Is(err, domain.ErrScheduleNotFound) {
		t.Errorf("두 번째 삭제 err = %v", err)
	}
}

func TestGetIntegration_UC09_FR22_DetailReadsCompletionOfOccurrence(t *testing.T) {
	ctx := context.Background()
	e := newUpdItEnv(t, zoneSeoul)
	v, err := e.svc.RegisterSchedule(ctx, e.owner, wedInput())
	if err != nil {
		t.Fatal(err)
	}
	tenth := localtime.Date{Year: 2027, Month: 3, Day: 10}
	e.complete(t, v.ID, tenth)
	got, err := e.svc.GetSchedule(ctx, e.owner, v.ID, &tenth)
	if err != nil || !got.Completed || got.Occurrence == nil || got.Occurrence.OccurrenceStartDate != "2027-03-10" || got.Access != app.ScheduleAccessOwner {
		t.Fatalf("got = %+v, err = %v", got, err)
	}
	notOcc := localtime.Date{Year: 2027, Month: 3, Day: 11}
	if _, err := e.svc.GetSchedule(ctx, e.owner, v.ID, &notOcc); err == nil {
		t.Error("회차가 아니면 필드 오류여야 한다")
	}
}

// TestUpdateIntegration_Q139_ConcurrentCompletionIsNeverDeletedUnconfirmed는 확인 뒤 다른 기기가 3/17을 완료하는 경쟁에서
// 확인하지 않은 기록이 지워지지 않음을 확인한다(데이터 모델 9.2절: 일정 행 FOR UPDATE로 직렬화).
func TestUpdateIntegration_Q139_ConcurrentCompletionIsNeverDeletedUnconfirmed(t *testing.T) {
	ctx := context.Background()
	e := newUpdItEnv(t, zoneSeoul)
	third := localtime.Date{Year: 2027, Month: 3, Day: 17}
	for i := 0; i < 8; i++ {
		v, err := e.svc.RegisterSchedule(ctx, e.owner, wedInput())
		if err != nil {
			t.Fatal(err)
		}
		e.complete(t, v.ID, localtime.Date{Year: 2027, Month: 3, Day: 3}, localtime.Date{Year: 2027, Month: 3, Day: 10})

		var wg sync.WaitGroup
		var updErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, updErr = e.svc.UpdateSchedule(ctx, e.owner, v.ID, thursdayInput(), intp(2))
		}()
		go func() {
			defer wg.Done()
			e.complete(t, v.ID, third)
		}()
		wg.Wait()

		got := e.completionDates(t, v.ID)
		switch {
		case updErr == nil:
			// 수정이 먼저: 2건만 지우고 저장했고 3/17 표시는 그 뒤에 들어갔다.
			if !slices.Equal(got, []string{"2027-03-17"}) {
				t.Fatalf("반복 %d: 수정 성공인데 기록 = %v", i, got)
			}
		case errors.Is(updErr, domain.ErrCompletionDeletionConfirmationRequired):
			// 표시가 먼저: 3건 모두 남고 일정은 그대로다.
			var ce domain.CompletionDeletionConfirmationRequiredError
			if !errors.As(updErr, &ce) || ce.ClearedCompletionCount() != 3 || len(got) != 3 || e.row(t, v.ID).title != "주간 회의" {
				t.Fatalf("반복 %d: err = %v, 기록 = %v", i, updErr, got)
			}
		default:
			t.Fatalf("반복 %d: err = %v", i, updErr)
		}
	}
}
