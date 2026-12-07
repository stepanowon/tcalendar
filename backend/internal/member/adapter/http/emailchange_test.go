package http_test

// 이메일 변경 요청(EP-23)과 변경 인증(EP-13) HTTP 시험(BE-17, API 설계 2.9절·2.11절·EP-13·EP-23, TEST-03).
// 공통 미들웨어(오류 형식, CSRF, 인증)가 붙은 httpx.NewServer 위에 핸들러를 등록하고, 토큰은 실제 auth.Tokens다.
// 저장소 포트는 resend_test.go의 메모리 가짜(rhStore)를 재사용한다. 실제 DB 위의 시나리오는 member/app의
// emailchange_integration_test.go가 맡는다.

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	memberhttp "tcalendar/backend/internal/member/adapter/http"
	"tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
)

// ehMembers는 다시 보내기 시험의 회원 가짜에 인증 미들웨어·이메일 변경이 쓰는 연산을 더한다.
type ehMembers struct{ rhMembers }

func (f ehMembers) ByID(_ context.Context, id uuid.UUID) (domain.Member, error) {
	if m, ok := f.s.members[id]; ok {
		return m, nil
	}
	return domain.Member{}, app.ErrNotFound
}

func (f ehMembers) ChangeEmail(_ context.Context, id uuid.UUID, e domain.Email, _ time.Time) error {
	m, ok := f.s.members[id]
	if !ok || m.Status != domain.StatusActive {
		return app.ErrNotUpdated
	}
	m.Email = e
	f.s.members[id] = m
	return nil
}

type ehLinks struct{ rhLinks }

func (f ehLinks) find(hash []byte, p domain.LinkPurpose, now time.Time) (uuid.UUID, app.LinkRecord, bool) {
	for id, rec := range f.s.links {
		if rec.Purpose == p && auth.EqualHash(rec.TokenHash, hash) && rec.Check(now) == nil {
			return id, rec, true
		}
	}
	return uuid.UUID{}, app.LinkRecord{}, false
}

func (f ehLinks) FindValid(_ context.Context, hash []byte, p domain.LinkPurpose, now time.Time) (app.LinkRecord, error) {
	if _, rec, ok := f.find(hash, p, now); ok {
		return rec, nil
	}
	return app.LinkRecord{}, app.ErrNotFound
}

func (f ehLinks) Use(_ context.Context, hash []byte, p domain.LinkPurpose, now time.Time) (app.LinkRecord, error) {
	id, rec, ok := f.find(hash, p, now)
	if !ok {
		return app.LinkRecord{}, app.ErrNotFound
	}
	rec.UsedAt = &now
	f.s.links[id] = rec
	return rec, nil
}

// ehRecheck는 재확인 실패 계수 가짜다. 저장소의 계수 맵에 "recheck:<회원 ID>" 키로 둔다.
type ehRecheck struct {
	app.RecheckFailures
	s *rhStore
}

func (f ehRecheck) Get(_ context.Context, id uuid.UUID) (app.FailureCount, error) {
	fc, ok := f.s.failures["recheck:"+id.String()]
	if !ok {
		return app.FailureCount{}, app.ErrNotFound
	}
	return fc, nil
}

func (f ehRecheck) Record(_ context.Context, id uuid.UUID, now time.Time) (app.FailureCount, error) {
	k := "recheck:" + id.String()
	fc := f.s.failures[k]
	if fc.Count == 0 || !fc.LastFailedAt.Add(app.RecheckLockDuration).After(now) {
		fc.Count = 0
	}
	fc.Count++
	fc.LastFailedAt = now
	f.s.failures[k] = fc
	return fc, nil
}

func (f ehRecheck) Clear(_ context.Context, id uuid.UUID) error {
	delete(f.s.failures, "recheck:"+id.String())
	return nil
}

type ehSecrets struct{}

func (ehSecrets) Hash(s string) []byte { return auth.HashSecret(s) }

type ehEnv struct {
	s      *rhStore
	clk    *clock.Fixed
	tokens *auth.Tokens
	h      nethttp.Handler
}

func newEhEnv(t *testing.T, limiter func(clock.Clock) *httpx.RateLimiter) *ehEnv {
	t.Helper()
	s := &rhStore{
		members: map[uuid.UUID]domain.Member{}, links: map[uuid.UUID]app.LinkRecord{},
		failures: map[string]app.FailureCount{},
	}
	clk := clock.NewFixed(rhNow)
	tokens, err := auth.NewTokens(clk, auth.Key{ID: "k1", Secret: []byte(strings.Repeat("s", 32))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	members := ehMembers{rhMembers{s: s}}
	svc := app.NewEmailChange(app.EmailChangeDeps{
		Tx: rhTx{}, Members: members, Links: ehLinks{rhLinks{s: s}}, MailRecords: rhRecords{s: s},
		Secrets: ehSecrets{}, Mail: rhMail{s: s}, Clock: clk,
		Recheck: app.NewRecheck(app.RecheckDeps{Failures: ehRecheck{s: s}, Verifier: rhHasher{}, Clock: clk}),
	})
	var lim *httpx.RateLimiter
	if limiter != nil {
		lim = limiter(clk)
	}
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: clk, PublicOrigin: hOrigin,
		Authenticator: auth.NewAuthenticator(tokens, auth.MemberActiveFunc(api.NewMemberActive(rhTx{}, members))),
	})
	if err != nil {
		t.Fatal(err)
	}
	h := memberhttp.NewEmailChangeHandler(svc, lim)
	h.RegisterPublic(srv.Public)
	h.RegisterProtected(srv.Protected)
	return &ehEnv{s: s, clk: clk, tokens: tokens, h: srv.Handler}
}

// active는 활성 회원과 그 Access Token을 만든다.
func (e *ehEnv) active(t *testing.T, loginID, email string) (domain.Member, string) {
	t.Helper()
	m := e.s.seed(loginID, email, domain.StatusActive, rhNow.Add(-time.Hour))
	tok, _, err := e.tokens.IssueForSession(m.ID, uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}
	return m, tok
}

func (e *ehEnv) do(path string, body any, token string, mod func(*nethttp.Request)) hResp {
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
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if mod != nil {
		mod(req)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return hResp{Code: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

func (e *ehEnv) request(token, newEmail, pw string) hResp {
	return e.do("/me/email-changes", map[string]string{"newEmail": newEmail, "currentPassword": pw}, token, nil)
}

func (e *ehEnv) verify(token string) hResp {
	return e.do("/email-changes/verifications", map[string]string{"token": token}, "", nil)
}

func ehLive(e *ehEnv, memberID uuid.UUID) int {
	n := 0
	for _, l := range e.s.links {
		if l.MemberID == memberID && l.Purpose == domain.LinkEmailChange && l.Check(rhNow) == nil {
			n++
		}
	}
	return n
}

func TestEmailChangeHTTP_EP23_AC83_BR54_FreeAndTakenAddressesGetTheSame202(t *testing.T) {
	e := newEhEnv(t, nil)
	m, tok := e.active(t, "change_h", "old@example.com")
	e.active(t, "holder_h", "taken@example.com")

	rFree := e.request(tok, "free@example.com", rhPass)
	freeLinks := ehLive(e, m.ID)
	rTaken := e.request(tok, "TAKEN@example.com", rhPass)

	for name, r := range map[string]hResp{"free": rFree, "taken": rTaken} {
		if r.Code != nethttp.StatusAccepted || len(r.Body) != 0 {
			t.Errorf("%s: %d %q, 본문 없는 202여야 한다", name, r.Code, r.Body)
		}
		if len(r.Header.Values("Set-Cookie")) != 0 {
			t.Errorf("%s: 쿠키가 실렸다", name)
		}
	}
	a, b := rFree.Header.Clone(), rTaken.Header.Clone()
	a.Del("X-Request-Id")
	b.Del("X-Request-Id")
	if len(a) != len(b) || a.Get("Cache-Control") != b.Get("Cache-Control") || a.Get("Content-Type") != b.Get("Content-Type") {
		t.Errorf("헤더가 다르다: %v / %v", a, b)
	}
	// 앞의 요청은 변경 대기를 만들고, 사용 중 주소 요청은 이전 링크를 무효로 할 뿐 새 링크가 없다(Q-109).
	if freeLinks != 1 || ehLive(e, m.ID) != 0 {
		t.Errorf("변경 링크: 요청 뒤 %d, 사용 중 주소 요청 뒤 %d", freeLinks, ehLive(e, m.ID))
	}
	if got := e.s.members[m.ID].Email.String(); got != "old@example.com" {
		t.Errorf("이메일 = %q", got)
	}
	if len(e.s.jobs) != 2 || e.s.jobs[0] != app.MailEmailChangeRequest || e.s.jobs[1] != app.MailEmailInUseNotice {
		t.Errorf("작업 = %v", e.s.jobs)
	}
}

func TestEmailChangeHTTP_EP23_RequiresAuthAndCSRF(t *testing.T) {
	e := newEhEnv(t, nil)
	m, tok := e.active(t, "change_h", "old@example.com")

	for name, token := range map[string]string{"없음": "", "깨진 토큰": "not-a-jwt"} {
		r := e.request(token, "new@example.com", rhPass)
		if code, _ := r.problem(t); r.Code != 401 || code != "UNAUTHENTICATED" {
			t.Errorf("%s: %d %s", name, r.Code, code)
		}
	}
	for name, mod := range map[string]func(*nethttp.Request){
		"Origin 없음": func(r *nethttp.Request) { r.Header.Del("Origin") },
		"헤더 없음":     func(r *nethttp.Request) { r.Header.Del("X-TCalendar-CSRF") },
	} {
		r := e.do("/me/email-changes", map[string]string{"newEmail": "new@example.com", "currentPassword": rhPass}, tok, mod)
		if code, _ := r.problem(t); r.Code != 403 || code != "CSRF_REJECTED" {
			t.Errorf("%s: %d %s", name, r.Code, code)
		}
	}
	if len(e.s.links) != 0 || len(e.s.jobs) != 0 || len(e.s.recs) != 0 || e.s.members[m.ID].Email.String() != "old@example.com" {
		t.Error("거부된 요청이 상태를 바꿨다")
	}
}

func TestEmailChangeHTTP_EP23_ValidationAndMalformedRequests(t *testing.T) {
	e := newEhEnv(t, nil)
	_, tok := e.active(t, "change_h", "old@example.com")

	r := e.do("/me/email-changes", map[string]string{"newEmail": "nope"}, tok, nil)
	code, fields := r.problem(t)
	got := map[string]string{}
	for _, f := range fields {
		got[f["field"].(string)] = f["code"].(string)
	}
	if r.Code != 422 || code != "VALIDATION_FAILED" || got["newEmail"] != "FORMAT_INVALID" || got["currentPassword"] != "REQUIRED" || len(got) != 2 {
		t.Errorf("%d %s %v", r.Code, code, got)
	}
	for name, body := range map[string]string{"깨진 JSON": "{", "빈 본문": ""} {
		if r := e.do("/me/email-changes", body, tok, nil); r.Code != 400 {
			t.Errorf("%s: %d", name, r.Code)
		}
	}
}

func TestEmailChangeHTTP_EP23_Q107_Q223_Q110_ErrorsAndRetryAfter(t *testing.T) {
	e := newEhEnv(t, nil)
	m, tok := e.active(t, "change_h", "old@example.com")

	// 현재 비밀번호 틀림 403, 요청 기록에는 세지 않는다.
	if r := e.request(tok, "new@example.com", "Wr0ngPassw0rd"); r.Code != 403 {
		t.Fatalf("틀린 비밀번호 = %d", r.Code)
	} else if code, _ := r.problem(t); code != "CURRENT_PASSWORD_INCORRECT" {
		t.Errorf("code = %s", code)
	}
	if len(e.s.recs) != 0 {
		t.Error("재확인 실패가 요청 한도에 셌다")
	}
	// 연속 5회 실패 뒤 잠금 429 CURRENT_PASSWORD_LOCKED + Retry-After.
	for range app.RecheckFailureLimit - 1 {
		e.request(tok, "new@example.com", "Wr0ngPassw0rd")
	}
	r := e.request(tok, "new@example.com", rhPass)
	if code, _ := r.problem(t); r.Code != 429 || code != "CURRENT_PASSWORD_LOCKED" {
		t.Fatalf("잠금 = %d %s", r.Code, code)
	}
	if secs := rhRetryAfter(t, r); secs != int(app.RecheckLockDuration/time.Second) {
		t.Errorf("Retry-After = %d", secs)
	}
	// 잠금이 풀린 뒤 3회 요청 → 네 번째는 429 EMAIL_REQUEST_LIMITED + Retry-After.
	e.clk.Advance(app.RecheckLockDuration)
	tok, _, _ = e.tokens.IssueForSession(m.ID, uuid.NewV7()) // 15분이 지나 Access Token도 만료됐다
	for i := range app.MailRequestLimit {
		if r := e.request(tok, "new"+strconv.Itoa(i)+"@example.com", rhPass); r.Code != 202 {
			t.Fatalf("%d번째 = %d %s", i+1, r.Code, r.Body)
		}
	}
	jobs := len(e.s.jobs)
	r = e.request(tok, "another@example.com", rhPass)
	if code, _ := r.problem(t); r.Code != 429 || code != "EMAIL_REQUEST_LIMITED" {
		t.Fatalf("한도 = %d %s", r.Code, code)
	}
	if secs := rhRetryAfter(t, r); secs < 1 || secs > 3600 {
		t.Errorf("Retry-After = %d", secs)
	}
	if len(e.s.jobs) != jobs || ehLive(e, m.ID) != 1 {
		t.Error("한도에 걸린 요청이 작업·링크를 바꿨다")
	}
}

func TestEmailChangeHTTP_EP23_InternalErrorDoesNotLeak(t *testing.T) {
	e := newEhEnv(t, nil)
	_, tok := e.active(t, "change_h", "old@example.com")
	e.s.failing = true // 메일 작업 등록 실패
	r := e.request(tok, "new@example.com", rhPass)
	if r.Code != 500 || strings.Contains(string(r.Body), "secret-detail") {
		t.Errorf("%d %s", r.Code, r.Body)
	}
}

func TestEmailChangeHTTP_EP13_AC71_VerifyChangesEmailWithoutLoginAndWithoutCookies(t *testing.T) {
	e := newEhEnv(t, nil)
	m, tok := e.active(t, "change_h", "old@example.com")
	if r := e.request(tok, "New@Example.com", rhPass); r.Code != 202 {
		t.Fatalf("요청 = %d", r.Code)
	}
	for id, rec := range e.s.links { // 워커가 값을 기록한다
		rec.TokenHash = auth.HashSecret("tok-http")
		e.s.links[id] = rec
	}

	r := e.verify("tok-http") // Authorization 없이
	if r.Code != nethttp.StatusNoContent || len(r.Body) != 0 || len(r.Header.Values("Set-Cookie")) != 0 {
		t.Fatalf("%d %q %v", r.Code, r.Body, r.Header)
	}
	if got := e.s.members[m.ID].Email.String(); got != "New@Example.com" {
		t.Errorf("이메일 = %q", got)
	}
	// 같은 링크는 다시 쓸 수 없다. 형식이 다른 값·빈 값도 같은 400이다.
	for name, tokenVal := range map[string]string{"재사용": "tok-http", "모르는 값": "zzz", "빈 값": ""} {
		r := e.verify(tokenVal)
		if code, _ := r.problem(t); r.Code != 400 || code != "LINK_INVALID" {
			t.Errorf("%s: %d %s", name, r.Code, code)
		}
	}
	if r := e.do("/email-changes/verifications", "{", "", nil); r.Code != 400 {
		t.Errorf("깨진 JSON = %d", r.Code)
	}
}

func TestEmailChangeHTTP_EP13_Q132_IPRateLimitApplies(t *testing.T) {
	e := newEhEnv(t, func(c clock.Clock) *httpx.RateLimiter { return httpx.NewRateLimiter(c, 2, time.Minute) })
	for i := 1; i <= 2; i++ {
		if r := e.verify("x"); r.Code != 400 {
			t.Fatalf("%d번째 = %d", i, r.Code)
		}
	}
	r := e.verify("x")
	if code, _ := r.problem(t); r.Code != 429 || code != "RATE_LIMITED" {
		t.Fatalf("제한 = %d %s", r.Code, code)
	}
}
