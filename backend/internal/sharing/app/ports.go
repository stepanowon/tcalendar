package app

import (
	"context"
	"time"
	"uuid"

	"tcalendar/backend/internal/sharing/domain"
)

// 포트 공통 규칙(DEP-02, DEP-03, DEP-05).
//   - 모든 메서드는 ctx의 트랜잭션에서 실행한다. 트랜잭션은 유스케이스 서비스가 시작한다(DEP-05).
//   - 업무 시각은 인자로 받는다(Q-185). 저장소는 시계를 읽지 않는다.
//   - 제약 위반은 감싼 pgx 오류로 올라가며, 트랜잭션 경계(db.TxManager.InTx)가 등록된 표로 도메인 오류로 바꾼다(CODE-06).
//   - 잠금 순서는 members → share_requests → categories → shares → share_scope_categories이고 같은 종류는 id 오름차순이다
//     (Q-186, 데이터 모델 9.1절). 유스케이스는 이 순서대로 포트를 부른다(LockForApproval이 승인의 순서를 보여 준다).

// ListLimit는 목록 한 쪽의 건수다. 저장소는 다음 쪽 유무를 알 수 있게 1건을 더 읽는다(100건 + 1, Q-205).
const ListLimit = 100

// SentRequest는 보낸 요청 목록의 한 행이다. DisplayStatus는 기한 지난 PENDING을 EXPIRED로 보인 상태다(Q-90).
type SentRequest struct {
	domain.ShareRequest
	DisplayStatus domain.ShareRequestStatus
}

// SentCursor는 보낸 요청 목록 앞 쪽 마지막 행의 정렬 키다(요청 시각 내림차순, id 내림차순).
type SentCursor struct {
	RequestedAt time.Time
	ID          uuid.UUID
}

// ReceivedCursor는 받은 대기 요청 목록 앞 쪽 마지막 행의 정렬 키다(기한 오름차순, id 오름차순).
type ReceivedCursor struct {
	ExpiresAt time.Time
	ID        uuid.UUID
}

// ShareRequests는 공유 요청 저장소 포트다. 요청자 탈퇴로 메시지가 지워진 요청은 Message가 빈 값이다(BR-07, Q-188).
type ShareRequests interface {
	// ExpireOverdueOfPair는 같은 방향 쌍의 기한 지난 대기 요청을 EXPIRED로 바꾼다(처리 시각 = 기한). 생성 직전에 쓴다(BR-33, EP-61).
	ExpireOverdueOfPair(ctx context.Context, requesterID, sharerID uuid.UUID, now time.Time) (int64, error)
	// Create는 대기 요청을 저장하고 저장된 값을 돌려준다. 같은 쌍 대기 요청이 있으면 SHARE_REQUEST_ALREADY_PENDING이다(BR-33).
	Create(ctx context.Context, r domain.ShareRequest) (domain.ShareRequest, error)
	// SentByID는 요청자 조건 단건 조회다. 없거나 남의 것이면 ErrNotFound다.
	SentByID(ctx context.Context, requesterID, id uuid.UUID) (domain.ShareRequest, error)
	// ReceivedByID는 공유자 조건 단건 조회다. 없거나 내가 공유자가 아니면 ErrNotFound다.
	ReceivedByID(ctx context.Context, sharerID, id uuid.UUID) (domain.ShareRequest, error)
	// LockReceivedForUpdate는 공유자 조건으로 요청 행에 FOR UPDATE를 건다. 상태·기한은 반환 값으로 호출자가 확인한다.
	LockReceivedForUpdate(ctx context.Context, sharerID, id uuid.UUID) (domain.ShareRequest, error)
	// MarkApproved는 PENDING·기한 전인 요청을 APPROVED로 바꾼다. 바뀐 행이 없으면 ErrNotChanged다(AC-60, AC-62).
	MarkApproved(ctx context.Context, sharerID, id uuid.UUID, now time.Time) error
	// MarkRejected는 PENDING·기한 전인 요청을 REJECTED로 바꾼다. 바뀐 행이 없으면 ErrNotChanged다.
	MarkRejected(ctx context.Context, sharerID, id uuid.UUID, now time.Time) error
	// Cancel은 요청자의 PENDING·기한 전 요청을 CANCELED로 바꾸고 바뀐 요청을 돌려준다. 바뀐 행이 없으면 ErrNotChanged다.
	Cancel(ctx context.Context, requesterID, id uuid.UUID, now time.Time) (domain.ShareRequest, error)
	// Expire는 기한이 지난 대기 요청 1건을 EXPIRED로 바꾼다. 바뀌었으면 true다(기한 전이거나 처리됨이면 false).
	Expire(ctx context.Context, id uuid.UUID, now time.Time) (bool, error)
	// ExpireOverdue는 기한 지난 모든 대기 요청을 id 순으로 잠그고 EXPIRED로 바꾼다(만료 작업, UC-18).
	ExpireOverdue(ctx context.Context, now time.Time) (int64, error)
	// ListSent는 보낸 요청을 요청 시각 최신순으로 읽는다. cursor가 nil이면 첫 쪽이다. 최대 ListLimit+1건이다.
	ListSent(ctx context.Context, requesterID uuid.UUID, cursor *SentCursor, now time.Time) ([]SentRequest, error)
	// ListReceivedPending은 받은 기한 전 대기 요청을 만료가 가까운 순으로 읽는다. 최대 ListLimit+1건이다.
	ListReceivedPending(ctx context.Context, sharerID uuid.UUID, cursor *ReceivedCursor, now time.Time) ([]domain.ShareRequest, error)
	// CountReceivedPending은 받은 기한 전 대기 요청 수다.
	CountReceivedPending(ctx context.Context, sharerID uuid.UUID, now time.Time) (int, error)
	// CancelPendingOfMember는 탈퇴 회원이 보내거나 받은 대기 요청을 CANCELED(기한 지났으면 EXPIRED)로 바꾼다(UC-04, BR-07).
	CancelPendingOfMember(ctx context.Context, memberID uuid.UUID, now time.Time) (int64, error)
	// EraseSentMessages는 탈퇴 회원이 보낸 모든 요청의 메시지를 지운다. CancelPendingOfMember 뒤에 부른다(Q-188).
	EraseSentMessages(ctx context.Context, requesterID uuid.UUID) (int64, error)
}

// ScopeOfSharer는 보는 회원이 한 공유자에게서 받은 ACTIVE 범위다(공유받는 일정 조회용, BR-40, BR-41).
type ScopeOfSharer struct {
	ShareID     uuid.UUID
	SharerID    uuid.UUID
	CategoryIDs []uuid.UUID
}

// Shares는 공유 관계·범위 저장소 포트다. 반환하는 Share는 범위(Scope)를 채운 값이다. 철회된 관계의 범위는 비어 있다.
type Shares interface {
	// Create는 ACTIVE 관계와 범위 행을 저장한다. 같은 쌍 ACTIVE가 있으면 동시 승인의 패배로 보고 SHARE_REQUEST_NOT_PENDING이다(AC-60).
	// 범위의 카테고리가 공유자의 것이 아니거나 없으면 SHARE_CATEGORY_UNAVAILABLE이다(BR-37).
	Create(ctx context.Context, s domain.Share) error
	// LockActiveOfPair는 같은 방향 쌍의 ACTIVE 관계에 FOR UPDATE를 건다. 없으면 ErrNotFound다.
	LockActiveOfPair(ctx context.Context, requesterID, sharerID uuid.UUID) (domain.Share, error)
	// LockAsSharer는 공유자 조건으로 관계에 FOR UPDATE를 건다. 상태는 반환 값으로 확인한다. 내가 공유자가 아니면 ErrNotFound다.
	LockAsSharer(ctx context.Context, sharerID, id uuid.UUID) (domain.Share, error)
	// LockAsRequester는 요청자 조건으로 관계에 FOR UPDATE를 건다. 내가 요청자가 아니면 ErrNotFound다.
	LockAsRequester(ctx context.Context, requesterID, id uuid.UUID) (domain.Share, error)
	// ReplaceScope는 관계 행을 잠근 뒤 s.Scope로 범위 행을 교체하고 s.UpdatedAt을 저장한다(BR-43). ACTIVE가 아니면 ErrNotChanged다.
	ReplaceScope(ctx context.Context, s domain.Share) error
	// Revoke는 s.Revoke 뒤의 관계를 저장한다. 범위 행을 먼저 지우고 철회한다. 이미 철회됐으면 ErrNotChanged다(BR-46).
	Revoke(ctx context.Context, s domain.Share) error
	// ActiveByRequester는 내가 요청자인 ACTIVE 관계다(최신순).
	ActiveByRequester(ctx context.Context, requesterID uuid.UUID) ([]domain.Share, error)
	// ActiveBySharer는 내가 공유자인 ACTIVE 관계다(최신순).
	ActiveBySharer(ctx context.Context, sharerID uuid.UUID) ([]domain.Share, error)
	// RevokedByRequester는 내가 요청자인 철회 기록이다(철회 최신순). 공유자에게는 보이지 않는다(Q-89).
	RevokedByRequester(ctx context.Context, requesterID uuid.UUID) ([]domain.Share, error)
	// ActiveScopesOfRequester는 보는 회원이 공유받는 ACTIVE 범위를 공유자별로 묶어 돌려준다(공유자 ID 순).
	ActiveScopesOfRequester(ctx context.Context, requesterID uuid.UUID) ([]ScopeOfSharer, error)

	// LockActiveByScopeCategory는 카테고리를 범위에 가진 공유자의 ACTIVE 관계에 id 순으로 FOR UPDATE를 건다(카테고리 삭제, UC-07).
	LockActiveByScopeCategory(ctx context.Context, sharerID, categoryID uuid.UUID) ([]domain.Share, error)
	// RemoveCategoryFromScopes는 카테고리를 모든 관계의 범위에서 뺀다. 카테고리 삭제 전에 부른다(BR-16).
	RemoveCategoryFromScopes(ctx context.Context, sharerID, categoryID uuid.UUID) (int64, error)
	// RevokeWithEmptyScope는 주어진 관계 중 범위가 빈 것을 SCOPE_EMPTIED로 철회하고 철회한 관계를 돌려준다(BR-47).
	RevokeWithEmptyScope(ctx context.Context, shareIDs []uuid.UUID, now time.Time) ([]domain.Share, error)

	// LockActiveOfMember는 탈퇴 회원이 요청자 또는 공유자인 ACTIVE 관계에 id 순으로 FOR UPDATE를 건다(UC-04).
	LockActiveOfMember(ctx context.Context, memberID uuid.UUID) ([]domain.Share, error)
	// DeleteScopesOfMember는 탈퇴 회원의 관계 범위 행을 모두 지운다. RevokeActiveOfMember 전에 부른다.
	DeleteScopesOfMember(ctx context.Context, memberID uuid.UUID) (int64, error)
	// RevokeActiveOfMember는 탈퇴 회원의 ACTIVE 관계를 MEMBER_WITHDRAWN으로 철회하고 철회한 관계를 돌려준다(BR-07).
	RevokeActiveOfMember(ctx context.Context, memberID uuid.UUID, now time.Time) ([]domain.Share, error)
}

// MemberName은 다른 회원에게 보이는 이름이다. 탈퇴 회원은 Withdrawn이 true이고 DisplayName이 비어 있다(BR-07).
type MemberName struct {
	DisplayName string
	Withdrawn   bool
}

// ActiveMember는 정확 일치로 찾은 활성 회원이다. 이메일은 담지 않는다(BR-08).
type ActiveMember struct {
	ID          uuid.UUID
	LoginID     string
	DisplayName string
}

// Members는 회원 컨텍스트에서 읽는 포트다(아키텍처 5.3·5.4절). 구현은 adapter/member가 member/api로 한다(DEP-03).
type Members interface {
	// FindActiveByLoginID는 로그인 식별자가 정확히 같은 활성 회원을 찾는다. 없거나 활성이 아니면 ErrMemberNotFound다(BR-30).
	// 부분 일치·대소문자 접기·이메일 입력은 찾지 않는다.
	FindActiveByLoginID(ctx context.Context, loginID string) (ActiveMember, error)
	// LockActiveShared는 상대 회원 행에 FOR SHARE를 걸고 활성인지 확인한다. 없거나 활성이 아니면 ErrMemberNotFound다.
	// 탈퇴는 자기 회원 행을 FOR UPDATE로 잠그므로 둘이 직렬화된다(데이터 모델 9.1절, BR-07, BR-30).
	LockActiveShared(ctx context.Context, memberID uuid.UUID) error
	// DisplayNames는 여러 회원의 표시 이름이다. 없는 ID는 결과에 없다.
	DisplayNames(ctx context.Context, memberIDs []uuid.UUID) (map[uuid.UUID]MemberName, error)
}

// Category는 공유 범위로 고를 수 있는 공유자의 카테고리다.
type Category struct {
	ID        uuid.UUID
	Name      string
	IsDefault bool
	Initial   string
}

// SharerCategories는 일정 컨텍스트의 카테고리 확인·잠금 포트다(아키텍처 5.3·5.4절). 구현은 adapter/schedule이 schedule/api로 한다(DEP-03).
// 모든 조회는 소유자 조건을 가져 남의 카테고리는 없는 것과 같다(BR-37, Q-94).
type SharerCategories interface {
	// LockSharedOwned는 소유자의 고른 카테고리에 FOR SHARE를 id 오름차순으로 건다(승인, UC-16).
	// 요청한 고유 ID보다 적게 돌려주면 없거나 남의 것이 섞인 것이다(UnavailableOf로 가린다).
	LockSharedOwned(ctx context.Context, ownerID uuid.UUID, ids []uuid.UUID) ([]Category, error)
	// LockAllOwnedForUpdate는 소유자의 모든 카테고리에 FOR UPDATE를 id 오름차순으로 건다(탈퇴, UC-04).
	LockAllOwnedForUpdate(ctx context.Context, ownerID uuid.UUID) ([]Category, error)
	// ListOwned는 소유자의 카테고리를 잠금 없이 읽는다('기본' 먼저, 나머지는 만든 순서). 범위 화면의 이름·선택지용이다.
	ListOwned(ctx context.Context, ownerID uuid.UUID) ([]Category, error)
}

// UnavailableOf는 요청한 ID 중 locked에 없는 것(없거나 남의 카테고리)을 정렬해 돌려준다. 중복 ID는 한 번만 센다.
func UnavailableOf(requested []uuid.UUID, locked []Category) []uuid.UUID {
	have := make(map[uuid.UUID]struct{}, len(locked))
	for _, c := range locked {
		have[c.ID] = struct{}{}
	}
	seen := make(map[uuid.UUID]struct{}, len(requested))
	var missing []uuid.UUID
	for _, id := range requested {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if _, ok := have[id]; !ok {
			missing = append(missing, id)
		}
	}
	return NewCategoryUnavailableError(missing).UnavailableCategoryIDs()
}
