// 공유받은 일정 상세(EP-43, BE-39) 단위 시험. 가짜 포트로 범위 확인, 보는 회원 시간대 환산, 읽기 전용 표현을 본다.
// 기대 동작은 FR-22, FR-27, BR-05, BR-40, BR-41, BR-48, Q-90, Q-94, Q-217, API 설계 EP-43·6.4절, PRD AC-26, AC-27, AC-35,
// AC-37, AC-38에서 옮겼다. 시간대는 이름(America/New_York, Asia/Seoul)으로 읽는다.
package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// dsRepo는 상세가 쓰는 저장소 메서드만 구현한다. 내 일정 조회는 항상 없음이다.
type dsRepo struct {
	*lsRepo
	rows      map[uuid.UUID]domain.Schedule
	gotScope  []uuid.UUID
	sharedErr error
}

func (r *dsRepo) ByID(context.Context, uuid.UUID, uuid.UUID) (domain.Schedule, error) {
	return domain.Schedule{}, app.ErrNotFound
}

func (r *dsRepo) SharedByID(_ context.Context, ids []uuid.UUID, id uuid.UUID) (domain.Schedule, error) {
	r.gotScope = ids
	if r.sharedErr != nil {
		return domain.Schedule{}, r.sharedErr
	}
	s, ok := r.rows[id]
	if !ok || !slices.Contains(ids, s.CategoryID) {
		return domain.Schedule{}, app.ErrNotFound
	}
	return s, nil
}

type dsComps struct {
	app.Completions
	dates []localtime.Date
	owner uuid.UUID
	err   error
}

func (c *dsComps) ListBySchedule(_ context.Context, owner, _ uuid.UUID) ([]app.Completion, error) {
	c.owner = owner
	var out []app.Completion
	for _, d := range c.dates {
		out = append(out, app.Completion{OccurrenceDate: d})
	}
	return out, c.err
}

type dsEnv struct {
	*lsEnv
	repo  *dsRepo
	comps *dsComps
	svc   *app.ScheduleService
}

// newDsEnv는 뉴욕 회원 me가 서울 공유자 b의 '업무' 카테고리를 공유받는 환경이다.
func newDsEnv(t *testing.T, now time.Time) *dsEnv {
	t.Helper()
	base := newLsEnv(t, "America/New_York", now)
	e := &dsEnv{lsEnv: base, comps: &dsComps{}}
	e.repo = &dsRepo{lsRepo: base.repo, rows: map[uuid.UUID]domain.Schedule{}}
	e.svc = app.NewSchedules(app.SchedulesDeps{
		Tx: base.tx, Schedules: e.repo, Completions: e.comps, Owners: base.owners, Clock: base.clock,
		ShareScopes: lsScopes{scopes: []api.SharedScope{{SharerID: base.b, SharerName: "김민호", CategoryIDs: []uuid.UUID{base.bWork}}}},
		CursorKey:   app.DeriveCursorKey(lsSecret),
	})
	return e
}

func (e *dsEnv) add(t *testing.T, cat uuid.UUID, title string, period domain.PeriodInput, rec *domain.RecurrenceInput) domain.Schedule {
	t.Helper()
	seoul := lsLoc(t, "Asia/Seoul")
	v, err := domain.ValidateScheduleInput(domain.ScheduleInput{Title: title, Memo: "비밀 메모", CategoryID: cat, Period: period, Recurrence: rec}, seoul, domain.ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	s := domain.NewSchedule(uuid.NewV7(), e.b, v, regNow)
	s.Derived = domain.ComputeDerived(s.Period, s.Recurrence, seoul, nil)
	e.repo.rows[s.ID] = s
	return s
}

func TestGetSharedSchedule_AC35_BR05_TimedInViewerZoneAllDayKeepsDate(t *testing.T) {
	e := newDsEnv(t, time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC))
	timed := e.add(t, e.bWork, "회의", lsTimed("2027-03-02", "15:00", "2027-03-02", "16:00"), nil)
	allDay := e.add(t, e.bWork, "워크숍", lsTimed("2027-03-05", "", "2027-03-06", ""), nil)

	v, err := e.svc.GetSchedule(context.Background(), e.me, timed.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if *v.Period.Start != "2027-03-02T01:00:00-05:00" || *v.Period.End != "2027-03-02T02:00:00-05:00" {
		t.Errorf("뉴욕 환산 = %s ~ %s, want 01:00 ~ 02:00", *v.Period.Start, *v.Period.End)
	}
	if v.Access != app.ScheduleAccessSharedReadOnly || v.Owner == nil || v.Owner.DisplayName != "김민호" || v.Owner.Initial != "김" {
		t.Errorf("접근·소유자 = %s %+v", v.Access, v.Owner)
	}
	if v.Category.ID != e.bWork || v.Category.Name != "업무" || v.Category.Initial != "" {
		t.Errorf("카테고리 = %+v, want 첫 글자 없음(BR-48)", v.Category)
	}
	if v.Memo == nil || *v.Memo != "비밀 메모" || v.Occurrence != nil || v.ProgressStatus != "NOT_STARTED" {
		t.Errorf("본문 = memo %v occ %v status %s", v.Memo, v.Occurrence, v.ProgressStatus)
	}

	d, err := e.svc.GetSchedule(context.Background(), e.me, allDay.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Period.AllDay || *d.Period.StartDate != "2027-03-05" || *d.Period.EndDate != "2027-03-06" {
		t.Errorf("종일 = %+v, want 같은 날짜", d.Period)
	}
}

func TestGetSharedSchedule_AC27_BR40_Q94_OutOfScopeOrMissingIsNotFound(t *testing.T) {
	e := newDsEnv(t, time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC))
	outside := e.add(t, e.cWrk, "범위 밖", lsTimed("2027-03-02", "15:00", "2027-03-02", "16:00"), nil)
	for name, id := range map[string]uuid.UUID{"범위 밖 카테고리": outside.ID, "없는 ID": uuid.NewV7()} {
		if _, err := e.svc.GetSchedule(context.Background(), e.me, id, nil); !errors.Is(err, domain.ErrScheduleNotFound) {
			t.Errorf("%s: err = %v, want SCHEDULE_NOT_FOUND", name, err)
		}
	}
	if !slices.Equal(e.repo.gotScope, []uuid.UUID{e.bWork}) {
		t.Errorf("조회 범위 = %v, want 공유받은 카테고리만", e.repo.gotScope)
	}
}

func TestGetSharedSchedule_Q90_NoScopeMeansNotFound(t *testing.T) {
	e := newDsEnv(t, time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC))
	s := e.add(t, e.bWork, "회의", lsTimed("2027-03-02", "15:00", "2027-03-02", "16:00"), nil)
	none := app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: e.repo, Completions: e.comps, Owners: e.owners, Clock: e.clock, ShareScopes: lsScopes{},
		CursorKey: app.DeriveCursorKey(lsSecret),
	})
	if _, err := none.GetSchedule(context.Background(), e.me, s.ID, nil); !errors.Is(err, domain.ErrScheduleNotFound) {
		t.Fatalf("철회 뒤 err = %v, want SCHEDULE_NOT_FOUND", err)
	}
}

func TestGetSharedSchedule_FR22_RecurringOccurrenceByOwnerDateAndCompletion(t *testing.T) {
	e := newDsEnv(t, time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC))
	rec := e.add(t, e.bWork, "스탠드업", lsTimed("2027-03-02", "15:00", "2027-03-02", "16:00"),
		&domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: "2027-03-10"})
	e.comps.dates = []localtime.Date{{Year: 2027, Month: 3, Day: 3}}
	d := localtime.Date{Year: 2027, Month: 3, Day: 3}

	v, err := e.svc.GetSchedule(context.Background(), e.me, rec.ID, &d)
	if err != nil {
		t.Fatal(err)
	}
	o := v.Occurrence
	if o == nil || o.OccurrenceStartDate != "2027-03-03" || *o.Period.Start != "2027-03-03T01:00:00-05:00" ||
		o.PreviousOccurrenceStartDate == nil || *o.PreviousOccurrenceStartDate != "2027-03-02" ||
		o.NextOccurrenceStartDate == nil || *o.NextOccurrenceStartDate != "2027-03-04" {
		t.Fatalf("회차 = %+v", o)
	}
	if !v.Completed || v.ProgressStatus != "COMPLETED" || v.Access != app.ScheduleAccessSharedReadOnly {
		t.Errorf("완료 = %v %s %s", v.Completed, v.ProgressStatus, v.Access)
	}
	if e.comps.owner != e.b {
		t.Errorf("완료 기록은 소유자 기준으로 읽는다: %v", e.comps.owner)
	}

	// 회차 지정 없음 = 기본 회차(Q-217): 뉴욕 오늘(03-01) 이후 첫 회차는 서울 03-02 15:00(뉴욕 03-02 01:00).
	def, err := e.svc.GetSchedule(context.Background(), e.me, rec.ID, nil)
	if err != nil || def.Occurrence == nil || def.Occurrence.OccurrenceStartDate != "2027-03-02" {
		t.Fatalf("기본 회차 = %+v, %v", def.Occurrence, err)
	}

	bad := localtime.Date{Year: 2027, Month: 3, Day: 20}
	if _, err := e.svc.GetSchedule(context.Background(), e.me, rec.ID, &bad); err == nil || errors.Is(err, domain.ErrScheduleNotFound) {
		t.Errorf("회차가 아닌 날짜 err = %v, want NOT_AN_OCCURRENCE", err)
	}
}

func TestGetSharedSchedule_ErrorsFromPortsAreWrapped(t *testing.T) {
	e := newDsEnv(t, time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC))
	rec := e.add(t, e.bWork, "스탠드업", lsTimed("2027-03-02", "15:00", "2027-03-02", "16:00"),
		&domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"})
	boom := errors.New("db down")

	e.repo.sharedErr = boom
	if _, err := e.svc.GetSchedule(context.Background(), e.me, rec.ID, nil); !errors.Is(err, boom) || errors.Is(err, domain.ErrScheduleNotFound) {
		t.Errorf("저장소 오류 = %v, want 서버 오류", err)
	}
	e.repo.sharedErr = nil
	e.comps.err = boom
	if _, err := e.svc.GetSchedule(context.Background(), e.me, rec.ID, nil); !errors.Is(err, boom) {
		t.Errorf("완료 기록 오류 = %v", err)
	}
	e.comps.err = nil
	e.repo.lsRepo.sharedErr = boom
	if _, err := e.svc.GetSchedule(context.Background(), e.me, rec.ID, nil); !errors.Is(err, boom) {
		t.Errorf("범위 카테고리 조회 오류 = %v", err)
	}
}

func TestGetSharedSchedule_BR40_ScopeMustBelongToScheduleOwnerAndExistingCategory(t *testing.T) {
	e := newDsEnv(t, time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC))
	s := e.add(t, e.bWork, "회의", lsTimed("2027-03-02", "15:00", "2027-03-02", "16:00"), nil)
	build := func(scopes ...api.SharedScope) *app.ScheduleService {
		return app.NewSchedules(app.SchedulesDeps{
			Tx: e.tx, Schedules: e.repo, Completions: e.comps, Owners: e.owners, Clock: e.clock,
			ShareScopes: lsScopes{scopes: scopes}, CursorKey: app.DeriveCursorKey(lsSecret),
		})
	}
	// 범위가 다른 공유자의 이름으로 B의 카테고리를 끼워 넣어도 인정하지 않는다.
	forged := build(api.SharedScope{SharerID: e.c, SharerName: "이수진", CategoryIDs: []uuid.UUID{e.bWork}})
	if _, err := forged.GetSchedule(context.Background(), e.me, s.ID, nil); !errors.Is(err, domain.ErrScheduleNotFound) {
		t.Errorf("끼워 넣은 범위 err = %v, want SCHEDULE_NOT_FOUND", err)
	}
	// 그 사이 카테고리가 사라졌으면(선택지에 없음) 없는 것으로 본다.
	e.repo.shared = nil
	ok := build(api.SharedScope{SharerID: e.b, SharerName: "김민호", CategoryIDs: []uuid.UUID{e.bWork}})
	if _, err := ok.GetSchedule(context.Background(), e.me, s.ID, nil); !errors.Is(err, domain.ErrScheduleNotFound) {
		t.Errorf("지워진 카테고리 err = %v, want SCHEDULE_NOT_FOUND", err)
	}
	// 공유 범위 포트 오류는 서버 오류다.
	boom := errors.New("scope down")
	bad := app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: e.repo, Completions: e.comps, Owners: e.owners, Clock: e.clock,
		ShareScopes: lsScopes{err: boom}, CursorKey: app.DeriveCursorKey(lsSecret),
	})
	if _, err := bad.GetSchedule(context.Background(), e.me, s.ID, nil); !errors.Is(err, boom) {
		t.Errorf("범위 포트 오류 = %v", err)
	}
}
