package postgres

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/sharing/adapter/postgres/sqlc"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

// ShareRepository는 app.Shares의 PostgreSQL 구현이다. 관계와 범위 행을 한 저장소가 다룬다(Q-183).
type ShareRepository struct{ tx *db.TxManager }

// NewShareRepository는 공유 관계·범위 저장소를 만든다.
func NewShareRepository(tx *db.TxManager) *ShareRepository { return &ShareRepository{tx: tx} }

// withScopes는 관계 행에 범위 카테고리 ID를 한 번의 쿼리로 붙여 도메인 값으로 바꾼다.
func withScopes(ctx context.Context, q *sqlc.Queries, op string, rows []sqlc.Share) ([]domain.Share, error) {
	out := make([]domain.Share, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	scopeRows, err := q.ListShareScopeCategoriesByShareIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("%s: scopes: %w", op, err)
	}
	byShare := make(map[uuid.UUID][]uuid.UUID, len(rows))
	for _, s := range scopeRows {
		byShare[s.ShareID] = append(byShare[s.ShareID], s.CategoryID)
	}
	for _, r := range rows {
		out = append(out, toShare(r, byShare[r.ID]))
	}
	return out, nil
}

func (r *ShareRepository) many(ctx context.Context, op string,
	get func(*sqlc.Queries) ([]sqlc.Share, error)) ([]domain.Share, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rows, err := get(q)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	return withScopes(ctx, q, op, rows)
}

func (r *ShareRepository) one(ctx context.Context, op string,
	get func(*sqlc.Queries) (sqlc.Share, error)) (domain.Share, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return domain.Share{}, fmt.Errorf("%s: %w", op, err)
	}
	row, err := get(q)
	if err != nil {
		return domain.Share{}, wrap(op, err)
	}
	shares, err := withScopes(ctx, q, op, []sqlc.Share{row})
	if err != nil {
		return domain.Share{}, err
	}
	return shares[0], nil
}

// Create는 ACTIVE 관계와 범위 행을 저장한다.
func (r *ShareRepository) Create(ctx context.Context, s domain.Share) error {
	const op = "create share"
	if s.Scope.IsEmpty() {
		return fmt.Errorf("%s: %w", op, domain.NewFieldError(domain.FieldCategoryIDs, domain.CodeShareScopeEmpty, nil))
	}
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	if _, err := q.CreateShare(ctx, sqlc.CreateShareParams{
		ID: s.ID, RequesterID: s.RequesterID, SharerID: s.SharerID, Now: s.StartedAt,
	}); err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.InsertShareScopeCategories(ctx, sqlc.InsertShareScopeCategoriesParams{
		ShareID: s.ID, SharerID: s.SharerID, CategoryIds: s.Scope.IDs(),
	})
	if err != nil {
		return fmt.Errorf("%s: scope: %w", op, err)
	}
	if int(n) != s.Scope.Len() {
		return fmt.Errorf("%s: scope rows %d, want %d", op, n, s.Scope.Len())
	}
	return nil
}

// LockActiveOfPair는 같은 방향 쌍의 ACTIVE 관계에 FOR UPDATE를 건다.
func (r *ShareRepository) LockActiveOfPair(ctx context.Context, requesterID, sharerID uuid.UUID) (domain.Share, error) {
	return r.one(ctx, "lock active share of pair", func(q *sqlc.Queries) (sqlc.Share, error) {
		return q.LockActiveShareOfPairForUpdate(ctx, sqlc.LockActiveShareOfPairForUpdateParams{RequesterID: requesterID, SharerID: sharerID})
	})
}

// LockAsSharer는 공유자 조건으로 관계에 FOR UPDATE를 건다.
func (r *ShareRepository) LockAsSharer(ctx context.Context, sharerID, id uuid.UUID) (domain.Share, error) {
	return r.one(ctx, "lock share as sharer", func(q *sqlc.Queries) (sqlc.Share, error) {
		return q.LockShareAsSharerForUpdate(ctx, sqlc.LockShareAsSharerForUpdateParams{ID: id, SharerID: sharerID})
	})
}

// LockAsRequester는 요청자 조건으로 관계에 FOR UPDATE를 건다.
func (r *ShareRepository) LockAsRequester(ctx context.Context, requesterID, id uuid.UUID) (domain.Share, error) {
	return r.one(ctx, "lock share as requester", func(q *sqlc.Queries) (sqlc.Share, error) {
		return q.LockShareAsRequesterForUpdate(ctx, sqlc.LockShareAsRequesterForUpdateParams{ID: id, RequesterID: requesterID})
	})
}

// ReplaceScope는 범위 행을 s.Scope로 교체하고 갱신 시각을 저장한다. 관계를 먼저 갱신해 ACTIVE가 아니면 바로 ErrNotChanged다.
func (r *ShareRepository) ReplaceScope(ctx context.Context, s domain.Share) error {
	const op = "replace share scope"
	if s.Scope.IsEmpty() {
		return fmt.Errorf("%s: %w", op, domain.NewFieldError(domain.FieldCategoryIDs, domain.CodeShareScopeEmpty, nil))
	}
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	touched, err := q.TouchShare(ctx, sqlc.TouchShareParams{Now: s.UpdatedAt, ID: s.ID})
	if err := expectOne(op, touched, err); err != nil {
		return err
	}
	if _, err := q.DeleteShareScopeCategories(ctx, s.ID); err != nil {
		return fmt.Errorf("%s: delete: %w", op, err)
	}
	n, err := q.InsertShareScopeCategories(ctx, sqlc.InsertShareScopeCategoriesParams{
		ShareID: s.ID, SharerID: s.SharerID, CategoryIds: s.Scope.IDs(),
	})
	if err != nil {
		return fmt.Errorf("%s: insert: %w", op, err)
	}
	if int(n) != s.Scope.Len() {
		return fmt.Errorf("%s: scope rows %d, want %d", op, n, s.Scope.Len())
	}
	return nil
}

// Revoke는 철회된 관계 값을 저장한다. 범위 행을 먼저 지우고 상태를 바꾼다(Q-183).
func (r *ShareRepository) Revoke(ctx context.Context, s domain.Share) error {
	const op = "revoke share"
	if s.Status != domain.ShareRevoked || s.RevokedAt == nil || s.RevokeReason == nil {
		return fmt.Errorf("%s: share %s is not revoked in memory", op, s.ID)
	}
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	if _, err := q.DeleteShareScopeCategories(ctx, s.ID); err != nil {
		return fmt.Errorf("%s: delete scope: %w", op, err)
	}
	n, err := q.RevokeShare(ctx, sqlc.RevokeShareParams{Now: *s.RevokedAt, RevokeReason: string(*s.RevokeReason), ID: s.ID})
	return expectOne(op, n, err)
}

// ActiveByRequester는 내가 요청자인 ACTIVE 관계다.
func (r *ShareRepository) ActiveByRequester(ctx context.Context, requesterID uuid.UUID) ([]domain.Share, error) {
	return r.many(ctx, "list active shares by requester", func(q *sqlc.Queries) ([]sqlc.Share, error) {
		return q.ListActiveSharesByRequester(ctx, requesterID)
	})
}

// ActiveBySharer는 내가 공유자인 ACTIVE 관계다.
func (r *ShareRepository) ActiveBySharer(ctx context.Context, sharerID uuid.UUID) ([]domain.Share, error) {
	return r.many(ctx, "list active shares by sharer", func(q *sqlc.Queries) ([]sqlc.Share, error) {
		return q.ListActiveSharesBySharer(ctx, sharerID)
	})
}

// RevokedByRequester는 내가 요청자인 철회 기록이다.
func (r *ShareRepository) RevokedByRequester(ctx context.Context, requesterID uuid.UUID) ([]domain.Share, error) {
	return r.many(ctx, "list revoked shares by requester", func(q *sqlc.Queries) ([]sqlc.Share, error) {
		return q.ListRevokedSharesByRequester(ctx, requesterID)
	})
}

// ActiveScopesOfRequester는 보는 회원이 공유받는 ACTIVE 범위를 공유자별로 묶는다.
func (r *ShareRepository) ActiveScopesOfRequester(ctx context.Context, requesterID uuid.UUID) ([]app.ScopeOfSharer, error) {
	const op = "list active scopes of requester"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rows, err := q.ListActiveShareScopesByRequester(ctx, requesterID)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	out := make([]app.ScopeOfSharer, 0)
	for _, row := range rows {
		if n := len(out); n > 0 && out[n-1].ShareID == row.ShareID {
			out[n-1].CategoryIDs = append(out[n-1].CategoryIDs, row.CategoryID)
			continue
		}
		out = append(out, app.ScopeOfSharer{ShareID: row.ShareID, SharerID: row.SharerID, CategoryIDs: []uuid.UUID{row.CategoryID}})
	}
	return out, nil
}

// LockActiveByScopeCategory는 카테고리를 범위에 가진 ACTIVE 관계에 id 순으로 FOR UPDATE를 건다.
func (r *ShareRepository) LockActiveByScopeCategory(ctx context.Context, sharerID, categoryID uuid.UUID) ([]domain.Share, error) {
	return r.many(ctx, "lock active shares by scope category", func(q *sqlc.Queries) ([]sqlc.Share, error) {
		return q.LockActiveSharesByScopeCategoryForUpdate(ctx, sqlc.LockActiveSharesByScopeCategoryForUpdateParams{SharerID: sharerID, CategoryID: categoryID})
	})
}

// RemoveCategoryFromScopes는 카테고리를 모든 관계의 범위에서 뺀다.
func (r *ShareRepository) RemoveCategoryFromScopes(ctx context.Context, sharerID, categoryID uuid.UUID) (int64, error) {
	const op = "remove category from share scopes"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.DeleteShareScopeCategoryFromAllShares(ctx, sqlc.DeleteShareScopeCategoryFromAllSharesParams{CategoryID: categoryID, SharerID: sharerID})
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return n, nil
}

// RevokeWithEmptyScope는 범위가 빈 관계를 SCOPE_EMPTIED로 철회하고 철회한 관계를 돌려준다.
func (r *ShareRepository) RevokeWithEmptyScope(ctx context.Context, shareIDs []uuid.UUID, now time.Time) ([]domain.Share, error) {
	return r.many(ctx, "revoke shares with empty scope", func(q *sqlc.Queries) ([]sqlc.Share, error) {
		return q.RevokeSharesWithEmptyScope(ctx, sqlc.RevokeSharesWithEmptyScopeParams{Now: now, ShareIds: shareIDs})
	})
}

// LockActiveOfMember는 탈퇴 회원의 ACTIVE 관계에 id 순으로 FOR UPDATE를 건다.
func (r *ShareRepository) LockActiveOfMember(ctx context.Context, memberID uuid.UUID) ([]domain.Share, error) {
	return r.many(ctx, "lock active shares of member", func(q *sqlc.Queries) ([]sqlc.Share, error) {
		return q.LockActiveSharesOfMemberForUpdate(ctx, memberID)
	})
}

// DeleteScopesOfMember는 탈퇴 회원의 관계 범위 행을 모두 지운다.
func (r *ShareRepository) DeleteScopesOfMember(ctx context.Context, memberID uuid.UUID) (int64, error) {
	const op = "delete share scopes of member"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.DeleteShareScopeCategoriesOfMember(ctx, memberID)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return n, nil
}

// RevokeActiveOfMember는 탈퇴 회원의 ACTIVE 관계를 MEMBER_WITHDRAWN으로 철회한다.
func (r *ShareRepository) RevokeActiveOfMember(ctx context.Context, memberID uuid.UUID, now time.Time) ([]domain.Share, error) {
	return r.many(ctx, "revoke active shares of member", func(q *sqlc.Queries) ([]sqlc.Share, error) {
		return q.RevokeActiveSharesOfMember(ctx, sqlc.RevokeActiveSharesOfMemberParams{Now: now, MemberID: memberID})
	})
}
