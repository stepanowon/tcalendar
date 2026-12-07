package domain

import (
	"bytes"
	"slices"
	"time"
	"uuid"
)

// ShareStatus는 공유 관계 상태다(도메인 정의서 4.4절, 6.2절).
type ShareStatus string

// 공유 관계 상태 값. REVOKED는 되돌릴 수 없는 종료 상태다(BR-42).
const (
	ShareActive  ShareStatus = "ACTIVE"
	ShareRevoked ShareStatus = "REVOKED"
)

// RevokeReason은 공유 철회 사유다(도메인 정의서 4.4절, Q-270).
type RevokeReason string

// 철회 사유 값.
const (
	RevokeSharerCanceled    RevokeReason = "SHARER_CANCELED"
	RevokeRequesterReleased RevokeReason = "REQUESTER_RELEASED"
	RevokeScopeEmptied      RevokeReason = "SCOPE_EMPTIED"
	RevokeMemberWithdrawn   RevokeReason = "MEMBER_WITHDRAWN"
)

// ShareScope는 공유자 카테고리 ID 집합이다. 값 타입처럼 쓰며 메서드는 새 값을 돌려준다.
// 승인 시에는 1개 이상이어야 하고(BR-37), 철회 판단을 위해 비어 있을 수 있다(Without, BR-47).
type ShareScope struct{ ids []uuid.UUID }

// NewShareScope는 중복을 제거한 정렬된 집합을 만든다. 비어 있으면 SHARE_SCOPE_EMPTY 필드 오류다(BR-37).
func NewShareScope(ids []uuid.UUID) (ShareScope, error) {
	s := ShareScope{ids: normalize(ids)}
	if len(s.ids) == 0 {
		return ShareScope{}, NewFieldError(FieldCategoryIDs, CodeShareScopeEmpty, nil)
	}
	return s, nil
}

func normalize(ids []uuid.UUID) []uuid.UUID {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return slices.Compact(out)
}

// IDs는 정렬된 카테고리 ID의 복사본이다.
func (s ShareScope) IDs() []uuid.UUID { return slices.Clone(s.ids) }

// Len은 카테고리 수다.
func (s ShareScope) Len() int { return len(s.ids) }

// IsEmpty는 범위가 비었는지 알려 준다.
func (s ShareScope) IsEmpty() bool { return len(s.ids) == 0 }

// Contains는 카테고리가 범위에 있는지 알려 준다.
func (s ShareScope) Contains(id uuid.UUID) bool { return slices.Contains(s.ids, id) }

// Without은 카테고리를 뺀 새 범위다. 비어도 된다.
func (s ShareScope) Without(id uuid.UUID) ShareScope {
	out := make([]uuid.UUID, 0, len(s.ids))
	for _, v := range s.ids {
		if v != id {
			out = append(out, v)
		}
	}
	return ShareScope{ids: out}
}

// Share는 공유 관계 애그리거트다. 쌍당 ACTIVE 1개(BR-42)는 저장소 제약이 보장한다.
type Share struct {
	ID          uuid.UUID
	RequesterID uuid.UUID
	SharerID    uuid.UUID
	Status      ShareStatus
	Scope       ShareScope
	StartedAt   time.Time
	// RevokedAt과 RevokeReason은 REVOKED일 때만 값이 있다.
	RevokedAt    *time.Time
	RevokeReason *RevokeReason
	UpdatedAt    time.Time
}

// NewShare는 ACTIVE 공유 관계를 만든다. 범위는 1개 이상이어야 한다(BR-37, BR-42).
func NewShare(id, requester, sharer uuid.UUID, scope ShareScope, now time.Time) (Share, error) {
	if requester == sharer {
		return Share{}, ErrSelfShareRequest
	}
	if scope.IsEmpty() {
		return Share{}, NewFieldError(FieldCategoryIDs, CodeShareScopeEmpty, nil)
	}
	return Share{
		ID:          id,
		RequesterID: requester,
		SharerID:    sharer,
		Status:      ShareActive,
		Scope:       scope,
		StartedAt:   now,
		UpdatedAt:   now,
	}, nil
}

// ReplaceScope는 범위를 새 집합으로 바꾼다. 합집합이 아니다(BR-43, AC-58).
func (s *Share) ReplaceScope(newScope ShareScope, now time.Time) error {
	if s.Status == ShareRevoked {
		return ErrShareAlreadyRevoked
	}
	if newScope.IsEmpty() {
		return NewFieldError(FieldCategoryIDs, CodeShareScopeEmpty, nil)
	}
	s.Scope = newScope
	s.UpdatedAt = now
	return nil
}

// RemoveCategory는 삭제된 카테고리를 범위에서 뺀다. 범위가 비면 SCOPE_EMPTIED로 철회하고 true를 돌려준다(BR-16, BR-47).
// 이미 철회된 관계나 범위에 없는 카테고리는 아무것도 바꾸지 않고 false다.
func (s *Share) RemoveCategory(id uuid.UUID, now time.Time) (revoked bool) {
	if s.Status == ShareRevoked || !s.Scope.Contains(id) {
		return false
	}
	s.Scope = s.Scope.Without(id)
	s.UpdatedAt = now
	if !s.Scope.IsEmpty() {
		return false
	}
	return s.Revoke(RevokeScopeEmptied, now) == nil
}

// Revoke는 공유를 철회한다. 되돌릴 수 없고 기록은 남는다(BR-42, BR-44~BR-47).
// 철회하면 공유 범위 행은 없어지므로(데이터 모델 3.12절) 범위를 비운다.
func (s *Share) Revoke(reason RevokeReason, now time.Time) error {
	if s.Status == ShareRevoked {
		return ErrShareAlreadyRevoked
	}
	at := now
	r := reason
	s.Status = ShareRevoked
	s.RevokedAt = &at
	s.RevokeReason = &r
	s.Scope = ShareScope{}
	s.UpdatedAt = now
	return nil
}
