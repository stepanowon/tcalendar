package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

const (
	// CalendarMaxDays는 캘린더 조회 기간의 최대 일수다. from과 to를 모두 센다(Q-220, 월뷰 6주 격자).
	CalendarMaxDays = 42

	// codeQueryPeriodTooLong은 캘린더 조회 기간이 한도를 넘었다(Q-220).
	codeQueryPeriodTooLong = "QUERY_PERIOD_TOO_LONG"
)

// CalendarRequest는 캘린더 회차 조회 요청 값이다(EP-50). 모두 쿼리 문자열 그대로이며 해석·검증은 ListCalendarOccurrences가 한다.
type CalendarRequest struct {
	// Sharers는 공유자 필터(`me` 또는 회원 ID), Categories는 카테고리 ID 필터, Statuses는 회차별 진행 상태 필터다(BR-29).
	Sharers, Categories, Statuses []string
	// From, To는 조회 기간 날짜(YYYY-MM-DD)다. 필수이며 To는 그날을 포함한다.
	From, To *string
}

// CalendarItem은 캘린더의 회차 한 개다(API 설계 OccurrenceItem). 단일 일정은 OccurrenceStartDate가 nil이다.
type CalendarItem struct {
	ScheduleID uuid.UUID
	// OccurrenceStartDate는 반복 회차의 시작 일자(소유자 현지)다. 단일 일정은 nil이다.
	OccurrenceStartDate *string
	// Recurring은 반복 일정의 회차인지다. Access가 OWNER이고 false인 것만 끌 수 있다(BR-23, BR-40).
	Recurring bool
	Title     string
	Access    string
	// Owner는 공유받은 일정의 소유자다. 내 일정은 nil이다.
	Owner *OwnerView
	// Category.Initial은 내 일정만 채운다(BR-17, BR-48). 공유받은 일정은 빈 문자열이다.
	Category       CategoryRef
	Period         PeriodView
	Completed      bool
	ProgressStatus string
}

// CalendarPage는 캘린더 회차 조회 결과다(API 설계 OccurrenceList). 나누지 않는다.
type CalendarPage struct {
	Items []CalendarItem
	// TimeZone은 보는 회원 시간대 이름, AsOf는 진행 상태 판정 시각(보는 회원 오프셋 RFC 3339)이다.
	TimeZone string
	AsOf     string
	// From, To는 해석한 조회 기간 날짜다.
	From, To string
	// IgnoredSharers, IgnoredCategories는 선택지에 없어 빼고 적용한 필터 값이다(Q-216). 없으면 빈 슬라이스다.
	IgnoredSharers, IgnoredCategories []string
}

// parseCalendarRequest는 요청 값을 검증한다. 형식 오류는 모두 모아 필드 오류로 돌려준다(422 VALIDATION_FAILED).
// 기간은 필수이고(REQUIRED), 42일을 넘으면 to의 QUERY_PERIOD_TOO_LONG이다(Q-220).
func parseCalendarRequest(req CalendarRequest) (listFilters, error) {
	f := listFilters{statuses: dedupe(req.Statuses), sharers: dedupe(req.Sharers), categories: dedupe(req.Categories)}
	errs := f.validateValues()
	var required []error
	if req.From == nil {
		required = append(required, domain.NewFieldError(fieldFrom, domain.CodeRequired, nil))
	}
	if req.To == nil {
		required = append(required, domain.NewFieldError(fieldTo, domain.CodeRequired, nil))
	}
	if len(required) > 0 {
		return listFilters{}, errors.Join(append(errs, required...)...)
	}
	periodErrs := parseListPeriod(req.From, req.To, &f)
	errs = append(errs, periodErrs...)
	if len(periodErrs) == 0 && localtime.DaysBetween(*f.from, *f.to)+1 > CalendarMaxDays {
		errs = append(errs, domain.NewFieldError(fieldTo, codeQueryPeriodTooLong, nil))
	}
	if len(errs) > 0 {
		return listFilters{}, errors.Join(errs...)
	}
	return f, nil
}

// ListCalendarOccurrences는 조회 기간과 겹치는 일정을 회차마다 펼쳐 읽는다(EP-50, UC-13, FR-40~FR-43). 조회 기간은 보는 회원
// 시간대의 [from 00:00, to 다음 날 00:00)이고(BR-29), 진행 상태는 회차별로 판정해 상태 필터에 쓴다(BR-25, Q-71).
// 정렬은 시작 오름차순이며 나누지 않는다. 선택지에 없는 sharer·category 값은 빼고 적용한다(Q-216).
func (s *ScheduleService) ListCalendarOccurrences(ctx context.Context, viewerID uuid.UUID, req CalendarRequest) (CalendarPage, error) {
	f, err := parseCalendarRequest(req)
	if err != nil {
		return CalendarPage{}, err
	}
	var out CalendarPage
	err = s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.calendarOccurrences(ctx, viewerID, f)
		return err
	})
	if err != nil {
		return CalendarPage{}, err
	}
	return out, nil
}

func (s *ScheduleService) calendarOccurrences(ctx context.Context, viewer uuid.UUID, f listFilters) (CalendarPage, error) {
	tzName, err := s.d.Owners.TimeZone(ctx, viewer)
	if err != nil {
		return CalendarPage{}, fmt.Errorf("viewer time zone: %w", err)
	}
	loc, err := s.ownerLocation(ctx, viewer)
	if err != nil {
		return CalendarPage{}, err
	}
	scope, err := s.loadListScope(ctx, viewer)
	if err != nil {
		return CalendarPage{}, err
	}
	ids, ignoredSharers, ignoredCategories := scope.resolveFilters(f)

	now := s.d.Clock.Now()
	page := CalendarPage{
		Items: []CalendarItem{}, TimeZone: tzName, AsOf: localtime.FormatOffset(now, loc),
		From: f.from.String(), To: f.to.String(),
		IgnoredSharers: ignoredSharers, IgnoredCategories: ignoredCategories,
	}
	if len(ids) == 0 {
		return page, nil
	}

	start, end := localtime.PeriodRange(*f.from, *f.to, loc)
	period := Period{Start: start, End: end, StartDate: *f.from, EndDate: *f.to}
	candidates, err := s.d.Schedules.CalendarCandidates(ctx, CalendarQuery{CategoryIDs: ids, Period: period})
	if err != nil {
		return CalendarPage{}, fmt.Errorf("list calendar candidates: %w", err)
	}
	done, err := s.calendarCompletions(ctx, candidates, ids, period)
	if err != nil {
		return CalendarPage{}, err
	}

	var rows []calendarRow
	for _, sch := range candidates {
		for _, occ := range sch.Occurrences(start, end, loc) {
			completed := sch.CompletedAt != nil
			if sch.Recurrence != nil {
				_, completed = done[completionKey{sch.ID, occ.StartDate}]
			}
			status := string(domain.OccurrenceProgress(occ, completed, now, loc))
			if len(f.statuses) > 0 && !slices.Contains(f.statuses, status) {
				continue
			}
			rows = append(rows, calendarRow{
				item:  calendarItemView(sch, occ, completed, status, viewer, scope, loc),
				start: occurrenceStart(occ, loc), end: occurrenceEnd(occ, loc),
			})
		}
	}
	slices.SortFunc(rows, func(a, b calendarRow) int {
		return cmp.Or(a.start.Compare(b.start), a.end.Compare(b.end), cmp.Compare(a.item.ScheduleID.String(), b.item.ScheduleID.String()),
			cmp.Compare(deref(a.item.OccurrenceStartDate), deref(b.item.OccurrenceStartDate)))
	})
	for _, r := range rows {
		page.Items = append(page.Items, r.item)
	}
	return page, nil
}

// calendarRow는 정렬 키를 붙인 캘린더 항목이다.
type calendarRow struct {
	item       CalendarItem
	start, end time.Time
}

type completionKey struct {
	schedule uuid.UUID
	date     localtime.Date
}

// calendarCompletions는 후보 반복 일정의 회차 완료 기록을 (일정, 회차 시작 일자) 집합으로 읽는다(BR-24).
func (s *ScheduleService) calendarCompletions(ctx context.Context, candidates []domain.Schedule, categoryIDs []uuid.UUID, period Period) (map[completionKey]struct{}, error) {
	var recurring []uuid.UUID
	for _, c := range candidates {
		if c.Recurrence != nil {
			recurring = append(recurring, c.ID)
		}
	}
	done := map[completionKey]struct{}{}
	if len(recurring) == 0 {
		return done, nil
	}
	rows, err := s.d.Completions.ListForCalendar(ctx, CalendarCompletionQuery{ScheduleIDs: recurring, CategoryIDs: categoryIDs, Period: period})
	if err != nil {
		return nil, fmt.Errorf("list calendar completions: %w", err)
	}
	for _, r := range rows {
		done[completionKey{r.ScheduleID, r.OccurrenceDate}] = struct{}{}
	}
	return done, nil
}

// occurrenceEnd는 회차 종료의 절대 시각이다. 종일 회차는 loc 시간대의 종료일 다음 날 0시다.
func occurrenceEnd(o domain.Occurrence, loc *time.Location) time.Time {
	if o.AllDay {
		return localtime.StartOfDay(o.EndDateAllDay.AddDays(1), loc)
	}
	return o.EndAt
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// calendarItemView는 회차 한 개의 응답 값이다. 공유받은 일정은 소유자 표시와 읽기 전용 접근 구분을 붙이고
// 카테고리 첫 글자는 주지 않는다(BR-17, BR-48).
func calendarItemView(sch domain.Schedule, occ domain.Occurrence, completed bool, status string, viewer uuid.UUID, sc listScope, loc *time.Location) CalendarItem {
	cat := sc.info[sch.CategoryID]
	it := CalendarItem{
		ScheduleID: sch.ID, Recurring: sch.Recurrence != nil, Title: sch.Title.String(), Access: ScheduleAccessOwner,
		Category: CategoryRef{ID: cat.ID, Name: cat.Name},
		Period:   occurrencePeriodView(occ, loc), Completed: completed, ProgressStatus: status,
	}
	if it.Recurring {
		it.OccurrenceStartDate = strPtr(occ.StartDate.String())
	}
	if sch.OwnerID == viewer {
		it.Category.Initial = initialOf(cat.Name)
		return it
	}
	name := sc.names[sch.OwnerID]
	it.Access = ScheduleAccessSharedReadOnly
	it.Owner = &OwnerView{DisplayName: name, Initial: initialOf(name)}
	return it
}
