// 일정 목록(EP-40, BE-30) HTTP 시험. 실제 ScheduleService와 메모리 저장소를 쓰고 인증은 가짜 Authenticator로 회원 ID를 넣는다.
// 기대 동작은 API 설계 EP-40, 2.5절, 2.6절, 7장, BR-40, BR-48, Q-205, Q-216, NFR-24, PRD AC-39, AC-93에서 옮겼다.
// 시간대는 이름으로 읽는다.
package http_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
	schedulehttp "tcalendar/backend/internal/schedule/adapter/http"
	"tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// lhRepo는 목록이 쓰는 저장소 메서드만 구현한다. List는 호출마다 rows를 그대로 돌려준다.
type lhRepo struct {
	app.Schedules
	own, shared []app.CategoryOption
	rows        []app.ScheduleListItem
	queries     []app.ScheduleListQuery
}

func (r *lhRepo) OwnerCategoryOptions(context.Context, uuid.UUID) ([]app.CategoryOption, error) {
	return r.own, nil
}

func (r *lhRepo) CategoryOptionsByIDs(context.Context, []uuid.UUID) ([]app.CategoryOption, error) {
	return r.shared, nil
}

func (r *lhRepo) List(_ context.Context, q app.ScheduleListQuery) ([]app.ScheduleListItem, error) {
	r.queries = append(r.queries, q)
	return r.rows, nil
}

type lhScopes struct{ scopes []api.SharedScope }

func (s lhScopes) ActiveScopes(context.Context, uuid.UUID) ([]api.SharedScope, error) {
	return s.scopes, nil
}

type lhFixture struct {
	h    http.Handler
	repo *lhRepo
	def  uuid.UUID
	bCat uuid.UUID
	bob  uuid.UUID
}

func lhItem(t *testing.T, owner, cat uuid.UUID, title, zone string, in domain.PeriodInput, rec *domain.RecurrenceInput, status string) app.ScheduleListItem {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	v, err := domain.ValidateScheduleInput(domain.ScheduleInput{Title: title, CategoryID: cat, Period: in, Recurrence: rec}, loc, domain.ValidateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	s := domain.NewSchedule(uuid.NewV7(), owner, v, t0)
	s.Derived = domain.ComputeDerived(s.Period, s.Recurrence, loc, nil)
	it := app.ScheduleListItem{Schedule: s, ProgressStatus: status}
	if s.Period.AllDay {
		it.SortStart = localtime.StartOfDay(s.Period.StartDate, loc)
		return it
	}
	it.SortStart = s.Period.StartAt
	if rec == nil {
		end := s.Period.EndAt
		it.SortEnd = &end
	}
	return it
}

func newLhFixture(t *testing.T, zone string, withKey bool) *lhFixture {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	f := &lhFixture{repo: &lhRepo{}, def: uuid.NewV7(), bCat: uuid.NewV7(), bob: bobID}
	f.repo.own = []app.CategoryOption{{ID: f.def, OwnerID: aliceID, Name: "기본", IsDefault: true}}
	f.repo.shared = []app.CategoryOption{{ID: f.bCat, OwnerID: bobID, Name: "출장"}}
	deps := app.SchedulesDeps{
		Tx: direct{}, Schedules: f.repo, Owners: schOwners{loc: loc}, Clock: clock.NewFixed(t0),
		ShareScopes: lhScopes{scopes: []api.SharedScope{{SharerID: bobID, SharerName: "김민호", CategoryIDs: []uuid.UUID{f.bCat}}}},
	}
	if withKey {
		deps.CursorKey = app.DeriveCursorKey("http-test-secret")
	}
	var n atomic.Int64
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: clock.NewFixed(t0), PublicOrigin: publicOrigin,
		Authenticator: fakeAuth{"Bearer alice": aliceID, "Bearer bob": bobID},
		NewRequestID:  func() string { return fmt.Sprintf("rid-%d", n.Add(1)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	schedulehttp.NewScheduleHandler(app.NewSchedules(deps)).Register(srv.Protected)
	f.h = srv.Handler
	return f
}

func (f *lhFixture) get(query string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/schedules"+query, nil)
	r.Header.Set("Authorization", "Bearer alice")
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i+1] == "" {
			r.Header.Del(hdr[i])
		} else {
			r.Header.Set(hdr[i], hdr[i+1])
		}
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

func TestScheduleHTTP_EP40_Q216_BR48_ShapeOfItemsAndMeta(t *testing.T) {
	f := newLhFixture(t, "America/New_York", true)
	mine := lhItem(t, aliceID, f.def, "주간 1:1", "America/New_York", domain.PeriodInput{StartDate: "2027-03-03", StartTime: "10:00", EndDate: "2027-03-03", EndTime: "10:30"},
		&domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"WED"}, EndType: "NONE"}, "IN_PROGRESS")
	trip := lhItem(t, bobID, f.bCat, "부산 출장", "Asia/Seoul", domain.PeriodInput{StartDate: "2027-03-12", EndDate: "2027-03-14"}, nil, "NOT_STARTED")
	call := lhItem(t, bobID, f.bCat, "화상 회의", "Asia/Seoul", domain.PeriodInput{StartDate: "2027-03-13", StartTime: "15:00", EndDate: "2027-03-13", EndTime: "16:00"}, nil, "NOT_STARTED")
	f.repo.rows = []app.ScheduleListItem{mine, trip, call}
	stranger := uuid.NewV7().String()

	w := f.get("?sharer=me&sharer=" + stranger + "&category=" + f.def.String() + "&status=IN_PROGRESS&status=NOT_STARTED&sort=endAsc&from=2027-03-01&to=2027-03-31")
	if w.Code != http.StatusOK || w.Header().Get("X-Request-Id") == "" {
		t.Fatalf("status = %d, X-Request-Id = %q (%s)", w.Code, w.Header().Get("X-Request-Id"), w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	body := decode(t, w)
	items, _ := body["items"].([]any)
	if len(items) != 3 || body["nextCursor"] != nil {
		t.Fatalf("items = %d, nextCursor = %v", len(items), body["nextCursor"])
	}
	first, _ := items[0].(map[string]any)
	if first["id"] != mine.Schedule.ID.String() || first["access"] != "OWNER" || first["owner"] != nil ||
		nested(first, "category", "initial") != "기" || nested(first, "recurrence", "frequency") != "WEEKLY" ||
		nested(first, "period", "start") != "2027-03-03T10:00:00-05:00" || first["progressStatus"] != "IN_PROGRESS" {
		t.Errorf("내 반복 일정 = %v", first)
	}
	if _, has := first["memo"]; has {
		t.Error("ScheduleSummary에는 memo가 없다")
	}
	allDay, _ := items[1].(map[string]any)
	if allDay["access"] != "SHARED_READ_ONLY" || nested(allDay, "owner", "displayName") != "김민호" || nested(allDay, "owner", "initial") != "김" ||
		nested(allDay, "category", "initial") != nil || nested(allDay, "category", "name") != "출장" ||
		nested(allDay, "period", "allDay") != true || nested(allDay, "period", "startDate") != "2027-03-12" || nested(allDay, "period", "start") != nil ||
		allDay["recurrence"] != nil {
		t.Errorf("공유받은 종일 일정 = %v", allDay)
	}
	timed, _ := items[2].(map[string]any)
	if nested(timed, "period", "start") != "2027-03-13T01:00:00-05:00" || nested(timed, "period", "end") != "2027-03-13T02:00:00-05:00" {
		t.Errorf("공유받은 시각 일정은 보는 회원 시간대다: %v", timed)
	}

	meta, _ := body["meta"].(map[string]any)
	if meta["timeZone"] != "America/New_York" || meta["sort"] != "endAsc" || meta["asOf"] != "2027-03-01T04:00:00-05:00" {
		t.Errorf("meta = %v", meta)
	}
	ig, _ := meta["ignoredFilters"].(map[string]any)
	if got, _ := ig["sharer"].([]any); len(got) != 1 || got[0] != stranger {
		t.Errorf("ignoredFilters.sharer = %v", ig["sharer"])
	}
	if got, ok := ig["category"].([]any); !ok || len(got) != 0 {
		t.Errorf("ignoredFilters.category = %v (빈 배열이어야 한다)", ig["category"])
	}

	// 쿼리 파라미터가 서비스 조건으로 간다.
	q := f.repo.queries[0]
	if q.Sort != app.SortEndAsc || !slices.Equal(q.Statuses, []string{"IN_PROGRESS", "NOT_STARTED"}) || !slices.Equal(q.CategoryIDs, []uuid.UUID{f.def}) ||
		q.Period == nil || q.Period.StartDate.String() != "2027-03-01" || q.Period.EndDate.String() != "2027-03-31" {
		t.Errorf("query = %+v", q)
	}
}

func TestScheduleHTTP_EP40_EmptyListHasEmptyArraysNotNull(t *testing.T) {
	f := newLhFixture(t, "Asia/Seoul", true)
	w := f.get("")
	body := decode(t, w)
	items, ok := body["items"].([]any)
	meta, _ := body["meta"].(map[string]any)
	ig, _ := meta["ignoredFilters"].(map[string]any)
	if w.Code != http.StatusOK || !ok || len(items) != 0 || body["nextCursor"] != nil || meta["sort"] != "startAsc" ||
		ig["sharer"] == nil || ig["category"] == nil {
		t.Errorf("body = %s", w.Body.String())
	}
}

func TestScheduleHTTP_EP40_AC93_Q205_NextCursorRoundTripAndInvalidCursorIs400(t *testing.T) {
	f := newLhFixture(t, "Asia/Seoul", true)
	for i := range 101 {
		f.repo.rows = append(f.repo.rows, lhItem(t, aliceID, f.def, fmt.Sprintf("일정 %03d", i), "Asia/Seoul",
			domain.PeriodInput{StartDate: "2027-03-02", StartTime: "10:00", EndDate: "2027-03-02", EndTime: "11:00"}, nil, "NOT_STARTED"))
	}
	first := decode(t, f.get("?sort=startDesc&status=NOT_STARTED"))
	cursor, _ := first["nextCursor"].(string)
	if items, _ := first["items"].([]any); len(items) != 100 || cursor == "" {
		t.Fatalf("첫 쪽 items = %d, nextCursor = %q", len(items), cursor)
	}

	f.repo.rows = f.repo.rows[100:]
	w := f.get("?sort=startDesc&status=NOT_STARTED&cursor=" + url.QueryEscape(cursor))
	second := decode(t, w)
	if items, _ := second["items"].([]any); w.Code != http.StatusOK || len(items) != 1 || second["nextCursor"] != nil {
		t.Errorf("둘째 쪽 = %s", w.Body.String())
	}

	for name, query := range map[string]string{
		"정렬이 다름":    "?sort=startAsc&status=NOT_STARTED&cursor=" + url.QueryEscape(cursor),
		"필터가 다름":    "?sort=startDesc&cursor=" + url.QueryEscape(cursor),
		"손상":        "?sort=startDesc&status=NOT_STARTED&cursor=" + url.QueryEscape(cursor+"x"),
		"쓰레기":       "?cursor=%00%ff",
		"빈 커서는 첫 쪽": "",
	} {
		w := f.get(query)
		if name == "빈 커서는 첫 쪽" {
			if w.Code != http.StatusOK {
				t.Errorf("%s: status = %d", name, w.Code)
			}
			continue
		}
		p := problem(t, w, http.StatusBadRequest, "INVALID_CURSOR")
		if p.Instance == "" || p.RequestID == "" {
			t.Errorf("%s: problem = %+v", name, p)
		}
	}
}

func TestScheduleHTTP_EP40_FormatErrorsAre422ValidationFailedWithFieldCodes(t *testing.T) {
	f := newLhFixture(t, "Asia/Seoul", true)
	cases := []struct {
		query string
		want  map[string]string
	}{
		{"?sort=newest", map[string]string{"sort": "FORMAT_INVALID"}},
		{"?status=DONE", map[string]string{"status": "FORMAT_INVALID"}},
		{"?category=abc", map[string]string{"category": "FORMAT_INVALID"}},
		{"?sharer=abc", map[string]string{"sharer": "FORMAT_INVALID"}},
		{"?from=2027-03-01", map[string]string{"to": "QUERY_PERIOD_INVALID"}},
		{"?to=2027-03-01", map[string]string{"from": "QUERY_PERIOD_INVALID"}},
		{"?from=2027-03-08&to=2027-03-07", map[string]string{"to": "QUERY_PERIOD_INVALID"}},
		{"?from=&to=2027-03-07", map[string]string{"from": "FORMAT_INVALID"}},
		{"?from=2027-02-30&to=2027-03-07", map[string]string{"from": "FORMAT_INVALID"}},
		{"?sort=x&status=y", map[string]string{"sort": "FORMAT_INVALID", "status": "FORMAT_INVALID"}},
	}
	for _, c := range cases {
		t.Run(c.query, func(t *testing.T) {
			p := problem(t, f.get(c.query), http.StatusUnprocessableEntity, "VALIDATION_FAILED")
			got := map[string]string{}
			for _, e := range p.Errors {
				got[e.Field] = e.Code
			}
			if len(got) != len(c.want) {
				t.Fatalf("errors = %v, want %v", got, c.want)
			}
			for field, code := range c.want {
				if got[field] != code {
					t.Errorf("%s = %q, want %q", field, got[field], code)
				}
			}
		})
	}
	if len(f.repo.queries) != 0 {
		t.Error("검증 실패가 저장소를 불렀다")
	}
}

func TestScheduleHTTP_EP40_NFR24_RequiresAuthentication(t *testing.T) {
	f := newLhFixture(t, "Asia/Seoul", true)
	problem(t, f.get("", "Authorization", ""), http.StatusUnauthorized, "UNAUTHENTICATED")
	problem(t, f.get("", "Authorization", "Bearer nobody"), http.StatusUnauthorized, "UNAUTHENTICATED")

	// 인증 미들웨어 없이 조립하면(조립 오류) 핸들러가 401로 닫는다.
	svc := app.NewSchedules(app.SchedulesDeps{Tx: direct{}, Clock: clock.NewFixed(t0)})
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: clock.NewFixed(t0), PublicOrigin: publicOrigin,
		Authenticator: fakeAuth{}, NewRequestID: func() string { return "rid" },
	})
	if err != nil {
		t.Fatal(err)
	}
	schedulehttp.NewScheduleHandler(svc).Register(srv.Public)
	w := httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/schedules", nil))
	problem(t, w, http.StatusUnauthorized, "UNAUTHENTICATED")
}

func TestScheduleHTTP_EP40_Q205_MissingCursorKeyIs500NotAnUnsignedCursor(t *testing.T) {
	f := newLhFixture(t, "Asia/Seoul", false)
	for i := range 101 {
		f.repo.rows = append(f.repo.rows, lhItem(t, aliceID, f.def, fmt.Sprintf("일정 %03d", i), "Asia/Seoul",
			domain.PeriodInput{StartDate: "2027-03-02", StartTime: "10:00", EndDate: "2027-03-02", EndTime: "11:00"}, nil, "NOT_STARTED"))
	}
	w := f.get("")
	problem(t, w, http.StatusInternalServerError, "INTERNAL_ERROR")
}

func TestScheduleHTTP_EP40_RouteDoesNotShadowDetail(t *testing.T) {
	// GET /schedules(목록)와 GET /schedules/:scheduleId(상세)가 함께 있어도 목록이 상세로 가지 않는다.
	f := newLhFixture(t, "Asia/Seoul", true)
	if w := f.get(""); w.Code != http.StatusOK {
		t.Errorf("목록 status = %d", w.Code)
	}
	r := httptest.NewRequest(http.MethodGet, "/api/v1/schedules/not-a-uuid", nil)
	r.Header.Set("Authorization", "Bearer alice")
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	problem(t, w, http.StatusBadRequest, "MALFORMED_REQUEST")
}
