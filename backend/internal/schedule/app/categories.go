package app

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/schedule/domain"
)

// CategoryTxRunner는 카테고리 유스케이스 1개를 트랜잭션 1개로 묶는 실행기다(DEP-05). 구현은 platform/db.TxManager다.
type CategoryTxRunner interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// CategoryEvents는 카테고리 이벤트 발행 포트다. 같은 트랜잭션에서 동기로 실행된다(ADR-08).
// app은 schedule/api를 가져올 수 없어(DEP-02) 이벤트 값 대신 메서드로 받고, 조립 루트가 api.CategoryDeleted로 바꿔 발행한다.
type CategoryEvents interface {
	// CategoryDeleted는 카테고리 삭제됨 이벤트를 발행한다(BR-15, BR-16). 공유 컨텍스트가 범위를 정리한다.
	CategoryDeleted(ctx context.Context, categoryID, ownerID uuid.UUID, at time.Time) error
}

// MemberRef는 다른 회원 표시용 값이다(schedule/api 경계 타입의 별칭, DEP-03).
type MemberRef = api.MemberRef

// CategoryRef는 카테고리 참조다. Initial은 내 카테고리만 값이 있다(BR-17).
type CategoryRef = api.CategoryRef

// 공유 영향 결과(EP-33, BR-16, BR-47).
const (
	// ShareImpactScopeReduced는 범위에서 빠지지만 다른 카테고리가 남는다.
	ShareImpactScopeReduced = "SCOPE_REDUCED"
	// ShareImpactRevoked는 범위가 비어 공유가 철회된다.
	ShareImpactRevoked = "REVOKED"
)

// CategoryShareImpact는 이 카테고리를 범위에 둔 ACTIVE 공유 한 건의 영향이다(경계 타입의 별칭).
type CategoryShareImpact = api.CategoryShareImpact

// ShareImpact는 카테고리 삭제가 공유에 미치는 영향이다(EP-33, 경계 타입의 별칭).
type ShareImpact = api.ShareImpact

// CategoryShareImpacts는 삭제 영향의 공유 부분을 계산하는 포트다. 공유 컨텍스트가 BE-40에서 구현한다.
type CategoryShareImpacts interface {
	// ForDeletion은 categoryID를 지울 때의 공유 영향을 돌려준다. defaultCategoryID는 옮겨질 '기본' 카테고리다.
	ForDeletion(ctx context.Context, ownerID, categoryID, defaultCategoryID uuid.UUID) (ShareImpact, error)
}

// NoShareImpact는 공유가 없는 단계(M1)의 빈 구현이다.
type NoShareImpact struct{}

// ForDeletion은 항상 빈 영향을 돌려준다.
func (NoShareImpact) ForDeletion(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (ShareImpact, error) {
	return ShareImpact{ShareImpacts: []CategoryShareImpact{}, DefaultCategorySharedWith: []MemberRef{}}, nil
}

// CategoriesDeps는 Categories의 의존이다. NewID가 nil이면 uuid.NewV7, Shares가 nil이면 NoShareImpact를 쓴다.
type CategoriesDeps struct {
	Tx         CategoryTxRunner
	Categories Categories
	Shares     CategoryShareImpacts
	Events     CategoryEvents
	Clock      Clock
	NewID      func() uuid.UUID
}

// CategoryService는 카테고리 관리 유스케이스(UC-05~UC-07)다. 저장소 포트 Categories와 이름이 겹쳐 서비스 쪽을 CategoryService로 한다.
type CategoryService struct{ d CategoriesDeps }

// NewCategories는 카테고리 유스케이스를 만든다.
func NewCategories(deps CategoriesDeps) *CategoryService {
	if deps.NewID == nil {
		deps.NewID = uuid.NewV7
	}
	if deps.Shares == nil {
		deps.Shares = NoShareImpact{}
	}
	return &CategoryService{d: deps}
}

// CategoryView는 카테고리 응답 값(API 설계 4.4절 Category)이다.
type CategoryView struct {
	ID            uuid.UUID
	Name          string
	Initial       string
	IsDefault     bool
	ScheduleCount int
}

func viewOf(c domain.Category, scheduleCount int) CategoryView {
	return CategoryView{
		ID: c.ID, Name: c.Name.String(), Initial: domain.CategoryInitial(c.Name),
		IsDefault: c.IsDefault, ScheduleCount: scheduleCount,
	}
}

// notFound는 저장소의 ErrNotFound를 CATEGORY_NOT_FOUND로 바꾼다(BR-12, Q-94). 그 외 오류는 그대로 감싼다.
func notFound(op string, err error) error {
	if errors.Is(err, ErrNotFound) {
		return domain.ErrCategoryNotFound
	}
	return fmt.Errorf("%s: %w", op, err)
}

// List는 내 카테고리를 '기본' 먼저, 나머지는 만든 순서로 돌려준다(EP-30, UC-05).
func (s *CategoryService) List(ctx context.Context, ownerID uuid.UUID) ([]CategoryView, error) {
	var out []CategoryView
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		rows, err := s.d.Categories.ListByOwner(ctx, ownerID)
		if err != nil {
			return fmt.Errorf("list categories: %w", err)
		}
		out = make([]CategoryView, 0, len(rows))
		for _, r := range rows {
			out = append(out, viewOf(r.Category, r.ScheduleCount))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Create는 카테고리를 추가한다(EP-31, UC-05). 이름 검증은 BR-13, 유일성은 저장소 제약이 보장한다(BR-14).
func (s *CategoryService) Create(ctx context.Context, ownerID uuid.UUID, name string) (CategoryView, error) {
	n, err := domain.NewCategoryName(name)
	if err != nil {
		return CategoryView{}, err
	}
	var out CategoryView
	err = s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		now := s.d.Clock.Now()
		c, err := s.d.Categories.Create(ctx, domain.Category{
			ID: s.d.NewID(), OwnerID: ownerID, Name: n, CreatedAt: now, UpdatedAt: now,
		})
		if err != nil {
			return fmt.Errorf("create category: %w", err)
		}
		out = viewOf(c, 0)
		return nil
	})
	if err != nil {
		return CategoryView{}, err
	}
	return out, nil
}

// Rename은 카테고리 이름을 바꾼다(EP-32, UC-06). 대상 없음·남의 것은 CATEGORY_NOT_FOUND,
// '기본'은 DEFAULT_CATEGORY_PROTECTED(BR-10), 이름 검증 실패는 필드 오류다.
// 자기 자신과만 같은 이름(대소문자 변경)은 유일성 제약이 자기 행을 제외하므로 통과한다(Q-85).
func (s *CategoryService) Rename(ctx context.Context, ownerID, id uuid.UUID, name string) (CategoryView, error) {
	var out CategoryView
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		c, err := s.d.Categories.LockForUpdate(ctx, ownerID, id)
		if err != nil {
			return notFound("lock category", err)
		}
		if c.IsDefault {
			return domain.ErrDefaultCategoryProtected
		}
		n, err := domain.NewCategoryName(name)
		if err != nil {
			return err
		}
		if err := c.Rename(n, s.d.Clock.Now()); err != nil {
			return err
		}
		if err := s.d.Categories.Rename(ctx, c); err != nil {
			return notFound("rename category", err)
		}
		count, err := s.d.Categories.CountSchedules(ctx, ownerID, id)
		if err != nil {
			return fmt.Errorf("count category schedules: %w", err)
		}
		out = viewOf(c, count)
		return nil
	})
	if err != nil {
		return CategoryView{}, err
	}
	return out, nil
}

// Impact는 카테고리 삭제 영향이다(EP-33, Q-92).
type Impact struct {
	CategoryID                uuid.UUID
	Name                      string
	ScheduleCount             int
	ShareImpacts              []CategoryShareImpact
	DefaultCategorySharedWith []MemberRef
}

// DeletionImpact는 삭제 확인에 보일 영향을 조회 시점 기준으로 계산한다(EP-33). '기본'은 DEFAULT_CATEGORY_PROTECTED다.
func (s *CategoryService) DeletionImpact(ctx context.Context, ownerID, id uuid.UUID) (Impact, error) {
	var out Impact
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		c, err := s.d.Categories.ByID(ctx, ownerID, id)
		if err != nil {
			return notFound("get category", err)
		}
		if err := c.CanDelete(); err != nil {
			return err
		}
		def, err := s.d.Categories.DefaultByOwner(ctx, ownerID)
		if err != nil {
			return fmt.Errorf("get default category: %w", err)
		}
		count, err := s.d.Categories.CountSchedules(ctx, ownerID, id)
		if err != nil {
			return fmt.Errorf("count category schedules: %w", err)
		}
		share, err := s.d.Shares.ForDeletion(ctx, ownerID, id, def.ID)
		if err != nil {
			return fmt.Errorf("category share impact: %w", err)
		}
		if share.ShareImpacts == nil {
			share.ShareImpacts = []CategoryShareImpact{}
		}
		if share.DefaultCategorySharedWith == nil {
			share.DefaultCategorySharedWith = []MemberRef{}
		}
		out = Impact{
			CategoryID: c.ID, Name: c.Name.String(), ScheduleCount: count,
			ShareImpacts: share.ShareImpacts, DefaultCategorySharedWith: share.DefaultCategorySharedWith,
		}
		return nil
	})
	if err != nil {
		return Impact{}, err
	}
	return out, nil
}

// Delete는 카테고리를 지운다(EP-34, UC-07). 한 트랜잭션에서 대상 FOR UPDATE → 소속 일정을 '기본'으로 이동 →
// CategoryDeleted 발행(공유 범위 정리) → 카테고리 삭제 순으로 실행한다(Q-186, BR-15, BR-16).
func (s *CategoryService) Delete(ctx context.Context, ownerID, id uuid.UUID) error {
	return s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		c, err := s.d.Categories.LockForUpdate(ctx, ownerID, id)
		if err != nil {
			return notFound("lock category", err)
		}
		if err := c.CanDelete(); err != nil {
			return err
		}
		now := s.d.Clock.Now()
		if _, err := s.d.Categories.MoveSchedulesToDefault(ctx, ownerID, id, now); err != nil {
			return fmt.Errorf("move schedules to default: %w", err)
		}
		if err := s.d.Events.CategoryDeleted(ctx, id, ownerID, now); err != nil {
			return fmt.Errorf("publish category deleted: %w", err)
		}
		if err := s.d.Categories.Delete(ctx, ownerID, id); err != nil {
			return notFound("delete category", err)
		}
		return nil
	})
}
