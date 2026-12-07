package app

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// getSharedSchedule은 보는 회원이 공유받은 일정의 상세를 읽는다(EP-43, FR-22, FR-27, BR-40, BR-48).
// 일정의 카테고리가 보는 회원의 ACTIVE 공유 범위에 있어야 하고(요청마다 읽음, Q-90) 없거나 범위 밖이면 SCHEDULE_NOT_FOUND다(Q-94).
// loc은 보는 회원의 시간대다. 시각·진행 상태는 보는 회원 시간대로, 회차 시작 일자는 소유자 시간대의 일자로 다룬다. 읽기 전용이라 소유자 표시와
// SHARED_READ_ONLY를 붙이고 카테고리 첫 글자는 주지 않는다(BR-48).
func (s *ScheduleService) getSharedSchedule(ctx context.Context, viewer, id uuid.UUID, loc *time.Location, occurrenceStartDate *localtime.Date) (ScheduleView, error) {
	scopes, err := s.d.ShareScopes.ActiveScopes(ctx, viewer)
	if err != nil {
		return ScheduleView{}, fmt.Errorf("list active share scopes: %w", err)
	}
	var ids []uuid.UUID
	for _, scope := range scopes {
		ids = append(ids, scope.CategoryIDs...)
	}
	if len(ids) == 0 {
		return ScheduleView{}, domain.ErrScheduleNotFound
	}
	sch, err := s.d.Schedules.SharedByID(ctx, ids, id)
	if err != nil {
		return ScheduleView{}, scheduleNotFound("get shared schedule", err)
	}
	// 소유자가 그 공유자인 범위의 카테고리 일정만 인정한다(list.go loadListScope와 같은 기준).
	idx := slices.IndexFunc(scopes, func(sc api.SharedScope) bool {
		return sc.SharerID == sch.OwnerID && slices.Contains(sc.CategoryIDs, sch.CategoryID)
	})
	if idx < 0 {
		return ScheduleView{}, domain.ErrScheduleNotFound
	}
	opts, err := s.d.Schedules.CategoryOptionsByIDs(ctx, []uuid.UUID{sch.CategoryID})
	if err != nil {
		return ScheduleView{}, fmt.Errorf("get shared category: %w", err)
	}
	if len(opts) == 0 { // 그 사이 카테고리가 지워졌다.
		return ScheduleView{}, domain.ErrScheduleNotFound
	}
	cat := opts[0]
	dates, err := s.completionDates(ctx, sch)
	if err != nil {
		return ScheduleView{}, err
	}
	now := s.d.Clock.Now()
	var occ *domain.Occurrence
	if sch.Recurrence != nil {
		o, ok := s.pickOccurrence(sch, occurrenceStartDate, now, loc)
		if occurrenceStartDate != nil && !ok {
			return ScheduleView{}, domain.NewFieldError(domain.FieldOccurrenceStartDate, domain.CodeNotAnOccurrence, nil)
		}
		if ok {
			occ = &o
		}
	}
	v := newScheduleViewAt(sch, domain.Category{ID: cat.ID}, loc, now, occ, occ != nil && slices.Contains(dates, occ.StartDate))
	name := scopes[idx].SharerName
	v.Access = ScheduleAccessSharedReadOnly
	v.Owner = &OwnerView{DisplayName: name, Initial: initialOf(name)}
	v.Category = CategoryRef{ID: cat.ID, Name: cat.Name}
	return v, nil
}
