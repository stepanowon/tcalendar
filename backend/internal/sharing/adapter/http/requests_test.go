// 공유 대상 찾기·공유 요청·보낸 요청·요청 취소 HTTP 시험(EP-60~EP-62, EP-67, BE-35). 실제 RequestService와 메모리 저장소를 쓰고
// 인증은 가짜 Authenticator다. 기대 동작은 API 설계 2.9절·2.11절·4.7절, contract/openapi/openapi.yaml, BR-30~BR-34, Q-224,
// PRD AC-51~AC-56·AC-62·AC-72에서 옮겼다.
package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
	sharinghttp "tcalendar/backend/internal/sharing/adapter/http"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

const publicOrigin = "https://tcalendar.example"

// t0은 뉴욕이 아직 표준시(UTC-5)인 시각이다. 7일 뒤(3/17)는 일광절약시간(UTC-4)이다(2027-03-14 전환).
var t0 = time.Date(2027, 3, 10, 14, 0, 0, 0, time.UTC)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

type fakeAuth map[string]uuid.UUID

func (a fakeAuth) Authenticate(_ context.Context, authorization string) (uuid.UUID, error) {
	if id, ok := a[authorization]; ok {
		return id, nil
	}
	return uuid.UUID{}, httpx.ErrUnauthenticated
}

type direct struct{}

func (direct) InTx(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

type fakeMembers struct {
	app.Members
	byLogin map[string]app.ActiveMember
	names   map[uuid.UUID]app.MemberName
}

func (m fakeMembers) FindActiveByLoginID(_ context.Context, id string) (app.ActiveMember, error) {
	if a, ok := m.byLogin[id]; ok {
		return a, nil
	}
	return app.ActiveMember{}, app.ErrMemberNotFound
}

func (fakeMembers) LockActiveShared(context.Context, uuid.UUID) error { return nil }

func (m fakeMembers) DisplayNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]app.MemberName, error) {
	out := map[uuid.UUID]app.MemberName{}
	for _, id := range ids {
		if n, ok := m.names[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

type fakeZones struct{}

func (fakeZones) ZoneOf(context.Context, uuid.UUID) (app.Zone, error) {
	loc, err := time.LoadLocation("America/New_York")
	return app.Zone{Name: "America/New_York", Location: loc}, err
}

type memRepo struct {
	app.ShareRequests
	rows []domain.ShareRequest
}

func (r *memRepo) ExpireOverdueOfPair(context.Context, uuid.UUID, uuid.UUID, time.Time) (int64, error) {
	return 0, nil
}

func (r *memRepo) Create(_ context.Context, q domain.ShareRequest) (domain.ShareRequest, error) {
	for _, x := range r.rows {
		if x.RequesterID == q.RequesterID && x.SharerID == q.SharerID && x.Status == domain.ShareRequestPending {
			return domain.ShareRequest{}, app.ErrShareRequestAlreadyPending
		}
	}
	r.rows = append(r.rows, q)
	return q, nil
}

func (r *memRepo) idx(requester, id uuid.UUID) int {
	return slices.IndexFunc(r.rows, func(x domain.ShareRequest) bool { return x.ID == id && x.RequesterID == requester })
}

func (r *memRepo) SentByID(_ context.Context, requester, id uuid.UUID) (domain.ShareRequest, error) {
	if i := r.idx(requester, id); i >= 0 {
		return r.rows[i], nil
	}
	return domain.ShareRequest{}, app.ErrNotFound
}

func (r *memRepo) Cancel(_ context.Context, requester, id uuid.UUID, now time.Time) (domain.ShareRequest, error) {
	i := r.idx(requester, id)
	if i < 0 || r.rows[i].Status != domain.ShareRequestPending || r.rows[i].IsExpired(now) {
		return domain.ShareRequest{}, app.ErrNotChanged
	}
	_ = r.rows[i].Cancel(now)
	return r.rows[i], nil
}

func (r *memRepo) ListSent(_ context.Context, requester uuid.UUID, c *app.SentCursor, now time.Time) ([]app.SentRequest, error) {
	var mine []domain.ShareRequest
	for _, x := range r.rows {
		if x.RequesterID == requester {
			mine = append(mine, x)
		}
	}
	slices.SortFunc(mine, func(a, b domain.ShareRequest) int {
		if d := b.RequestedAt.Compare(a.RequestedAt); d != 0 {
			return d
		}
		return strings.Compare(b.ID.String(), a.ID.String())
	})
	var out []app.SentRequest
	for _, x := range mine {
		if c != nil && (x.RequestedAt.After(c.RequestedAt) || (x.RequestedAt.Equal(c.RequestedAt) && x.ID.String() >= c.ID.String())) {
			continue
		}
		out = append(out, app.SentRequest{ShareRequest: x, DisplayStatus: x.EffectiveStatus(now)})
		if len(out) == app.ListLimit+1 {
			break
		}
	}
	return out, nil
}

var (
	aliceID = uuid.NewV7()
	bobID   = uuid.NewV7()
	kim01ID = uuid.NewV7()
)

type fixture struct {
	h    http.Handler
	repo *memRepo
	clk  *clock.Fixed
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{repo: &memRepo{}, clk: clock.NewFixed(t0)}
	members := fakeMembers{
		byLogin: map[string]app.ActiveMember{
			"alice_a": {ID: aliceID, LoginID: "alice_a", DisplayName: "앨리스"},
			"bob_b":   {ID: bobID, LoginID: "bob_b", DisplayName: "밥"},
			"kim01":   {ID: kim01ID, LoginID: "kim01", DisplayName: "김민호"},
		},
		names: map[uuid.UUID]app.MemberName{bobID: {DisplayName: "밥"}, kim01ID: {DisplayName: "김민호"}, aliceID: {DisplayName: "앨리스"}},
	}
	svc := app.NewRequests(app.RequestsDeps{Tx: direct{}, Requests: f.repo, Members: members, Zones: fakeZones{}, Clock: f.clk, CursorKey: app.DeriveCursorKey("test-secret")})
	var n atomic.Int64
	srv, err := httpx.NewServer(httpx.Options{
		Logger:        slog.New(slog.DiscardHandler),
		Clock:         f.clk,
		PublicOrigin:  publicOrigin,
		Authenticator: fakeAuth{"Bearer alice": aliceID, "Bearer bob": bobID},
		NewRequestID:  func() string { return fmt.Sprintf("rid-%d", n.Add(1)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	limiter := httpx.NewRateLimiter(f.clk, httpx.ShareTargetLimitCapacity, httpx.ShareTargetLimitRefill)
	sharinghttp.NewRequestHandler(svc, limiter).Register(srv.Protected)
	f.h = srv.Handler
	return f
}

func (f *fixture) do(method, path, body string, hdr ...string) *httptest.ResponseRecorder {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("Authorization", "Bearer alice")
	if method != http.MethodGet {
		r.Header.Set("Origin", publicOrigin)
		r.Header.Set("X-TCalendar-CSRF", "1")
	}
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

type problemBody struct {
	Type   string `json:"type"`
	Status int    `json:"status"`
	Code   string `json:"code"`
	Errors []struct {
		Field string `json:"field"`
		Code  string `json:"code"`
	} `json:"errors"`
}

func problem(t *testing.T, w *httptest.ResponseRecorder, status int, code string) problemBody {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", w.Code, status, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	var p problemBody
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatalf("본문이 JSON이 아니다: %q", w.Body.String())
	}
	if p.Code != code || p.Type != "urn:tcalendar:error:"+code {
		t.Errorf("problem = %+v, want %s", p, code)
	}
	return p
}

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("본문이 JSON이 아니다: %q", w.Body.String())
	}
	return m
}

func createBody(login, msg string) string {
	b, _ := json.Marshal(map[string]string{"sharerLoginId": login, "message": msg})
	return string(b)
}

func TestFindTargetHTTP_AC51_AC72_BR30_BR32(t *testing.T) {
	f := newFixture(t)
	tests := []struct {
		name, login string
		status      int
		code        string
	}{
		{"정확 일치", "kim01", 200, ""},
		{"부분 입력", "kim", 404, "SHARE_TARGET_NOT_FOUND"},
		{"이메일 입력", "kim01@example.com", 404, "SHARE_TARGET_NOT_FOUND"},
		{"없는 식별자(탈퇴·인증 대기 포함)", "ghost_x", 404, "SHARE_TARGET_NOT_FOUND"},
		{"자기 식별자", "alice_a", 422, "SELF_SHARE_REQUEST"},
	}
	var notFoundBody string
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := f.do(http.MethodGet, "/api/v1/share-targets/"+tc.login, "")
			if tc.code != "" {
				problem(t, w, tc.status, tc.code)
			}
			switch tc.status {
			case 200:
				if got := decode(t, w); len(got) != 1 || got["displayName"] != "김민호" {
					t.Errorf("본문 = %v, 표시 이름만 준다(Q-89)", got)
				}
			case 404: // 구분 불가: 본문 구성이 같다(오류 코드 외 요청 ID·instance 제외).
				var p map[string]any
				_ = json.Unmarshal(w.Body.Bytes(), &p)
				delete(p, "requestId")
				delete(p, "instance")
				b, _ := json.Marshal(p)
				if notFoundBody == "" {
					notFoundBody = string(b)
				} else if notFoundBody != string(b) {
					t.Errorf("404 본문이 다르다: %s vs %s", notFoundBody, b)
				}
			}
		})
	}
}

func TestFindTargetHTTP_Unauthenticated(t *testing.T) {
	f := newFixture(t)
	problem(t, f.do(http.MethodGet, "/api/v1/share-targets/kim01", "", "Authorization", ""), 401, "UNAUTHENTICATED")
}

func TestCreateHTTP_AC52_AC53_BR33_ResponseAndConflict(t *testing.T) {
	f := newFixture(t)
	w := f.do(http.MethodPost, "/api/v1/share-requests", createBody("kim01", "  디자인 마감 일정을 맞추려고 합니다 "))
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	got := decode(t, w)
	sharer, _ := got["sharer"].(map[string]any)
	if got["status"] != "PENDING" || got["message"] != "디자인 마감 일정을 맞추려고 합니다" ||
		got["requestedAt"] != "2027-03-10T09:00:00-05:00" || got["expiresAt"] != "2027-03-17T10:00:00-04:00" {
		t.Errorf("body = %v", got)
	}
	if sharer["displayName"] != "김민호" || sharer["loginId"] != nil || sharer["withdrawn"] != false {
		t.Errorf("sharer = %v, 표시 이름만 있고 loginId는 null이다(Q-89)", sharer)
	}
	if _, err := uuid.Parse(got["id"].(string)); err != nil {
		t.Errorf("id = %v", got["id"])
	}
	problem(t, f.do(http.MethodPost, "/api/v1/share-requests", createBody("kim01", "다시")), 409, "SHARE_REQUEST_ALREADY_PENDING")
	// 반대 방향은 별개다.
	if w := f.do(http.MethodPost, "/api/v1/share-requests", createBody("alice_a", "맞요청"), "Authorization", "Bearer bob"); w.Code != 201 {
		t.Errorf("B→A: %d %s", w.Code, w.Body.String())
	}
}

func TestCreateHTTP_Errors(t *testing.T) {
	f := newFixture(t)
	p := problem(t, f.do(http.MethodPost, "/api/v1/share-requests", createBody("kim01", "   ")), 422, "VALIDATION_FAILED")
	if len(p.Errors) != 1 || p.Errors[0].Field != "message" || p.Errors[0].Code != "REQUIRED" {
		t.Errorf("errors = %+v", p.Errors)
	}
	p = problem(t, f.do(http.MethodPost, "/api/v1/share-requests", createBody("kim01", strings.Repeat("가", 201))), 422, "VALIDATION_FAILED")
	if len(p.Errors) != 1 || p.Errors[0].Code != "LENGTH_OUT_OF_RANGE" {
		t.Errorf("errors = %+v", p.Errors)
	}
	problem(t, f.do(http.MethodPost, "/api/v1/share-requests", createBody("kim", "안녕")), 404, "SHARE_TARGET_NOT_FOUND")
	problem(t, f.do(http.MethodPost, "/api/v1/share-requests", createBody("alice_a", "나에게")), 422, "SELF_SHARE_REQUEST")
	problem(t, f.do(http.MethodPost, "/api/v1/share-requests", "{not json"), 400, "MALFORMED_REQUEST")
	problem(t, f.do(http.MethodPost, "/api/v1/share-requests", createBody("kim01", "안녕"), "X-TCalendar-CSRF", ""), 403, "CSRF_REJECTED")
	if len(f.repo.rows) != 0 {
		t.Errorf("오류 요청이 저장됐다: %d건", len(f.repo.rows))
	}
}

func TestRateLimitHTTP_Q224_EP60AndEP61ShareOneBucket(t *testing.T) {
	f := newFixture(t)
	for i := 1; i <= 10; i++ { // EP-60 5회 + EP-61 5회(서로 다른 결과여도 센다: 404, 422 포함)
		var w *httptest.ResponseRecorder
		if i%2 == 1 {
			w = f.do(http.MethodGet, "/api/v1/share-targets/kim", "")
		} else {
			w = f.do(http.MethodPost, "/api/v1/share-requests", createBody("kim", "안녕"))
		}
		if w.Code != http.StatusNotFound {
			t.Fatalf("%d번째: status = %d", i, w.Code)
		}
	}
	w := f.do(http.MethodGet, "/api/v1/share-targets/kim01", "")
	problem(t, w, 429, "RATE_LIMITED")
	if w.Header().Get("Retry-After") != "6" {
		t.Errorf("Retry-After = %q", w.Header().Get("Retry-After"))
	}
	problem(t, f.do(http.MethodPost, "/api/v1/share-requests", createBody("kim01", "안녕")), 429, "RATE_LIMITED")
	// 다른 회원과 같은 회원의 다른 엔드포인트(EP-62)는 영향이 없다.
	if w := f.do(http.MethodGet, "/api/v1/share-targets/kim01", "", "Authorization", "Bearer bob"); w.Code != 200 {
		t.Errorf("bob: %d", w.Code)
	}
	if w := f.do(http.MethodGet, "/api/v1/share-requests/sent", ""); w.Code != 200 {
		t.Errorf("EP-62: %d", w.Code)
	}
	f.clk.Advance(6 * time.Second) // 토큰 1개 충전
	if w := f.do(http.MethodGet, "/api/v1/share-targets/kim01", ""); w.Code != 200 {
		t.Errorf("충전 뒤: %d", w.Code)
	}
}

func seed(f *fixture, requester, sharer uuid.UUID, at time.Time, status domain.ShareRequestStatus) domain.ShareRequest {
	msg, _ := domain.NewRequestMessage("부탁")
	q, _ := domain.NewShareRequest(uuid.NewV7(), requester, sharer, msg, at)
	q.Status = status
	f.repo.rows = append(f.repo.rows, q)
	return q
}

func TestListSentHTTP_AC55_Q90_Q205(t *testing.T) {
	f := newFixture(t)
	overdue := seed(f, aliceID, kim01ID, t0.Add(-200*time.Hour), domain.ShareRequestPending)
	for i := 0; i < 100; i++ {
		seed(f, aliceID, bobID, t0.Add(-time.Duration(i)*time.Minute), domain.ShareRequestApproved)
	}
	seed(f, bobID, aliceID, t0, domain.ShareRequestPending) // 남의 요청은 안 보인다

	w := f.do(http.MethodGet, "/api/v1/share-requests/sent", "")
	if w.Code != 200 {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	first := decode(t, w)
	items := first["items"].([]any)
	next, _ := first["nextCursor"].(string)
	meta := first["meta"].(map[string]any)
	if len(items) != 100 || next == "" {
		t.Fatalf("items=%d next=%q", len(items), next)
	}
	if meta["timeZone"] != "America/New_York" || meta["asOf"] != "2027-03-10T09:00:00-05:00" {
		t.Errorf("meta = %v", meta)
	}

	f.clk.Advance(time.Hour)
	second := decode(t, f.do(http.MethodGet, "/api/v1/share-requests/sent?cursor="+next, ""))
	items2 := second["items"].([]any)
	if len(items2) != 1 || second["nextCursor"] != nil {
		t.Fatalf("2쪽 = %v", second)
	}
	last := items2[0].(map[string]any)
	if last["id"] != overdue.ID.String() || last["status"] != "EXPIRED" {
		t.Errorf("기한 지난 PENDING은 EXPIRED여야 한다: %v", last)
	}
	if second["meta"].(map[string]any)["asOf"] != "2027-03-10T09:00:00-05:00" {
		t.Errorf("2쪽 asOf는 첫 쪽 시각이어야 한다: %v", second["meta"])
	}
	if sh := last["sharer"].(map[string]any); sh["displayName"] != "김민호" || sh["loginId"] != nil {
		t.Errorf("sharer = %v", sh)
	}

	problem(t, f.do(http.MethodGet, "/api/v1/share-requests/sent?cursor=garbage", ""), 400, "INVALID_CURSOR")
	empty := decode(t, f.do(http.MethodGet, "/api/v1/share-requests/sent", "", "Authorization", "Bearer bob"))
	if len(empty["items"].([]any)) != 1 {
		t.Errorf("bob 목록 = %v", empty)
	}
}

func TestListSentHTTP_EmptyListIsArray(t *testing.T) {
	f := newFixture(t)
	w := f.do(http.MethodGet, "/api/v1/share-requests/sent", "")
	if !strings.Contains(w.Body.String(), `"items":[]`) || !strings.Contains(w.Body.String(), `"nextCursor":null`) {
		t.Errorf("body = %s", w.Body.String())
	}
}

func TestCancelHTTP_AC56_AC62_BR34(t *testing.T) {
	f := newFixture(t)
	pending := seed(f, aliceID, kim01ID, t0, domain.ShareRequestPending)
	approved := seed(f, aliceID, bobID, t0, domain.ShareRequestApproved)
	stale := seed(f, aliceID, uuid.NewV7(), t0.Add(-169*time.Hour), domain.ShareRequestPending)
	theirs := seed(f, bobID, kim01ID, t0, domain.ShareRequestPending)
	path := func(id uuid.UUID) string { return "/api/v1/share-requests/" + id.String() + "/cancellation" }

	w := f.do(http.MethodPost, path(pending.ID), "")
	if w.Code != 200 {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	if got := decode(t, w); got["status"] != "CANCELED" || got["id"] != pending.ID.String() {
		t.Errorf("body = %v", got)
	}
	problem(t, f.do(http.MethodPost, path(approved.ID), ""), 409, "SHARE_REQUEST_NOT_PENDING")
	problem(t, f.do(http.MethodPost, path(stale.ID), ""), 409, "SHARE_REQUEST_EXPIRED")
	problem(t, f.do(http.MethodPost, path(theirs.ID), ""), 404, "SHARE_REQUEST_NOT_FOUND")
	problem(t, f.do(http.MethodPost, path(uuid.NewV7()), ""), 404, "SHARE_REQUEST_NOT_FOUND")
	problem(t, f.do(http.MethodPost, "/api/v1/share-requests/not-a-uuid/cancellation", ""), 400, "MALFORMED_REQUEST")
	problem(t, f.do(http.MethodPost, path(pending.ID), "", "X-TCalendar-CSRF", ""), 403, "CSRF_REJECTED")
	if f.repo.rows[3].Status != domain.ShareRequestPending {
		t.Error("남의 요청이 취소됐다")
	}
}
