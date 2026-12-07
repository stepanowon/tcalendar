package domain

import "fmt"

// Kind 값은 platform/httpx가 상태 코드로 바꾸는 오류 종류다(CODE-06). httpx와 같은 문자열을 쓴다.
const (
	// KindValidation은 필드 입력 오류다(422 VALIDATION_FAILED의 errors[] 항목).
	KindValidation = "validation"
	// KindConflict는 현재 상태와 충돌하는 요청이다(409).
	KindConflict = "conflict"
	// KindRule은 도메인 규칙 위반이다(422).
	KindRule = "rule"
)

// 필드 오류 코드(API 설계 7.2절).
const (
	CodeRequired         = "REQUIRED"
	CodeLengthOutOfRange = "LENGTH_OUT_OF_RANGE"
	CodeShareScopeEmpty  = "SHARE_SCOPE_EMPTY"
)

// 요청 필드 이름(API 설계 EP-61, EP-63).
const (
	FieldMessage     = "message"
	FieldCategoryIDs = "categoryIds"
)

// FieldError는 한 필드의 입력 오류다. Kind()는 항상 "validation"이다.
type FieldError struct {
	field  string
	code   string
	params map[string]any
}

// NewFieldError는 필드 오류를 만든다. params는 min, max 같은 부가 정보이며 없으면 nil이다.
func NewFieldError(field, code string, params map[string]any) FieldError {
	return FieldError{field: field, code: code, params: params}
}

// Error는 오류 설명이다(로그용, 입력 값은 담지 않는다).
func (e FieldError) Error() string { return fmt.Sprintf("invalid %s: %s", e.field, e.code) }

// Code는 필드 오류 코드(API 설계 7.2절)다.
func (e FieldError) Code() string { return e.code }

// Kind는 항상 validation이다.
func (e FieldError) Kind() string { return KindValidation }

// Field는 API 요청 필드 이름이다.
func (e FieldError) Field() string { return e.field }

// Params는 오류 부가 정보(min, max 등)의 복사본이다. 없으면 nil이다.
func (e FieldError) Params() map[string]any {
	if e.params == nil {
		return nil
	}
	out := make(map[string]any, len(e.params))
	for k, v := range e.params {
		out[k] = v
	}
	return out
}

// RuleError는 필드가 아닌 규칙·상태 오류다. 비교 가능한 값이라 errors.Is로 판별한다.
type RuleError struct {
	code string
	kind string
	msg  string
}

// NewRuleError는 규칙 오류를 만든다. 패키지 수준 오류 값을 정의할 때 쓴다.
func NewRuleError(code, kind, msg string) RuleError {
	return RuleError{code: code, kind: kind, msg: msg}
}

// Error는 오류 설명이다.
func (e RuleError) Error() string { return e.msg }

// Code는 최상위 오류 코드(API 설계 7.1절)다.
func (e RuleError) Code() string { return e.code }

// Kind는 오류 종류(conflict, rule)다.
func (e RuleError) Kind() string { return e.kind }

var (
	// ErrSelfShareRequest는 자기 자신에게 공유를 요청했다(422, BR-32).
	ErrSelfShareRequest error = NewRuleError("SELF_SHARE_REQUEST", KindRule, "self share request")
	// ErrShareRequestNotPending은 이미 승인·거절·취소·만료된 요청이다(409, BR-36, AC-60).
	ErrShareRequestNotPending error = NewRuleError("SHARE_REQUEST_NOT_PENDING", KindConflict, "share request not pending")
	// ErrShareRequestExpired는 기한이 지난 대기 요청이다(409, BR-35, AC-62).
	ErrShareRequestExpired error = NewRuleError("SHARE_REQUEST_EXPIRED", KindConflict, "share request expired")
	// ErrShareAlreadyRevoked는 이미 철회된 공유 관계다(409, BR-42, BR-46).
	ErrShareAlreadyRevoked error = NewRuleError("SHARE_ALREADY_REVOKED", KindConflict, "share already revoked")
)
