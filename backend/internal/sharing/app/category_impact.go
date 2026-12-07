package app

import (
	"context"
	"fmt"
	"uuid"

	"tcalendar/backend/internal/sharing/domain"
)

// 카테고리 삭제 영향의 결과 값(EP-33, BR-16, BR-47).
const (
	// ImpactScopeReduced는 범위에서 빠지지만 다른 카테고리가 남아 ACTIVE로 유지된다.
	ImpactScopeReduced = "SCOPE_REDUCED"
	// ImpactRevoked는 범위가 비어 SCOPE_EMPTIED로 철회된다.
	ImpactRevoked = "REVOKED"
)

// ShareImpactItem은 삭제할 카테고리를 범위에 둔 ACTIVE 관계 한 건의 영향이다. REVOKED이면 Remaining이 비어 있다.
type ShareImpactItem struct {
	ShareID   uuid.UUID
	Requester MemberRef
	Result    string
	Remaining []ScopeCategory
}

// CategoryDeletionImpact는 카테고리 삭제가 공유에 미치는 영향이다. 두 목록 모두 nil이 아니다.
type CategoryDeletionImpact struct {
	Shares []ShareImpactItem
	// DefaultSharedWith는 '기본'을 범위에 둔 ACTIVE 관계의 요청자다. 옮겨진 일정이 그 사람에게 보이게 된다(AC-17).
	DefaultSharedWith []MemberRef
}

// CategoryImpactDeps는 CategoryImpact의 의존이다. LoginIDs는 nil이어도 된다.
type CategoryImpactDeps struct {
	Shares     Shares
	Members    Members
	Categories SharerCategories
	LoginIDs   LoginIDs
}

// CategoryImpact는 카테고리 삭제 영향의 공유 부분을 계산한다(UC-07, EP-33, Q-92). 읽기만 하며 조회 시점 기준이다.
// 호출자(일정 컨텍스트의 삭제 영향 조회)의 트랜잭션 안에서 실행한다.
type CategoryImpact struct{ d CategoryImpactDeps }

// NewCategoryImpact는 영향 계산기를 만든다.
func NewCategoryImpact(deps CategoryImpactDeps) *CategoryImpact { return &CategoryImpact{d: deps} }

// ForDeletion은 ownerID의 categoryID를 지울 때의 공유 영향을 돌려준다. defaultCategoryID는 일정이 옮겨질 '기본' 카테고리다.
// 범위에서 그 카테고리를 뺀 결과가 비면 REVOKED, 아니면 남는 범위와 함께 SCOPE_REDUCED다(BR-16, BR-47).
func (c *CategoryImpact) ForDeletion(ctx context.Context, ownerID, categoryID, defaultCategoryID uuid.UUID) (CategoryDeletionImpact, error) {
	out := CategoryDeletionImpact{Shares: []ShareImpactItem{}, DefaultSharedWith: []MemberRef{}}
	active, err := c.d.Shares.ActiveBySharer(ctx, ownerID)
	if err != nil {
		return CategoryDeletionImpact{}, fmt.Errorf("list active shares: %w", err)
	}
	var affected, withDefault []domain.Share
	for _, s := range active {
		if s.Scope.Contains(categoryID) {
			affected = append(affected, s)
		}
		if s.Scope.Contains(defaultCategoryID) {
			withDefault = append(withDefault, s)
		}
	}
	if len(affected) == 0 && len(withDefault) == 0 {
		return out, nil
	}

	ids := make([]uuid.UUID, 0, len(affected)+len(withDefault))
	for _, s := range affected {
		ids = append(ids, s.RequesterID)
	}
	for _, s := range withDefault {
		ids = append(ids, s.RequesterID)
	}
	names, err := c.d.Members.DisplayNames(ctx, ids)
	if err != nil {
		return CategoryDeletionImpact{}, fmt.Errorf("impact requester names: %w", err)
	}
	logins := map[uuid.UUID]string{}
	if c.d.LoginIDs != nil {
		if logins, err = c.d.LoginIDs.LoginIDsOf(ctx, ids); err != nil {
			return CategoryDeletionImpact{}, fmt.Errorf("impact requester login ids: %w", err)
		}
	}
	ref := func(id uuid.UUID) MemberRef {
		var login *string
		if l, ok := logins[id]; ok {
			login = &l
		}
		return memberRef(names, id, login)
	}

	cats, err := c.d.Categories.ListOwned(ctx, ownerID)
	if err != nil {
		return CategoryDeletionImpact{}, fmt.Errorf("list owner categories: %w", err)
	}
	for _, s := range affected {
		rest := s.Scope.Without(categoryID)
		item := ShareImpactItem{ShareID: s.ID, Requester: ref(s.RequesterID), Result: ImpactScopeReduced, Remaining: []ScopeCategory{}}
		if rest.IsEmpty() {
			item.Result = ImpactRevoked
		}
		for _, cat := range cats {
			if rest.Contains(cat.ID) {
				item.Remaining = append(item.Remaining, ScopeCategory{ID: cat.ID, Name: cat.Name, Initial: cat.Initial})
			}
		}
		out.Shares = append(out.Shares, item)
	}
	for _, s := range withDefault {
		out.DefaultSharedWith = append(out.DefaultSharedWith, ref(s.RequesterID))
	}
	return out, nil
}
