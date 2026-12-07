package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
)

// fakeCategories는 구독자가 쓰는 메서드만 의미 있게 구현한 가짜다. 나머지는 app.Categories를 내장해 호출되면 패닉한다.
type fakeCategories struct {
	app.Categories
	calls []string

	defaultErr    error
	createErr     error
	lockErr       error
	deleteErr     error
	haveDefault   bool
	createdID     uuid.UUID
	createdOwner  uuid.UUID
	createdNow    time.Time
	lockedOwner   uuid.UUID
	deletedOwner  uuid.UUID
	createDefault int
}

func (f *fakeCategories) DefaultByOwner(_ context.Context, _ uuid.UUID) (domain.Category, error) {
	f.calls = append(f.calls, "DefaultByOwner")
	if f.defaultErr != nil {
		return domain.Category{}, f.defaultErr
	}
	if f.haveDefault {
		return domain.Category{IsDefault: true}, nil
	}
	return domain.Category{}, app.ErrNotFound
}

func (f *fakeCategories) CreateDefault(_ context.Context, id, owner uuid.UUID, now time.Time) (domain.Category, error) {
	f.calls = append(f.calls, "CreateDefault")
	f.createDefault++
	f.createdID, f.createdOwner, f.createdNow = id, owner, now
	return domain.Category{ID: id, OwnerID: owner}, f.createErr
}

func (f *fakeCategories) LockAllForUpdate(_ context.Context, owner uuid.UUID) ([]domain.Category, error) {
	f.calls = append(f.calls, "LockAllForUpdate")
	f.lockedOwner = owner
	return nil, f.lockErr
}

func (f *fakeCategories) DeleteByOwner(_ context.Context, owner uuid.UUID) (int64, error) {
	f.calls = append(f.calls, "Categories.DeleteByOwner")
	f.deletedOwner = owner
	return 0, f.deleteErr
}

type fakeSchedules struct {
	calls *[]string
	err   error
	owner uuid.UUID
}

func (f *fakeSchedules) DeleteByOwner(_ context.Context, owner uuid.UUID) (int64, error) {
	*f.calls = append(*f.calls, "Schedules.DeleteByOwner")
	f.owner = owner
	return 0, f.err
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

var now0 = time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)

func newSubs(c *fakeCategories, opts ...app.CategorySubscribersOption) (*app.CategorySubscribers, *fakeSchedules) {
	s := &fakeSchedules{calls: &c.calls}
	return app.NewCategorySubscribers(c, s, fixedClock{now0}, opts...), s
}

func TestCategorySubscribers_OnMemberActivated_BR10_Q100(t *testing.T) {
	ctx := context.Background()
	owner := uuid.NewV7()
	boom := errors.New("boom")

	t.Run("기본이 없으면 주입한 ID와 시각으로 만든다", func(t *testing.T) {
		f := &fakeCategories{}
		fixed := uuid.NewV7()
		subs, _ := newSubs(f, app.WithIDGenerator(func() uuid.UUID { return fixed }))
		if err := subs.OnMemberActivated(ctx, memberapi.MemberActivated{MemberID: owner}); err != nil {
			t.Fatal(err)
		}
		if f.createDefault != 1 || f.createdID != fixed || f.createdOwner != owner || !f.createdNow.Equal(now0) {
			t.Errorf("created = %v %v %v (n=%d)", f.createdID, f.createdOwner, f.createdNow, f.createDefault)
		}
	})
	t.Run("기본 ID 생성기는 UUIDv7", func(t *testing.T) {
		f := &fakeCategories{}
		subs, _ := newSubs(f)
		if err := subs.OnMemberActivated(ctx, memberapi.MemberActivated{MemberID: owner}); err != nil {
			t.Fatal(err)
		}
		if f.createdID == uuid.Nil() {
			t.Error("ID가 비었다")
		}
	})
	t.Run("이미 있으면 만들지 않는다(재전달)", func(t *testing.T) {
		f := &fakeCategories{haveDefault: true}
		subs, _ := newSubs(f)
		if err := subs.OnMemberActivated(ctx, memberapi.MemberActivated{MemberID: owner}); err != nil {
			t.Fatal(err)
		}
		if f.createDefault != 0 {
			t.Error("CreateDefault 호출됨")
		}
	})
	t.Run("조회 오류는 전파하고 만들지 않는다", func(t *testing.T) {
		f := &fakeCategories{defaultErr: boom}
		subs, _ := newSubs(f)
		err := subs.OnMemberActivated(ctx, memberapi.MemberActivated{MemberID: owner})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
		if f.createDefault != 0 {
			t.Error("조회 실패 후 생성하면 안 된다")
		}
	})
	t.Run("생성 오류는 전파한다", func(t *testing.T) {
		f := &fakeCategories{createErr: domain.ErrCategoryNameDuplicate}
		subs, _ := newSubs(f)
		err := subs.OnMemberActivated(ctx, memberapi.MemberActivated{MemberID: owner})
		if !errors.Is(err, domain.ErrCategoryNameDuplicate) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestCategorySubscribers_OnMemberWithdrawn_BR07(t *testing.T) {
	ctx := context.Background()
	owner := uuid.NewV7()
	boom := errors.New("boom")
	full := []string{"LockAllForUpdate", "Schedules.DeleteByOwner", "Categories.DeleteByOwner"}

	t.Run("잠금 → 일정 삭제 → 카테고리 삭제 순서", func(t *testing.T) {
		f := &fakeCategories{}
		subs, s := newSubs(f)
		if err := subs.OnMemberWithdrawn(ctx, memberapi.MemberWithdrawn{MemberID: owner}); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(f.calls, full) {
			t.Errorf("calls = %v", f.calls)
		}
		if f.lockedOwner != owner || s.owner != owner || f.deletedOwner != owner {
			t.Error("소유자 ID가 전달되지 않았다")
		}
	})

	cases := []struct {
		name  string
		setup func(f *fakeCategories, s *fakeSchedules)
		calls []string
	}{
		{"잠금 오류면 이후 단계 미호출", func(f *fakeCategories, _ *fakeSchedules) { f.lockErr = boom }, full[:1]},
		{"일정 삭제 오류면 카테고리 삭제 미호출", func(_ *fakeCategories, s *fakeSchedules) { s.err = boom }, full[:2]},
		{"카테고리 삭제 오류 전파", func(f *fakeCategories, _ *fakeSchedules) { f.deleteErr = boom }, full},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeCategories{}
			subs, s := newSubs(f)
			c.setup(f, s)
			err := subs.OnMemberWithdrawn(ctx, memberapi.MemberWithdrawn{MemberID: owner})
			if !errors.Is(err, boom) {
				t.Fatalf("err = %v", err)
			}
			if !slices.Equal(f.calls, c.calls) {
				t.Errorf("calls = %v, want %v", f.calls, c.calls)
			}
		})
	}
}
