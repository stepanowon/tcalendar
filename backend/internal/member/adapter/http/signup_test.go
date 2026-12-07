package http_test

// 가입(EP-10)과 가입 인증(EP-12) HTTP 시험(BE-11, API 설계 2.11절·4장, TEST-03).
// 공통 미들웨어(오류 형식, CSRF)가 붙은 httpx.NewServer 위에 핸들러를 얹고, app.Signup은 메모리 가짜 포트로 조립한다.
// 실제 DB를 거치는 같은 시나리오는 member/app의 signup_integration_test.go가 맡는다.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/gin-gonic/gin"

	memberhttp "tcalendar/backend/internal/member/adapter/http"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
)

const (
	hOrigin = "https://tcalendar.example"
	hPass   = "Passw0rd123"
)

var hNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

// ---------------------------------------------------------------------
// 메모리 가짜 포트(트랜잭션 없음: 시험이 오류 시 되돌림을 보지 않는다)
// ---------------------------------------------------------------------

type hStore struct {
	members map[uuid.UUID]domain.Member
	links   map[uuid.UUID]app.LinkRecord
	recs    []hRec
	jobs    []app.MailKind
	failing bool // 메일 작업 등록이 실패한다
}

type hRec struct {
	member uuid.UUID
	kind   app.MailKind
	at     time.Time
}

func newStore() *hStore {
	return &hStore{members: map[uuid.UUID]domain.Member{}, links: map[uuid.UUID]app.LinkRecord{}}
}

func (s *hStore) seed(loginID, email string, status domain.MemberStatus, registered time.Time) domain.Member {
	id, _ := domain.NewLoginID(loginID)
	m := domain.Member{ID: uuid.NewV7(), LoginID: id, Status: status, RegisteredAt: registered}
	if status != domain.StatusWithdrawn {
		m.Email, _ = domain.NewEmail(email)
	}
	s.members[m.ID] = m
	return m
}

func (s *hStore) byLogin(loginID string) (domain.Member, bool) {
	for _, m := range s.members {
		if m.LoginID.String() == loginID {
			return m, true
		}
	}
	return domain.Member{}, false
}

// issueLink는 가입 인증 링크 레코드를 만들고 값의 해시를 기록한다(워커의 일).
func (s *hStore) issueLink(memberID uuid.UUID, token string, issuedAt time.Time, purpose domain.LinkPurpose) {
	link, _ := domain.NewLink(purpose, domain.Email{}, issuedAt)
	s.links[uuid.NewV7()] = app.LinkRecord{ID: uuid.NewV7(), MemberID: memberID, TokenHash: auth.HashSecret(token), Link: link}
}

type hTx struct{}

func (hTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

type hMembers struct {
	app.Members
	s *hStore
}

func (f hMembers) DeleteExpiredPendingByLoginID(_ context.Context, id domain.LoginID, now time.Time) (bool, error) {
	for k, m := range f.s.members {
		if m.LoginID == id && m.VerificationExpired(now) {
			delete(f.s.members, k)
			return true, nil
		}
	}
	return false, nil
}

func (f hMembers) Create(_ context.Context, m domain.Member) (domain.Member, error) {
	if _, dup := f.s.byLogin(m.LoginID.String()); dup {
		return domain.Member{}, domain.ErrLoginIDUnavailable
	}
	f.s.members[m.ID] = m
	return m, nil
}

func (f hMembers) LockActiveByEmail(_ context.Context, e domain.Email) (domain.Member, error) {
	for _, m := range f.s.members {
		if m.Status == domain.StatusActive && m.Email.Key() == e.Key() {
			return m, nil
		}
	}
	return domain.Member{}, app.ErrNotFound
}

func (f hMembers) Activate(_ context.Context, id uuid.UUID, now time.Time) error {
	m, ok := f.s.members[id]
	if !ok || m.Status != domain.StatusPendingVerification || m.VerificationExpired(now) {
		return app.ErrNotUpdated
	}
	m.Status, m.ActivatedAt = domain.StatusActive, now
	f.s.members[id] = m
	return nil
}

type hLinks struct {
	app.Links
	s *hStore
}

func (f hLinks) Create(_ context.Context, rec app.LinkRecord) (app.LinkRecord, error) {
	f.s.links[rec.ID] = rec
	return rec, nil
}

func (f hLinks) Use(_ context.Context, hash []byte, p domain.LinkPurpose, now time.Time) (app.LinkRecord, error) {
	for id, rec := range f.s.links {
		if rec.TokenHash != nil && auth.EqualHash(rec.TokenHash, hash) && rec.Purpose == p && rec.Check(now) == nil {
			rec.UsedAt = &now
			f.s.links[id] = rec
			return rec, nil
		}
	}
	return app.LinkRecord{}, app.ErrNotFound
}

type hRecords struct {
	app.MailRecords
	s *hStore
}

func (f hRecords) CountRecent(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) (int, error) {
	n := 0
	for _, r := range f.s.recs {
		if r.member == id && r.kind == kind && r.at.After(now.Add(-time.Hour)) {
			n++
		}
	}
	return n, nil
}

func (f hRecords) Record(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) error {
	f.s.recs = append(f.s.recs, hRec{id, kind, now})
	return nil
}

type hMail struct{ s *hStore }

func (f hMail) EnqueueMail(_ context.Context, kind app.MailKind, _ uuid.UUID, _ string) error {
	if f.s.failing {
		return errors.New("queue down: secret-detail")
	}
	f.s.jobs = append(f.s.jobs, kind)
	return nil
}

type hEvents struct{}

func (hEvents) MemberActivated(context.Context, uuid.UUID, time.Time) error { return nil }

type hHasher struct{}

func (hHasher) Hash(context.Context, string) (string, error) { return "$argon2id$fake", nil }

type hSecrets struct{}

func (hSecrets) Hash(s string) []byte { return auth.HashSecret(s) }

type hEnv struct {
	s   *hStore
	clk *clock.Fixed
	h   nethttp.Handler
}

func newHEnv(t *testing.T, limiter func(clock.Clock) *httpx.RateLimiter) *hEnv {
	t.Helper()
	s := newStore()
	clk := clock.NewFixed(hNow)
	svc := app.NewSignup(app.SignupDeps{
		Tx: hTx{}, Members: hMembers{s: s}, Links: hLinks{s: s}, MailRecords: hRecords{s: s},
		Hasher: hHasher{}, Secrets: hSecrets{}, Mail: hMail{s: s}, Events: hEvents{}, Clock: clk,
	})
	var lim *httpx.RateLimiter
	if limiter != nil {
		lim = limiter(clk)
	}
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: clk, PublicOrigin: hOrigin,
	})
	if err != nil {
		t.Fatal(err)
	}
	memberhttp.NewSignupHandler(svc, lim).Register(srv.Public)
	return &hEnv{s: s, clk: clk, h: srv.Handler}
}

// ---------------------------------------------------------------------
// 요청 도우미
// ---------------------------------------------------------------------

type hResp struct {
	Code   int
	Header nethttp.Header
	Body   []byte
}

func (r hResp) problem(t *testing.T) (code string, fields []map[string]any) {
	t.Helper()
	var p struct {
		Code   string           `json:"code"`
		Type   string           `json:"type"`
		Status int              `json:"status"`
		Errors []map[string]any `json:"errors"`
	}
	if err := json.Unmarshal(r.Body, &p); err != nil {
		t.Fatalf("Problem JSON이 아니다: %q", r.Body)
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/problem+json") || p.Status != r.Code ||
		p.Type != "urn:tcalendar:error:"+p.Code {
		t.Errorf("Problem 형식이 어긋났다: %s %s", r.Header.Get("Content-Type"), r.Body)
	}
	return p.Code, p.Errors
}

func (e *hEnv) do(path string, body any, mod func(*nethttp.Request)) hResp {
	var raw []byte
	switch b := body.(type) {
	case string:
		raw = []byte(b)
	default:
		raw, _ = json.Marshal(b)
	}
	req := httptest.NewRequest(nethttp.MethodPost, "/api/v1"+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", hOrigin)
	req.Header.Set("X-TCalendar-CSRF", "1")
	if mod != nil {
		mod(req)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return hResp{Code: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

func (e *hEnv) signup(loginID, email string) hResp {
	return e.do("/signups", map[string]string{
		"loginId": loginID, "email": email, "password": hPass, "displayName": "표시", "timeZone": "Asia/Seoul",
	}, nil)
}

func (e *hEnv) verify(token string) hResp {
	return e.do("/signups/verifications", map[string]string{"token": token}, nil)
}

func hHeadersWithoutRequestID(h nethttp.Header) nethttp.Header {
	out := h.Clone()
	out.Del("X-Request-Id")
	return out
}

func hSameHeaders(a, b nethttp.Header) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !slices.Equal(v, b[k]) {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------
// EP-10: 존재 비노출(완료 조건 1)
// ---------------------------------------------------------------------

func TestSignupHTTP_AC66_AC84_BR54_BothBranchesRespondIdentically(t *testing.T) {
	free := newHEnv(t, nil)
	taken := newHEnv(t, nil)
	taken.s.seed("holder01", "holder@example.com", domain.StatusActive, hNow.Add(-time.Hour))
	limited := newHEnv(t, nil)
	holder := limited.s.seed("holder01", "holder@example.com", domain.StatusActive, hNow.Add(-time.Hour))
	for range app.MailRequestLimit {
		limited.s.recs = append(limited.s.recs, hRec{holder.ID, app.MailEmailInUseNotice, hNow.Add(-time.Minute)})
	}

	rFree := free.signup("newuser1", "holder@example.com")
	rTaken := taken.signup("newuser1", "holder@example.com")
	rLimited := limited.signup("newuser1", "holder@example.com")

	for name, r := range map[string]hResp{"free": rFree, "taken": rTaken, "limited": rLimited} {
		if r.Code != nethttp.StatusAccepted {
			t.Fatalf("%s: 상태 = %d %s, 기대 202", name, r.Code, r.Body)
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			t.Errorf("%s: Content-Type = %q", name, r.Header.Get("Content-Type"))
		}
	}
	// 같은 입력이면 본문이 바이트까지 같다(분기 정보가 없다).
	if !bytes.Equal(rFree.Body, rTaken.Body) || !bytes.Equal(rFree.Body, rLimited.Body) {
		t.Errorf("본문이 다르다:\n%s\n%s\n%s", rFree.Body, rTaken.Body, rLimited.Body)
	}
	for name, r := range map[string]hResp{"taken": rTaken, "limited": rLimited} {
		if !hSameHeaders(hHeadersWithoutRequestID(rFree.Header), hHeadersWithoutRequestID(r.Header)) {
			t.Errorf("%s: 헤더가 다르다: %v vs %v", name, rFree.Header, r.Header)
		}
	}
	var body map[string]any
	_ = json.Unmarshal(rFree.Body, &body)
	if len(body) != 3 || body["loginId"] != "newuser1" || body["email"] != "holder@example.com" || body["timeZone"] != "Asia/Seoul" {
		t.Errorf("본문 = %v, 기대 loginId·email·timeZone 3개 키", body)
	}
	for _, k := range []string{"password", "displayName", "status", "id", "memberId"} {
		if _, ok := body[k]; ok {
			t.Errorf("본문에 %q가 있다", k)
		}
	}

	// 셋 다 인증 대기 가입이 생기고, 메일 작업 종류만 다르다(한도 초과는 작업 없음).
	for name, e := range map[string]*hEnv{"free": free, "taken": taken, "limited": limited} {
		if m, ok := e.s.byLogin("newuser1"); !ok || m.Status != domain.StatusPendingVerification {
			t.Errorf("%s: 인증 대기 가입이 없다", name)
		}
	}
	if !slices.Equal(free.s.jobs, []app.MailKind{app.MailSignupVerification}) ||
		!slices.Equal(taken.s.jobs, []app.MailKind{app.MailEmailInUseNotice}) || len(limited.s.jobs) != 0 {
		t.Errorf("작업: free=%v taken=%v limited=%v", free.s.jobs, taken.s.jobs, limited.s.jobs)
	}
}

func TestSignupHTTP_BR54_ResponseEmailIsInputAsTypedTrimmed(t *testing.T) {
	e := newHEnv(t, nil)
	r := e.do("/signups", map[string]string{
		"loginId": "newuser1", "email": "  Mixed.Case@Example.com ", "password": hPass, "displayName": "표시",
	}, nil)
	var body map[string]string
	_ = json.Unmarshal(r.Body, &body)
	if r.Code != 202 || body["email"] != "Mixed.Case@Example.com" || body["timeZone"] != "UTC" {
		t.Errorf("응답 = %d %s", r.Code, r.Body)
	}
}

// ---------------------------------------------------------------------
// EP-10: 식별자 사용 불가(완료 조건 2)
// ---------------------------------------------------------------------

func TestSignupHTTP_AC02_AC69_BR50_LoginIDUnavailable(t *testing.T) {
	ttl := domain.UnverifiedRegistrationTTL
	tests := []struct {
		name       string
		status     domain.MemberStatus
		registered time.Time
		want       int
	}{
		{"활성 회원", domain.StatusActive, hNow.Add(-ttl - time.Hour), 409},
		{"인증 대기 회원", domain.StatusPendingVerification, hNow.Add(-time.Hour), 409},
		{"탈퇴 회원", domain.StatusWithdrawn, hNow.Add(-ttl - time.Hour), 409},
		{"가입 + 168시간 1초 전", domain.StatusPendingVerification, hNow.Add(-ttl + time.Second), 409},
		{"가입 + 168시간 정각", domain.StatusPendingVerification, hNow.Add(-ttl), 202},
		{"가입 + 168시간 1초 후", domain.StatusPendingVerification, hNow.Add(-ttl - time.Second), 202},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newHEnv(t, nil)
			e.s.seed("sameid01", "other@example.com", tc.status, tc.registered)
			r := e.signup("sameid01", "new@example.com")
			if r.Code != tc.want {
				t.Fatalf("상태 = %d %s, 기대 %d", r.Code, r.Body, tc.want)
			}
			if tc.want == 409 {
				if code, _ := r.problem(t); code != "LOGIN_ID_UNAVAILABLE" {
					t.Errorf("code = %s", code)
				}
				if len(e.s.jobs) != 0 {
					t.Error("거절된 가입이 메일 작업을 등록했다")
				}
			}
		})
	}
}

// ---------------------------------------------------------------------
// EP-10: 검증·요청 형식·제한
// ---------------------------------------------------------------------

func TestSignupHTTP_EP10_ValidationErrorsUseFieldErrorFormat(t *testing.T) {
	e := newHEnv(t, nil)
	e.s.seed("takenid1", "x@example.com", domain.StatusActive, hNow)
	// 식별자가 이미 쓰이고 있어도 형식 오류가 먼저 나오며 사용 여부는 드러나지 않는다.
	r := e.do("/signups", map[string]string{"loginId": "takenid1", "email": "nope", "password": "short"}, nil)
	if r.Code != 422 {
		t.Fatalf("상태 = %d %s, 기대 422", r.Code, r.Body)
	}
	code, fields := r.problem(t)
	if code != "VALIDATION_FAILED" {
		t.Errorf("code = %s", code)
	}
	got := map[string]string{}
	for _, f := range fields {
		got[f["field"].(string)] = f["code"].(string)
	}
	want := map[string]string{
		"email": "FORMAT_INVALID", "displayName": "REQUIRED",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("필드 %s = %q, 기대 %q (전체 %v)", k, got[k], v, got)
		}
	}
	if got["password"] == "" {
		t.Errorf("password 오류가 없다: %v", got)
	}
	if _, ok := got["loginId"]; ok {
		t.Errorf("올바른 loginId에 오류가 붙었다: %v", got)
	}
	if len(e.s.jobs) != 0 {
		t.Error("검증 실패 요청이 일을 했다")
	}

	// 길이 오류는 params를 싣는다.
	r = e.do("/signups", map[string]string{"loginId": "ab", "email": "a@example.com", "password": hPass, "displayName": "x"}, nil)
	_, fields = r.problem(t)
	if r.Code != 422 || len(fields) != 1 || fields[0]["field"] != "loginId" {
		t.Errorf("응답 = %d %s", r.Code, r.Body)
	}
}

func TestSignupHTTP_EP10_MalformedAndUnknownFields(t *testing.T) {
	e := newHEnv(t, nil)
	tests := []struct {
		name string
		path string
		body string
		mod  func(*nethttp.Request)
	}{
		{"깨진 JSON", "/signups", `{"loginId":`, nil},
		{"JSON 뒤 쓰레기", "/signups", `{} {}`, nil},
		{"빈 본문", "/signups", ``, nil},
		{"타입 불일치", "/signups", `{"loginId": 12}`, nil},
		{"다른 Content-Type", "/signups", `{}`, func(r *nethttp.Request) { r.Header.Set("Content-Type", "text/plain") }},
		{"인증 깨진 JSON", "/signups/verifications", `{"token":`, nil},
		{"인증 타입 불일치", "/signups/verifications", `{"token": 5}`, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := e.do(tc.path, tc.body, tc.mod)
			if code, _ := r.problem(t); r.Code != 400 || code != "MALFORMED_REQUEST" {
				t.Errorf("응답 = %d %s", r.Code, r.Body)
			}
		})
	}
	// 모르는 필드는 무시한다(Q-201).
	r := e.do("/signups", `{"loginId":"newuser1","email":"a@example.com","password":"`+hPass+`","displayName":"표시","extra":1,"status":"ACTIVE"}`, nil)
	if r.Code != 202 {
		t.Errorf("모르는 필드 = %d %s", r.Code, r.Body)
	}
	if m, _ := e.s.byLogin("newuser1"); m.Status != domain.StatusPendingVerification {
		t.Errorf("요청의 status 필드가 반영됐다: %s", m.Status)
	}
}

func TestSignupHTTP_Q132_CSRFGuardOnPublicPosts(t *testing.T) {
	e := newHEnv(t, nil)
	for _, path := range []string{"/signups", "/signups/verifications"} {
		r := e.do(path, "{}", func(r *nethttp.Request) { r.Header.Del("X-TCalendar-CSRF") })
		if code, _ := r.problem(t); r.Code != 403 || code != "CSRF_REJECTED" {
			t.Errorf("%s: %d %s", path, r.Code, r.Body)
		}
	}
}

func TestSignupHTTP_Q132_IPRateLimitCoversBothEndpoints(t *testing.T) {
	e := newHEnv(t, func(c clock.Clock) *httpx.RateLimiter { return httpx.NewRateLimiter(c, 2, time.Minute) })
	if r := e.signup("newuser1", "a@example.com"); r.Code != 202 {
		t.Fatalf("1번째 = %d %s", r.Code, r.Body)
	}
	if r := e.verify("unknown-token"); r.Code != 400 {
		t.Fatalf("2번째 = %d %s", r.Code, r.Body)
	}
	for _, r := range []hResp{e.signup("newuser2", "b@example.com"), e.verify("x")} {
		code, _ := r.problem(t)
		if r.Code != 429 || code != "RATE_LIMITED" || r.Header.Get("Retry-After") == "" {
			t.Errorf("제한 초과 = %d %s %v", r.Code, r.Body, r.Header)
		}
	}
	if _, ok := e.s.byLogin("newuser2"); ok {
		t.Error("제한된 요청이 가입을 만들었다")
	}
	// 시간이 지나면 풀린다.
	e.clk.Set(hNow.Add(time.Minute))
	if r := e.signup("newuser2", "b@example.com"); r.Code != 202 {
		t.Errorf("토큰 보충 뒤 = %d %s", r.Code, r.Body)
	}
	// 다른 IP는 따로 센다.
	r := e.do("/signups", map[string]string{"loginId": "newuser3", "email": "c@example.com", "password": hPass, "displayName": "표시"},
		func(r *nethttp.Request) { r.RemoteAddr = "198.51.100.7:4000" })
	if r.Code != 202 {
		t.Errorf("다른 IP = %d %s", r.Code, r.Body)
	}
}

func TestSignupHTTP_NFR21_InternalErrorsDoNotLeak(t *testing.T) {
	e := newHEnv(t, nil)
	e.s.failing = true
	r := e.signup("newuser1", "a@example.com")
	code, _ := r.problem(t)
	if r.Code != 500 || code != "INTERNAL_ERROR" || strings.Contains(string(r.Body), "secret-detail") {
		t.Errorf("응답 = %d %s", r.Code, r.Body)
	}
}

// ---------------------------------------------------------------------
// EP-12: 가입 인증(완료 조건 3)
// ---------------------------------------------------------------------

func TestVerifyHTTP_AC67_Q114_ValidLinkReturns204WithoutTokens(t *testing.T) {
	e := newHEnv(t, nil)
	m := e.s.seed("newuser1", "a@example.com", domain.StatusPendingVerification, hNow.Add(-time.Hour))
	e.s.issueLink(m.ID, "token-value-001", hNow.Add(-time.Hour), domain.LinkSignupVerification)

	r := e.verify("token-value-001")
	if r.Code != nethttp.StatusNoContent || len(r.Body) != 0 {
		t.Fatalf("응답 = %d %q, 기대 204 빈 본문", r.Code, r.Body)
	}
	for _, h := range []string{"Set-Cookie", "Authorization", "Content-Type"} {
		if v := r.Header.Get(h); v != "" {
			t.Errorf("헤더 %s = %q, 기대 없음", h, v)
		}
	}
	if got := e.s.members[m.ID]; got.Status != domain.StatusActive {
		t.Errorf("회원 상태 = %s", got.Status)
	}
	// 1회용: 다시 쓰면 LINK_INVALID.
	r = e.verify("token-value-001")
	if code, _ := r.problem(t); r.Code != 400 || code != "LINK_INVALID" {
		t.Errorf("재사용 = %d %s", r.Code, r.Body)
	}
}

func TestVerifyHTTP_AC67_Q163_InvalidLinksAllLookTheSame(t *testing.T) {
	ttl := domain.VerificationLinkTTL
	tests := []struct {
		name  string
		setup func(e *hEnv, m domain.Member)
		token string
	}{
		{"만료(발급 + 24시간 정각)", func(e *hEnv, m domain.Member) {
			e.s.issueLink(m.ID, "tok-1", hNow.Add(-ttl), domain.LinkSignupVerification)
		}, "tok-1"},
		{"모르는 값", func(e *hEnv, m domain.Member) {
			e.s.issueLink(m.ID, "tok-1", hNow, domain.LinkSignupVerification)
		}, "tok-other"},
		{"빈 값", func(e *hEnv, m domain.Member) {}, ""},
		{"공백만", func(e *hEnv, m domain.Member) {}, "   "},
		{"다른 용도 링크", func(e *hEnv, m domain.Member) {
			e.s.issueLink(m.ID, "tok-1", hNow, domain.LinkPasswordReset)
		}, "tok-1"},
		{"대체된 링크", func(e *hEnv, m domain.Member) {
			e.s.issueLink(m.ID, "tok-1", hNow, domain.LinkSignupVerification)
			for id, rec := range e.s.links {
				rec.Link = rec.Supersede(hNow)
				e.s.links[id] = rec
			}
		}, "tok-1"},
	}
	var first hResp
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newHEnv(t, nil)
			m := e.s.seed("newuser1", "a@example.com", domain.StatusPendingVerification, hNow.Add(-time.Hour))
			tc.setup(e, m)
			r := e.verify(tc.token)
			code, _ := r.problem(t)
			if r.Code != 400 || code != "LINK_INVALID" || r.Header.Get("Set-Cookie") != "" {
				t.Fatalf("응답 = %d %s", r.Code, r.Body)
			}
			if got := e.s.members[m.ID]; got.Status != domain.StatusPendingVerification {
				t.Errorf("회원 상태 = %s", got.Status)
			}
			// 사유를 구분할 수 없다: requestId·instance 말고는 본문이 같다.
			if i == 0 {
				first = r
				return
			}
			norm := func(b []byte) string {
				var m map[string]any
				_ = json.Unmarshal(b, &m)
				delete(m, "requestId")
				out, _ := json.Marshal(m)
				return string(out)
			}
			if norm(first.Body) != norm(r.Body) {
				t.Errorf("본문이 다르다:\n%s\n%s", first.Body, r.Body)
			}
		})
	}
}

func TestVerifyHTTP_AC67_ExpiryBoundary(t *testing.T) {
	e := newHEnv(t, nil)
	m := e.s.seed("newuser1", "a@example.com", domain.StatusPendingVerification, hNow)
	e.s.issueLink(m.ID, "tok-edge", hNow, domain.LinkSignupVerification)

	e.clk.Set(hNow.Add(domain.VerificationLinkTTL))
	if r := e.verify("tok-edge"); r.Code != 400 {
		t.Errorf("발급 + 24시간 정각 = %d, 기대 400", r.Code)
	}
	e.clk.Set(hNow.Add(domain.VerificationLinkTTL - time.Second))
	if r := e.verify("tok-edge"); r.Code != 204 {
		t.Errorf("발급 + 24시간 1초 전 = %d %s, 기대 204", r.Code, r.Body)
	}
}
