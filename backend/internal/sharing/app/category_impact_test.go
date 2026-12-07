package app_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

// 카테고리 삭제 영향의 공유 부분 시험(BE-40, EP-33). 기대 동작은 API 설계 EP-33, 도메인 BR-16·BR-47, PRD AC-16·AC-17에서 옮겼다.

type ciShares struct {
	app.Shares
	active []domain.Share
	err    error
}

func (s ciShares) ActiveBySharer(context.Context, uuid.UUID) ([]domain.Share, error) {
	return s.active, s.err
}

type ciEnv struct {
	owner, travel, work, def uuid.UUID
	reqA, reqB, reqC         uuid.UUID
	shares                   []domain.Share
	cats                     *shCats
	members                  shMembers
}

func newCiEnv(t *testing.T) *ciEnv {
	t.Helper()
	e := &ciEnv{owner: uuid.NewV7(), travel: uuid.NewV7(), work: uuid.NewV7(), def: uuid.NewV7(),
		reqA: uuid.NewV7(), reqB: uuid.NewV7(), reqC: uuid.NewV7()}
	mk := func(req uuid.UUID, cats ...uuid.UUID) domain.Share {
		scope, err := domain.NewShareScope(cats)
		if err != nil {
			t.Fatal(err)
		}
		s, err := domain.NewShare(uuid.NewV7(), req, e.owner, scope, csAt)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	// A: {출장}뿐 → 철회, B: {출장, 업무} → 업무만 남음, C: {기본} → 일정이 보이게 됨.
	e.shares = []domain.Share{mk(e.reqA, e.travel), mk(e.reqB, e.travel, e.work), mk(e.reqC, e.def)}
	e.cats = &shCats{byOwner: map[uuid.UUID][]app.Category{e.owner: {
		{ID: e.def, Name: "기본", IsDefault: true, Initial: "기"},
		{ID: e.travel, Name: "출장", Initial: "출"},
		{ID: e.work, Name: "업무", Initial: "업"},
	}}}
	e.members = shMembers{names: map[uuid.UUID]app.MemberName{
		e.reqA: {DisplayName: "에이"}, e.reqB: {DisplayName: "비"}, e.reqC: {DisplayName: "씨"},
	}}
	return e
}

func (e *ciEnv) impact(logins app.LoginIDs) *app.CategoryImpact {
	return app.NewCategoryImpact(app.CategoryImpactDeps{
		Shares: ciShares{active: e.shares}, Members: e.members, Categories: e.cats, LoginIDs: logins,
	})
}

func TestCategoryImpact_AC16_AC17_BR47_ReducedRevokedAndDefaultShared(t *testing.T) {
	e := newCiEnv(t)
	got, err := e.impact(shLoginIDs{ids: map[uuid.UUID]string{e.reqA: "a_login", e.reqB: "b_login"}}).
		ForDeletion(context.Background(), e.owner, e.travel, e.def)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Shares) != 2 {
		t.Fatalf("영향 관계 = %d건, want 2(출장을 범위에 둔 A, B)", len(got.Shares))
	}
	a, b := got.Shares[0], got.Shares[1]
	if a.ShareID != e.shares[0].ID || a.Result != app.ImpactRevoked || len(a.Remaining) != 0 || a.Remaining == nil {
		t.Errorf("A = %+v, want REVOKED, 남는 범위는 빈 배열(nil 아님)", a)
	}
	if a.Requester.LoginID == nil || *a.Requester.LoginID != "a_login" || *a.Requester.DisplayName != "에이" {
		t.Errorf("A 요청자 = %+v", a.Requester)
	}
	if b.Result != app.ImpactScopeReduced || len(b.Remaining) != 1 || b.Remaining[0].ID != e.work || b.Remaining[0].Name != "업무" || b.Remaining[0].Initial != "업" {
		t.Errorf("B = %+v, want SCOPE_REDUCED 남는 범위 {업무}", b)
	}
	if len(got.DefaultSharedWith) != 1 || *got.DefaultSharedWith[0].DisplayName != "씨" {
		t.Errorf("기본을 공유받는 사람 = %+v, want 씨", got.DefaultSharedWith)
	}
}

func TestCategoryImpact_Q92_NoSharesGivesEmptyListsWithoutReadingNames(t *testing.T) {
	e := newCiEnv(t)
	e.shares = nil
	e.members.err = errors.New("읽으면 안 된다")
	got, err := e.impact(nil).ForDeletion(context.Background(), e.owner, e.travel, e.def)
	if err != nil || got.Shares == nil || got.DefaultSharedWith == nil || len(got.Shares)+len(got.DefaultSharedWith) != 0 {
		t.Errorf("got = %+v, err = %v, want 빈 목록 둘(nil 아님)", got, err)
	}
}

func TestCategoryImpact_BR07_WithoutLoginPortOrUnknownNameRequesterShowsWithdrawn(t *testing.T) {
	e := newCiEnv(t)
	delete(e.members.names, e.reqA)
	got, err := e.impact(nil).ForDeletion(context.Background(), e.owner, e.travel, e.def)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Shares[0].Requester.Withdrawn || got.Shares[1].Requester.LoginID != nil {
		t.Errorf("A = %+v, B = %+v, want A 탈퇴 표시, B 로그인 식별자 없음", got.Shares[0].Requester, got.Shares[1].Requester)
	}
}

func TestCategoryImpact_Q92_PortErrorsAreWrapped(t *testing.T) {
	boom := errors.New("boom")
	for _, tc := range []struct {
		name  string
		setup func(*ciEnv) (app.CategoryImpactDeps, app.LoginIDs)
	}{
		{"shares", func(e *ciEnv) (app.CategoryImpactDeps, app.LoginIDs) {
			return app.CategoryImpactDeps{Shares: ciShares{err: boom}, Members: e.members, Categories: e.cats}, nil
		}},
		{"names", func(e *ciEnv) (app.CategoryImpactDeps, app.LoginIDs) {
			e.members.err = boom
			return app.CategoryImpactDeps{Shares: ciShares{active: e.shares}, Members: e.members, Categories: e.cats}, nil
		}},
		{"logins", func(e *ciEnv) (app.CategoryImpactDeps, app.LoginIDs) {
			return app.CategoryImpactDeps{Shares: ciShares{active: e.shares}, Members: e.members, Categories: e.cats}, shLoginIDs{err: boom}
		}},
		{"categories", func(e *ciEnv) (app.CategoryImpactDeps, app.LoginIDs) {
			e.cats.err = boom
			return app.CategoryImpactDeps{Shares: ciShares{active: e.shares}, Members: e.members, Categories: e.cats}, nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCiEnv(t)
			deps, logins := tc.setup(e)
			deps.LoginIDs = logins
			_, err := app.NewCategoryImpact(deps).ForDeletion(context.Background(), e.owner, e.travel, e.def)
			if !errors.Is(err, boom) {
				t.Errorf("err = %v, want boom", err)
			}
		})
	}
}
