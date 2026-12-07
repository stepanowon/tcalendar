package schedule_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	scheduleapi "tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/sharing/adapter/schedule"
	"tcalendar/backend/internal/sharing/app"
)

// 삭제 영향 포트의 경계 타입 변환 시험(BE-40, EP-33, DEP-03).

type fakeCalc struct {
	out app.CategoryDeletionImpact
	err error
}

func (f fakeCalc) ForDeletion(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (app.CategoryDeletionImpact, error) {
	return f.out, f.err
}

func TestCategoryImpacts_Q92_ConvertsToBoundaryTypes(t *testing.T) {
	name, login, cat := "비", "b_login", uuid.NewV7()
	calc := fakeCalc{out: app.CategoryDeletionImpact{
		Shares: []app.ShareImpactItem{
			{ShareID: uuid.NewV7(), Requester: app.MemberRef{DisplayName: &name, LoginID: &login}, Result: app.ImpactScopeReduced,
				Remaining: []app.ScopeCategory{{ID: cat, Name: "업무", Initial: "업"}}},
			{ShareID: uuid.NewV7(), Requester: app.MemberRef{Withdrawn: true}, Result: app.ImpactRevoked, Remaining: []app.ScopeCategory{}},
		},
		DefaultSharedWith: []app.MemberRef{{DisplayName: &name}},
	}}
	got, err := schedule.NewCategoryImpacts(calc).ForDeletion(context.Background(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.ShareImpacts) != 2 || got.ShareImpacts[0].Result != "SCOPE_REDUCED" || got.ShareImpacts[1].Result != "REVOKED" {
		t.Fatalf("ShareImpacts = %+v", got.ShareImpacts)
	}
	first := got.ShareImpacts[0]
	if *first.Requester.LoginID != "b_login" || first.RemainingScope[0] != (scheduleapi.CategoryRef{ID: cat, Name: "업무", Initial: "업"}) {
		t.Errorf("첫 영향 = %+v", first)
	}
	if !got.ShareImpacts[1].Requester.Withdrawn || got.ShareImpacts[1].RemainingScope == nil || len(got.ShareImpacts[1].RemainingScope) != 0 {
		t.Errorf("둘째 영향 = %+v, want 탈퇴 표시와 빈(nil 아님) 남는 범위", got.ShareImpacts[1])
	}
	if len(got.DefaultCategorySharedWith) != 1 || *got.DefaultCategorySharedWith[0].DisplayName != "비" {
		t.Errorf("DefaultCategorySharedWith = %+v", got.DefaultCategorySharedWith)
	}
}

func TestCategoryImpacts_Q92_ErrorIsWrapped(t *testing.T) {
	boom := errors.New("boom")
	_, err := schedule.NewCategoryImpacts(fakeCalc{err: boom}).ForDeletion(context.Background(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7())
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want boom", err)
	}
}
