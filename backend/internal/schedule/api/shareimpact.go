package api

import "uuid"

// MemberRef는 다른 회원 표시용 값이다. 이메일·회원 ID는 담지 않는다(BR-08). 탈퇴 회원이면 DisplayName이 nil이다.
type MemberRef struct {
	DisplayName *string
	LoginID     *string
	Withdrawn   bool
}

// CategoryRef는 카테고리 참조다. Initial은 내 카테고리만 값이 있다(BR-17).
type CategoryRef struct {
	ID      uuid.UUID
	Name    string
	Initial string
}

// CategoryShareImpact는 카테고리를 범위에 둔 ACTIVE 공유 한 건의 삭제 영향이다(EP-33, BR-16, BR-47).
// Result는 SCOPE_REDUCED 또는 REVOKED이며, REVOKED이면 RemainingScope가 비어 있다.
type CategoryShareImpact struct {
	ShareID        uuid.UUID
	Requester      MemberRef
	Result         string
	RemainingScope []CategoryRef
}

// ShareImpact는 카테고리 삭제가 공유에 미치는 영향이다(EP-33). 공유 컨텍스트가 계산해 일정 컨텍스트에 넘기는 경계 타입이다(DEP-03).
type ShareImpact struct {
	ShareImpacts              []CategoryShareImpact
	DefaultCategorySharedWith []MemberRef
}
