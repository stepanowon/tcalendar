package app

import (
	"context"
	"fmt"
	"uuid"
)

// SharerOption은 공유자 필터 선택지다(API 설계 SharerOption). '나'는 Value가 `me`이고 DisplayName이 nil이다.
type SharerOption struct {
	Value       string
	DisplayName *string
}

// CategoryFilterOption은 카테고리 필터 선택지다(API 설계 CategoryOption). 내 카테고리는 OwnerDisplayName이 nil이다.
type CategoryFilterOption struct {
	ID               uuid.UUID
	Name             string
	OwnerDisplayName *string
}

// ScheduleFilterOptions는 공유자·카테고리 필터 선택지다(API 설계 ScheduleFilters). 진행 상태 4종은 고정이라 담지 않는다.
type ScheduleFilterOptions struct {
	Sharers    []SharerOption
	Categories []CategoryFilterOption
}

// GetScheduleFilters는 필터 선택지를 읽는다(EP-51, UC-12, UC-13, BR-18, BR-49). 공유자는 '나'가 먼저, 이어서 ACTIVE 공유자이고,
// 카테고리는 내 카테고리('기본' 먼저, 만든 순서) 다음에 공유받은 카테고리다. 공유 범위는 요청마다 읽는다(Q-90).
func (s *ScheduleService) GetScheduleFilters(ctx context.Context, viewerID uuid.UUID) (ScheduleFilterOptions, error) {
	var out ScheduleFilterOptions
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		sc, err := s.loadListScope(ctx, viewerID)
		if err != nil {
			return err
		}
		out = ScheduleFilterOptions{
			Sharers:    []SharerOption{{Value: sharerMe}},
			Categories: make([]CategoryFilterOption, 0, len(sc.own)+len(sc.sharedOrdered)),
		}
		for _, id := range sc.sharers {
			name := sc.names[id]
			out.Sharers = append(out.Sharers, SharerOption{Value: id.String(), DisplayName: &name})
		}
		for _, id := range sc.own {
			out.Categories = append(out.Categories, CategoryFilterOption{ID: id, Name: sc.info[id].Name})
		}
		for _, o := range sc.sharedOrdered {
			name := sc.names[o.OwnerID]
			out.Categories = append(out.Categories, CategoryFilterOption{ID: o.ID, Name: o.Name, OwnerDisplayName: &name})
		}
		return nil
	})
	if err != nil {
		return ScheduleFilterOptions{}, fmt.Errorf("schedule filters: %w", err)
	}
	return out, nil
}
