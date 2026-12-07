package http

import (
	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/httpx"
)

// WithdrawHandler는 회원 탈퇴(EP-24) 핸들러다.
type WithdrawHandler struct {
	withdrawal *app.Withdrawal
}

// NewWithdrawHandler는 핸들러를 만든다.
func NewWithdrawHandler(w *app.Withdrawal) *WithdrawHandler {
	return &WithdrawHandler{withdrawal: w}
}

// Register는 인증 그룹(httpx.Server.Protected)에 EP-24를 등록한다.
// 인증과 회원별 요청 제한(API 설계 2.9절), CSRF 방어는 그룹의 미들웨어가 적용한다.
func (h *WithdrawHandler) Register(r gin.IRouter) {
	r.POST("/me/withdrawal", h.withdraw)
}

// withdrawalRequest는 EP-24 요청 본문이다. 없는 필드는 빈 문자열이 되어 REQUIRED로 판정한다.
type withdrawalRequest struct {
	Password string `json:"password"`
}

// withdraw는 EP-24다. 성공하면 204와 Refresh Token 쿠키 삭제 Set-Cookie를 낸다. 오류 응답에는 쿠키를 싣지 않는다.
func (h *WithdrawHandler) withdraw(c *gin.Context) {
	id, ok := memberID(c)
	if !ok {
		return
	}
	var req withdrawalRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	if err := h.withdrawal.WithdrawMember(c.Request.Context(), id, req.Password); err != nil {
		httpx.WriteError(c, err)
		return
	}
	setRefreshCookie(c, "")
	respondNoContent(c)
}
