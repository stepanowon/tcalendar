package http

import (
	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/httpx"
)

// SignupHandler는 가입(EP-10)과 가입 인증(EP-12) 핸들러다.
type SignupHandler struct {
	signup  *app.Signup
	limiter *httpx.RateLimiter
}

// NewSignupHandler는 핸들러를 만든다. limiter는 비인증 엔드포인트 공용 IP 제한기다(API 설계 2.9절, Q-132).
// nil이면 제한하지 않는다.
func NewSignupHandler(s *app.Signup, limiter *httpx.RateLimiter) *SignupHandler {
	return &SignupHandler{signup: s, limiter: limiter}
}

// Register는 비인증 그룹(httpx.Server.Public)에 EP-10, EP-12를 등록한다. 모두 IP 제한을 받는다.
func (h *SignupHandler) Register(r gin.IRouter) {
	limit := httpx.RateLimitByIP(h.limiter)
	r.POST("/signups", limit, h.register)
	r.POST("/signups/verifications", limit, h.verify)
}

// signupRequest는 EP-10 요청 본문이다. 없는 필드는 빈 문자열이 되어 도메인이 REQUIRED로 판정한다.
type signupRequest struct {
	LoginID     string `json:"loginId"`
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
	TimeZone    string `json:"timeZone"`
}

func (h *SignupHandler) register(c *gin.Context) {
	var req signupRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	res, err := h.signup.RegisterMember(c.Request.Context(), app.SignupInput{
		LoginID: req.LoginID, Password: req.Password, Email: req.Email,
		DisplayName: req.DisplayName, TimeZone: req.TimeZone,
	})
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	respondSignupAccepted(c, res)
}

// verifyRequest는 EP-12 요청 본문이다. 프래그먼트에서 읽은 링크 값이다.
type verifyRequest struct {
	Token string `json:"token"`
}

func (h *SignupHandler) verify(c *gin.Context) {
	var req verifyRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	if err := h.signup.VerifySignup(c.Request.Context(), req.Token); err != nil {
		httpx.WriteError(c, err)
		return
	}
	respondNoContent(c)
}
