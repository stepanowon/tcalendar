package http

import (
	"fmt"
	nethttp "net/http"
	"uuid"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/httpx"
	"tcalendar/backend/internal/schedule/app"
)

// categoriesPath는 새 자원 경로의 접두다(Location 헤더).
const categoriesPath = "/api/v1/categories/"

// CategoryHandler는 카테고리 엔드포인트(EP-30~EP-34) 핸들러다.
type CategoryHandler struct{ categories *app.CategoryService }

// NewCategoryHandler는 핸들러를 만든다.
func NewCategoryHandler(c *app.CategoryService) *CategoryHandler {
	return &CategoryHandler{categories: c}
}

// Register는 인증 그룹(httpx.Server.Protected)에 EP-30~EP-34를 등록한다.
func (h *CategoryHandler) Register(r gin.IRouter) {
	r.GET("/categories", h.list)
	r.POST("/categories", h.create)
	r.PATCH("/categories/:categoryId", h.rename)
	r.GET("/categories/:categoryId/deletion-impact", h.deletionImpact)
	r.DELETE("/categories/:categoryId", h.delete)
}

type categoryBody struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Initial       string    `json:"initial"`
	IsDefault     bool      `json:"isDefault"`
	ScheduleCount int       `json:"scheduleCount"`
}

func toCategoryBody(v app.CategoryView) categoryBody {
	return categoryBody{ID: v.ID, Name: v.Name, Initial: v.Initial, IsDefault: v.IsDefault, ScheduleCount: v.ScheduleCount}
}

// nameRequest는 EP-31, EP-32 요청 본문이다. 없는 필드는 빈 문자열이 되어 도메인이 REQUIRED로 판정한다.
type nameRequest struct {
	Name string `json:"name"`
}

type memberRefBody struct {
	DisplayName *string `json:"displayName"`
	LoginID     *string `json:"loginId"`
	Withdrawn   bool    `json:"withdrawn"`
}

type categoryRefBody struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Initial string    `json:"initial"`
}

type shareImpactBody struct {
	ShareID        uuid.UUID         `json:"shareId"`
	Requester      memberRefBody     `json:"requester"`
	Result         string            `json:"result"`
	RemainingScope []categoryRefBody `json:"remainingScope"`
}

type deletionImpactBody struct {
	CategoryID                uuid.UUID         `json:"categoryId"`
	Name                      string            `json:"name"`
	MovedScheduleCount        int               `json:"movedScheduleCount"`
	ShareImpacts              []shareImpactBody `json:"shareImpacts"`
	DefaultCategorySharedWith []memberRefBody   `json:"defaultCategorySharedWith"`
}

func toMemberRefBody(m app.MemberRef) memberRefBody {
	return memberRefBody{DisplayName: m.DisplayName, LoginID: m.LoginID, Withdrawn: m.Withdrawn}
}

func toDeletionImpactBody(i app.Impact) deletionImpactBody {
	impacts := make([]shareImpactBody, 0, len(i.ShareImpacts))
	for _, s := range i.ShareImpacts {
		scope := make([]categoryRefBody, 0, len(s.RemainingScope))
		for _, r := range s.RemainingScope {
			scope = append(scope, categoryRefBody{ID: r.ID, Name: r.Name, Initial: r.Initial})
		}
		impacts = append(impacts, shareImpactBody{
			ShareID: s.ShareID, Requester: toMemberRefBody(s.Requester), Result: s.Result, RemainingScope: scope,
		})
	}
	shared := make([]memberRefBody, 0, len(i.DefaultCategorySharedWith))
	for _, m := range i.DefaultCategorySharedWith {
		shared = append(shared, toMemberRefBody(m))
	}
	return deletionImpactBody{
		CategoryID: i.CategoryID, Name: i.Name, MovedScheduleCount: i.ScheduleCount,
		ShareImpacts: impacts, DefaultCategorySharedWith: shared,
	}
}

// memberID는 인증 미들웨어가 넣은 회원 ID를 읽는다. 없으면 응답을 쓰고 false다.
func memberID(c *gin.Context) (uuid.UUID, bool) {
	id, ok := httpx.MemberID(c)
	if !ok {
		httpx.WriteError(c, httpx.ErrUnauthenticated)
	}
	return id, ok
}

// categoryID는 경로의 카테고리 ID를 읽는다. UUID 형식이 아니면 400 MALFORMED_REQUEST다.
func categoryID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("categoryId"))
	if err != nil {
		httpx.WriteError(c, fmt.Errorf("%w: invalid category id", httpx.ErrMalformedRequest))
		return uuid.UUID{}, false
	}
	return id, true
}

func (h *CategoryHandler) list(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	views, err := h.categories.List(c.Request.Context(), owner)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	items := make([]categoryBody, 0, len(views))
	for _, v := range views {
		items = append(items, toCategoryBody(v))
	}
	c.JSON(nethttp.StatusOK, gin.H{"items": items})
}

func (h *CategoryHandler) create(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	var req nameRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	v, err := h.categories.Create(c.Request.Context(), owner, req.Name)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Header("Location", categoriesPath+v.ID.String())
	c.JSON(nethttp.StatusCreated, toCategoryBody(v))
}

func (h *CategoryHandler) rename(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	id, ok := categoryID(c)
	if !ok {
		return
	}
	var req nameRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	v, err := h.categories.Rename(c.Request.Context(), owner, id, req.Name)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, toCategoryBody(v))
}

func (h *CategoryHandler) deletionImpact(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	id, ok := categoryID(c)
	if !ok {
		return
	}
	impact, err := h.categories.DeletionImpact(c.Request.Context(), owner, id)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, toDeletionImpactBody(impact))
}

func (h *CategoryHandler) delete(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	id, ok := categoryID(c)
	if !ok {
		return
	}
	if err := h.categories.Delete(c.Request.Context(), owner, id); err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Status(nethttp.StatusNoContent)
	c.Writer.WriteHeaderNow()
}
