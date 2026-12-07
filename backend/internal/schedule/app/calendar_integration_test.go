//go:build integration

// 캘린더 회차 조회와 필터 선택지(EP-50, EP-51, BE-31) 통합 시험. 실제 ScheduleRepository, CompletionRepository,
// CategoryRepository, TxManager(PostgreSQL)를 쓰고 시간대·공유 범위 포트만 가짜다. 기대 동작은 UC-13, FR-40~FR-43, BR-17,
// BR-18, BR-24, BR-25, BR-27, BR-29, BR-49, Q-71, Q-111, Q-216, Q-220, PRD AC-40, AC-41, AC-45, AC-47~AC-49, AC-81에서 옮겼다.
// 시간대는 이름으로 읽는다(DEP-04). 시험 데이터 날짜는 2027년이다. 시계는 시험마다 calSvc가 정한다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/schedule/app/
package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	"tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// calSvc는 보는 회원 시간대 zone, 시계 now인 서비스다. scopes가 nil이면 NoShareScope다(M4 전).
func (e *lsItEnv) calSvc(t *testing.T, zone string, now time.Time, scopes app.ShareScopeProvider) *app.ScheduleService {
	t.Helper()
	return app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: schedulepg.NewScheduleRepository(e.tx), Completions: e.comps, Categories: e.cats,
		Owners: regOwners{loc: lsLoc(t, zone)}, Clock: fixedClock{now}, ShareScopes: scopes,
	})
}

func (e *lsItEnv) calendar(t *testing.T, svc *app.ScheduleService, req app.CalendarRequest) app.CalendarPage {
	t.Helper()
	page, err := svc.ListCalendarOccurrences(context.Background(), e.owner, req)
	if err != nil {
		t.Fatalf("캘린더 조회 실패 %+v: %v", req, err)
	}
	return page
}

// completeAs는 owner의 반복 일정 회차를 완료로 표시한다.
func (e *lsItEnv) completeAs(t *testing.T, owner, id uuid.UUID, dates ...localtime.Date) {
	t.Helper()
	sched := schedulepg.NewScheduleRepository(e.tx)
	err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		if _, err := sched.LockForUpdate(ctx, owner, id); err != nil {
			return err
		}
		for _, d := range dates {
			if _, err := e.comps.Set(ctx, owner, id, d, e.clock); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("완료 표시 실패: %v", err)
	}
}

func TestCalendarIntegration_AC47_BR25_BR27_EveryWednesdayOfTheMonth(t *testing.T) {
	e := newLsItEnv(t, zoneSeoul)
	weekly := e.mustRegister(t, e.svc, e.owner, recurring(single("주간 회의", "2027-03-03", "10:00", "2027-03-03", "11:00"), "WEEKLY", []string{"WED"}, ""))
	e.mustRegister(t, e.svc, e.owner, single("3월 단일", "2027-03-20", "09:00", "2027-03-20", "10:00"))
	e.complete(t, weekly.ID, localtime.Date{Year: 2027, Month: 3, Day: 3})

	// 현재 서울 2027-03-17 10:30. 03-03 완료, 03-10 지났음, 03-17 진행 중, 03-24·03-31 시작 전.
	svc := e.calSvc(t, zoneSeoul, time.Date(2027, 3, 17, 1, 30, 0, 0, time.UTC), nil)
	page := e.calendar(t, svc, calPeriod("2027-03-01", "2027-03-31"))
	want := []string{"2027-03-03 COMPLETED", "2027-03-10 OVERDUE", "2027-03-17 IN_PROGRESS", "- NOT_STARTED", "2027-03-24 NOT_STARTED", "2027-03-31 NOT_STARTED"}
	if got := calKeys(page); !slices.Equal(got, want) {
		t.Fatalf("회차 = %v, want %v", got, want)
	}
	for _, it := range page.Items {
		if it.Title == "주간 회의" && (it.ScheduleID != weekly.ID || !it.Recurring || it.Category.Initial != "기" || it.Access != "OWNER") {
			t.Errorf("반복 회차 = %+v", it)
		}
	}
	if !page.Items[0].Completed || page.Items[1].Completed {
		t.Error("회차별 완료 여부가 다르다")
	}
	if sv(page.Items[0].Period.Start) != "2027-03-03T10:00:00+09:00" || page.AsOf != "2027-03-17T10:30:00+09:00" || page.TimeZone != zoneSeoul {
		t.Errorf("시작 = %s, asOf = %s, tz = %s", sv(page.Items[0].Period.Start), page.AsOf, page.TimeZone)
	}
}

func TestCalendarIntegration_AC81_Q71_StatusFilterJudgesEachOccurrence(t *testing.T) {
	e := newLsItEnv(t, zoneSeoul)
	daily := e.mustRegister(t, e.svc, e.owner, recurring(single("비타민 먹기", "2027-03-01", "09:00", "2027-03-01", "10:00"), "DAILY", nil, ""))
	e.complete(t, daily.ID, localtime.Date{Year: 2027, Month: 3, Day: 1})
	svc := e.calSvc(t, zoneSeoul, time.Date(2027, 3, 3, 3, 0, 0, 0, time.UTC), nil) // 서울 2027-03-03 12:00

	req := func(statuses ...string) app.CalendarRequest {
		r := calPeriod("2027-02-28", "2027-03-06")
		r.Statuses = statuses
		return r
	}
	if got := calKeys(e.calendar(t, svc, req("OVERDUE"))); !slices.Equal(got, []string{"2027-03-02 OVERDUE", "2027-03-03 OVERDUE"}) {
		t.Errorf("기한 초과만 = %v", got)
	}
	if got := calKeys(e.calendar(t, svc, req("COMPLETED"))); !slices.Equal(got, []string{"2027-03-01 COMPLETED"}) {
		t.Errorf("완료만 = %v", got)
	}
	if got := calKeys(e.calendar(t, svc, req("NOT_STARTED", "IN_PROGRESS"))); !slices.Equal(got, []string{"2027-03-04 NOT_STARTED", "2027-03-05 NOT_STARTED", "2027-03-06 NOT_STARTED"}) {
		t.Errorf("시작 전·진행 중 = %v", got)
	}
	all := e.calendar(t, svc, req())
	if len(all.Items) != 6 {
		t.Errorf("전체 %d건, want 6", len(all.Items))
	}
}

func TestCalendarIntegration_Q220_FortyThreeDaysIsAFieldErrorAndFortyTwoPasses(t *testing.T) {
	e := newLsItEnv(t, zoneSeoul)
	svc := e.calSvc(t, zoneSeoul, time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), nil)
	_, err := svc.ListCalendarOccurrences(context.Background(), e.owner, calPeriod("2027-02-28", "2027-04-11"))
	if got := regFieldCodes(t, err); len(got) != 1 || !slices.Equal(got["to"], []string{"QUERY_PERIOD_TOO_LONG"}) {
		t.Errorf("43일 오류 = %v", got)
	}
	if page := e.calendar(t, svc, calPeriod("2027-02-28", "2027-04-10")); page.From != "2027-02-28" || page.To != "2027-04-10" {
		t.Errorf("42일 = %+v", page)
	}
}

func TestCalendarIntegration_BR49_BR18_Q42_FilterChoicesAreOnlyMeBeforeSharingExists(t *testing.T) {
	e := newLsItEnv(t, zoneSeoul)
	work := e.create(t, e.owner, "업무")
	svc := e.calSvc(t, zoneSeoul, time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), nil) // M3: 공유 범위 포트 없음
	got, err := svc.GetScheduleFilters(context.Background(), e.owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sharers) != 1 || got.Sharers[0].Value != "me" || got.Sharers[0].DisplayName != nil {
		t.Errorf("공유자 = %+v, want '나'만", got.Sharers)
	}
	if len(got.Categories) != 2 || got.Categories[0].Name != "기본" || got.Categories[1].ID != work.ID ||
		got.Categories[0].OwnerDisplayName != nil || got.Categories[1].OwnerDisplayName != nil {
		t.Errorf("카테고리 = %+v", got.Categories)
	}
}

func TestCalendarIntegration_BR49_BR18_SharedChoicesAndItemsAcrossZones(t *testing.T) {
	e := newLsItEnv(t, zoneSeoul)
	myWork := e.create(t, e.owner, "업무")
	mine := e.mustRegister(t, e.svc, e.owner, inCat(single("내 업무", "2027-03-13", "09:00", "2027-03-13", "10:00"), myWork.ID))

	minho, minhoDef := e.member(t, "minho1")
	suji, _ := e.member(t, "suji1")
	minhoTrip := e.create(t, minho, "출장")
	nySvc := e.serviceFor(t, zoneNY)
	// 뉴욕 회원의 매일 09:00~10:00 반복. 03-14에 서머타임으로 바뀐다. 03-13 회차만 완료.
	daily := e.mustRegister(t, nySvc, minho, inCat(recurring(single("뉴욕 일일 회의", "2027-03-12", "09:00", "2027-03-12", "10:00"), "DAILY", nil, ""), minhoTrip.ID))
	e.completeAs(t, minho, daily.ID, localtime.Date{Year: 2027, Month: 3, Day: 13})
	e.mustRegister(t, nySvc, minho, single("공유 안 된 기본", "2027-03-13", "09:00", "2027-03-13", "10:00"))
	e.mustRegister(t, nySvc, suji, single("수지 기본", "2027-03-13", "09:00", "2027-03-13", "10:00"))
	scopes := &lsItScopes{scopes: []api.SharedScope{{SharerID: minho, SharerName: "김민호", CategoryIDs: []uuid.UUID{minhoTrip.ID}}}}
	// 서울 2027-03-14 12:00 = 뉴욕 03-13 22:00.
	svc := e.calSvc(t, zoneSeoul, time.Date(2027, 3, 14, 3, 0, 0, 0, time.UTC), scopes)

	t.Run("EP-51 선택지", func(t *testing.T) {
		got, err := svc.GetScheduleFilters(context.Background(), e.owner)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Sharers) != 2 || got.Sharers[1].Value != minho.String() || sv(got.Sharers[1].DisplayName) != "김민호" {
			t.Errorf("공유자 = %+v", got.Sharers)
		}
		var names []string
		for _, c := range got.Categories {
			names = append(names, c.Name+"/"+sv(c.OwnerDisplayName))
		}
		if want := []string{"기본/<nil>", "업무/<nil>", "출장/김민호"}; !slices.Equal(names, want) {
			t.Errorf("카테고리 = %v, want %v (공유받지 않은 minho 기본은 없다)", names, want)
		}
	})

	t.Run("서울 03-12~03-16: 뉴욕 반복의 서머타임 전환과 소유자 일자별 완료", func(t *testing.T) {
		page := e.calendar(t, svc, calPeriod("2027-03-12", "2027-03-16"))
		var got []string
		for _, it := range page.Items {
			if it.ScheduleID == daily.ID {
				got = append(got, sv(it.OccurrenceStartDate)+" "+sv(it.Period.Start)+" "+it.ProgressStatus)
			}
		}
		want := []string{
			"2027-03-12 2027-03-12T23:00:00+09:00 OVERDUE",
			"2027-03-13 2027-03-13T23:00:00+09:00 COMPLETED",
			"2027-03-14 2027-03-14T22:00:00+09:00 NOT_STARTED",
			"2027-03-15 2027-03-15T22:00:00+09:00 NOT_STARTED",
			"2027-03-16 2027-03-16T22:00:00+09:00 NOT_STARTED",
		}
		if !slices.Equal(got, want) {
			t.Errorf("뉴욕 반복 = %v, want %v", got, want)
		}
		for _, it := range page.Items {
			if it.ScheduleID != daily.ID {
				continue
			}
			if it.Access != "SHARED_READ_ONLY" || it.Owner == nil || it.Owner.DisplayName != "김민호" || it.Owner.Initial != "김" ||
				it.Category.Name != "출장" || it.Category.Initial != "" || !it.Recurring {
				t.Errorf("공유받은 회차 = %+v / %+v", it, it.Owner)
			}
		}
		// 공유 범위 밖(minho 기본, suji)은 보이지 않는다.
		for _, it := range page.Items {
			if it.Title == "공유 안 된 기본" || it.Title == "수지 기본" {
				t.Errorf("범위 밖 일정이 보인다: %+v", it)
			}
		}
	})

	t.Run("AC-49 공유자·카테고리 필터", func(t *testing.T) {
		r := calPeriod("2027-03-13", "2027-03-13")
		r.Sharers, r.Categories = []string{minho.String()}, []string{minhoTrip.ID.String()}
		page := e.calendar(t, svc, r)
		if len(page.Items) != 1 || page.Items[0].ScheduleID != daily.ID {
			t.Errorf("항목 = %+v", page.Items)
		}
		r = calPeriod("2027-03-13", "2027-03-13")
		r.Sharers = []string{"me"}
		page = e.calendar(t, svc, r)
		if len(page.Items) != 1 || page.Items[0].ScheduleID != mine.ID || page.Items[0].Category.Initial != "업" {
			t.Errorf("'나'만 = %+v", page.Items)
		}
		// 공유 관계 없는 공유자와 남의 카테고리는 무시하고 전체로 본다(Q-216).
		r = calPeriod("2027-03-13", "2027-03-13")
		r.Sharers, r.Categories = []string{suji.String()}, []string{minhoDef.String()}
		page = e.calendar(t, svc, r)
		if len(page.Items) != 2 || !slices.Equal(page.IgnoredSharers, []string{suji.String()}) || !slices.Equal(page.IgnoredCategories, []string{minhoDef.String()}) {
			t.Errorf("항목 %d건, ignored = %v / %v", len(page.Items), page.IgnoredSharers, page.IgnoredCategories)
		}
	})

	t.Run("공유가 철회되면 다음 조회부터 보이지 않는다(Q-90)", func(t *testing.T) {
		scopes.scopes = nil
		page := e.calendar(t, svc, calPeriod("2027-03-12", "2027-03-16"))
		for _, it := range page.Items {
			if it.ScheduleID == daily.ID {
				t.Errorf("철회된 공유자의 회차가 보인다: %+v", it)
			}
		}
	})
}

func TestCalendarIntegration_BR27_NewYorkViewerSeesNonexistentLocalTimeShifted(t *testing.T) {
	e := newLsItEnv(t, zoneNY)
	daily := e.mustRegister(t, e.svc, e.owner, recurring(single("새벽 작업", "2027-03-13", "02:30", "2027-03-13", "04:00"), "DAILY", nil, ""))
	svc := e.calSvc(t, zoneNY, time.Date(2027, 3, 13, 0, 0, 0, 0, time.UTC), nil)
	page := e.calendar(t, svc, calPeriod("2027-03-13", "2027-03-15"))
	var got []string
	for _, it := range page.Items {
		if it.ScheduleID != daily.ID {
			t.Fatalf("다른 일정: %+v", it)
		}
		got = append(got, sv(it.Period.Start)+" ~ "+sv(it.Period.End))
	}
	want := []string{
		"2027-03-13T02:30:00-05:00 ~ 2027-03-13T04:00:00-05:00",
		"2027-03-14T03:30:00-04:00 ~ 2027-03-14T05:00:00-04:00", // 없는 02:30은 03:30으로, 종료도 같은 폭만큼(Q-111)
		"2027-03-15T02:30:00-04:00 ~ 2027-03-15T04:00:00-04:00",
	}
	if !slices.Equal(got, want) {
		t.Errorf("회차 = %v, want %v", got, want)
	}
}

func TestCalendarIntegration_BR17_AllDayAndTimedKeepStartOrder(t *testing.T) {
	e := newLsItEnv(t, zoneSeoul)
	e.mustRegister(t, e.svc, e.owner, single("늦은 회의", "2027-03-03", "15:00", "2027-03-03", "16:00"))
	e.mustRegister(t, e.svc, e.owner, app.ScheduleInput{Title: "종일 행사", Period: domain.PeriodInput{StartDate: "2027-03-03", EndDate: "2027-03-04"}})
	e.mustRegister(t, e.svc, e.owner, single("이른 회의", "2027-03-02", "23:00", "2027-03-03", "00:30"))
	svc := e.calSvc(t, zoneSeoul, time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), nil)
	page := e.calendar(t, svc, calPeriod("2027-03-02", "2027-03-03"))
	var titles []string
	for _, it := range page.Items {
		titles = append(titles, it.Title)
	}
	if !slices.Equal(titles, []string{"이른 회의", "종일 행사", "늦은 회의"}) {
		t.Errorf("순서 = %v", titles)
	}
}

func TestCalendarIntegration_Ports_RepositoryErrorsAreReturned(t *testing.T) {
	e := newLsItEnv(t, zoneSeoul)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	svc := e.calSvc(t, zoneSeoul, time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), nil)
	if _, err := svc.ListCalendarOccurrences(ctx, e.owner, calPeriod("2027-03-01", "2027-03-07")); err == nil || !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want canceled", err)
	}
	if _, err := svc.GetScheduleFilters(ctx, e.owner); err == nil {
		t.Error("취소된 컨텍스트에서 오류가 없다")
	}
}
