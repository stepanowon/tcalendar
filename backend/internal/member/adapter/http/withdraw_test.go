package http_test

// 회원 탈퇴(EP-24) HTTP 시험(BE-20, UC-04, API 설계 2.1·2.2·2.10절, NFR-24, NFR-25, Q-223, TEST-03).
// profile_test.go와 같은 구성이다. 공통 미들웨어가 붙은 httpx.NewServer 위에 핸들러를 보호 그룹으로 등록하고,
// 토큰은 실제 auth.Tokens, 인증은 실제 auth.NewAuthenticator다. 저장소 포트만 메모리 가짜다.
// 실제 DB·일정 구독자 위의 연쇄 처리(AC-10, AC-73)는 member/app의 withdraw_integration_test.go가 맡는다.

import (
	"bytes"
	"context"
	"log/slog"
	nethttp "net/http"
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

// whSpy는 탈퇴가 부른 부수 포트의 기록이다.
type whSpy struct {
	events    []uuid.UUID
	eventFail error
	canceled  []uuid.UUID
	links     int
	records   int
}

type whMembers struct{ phMembers }

func (f whMembers) Withdraw(_ context.Context, id uuid.UUID, now time.Time) error {
	m := f.w.members[id]
	if err := m.Withdraw(now); err != nil {
		return app.ErrNotUpdated
	}
	f.w.members[id] = m
	return nil
}

type whSessions struct{ ahSessions }

func (f whSessions) DeleteByMember(_ context.Context, memberID uuid.UUID) (int64, error) {
	var n int64
	for id, s := range f.w.sessions {
		if s.MemberID != memberID {
			continue
		}
		delete(f.w.sessions, id)
		for tid, t := range f.w.tokens {
			if t.SessionID == id {
				delete(f.w.tokens, tid)
			}
		}
		n++
	}
	return n, nil
}

type whLinks struct {
	app.Links
	spy *whSpy
}

func (f whLinks) DeleteByMember(context.Context, uuid.UUID) (int64, error) {
	f.spy.links++
	return 0, nil
}

func (whLinks) IDsByMember(context.Context, uuid.UUID) ([]uuid.UUID, error) { return nil, nil }

type whRecords struct {
	app.MailRecords
	spy *whSpy
}

func (f whRecords) DeleteByMember(context.Context, uuid.UUID) (int64, error) {
	f.spy.records++
	return 0, nil
}

type whEvents struct{ spy *whSpy }

func (f whEvents) MemberWithdrawn(_ context.Context, id uuid.UUID, _ time.Time) error {
	if f.spy.eventFail != nil {
		return f.spy.eventFail
	}
	f.spy.events = append(f.spy.events, id)
	return nil
}

type whJobs struct{ spy *whSpy }

func (f whJobs) CancelPending(_ context.Context, ids []uuid.UUID, _ time.Time) (int64, error) {
	f.spy.canceled = append(f.spy.canceled, ids...)
	return int64(len(ids)), nil
}

type whEnv struct {
	*ahEnv
	spy *whSpy
}

func newWhEnv(t *testing.T) *whEnv {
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
	spy := &whSpy{}
	members := whMembers{phMembers{ahMembers: ahMembers{w: w}, calls: new(int)}}
	sessions := whSessions{ahSessions{w: w}}
	hasher := ahHasher{w: w}
	recheckFailures := phRecheckFailures{w: w}

	authSvc := app.NewAuth(app.AuthDeps{
		Tx: tx, Members: members, LoginFailures: ahFailures{w: w}, Sessions: sessions,
		Hasher: hasher, Tokens: tokens, Secrets: ahSecrets{w: w}, Clock: clk,
	})
	withdrawal := app.NewWithdrawal(app.WithdrawalDeps{
		Tx: tx, Members: members, Sessions: sessions, Links: whLinks{spy: spy}, LinkIDs: whLinks{spy: spy},
		MailRecords: whRecords{spy: spy}, LoginFailures: ahFailures{w: w}, RecheckFailures: recheckFailures,
		MailJobs: whJobs{spy}, Events: whEvents{spy}, Clock: clk,
		Recheck: app.NewRecheck(app.RecheckDeps{Failures: recheckFailures, Verifier: hasher, Clock: clk}),
	})

	logs := &bytes.Buffer{}
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.NewJSONHandler(logs, nil)), Clock: clk, PublicOrigin: ahOrigin,
		Authenticator: auth.NewAuthenticator(tokens, auth.MemberActiveFunc(api.NewMemberActive(tx, members))),
	})
	if err != nil {
		t.Fatal(err)
	}
	memberhttp.NewAuthHandler(authSvc, nil).Register(srv.Public)
	memberhttp.NewProfileHandler(app.NewProfile(app.ProfileDeps{
		Tx: tx, Members: members, Sessions: sessions, Clock: clk,
	})).Register(srv.Protected)
	memberhttp.NewWithdrawHandler(withdrawal).Register(srv.Protected)
	srv.Protected.GET("/probe", func(c *gin.Context) {
		id, _ := httpx.MemberID(c)
		c.JSON(nethttp.StatusOK, map[string]string{"memberId": id.String()})
	})
	return &whEnv{ahEnv: &ahEnv{w: w, clk: clk, tokens: tokens, handler: srv.Handler, logs: logs}, spy: spy}
}

func (e *whEnv) as(t *testing.T, loginID string) (access, refresh string) {
	t.Helper()
	r := e.login(loginID, ahPass)
	if r.Code != nethttp.StatusOK {
		t.Fatalf("로그인 실패: %d %s", r.Code, r.Body)
	}
	access, _ = r.json(t)["accessToken"].(string)
	return access, r.refreshValue(t)
}

func (e *whEnv) withdraw(body any, token string) ahResp {
	return e.do(nethttp.MethodPost, "/me/withdrawal", body, bearer(token))
}

func TestWithdrawHTTP_AC10_NFR25_Returns204ClearsCookieAndEndsTheSession(t *testing.T) {
	e := newWhEnv(t)
	m := e.active(t, "kimtest")
	other := e.active(t, "othertest")
	access, refresh := e.as(t, "kimtest")
	otherAccess, _ := e.as(t, "othertest")

	r := e.withdraw(map[string]string{"password": ahPass}, access)
	if r.Code != nethttp.StatusNoContent || len(r.Body) != 0 {
		t.Fatalf("탈퇴 = %d %q, want 204 본문 없음", r.Code, r.Body)
	}
	r.requireDeleted(t, "탈퇴")

	if got := e.w.members[m.ID]; got.Status != domain.StatusWithdrawn || got.LoginID.String() != "kimtest" || got.WithdrawnAt != ahNow {
		t.Fatalf("탈퇴한 회원 = %+v", got)
	}
	for _, s := range e.w.sessions {
		if s.MemberID == m.ID {
			t.Fatal("세션이 남았다")
		}
	}
	if len(e.spy.events) != 1 || e.spy.events[0] != m.ID || e.spy.links != 1 || e.spy.records != 1 {
		t.Fatalf("부수 처리 = %+v", e.spy)
	}
	if len(e.spy.canceled) != 1 || e.spy.canceled[0] != m.ID {
		t.Fatalf("취소 대상 = %v", e.spy.canceled)
	}

	// 같은 Access Token은 401, Refresh Token 갱신도 실패한다(NFR-25).
	e.probe(access).requireProblem(t, "탈퇴 뒤 Access Token", nethttp.StatusUnauthorized, "UNAUTHENTICATED")
	e.refresh(refresh).requireProblem(t, "탈퇴 뒤 Refresh Token", nethttp.StatusUnauthorized, "REFRESH_TOKEN_INVALID")

	// 다른 회원은 영향이 없다.
	if r := e.probe(otherAccess); r.Code != nethttp.StatusOK || e.w.members[other.ID].Status != domain.StatusActive {
		t.Fatalf("다른 회원 = %d", r.Code)
	}
}

func TestWithdrawHTTP_Q223_WrongPasswordIs403AndLockoutIs429(t *testing.T) {
	e := newWhEnv(t)
	m := e.active(t, "kimtest")
	access, _ := e.as(t, "kimtest")

	for i := 1; i <= app.RecheckFailureLimit; i++ {
		r := e.withdraw(map[string]string{"password": ahWrong}, access)
		r.requireProblem(t, "틀림", nethttp.StatusForbidden, "CURRENT_PASSWORD_INCORRECT")
		if len(r.Header.Values("Set-Cookie")) != 0 {
			t.Fatal("403에 쿠키가 실렸다")
		}
	}
	r := e.withdraw(map[string]string{"password": ahPass}, access)
	r.requireProblem(t, "잠금 중 올바른 비밀번호", nethttp.StatusTooManyRequests, "CURRENT_PASSWORD_LOCKED")
	if r.Header.Get("Retry-After") != "900" || len(r.Header.Values("Set-Cookie")) != 0 {
		t.Fatalf("Retry-After=%q Set-Cookie=%v", r.Header.Get("Retry-After"), r.Header.Values("Set-Cookie"))
	}
	if e.w.members[m.ID].Status != domain.StatusActive || len(e.spy.events) != 0 {
		t.Fatal("실패인데 탈퇴했다")
	}
	if r := e.probe(access); r.Code != nethttp.StatusOK {
		t.Fatalf("잠금 중에도 세션은 유지된다: %d", r.Code)
	}

	// 잠금이 풀리면 올바른 비밀번호로 탈퇴한다.
	e.clk.Advance(app.RecheckLockDuration)
	access, _ = e.as(t, "kimtest") // Access Token 수명(15분)이 지났다
	if r := e.withdraw(map[string]string{"password": ahPass}, access); r.Code != nethttp.StatusNoContent {
		t.Fatalf("잠금 해제 뒤 탈퇴 = %d %s", r.Code, r.Body)
	}
}

func TestWithdrawHTTP_REQUIRED_MissingPasswordIs422AndMalformedBodyIs400(t *testing.T) {
	e := newWhEnv(t)
	m := e.active(t, "kimtest")
	access, _ := e.as(t, "kimtest")

	for name, body := range map[string]any{"빈 값": map[string]string{"password": ""}, "필드 없음": map[string]string{}} {
		r := e.withdraw(body, access)
		if r.Code != nethttp.StatusUnprocessableEntity || r.code(t) != "VALIDATION_FAILED" {
			t.Fatalf("%s: %d %s", name, r.Code, r.Body)
		}
		list, _ := r.json(t)["errors"].([]any)
		first, _ := list[0].(map[string]any)
		if len(list) != 1 || first["field"] != "password" || first["code"] != "REQUIRED" {
			t.Fatalf("%s: errors = %v", name, list)
		}
	}
	for name, body := range map[string]string{"깨진 JSON": `{"password":`, "타입 불일치": `{"password":5}`, "빈 본문": ``, "배열": `[]`} {
		e.withdraw(body, access).requireProblem(t, name, nethttp.StatusBadRequest, "MALFORMED_REQUEST")
	}
	if e.w.members[m.ID].Status != domain.StatusActive {
		t.Fatal("검증 실패인데 탈퇴했다")
	}
}

func TestWithdrawHTTP_NFR24_NFR25_NeedsAccessTokenAndCSRFHeaders(t *testing.T) {
	e := newWhEnv(t)
	m := e.active(t, "kimtest")
	access, _ := e.as(t, "kimtest")
	body := map[string]string{"password": ahPass}

	for name, token := range map[string]string{"없음": "", "깨진 토큰": "not-a-jwt"} {
		e.withdraw(body, token).requireProblem(t, name, nethttp.StatusUnauthorized, "UNAUTHENTICATED")
	}
	for name, mod := range map[string]func(*nethttp.Request){
		"Origin 없음": func(r *nethttp.Request) { r.Header.Del("Origin") },
		"다른 Origin": func(r *nethttp.Request) { r.Header.Set("Origin", "https://evil.example") },
		"헤더 없음":     func(r *nethttp.Request) { r.Header.Del("X-TCalendar-CSRF") },
	} {
		r := e.do(nethttp.MethodPost, "/me/withdrawal", body, func(r *nethttp.Request) {
			bearer(access)(r)
			mod(r)
		})
		r.requireProblem(t, name, nethttp.StatusForbidden, "CSRF_REJECTED")
	}
	if e.w.members[m.ID].Status != domain.StatusActive || len(e.spy.events) != 0 {
		t.Fatal("거부인데 탈퇴했다")
	}
}

func TestWithdrawHTTP_ADR08_SubscriberFailureRollsEverythingBackAs500(t *testing.T) {
	e := newWhEnv(t)
	m := e.active(t, "kimtest")
	access, refresh := e.as(t, "kimtest")
	e.spy.eventFail = errAh

	r := e.withdraw(map[string]string{"password": ahPass}, access)
	if r.Code != nethttp.StatusInternalServerError || len(r.Header.Values("Set-Cookie")) != 0 {
		t.Fatalf("구독자 실패 = %d %v", r.Code, r.Header.Values("Set-Cookie"))
	}
	if e.w.members[m.ID].Status != domain.StatusActive || len(e.w.sessions) != 1 {
		t.Fatal("롤백되지 않았다")
	}
	// 세션이 그대로라 같은 토큰과 쿠키가 계속 유효하다.
	if r := e.probe(access); r.Code != nethttp.StatusOK {
		t.Fatalf("롤백 뒤 Access Token = %d", r.Code)
	}
	if r := e.refresh(refresh); r.Code != nethttp.StatusOK {
		t.Fatalf("롤백 뒤 Refresh Token = %d", r.Code)
	}
}

func TestWithdrawHTTP_PR06_HandlerOutsideTheProtectedGroupIsUnauthenticated(t *testing.T) {
	// 보호 그룹 밖에 잘못 등록해도 회원 ID가 없으면 401이다(방어적 확인).
	clk := clock.NewFixed(ahNow)
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)), Clock: clk, PublicOrigin: ahOrigin,
	})
	if err != nil {
		t.Fatal(err)
	}
	memberhttp.NewWithdrawHandler(nil).Register(srv.Public)
	e := &ahEnv{handler: srv.Handler}
	e.do(nethttp.MethodPost, "/me/withdrawal", map[string]string{"password": ahPass}, nil).
		requireProblem(t, "그룹 밖", nethttp.StatusUnauthorized, "UNAUTHENTICATED")
}
