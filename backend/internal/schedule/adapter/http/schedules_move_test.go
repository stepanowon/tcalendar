// 드래그 이동(EP-47)과 완료 표시·해제(EP-48, EP-49)(BE-28) HTTP 시험. 실제 ScheduleService와 메모리 저장소를 쓰고
// 인증은 가짜 Authenticator로 회원 ID를 넣는다. 기대 동작은 API 설계 EP-47~EP-49, 7장, BR-20, BR-23, BR-24, Q-87, Q-94, Q-140,
// PRD AC-28, AC-29, AC-31, AC-32, AC-90에서 옮겼다. 시간대는 이름으로 읽는다.
package http_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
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

// mvRepo는 BE-27의 메모리 저장소에 이동·완료 쓰기를 더한다.
type mvRepo struct{ *updRepo }

func (r *mvRepo) MovePeriod(_ context.Context, owner, id uuid.UUID, p domain.SchedulePeriod, now time.Time) error {
	s, err := r.get(owner, id)
	if err != nil {
		return err
	}
	s.Period, s.UpdatedAt = p, now
	r.rows[id] = s
	return nil
}

func (r *mvRepo) SetCompletedAt(_ context.Context, owner, id uuid.UUID, at *time.Time, now time.Time) error {
	s, err := r.get(owner, id)
	if err != nil {
		return err
	}
	s.CompletedAt, s.UpdatedAt = at, now
	r.rows[id] = s
	return nil
}

func (r *mvRepo) SetMatchedCompletionCount(_ context.Context, owner, id uuid.UUID, n int, now time.Time) error {
	s, err := r.get(owner, id)
	if err != nil {
		return err
	}
	s.Derived.MatchedCompletionCount, s.UpdatedAt = n, now
	r.rows[id] = s
	return nil
}

type mvComps struct{ *updComps }

func (c *mvComps) Set(_ context.Context, _, id uuid.UUID, d localtime.Date, _ time.Time) (bool, error) {
	if slices.Contains(c.rows[id], d) {
		return false, nil
	}
	c.rows[id] = append(c.rows[id], d)
	return true, nil
}

func (c *mvComps) Clear(_ context.Context, _, id uuid.UUID, d localtime.Date) (bool, error) {
	if !slices.Contains(c.rows[id], d) {
		return false, nil
	}
	c.rows[id] = slices.DeleteFunc(c.rows[id], func(x localtime.Date) bool { return x == d })
	return true, nil
}

type mvFixture struct {
	*updFixture
}

func newMvFixture(t *testing.T, zone string) *mvFixture {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	f := &updFixture{repo: &updRepo{rows: map[uuid.UUID]domain.Schedule{}}, comps: &updComps{rows: map[uuid.UUID][]localtime.Date{}}}
	cats := &schCats{rows: []domain.Category{schCat(t, aliceID, "기본", true), schCat(t, bobID, "기본", true)}}
	f.svc = app.NewSchedules(app.SchedulesDeps{
		Tx: direct{}, Schedules: &mvRepo{f.repo}, Completions: &mvComps{f.comps}, Categories: cats, Owners: schOwners{loc: loc}, Clock: clock.NewFixed(t0),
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
	return &mvFixture{f}
}

// register는 alice의 일정을 등록하고 ID를 돌려준다.
func (f *mvFixture) register(t *testing.T, period, recurrence string) string {
	t.Helper()
	w := f.do("alice", http.MethodPost, "/api/v1/schedules", scheduleJSON("일정", "null", period, recurrence))
	if w.Code != http.StatusCreated {
		t.Fatalf("등록 status = %d (%s)", w.Code, w.Body.String())
	}
	id, _ := decode(t, w)["id"].(string)
	return id
}

func errFields(b map[string]any) []string {
	var out []string
	errs, _ := b["errors"].([]any)
	for _, e := range errs {
		m, _ := e.(map[string]any)
		out = append(out, fmt.Sprintf("%v:%v", m["field"], m["code"]))
	}
	slices.Sort(out)
	return out
}

func TestScheduleHTTP_EP47_AC28_RescheduleKeepsLength(t *testing.T) {
	f := newMvFixture(t, "Asia/Seoul")
	id := f.register(t, periodJSON("2027-03-03", "10:00", "2027-03-04", "12:00"), "null")
	w := f.do("alice", http.MethodPost, "/api/v1/schedules/"+id+"/reschedule", `{"startDate":"2027-03-05","startTime":"10:00"}`)
	b := decode(t, w)
	if w.Code != http.StatusOK || b["id"] != id || b["access"] != "OWNER" || b["owner"] != nil || b["recurrence"] != nil ||
		nested(b, "period", "start") != "2027-03-05T10:00:00+09:00" || nested(b, "period", "end") != "2027-03-06T12:00:00+09:00" ||
		nested(b, "period", "allDay") != false || b["progressStatus"] != "NOT_STARTED" || nested(b, "category", "name") != "기본" {
		t.Fatalf("status = %d, body = %v", w.Code, b)
	}
	if _, has := b["memo"]; has {
		t.Errorf("ScheduleSummary에는 memo가 없다: %v", b)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q", ct)
	}
}

func TestScheduleHTTP_EP47_AllDayAndErrors(t *testing.T) {
	f := newMvFixture(t, "Asia/Seoul")
	timed := f.register(t, periodJSON("2027-03-03", "10:00", "2027-03-03", "11:00"), "null")
	allDay := f.register(t, periodJSON("2027-03-03", "", "2027-03-04", ""), "null")
	rec := f.register(t, periodJSON("2027-03-03", "10:00", "2027-03-03", "11:00"), weeklyWedJSON)

	w := f.do("alice", http.MethodPost, "/api/v1/schedules/"+allDay+"/reschedule", `{"startDate":"2027-03-10","startTime":null}`)
	if b := decode(t, w); w.Code != http.StatusOK || nested(b, "period", "allDay") != true ||
		nested(b, "period", "startDate") != "2027-03-10" || nested(b, "period", "endDate") != "2027-03-11" {
		t.Errorf("종일 이동: %d %v", w.Code, b)
	}

	for _, tc := range []struct {
		name, who, id, body string
		status              int
		code                string
		fields              []string
	}{
		{"AC-29 반복 일정", "alice", rec, `{"startDate":"2027-03-10","startTime":"10:00"}`, 422, "SCHEDULE_NOT_MOVABLE", nil},
		{"Q-87 종일 → 시각", "alice", allDay, `{"startDate":"2027-03-10","startTime":"10:00"}`, 422, "VALIDATION_FAILED", []string{"startTime:ALL_DAY_CONVERSION_NOT_ALLOWED"}},
		{"Q-87 시각 → 종일", "alice", timed, `{"startDate":"2027-03-10"}`, 422, "VALIDATION_FAILED", []string{"startTime:ALL_DAY_CONVERSION_NOT_ALLOWED"}},
		{"날짜 누락", "alice", timed, `{"startTime":"10:00"}`, 422, "VALIDATION_FAILED", []string{"startDate:REQUIRED"}},
		{"AC-27 남의 일정", "bob", timed, `{"startDate":"2027-03-10","startTime":"10:00"}`, 404, "SCHEDULE_NOT_FOUND", nil},
		{"없는 일정", "alice", uuid.NewV7().String(), `{"startDate":"2027-03-10","startTime":"10:00"}`, 404, "SCHEDULE_NOT_FOUND", nil},
		{"UUID가 아닌 ID", "alice", "nope", `{"startDate":"2027-03-10","startTime":"10:00"}`, 400, "MALFORMED_REQUEST", nil},
		{"본문 형식 오류", "alice", timed, `{"startDate":5}`, 400, "MALFORMED_REQUEST", nil},
		{"인증 없음", "", timed, `{"startDate":"2027-03-10","startTime":"10:00"}`, 401, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := f.do(tc.who, http.MethodPost, "/api/v1/schedules/"+tc.id+"/reschedule", tc.body)
			b := decode(t, w)
			if w.Code != tc.status || (tc.code != "" && b["code"] != tc.code) {
				t.Fatalf("status = %d, body = %v", w.Code, b)
			}
			if tc.fields != nil && !slices.Equal(errFields(b), tc.fields) {
				t.Errorf("errors = %v, want %v", errFields(b), tc.fields)
			}
		})
	}
	// 거부된 요청은 기간을 바꾸지 않는다.
	tid, _ := uuid.Parse(timed)
	if got := f.repo.rows[tid].Period.StartAt; !got.Equal(time.Date(2027, 3, 3, 1, 0, 0, 0, time.UTC)) {
		t.Errorf("기간이 바뀌었다: %v", got)
	}
}

func TestScheduleHTTP_EP47_AC90_Q140_NewYorkDST(t *testing.T) {
	f := newMvFixture(t, "America/New_York")
	a := f.register(t, periodJSON("2027-03-13", "02:30", "2027-03-13", "04:00"), "null")
	b := f.register(t, periodJSON("2027-03-13", "02:30", "2027-03-13", "03:15"), "null")
	body := `{"startDate":"2027-03-14","startTime":"02:30"}`

	w := f.do("alice", http.MethodPost, "/api/v1/schedules/"+a+"/reschedule", body)
	if m := decode(t, w); w.Code != http.StatusOK || nested(m, "period", "start") != "2027-03-14T03:30:00-04:00" || nested(m, "period", "end") != "2027-03-14T04:00:00-04:00" {
		t.Errorf("A: %d %v", w.Code, m)
	}
	w = f.do("alice", http.MethodPost, "/api/v1/schedules/"+b+"/reschedule", body)
	m := decode(t, w)
	if w.Code != http.StatusUnprocessableEntity || m["code"] != "VALIDATION_FAILED" || !slices.Equal(errFields(m), []string{"period:START_AFTER_END"}) {
		t.Fatalf("B: %d %v", w.Code, m)
	}
	bid, _ := uuid.Parse(b)
	p := f.repo.rows[bid].Period
	if !p.StartAt.Equal(time.Date(2027, 3, 13, 7, 30, 0, 0, time.UTC)) || !p.EndAt.Equal(time.Date(2027, 3, 13, 8, 15, 0, 0, time.UTC)) {
		t.Errorf("원래 기간(02:30~03:15 EST)이 남아야 한다: %v ~ %v", p.StartAt, p.EndAt)
	}
}

func TestScheduleHTTP_EP48_AC31_CompletionIsIdempotent(t *testing.T) {
	f := newMvFixture(t, "Asia/Seoul")
	id := f.register(t, periodJSON("2027-03-05", "10:00", "2027-03-05", "11:00"), "null")
	path := "/api/v1/schedules/" + id + "/completion"
	for i := range 2 {
		w := f.do("alice", http.MethodPut, path, `{"completed":true}`)
		if b := decode(t, w); w.Code != http.StatusOK || b["completed"] != true || b["progressStatus"] != "COMPLETED" || len(b) != 2 {
			t.Fatalf("완료 %d번째: %d %v", i+1, w.Code, b)
		}
	}
	for i := range 2 {
		w := f.do("alice", http.MethodPut, path, `{"completed":false}`)
		if b := decode(t, w); w.Code != http.StatusOK || b["completed"] != false || b["progressStatus"] != "NOT_STARTED" {
			t.Fatalf("해제 %d번째: %d %v", i+1, w.Code, b)
		}
	}
	sid, _ := uuid.Parse(id)
	if f.repo.rows[sid].CompletedAt != nil {
		t.Error("해제하면 완료 시각이 없다")
	}
}

func TestScheduleHTTP_EP48_EP49_Errors(t *testing.T) {
	f := newMvFixture(t, "Asia/Seoul")
	one := f.register(t, periodJSON("2027-03-05", "10:00", "2027-03-05", "11:00"), "null")
	rec := f.register(t, periodJSON("2027-03-03", "10:00", "2027-03-03", "11:00"), weeklyWedJSON)
	ep48 := func(id string) string { return "/api/v1/schedules/" + id + "/completion" }
	ep49 := func(id, d string) string { return "/api/v1/schedules/" + id + "/occurrences/" + d + "/completion" }
	yes := `{"completed":true}`
	for _, tc := range []struct {
		name, who, path, body string
		status                int
		code                  string
		fields                []string
	}{
		{"EP-48 반복 일정", "alice", ep48(rec), yes, 422, "COMPLETION_TARGET_MISMATCH", nil},
		{"EP-49 단일 일정", "alice", ep49(one, "2027-03-05"), yes, 422, "COMPLETION_TARGET_MISMATCH", nil},
		{"EP-49 회차가 아닌 날짜", "alice", ep49(rec, "2027-03-04"), yes, 422, "VALIDATION_FAILED", []string{"occurrenceStartDate:NOT_AN_OCCURRENCE"}},
		{"EP-49 날짜 형식 오류", "alice", ep49(rec, "2027-3-3"), yes, 422, "VALIDATION_FAILED", []string{"occurrenceStartDate:FORMAT_INVALID"}},
		{"EP-48 completed 누락", "alice", ep48(one), `{}`, 422, "VALIDATION_FAILED", []string{"completed:REQUIRED"}},
		{"EP-49 completed null", "alice", ep49(rec, "2027-03-03"), `{"completed":null}`, 422, "VALIDATION_FAILED", []string{"completed:REQUIRED"}},
		{"EP-48 불린이 아님", "alice", ep48(one), `{"completed":"yes"}`, 400, "MALFORMED_REQUEST", nil},
		{"EP-48 남의 일정", "bob", ep48(one), yes, 404, "SCHEDULE_NOT_FOUND", nil},
		{"EP-49 남의 일정", "bob", ep49(rec, "2027-03-03"), yes, 404, "SCHEDULE_NOT_FOUND", nil},
		{"EP-48 UUID가 아닌 ID", "alice", ep48("nope"), yes, 400, "MALFORMED_REQUEST", nil},
		{"EP-49 UUID가 아닌 ID", "alice", ep49("nope", "2027-03-03"), yes, 400, "MALFORMED_REQUEST", nil},
		{"EP-49 인증 없음", "", ep49(rec, "2027-03-03"), yes, 401, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := f.do(tc.who, http.MethodPut, tc.path, tc.body)
			b := decode(t, w)
			if w.Code != tc.status || (tc.code != "" && b["code"] != tc.code) {
				t.Fatalf("status = %d, body = %v", w.Code, b)
			}
			if tc.fields != nil && !slices.Equal(errFields(b), tc.fields) {
				t.Errorf("errors = %v, want %v", errFields(b), tc.fields)
			}
		})
	}
	rid, _ := uuid.Parse(rec)
	if len(f.comps.rows[rid]) != 0 {
		t.Errorf("거부된 요청이 기록을 남겼다: %v", f.comps.rows[rid])
	}
}

func TestScheduleHTTP_EP49_AC32_OnlyThatOccurrenceIsCompleted(t *testing.T) {
	f := newMvFixture(t, "Asia/Seoul")
	id := f.register(t, periodJSON("2027-03-01", "10:00", "2027-03-01", "11:00"), `{"frequency":"DAILY","weekdays":[],"end":{"type":"NONE","untilDate":null}}`)
	path := "/api/v1/schedules/" + id + "/occurrences/2027-03-03/completion"
	for i := range 2 {
		w := f.do("alice", http.MethodPut, path, `{"completed":true}`)
		if b := decode(t, w); w.Code != http.StatusOK || b["occurrenceStartDate"] != "2027-03-03" || b["completed"] != true || b["progressStatus"] != "COMPLETED" {
			t.Fatalf("완료 %d번째: %d %v", i+1, w.Code, b)
		}
	}
	sid, _ := uuid.Parse(id)
	if got := f.comps.rows[sid]; !slices.Equal(got, []localtime.Date{{Year: 2027, Month: 3, Day: 3}}) {
		t.Errorf("기록 = %v, 3/3만 남아야 한다", got)
	}
	if got := f.repo.rows[sid].Derived.MatchedCompletionCount; got != 1 {
		t.Errorf("일치 완료 수 = %d", got)
	}
	// 3/4 회차는 완료가 아니다. 현재(3/1 18:00 KST)보다 뒤라 시작 전이다.
	w := f.do("alice", http.MethodPut, "/api/v1/schedules/"+id+"/occurrences/2027-03-04/completion", `{"completed":false}`)
	if b := decode(t, w); b["completed"] != false || b["progressStatus"] != "NOT_STARTED" {
		t.Errorf("3/4: %v", b)
	}
	w = f.do("alice", http.MethodPut, path, `{"completed":false}`)
	if b := decode(t, w); w.Code != http.StatusOK || b["completed"] != false || len(f.comps.rows[sid]) != 0 {
		t.Errorf("해제: %d %v", w.Code, b)
	}
}
