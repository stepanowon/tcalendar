package http

import (
	nethttp "net/http"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/httpx"
)

// EmailChangeHandler는 이메일 변경 요청(EP-23)과 변경 인증(EP-13) 핸들러다.
type EmailChangeHandler struct {
	change  *app.EmailChange
	limiter *httpx.RateLimiter
}

// NewEmailChangeHandler는 핸들러를 만든다. limiter는 비인증 엔드포인트 공용 IP 제한기다(API 설계 2.9절, Q-132).
// nil이면 제한하지 않는다.
func NewEmailChangeHandler(c *app.EmailChange, limiter *httpx.RateLimiter) *EmailChangeHandler {
	return &EmailChangeHandler{change: c, limiter: limiter}
}

// RegisterPublic은 비인증 그룹(httpx.Server.Public)에 EP-13을 등록한다. IP 제한을 받는다.
func (h *EmailChangeHandler) RegisterPublic(r gin.IRouter) {
	r.POST("/email-changes/verifications", httpx.RateLimitByIP(h.limiter), h.verify)
}

// RegisterProtected는 인증 그룹(httpx.Server.Protected)에 EP-23을 등록한다.
// 인증과 회원별 요청 제한(API 설계 2.9절)은 그룹의 미들웨어가 적용한다.
func (h *EmailChangeHandler) RegisterProtected(r gin.IRouter) {
	r.POST("/me/email-changes", h.request)
}

// emailChangeRequest는 EP-23 요청 본문이다. 없는 필드는 빈 문자열이 되어 유스케이스가 필드 오류로 판정한다.
type emailChangeRequest struct {
	NewEmail        string `json:"newEmail"`
	CurrentPassword string `json:"currentPassword"`
}

// emailChangeVerifyRequest는 EP-13 요청 본문이다. 프래그먼트에서 읽은 링크 값이다.
type emailChangeVerifyRequest struct {
	Token string `json:"token"`
}

// request는 EP-23이다. 새 주소 사용 여부와 무관하게 같은 본문 없는 202를 쓴다(BR-54, Q-109). 분기 정보를 받지 않는 것이 의도다.
func (h *EmailChangeHandler) request(c *gin.Context) {
	id, ok := memberID(c)
	if !ok {
		return
	}
	var req emailChangeRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	if err := h.change.RequestEmailChange(c.Request.Context(), id, req.NewEmail, req.CurrentPassword); err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Status(nethttp.StatusAccepted)
	c.Writer.WriteHeaderNow()
}

// verify는 EP-13이다. 토큰·쿠키를 발급하지 않는다. 로그인 상태였어도 바뀌지 않는다.
func (h *EmailChangeHandler) verify(c *gin.Context) {
	var req emailChangeVerifyRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	if err := h.change.VerifyEmailChange(c.Request.Context(), req.Token); err != nil {
		httpx.WriteError(c, err)
		return
	}
	respondNoContent(c)
}
