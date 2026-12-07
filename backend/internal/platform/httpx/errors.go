package httpx

import (
	"net/http"
	"time"
)

// 오류 분류(Kind) 값. 도메인·플랫폼 오류는 Code()와 Kind()만 구현하고 httpx가 상태 코드로 바꾼다(CODE-06).
const (
	KindValidation      = "validation"
	KindMalformed       = "malformed"
	KindUnauthenticated = "unauthenticated"
	KindForbidden       = "forbidden"
	KindNotFound        = "not_found"
	KindConflict        = "conflict"
	KindRule            = "rule"
	KindRateLimited     = "rate_limited"
)

// 이 패키지가 직접 쓰는 오류 코드(API 설계 7장).
const (
	CodeMalformedRequest = "MALFORMED_REQUEST"
	CodeValidationFailed = "VALIDATION_FAILED"
	CodeUnauthenticated  = "UNAUTHENTICATED"
	CodeCSRFRejected     = "CSRF_REJECTED"
	CodeNotFound         = "NOT_FOUND"
	CodeRateLimited      = "RATE_LIMITED"
	CodeConcurrentMod    = "CONCURRENT_MODIFICATION"
	CodeInternalError    = "INTERNAL_ERROR"
)

// 오류 값이 선택적으로 구현하는 인터페이스. WriteError는 이것만 보고 응답을 만든다.
type (
	coder interface {
		Code() string
		Kind() string
	}
	fielder interface {
		Field() string
	}
	paramser interface {
		Params() map[string]any
	}
	retryAfterer interface {
		RetryAfter() time.Duration
	}
	extender interface {
		ProblemExtensions() map[string]any
	}
)

// httpError는 이 패키지의 공용 오류 값이다. 비교 가능한 값이라 errors.Is로 판별한다.
type httpError struct {
	code string
	kind string
	msg  string
}

func (e httpError) Error() string { return e.msg }
func (e httpError) Code() string  { return e.code }
func (e httpError) Kind() string  { return e.kind }

var (
	// ErrMalformedRequest는 JSON·파라미터 형식이 깨진 요청이다(400 MALFORMED_REQUEST).
	ErrMalformedRequest error = httpError{CodeMalformedRequest, KindMalformed, "malformed request"}
	// ErrUnauthenticated는 Access Token이 없거나 무효인 요청이다(401 UNAUTHENTICATED).
	ErrUnauthenticated error = httpError{CodeUnauthenticated, KindUnauthenticated, "unauthenticated"}
	// ErrCSRFRejected는 요청 위조 방어(Origin, X-TCalendar-CSRF)에 실패한 요청이다(403 CSRF_REJECTED).
	ErrCSRFRejected error = httpError{CodeCSRFRejected, KindForbidden, "csrf rejected"}
	// ErrNotFound는 인증된 요청의 등록되지 않은 경로다(404 NOT_FOUND). 자원 없음은 각 자원의 NOT_FOUND 코드를 쓴다.
	ErrNotFound error = httpError{CodeNotFound, KindNotFound, "route not found"}
)

// RateLimitedError는 요청 제한 초과다(429 RATE_LIMITED). After는 다음 요청이 가능해질 때까지 남은 시간이다.
type RateLimitedError struct{ After time.Duration }

func (RateLimitedError) Error() string               { return "rate limited" }
func (RateLimitedError) Code() string                { return CodeRateLimited }
func (RateLimitedError) Kind() string                { return KindRateLimited }
func (e RateLimitedError) RetryAfter() time.Duration { return e.After }

// statusOf는 Kind를 HTTP 상태 코드로 바꾼다. 모르는 Kind는 500이다.
func statusOf(kind string) int {
	switch kind {
	case KindValidation, KindRule:
		return http.StatusUnprocessableEntity
	case KindMalformed:
		return http.StatusBadRequest
	case KindUnauthenticated:
		return http.StatusUnauthorized
	case KindForbidden:
		return http.StatusForbidden
	case KindNotFound:
		return http.StatusNotFound
	case KindConflict:
		return http.StatusConflict
	case KindRateLimited:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}
