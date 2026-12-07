package postgres

import (
	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

// 업무 의미가 있는 제약 이름(데이터 모델 4.4절, 00003_sharing.sql).
const (
	constraintPendingPair      = "uq_share_requests_pending_pair"
	constraintActivePair       = "uq_shares_active_pair"
	constraintScopeCategory    = "fk_share_scope_categories_category"
	constraintRequestRequester = "fk_share_requests_requester"
	constraintRequestNotSelf   = "ck_share_requests_not_self"
	constraintShareNotSelf     = "ck_shares_not_self"
)

// ConstraintErrors는 공유 컨텍스트의 제약 이름 → 도메인 오류 표다(CODE-06, Q-239).
// 조립 루트(cmd/tcalendar newErrorMapper)가 platform/db의 ErrorMapper에 등록한다.
//
// 업무 규칙이 직접 막는 경쟁만 넣는다. 나머지 CHECK·FK는 호출 코드나 마이그레이션의 결함이라 매핑하지 않고
// db.ErrUnmappedConstraint(500)로 올린다.
func ConstraintErrors() map[string]error {
	return map[string]error{
		// 같은 방향 쌍의 동시 요청 중 늦은 쪽이 걸린다(BR-33, 데이터 모델 9.2절).
		constraintPendingPair: app.ErrShareRequestAlreadyPending,
		// 같은 쌍 ACTIVE 관계 중복은 동시 승인의 패배다. 하나만 성공하고 나머지 요청은 이미 처리된 것으로 본다(AC-60, 데이터 모델 4.4절).
		constraintActivePair: domain.ErrShareRequestNotPending,
		// 승인의 범위 카테고리가 공유자의 것이 아니거나 삭제됐다(BR-37, AC-60). 어느 카테고리인지는 제약으로 알 수 없어
		// unavailableCategoryIds가 비어 있다. 정상 경로는 FOR SHARE 확인(app.LockForApproval)이 ID와 함께 먼저 거른다.
		constraintScopeCategory: app.ErrShareCategoryUnavailable,
		// 요청자가 새 요청과 경쟁해 탈퇴했다(데이터 모델 9.2절 "탈퇴" 행의 23503). 동시 처리 충돌로 응답한다.
		constraintRequestRequester: db.ErrConcurrentModification,
		// 자기 자신에게 요청·공유(BR-32). 도메인 생성자가 먼저 막으므로 닿으면 안전망이다.
		constraintRequestNotSelf: domain.ErrSelfShareRequest,
		constraintShareNotSelf:   domain.ErrSelfShareRequest,
	}
}
