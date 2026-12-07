package http

import (
	"context"
	"fmt"
	nethttp "net/http"
	"uuid"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/httpx"
	"tcalendar/backend/internal/sharing/app"
)

// ShareHandler는 EP-70(공유 관계 조회), EP-71(공유 취소), EP-72(공유 해제) 핸들러다.
type ShareHandler struct{ shares *app.ShareService }

// NewShareHandler는 핸들러를 만든다.
func NewShareHandler(shares *app.ShareService) *ShareHandler { return &ShareHandler{shares: shares} }

// Register는 인증 그룹(httpx.Server.Protected)에 EP-70~EP-72를 등록한다.
func (h *ShareHandler) Register(r gin.IRouter) {
	r.GET("/shares", h.list)
	r.POST("/shares/:shareId/cancellation", h.cancel)
	r.POST("/shares/:shareId/release", h.release)
}

type categoryRefBody struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Initial *string   `json:"initial"`
}

type receivingShareBody struct {
	ShareID uuid.UUID         `json:"shareId"`
	Sharer  memberRefBody     `json:"sharer"`
	Scope   []categoryRefBody `json:"scope"`
}

type givingShareBody struct {
	ShareID   uuid.UUID         `json:"shareId"`
	Requester memberRefBody     `json:"requester"`
	Scope     []categoryRefBody `json:"scope"`
}

type revokedShareBody struct {
	ShareID      uuid.UUID     `json:"shareId"`
	Sharer       memberRefBody `json:"sharer"`
	RevokedAt    string        `json:"revokedAt"`
	RevokeReason string        `json:"revokeReason"`
}

type shareOverviewBody struct {
	Receiving []receivingShareBody `json:"receiving"`
	Giving    []givingShareBody    `json:"giving"`
	Revoked   []revokedShareBody   `json:"revoked"`
}

func toMemberRef(r app.MemberRef) memberRefBody {
	return memberRefBody{DisplayName: r.DisplayName, LoginID: r.LoginID, Withdrawn: r.Withdrawn}
}

// toScopeBody는 범위를 응답으로 바꾼다. 이니셜은 내 카테고리(giving)에만 싣고, 공유받는 범위는 null이다(BR-17).
func toScopeBody(in []app.ScopeCategory, withInitial bool) []categoryRefBody {
	out := make([]categoryRefBody, 0, len(in))
	for _, c := range in {
		b := categoryRefBody{ID: c.ID, Name: c.Name}
		if withInitial && c.Initial != "" {
			initial := c.Initial
			b.Initial = &initial
		}
		out = append(out, b)
	}
	return out
}

func (h *ShareHandler) list(c *gin.Context) {
	me, ok := memberID(c)
	if !ok {
		return
	}
	ov, err := h.shares.Overview(c.Request.Context(), me)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	body := shareOverviewBody{
		Receiving: make([]receivingShareBody, 0, len(ov.Receiving)),
		Giving:    make([]givingShareBody, 0, len(ov.Giving)),
		Revoked:   make([]revokedShareBody, 0, len(ov.Revoked)),
	}
	for _, s := range ov.Receiving {
		body.Receiving = append(body.Receiving, receivingShareBody{ShareID: s.ShareID, Sharer: toMemberRef(s.Sharer), Scope: toScopeBody(s.Scope, false)})
	}
	for _, s := range ov.Giving {
		body.Giving = append(body.Giving, givingShareBody{ShareID: s.ShareID, Requester: toMemberRef(s.Requester), Scope: toScopeBody(s.Scope, true)})
	}
	for _, s := range ov.Revoked {
		body.Revoked = append(body.Revoked, revokedShareBody{
			ShareID: s.ShareID, Sharer: toMemberRef(s.Sharer),
			RevokedAt: at(s.RevokedAt, ov.Zone), RevokeReason: string(s.RevokeReason),
		})
	}
	c.JSON(nethttp.StatusOK, body)
}

func (h *ShareHandler) cancel(c *gin.Context) {
	h.act(c, h.shares.Cancel)
}

func (h *ShareHandler) release(c *gin.Context) {
	h.act(c, h.shares.Release)
}

// act는 본문 없는 EP-71·EP-72의 공통 처리다. 성공은 204다.
func (h *ShareHandler) act(c *gin.Context, do func(ctx context.Context, me, id uuid.UUID) error) {
	me, ok := memberID(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("shareId"))
	if err != nil {
		httpx.WriteError(c, fmt.Errorf("%w: invalid share id", httpx.ErrMalformedRequest))
		return
	}
	if err := do(c.Request.Context(), me, id); err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Status(nethttp.StatusNoContent)
}
