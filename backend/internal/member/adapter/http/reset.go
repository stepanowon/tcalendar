package http

import (
	nethttp "net/http"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/httpx"
)

// ResetHandler는 비밀번호 재설정 요청(EP-14), 링크 확인(EP-15), 새 비밀번호 설정(EP-16) 핸들러다.
type ResetHandler struct {
	reset   *app.PasswordReset
	limiter *httpx.RateLimiter
}

// NewResetHandler는 핸들러를 만든다. limiter는 비인증 엔드포인트 공용 IP 제한기다(API 설계 2.9절, Q-132).
// nil이면 제한하지 않는다.
func NewResetHandler(r *app.PasswordReset, limiter *httpx.RateLimiter) *ResetHandler {
	return &ResetHandler{reset: r, limiter: limiter}
}

// Register는 비인증 그룹(httpx.Server.Public)에 EP-14~EP-16을 등록한다. 셋 다 IP 제한을 받는다.
func (h *ResetHandler) Register(r gin.IRouter) {
	limit := httpx.RateLimitByIP(h.limiter)
	r.POST("/password-resets", limit, h.request)
	r.POST("/password-resets/token-checks", limit, h.checkLink)
	r.POST("/password-resets/completions", limit, h.complete)
}

// resetRequest는 EP-14 요청 본문이다. 없는 필드는 빈 문자열이 되어 유스케이스가 REQUIRED로 판정한다.
type resetRequest struct {
	LoginIDOrEmail string `json:"loginIdOrEmail"`
}

// resetTokenRequest는 EP-15 요청 본문이다.
type resetTokenRequest struct {
	Token string `json:"token"`
}

// resetCompleteRequest는 EP-16 요청 본문이다.
type resetCompleteRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"newPassword"`
}

// request는 EP-14다. 성공한 모든 분기가 같은 빈 202를 쓴다(2.11절, NFR-29). 분기 정보를 받지 않는 것이 의도다.
func (h *ResetHandler) request(c *gin.Context) {
	var req resetRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	if err := h.reset.RequestReset(c.Request.Context(), req.LoginIDOrEmail); err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Status(nethttp.StatusAccepted)
	c.Writer.WriteHeaderNow()
}

func (h *ResetHandler) checkLink(c *gin.Context) {
	var req resetTokenRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	if err := h.reset.CheckResetLink(c.Request.Context(), req.Token); err != nil {
		httpx.WriteError(c, err)
		return
	}
	respondNoContent(c)
}

// complete는 EP-16이다. 성공하면 이 브라우저의 Refresh Token 쿠키를 지운다(Q-210). 토큰은 발급하지 않는다.
func (h *ResetHandler) complete(c *gin.Context) {
	var req resetCompleteRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	if err := h.reset.CompleteReset(c.Request.Context(), req.Token, req.NewPassword); err != nil {
		httpx.WriteError(c, err)
		return
	}
	setRefreshCookie(c, "")
	respondNoContent(c)
}
