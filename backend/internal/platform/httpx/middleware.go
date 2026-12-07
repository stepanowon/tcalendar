package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/clock"
)

// gin.Context 값 키. 접근 로그와 오류 응답이 서로 읽는다.
const (
	keyRequestID = "tc.request_id"
	keyMemberID  = "tc.member_id"
	keySessionID = "tc.session_id"
	keyErrorCode = "tc.error_code"
)

// 요청 위조 방어에 쓰는 헤더(API 설계 2.2절).
const (
	headerRequestID = "X-Request-Id"
	headerCSRF      = "X-TCalendar-CSRF"
	csrfValue       = "1"
)

// accessLogMessage는 접근 로그의 고정 메시지다(CODE-08).
const accessLogMessage = "http request"

// errPanicRecovered는 panic 복구 사실만 담는다. panic 값은 비밀을 담을 수 있어 남기지 않는다(OPS-06).
var errPanicRecovered = errors.New("panic recovered")

// Authenticator는 Authorization 헤더 원문으로 회원을 확인한다. 오류면 요청은 401이 된다.
type Authenticator interface {
	Authenticate(ctx context.Context, authorization string) (memberID uuid.UUID, err error)
}

// SessionAuthenticator는 Authenticator에 더해 Access Token의 세션 ID(sid)도 돌려주는 구현이 갖는 선택 인터페이스다.
// sessionID는 sid 클레임이 없으면 uuid.Nil()이다.
type SessionAuthenticator interface {
	Authenticator
	AuthenticateSession(ctx context.Context, authorization string) (memberID, sessionID uuid.UUID, err error)
}

// SessionID는 인증 미들웨어가 넣은 현재 세션 ID(Access Token의 sid)를 돌려준다.
// 인증기가 세션 ID를 주지 않았거나 토큰에 sid가 없으면 false다.
func SessionID(c *gin.Context) (uuid.UUID, bool) {
	v, ok := c.Get(keySessionID)
	if !ok {
		return uuid.UUID{}, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok && id != uuid.Nil()
}

// RequestID는 요청 ID를 돌려준다. 요청 ID 미들웨어 앞에서는 빈 문자열이다.
func RequestID(c *gin.Context) string {
	return c.GetString(keyRequestID)
}

// MemberID는 인증 미들웨어가 넣은 회원 ID를 돌려준다.
func MemberID(c *gin.Context) (uuid.UUID, bool) {
	v, ok := c.Get(keyMemberID)
	if !ok {
		return uuid.UUID{}, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok
}

// requestIDMiddleware는 요청마다 새 요청 ID를 만든다. 들어온 X-Request-Id는 믿지 않는다.
func requestIDMiddleware(newID func() string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := newID()
		c.Set(keyRequestID, id)
		c.Header(headerRequestID, id)
		c.Next()
	}
}

func noStoreMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}

// accessLogMiddleware는 요청이 끝난 뒤 한 줄을 남긴다. 키는 허용 목록만 쓴다(OPS-06):
// request_id, method, route, status, latency_ms, member_id, error_code, (5xx만) error.
// 본문·쿠키·Authorization·쿼리 문자열·원 경로는 남기지 않는다.
func accessLogMiddleware(logger *slog.Logger, clk clock.Clock) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := clk.Now()
		c.Next()

		status := c.Writer.Status()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		attrs := []any{
			"request_id", RequestID(c),
			"method", c.Request.Method,
			"route", route,
			"status", status,
			"latency_ms", clk.Now().Sub(start).Milliseconds(),
		}
		if id, ok := MemberID(c); ok {
			attrs = append(attrs, "member_id", id.String())
		}
		if code := c.GetString(keyErrorCode); code != "" {
			attrs = append(attrs, "error_code", code)
		}
		if status >= http.StatusInternalServerError {
			// 원 오류 문자열은 남기지 않는다. 허용 키 목록에 없고 개인정보가 섞일 수 있다(OPS-06).
			logger.ErrorContext(c.Request.Context(), accessLogMessage, attrs...)
			return
		}
		logger.InfoContext(c.Request.Context(), accessLogMessage, attrs...)
	}
}

// recoveryMiddleware는 panic을 500 INTERNAL_ERROR로 바꾼다. 로그에는 panic 사실만 남는다.
func recoveryMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(rec) // 연결을 끊으라는 표준 라이브러리의 신호는 그대로 올린다
				}
				WriteError(c, errPanicRecovered)
			}
		}()
		c.Next()
	}
}

// csrfMiddleware는 변경 메서드에 Origin이 publicOrigin과 같고 X-TCalendar-CSRF가 "1"인지 본다(NFR-24).
func csrfMiddleware(publicOrigin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if c.GetHeader("Origin") != publicOrigin || c.GetHeader(headerCSRF) != csrfValue {
				WriteError(c, ErrCSRFRejected)
				return
			}
		}
		c.Next()
	}
}

// authMiddleware는 Authorization 헤더로 회원을 확인한다. 실패나 a가 nil이면 401이다(PR-06).
func authMiddleware(a Authenticator) gin.HandlerFunc {
	return func(c *gin.Context) {
		if a == nil {
			WriteError(c, ErrUnauthenticated)
			return
		}
		var (
			id  uuid.UUID
			sid uuid.UUID
			err error
		)
		if sa, ok := a.(SessionAuthenticator); ok {
			id, sid, err = sa.AuthenticateSession(c.Request.Context(), c.GetHeader("Authorization"))
		} else {
			id, err = a.Authenticate(c.Request.Context(), c.GetHeader("Authorization"))
		}
		if err != nil {
			WriteError(c, ErrUnauthenticated)
			return
		}
		c.Set(keyMemberID, id)
		if sid != uuid.Nil() {
			c.Set(keySessionID, sid)
		}
		c.Next()
	}
}
