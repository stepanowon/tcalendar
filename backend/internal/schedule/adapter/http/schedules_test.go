// 일정 등록(EP-41)과 등록 검증 전용(EP-42, BE-26) HTTP 시험. 실제 ScheduleService와 메모리 저장소를 쓰고
// 인증은 가짜 Authenticator로 회원 ID를 넣는다. 기대 동작은 API 설계 4.5절, 6.5절, BR-11, BR-12, BR-21, BR-22, BR-28, BR-61,
// Q-94, Q-112, Q-206, Q-215, NFR-24, PRD AC-18, AC-19, AC-87, AC-88에서 옮겼다. 시간대는 이름으로 읽는다.
package http_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
	schedulehttp "tcalendar/backend/internal/schedule/adapter/http"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
)

type schOwners struct{ loc *time.Location }

func (o schOwners) TimeZone(context.Context, uuid.UUID) (string, error) { return o.loc.String(), nil }

func (o schOwners) Location(context.Context, uuid.UUID) (*time.Location, error) { return o.loc, nil }

func (schOwners) DisplayNames(context.Context, []uuid.UUID) (map[uuid.UUID]app.MemberName, error) {
	return nil, nil
}

type schCats struct {
	app.Categories
	rows []domain.Category
}

func (c *schCats) DefaultByOwner(_ context.Context, owner uuid.UUID) (domain.Category, error) {
	for _, r := range c.rows {
		if r.OwnerID == owner && r.IsDefault {
			return r, nil
		}
	}
	return domain.Category{}, app.ErrNotFound
}

func (c *schCats) ByID(_ context.Context, owner, id uuid.UUID) (domain.Category, error) {
	for _, r := range c.rows {
		if r.OwnerID == owner && r.ID == id {
			return r, nil
		}
	}
	return domain.Category{}, app.ErrNotFound
}

func (c *schCats) LockShared(ctx context.Context, owner uuid.UUID, ids []uuid.UUID) ([]domain.Category, error) {
	cat, err := c.ByID(ctx, owner, ids[0])
	if err != nil {
		return nil, nil
	}
	return []domain.Category{cat}, nil
}

type schRepo struct {
	app.Schedules
	created []domain.Schedule
}

func (r *schRepo) Create(_ context.Context, s domain.Schedule) (domain.Schedule, error) {
	r.created = append(r.created, s)
	return s, nil
}

type schFixture struct {
	h     http.Handler
	repo  *schRepo
	def   domain.Category // alice의 기본
	work  domain.Category // alice의 Work
	other domain.Category // bob의 카테고리
}

func schCat(t *testing.T, owner uuid.UUID, name string, isDefault bool) domain.Category {
	t.Helper()
	return domain.Category{ID: uuid.NewV7(), OwnerID: owner, Name: mustName(t, name), IsDefault: isDefault, CreatedAt: t0, UpdatedAt: t0}
}

func mustName(t *testing.T, s string) domain.CategoryName {
	t.Helper()
	n, err := domain.NewCategoryName(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func newSchFixture(t *testing.T, zone string) *schFixture {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	f := &schFixture{repo: &schRepo{}}
	f.def = schCat(t, aliceID, "기본", true)
	f.work = schCat(t, aliceID, "Work", false)
	f.other = schCat(t, bobID, "Theirs", false)
	svc := app.NewSchedules(app.SchedulesDeps{
		Tx: direct{}, Schedules: f.repo, Categories: &schCats{rows: []domain.Category{f.def, f.work, f.other}},
		Owners: schOwners{loc: loc}, Clock: clock.NewFixed(t0),
	})
	var n atomic.Int64
	srv, err := httpx.NewServer(httpx.Options{
		Logger:        slog.New(slog.DiscardHandler),
		Clock:         clock.NewFixed(t0),
		PublicOrigin:  publicOrigin,
		Authenticator: fakeAuth{"Bearer alice": aliceID, "Bearer bob": bobID},
		NewRequestID:  func() string { return fmt.Sprintf("rid-%d", n.Add(1)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	schedulehttp.NewScheduleHandler(svc).Register(srv.Protected)
	f.h = srv.Handler
	return f
}

// post는 alice의 변경 요청을 보낸다. hdr는 이름, 값 쌍이며 값이 ""이면 헤더를 뺀다.
func (f *schFixture) post(path, body string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer alice")
	r.Header.Set("Origin", publicOrigin)
	r.Header.Set("X-TCalendar-CSRF", "1")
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

// scheduleJSON은 ScheduleInput 요청 본문을 만든다. extra는 `"categoryId": "..."` 같은 추가 최상위 필드다.
func scheduleJSON(title, memo, period, recurrence string, extra ...string) string {
	parts := []string{`"title": ` + jsonStr(title), `"period": ` + period}
	if memo != "null" {
		parts = append(parts, `"memo": `+jsonStr(memo))
	} else {
		parts = append(parts, `"memo": null`)
	}
	if recurrence != "" {
		parts = append(parts, `"recurrence": `+recurrence)
	}
	parts = append(parts, extra...)
	return "{" + strings.Join(parts, ",") + "}"
}

func jsonStr(s string) string { return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"` }

func periodJSON(sd, st, ed, et string) string {
	q := func(s string) string {
		if s == "" {
			return "null"
		}
		return `"` + s + `"`
	}
	return fmt.Sprintf(`{"startDate":"%s","startTime":%s,"endDate":"%s","endTime":%s}`, sd, q(st), ed, q(et))
}

const dailyNone = `{"frequency":"DAILY","weekdays":[],"end":{"type":"NONE","untilDate":null}}`

func nested(m map[string]any, keys ...string) any {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = mm[k]
	}
	return cur
}

func TestScheduleHTTP_EP41_AC18_BR11_BR21_CreatedInDefaultCategoryWithLocation(t *testing.T) {
	f := newSchFixture(t, "Asia/Seoul")
	title, memo := strings.Repeat("가", 100), strings.Repeat("나", 1000)
	w := f.post("/api/v1/schedules", scheduleJSON(title, memo, periodJSON("2027-03-02", "10:00", "2027-03-02", "11:00"), ""))
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d (%s)", w.Code, w.Body.String())
	}
	body := decode(t, w)
	id, _ := body["id"].(string)
	if loc := w.Header().Get("Location"); id == "" || loc != "/api/v1/schedules/"+id {
		t.Errorf("Location = %q, id = %q", loc, id)
	}
	if len(f.repo.created) != 1 || f.repo.created[0].CategoryID != f.def.ID || f.repo.created[0].OwnerID != aliceID {
		t.Fatalf("저장 = %+v", f.repo.created)
	}
	if nested(body, "category", "id") != f.def.ID.String() || nested(body, "category", "name") != "기본" || nested(body, "category", "initial") != "기" {
		t.Errorf("category = %v", body["category"])
	}
	for field, want := range map[string]any{
		"access": "OWNER", "owner": nil, "recurrence": nil, "occurrence": nil, "completed": false, "progressStatus": "NOT_STARTED",
	} {
		if got, ok := body[field]; !ok || got != want {
			t.Errorf("%s = %v (있음 %v), want %v", field, got, ok, want)
		}
	}
	if body["title"] != title || body["memo"] != memo {
		t.Error("제목·메모가 그대로 돌아오지 않았다")
	}
	if nested(body, "period", "allDay") != false || nested(body, "period", "start") != "2027-03-02T10:00:00+09:00" ||
		nested(body, "period", "end") != "2027-03-02T11:00:00+09:00" || nested(body, "period", "startDate") != nil {
		t.Errorf("period = %v", body["period"])
	}
}

func TestScheduleHTTP_EP41_AC18_BR21_LengthAndBlankTitleAreFieldErrors(t *testing.T) {
	for _, tc := range []struct{ name, title, memo, field, code string }{
		{"제목 101자", strings.Repeat("가", 101), "", "title", "LENGTH_OUT_OF_RANGE"},
		{"메모 1001자", "제목", strings.Repeat("나", 1001), "memo", "LENGTH_OUT_OF_RANGE"},
		{"제목 공백만", "   ", "", "title", "REQUIRED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSchFixture(t, "Asia/Seoul")
			w := f.post("/api/v1/schedules", scheduleJSON(tc.title, tc.memo, periodJSON("2027-03-02", "10:00", "2027-03-02", "11:00"), ""))
			p := problem(t, w, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
			if len(p.Errors) != 1 || p.Errors[0].Field != tc.field || p.Errors[0].Code != tc.code {
				t.Fatalf("errors = %+v", p.Errors)
			}
			if tc.code == "LENGTH_OUT_OF_RANGE" {
				max := float64(100)
				if tc.field == "memo" {
					max = 1000
				}
				if p.Errors[0].Params["max"] != max {
					t.Errorf("params = %v", p.Errors[0].Params)
				}
			}
			if len(f.repo.created) != 0 || w.Header().Get("Location") != "" {
				t.Error("거부된 요청이 저장되었거나 Location이 있다")
			}
		})
	}
}

func TestScheduleHTTP_EP41_BR12_Q94_ForeignCategoryIsUnknownCategoryField(t *testing.T) {
	f := newSchFixture(t, "Asia/Seoul")
	period := periodJSON("2027-03-02", "10:00", "2027-03-02", "11:00")
	for name, cid := range map[string]string{
		"남의 카테고리": f.other.ID.String(), "없는 카테고리": uuid.NewV7().String(), "UUID 형식이 아닌 값": "abc", "nil UUID": uuid.UUID{}.String(),
	} {
		w := f.post("/api/v1/schedules", scheduleJSON("회의", "", period, "", `"categoryId": "`+cid+`"`))
		p := problem(t, w, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
		if len(p.Errors) != 1 || p.Errors[0].Field != "categoryId" || p.Errors[0].Code != "UNKNOWN_CATEGORY" {
			t.Errorf("%s: errors = %+v", name, p.Errors)
		}
	}
	if len(f.repo.created) != 0 {
		t.Error("저장되면 안 된다")
	}
	// 내 카테고리와 categoryId: null은 통과한다.
	w := f.post("/api/v1/schedules", scheduleJSON("회의", "", period, "", `"categoryId": "`+f.work.ID.String()+`"`))
	if w.Code != http.StatusCreated || nested(decode(t, w), "category", "name") != "Work" {
		t.Errorf("내 카테고리: status = %d (%s)", w.Code, w.Body.String())
	}
	w = f.post("/api/v1/schedules", scheduleJSON("회의", "", period, "", `"categoryId": null`))
	if w.Code != http.StatusCreated || nested(decode(t, w), "category", "name") != "기본" {
		t.Errorf("categoryId null: status = %d", w.Code)
	}
}

func TestScheduleHTTP_EP41_AC88_RecurringFirstOccurrenceIsShiftedAndRuleIsEchoed(t *testing.T) {
	f := newSchFixture(t, "America/New_York")
	w := f.post("/api/v1/schedules", scheduleJSON("매일 점검", "null", periodJSON("2027-03-14", "02:30", "2027-03-14", "03:15"), dailyNone))
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d (%s)", w.Code, w.Body.String())
	}
	body := decode(t, w)
	if body["memo"] != nil {
		t.Errorf("memo = %v, want null", body["memo"])
	}
	if nested(body, "period", "start") != "2027-03-14T03:30:00-04:00" || nested(body, "period", "end") != "2027-03-14T04:15:00-04:00" {
		t.Errorf("period = %v", body["period"])
	}
	if nested(body, "occurrence", "occurrenceStartDate") != "2027-03-14" ||
		nested(body, "occurrence", "period", "start") != "2027-03-14T03:30:00-04:00" ||
		nested(body, "occurrence", "period", "end") != "2027-03-14T04:15:00-04:00" ||
		nested(body, "occurrence", "previousOccurrenceStartDate") != nil ||
		nested(body, "occurrence", "nextOccurrenceStartDate") != "2027-03-15" {
		t.Errorf("occurrence = %v", body["occurrence"])
	}
	if nested(body, "recurrence", "frequency") != "DAILY" || nested(body, "recurrence", "end", "type") != "NONE" ||
		nested(body, "recurrence", "end", "untilDate") != nil {
		t.Errorf("recurrence = %v", body["recurrence"])
	}
	if ws, ok := nested(body, "recurrence", "weekdays").([]any); !ok || len(ws) != 0 {
		t.Errorf("weekdays = %v, want []", nested(body, "recurrence", "weekdays"))
	}
	if len(f.repo.created) != 1 || f.repo.created[0].Period.InputTimeZone != "America/New_York" {
		t.Errorf("저장 = %+v", f.repo.created)
	}
}

func TestScheduleHTTP_EP41_AC19_AC22_BR22_BR28_RuleViolationsAre422(t *testing.T) {
	weekly := `{"frequency":"WEEKLY","weekdays":["MON","TUE"],"end":{"type":"NONE","untilDate":null}}`
	until := func(d string) string {
		return `{"frequency":"DAILY","weekdays":[],"end":{"type":"UNTIL_DATE","untilDate":"` + d + `"}}`
	}
	tests := []struct {
		name, period, rec, field, code string
	}{
		{"시작 시간만", periodJSON("2027-03-01", "10:00", "2027-03-01", ""), "", "period", "TIME_PAIR_INCOMPLETE"},
		{"시작일 > 종료일", periodJSON("2027-03-02", "", "2027-03-01", ""), "", "period", "START_AFTER_END"},
		{"AC-22 매일 종일 2일은 겹침", periodJSON("2027-03-01", "", "2027-03-02", ""), dailyNone, "recurrence", "RECURRENCE_OCCURRENCES_OVERLAP"},
		{"AC-22 월 09:00~화 12:00 매주 월·화는 겹침", periodJSON("2027-03-01", "09:00", "2027-03-02", "12:00"), weekly, "recurrence", "RECURRENCE_OCCURRENCES_OVERLAP"},
		{"종료일이 시작일보다 앞", periodJSON("2027-12-31", "22:00", "2028-01-01", "02:00"), until("2027-12-30"), "recurrence.end.untilDate", "RECURRENCE_UNTIL_BEFORE_START"},
		{"날짜 형식 오류", periodJSON("2027-3-1", "", "2027-03-01", ""), "", "period.startDate", "FORMAT_INVALID"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newSchFixture(t, "Asia/Seoul")
			w := f.post("/api/v1/schedules", scheduleJSON("a", "", tc.period, tc.rec))
			p := problem(t, w, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
			if len(p.Errors) != 1 || p.Errors[0].Field != tc.field || p.Errors[0].Code != tc.code {
				t.Errorf("errors = %+v", p.Errors)
			}
		})
	}
	t.Run("AC-19 시작 = 종료와 같은 날 종일은 201", func(t *testing.T) {
		f := newSchFixture(t, "Asia/Seoul")
		if w := f.post("/api/v1/schedules", scheduleJSON("a", "", periodJSON("2027-03-01", "10:00", "2027-03-01", "10:00"), "")); w.Code != http.StatusCreated {
			t.Errorf("시작=종료: status = %d", w.Code)
		}
		w := f.post("/api/v1/schedules", scheduleJSON("a", "", periodJSON("2027-03-01", "", "2027-03-01", ""), ""))
		body := decode(t, w)
		if w.Code != http.StatusCreated || nested(body, "period", "allDay") != true || nested(body, "period", "startDate") != "2027-03-01" ||
			nested(body, "period", "endDate") != "2027-03-01" || nested(body, "period", "start") != nil {
			t.Errorf("종일: status = %d, period = %v", w.Code, body["period"])
		}
	})
}

func TestScheduleHTTP_EP42_AC87_Q112_Q206_ValidationOnlyReturns200WithoutSaving(t *testing.T) {
	f := newSchFixture(t, "America/New_York")
	w := f.post("/api/v1/schedules/validations", scheduleJSON("점검", "", periodJSON("2027-03-14", "02:30", "2027-03-14", "03:15"), ""))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", w.Code, w.Body.String())
	}
	if w.Header().Get("Location") != "" {
		t.Error("검증 전용은 Location을 주지 않는다")
	}
	body := decode(t, w)
	if body["valid"] != false || body["clearedCompletionCount"] != float64(0) {
		t.Errorf("body = %v", body)
	}
	if nested(body, "resolvedPeriod", "start") != "2027-03-14T03:30:00-04:00" || nested(body, "resolvedPeriod", "end") != "2027-03-14T03:15:00-04:00" ||
		nested(body, "resolvedPeriod", "allDay") != false || nested(body, "resolvedPeriod", "startDate") != nil {
		t.Errorf("resolvedPeriod = %v", body["resolvedPeriod"])
	}
	adj, _ := body["dstAdjustments"].([]any)
	if len(adj) != 1 || nested(adj[0].(map[string]any), "field") != "period.startTime" ||
		nested(adj[0].(map[string]any), "localDateTime") != "2027-03-14T02:30" ||
		nested(adj[0].(map[string]any), "resolved") != "2027-03-14T03:30:00-04:00" ||
		nested(adj[0].(map[string]any), "reason") != "NONEXISTENT_LOCAL_TIME" {
		t.Errorf("dstAdjustments = %v", body["dstAdjustments"])
	}
	errs, _ := body["errors"].([]any)
	if len(errs) != 1 || nested(errs[0].(map[string]any), "field") != "period" || nested(errs[0].(map[string]any), "code") != "START_AFTER_END" ||
		nested(errs[0].(map[string]any), "params", "resolvedStart") != "2027-03-14T03:30:00-04:00" ||
		nested(errs[0].(map[string]any), "params", "resolvedEnd") != "2027-03-14T03:15:00-04:00" {
		t.Errorf("errors = %v", body["errors"])
	}
	if len(f.repo.created) != 0 {
		t.Error("저장하면 안 된다")
	}
}

func TestScheduleHTTP_EP42_AC88_RecurringShowsTwoAdjustmentsAndValid(t *testing.T) {
	f := newSchFixture(t, "America/New_York")
	w := f.post("/api/v1/schedules/validations", scheduleJSON("매일 점검", "", periodJSON("2027-03-14", "02:30", "2027-03-14", "03:15"), dailyNone))
	body := decode(t, w)
	if w.Code != http.StatusOK || body["valid"] != true {
		t.Fatalf("status = %d, body = %v", w.Code, body)
	}
	if nested(body, "resolvedPeriod", "start") != "2027-03-14T03:30:00-04:00" || nested(body, "resolvedPeriod", "end") != "2027-03-14T04:15:00-04:00" {
		t.Errorf("resolvedPeriod = %v", body["resolvedPeriod"])
	}
	adj, _ := body["dstAdjustments"].([]any)
	if len(adj) != 2 || nested(adj[1].(map[string]any), "field") != "period.endTime" ||
		nested(adj[1].(map[string]any), "reason") != "SHIFTED_WITH_START" ||
		nested(adj[1].(map[string]any), "resolved") != "2027-03-14T04:15:00-04:00" {
		t.Errorf("dstAdjustments = %v", body["dstAdjustments"])
	}
	if errs, ok := body["errors"].([]any); !ok || len(errs) != 0 {
		t.Errorf("errors = %v, want []", body["errors"])
	}
	if len(f.repo.created) != 0 {
		t.Error("저장하면 안 된다")
	}
}

func TestScheduleHTTP_EP42_Q206_ViolationsStay200_AndUnknownPeriodIsNull(t *testing.T) {
	f := newSchFixture(t, "Asia/Seoul")
	w := f.post("/api/v1/schedules/validations", scheduleJSON(" ", "", periodJSON("2027-03-01", "10:00", "2027-03-01", ""), "",
		`"categoryId": "`+f.other.ID.String()+`"`))
	body := decode(t, w)
	if w.Code != http.StatusOK || body["valid"] != false || body["resolvedPeriod"] != nil {
		t.Fatalf("status = %d, body = %v", w.Code, body)
	}
	errs, _ := body["errors"].([]any)
	got := map[string]string{}
	for _, e := range errs {
		m := e.(map[string]any)
		got[m["field"].(string)] = m["code"].(string)
		if _, has := m["params"]; has {
			t.Errorf("params가 없으면 필드를 생략한다: %v", m)
		}
	}
	if got["title"] != "REQUIRED" || got["period"] != "TIME_PAIR_INCOMPLETE" || got["categoryId"] != "UNKNOWN_CATEGORY" || len(got) != 3 {
		t.Errorf("errors = %v", errs)
	}
	if adj, ok := body["dstAdjustments"].([]any); !ok || len(adj) != 0 {
		t.Errorf("dstAdjustments = %v, want []", body["dstAdjustments"])
	}
}

func TestScheduleHTTP_NFR24_Q215_AuthCsrfAndMalformedBody(t *testing.T) {
	f := newSchFixture(t, "Asia/Seoul")
	ok := scheduleJSON("a", "", periodJSON("2027-03-01", "10:00", "2027-03-01", "11:00"), "")
	for _, path := range []string{"/api/v1/schedules", "/api/v1/schedules/validations"} {
		t.Run(path, func(t *testing.T) {
			problem(t, f.post(path, ok, "Authorization", ""), http.StatusUnauthorized, "UNAUTHENTICATED")
			problem(t, f.post(path, ok, "Authorization", "Bearer nobody"), http.StatusUnauthorized, "UNAUTHENTICATED")
			problem(t, f.post(path, ok, "X-TCalendar-CSRF", ""), http.StatusForbidden, "CSRF_REJECTED")
			problem(t, f.post(path, ok, "Origin", "https://evil.example"), http.StatusForbidden, "CSRF_REJECTED")
			problem(t, f.post(path, `{"title": `), http.StatusBadRequest, "MALFORMED_REQUEST")
			problem(t, f.post(path, `{"title": 1}`), http.StatusBadRequest, "MALFORMED_REQUEST")
			problem(t, f.post(path, ok, "Content-Type", "text/plain"), http.StatusBadRequest, "MALFORMED_REQUEST")
		})
	}
	if len(f.repo.created) != 0 {
		t.Error("거부된 요청이 저장되었다")
	}
}

func TestScheduleHTTP_EP41_BR12_RequiresMemberID(t *testing.T) {
	// 인증 미들웨어 없이 등록하면(조립 오류) 핸들러가 401로 닫는다.
	svc := app.NewSchedules(app.SchedulesDeps{Tx: direct{}, Clock: clock.NewFixed(t0)})
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: clock.NewFixed(t0), PublicOrigin: publicOrigin,
		Authenticator: fakeAuth{}, NewRequestID: func() string { return "rid" },
	})
	if err != nil {
		t.Fatal(err)
	}
	schedulehttp.NewScheduleHandler(svc).Register(srv.Public)
	for _, path := range []string{"/api/v1/schedules", "/api/v1/schedules/validations"} {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", publicOrigin)
		r.Header.Set("X-TCalendar-CSRF", "1")
		w := httptest.NewRecorder()
		srv.Handler.ServeHTTP(w, r)
		problem(t, w, http.StatusUnauthorized, "UNAUTHENTICATED")
	}
}
