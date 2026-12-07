package postgres

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/schedule/adapter/postgres/sqlc"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
)

// CategoryRepository는 app.Categories의 PostgreSQL 구현이다.
type CategoryRepository struct{ tx *db.TxManager }

// NewCategoryRepository는 카테고리 저장소를 만든다.
func NewCategoryRepository(tx *db.TxManager) *CategoryRepository { return &CategoryRepository{tx: tx} }

// toCategory는 sqlc 행을 도메인 카테고리로 바꾼다. 저장된 이름은 도메인 검증을 통과한 값이라 재검증 실패는 데이터 손상이다.
func toCategory(r sqlc.Category) (domain.Category, error) {
	name, err := domain.NewCategoryName(r.Name)
	if err != nil {
		return domain.Category{}, fmt.Errorf("stored category name: %w", err)
	}
	return domain.Category{
		ID: r.ID, OwnerID: r.OwnerID, Name: name, IsDefault: r.IsDefault,
		CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
	}, nil
}

func toCategories(op string, rows []sqlc.Category) ([]domain.Category, error) {
	out := make([]domain.Category, 0, len(rows))
	for _, r := range rows {
		c, err := toCategory(r)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", op, err)
		}
		out = append(out, c)
	}
	return out, nil
}

func (r *CategoryRepository) one(ctx context.Context, op string,
	get func(*sqlc.Queries) (sqlc.Category, error)) (domain.Category, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return domain.Category{}, fmt.Errorf("%s: %w", op, err)
	}
	row, err := get(q)
	if err != nil {
		return domain.Category{}, wrap(op, err)
	}
	c, err := toCategory(row)
	if err != nil {
		return domain.Category{}, fmt.Errorf("%s: %w", op, err)
	}
	return c, nil
}

func (r *CategoryRepository) many(ctx context.Context, op string,
	get func(*sqlc.Queries) ([]sqlc.Category, error)) ([]domain.Category, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rows, err := get(q)
	if err != nil {
		return nil, wrap(op, err)
	}
	return toCategories(op, rows)
}

// CreateDefault는 '기본' 카테고리를 만든다.
func (r *CategoryRepository) CreateDefault(ctx context.Context, id, ownerID uuid.UUID, now time.Time) (domain.Category, error) {
	return r.one(ctx, "create default category", func(q *sqlc.Queries) (sqlc.Category, error) {
		return q.CreateDefaultCategory(ctx, sqlc.CreateDefaultCategoryParams{ID: id, OwnerID: ownerID, Now: now})
	})
}

// Create는 기본이 아닌 카테고리를 만든다.
func (r *CategoryRepository) Create(ctx context.Context, c domain.Category) (domain.Category, error) {
	return r.one(ctx, "create category", func(q *sqlc.Queries) (sqlc.Category, error) {
		return q.CreateCategory(ctx, sqlc.CreateCategoryParams{
			ID: c.ID, OwnerID: c.OwnerID, Name: c.Name.String(), Now: c.CreatedAt,
		})
	})
}

// ByID는 소유자 범위로 카테고리를 읽는다.
func (r *CategoryRepository) ByID(ctx context.Context, ownerID, id uuid.UUID) (domain.Category, error) {
	return r.one(ctx, "get category", func(q *sqlc.Queries) (sqlc.Category, error) {
		return q.GetCategory(ctx, sqlc.GetCategoryParams{ID: id, OwnerID: ownerID})
	})
}

// DefaultByOwner는 소유자의 기본 카테고리를 읽는다.
func (r *CategoryRepository) DefaultByOwner(ctx context.Context, ownerID uuid.UUID) (domain.Category, error) {
	return r.one(ctx, "get default category", func(q *sqlc.Queries) (sqlc.Category, error) {
		return q.GetDefaultCategory(ctx, ownerID)
	})
}

// ListByOwner는 카테고리와 소속 일정 수를 돌려준다.
func (r *CategoryRepository) ListByOwner(ctx context.Context, ownerID uuid.UUID) ([]app.CategorySummary, error) {
	const op = "list categories"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rows, err := q.ListCategoriesByOwner(ctx, ownerID)
	if err != nil {
		return nil, wrap(op, err)
	}
	out := make([]app.CategorySummary, 0, len(rows))
	for _, row := range rows {
		c, err := toCategory(sqlc.Category{
			ID: row.ID, OwnerID: row.OwnerID, Name: row.Name, NameKey: row.NameKey,
			IsDefault: row.IsDefault, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", op, err)
		}
		out = append(out, app.CategorySummary{Category: c, ScheduleCount: int(row.ScheduleCount)})
	}
	return out, nil
}

// CountSchedules는 카테고리 소속 일정 수를 센다.
func (r *CategoryRepository) CountSchedules(ctx context.Context, ownerID, id uuid.UUID) (int, error) {
	const op = "count category schedules"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.CountSchedulesInCategory(ctx, sqlc.CountSchedulesInCategoryParams{OwnerID: ownerID, CategoryID: id})
	if err != nil {
		return 0, wrap(op, err)
	}
	return int(n), nil
}

// LockForUpdate는 카테고리 1개에 FOR UPDATE를 건다.
func (r *CategoryRepository) LockForUpdate(ctx context.Context, ownerID, id uuid.UUID) (domain.Category, error) {
	return r.one(ctx, "lock category", func(q *sqlc.Queries) (sqlc.Category, error) {
		return q.LockCategoryForUpdate(ctx, sqlc.LockCategoryForUpdateParams{ID: id, OwnerID: ownerID})
	})
}

// LockShared는 고른 카테고리에 FOR SHARE를 건다.
func (r *CategoryRepository) LockShared(ctx context.Context, ownerID uuid.UUID, ids []uuid.UUID) ([]domain.Category, error) {
	return r.many(ctx, "lock categories for share", func(q *sqlc.Queries) ([]sqlc.Category, error) {
		return q.LockCategoriesForShare(ctx, sqlc.LockCategoriesForShareParams{OwnerID: ownerID, Ids: ids})
	})
}

// LockManyForUpdate는 고른 카테고리에 FOR UPDATE를 건다.
func (r *CategoryRepository) LockManyForUpdate(ctx context.Context, ownerID uuid.UUID, ids []uuid.UUID) ([]domain.Category, error) {
	return r.many(ctx, "lock categories", func(q *sqlc.Queries) ([]sqlc.Category, error) {
		return q.LockCategoriesForUpdate(ctx, sqlc.LockCategoriesForUpdateParams{OwnerID: ownerID, Ids: ids})
	})
}

// LockAllForUpdate는 소유자의 모든 카테고리에 FOR UPDATE를 건다.
func (r *CategoryRepository) LockAllForUpdate(ctx context.Context, ownerID uuid.UUID) ([]domain.Category, error) {
	return r.many(ctx, "lock owner categories", func(q *sqlc.Queries) ([]sqlc.Category, error) {
		return q.LockOwnerCategoriesForUpdate(ctx, ownerID)
	})
}

// Rename은 기본이 아닌 카테고리의 이름을 저장한다.
func (r *CategoryRepository) Rename(ctx context.Context, c domain.Category) error {
	const op = "rename category"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	rows, err := q.RenameCategory(ctx, sqlc.RenameCategoryParams{
		Name: c.Name.String(), Now: c.UpdatedAt, ID: c.ID, OwnerID: c.OwnerID,
	})
	return expectOne(op, rows, err)
}

// MoveSchedulesToDefault는 소속 일정을 기본 카테고리로 옮긴다.
func (r *CategoryRepository) MoveSchedulesToDefault(ctx context.Context, ownerID, id uuid.UUID, now time.Time) (int64, error) {
	const op = "move schedules to default category"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.MoveSchedulesToDefaultCategory(ctx, sqlc.MoveSchedulesToDefaultCategoryParams{
		OwnerID: ownerID, Now: now, CategoryID: id,
	})
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return n, nil
}

// Delete는 기본이 아닌 카테고리를 지운다.
func (r *CategoryRepository) Delete(ctx context.Context, ownerID, id uuid.UUID) error {
	const op = "delete category"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	rows, err := q.DeleteNonDefaultCategory(ctx, sqlc.DeleteNonDefaultCategoryParams{ID: id, OwnerID: ownerID})
	return expectOne(op, rows, err)
}

// DeleteByOwner는 소유자의 모든 카테고리를 지운다.
func (r *CategoryRepository) DeleteByOwner(ctx context.Context, ownerID uuid.UUID) (int64, error) {
	const op = "delete owner categories"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.DeleteOwnerCategories(ctx, ownerID)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return n, nil
}

// OwnerScheduleRepository는 app.OwnerSchedules의 PostgreSQL 구현이다.
type OwnerScheduleRepository struct{ tx *db.TxManager }

// NewOwnerScheduleRepository는 탈퇴용 일정 삭제 저장소를 만든다.
func NewOwnerScheduleRepository(tx *db.TxManager) *OwnerScheduleRepository {
	return &OwnerScheduleRepository{tx: tx}
}

// DeleteByOwner는 소유자의 일정 전체를 지운다.
func (r *OwnerScheduleRepository) DeleteByOwner(ctx context.Context, ownerID uuid.UUID) (int64, error) {
	const op = "delete owner schedules"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.DeleteOwnerSchedules(ctx, ownerID)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return n, nil
}
