package http

import (
	nethttp "net/http"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/httpx"
)

// ResendHandler는 가입 인증 메일 다시 보내기(EP-11) 핸들러다.
type ResendHandler struct {
	resend  *app.Resend
	limiter *httpx.RateLimiter
}

// NewResendHandler는 핸들러를 만든다. limiter는 비인증 엔드포인트 공용 IP 제한기다(API 설계 2.9절, Q-132).
// nil이면 제한하지 않는다.
func NewResendHandler(r *app.Resend, limiter *httpx.RateLimiter) *ResendHandler {
	return &ResendHandler{resend: r, limiter: limiter}
}

// Register는 비인증 그룹(httpx.Server.Public)에 EP-11을 등록한다. IP 제한을 받는다.
func (h *ResendHandler) Register(r gin.IRouter) {
	r.POST("/signups/verification-emails", httpx.RateLimitByIP(h.limiter), h.resendVerification)
}

// resendRequest는 EP-11 요청 본문이다. 없는 필드는 빈 문자열이 되어 유스케이스가 REQUIRED로 판정한다.
type resendRequest struct {
	LoginID  string `json:"loginId"`
	Password string `json:"password"`
}

// resendAcceptedBody는 EP-11 202 본문이다. 주소 사용 여부와 무관하게 같은 필드 구성이다(BR-54, AC-85).
type resendAcceptedBody struct {
	Email string `json:"email"`
}

func (h *ResendHandler) resendVerification(c *gin.Context) {
	var req resendRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	res, err := h.resend.ResendSignupVerification(c.Request.Context(), req.LoginID, req.Password)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusAccepted, resendAcceptedBody{Email: res.Email})
}
