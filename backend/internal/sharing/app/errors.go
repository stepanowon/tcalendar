package app

import (
	"bytes"
	"errors"
	"slices"
	"uuid"

	"tcalendar/backend/internal/sharing/domain"
)

// 포트가 돌려주는 공통 오류. 유스케이스가 API 오류(SHARE_REQUEST_NOT_FOUND 등)로 바꾼다.
var (
	// ErrNotFound는 조회·잠금 대상이 없거나 남의 것이라는 뜻이다. 존재 여부를 구분하지 않는다(Q-94).
	ErrNotFound = errors.New("sharing: not found")
	// ErrNotChanged는 조건부 갱신이 바꾼 행이 0건이라는 뜻이다. 이미 처리됨·기한 지남·내 것이 아님이다(데이터 모델 6.2절, AC-60).
	// 호출자가 GetSent/GetReceived로 사유를 가른다.
	ErrNotChanged = errors.New("sharing: no row changed")
	// ErrMemberNotFound는 회원이 없거나 활성이 아니다. 사유를 구분하지 않는다(BR-30, Q-89).
	ErrMemberNotFound = errors.New("sharing: member not found")
)

// ErrShareRequestAlreadyPending은 같은 방향 쌍에 대기 요청이 이미 있다(409, BR-33).
// 도메인 정의서의 오류이므로 domain으로 옮길 수 있다. 제약 uq_share_requests_pending_pair가 이 오류로 바뀐다.
var ErrShareRequestAlreadyPending error = domain.NewRuleError(
	"SHARE_REQUEST_ALREADY_PENDING", domain.KindConflict, "share request already pending")

// CodeShareCategoryUnavailable는 고른 카테고리가 삭제됐거나 공유자의 것이 아니다(409, API 설계 7장, Q-89, AC-60).
const CodeShareCategoryUnavailable = "SHARE_CATEGORY_UNAVAILABLE"

// CategoryUnavailableError는 승인에서 고른 카테고리 중 쓸 수 없는 것이 있다는 오류다.
// 응답 확장 unavailableCategoryIds를 싣는다(API 설계 2.x 코드별 확장). 제약 위반 경로(fk_share_scope_categories_category)에서는
// 어느 카테고리인지 알 수 없어 ID가 비어 있다. 모든 CategoryUnavailableError는 errors.Is(err, ErrShareCategoryUnavailable)다.
type CategoryUnavailableError struct{ ids []uuid.UUID }

// ErrShareCategoryUnavailable은 CategoryUnavailableError의 기준 값이다(errors.Is 용, 제약 매핑 표 용).
var ErrShareCategoryUnavailable error = CategoryUnavailableError{}

// NewCategoryUnavailableError는 쓸 수 없는 카테고리 ID로 오류를 만든다. ID는 정렬·중복 제거한 복사본이다.
func NewCategoryUnavailableError(ids []uuid.UUID) CategoryUnavailableError {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return CategoryUnavailableError{ids: slices.Compact(out)}
}

// Error는 오류 설명이다.
func (CategoryUnavailableError) Error() string { return "share category unavailable" }

// Code는 API 오류 코드다.
func (CategoryUnavailableError) Code() string { return CodeShareCategoryUnavailable }

// Kind는 항상 conflict(409)다.
func (CategoryUnavailableError) Kind() string { return domain.KindConflict }

// Is는 모든 CategoryUnavailableError를 기준 값과 같게 본다.
func (CategoryUnavailableError) Is(target error) bool {
	_, ok := target.(CategoryUnavailableError)
	return ok
}

// UnavailableCategoryIDs는 쓸 수 없는 카테고리 ID의 복사본이다.
func (e CategoryUnavailableError) UnavailableCategoryIDs() []uuid.UUID { return slices.Clone(e.ids) }

// ProblemExtensions는 응답 확장 필드 unavailableCategoryIds다. ID가 없으면 빈 배열이다.
func (e CategoryUnavailableError) ProblemExtensions() map[string]any {
	ids := make([]string, 0, len(e.ids))
	for _, id := range e.ids {
		ids = append(ids, id.String())
	}
	return map[string]any{"unavailableCategoryIds": ids}
}
