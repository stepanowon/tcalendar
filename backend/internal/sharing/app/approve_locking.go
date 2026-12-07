package app

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/sharing/domain"
)

// ApprovalLockOrder는 승인 트랜잭션의 잠금 순서다. 회원 → 공유 요청 → 카테고리 → 공유 관계(Q-186, 데이터 모델 9.1절·9.2절).
// LockForApproval이 이 순서대로 포트를 부르며, 시험이 호출 순서를 이 목록과 대조한다.
var ApprovalLockOrder = []string{"members", "share_requests", "categories", "shares"}

// ApprovalPorts는 승인 잠금에 쓰는 포트 묶음이다.
type ApprovalPorts struct {
	Members    Members
	Requests   ShareRequests
	Categories SharerCategories
	Shares     Shares
}

// ApprovalLockInput은 승인 잠금의 입력이다. SharerID는 승인하는 회원(= 요청의 공유자, = 카테고리 소유자)이다.
type ApprovalLockInput struct {
	SharerID    uuid.UUID
	RequestID   uuid.UUID
	CategoryIDs []uuid.UUID
	Now         time.Time
}

// ApprovalLocked는 잠금을 모두 얻은 뒤의 상태다. 이 값으로 관계 생성 또는 범위 교체를 한다(BR-42, BR-43).
type ApprovalLocked struct {
	// Request는 잠근 대기 요청이다(PENDING, 기한 전).
	Request domain.ShareRequest
	// Scope는 검증한 공유 범위(1개 이상, 중복 제거)다(BR-37).
	Scope domain.ShareScope
	// Categories는 FOR SHARE로 잠근 카테고리다(id 순).
	Categories []Category
	// Existing은 같은 쌍의 ACTIVE 관계(FOR UPDATE)다. nil이면 새 관계를 만든다(CREATED), 있으면 범위를 교체한다(SCOPE_REPLACED).
	Existing *domain.Share
}

// LockForApproval은 공유 승인(UC-16)의 잠금과 확인을 ApprovalLockOrder 순서로 수행한다. 호출자의 트랜잭션 안에서 실행한다(DEP-05).
//
//  0. 범위 입력 검증(잠금 없음): 비었으면 SHARE_SCOPE_EMPTY(BR-37)
//  1. 요청자 회원 FOR SHARE: 활성이 아니면 요청은 이미 처리된 것이다(탈퇴가 대기 요청을 취소한다, BR-07)
//  2. 요청 행 FOR UPDATE: PENDING·기한 전 확인(BR-35, BR-36, AC-60, AC-62)
//  3. 고른 카테고리 FOR SHARE(id 순): 소유·존재 확인, 부족하면 SHARE_CATEGORY_UNAVAILABLE(BR-37, AC-60)
//  4. 같은 쌍 ACTIVE 관계 FOR UPDATE
//
// 요청자 ID를 알아야 회원 행을 잠글 수 있어 요청을 잠금 없이 먼저 읽는다(요청자는 바뀌지 않는 값이다).
// 요청이 없거나 내 것이 아니면 ErrNotFound다.
func LockForApproval(ctx context.Context, p ApprovalPorts, in ApprovalLockInput) (ApprovalLocked, error) {
	scope, err := domain.NewShareScope(in.CategoryIDs)
	if err != nil {
		return ApprovalLocked{}, err
	}

	peek, err := p.Requests.ReceivedByID(ctx, in.SharerID, in.RequestID)
	if err != nil {
		return ApprovalLocked{}, fmt.Errorf("approval: read request: %w", err)
	}

	// 1. members
	if err := p.Members.LockActiveShared(ctx, peek.RequesterID); err != nil {
		if errors.Is(err, ErrMemberNotFound) {
			return ApprovalLocked{}, fmt.Errorf("approval: requester inactive: %w", domain.ErrShareRequestNotPending)
		}
		return ApprovalLocked{}, fmt.Errorf("approval: lock requester: %w", err)
	}

	// 2. share_requests
	req, err := p.Requests.LockReceivedForUpdate(ctx, in.SharerID, in.RequestID)
	if err != nil {
		return ApprovalLocked{}, fmt.Errorf("approval: lock request: %w", err)
	}
	if req.Status != domain.ShareRequestPending {
		return ApprovalLocked{}, domain.ErrShareRequestNotPending
	}
	if req.IsExpired(in.Now) {
		return ApprovalLocked{}, domain.ErrShareRequestExpired
	}

	// 3. categories
	cats, err := p.Categories.LockSharedOwned(ctx, in.SharerID, scope.IDs())
	if err != nil {
		return ApprovalLocked{}, fmt.Errorf("approval: lock categories: %w", err)
	}
	if missing := UnavailableOf(scope.IDs(), cats); len(missing) > 0 {
		return ApprovalLocked{}, NewCategoryUnavailableError(missing)
	}

	// 4. shares
	locked := ApprovalLocked{Request: req, Scope: scope, Categories: cats}
	existing, err := p.Shares.LockActiveOfPair(ctx, req.RequesterID, req.SharerID)
	switch {
	case err == nil:
		locked.Existing = &existing
	case errors.Is(err, ErrNotFound):
	default:
		return ApprovalLocked{}, fmt.Errorf("approval: lock share: %w", err)
	}
	return locked, nil
}
