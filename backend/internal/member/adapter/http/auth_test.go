package http_test

// 로그인(EP-01), 토큰 갱신(EP-02), 로그아웃(EP-03) HTTP 시험(BE-13, API 설계 4장·2.2절·2.9절·2.11절·5.4절, TEST-03).
// 공통 미들웨어(오류 형식, CSRF)가 붙은 httpx.NewServer 위에 핸들러를 얹고, 토큰은 실제 auth.Tokens,
// 인증 미들웨어는 실제 auth.NewAuthenticator + api.NewMemberActive다. app.Auth의 저장소 포트만 메모리 가짜다.
// 시각은 고정 시계로 제어한다. 실제 DB를 거치는 같은 시나리오는 member/app의 auth_integration_test.go가 맡는다.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/gin-gonic/gin"

	memberhttp "tcalendar/backend/internal/member/adapter/http"
	"tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
)

const (
	ahOrigin = "https://tcalendar.example"
	ahPass   = "Passw0rd123"
	ahWrong  = "Wr0ngPassw0rd"

	ahCookieAttrs  = "; HttpOnly; Secure; SameSite=Strict; Path=/api/v1/auth/sessions; Max-Age=1209600"
	ahCookieDelete = "__Secure-tc_rt=; HttpOnly; Secure; SameSite=Strict; Path=/api/v1/auth/sessions; Max-Age=0"
)

var (
	ahNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	errAh = errors.New("fake failure containing secret-detail")
)

// ---------------------------------------------------------------------
// 가짜 포트
// ---------------------------------------------------------------------

type ahWorld struct {
	members  map[uuid.UUID]domain.Member
	failures map[string]app.FailureCount
	sessions map[uuid.UUID]app.Session
	tokens   map[uuid.UUID]app.RefreshToken
	// failOn은 오류를 낼 연산 이름이다(빈 문자열이면 없음).
	failOn string
	seq    int
}

func ahClone[K comparable, V any](m map[K]V) map[K]V {
	out := make(map[K]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (w *ahWorld) check(op string) error {
	if w.failOn == op {
		return errAh
	}
	return nil
}

// ahTx는 오류가 나면 상태를 되돌린다.
type ahTx struct{ w *ahWorld }

func (t ahTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	w := t.w
	m, f, s, tk := ahClone(w.members), ahClone(w.failures), ahClone(w.sessions), ahClone(w.tokens)
	err := fn(ctx)
	if err != nil {
		w.members, w.failures, w.sessions, w.tokens = m, f, s, tk
	}
	return err
}

type ahMembers struct {
	app.Members
	w *ahWorld
}

func (f ahMembers) ByLoginID(_ context.Context, id domain.LoginID) (domain.Member, error) {
	if err := f.w.check("Members.ByLoginID"); err != nil {
		return domain.Member{}, err
	}
	for _, m := range f.w.members {
		if m.LoginID == id {
			return m, nil
		}
	}
	return domain.Member{}, app.ErrNotFound
}

func (f ahMembers) ByID(_ context.Context, id uuid.UUID) (domain.Member, error) {
	if err := f.w.check("Members.ByID"); err != nil {
		return domain.Member{}, err
	}
	m, ok := f.w.members[id]
	if !ok {
		return domain.Member{}, app.ErrNotFound
	}
	return m, nil
}

func (f ahMembers) ChangePasswordHash(_ context.Context, id uuid.UUID, hash string, _ time.Time) error {
	m := f.w.members[id]
	m.PasswordHash = hash
	f.w.members[id] = m
	return nil
}

type ahFailures struct {
	app.LoginFailures
	w *ahWorld
}

func (f ahFailures) Get(_ context.Context, id domain.LoginID) (app.FailureCount, error) {
	fc, ok := f.w.failures[id.String()]
	if !ok {
		return app.FailureCount{}, app.ErrNotFound
	}
	return fc, nil
}

func (f ahFailures) Record(_ context.Context, id domain.LoginID, now time.Time) (app.FailureCount, error) {
	fc := f.w.failures[id.String()]
	if fc.Count == 0 || !fc.LastFailedAt.Add(app.LoginLockDuration).After(now) {
		fc.Count = 0
	}
	fc.Count++
	fc.LastFailedAt = now
	f.w.failures[id.String()] = fc
	return fc, nil
}

func (f ahFailures) Clear(_ context.Context, id domain.LoginID) error {
	delete(f.w.failures, id.String())
	return nil
}

type ahSessions struct {
	app.Sessions
	w *ahWorld
}

func (f ahSessions) Create(_ context.Context, s app.Session) (app.Session, error) {
	f.w.sessions[s.ID] = s
	return s, nil
}

func (f ahSessions) IssueToken(_ context.Context, sid uuid.UUID, hash []byte, now time.Time) (app.RefreshToken, error) {
	if err := f.w.check("Sessions.IssueToken"); err != nil {
		return app.RefreshToken{}, err
	}
	tok := app.RefreshToken{
		ID: uuid.NewV7(), SessionID: sid, MemberID: f.w.sessions[sid].MemberID, TokenHash: hash,
		IssuedAt: now, ExpiresAt: now.Add(336 * time.Hour),
	}
	f.w.tokens[tok.ID] = tok
	return tok, nil
}

func (f ahSessions) LockToken(_ context.Context, hash []byte) (app.RefreshToken, error) {
	if err := f.w.check("Sessions.LockToken"); err != nil {
		return app.RefreshToken{}, err
	}
	for _, t := range f.w.tokens {
		if auth.EqualHash(t.TokenHash, hash) {
			return t, nil
		}
	}
	return app.RefreshToken{}, app.ErrNotFound
}

func (f ahSessions) RotateToken(_ context.Context, id uuid.UUID, now time.Time) error {
	t, ok := f.w.tokens[id]
	if !ok || t.RotatedAt != nil || !now.Before(t.ExpiresAt) {
		return app.ErrNotUpdated
	}
	t.RotatedAt = &now
	f.w.tokens[id] = t
	return nil
}

func (f ahSessions) Delete(_ context.Context, sid, memberID uuid.UUID) (bool, error) {
	s, ok := f.w.sessions[sid]
	if !ok || s.MemberID != memberID {
		return false, nil
	}
	delete(f.w.sessions, sid)
	for id, t := range f.w.tokens {
		if t.SessionID == sid {
			delete(f.w.tokens, id)
		}
	}
	return true, nil
}

// ahHasher는 해시를 "h(비밀번호)"로 표기하고 "old(비밀번호)"는 재해시가 필요한 해시로 본다.
type ahHasher struct{ w *ahWorld }

func (h ahHasher) Verify(_ context.Context, pw, enc string) (bool, bool, error) {
	if err := h.w.check("Hasher.Verify"); err != nil {
		return false, false, err
	}
	return enc == "h("+pw+")" || enc == "old("+pw+")", enc == "old("+pw+")", nil
}
func (ahHasher) VerifyDummy(context.Context, string) {}
func (ahHasher) Hash(_ context.Context, pw string) (string, error) {
	return "h(" + pw + ")", nil
}

type ahSecrets struct{ w *ahWorld }

func (s ahSecrets) New() (string, error) {
	s.w.seq++
	return fmt.Sprintf("rt-value-%03d", s.w.seq), nil
}
func (ahSecrets) Hash(secret string) []byte { return auth.HashSecret(secret) }

// ---------------------------------------------------------------------
// 환경
// ---------------------------------------------------------------------

type ahEnv struct {
	w       *ahWorld
	clk     *clock.Fixed
	tokens  *auth.Tokens
	handler nethttp.Handler
	logs    *bytes.Buffer
}

// newAhEnv는 limiter가 nil이 아니면 그 시계 기준 제한기를 EP-01·EP-02에 붙인다.
func newAhEnv(t *testing.T, limiter func(clock.Clock) *httpx.RateLimiter) *ahEnv {
	t.Helper()
	w := &ahWorld{
		members: map[uuid.UUID]domain.Member{}, failures: map[string]app.FailureCount{},
		sessions: map[uuid.UUID]app.Session{}, tokens: map[uuid.UUID]app.RefreshToken{},
	}
	clk := clock.NewFixed(ahNow)
	tokens, err := auth.NewTokens(clk, auth.Key{ID: "k1", Secret: []byte(strings.Repeat("s", 32))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tx := ahTx{w: w}
	svc := app.NewAuth(app.AuthDeps{
		Tx: tx, Members: ahMembers{w: w}, LoginFailures: ahFailures{w: w}, Sessions: ahSessions{w: w},
		Hasher: ahHasher{w: w}, Tokens: tokens, Secrets: ahSecrets{w: w}, Clock: clk,
	})
	isActive := api.NewMemberActive(tx, ahMembers{w: w})
	logs := &bytes.Buffer{}
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.NewJSONHandler(logs, nil)), Clock: clk, PublicOrigin: ahOrigin,
		Authenticator: auth.NewAuthenticator(tokens, auth.MemberActiveFunc(isActive)),
	})
	if err != nil {
		t.Fatal(err)
	}
	var lim *httpx.RateLimiter
	if limiter != nil {
		lim = limiter(clk)
	}
	memberhttp.NewAuthHandler(svc, lim).Register(srv.Public)
	srv.Protected.GET("/probe", func(c *gin.Context) {
		id, _ := httpx.MemberID(c)
		c.JSON(nethttp.StatusOK, map[string]string{"memberId": id.String()})
	})
	return &ahEnv{w: w, clk: clk, tokens: tokens, handler: srv.Handler, logs: logs}
}

func (e *ahEnv) seed(t *testing.T, loginID, email string, status domain.MemberStatus, registered time.Time, hash string) domain.Member {
	t.Helper()
	su, err := domain.ValidateSignUp(loginID, email, "표시", ahPass, "Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "" {
		hash = "h(" + ahPass + ")"
	}
	m := domain.NewPendingMember(uuid.NewV7(), su, hash, registered)
	m.Status = status
	e.w.members[m.ID] = m
	return m
}

func (e *ahEnv) active(t *testing.T, loginID string) domain.Member {
	t.Helper()
	return e.seed(t, loginID, loginID+"@example.com", domain.StatusActive, ahNow.Add(-time.Hour), "")
}

type ahResp struct {
	Code   int
	Header nethttp.Header
	Body   []byte
}

func (e *ahEnv) do(method, path string, body any, mod func(*nethttp.Request)) ahResp {
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		raw, _ := json.Marshal(b)
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, rd)
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Origin", ahOrigin)
	req.Header.Set("X-TCalendar-CSRF", "1")
	if mod != nil {
		mod(req)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return ahResp{Code: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

func (e *ahEnv) login(loginID, pw string) ahResp {
	return e.do(nethttp.MethodPost, "/auth/sessions", map[string]string{"loginId": loginID, "password": pw}, nil)
}

func withCookie(value string) func(*nethttp.Request) {
	return func(r *nethttp.Request) { r.Header.Set("Cookie", auth.RefreshCookieName+"="+value) }
}

func (e *ahEnv) refresh(cookie string) ahResp {
	var mod func(*nethttp.Request)
	if cookie != "" {
		mod = withCookie(cookie)
	}
	return e.do(nethttp.MethodPost, "/auth/sessions/current/refresh", nil, mod)
}

func (e *ahEnv) logout(cookie string) ahResp {
	var mod func(*nethttp.Request)
	if cookie != "" {
		mod = withCookie(cookie)
	}
	return e.do(nethttp.MethodDelete, "/auth/sessions/current", nil, mod)
}

func (e *ahEnv) probe(accessToken string) ahResp {
	return e.do(nethttp.MethodGet, "/probe", nil, func(r *nethttp.Request) {
		if accessToken != "" {
			r.Header.Set("Authorization", "Bearer "+accessToken)
		}
	})
}

func (r ahResp) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.Body, &m); err != nil {
		t.Fatalf("JSON이 아니다: %q", r.Body)
	}
	return m
}

func (r ahResp) code(t *testing.T) string {
	t.Helper()
	c, _ := r.json(t)["code"].(string)
	return c
}

// cookie는 Set-Cookie 헤더 하나를 돌려준다. 정확히 하나여야 한다.
func (r ahResp) cookie(t *testing.T) string {
	t.Helper()
	v := r.Header.Values("Set-Cookie")
	if len(v) != 1 {
		t.Fatalf("Set-Cookie = %v, 하나여야 한다", v)
	}
	return v[0]
}

// refreshValue는 발급 쿠키에서 Refresh Token 값을 꺼낸다. 속성이 API 설계 2.2절과 같은지도 본다.
func (r ahResp) refreshValue(t *testing.T) string {
	t.Helper()
	c := r.cookie(t)
	rest, ok := strings.CutPrefix(c, auth.RefreshCookieName+"=")
	if !ok || !strings.HasSuffix(rest, ahCookieAttrs) {
		t.Fatalf("쿠키 형식 = %q", c)
	}
	v := strings.TrimSuffix(rest, ahCookieAttrs)
	if v == "" || strings.ContainsAny(v, ";, ") {
		t.Fatalf("쿠키 값 = %q", v)
	}
	if strings.Contains(strings.ToLower(c), "domain=") {
		t.Fatal("Domain 속성이 있다")
	}
	return v
}

func (r ahResp) requireDeleted(t *testing.T, label string) {
	t.Helper()
	if got := r.cookie(t); got != ahCookieDelete {
		t.Fatalf("%s: Set-Cookie = %q, want %q", label, got, ahCookieDelete)
	}
}

// stable은 요청마다 달라지는 requestId와 X-Request-Id를 뺀 본문·헤더다.
func (r ahResp) stable(t *testing.T) string {
	t.Helper()
	m := r.json(t)
	delete(m, "requestId")
	body, _ := json.Marshal(m) // 키 정렬 → 바이트 비교 가능
	h := r.Header.Clone()
	h.Del("X-Request-Id")
	return fmt.Sprintf("%d|%v|%s", r.Code, h, body)
}

func (r ahResp) requireProblem(t *testing.T, label string, status int, code string) {
	t.Helper()
	if r.Code != status || r.code(t) != code {
		t.Fatalf("%s: %d %s, want %d %s (body=%s)", label, r.Code, r.code(t), status, code, r.Body)
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("%s: Content-Type = %q", label, ct)
	}
}

// ---------------------------------------------------------------------
// EP-01 응답 명세
// ---------------------------------------------------------------------

func TestLoginHTTP_EP01_NFR23_SuccessMatchesTokenResponseSpec(t *testing.T) {
	e := newAhEnv(t, nil)
	m := e.seed(t, "kimtest", "Kim@Example.com", domain.StatusActive, ahNow.Add(-time.Hour), "")

	r := e.login("kimtest", ahPass)
	if r.Code != nethttp.StatusOK {
		t.Fatalf("status = %d: %s", r.Code, r.Body)
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if r.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", r.Header.Get("Cache-Control"))
	}
	body := r.json(t)
	if len(body) != 4 {
		t.Fatalf("본문 키 = %v, accessToken·tokenType·expiresIn·member만 있어야 한다", body)
	}
	if body["tokenType"] != "Bearer" || body["expiresIn"] != float64(900) {
		t.Fatalf("tokenType=%v expiresIn=%v", body["tokenType"], body["expiresIn"])
	}
	member, _ := body["member"].(map[string]any)
	want := map[string]any{
		"id": m.ID.String(), "loginId": "kimtest", "email": "Kim@Example.com", "displayName": "표시", "timeZone": "Asia/Seoul",
	}
	if len(member) != len(want) {
		t.Fatalf("member = %v", member)
	}
	for k, v := range want {
		if member[k] != v {
			t.Errorf("member.%s = %v, want %v", k, member[k], v)
		}
	}
	access, _ := body["accessToken"].(string)
	if id, err := e.tokens.Verify(access); err != nil || id != m.ID {
		t.Fatalf("accessToken 검증: id=%v err=%v", id, err)
	}

	// Refresh Token은 쿠키로만 나간다(2.2절): 속성과 본문 부재.
	refresh := r.refreshValue(t)
	if strings.Contains(string(r.Body), refresh) {
		t.Fatal("Refresh Token이 본문에 있다")
	}
	if len(e.w.sessions) != 1 || len(e.w.tokens) != 1 {
		t.Fatalf("세션 %d 토큰 %d", len(e.w.sessions), len(e.w.tokens))
	}
}

func TestLoginHTTP_NFR25_IssuedAccessTokenPassesAuthMiddleware(t *testing.T) {
	e := newAhEnv(t, nil)
	m := e.active(t, "kimtest")
	access, _ := e.login("kimtest", ahPass).json(t)["accessToken"].(string)

	t.Run("NFR-25 발급한 Access Token으로 인증 그룹을 통과한다", func(t *testing.T) {
		r := e.probe(access)
		if r.Code != nethttp.StatusOK || r.json(t)["memberId"] != m.ID.String() {
			t.Fatalf("%d %s", r.Code, r.Body)
		}
		if r := e.do(nethttp.MethodGet, "/no-such-route", nil, func(r *nethttp.Request) {
			r.Header.Set("Authorization", "Bearer "+access)
		}); r.Code != nethttp.StatusNotFound {
			t.Fatalf("미등록 경로 = %d", r.Code)
		}
	})
	t.Run("NFR-25 토큰이 없거나 틀리면 401", func(t *testing.T) {
		for name, tok := range map[string]string{"없음": "", "깨진 토큰": access + "x", "다른 형식": "not-a-jwt"} {
			e.probe(tok).requireProblem(t, name, nethttp.StatusUnauthorized, "UNAUTHENTICATED")
		}
	})
	t.Run("NFR-23 15분이 지나면 401", func(t *testing.T) {
		e.clk.Advance(auth.AccessTokenTTL - time.Nanosecond)
		if r := e.probe(access); r.Code != nethttp.StatusOK {
			t.Fatalf("만료 직전 = %d", r.Code)
		}
		e.clk.Advance(time.Nanosecond)
		e.probe(access).requireProblem(t, "만료", nethttp.StatusUnauthorized, "UNAUTHENTICATED")
	})
	t.Run("FR-07 탈퇴 회원의 유효한 토큰은 401", func(t *testing.T) {
		e.clk.Set(ahNow)
		access, _ := e.login("kimtest", ahPass).json(t)["accessToken"].(string)
		if e.probe(access).Code != nethttp.StatusOK {
			t.Fatal("탈퇴 전에는 통과해야 한다")
		}
		m.Status = domain.StatusWithdrawn
		e.w.members[m.ID] = m
		e.probe(access).requireProblem(t, "탈퇴", nethttp.StatusUnauthorized, "UNAUTHENTICATED")
	})
	t.Run("NFR-25 회원 상태를 확인하지 못하면 통과시키지 않는다", func(t *testing.T) {
		m.Status = domain.StatusActive
		e.w.members[m.ID] = m
		e.clk.Set(ahNow)
		access, _ := e.login("kimtest", ahPass).json(t)["accessToken"].(string)
		e.w.failOn = "Members.ByID"
		if r := e.probe(access); r.Code == nethttp.StatusOK {
			t.Fatal("상태를 확인하지 못했는데 통과했다")
		}
	})
}

// ---------------------------------------------------------------------
// 완료 조건 1: 잠금과 같은 401
// ---------------------------------------------------------------------

func TestLoginHTTP_AC04_NFR22_Q209_LockoutAndIdenticalFailureBodies(t *testing.T) {
	e := newAhEnv(t, nil)
	e.active(t, "kimtest")

	// 틀린 비밀번호 1~5회, 없는 식별자, 형식이 틀린 식별자는 requestId를 뺀 바이트까지 같은 401이다.
	var want string
	check := func(label string, r ahResp) {
		t.Helper()
		r.requireProblem(t, label, nethttp.StatusUnauthorized, "INVALID_CREDENTIALS")
		if r.Header.Get("Set-Cookie") != "" || r.Header.Get("Retry-After") != "" {
			t.Fatalf("%s: 쿠키·Retry-After가 있다", label)
		}
		got := r.stable(t)
		if want == "" {
			want = got
		}
		if got != want {
			t.Fatalf("%s: 응답이 다르다\n got  %s\n want %s", label, got, want)
		}
	}
	for i := 1; i <= app.LoginFailureLimit; i++ {
		check(fmt.Sprintf("틀린 비밀번호 %d회", i), e.login("kimtest", ahWrong))
	}
	// 같은 요청 경로(instance)라 본문이 같다. 없는 식별자와 형식 오류도 같다.
	check("없는 식별자", e.login("nobody_x", ahPass))
	check("형식이 틀린 식별자", e.login("Not-A-Valid-ID", ahPass))
	if _, ok := e.w.failures["Not-A-Valid-ID"]; ok || len(e.w.failures) != 2 {
		t.Fatalf("실패 기록 = %v (kimtest, nobody_x만 있어야 한다)", e.w.failures)
	}

	// 6회째는 올바른 비밀번호여도 429 LOGIN_LOCKED.
	locked := e.login("kimtest", ahPass)
	locked.requireProblem(t, "잠금", nethttp.StatusTooManyRequests, "LOGIN_LOCKED")
	if locked.Header.Get("Retry-After") != "900" || locked.json(t)["retryAfterSeconds"] != float64(900) {
		t.Fatalf("Retry-After=%q body=%v", locked.Header.Get("Retry-After"), locked.json(t))
	}
	if locked.Header.Get("Set-Cookie") != "" {
		t.Fatal("잠금 응답에 쿠키가 있다")
	}

	// 없는 식별자도 5회 뒤 같은 잠금 응답이다(존재 비노출).
	for i := 0; i < app.LoginFailureLimit-1; i++ { // 위에서 1회 셌다
		e.login("nobody_x", ahWrong)
	}
	ghost := e.login("nobody_x", ahPass)
	ghost.requireProblem(t, "없는 식별자 잠금", nethttp.StatusTooManyRequests, "LOGIN_LOCKED")
	if ghost.stable(t) != locked.stable(t) {
		t.Fatalf("잠금 응답이 존재 여부에 따라 다르다\n%s\n%s", ghost.stable(t), locked.stable(t))
	}

	// 남은 시간은 올림한 초다.
	e.clk.Advance(14*time.Minute + 30*time.Second)
	r := e.login("kimtest", ahPass)
	if r.Header.Get("Retry-After") != "30" || r.json(t)["retryAfterSeconds"] != float64(30) {
		t.Fatalf("Retry-After = %q", r.Header.Get("Retry-After"))
	}
	e.clk.Advance(30*time.Second - time.Nanosecond)
	r = e.login("kimtest", ahPass)
	r.requireProblem(t, "15분 직전", nethttp.StatusTooManyRequests, "LOGIN_LOCKED")
	if r.Header.Get("Retry-After") != "1" {
		t.Fatalf("1ns 남았을 때 Retry-After = %q, 올림해 1이어야 한다", r.Header.Get("Retry-After"))
	}

	e.clk.Advance(time.Nanosecond) // 마지막 실패 + 15분 정각
	if r := e.login("kimtest", ahPass); r.Code != nethttp.StatusOK {
		t.Fatalf("15분 정각 = %d: %s", r.Code, r.Body)
	}
}

func TestLoginHTTP_EP01_ValidationAndMalformedRequests(t *testing.T) {
	e := newAhEnv(t, nil)
	e.active(t, "kimtest")

	t.Run("EP-01 빈 필드는 422 VALIDATION_FAILED와 REQUIRED 필드 오류", func(t *testing.T) {
		r := e.do(nethttp.MethodPost, "/auth/sessions", "{}", nil)
		r.requireProblem(t, "빈 본문", nethttp.StatusUnprocessableEntity, "VALIDATION_FAILED")
		got := map[string]string{}
		errs, _ := r.json(t)["errors"].([]any)
		for _, x := range errs {
			f := x.(map[string]any)
			got[f["field"].(string)] = f["code"].(string)
		}
		if len(got) != 2 || got["loginId"] != "REQUIRED" || got["password"] != "REQUIRED" {
			t.Fatalf("errors = %v", got)
		}
	})
	t.Run("EP-01 비밀번호 정책은 로그인에서 검사하지 않는다(401)", func(t *testing.T) {
		e.login("kimtest", "x").requireProblem(t, "짧은 비밀번호", nethttp.StatusUnauthorized, "INVALID_CREDENTIALS")
	})
	t.Run("EP-01 깨진 JSON·잘못된 형·다른 Content-Type은 400", func(t *testing.T) {
		for name, body := range map[string]string{"깨진 JSON": `{"loginId":`, "문자열이 아닌 값": `{"loginId":1,"password":"x"}`, "JSON 뒤 쓰레기": `{} {}`} {
			e.do(nethttp.MethodPost, "/auth/sessions", body, nil).requireProblem(t, name, nethttp.StatusBadRequest, "MALFORMED_REQUEST")
		}
		r := e.do(nethttp.MethodPost, "/auth/sessions", `{"loginId":"kimtest","password":"x"}`, func(r *nethttp.Request) {
			r.Header.Set("Content-Type", "text/plain")
		})
		r.requireProblem(t, "text/plain", nethttp.StatusBadRequest, "MALFORMED_REQUEST")
	})
	t.Run("EP-01 모르는 필드는 무시한다", func(t *testing.T) {
		r := e.do(nethttp.MethodPost, "/auth/sessions", `{"loginId":"kimtest","password":"`+ahPass+`","extra":true}`, nil)
		if r.Code != nethttp.StatusOK {
			t.Fatalf("%d %s", r.Code, r.Body)
		}
	})
	t.Run("요청 오류는 실패 계수를 세지 않는다", func(t *testing.T) {
		if len(e.w.failures) != 0 {
			t.Fatalf("실패 기록 = %v", e.w.failures)
		}
	})
}

// ---------------------------------------------------------------------
// 완료 조건 2: 인증 대기 가입
// ---------------------------------------------------------------------

func TestLoginHTTP_AC70_AC84_Q115_PendingSignupGets403WithEnteredEmailAndNoTokens(t *testing.T) {
	e := newAhEnv(t, nil)
	e.seed(t, "pending_1", "Kim.Pending@Example.COM", domain.StatusPendingVerification, ahNow.Add(-24*time.Hour), "")

	r := e.login("pending_1", ahPass)
	r.requireProblem(t, "인증 필요", nethttp.StatusForbidden, "EMAIL_VERIFICATION_REQUIRED")
	body := r.json(t)
	if body["loginId"] != "pending_1" || body["email"] != "Kim.Pending@Example.COM" {
		t.Fatalf("loginId=%v email=%v (입력한 값 그대로)", body["loginId"], body["email"])
	}
	for _, k := range []string{"accessToken", "member", "refreshToken", "tokenType"} {
		if _, ok := body[k]; ok {
			t.Fatalf("토큰·회원 정보 %s가 있다", k)
		}
	}
	if r.Header.Get("Set-Cookie") != "" {
		t.Fatalf("Set-Cookie = %q", r.Header.Get("Set-Cookie"))
	}
	if len(e.w.sessions) != 0 || len(e.w.tokens) != 0 {
		t.Fatal("세션이 만들어졌다")
	}

	t.Run("AC-70 틀린 비밀번호는 401이라 인증 대기 사실이 드러나지 않는다", func(t *testing.T) {
		e.login("pending_1", ahWrong).requireProblem(t, "틀린 비밀번호", nethttp.StatusUnauthorized, "INVALID_CREDENTIALS")
	})
	t.Run("AC-70 기한(7일)이 지난 인증 대기 가입은 401", func(t *testing.T) {
		e.clk.Set(ahNow.Add(domain.UnverifiedRegistrationTTL))
		e.seed(t, "stale_one", "s@example.com", domain.StatusPendingVerification, ahNow, "")
		e.login("stale_one", ahPass).requireProblem(t, "기한 지남", nethttp.StatusUnauthorized, "INVALID_CREDENTIALS")
		e.login("pending_1", ahPass).requireProblem(t, "기한 지난 pending_1", nethttp.StatusUnauthorized, "INVALID_CREDENTIALS")
	})
}

// ---------------------------------------------------------------------
// 완료 조건 3: 갱신
// ---------------------------------------------------------------------

func TestRefreshHTTP_AC05_Q78_RotationAndReuseDetection(t *testing.T) {
	e := newAhEnv(t, nil)
	m := e.active(t, "kimtest")
	login := e.login("kimtest", ahPass)
	c1 := login.refreshValue(t)

	e.clk.Advance(time.Minute)
	r2 := e.refresh(c1)
	if r2.Code != nethttp.StatusOK {
		t.Fatalf("갱신 = %d: %s", r2.Code, r2.Body)
	}
	c2 := r2.refreshValue(t)
	if c2 == c1 {
		t.Fatal("쿠키 값이 회전되지 않았다")
	}
	body := r2.json(t)
	if len(body) != 4 || body["tokenType"] != "Bearer" || body["expiresIn"] != float64(900) {
		t.Fatalf("본문 = %v", body)
	}
	if strings.Contains(string(r2.Body), c2) {
		t.Fatal("Refresh Token이 본문에 있다")
	}
	access2, _ := body["accessToken"].(string)
	access1, _ := login.json(t)["accessToken"].(string)
	if access2 == "" || access2 == access1 {
		t.Fatal("새 Access Token이 아니다")
	}
	if id, err := e.tokens.Verify(access2); err != nil || id != m.ID {
		t.Fatalf("새 Access Token 검증: %v", err)
	}
	if got := body["member"].(map[string]any)["loginId"]; got != "kimtest" {
		t.Fatalf("member = %v", body["member"])
	}

	// 회전된 이전 토큰 → 401, 쿠키 삭제, 세션 전체 폐기.
	reuse := e.refresh(c1)
	reuse.requireProblem(t, "재사용", nethttp.StatusUnauthorized, "REFRESH_TOKEN_INVALID")
	reuse.requireDeleted(t, "재사용")
	if len(e.w.sessions) != 0 {
		t.Fatal("재사용이 세션을 폐기하지 않았다")
	}
	// 그 세션의 최신 토큰도 쓸 수 없다.
	latest := e.refresh(c2)
	latest.requireProblem(t, "최신 토큰", nethttp.StatusUnauthorized, "REFRESH_TOKEN_INVALID")
	latest.requireDeleted(t, "최신 토큰")
	if reuse.stable(t) != latest.stable(t) {
		t.Fatal("거부 응답이 사유에 따라 다르다")
	}
}

func TestRefreshHTTP_AC05_NFR23_InvalidCookiesAreRejectedAndCleared(t *testing.T) {
	e := newAhEnv(t, nil)
	e.active(t, "kimtest")
	c1 := e.login("kimtest", ahPass).refreshValue(t)

	t.Run("AC-05 쿠키 없음·모르는 값은 401과 쿠키 삭제", func(t *testing.T) {
		for name, c := range map[string]string{"쿠키 없음": "", "모르는 값": "no-such-token", "빈 값": ""} {
			r := e.refresh(c)
			r.requireProblem(t, name, nethttp.StatusUnauthorized, "REFRESH_TOKEN_INVALID")
			r.requireDeleted(t, name)
		}
	})
	t.Run("AC-05 다른 이름의 쿠키는 읽지 않는다", func(t *testing.T) {
		r := e.do(nethttp.MethodPost, "/auth/sessions/current/refresh", nil, func(r *nethttp.Request) {
			r.Header.Set("Cookie", "tc_rt="+c1)
		})
		r.requireProblem(t, "다른 이름", nethttp.StatusUnauthorized, "REFRESH_TOKEN_INVALID")
	})
	t.Run("AC-05 본문·헤더의 토큰은 쓰지 않는다", func(t *testing.T) {
		r := e.do(nethttp.MethodPost, "/auth/sessions/current/refresh", map[string]string{"refreshToken": c1}, func(r *nethttp.Request) {
			r.Header.Set("Authorization", "Bearer "+c1)
		})
		r.requireProblem(t, "본문 토큰", nethttp.StatusUnauthorized, "REFRESH_TOKEN_INVALID")
	})
	t.Run("NFR-23 336시간 정각에 만료되어 401", func(t *testing.T) {
		e.clk.Advance(336*time.Hour - time.Nanosecond)
		r := e.refresh(c1)
		if r.Code != nethttp.StatusOK {
			t.Fatalf("만료 직전 = %d", r.Code)
		}
		c2 := r.refreshValue(t)
		e.clk.Advance(336 * time.Hour)
		r = e.refresh(c2)
		r.requireProblem(t, "만료", nethttp.StatusUnauthorized, "REFRESH_TOKEN_INVALID")
		r.requireDeleted(t, "만료")
	})
}

func TestRefreshHTTP_NFR25_WithdrawnMemberCannotRefresh(t *testing.T) {
	e := newAhEnv(t, nil)
	m := e.active(t, "kimtest")
	c1 := e.login("kimtest", ahPass).refreshValue(t)
	m.Status = domain.StatusWithdrawn
	e.w.members[m.ID] = m
	r := e.refresh(c1)
	r.requireProblem(t, "탈퇴", nethttp.StatusUnauthorized, "REFRESH_TOKEN_INVALID")
	r.requireDeleted(t, "탈퇴")
}

// ---------------------------------------------------------------------
// 완료 조건 4: 로그아웃
// ---------------------------------------------------------------------

func TestLogoutHTTP_AC06_Q79_OnlyThisDeviceEnds(t *testing.T) {
	e := newAhEnv(t, nil)
	e.active(t, "kimtest")
	x := e.login("kimtest", ahPass).refreshValue(t)
	y := e.login("kimtest", ahPass).refreshValue(t)

	r := e.logout(x)
	if r.Code != nethttp.StatusNoContent || len(r.Body) != 0 {
		t.Fatalf("로그아웃 = %d body=%q", r.Code, r.Body)
	}
	r.requireDeleted(t, "로그아웃")
	if got := r.cookie(t); !strings.Contains(got, "Max-Age=0") {
		t.Fatalf("Max-Age=0이 아니다: %s", got)
	}

	rx := e.refresh(x)
	rx.requireProblem(t, "X 갱신", nethttp.StatusUnauthorized, "REFRESH_TOKEN_INVALID")
	if ry := e.refresh(y); ry.Code != nethttp.StatusOK {
		t.Fatalf("Y 갱신 = %d: %s", ry.Code, ry.Body)
	}
}

func TestLogoutHTTP_AC06_AlwaysNoContentAndClearsCookie(t *testing.T) {
	e := newAhEnv(t, nil)
	e.active(t, "kimtest")
	y := e.login("kimtest", ahPass).refreshValue(t)

	for name, cookie := range map[string]string{"쿠키 없음": "", "모르는 값": "no-such-token"} {
		r := e.logout(cookie)
		if r.Code != nethttp.StatusNoContent || len(r.Body) != 0 {
			t.Fatalf("%s = %d body=%q", name, r.Code, r.Body)
		}
		r.requireDeleted(t, name)
	}
	if len(e.w.sessions) != 1 {
		t.Fatal("무효 토큰 로그아웃이 다른 세션을 지웠다")
	}
	if r := e.refresh(y); r.Code != nethttp.StatusOK {
		t.Fatalf("Y 갱신 = %d", r.Code)
	}
	// Access Token 없이도 된다(비인증 그룹, EP-03).
	if r := e.do(nethttp.MethodDelete, "/auth/sessions/current", nil, nil); r.Code != nethttp.StatusNoContent {
		t.Fatalf("Authorization 없는 로그아웃 = %d", r.Code)
	}
}

// ---------------------------------------------------------------------
// CSRF, IP 제한, 오류
// ---------------------------------------------------------------------

func TestAuthHTTP_NFR24_CSRFGuardRejectsBeforeAnyWork(t *testing.T) {
	e := newAhEnv(t, nil)
	e.active(t, "kimtest")
	c1 := e.login("kimtest", ahPass).refreshValue(t)
	failuresBefore := len(e.w.failures)

	noHeader := func(r *nethttp.Request) { r.Header.Del("X-TCalendar-CSRF") }
	wrongOrigin := func(r *nethttp.Request) { r.Header.Set("Origin", "https://evil.example") }
	noOrigin := func(r *nethttp.Request) { r.Header.Del("Origin") }
	wrongValue := func(r *nethttp.Request) { r.Header.Set("X-TCalendar-CSRF", "0") }

	tests := []struct {
		name, method, path string
		body               any
	}{
		{"EP-01", nethttp.MethodPost, "/auth/sessions", map[string]string{"loginId": "kimtest", "password": ahWrong}},
		{"EP-02", nethttp.MethodPost, "/auth/sessions/current/refresh", nil},
		{"EP-03", nethttp.MethodDelete, "/auth/sessions/current", nil},
	}
	for _, tt := range tests {
		for modName, mod := range map[string]func(*nethttp.Request){
			"CSRF 헤더 없음": noHeader, "다른 Origin": wrongOrigin, "Origin 없음": noOrigin, "헤더 값 0": wrongValue,
		} {
			t.Run("NFR-24 "+tt.name+" "+modName, func(t *testing.T) {
				cookie := withCookie(c1)
				r := e.do(tt.method, tt.path, tt.body, func(r *nethttp.Request) { cookie(r); mod(r) })
				r.requireProblem(t, modName, nethttp.StatusForbidden, "CSRF_REJECTED")
			})
		}
	}
	if len(e.w.failures) != failuresBefore || len(e.w.sessions) != 1 {
		t.Fatal("CSRF 거부가 상태를 바꿨다(실패 계수·세션)")
	}
	if r := e.refresh(c1); r.Code != nethttp.StatusOK { // 로그아웃·갱신이 처리되지 않았으므로 토큰은 그대로 쓸 수 있다
		t.Fatalf("CSRF 거부 뒤 갱신 = %d", r.Code)
	}
}

func TestAuthHTTP_Q132_IPRateLimitCoversLoginAndRefreshButNotLogout(t *testing.T) {
	var lim *httpx.RateLimiter
	e := newAhEnv(t, func(c clock.Clock) *httpx.RateLimiter {
		lim = httpx.NewRateLimiter(c, 3, time.Second)
		return lim
	})
	e.active(t, "kimtest")

	for i := 0; i < 2; i++ {
		if r := e.login("kimtest", ahPass); r.Code != nethttp.StatusOK {
			t.Fatalf("로그인 %d = %d", i+1, r.Code)
		}
	}
	c := e.login("kimtest", ahPass).refreshValue(t) // 3번째
	// EP-01과 EP-02가 같은 제한기를 공유한다: 4번째는 갱신이어도 제한.
	r := e.refresh(c)
	r.requireProblem(t, "공유 제한", nethttp.StatusTooManyRequests, "RATE_LIMITED")
	if r.Header.Get("Retry-After") != "1" || r.json(t)["retryAfterSeconds"] != float64(1) {
		t.Fatalf("Retry-After = %q body=%v", r.Header.Get("Retry-After"), r.json(t))
	}
	// 제한된 요청은 처리되지 않았다: 토큰이 회전되지 않았다.
	e.clk.Advance(time.Second)
	if r := e.refresh(c); r.Code != nethttp.StatusOK {
		t.Fatalf("1초 뒤 갱신 = %d: %s", r.Code, r.Body)
	}
	// 로그인도 제한(IP별): 다른 IP는 영향 없다.
	for i := 0; i < 3; i++ {
		e.login("nobody_x", ahPass)
	}
	e.login("kimtest", ahPass).requireProblem(t, "같은 IP", nethttp.StatusTooManyRequests, "RATE_LIMITED")
	other := e.do(nethttp.MethodPost, "/auth/sessions", map[string]string{"loginId": "kimtest", "password": ahPass}, func(r *nethttp.Request) {
		r.RemoteAddr = "198.51.100.7:4321"
	})
	if other.Code != nethttp.StatusOK {
		t.Fatalf("다른 IP = %d", other.Code)
	}
	// EP-03은 제한 대상이 아니다.
	for i := 0; i < 10; i++ {
		if r := e.logout(""); r.Code != nethttp.StatusNoContent {
			t.Fatalf("로그아웃 %d = %d", i+1, r.Code)
		}
	}
}

func TestAuthHTTP_Q132_RateLimitedLoginIsDistinctFromLoginLocked(t *testing.T) {
	e := newAhEnv(t, func(c clock.Clock) *httpx.RateLimiter { return httpx.NewRateLimiter(c, 2, time.Second) })
	e.active(t, "kimtest")
	e.login("kimtest", ahWrong)
	e.login("kimtest", ahWrong)
	r := e.login("kimtest", ahWrong) // 제한기가 먼저 막는다(실패로 세지 않는다)
	r.requireProblem(t, "IP 제한", nethttp.StatusTooManyRequests, "RATE_LIMITED")
	if got := e.w.failures["kimtest"].Count; got != 2 {
		t.Fatalf("실패 계수 = %d, 제한된 요청은 세지 않는다", got)
	}
}

func TestAuthHTTP_NFR21_OPS06_InternalErrorsDoNotLeakOrTouchCookies(t *testing.T) {
	tests := []struct {
		name string
		op   string
		call func(e *ahEnv, c string) ahResp
	}{
		{"EP-01 저장소 오류", "Members.ByLoginID", func(e *ahEnv, _ string) ahResp { return e.login("kimtest", ahPass) }},
		{"EP-01 해시 검증 오류", "Hasher.Verify", func(e *ahEnv, _ string) ahResp { return e.login("kimtest", ahPass) }},
		{"EP-01 토큰 저장 오류", "Sessions.IssueToken", func(e *ahEnv, _ string) ahResp { return e.login("kimtest", ahPass) }},
		{"EP-02 저장소 오류", "Sessions.LockToken", func(e *ahEnv, c string) ahResp { return e.refresh(c) }},
		{"EP-03 저장소 오류", "Sessions.LockToken", func(e *ahEnv, c string) ahResp { return e.logout(c) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newAhEnv(t, nil)
			e.active(t, "kimtest")
			c := e.login("kimtest", ahPass).refreshValue(t)
			sessions, tokens := len(e.w.sessions), len(e.w.tokens)
			e.w.failOn = tt.op

			r := tt.call(e, c)
			r.requireProblem(t, tt.name, nethttp.StatusInternalServerError, "INTERNAL_ERROR")
			if strings.Contains(string(r.Body), "secret-detail") {
				t.Fatalf("원 오류가 응답에 샜다: %s", r.Body)
			}
			// 서버 오류는 클라이언트의 Refresh Token을 지우지 않는다(일시 장애로 로그아웃되지 않게).
			if v := r.Header.Values("Set-Cookie"); len(v) != 0 {
				t.Fatalf("Set-Cookie = %v", v)
			}
			if len(e.w.sessions) != sessions || len(e.w.tokens) != tokens {
				t.Fatal("실패한 요청이 상태를 바꿨다")
			}
		})
	}
}

func TestAuthHTTP_OPS06_LogsNeverContainCredentialsOrTokens(t *testing.T) {
	e := newAhEnv(t, nil)
	e.seed(t, "kimtest", "Secret.Mail@Example.com", domain.StatusActive, ahNow.Add(-time.Hour), "")
	e.seed(t, "pending_1", "Pending.Mail@Example.com", domain.StatusPendingVerification, ahNow.Add(-time.Hour), "")

	login := e.login("kimtest", ahPass)
	access, _ := login.json(t)["accessToken"].(string)
	refresh := login.refreshValue(t)
	e.login("kimtest", ahWrong)
	e.login("nobody_x", ahWrong)
	e.login("pending_1", ahPass)
	e.probe(access)
	next := e.refresh(refresh)
	e.refresh(refresh) // 재사용
	e.logout(next.refreshValue(t))
	e.w.failOn = "Members.ByLoginID"
	e.login("kimtest", ahPass)

	logs := e.logs.String()
	if !strings.Contains(logs, "http request") {
		t.Fatalf("접근 로그가 없다: %q", logs)
	}
	for _, secret := range []string{ahPass, ahWrong, access, refresh, "kimtest", "nobody_x", "pending_1", "Secret.Mail", "Pending.Mail", "secret-detail"} {
		if strings.Contains(logs, secret) {
			t.Fatalf("로그에 %q가 있다", secret)
		}
	}
}

func TestLoginHTTP_Q184_OldPasswordHashIsAcceptedAndRehashed(t *testing.T) {
	e := newAhEnv(t, nil)
	m := e.seed(t, "kimtest", "k@example.com", domain.StatusActive, ahNow.Add(-time.Hour), "old("+ahPass+")")
	if r := e.login("kimtest", ahPass); r.Code != nethttp.StatusOK {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	if got := e.w.members[m.ID].PasswordHash; got != "h("+ahPass+")" {
		t.Fatalf("해시 = %q", got)
	}
}
