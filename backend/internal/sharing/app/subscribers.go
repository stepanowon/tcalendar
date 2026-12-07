package app

import (
	"context"
	"fmt"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	scheduleapi "tcalendar/backend/internal/schedule/api"
)

// CascadeDeps는 카테고리 삭제·탈퇴의 공유 연쇄 구독자의 의존이다.
type CascadeDeps struct {
	Shares     Shares
	Requests   ShareRequests
	Categories SharerCategories
}

// Cascade는 일정·회원 컨텍스트의 이벤트를 받아 공유 관계와 요청을 정리하는 구독자 묶음이다(ADR-08, 아키텍처 5.5절, [가정] A-124).
// 구독자는 발행자의 트랜잭션 안에서 실행되므로 트랜잭션을 시작하지 않고, 오류는 그대로 돌려 호출자가 함께 되돌린다(DEP-05).
type Cascade struct{ d CascadeDeps }

// NewCascade는 구독자 묶음을 만든다.
func NewCascade(deps CascadeDeps) *Cascade { return &Cascade{d: deps} }

// OnCategoryDeleted는 삭제된 카테고리를 공유 범위에서 빼고, 범위가 빈 관계를 SCOPE_EMPTIED로 철회한다(UC-07, BR-16, BR-47).
// 발행자(카테고리 삭제)가 이미 카테고리 행을 FOR UPDATE로 잡았으므로 잠금 순서는 categories → shares → 범위 행이다(Q-186, 데이터 모델 9.2절).
// 그 카테고리를 범위에 둔 ACTIVE 관계가 없으면 아무것도 바꾸지 않는다.
func (c *Cascade) OnCategoryDeleted(ctx context.Context, e scheduleapi.CategoryDeleted) error {
	locked, err := c.d.Shares.LockActiveByScopeCategory(ctx, e.OwnerID, e.CategoryID)
	if err != nil {
		return fmt.Errorf("lock shares by scope category: %w", err)
	}
	if len(locked) == 0 {
		return nil
	}
	if _, err := c.d.Shares.RemoveCategoryFromScopes(ctx, e.OwnerID, e.CategoryID); err != nil {
		return fmt.Errorf("remove category from scopes: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(locked))
	for _, s := range locked {
		ids = append(ids, s.ID)
	}
	if _, err := c.d.Shares.RevokeWithEmptyScope(ctx, ids, e.At); err != nil {
		return fmt.Errorf("revoke shares with empty scope: %w", err)
	}
	return nil
}

// OnMemberWithdrawn은 탈퇴 회원의 공유 요청과 관계를 정리한다(UC-04, BR-07, Q-188). 호출자(탈퇴)가 회원 행을 FOR UPDATE로 잡고 있다.
// 순서는 데이터 모델 9.1절의 잠금 순서(members → share_requests → categories → shares → 범위 행)를 따른다.
//  1. 보내거나 받은 대기 요청을 CANCELED로 바꾼다(기한이 지났으면 EXPIRED).
//  2. 탈퇴 회원이 보낸 모든 요청의 메시지를 지운다(행과 상태는 남는다).
//  3. 탈퇴 회원의 카테고리를 잠근다(일정 구독자와 같은 순서, id 오름차순).
//  4. 요청자 또는 공유자인 ACTIVE 관계를 잠그고 범위 행을 지운 뒤 MEMBER_WITHDRAWN으로 철회한다.
//
// 일정 구독자가 카테고리를 지우기 전에 실행해야 철회 사유가 SCOPE_EMPTIED가 아닌 MEMBER_WITHDRAWN으로 남는다(아키텍처 5.5절).
func (c *Cascade) OnMemberWithdrawn(ctx context.Context, e memberapi.MemberWithdrawn) error {
	if _, err := c.d.Requests.CancelPendingOfMember(ctx, e.MemberID, e.At); err != nil {
		return fmt.Errorf("cancel pending requests of member: %w", err)
	}
	if _, err := c.d.Requests.EraseSentMessages(ctx, e.MemberID); err != nil {
		return fmt.Errorf("erase sent request messages: %w", err)
	}
	if _, err := c.d.Categories.LockAllOwnedForUpdate(ctx, e.MemberID); err != nil {
		return fmt.Errorf("lock member categories: %w", err)
	}
	locked, err := c.d.Shares.LockActiveOfMember(ctx, e.MemberID)
	if err != nil {
		return fmt.Errorf("lock shares of member: %w", err)
	}
	if len(locked) == 0 {
		return nil
	}
	if _, err := c.d.Shares.DeleteScopesOfMember(ctx, e.MemberID); err != nil {
		return fmt.Errorf("delete share scopes of member: %w", err)
	}
	if _, err := c.d.Shares.RevokeActiveOfMember(ctx, e.MemberID, e.At); err != nil {
		return fmt.Errorf("revoke shares of member: %w", err)
	}
	return nil
}
