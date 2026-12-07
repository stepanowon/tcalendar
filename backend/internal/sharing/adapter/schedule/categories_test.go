// 공유자 카테고리 포트의 schedule/api 구현 단위 시험(BE-34). 가짜 scheduleapi.Categories로 변환·오류 규칙을 확인한다.
// 기대 동작은 도메인 BR-37, 데이터 모델 9.2절(승인: 고른 카테고리 FOR SHARE), DEP-03에서 옮겼다.
package schedule_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"uuid"

	scheduleapi "tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/sharing/adapter/schedule"
	"tcalendar/backend/internal/sharing/app"
)

type fakeFacade struct {
	infos  []scheduleapi.CategoryInfo
	err    error
	calls  []string
	owners []uuid.UUID
	asked  []uuid.UUID
}

var _ scheduleapi.Categories = (*fakeFacade)(nil)

func (f *fakeFacade) LockSharedOwned(_ context.Context, owner uuid.UUID, ids []uuid.UUID) ([]scheduleapi.CategoryInfo, error) {
	f.calls, f.owners, f.asked = append(f.calls, "LockSharedOwned"), append(f.owners, owner), slices.Clone(ids)
	return f.infos, f.err
}

func (f *fakeFacade) LockAllOwnedForUpdate(_ context.Context, owner uuid.UUID) ([]scheduleapi.CategoryInfo, error) {
	f.calls, f.owners = append(f.calls, "LockAllOwnedForUpdate"), append(f.owners, owner)
	return f.infos, f.err
}

func (f *fakeFacade) ListOwned(_ context.Context, owner uuid.UUID) ([]scheduleapi.CategoryInfo, error) {
	f.calls, f.owners = append(f.calls, "ListOwned"), append(f.owners, owner)
	return f.infos, f.err
}

func TestCategories_BR37_ForwardsOwnerAndConvertsInfos(t *testing.T) {
	owner, a := uuid.NewV7(), uuid.NewV7()
	f := &fakeFacade{infos: []scheduleapi.CategoryInfo{{ID: a, Name: "기본", IsDefault: true}}}
	c := schedule.NewCategories(f)
	want := []app.Category{{ID: a, Name: "기본", IsDefault: true}}

	calls := map[string]func() ([]app.Category, error){
		"LockSharedOwned":       func() ([]app.Category, error) { return c.LockSharedOwned(context.Background(), owner, []uuid.UUID{a}) },
		"LockAllOwnedForUpdate": func() ([]app.Category, error) { return c.LockAllOwnedForUpdate(context.Background(), owner) },
		"ListOwned":             func() ([]app.Category, error) { return c.ListOwned(context.Background(), owner) },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			f.calls, f.owners = nil, nil
			got, err := call()
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, want) {
				t.Errorf("결과 = %+v, 기대 %+v", got, want)
			}
			if !slices.Equal(f.calls, []string{name}) || !slices.Equal(f.owners, []uuid.UUID{owner}) {
				t.Errorf("파사드 호출 = %v 소유자 %v, 기대 %s 소유자 %v", f.calls, f.owners, name, owner)
			}
		})
	}
}

func TestCategories_BR37_EmptyIDsSkipsFacade(t *testing.T) {
	f := &fakeFacade{}
	got, err := schedule.NewCategories(f).LockSharedOwned(context.Background(), uuid.NewV7(), nil)
	if err != nil || len(got) != 0 || len(f.calls) != 0 {
		t.Errorf("결과 %v, 오류 %v, 파사드 호출 %v: 빈 입력은 호출하지 않는다", got, err, f.calls)
	}
}

func TestCategories_PortErrorsAreWrapped(t *testing.T) {
	boom := errors.New("boom")
	c := schedule.NewCategories(&fakeFacade{err: boom})
	ctx := context.Background()
	owner := uuid.NewV7()
	if _, err := c.LockSharedOwned(ctx, owner, []uuid.UUID{uuid.NewV7()}); !errors.Is(err, boom) {
		t.Errorf("LockSharedOwned 오류 = %v", err)
	}
	if _, err := c.LockAllOwnedForUpdate(ctx, owner); !errors.Is(err, boom) {
		t.Errorf("LockAllOwnedForUpdate 오류 = %v", err)
	}
	if _, err := c.ListOwned(ctx, owner); !errors.Is(err, boom) {
		t.Errorf("ListOwned 오류 = %v", err)
	}
}
