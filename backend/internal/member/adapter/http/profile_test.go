package http_test

// 내 정보(EP-20), 수정(EP-21), 비밀번호 변경(EP-22), 지원 시간대 목록(EP-25) HTTP 시험(BE-16, API 설계 2.1·2.2·2.9·2.10절, 4.3절, TEST-03).
// auth_test.go와 같은 구성이다. 공통 미들웨어가 붙은 httpx.NewServer 위에 핸들러를 보호 그룹으로 등록하고,
// 토큰은 실제 auth.Tokens, 인증은 실제 auth.NewAuthenticator다. 저장소 포트만 메모리 가짜다.
// 실제 DB 위의 흐름(AC-09, BR-06 이벤트)은 member/app의 profile_integration_test.go가 맡는다.

import (
	"bytes"
	"context"
	"log/slog"
	nethttp "net/http"
	"slices"
	"sort"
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

// ---------------------------------------------------------------------
// 가짜 포트
// ---------------------------------------------------------------------

// phMembers는 로그인 시험의 회원 가짜에 프로필이 쓰는 연산을 더한다. byIDFailAt번째 ByID 호출은 오류다
// (1번째는 인증 미들웨어의 활성 확인이라 2번째가 유스케이스의 조회다).
type phMembers struct {
	ahMembers
	calls    *int
	byIDFail int
}

func (f phMembers) ByID(ctx context.Context, id uuid.UUID) (domain.Member, error) {
	*f.calls++
	if f.byIDFail != 0 && *f.calls == f.byIDFail {
		return domain.Member{}, errAh
	}
	return f.ahMembers.ByID(ctx, id)
}

func (f phMembers) Lock(_ context.Context, id uuid.UUID) (domain.Member, error) {
	if err := f.w.check("Members.Lock"); err != nil {
		return domain.Member{}, err
	}
	m, ok := f.w.members[id]
	if !ok {
		return domain.Member{}, app.ErrNotFound
	}
	return m, nil
}

func (f phMembers) ChangeDisplayName(_ context.Context, id uuid.UUID, name domain.DisplayName, _ time.Time) error {
	m := f.w.members[id]
	m.DisplayName = name
	f.w.members[id] = m
	return nil
}

func (f phMembers) ChangeTimeZone(_ context.Context, id uuid.UUID, tz string, _ time.Time) error {
	m := f.w.members[id]
	m.TimeZone = tz
	f.w.members[id] = m
	return nil
}

type phSessions struct{ ahSessions }

func (f phSessions) DeleteOthers(_ context.Context, memberID, current uuid.UUID) (int64, error) {
	var n int64
	for id, s := range f.w.sessions {
		if s.MemberID == memberID && id != current {
			delete(f.w.sessions, id)
			for tid, t := range f.w.tokens {
				if t.SessionID == id {
					delete(f.w.tokens, tid)
				}
			}
			n++
		}
	}
	return n, nil
}

type phRotator struct{ w *ahWorld }

func (f phRotator) RotateCurrent(_ context.Context, sid, memberID uuid.UUID, now time.Time) (bool, error) {
	if s, ok := f.w.sessions[sid]; !ok || s.MemberID != memberID {
		return false, nil
	}
	for id, t := range f.w.tokens {
		if t.SessionID == sid && t.RotatedAt == nil {
			t.RotatedAt = &now
			f.w.tokens[id] = t
			return true, nil
		}
	}
	return false, nil
}

type phRecheckFailures struct{ w *ahWorld }

func (f phRecheckFailures) Get(_ context.Context, id uuid.UUID) (app.FailureCount, error) {
	fc, ok := f.w.failures["recheck:"+id.String()]
	if !ok {
		return app.FailureCount{}, app.ErrNotFound
	}
	return fc, nil
}

func (f phRecheckFailures) Record(_ context.Context, id uuid.UUID, now time.Time) (app.FailureCount, error) {
	k := "recheck:" + id.String()
	fc := f.w.failures[k]
	if fc.Count == 0 || !fc.LastFailedAt.Add(app.RecheckLockDuration).After(now) {
		fc.Count = 0
	}
	fc.Count++
	fc.LastFailedAt = now
	f.w.failures[k] = fc
	return fc, nil
}

func (f phRecheckFailures) Clear(_ context.Context, id uuid.UUID) error {
	delete(f.w.failures, "recheck:"+id.String())
	return nil
}

func (f phRecheckFailures) DeleteStale(context.Context, time.Time) (int64, error) { return 0, nil }

type phEvents struct {
	sent []string
	fail error
}

func (f *phEvents) MemberTimeZoneChanged(_ context.Context, _ uuid.UUID, oldTZ, newTZ string, _ time.Time) error {
	if f.fail != nil {
		return f.fail
	}
	f.sent = append(f.sent, oldTZ+"->"+newTZ)
	return nil
}

// ---------------------------------------------------------------------
// 환경
// ---------------------------------------------------------------------

type phEnv struct {
	*ahEnv
	events  *phEvents
	byIDHit *int
}

// newPhEnv는 Public(로그인)과 Protected(프로필) 그룹을 모두 등록한 서버를 만든다.
// byIDFail이 0이 아니면 그 번째 회원 조회가 실패한다.
func newPhEnv(t *testing.T, byIDFail int) *phEnv {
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
	calls := new(int)
	members := phMembers{ahMembers: ahMembers{w: w}, calls: calls, byIDFail: byIDFail}
	sessions := phSessions{ahSessions{w: w}}
	hasher := ahHasher{w: w}

	authSvc := app.NewAuth(app.AuthDeps{
		Tx: tx, Members: members, LoginFailures: ahFailures{w: w}, Sessions: sessions,
		Hasher: hasher, Tokens: tokens, Secrets: ahSecrets{w: w}, Clock: clk,
	})
	events := &phEvents{}
	profile := app.NewProfile(app.ProfileDeps{
		Tx: tx, Members: members, Sessions: sessions, Rotator: phRotator{w: w},
		Recheck: app.NewRecheck(app.RecheckDeps{Failures: phRecheckFailures{w: w}, Verifier: hasher, Clock: clk}),
		Hasher:  hasher, Tokens: tokens, Secrets: ahSecrets{w: w}, Events: events, Clock: clk,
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
	memberhttp.NewProfileHandler(profile).Register(srv.Protected)
	return &phEnv{
		ahEnv:   &ahEnv{w: w, clk: clk, tokens: tokens, handler: srv.Handler, logs: logs},
		events:  events,
		byIDHit: calls,
	}
}

func bearer(token string) func(*nethttp.Request) {
	return func(r *nethttp.Request) {
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
	}
}

// as는 회원으로 로그인해 Access Token과 Refresh Token을 돌려준다.
func (e *phEnv) as(t *testing.T, loginID string) (access, refresh string) {
	t.Helper()
	r := e.login(loginID, ahPass)
	if r.Code != nethttp.StatusOK {
		t.Fatalf("로그인 실패: %d %s", r.Code, r.Body)
	}
	access, _ = r.json(t)["accessToken"].(string)
	return access, r.refreshValue(t)
}

func (e *phEnv) call(method, path string, body any, token string) ahResp {
	return e.do(method, path, body, bearer(token))
}

func (r ahResp) errorFields(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	list, _ := r.json(t)["errors"].([]any)
	for _, it := range list {
		m, _ := it.(map[string]any)
		out[m["field"].(string)] = m["code"].(string)
	}
	return out
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ---------------------------------------------------------------------
// 인증·CSRF·형식 공통
// ---------------------------------------------------------------------

func TestProfileHTTP_NFR25_AllEndpointsRequireAnAccessToken(t *testing.T) {
	e := newPhEnv(t, 0)
	e.active(t, "kimtest")
	endpoints := []struct {
		method, path string
		body         any
	}{
		{nethttp.MethodGet, "/me", nil},
		{nethttp.MethodPatch, "/me", map[string]string{"displayName": "x"}},
		{nethttp.MethodPut, "/me/password", map[string]string{"currentPassword": ahPass, "newPassword": "NewPassw0rd1"}},
		{nethttp.MethodGet, "/time-zones", nil},
	}
	for _, ep := range endpoints {
		for name, token := range map[string]string{"없음": "", "깨진 토큰": "not-a-jwt"} {
			r := e.call(ep.method, ep.path, ep.body, token)
			r.requireProblem(t, ep.method+" "+ep.path+" "+name, nethttp.StatusUnauthorized, "UNAUTHENTICATED")
			if len(r.Header.Values("Set-Cookie")) != 0 {
				t.Errorf("%s %s: 401에 쿠키가 실렸다", ep.method, ep.path)
			}
		}
	}
	if len(e.w.sessions) != 0 || e.w.members[uuid.Nil()].DisplayName.String() != "" {
		t.Fatal("401인데 상태가 바뀌었다")
	}
}

func TestProfileHTTP_NFR25_ExpiredTokenAndWithdrawnMemberAre401(t *testing.T) {
	e := newPhEnv(t, 0)
	m := e.active(t, "kimtest")
	access, _ := e.as(t, "kimtest")

	e.clk.Advance(auth.AccessTokenTTL)
	e.call(nethttp.MethodGet, "/me", nil, access).requireProblem(t, "만료", nethttp.StatusUnauthorized, "UNAUTHENTICATED")

	e.clk.Set(ahNow)
	mm := e.w.members[m.ID]
	mm.Status = domain.StatusWithdrawn
	e.w.members[m.ID] = mm
	e.call(nethttp.MethodGet, "/me", nil, access).requireProblem(t, "탈퇴", nethttp.StatusUnauthorized, "UNAUTHENTICATED")
}

func TestProfileHTTP_NFR24_ChangingRequestsNeedCSRFHeaders(t *testing.T) {
	e := newPhEnv(t, 0)
	m := e.active(t, "kimtest")
	access, _ := e.as(t, "kimtest")

	mods := map[string]func(*nethttp.Request){
		"Origin 없음": func(r *nethttp.Request) { r.Header.Del("Origin") },
		"다른 Origin": func(r *nethttp.Request) { r.Header.Set("Origin", "https://evil.example") },
		"헤더 없음":     func(r *nethttp.Request) { r.Header.Del("X-TCalendar-CSRF") },
	}
	for name, mod := range mods {
		for _, ep := range []struct {
			method, path string
			body         any
		}{
			{nethttp.MethodPatch, "/me", map[string]string{"displayName": "해킹"}},
			{nethttp.MethodPut, "/me/password", map[string]string{"currentPassword": ahPass, "newPassword": "NewPassw0rd1"}},
		} {
			r := e.do(ep.method, ep.path, ep.body, func(r *nethttp.Request) {
				bearer(access)(r)
				mod(r)
			})
			r.requireProblem(t, ep.method+" "+name, nethttp.StatusForbidden, "CSRF_REJECTED")
		}
	}
	if e.w.members[m.ID].DisplayName.String() != "표시" || e.w.members[m.ID].PasswordHash != "h("+ahPass+")" {
		t.Fatal("CSRF 거부인데 상태가 바뀌었다")
	}
	// 조회(GET)는 CSRF 헤더가 필요 없다.
	r := e.do(nethttp.MethodGet, "/me", nil, func(r *nethttp.Request) {
		bearer(access)(r)
		r.Header.Del("Origin")
		r.Header.Del("X-TCalendar-CSRF")
	})
	if r.Code != nethttp.StatusOK {
		t.Fatalf("GET /me = %d", r.Code)
	}
}

func TestProfileHTTP_Q201_MalformedBodiesAre400(t *testing.T) {
	e := newPhEnv(t, 0)
	e.active(t, "kimtest")
	access, _ := e.as(t, "kimtest")
	bodies := map[string]string{"깨진 JSON": `{"displayName":`, "타입 불일치": `{"displayName":5,"currentPassword":5}`, "빈 본문": ``, "배열": `[]`}
	for _, ep := range []struct{ method, path string }{{nethttp.MethodPatch, "/me"}, {nethttp.MethodPut, "/me/password"}} {
		for name, body := range bodies {
			r := e.call(ep.method, ep.path, body, access)
			r.requireProblem(t, ep.method+" "+name, nethttp.StatusBadRequest, "MALFORMED_REQUEST")
			if len(r.Header.Values("Set-Cookie")) != 0 {
				t.Errorf("%s %s: 오류에 쿠키가 실렸다", ep.method, name)
			}
		}
	}
	// Content-Type이 JSON이 아니면 400이다.
	r := e.do(nethttp.MethodPatch, "/me", `{"displayName":"x"}`, func(r *nethttp.Request) {
		bearer(access)(r)
		r.Header.Set("Content-Type", "text/plain")
	})
	r.requireProblem(t, "text/plain", nethttp.StatusBadRequest, "MALFORMED_REQUEST")
}

func TestProfileHTTP_PR06_HandlersOutsideTheProtectedGroupAreUnauthenticated(t *testing.T) {
	// 인증 미들웨어 없이 Public 그룹에 잘못 등록해도 회원 ID가 없으면 401이다.
	clk := clock.NewFixed(ahNow)
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)), Clock: clk, PublicOrigin: ahOrigin,
	})
	if err != nil {
		t.Fatal(err)
	}
	memberhttp.NewProfileHandler(app.NewProfile(app.ProfileDeps{})).Register(srv.Public)
	e := &ahEnv{handler: srv.Handler, clk: clk}
	for _, ep := range []struct{ method, path string }{
		{nethttp.MethodGet, "/me"}, {nethttp.MethodPatch, "/me"}, {nethttp.MethodPut, "/me/password"},
	} {
		e.do(ep.method, ep.path, map[string]string{}, nil).requireProblem(t, ep.method+" "+ep.path, nethttp.StatusUnauthorized, "UNAUTHENTICATED")
	}
}

// ---------------------------------------------------------------------
// EP-20
// ---------------------------------------------------------------------

func TestMeHTTP_AC07_EP20_ReturnsExactlyTheSpecKeys(t *testing.T) {
	e := newPhEnv(t, 0)
	m := e.seed(t, "kimtest", "Kim@Example.com", domain.StatusActive, ahNow.Add(-time.Hour), "")
	other := e.active(t, "othertest")
	access, _ := e.as(t, "kimtest")

	r := e.call(nethttp.MethodGet, "/me", nil, access)
	if r.Code != nethttp.StatusOK {
		t.Fatalf("status = %d: %s", r.Code, r.Body)
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if r.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", r.Header.Get("Cache-Control"))
	}
	if len(r.Header.Values("Set-Cookie")) != 0 {
		t.Fatal("조회에 쿠키가 실렸다")
	}
	body := r.json(t)
	if keys := sortedKeys(body); !slices.Equal(keys, []string{"displayName", "email", "id", "loginId", "timeZone"}) {
		t.Fatalf("응답 키 = %v, 명세의 5개만 있어야 한다(변경 대기 정보 없음, AC-07, BR-54)", keys)
	}
	want := map[string]any{"id": m.ID.String(), "loginId": "kimtest", "email": "Kim@Example.com", "displayName": "표시", "timeZone": "Asia/Seoul"}
	for k, v := range want {
		if body[k] != v {
			t.Errorf("%s = %v, want %v", k, body[k], v)
		}
	}
	if strings.Contains(string(r.Body), other.ID.String()) || strings.Contains(string(r.Body), "passwordHash") {
		t.Fatal("다른 회원이나 비밀번호 해시가 응답에 있다")
	}
}

func TestMeHTTP_AC07_EachMemberSeesOnlyTheirOwnInfo(t *testing.T) {
	e := newPhEnv(t, 0)
	a := e.active(t, "kimtest")
	b := e.active(t, "othertest")
	tokA, _ := e.as(t, "kimtest")
	tokB, _ := e.as(t, "othertest")
	if got := e.call(nethttp.MethodGet, "/me", nil, tokA).json(t)["id"]; got != a.ID.String() {
		t.Fatalf("A의 응답 id = %v", got)
	}
	if got := e.call(nethttp.MethodGet, "/me", nil, tokB).json(t)["id"]; got != b.ID.String() {
		t.Fatalf("B의 응답 id = %v", got)
	}
}

// ---------------------------------------------------------------------
// EP-21
// ---------------------------------------------------------------------

func TestUpdateHTTP_AC08_EP21_ChangesAndReturnsTheMember(t *testing.T) {
	e := newPhEnv(t, 0)
	m := e.active(t, "kimtest")
	access, _ := e.as(t, "kimtest")

	r := e.call(nethttp.MethodPatch, "/me", map[string]string{"timeZone": "America/New_York"}, access)
	if r.Code != nethttp.StatusOK {
		t.Fatalf("status = %d: %s", r.Code, r.Body)
	}
	body := r.json(t)
	if body["timeZone"] != "America/New_York" || body["displayName"] != "표시" || len(body) != 5 {
		t.Fatalf("body = %v", body)
	}
	if !slices.Equal(e.events.sent, []string{"Asia/Seoul->America/New_York"}) {
		t.Fatalf("events = %v", e.events.sent)
	}

	r = e.call(nethttp.MethodPatch, "/me", map[string]string{"displayName": "  새 이름  "}, access)
	if r.Code != nethttp.StatusOK || r.json(t)["displayName"] != "새 이름" || r.json(t)["timeZone"] != "America/New_York" {
		t.Fatalf("이름 변경: %d %s", r.Code, r.Body)
	}
	if len(e.events.sent) != 1 {
		t.Fatalf("이름 변경이 시간대 이벤트를 냈다: %v", e.events.sent)
	}
	if e.w.members[m.ID].DisplayName.String() != "새 이름" {
		t.Fatal("저장되지 않았다")
	}

	// 이어서 조회해도 같다.
	got := e.call(nethttp.MethodGet, "/me", nil, access).json(t)
	if got["displayName"] != "새 이름" || got["timeZone"] != "America/New_York" {
		t.Fatalf("GET /me = %v", got)
	}
}

func TestUpdateHTTP_EP21_IgnoresEmailLoginIDAndUnknownFieldsAndNulls(t *testing.T) {
	e := newPhEnv(t, 0)
	m := e.active(t, "kimtest")
	access, _ := e.as(t, "kimtest")

	r := e.call(nethttp.MethodPatch, "/me", `{"displayName":"새 이름","email":"evil@example.com","loginId":"hacker","id":"x","passwordHash":"y","extra":1}`, access)
	if r.Code != nethttp.StatusOK {
		t.Fatalf("status = %d: %s", r.Code, r.Body)
	}
	got := e.w.members[m.ID]
	if got.Email.String() != "kimtest@example.com" || got.LoginID.String() != "kimtest" || got.ID != m.ID || got.PasswordHash != "h("+ahPass+")" {
		t.Fatalf("무시해야 할 필드가 반영됐다: %+v", got)
	}

	// null과 빈 객체는 바꾸지 않는다.
	for _, body := range []string{`{}`, `{"displayName":null,"timeZone":null}`} {
		r := e.call(nethttp.MethodPatch, "/me", body, access)
		if r.Code != nethttp.StatusOK || r.json(t)["displayName"] != "새 이름" || r.json(t)["timeZone"] != "Asia/Seoul" {
			t.Fatalf("%s: %d %s", body, r.Code, r.Body)
		}
	}
}

func TestUpdateHTTP_BR06_Q136_EP21_UnsupportedTimeZoneIs422FieldError(t *testing.T) {
	for _, tz := range []string{"Mars/Olympus", "", "Local", strings.Repeat("a", 65)} {
		e := newPhEnv(t, 0)
		m := e.active(t, "kimtest")
		access, _ := e.as(t, "kimtest")
		r := e.call(nethttp.MethodPatch, "/me", map[string]string{"timeZone": tz}, access)
		r.requireProblem(t, "tz="+tz, nethttp.StatusUnprocessableEntity, "VALIDATION_FAILED")
		if f := r.errorFields(t); len(f) != 1 || f["timeZone"] != "TIME_ZONE_UNSUPPORTED" {
			t.Fatalf("errors = %v", f)
		}
		if e.w.members[m.ID].TimeZone != "Asia/Seoul" || len(e.events.sent) != 0 {
			t.Fatal("거부했는데 저장하거나 이벤트를 냈다")
		}
	}
}

func TestUpdateHTTP_Q136_AliasIsAcceptedAndStoredAsGiven(t *testing.T) {
	e := newPhEnv(t, 0)
	e.active(t, "kimtest")
	access, _ := e.as(t, "kimtest")
	r := e.call(nethttp.MethodPatch, "/me", map[string]string{"timeZone": "Asia/Calcutta"}, access)
	if r.Code != nethttp.StatusOK || r.json(t)["timeZone"] != "Asia/Calcutta" {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

func TestUpdateHTTP_AC08_EP21_DisplayNameErrors(t *testing.T) {
	tests := []struct{ name, in, code string }{
		{"빈 값", "", "REQUIRED"},
		{"공백만", "   ", "REQUIRED"},
		{"31자", strings.Repeat("가", 31), "LENGTH_OUT_OF_RANGE"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newPhEnv(t, 0)
			e.active(t, "kimtest")
			access, _ := e.as(t, "kimtest")
			r := e.call(nethttp.MethodPatch, "/me", map[string]string{"displayName": tc.in}, access)
			r.requireProblem(t, tc.name, nethttp.StatusUnprocessableEntity, "VALIDATION_FAILED")
			if f := r.errorFields(t); len(f) != 1 || f["displayName"] != tc.code {
				t.Fatalf("errors = %v", f)
			}
		})
	}

	t.Run("두 필드가 모두 틀리면 오류 두 개", func(t *testing.T) {
		e := newPhEnv(t, 0)
		e.active(t, "kimtest")
		access, _ := e.as(t, "kimtest")
		r := e.call(nethttp.MethodPatch, "/me", map[string]string{"displayName": "", "timeZone": "Mars/Olympus"}, access)
		f := r.errorFields(t)
		if r.Code != nethttp.StatusUnprocessableEntity || f["displayName"] != "REQUIRED" || f["timeZone"] != "TIME_ZONE_UNSUPPORTED" {
			t.Fatalf("%d %v", r.Code, f)
		}
	})
}

// ---------------------------------------------------------------------
// EP-22
// ---------------------------------------------------------------------

func TestChangePasswordHTTP_AC09_Q79_EP22_ReturnsTokenResponseAndCookie(t *testing.T) {
	e := newPhEnv(t, 0)
	m := e.active(t, "kimtest")
	access, oldRefresh := e.as(t, "kimtest")
	_, otherRefresh := e.as(t, "kimtest")
	_, sid, _ := e.tokens.VerifySession(access)

	r := e.call(nethttp.MethodPut, "/me/password", map[string]string{"currentPassword": ahPass, "newPassword": "NewPassw0rd1"}, access)
	if r.Code != nethttp.StatusOK {
		t.Fatalf("status = %d: %s", r.Code, r.Body)
	}
	if r.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", r.Header.Get("Cache-Control"))
	}
	body := r.json(t)
	if keys := sortedKeys(body); !slices.Equal(keys, []string{"accessToken", "expiresIn", "member", "tokenType"}) {
		t.Fatalf("본문 키 = %v", keys)
	}
	if body["tokenType"] != "Bearer" || body["expiresIn"] != float64(900) {
		t.Fatalf("tokenType=%v expiresIn=%v", body["tokenType"], body["expiresIn"])
	}
	member, _ := body["member"].(map[string]any)
	if keys := sortedKeys(member); !slices.Equal(keys, []string{"displayName", "email", "id", "loginId", "timeZone"}) || member["id"] != m.ID.String() {
		t.Fatalf("member = %v", member)
	}
	newAccess, _ := body["accessToken"].(string)
	gotID, gotSID, err := e.tokens.VerifySession(newAccess)
	if err != nil || gotID != m.ID || gotSID != sid {
		t.Fatalf("새 Access Token = (%v, %v, %v), want 같은 세션 %v", gotID, gotSID, err, sid)
	}

	// 쿠키: 속성이 EP-01과 같고 값이 새 Refresh Token이며 본문에는 없다.
	newRefresh := r.refreshValue(t)
	if newRefresh == oldRefresh || strings.Contains(string(r.Body), newRefresh) {
		t.Fatal("새 Refresh Token이 옛 값이거나 본문에 있다")
	}

	// 다른 기기는 끊기고 현재 기기는 새 쿠키로 계속 쓴다. 옛 쿠키는 재사용이다.
	e.refresh(otherRefresh).requireProblem(t, "다른 기기", nethttp.StatusUnauthorized, "REFRESH_TOKEN_INVALID")
	if r := e.refresh(newRefresh); r.Code != nethttp.StatusOK {
		t.Fatalf("현재 기기 갱신 = %d: %s", r.Code, r.Body)
	}
	e.refresh(oldRefresh).requireProblem(t, "옛 쿠키", nethttp.StatusUnauthorized, "REFRESH_TOKEN_INVALID")

	// 새 비밀번호로만 로그인된다.
	if r := e.login("kimtest", "NewPassw0rd1"); r.Code != nethttp.StatusOK {
		t.Fatalf("새 비밀번호 로그인 = %d", r.Code)
	}
	e.login("kimtest", ahPass).requireProblem(t, "옛 비밀번호", nethttp.StatusUnauthorized, "INVALID_CREDENTIALS")
}

func TestChangePasswordHTTP_Q79_TokenWithoutSIDStillGetsANewSession(t *testing.T) {
	e := newPhEnv(t, 0)
	m := e.active(t, "kimtest")
	e.as(t, "kimtest")
	noSID, _, err := e.tokens.Issue(m.ID)
	if err != nil {
		t.Fatal(err)
	}
	r := e.call(nethttp.MethodPut, "/me/password", map[string]string{"currentPassword": ahPass, "newPassword": "NewPassw0rd1"}, noSID)
	if r.Code != nethttp.StatusOK {
		t.Fatalf("status = %d: %s", r.Code, r.Body)
	}
	if len(e.w.sessions) != 1 {
		t.Fatalf("세션 = %d, 새 세션 하나만 남아야 한다", len(e.w.sessions))
	}
	access, _ := r.json(t)["accessToken"].(string)
	if _, sid, _ := e.tokens.VerifySession(access); sid == uuid.Nil() {
		t.Fatal("새 Access Token에 sid가 없다")
	}
	_ = r.refreshValue(t)
}

func TestChangePasswordHTTP_EP22_ErrorsCarryNoCookieAndChangeNothing(t *testing.T) {
	tests := []struct {
		name     string
		body     any
		status   int
		code     string
		wantErrs map[string]string
	}{
		{"둘 다 빈 값", map[string]string{"currentPassword": "", "newPassword": ""}, 422, "VALIDATION_FAILED",
			map[string]string{"currentPassword": "REQUIRED", "newPassword": "REQUIRED"}},
		{"필드 없음", `{}`, 422, "VALIDATION_FAILED",
			map[string]string{"currentPassword": "REQUIRED", "newPassword": "REQUIRED"}},
		{"현재 비밀번호 틀림", map[string]string{"currentPassword": ahWrong, "newPassword": "NewPassw0rd1"}, 403, "CURRENT_PASSWORD_INCORRECT", nil},
		{"새 비밀번호 정책 위반", map[string]string{"currentPassword": ahPass, "newPassword": "short"}, 422, "VALIDATION_FAILED",
			map[string]string{"newPassword": "PASSWORD_POLICY_VIOLATION"}},
		{"새 비밀번호가 로그인 식별자", map[string]string{"currentPassword": ahPass, "newPassword": "kimtest99"}, 422, "VALIDATION_FAILED",
			map[string]string{"newPassword": "PASSWORD_SAME_AS_LOGIN_ID"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newPhEnv(t, 0)
			m := e.active(t, "kimtest99")
			access, _ := e.as(t, "kimtest99")
			e.as(t, "kimtest99")
			r := e.call(nethttp.MethodPut, "/me/password", tc.body, access)
			r.requireProblem(t, tc.name, tc.status, tc.code)
			if len(r.Header.Values("Set-Cookie")) != 0 {
				t.Fatalf("오류 응답에 쿠키가 실렸다: %v", r.Header.Values("Set-Cookie"))
			}
			if tc.wantErrs != nil {
				got := r.errorFields(t)
				if len(got) != len(tc.wantErrs) {
					t.Fatalf("errors = %v, want %v", got, tc.wantErrs)
				}
				for k, v := range tc.wantErrs {
					if got[k] != v {
						t.Errorf("errors[%s] = %q, want %q", k, got[k], v)
					}
				}
			}
			if e.w.members[m.ID].PasswordHash != "h("+ahPass+")" || len(e.w.sessions) != 2 {
				t.Fatal("거부했는데 비밀번호나 세션이 바뀌었다")
			}
			if strings.Contains(string(r.Body), ahPass) || strings.Contains(string(r.Body), ahWrong) {
				t.Fatal("응답에 비밀번호가 있다")
			}
		})
	}
}

func TestChangePasswordHTTP_Q223_EP22_LockedAfterFiveWrongWithRetryAfter(t *testing.T) {
	e := newPhEnv(t, 0)
	m := e.active(t, "kimtest")
	access, refresh := e.as(t, "kimtest")
	put := func(current string) ahResp {
		return e.call(nethttp.MethodPut, "/me/password", map[string]string{"currentPassword": current, "newPassword": "NewPassw0rd1"}, access)
	}

	for i := 1; i <= 5; i++ {
		put(ahWrong).requireProblem(t, "틀림", nethttp.StatusForbidden, "CURRENT_PASSWORD_INCORRECT")
	}
	r := put(ahWrong)
	r.requireProblem(t, "6번째", nethttp.StatusTooManyRequests, "CURRENT_PASSWORD_LOCKED")
	if r.Header.Get("Retry-After") != "900" || r.json(t)["retryAfterSeconds"] != float64(900) {
		t.Fatalf("Retry-After=%q retryAfterSeconds=%v, want 900", r.Header.Get("Retry-After"), r.json(t)["retryAfterSeconds"])
	}
	if len(r.Header.Values("Set-Cookie")) != 0 {
		t.Fatal("429에 쿠키가 실렸다")
	}

	// 올바른 비밀번호도 거부하고 남은 시간이 줄어든다(올림).
	e.clk.Advance(90*time.Second + 500*time.Millisecond)
	r = put(ahPass)
	r.requireProblem(t, "잠금 중 올바른 비밀번호", nethttp.StatusTooManyRequests, "CURRENT_PASSWORD_LOCKED")
	if r.Header.Get("Retry-After") != "810" { // 900 - 90.5 = 809.5 → 810
		t.Fatalf("Retry-After = %q, want 810", r.Header.Get("Retry-After"))
	}

	// 로그인 세션은 유지된다.
	if r := e.call(nethttp.MethodGet, "/me", nil, access); r.Code != nethttp.StatusOK {
		t.Fatalf("잠금 중 GET /me = %d", r.Code)
	}
	if r := e.refresh(refresh); r.Code != nethttp.StatusOK {
		t.Fatalf("잠금 중 Refresh = %d", r.Code)
	}
	if e.w.members[m.ID].PasswordHash != "h("+ahPass+")" {
		t.Fatal("잠금 중 비밀번호가 바뀌었다")
	}

	// 마지막 실패 15분 정각에 풀린다.
	e.clk.Set(ahNow.Add(app.RecheckLockDuration))
	access2, _ := e.login("kimtest", ahPass).json(t)["accessToken"].(string)
	access = access2
	if r := put(ahPass); r.Code != nethttp.StatusOK {
		t.Fatalf("15분 정각 = %d: %s", r.Code, r.Body)
	}
}

// ---------------------------------------------------------------------
// EP-25
// ---------------------------------------------------------------------

func TestTimeZonesHTTP_EP25_SortedListWithPrivateCache(t *testing.T) {
	e := newPhEnv(t, 0)
	e.active(t, "kimtest")
	access, _ := e.as(t, "kimtest")

	r := e.call(nethttp.MethodGet, "/time-zones", nil, access)
	if r.Code != nethttp.StatusOK {
		t.Fatalf("status = %d: %s", r.Code, r.Body)
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cc := r.Header.Get("Cache-Control"); cc != "private, max-age=86400" {
		t.Fatalf("Cache-Control = %q, want private, max-age=86400", cc)
	}
	if len(r.Header.Values("Set-Cookie")) != 0 {
		t.Fatal("쿠키가 실렸다")
	}
	body := r.json(t)
	if len(body) != 1 {
		t.Fatalf("본문 키 = %v, items만 있어야 한다", sortedKeys(body))
	}
	raw, _ := body["items"].([]any)
	items := make([]string, len(raw))
	for i, v := range raw {
		items[i], _ = v.(string)
	}
	if !slices.Equal(items, domain.SupportedTimeZones()) || !sort.StringsAreSorted(items) {
		t.Fatal("도메인 목록과 다르거나 이름순이 아니다")
	}
	for _, want := range []string{"UTC", "Asia/Seoul", "America/New_York"} {
		if !slices.Contains(items, want) {
			t.Errorf("%s가 없다", want)
		}
	}
	if slices.Contains(items, "Asia/Calcutta") {
		t.Error("별칭이 목록에 있다")
	}
}

// ---------------------------------------------------------------------
// 500 비노출
// ---------------------------------------------------------------------

func TestProfileHTTP_NFR21_InfrastructureFailuresAre500WithoutDetail(t *testing.T) {
	assert500 := func(t *testing.T, e *phEnv, r ahResp) {
		t.Helper()
		r.requireProblem(t, "500", nethttp.StatusInternalServerError, "INTERNAL_ERROR")
		if strings.Contains(string(r.Body), "secret-detail") || strings.Contains(e.logs.String(), "secret-detail") {
			t.Fatal("원 오류 문자열이 응답이나 로그에 있다")
		}
		if len(r.Header.Values("Set-Cookie")) != 0 {
			t.Fatal("500에 쿠키가 실렸다")
		}
	}

	t.Run("GET /me", func(t *testing.T) {
		e := newPhEnv(t, 2) // 2번째 ByID(유스케이스의 조회)가 실패
		e.active(t, "kimtest")
		access, _ := e.as(t, "kimtest") // 로그인 중 ByID는 ByLoginID라 호출 수에 안 센다
		assert500(t, e, e.call(nethttp.MethodGet, "/me", nil, access))
	})
	t.Run("PATCH /me", func(t *testing.T) {
		e := newPhEnv(t, 0)
		m := e.active(t, "kimtest")
		access, _ := e.as(t, "kimtest")
		e.w.failOn = "Members.Lock"
		assert500(t, e, e.call(nethttp.MethodPatch, "/me", map[string]string{"displayName": "새 이름"}, access))
		if e.w.members[m.ID].DisplayName.String() != "표시" {
			t.Fatal("실패했는데 저장됐다")
		}
	})
	t.Run("PATCH /me 이벤트 구독자 실패는 되돌린다", func(t *testing.T) {
		e := newPhEnv(t, 0)
		m := e.active(t, "kimtest")
		access, _ := e.as(t, "kimtest")
		e.events.fail = errAh
		assert500(t, e, e.call(nethttp.MethodPatch, "/me", map[string]string{"timeZone": "Europe/London"}, access))
		if e.w.members[m.ID].TimeZone != "Asia/Seoul" {
			t.Fatal("구독자가 실패했는데 시간대가 저장됐다")
		}
	})
	t.Run("PUT /me/password", func(t *testing.T) {
		e := newPhEnv(t, 0)
		m := e.active(t, "kimtest")
		access, _ := e.as(t, "kimtest")
		e.w.failOn = "Members.Lock"
		assert500(t, e, e.call(nethttp.MethodPut, "/me/password", map[string]string{"currentPassword": ahPass, "newPassword": "NewPassw0rd1"}, access))
		if e.w.members[m.ID].PasswordHash != "h("+ahPass+")" {
			t.Fatal("실패했는데 비밀번호가 바뀌었다")
		}
	})
}
