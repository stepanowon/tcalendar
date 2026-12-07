package domain

import "time"

// LinkPurpose는 링크의 용도다(도메인 4.4절, Q-271). 문자열은 DB와 API가 같다(CODE-04).
type LinkPurpose string

// 링크 용도 값.
const (
	// LinkSignupVerification은 가입 인증 링크다(BR-09).
	LinkSignupVerification LinkPurpose = "SIGNUP_VERIFICATION"
	// LinkEmailChange는 이메일 변경 인증 링크다(BR-51).
	LinkEmailChange LinkPurpose = "EMAIL_CHANGE"
	// LinkPasswordReset은 비밀번호 재설정 링크다(BR-53).
	LinkPasswordReset LinkPurpose = "PASSWORD_RESET"
)

// 링크 유효 시간(BR-09, BR-51, BR-53).
const (
	VerificationLinkTTL  = 24 * time.Hour
	PasswordResetLinkTTL = 30 * time.Minute
)

// Valid는 정의된 용도인지 알려 준다.
func (p LinkPurpose) Valid() bool {
	return p == LinkSignupVerification || p == LinkEmailChange || p == LinkPasswordReset
}

// TTL은 용도별 유효 시간이다. 모르는 용도는 0이다.
func (p LinkPurpose) TTL() time.Duration {
	switch p {
	case LinkSignupVerification, LinkEmailChange:
		return VerificationLinkTTL
	case LinkPasswordReset:
		return PasswordResetLinkTTL
	}
	return 0
}

// Link는 인증·재설정 링크 레코드의 규칙이다. 링크 값 자체(토큰)는 도메인이 모른다.
// 만료 경계는 현재 ≥ 발급 + 유효 시간이면 만료다(Q-90).
type Link struct {
	Purpose      LinkPurpose
	TargetEmail  Email // EMAIL_CHANGE의 새 주소. 그 밖은 영값
	IssuedAt     time.Time
	ExpiresAt    time.Time
	UsedAt       *time.Time
	SupersededAt *time.Time
}

// NewLink는 용도에 맞는 만료 시각의 링크를 발급한다. 모르는 용도는 오류다.
func NewLink(purpose LinkPurpose, target Email, issuedAt time.Time) (Link, error) {
	if !purpose.Valid() {
		return Link{}, ErrInvalidTransition
	}
	return Link{Purpose: purpose, TargetEmail: target, IssuedAt: issuedAt, ExpiresAt: issuedAt.Add(purpose.TTL())}, nil
}

// Check는 now에 링크를 쓸 수 있는지 검사한다. 만료·사용됨·대체됨은 모두 LINK_INVALID이고 사유를 구분하지 않는다.
func (l Link) Check(now time.Time) error {
	if l.UsedAt != nil || l.SupersededAt != nil || !now.Before(l.ExpiresAt) {
		return ErrLinkInvalid
	}
	return nil
}

// Use는 링크를 검사하고 사용 처리한 사본을 돌려준다(1회용).
func (l Link) Use(now time.Time) (Link, error) {
	if err := l.Check(now); err != nil {
		return l, err
	}
	l.UsedAt = &now
	return l, nil
}

// Supersede는 새 요청으로 링크를 무효로 한 사본을 돌려준다. 이미 사용·대체된 링크는 그대로 둔다.
func (l Link) Supersede(now time.Time) Link {
	if l.UsedAt == nil && l.SupersededAt == nil {
		l.SupersededAt = &now
	}
	return l
}
