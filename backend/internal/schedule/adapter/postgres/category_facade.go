package postgres

import (
	"context"
	"fmt"
	"uuid"

	"tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
)

var _ api.Categories = (*CategoryFacade)(nil)

// CategoryFacade는 api.Categories의 구현이다(공유 컨텍스트가 카테고리를 확인·잠금한다, 아키텍처 5.3·5.4절, DEP-03).
// schedule/api는 schedule/app을 가져올 수 없어(Q-302) 구현을 api가 아니라 adapter에 두고, 카테고리 저장소 포트를 감싼다.
type CategoryFacade struct{ cats app.Categories }

// NewCategoryFacade는 카테고리 저장소 포트로 파사드를 만든다.
func NewCategoryFacade(cats app.Categories) *CategoryFacade { return &CategoryFacade{cats: cats} }

func toInfos(cs []domain.Category) []api.CategoryInfo {
	out := make([]api.CategoryInfo, 0, len(cs))
	for _, c := range cs {
		out = append(out, api.CategoryInfo{ID: c.ID, Name: c.Name.String(), IsDefault: c.IsDefault, Initial: domain.CategoryInitial(c.Name)})
	}
	return out
}

// LockSharedOwned는 소유자의 고른 카테고리에 FOR SHARE를 id 순으로 건다.
func (f *CategoryFacade) LockSharedOwned(ctx context.Context, ownerID uuid.UUID, ids []uuid.UUID) ([]api.CategoryInfo, error) {
	cs, err := f.cats.LockShared(ctx, ownerID, ids)
	if err != nil {
		return nil, fmt.Errorf("category facade: lock shared: %w", err)
	}
	return toInfos(cs), nil
}

// LockAllOwnedForUpdate는 소유자의 모든 카테고리에 FOR UPDATE를 id 순으로 건다.
func (f *CategoryFacade) LockAllOwnedForUpdate(ctx context.Context, ownerID uuid.UUID) ([]api.CategoryInfo, error) {
	cs, err := f.cats.LockAllForUpdate(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("category facade: lock all: %w", err)
	}
	return toInfos(cs), nil
}

// ListOwned는 소유자의 카테고리를 잠금 없이 읽는다.
func (f *CategoryFacade) ListOwned(ctx context.Context, ownerID uuid.UUID) ([]api.CategoryInfo, error) {
	sums, err := f.cats.ListByOwner(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("category facade: list: %w", err)
	}
	out := make([]api.CategoryInfo, 0, len(sums))
	for _, s := range sums {
		out = append(out, api.CategoryInfo{ID: s.ID, Name: s.Name.String(), IsDefault: s.IsDefault, Initial: domain.CategoryInitial(s.Name)})
	}
	return out, nil
}
