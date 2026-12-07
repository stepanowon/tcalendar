package api

import (
	"context"
	"errors"
	"time"

	"uuid"
)

// ErrMemberNotFound는 조회한 회원이 없거나 활성이 아님을 나타낸다. 사유를 구분하지 않는다(BR-30, Q-89).
var ErrMemberNotFound = errors.New("member: not found")

// TimeZoneInfo는 회원의 시간대다. Location은 Name을 내장 tzdata로 읽은 값이며 읽지 못하면 UTC다(Q-136).
type TimeZoneInfo struct {
	Name     string
	Location *time.Location
}

// MemberName은 다른 회원에게 보이는 이름이다. 탈퇴한 회원은 Withdrawn이 true이고 DisplayName이 비어 있다(BR-07).
type MemberName struct {
	MemberID    uuid.UUID
	DisplayName string
	Withdrawn   bool
}

// ActiveMember는 정확 일치로 찾은 활성 회원이다. 이메일은 담지 않는다(BR-08).
type ActiveMember struct {
	MemberID    uuid.UUID
	LoginID     string
	DisplayName string
}

// Lookup은 다른 컨텍스트에 공개하는 회원 조회 파사드다(아키텍처 5.3·5.4절). 소비자는 자기 app에 포트를 선언하고
// adapter에서 이 인터페이스를 호출해 구현한다(DEP-03). 호출자의 트랜잭션 안에서 실행된다.
type Lookup interface {
	// TimeZoneOf는 회원의 시간대를 돌려준다. 회원이 없으면 ErrMemberNotFound다(BR-04).
	TimeZoneOf(ctx context.Context, memberID uuid.UUID) (TimeZoneInfo, error)
	// DisplayNames는 여러 회원의 표시 이름을 한 번에 돌려준다. 없는 ID는 결과에 없다.
	DisplayNames(ctx context.Context, memberIDs []uuid.UUID) (map[uuid.UUID]MemberName, error)
	// FindActiveByLoginID는 로그인 식별자가 정확히 같은 활성 회원을 찾는다. 없으면 ErrMemberNotFound다(BR-30).
	FindActiveByLoginID(ctx context.Context, loginID string) (ActiveMember, error)
	// FindActiveByEmail은 이메일(ASCII 대소문자 무시)이 같은 활성 회원을 찾는다. 없으면 ErrMemberNotFound다(BR-52).
	FindActiveByEmail(ctx context.Context, email string) (ActiveMember, error)
}
