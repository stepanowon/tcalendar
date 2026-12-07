// 일정 상세(EP-43), 수정(EP-44), 수정 검증 전용(EP-45), 삭제(EP-46)(BE-27) HTTP 시험. 실제 ScheduleService와 메모리 저장소를 쓰고
// 인증은 가짜 Authenticator로 회원 ID를 넣는다. 기대 동작은 API 설계 EP-43~EP-46, 2.7절, 7장, BR-20, BR-60, Q-94, Q-139,
// NFR-26, PRD AC-24~AC-27, AC-86, AC-89에서 옮겼다. 시간대는 이름으로 읽는다.
package http_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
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
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// updRepo는 일정 저장소의 메모리 가짜다. 소유자가 다르면 ErrNotFound다.
type updRepo struct {
	app.Schedules
	rows map[uuid.UUID]domain.Schedule
}

func (r *updRepo) Create(_ context.Context, s domain.Schedule) (domain.Schedule, error) {
	r.rows[s.ID] = s
	return s, nil
}

func (r *updRepo) get(owner, id uuid.UUID) (domain.Schedule, error) {
	s, ok := r.rows[id]
	if !ok || s.OwnerID != owner {
		return domain.Schedule{}, app.ErrNotFound
	}
	return s, nil
}

func (r *updRepo) ByID(_ context.Context, owner, id uuid.UUID) (domain.Schedule, error) {
	return r.get(owner, id)
}

func (r *updRepo) LockForUpdate(_ context.Context, owner, id uuid.UUID) (domain.Schedule, error) {
	return r.get(owner, id)
}

func (r *updRepo) Update(_ context.Context, s domain.Schedule) (domain.Schedule, error) {
	if _, err := r.get(s.OwnerID, s.ID); err != nil {
		return domain.Schedule{}, err
	}
	r.rows[s.ID] = s
	return s, nil
}

func (r *updRepo) Delete(_ context.Context, owner, id uuid.UUID) error {
	if _, err := r.get(owner, id); err != nil {
		return err
	}
	delete(r.rows, id)
	return nil
}

type updComps struct {
	app.Completions
	rows map[uuid.UUID][]localtime.Date
}

func (c *updComps) ListBySchedule(_ context.Context, _, id uuid.UUID) ([]app.Completion, error) {
	var out []app.Completion
	for _, d := range c.rows[id] {
		out = append(out, app.Completion{ScheduleID: id, OccurrenceDate: d})
	}
	return out, nil
}

func (c *updComps) DeleteDates(_ context.Context, _, id uuid.UUID, dates []localtime.Date) (int64, error) {
	var n int64
	c.rows[id] = slices.DeleteFunc(c.rows[id], func(d localtime.Date) bool {
		if slices.Contains(dates, d) {
			n++
			return true
		}
		return false
	})
	return n, nil
}

type updFixture struct {
	h     http.Handler
	repo  *updRepo
	comps *updComps
	svc   *app.ScheduleService
}

func newUpdFixture(t *testing.T) *updFixture {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	f := &updFixture{repo: &updRepo{rows: map[uuid.UUID]domain.Schedule{}}, comps: &updComps{rows: map[uuid.UUID][]localtime.Date{}}}
	cats := &schCats{rows: []domain.Category{
		schCat(t, aliceID, "기본", true), schCat(t, bobID, "기본", true),
	}}
	f.svc = app.NewSchedules(app.SchedulesDeps{
		Tx: direct{}, Schedules: f.repo, Completions: f.comps, Categories: cats, Owners: schOwners{loc: loc}, Clock: clock.NewFixed(t0),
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
	schedulehttp.NewScheduleHandler(f.svc).Register(srv.Protected)
	f.h = srv.Handler
	return f
}

// do는 who("alice", "bob")의 요청을 보낸다. 변경 메서드에는 CSRF 헤더를 붙인다.
func (f *updFixture) do(who, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+who)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		r.Header.Set("Origin", publicOrigin)
		r.Header.Set("X-TCalendar-CSRF", "1")
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

const weeklyWedJSON = `{"frequency":"WEEKLY","weekdays":["WED"],"end":{"type":"NONE","untilDate":null}}`
const weeklyThuJSON = `{"frequency":"WEEKLY","weekdays":["THU"],"end":{"type":"NONE","untilDate":null}}`

// seedWeeklyWed는 alice의 매주 수요일 10:00~11:00 반복 일정을 등록하고 3/3, 3/10 완료 기록을 둔다(AC-86).
func (f *updFixture) seedWeeklyWed(t *testing.T) string {
	t.Helper()
	w := f.do("alice", http.MethodPost, "/api/v1/schedules",
		scheduleJSON("주간 회의", "null", periodJSON("2027-03-03", "10:00", "2027-03-03", "11:00"), weeklyWedJSON))
	if w.Code != http.StatusCreated {
		t.Fatalf("등록 status = %d (%s)", w.Code, w.Body.String())
	}
	id, _ := decode(t, w)["id"].(string)
	sid, err := uuid.Parse(id)
	if err != nil {
		t.Fatal(err)
	}
	f.comps.rows[sid] = []localtime.Date{{Year: 2027, Month: 3, Day: 3}, {Year: 2027, Month: 3, Day: 10}}
	return id
}

func TestScheduleHTTP_EP43_Q217_DetailByOccurrence(t *testing.T) {
	f := newUpdFixture(t)
	id := f.seedWeeklyWed(t)
	w := f.do("alice", http.MethodGet, "/api/v1/schedules/"+id, "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", w.Code, w.Body.String())
	}
	b := decode(t, w)
	if b["id"] != id || b["access"] != "OWNER" || b["owner"] != nil || nested(b, "occurrence", "occurrenceStartDate") != "2027-03-03" ||
		nested(b, "occurrence", "previousOccurrenceStartDate") != nil || nested(b, "occurrence", "nextOccurrenceStartDate") != "2027-03-10" ||
		nested(b, "category", "name") != "기본" || b["completed"] != true || b["progressStatus"] != "COMPLETED" {
		t.Errorf("body = %v", b)
	}
	w = f.do("alice", http.MethodGet, "/api/v1/schedules/"+id+"?occurrenceStartDate=2027-03-17", "")
	if b := decode(t, w); w.Code != http.StatusOK || nested(b, "occurrence", "occurrenceStartDate") != "2027-03-17" || b["completed"] != false {
		t.Errorf("3/17 회차: %d %v", w.Code, b)
	}
}

func TestScheduleHTTP_EP43_ErrorsAreProblemDetails(t *testing.T) {
	f := newUpdFixture(t)
	id := f.seedWeeklyWed(t)
	for _, tc := range []struct {
		name, path string
		status     int
		code       string
		field      string
	}{
		{"회차가 아닌 날짜", "/api/v1/schedules/" + id + "?occurrenceStartDate=2027-03-04", 422, "VALIDATION_FAILED", "occurrenceStartDate"},
		{"날짜 형식 오류", "/api/v1/schedules/" + id + "?occurrenceStartDate=2027-3-4", 422, "VALIDATION_FAILED", "occurrenceStartDate"},
		{"없는 일정", "/api/v1/schedules/" + uuid.NewV7().String(), 404, "SCHEDULE_NOT_FOUND", ""},
		{"UUID가 아닌 ID", "/api/v1/schedules/not-a-uuid", 400, "MALFORMED_REQUEST", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := f.do("alice", http.MethodGet, tc.path, "")
			b := decode(t, w)
			if w.Code != tc.status || b["code"] != tc.code {
				t.Fatalf("status = %d, body = %v", w.Code, b)
			}
			if tc.field != "" {
				errs, _ := b["errors"].([]any)
				first, _ := errs[0].(map[string]any)
				if len(errs) != 1 || first["field"] != tc.field {
					t.Errorf("errors = %v", b["errors"])
				}
			}
		})
	}
	if w := f.do("", http.MethodGet, "/api/v1/schedules/"+id, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("인증 없음 status = %d", w.Code)
	}
}

func TestScheduleHTTP_EP44_AC89_Q139_ConfirmationFlow(t *testing.T) {
	f := newUpdFixture(t)
	id := f.seedWeeklyWed(t)
	period := periodJSON("2027-03-04", "10:00", "2027-03-04", "11:00")
	body := func(extra ...string) string {
		return scheduleJSON("주간 리뷰", "null", period, weeklyThuJSON, extra...)
	}
	path := "/api/v1/schedules/" + id

	// 확인 값이 없으면 409와 현재 수(2)를 준다. 입력은 저장되지 않는다.
	w := f.do("alice", http.MethodPut, path, body())
	b := decode(t, w)
	if w.Code != http.StatusConflict || b["code"] != "COMPLETION_DELETION_CONFIRMATION_REQUIRED" || b["clearedCompletionCount"] != float64(2) ||
		b["status"] != float64(409) || b["instance"] != path || b["requestId"] == nil {
		t.Fatalf("status = %d, body = %v", w.Code, b)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Errorf("Content-Type = %q", ct)
	}
	// 다른 기기에서 3/17을 완료한 뒤 확인 값 2로 저장하면 새 수 3으로 다시 확인을 받는다.
	sid, _ := uuid.Parse(id)
	f.comps.rows[sid] = append(f.comps.rows[sid], localtime.Date{Year: 2027, Month: 3, Day: 17})
	w = f.do("alice", http.MethodPut, path, body(`"confirmedClearedCompletionCount": 2`))
	if b := decode(t, w); w.Code != http.StatusConflict || b["clearedCompletionCount"] != float64(3) {
		t.Fatalf("status = %d, body = %v", w.Code, b)
	}
	if len(f.comps.rows[sid]) != 3 || f.repo.rows[sid].Title.String() != "주간 회의" {
		t.Fatal("거부된 수정은 아무것도 바꾸지 않는다")
	}
	// 확인 값이 정수가 아니면 400이다.
	if w := f.do("alice", http.MethodPut, path, body(`"confirmedClearedCompletionCount": "3"`)); w.Code != http.StatusBadRequest {
		t.Errorf("문자열 확인 값 status = %d", w.Code)
	}
	// 다시 확인하면 200과 ScheduleDetail, 기록 3건이 지워진다.
	w = f.do("alice", http.MethodPut, path, body(`"confirmedClearedCompletionCount": 3`))
	b = decode(t, w)
	if w.Code != http.StatusOK || b["title"] != "주간 리뷰" || nested(b, "recurrence", "weekdays").([]any)[0] != "THU" ||
		nested(b, "period", "start") != "2027-03-04T10:00:00+09:00" || len(f.comps.rows[sid]) != 0 {
		t.Fatalf("status = %d, body = %v, 남은 기록 %v", w.Code, b, f.comps.rows[sid])
	}
}

func TestScheduleHTTP_EP44_AC25_TimeOnlyChangeNeedsNoConfirmation(t *testing.T) {
	f := newUpdFixture(t)
	id := f.seedWeeklyWed(t)
	w := f.do("alice", http.MethodPut, "/api/v1/schedules/"+id,
		scheduleJSON("주간 회의", "메모", periodJSON("2027-03-03", "14:00", "2027-03-03", "15:00"), weeklyWedJSON))
	b := decode(t, w)
	sid, _ := uuid.Parse(id)
	if w.Code != http.StatusOK || nested(b, "period", "start") != "2027-03-03T14:00:00+09:00" || b["memo"] != "메모" || len(f.comps.rows[sid]) != 2 {
		t.Fatalf("status = %d, body = %v, 기록 %v", w.Code, b, f.comps.rows[sid])
	}
}

func TestScheduleHTTP_EP44_ValidationFailedAndMalformed(t *testing.T) {
	f := newUpdFixture(t)
	id := f.seedWeeklyWed(t)
	path := "/api/v1/schedules/" + id
	w := f.do("alice", http.MethodPut, path, scheduleJSON(" ", "null", periodJSON("2027-03-04", "11:00", "2027-03-04", "10:00"), weeklyThuJSON))
	b := decode(t, w)
	if errs, _ := b["errors"].([]any); w.Code != http.StatusUnprocessableEntity || b["code"] != "VALIDATION_FAILED" || len(errs) != 2 {
		t.Errorf("status = %d, body = %v", w.Code, b)
	}
	if w := f.do("alice", http.MethodPut, path, `{"title":`); w.Code != http.StatusBadRequest {
		t.Errorf("깨진 JSON status = %d", w.Code)
	}
	// 변경 메서드는 CSRF 헤더가 필요하다.
	r := httptest.NewRequest(http.MethodPut, path, strings.NewReader("{}"))
	r.Header.Set("Authorization", "Bearer alice")
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, r)
	if rec.Code != http.StatusForbidden {
		t.Errorf("CSRF 없음 status = %d", rec.Code)
	}
}

func TestScheduleHTTP_EP45_Q206_ValidationOnlyReturnsCount(t *testing.T) {
	f := newUpdFixture(t)
	id := f.seedWeeklyWed(t)
	path := "/api/v1/schedules/" + id + "/validations"
	w := f.do("alice", http.MethodPost, path, scheduleJSON("주간 리뷰", "null", periodJSON("2027-03-04", "10:00", "2027-03-04", "11:00"), weeklyThuJSON,
		`"confirmedClearedCompletionCount": 99`))
	b := decode(t, w)
	if w.Code != http.StatusOK || b["valid"] != true || b["clearedCompletionCount"] != float64(2) || nested(b, "resolvedPeriod", "start") != "2027-03-04T10:00:00+09:00" {
		t.Fatalf("status = %d, body = %v", w.Code, b)
	}
	if errs, ok := b["errors"].([]any); !ok || len(errs) != 0 {
		t.Errorf("errors = %v, want []", b["errors"])
	}
	sid, _ := uuid.Parse(id)
	if len(f.comps.rows[sid]) != 2 || f.repo.rows[sid].Title.String() != "주간 회의" {
		t.Error("검증 전용은 저장하지 않는다")
	}
	// 위반이 있어도 200이다.
	w = f.do("alice", http.MethodPost, path, scheduleJSON(" ", "null", periodJSON("2027-03-04", "10:00", "2027-03-04", "11:00"), weeklyThuJSON))
	if b := decode(t, w); w.Code != http.StatusOK || b["valid"] != false || b["clearedCompletionCount"] != float64(2) {
		t.Errorf("status = %d, body = %v", w.Code, b)
	}
	if w := f.do("alice", http.MethodPost, path, `[`); w.Code != http.StatusBadRequest {
		t.Errorf("깨진 JSON status = %d", w.Code)
	}
}

func TestScheduleHTTP_EP46_BR27_DeleteThenNotFound(t *testing.T) {
	f := newUpdFixture(t)
	id := f.seedWeeklyWed(t)
	path := "/api/v1/schedules/" + id
	w := f.do("alice", http.MethodDelete, path, "")
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Fatalf("status = %d, body = %q", w.Code, w.Body.String())
	}
	sid, _ := uuid.Parse(id)
	if _, ok := f.repo.rows[sid]; ok {
		t.Error("일정이 지워져야 한다")
	}
	// 두 번째 삭제와 조회는 404다(2.8절).
	for _, m := range []string{http.MethodDelete, http.MethodGet} {
		if w := f.do("alice", m, path, ""); w.Code != http.StatusNotFound || decode(t, w)["code"] != "SCHEDULE_NOT_FOUND" {
			t.Errorf("%s status = %d", m, w.Code)
		}
	}
	if w := f.do("alice", http.MethodDelete, "/api/v1/schedules/x", ""); w.Code != http.StatusBadRequest {
		t.Errorf("UUID가 아닌 ID status = %d", w.Code)
	}
}

func TestScheduleHTTP_AC27_NFR26_Q94_OthersGetNotFoundForAllOperations(t *testing.T) {
	f := newUpdFixture(t)
	id := f.seedWeeklyWed(t)
	path := "/api/v1/schedules/" + id
	in := scheduleJSON("주간 회의", "null", periodJSON("2027-03-03", "14:00", "2027-03-03", "15:00"), weeklyWedJSON)
	for _, tc := range []struct{ name, method, path, body string }{
		{"조회", http.MethodGet, path, ""},
		{"수정", http.MethodPut, path, in},
		{"수정 검증", http.MethodPost, path + "/validations", in},
		{"삭제", http.MethodDelete, path, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := f.do("bob", tc.method, tc.path, tc.body)
			if b := decode(t, w); w.Code != http.StatusNotFound || b["code"] != "SCHEDULE_NOT_FOUND" {
				t.Errorf("status = %d, body = %v", w.Code, b)
			}
		})
	}
	// 존재하지 않는 일정의 응답과 형태가 같다(존재 비노출).
	missing := f.do("bob", http.MethodGet, "/api/v1/schedules/"+uuid.NewV7().String(), "")
	theirs := f.do("bob", http.MethodGet, path, "")
	if missing.Code != theirs.Code || decode(t, missing)["title"] != decode(t, theirs)["title"] || decode(t, missing)["detail"] != decode(t, theirs)["detail"] {
		t.Error("남의 일정과 없는 일정의 응답이 달라서는 안 된다")
	}
	sid, _ := uuid.Parse(id)
	if _, ok := f.repo.rows[sid]; !ok || len(f.comps.rows[sid]) != 2 {
		t.Error("남의 요청은 일정과 기록을 바꾸지 않는다")
	}
}
