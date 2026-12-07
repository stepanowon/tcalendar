// 일정 목록 조회(EP-40, BE-30) 단위 시험. 가짜 포트로 필터 해석, 조회 기간, 커서, 반복 일정 겹침 확인을 본다.
// 기대 동작은 UC-12, FR-30~FR-35, BR-18, BR-26, BR-27, BR-29, BR-48, BR-49, Q-86, Q-90, Q-173, Q-205, Q-216,
// API 설계 2.5절·2.6절·6장, PRD AC-39, AC-43~AC-45, AC-91~AC-93에서 옮겼다.
// 시간대는 time.Local이 아니라 이름(America/New_York, Asia/Seoul)으로 읽는다.
package app_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// lsRepo는 목록이 쓰는 저장소 메서드만 구현한다. List는 호출 순서대로 pages를 돌려준다.
type lsRepo struct {
	app.Schedules
	own, shared []app.CategoryOption
	pages       [][]app.ScheduleListItem
	queries     []app.ScheduleListQuery
	ownErr      error
	sharedErr   error
	listErr     error
}

func (r *lsRepo) OwnerCategoryOptions(context.Context, uuid.UUID) ([]app.CategoryOption, error) {
	return r.own, r.ownErr
}

func (r *lsRepo) CategoryOptionsByIDs(_ context.Context, ids []uuid.UUID) ([]app.CategoryOption, error) {
	if r.sharedErr != nil {
		return nil, r.sharedErr
	}
	var out []app.CategoryOption
	for _, o := range r.shared {
		if slices.Contains(ids, o.ID) {
			out = append(out, o)
		}
	}
	return out, nil
}

func (r *lsRepo) List(_ context.Context, q app.ScheduleListQuery) ([]app.ScheduleListItem, error) {
	r.queries = append(r.queries, q)
	if r.listErr != nil {
		return nil, r.listErr
	}
	if i := len(r.queries) - 1; i < len(r.pages) {
		return r.pages[i], nil
	}
	return nil, nil
}

type lsScopes struct {
	scopes []api.SharedScope
	err    error
}

func (s lsScopes) ActiveScopes(context.Context, uuid.UUID) ([]api.SharedScope, error) {
	return s.scopes, s.err
}

type lsOwners struct {
	loc           *time.Location
	tzErr, locErr error
}

func (o lsOwners) TimeZone(context.Context, uuid.UUID) (string, error) {
	return o.loc.String(), o.tzErr
}

func (o lsOwners) Location(context.Context, uuid.UUID) (*time.Location, error) {
	return o.loc, o.locErr
}

func (lsOwners) DisplayNames(context.Context, []uuid.UUID) (map[uuid.UUID]app.MemberName, error) {
	return nil, nil
}

// lsClock은 시험이 옮길 수 있는 시계다.
type lsClock struct{ t time.Time }

func (c *lsClock) Now() time.Time { return c.t }

const lsSecret = "list-cursor-test-secret"

// lsEnv는 보는 회원 me, 공유자 B(김민호)·C(이수진)를 가진 환경이다.
type lsEnv struct {
	svc                    *app.ScheduleService
	tx                     *regTx
	repo                   *lsRepo
	owners                 *lsOwners
	clock                  *lsClock
	me, b, c               uuid.UUID
	def, work, bWork, cWrk uuid.UUID
}

func newLsEnv(t *testing.T, zone string, now time.Time) *lsEnv {
	t.Helper()
	loc := lsLoc(t, zone)
	e := &lsEnv{
		tx: &regTx{}, owners: &lsOwners{loc: loc}, clock: &lsClock{now},
		me: uuid.NewV7(), b: uuid.NewV7(), c: uuid.NewV7(),
		def: uuid.NewV7(), work: uuid.NewV7(), bWork: uuid.NewV7(), cWrk: uuid.NewV7(),
	}
	e.repo = &lsRepo{
		own: []app.CategoryOption{
			{ID: e.def, OwnerID: e.me, Name: "기본", IsDefault: true},
			{ID: e.work, OwnerID: e.me, Name: "업무"},
		},
		shared: []app.CategoryOption{
			{ID: e.bWork, OwnerID: e.b, Name: "업무"},
			{ID: e.cWrk, OwnerID: e.c, Name: "출장"},
		},
	}
	scopes := lsScopes{scopes: []api.SharedScope{
		{SharerID: e.b, SharerName: "김민호", CategoryIDs: []uuid.UUID{e.bWork}},
		{SharerID: e.c, SharerName: "이수진", CategoryIDs: []uuid.UUID{e.cWrk}},
	}}
	e.rebuild(scopes)
	return e
}

func (e *lsEnv) rebuild(scopes app.ShareScopeProvider) {
	e.svc = app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: e.repo, Owners: e.owners, Clock: e.clock,
		ShareScopes: scopes, CursorKey: app.DeriveCursorKey(lsSecret),
	})
}

// lsItem은 목록 한 행이다. 정렬 키는 일정의 시작·종료 절대 시각이다(종일은 쓰지 않는다).
func lsItem(t *testing.T, owner, cat uuid.UUID, title string, zone string, in domain.PeriodInput, rec *domain.RecurrenceInput, status string) app.ScheduleListItem {
	t.Helper()
	loc := lsLoc(t, zone)
	v, err := domain.ValidateScheduleInput(domain.ScheduleInput{Title: title, CategoryID: cat, Period: in, Recurrence: rec}, loc, domain.ValidateOptions{})
	if err != nil {
		t.Fatalf("일정 검증 실패: %v", err)
	}
	s := domain.NewSchedule(uuid.NewV7(), owner, v, regNow)
	s.Derived = domain.ComputeDerived(s.Period, s.Recurrence, loc, nil)
	it := app.ScheduleListItem{Schedule: s, ProgressStatus: status}
	if s.Period.AllDay {
		it.SortStart = localtime.StartOfDay(s.Period.StartDate, loc)
		end := localtime.StartOfDay(s.Period.EndDate.AddDays(1), loc)
		it.SortEnd = &end
		return it
	}
	it.SortStart = s.Period.StartAt
	if rec == nil {
		end := s.Period.EndAt
		it.SortEnd = &end
	}
	return it
}

func lsTimed(sd, st, ed, et string) domain.PeriodInput {
	return domain.PeriodInput{StartDate: sd, StartTime: st, EndDate: ed, EndTime: et}
}

func lsStr(s string) *string { return &s }

func lsIDs(ids ...uuid.UUID) []uuid.UUID {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return out
}

// lsFilled는 같은 시각의 일정 n건이다(100건 쪽 나눔 시험용).
func lsFilled(t *testing.T, owner, cat uuid.UUID, n int) []app.ScheduleListItem {
	t.Helper()
	out := make([]app.ScheduleListItem, n)
	for i := range out {
		out[i] = lsItem(t, owner, cat, fmt.Sprintf("일정 %03d", i), zoneSeoul, lsTimed("2027-03-02", "10:00", "2027-03-02", "11:00"), nil, "NOT_STARTED")
	}
	return out
}

func TestListSchedules_EP40_FormatErrorsAre422FieldErrorsAndTouchNothing(t *testing.T) {
	cases := []struct {
		name string
		req  app.ScheduleListRequest
		want map[string][]string
	}{
		{"모르는 정렬", app.ScheduleListRequest{Sort: "newest"}, map[string][]string{"sort": {"FORMAT_INVALID"}}},
		{"모르는 상태", app.ScheduleListRequest{Statuses: []string{"IN_PROGRESS", "DONE"}}, map[string][]string{"status": {"FORMAT_INVALID"}}},
		{"UUID가 아닌 카테고리", app.ScheduleListRequest{Categories: []string{"abc"}}, map[string][]string{"category": {"FORMAT_INVALID"}}},
		{"me도 UUID도 아닌 공유자", app.ScheduleListRequest{Sharers: []string{"me", "abc"}}, map[string][]string{"sharer": {"FORMAT_INVALID"}}},
		{"from만 있음", app.ScheduleListRequest{From: lsStr("2027-03-01")}, map[string][]string{"to": {"QUERY_PERIOD_INVALID"}}},
		{"to만 있음", app.ScheduleListRequest{To: lsStr("2027-03-01")}, map[string][]string{"from": {"QUERY_PERIOD_INVALID"}}},
		{"from 형식", app.ScheduleListRequest{From: lsStr("2027-3-1"), To: lsStr("2027-03-07")}, map[string][]string{"from": {"FORMAT_INVALID"}}},
		{"to 형식", app.ScheduleListRequest{From: lsStr("2027-03-01"), To: lsStr("")}, map[string][]string{"to": {"FORMAT_INVALID"}}},
		{"둘 다 형식", app.ScheduleListRequest{From: lsStr("x"), To: lsStr("y")}, map[string][]string{"from": {"FORMAT_INVALID"}, "to": {"FORMAT_INVALID"}}},
		{"from > to", app.ScheduleListRequest{From: lsStr("2027-03-08"), To: lsStr("2027-03-07")}, map[string][]string{"to": {"QUERY_PERIOD_INVALID"}}},
		{"여러 오류를 한 번에", app.ScheduleListRequest{Sort: "x", Statuses: []string{"y"}}, map[string][]string{"sort": {"FORMAT_INVALID"}, "status": {"FORMAT_INVALID"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newLsEnv(t, zoneSeoul, regNow)
			_, err := e.svc.ListSchedules(context.Background(), e.me, c.req)
			got := regFieldCodes(t, err)
			if len(got) != len(c.want) {
				t.Fatalf("필드 오류 = %v, want %v", got, c.want)
			}
			for f, codes := range c.want {
				if !slices.Equal(got[f], codes) {
					t.Errorf("%s = %v, want %v", f, got[f], codes)
				}
			}
			if e.tx.n != 0 || len(e.repo.queries) != 0 {
				t.Errorf("검증 실패인데 트랜잭션 %d회, 조회 %d회", e.tx.n, len(e.repo.queries))
			}
		})
	}
}

func TestListSchedules_BR29_Q86_PeriodAndTodayAreInViewerZone(t *testing.T) {
	cases := []struct {
		name       string
		zone       string
		now        time.Time
		from, to   string
		start, end time.Time
		today      string
	}{
		{"서울 AC-43", zoneSeoul, utc(2027, 3, 1, 16, 0), "2027-03-01", "2027-03-07", utc(2027, 2, 28, 15, 0), utc(2027, 3, 7, 15, 0), "2027-03-02"},
		{"뉴욕 DST 전환일이 낀 기간", zoneNY, utc(2027, 3, 14, 6, 30), "2027-03-13", "2027-03-14", utc(2027, 3, 13, 5, 0), utc(2027, 3, 15, 4, 0), "2027-03-14"},
		{"뉴욕 현재가 UTC로는 다음 날", zoneNY, utc(2027, 3, 14, 3, 30), "2027-03-13", "2027-03-13", utc(2027, 3, 13, 5, 0), utc(2027, 3, 14, 5, 0), "2027-03-13"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newLsEnv(t, c.zone, c.now)
			page, err := e.svc.ListSchedules(context.Background(), e.me, app.ScheduleListRequest{From: lsStr(c.from), To: lsStr(c.to), Sort: "endAsc"})
			if err != nil {
				t.Fatal(err)
			}
			if len(e.repo.queries) != 1 || e.tx.n != 1 {
				t.Fatalf("조회 %d회, 트랜잭션 %d회, want 1/1", len(e.repo.queries), e.tx.n)
			}
			q := e.repo.queries[0]
			if q.Period == nil || !q.Period.Start.Equal(c.start) || !q.Period.End.Equal(c.end) ||
				q.Period.StartDate.String() != c.from || q.Period.EndDate.String() != c.to {
				t.Errorf("Period = %+v, want [%v, %v) %s~%s", q.Period, c.start, c.end, c.from, c.to)
			}
			if q.Today.String() != c.today || !q.Now.Equal(c.now) || q.TimeZone != c.zone || q.Sort != app.SortEndAsc {
				t.Errorf("Today/Now/TimeZone/Sort = %v/%v/%s/%s", q.Today, q.Now, q.TimeZone, q.Sort)
			}
			if page.TimeZone != c.zone || page.Sort != app.SortEndAsc || !strings.HasPrefix(page.AsOf, c.now.In(lsLoc(t, c.zone)).Format("2006-01-02T15:04")) {
				t.Errorf("meta = %s / %s / %s", page.TimeZone, page.AsOf, page.Sort)
			}
		})
	}
	t.Run("기간이 없으면 조건도 없다", func(t *testing.T) {
		e := newLsEnv(t, zoneSeoul, regNow)
		if _, err := e.svc.ListSchedules(context.Background(), e.me, app.ScheduleListRequest{}); err != nil {
			t.Fatal(err)
		}
		if q := e.repo.queries[0]; q.Period != nil || q.Sort != app.SortStartAsc || q.Cursor != nil || len(q.Statuses) != 0 {
			t.Errorf("q = %+v", q)
		}
	})
}

func TestListSchedules_BR29_BR49_Q216_FiltersResolveAgainstChoices(t *testing.T) {
	stranger := uuid.NewV7().String()
	otherCat := uuid.NewV7().String()
	cases := []struct {
		name        string
		req         func(e *lsEnv) app.ScheduleListRequest
		want        func(e *lsEnv) []uuid.UUID
		ignoredShr  func(e *lsEnv) []string
		ignoredCats func(e *lsEnv) []string
	}{
		{"필터 없음은 내 것과 모든 공유 범위", func(e *lsEnv) app.ScheduleListRequest { return app.ScheduleListRequest{} },
			func(e *lsEnv) []uuid.UUID { return lsIDs(e.def, e.work, e.bWork, e.cWrk) }, nil, nil},
		{"공유자 me는 내 카테고리만", func(e *lsEnv) app.ScheduleListRequest { return app.ScheduleListRequest{Sharers: []string{"me"}} },
			func(e *lsEnv) []uuid.UUID { return lsIDs(e.def, e.work) }, nil, nil},
		{"공유자 B만", func(e *lsEnv) app.ScheduleListRequest {
			return app.ScheduleListRequest{Sharers: []string{e.b.String()}}
		},
			func(e *lsEnv) []uuid.UUID { return lsIDs(e.bWork) }, nil, nil},
		{"공유자 me와 B는 OR(BR-49)", func(e *lsEnv) app.ScheduleListRequest {
			return app.ScheduleListRequest{Sharers: []string{"me", e.b.String()}}
		}, func(e *lsEnv) []uuid.UUID { return lsIDs(e.def, e.work, e.bWork) }, nil, nil},
		{"대문자 UUID도 같은 공유자", func(e *lsEnv) app.ScheduleListRequest {
			return app.ScheduleListRequest{Sharers: []string{strings.ToUpper(e.b.String())}}
		}, func(e *lsEnv) []uuid.UUID { return lsIDs(e.bWork) }, nil, nil},
		{"선택지에 없는 공유자만 있으면 그 종류는 전체", func(e *lsEnv) app.ScheduleListRequest {
			return app.ScheduleListRequest{Sharers: []string{stranger}}
		}, func(e *lsEnv) []uuid.UUID { return lsIDs(e.def, e.work, e.bWork, e.cWrk) },
			func(e *lsEnv) []string { return []string{stranger} }, nil},
		{"선택지에 없는 공유자는 빼고 나머지를 적용", func(e *lsEnv) app.ScheduleListRequest {
			return app.ScheduleListRequest{Sharers: []string{e.b.String(), stranger, stranger}}
		}, func(e *lsEnv) []uuid.UUID { return lsIDs(e.bWork) }, func(e *lsEnv) []string { return []string{stranger} }, nil},
		{"내 회원 ID는 공유자 선택지가 아니다('me'가 선택지)", func(e *lsEnv) app.ScheduleListRequest {
			return app.ScheduleListRequest{Sharers: []string{e.me.String()}}
		}, func(e *lsEnv) []uuid.UUID { return lsIDs(e.def, e.work, e.bWork, e.cWrk) },
			func(e *lsEnv) []string { return []string{e.me.String()} }, nil},
		{"카테고리 하나", func(e *lsEnv) app.ScheduleListRequest {
			return app.ScheduleListRequest{Categories: []string{e.bWork.String()}}
		}, func(e *lsEnv) []uuid.UUID { return lsIDs(e.bWork) }, nil, nil},
		{"같은 값 중복은 한 번", func(e *lsEnv) app.ScheduleListRequest {
			return app.ScheduleListRequest{Categories: []string{e.work.String(), e.work.String()}}
		}, func(e *lsEnv) []uuid.UUID { return lsIDs(e.work) }, nil, nil},
		{"없는 카테고리만 있으면 그 종류는 전체", func(e *lsEnv) app.ScheduleListRequest {
			return app.ScheduleListRequest{Categories: []string{otherCat}}
		}, func(e *lsEnv) []uuid.UUID { return lsIDs(e.def, e.work, e.bWork, e.cWrk) }, nil,
			func(e *lsEnv) []string { return []string{otherCat} }},
		{"없는 카테고리는 빼고 나머지를 적용", func(e *lsEnv) app.ScheduleListRequest {
			return app.ScheduleListRequest{Categories: []string{e.work.String(), otherCat}}
		}, func(e *lsEnv) []uuid.UUID { return lsIDs(e.work) }, nil, func(e *lsEnv) []string { return []string{otherCat} }},
		{"AC-45 종류 사이는 AND", func(e *lsEnv) app.ScheduleListRequest {
			return app.ScheduleListRequest{Sharers: []string{"me", e.b.String()}, Categories: []string{e.work.String()}}
		}, func(e *lsEnv) []uuid.UUID { return lsIDs(e.work) }, nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newLsEnv(t, zoneSeoul, regNow)
			page, err := e.svc.ListSchedules(context.Background(), e.me, c.req(e))
			if err != nil {
				t.Fatal(err)
			}
			if len(e.repo.queries) != 1 {
				t.Fatalf("조회 %d회", len(e.repo.queries))
			}
			if got := lsIDs(e.repo.queries[0].CategoryIDs...); !slices.Equal(got, c.want(e)) {
				t.Errorf("카테고리 집합 = %v, want %v", got, c.want(e))
			}
			wantShr, wantCats := []string{}, []string{}
			if c.ignoredShr != nil {
				wantShr = c.ignoredShr(e)
			}
			if c.ignoredCats != nil {
				wantCats = c.ignoredCats(e)
			}
			if !slices.Equal(page.IgnoredSharers, wantShr) || !slices.Equal(page.IgnoredCategories, wantCats) {
				t.Errorf("ignored = %v / %v, want %v / %v", page.IgnoredSharers, page.IgnoredCategories, wantShr, wantCats)
			}
		})
	}

	t.Run("조건을 만족하는 카테고리가 없으면 저장소를 부르지 않고 빈 쪽이다(AC-45)", func(t *testing.T) {
		e := newLsEnv(t, zoneSeoul, regNow)
		page, err := e.svc.ListSchedules(context.Background(), e.me, app.ScheduleListRequest{
			Sharers: []string{e.b.String()}, Categories: []string{e.work.String()},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(e.repo.queries) != 0 || len(page.Items) != 0 || page.Items == nil || page.NextCursor != "" {
			t.Errorf("조회 %d회, page = %+v", len(e.repo.queries), page)
		}
	})
	t.Run("공유 범위에 끼워 넣은 남의 카테고리는 보이지 않고 요청해도 빠진다", func(t *testing.T) {
		e := newLsEnv(t, zoneSeoul, regNow)
		foreign := app.CategoryOption{ID: uuid.NewV7(), OwnerID: e.c, Name: "남의 것"}
		e.repo.shared = append(e.repo.shared, foreign)
		e.rebuild(lsScopes{scopes: []api.SharedScope{{SharerID: e.b, SharerName: "김민호", CategoryIDs: []uuid.UUID{e.bWork, foreign.ID}}}})
		page, err := e.svc.ListSchedules(context.Background(), e.me, app.ScheduleListRequest{Categories: []string{foreign.ID.String()}})
		if err != nil {
			t.Fatal(err)
		}
		if got := lsIDs(e.repo.queries[0].CategoryIDs...); !slices.Equal(got, lsIDs(e.def, e.work, e.bWork)) || !slices.Equal(page.IgnoredCategories, []string{foreign.ID.String()}) {
			t.Errorf("집합 = %v, ignored = %v", got, page.IgnoredCategories)
		}
	})
	t.Run("지워진 카테고리가 범위에 남아 있어도 선택지에서 빠진다", func(t *testing.T) {
		e := newLsEnv(t, zoneSeoul, regNow)
		e.rebuild(lsScopes{scopes: []api.SharedScope{{SharerID: e.b, SharerName: "김민호", CategoryIDs: []uuid.UUID{e.bWork, uuid.NewV7()}}}})
		if _, err := e.svc.ListSchedules(context.Background(), e.me, app.ScheduleListRequest{}); err != nil {
			t.Fatal(err)
		}
		if got := lsIDs(e.repo.queries[0].CategoryIDs...); !slices.Equal(got, lsIDs(e.def, e.work, e.bWork)) {
			t.Errorf("집합 = %v", got)
		}
	})
	t.Run("공유 포트를 주지 않으면 공유 범위가 없다(M4 전)", func(t *testing.T) {
		e := newLsEnv(t, zoneSeoul, regNow)
		e.rebuild(nil)
		page, err := e.svc.ListSchedules(context.Background(), e.me, app.ScheduleListRequest{Sharers: []string{e.b.String()}})
		if err != nil {
			t.Fatal(err)
		}
		if got := lsIDs(e.repo.queries[0].CategoryIDs...); !slices.Equal(got, lsIDs(e.def, e.work)) || !slices.Equal(page.IgnoredSharers, []string{e.b.String()}) {
			t.Errorf("집합 = %v, ignored = %v", got, page.IgnoredSharers)
		}
	})
	t.Run("상태 필터는 중복을 빼고 저장소에 넘긴다", func(t *testing.T) {
		e := newLsEnv(t, zoneSeoul, regNow)
		if _, err := e.svc.ListSchedules(context.Background(), e.me, app.ScheduleListRequest{Statuses: []string{"OVERDUE", "COMPLETED", "OVERDUE"}}); err != nil {
			t.Fatal(err)
		}
		if got := e.repo.queries[0].Statuses; !slices.Equal(got, []string{"OVERDUE", "COMPLETED"}) {
			t.Errorf("statuses = %v", got)
		}
	})
}

func TestListSchedules_AC93_Q205_CursorPagesWithFrozenAsOf(t *testing.T) {
	ctx := context.Background()
	e := newLsEnv(t, zoneSeoul, utc(2027, 3, 1, 0, 0))
	all := lsFilled(t, e.me, e.def, 101)
	e.repo.pages = [][]app.ScheduleListItem{all, all[100:]}

	first, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{Sharers: []string{"me", e.b.String()}, Statuses: []string{"NOT_STARTED"}, Sort: "startDesc"})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 100 || first.NextCursor == "" || first.Items[99].ID != all[99].Schedule.ID {
		t.Fatalf("첫 쪽 = %d건, 커서 %q", len(first.Items), first.NextCursor)
	}

	e.clock.t = utc(2027, 3, 5, 0, 0) // 시간이 지나도 둘째 쪽은 첫 쪽의 판정 시각을 쓴다.
	// 같은 조건이면 값의 순서가 달라도 같은 커서로 본다.
	second, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{
		Sharers: []string{e.b.String(), "me"}, Statuses: []string{"NOT_STARTED"}, Sort: "startDesc", Cursor: first.NextCursor,
	})
	if err != nil {
		t.Fatal(err)
	}
	q := e.repo.queries[1]
	if q.Cursor == nil || q.Cursor.ID != all[99].Schedule.ID || !q.Cursor.Start.Equal(all[99].SortStart) || q.Cursor.End == nil || !q.Cursor.End.Equal(*all[99].SortEnd) {
		t.Errorf("저장소 커서 = %+v", q.Cursor)
	}
	if !q.Now.Equal(utc(2027, 3, 1, 0, 0)) || q.Today.String() != "2027-03-01" || second.AsOf != first.AsOf {
		t.Errorf("둘째 쪽 판정 시각 = %v / %s (첫 쪽 %s)", q.Now, second.AsOf, first.AsOf)
	}
	if len(second.Items) != 1 || second.NextCursor != "" {
		t.Errorf("둘째 쪽 = %d건, 커서 %q", len(second.Items), second.NextCursor)
	}

	t.Run("조건이 바뀐 커서는 INVALID_CURSOR", func(t *testing.T) {
		base := app.ScheduleListRequest{Sharers: []string{"me", e.b.String()}, Statuses: []string{"NOT_STARTED"}, Sort: "startDesc", Cursor: first.NextCursor}
		changed := map[string]func(r *app.ScheduleListRequest){
			"정렬":           func(r *app.ScheduleListRequest) { r.Sort = "startAsc" },
			"기본 정렬":        func(r *app.ScheduleListRequest) { r.Sort = "" },
			"상태":           func(r *app.ScheduleListRequest) { r.Statuses = []string{"OVERDUE"} },
			"공유자":          func(r *app.ScheduleListRequest) { r.Sharers = []string{"me"} },
			"카테고리":         func(r *app.ScheduleListRequest) { r.Categories = []string{e.work.String()} },
			"기간":           func(r *app.ScheduleListRequest) { r.From, r.To = lsStr("2027-03-01"), lsStr("2027-03-02") },
			"기간 끝":         func(r *app.ScheduleListRequest) { r.From, r.To = lsStr("2027-03-01"), lsStr("2027-03-03") },
			"필터 제거":        func(r *app.ScheduleListRequest) { r.Sharers, r.Statuses = nil, nil },
			"선택지에 없는 값 추가": func(r *app.ScheduleListRequest) { r.Sharers = append(slices.Clone(r.Sharers), uuid.NewV7().String()) },
		}
		for name, mut := range changed {
			req := base
			mut(&req)
			if _, err := e.svc.ListSchedules(ctx, e.me, req); !errors.Is(err, app.ErrInvalidCursor) {
				t.Errorf("%s를 바꾼 커서 err = %v, want INVALID_CURSOR", name, err)
			}
		}
		if _, err := e.svc.ListSchedules(ctx, uuid.NewV7(), base); !errors.Is(err, app.ErrInvalidCursor) {
			t.Errorf("다른 회원의 커서 err = %v", err)
		}
		e.owners.loc = lsLoc(t, zoneNY) // 시간대가 바뀌면 종일 정렬 키가 달라져 이어 읽을 수 없다.
		defer func() { e.owners.loc = lsLoc(t, zoneSeoul) }()
		if _, err := e.svc.ListSchedules(ctx, e.me, base); !errors.Is(err, app.ErrInvalidCursor) {
			t.Errorf("시간대가 바뀐 뒤의 커서 err = %v", err)
		}
	})
	t.Run("Q-304 서명 끝 비트만 바꾼 커서도 INVALID_CURSOR(엄격 base64)", func(t *testing.T) {
		const alpha = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
		b := []byte(first.NextCursor)
		b[len(b)-1] = alpha[strings.IndexByte(alpha, b[len(b)-1])^1] // 32바이트 서명의 버려지는 아래 비트만 바꾼다.
		req := app.ScheduleListRequest{Sharers: []string{"me", e.b.String()}, Statuses: []string{"NOT_STARTED"}, Sort: "startDesc", Cursor: string(b)}
		if _, err := e.svc.ListSchedules(ctx, e.me, req); !errors.Is(err, app.ErrInvalidCursor) {
			t.Errorf("err = %v, want INVALID_CURSOR", err)
		}
	})
	t.Run("INVALID_CURSOR는 400 malformed 종류와 코드를 가진다", func(t *testing.T) {
		_, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{Cursor: "abc"})
		var coded interface {
			Code() string
			Kind() string
		}
		if !errors.As(err, &coded) || coded.Code() != "INVALID_CURSOR" || coded.Kind() != "malformed" {
			t.Errorf("err = %#v", err)
		}
	})
}

// lsSign은 서명 키로 임의 본문의 커서를 만든다(서명은 맞고 내용이 틀린 경우를 시험한다).
func lsSign(body string) string {
	m := hmac.New(sha256.New, app.DeriveCursorKey(lsSecret))
	m.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func TestListSchedules_Q205_TamperedOrMalformedCursorsAreInvalid(t *testing.T) {
	ctx := context.Background()
	e := newLsEnv(t, zoneSeoul, regNow)
	e.repo.pages = [][]app.ScheduleListItem{lsFilled(t, e.me, e.def, 101)}
	first, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{})
	if err != nil {
		t.Fatal(err)
	}
	body, sig, _ := strings.Cut(first.NextCursor, ".")
	rawBody, _ := base64.RawURLEncoding.DecodeString(body)
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

	cases := map[string]string{
		"빈 문자열 아님·점 없음":        "abc",
		"본문만":                  body,
		"서명 없음":                body + ".",
		"본문 위조(서명은 그대로)":       enc(strings.Replace(string(rawBody), `"i":"`, `"i":"0`, 1)) + "." + sig,
		"서명 위조":                body + "." + enc("x"),
		"서명이 base64 아님":        body + ".!!!",
		"서명은 맞고 본문이 base64 아님": lsSign("!!!"),
		"서명은 맞고 JSON 아님":       lsSign(enc("not json")),
		"서명은 맞고 지문이 다름":        lsSign(enc(`{"s":1,"i":"` + uuid.NewV7().String() + `","a":1,"f":"x"}`)),
		"점이 둘":                 first.NextCursor + ".x",
	}
	for name, cursor := range cases {
		if _, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{Cursor: cursor}); !errors.Is(err, app.ErrInvalidCursor) {
			t.Errorf("%s: err = %v, want INVALID_CURSOR", name, err)
		}
	}

	// 지문이 맞아도 ID가 UUID가 아니면 거른다. 지문은 같은 조건의 정상 커서에서 꺼낸다.
	var p struct {
		F string `json:"f"`
	}
	if err := json.Unmarshal(rawBody, &p); err != nil {
		t.Fatal(err)
	}
	bad := lsSign(enc(`{"s":1,"i":"not-a-uuid","a":1,"f":"` + p.F + `"}`))
	if _, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{Cursor: bad}); !errors.Is(err, app.ErrInvalidCursor) {
		t.Errorf("ID가 UUID가 아닌 커서 err = %v", err)
	}
	// 서명은 맞고 지문도 맞으며 종료가 없는(무기한) 커서는 받아들인다.
	ok := lsSign(enc(`{"s":1000000,"i":"` + uuid.NewV7().String() + `","a":2000000,"f":"` + p.F + `"}`))
	e.repo.pages = nil
	e.repo.queries = nil
	if _, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{Cursor: ok}); err != nil {
		t.Fatalf("정상 커서 err = %v", err)
	}
	if q := e.repo.queries[0]; q.Cursor == nil || q.Cursor.End != nil || !q.Cursor.Start.Equal(time.UnixMicro(1000000)) || !q.Now.Equal(time.UnixMicro(2000000)) {
		t.Errorf("q = %+v", q)
	}
}

func TestListSchedules_Q205_CursorKeyIsRequiredOnlyWhenACursorIsNeeded(t *testing.T) {
	ctx := context.Background()
	e := newLsEnv(t, zoneSeoul, regNow)
	e.svc = app.NewSchedules(app.SchedulesDeps{Tx: e.tx, Schedules: e.repo, Owners: e.owners, Clock: e.clock})

	e.repo.pages = [][]app.ScheduleListItem{lsFilled(t, e.me, e.def, 100)}
	if page, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{}); err != nil || len(page.Items) != 100 || page.NextCursor != "" {
		t.Errorf("한 쪽으로 끝나면 키가 필요 없다: %d건, err = %v", len(page.Items), err)
	}
	e.repo.pages, e.repo.queries = [][]app.ScheduleListItem{lsFilled(t, e.me, e.def, 101)}, nil
	if _, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{}); err == nil || errors.Is(err, app.ErrInvalidCursor) {
		t.Errorf("서명 키 없이 커서를 만들면 서버 오류다: %v", err)
	}
	if _, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{Cursor: "a.b"}); err == nil || errors.Is(err, app.ErrInvalidCursor) {
		t.Errorf("서명 키 없이 커서를 읽으면 서버 오류다: %v", err)
	}
}

func TestDeriveCursorKey_Q205_StableAndSeparatedBySecret(t *testing.T) {
	a, b := app.DeriveCursorKey("s1"), app.DeriveCursorKey("s1")
	if len(a) != 32 || !hmac.Equal(a, b) {
		t.Errorf("같은 비밀 값의 키가 다르다: %x / %x", a, b)
	}
	if hmac.Equal(a, app.DeriveCursorKey("s2")) || hmac.Equal(a, []byte("s1")) {
		t.Error("키가 비밀 값과 같거나 다른 비밀 값과 같다")
	}
}

func TestListSchedules_BR29_RecurringWithoutOverlapIsDroppedAndReadingContinues(t *testing.T) {
	ctx := context.Background()
	e := newLsEnv(t, zoneSeoul, regNow)
	daily := &domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: "2027-02-10"}
	// 조회 기간 2027-03-01~03-07. 2월에 끝나는 반복 일정은 판정 구간이 넓게 걸려 후보로 오지만 겹치는 회차가 없다.
	miss := func(i int) app.ScheduleListItem {
		return lsItem(t, e.me, e.def, fmt.Sprintf("2월 반복 %d", i), zoneSeoul, lsTimed("2027-02-01", "09:00", "2027-02-01", "10:00"), daily, "OVERDUE")
	}
	weekly := &domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"MON"}, EndType: "NONE"}
	hit := lsItem(t, e.me, e.def, "월요일 반복", zoneSeoul, lsTimed("2027-02-01", "09:00", "2027-02-01", "10:00"), weekly, "IN_PROGRESS")
	single := lsItem(t, e.me, e.def, "단일", zoneSeoul, lsTimed("2027-03-02", "09:00", "2027-03-02", "10:00"), nil, "NOT_STARTED")

	page1 := []app.ScheduleListItem{single}
	for i := 0; len(page1) < 101; i++ {
		page1 = append(page1, miss(i))
	}
	page2 := []app.ScheduleListItem{miss(200), hit}
	e.repo.pages = [][]app.ScheduleListItem{page1, page2}

	page, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{From: lsStr("2027-03-01"), To: lsStr("2027-03-07")})
	if err != nil {
		t.Fatal(err)
	}
	if len(e.repo.queries) != 2 {
		t.Fatalf("저장소 조회 %d회, want 2(이어 읽기)", len(e.repo.queries))
	}
	if c := e.repo.queries[1].Cursor; c == nil || c.ID != page1[100].Schedule.ID {
		t.Errorf("둘째 조회 커서 = %+v, want 첫 조회의 마지막 행", c)
	}
	if len(page.Items) != 2 || page.Items[0].ID != single.Schedule.ID || page.Items[1].ID != hit.Schedule.ID || page.NextCursor != "" {
		t.Errorf("항목 = %d건 %+v", len(page.Items), page.Items)
	}
	if page.Items[1].Recurrence == nil || page.Items[1].Recurrence.Frequency != "WEEKLY" || page.Items[1].ProgressStatus != "IN_PROGRESS" {
		t.Errorf("반복 일정 항목 = %+v", page.Items[1])
	}

	t.Run("기간이 없으면 겹침을 확인하지 않는다", func(t *testing.T) {
		e.repo.pages, e.repo.queries = [][]app.ScheduleListItem{{miss(1)}}, nil
		page, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{})
		if err != nil || len(page.Items) != 1 {
			t.Errorf("항목 %d건, err = %v", len(page.Items), err)
		}
	})
	t.Run("한 번 읽어 101건이 차면 더 읽지 않는다", func(t *testing.T) {
		e.repo.pages, e.repo.queries = [][]app.ScheduleListItem{lsFilled(t, e.me, e.def, 101)}, nil
		page, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{From: lsStr("2027-03-01"), To: lsStr("2027-03-07")})
		if err != nil || len(e.repo.queries) != 1 || len(page.Items) != 100 || page.NextCursor == "" {
			t.Errorf("조회 %d회, %d건, 커서 %q, err = %v", len(e.repo.queries), len(page.Items), page.NextCursor, err)
		}
	})
	t.Run("끝까지 읽어도 100건을 못 채우면 다음 쪽이 없다", func(t *testing.T) {
		e.repo.pages, e.repo.queries = [][]app.ScheduleListItem{page1[:101], nil}, nil
		page, err := e.svc.ListSchedules(ctx, e.me, app.ScheduleListRequest{From: lsStr("2027-03-01"), To: lsStr("2027-03-07")})
		if err != nil || len(e.repo.queries) != 2 || len(page.Items) != 1 || page.NextCursor != "" {
			t.Errorf("조회 %d회, %d건, err = %v", len(e.repo.queries), len(page.Items), err)
		}
	})
}

func TestListSchedules_BR40_BR48_SharedItemsAreReadOnlyWithOwnerAndNoCategoryInitial(t *testing.T) {
	e := newLsEnv(t, zoneNY, utc(2027, 1, 11, 13, 0))
	longName := strings.Repeat("가", 25)
	e.rebuild(lsScopes{scopes: []api.SharedScope{
		{SharerID: e.b, SharerName: "김민호", CategoryIDs: []uuid.UUID{e.bWork}},
		{SharerID: e.c, SharerName: longName, CategoryIDs: []uuid.UUID{e.cWrk}},
	}})
	mine := lsItem(t, e.me, e.work, "내 회의", zoneNY, lsTimed("2027-01-13", "09:00", "2027-01-13", "10:00"), nil, "NOT_STARTED")
	seoul := lsItem(t, e.b, e.bWork, "서울 회의", zoneSeoul, lsTimed("2027-01-13", "15:00", "2027-01-13", "16:00"), nil, "NOT_STARTED")
	trip := lsItem(t, e.b, e.bWork, "부산 출장", zoneSeoul, domain.PeriodInput{StartDate: "2027-01-12", EndDate: "2027-01-14"}, nil, "IN_PROGRESS")
	weekly := lsItem(t, e.c, e.cWrk, "주간", zoneSeoul, lsTimed("2027-01-06", "10:00", "2027-01-06", "10:30"), &domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"WED"}, EndType: "NONE"}, "IN_PROGRESS")
	e.repo.pages = [][]app.ScheduleListItem{{mine, seoul, trip, weekly}}

	page, err := e.svc.ListSchedules(context.Background(), e.me, app.ScheduleListRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 4 || page.TimeZone != zoneNY || page.AsOf != "2027-01-11T08:00:00-05:00" {
		t.Fatalf("page = %+v", page)
	}
	m, s, a, w := page.Items[0], page.Items[1], page.Items[2], page.Items[3]
	if m.Access != "OWNER" || m.Owner != nil || m.Category.Name != "업무" || m.Category.Initial != "업" || m.Category.ID != e.work ||
		sv(m.Period.Start) != "2027-01-13T09:00:00-05:00" || m.Memo != nil || m.Occurrence != nil || m.Recurrence != nil {
		t.Errorf("내 일정 = %+v", m)
	}
	// 공유받은 일정: 시각은 보는 회원(뉴욕) 시간대로, 종일은 날짜 그대로(BR-05).
	if s.Access != "SHARED_READ_ONLY" || s.Owner == nil || s.Owner.DisplayName != "김민호" || s.Owner.Initial != "김" ||
		s.Category.Name != "업무" || s.Category.Initial != "" || sv(s.Period.Start) != "2027-01-13T01:00:00-05:00" || sv(s.Period.End) != "2027-01-13T02:00:00-05:00" {
		t.Errorf("공유받은 시각 일정 = %+v", s)
	}
	if !a.Period.AllDay || sv(a.Period.StartDate) != "2027-01-12" || sv(a.Period.EndDate) != "2027-01-14" || a.Period.Start != nil || a.ProgressStatus != "IN_PROGRESS" {
		t.Errorf("공유받은 종일 일정 = %+v", a)
	}
	if w.Owner == nil || w.Owner.Initial != "가" || w.Recurrence == nil || w.Recurrence.Frequency != "WEEKLY" || !slices.Equal(w.Recurrence.Weekdays, []string{"WED"}) ||
		sv(w.Period.Start) != "2027-01-05T20:00:00-05:00" {
		t.Errorf("공유받은 반복 일정 = %+v / %+v", w, w.Owner)
	}

	t.Run("탈퇴해 이름이 비면 첫 글자도 비어 있다", func(t *testing.T) {
		e.rebuild(lsScopes{scopes: []api.SharedScope{{SharerID: e.b, SharerName: "", CategoryIDs: []uuid.UUID{e.bWork}}}})
		e.repo.pages, e.repo.queries = [][]app.ScheduleListItem{{seoul}}, nil
		page, err := e.svc.ListSchedules(context.Background(), e.me, app.ScheduleListRequest{})
		if err != nil || page.Items[0].Owner == nil || page.Items[0].Owner.Initial != "" {
			t.Errorf("owner = %+v, err = %v", page.Items[0].Owner, err)
		}
	})
}

func TestListSchedules_Ports_ErrorsAreWrappedAndReturned(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name string
		mut  func(e *lsEnv)
	}{
		{"시간대 이름", func(e *lsEnv) { e.owners.tzErr = boom }},
		{"시간대 위치", func(e *lsEnv) { e.owners.locErr = boom }},
		{"내 카테고리 선택지", func(e *lsEnv) { e.repo.ownErr = boom }},
		{"공유 범위", func(e *lsEnv) { e.rebuild(lsScopes{err: boom}) }},
		{"공유 카테고리 선택지", func(e *lsEnv) { e.repo.sharedErr = boom }},
		{"목록 조회", func(e *lsEnv) { e.repo.listErr = boom }},
		{"트랜잭션", func(e *lsEnv) { e.tx.err = boom }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newLsEnv(t, zoneSeoul, regNow)
			c.mut(e)
			if _, err := e.svc.ListSchedules(context.Background(), e.me, app.ScheduleListRequest{}); !errors.Is(err, boom) {
				t.Errorf("err = %v, want boom", err)
			}
		})
	}
}

func lsLoc(t *testing.T, zone string) *time.Location {
	t.Helper()
	loc, err := localtime.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}
