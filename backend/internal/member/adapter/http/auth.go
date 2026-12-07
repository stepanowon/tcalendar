package http

import (
	"errors"
	nethttp "net/http"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/httpx"
)

// AuthHandler는 로그인(EP-01), 토큰 갱신(EP-02), 로그아웃(EP-03) 핸들러다.
type AuthHandler struct {
	auth    *app.Auth
	limiter *httpx.RateLimiter
}

// NewAuthHandler는 핸들러를 만든다. limiter는 비인증 엔드포인트 공용 IP 제한기다(API 설계 2.9절, Q-132).
// nil이면 제한하지 않는다.
func NewAuthHandler(a *app.Auth, limiter *httpx.RateLimiter) *AuthHandler {
	return &AuthHandler{auth: a, limiter: limiter}
}

// Register는 비인증 그룹(httpx.Server.Public)에 EP-01~EP-03을 등록한다.
// EP-01, EP-02는 IP 제한을 받는다. EP-03은 제한 대상이 아니다(API 설계 2.9절).
func (h *AuthHandler) Register(r gin.IRouter) {
	limit := httpx.RateLimitByIP(h.limiter)
	r.POST("/auth/sessions", limit, h.login)
	r.POST("/auth/sessions/current/refresh", limit, h.refresh)
	r.DELETE("/auth/sessions/current", h.logout)
}

type loginRequest struct {
	LoginID  string `json:"loginId"`
	Password string `json:"password"`
}

type memberBody struct {
	ID          string `json:"id"`
	LoginID     string `json:"loginId"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	TimeZone    string `json:"timeZone"`
}

// tokenResponse는 TokenResponse(API 설계 EP-01)다. Refresh Token은 본문에 싣지 않는다(2.2절).
type tokenResponse struct {
	AccessToken string     `json:"accessToken"`
	TokenType   string     `json:"tokenType"`
	ExpiresIn   int        `json:"expiresIn"`
	Member      memberBody `json:"member"`
}

func (h *AuthHandler) login(c *gin.Context) {
	var req loginRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	res, err := h.auth.Login(c.Request.Context(), req.LoginID, req.Password)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	respondTokens(c, res)
}

func (h *AuthHandler) refresh(c *gin.Context) {
	token, _ := auth.ReadRefreshCookie(c.Request)
	res, err := h.auth.Refresh(c.Request.Context(), token)
	if err != nil {
		if errors.Is(err, app.ErrRefreshTokenInvalid) {
			setRefreshCookie(c, "")
		}
		httpx.WriteError(c, err)
		return
	}
	respondTokens(c, res)
}

func (h *AuthHandler) logout(c *gin.Context) {
	token, _ := auth.ReadRefreshCookie(c.Request)
	if err := h.auth.Logout(c.Request.Context(), token); err != nil {
		httpx.WriteError(c, err)
		return
	}
	setRefreshCookie(c, "")
	respondNoContent(c)
}

// setRefreshCookie는 Refresh Token 쿠키를 발급하거나(value 있음) 삭제한다(빈 값). 쿠키 문자열은 auth.RefreshCookie만 만든다(OPS-03).
func setRefreshCookie(c *gin.Context, value string) {
	c.Writer.Header().Add("Set-Cookie", auth.RefreshCookie(value))
}

func respondTokens(c *gin.Context, res app.LoginResult) {
	setRefreshCookie(c, res.RefreshToken)
	c.JSON(nethttp.StatusOK, tokenResponse{
		AccessToken: res.AccessToken,
		TokenType:   "Bearer",
		ExpiresIn:   res.ExpiresIn,
		Member: memberBody{
			ID: res.Member.ID.String(), LoginID: res.Member.LoginID, Email: res.Member.Email,
			DisplayName: res.Member.DisplayName, TimeZone: res.Member.TimeZone,
		},
	})
}
