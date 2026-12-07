package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/domain"
)

// 로그인 실패 잠금(NFR-22, Q-81, 데이터 모델 7.5절).
const (
	// LoginFailureLimit는 잠금이 걸리는 연속 실패 수다.
	LoginFailureLimit = 5
	// LoginLockDuration은 마지막 실패 뒤 잠금이 유지되는 시간이다.
	LoginLockDuration = 15 * time.Minute
)

// 인증 오류 코드(API 설계 7.1절).
const (
	codeInvalidCredentials      = "INVALID_CREDENTIALS"
	codeLoginLocked             = "LOGIN_LOCKED"
	codeEmailVerificationNeeded = "EMAIL_VERIFICATION_REQUIRED"
	codeRefreshTokenInvalid     = "REFRESH_TOKEN_INVALID"
	kindUnauthenticated         = "unauthenticated"
	kindForbidden               = "forbidden"
	kindRateLimited             = "rate_limited"
)

// AuthError는 인증 흐름의 고정 오류다. 비교 가능한 값이라 errors.Is로 판별한다.
type AuthError struct {
	code string
	kind string
	msg  string
}

// Error는 오류 설명이다.
func (e AuthError) Error() string { return e.msg }

// Code는 API 오류 코드다.
func (e AuthError) Code() string { return e.code }

// Kind는 오류 종류다.
func (e AuthError) Kind() string { return e.kind }

var (
	// ErrInvalidCredentials는 그 밖의 모든 로그인 실패다(401, 존재 여부를 구분하지 않음, NFR-22).
	ErrInvalidCredentials error = AuthError{codeInvalidCredentials, kindUnauthenticated, "invalid credentials"}
	// ErrRefreshTokenInvalid는 없거나 만료·폐기·재사용된 Refresh Token이다(401, NFR-23, NFR-25).
	ErrRefreshTokenInvalid error = AuthError{codeRefreshTokenInvalid, kindUnauthenticated, "refresh token invalid"}
)

// LoginLockedError는 로그인 식별자 잠금이다(429 LOGIN_LOCKED). After는 잠금이 풀릴 때까지 남은 시간이다.
type LoginLockedError struct{ After time.Duration }

// Error는 오류 설명이다.
func (LoginLockedError) Error() string { return "login locked" }

// Code는 API 오류 코드다.
func (LoginLockedError) Code() string { return codeLoginLocked }

// Kind는 오류 종류다.
func (LoginLockedError) Kind() string { return kindRateLimited }

// RetryAfter는 잠금이 풀릴 때까지 남은 시간이다.
func (e LoginLockedError) RetryAfter() time.Duration { return e.After }

// EmailVerificationRequiredError는 인증 대기 가입이 올바른 비밀번호로 로그인했다는 뜻이다(403, Q-107, Q-115).
// 토큰은 발급하지 않는다. Email은 그 가입에 입력한 값 그대로다.
type EmailVerificationRequiredError struct {
	LoginID string
	Email   string
}

// Error는 오류 설명이다(식별자·이메일을 담지 않는다).
func (EmailVerificationRequiredError) Error() string { return "email verification required" }

// Code는 API 오류 코드다.
func (EmailVerificationRequiredError) Code() string { return codeEmailVerificationNeeded }

// Kind는 오류 종류다.
func (EmailVerificationRequiredError) Kind() string { return kindForbidden }

// ProblemExtensions는 응답 본문의 확장 필드(loginId, email)다.
func (e EmailVerificationRequiredError) ProblemExtensions() map[string]any {
	return map[string]any{"loginId": e.LoginID, "email": e.Email}
}

// AuthPasswordVerifier는 비밀번호 검증 포트다. 구현은 platform/auth.Hasher다.
type AuthPasswordVerifier interface {
	// Verify는 일치 여부와 재해시 필요 여부를 돌려준다.
	Verify(ctx context.Context, password, encoded string) (ok, needsRehash bool, err error)
	// VerifyDummy는 없는 식별자의 처리 시간을 맞추려고 더미 해시를 검증한다(NFR-22).
	VerifyDummy(ctx context.Context, password string)
}

// passwordRehasher는 Verifier가 해시도 만들 수 있으면 로그인 때 파라미터를 올린다(데이터 모델 7.1절).
type passwordRehasher interface {
	Hash(ctx context.Context, password string) (string, error)
}

// AccessTokenIssuer는 Access Token 발급 포트다. 구현은 platform/auth.Tokens다.
type AccessTokenIssuer interface {
	IssueForSession(memberID, sessionID uuid.UUID) (token string, expiresAt time.Time, err error)
}

// AuthSecrets는 Refresh Token 값 생성과 저장용 해시 포트다. 구현은 platform/auth.NewSecret·HashSecret이다.
type AuthSecrets interface {
	SecretHasher
	// New는 새 불투명 비밀 값을 만든다(256비트).
	New() (string, error)
}

// AuthDeps는 Auth의 의존이다. NewID가 nil이면 uuid.NewV7을 쓴다.
type AuthDeps struct {
	Tx            TxRunner
	Members       Members
	LoginFailures LoginFailures
	Sessions      Sessions
	Hasher        AuthPasswordVerifier
	Tokens        AccessTokenIssuer
	Secrets       AuthSecrets
	Clock         Clock
	NewID         func() uuid.UUID
}

// Auth는 로그인·토큰 갱신·로그아웃 유스케이스다(UC-02, FR-02, FR-03, FR-07).
type Auth struct{ d AuthDeps }

// NewAuth는 인증 유스케이스를 만든다.
func NewAuth(deps AuthDeps) *Auth {
	if deps.NewID == nil {
		deps.NewID = uuid.NewV7
	}
	return &Auth{d: deps}
}

// MemberInfo는 토큰 응답에 싣는 회원 정보다(API 설계 EP-01).
type MemberInfo struct {
	ID          uuid.UUID
	LoginID     string
	Email       string
	DisplayName string
	TimeZone    string
}

// LoginResult는 로그인·갱신 결과다. RefreshToken은 쿠키로만 내보낸다(본문 금지).
type LoginResult struct {
	AccessToken string
	// ExpiresAt은 Access Token 만료 시각이다.
	ExpiresAt time.Time
	// ExpiresIn은 발급 시각부터 만료까지의 초다(900).
	ExpiresIn    int
	RefreshToken string
	Member       MemberInfo
}

func toMemberInfo(m domain.Member) MemberInfo {
	return MemberInfo{
		ID: m.ID, LoginID: m.LoginID.String(), Email: m.Email.String(),
		DisplayName: m.DisplayName.String(), TimeZone: m.TimeZone,
	}
}

// Login은 로그인 식별자와 비밀번호를 확인해 세션을 만들고 토큰을 발급한다(EP-01).
//
// 규칙
//   - 빈 loginId·password는 REQUIRED 필드 오류다(식별자 형식은 검사하지 않는다).
//   - 잠금 판정은 비밀번호 확인 전에 한다. 형식이 맞는 식별자는 있든 없든 같은 계수를 쓴다(Q-190, Q-209).
//   - 없는 식별자·탈퇴·기한 지난 가입은 더미 해시를 검증하고 실패로 센다. 모두 INVALID_CREDENTIALS다.
//   - 기한 안의 인증 대기 가입 + 올바른 비밀번호는 EmailVerificationRequiredError다(실패 계수는 0으로).
//   - 올바른 비밀번호는 계수를 지운다.
//
// 실패 기록은 오류를 돌려줘도 커밋돼야 하므로 판정 결과를 트랜잭션 밖에서 오류로 바꾼다.
func (a *Auth) Login(ctx context.Context, loginID, password string) (LoginResult, error) {
	loginID = strings.TrimSpace(loginID)
	var errs []error
	if loginID == "" {
		_, err := domain.NewLoginID("")
		errs = append(errs, err)
	}
	if password == "" {
		errs = append(errs, domain.ValidatePassword(""))
	}
	if len(errs) > 0 {
		return LoginResult{}, errors.Join(errs...)
	}

	var (
		res     LoginResult
		outcome error
	)
	err := a.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		res, outcome, err = a.login(ctx, loginID, password)
		return err
	})
	if err != nil {
		return LoginResult{}, err
	}
	if outcome != nil {
		return LoginResult{}, outcome
	}
	return res, nil
}

// login은 트랜잭션 안의 본체다. 도메인 판정 실패는 outcome으로, 인프라 오류는 err로 돌려준다(err이면 롤백).
func (a *Auth) login(ctx context.Context, rawLoginID, password string) (res LoginResult, outcome, err error) {
	now := a.d.Clock.Now()
	id, idErr := domain.NewLoginID(rawLoginID)
	formatOK := idErr == nil

	if formatOK {
		fc, err := a.d.LoginFailures.Get(ctx, id)
		switch {
		case err == nil:
			if locked, after := loginLockState(fc, now); locked {
				return LoginResult{}, LoginLockedError{After: after}, nil
			}
		case !errors.Is(err, ErrNotFound):
			return LoginResult{}, nil, fmt.Errorf("get login failure: %w", err)
		}
	}

	fail := func() (LoginResult, error, error) {
		if formatOK {
			if _, err := a.d.LoginFailures.Record(ctx, id, now); err != nil {
				return LoginResult{}, nil, fmt.Errorf("record login failure: %w", err)
			}
		}
		return LoginResult{}, ErrInvalidCredentials, nil
	}

	if !formatOK {
		a.d.Hasher.VerifyDummy(ctx, password)
		return fail()
	}
	m, err := a.d.Members.ByLoginID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		a.d.Hasher.VerifyDummy(ctx, password)
		return fail()
	}
	if err != nil {
		return LoginResult{}, nil, fmt.Errorf("get member by login id: %w", err)
	}
	// 탈퇴, 기한 지난 인증 대기 가입은 없는 식별자처럼 다룬다(BR-50, 2.11절).
	if m.Status == domain.StatusWithdrawn || m.VerificationExpired(now) || m.PasswordHash == "" {
		a.d.Hasher.VerifyDummy(ctx, password)
		return fail()
	}
	ok, needsRehash, err := a.d.Hasher.Verify(ctx, password, m.PasswordHash)
	if err != nil {
		return LoginResult{}, nil, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return fail()
	}
	if err := a.d.LoginFailures.Clear(ctx, id); err != nil {
		return LoginResult{}, nil, fmt.Errorf("clear login failure: %w", err)
	}
	if m.Status == domain.StatusPendingVerification {
		return LoginResult{}, EmailVerificationRequiredError{LoginID: m.LoginID.String(), Email: m.Email.String()}, nil
	}
	if needsRehash {
		if err := a.rehash(ctx, m, password, now); err != nil {
			return LoginResult{}, nil, err
		}
	}
	sessionID := a.d.NewID()
	if _, err := a.d.Sessions.Create(ctx, Session{ID: sessionID, MemberID: m.ID, CreatedAt: now}); err != nil {
		return LoginResult{}, nil, fmt.Errorf("create session: %w", err)
	}
	res, err = a.issueTokens(ctx, m, sessionID, now)
	return res, nil, err
}

// rehash는 저장된 해시 파라미터가 낮으면 같은 비밀번호로 다시 해시한다. 해시 기능이 없는 검증기는 건너뛴다.
func (a *Auth) rehash(ctx context.Context, m domain.Member, password string, now time.Time) error {
	h, ok := a.d.Hasher.(passwordRehasher)
	if !ok {
		return nil
	}
	hash, err := h.Hash(ctx, password)
	if err != nil {
		return fmt.Errorf("rehash password: %w", err)
	}
	if err := a.d.Members.ChangePasswordHash(ctx, m.ID, hash, now); err != nil {
		return fmt.Errorf("store rehashed password: %w", err)
	}
	return nil
}

// issueTokens는 세션의 현재 Refresh Token 행을 저장하고 Access Token을 발급한다.
func (a *Auth) issueTokens(ctx context.Context, m domain.Member, sessionID uuid.UUID, now time.Time) (LoginResult, error) {
	refresh, err := a.d.Secrets.New()
	if err != nil {
		return LoginResult{}, fmt.Errorf("new refresh token: %w", err)
	}
	if _, err := a.d.Sessions.IssueToken(ctx, sessionID, a.d.Secrets.Hash(refresh), now); err != nil {
		return LoginResult{}, fmt.Errorf("store refresh token: %w", err)
	}
	access, exp, err := a.d.Tokens.IssueForSession(m.ID, sessionID)
	if err != nil {
		return LoginResult{}, fmt.Errorf("issue access token: %w", err)
	}
	expiresIn := int(exp.Sub(now) / time.Second)
	if expiresIn < 0 {
		expiresIn = 0
	}
	return LoginResult{
		AccessToken: access, ExpiresAt: exp, ExpiresIn: expiresIn,
		RefreshToken: refresh, Member: toMemberInfo(m),
	}, nil
}

// Refresh는 Refresh Token을 회전해 새 토큰 쌍을 발급한다(EP-02, Q-78).
//
// 토큰 행을 FOR UPDATE로 잠그므로 같은 토큰의 동시 갱신은 하나만 성공한다. 이미 회전된(만료 전) 토큰이 오면
// 재사용으로 보고 그 세션 전체를 삭제한다. 삭제는 커밋돼야 하므로 판정 결과를 트랜잭션 밖에서 오류로 바꾼다.
func (a *Auth) Refresh(ctx context.Context, refreshToken string) (LoginResult, error) {
	if refreshToken == "" {
		return LoginResult{}, ErrRefreshTokenInvalid
	}
	var (
		res     LoginResult
		outcome error
	)
	err := a.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		res, outcome, err = a.refresh(ctx, refreshToken)
		return err
	})
	if err != nil {
		return LoginResult{}, err
	}
	if outcome != nil {
		return LoginResult{}, outcome
	}
	return res, nil
}

func (a *Auth) refresh(ctx context.Context, refreshToken string) (res LoginResult, outcome, err error) {
	now := a.d.Clock.Now()
	tok, err := a.d.Sessions.LockToken(ctx, a.d.Secrets.Hash(refreshToken))
	if errors.Is(err, ErrNotFound) {
		return LoginResult{}, ErrRefreshTokenInvalid, nil
	}
	if err != nil {
		return LoginResult{}, nil, fmt.Errorf("lock refresh token: %w", err)
	}
	if !now.Before(tok.ExpiresAt) {
		return LoginResult{}, ErrRefreshTokenInvalid, nil
	}
	if tok.RotatedAt != nil {
		// 재사용 감지: 세션 전체 폐기(토큰은 함께 삭제된다).
		if _, err := a.d.Sessions.Delete(ctx, tok.SessionID, tok.MemberID); err != nil {
			return LoginResult{}, nil, fmt.Errorf("delete reused session: %w", err)
		}
		return LoginResult{}, ErrRefreshTokenInvalid, nil
	}
	m, err := a.d.Members.ByID(ctx, tok.MemberID)
	if errors.Is(err, ErrNotFound) {
		return LoginResult{}, ErrRefreshTokenInvalid, nil
	}
	if err != nil {
		return LoginResult{}, nil, fmt.Errorf("get member: %w", err)
	}
	if !m.CanLogin() {
		return LoginResult{}, ErrRefreshTokenInvalid, nil
	}
	if err := a.d.Sessions.RotateToken(ctx, tok.ID, now); err != nil {
		if errors.Is(err, ErrNotUpdated) {
			return LoginResult{}, ErrRefreshTokenInvalid, nil
		}
		return LoginResult{}, nil, fmt.Errorf("rotate refresh token: %w", err)
	}
	res, err = a.issueTokens(ctx, m, tok.SessionID, now)
	return res, nil, err
}

// Logout은 Refresh Token의 세션을 삭제한다(EP-03, Q-79). 토큰이 없거나 알 수 없거나 이미 무효여도 성공이다.
func (a *Auth) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	return a.d.Tx.InTx(ctx, func(ctx context.Context) error {
		tok, err := a.d.Sessions.LockToken(ctx, a.d.Secrets.Hash(refreshToken))
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock refresh token: %w", err)
		}
		if _, err := a.d.Sessions.Delete(ctx, tok.SessionID, tok.MemberID); err != nil {
			return fmt.Errorf("delete session: %w", err)
		}
		return nil
	})
}

// loginLockState는 실패 계수가 잠금 상태인지와 풀릴 때까지 남은 시간을 돌려준다(데이터 모델 7.5절).
func loginLockState(fc FailureCount, now time.Time) (locked bool, after time.Duration) {
	until := fc.LastFailedAt.Add(LoginLockDuration)
	if fc.Count >= LoginFailureLimit && now.Before(until) {
		return true, until.Sub(now)
	}
	return false, 0
}
