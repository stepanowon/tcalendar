package app

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/domain"
)

// 비밀번호 변경 요청 필드 이름(API 설계 EP-22).
const (
	fieldCurrentPassword = "currentPassword"
	fieldNewPassword     = "newPassword"
)

// MeView는 내 정보 응답에 쓰는 값이다(EP-20, EP-21). 이메일은 현재 인증된 주소뿐이고 변경 대기 정보는 없다(BR-54, Q-108).
type MeView = MemberInfo

// TimeZoneOption은 지원 시간대 선택지 하나의 IANA 대표 이름이다(EP-25).
type TimeZoneOption string

// ProfileUpdate는 EP-21 요청이다. nil인 필드는 바꾸지 않는다.
type ProfileUpdate struct {
	DisplayName *string
	TimeZone    *string
}

// TimeZoneEvents는 시간대 변경 이벤트 발행 포트다. 같은 트랜잭션에서 동기로 실행된다(ADR-08, BR-06).
// 조립 루트가 member/api.MemberTimeZoneChanged로 바꿔 발행한다(DEP-02).
type TimeZoneEvents interface {
	// MemberTimeZoneChanged는 회원 시간대 변경됨 이벤트를 발행한다. old와 new는 IANA 이름이다.
	MemberTimeZoneChanged(ctx context.Context, memberID uuid.UUID, old, new string, at time.Time) error
}

// SessionRotator는 세션의 현재 Refresh Token을 회전 표시하는 포트다. 구현은 postgres.SessionRepository다.
// 비밀번호 변경 경로(EP-22)에는 Refresh Token 쿠키가 오지 않아 토큰 해시 없이 세션으로 찾는다.
type SessionRotator interface {
	// RotateCurrent는 회원의 세션에 있는 현재 토큰을 회전 표시한다. 세션이 없거나 현재 토큰이 없으면 false다.
	RotateCurrent(ctx context.Context, sessionID, memberID uuid.UUID, now time.Time) (bool, error)
}

// ProfileDeps는 Profile의 의존이다. NewID가 nil이면 uuid.NewV7을 쓴다.
type ProfileDeps struct {
	Tx       TxRunner
	Members  Members
	Sessions Sessions
	Rotator  SessionRotator
	Recheck  *Recheck
	Hasher   PasswordHasher
	Tokens   AccessTokenIssuer
	Secrets  AuthSecrets
	Events   TimeZoneEvents
	Clock    Clock
	NewID    func() uuid.UUID
}

// Profile은 내 정보 조회·수정과 비밀번호 변경 유스케이스다(UC-03, FR-04, FR-05, FR-28).
type Profile struct{ d ProfileDeps }

// NewProfile은 내 정보 유스케이스를 만든다.
func NewProfile(deps ProfileDeps) *Profile {
	if deps.NewID == nil {
		deps.NewID = uuid.NewV7
	}
	return &Profile{d: deps}
}

// Me는 회원 본인의 정보를 돌려준다(EP-20). 다른 회원을 조회하는 경로는 없다(AC-07).
func (p *Profile) Me(ctx context.Context, memberID uuid.UUID) (MeView, error) {
	var view MeView
	err := p.d.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := p.d.Members.ByID(ctx, memberID)
		if err != nil {
			return fmt.Errorf("get member: %w", err)
		}
		view = toMemberInfo(m)
		return nil
	})
	if err != nil {
		return MeView{}, err
	}
	return view, nil
}

// Update는 표시 이름과 시간대를 바꾼다(EP-21, BR-03, BR-06). 보낸 필드만 바꾸고, 둘 다 틀리면 두 필드 오류를 함께 돌려준다.
//
// 시간대는 가입과 달리 지원하지 않는 값을 UTC로 바꾸지 않고 TIME_ZONE_UNSUPPORTED로 거부한다(Q-83, Q-136).
// 받은 이름 그대로 저장한다(정규화하지 않음). 이름이 실제로 바뀌면 같은 트랜잭션에서 MemberTimeZoneChanged를 발행한다.
func (p *Profile) Update(ctx context.Context, memberID uuid.UUID, in ProfileUpdate) (MeView, error) {
	var (
		errs []error
		name domain.DisplayName
	)
	if in.DisplayName != nil {
		n, err := domain.NewDisplayName(*in.DisplayName)
		if err != nil {
			errs = append(errs, err)
		}
		name = n
	}
	if in.TimeZone != nil {
		if err := domain.ValidateTimeZone(*in.TimeZone); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return MeView{}, errors.Join(errs...)
	}

	var view MeView
	err := p.d.Tx.InTx(ctx, func(ctx context.Context) error {
		now := p.d.Clock.Now()
		m, err := p.d.Members.Lock(ctx, memberID)
		if err != nil {
			return fmt.Errorf("lock member: %w", err)
		}
		if in.DisplayName != nil && name != m.DisplayName {
			if err := m.ChangeDisplayName(name); err != nil {
				return fmt.Errorf("change display name: %w", err)
			}
			if err := p.d.Members.ChangeDisplayName(ctx, m.ID, name, now); err != nil {
				return fmt.Errorf("store display name: %w", err)
			}
		}
		if in.TimeZone != nil && *in.TimeZone != m.TimeZone {
			old, err := m.ChangeTimeZone(*in.TimeZone)
			if err != nil {
				return fmt.Errorf("change time zone: %w", err)
			}
			if err := p.d.Members.ChangeTimeZone(ctx, m.ID, m.TimeZone, now); err != nil {
				return fmt.Errorf("store time zone: %w", err)
			}
			if err := p.d.Events.MemberTimeZoneChanged(ctx, m.ID, old, m.TimeZone, now); err != nil {
				return fmt.Errorf("publish time zone changed: %w", err)
			}
		}
		view = toMemberInfo(m)
		return nil
	})
	if err != nil {
		return MeView{}, err
	}
	return view, nil
}

// TimeZones는 지원 시간대 선택지를 이름순으로 돌려준다(EP-25, Q-211). 목록은 빌드 때 tzdata에서 만든 대표 이름이다.
func (p *Profile) TimeZones() []TimeZoneOption {
	names := domain.SupportedTimeZones()
	out := make([]TimeZoneOption, len(names))
	for i, n := range names {
		out[i] = TimeZoneOption(n)
	}
	return out
}

// ChangePassword는 비밀번호를 바꾸고 다른 세션을 모두 폐기하며 현재 세션에 새 토큰을 발급한다(EP-22, BR-03, Q-79).
// sessionID는 Access Token의 sid다. 없거나(Nil) 이미 사라진 세션이면 새 세션을 만들어 현재 기기가 계속 쓰게 한다.
//
// 판정 순서(API 설계 EP-22): 빈 값(REQUIRED) → 재확인 잠금(429) → 현재 비밀번호 틀림(403, 실패 수 +1) →
// 새 비밀번호 정책(422, 현재 비밀번호는 맞았으므로 실패 수는 0). 재확인 결과는 오류여도 커밋돼야 하므로 판정 결과를
// 트랜잭션 밖에서 오류로 바꾼다. 새 비밀번호 해시는 회원 행을 잠근 트랜잭션 안에서 만든다.
func (p *Profile) ChangePassword(ctx context.Context, memberID, sessionID uuid.UUID, current, next string) (LoginResult, error) {
	var errs []error
	if current == "" {
		errs = append(errs, renameField(domain.ValidatePassword(""), fieldCurrentPassword))
	}
	if next == "" {
		errs = append(errs, renameField(domain.ValidatePassword(""), fieldNewPassword))
	}
	if len(errs) > 0 {
		return LoginResult{}, errors.Join(errs...)
	}

	var (
		res     LoginResult
		outcome error
	)
	err := p.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		res, outcome, err = p.changePassword(ctx, memberID, sessionID, current, next)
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

func (p *Profile) changePassword(ctx context.Context, memberID, sessionID uuid.UUID, current, next string) (res LoginResult, outcome, err error) {
	now := p.d.Clock.Now()
	m, err := p.d.Members.Lock(ctx, memberID)
	if err != nil {
		return LoginResult{}, nil, fmt.Errorf("lock member: %w", err)
	}
	if !m.CanLogin() {
		return LoginResult{}, nil, fmt.Errorf("change password: %w", domain.ErrInvalidTransition)
	}
	if outcome, err := p.d.Recheck.Check(ctx, m, current); err != nil || outcome != nil {
		return LoginResult{}, outcome, err
	}
	if err := domain.ValidatePasswordFor(next, m.LoginID); err != nil {
		return LoginResult{}, renameField(err, fieldNewPassword), nil
	}
	hash, err := p.d.Hasher.Hash(ctx, next)
	if err != nil {
		return LoginResult{}, nil, fmt.Errorf("hash password: %w", err)
	}
	if err := m.ChangePasswordHash(hash); err != nil {
		return LoginResult{}, nil, fmt.Errorf("change password hash: %w", err)
	}
	if err := p.d.Members.ChangePasswordHash(ctx, m.ID, hash, now); err != nil {
		return LoginResult{}, nil, fmt.Errorf("store password hash: %w", err)
	}
	if _, err := p.d.Sessions.DeleteOthers(ctx, m.ID, sessionID); err != nil {
		return LoginResult{}, nil, fmt.Errorf("delete other sessions: %w", err)
	}
	rotated := false
	if sessionID != uuid.Nil() {
		rotated, err = p.d.Rotator.RotateCurrent(ctx, sessionID, m.ID, now)
		if err != nil {
			return LoginResult{}, nil, fmt.Errorf("rotate current token: %w", err)
		}
	}
	if !rotated {
		sessionID = p.d.NewID()
		if _, err := p.d.Sessions.Create(ctx, Session{ID: sessionID, MemberID: m.ID, CreatedAt: now}); err != nil {
			return LoginResult{}, nil, fmt.Errorf("create session: %w", err)
		}
	}
	res, err = p.issueTokens(ctx, m, sessionID, now)
	return res, nil, err
}

// issueTokens는 세션의 새 현재 Refresh Token 행을 저장하고 Access Token을 발급한다(Auth.issueTokens와 같다).
func (p *Profile) issueTokens(ctx context.Context, m domain.Member, sessionID uuid.UUID, now time.Time) (LoginResult, error) {
	refresh, err := p.d.Secrets.New()
	if err != nil {
		return LoginResult{}, fmt.Errorf("new refresh token: %w", err)
	}
	if _, err := p.d.Sessions.IssueToken(ctx, sessionID, p.d.Secrets.Hash(refresh), now); err != nil {
		return LoginResult{}, fmt.Errorf("store refresh token: %w", err)
	}
	access, exp, err := p.d.Tokens.IssueForSession(m.ID, sessionID)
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

// renamedFieldError는 도메인 필드 오류를 다른 요청 필드 이름으로 내보낸다. 도메인 검증은 password 필드로 판정하지만
// EP-22의 입력 필드는 currentPassword·newPassword다.
type renamedFieldError struct {
	inner domain.FieldError
	field string
}

func (e renamedFieldError) Error() string { return "invalid " + e.field + ": " + e.inner.Code() }
func (e renamedFieldError) Unwrap() error { return e.inner }

// Code는 필드 오류 코드다.
func (e renamedFieldError) Code() string { return e.inner.Code() }

// Kind는 항상 validation이다.
func (e renamedFieldError) Kind() string { return e.inner.Kind() }

// Field는 바꾼 요청 필드 이름이다.
func (e renamedFieldError) Field() string { return e.field }

// Params는 오류 부가 정보다.
func (e renamedFieldError) Params() map[string]any { return e.inner.Params() }

// renameField는 err 안의 도메인 필드 오류를 field 이름으로 바꾼다. 필드 오류가 아니면 그대로 돌려준다.
func renameField(err error, field string) error {
	var fe domain.FieldError
	if errors.As(err, &fe) {
		return renamedFieldError{inner: fe, field: field}
	}
	return err
}
