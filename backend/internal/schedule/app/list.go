package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// ScheduleAccessSharedReadOnly는 공유받은 일정의 접근 구분이다(API 설계 ScheduleAccess, BR-40).
const ScheduleAccessSharedReadOnly = "SHARED_READ_ONLY"

// 목록 조회 필드 이름(API 설계 EP-40 쿼리 파라미터)과 필터 값.
const (
	fieldSharer   = "sharer"
	fieldCategory = "category"
	fieldStatus   = "status"
	fieldFrom     = "from"
	fieldTo       = "to"
	fieldSort     = "sort"

	// sharerMe는 공유자 필터에서 '나'를 뜻하는 값이다(BR-49).
	sharerMe = "me"

	// codeQueryPeriodInvalid는 from > to이거나 from·to 중 하나만 있다(BR-29).
	codeQueryPeriodInvalid = "QUERY_PERIOD_INVALID"
)

// ScheduleListRequest는 일정 목록 조회 요청 값이다(EP-40). 모두 쿼리 문자열 그대로이며 해석·검증은 ListSchedules가 한다.
type ScheduleListRequest struct {
	// Sharers는 공유자 필터다. `me` 또는 공유자 회원 ID. 여러 값은 OR(BR-49).
	Sharers []string
	// Categories는 카테고리 ID 필터다. 여러 값은 OR(BR-18).
	Categories []string
	// Statuses는 진행 상태 필터다. 여러 값은 OR(BR-29).
	Statuses []string
	// From, To는 조회 기간 날짜(YYYY-MM-DD)다. 둘 다 nil이거나 둘 다 있어야 한다. To는 그날을 포함한다(Q-86).
	From, To *string
	// Sort가 비면 startAsc다.
	Sort string
	// Cursor는 이전 응답의 NextCursor다. 비면 첫 쪽이다.
	Cursor string
}

// ScheduleListPage는 일정 목록 한 쪽이다(API 설계 ScheduleList). NextCursor가 빈 문자열이면 끝이다.
type ScheduleListPage struct {
	// Items의 각 항목은 ScheduleSummary 필드만 채운다(Memo, Occurrence, Completed는 비어 있다). 공유받은 일정의
	// Category.Initial은 빈 문자열이다(BR-48).
	Items      []ScheduleView
	NextCursor string
	// TimeZone은 보는 회원 시간대 이름, AsOf는 진행 상태 판정 기준 시각(보는 회원 오프셋 RFC 3339)이다.
	TimeZone string
	AsOf     string
	Sort     ScheduleSort
	// IgnoredSharers, IgnoredCategories는 선택지에 없어 빼고 적용한 필터 값이다(Q-216). 없으면 빈 슬라이스다.
	IgnoredSharers    []string
	IgnoredCategories []string
}

// listFilters는 검증을 마친 요청이다.
type listFilters struct {
	sort       ScheduleSort
	statuses   []string
	sharers    []string // 요청 순서, 중복 제거, 원문
	categories []string
	from, to   *localtime.Date
}

var validProgress = []string{
	string(domain.ProgressNotStarted), string(domain.ProgressInProgress),
	string(domain.ProgressCompleted), string(domain.ProgressOverdue),
}

func formatInvalid(field string) error {
	return domain.NewFieldError(field, domain.CodeFormatInvalid, nil)
}

// dedupe는 순서를 지키며 중복을 뺀다.
func dedupe(v []string) []string {
	out := make([]string, 0, len(v))
	for _, s := range v {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// parseListRequest는 요청 값을 검증한다. 형식 오류는 모두 모아 필드 오류로 돌려준다(422 VALIDATION_FAILED).
func parseListRequest(req ScheduleListRequest) (listFilters, error) {
	f := listFilters{
		sort: SortStartAsc, statuses: dedupe(req.Statuses), sharers: dedupe(req.Sharers), categories: dedupe(req.Categories),
	}
	var errs []error
	switch ScheduleSort(req.Sort) {
	case "":
	case SortStartAsc, SortStartDesc, SortEndAsc:
		f.sort = ScheduleSort(req.Sort)
	default:
		errs = append(errs, formatInvalid(fieldSort))
	}
	errs = append(errs, f.validateValues()...)
	errs = append(errs, parseListPeriod(req.From, req.To, &f)...)
	if len(errs) > 0 {
		return listFilters{}, errors.Join(errs...)
	}
	return f, nil
}

// validateValues는 진행 상태·공유자·카테고리 필터 값의 형식을 확인한다(EP-40, EP-50 공통). 오류가 없으면 nil이다.
func (f listFilters) validateValues() []error {
	var errs []error
	if slices.ContainsFunc(f.statuses, func(s string) bool { return !slices.Contains(validProgress, s) }) {
		errs = append(errs, formatInvalid(fieldStatus))
	}
	if slices.ContainsFunc(f.sharers, func(s string) bool { _, err := uuid.Parse(s); return s != sharerMe && err != nil }) {
		errs = append(errs, formatInvalid(fieldSharer))
	}
	if slices.ContainsFunc(f.categories, func(s string) bool { _, err := uuid.Parse(s); return err != nil }) {
		errs = append(errs, formatInvalid(fieldCategory))
	}
	return errs
}

// parseListPeriod는 from·to를 읽는다. 하나만 있거나 from > to이면 QUERY_PERIOD_INVALID다(BR-29).
func parseListPeriod(fromRaw, toRaw *string, f *listFilters) []error {
	if fromRaw == nil && toRaw == nil {
		return nil
	}
	if fromRaw == nil || toRaw == nil {
		missing := fieldFrom
		if toRaw == nil {
			missing = fieldTo
		}
		return []error{domain.NewFieldError(missing, codeQueryPeriodInvalid, nil)}
	}
	var errs []error
	from, err := localtime.ParseDate(*fromRaw)
	if err != nil {
		errs = append(errs, formatInvalid(fieldFrom))
	}
	to, err := localtime.ParseDate(*toRaw)
	if err != nil {
		errs = append(errs, formatInvalid(fieldTo))
	}
	if len(errs) > 0 {
		return errs
	}
	if to.Before(from) {
		return []error{domain.NewFieldError(fieldTo, codeQueryPeriodInvalid, nil)}
	}
	f.from, f.to = &from, &to
	return nil
}

// listScope는 보는 회원이 고를 수 있는 선택지(내 카테고리 + ACTIVE 공유 범위)다(BR-18, BR-49).
type listScope struct {
	// own은 내 카테고리 ID, shared는 공유자별 공유받은 카테고리 ID, sharers는 공유자 ID(오름차순)다.
	own     []uuid.UUID
	shared  map[uuid.UUID][]uuid.UUID
	sharers []uuid.UUID
	// info는 카테고리 ID별 이름과 소유자, names는 공유자 표시 이름이다.
	info  map[uuid.UUID]CategoryOption
	names map[uuid.UUID]string
	// sharedOrdered는 인정된 공유받은 카테고리를 저장소가 준 순서(소유자, '기본', 만든 순서)로 담는다(EP-51).
	sharedOrdered []CategoryOption
}

// loadListScope는 선택지를 읽는다. 공유 범위는 요청마다 읽고(Q-90), 실제로 있는 카테고리만 남긴다.
func (s *ScheduleService) loadListScope(ctx context.Context, viewer uuid.UUID) (listScope, error) {
	sc := listScope{
		shared: map[uuid.UUID][]uuid.UUID{}, info: map[uuid.UUID]CategoryOption{}, names: map[uuid.UUID]string{},
	}
	mine, err := s.d.Schedules.OwnerCategoryOptions(ctx, viewer)
	if err != nil {
		return sc, fmt.Errorf("list own category options: %w", err)
	}
	for _, o := range mine {
		sc.own = append(sc.own, o.ID)
		sc.info[o.ID] = o
	}
	scopes, err := s.d.ShareScopes.ActiveScopes(ctx, viewer)
	if err != nil {
		return sc, fmt.Errorf("list active share scopes: %w", err)
	}
	var ids []uuid.UUID
	for _, scope := range scopes {
		ids = append(ids, scope.CategoryIDs...)
	}
	opts, err := s.d.Schedules.CategoryOptionsByIDs(ctx, ids)
	if err != nil {
		return sc, fmt.Errorf("list shared category options: %w", err)
	}
	byID := make(map[uuid.UUID]CategoryOption, len(opts))
	for _, o := range opts {
		byID[o.ID] = o
	}
	for _, scope := range scopes {
		sc.sharers = append(sc.sharers, scope.SharerID)
		sc.names[scope.SharerID] = scope.SharerName
		for _, id := range scope.CategoryIDs {
			// 소유자가 그 공유자인 카테고리만 인정한다(다른 사람의 카테고리를 범위에 끼워 넣을 수 없다).
			if o, ok := byID[id]; ok && o.OwnerID == scope.SharerID {
				sc.shared[scope.SharerID] = append(sc.shared[scope.SharerID], id)
				sc.info[id] = o
			}
		}
	}
	for _, o := range opts {
		if slices.Contains(sc.shared[o.OwnerID], o.ID) {
			sc.sharedOrdered = append(sc.sharedOrdered, o)
		}
	}
	return sc, nil
}

// resolveFilters는 필터를 선택지에 맞춰 보이는 카테고리 집합으로 바꾼다. 선택지에 없는 값은 빼고 적용하며
// 뺀 값을 돌려준다(Q-216). 한 종류의 값이 모두 빠지면 그 종류는 전체다. 종류 사이는 AND, 같은 종류 안은 OR이다(BR-29).
func (sc listScope) resolveFilters(f listFilters) (ids []uuid.UUID, ignoredSharers, ignoredCategories []string) {
	ignoredSharers, ignoredCategories = []string{}, []string{}

	allowed := slices.Clone(sc.own)
	for _, sharer := range sc.sharers {
		allowed = append(allowed, sc.shared[sharer]...)
	}

	if len(f.sharers) > 0 {
		var picked []uuid.UUID
		for _, raw := range f.sharers {
			if raw == sharerMe {
				picked = append(picked, sc.own...)
				continue
			}
			id, _ := uuid.Parse(raw) // parseListRequest가 형식을 확인했다.
			if !slices.Contains(sc.sharers, id) {
				ignoredSharers = append(ignoredSharers, raw)
				continue
			}
			picked = append(picked, sc.shared[id]...)
		}
		if len(ignoredSharers) < len(f.sharers) {
			allowed = picked
		}
	}

	if len(f.categories) > 0 {
		var picked []uuid.UUID
		for _, raw := range f.categories {
			id, _ := uuid.Parse(raw)
			if _, ok := sc.info[id]; !ok {
				ignoredCategories = append(ignoredCategories, raw)
				continue
			}
			picked = append(picked, id)
		}
		if len(ignoredCategories) < len(f.categories) {
			allowed = slices.DeleteFunc(allowed, func(id uuid.UUID) bool { return !slices.Contains(picked, id) })
		}
	}
	return allowed, ignoredSharers, ignoredCategories
}

// ListSchedules는 일정 목록 한 쪽(100건)을 읽는다(EP-40, UC-12, FR-30~FR-35). 내 일정과 공유받은 일정을 반복 일정도 1건으로
// 모아(BR-27) 필터·정렬한다. 조회 기간은 보는 회원 시간대의 [from 00:00, to 다음 날 00:00)이고(Q-86), 진행 상태는
// 첫 쪽의 판정 시각(asOf)으로 모든 쪽을 판정한다(Q-205). 커서는 서명되어 있어 손상·조건 변경은 ErrInvalidCursor다.
func (s *ScheduleService) ListSchedules(ctx context.Context, viewerID uuid.UUID, req ScheduleListRequest) (ScheduleListPage, error) {
	f, err := parseListRequest(req)
	if err != nil {
		return ScheduleListPage{}, err
	}
	var out ScheduleListPage
	err = s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.listSchedules(ctx, viewerID, req, f)
		return err
	})
	if err != nil {
		return ScheduleListPage{}, err
	}
	return out, nil
}

func (s *ScheduleService) listSchedules(ctx context.Context, viewer uuid.UUID, req ScheduleListRequest, f listFilters) (ScheduleListPage, error) {
	tzName, err := s.d.Owners.TimeZone(ctx, viewer)
	if err != nil {
		return ScheduleListPage{}, fmt.Errorf("viewer time zone: %w", err)
	}
	loc, err := s.ownerLocation(ctx, viewer)
	if err != nil {
		return ScheduleListPage{}, err
	}

	cond := listConditions{
		viewer: viewer, timeZone: tzName, sort: f.sort,
		statuses: f.statuses, sharers: f.sharers, categories: f.categories,
	}
	if f.from != nil {
		cond.from, cond.to = f.from.String(), f.to.String()
	}
	codec := cursorCodec{key: s.d.CursorKey}
	asOf := s.d.Clock.Now()
	var cursor *ScheduleCursor
	if req.Cursor != "" {
		cur, at, err := codec.decode(req.Cursor, cond.fingerprint())
		if err != nil {
			return ScheduleListPage{}, err
		}
		cursor, asOf = &cur, at
	}

	scope, err := s.loadListScope(ctx, viewer)
	if err != nil {
		return ScheduleListPage{}, err
	}
	ids, ignoredSharers, ignoredCategories := scope.resolveFilters(f)

	page := ScheduleListPage{
		Items: []ScheduleView{}, TimeZone: tzName, AsOf: localtime.FormatOffset(asOf, loc), Sort: f.sort,
		IgnoredSharers: ignoredSharers, IgnoredCategories: ignoredCategories,
	}
	if len(ids) == 0 {
		return page, nil
	}

	q := ScheduleListQuery{
		CategoryIDs: ids, Sort: f.sort, Statuses: f.statuses, Cursor: cursor, TimeZone: tzName,
		Now: asOf, Today: localtime.ToLocal(asOf, loc).Date,
	}
	if f.from != nil {
		start, end := localtime.PeriodRange(*f.from, *f.to, loc)
		q.Period = &Period{Start: start, End: end, StartDate: *f.from, EndDate: *f.to}
	}
	kept, err := s.readListItems(ctx, q, loc)
	if err != nil {
		return ScheduleListPage{}, err
	}

	if len(kept) > ScheduleListLimit {
		kept = kept[:ScheduleListLimit]
		last := kept[len(kept)-1]
		page.NextCursor, err = codec.encode(ScheduleCursor{Start: last.SortStart, End: last.SortEnd, ID: last.Schedule.ID}, asOf, cond.fingerprint())
		if err != nil {
			return ScheduleListPage{}, err
		}
	}
	for _, it := range kept {
		page.Items = append(page.Items, listItemView(it, viewer, scope, loc))
	}
	return page, nil
}

// readListItems는 저장소에서 목록을 읽어 한 쪽과 다음 쪽 표시(100건 + 1)를 채운다. 기간을 지정하면 반복 일정은 판정 구간으로
// 넓게 걸러 오므로 겹치는 회차가 실제로 있는지 확인해 없으면 빼고, 101건이 차거나 끝날 때까지 이어서 읽는다(데이터 모델 8.2절).
func (s *ScheduleService) readListItems(ctx context.Context, q ScheduleListQuery, loc *time.Location) ([]ScheduleListItem, error) {
	var kept []ScheduleListItem
	for {
		rows, err := s.d.Schedules.List(ctx, q)
		if err != nil {
			return nil, fmt.Errorf("list schedules: %w", err)
		}
		for _, it := range rows {
			if q.Period == nil || it.Schedule.Recurrence == nil ||
				len(it.Schedule.Occurrences(q.Period.Start, q.Period.End, loc)) > 0 {
				kept = append(kept, it)
			}
		}
		if len(rows) <= ScheduleListLimit || len(kept) > ScheduleListLimit {
			return kept, nil
		}
		last := rows[len(rows)-1]
		q.Cursor = &ScheduleCursor{Start: last.SortStart, End: last.SortEnd, ID: last.Schedule.ID}
	}
}

// listItemView는 목록 한 행의 응답 값이다. 공유받은 일정은 소유자 표시와 읽기 전용 접근 구분을 붙이고
// 카테고리 첫 글자는 주지 않는다(BR-48, Q-156).
func listItemView(it ScheduleListItem, viewer uuid.UUID, sc listScope, loc *time.Location) ScheduleView {
	s := it.Schedule
	cat := sc.info[s.CategoryID]
	v := ScheduleView{
		ID: s.ID, Title: s.Title.String(), Access: ScheduleAccessOwner,
		Category:       CategoryRef{ID: cat.ID, Name: cat.Name},
		Period:         periodViewOf(s.Period, loc),
		Recurrence:     recurrenceViewOf(s.Recurrence),
		ProgressStatus: it.ProgressStatus,
	}
	if s.OwnerID == viewer {
		v.Category.Initial = initialOf(cat.Name)
		return v
	}
	name := sc.names[s.OwnerID]
	v.Access = ScheduleAccessSharedReadOnly
	v.Owner = &OwnerView{DisplayName: name, Initial: initialOf(name)}
	return v
}

// initialOf는 이름의 첫 사용자 인지 문자다(BR-17). 이름은 길이 제한 안으로 잘라 읽으며 첫 글자에는 영향이 없다.
func initialOf(name string) string {
	rs := []rune(strings.TrimSpace(name))
	if len(rs) > domain.CategoryNameMaxLen {
		rs = rs[:domain.CategoryNameMaxLen]
	}
	n, err := domain.NewCategoryName(string(rs))
	if err != nil {
		return ""
	}
	return domain.CategoryInitial(n)
}
