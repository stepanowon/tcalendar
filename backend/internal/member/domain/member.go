package domain

import (
	"time"

	"uuid"
)

// MemberStatus는 회원 상태다(도메인 4.4절, 6.4절). 문자열은 DB와 API가 같다(CODE-04).
type MemberStatus string

// 회원 상태 값.
const (
	// StatusPendingVerification은 가입 인증 전이다. 로그인할 수 없다(BR-09).
	StatusPendingVerification MemberStatus = "PENDING_VERIFICATION"
	// StatusActive는 인증을 마친 회원이다.
	StatusActive MemberStatus = "ACTIVE"
	// StatusWithdrawn은 탈퇴한 회원이다. 로그인 식별자만 남는다(BR-07).
	StatusWithdrawn MemberStatus = "WITHDRAWN"
)

// UnverifiedRegistrationTTL은 가입 시각부터 미인증 가입을 삭제하기까지의 기간이다(BR-50).
const UnverifiedRegistrationTTL = 7 * 24 * time.Hour

// Member는 회원 애그리거트 루트다. 탈퇴하면 LoginID와 ID, 상태, 탈퇴 시각만 남고 나머지는 비운다(BR-07).
type Member struct {
	ID           uuid.UUID
	LoginID      LoginID
	Email        Email
	DisplayName  DisplayName
	PasswordHash string
	TimeZone     string
	Status       MemberStatus
	RegisteredAt time.Time
	ActivatedAt  time.Time // ACTIVE일 때만 값
	WithdrawnAt  time.Time // WITHDRAWN일 때만 값
}

// NewPendingMember는 검증된 가입 입력으로 인증 대기 회원을 만든다. id는 호출자가 uuid.NewV7으로 만든다.
func NewPendingMember(id uuid.UUID, s SignUp, passwordHash string, now time.Time) Member {
	return Member{
		ID: id, LoginID: s.LoginID, Email: s.Email, DisplayName: s.DisplayName,
		PasswordHash: passwordHash, TimeZone: s.TimeZone,
		Status: StatusPendingVerification, RegisteredAt: now,
	}
}

// CanLogin은 로그인할 수 있는 상태(활성)인지 알려 준다(BR-01, BR-09).
func (m Member) CanLogin() bool { return m.Status == StatusActive }

// VerificationExpired는 미인증 가입의 삭제 기한이 지났는지 알려 준다(BR-50, 현재 ≥ 가입 + 7일, Q-90).
func (m Member) VerificationExpired(now time.Time) bool {
	return m.Status == StatusPendingVerification && !now.Before(m.RegisteredAt.Add(UnverifiedRegistrationTTL))
}

// Activate는 인증 대기 회원을 활성으로 바꾼다. 이미 활성이면 ErrAlreadyVerified다.
// 링크 검증과 이메일 유일성 확인은 호출자의 몫이다(BR-08).
func (m *Member) Activate(now time.Time) error {
	switch m.Status {
	case StatusPendingVerification:
		m.Status = StatusActive
		m.ActivatedAt = now
		return nil
	case StatusActive:
		return ErrAlreadyVerified
	default:
		return ErrInvalidTransition
	}
}

// Withdraw는 활성 회원을 탈퇴시키고 로그인 식별자 외 정보를 지운다(BR-07).
func (m *Member) Withdraw(now time.Time) error {
	if m.Status != StatusActive {
		return ErrInvalidTransition
	}
	*m = Member{ID: m.ID, LoginID: m.LoginID, Status: StatusWithdrawn, WithdrawnAt: now}
	return nil
}

// ChangeDisplayName은 활성 회원의 표시 이름을 바꾼다(BR-03).
func (m *Member) ChangeDisplayName(name DisplayName) error {
	if m.Status != StatusActive {
		return ErrInvalidTransition
	}
	m.DisplayName = name
	return nil
}

// ChangeTimeZone은 활성 회원의 시간대를 바꾸고 이전 이름을 돌려준다(BR-06). 지원하지 않는 이름은 필드 오류다.
func (m *Member) ChangeTimeZone(name string) (old string, err error) {
	if m.Status != StatusActive {
		return "", ErrInvalidTransition
	}
	if err := ValidateTimeZone(name); err != nil {
		return "", err
	}
	old, m.TimeZone = m.TimeZone, name
	return old, nil
}

// ChangePasswordHash는 활성 회원의 비밀번호 해시를 바꾼다(BR-03, BR-53).
func (m *Member) ChangePasswordHash(hash string) error {
	if m.Status != StatusActive {
		return ErrInvalidTransition
	}
	m.PasswordHash = hash
	return nil
}

// ChangeEmail은 새 주소 인증을 마친 활성 회원의 이메일을 바꾼다(BR-51).
func (m *Member) ChangeEmail(email Email) error {
	if m.Status != StatusActive {
		return ErrInvalidTransition
	}
	m.Email = email
	return nil
}
