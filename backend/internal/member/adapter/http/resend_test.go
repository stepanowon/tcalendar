package http_test

// 가입 인증 메일 다시 보내기(EP-11) HTTP 시험(BE-14, API 설계 4장·2.9절·2.11절, TEST-03).
// 공통 미들웨어(오류 형식, CSRF)가 붙은 httpx.NewServer 위에 핸들러를 얹고, app.Resend는 메모리 가짜 포트로 조립한다.
// 실제 DB를 거치는 같은 시나리오는 member/app의 resend_integration_test.go가 맡는다.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	memberhttp "tcalendar/backend/internal/member/adapter/http"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
)

const rhPass = "Passw0rd123"

var rhNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

// ---------------------------------------------------------------------
// 메모리 가짜 포트(트랜잭션 없음: 시험이 오류 시 되돌림을 보지 않는다)
// ---------------------------------------------------------------------

type rhStore struct {
	members  map[uuid.UUID]domain.Member
	links    map[uuid.UUID]app.LinkRecord
	failures map[string]app.FailureCount
	recs     []rhRec
	jobs     []app.MailKind
	failing  bool // 메일 작업 등록이 실패한다
}

type rhRec struct {
	member uuid.UUID
	kind   app.MailKind
	at     time.Time
}

func (s *rhStore) seed(loginID, email string, status domain.MemberStatus, registered time.Time) domain.Member {
	id, _ := domain.NewLoginID(loginID)
	m := domain.Member{ID: uuid.NewV7(), LoginID: id, Status: status, RegisteredAt: registered}
	if status != domain.StatusWithdrawn {
		m.Email, _ = domain.NewEmail(email)
		m.PasswordHash = rhPass
	}
	s.members[m.ID] = m
	return m
}

type rhTx struct{}

func (rhTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

type rhMembers struct {
	app.Members
	s *rhStore
}

func (f rhMembers) ByLoginID(_ context.Context, id domain.LoginID) (domain.Member, error) {
	for _, m := range f.s.members {
		if m.LoginID == id {
			return m, nil
		}
	}
	return domain.Member{}, app.ErrNotFound
}

func (f rhMembers) Lock(_ context.Context, id uuid.UUID) (domain.Member, error) {
	if m, ok := f.s.members[id]; ok {
		return m, nil
	}
	return domain.Member{}, app.ErrNotFound
}

func (f rhMembers) LockActiveByEmail(_ context.Context, e domain.Email) (domain.Member, error) {
	for _, m := range f.s.members {
		if m.Status == domain.StatusActive && m.Email.Key() == e.Key() {
			return m, nil
		}
	}
	return domain.Member{}, app.ErrNotFound
}

type rhLinks struct {
	app.Links
	s *rhStore
}

func (f rhLinks) Create(_ context.Context, rec app.LinkRecord) (app.LinkRecord, error) {
	f.s.links[rec.ID] = rec
	return rec, nil
}

func (f rhLinks) SupersedeCurrent(_ context.Context, id uuid.UUID, p domain.LinkPurpose, now time.Time) (int64, error) {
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

type rhRecords struct {
	app.MailRecords
	s *rhStore
}

func (f rhRecords) CountRecent(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) (int, error) {
	n := 0
	for _, r := range f.s.recs {
		if r.member == id && r.kind == kind && r.at.After(now.Add(-time.Hour)) {
			n++
		}
	}
	return n, nil
}

func (f rhRecords) OldestRecent(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) (time.Time, error) {
	var oldest time.Time
	for _, r := range f.s.recs {
		if r.member == id && r.kind == kind && r.at.After(now.Add(-time.Hour)) && (oldest.IsZero() || r.at.Before(oldest)) {
			oldest = r.at
		}
	}
	if oldest.IsZero() {
		return time.Time{}, app.ErrNotFound
	}
	return oldest, nil
}

func (f rhRecords) Record(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) error {
	f.s.recs = append(f.s.recs, rhRec{id, kind, now})
	return nil
}

type rhFailures struct {
	app.LoginFailures
	s *rhStore
}

func (f rhFailures) Get(_ context.Context, id domain.LoginID) (app.FailureCount, error) {
	fc, ok := f.s.failures[id.String()]
	if !ok {
		return app.FailureCount{}, app.ErrNotFound
	}
	return fc, nil
}

func (f rhFailures) Record(_ context.Context, id domain.LoginID, now time.Time) (app.FailureCount, error) {
	fc := f.s.failures[id.String()]
	if fc.Count == 0 || !fc.LastFailedAt.Add(app.LoginLockDuration).After(now) {
		fc.Count = 0
	}
	fc.Count++
	fc.LastFailedAt = now
	f.s.failures[id.String()] = fc
	return fc, nil
}

func (f rhFailures) Clear(_ context.Context, id domain.LoginID) error {
	delete(f.s.failures, id.String())
	return nil
}

type rhMail struct{ s *rhStore }

func (f rhMail) EnqueueMail(_ context.Context, kind app.MailKind, _ uuid.UUID, _ string) error {
	if f.s.failing {
		return errors.New("queue down: secret-detail")
	}
	f.s.jobs = append(f.s.jobs, kind)
	return nil
}

// rhHasher는 저장된 값이 비밀번호 그대로일 때만 일치로 본다.
type rhHasher struct{}

func (rhHasher) Verify(_ context.Context, pw, enc string) (ok, needsRehash bool, err error) {
	return pw == enc, false, nil
}
func (rhHasher) VerifyDummy(context.Context, string) {}

type rhEnv struct {
	s   *rhStore
	clk *clock.Fixed
	h   nethttp.Handler
}

func newRhEnv(t *testing.T, limiter func(clock.Clock) *httpx.RateLimiter) *rhEnv {
	t.Helper()
	s := &rhStore{
		members: map[uuid.UUID]domain.Member{}, links: map[uuid.UUID]app.LinkRecord{},
		failures: map[string]app.FailureCount{},
	}
	clk := clock.NewFixed(rhNow)
	svc := app.NewResend(app.ResendDeps{
		Tx: rhTx{}, Members: rhMembers{s: s}, Links: rhLinks{s: s}, MailRecords: rhRecords{s: s},
		LoginFailures: rhFailures{s: s}, Hasher: rhHasher{}, Mail: rhMail{s: s}, Clock: clk,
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
	memberhttp.NewResendHandler(svc, lim).Register(srv.Public)
	return &rhEnv{s: s, clk: clk, h: srv.Handler}
}

func (e *rhEnv) do(body any, mod func(*nethttp.Request)) hResp {
	var raw []byte
	switch b := body.(type) {
	case string:
		raw = []byte(b)
	default:
		raw, _ = json.Marshal(b)
	}
	req := httptest.NewRequest(nethttp.MethodPost, "/api/v1/signups/verification-emails", bytes.NewReader(raw))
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

func (e *rhEnv) resend(loginID, pw string) hResp {
	return e.do(map[string]string{"loginId": loginID, "password": pw}, nil)
}

func rhRetryAfter(t *testing.T, r hResp) int {
	t.Helper()
	secs, err := strconv.Atoi(r.Header.Get("Retry-After"))
	if err != nil || secs < 1 {
		t.Fatalf("Retry-After = %q", r.Header.Get("Retry-After"))
	}
	var p struct {
		Seconds int `json:"retryAfterSeconds"`
	}
	if err := json.Unmarshal(r.Body, &p); err != nil || p.Seconds != secs {
		t.Errorf("retryAfterSeconds = %d, Retry-After = %d (%s)", p.Seconds, secs, r.Body)
	}
	return secs
}

// ---------------------------------------------------------------------
// 202: 본문은 입력한 이메일, 주소 사용 여부와 무관하게 같다(AC-85, BR-54)
// ---------------------------------------------------------------------

func TestResendHTTP_EP11_AC85_BR54_AcceptedBodyIsEnteredEmailInBothBranches(t *testing.T) {
	free := newRhEnv(t, nil)
	taken := newRhEnv(t, nil)
	for _, e := range []*rhEnv{free, taken} {
		e.s.seed("doyun_h", "Doyun@Example.com", domain.StatusPendingVerification, rhNow.Add(-time.Hour))
	}
	taken.s.seed("holder01", "doyun@example.com", domain.StatusActive, rhNow.Add(-48*time.Hour))

	a := free.resend("doyun_h", rhPass)
	b := taken.resend("doyun_h", rhPass)
	for label, r := range map[string]hResp{"미사용": a, "사용 중": b} {
		if r.Code != 202 || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			t.Fatalf("%s: %d %s %v", label, r.Code, r.Body, r.Header)
		}
		var body map[string]string
		if err := json.Unmarshal(r.Body, &body); err != nil || len(body) != 1 || body["email"] != "Doyun@Example.com" {
			t.Errorf("%s: 본문 = %s, 기대 {\"email\":\"Doyun@Example.com\"}", label, r.Body)
		}
		if r.Header.Get("Set-Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Errorf("%s: 토큰·쿠키가 있다: %v", label, r.Header)
		}
	}
	if !bytes.Equal(a.Body, b.Body) || !hSameHeaders(hHeadersWithoutRequestID(a.Header), hHeadersWithoutRequestID(b.Header)) {
		t.Errorf("두 분기 응답이 다르다:\n%v %s\n%v %s", a.Header, a.Body, b.Header, b.Body)
	}
	if !slices.Equal(free.s.jobs, []app.MailKind{app.MailSignupVerification}) ||
		!slices.Equal(taken.s.jobs, []app.MailKind{app.MailEmailInUseNotice}) {
		t.Errorf("작업 종류 = %v / %v", free.s.jobs, taken.s.jobs)
	}
}

// ---------------------------------------------------------------------
// 429 EMAIL_REQUEST_LIMITED: 네 번째는 두 분기 모두 같은 응답(AC-68, AC-85, Q-110)
// ---------------------------------------------------------------------

func TestResendHTTP_EP11_AC68_AC85_Q110_FourthRequestIs429WithRetryAfterInBothBranches(t *testing.T) {
	free := newRhEnv(t, nil)
	taken := newRhEnv(t, nil)
	for _, e := range []*rhEnv{free, taken} {
		e.s.seed("doyun_h", "doyun@example.com", domain.StatusPendingVerification, rhNow.Add(-time.Hour))
	}
	taken.s.seed("holder01", "doyun@example.com", domain.StatusActive, rhNow.Add(-48*time.Hour))

	var last [2]hResp
	for i := 1; i <= 4; i++ {
		for k, e := range []*rhEnv{free, taken} {
			r := e.resend("doyun_h", rhPass)
			if i < 4 {
				if r.Code != 202 {
					t.Fatalf("%d번째(%d): %d %s", i, k, r.Code, r.Body)
				}
				continue
			}
			last[k] = r
			code, _ := r.problem(t)
			if r.Code != 429 || code != "EMAIL_REQUEST_LIMITED" {
				t.Errorf("4번째(%d) = %d %s", k, r.Code, r.Body)
			}
			if secs := rhRetryAfter(t, r); secs != int(app.MailRequestWindow/time.Second) {
				t.Errorf("Retry-After = %d", secs)
			}
		}
	}
	if len(free.s.jobs) != 3 || len(taken.s.jobs) != 3 {
		t.Errorf("한도 초과가 메일 작업을 등록했다: %d, %d", len(free.s.jobs), len(taken.s.jobs))
	}
	// 존재 비노출: 두 분기의 429가 요청 ID·instance 외에 같다.
	strip := func(b []byte) map[string]any {
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		delete(m, "requestId")
		return m
	}
	x, _ := json.Marshal(strip(last[0].Body))
	y, _ := json.Marshal(strip(last[1].Body))
	if !bytes.Equal(x, y) || !hSameHeaders(hHeadersWithoutRequestID(last[0].Header), hHeadersWithoutRequestID(last[1].Header)) {
		t.Errorf("한도 응답이 다르다: %s vs %s", x, y)
	}

	// 60분이 지나면 다시 보낸다.
	free.clk.Set(rhNow.Add(time.Hour))
	if r := free.resend("doyun_h", rhPass); r.Code != 202 {
		t.Errorf("60분 뒤 = %d %s", r.Code, r.Body)
	}
}

// ---------------------------------------------------------------------
// 오류 판정 순서와 형식(EP-11 오류 표)
// ---------------------------------------------------------------------

func TestResendHTTP_EP11_ErrorStatusesInDocumentedOrder(t *testing.T) {
	ttl := domain.UnverifiedRegistrationTTL
	newEnv := func(t *testing.T) *rhEnv {
		e := newRhEnv(t, nil)
		e.s.seed("doyun_h", "doyun@example.com", domain.StatusPendingVerification, rhNow.Add(-time.Hour))
		e.s.seed("active01", "active@example.com", domain.StatusActive, rhNow.Add(-48*time.Hour))
		e.s.seed("gone_old", "gone@example.com", domain.StatusPendingVerification, rhNow.Add(-ttl))
		e.s.seed("left_one", "", domain.StatusWithdrawn, rhNow.Add(-ttl-time.Hour))
		return e
	}
	tests := []struct {
		name       string
		body       any
		prepare    func(e *rhEnv)
		wantStatus int
		wantCode   string
	}{
		{"빈 값은 422", map[string]string{"loginId": "", "password": ""}, nil, 422, "VALIDATION_FAILED"},
		{"필드 없음은 422", map[string]string{}, nil, 422, "VALIDATION_FAILED"},
		{"비밀번호 틀림은 401", map[string]string{"loginId": "doyun_h", "password": "Wr0ngPassw0rd"}, nil, 401, "INVALID_CREDENTIALS"},
		{"없는 식별자는 401", map[string]string{"loginId": "nobody01", "password": rhPass}, nil, 401, "INVALID_CREDENTIALS"},
		{"탈퇴 회원은 401", map[string]string{"loginId": "left_one", "password": rhPass}, nil, 401, "INVALID_CREDENTIALS"},
		{"기한 지난 가입은 401", map[string]string{"loginId": "gone_old", "password": rhPass}, nil, 401, "INVALID_CREDENTIALS"},
		{"활성 회원 + 올바른 비밀번호는 409", map[string]string{"loginId": "active01", "password": rhPass}, nil, 409, "ALREADY_VERIFIED"},
		{"활성 회원 + 틀린 비밀번호는 401", map[string]string{"loginId": "active01", "password": "x"}, nil, 401, "INVALID_CREDENTIALS"},
		{"잠금이 비밀번호 확인보다 먼저다", map[string]string{"loginId": "doyun_h", "password": rhPass}, func(e *rhEnv) {
			e.s.failures["doyun_h"] = app.FailureCount{Count: 5, LastFailedAt: rhNow.Add(-time.Minute)}
		}, 429, "LOGIN_LOCKED"},
		{"잠금은 활성 회원에도 같다", map[string]string{"loginId": "active01", "password": rhPass}, func(e *rhEnv) {
			e.s.failures["active01"] = app.FailureCount{Count: 5, LastFailedAt: rhNow.Add(-time.Minute)}
		}, 429, "LOGIN_LOCKED"},
		{"잠금은 없는 식별자에도 같다", map[string]string{"loginId": "nobody01", "password": rhPass}, func(e *rhEnv) {
			e.s.failures["nobody01"] = app.FailureCount{Count: 5, LastFailedAt: rhNow.Add(-time.Minute)}
		}, 429, "LOGIN_LOCKED"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			if tc.prepare != nil {
				tc.prepare(e)
			}
			r := e.do(tc.body, nil)
			code, _ := r.problem(t)
			if r.Code != tc.wantStatus || code != tc.wantCode {
				t.Fatalf("%d %s, 기대 %d %s", r.Code, r.Body, tc.wantStatus, tc.wantCode)
			}
			if len(e.s.jobs) != 0 || len(e.s.recs) != 0 {
				t.Errorf("실패 요청이 메일 작업을 등록했다: %v", e.s.jobs)
			}
			if tc.wantStatus == 429 {
				if secs := rhRetryAfter(t, r); secs != 14*60 { // 마지막 실패 1분 뒤: 14분 남음
					t.Errorf("Retry-After = %d, 기대 840", secs)
				}
			} else if r.Header.Get("Retry-After") != "" {
				t.Errorf("429가 아닌데 Retry-After가 있다")
			}
		})
	}
}

func TestResendHTTP_EP11_Q208_WrongPasswordsAreIdenticalAndLockLoginToo(t *testing.T) {
	e := newRhEnv(t, nil)
	e.s.seed("doyun_h", "doyun@example.com", domain.StatusPendingVerification, rhNow.Add(-time.Hour))
	pending := e.resend("doyun_h", "wrong-password-1")
	missing := e.resend("nobody01", "wrong-password-1")
	strip := func(b []byte) string {
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		delete(m, "requestId")
		delete(m, "instance")
		out, _ := json.Marshal(m)
		return string(out)
	}
	if pending.Code != 401 || strip(pending.Body) != strip(missing.Body) {
		t.Errorf("응답이 다르다: %d %s / %d %s", pending.Code, pending.Body, missing.Code, missing.Body)
	}
	for range app.LoginFailureLimit - 1 {
		e.resend("doyun_h", "wrong-password-1")
	}
	if r := e.resend("doyun_h", rhPass); r.Code != 429 {
		t.Errorf("다섯 번 실패 뒤 = %d %s, 기대 429 LOGIN_LOCKED", r.Code, r.Body)
	}
}

func TestResendHTTP_EP11_ValidationReportsFieldErrors(t *testing.T) {
	e := newRhEnv(t, nil)
	r := e.do(map[string]string{"loginId": "  "}, nil)
	code, fields := r.problem(t)
	if r.Code != 422 || code != "VALIDATION_FAILED" || len(fields) != 2 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	got := map[string]string{}
	for _, f := range fields {
		got[f["field"].(string)] = f["code"].(string)
	}
	if got["loginId"] != "REQUIRED" || got["password"] != "REQUIRED" {
		t.Errorf("필드 오류 = %v", got)
	}
}

func TestResendHTTP_EP11_MalformedBodies(t *testing.T) {
	e := newRhEnv(t, nil)
	for name, body := range map[string]string{
		"JSON 아님":  "not json",
		"빈 본문":     "",
		"형식이 다른 값": `{"loginId":1,"password":"b"}`,
	} {
		r := e.do(body, nil)
		if code, _ := r.problem(t); r.Code != 400 || code != "MALFORMED_REQUEST" {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
	}
	// 모르는 필드는 무시한다(Q-201): 이메일을 넘겨도 주소가 바뀌지 않는다.
	e.s.seed("doyun_h", "doyun@example.com", domain.StatusPendingVerification, rhNow.Add(-time.Hour))
	r := e.do(`{"loginId":"doyun_h","password":"`+rhPass+`","email":"other@example.com"}`, nil)
	var body map[string]string
	if err := json.Unmarshal(r.Body, &body); err != nil || r.Code != 202 || body["email"] != "doyun@example.com" {
		t.Errorf("모르는 필드 = %d %s", r.Code, r.Body)
	}
}

// ---------------------------------------------------------------------
// 공통 보호(CSRF, IP 제한, 내부 오류 비노출)
// ---------------------------------------------------------------------

func TestResendHTTP_Q132_NFR24_CSRFGuardRejectsBeforeAnyWork(t *testing.T) {
	e := newRhEnv(t, nil)
	e.s.seed("doyun_h", "doyun@example.com", domain.StatusPendingVerification, rhNow.Add(-time.Hour))
	for name, mod := range map[string]func(*nethttp.Request){
		"CSRF 헤더 없음": func(r *nethttp.Request) { r.Header.Del("X-TCalendar-CSRF") },
		"다른 Origin":  func(r *nethttp.Request) { r.Header.Set("Origin", "https://evil.example") },
	} {
		r := e.do(map[string]string{"loginId": "doyun_h", "password": rhPass}, mod)
		if code, _ := r.problem(t); r.Code != 403 || code != "CSRF_REJECTED" {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
	}
	if len(e.s.jobs) != 0 || len(e.s.failures) != 0 {
		t.Error("거절된 요청이 일을 했다")
	}
}

func TestResendHTTP_Q132_IPRateLimitApplies(t *testing.T) {
	e := newRhEnv(t, func(c clock.Clock) *httpx.RateLimiter { return httpx.NewRateLimiter(c, 2, time.Minute) })
	e.s.seed("doyun_h", "doyun@example.com", domain.StatusPendingVerification, rhNow.Add(-time.Hour))
	for i := 1; i <= 2; i++ {
		if r := e.resend("doyun_h", rhPass); r.Code != 202 {
			t.Fatalf("%d번째 = %d %s", i, r.Code, r.Body)
		}
	}
	r := e.resend("doyun_h", rhPass)
	if code, _ := r.problem(t); r.Code != 429 || code != "RATE_LIMITED" || r.Header.Get("Retry-After") == "" {
		t.Errorf("IP 제한 = %d %s %v", r.Code, r.Body, r.Header)
	}
	if len(e.s.jobs) != 2 {
		t.Errorf("제한된 요청이 작업을 등록했다: %d", len(e.s.jobs))
	}
	e.clk.Set(rhNow.Add(time.Minute))
	if r := e.resend("doyun_h", rhPass); r.Code != 202 {
		t.Errorf("토큰 보충 뒤 = %d %s", r.Code, r.Body)
	}
}

func TestResendHTTP_NFR21_InternalErrorsDoNotLeak(t *testing.T) {
	e := newRhEnv(t, nil)
	e.s.seed("doyun_h", "doyun@example.com", domain.StatusPendingVerification, rhNow.Add(-time.Hour))
	e.s.failing = true
	r := e.resend("doyun_h", rhPass)
	code, _ := r.problem(t)
	if r.Code != 500 || code != "INTERNAL_ERROR" || strings.Contains(string(r.Body), "secret-detail") ||
		strings.Contains(string(r.Body), "doyun@example.com") {
		t.Errorf("응답 = %d %s", r.Code, r.Body)
	}
}

// Retry-After는 가장 오래된 기록이 창을 벗어날 때까지 남은 초다(API 설계 2.9절).
func TestResendHTTP_EP11_Q110_RetryAfterCountsDownToTheOldestRecordLeavingTheWindow(t *testing.T) {
	e := newRhEnv(t, nil)
	e.s.seed("doyun_h", "doyun@example.com", domain.StatusPendingVerification, rhNow.Add(-time.Hour))
	for range app.MailRequestLimit {
		if r := e.resend("doyun_h", rhPass); r.Code != 202 {
			t.Fatalf("%d %s", r.Code, r.Body)
		}
	}
	for _, tc := range []struct {
		after time.Duration
		want  int
	}{
		{10 * time.Minute, 3000},
		{30*time.Minute + 500*time.Millisecond, 1800}, // 남은 1799.5초는 올림한다.
		{time.Hour - time.Second, 1},
	} {
		e.clk.Set(rhNow.Add(tc.after))
		r := e.resend("doyun_h", rhPass)
		code, _ := r.problem(t)
		if r.Code != 429 || code != "EMAIL_REQUEST_LIMITED" {
			t.Fatalf("+%v: %d %s", tc.after, r.Code, r.Body)
		}
		if secs := rhRetryAfter(t, r); secs != tc.want {
			t.Errorf("+%v: Retry-After = %d, 기대 %d", tc.after, secs, tc.want)
		}
	}
}
