//go:build integration

// 일정 목록 조회(EP-40, BE-30) 통합 시험. 실제 ScheduleRepository, CompletionRepository, CategoryRepository,
// TxManager(PostgreSQL)를 쓰고 시간대·공유 범위 포트만 가짜다. 기대 동작은 UC-12, FR-30~FR-35, BR-18, BR-26, BR-27, BR-29,
// BR-40, BR-49, Q-86, Q-173, Q-187, Q-205, Q-216, API 설계 2.5절·2.6절·6.2절, PRD AC-39, AC-42~AC-45, AC-78,
// AC-91~AC-93에서 옮겼다. 시간대는 이름으로 읽는다(DEP-04). 시험 데이터 날짜는 2027년이고 시계는 itEnv의 2027-03-02 09:00 UTC다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/schedule/app/
package app_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	"tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// lsItScopes는 바꿀 수 있는 공유 범위 포트의 가짜다.
type lsItScopes struct{ scopes []api.SharedScope }

func (s *lsItScopes) ActiveScopes(context.Context, uuid.UUID) ([]api.SharedScope, error) {
	return s.scopes, nil
}

// lsItEnv는 보는 회원 e.owner의 목록 서비스를 얹은 환경이다. e.svc가 등록과 목록을 모두 한다.
type lsItEnv struct {
	*updItEnv
	scopes *lsItScopes
}

func newLsItEnv(t *testing.T, zone string) *lsItEnv {
	t.Helper()
	u := newUpdItEnv(t, zone)
	sc := &lsItScopes{}
	u.svc = app.NewSchedules(app.SchedulesDeps{
		Tx: u.tx, Schedules: schedulepg.NewScheduleRepository(u.tx), Completions: u.comps, Categories: u.cats,
		Owners: regOwners{loc: lsLoc(t, zone)}, Clock: fixedClock{u.clock},
		ShareScopes: sc, CursorKey: app.DeriveCursorKey(lsSecret),
	})
	return &lsItEnv{updItEnv: u, scopes: sc}
}

// serviceFor는 다른 회원이 일정을 등록하는 서비스다(그 회원의 시간대 zone).
func (e *lsItEnv) serviceFor(t *testing.T, zone string) *app.ScheduleService {
	t.Helper()
	return app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: schedulepg.NewScheduleRepository(e.tx), Completions: e.comps, Categories: e.cats,
		Owners: regOwners{loc: lsLoc(t, zone)}, Clock: fixedClock{e.clock},
	})
}

func (e *lsItEnv) mustRegister(t *testing.T, svc *app.ScheduleService, owner uuid.UUID, in app.ScheduleInput) app.ScheduleView {
	t.Helper()
	v, err := svc.RegisterSchedule(context.Background(), owner, in)
	if err != nil {
		t.Fatalf("등록 실패 %q: %v", in.Title, err)
	}
	return v
}

func (e *lsItEnv) list(t *testing.T, req app.ScheduleListRequest) app.ScheduleListPage {
	t.Helper()
	page, err := e.svc.ListSchedules(context.Background(), e.owner, req)
	if err != nil {
		t.Fatalf("목록 실패 %+v: %v", req, err)
	}
	return page
}

func lsTitles(p app.ScheduleListPage) []string {
	out := make([]string, len(p.Items))
	for i, v := range p.Items {
		out[i] = v.Title
	}
	return out
}

func lsPeriod(from, to string) app.ScheduleListRequest {
	return app.ScheduleListRequest{From: &from, To: &to}
}

func inCat(in app.ScheduleInput, cat uuid.UUID) app.ScheduleInput {
	in.CategoryID = &cat
	return in
}

func TestListIntegration_AC39_BR27_RecurringIsOneItemInStartOrder(t *testing.T) {
	e := newLsItEnv(t, zoneSeoul)
	early := e.mustRegister(t, e.svc, e.owner, single("이른 단일", "2027-03-01", "09:00", "2027-03-01", "10:00"))
	rec := e.mustRegister(t, e.svc, e.owner, recurring(single("30회 반복", "2027-03-02", "09:00", "2027-03-02", "10:00"), "DAILY", nil, "2027-03-31"))
	late := e.mustRegister(t, e.svc, e.owner, single("늦은 단일", "2027-03-10", "09:00", "2027-03-10", "10:00"))

	page := e.list(t, app.ScheduleListRequest{})
	if got := lsTitles(page); !slices.Equal(got, []string{"이른 단일", "30회 반복", "늦은 단일"}) {
		t.Fatalf("제목 = %v, want 이른 단일, 30회 반복, 늦은 단일", got)
	}
	if page.NextCursor != "" || page.TimeZone != zoneSeoul || page.Sort != app.SortStartAsc ||
		len(page.IgnoredSharers) != 0 || len(page.IgnoredCategories) != 0 {
		t.Errorf("meta = %+v", page)
	}
	if page.Items[0].ID != early.ID || page.Items[1].ID != rec.ID || page.Items[2].ID != late.ID {
		t.Errorf("ID 순서가 다르다")
	}
	r := page.Items[1]
	if r.Recurrence == nil || r.Recurrence.Frequency != "DAILY" || sv(r.Period.Start) != "2027-03-02T09:00:00+09:00" ||
		r.Access != "OWNER" || r.Owner != nil || r.Category.Name != "기본" || r.Category.Initial != "기" {
		t.Errorf("반복 항목 = %+v", r)
	}
	// 진행 상태: 시계 2027-03-02 09:00 UTC = 서울 18:00. 이른 단일은 끝남, 반복은 진행 중, 늦은 단일은 시작 전.
	if got := []string{page.Items[0].ProgressStatus, r.ProgressStatus, page.Items[2].ProgressStatus}; !slices.Equal(got, []string{"OVERDUE", "IN_PROGRESS", "NOT_STARTED"}) {
		t.Errorf("진행 상태 = %v", got)
	}
}

func TestListIntegration_AC43_AC78_BR29_Q86_HalfOpenPeriodInSeoul(t *testing.T) {
	e := newLsItEnv(t, zoneSeoul)
	for _, in := range []app.ScheduleInput{
		single("P", "2027-02-28", "23:00", "2027-03-01", "00:00"),
		single("Q", "2027-03-07", "23:00", "2027-03-08", "01:00"),
		single("R", "2027-03-08", "00:00", "2027-03-08", "01:00"),
		single("S", "2027-03-07", "", "2027-03-07", ""),
		single("T", "2027-03-08", "00:00", "2027-03-08", "00:00"),
		single("U", "2027-03-01", "00:00", "2027-03-01", "00:00"),
		single("종일 전날", "2027-02-28", "", "2027-02-28", ""),
		single("종일 다음날", "2027-03-08", "", "2027-03-08", ""),
		single("종일 걸침", "2027-02-27", "", "2027-03-01", ""),
	} {
		e.mustRegister(t, e.svc, e.owner, in)
	}
	got := lsTitles(e.list(t, lsPeriod("2027-03-01", "2027-03-07")))
	// 시작 일시 오름차순: 종일 걸침(02-27), U(03-01 00:00), S(03-07 종일 00:00), Q(03-07 23:00).
	if want := []string{"종일 걸침", "U", "S", "Q"}; !slices.Equal(got, want) {
		t.Errorf("2027-03-01~03-07 = %v, want %v", got, want)
	}
	// 03-08 하루(AC-78): T와 R, 다음날 종일, 그리고 03-07 23:00에 시작해 걸친 Q.
	if got := lsTitles(e.list(t, lsPeriod("2027-03-08", "2027-03-08"))); !slices.Equal(got, []string{"Q", "T", "R", "종일 다음날"}) {
		t.Errorf("2027-03-08 = %v", got)
	}
}

func TestListIntegration_BR29_Q86_PeriodOnDstDayInNewYork(t *testing.T) {
	e := newLsItEnv(t, zoneNY)
	for _, in := range []app.ScheduleInput{
		single("전날 끝", "2027-03-13", "23:00", "2027-03-14", "00:00"),
		single("당일 늦게", "2027-03-14", "23:30", "2027-03-15", "00:00"),
		single("다음날 시작", "2027-03-15", "00:00", "2027-03-15", "01:00"),
		single("전환 낀 일정", "2027-03-14", "01:00", "2027-03-14", "04:00"),
		single("당일 종일", "2027-03-14", "", "2027-03-14", ""),
	} {
		e.mustRegister(t, e.svc, e.owner, in)
	}
	// 2027-03-14은 23시간이다: [03-14 00:00 EST, 03-15 00:00 EDT). 맞닿기만 하는 둘은 빠진다.
	got := lsTitles(e.list(t, lsPeriod("2027-03-14", "2027-03-14")))
	if want := []string{"당일 종일", "전환 낀 일정", "당일 늦게"}; !slices.Equal(got, want) {
		t.Errorf("DST 당일 = %v, want %v", got, want)
	}
}

func TestListIntegration_AC44_BR29_RecurringIncludedOnlyWithRealOverlap(t *testing.T) {
	for _, zone := range []string{zoneSeoul, zoneNY} {
		t.Run(zone, func(t *testing.T) {
			e := newLsItEnv(t, zone)
			e.mustRegister(t, e.svc, e.owner, recurring(single("월요일 반복", "2027-02-01", "10:00", "2027-02-01", "11:00"), "WEEKLY", []string{"MON"}, ""))
			e.mustRegister(t, e.svc, e.owner, single("화요일 단일", "2027-03-02", "10:00", "2027-03-02", "11:00"))

			if got := lsTitles(e.list(t, lsPeriod("2027-03-02", "2027-03-07"))); !slices.Equal(got, []string{"화요일 단일"}) {
				t.Errorf("화~일 = %v, 반복 일정이 빠져야 한다", got)
			}
			if got := lsTitles(e.list(t, lsPeriod("2027-03-01", "2027-03-07"))); !slices.Equal(got, []string{"월요일 반복", "화요일 단일"}) {
				t.Errorf("월~일 = %v", got)
			}
			if got := lsTitles(e.list(t, lsPeriod("2027-03-01", "2027-03-31"))); !slices.Equal(got, []string{"월요일 반복", "화요일 단일"}) {
				t.Errorf("한 달(겹치는 회차 여러 개) = %v, 반복 일정은 1건이어야 한다", got)
			}
		})
	}
}

func TestListIntegration_BR29_ManyNonOverlappingRecurringStillFillsThePage(t *testing.T) {
	e := newLsItEnv(t, zoneSeoul)
	for i := range 105 {
		e.mustRegister(t, e.svc, e.owner, recurring(single(fmt.Sprintf("월요일 %03d", i), "2027-02-01", "10:00", "2027-02-01", "11:00"), "WEEKLY", []string{"MON"}, ""))
	}
	e.mustRegister(t, e.svc, e.owner, single("화요일 단일", "2027-03-02", "10:00", "2027-03-02", "11:00"))
	// 판정 구간으로 넓게 걸러 오는 반복 일정이 101건을 넘어도 겹치는 회차가 없는 것을 빼고 이어 읽어 단일 일정까지 닿는다.
	page := e.list(t, lsPeriod("2027-03-02", "2027-03-07"))
	if got := lsTitles(page); !slices.Equal(got, []string{"화요일 단일"}) || page.NextCursor != "" {
		t.Errorf("제목 = %v, 커서 %q", got, page.NextCursor)
	}
}

func TestListIntegration_AC91_AC92_Q173_ThreeSortsAndRecurringOnce(t *testing.T) {
	e := newLsItEnv(t, zoneSeoul)
	e.mustRegister(t, e.svc, e.owner, single("A", "2027-01-05", "09:00", "2027-01-05", "10:00"))
	e.mustRegister(t, e.svc, e.owner, single("B", "2027-01-03", "09:00", "2027-01-03", "12:00"))
	e.mustRegister(t, e.svc, e.owner, recurring(single("R", "2027-01-04", "08:00", "2027-01-04", "09:00"), "DAILY", nil, "2027-02-02"))
	e.mustRegister(t, e.svc, e.owner, recurring(single("W", "2027-01-02", "07:00", "2027-01-02", "08:00"), "WEEKLY", []string{"SAT"}, ""))

	cases := []struct {
		sort string
		want []string
	}{
		{"", []string{"W", "B", "R", "A"}},
		{"startAsc", []string{"W", "B", "R", "A"}},
		{"startDesc", []string{"A", "R", "B", "W"}},
		{"endAsc", []string{"B", "A", "R", "W"}},
	}
	for _, c := range cases {
		t.Run("정렬 "+c.sort, func(t *testing.T) {
			page := e.list(t, app.ScheduleListRequest{Sort: c.sort})
			if got := lsTitles(page); !slices.Equal(got, c.want) {
				t.Errorf("순서 = %v, want %v", got, c.want)
			}
			wantSort := app.ScheduleSort(c.sort)
			if c.sort == "" {
				wantSort = app.SortStartAsc
			}
			if page.Sort != wantSort {
				t.Errorf("meta.sort = %s, want %s", page.Sort, wantSort)
			}
		})
	}

	// AC-92: 조회 기간 2027-02-01~02-07에 R(02-01·02-02 회차)과 W(02-06 회차)만 겹친다. 순서는 첫 회차 시작 기준이다.
	asc := e.list(t, app.ScheduleListRequest{From: ptr("2027-02-01"), To: ptr("2027-02-07"), Sort: "startAsc"})
	desc := e.list(t, app.ScheduleListRequest{From: ptr("2027-02-01"), To: ptr("2027-02-07"), Sort: "startDesc"})
	if got := lsTitles(asc); !slices.Equal(got, []string{"W", "R"}) {
		t.Errorf("AC-92 오름차순 = %v", got)
	}
	if got := lsTitles(desc); !slices.Equal(got, []string{"R", "W"}) {
		t.Errorf("AC-92 내림차순 = %v", got)
	}
}

func ptr(s string) *string { return &s }

func TestListIntegration_Q187_AllDayAndTimedSortByViewerZoneMidnight(t *testing.T) {
	e := newLsItEnv(t, zoneNY)
	// 뉴욕 회원: 종일(01-10)의 정렬 시작은 01-10 00:00 EST다. 01-10 00:30 시각 일정보다 앞이고 01-09 23:30보다 뒤다.
	e.mustRegister(t, e.svc, e.owner, single("전날 밤", "2027-01-09", "23:30", "2027-01-09", "23:45"))
	e.mustRegister(t, e.svc, e.owner, single("종일", "2027-01-10", "", "2027-01-10", ""))
	e.mustRegister(t, e.svc, e.owner, single("새벽", "2027-01-10", "00:30", "2027-01-10", "01:00"))
	if got := lsTitles(e.list(t, app.ScheduleListRequest{})); !slices.Equal(got, []string{"전날 밤", "종일", "새벽"}) {
		t.Errorf("순서 = %v", got)
	}
}

func TestListIntegration_AC93_Q205_SameStartIs100_100_50WithoutGapsOrDuplicates(t *testing.T) {
	ctx := context.Background()
	e := newLsItEnv(t, zoneSeoul)
	start := time.Date(2027, 3, 3, 10, 0, 0, 0, time.UTC)
	for i := range 250 {
		_, err := e.pool.Exec(ctx, `
INSERT INTO schedules (id, owner_id, category_id, title, is_all_day, start_at, end_at, is_recurring, created_at, updated_at)
VALUES ($1, $2, $3, $4, false, $5, $6, false, $5, $5)`,
			uuid.NewV7(), e.owner, e.def, fmt.Sprintf("동시 %03d", i), start, start.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
	}
	rows, err := e.pool.Query(ctx, `SELECT id FROM schedules WHERE owner_id=$1 ORDER BY id`, e.owner)
	if err != nil {
		t.Fatal(err)
	}
	var wantIDs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		wantIDs = append(wantIDs, id)
	}
	rows.Close()
	if len(wantIDs) != 250 {
		t.Fatalf("삽입 = %d건", len(wantIDs))
	}

	walk := func(t *testing.T, base app.ScheduleListRequest) (ids []uuid.UUID, sizes []int, cursors []string) {
		t.Helper()
		req := base
		for range 10 {
			page := e.list(t, req)
			sizes = append(sizes, len(page.Items))
			for _, v := range page.Items {
				ids = append(ids, v.ID)
			}
			if page.NextCursor == "" {
				return ids, sizes, cursors
			}
			cursors = append(cursors, page.NextCursor)
			req.Cursor = page.NextCursor
		}
		t.Fatal("쪽이 끝나지 않는다")
		return nil, nil, nil
	}
	for _, sort := range []string{"startAsc", "startDesc", "endAsc"} {
		t.Run(sort, func(t *testing.T) {
			ids, sizes, cursors := walk(t, app.ScheduleListRequest{Sort: sort})
			if !slices.Equal(sizes, []int{100, 100, 50}) || len(cursors) != 2 {
				t.Fatalf("쪽 크기 = %v, 커서 %d개, want [100 100 50]", sizes, len(cursors))
			}
			if !slices.Equal(ids, wantIDs) {
				t.Errorf("250건이 중복·누락 없이 ID 오름차순이어야 한다(동점 규칙)")
			}
			again, _, _ := walk(t, app.ScheduleListRequest{Sort: sort})
			if !slices.Equal(again, ids) {
				t.Error("같은 조건으로 다시 열면 순서가 같아야 한다")
			}

			// 조건을 바꾼 커서는 거부한다(Q-205).
			cur := cursors[0]
			for name, req := range map[string]app.ScheduleListRequest{
				"정렬":   {Sort: map[string]string{"startAsc": "endAsc", "startDesc": "startAsc", "endAsc": "startDesc"}[sort], Cursor: cur},
				"상태":   {Sort: sort, Statuses: []string{"OVERDUE"}, Cursor: cur},
				"카테고리": {Sort: sort, Categories: []string{e.def.String()}, Cursor: cur},
				"기간":   {Sort: sort, From: ptr("2027-03-01"), To: ptr("2027-03-31"), Cursor: cur},
			} {
				if _, err := e.svc.ListSchedules(ctx, e.owner, req); !errors.Is(err, app.ErrInvalidCursor) {
					t.Errorf("%s를 바꾼 커서 err = %v, want INVALID_CURSOR", name, err)
				}
			}
			if _, err := e.svc.ListSchedules(ctx, e.owner, app.ScheduleListRequest{Sort: sort, Cursor: cur + "x"}); !errors.Is(err, app.ErrInvalidCursor) {
				t.Errorf("손상된 커서 err = %v", err)
			}
		})
	}

	t.Run("다른 회원의 커서는 거부한다", func(t *testing.T) {
		page := e.list(t, app.ScheduleListRequest{})
		other, _ := e.member(t, "lee01")
		_, err := e.svc.ListSchedules(ctx, other, app.ScheduleListRequest{Cursor: page.NextCursor})
		if !errors.Is(err, app.ErrInvalidCursor) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("커서가 이어 읽는 동안 새 일정이 들어와도 중복·누락이 없다", func(t *testing.T) {
		first := e.list(t, app.ScheduleListRequest{})
		e.mustRegister(t, e.svc, e.owner, single("나중 등록", "2027-03-03", "10:00", "2027-03-03", "11:00"))
		second := e.list(t, app.ScheduleListRequest{Cursor: first.NextCursor})
		seen := map[uuid.UUID]bool{}
		for _, v := range append(slices.Clone(first.Items), second.Items...) {
			if seen[v.ID] {
				t.Fatalf("중복 %s", v.ID)
			}
			seen[v.ID] = true
		}
		for _, id := range wantIDs[:200] {
			if !seen[id] {
				t.Fatalf("누락 %s", id)
			}
		}
	})
}

func TestListIntegration_BR49_BR18_BR29_Q216_SharedItemsAndFilters(t *testing.T) {
	e := newLsItEnv(t, zoneNY)
	mine := e.mustRegister(t, e.svc, e.owner, single("내 회의", "2027-03-05", "09:00", "2027-03-05", "10:00"))
	myWork := e.create(t, e.owner, "업무")
	mineWork := e.mustRegister(t, e.svc, e.owner, inCat(single("내 업무", "2027-03-06", "09:00", "2027-03-06", "10:00"), myWork.ID))

	minho, minhoDef := e.member(t, "minho1")
	suji, _ := e.member(t, "suji1")
	minhoTrip := e.create(t, minho, "출장")
	bsvc := e.serviceFor(t, zoneSeoul)
	trip := e.mustRegister(t, bsvc, minho, inCat(single("서울 회의", "2027-03-05", "15:00", "2027-03-05", "16:00"), minhoTrip.ID))
	e.mustRegister(t, bsvc, minho, single("공유 안 된 기본", "2027-03-05", "10:00", "2027-03-05", "11:00")) // 범위 밖 카테고리
	e.mustRegister(t, bsvc, suji, single("수지 기본", "2027-03-05", "10:00", "2027-03-05", "11:00"))      // 공유 관계 없음
	e.scopes.scopes = []api.SharedScope{{SharerID: minho, SharerName: "김민호", CategoryIDs: []uuid.UUID{minhoTrip.ID}}}

	// 서울 03-05 15:00(06:00Z)이 뉴욕 03-05 09:00(14:00Z)보다 앞이다.
	all := e.list(t, app.ScheduleListRequest{})
	if got := lsTitles(all); !slices.Equal(got, []string{"서울 회의", "내 회의", "내 업무"}) {
		t.Fatalf("전체 = %v", got)
	}
	byTitle := map[string]app.ScheduleView{}
	for _, v := range all.Items {
		byTitle[v.Title] = v
	}
	s := byTitle["서울 회의"]
	if s.ID != trip.ID || s.Access != "SHARED_READ_ONLY" || s.Owner == nil || s.Owner.DisplayName != "김민호" || s.Owner.Initial != "김" ||
		s.Category.Name != "출장" || s.Category.Initial != "" || sv(s.Period.Start) != "2027-03-05T01:00:00-05:00" {
		t.Errorf("공유받은 일정 = %+v / %+v", s, s.Owner)
	}
	if byTitle["내 회의"].ID != mine.ID || byTitle["내 업무"].ID != mineWork.ID || byTitle["내 업무"].Category.Initial != "업" {
		t.Errorf("내 일정 = %+v", byTitle)
	}

	cases := []struct {
		name        string
		req         app.ScheduleListRequest
		want        []string
		ignoredShr  []string
		ignoredCats []string
	}{
		{"공유자 me", app.ScheduleListRequest{Sharers: []string{"me"}}, []string{"내 회의", "내 업무"}, nil, nil},
		{"공유자 민호", app.ScheduleListRequest{Sharers: []string{minho.String()}}, []string{"서울 회의"}, nil, nil},
		{"AC-40 공유자 없음은 모두", app.ScheduleListRequest{}, []string{"서울 회의", "내 회의", "내 업무"}, nil, nil},
		{"공유 관계 없는 공유자는 무시", app.ScheduleListRequest{Sharers: []string{suji.String()}}, []string{"서울 회의", "내 회의", "내 업무"}, []string{suji.String()}, nil},
		{"남의 범위 밖 카테고리는 무시", app.ScheduleListRequest{Categories: []string{minhoDef.String()}}, []string{"서울 회의", "내 회의", "내 업무"}, nil, []string{minhoDef.String()}},
		{"AC-41 공유받은 카테고리만", app.ScheduleListRequest{Categories: []string{minhoTrip.ID.String()}}, []string{"서울 회의"}, nil, nil},
		{"내 카테고리만", app.ScheduleListRequest{Categories: []string{myWork.ID.String()}}, []string{"내 업무"}, nil, nil},
		{"AC-45 공유자 {me, 민호} AND 카테고리 {내 업무}", app.ScheduleListRequest{Sharers: []string{"me", minho.String()}, Categories: []string{myWork.ID.String()}}, []string{"내 업무"}, nil, nil},
		{"공유자 민호 AND 내 카테고리는 빈 결과", app.ScheduleListRequest{Sharers: []string{minho.String()}, Categories: []string{myWork.ID.String()}}, nil, nil, nil},
		{"기간(뉴욕 03-06 하루)", lsPeriod("2027-03-06", "2027-03-06"), []string{"내 업무"}, nil, nil},
		{"기간과 공유자", app.ScheduleListRequest{Sharers: []string{minho.String()}, From: ptr("2027-03-05"), To: ptr("2027-03-05")}, []string{"서울 회의"}, nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			page := e.list(t, c.req)
			if got := lsTitles(page); !slices.Equal(got, nonNil(c.want)) {
				t.Errorf("제목 = %v, want %v", got, c.want)
			}
			if !slices.Equal(page.IgnoredSharers, nonNil(c.ignoredShr)) || !slices.Equal(page.IgnoredCategories, nonNil(c.ignoredCats)) {
				t.Errorf("ignored = %v / %v, want %v / %v", page.IgnoredSharers, page.IgnoredCategories, c.ignoredShr, c.ignoredCats)
			}
		})
	}

	t.Run("공유가 철회되면 다음 조회부터 보이지 않는다(Q-90)", func(t *testing.T) {
		e.scopes.scopes = nil
		page := e.list(t, app.ScheduleListRequest{Sharers: []string{minho.String()}})
		if got := lsTitles(page); !slices.Equal(got, []string{"내 회의", "내 업무"}) || !slices.Equal(page.IgnoredSharers, []string{minho.String()}) {
			t.Errorf("제목 = %v, ignored = %v", got, page.IgnoredSharers)
		}
	})
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func TestListIntegration_AC42_BR26_StatusFilterJudgesRecurringAsAWhole(t *testing.T) {
	ctx := context.Background()
	e := newLsItEnv(t, zoneSeoul) // 시계 2027-03-02 09:00 UTC = 서울 18:00
	feb := func(title string) app.ScheduleInput {
		return recurring(single(title, "2027-02-01", "10:00", "2027-02-01", "11:00"), "DAILY", nil, "2027-02-03")
	}
	x := e.mustRegister(t, e.svc, e.owner, feb("X 종료, 회차 1개 미완료"))
	y := e.mustRegister(t, e.svc, e.owner, feb("Y 종료, 모두 완료"))
	e.mustRegister(t, e.svc, e.owner, recurring(single("Z 무기한", "2027-02-01", "10:00", "2027-02-01", "11:00"), "DAILY", nil, ""))
	e.mustRegister(t, e.svc, e.owner, single("단일 완료", "2027-03-01", "10:00", "2027-03-01", "11:00"))
	for _, d := range []string{"2027-02-01", "2027-02-02"} {
		date, _ := localtime.ParseDate(d)
		if _, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, x.ID, date, true); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"2027-02-01", "2027-02-02", "2027-02-03"} {
		date, _ := localtime.ParseDate(d)
		if _, err := e.svc.SetOccurrenceCompletion(ctx, e.owner, y.ID, date, true); err != nil {
			t.Fatal(err)
		}
	}
	done := e.list(t, app.ScheduleListRequest{})
	var singleID uuid.UUID
	for _, v := range done.Items {
		if v.Title == "단일 완료" {
			singleID = v.ID
		}
	}
	if _, err := e.svc.SetScheduleCompletion(ctx, e.owner, singleID, true); err != nil {
		t.Fatal(err)
	}

	for status, want := range map[string][]string{
		"OVERDUE":     {"X 종료, 회차 1개 미완료"},
		"COMPLETED":   {"Y 종료, 모두 완료", "단일 완료"},
		"IN_PROGRESS": {"Z 무기한"},
		"NOT_STARTED": nil,
	} {
		if got := lsTitles(e.list(t, app.ScheduleListRequest{Statuses: []string{status}})); !slices.Equal(got, nonNil(want)) {
			t.Errorf("%s = %v, want %v", status, got, want)
		}
	}
	if got := lsTitles(e.list(t, app.ScheduleListRequest{Statuses: []string{"OVERDUE", "IN_PROGRESS"}})); !slices.Equal(got, []string{"X 종료, 회차 1개 미완료", "Z 무기한"}) {
		t.Errorf("OVERDUE+IN_PROGRESS(같은 종류는 OR) = %v", got)
	}
	// 항목의 진행 상태도 같은 판정이다.
	for _, v := range e.list(t, app.ScheduleListRequest{}).Items {
		want := map[string]string{"X 종료, 회차 1개 미완료": "OVERDUE", "Y 종료, 모두 완료": "COMPLETED", "Z 무기한": "IN_PROGRESS", "단일 완료": "COMPLETED"}[v.Title]
		if v.ProgressStatus != want {
			t.Errorf("%s 상태 = %s, want %s", v.Title, v.ProgressStatus, want)
		}
	}
}

func TestListIntegration_Q205_AsOfIsFrozenAcrossPages(t *testing.T) {
	ctx := context.Background()
	e := newLsItEnv(t, zoneSeoul)
	start := time.Date(2027, 3, 2, 10, 0, 0, 0, time.UTC)
	// 모두 서울 03-02 19:00~20:00. 첫 쪽 판정 시각(18:00)에는 시작 전이다.
	for i := range 101 {
		if _, err := e.pool.Exec(ctx, `
INSERT INTO schedules (id, owner_id, category_id, title, is_all_day, start_at, end_at, is_recurring, created_at, updated_at)
VALUES ($1, $2, $3, $4, false, $5, $6, false, $5, $5)`,
			uuid.NewV7(), e.owner, e.def, fmt.Sprintf("S%03d", i), start, start.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	first := e.list(t, app.ScheduleListRequest{Statuses: []string{"NOT_STARTED"}})
	if len(first.Items) != 100 || first.NextCursor == "" {
		t.Fatalf("첫 쪽 %d건", len(first.Items))
	}
	// 시계를 한 시간 뒤로 옮긴 서비스로 이어 읽어도(판정 시각을 다시 읽으면 진행 중이 되어 빠진다) 같은 시각으로 판정한다.
	late := app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: schedulepg.NewScheduleRepository(e.tx), Completions: e.comps, Categories: e.cats,
		Owners: regOwners{loc: lsLoc(t, zoneSeoul)}, Clock: fixedClock{e.clock.Add(90 * time.Minute)},
		CursorKey: app.DeriveCursorKey(lsSecret),
	})
	second, err := late.ListSchedules(ctx, e.owner, app.ScheduleListRequest{Statuses: []string{"NOT_STARTED"}, Cursor: first.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Items) != 1 || second.AsOf != first.AsOf || second.Items[0].ProgressStatus != "NOT_STARTED" {
		t.Errorf("둘째 쪽 = %d건, asOf %s (첫 쪽 %s)", len(second.Items), second.AsOf, first.AsOf)
	}
	// 새 조회는 새 시각으로 판정한다.
	fresh, err := late.ListSchedules(ctx, e.owner, app.ScheduleListRequest{Statuses: []string{"NOT_STARTED"}})
	if err != nil || len(fresh.Items) != 0 || strings.Compare(fresh.AsOf, first.AsOf) <= 0 {
		t.Errorf("새 조회 = %d건, asOf %s, err = %v", len(fresh.Items), fresh.AsOf, err)
	}
}
