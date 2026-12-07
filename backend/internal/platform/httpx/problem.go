package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

const problemContentType = "application/problem+json; charset=utf-8"

// 응답 본문의 표준 필드 이름. 코드별 확장(ProblemExtensions)이 덮어쓰지 못한다.
var reservedFields = map[string]struct{}{
	"type": {}, "title": {}, "status": {}, "code": {}, "detail": {},
	"instance": {}, "requestId": {}, "errors": {},
}

// 코드별 고정 영문 요약(개발자용, API 설계 2.10절). 목록에 없는 코드는 상태 텍스트를 쓴다.
var titles = map[string]string{
	CodeMalformedRequest: "Malformed request",
	CodeValidationFailed: "Request validation failed",
	CodeUnauthenticated:  "Authentication required",
	CodeCSRFRejected:     "Request origin rejected",
	CodeNotFound:         "Resource not found",
	CodeRateLimited:      "Too many requests",
	CodeConcurrentMod:    "Concurrent modification",
	CodeInternalError:    "Internal server error",
}

type fieldProblem struct {
	Field  string         `json:"field"`
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

// WriteError는 err을 Problem Details 응답으로 쓴다. 오류는 c.Error로도 남겨 접근 로그가 error_code를 알게 한다.
// 상태 코드는 오류의 Code()·Kind()·Field()로만 정한다(CODE-06). 알 수 없는 오류는 500 INTERNAL_ERROR이고
// 본문에는 requestId만 의미가 있다(원 오류는 응답에 싣지 않는다).
func WriteError(c *gin.Context, err error) {
	if err == nil {
		err = errors.New("httpx: WriteError called with nil error")
	}
	_ = c.Error(err)

	status, code := http.StatusInternalServerError, CodeInternalError
	var (
		fields []fieldProblem
		ext    map[string]any
		retry  time.Duration
	)
	if fields = collectFieldProblems(err); len(fields) > 0 {
		status, code = http.StatusUnprocessableEntity, CodeValidationFailed
	} else {
		var ce coder
		if errors.As(err, &ce) {
			if s := statusOf(ce.Kind()); s != http.StatusInternalServerError {
				status, code = s, ce.Code()
				if x, ok := ce.(extender); ok {
					ext = x.ProblemExtensions()
				}
				if r, ok := ce.(retryAfterer); ok && status == http.StatusTooManyRequests {
					retry = r.RetryAfter()
				}
			}
		}
	}
	c.Set(keyErrorCode, code)

	title, ok := titles[code]
	if !ok {
		title = http.StatusText(status)
	}
	body := map[string]any{
		"type":      "urn:tcalendar:error:" + code,
		"title":     title,
		"status":    status,
		"code":      code,
		"instance":  c.Request.URL.Path,
		"requestId": RequestID(c),
	}
	if len(fields) > 0 {
		body["errors"] = fields
	}
	if status == http.StatusTooManyRequests {
		secs := retryAfterSeconds(retry)
		c.Header("Retry-After", strconv.Itoa(secs))
		body["retryAfterSeconds"] = secs
	}
	for k, v := range ext {
		if _, reserved := reservedFields[k]; reserved {
			continue
		}
		if _, exists := body[k]; exists {
			continue
		}
		body[k] = v
	}

	c.Abort()
	if c.Writer.Written() {
		return
	}
	b, mErr := json.Marshal(body)
	if mErr != nil { // 확장 값이 직렬화되지 않는 경우: 확장 없이 다시 만든다.
		delete(body, "errors")
		for k := range ext {
			delete(body, k)
		}
		b, _ = json.Marshal(body)
	}
	c.Data(status, problemContentType, b)
}

// retryAfterSeconds는 대기 시간을 올림한 초다. 최소 1이다.
func retryAfterSeconds(d time.Duration) int {
	if d <= 0 {
		return 1
	}
	return int((d + time.Second - 1) / time.Second)
}

// collectFieldProblems는 오류 트리의 잎 가운데 Field()를 가진 것을 모은다.
// errors.Join·%w 여러 개처럼 Unwrap() []error로 묶인 오류와, %w 하나로 감싼 오류를 모두 따라간다.
func collectFieldProblems(err error) []fieldProblem {
	var out []fieldProblem
	var walk func(error)
	walk = func(e error) {
		if e == nil {
			return
		}
		if f, ok := e.(fielder); ok {
			p := fieldProblem{Field: f.Field()}
			if ce, ok := e.(coder); ok {
				p.Code = ce.Code()
			}
			if pe, ok := e.(paramser); ok {
				if m := pe.Params(); len(m) > 0 {
					p.Params = m
				}
			}
			out = append(out, p)
			return
		}
		if u, ok := e.(interface{ Unwrap() []error }); ok {
			for _, inner := range u.Unwrap() {
				walk(inner)
			}
			return
		}
		if u, ok := e.(interface{ Unwrap() error }); ok {
			walk(u.Unwrap())
		}
	}
	walk(err)
	return out
}
