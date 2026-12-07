package api

import (
	"time"

	"uuid"
)

// MemberActivated는 회원이 활성화됐다는 이벤트다. 일정 컨텍스트가 '기본' 카테고리를 만든다(BR-10).
type MemberActivated struct {
	MemberID uuid.UUID
	At       time.Time
}

// MemberWithdrawn은 회원이 탈퇴했다는 이벤트다. 일정·공유 컨텍스트가 정리한다(BR-07).
type MemberWithdrawn struct {
	MemberID uuid.UUID
	At       time.Time
}

// MemberTimeZoneChanged는 회원 시간대가 바뀌었다는 이벤트다. Old와 New는 IANA 이름이다(BR-06).
type MemberTimeZoneChanged struct {
	MemberID uuid.UUID
	Old, New string
	At       time.Time
}
