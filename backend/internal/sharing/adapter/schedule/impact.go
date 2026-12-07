package schedule

import (
	"context"
	"fmt"
	"uuid"

	scheduleapi "tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/sharing/app"
)

// ImpactCalculator는 공유 영향 계산에 쓰는 sharing/app 서비스다.
type ImpactCalculator interface {
	ForDeletion(ctx context.Context, ownerID, categoryID, defaultCategoryID uuid.UUID) (app.CategoryDeletionImpact, error)
}

// CategoryImpacts는 schedule/app의 CategoryShareImpacts 포트를 schedule/api 경계 타입으로 구현한다(역방향, DEP-03, Q-92).
// 조립 루트가 scheduleapp.CategoriesDeps.Shares에 넣어 M1의 빈 구현(NoShareImpact)을 바꾼다.
type CategoryImpacts struct{ calc ImpactCalculator }

// NewCategoryImpacts는 영향 계산기로 어댑터를 만든다.
func NewCategoryImpacts(calc ImpactCalculator) *CategoryImpacts { return &CategoryImpacts{calc: calc} }

// ForDeletion은 카테고리 삭제가 공유에 미치는 영향을 경계 타입으로 돌려준다.
func (c *CategoryImpacts) ForDeletion(ctx context.Context, ownerID, categoryID, defaultCategoryID uuid.UUID) (scheduleapi.ShareImpact, error) {
	got, err := c.calc.ForDeletion(ctx, ownerID, categoryID, defaultCategoryID)
	if err != nil {
		return scheduleapi.ShareImpact{}, fmt.Errorf("category share impact: %w", err)
	}
	out := scheduleapi.ShareImpact{
		ShareImpacts:              make([]scheduleapi.CategoryShareImpact, 0, len(got.Shares)),
		DefaultCategorySharedWith: make([]scheduleapi.MemberRef, 0, len(got.DefaultSharedWith)),
	}
	for _, s := range got.Shares {
		rest := make([]scheduleapi.CategoryRef, 0, len(s.Remaining))
		for _, r := range s.Remaining {
			rest = append(rest, scheduleapi.CategoryRef{ID: r.ID, Name: r.Name, Initial: r.Initial})
		}
		out.ShareImpacts = append(out.ShareImpacts, scheduleapi.CategoryShareImpact{
			ShareID: s.ShareID, Requester: toMemberRef(s.Requester), Result: s.Result, RemainingScope: rest,
		})
	}
	for _, m := range got.DefaultSharedWith {
		out.DefaultCategorySharedWith = append(out.DefaultCategorySharedWith, toMemberRef(m))
	}
	return out, nil
}

func toMemberRef(m app.MemberRef) scheduleapi.MemberRef {
	return scheduleapi.MemberRef{DisplayName: m.DisplayName, LoginID: m.LoginID, Withdrawn: m.Withdrawn}
}
