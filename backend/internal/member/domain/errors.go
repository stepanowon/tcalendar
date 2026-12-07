package domain

import "fmt"

// Kind 값은 platform/httpx가 상태 코드로 바꾸는 오류 종류다(CODE-06). httpx와 같은 문자열을 쓴다.
const (
	// KindValidation은 필드 입력 오류다(422 VALIDATION_FAILED의 errors[] 항목).
	KindValidation = "validation"
	// KindMalformed는 형식이 깨진 요청이다(400).
	KindMalformed = "malformed"
	// KindConflict는 현재 상태와 충돌하는 요청이다(409).
	KindConflict = "conflict"
	// KindRule은 도메인 규칙 위반이다(422).
	KindRule = "rule"
)

// 필드 오류 코드(API 설계 7.2절).
const (
	CodeRequired                = "REQUIRED"
	CodeLengthOutOfRange        = "LENGTH_OUT_OF_RANGE"
	CodeFormatInvalid           = "FORMAT_INVALID"
	CodePasswordPolicyViolation = "PASSWORD_POLICY_VIOLATION"
	CodePasswordSameAsLoginID   = "PASSWORD_SAME_AS_LOGIN_ID"
	CodeTimeZoneUnsupported     = "TIME_ZONE_UNSUPPORTED"
)

// 요청 필드 이름(API 설계 EP-10).
const (
	FieldLoginID     = "loginId"
	FieldEmail       = "email"
	FieldDisplayName = "displayName"
	FieldPassword    = "password"
	FieldTimeZone    = "timeZone"
)

// FieldError는 한 필드의 입력 오류다. Kind()는 항상 "validation"이다.
// 여러 필드 오류는 errors.Join으로 묶으며, httpx가 풀어서 errors[]로 만든다.
type FieldError struct {
	field  string
	code   string
	params map[string]any
}

func newFieldError(field, code string, params map[string]any) FieldError {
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

// Error는 오류 설명이다.
func (e RuleError) Error() string { return e.msg }

// Code는 최상위 오류 코드(API 설계 7.1절)다.
func (e RuleError) Code() string { return e.code }

// Kind는 오류 종류(conflict, malformed 등)다.
func (e RuleError) Kind() string { return e.kind }

var (
	// ErrLoginIDUnavailable은 이미 쓰였거나 재사용할 수 없는 로그인 식별자다(409, BR-02, BR-50).
	ErrLoginIDUnavailable error = RuleError{"LOGIN_ID_UNAVAILABLE", KindConflict, "login id unavailable"}
	// ErrAlreadyVerified는 이미 활성인 회원의 인증 요청이다(409, BR-09).
	ErrAlreadyVerified error = RuleError{"ALREADY_VERIFIED", KindConflict, "member already verified"}
	// ErrLinkInvalid는 만료·사용됨·대체됨 링크다. 사유를 구분하지 않는다(400, BR-09, BR-53, Q-90).
	ErrLinkInvalid error = RuleError{"LINK_INVALID", KindMalformed, "link invalid"}
)

// ErrInvalidTransition은 상태 모델에 없는 전이다. 호출 코드의 결함이라 Code()가 없어 500이 된다.
var ErrInvalidTransition = fmt.Errorf("member: invalid state transition")
