package app_test

// 로그인·토큰 갱신·로그아웃 유스케이스 단위 시험(BE-13, TEST-01).
// 포트는 메모리 가짜이고, 트랜잭션 가짜는 오류가 나면 상태를 되돌린다(InTx 롤백과 같은 효과).
// 시각은 고정 시계로 제어한다. 실제 DB와 동시성 시험은 auth_integration_test.go가 맡는다.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
)

var (
	auNow   = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	errAu   = errors.New("fake failure")
	auPass  = "Passw0rd123"
	auOther = "Wr0ngPassw0rd"
)

// ---------------------------------------------------------------------
// 가짜 포트
// ---------------------------------------------------------------------

type auWorld struct {
	members  map[uuid.UUID]domain.Member
	failures map[string]app.FailureCount
	sessions map[uuid.UUID]app.Session
	tokens   map[uuid.UUID]app.RefreshToken
	inTx     bool
	// fail은 연산 이름 → 주입할 오류다(계속 유지된다).
	fail map[string]error

	dummyCalls  int
	verifyCalls int
	hashCalls   int
	secretSeq   int
}

func newAuWorld() *auWorld {
	return &auWorld{
		members:  map[uuid.UUID]domain.Member{},
		failures: map[string]app.FailureCount{},
		sessions: map[uuid.UUID]app.Session{},
		tokens:   map[uuid.UUID]app.RefreshToken{},
		fail:     map[string]error{},
	}
}

type auSnapshot struct {
	members  map[uuid.UUID]domain.Member
	failures map[string]app.FailureCount
	sessions map[uuid.UUID]app.Session
	tokens   map[uuid.UUID]app.RefreshToken
}

func cloneMap[K comparable, V any](m map[K]V) map[K]V {
	out := make(map[K]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (w *auWorld) snapshot() auSnapshot {
	return auSnapshot{cloneMap(w.members), cloneMap(w.failures), cloneMap(w.sessions), cloneMap(w.tokens)}
}

func (w *auWorld) restore(s auSnapshot) {
	w.members, w.failures, w.sessions, w.tokens = s.members, s.failures, s.sessions, s.tokens
}

// op는 포트 연산 진입점이다. 트랜잭션 밖 호출(DEP-05)과 주입된 오류를 알린다.
func (w *auWorld) op(name string) error {
	if !w.inTx {
		return fmt.Errorf("%s called outside a transaction", name)
	}
	return w.fail[name]
}

type auTx struct{ w *auWorld }

func (t *auTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if t.w.inTx {
		return errors.New("nested transaction")
	}
	snap := t.w.snapshot()
	t.w.inTx = true
	err := fn(ctx)
	t.w.inTx = false
	if err != nil {
		t.w.restore(snap)
	}
	return err
}

// auMembers는 로그인이 쓰는 회원 포트만 구현한다. 나머지는 nil 인터페이스라 호출하면 panic이다.
type auMembers struct {
	app.Members
	w *auWorld
}

func (f auMembers) ByLoginID(_ context.Context, id domain.LoginID) (domain.Member, error) {
	if err := f.w.op("Members.ByLoginID"); err != nil {
		return domain.Member{}, err
	}
	for _, m := range f.w.members {
		if m.LoginID == id {
			return m, nil
		}
	}
	return domain.Member{}, app.ErrNotFound
}

func (f auMembers) ByID(_ context.Context, id uuid.UUID) (domain.Member, error) {
	if err := f.w.op("Members.ByID"); err != nil {
		return domain.Member{}, err
	}
	m, ok := f.w.members[id]
	if !ok {
		return domain.Member{}, app.ErrNotFound
	}
	return m, nil
}

func (f auMembers) ChangePasswordHash(_ context.Context, id uuid.UUID, hash string, _ time.Time) error {
	if err := f.w.op("Members.ChangePasswordHash"); err != nil {
		return err
	}
	m, ok := f.w.members[id]
	if !ok || m.Status != domain.StatusActive {
		return app.ErrNotUpdated
	}
	m.PasswordHash = hash
	f.w.members[id] = m
	return nil
}

type auFailures struct {
	app.LoginFailures
	w *auWorld
}

func (f auFailures) Get(_ context.Context, id domain.LoginID) (app.FailureCount, error) {
	if err := f.w.op("Failures.Get"); err != nil {
		return app.FailureCount{}, err
	}
	fc, ok := f.w.failures[id.String()]
	if !ok {
		return app.FailureCount{}, app.ErrNotFound
	}
	return fc, nil
}

// Record는 실제 SQL과 같게 마지막 실패 15분 이후(정각 포함)의 실패를 1부터 센다.
func (f auFailures) Record(_ context.Context, id domain.LoginID, now time.Time) (app.FailureCount, error) {
	if err := f.w.op("Failures.Record"); err != nil {
		return app.FailureCount{}, err
	}
	fc := f.w.failures[id.String()]
	if fc.Count == 0 || !fc.LastFailedAt.Add(app.LoginLockDuration).After(now) {
		fc.Count = 0
	}
	fc.Count++
	fc.LastFailedAt = now
	f.w.failures[id.String()] = fc
	return fc, nil
}

func (f auFailures) Clear(_ context.Context, id domain.LoginID) error {
	if err := f.w.op("Failures.Clear"); err != nil {
		return err
	}
	delete(f.w.failures, id.String())
	return nil
}

type auSessions struct {
	app.Sessions
	w *auWorld
}

func (f auSessions) Create(_ context.Context, s app.Session) (app.Session, error) {
	if err := f.w.op("Sessions.Create"); err != nil {
		return app.Session{}, err
	}
	f.w.sessions[s.ID] = s
	return s, nil
}

func (f auSessions) IssueToken(_ context.Context, sessionID uuid.UUID, hash []byte, now time.Time) (app.RefreshToken, error) {
	if err := f.w.op("Sessions.IssueToken"); err != nil {
		return app.RefreshToken{}, err
	}
	s, ok := f.w.sessions[sessionID]
	if !ok {
		return app.RefreshToken{}, errors.New("no such session")
	}
	for _, t := range f.w.tokens {
		if t.SessionID == sessionID && t.RotatedAt == nil {
			return app.RefreshToken{}, errors.New("session already has a current token") // uq_refresh_tokens_current
		}
	}
	tok := app.RefreshToken{
		ID: uuid.NewV7(), SessionID: sessionID, MemberID: s.MemberID, TokenHash: hash,
		IssuedAt: now, ExpiresAt: now.Add(336 * time.Hour),
	}
	f.w.tokens[tok.ID] = tok
	return tok, nil
}

func (f auSessions) LockToken(_ context.Context, hash []byte) (app.RefreshToken, error) {
	if err := f.w.op("Sessions.LockToken"); err != nil {
		return app.RefreshToken{}, err
	}
	for _, t := range f.w.tokens {
		if auth.EqualHash(t.TokenHash, hash) {
			return t, nil
		}
	}
	return app.RefreshToken{}, app.ErrNotFound
}

func (f auSessions) RotateToken(_ context.Context, id uuid.UUID, now time.Time) error {
	if err := f.w.op("Sessions.RotateToken"); err != nil {
		return err
	}
	t, ok := f.w.tokens[id]
	if !ok || t.RotatedAt != nil || !now.Before(t.ExpiresAt) {
		return app.ErrNotUpdated
	}
	t.RotatedAt = &now
	f.w.tokens[id] = t
	return nil
}

func (f auSessions) Delete(_ context.Context, sessionID, memberID uuid.UUID) (bool, error) {
	if err := f.w.op("Sessions.Delete"); err != nil {
		return false, err
	}
	s, ok := f.w.sessions[sessionID]
	if !ok || s.MemberID != memberID {
		return false, nil
	}
	delete(f.w.sessions, sessionID)
	for id, t := range f.w.tokens {
		if t.SessionID == sessionID {
			delete(f.w.tokens, id)
		}
	}
	return true, nil
}

// auHasher는 해시를 "h(비밀번호)"로 표기한다. "old(비밀번호)"는 파라미터가 낮아 재해시가 필요한 해시다.
type auHasher struct{ w *auWorld }

func auHash(pw string) string { return "h(" + pw + ")" }
func auOldHash(pw string) string {
	return "old(" + pw + ")"
}

func (h auHasher) Verify(_ context.Context, password, encoded string) (ok, needsRehash bool, err error) {
	h.w.verifyCalls++
	if err := h.w.fail["Hasher.Verify"]; err != nil {
		return false, false, err
	}
	if encoded == auHash(password) {
		return true, false, nil
	}
	if encoded == auOldHash(password) {
		return true, true, nil
	}
	return false, false, nil
}

func (h auHasher) VerifyDummy(context.Context, string) { h.w.dummyCalls++ }

func (h auHasher) Hash(_ context.Context, password string) (string, error) {
	h.w.hashCalls++
	if err := h.w.fail["Hasher.Hash"]; err != nil {
		return "", err
	}
	return auHash(password), nil
}

// auVerifier는 Hash가 없는 검증기다(재해시 불가).
type auVerifier struct{ h auHasher }

func (v auVerifier) Verify(ctx context.Context, p, e string) (bool, bool, error) {
	return v.h.Verify(ctx, p, e)
}
func (v auVerifier) VerifyDummy(ctx context.Context, p string) { v.h.VerifyDummy(ctx, p) }

type auSecrets struct{ w *auWorld }

func (s auSecrets) New() (string, error) {
	if err := s.w.fail["Secrets.New"]; err != nil {
		return "", err
	}
	s.w.secretSeq++
	return fmt.Sprintf("refresh-token-%d", s.w.secretSeq), nil
}
func (auSecrets) Hash(secret string) []byte { return auth.HashSecret(secret) }

type auTokenIssuer struct {
	t *auth.Tokens
	w *auWorld
}

func (i auTokenIssuer) IssueForSession(m, s uuid.UUID) (string, time.Time, error) {
	if err := i.w.fail["Tokens.Issue"]; err != nil {
		return "", time.Time{}, err
	}
	return i.t.IssueForSession(m, s)
}

// ---------------------------------------------------------------------
// 환경과 도우미
// ---------------------------------------------------------------------

type auEnv struct {
	w      *auWorld
	clk    *clock.Fixed
	tokens *auth.Tokens
	svc    *app.Auth
}

func auDeps(w *auWorld, clk *clock.Fixed, tk *auth.Tokens, verifier app.AuthPasswordVerifier) app.AuthDeps {
	return app.AuthDeps{
		Tx: &auTx{w: w}, Members: auMembers{w: w}, LoginFailures: auFailures{w: w}, Sessions: auSessions{w: w},
		Hasher: verifier, Tokens: auTokenIssuer{t: tk, w: w}, Secrets: auSecrets{w: w}, Clock: clk,
	}
}

func newAuTokens(t *testing.T, clk clock.Clock) *auth.Tokens {
	t.Helper()
	tk, err := auth.NewTokens(clk, auth.Key{ID: "k1", Secret: []byte(strings.Repeat("s", 32))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func newAuEnv(t *testing.T) *auEnv {
	t.Helper()
	w := newAuWorld()
	clk := clock.NewFixed(auNow)
	tk := newAuTokens(t, clk)
	return &auEnv{w: w, clk: clk, tokens: tk, svc: app.NewAuth(auDeps(w, clk, tk, auHasher{w: w}))}
}

// seed는 회원을 만든다. registered는 가입 시각이고 hash가 비면 auHash(auPass)다.
func (e *auEnv) seed(t *testing.T, loginID, email string, status domain.MemberStatus, registered time.Time) domain.Member {
	t.Helper()
	su, err := domain.ValidateSignUp(loginID, email, "표시", auPass, "Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	m := domain.NewPendingMember(uuid.NewV7(), su, auHash(auPass), registered)
	m.Status = status
	e.w.members[m.ID] = m
	return m
}

func (e *auEnv) active(t *testing.T, loginID string) domain.Member {
	t.Helper()
	return e.seed(t, loginID, loginID+"@example.com", domain.StatusActive, auNow.Add(-time.Hour))
}

func (e *auEnv) login(loginID, pw string) (app.LoginResult, error) {
	return e.svc.Login(context.Background(), loginID, pw)
}

func (e *auEnv) mustLogin(t *testing.T, loginID string) app.LoginResult {
	t.Helper()
	res, err := e.login(loginID, auPass)
	if err != nil {
		t.Fatalf("로그인 실패: %v", err)
	}
	return res
}

func (e *auEnv) refresh(token string) (app.LoginResult, error) {
	return e.svc.Refresh(context.Background(), token)
}

func auRequireInvalid(t *testing.T, label string, err error) {
	t.Helper()
	if !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatalf("%s: err = %v, want ErrInvalidCredentials", label, err)
	}
}

func auRequireLocked(t *testing.T, label string, err error, after time.Duration) {
	t.Helper()
	var le app.LoginLockedError
	if !errors.As(err, &le) {
		t.Fatalf("%s: err = %v, want LoginLockedError", label, err)
	}
	if le.After != after || le.RetryAfter() != after {
		t.Fatalf("%s: After = %v (RetryAfter %v), want %v", label, le.After, le.RetryAfter(), after)
	}
}

func (e *auEnv) failureCount(loginID string) int { return e.w.failures[loginID].Count }

// ---------------------------------------------------------------------
// 오류 값
// ---------------------------------------------------------------------

type auCoded interface {
	error
	Code() string
	Kind() string
}

// auAsCoded는 오류 값에서 Code·Kind를 가진 오류를 꺼낸다.
func auAsCoded(t *testing.T, err error) auCoded {
	t.Helper()
	var c auCoded
	if !errors.As(err, &c) {
		t.Fatalf("Code·Kind가 없는 오류: %v", err)
	}
	return c
}

func TestAuthErrors_NFR22_API71_CodesAndKinds(t *testing.T) {
	tests := []struct {
		name     string
		err      auCoded
		wantCode string
		wantKind string
	}{
		{"자격 증명", auAsCoded(t, app.ErrInvalidCredentials), "INVALID_CREDENTIALS", "unauthenticated"},
		{"갱신 토큰", auAsCoded(t, app.ErrRefreshTokenInvalid), "REFRESH_TOKEN_INVALID", "unauthenticated"},
		{"잠금", app.LoginLockedError{After: time.Minute}, "LOGIN_LOCKED", "rate_limited"},
		{"인증 필요", app.EmailVerificationRequiredError{LoginID: "kimtest", Email: "a@b.co"}, "EMAIL_VERIFICATION_REQUIRED", "forbidden"},
	}
	for _, tt := range tests {
		t.Run("API-7.1 "+tt.name, func(t *testing.T) {
			if tt.err.Code() != tt.wantCode || tt.err.Kind() != tt.wantKind {
				t.Fatalf("code=%s kind=%s, want %s %s", tt.err.Code(), tt.err.Kind(), tt.wantCode, tt.wantKind)
			}
			if tt.err.Error() == "" {
				t.Fatal("빈 오류 설명")
			}
		})
	}

	t.Run("OPS-06 인증 필요 오류 설명에 식별자·이메일이 없다", func(t *testing.T) {
		e := app.EmailVerificationRequiredError{LoginID: "kimtest", Email: "kim@example.com"}
		if strings.Contains(e.Error(), "kimtest") || strings.Contains(e.Error(), "kim@example.com") {
			t.Fatalf("Error()가 값을 담았다: %q", e.Error())
		}
		ext := e.ProblemExtensions()
		if ext["loginId"] != "kimtest" || ext["email"] != "kim@example.com" || len(ext) != 2 {
			t.Fatalf("ProblemExtensions = %v", ext)
		}
	})
}

func TestNewAuth_PR07_DefaultsToUUIDv7IDs(t *testing.T) {
	w := newAuWorld()
	clk := clock.NewFixed(auNow)
	deps := auDeps(w, clk, newAuTokens(t, clk), auHasher{w: w})
	deps.NewID = nil
	svc := app.NewAuth(deps)
	e := &auEnv{w: w, clk: clk, svc: svc}
	e.active(t, "kimtest")
	e.mustLogin(t, "kimtest")
	if len(w.sessions) != 1 {
		t.Fatalf("세션 수 = %d", len(w.sessions))
	}
	for id := range w.sessions {
		if id == uuid.Nil() {
			t.Fatal("세션 ID가 비었다")
		}
	}
}

// ---------------------------------------------------------------------
// 완료 조건 1: 잠금과 같은 401
// ---------------------------------------------------------------------

func TestLogin_AC04_NFR22_Q209_LockedForFifteenMinutesAfterFiveFailures(t *testing.T) {
	e := newAuEnv(t)
	e.active(t, "kimtest")

	for i := 1; i <= app.LoginFailureLimit; i++ {
		_, err := e.login("kimtest", auOther)
		auRequireInvalid(t, fmt.Sprintf("%d회째 실패", i), err)
		var le app.LoginLockedError
		if errors.As(err, &le) {
			t.Fatalf("%d회째 실패가 잠금이다", i)
		}
		if got := e.failureCount("kimtest"); got != i {
			t.Fatalf("%d회째 뒤 실패 계수 = %d", i, got)
		}
	}

	verifyBefore := e.w.verifyCalls
	_, err := e.login("kimtest", auPass)
	auRequireLocked(t, "6회째(올바른 비밀번호)", err, app.LoginLockDuration)
	if e.w.verifyCalls != verifyBefore {
		t.Fatal("잠금 판정은 비밀번호 확인 전에 해야 한다")
	}
	if len(e.w.sessions) != 0 {
		t.Fatal("잠금 중에 세션이 만들어졌다")
	}

	// 잠금 중 시도는 잠금을 연장하지 않는다.
	e.clk.Advance(10 * time.Minute)
	_, err = e.login("kimtest", auOther)
	auRequireLocked(t, "10분 뒤(틀린 비밀번호)", err, 5*time.Minute)
	if got := e.failureCount("kimtest"); got != app.LoginFailureLimit {
		t.Fatalf("잠금 중 계수가 늘었다: %d", got)
	}

	e.clk.Advance(5*time.Minute - time.Nanosecond)
	_, err = e.login("kimtest", auPass)
	auRequireLocked(t, "15분 직전", err, time.Nanosecond)

	e.clk.Advance(time.Nanosecond) // 마지막 실패 + 15분 정각
	res, err := e.login("kimtest", auPass)
	if err != nil {
		t.Fatalf("15분 정각에는 풀려야 한다: %v", err)
	}
	if res.AccessToken == "" {
		t.Fatal("토큰이 없다")
	}
	if e.failureCount("kimtest") != 0 {
		t.Fatal("성공 로그인이 실패 계수를 지우지 않았다")
	}
}

func TestLogin_AC04_Q190_FailuresRestartAfterTheLockWindow(t *testing.T) {
	e := newAuEnv(t)
	e.active(t, "kimtest")
	for i := 0; i < app.LoginFailureLimit; i++ {
		_, _ = e.login("kimtest", auOther)
	}
	e.clk.Advance(app.LoginLockDuration)
	_, err := e.login("kimtest", auOther) // 풀린 뒤 첫 실패는 1회다
	auRequireInvalid(t, "풀린 뒤 실패", err)
	if got := e.failureCount("kimtest"); got != 1 {
		t.Fatalf("계수 = %d, want 1", got)
	}
	for i := 0; i < app.LoginFailureLimit-2; i++ { // 총 4회
		_, _ = e.login("kimtest", auOther)
	}
	if _, err := e.login("kimtest", auPass); err != nil {
		t.Fatalf("4회 실패까지는 잠기지 않는다: %v", err)
	}
}

func TestLogin_NFR22_SuccessClearsFailureCount(t *testing.T) {
	e := newAuEnv(t)
	e.active(t, "kimtest")
	for i := 0; i < app.LoginFailureLimit-1; i++ {
		_, _ = e.login("kimtest", auOther)
	}
	e.mustLogin(t, "kimtest")
	for i := 0; i < app.LoginFailureLimit-1; i++ { // 계수가 0에서 다시 시작해 잠기지 않는다
		_, err := e.login("kimtest", auOther)
		auRequireInvalid(t, "성공 뒤 실패", err)
	}
	if _, err := e.login("kimtest", auPass); err != nil {
		t.Fatalf("성공 뒤 4회 실패까지는 잠기지 않는다: %v", err)
	}
}

func TestLogin_AC04_Q209_AllFailureKindsAreTheSameError(t *testing.T) {
	e := newAuEnv(t)
	e.active(t, "kimtest")
	e.seed(t, "gone_one", "gone@example.com", domain.StatusWithdrawn, auNow.Add(-48*time.Hour))
	e.seed(t, "stale_one", "stale@example.com", domain.StatusPendingVerification, auNow.Add(-domain.UnverifiedRegistrationTTL))
	noHash := e.active(t, "nohash_1")
	noHash.PasswordHash = ""
	e.w.members[noHash.ID] = noHash

	tests := []struct {
		name      string
		loginID   string
		password  string
		wantDummy int
		wantCount bool // 실패 기록이 남는가
	}{
		{"틀린 비밀번호", "kimtest", auOther, 0, true},
		{"없는 식별자", "nobody_x", auPass, 1, true},
		{"탈퇴 회원(올바른 비밀번호)", "gone_one", auPass, 1, true},
		{"기한 지난 인증 대기(올바른 비밀번호)", "stale_one", auPass, 1, true},
		{"해시 없는 회원", "nohash_1", auPass, 1, true},
		{"형식이 틀린 식별자(대문자)", "KimTest", auPass, 1, false},
		{"형식이 틀린 식별자(짧음)", "abc", auPass, 1, false},
		{"형식이 틀린 식별자(특수문자)", "kim-test", auPass, 1, false},
		{"비밀번호 정책 위반 비밀번호", "kimtest", "x", 0, true},
	}
	var first error
	for _, tt := range tests {
		t.Run("AC-04 "+tt.name, func(t *testing.T) {
			e.w.dummyCalls = 0
			before := len(e.w.failures)
			beforeKim := e.failureCount("kimtest")
			_, err := e.login(tt.loginID, tt.password)
			auRequireInvalid(t, tt.name, err)
			if first == nil {
				first = err
			}
			if !errors.Is(err, first) {
				t.Fatalf("오류 값이 다르다: %#v vs %#v", err, first)
			}
			if e.w.dummyCalls != tt.wantDummy {
				t.Errorf("더미 검증 %d회, want %d", e.w.dummyCalls, tt.wantDummy)
			}
			recorded := len(e.w.failures) > before || e.failureCount("kimtest") > beforeKim
			if tt.loginID != "kimtest" && !tt.wantCount {
				if len(e.w.failures) != before {
					t.Errorf("형식이 틀린 식별자가 실패 기록을 남겼다: %v", e.w.failures)
				}
			} else if recorded != tt.wantCount {
				t.Errorf("실패 기록 = %v, want %v", recorded, tt.wantCount)
			}
		})
	}
	if len(e.w.sessions) != 0 || len(e.w.tokens) != 0 {
		t.Fatal("실패한 로그인이 세션을 만들었다")
	}
}

func TestLogin_Q209_UnknownIDLocksTheSameAsAnExistingOne(t *testing.T) {
	e := newAuEnv(t)
	e.active(t, "kimtest")
	for _, id := range []string{"kimtest", "nobody_x"} {
		for i := 1; i <= app.LoginFailureLimit; i++ {
			_, err := e.login(id, auOther)
			auRequireInvalid(t, fmt.Sprintf("%s %d회", id, i), err)
		}
		_, err := e.login(id, auPass)
		auRequireLocked(t, id+" 6회째", err, app.LoginLockDuration)
	}
}

func TestLogin_Q190_InvalidFormatNeverLocks(t *testing.T) {
	e := newAuEnv(t)
	for i := 0; i < 3*app.LoginFailureLimit; i++ {
		_, err := e.login("Not-Valid", auOther)
		auRequireInvalid(t, "형식 오류", err)
	}
	if len(e.w.failures) != 0 {
		t.Fatalf("실패 기록 = %v", e.w.failures)
	}
}

func TestLogin_EP01_RequiredFieldsAndNoPolicyCheck(t *testing.T) {
	e := newAuEnv(t)
	e.active(t, "kimtest")

	fieldsOf := func(err error) map[string]string {
		out := map[string]string{}
		var walk func(error)
		walk = func(err error) {
			if err == nil {
				return
			}
			if u, ok := err.(interface{ Unwrap() []error }); ok {
				for _, in := range u.Unwrap() {
					walk(in)
				}
				return
			}
			f, ok1 := err.(interface{ Field() string })
			c, ok2 := err.(interface{ Code() string })
			if ok1 && ok2 {
				out[f.Field()] = c.Code()
			}
		}
		walk(err)
		return out
	}

	tests := []struct {
		name, loginID, password string
		want                    map[string]string
	}{
		{"둘 다 비어 있음", "", "", map[string]string{"loginId": "REQUIRED", "password": "REQUIRED"}},
		{"공백 식별자", "   ", auPass, map[string]string{"loginId": "REQUIRED"}},
		{"빈 비밀번호", "kimtest", "", map[string]string{"password": "REQUIRED"}},
	}
	for _, tt := range tests {
		t.Run("EP-01 "+tt.name, func(t *testing.T) {
			_, err := e.login(tt.loginID, tt.password)
			got := fieldsOf(err)
			if len(got) != len(tt.want) {
				t.Fatalf("필드 오류 = %v, want %v (err=%v)", got, tt.want, err)
			}
			for f, c := range tt.want {
				if got[f] != c {
					t.Errorf("%s = %q, want %q", f, got[f], c)
				}
			}
		})
	}
	if len(e.w.failures) != 0 || e.w.verifyCalls != 0 || e.w.dummyCalls != 0 {
		t.Fatal("검증 실패는 아무 일도 하지 않아야 한다")
	}

	t.Run("EP-01 앞뒤 공백을 다듬은 식별자로 로그인한다", func(t *testing.T) {
		if _, err := e.login("  kimtest\t", auPass); err != nil {
			t.Fatal(err)
		}
	})
}

// ---------------------------------------------------------------------
// 완료 조건 2: 인증 대기 가입
// ---------------------------------------------------------------------

func TestLogin_AC70_AC84_Q115_PendingSignupWithCorrectPasswordNeedsVerification(t *testing.T) {
	e := newAuEnv(t)
	e.seed(t, "pending_1", "Kim.Pending@Example.COM", domain.StatusPendingVerification, auNow.Add(-24*time.Hour))
	// 실패가 쌓여 있어도 올바른 비밀번호면 계수를 지운다.
	_, _ = e.login("pending_1", auOther)
	_, _ = e.login("pending_1", auOther)

	res, err := e.login("pending_1", auPass)
	var ve app.EmailVerificationRequiredError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want EmailVerificationRequiredError", err)
	}
	if ve.LoginID != "pending_1" || ve.Email != "Kim.Pending@Example.COM" {
		t.Fatalf("LoginID=%q Email=%q (입력한 표기 그대로여야 한다)", ve.LoginID, ve.Email)
	}
	if res != (app.LoginResult{}) {
		t.Fatalf("토큰·결과가 있다: %+v", res)
	}
	if len(e.w.sessions) != 0 || len(e.w.tokens) != 0 {
		t.Fatal("인증 대기 가입에 세션이 만들어졌다")
	}
	if e.failureCount("pending_1") != 0 {
		t.Fatal("올바른 비밀번호는 실패 계수를 지운다")
	}

	t.Run("AC-70 틀린 비밀번호는 인증 대기 사실을 알리지 않는다", func(t *testing.T) {
		_, err := e.login("pending_1", auOther)
		auRequireInvalid(t, "틀린 비밀번호", err)
	})
}

func TestLogin_AC70_BR50_PendingSignupExpiresAtSevenDays(t *testing.T) {
	registered := auNow.Add(-domain.UnverifiedRegistrationTTL)
	tests := []struct {
		name string
		now  time.Time
		want string
	}{
		{"기한 1ns 전", registered.Add(domain.UnverifiedRegistrationTTL - time.Nanosecond), "verify"},
		{"기한 정각", registered.Add(domain.UnverifiedRegistrationTTL), "invalid"},
		{"기한 뒤", registered.Add(domain.UnverifiedRegistrationTTL + time.Hour), "invalid"},
	}
	for _, tt := range tests {
		t.Run("BR-50 "+tt.name, func(t *testing.T) {
			e := newAuEnv(t)
			e.seed(t, "pending_1", "p@example.com", domain.StatusPendingVerification, registered)
			e.clk.Set(tt.now)
			_, err := e.login("pending_1", auPass)
			var ve app.EmailVerificationRequiredError
			switch tt.want {
			case "verify":
				if !errors.As(err, &ve) {
					t.Fatalf("err = %v", err)
				}
			default:
				auRequireInvalid(t, tt.name, err)
				if e.w.dummyCalls != 1 {
					t.Fatalf("더미 검증 = %d", e.w.dummyCalls)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------
// 로그인 성공
// ---------------------------------------------------------------------

func TestLogin_EP01_NFR23_SuccessIssuesSessionAndHashedRefreshToken(t *testing.T) {
	e := newAuEnv(t)
	m := e.seed(t, "kimtest", "Kim@Example.com", domain.StatusActive, auNow.Add(-time.Hour))
	e.clk.Set(auNow.Add(37 * time.Second)) // 발급 시각 기준 만료·expiresIn 확인

	res, err := e.login("kimtest", auPass)
	if err != nil {
		t.Fatal(err)
	}
	if res.ExpiresIn != 900 || !res.ExpiresAt.Equal(e.clk.Now().Add(auth.AccessTokenTTL)) {
		t.Fatalf("ExpiresIn=%d ExpiresAt=%v", res.ExpiresIn, res.ExpiresAt)
	}
	if id, err := e.tokens.Verify(res.AccessToken); err != nil || id != m.ID {
		t.Fatalf("Access Token 검증 id=%v err=%v", id, err)
	}
	want := app.MemberInfo{ID: m.ID, LoginID: "kimtest", Email: "Kim@Example.com", DisplayName: "표시", TimeZone: "Asia/Seoul"}
	if res.Member != want {
		t.Fatalf("Member = %+v, want %+v", res.Member, want)
	}
	if res.RefreshToken == "" {
		t.Fatal("Refresh Token이 없다")
	}
	if len(e.w.sessions) != 1 || len(e.w.tokens) != 1 {
		t.Fatalf("세션 %d, 토큰 %d", len(e.w.sessions), len(e.w.tokens))
	}
	for _, tok := range e.w.tokens {
		if !auth.EqualHash(tok.TokenHash, auth.HashSecret(res.RefreshToken)) {
			t.Fatal("저장된 해시가 Refresh Token의 해시가 아니다")
		}
		if strings.Contains(string(tok.TokenHash), res.RefreshToken) {
			t.Fatal("Refresh Token 원문이 저장됐다")
		}
		if tok.MemberID != m.ID || !tok.IssuedAt.Equal(e.clk.Now()) || !tok.ExpiresAt.Equal(e.clk.Now().Add(336*time.Hour)) {
			t.Fatalf("토큰 행 = %+v", tok)
		}
	}
	for _, s := range e.w.sessions {
		if s.MemberID != m.ID || !s.CreatedAt.Equal(e.clk.Now()) {
			t.Fatalf("세션 = %+v", s)
		}
	}

	t.Run("AC-06 로그인마다 새 세션이다", func(t *testing.T) {
		res2 := e.mustLogin(t, "kimtest")
		if res2.RefreshToken == res.RefreshToken || len(e.w.sessions) != 2 {
			t.Fatalf("세션 %d", len(e.w.sessions))
		}
	})
}

func TestLogin_Q184_NeedsRehashRewritesPasswordHash(t *testing.T) {
	t.Run("데이터 모델 7.1 낮은 파라미터 해시는 로그인 때 같은 비밀번호로 다시 해시한다", func(t *testing.T) {
		e := newAuEnv(t)
		m := e.active(t, "kimtest")
		m.PasswordHash = auOldHash(auPass)
		e.w.members[m.ID] = m
		e.mustLogin(t, "kimtest")
		if got := e.w.members[m.ID].PasswordHash; got != auHash(auPass) || e.w.hashCalls != 1 {
			t.Fatalf("해시 = %q, Hash 호출 %d회", got, e.w.hashCalls)
		}
	})
	t.Run("현재 파라미터 해시는 다시 해시하지 않는다", func(t *testing.T) {
		e := newAuEnv(t)
		e.active(t, "kimtest")
		e.mustLogin(t, "kimtest")
		if e.w.hashCalls != 0 {
			t.Fatalf("Hash 호출 %d회", e.w.hashCalls)
		}
	})
	t.Run("틀린 비밀번호는 낮은 파라미터여도 다시 해시하지 않는다", func(t *testing.T) {
		e := newAuEnv(t)
		m := e.active(t, "kimtest")
		m.PasswordHash = auOldHash(auPass)
		e.w.members[m.ID] = m
		_, _ = e.login("kimtest", auOther)
		if e.w.hashCalls != 0 || e.w.members[m.ID].PasswordHash != auOldHash(auPass) {
			t.Fatal("틀린 비밀번호에 재해시했다")
		}
	})
	t.Run("해시 기능이 없는 검증기는 건너뛰고 로그인한다", func(t *testing.T) {
		w := newAuWorld()
		clk := clock.NewFixed(auNow)
		svc := app.NewAuth(auDeps(w, clk, newAuTokens(t, clk), auVerifier{h: auHasher{w: w}}))
		e := &auEnv{w: w, clk: clk, svc: svc}
		m := e.active(t, "kimtest")
		m.PasswordHash = auOldHash(auPass)
		w.members[m.ID] = m
		e.mustLogin(t, "kimtest")
		if w.members[m.ID].PasswordHash != auOldHash(auPass) {
			t.Fatal("해시가 바뀌었다")
		}
	})
}

// ---------------------------------------------------------------------
// 인프라 오류는 401·잠금으로 바뀌지 않고 되돌려진다
// ---------------------------------------------------------------------

func TestLogin_NFR21_InfrastructureFailuresRollBack(t *testing.T) {
	tests := []struct {
		op       string
		password string
		oldHash  bool
	}{
		{"Failures.Get", auPass, false},
		{"Members.ByLoginID", auPass, false},
		{"Hasher.Verify", auPass, false},
		{"Failures.Record", auOther, false},
		{"Failures.Clear", auPass, false},
		{"Hasher.Hash", auPass, true},
		{"Members.ChangePasswordHash", auPass, true},
		{"Sessions.Create", auPass, false},
		{"Secrets.New", auPass, false},
		{"Sessions.IssueToken", auPass, false},
		{"Tokens.Issue", auPass, false},
	}
	for _, tt := range tests {
		t.Run("NFR-21 "+tt.op, func(t *testing.T) {
			e := newAuEnv(t)
			m := e.active(t, "kimtest")
			if tt.oldHash {
				m.PasswordHash = auOldHash(auPass)
				e.w.members[m.ID] = m
			}
			// 실패 2회가 쌓여 있어, Clear 실패 시 롤백으로 계수가 유지되는지 본다.
			_, _ = e.login("kimtest", auOther)
			_, _ = e.login("kimtest", auOther)
			beforeFailures := e.failureCount("kimtest")
			e.w.fail[tt.op] = errAu

			_, err := e.login("kimtest", tt.password)
			if !errors.Is(err, errAu) {
				t.Fatalf("err = %v, want errAu", err)
			}
			if errors.Is(err, app.ErrInvalidCredentials) {
				t.Fatal("인프라 오류가 INVALID_CREDENTIALS로 바뀌었다")
			}
			if len(e.w.sessions) != 0 || len(e.w.tokens) != 0 {
				t.Fatalf("롤백되지 않았다: 세션 %d 토큰 %d", len(e.w.sessions), len(e.w.tokens))
			}
			if got := e.failureCount("kimtest"); got != beforeFailures {
				t.Fatalf("실패 계수 %d → %d (롤백돼야 한다)", beforeFailures, got)
			}
			if tt.oldHash && e.w.members[m.ID].PasswordHash != auOldHash(auPass) {
				t.Fatal("재해시가 롤백되지 않았다")
			}

			delete(e.w.fail, tt.op) // 복구되면 같은 요청이 성공한다
			if _, err := e.login("kimtest", auPass); err != nil {
				t.Fatalf("복구 뒤 로그인 실패: %v", err)
			}
		})
	}
}

// ---------------------------------------------------------------------
// 완료 조건 3: 갱신과 재사용 감지
// ---------------------------------------------------------------------

func TestRefresh_AC05_Q78_RotatesAndIssuesNewTokens(t *testing.T) {
	e := newAuEnv(t)
	m := e.active(t, "kimtest")
	r1 := e.mustLogin(t, "kimtest")

	e.clk.Advance(5 * time.Minute)
	r2, err := e.refresh(r1.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if r2.RefreshToken == "" || r2.RefreshToken == r1.RefreshToken || r2.AccessToken == "" || r2.AccessToken == r1.AccessToken {
		t.Fatal("새 토큰 쌍이 아니다")
	}
	if id, err := e.tokens.Verify(r2.AccessToken); err != nil || id != m.ID {
		t.Fatalf("새 Access Token id=%v err=%v", id, err)
	}
	if r2.ExpiresIn != 900 || !r2.ExpiresAt.Equal(e.clk.Now().Add(15*time.Minute)) {
		t.Fatalf("ExpiresIn=%d ExpiresAt=%v", r2.ExpiresIn, r2.ExpiresAt)
	}
	if r2.Member.ID != m.ID || r2.Member.LoginID != "kimtest" {
		t.Fatalf("Member = %+v", r2.Member)
	}
	if len(e.w.sessions) != 1 || len(e.w.tokens) != 2 {
		t.Fatalf("세션 %d 토큰 %d (같은 세션에 행이 하나 늘어야 한다)", len(e.w.sessions), len(e.w.tokens))
	}
	current := 0
	for _, tok := range e.w.tokens {
		if tok.RotatedAt == nil {
			current++
			if !auth.EqualHash(tok.TokenHash, auth.HashSecret(r2.RefreshToken)) {
				t.Fatal("현재 토큰이 새 토큰이 아니다")
			}
		} else if !tok.RotatedAt.Equal(e.clk.Now()) {
			t.Fatalf("회전 시각 = %v", tok.RotatedAt)
		}
	}
	if current != 1 {
		t.Fatalf("현재 토큰 %d개", current)
	}

	// 연쇄 갱신도 된다.
	if _, err := e.refresh(r2.RefreshToken); err != nil {
		t.Fatalf("두 번째 갱신: %v", err)
	}
}

func TestRefresh_AC05_Q78_ReusingARotatedTokenKillsTheWholeSession(t *testing.T) {
	e := newAuEnv(t)
	e.active(t, "kimtest")
	other := e.mustLogin(t, "kimtest") // 다른 기기 세션
	r1 := e.mustLogin(t, "kimtest")
	r2, err := e.refresh(r1.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}

	_, err = e.refresh(r1.RefreshToken) // 이전(회전된) 토큰 재사용
	if !errors.Is(err, app.ErrRefreshTokenInvalid) {
		t.Fatalf("재사용 err = %v", err)
	}
	if len(e.w.sessions) != 1 {
		t.Fatalf("재사용 감지 뒤 세션 %d개, 그 세션만 지워져야 한다", len(e.w.sessions))
	}
	// 판정(삭제)은 오류를 돌려줘도 커밋돼야 한다: 최신 토큰도 쓸 수 없다.
	if _, err := e.refresh(r2.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
		t.Fatalf("최신 토큰 err = %v, want REFRESH_TOKEN_INVALID", err)
	}
	if _, err := e.refresh(r1.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
		t.Fatalf("이전 토큰 두 번째 err = %v", err)
	}
	// 다른 기기 세션은 살아 있다.
	if _, err := e.refresh(other.RefreshToken); err != nil {
		t.Fatalf("다른 세션 갱신: %v", err)
	}
}

func TestRefresh_NFR23_ExpiresAfter336Hours(t *testing.T) {
	tests := []struct {
		name    string
		advance time.Duration
		wantErr bool
	}{
		{"만료 1ns 전", 336*time.Hour - time.Nanosecond, false},
		{"만료 정각", 336 * time.Hour, true},
		{"만료 뒤", 336*time.Hour + time.Minute, true},
	}
	for _, tt := range tests {
		t.Run("NFR-23 "+tt.name, func(t *testing.T) {
			e := newAuEnv(t)
			e.active(t, "kimtest")
			r1 := e.mustLogin(t, "kimtest")
			e.clk.Advance(tt.advance)
			_, err := e.refresh(r1.RefreshToken)
			if tt.wantErr != errors.Is(err, app.ErrRefreshTokenInvalid) {
				t.Fatalf("err = %v, wantErr=%v", err, tt.wantErr)
			}
			if !tt.wantErr && err != nil {
				t.Fatal(err)
			}
		})
	}

	t.Run("NFR-23 슬라이딩 갱신: 갱신하면 새 14일이 시작된다", func(t *testing.T) {
		e := newAuEnv(t)
		e.active(t, "kimtest")
		r := e.mustLogin(t, "kimtest")
		for i := 0; i < 3; i++ {
			e.clk.Advance(200 * time.Hour)
			var err error
			if r, err = e.refresh(r.RefreshToken); err != nil {
				t.Fatalf("%d번째 갱신: %v", i+1, err)
			}
		}
	})
}

func TestRefresh_NFR25_UnknownEmptyAndInactiveMembersAreRejected(t *testing.T) {
	t.Run("빈 토큰과 모르는 토큰", func(t *testing.T) {
		e := newAuEnv(t)
		for _, tok := range []string{"", "no-such-token"} {
			if _, err := e.refresh(tok); !errors.Is(err, app.ErrRefreshTokenInvalid) {
				t.Fatalf("%q: err = %v", tok, err)
			}
		}
	})
	t.Run("탈퇴한 회원은 갱신할 수 없다", func(t *testing.T) {
		e := newAuEnv(t)
		m := e.active(t, "kimtest")
		r1 := e.mustLogin(t, "kimtest")
		m.Status = domain.StatusWithdrawn
		e.w.members[m.ID] = m
		if _, err := e.refresh(r1.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("회원 행이 없으면 갱신할 수 없다", func(t *testing.T) {
		e := newAuEnv(t)
		m := e.active(t, "kimtest")
		r1 := e.mustLogin(t, "kimtest")
		delete(e.w.members, m.ID)
		if _, err := e.refresh(r1.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("동시 갱신이 먼저 회전해 갱신이 0행이면 거부한다", func(t *testing.T) {
		e := newAuEnv(t)
		e.active(t, "kimtest")
		r1 := e.mustLogin(t, "kimtest")
		e.w.fail["Sessions.RotateToken"] = app.ErrNotUpdated
		if _, err := e.refresh(r1.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestRefresh_NFR21_InfrastructureFailuresRollBack(t *testing.T) {
	tests := []struct {
		op     string
		reused bool // 재사용 경로(회전된 토큰으로 호출)
	}{
		{"Sessions.LockToken", false},
		{"Members.ByID", false},
		{"Sessions.RotateToken", false},
		{"Secrets.New", false},
		{"Sessions.IssueToken", false},
		{"Tokens.Issue", false},
		{"Sessions.Delete", true},
	}
	for _, tt := range tests {
		t.Run("NFR-21 "+tt.op, func(t *testing.T) {
			e := newAuEnv(t)
			e.active(t, "kimtest")
			r1 := e.mustLogin(t, "kimtest")
			use := r1.RefreshToken
			var latest string
			if tt.reused {
				r2, err := e.refresh(r1.RefreshToken)
				if err != nil {
					t.Fatal(err)
				}
				latest = r2.RefreshToken
			}
			tokensBefore := len(e.w.tokens)

			e.w.fail[tt.op] = errAu
			_, err := e.refresh(use)
			if !errors.Is(err, errAu) || errors.Is(err, app.ErrRefreshTokenInvalid) {
				t.Fatalf("err = %v, want errAu", err)
			}
			if len(e.w.tokens) != tokensBefore || len(e.w.sessions) != 1 {
				t.Fatalf("롤백되지 않았다: 세션 %d 토큰 %d→%d", len(e.w.sessions), tokensBefore, len(e.w.tokens))
			}

			delete(e.w.fail, tt.op)
			if tt.reused {
				if _, err := e.refresh(use); !errors.Is(err, app.ErrRefreshTokenInvalid) {
					t.Fatalf("복구 뒤 재사용 err = %v", err)
				}
				if _, err := e.refresh(latest); !errors.Is(err, app.ErrRefreshTokenInvalid) {
					t.Fatalf("복구 뒤 최신 토큰 err = %v", err)
				}
				return
			}
			if _, err := e.refresh(use); err != nil { // 롤백됐으므로 같은 토큰이 아직 현재다
				t.Fatalf("복구 뒤 갱신: %v", err)
			}
		})
	}
}

// ---------------------------------------------------------------------
// 완료 조건 4: 로그아웃
// ---------------------------------------------------------------------

func TestLogout_AC06_Q79_OnlyTheCurrentSessionEnds(t *testing.T) {
	e := newAuEnv(t)
	e.active(t, "kimtest")
	x := e.mustLogin(t, "kimtest")
	y := e.mustLogin(t, "kimtest")

	if err := e.svc.Logout(context.Background(), x.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if len(e.w.sessions) != 1 || len(e.w.tokens) != 1 {
		t.Fatalf("세션 %d 토큰 %d", len(e.w.sessions), len(e.w.tokens))
	}
	if _, err := e.refresh(x.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
		t.Fatalf("X 갱신 err = %v", err)
	}
	if _, err := e.refresh(y.RefreshToken); err != nil {
		t.Fatalf("Y 갱신: %v", err)
	}
}

func TestLogout_AC06_Q79_AlwaysSucceedsForUnknownTokens(t *testing.T) {
	e := newAuEnv(t)
	e.active(t, "kimtest")
	x := e.mustLogin(t, "kimtest")

	for _, tok := range []string{"", "no-such-token"} {
		if err := e.svc.Logout(context.Background(), tok); err != nil {
			t.Fatalf("%q: %v", tok, err)
		}
	}
	if len(e.w.sessions) != 1 {
		t.Fatal("모르는 토큰이 다른 세션을 지웠다")
	}
	// 두 번 로그아웃해도 성공이다.
	for i := 0; i < 2; i++ {
		if err := e.svc.Logout(context.Background(), x.RefreshToken); err != nil {
			t.Fatalf("%d번째 로그아웃: %v", i+1, err)
		}
	}
}

func TestLogout_AC06_RotatedAndExpiredTokensStillEndTheSession(t *testing.T) {
	e := newAuEnv(t)
	e.active(t, "kimtest")
	r1 := e.mustLogin(t, "kimtest")
	if _, err := e.refresh(r1.RefreshToken); err != nil {
		t.Fatal(err)
	}
	// 회전된 토큰으로 로그아웃해도 그 세션이 지워진다.
	if err := e.svc.Logout(context.Background(), r1.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if len(e.w.sessions) != 0 || len(e.w.tokens) != 0 {
		t.Fatalf("세션 %d 토큰 %d", len(e.w.sessions), len(e.w.tokens))
	}
}

func TestLogout_NFR21_InfrastructureFailuresAreReported(t *testing.T) {
	for _, op := range []string{"Sessions.LockToken", "Sessions.Delete"} {
		t.Run("NFR-21 "+op, func(t *testing.T) {
			e := newAuEnv(t)
			e.active(t, "kimtest")
			x := e.mustLogin(t, "kimtest")
			e.w.fail[op] = errAu
			if err := e.svc.Logout(context.Background(), x.RefreshToken); !errors.Is(err, errAu) {
				t.Fatalf("err = %v", err)
			}
			if len(e.w.sessions) != 1 {
				t.Fatal("실패한 로그아웃이 세션을 지웠다")
			}
		})
	}
}
