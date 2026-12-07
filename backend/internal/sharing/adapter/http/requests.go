package http

import (
	"fmt"
	nethttp "net/http"
	"time"
	"uuid"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/httpx"
	"tcalendar/backend/internal/sharing/app"
)

// RequestHandler는 EP-60(대상 찾기), EP-61(공유 요청), EP-62(보낸 요청 목록), EP-67(요청 취소) 핸들러다.
type RequestHandler struct {
	requests *app.RequestService
	// targetLimiter는 EP-60과 EP-61이 함께 세는 회원 버킷이다(1분 10회, Q-224). nil이면 제한하지 않는다.
	targetLimiter *httpx.RateLimiter
}

// NewRequestHandler는 핸들러를 만든다. targetLimiter는 EP-60·EP-61이 하나를 공유한다
// (httpx.NewRateLimiter(clk, httpx.ShareTargetLimitCapacity, httpx.ShareTargetLimitRefill)).
func NewRequestHandler(requests *app.RequestService, targetLimiter *httpx.RateLimiter) *RequestHandler {
	return &RequestHandler{requests: requests, targetLimiter: targetLimiter}
}

// Register는 인증 그룹(httpx.Server.Protected)에 EP-60~EP-62, EP-67을 등록한다.
// 회원 버킷은 인증 뒤, 본문 검증과 대상 조회 앞에서 판정한다(Q-224).
func (h *RequestHandler) Register(r gin.IRouter) {
	limit := httpx.RateLimitByMember(h.targetLimiter)
	r.GET("/share-targets/:loginId", limit, h.findTarget)
	r.POST("/share-requests", limit, h.create)
	r.GET("/share-requests/sent", h.listSent)
	r.POST("/share-requests/:shareRequestId/cancellation", h.cancel)
}

type shareTargetBody struct {
	DisplayName string `json:"displayName"`
}

type memberRefBody struct {
	DisplayName *string `json:"displayName"`
	LoginID     *string `json:"loginId"`
	Withdrawn   bool    `json:"withdrawn"`
}

type sentRequestBody struct {
	ID          uuid.UUID     `json:"id"`
	Sharer      memberRefBody `json:"sharer"`
	Message     string        `json:"message"`
	Status      string        `json:"status"`
	RequestedAt string        `json:"requestedAt"`
	ExpiresAt   string        `json:"expiresAt"`
}

type listMetaBody struct {
	TimeZone string `json:"timeZone"`
	AsOf     string `json:"asOf"`
}

type sentListBody struct {
	Items      []sentRequestBody `json:"items"`
	NextCursor *string           `json:"nextCursor"`
	Meta       listMetaBody      `json:"meta"`
}

// createRequest는 EP-61 요청 본문이다. 없는 필드는 빈 문자열이 되어 도메인이 판정한다.
type createRequest struct {
	SharerLoginID string `json:"sharerLoginId"`
	Message       string `json:"message"`
}

// at은 UTC 시각을 보는 회원 시간대의 RFC 3339(오프셋 포함)로 바꾼다.
func at(t time.Time, z app.Zone) string { return t.In(z.Location).Format(time.RFC3339) }

func toSentBody(v app.SentView, z app.Zone) sentRequestBody {
	return sentRequestBody{
		ID:          v.ID,
		Sharer:      memberRefBody{DisplayName: v.Sharer.DisplayName, Withdrawn: v.Sharer.Withdrawn},
		Message:     v.Message,
		Status:      string(v.Status),
		RequestedAt: at(v.RequestedAt, z),
		ExpiresAt:   at(v.ExpiresAt, z),
	}
}

func memberID(c *gin.Context) (uuid.UUID, bool) {
	id, ok := httpx.MemberID(c)
	if !ok {
		httpx.WriteError(c, httpx.ErrUnauthenticated)
	}
	return id, ok
}

func (h *RequestHandler) findTarget(c *gin.Context) {
	me, ok := memberID(c)
	if !ok {
		return
	}
	t, err := h.requests.FindTarget(c.Request.Context(), me, c.Param("loginId"))
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, shareTargetBody{DisplayName: t.DisplayName})
}

func (h *RequestHandler) create(c *gin.Context) {
	me, ok := memberID(c)
	if !ok {
		return
	}
	var req createRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	one, err := h.requests.Send(c.Request.Context(), me, req.SharerLoginID, req.Message)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusCreated, toSentBody(one.Item, one.Zone))
}

func (h *RequestHandler) listSent(c *gin.Context) {
	me, ok := memberID(c)
	if !ok {
		return
	}
	page, err := h.requests.ListSent(c.Request.Context(), me, c.Query("cursor"))
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	items := make([]sentRequestBody, 0, len(page.Items))
	for _, v := range page.Items {
		items = append(items, toSentBody(v, page.Zone))
	}
	body := sentListBody{Items: items, Meta: listMetaBody{TimeZone: page.Zone.Name, AsOf: at(page.AsOf, page.Zone)}}
	if page.NextCursor != "" {
		body.NextCursor = &page.NextCursor
	}
	c.JSON(nethttp.StatusOK, body)
}

func (h *RequestHandler) cancel(c *gin.Context) {
	me, ok := memberID(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("shareRequestId"))
	if err != nil {
		httpx.WriteError(c, fmt.Errorf("%w: invalid share request id", httpx.ErrMalformedRequest))
		return
	}
	one, err := h.requests.Cancel(c.Request.Context(), me, id)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, toSentBody(one.Item, one.Zone))
}

// ReceivedHandler는 EP-63(받은 요청 목록), EP-64(건수), EP-65(승인), EP-66(거절) 핸들러다.
type ReceivedHandler struct{ received *app.ReceivedService }

// NewReceivedHandler는 핸들러를 만든다.
func NewReceivedHandler(received *app.ReceivedService) *ReceivedHandler {
	return &ReceivedHandler{received: received}
}

// Register는 인증 그룹(httpx.Server.Protected)에 EP-63~EP-66을 등록한다.
func (h *ReceivedHandler) Register(r gin.IRouter) {
	r.GET("/share-requests/received", h.list)
	r.GET("/share-requests/received/count", h.count)
	r.POST("/share-requests/:shareRequestId/approval", h.approve)
	r.POST("/share-requests/:shareRequestId/rejection", h.reject)
}

type receivedRequestBody struct {
	ID           uuid.UUID         `json:"id"`
	Requester    memberRefBody     `json:"requester"`
	Message      string            `json:"message"`
	RequestedAt  string            `json:"requestedAt"`
	ExpiresAt    string            `json:"expiresAt"`
	ExpiresSoon  bool              `json:"expiresSoon"`
	CurrentScope []categoryRefBody `json:"currentScope"`
}

type receivedListBody struct {
	Items      []receivedRequestBody `json:"items"`
	NextCursor *string               `json:"nextCursor"`
	Meta       listMetaBody          `json:"meta"`
}

type pendingCountBody struct {
	PendingCount int `json:"pendingCount"`
}

// approvalRequest는 EP-65 요청 본문이다. 없는 필드는 빈 목록이 되어 도메인이 SHARE_SCOPE_EMPTY로 판정한다.
type approvalRequest struct {
	CategoryIDs []uuid.UUID `json:"categoryIds"`
}

type approvalBody struct {
	ShareID uuid.UUID         `json:"shareId"`
	Outcome string            `json:"outcome"`
	Scope   []categoryRefBody `json:"scope"`
}

func (h *ReceivedHandler) list(c *gin.Context) {
	me, ok := memberID(c)
	if !ok {
		return
	}
	page, err := h.received.ListReceived(c.Request.Context(), me, c.Query("cursor"))
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	items := make([]receivedRequestBody, 0, len(page.Items))
	for _, v := range page.Items {
		items = append(items, receivedRequestBody{
			ID:           v.ID,
			Requester:    toMemberRef(v.Requester),
			Message:      v.Message,
			RequestedAt:  at(v.RequestedAt, page.Zone),
			ExpiresAt:    at(v.ExpiresAt, page.Zone),
			ExpiresSoon:  v.ExpiresSoon,
			CurrentScope: toScopeBody(v.CurrentScope, true),
		})
	}
	body := receivedListBody{Items: items, Meta: listMetaBody{TimeZone: page.Zone.Name, AsOf: at(page.AsOf, page.Zone)}}
	if page.NextCursor != "" {
		body.NextCursor = &page.NextCursor
	}
	c.JSON(nethttp.StatusOK, body)
}

func (h *ReceivedHandler) count(c *gin.Context) {
	me, ok := memberID(c)
	if !ok {
		return
	}
	n, err := h.received.CountPending(c.Request.Context(), me)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, pendingCountBody{PendingCount: n})
}

func requestIDParam(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("shareRequestId"))
	if err != nil {
		httpx.WriteError(c, fmt.Errorf("%w: invalid share request id", httpx.ErrMalformedRequest))
		return uuid.UUID{}, false
	}
	return id, true
}

func (h *ReceivedHandler) approve(c *gin.Context) {
	me, ok := memberID(c)
	if !ok {
		return
	}
	id, ok := requestIDParam(c)
	if !ok {
		return
	}
	var req approvalRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	res, err := h.received.Approve(c.Request.Context(), me, id, req.CategoryIDs)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, approvalBody{ShareID: res.ShareID, Outcome: res.Outcome, Scope: toScopeBody(res.Scope, true)})
}

func (h *ReceivedHandler) reject(c *gin.Context) {
	me, ok := memberID(c)
	if !ok {
		return
	}
	id, ok := requestIDParam(c)
	if !ok {
		return
	}
	if err := h.received.Reject(c.Request.Context(), me, id); err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Status(nethttp.StatusNoContent)
}
