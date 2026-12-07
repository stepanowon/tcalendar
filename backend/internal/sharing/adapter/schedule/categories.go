// Package schedule는 sharing app의 일정 컨텍스트 포트를 schedule/api 파사드로 구현한다(DEP-03, 아키텍처 5.3·5.4절).
// 보는 회원의 ACTIVE 공유 범위를 schedule에 제공하는 역방향 포트 구현(BE-39)도 이 패키지에 추가한다.
package schedule

import (
	"context"
	"fmt"
	"uuid"

	scheduleapi "tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/sharing/app"
)

var _ app.SharerCategories = (*Categories)(nil)

// Categories는 app.SharerCategories의 schedule/api 구현이다.
type Categories struct{ api scheduleapi.Categories }

// NewCategories는 카테고리 파사드로 공유자 카테고리 포트를 만든다.
func NewCategories(api scheduleapi.Categories) *Categories { return &Categories{api: api} }

func toCategories(in []scheduleapi.CategoryInfo) []app.Category {
	out := make([]app.Category, 0, len(in))
	for _, c := range in {
		out = append(out, app.Category{ID: c.ID, Name: c.Name, IsDefault: c.IsDefault, Initial: c.Initial})
	}
	return out
}

// LockSharedOwned는 소유자의 고른 카테고리에 FOR SHARE를 id 순으로 건다.
func (c *Categories) LockSharedOwned(ctx context.Context, ownerID uuid.UUID, ids []uuid.UUID) ([]app.Category, error) {
	if len(ids) == 0 {
		return []app.Category{}, nil
	}
	got, err := c.api.LockSharedOwned(ctx, ownerID, ids)
	if err != nil {
		return nil, fmt.Errorf("sharer categories: lock shared: %w", err)
	}
	return toCategories(got), nil
}

// LockAllOwnedForUpdate는 소유자의 모든 카테고리에 FOR UPDATE를 id 순으로 건다.
func (c *Categories) LockAllOwnedForUpdate(ctx context.Context, ownerID uuid.UUID) ([]app.Category, error) {
	got, err := c.api.LockAllOwnedForUpdate(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("sharer categories: lock all: %w", err)
	}
	return toCategories(got), nil
}

// ListOwned는 소유자의 카테고리를 잠금 없이 읽는다.
func (c *Categories) ListOwned(ctx context.Context, ownerID uuid.UUID) ([]app.Category, error) {
	got, err := c.api.ListOwned(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("sharer categories: list: %w", err)
	}
	return toCategories(got), nil
}
