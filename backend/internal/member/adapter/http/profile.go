package http

import (
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/httpx"
)

// timeZonesCacheControl은 지원 시간대 목록(정적 자료)의 캐시 지시다. 2.1절의 no-store 예외다(EP-25).
const timeZonesCacheControl = "private, max-age=86400"

// ProfileHandler는 내 정보 조회(EP-20), 수정(EP-21), 비밀번호 변경(EP-22), 지원 시간대 목록(EP-25) 핸들러다.
type ProfileHandler struct {
	profile *app.Profile
}

// NewProfileHandler는 핸들러를 만든다.
func NewProfileHandler(p *app.Profile) *ProfileHandler {
	return &ProfileHandler{profile: p}
}

// Register는 인증 그룹(httpx.Server.Protected)에 EP-20~EP-22, EP-25를 등록한다.
// 인증과 회원별 요청 제한(API 설계 2.9절)은 그룹의 미들웨어가 적용한다.
func (h *ProfileHandler) Register(r gin.IRouter) {
	r.GET("/me", h.me)
	r.PATCH("/me", h.update)
	r.PUT("/me/password", h.changePassword)
	r.GET("/time-zones", h.timeZones)
}

// memberID는 인증 미들웨어가 넣은 회원 ID다. 없으면 401이다(보호 그룹 밖에 잘못 등록한 경우).
func memberID(c *gin.Context) (uuid.UUID, bool) {
	id, ok := httpx.MemberID(c)
	if !ok {
		httpx.WriteError(c, httpx.ErrUnauthenticated)
	}
	return id, ok
}

func toMemberBody(m app.MeView) memberBody {
	return memberBody{
		ID: m.ID.String(), LoginID: m.LoginID, Email: m.Email,
		DisplayName: m.DisplayName, TimeZone: m.TimeZone,
	}
}

func (h *ProfileHandler) me(c *gin.Context) {
	id, ok := memberID(c)
	if !ok {
		return
	}
	view, err := h.profile.Me(c.Request.Context(), id)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, toMemberBody(view))
}

// updateRequest는 EP-21 요청 본문이다. 보낸 필드만 바꾸므로 포인터다. 이메일·로그인 식별자 필드는 읽지 않는다.
type updateRequest struct {
	DisplayName *string `json:"displayName"`
	TimeZone    *string `json:"timeZone"`
}

func (h *ProfileHandler) update(c *gin.Context) {
	id, ok := memberID(c)
	if !ok {
		return
	}
	var req updateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	view, err := h.profile.Update(c.Request.Context(), id, app.ProfileUpdate{
		DisplayName: req.DisplayName, TimeZone: req.TimeZone,
	})
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, toMemberBody(view))
}

// passwordChangeRequest는 EP-22 요청 본문이다. 없는 필드는 빈 문자열이 되어 REQUIRED로 판정한다.
type passwordChangeRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// changePassword는 EP-22다. 성공하면 새 토큰 쌍(TokenResponse + 쿠키)을 돌려준다. 오류 응답에는 쿠키를 싣지 않는다.
func (h *ProfileHandler) changePassword(c *gin.Context) {
	id, ok := memberID(c)
	if !ok {
		return
	}
	var req passwordChangeRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	sid, _ := httpx.SessionID(c)
	res, err := h.profile.ChangePassword(c.Request.Context(), id, sid, req.CurrentPassword, req.NewPassword)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	respondTokens(c, res)
}

// timeZonesResponse는 EP-25 응답이다.
type timeZonesResponse struct {
	Items []string `json:"items"`
}

func (h *ProfileHandler) timeZones(c *gin.Context) {
	opts := h.profile.TimeZones()
	items := make([]string, len(opts))
	for i, o := range opts {
		items[i] = string(o)
	}
	c.Header("Cache-Control", timeZonesCacheControl)
	c.JSON(nethttp.StatusOK, timeZonesResponse{Items: items})
}
