package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	scheduleapi "tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

// 카테고리 삭제·탈퇴의 공유 연쇄 구독자 시험(BE-40). 기대 동작은 도메인 BR-07·BR-16·BR-47, PRD AC-10·AC-16·AC-17,
// 아키텍처 5.5절(공유 먼저), 데이터 모델 9.1절 잠금 순서(members → share_requests → categories → shares → 범위 행)에서 옮겼다.

var csAt = time.Date(2027, 3, 1, 15, 0, 0, 0, time.UTC)

// csLog는 포트 호출 순서를 기록한다.
type csLog struct{ calls []string }

func (l *csLog) add(s string) { l.calls = append(l.calls, s) }

type csShares struct {
	app.Shares
	log                                                                     *csLog
	locked                                                                  []domain.Share
	lockErr, removeErr, revokeErr, delScopeErr, revokeMemberErr, lockMemErr error
}

func (s *csShares) LockActiveByScopeCategory(context.Context, uuid.UUID, uuid.UUID) ([]domain.Share, error) {
	s.log.add("shares.LockActiveByScopeCategory")
	return s.locked, s.lockErr
}

func (s *csShares) RemoveCategoryFromScopes(context.Context, uuid.UUID, uuid.UUID) (int64, error) {
	s.log.add("shares.RemoveCategoryFromScopes")
	return 1, s.removeErr
}

func (s *csShares) RevokeWithEmptyScope(_ context.Context, ids []uuid.UUID, now time.Time) ([]domain.Share, error) {
	s.log.add("shares.RevokeWithEmptyScope")
	if !now.Equal(csAt) {
		panic("업무 시각은 이벤트의 At이어야 한다")
	}
	if len(ids) != len(s.locked) {
		panic("잠근 관계 전부의 ID를 넘겨야 한다")
	}
	return nil, s.revokeErr
}

func (s *csShares) LockActiveOfMember(context.Context, uuid.UUID) ([]domain.Share, error) {
	s.log.add("shares.LockActiveOfMember")
	return s.locked, s.lockMemErr
}

func (s *csShares) DeleteScopesOfMember(context.Context, uuid.UUID) (int64, error) {
	s.log.add("shares.DeleteScopesOfMember")
	return 0, s.delScopeErr
}

func (s *csShares) RevokeActiveOfMember(_ context.Context, _ uuid.UUID, now time.Time) ([]domain.Share, error) {
	s.log.add("shares.RevokeActiveOfMember")
	if !now.Equal(csAt) {
		panic("업무 시각은 이벤트의 At이어야 한다")
	}
	return nil, s.revokeMemberErr
}

type csRequests struct {
	app.ShareRequests
	log                 *csLog
	cancelErr, eraseErr error
}

func (r *csRequests) CancelPendingOfMember(_ context.Context, _ uuid.UUID, now time.Time) (int64, error) {
	r.log.add("requests.CancelPendingOfMember")
	if !now.Equal(csAt) {
		panic("업무 시각은 이벤트의 At이어야 한다")
	}
	return 0, r.cancelErr
}

func (r *csRequests) EraseSentMessages(context.Context, uuid.UUID) (int64, error) {
	r.log.add("requests.EraseSentMessages")
	return 0, r.eraseErr
}

type csCategories struct {
	app.SharerCategories
	log *csLog
	err error
}

func (c *csCategories) LockAllOwnedForUpdate(context.Context, uuid.UUID) ([]app.Category, error) {
	c.log.add("categories.LockAllOwnedForUpdate")
	return nil, c.err
}

func csShare() domain.Share {
	scope, _ := domain.NewShareScope([]uuid.UUID{uuid.NewV7()})
	s, _ := domain.NewShare(uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), scope, csAt)
	return s
}

type csEnv struct {
	log *csLog
	sh  *csShares
	rq  *csRequests
	cat *csCategories
	c   *app.Cascade
}

func newCsEnv() *csEnv {
	log := &csLog{}
	e := &csEnv{log: log, sh: &csShares{log: log}, rq: &csRequests{log: log}, cat: &csCategories{log: log}}
	e.c = app.NewCascade(app.CascadeDeps{Shares: e.sh, Requests: e.rq, Categories: e.cat})
	return e
}

func TestCascade_BR16_BR47_CategoryDeletedRemovesFromScopesThenRevokesEmptied(t *testing.T) {
	e := newCsEnv()
	e.sh.locked = []domain.Share{csShare(), csShare()}
	err := e.c.OnCategoryDeleted(context.Background(), scheduleapi.CategoryDeleted{CategoryID: uuid.NewV7(), OwnerID: uuid.NewV7(), At: csAt})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"shares.LockActiveByScopeCategory", "shares.RemoveCategoryFromScopes", "shares.RevokeWithEmptyScope"}
	if !slices.Equal(e.log.calls, want) {
		t.Errorf("호출 순서 = %v, want %v(관계 잠금 → 범위에서 제외 → 빈 범위 철회)", e.log.calls, want)
	}
}

func TestCascade_BR16_CategoryDeletedWithoutAffectedSharesDoesNothingMore(t *testing.T) {
	e := newCsEnv()
	err := e.c.OnCategoryDeleted(context.Background(), scheduleapi.CategoryDeleted{CategoryID: uuid.NewV7(), OwnerID: uuid.NewV7(), At: csAt})
	if err != nil || !slices.Equal(e.log.calls, []string{"shares.LockActiveByScopeCategory"}) {
		t.Errorf("err = %v, 호출 = %v", err, e.log.calls)
	}
}

func TestCascade_ADR08_CategoryDeletedStopsAtFirstFailureAndWrapsCause(t *testing.T) {
	boom := errors.New("boom")
	for _, tc := range []struct {
		name  string
		setup func(*csEnv)
		calls int
	}{
		{"lock", func(e *csEnv) { e.sh.lockErr = boom }, 1},
		{"remove", func(e *csEnv) { e.sh.removeErr = boom }, 2},
		{"revoke", func(e *csEnv) { e.sh.revokeErr = boom }, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCsEnv()
			e.sh.locked = []domain.Share{csShare()}
			tc.setup(e)
			err := e.c.OnCategoryDeleted(context.Background(), scheduleapi.CategoryDeleted{CategoryID: uuid.NewV7(), OwnerID: uuid.NewV7(), At: csAt})
			if !errors.Is(err, boom) || len(e.log.calls) != tc.calls {
				t.Errorf("err = %v, 호출 = %v", err, e.log.calls)
			}
		})
	}
}

func TestCascade_AC10_BR07_MemberWithdrawnFollowsLockOrder(t *testing.T) {
	e := newCsEnv()
	e.sh.locked = []domain.Share{csShare()}
	if err := e.c.OnMemberWithdrawn(context.Background(), memberapi.MemberWithdrawn{MemberID: uuid.NewV7(), At: csAt}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"requests.CancelPendingOfMember", "requests.EraseSentMessages", // share_requests
		"categories.LockAllOwnedForUpdate",                                                        // categories
		"shares.LockActiveOfMember", "shares.DeleteScopesOfMember", "shares.RevokeActiveOfMember", // shares → 범위 행
	}
	if !slices.Equal(e.log.calls, want) {
		t.Errorf("호출 순서 = %v, want %v", e.log.calls, want)
	}
}

func TestCascade_BR07_MemberWithdrawnWithoutSharesStopsAfterLock(t *testing.T) {
	e := newCsEnv()
	if err := e.c.OnMemberWithdrawn(context.Background(), memberapi.MemberWithdrawn{MemberID: uuid.NewV7(), At: csAt}); err != nil {
		t.Fatal(err)
	}
	if last := e.log.calls[len(e.log.calls)-1]; last != "shares.LockActiveOfMember" {
		t.Errorf("마지막 호출 = %s, want 관계 잠금(철회할 것이 없다)", last)
	}
}

func TestCascade_ADR08_MemberWithdrawnStopsAtFirstFailureAndWrapsCause(t *testing.T) {
	boom := errors.New("boom")
	for _, tc := range []struct {
		name  string
		setup func(*csEnv)
		calls int
	}{
		{"cancel", func(e *csEnv) { e.rq.cancelErr = boom }, 1},
		{"erase", func(e *csEnv) { e.rq.eraseErr = boom }, 2},
		{"categories", func(e *csEnv) { e.cat.err = boom }, 3},
		{"lock", func(e *csEnv) { e.sh.lockMemErr = boom }, 4},
		{"scopes", func(e *csEnv) { e.sh.delScopeErr = boom }, 5},
		{"revoke", func(e *csEnv) { e.sh.revokeMemberErr = boom }, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCsEnv()
			e.sh.locked = []domain.Share{csShare()}
			tc.setup(e)
			err := e.c.OnMemberWithdrawn(context.Background(), memberapi.MemberWithdrawn{MemberID: uuid.NewV7(), At: csAt})
			if !errors.Is(err, boom) || len(e.log.calls) != tc.calls {
				t.Errorf("err = %v, 호출 = %v", err, e.log.calls)
			}
		})
	}
}
