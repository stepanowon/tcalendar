package http

import (
	"fmt"
	nethttp "net/http"
	"uuid"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/httpx"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// schedulesPath는 새 자원 경로의 접두다(Location 헤더).
const schedulesPath = "/api/v1/schedules/"

// ScheduleHandler는 일정 엔드포인트(EP-40~EP-51) 핸들러다.
type ScheduleHandler struct{ schedules *app.ScheduleService }

// NewScheduleHandler는 핸들러를 만든다.
func NewScheduleHandler(s *app.ScheduleService) *ScheduleHandler {
	return &ScheduleHandler{schedules: s}
}

// Register는 인증 그룹(httpx.Server.Protected)에 일정 엔드포인트를 등록한다.
// 고정 경로(/schedules/validations)는 /schedules/:scheduleId보다 먼저 일치한다(gin 정적 경로 우선).
func (h *ScheduleHandler) Register(r gin.IRouter) {
	r.GET("/schedules", h.list)
	r.POST("/schedules", h.register)
	r.POST("/schedules/validations", h.validate)
	r.GET("/schedules/:scheduleId", h.get)
	r.PUT("/schedules/:scheduleId", h.update)
	r.POST("/schedules/:scheduleId/validations", h.validateUpdate)
	r.DELETE("/schedules/:scheduleId", h.delete)
	r.POST("/schedules/:scheduleId/reschedule", h.reschedule)
	r.PUT("/schedules/:scheduleId/completion", h.setCompletion)
	r.PUT("/schedules/:scheduleId/occurrences/:occurrenceStartDate/completion", h.setOccurrenceCompletion)
	r.GET("/calendar/occurrences", h.calendar)
	r.GET("/schedule-filters", h.filters)
}

type periodRequest struct {
	StartDate string `json:"startDate"`
	StartTime string `json:"startTime"`
	EndDate   string `json:"endDate"`
	EndTime   string `json:"endTime"`
}

type recurrenceEndRequest struct {
	Type      string `json:"type"`
	UntilDate string `json:"untilDate"`
}

type recurrenceRequest struct {
	Frequency string               `json:"frequency"`
	Weekdays  []string             `json:"weekdays"`
	End       recurrenceEndRequest `json:"end"`
}

// scheduleRequest는 ScheduleInput(EP-41, EP-42) 요청 본문이다. 없는 필드와 null은 빈 값이 되어 도메인이 REQUIRED 등으로 판정한다.
// ConfirmedClearedCompletionCount는 수정(EP-44)만 읽는다. 등록과 검증 전용(EP-42, EP-45)은 무시한다.
type scheduleRequest struct {
	// CategoryID는 UUID 형식이 아니어도 본문 오류가 아니라 UNKNOWN_CATEGORY 필드 오류가 된다(내 카테고리가 아니므로).
	CategoryID *string            `json:"categoryId"`
	Title      string             `json:"title"`
	Memo       *string            `json:"memo"`
	Period     periodRequest      `json:"period"`
	Recurrence *recurrenceRequest `json:"recurrence"`
	// ConfirmedClearedCompletionCount가 nil이면 확인한 수가 없다.
	ConfirmedClearedCompletionCount *int `json:"confirmedClearedCompletionCount"`
}

func (r scheduleRequest) toInput() app.ScheduleInput {
	in := app.ScheduleInput{
		Title:  r.Title,
		Period: domain.PeriodInput{StartDate: r.Period.StartDate, StartTime: r.Period.StartTime, EndDate: r.Period.EndDate, EndTime: r.Period.EndTime},
	}
	if r.Memo != nil {
		in.Memo = *r.Memo
	}
	if r.CategoryID != nil {
		id, err := uuid.Parse(*r.CategoryID)
		if err != nil {
			id = uuid.UUID{} // 어느 카테고리도 아니다.
		}
		in.CategoryID = &id
	}
	if rec := r.Recurrence; rec != nil {
		in.Recurrence = &domain.RecurrenceInput{
			Frequency: rec.Frequency, Weekdays: rec.Weekdays, EndType: rec.End.Type, UntilDate: rec.End.UntilDate,
		}
	}
	return in
}

type periodBody struct {
	AllDay    bool    `json:"allDay"`
	Start     *string `json:"start"`
	End       *string `json:"end"`
	StartDate *string `json:"startDate"`
	EndDate   *string `json:"endDate"`
}

func toPeriodBody(p app.PeriodView) periodBody {
	return periodBody{AllDay: p.AllDay, Start: p.Start, End: p.End, StartDate: p.StartDate, EndDate: p.EndDate}
}

type recurrenceEndBody struct {
	Type      string  `json:"type"`
	UntilDate *string `json:"untilDate"`
}

type recurrenceBody struct {
	Frequency string            `json:"frequency"`
	Weekdays  []string          `json:"weekdays"`
	End       recurrenceEndBody `json:"end"`
}

type ownerBody struct {
	DisplayName string `json:"displayName"`
	Initial     string `json:"initial"`
}

type occurrenceBody struct {
	OccurrenceStartDate         string     `json:"occurrenceStartDate"`
	Period                      periodBody `json:"period"`
	PreviousOccurrenceStartDate *string    `json:"previousOccurrenceStartDate"`
	NextOccurrenceStartDate     *string    `json:"nextOccurrenceStartDate"`
}

// scheduleDetailBody는 ScheduleDetail 응답 본문이다.
type scheduleDetailBody struct {
	ID             uuid.UUID       `json:"id"`
	Title          string          `json:"title"`
	Memo           *string         `json:"memo"`
	Access         string          `json:"access"`
	Owner          *ownerBody      `json:"owner"`
	Category       categoryRefBody `json:"category"`
	Period         periodBody      `json:"period"`
	Recurrence     *recurrenceBody `json:"recurrence"`
	Occurrence     *occurrenceBody `json:"occurrence"`
	Completed      bool            `json:"completed"`
	ProgressStatus string          `json:"progressStatus"`
}

func toScheduleDetailBody(v app.ScheduleView) scheduleDetailBody {
	b := scheduleDetailBody{
		ID: v.ID, Title: v.Title, Memo: v.Memo, Access: v.Access,
		Category: categoryRefBody{ID: v.Category.ID, Name: v.Category.Name, Initial: v.Category.Initial},
		Period:   toPeriodBody(v.Period), Completed: v.Completed, ProgressStatus: v.ProgressStatus,
	}
	if v.Owner != nil {
		b.Owner = &ownerBody{DisplayName: v.Owner.DisplayName, Initial: v.Owner.Initial}
	}
	if r := v.Recurrence; r != nil {
		b.Recurrence = &recurrenceBody{
			Frequency: r.Frequency, Weekdays: r.Weekdays, End: recurrenceEndBody{Type: r.End.Type, UntilDate: r.End.UntilDate},
		}
	}
	if o := v.Occurrence; o != nil {
		b.Occurrence = &occurrenceBody{
			OccurrenceStartDate: o.OccurrenceStartDate, Period: toPeriodBody(o.Period),
			PreviousOccurrenceStartDate: o.PreviousOccurrenceStartDate, NextOccurrenceStartDate: o.NextOccurrenceStartDate,
		}
	}
	return b
}

type dstAdjustmentBody struct {
	Field         string `json:"field"`
	LocalDateTime string `json:"localDateTime"`
	Resolved      string `json:"resolved"`
	Reason        string `json:"reason"`
}

type fieldIssueBody struct {
	Field  string         `json:"field"`
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

// validationResultBody는 ValidationResult 응답 본문이다. 배열은 null이 아니라 빈 배열이다.
type validationResultBody struct {
	Valid                  bool                `json:"valid"`
	ResolvedPeriod         *periodBody         `json:"resolvedPeriod"`
	DstAdjustments         []dstAdjustmentBody `json:"dstAdjustments"`
	Errors                 []fieldIssueBody    `json:"errors"`
	ClearedCompletionCount int                 `json:"clearedCompletionCount"`
}

func toValidationResultBody(v app.ValidationResult) validationResultBody {
	b := validationResultBody{
		Valid:                  v.Valid,
		DstAdjustments:         make([]dstAdjustmentBody, 0, len(v.DstAdjustments)),
		Errors:                 make([]fieldIssueBody, 0, len(v.Errors)),
		ClearedCompletionCount: v.ClearedCompletionCount,
	}
	if v.ResolvedPeriod != nil {
		p := toPeriodBody(*v.ResolvedPeriod)
		b.ResolvedPeriod = &p
	}
	for _, a := range v.DstAdjustments {
		b.DstAdjustments = append(b.DstAdjustments, dstAdjustmentBody{
			Field: a.Field, LocalDateTime: a.LocalDateTime, Resolved: a.Resolved, Reason: a.Reason,
		})
	}
	for _, e := range v.Errors {
		b.Errors = append(b.Errors, fieldIssueBody{Field: e.Field, Code: e.Code, Params: e.Params})
	}
	return b
}

// register는 EP-41 일정 등록이다. 201과 Location, 본문은 ScheduleDetail이다.
func (h *ScheduleHandler) register(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	var req scheduleRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	v, err := h.schedules.RegisterSchedule(c.Request.Context(), owner, req.toInput())
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Header("Location", schedulesPath+v.ID.String())
	c.JSON(nethttp.StatusCreated, toScheduleDetailBody(v))
}

// validate는 EP-42 등록 검증 전용이다. 위반이 있어도 200이다.
func (h *ScheduleHandler) validate(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	var req scheduleRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	res, err := h.schedules.ValidateRegistration(c.Request.Context(), owner, req.toInput())
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, toValidationResultBody(res))
}

// scheduleID는 경로의 일정 ID를 읽는다. UUID 형식이 아니면 400 MALFORMED_REQUEST다.
func scheduleID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("scheduleId"))
	if err != nil {
		httpx.WriteError(c, fmt.Errorf("%w: invalid schedule id", httpx.ErrMalformedRequest))
		return uuid.UUID{}, false
	}
	return id, true
}

// get은 EP-43 일정 상세다. occurrenceStartDate 쿼리는 반복 일정의 회차이며 형식이 틀리면 422 FORMAT_INVALID 필드 오류다.
func (h *ScheduleHandler) get(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	id, ok := scheduleID(c)
	if !ok {
		return
	}
	var date *localtime.Date
	if raw, present := c.GetQuery("occurrenceStartDate"); present {
		d, err := localtime.ParseDate(raw)
		if err != nil {
			httpx.WriteError(c, domain.NewFieldError(domain.FieldOccurrenceStartDate, domain.CodeFormatInvalid, nil))
			return
		}
		date = &d
	}
	v, err := h.schedules.GetSchedule(c.Request.Context(), owner, id, date)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, toScheduleDetailBody(v))
}

// update는 EP-44 일정 수정이다. 응답 200 ScheduleDetail, 지워질 완료 기록 확인이 필요하면 409다.
func (h *ScheduleHandler) update(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	id, ok := scheduleID(c)
	if !ok {
		return
	}
	var req scheduleRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	v, err := h.schedules.UpdateSchedule(c.Request.Context(), owner, id, req.toInput(), req.ConfirmedClearedCompletionCount)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, toScheduleDetailBody(v))
}

// validateUpdate는 EP-45 수정 검증 전용이다. 위반이 있어도 200이고 확인 값은 무시한다.
func (h *ScheduleHandler) validateUpdate(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	id, ok := scheduleID(c)
	if !ok {
		return
	}
	var req scheduleRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	res, err := h.schedules.ValidateUpdate(c.Request.Context(), owner, id, req.toInput())
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, toValidationResultBody(res))
}

// delete는 EP-46 일정 삭제다. 응답 204.
func (h *ScheduleHandler) delete(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	id, ok := scheduleID(c)
	if !ok {
		return
	}
	if err := h.schedules.DeleteSchedule(c.Request.Context(), owner, id); err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Status(nethttp.StatusNoContent)
}

// rescheduleRequest는 EP-47 요청 본문이다. startTime이 없거나 null이면 종일 일정의 이동이다(Q-87).
type rescheduleRequest struct {
	StartDate string  `json:"startDate"`
	StartTime *string `json:"startTime"`
}

// scheduleSummaryBody는 ScheduleSummary 응답 본문이다(EP-47. 목록 EP-40이 같은 모양을 쓴다).
type scheduleSummaryBody struct {
	ID             uuid.UUID       `json:"id"`
	Title          string          `json:"title"`
	Access         string          `json:"access"`
	Owner          *ownerBody      `json:"owner"`
	Category       categoryRefBody `json:"category"`
	Period         periodBody      `json:"period"`
	Recurrence     *recurrenceBody `json:"recurrence"`
	ProgressStatus string          `json:"progressStatus"`
}

func toScheduleSummaryBody(v app.ScheduleView) scheduleSummaryBody {
	d := toScheduleDetailBody(v)
	return scheduleSummaryBody{
		ID: d.ID, Title: d.Title, Access: d.Access, Owner: d.Owner, Category: d.Category,
		Period: d.Period, Recurrence: d.Recurrence, ProgressStatus: d.ProgressStatus,
	}
}

// reschedule은 EP-47 드래그 이동이다. 응답 200 ScheduleSummary.
func (h *ScheduleHandler) reschedule(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	id, ok := scheduleID(c)
	if !ok {
		return
	}
	var req rescheduleRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return
	}
	in := domain.MoveInput{StartDate: req.StartDate}
	if req.StartTime != nil {
		in.StartTime = *req.StartTime
	}
	v, err := h.schedules.MoveSchedule(c.Request.Context(), owner, id, in)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, toScheduleSummaryBody(v))
}

// completionRequest는 EP-48, EP-49 요청 본문이다. completed가 없거나 null이면 REQUIRED 필드 오류다.
type completionRequest struct {
	Completed *bool `json:"completed"`
}

type scheduleCompletionBody struct {
	Completed      bool   `json:"completed"`
	ProgressStatus string `json:"progressStatus"`
}

type occurrenceCompletionBody struct {
	OccurrenceStartDate string `json:"occurrenceStartDate"`
	Completed           bool   `json:"completed"`
	ProgressStatus      string `json:"progressStatus"`
}

// bindCompletion은 완료 요청 본문의 completed를 읽는다. 실패하면 응답을 쓰고 false다.
func bindCompletion(c *gin.Context) (completed, ok bool) {
	var req completionRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.WriteError(c, err)
		return false, false
	}
	if req.Completed == nil {
		httpx.WriteError(c, domain.NewFieldError(domain.FieldCompleted, domain.CodeRequired, nil))
		return false, false
	}
	return *req.Completed, true
}

// setCompletion은 EP-48 단일 일정 완료 표시·해제다. 응답 200 {completed, progressStatus}.
func (h *ScheduleHandler) setCompletion(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	id, ok := scheduleID(c)
	if !ok {
		return
	}
	completed, ok := bindCompletion(c)
	if !ok {
		return
	}
	st, err := h.schedules.SetScheduleCompletion(c.Request.Context(), owner, id, completed)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, scheduleCompletionBody{Completed: st.Completed, ProgressStatus: st.ProgressStatus})
}

// setOccurrenceCompletion은 EP-49 회차 완료 표시·해제다. 경로 일자 형식이 틀리면 422 FORMAT_INVALID 필드 오류다.
func (h *ScheduleHandler) setOccurrenceCompletion(c *gin.Context) {
	owner, ok := memberID(c)
	if !ok {
		return
	}
	id, ok := scheduleID(c)
	if !ok {
		return
	}
	date, err := localtime.ParseDate(c.Param("occurrenceStartDate"))
	if err != nil {
		httpx.WriteError(c, domain.NewFieldError(domain.FieldOccurrenceStartDate, domain.CodeFormatInvalid, nil))
		return
	}
	completed, ok := bindCompletion(c)
	if !ok {
		return
	}
	st, err := h.schedules.SetOccurrenceCompletion(c.Request.Context(), owner, id, date, completed)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, occurrenceCompletionBody{
		OccurrenceStartDate: st.OccurrenceStartDate.String(), Completed: st.Completed, ProgressStatus: st.ProgressStatus,
	})
}

// listItemCategoryBody는 목록 항목의 CategoryRef다. 공유받은 카테고리는 initial이 null이다(BR-17, BR-48).
type listItemCategoryBody struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Initial *string   `json:"initial"`
}

// scheduleListItemBody는 목록의 ScheduleSummary 항목이다.
type scheduleListItemBody struct {
	ID             uuid.UUID            `json:"id"`
	Title          string               `json:"title"`
	Access         string               `json:"access"`
	Owner          *ownerBody           `json:"owner"`
	Category       listItemCategoryBody `json:"category"`
	Period         periodBody           `json:"period"`
	Recurrence     *recurrenceBody      `json:"recurrence"`
	ProgressStatus string               `json:"progressStatus"`
}

type ignoredFiltersBody struct {
	Sharer   []string `json:"sharer"`
	Category []string `json:"category"`
}

type scheduleListMetaBody struct {
	TimeZone       string             `json:"timeZone"`
	AsOf           string             `json:"asOf"`
	Sort           string             `json:"sort"`
	IgnoredFilters ignoredFiltersBody `json:"ignoredFilters"`
}

// scheduleListBody는 ScheduleList 응답 본문이다.
type scheduleListBody struct {
	Items      []scheduleListItemBody `json:"items"`
	NextCursor *string                `json:"nextCursor"`
	Meta       scheduleListMetaBody   `json:"meta"`
}

func toScheduleListBody(p app.ScheduleListPage) scheduleListBody {
	items := make([]scheduleListItemBody, 0, len(p.Items))
	for _, v := range p.Items {
		d := toScheduleSummaryBody(v)
		cat := listItemCategoryBody{ID: d.Category.ID, Name: d.Category.Name}
		if d.Category.Initial != "" {
			cat.Initial = &d.Category.Initial
		}
		items = append(items, scheduleListItemBody{
			ID: d.ID, Title: d.Title, Access: d.Access, Owner: d.Owner, Category: cat,
			Period: d.Period, Recurrence: d.Recurrence, ProgressStatus: d.ProgressStatus,
		})
	}
	b := scheduleListBody{
		Items: items,
		Meta: scheduleListMetaBody{
			TimeZone: p.TimeZone, AsOf: p.AsOf, Sort: string(p.Sort),
			IgnoredFilters: ignoredFiltersBody{Sharer: p.IgnoredSharers, Category: p.IgnoredCategories},
		},
	}
	if p.NextCursor != "" {
		b.NextCursor = &p.NextCursor
	}
	return b
}

// optionalQuery는 쿼리 값이 있으면 그 값을, 없으면 nil을 돌려준다(빈 값도 "있음"이다).
func optionalQuery(c *gin.Context, key string) *string {
	if v, ok := c.GetQuery(key); ok {
		return &v
	}
	return nil
}

// list는 EP-40 일정 목록이다. 값의 형식 오류는 422 VALIDATION_FAILED, 손상되었거나 조건이 다른 커서는 400 INVALID_CURSOR다.
// 선택지에 없는 sharer·category 값은 오류가 아니라 meta.ignoredFilters로 알린다(Q-216).
func (h *ScheduleHandler) list(c *gin.Context) {
	viewer, ok := memberID(c)
	if !ok {
		return
	}
	page, err := h.schedules.ListSchedules(c.Request.Context(), viewer, app.ScheduleListRequest{
		Sharers: c.QueryArray("sharer"), Categories: c.QueryArray("category"), Statuses: c.QueryArray("status"),
		From: optionalQuery(c, "from"), To: optionalQuery(c, "to"),
		Sort: c.Query("sort"), Cursor: c.Query("cursor"),
	})
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, toScheduleListBody(page))
}

// occurrenceItemBody는 캘린더의 OccurrenceItem이다. 공유받은 카테고리는 initial이 null이다(BR-17, BR-48).
type occurrenceItemBody struct {
	ScheduleID          uuid.UUID            `json:"scheduleId"`
	OccurrenceStartDate *string              `json:"occurrenceStartDate"`
	Recurring           bool                 `json:"recurring"`
	Title               string               `json:"title"`
	Access              string               `json:"access"`
	Owner               *ownerBody           `json:"owner"`
	Category            listItemCategoryBody `json:"category"`
	Period              periodBody           `json:"period"`
	Completed           bool                 `json:"completed"`
	ProgressStatus      string               `json:"progressStatus"`
}

type occurrenceListMetaBody struct {
	TimeZone       string             `json:"timeZone"`
	AsOf           string             `json:"asOf"`
	From           string             `json:"from"`
	To             string             `json:"to"`
	IgnoredFilters ignoredFiltersBody `json:"ignoredFilters"`
}

// occurrenceListBody는 OccurrenceList 응답 본문이다. 나누지 않으므로 nextCursor가 없다.
type occurrenceListBody struct {
	Items []occurrenceItemBody   `json:"items"`
	Meta  occurrenceListMetaBody `json:"meta"`
}

func toOccurrenceListBody(p app.CalendarPage) occurrenceListBody {
	items := make([]occurrenceItemBody, 0, len(p.Items))
	for _, it := range p.Items {
		cat := listItemCategoryBody{ID: it.Category.ID, Name: it.Category.Name}
		if it.Category.Initial != "" {
			cat.Initial = &it.Category.Initial
		}
		b := occurrenceItemBody{
			ScheduleID: it.ScheduleID, OccurrenceStartDate: it.OccurrenceStartDate, Recurring: it.Recurring, Title: it.Title,
			Access: it.Access, Category: cat, Period: toPeriodBody(it.Period), Completed: it.Completed, ProgressStatus: it.ProgressStatus,
		}
		if it.Owner != nil {
			b.Owner = &ownerBody{DisplayName: it.Owner.DisplayName, Initial: it.Owner.Initial}
		}
		items = append(items, b)
	}
	return occurrenceListBody{
		Items: items,
		Meta: occurrenceListMetaBody{
			TimeZone: p.TimeZone, AsOf: p.AsOf, From: p.From, To: p.To,
			IgnoredFilters: ignoredFiltersBody{Sharer: p.IgnoredSharers, Category: p.IgnoredCategories},
		},
	}
}

// calendar는 EP-50 캘린더 회차 조회다. from·to는 필수이고 최대 42일이다. 값의 형식 오류는 422 VALIDATION_FAILED,
// 선택지에 없는 sharer·category 값은 오류가 아니라 meta.ignoredFilters로 알린다(Q-216).
func (h *ScheduleHandler) calendar(c *gin.Context) {
	viewer, ok := memberID(c)
	if !ok {
		return
	}
	page, err := h.schedules.ListCalendarOccurrences(c.Request.Context(), viewer, app.CalendarRequest{
		Sharers: c.QueryArray("sharer"), Categories: c.QueryArray("category"), Statuses: c.QueryArray("status"),
		From: optionalQuery(c, "from"), To: optionalQuery(c, "to"),
	})
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(nethttp.StatusOK, toOccurrenceListBody(page))
}

type sharerOptionBody struct {
	Value       string  `json:"value"`
	DisplayName *string `json:"displayName"`
}

type categoryFilterOwnerBody struct {
	DisplayName string `json:"displayName"`
}

type categoryOptionBody struct {
	ID    uuid.UUID                `json:"id"`
	Name  string                   `json:"name"`
	Owner *categoryFilterOwnerBody `json:"owner"`
}

// scheduleFiltersBody는 ScheduleFilters 응답 본문이다.
type scheduleFiltersBody struct {
	Sharers    []sharerOptionBody   `json:"sharers"`
	Categories []categoryOptionBody `json:"categories"`
}

// filters는 EP-51 필터 선택지다.
func (h *ScheduleHandler) filters(c *gin.Context) {
	viewer, ok := memberID(c)
	if !ok {
		return
	}
	opts, err := h.schedules.GetScheduleFilters(c.Request.Context(), viewer)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	b := scheduleFiltersBody{
		Sharers:    make([]sharerOptionBody, 0, len(opts.Sharers)),
		Categories: make([]categoryOptionBody, 0, len(opts.Categories)),
	}
	for _, s := range opts.Sharers {
		b.Sharers = append(b.Sharers, sharerOptionBody{Value: s.Value, DisplayName: s.DisplayName})
	}
	for _, o := range opts.Categories {
		cb := categoryOptionBody{ID: o.ID, Name: o.Name}
		if o.OwnerDisplayName != nil {
			cb.Owner = &categoryFilterOwnerBody{DisplayName: *o.OwnerDisplayName}
		}
		b.Categories = append(b.Categories, cb)
	}
	c.JSON(nethttp.StatusOK, b)
}
