package http_test

// 비밀번호 재설정(EP-14~EP-16) HTTP 시험(BE-15, API 설계 4장·5.6절·2.9절·2.11절, TEST-03).
// 기대는 BE-15 완료 조건과 AC-74~AC-77, EP 오류 표에서 끌어냈다. 공통 미들웨어(오류 형식, CSRF)가 붙은 httpx.NewServer 위에
// 핸들러를 얹고, app.PasswordReset은 메모리 가짜 포트로 조립한다(오류 시 되돌림 포함).
// 실제 DB를 거치는 같은 시나리오는 member/app의 reset_integration_test.go가 맡는다.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	nethttp "net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	memberhttp "tcalendar/backend/internal/member/adapter/http"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
)

var rzNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

const (
	rzOld = "Oldpass123"
	rzNew = "newSeoul2027"
)

type rzRec struct {
	member uuid.UUID
	kind   app.MailKind
	at     time.Time
}

type rzStore struct {
	members  map[uuid.UUID]domain.Member
	links    map[uuid.UUID]app.LinkRecord
	recs     []rzRec
	jobs     []app.MailKind
	sessions map[uuid.UUID]int // 회원 -> 세션 수
	login    map[string]int
	recheck  map[uuid.UUID]int
	failing  bool // 메일 작업 등록이 실패한다
}

func (s *rzStore) clone() *rzStore {
	return &rzStore{
		members: maps.Clone(s.members), links: maps.Clone(s.links), recs: slices.Clone(s.recs),
		jobs: slices.Clone(s.jobs), sessions: maps.Clone(s.sessions), login: maps.Clone(s.login),
		recheck: maps.Clone(s.recheck),
	}
}

func (s *rzStore) restore(from *rzStore) {
	s.members, s.links, s.recs, s.jobs, s.sessions, s.login, s.recheck =
		from.members, from.links, from.recs, from.jobs, from.sessions, from.login, from.recheck
}

type rzTx struct{ s *rzStore }

func (t rzTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	snap := t.s.clone()
	err := fn(ctx)
	if err != nil {
		t.s.restore(snap)
	}
	return err
}

type rzMembers struct {
	app.Members
	s *rzStore
}

func (f rzMembers) ByID(_ context.Context, id uuid.UUID) (domain.Member, error) {
	if m, ok := f.s.members[id]; ok {
		return m, nil
	}
	return domain.Member{}, app.ErrNotFound
}

func (f rzMembers) ByLoginID(_ context.Context, id domain.LoginID) (domain.Member, error) {
	for _, m := range f.s.members {
		if m.LoginID == id {
			return m, nil
		}
	}
	return domain.Member{}, app.ErrNotFound
}

func (f rzMembers) ActiveByEmail(_ context.Context, e domain.Email) (domain.Member, error) {
	for _, m := range f.s.members {
		if m.Status == domain.StatusActive && m.Email.Key() == e.Key() {
			return m, nil
		}
	}
	return domain.Member{}, app.ErrNotFound
}

func (f rzMembers) Lock(ctx context.Context, id uuid.UUID) (domain.Member, error) {
	return f.ByID(ctx, id)
}

func (f rzMembers) ChangePasswordHash(_ context.Context, id uuid.UUID, hash string, _ time.Time) error {
	m, ok := f.s.members[id]
	if !ok || m.Status != domain.StatusActive {
		return app.ErrNotUpdated
	}
	m.PasswordHash = hash
	f.s.members[id] = m
	return nil
}

type rzLinks struct {
	app.Links
	s *rzStore
}

func (f rzLinks) Create(_ context.Context, rec app.LinkRecord) (app.LinkRecord, error) {
	f.s.links[rec.ID] = rec
	return rec, nil
}

func (f rzLinks) SupersedeCurrent(_ context.Context, id uuid.UUID, p domain.LinkPurpose, now time.Time) (int64, error) {
	var n int64
	for k, rec := range f.s.links {
		if rec.MemberID == id && rec.Purpose == p && rec.UsedAt == nil && rec.SupersededAt == nil {
			rec.Link = rec.Supersede(now)
			f.s.links[k] = rec
			n++
		}
	}
	return n, nil
}

func (f rzLinks) find(hash []byte, p domain.LinkPurpose, now time.Time) (uuid.UUID, app.LinkRecord, bool) {
	for k, rec := range f.s.links {
		if rec.Purpose == p && slices.Equal(rec.TokenHash, hash) && rec.Check(now) == nil {
			return k, rec, true
		}
	}
	return uuid.UUID{}, app.LinkRecord{}, false
}

func (f rzLinks) FindValid(_ context.Context, hash []byte, p domain.LinkPurpose, now time.Time) (app.LinkRecord, error) {
	if _, rec, ok := f.find(hash, p, now); ok {
		return rec, nil
	}
	return app.LinkRecord{}, app.ErrNotFound
}

func (f rzLinks) Use(_ context.Context, hash []byte, p domain.LinkPurpose, now time.Time) (app.LinkRecord, error) {
	k, rec, ok := f.find(hash, p, now)
	if !ok {
		return app.LinkRecord{}, app.ErrNotFound
	}
	rec.UsedAt = &now
	f.s.links[k] = rec
	return rec, nil
}

type rzRecords struct {
	app.MailRecords
	s *rzStore
}

func (f rzRecords) CountRecent(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) (int, error) {
	n := 0
	for _, r := range f.s.recs {
		if r.member == id && r.kind == kind && r.at.After(now.Add(-time.Hour)) {
			n++
		}
	}
	return n, nil
}

func (f rzRecords) Record(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) error {
	f.s.recs = append(f.s.recs, rzRec{id, kind, now})
	return nil
}

type rzSessions struct {
	app.Sessions
	s *rzStore
}

func (f rzSessions) DeleteByMember(_ context.Context, id uuid.UUID) (int64, error) {
	n := f.s.sessions[id]
	delete(f.s.sessions, id)
	return int64(n), nil
}

type rzLoginFailures struct {
	app.LoginFailures
	s *rzStore
}

func (f rzLoginFailures) Clear(_ context.Context, id domain.LoginID) error {
	delete(f.s.login, id.String())
	return nil
}

type rzRecheckFailures struct {
	app.RecheckFailures
	s *rzStore
}

func (f rzRecheckFailures) Clear(_ context.Context, id uuid.UUID) error {
	delete(f.s.recheck, id)
	return nil
}

type rzMail struct{ s *rzStore }

func (f rzMail) EnqueueMail(_ context.Context, kind app.MailKind, _ uuid.UUID, _ string) error {
	if f.s.failing {
		return errors.New("queue down: secret-detail")
	}
	f.s.jobs = append(f.s.jobs, kind)
	return nil
}

type rzHasher struct{}

func (rzHasher) Hash(_ context.Context, pw string) (string, error) { return "h(" + pw + ")", nil }

type rzSecrets struct{}

func (rzSecrets) Hash(s string) []byte { return auth.HashSecret(s) }

type rzEnv struct {
	s   *rzStore
	clk *clock.Fixed
	h   nethttp.Handler
}

func newRzEnv(t *testing.T, limiter func(clock.Clock) *httpx.RateLimiter) *rzEnv {
	t.Helper()
	s := &rzStore{
		members: map[uuid.UUID]domain.Member{}, links: map[uuid.UUID]app.LinkRecord{},
		sessions: map[uuid.UUID]int{}, login: map[string]int{}, recheck: map[uuid.UUID]int{},
	}
	clk := clock.NewFixed(rzNow)
	svc := app.NewPasswordReset(app.ResetDeps{
		Tx: rzTx{s: s}, Members: rzMembers{s: s}, Links: rzLinks{s: s}, MailRecords: rzRecords{s: s},
		Sessions: rzSessions{s: s}, LoginFailures: rzLoginFailures{s: s}, RecheckFailures: rzRecheckFailures{s: s},
		Hasher: rzHasher{}, Secrets: rzSecrets{}, Mail: rzMail{s: s}, Clock: clk,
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
	memberhttp.NewResetHandler(svc, lim).Register(srv.Public)
	return &rzEnv{s: s, clk: clk, h: srv.Handler}
}

func (e *rzEnv) seed(loginID, email string, status domain.MemberStatus) domain.Member {
	id, _ := domain.NewLoginID(loginID)
	m := domain.Member{ID: uuid.NewV7(), LoginID: id, Status: status, RegisteredAt: rzNow.Add(-72 * time.Hour), TimeZone: "UTC"}
	if status != domain.StatusWithdrawn {
		m.Email, _ = domain.NewEmail(email)
		m.PasswordHash = "h(" + rzOld + ")"
	}
	e.s.members[m.ID] = m
	return m
}

func (e *rzEnv) issue(memberID uuid.UUID, token string, issuedAt time.Time) {
	link, _ := domain.NewLink(domain.LinkPasswordReset, domain.Email{}, issuedAt)
	rec := app.LinkRecord{ID: uuid.NewV7(), MemberID: memberID, TokenHash: auth.HashSecret(token), Link: link}
	e.s.links[rec.ID] = rec
}

func (e *rzEnv) post(path string, body any, mod func(*nethttp.Request)) hResp {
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

func (e *rzEnv) request(v string) hResp {
	return e.post("/password-resets", map[string]string{"loginIdOrEmail": v}, nil)
}

func (e *rzEnv) check(token string) hResp {
	return e.post("/password-resets/token-checks", map[string]string{"token": token}, nil)
}

func (e *rzEnv) complete(token, pw string) hResp {
	return e.post("/password-resets/completions", map[string]string{"token": token, "newPassword": pw}, nil)
}

func rzPasswordOf(e *rzEnv, id uuid.UUID) string { return e.s.members[id].PasswordHash }

// ---------------------------------------------------------------------
// EP-14: 모든 분기가 같은 202(AC-74, BR-52, 2.11절, NFR-29)
// ---------------------------------------------------------------------

func TestResetHTTP_EP14_AC74_BR52_FiveBranchesGiveTheSame202AndOnlyActiveMembersGetAJob(t *testing.T) {
	inputs := []struct {
		name, input string
		wantJob     bool
	}{
		{"활성 회원 식별자", "kim01", true},
		{"활성 회원 이메일(소문자)", "kim@example.com", true},
		{"없는 식별자", "nobody", false},
		{"인증 대기 가입", "choi04", false},
		{"탈퇴 회원", "lee02", false},
		{"없는 이메일", "nobody@example.com", false},
		{"형식이 틀린 이메일", "a@@", false},
		{"형식이 틀린 식별자", "!!", false},
	}
	var first hResp
	for i, in := range inputs {
		e := newRzEnv(t, nil)
		e.seed("kim01", "Kim@Example.com", domain.StatusActive)
		e.seed("choi04", "choi@example.com", domain.StatusPendingVerification)
		e.seed("lee02", "", domain.StatusWithdrawn)

		r := e.request(in.input)
		if r.Code != 202 || len(r.Body) != 0 {
			t.Fatalf("%s: %d %q, 기대 본문 없는 202", in.name, r.Code, r.Body)
		}
		if r.Header.Get("Set-Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Errorf("%s: 토큰·쿠키가 있다: %v", in.name, r.Header)
		}
		if gotJob := len(e.s.jobs) == 1 && e.s.jobs[0] == app.MailPasswordReset; gotJob != in.wantJob || len(e.s.jobs) > 1 {
			t.Errorf("%s: 작업 %v, 기대 작업 있음=%v", in.name, e.s.jobs, in.wantJob)
		}
		if i == 0 {
			first = r
			continue
		}
		if !bytes.Equal(first.Body, r.Body) ||
			!hSameHeaders(hHeadersWithoutRequestID(first.Header), hHeadersWithoutRequestID(r.Header)) {
			t.Errorf("%s: 응답이 다르다:\n%v\n%v", in.name, first.Header, r.Header)
		}
	}
}

func TestResetHTTP_EP14_AC76_Q106_FourthRequestInAnHourHasTheSameResponseButNoJob(t *testing.T) {
	e := newRzEnv(t, nil)
	e.seed("kim01", "Kim@Example.com", domain.StatusActive)
	var ref hResp
	for i, step := range []struct {
		at    time.Duration
		input string
	}{{0, "kim01"}, {10 * time.Minute, "kim@example.com"}, {20 * time.Minute, "kim01"}, {30 * time.Minute, "kim01"}} {
		e.clk.Set(rzNow.Add(step.at))
		r := e.request(step.input)
		if r.Code != 202 || len(r.Body) != 0 {
			t.Fatalf("%d번째: %d %q", i+1, r.Code, r.Body)
		}
		if i == 0 {
			ref = r
		} else if !hSameHeaders(hHeadersWithoutRequestID(ref.Header), hHeadersWithoutRequestID(r.Header)) {
			t.Errorf("%d번째 헤더가 다르다: %v / %v", i+1, ref.Header, r.Header)
		}
		wantJobs := min(i+1, 3)
		if len(e.s.jobs) != wantJobs {
			t.Errorf("%d번째 뒤 작업 %d건, 기대 %d건", i+1, len(e.s.jobs), wantJobs)
		}
	}
	e.clk.Set(rzNow.Add(time.Hour))
	if r := e.request("kim01"); r.Code != 202 || len(e.s.jobs) != 4 {
		t.Errorf("11:00:00: %d, 작업 %d건, 기대 202와 4건", r.Code, len(e.s.jobs))
	}
}

func TestResetHTTP_EP14_ValidationAndMalformedBodies(t *testing.T) {
	e := newRzEnv(t, nil)
	e.seed("kim01", "kim@example.com", domain.StatusActive)
	for name, body := range map[string]any{
		"빈 값":        map[string]string{"loginIdOrEmail": ""},
		"공백뿐":        map[string]string{"loginIdOrEmail": "   "},
		"필드 없음":      map[string]string{},
		"모르는 필드만 있음": map[string]string{"loginId": "kim01"},
	} {
		r := e.post("/password-resets", body, nil)
		code, fields := r.problem(t)
		if r.Code != 422 || code != "VALIDATION_FAILED" || len(fields) != 1 ||
			fields[0]["field"] != "loginIdOrEmail" || fields[0]["code"] != "REQUIRED" {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
	}
	for name, body := range map[string]string{"JSON 아님": "not json", "빈 본문": "", "형식이 다른 값": `{"loginIdOrEmail":1}`} {
		r := e.post("/password-resets", body, nil)
		if code, _ := r.problem(t); r.Code != 400 || code != "MALFORMED_REQUEST" {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
	}
	if len(e.s.jobs) != 0 {
		t.Error("실패한 요청이 작업을 등록했다")
	}
}

// ---------------------------------------------------------------------
// EP-15: 확인은 소모하지 않는다(Q-207), 사유 구분 없는 400(AC-75, Q-163)
// ---------------------------------------------------------------------

func TestResetHTTP_EP15_Q207_AC75_CheckGives204WithoutConsumingAndLinkInvalidWithoutReason(t *testing.T) {
	e := newRzEnv(t, nil)
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	e.issue(kim.ID, "R1-value", rzNow)

	for i := range 3 {
		r := e.check("R1-value")
		if r.Code != 204 || len(r.Body) != 0 || r.Header.Get("Set-Cookie") != "" {
			t.Fatalf("%d번째: %d %q %v, 기대 본문 없는 204", i+1, r.Code, r.Body, r.Header)
		}
	}
	if rzPasswordOf(e, kim.ID) != "h("+rzOld+")" {
		t.Error("확인이 비밀번호를 바꿨다")
	}
	if r := e.complete("R1-value", rzNew); r.Code != 204 {
		t.Fatalf("확인 뒤 완료 = %d %s", r.Code, r.Body)
	}

	// 사유별(쓴 링크, 모르는 값, 만료, 대체됨)로 응답이 같다.
	e2 := newRzEnv(t, nil)
	kim2 := e2.seed("kim01", "kim@example.com", domain.StatusActive)
	e2.issue(kim2.ID, "R1-value", rzNow)
	e2.issue(kim2.ID, "R-expired", rzNow.Add(-31*time.Minute))
	e2.clk.Set(rzNow.Add(10 * time.Minute))
	e2.request("kim01") // R1을 대체한다
	var ref hResp
	for i, token := range []string{"R1-value", "R-expired", "unknown", ""} {
		r := e2.check(token)
		code, _ := r.problem(t)
		if r.Code != 400 || code != "LINK_INVALID" {
			t.Fatalf("%q: %d %s", token, r.Code, r.Body)
		}
		if i == 0 {
			ref = r
		} else if !hSameHeaders(hHeadersWithoutRequestID(ref.Header), hHeadersWithoutRequestID(r.Header)) ||
			rzStripIDs(ref.Body) != rzStripIDs(r.Body) {
			t.Errorf("%q: 응답이 사유별로 다르다:\n%s\n%s", token, ref.Body, r.Body)
		}
	}
}

func rzStripIDs(b []byte) string {
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	delete(m, "requestId")
	delete(m, "instance")
	out, _ := json.Marshal(m)
	return string(out)
}

func TestResetHTTP_EP15_AC75_ExpiryBoundaryIsExclusiveAtThirtyMinutes(t *testing.T) {
	for _, c := range []struct {
		at   time.Duration
		want int
	}{{30*time.Minute - time.Second, 204}, {30 * time.Minute, 400}} {
		e := newRzEnv(t, nil)
		kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
		e.issue(kim.ID, "R1-value", rzNow)
		e.clk.Set(rzNow.Add(c.at))
		if r := e.check("R1-value"); r.Code != c.want {
			t.Errorf("+%v: %d, 기대 %d", c.at, r.Code, c.want)
		}
	}
}

// ---------------------------------------------------------------------
// EP-16: 204 + 쿠키 삭제, 422는 링크를 소모하지 않음(AC-75, AC-77, Q-107, Q-210)
// ---------------------------------------------------------------------

func TestResetHTTP_EP16_AC77_Q210_Success204DeletesTheRefreshCookieWithoutTokens(t *testing.T) {
	e := newRzEnv(t, nil)
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	e.issue(kim.ID, "R1-value", rzNow)
	e.s.sessions[kim.ID] = 2
	e.s.login["kim01"] = 5
	e.s.recheck[kim.ID] = 5

	r := e.complete("R1-value", rzNew)
	if r.Code != 204 || len(r.Body) != 0 {
		t.Fatalf("%d %q", r.Code, r.Body)
	}
	cookies := r.Header.Values("Set-Cookie")
	if len(cookies) != 1 || cookies[0] != auth.RefreshCookie("") || !strings.Contains(cookies[0], "Max-Age=0") ||
		!strings.HasPrefix(cookies[0], auth.RefreshCookieName+"=;") {
		t.Errorf("Set-Cookie = %q, 기대 Refresh 쿠키 삭제 %q", cookies, auth.RefreshCookie(""))
	}
	if r.Header.Get("Authorization") != "" {
		t.Error("토큰을 발급했다(Q-107)")
	}
	if rzPasswordOf(e, kim.ID) != "h("+rzNew+")" || e.s.sessions[kim.ID] != 0 || e.s.login["kim01"] != 0 || e.s.recheck[kim.ID] != 0 {
		t.Errorf("해시·세션·잠금 = %q %d %d %d", rzPasswordOf(e, kim.ID), e.s.sessions[kim.ID], e.s.login["kim01"], e.s.recheck[kim.ID])
	}

	// 같은 링크는 한 번뿐이다(AC-75).
	again := e.complete("R1-value", "another1Pass")
	if code, _ := again.problem(t); again.Code != 400 || code != "LINK_INVALID" || again.Header.Get("Set-Cookie") != "" {
		t.Errorf("재사용 = %d %s %v", again.Code, again.Body, again.Header)
	}
	if rzPasswordOf(e, kim.ID) != "h("+rzNew+")" {
		t.Error("쓴 링크로 비밀번호가 다시 바뀌었다")
	}
}

func TestResetHTTP_EP16_AC77_Q80_Q107_PolicyViolationIs422AndTheLinkStaysUsable(t *testing.T) {
	e := newRzEnv(t, nil)
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	e.issue(kim.ID, "R1-value", rzNow)
	e.s.sessions[kim.ID] = 2
	e.s.login["kim01"] = 5

	for name, c := range map[string]struct{ pw, code string }{
		"빈 값":   {"", "REQUIRED"},
		"짧음":    {"abc123", "PASSWORD_POLICY_VIOLATION"},
		"숫자 없음": {"onlyletters", "PASSWORD_POLICY_VIOLATION"},
	} {
		r := e.complete("R1-value", c.pw)
		code, fields := r.problem(t)
		if r.Code != 422 || code != "VALIDATION_FAILED" || len(fields) != 1 ||
			fields[0]["field"] != "newPassword" || fields[0]["code"] != c.code {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
		if r.Header.Get("Set-Cookie") != "" {
			t.Errorf("%s: 실패 응답이 쿠키를 건드렸다", name)
		}
		if rzPasswordOf(e, kim.ID) != "h("+rzOld+")" || e.s.sessions[kim.ID] != 2 || e.s.login["kim01"] != 5 {
			t.Fatalf("%s: 정책 위반이 상태를 바꿨다", name)
		}
	}
	// 링크는 소모되지 않아 30분 안에서 다시 제출할 수 있다.
	if r := e.check("R1-value"); r.Code != 204 {
		t.Errorf("정책 위반 뒤 확인 = %d", r.Code)
	}
	e.clk.Set(rzNow.Add(29 * time.Minute))
	if r := e.complete("R1-value", rzNew); r.Code != 204 {
		t.Errorf("다시 제출 = %d %s", r.Code, r.Body)
	}
}

func TestResetHTTP_EP16_Q80_PasswordSameAsLoginIDIsAFieldError(t *testing.T) {
	e := newRzEnv(t, nil)
	kim := e.seed("kim12345", "kim@example.com", domain.StatusActive)
	e.issue(kim.ID, "R1-value", rzNow)
	r := e.complete("R1-value", "kim12345")
	_, fields := r.problem(t)
	if r.Code != 422 || len(fields) != 1 || fields[0]["field"] != "newPassword" || fields[0]["code"] != "PASSWORD_SAME_AS_LOGIN_ID" {
		t.Errorf("%d %s", r.Code, r.Body)
	}
}

func TestResetHTTP_EP16_LinkVerdictComesBeforePolicyVerdictAndCookieIsKept(t *testing.T) {
	e := newRzEnv(t, nil)
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	e.issue(kim.ID, "R1-value", rzNow)
	e.clk.Set(rzNow.Add(30 * time.Minute))
	for name, c := range map[string]struct{ token, pw string }{
		"만료 + 약한 비밀번호": {"R1-value", "weak"},
		"모르는 값":        {"nope", rzNew},
		"빈 token":      {"", rzNew},
	} {
		r := e.complete(c.token, c.pw)
		if code, _ := r.problem(t); r.Code != 400 || code != "LINK_INVALID" {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
		if r.Header.Get("Set-Cookie") != "" {
			t.Errorf("%s: 실패 응답이 쿠키를 지웠다", name)
		}
	}
	if rzPasswordOf(e, kim.ID) != "h("+rzOld+")" {
		t.Error("비밀번호가 바뀌었다")
	}
}

func TestResetHTTP_EP15_EP16_MalformedBodies(t *testing.T) {
	e := newRzEnv(t, nil)
	for path, bodies := range map[string][]string{
		"/password-resets/token-checks": {"x", "", `{"token":5}`},
		"/password-resets/completions":  {"x", "", `{"token":"a","newPassword":5}`},
	} {
		for _, body := range bodies {
			r := e.post(path, body, nil)
			if code, _ := r.problem(t); r.Code != 400 || code != "MALFORMED_REQUEST" {
				t.Errorf("%s %q: %d %s", path, body, r.Code, r.Body)
			}
		}
	}
}

// ---------------------------------------------------------------------
// 공통 보호(CSRF, IP 제한, 내부 오류 비노출)
// ---------------------------------------------------------------------

func TestResetHTTP_Q132_NFR24_CSRFGuardRejectsAllThreeBeforeAnyWork(t *testing.T) {
	e := newRzEnv(t, nil)
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	e.issue(kim.ID, "R1-value", rzNow)
	bodies := map[string]any{
		"/password-resets":              map[string]string{"loginIdOrEmail": "kim01"},
		"/password-resets/token-checks": map[string]string{"token": "R1-value"},
		"/password-resets/completions":  map[string]string{"token": "R1-value", "newPassword": rzNew},
	}
	for path, body := range bodies {
		for name, mod := range map[string]func(*nethttp.Request){
			"CSRF 헤더 없음": func(r *nethttp.Request) { r.Header.Del("X-TCalendar-CSRF") },
			"다른 Origin":  func(r *nethttp.Request) { r.Header.Set("Origin", "https://evil.example") },
		} {
			r := e.post(path, body, mod)
			if code, _ := r.problem(t); r.Code != 403 || code != "CSRF_REJECTED" {
				t.Errorf("%s %s: %d %s", path, name, r.Code, r.Body)
			}
		}
	}
	if len(e.s.jobs) != 0 || rzPasswordOf(e, kim.ID) != "h("+rzOld+")" {
		t.Error("거절된 요청이 일을 했다")
	}
	for _, l := range e.s.links {
		if l.UsedAt != nil {
			t.Error("거절된 요청이 링크를 소모했다")
		}
	}
}

func TestResetHTTP_Q132_IPRateLimitIsSharedByTheThreeEndpoints(t *testing.T) {
	e := newRzEnv(t, func(c clock.Clock) *httpx.RateLimiter { return httpx.NewRateLimiter(c, 3, time.Minute) })
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	e.issue(kim.ID, "R1-value", rzNow)
	if r := e.check("R1-value"); r.Code != 204 {
		t.Fatalf("EP-15 = %d", r.Code)
	}
	if r := e.complete("R1-value", "weak"); r.Code != 422 {
		t.Fatalf("EP-16 = %d", r.Code)
	}
	if r := e.request("kim01"); r.Code != 202 {
		t.Fatalf("EP-14 = %d", r.Code)
	}
	for _, r := range []hResp{e.request("kim01"), e.check("R1-value"), e.complete("R1-value", rzNew)} {
		code, _ := r.problem(t)
		if r.Code != 429 || code != "RATE_LIMITED" || r.Header.Get("Retry-After") == "" {
			t.Errorf("IP 제한 = %d %s %v", r.Code, r.Body, r.Header)
		}
	}
	if len(e.s.jobs) != 1 {
		t.Errorf("제한된 요청이 작업을 등록했다: %d", len(e.s.jobs))
	}
	e.clk.Set(rzNow.Add(time.Minute))
	if r := e.request("kim01"); r.Code != 202 {
		t.Errorf("토큰 보충 뒤 = %d", r.Code)
	}
}

func TestResetHTTP_NFR21_NFR29_InternalErrorsDoNotLeakAndAreNotMaskedAs202(t *testing.T) {
	e := newRzEnv(t, nil)
	e.seed("kim01", "kim@example.com", domain.StatusActive)
	e.s.failing = true
	r := e.request("kim01")
	code, _ := r.problem(t)
	if r.Code != 500 || code != "INTERNAL_ERROR" || strings.Contains(string(r.Body), "secret-detail") ||
		strings.Contains(string(r.Body), "kim@example.com") {
		t.Errorf("응답 = %d %s", r.Code, r.Body)
	}
	if len(e.s.links) != 0 || len(e.s.recs) != 0 {
		t.Error("실패한 요청의 링크·기록이 남았다")
	}
}
