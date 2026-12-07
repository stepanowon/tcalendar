package domain

import (
	"errors"
	"fmt"
)

// Kind 값은 platform/httpx가 상태 코드로 바꾸는 오류 종류다(CODE-06). httpx와 같은 문자열을 쓴다.
const (
	// KindValidation은 필드 입력 오류다(422 VALIDATION_FAILED의 errors[] 항목).
	KindValidation = "validation"
	// KindNotFound는 대상이 없거나 남의 것이다(404, 존재 비노출 BR-12).
	KindNotFound = "not_found"
	// KindConflict는 현재 상태와 충돌하는 요청이다(409).
	KindConflict = "conflict"
	// KindRule은 도메인 규칙 위반이다(422).
	KindRule = "rule"
)

// 필드 오류 코드(API 설계 7.2절).
const (
	CodeRequired         = "REQUIRED"
	CodeLengthOutOfRange = "LENGTH_OUT_OF_RANGE"
)

// 일정 필드 오류 코드(API 설계 7.2절).
const (
	CodeFormatInvalid                = "FORMAT_INVALID"
	CodeTimePairIncomplete           = "TIME_PAIR_INCOMPLETE"
	CodeStartAfterEnd                = "START_AFTER_END"
	CodeRecurrenceUntilBeforeStart   = "RECURRENCE_UNTIL_BEFORE_START"
	CodeRecurrenceWeekdaysInvalid    = "RECURRENCE_WEEKDAYS_INVALID"
	CodeRecurrenceOccurrencesOverlap = "RECURRENCE_OCCURRENCES_OVERLAP"
)

// 요청 필드 이름(API 설계 EP-31, EP-32, EP-41).
const (
	FieldName = "name"

	FieldTitle                 = "title"
	FieldMemo                  = "memo"
	FieldPeriod                = "period"
	FieldPeriodStartDate       = "period.startDate"
	FieldPeriodStartTime       = "period.startTime"
	FieldPeriodEndDate         = "period.endDate"
	FieldPeriodEndTime         = "period.endTime"
	FieldRecurrence            = "recurrence"
	FieldRecurrenceFrequency   = "recurrence.frequency"
	FieldRecurrenceWeekdays    = "recurrence.weekdays"
	FieldRecurrenceEndType     = "recurrence.end.type"
	FieldRecurrenceEndUntilDay = "recurrence.end.untilDate"
)

// joinErrors는 오류 목록을 하나로 합친다. 없으면 nil, 하나면 그 오류, 여럿이면 errors.Join이다.
func joinErrors(errs []error) error {
	switch len(errs) {
	case 0:
		return nil
	case 1:
		return errs[0]
	default:
		return errors.Join(errs...)
	}
}

// FieldError는 한 필드의 입력 오류다. Kind()는 항상 "validation"이다.
// 여러 필드 오류는 errors.Join으로 묶으며, httpx가 풀어서 errors[]로 만든다.
// 일정 컨텍스트의 필드 오류가 모두 이 타입을 쓴다.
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

// Kind는 오류 종류(conflict, rule, not_found 등)다.
func (e RuleError) Kind() string { return e.kind }

var (
	// ErrCategoryNameDuplicate는 같은 이름(영문 대소문자 무시, '기본' 포함)의 카테고리가 이미 있다(409, BR-14).
	ErrCategoryNameDuplicate error = NewRuleError("CATEGORY_NAME_DUPLICATE", KindConflict, "category name duplicate")
	// ErrDefaultCategoryProtected는 '기본' 카테고리의 이름 변경·삭제 시도다(422, BR-10).
	ErrDefaultCategoryProtected error = NewRuleError("DEFAULT_CATEGORY_PROTECTED", KindRule, "default category protected")
	// ErrCategoryNotFound는 카테고리가 없거나 남의 것이다. 구분하지 않는다(404, BR-12, Q-94).
	ErrCategoryNotFound error = NewRuleError("CATEGORY_NOT_FOUND", KindNotFound, "category not found")
)
