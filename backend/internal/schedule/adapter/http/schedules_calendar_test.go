// 캘린더 회차 조회와 필터 선택지(EP-50, EP-51, BE-31) HTTP 시험. 실제 ScheduleService와 가짜 저장소를 쓰고 인증은 가짜
// Authenticator로 회원 ID를 넣는다. 기대 동작은 API 설계 EP-50, EP-51, 2.6절, 6장, 7장, BR-17, BR-40, BR-48, Q-216, Q-220,
// NFR-24, PRD AC-47, AC-81에서 옮겼다. 시간대는 이름으로 읽는다.
package http_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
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

type chRepo struct {
	lhRepo
	cands []domain.Schedule
	calls []app.CalendarQuery
}

func (r *chRepo) CalendarCandidates(_ context.Context, q app.CalendarQuery) ([]domain.Schedule, error) {
	r.calls = append(r.calls, q)
	return r.cands, nil
}

type chComps struct {
	app.Completions
	rows []app.Completion
}

func (c *chComps) ListForCalendar(context.Context, app.CalendarCompletionQuery) ([]app.Completion, error) {
	return c.rows, nil
}

type chFixture struct {
	h     http.Handler
	repo  *chRepo
	comps *chComps
	def   uuid.UUID
	bCat  uuid.UUID
}

func chSchedule(t *testing.T, owner, cat uuid.UUID, title, zone string, in domain.PeriodInput, rec *domain.RecurrenceInput) domain.Schedule {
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
	return s
}

// newChFixture는 시계 t0(2027-03-01 09:00 UTC)이고 보는 회원 alice, 공유자 bob(김민호)인 환경이다.
func newChFixture(t *testing.T, zone string) *chFixture {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	f := &chFixture{repo: &chRepo{}, comps: &chComps{}, def: uuid.NewV7(), bCat: uuid.NewV7()}
	f.repo.own = []app.CategoryOption{{ID: f.def, OwnerID: aliceID, Name: "기본", IsDefault: true}}
	f.repo.shared = []app.CategoryOption{{ID: f.bCat, OwnerID: bobID, Name: "출장"}}
	deps := app.SchedulesDeps{
		Tx: direct{}, Schedules: f.repo, Completions: f.comps, Owners: schOwners{loc: loc}, Clock: clock.NewFixed(t0),
		ShareScopes: lhScopes{scopes: []api.SharedScope{{SharerID: bobID, SharerName: "김민호", CategoryIDs: []uuid.UUID{f.bCat}}}},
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

func (f *chFixture) get(path string, auth ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/v1"+path, nil)
	if len(auth) == 0 {
		auth = []string{"Bearer alice"}
	}
	if auth[0] != "" {
		r.Header.Set("Authorization", auth[0])
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

func TestScheduleHTTP_EP50_AC47_AC81_ShapeOfOccurrences(t *testing.T) {
	daily := &domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}
	f := newChFixture(t, "Asia/Seoul")
	// 시계 t0 = 서울 2027-03-01 18:00. 03-01 09:00 회차는 완료, 03-02부터 시작 전.
	rec := chSchedule(t, aliceID, f.def, "비타민 먹기", "Asia/Seoul", domain.PeriodInput{StartDate: "2027-03-01", StartTime: "09:00", EndDate: "2027-03-01", EndTime: "10:00"}, daily)
	trip := chSchedule(t, bobID, f.bCat, "부산 출장", "Asia/Seoul", domain.PeriodInput{StartDate: "2027-03-02", EndDate: "2027-03-03"}, nil)
	f.repo.cands = []domain.Schedule{trip, rec}
	f.comps.rows = []app.Completion{{ScheduleID: rec.ID, OccurrenceDate: mustDate(t, "2027-03-01")}}

	w := f.get("/calendar/occurrences?from=2027-03-01&to=2027-03-03&sharer=me&sharer=" + bobID.String() + "&status=COMPLETED&status=NOT_STARTED&status=OVERDUE&category=" + uuid.NewV7().String())
	if w.Code != http.StatusOK || w.Header().Get("X-Request-Id") == "" || w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("status = %d, headers = %v (%s)", w.Code, w.Header(), w.Body.String())
	}
	body := decode(t, w)
	if _, has := body["nextCursor"]; has {
		t.Error("캘린더는 나누지 않으므로 nextCursor가 없다")
	}
	items, _ := body["items"].([]any)
	if len(items) != 4 {
		t.Fatalf("items = %d, want 4 (비타민 03-01·02·03 + 출장 1건): %s", len(items), w.Body.String())
	}
	first, _ := items[0].(map[string]any)
	if first["scheduleId"] != rec.ID.String() || first["occurrenceStartDate"] != "2027-03-01" || first["recurring"] != true ||
		first["completed"] != true || first["progressStatus"] != "COMPLETED" || first["access"] != "OWNER" || first["owner"] != nil ||
		nested(first, "category", "initial") != "기" || nested(first, "period", "start") != "2027-03-01T09:00:00+09:00" {
		t.Errorf("완료 회차 = %v", first)
	}
	// 시작 오름차순: 03-01 회차, 03-02 00:00 종일 출장, 03-02 09:00 회차, 03-03 회차.
	shared, _ := items[1].(map[string]any)
	second, _ := items[2].(map[string]any)
	if second["occurrenceStartDate"] != "2027-03-02" || second["completed"] != false || second["progressStatus"] != "NOT_STARTED" {
		t.Errorf("다음 회차 = %v", second)
	}
	if shared["access"] != "SHARED_READ_ONLY" || shared["recurring"] != false || shared["occurrenceStartDate"] != nil ||
		nested(shared, "owner", "displayName") != "김민호" || nested(shared, "owner", "initial") != "김" ||
		nested(shared, "category", "initial") != nil || nested(shared, "category", "name") != "출장" ||
		nested(shared, "period", "allDay") != true || nested(shared, "period", "startDate") != "2027-03-02" || nested(shared, "period", "start") != nil {
		t.Errorf("공유받은 종일 일정 = %v", shared)
	}

	meta, _ := body["meta"].(map[string]any)
	if meta["timeZone"] != "Asia/Seoul" || meta["from"] != "2027-03-01" || meta["to"] != "2027-03-03" || meta["asOf"] != "2027-03-01T18:00:00+09:00" {
		t.Errorf("meta = %v", meta)
	}
	if _, has := meta["sort"]; has {
		t.Error("캘린더 meta에는 sort가 없다")
	}
	ig, _ := meta["ignoredFilters"].(map[string]any)
	if got, ok := ig["sharer"].([]any); !ok || len(got) != 0 {
		t.Errorf("ignoredFilters.sharer = %v (빈 배열이어야 한다)", ig["sharer"])
	}
	if got, _ := ig["category"].([]any); len(got) != 1 {
		t.Errorf("ignoredFilters.category = %v", ig["category"])
	}

	// 쿼리 파라미터가 서비스 조건으로 간다. 권한 범위는 내 기본 카테고리와 공유받은 카테고리다.
	q := f.repo.calls[0]
	if q.Period.StartDate.String() != "2027-03-01" || q.Period.EndDate.String() != "2027-03-03" || len(q.CategoryIDs) != 2 ||
		!slices.Contains(q.CategoryIDs, f.def) || !slices.Contains(q.CategoryIDs, f.bCat) {
		t.Errorf("query = %+v", q)
	}
}

func TestScheduleHTTP_EP50_Q220_ValidationErrorsAre422FieldErrors(t *testing.T) {
	f := newChFixture(t, "Asia/Seoul")
	cases := []struct {
		query string
		want  map[string]string
	}{
		{"", map[string]string{"from": "REQUIRED", "to": "REQUIRED"}},
		{"?from=2027-03-01", map[string]string{"to": "REQUIRED"}},
		{"?to=2027-03-01", map[string]string{"from": "REQUIRED"}},
		{"?from=2027-02-28&to=2027-04-11", map[string]string{"to": "QUERY_PERIOD_TOO_LONG"}},
		{"?from=2027-03-08&to=2027-03-07", map[string]string{"to": "QUERY_PERIOD_INVALID"}},
		{"?from=2027-02-30&to=2027-03-07", map[string]string{"from": "FORMAT_INVALID"}},
		{"?from=2027-03-01&to=2027-03-07&status=DONE&sharer=x&category=y", map[string]string{"status": "FORMAT_INVALID", "sharer": "FORMAT_INVALID", "category": "FORMAT_INVALID"}},
	}
	for _, c := range cases {
		t.Run(c.query, func(t *testing.T) {
			p := problem(t, f.get("/calendar/occurrences"+c.query), http.StatusUnprocessableEntity, "VALIDATION_FAILED")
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
	if len(f.repo.calls) != 0 {
		t.Error("검증 실패가 저장소를 불렀다")
	}
	if w := f.get("/calendar/occurrences?from=2027-02-28&to=2027-04-10"); w.Code != http.StatusOK {
		t.Errorf("42일 status = %d", w.Code)
	}
}

func TestScheduleHTTP_EP51_BR49_ShapeOfFilterChoices(t *testing.T) {
	f := newChFixture(t, "Asia/Seoul")
	w := f.get("/schedule-filters")
	if w.Code != http.StatusOK || w.Header().Get("X-Request-Id") == "" {
		t.Fatalf("status = %d (%s)", w.Code, w.Body.String())
	}
	body := decode(t, w)
	sharers, _ := body["sharers"].([]any)
	cats, _ := body["categories"].([]any)
	if len(sharers) != 2 || len(cats) != 2 {
		t.Fatalf("sharers = %d, categories = %d: %s", len(sharers), len(cats), w.Body.String())
	}
	me, _ := sharers[0].(map[string]any)
	bob, _ := sharers[1].(map[string]any)
	if me["value"] != "me" || me["displayName"] != nil || bob["value"] != bobID.String() || bob["displayName"] != "김민호" {
		t.Errorf("sharers = %v", sharers)
	}
	own, _ := cats[0].(map[string]any)
	sh, _ := cats[1].(map[string]any)
	if own["id"] != f.def.String() || own["name"] != "기본" || own["owner"] != nil ||
		sh["id"] != f.bCat.String() || sh["name"] != "출장" || nested(sh, "owner", "displayName") != "김민호" {
		t.Errorf("categories = %v", cats)
	}
	if _, has := body["statuses"]; has {
		t.Error("진행 상태 선택지는 주지 않는다")
	}
}

func TestScheduleHTTP_EP50_EP51_NFR24_RequireAuthentication(t *testing.T) {
	f := newChFixture(t, "Asia/Seoul")
	for _, path := range []string{"/calendar/occurrences?from=2027-03-01&to=2027-03-07", "/schedule-filters"} {
		problem(t, f.get(path, ""), http.StatusUnauthorized, "UNAUTHENTICATED")
		problem(t, f.get(path, "Bearer nobody"), http.StatusUnauthorized, "UNAUTHENTICATED")
	}
}

func mustDate(t *testing.T, s string) localtime.Date {
	t.Helper()
	d, err := localtime.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
