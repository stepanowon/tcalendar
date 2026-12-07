package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

// 공유 관계 조회·공유 취소·공유 해제 시험(BE-37). 기대 동작은 도메인 BR-42·BR-44~BR-46, PRD AC-63~AC-65,
// API 설계 EP-70~EP-72(Q-89, Q-94, Q-174, Q-213), 데이터 모델 9.2절(관계 FOR UPDATE → 범위 삭제 → 철회)에서 옮겼다.

// shLoginIDs는 선택 포트 시험용 구현이다.
type shLoginIDs struct {
	ids map[uuid.UUID]string
	err error
}

func (l shLoginIDs) LoginIDsOf(context.Context, []uuid.UUID) (map[uuid.UUID]string, error) {
	return l.ids, l.err
}

type shMembers struct {
	app.Members
	names map[uuid.UUID]app.MemberName
	err   error
}

func (m shMembers) DisplayNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]app.MemberName, error) {
	if m.err != nil {
		return nil, m.err
	}
	out := map[uuid.UUID]app.MemberName{}
	for _, id := range ids {
		if n, ok := m.names[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

type shCats struct {
	app.SharerCategories
	byOwner map[uuid.UUID][]app.Category
	err     error
	asked   []uuid.UUID
}

func (c *shCats) ListOwned(_ context.Context, owner uuid.UUID) ([]app.Category, error) {
	c.asked = append(c.asked, owner)
	return c.byOwner[owner], c.err
}

type shZones struct{ err error }

func (z shZones) ZoneOf(context.Context, uuid.UUID) (app.Zone, error) { return rqZone, z.err }

// shRepo는 app.Shares의 메모리 구현이다. 호출을 기록한다.
type shRepo struct {
	app.Shares
	calls                                   []string
	rows                                    []domain.Share
	lockErr, revokeErr, revokedListErr      error
	activeByRequesterErr, activeBySharerErr error
	revokeNotChanged                        bool
}

func (r *shRepo) find(pred func(domain.Share) bool) (int, bool) {
	for i, s := range r.rows {
		if pred(s) {
			return i, true
		}
	}
	return 0, false
}

func (r *shRepo) lock(name string, pred func(domain.Share) bool) (domain.Share, error) {
	r.calls = append(r.calls, name)
	if r.lockErr != nil {
		return domain.Share{}, r.lockErr
	}
	if i, ok := r.find(pred); ok {
		return r.rows[i], nil
	}
	return domain.Share{}, app.ErrNotFound
}

func (r *shRepo) LockAsSharer(_ context.Context, sharer, id uuid.UUID) (domain.Share, error) {
	return r.lock("shares.LockAsSharer", func(s domain.Share) bool { return s.ID == id && s.SharerID == sharer })
}

func (r *shRepo) LockAsRequester(_ context.Context, requester, id uuid.UUID) (domain.Share, error) {
	return r.lock("shares.LockAsRequester", func(s domain.Share) bool { return s.ID == id && s.RequesterID == requester })
}

func (r *shRepo) Revoke(_ context.Context, s domain.Share) error {
	r.calls = append(r.calls, "shares.Revoke")
	if r.revokeErr != nil {
		return r.revokeErr
	}
	if r.revokeNotChanged {
		return app.ErrNotChanged
	}
	i, _ := r.find(func(x domain.Share) bool { return x.ID == s.ID })
	r.rows[i] = s
	return nil
}

func (r *shRepo) ActiveByRequester(_ context.Context, me uuid.UUID) ([]domain.Share, error) {
	return r.pick(r.activeByRequesterErr, func(s domain.Share) bool { return s.RequesterID == me && s.Status == domain.ShareActive }, false)
}

func (r *shRepo) ActiveBySharer(_ context.Context, me uuid.UUID) ([]domain.Share, error) {
	return r.pick(r.activeBySharerErr, func(s domain.Share) bool { return s.SharerID == me && s.Status == domain.ShareActive }, false)
}

func (r *shRepo) RevokedByRequester(_ context.Context, me uuid.UUID) ([]domain.Share, error) {
	return r.pick(r.revokedListErr, func(s domain.Share) bool { return s.RequesterID == me && s.Status == domain.ShareRevoked }, true)
}

// pick은 조건에 맞는 행을 최신순(철회 기록은 철회 시각순)으로 돌려준다.
func (r *shRepo) pick(err error, pred func(domain.Share) bool, byRevoked bool) ([]domain.Share, error) {
	if err != nil {
		return nil, err
	}
	var out []domain.Share
	for _, s := range r.rows {
		if pred(s) {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b domain.Share) int {
		if byRevoked {
			return b.RevokedAt.Compare(*a.RevokedAt)
		}
		return b.StartedAt.Compare(a.StartedAt)
	})
	return out, nil
}

// 시험 인물. a는 뉴욕 회원이고 b·c·d·e·f는 공유자 또는 요청자다.
type shFixture struct {
	a, b, c, d, e, f  uuid.UUID
	catB, catB2, catA uuid.UUID
	repo              *shRepo
	cats              *shCats
	members           shMembers
	svc               *app.ShareService
	clk               *rqClock
}

func newShFixture(t *testing.T, logins app.LoginIDs) *shFixture {
	t.Helper()
	f := &shFixture{
		a: uuid.NewV7(), b: uuid.NewV7(), c: uuid.NewV7(), d: uuid.NewV7(), e: uuid.NewV7(), f: uuid.NewV7(),
		catB: uuid.NewV7(), catB2: uuid.NewV7(), catA: uuid.NewV7(),
		repo: &shRepo{}, clk: &rqClock{now: time.Date(2027, 3, 2, 1, 0, 0, 0, time.UTC)},
	}
	f.members = shMembers{names: map[uuid.UUID]app.MemberName{
		f.a: {DisplayName: "지수"}, f.b: {DisplayName: "김민호"}, f.c: {DisplayName: "박수진"}, f.d: {DisplayName: "한도윤"},
		f.e: {Withdrawn: true}, f.f: {DisplayName: "이서연"},
	}}
	f.cats = &shCats{byOwner: map[uuid.UUID][]app.Category{
		f.b: {{ID: uuid.NewV7(), Name: "기본", IsDefault: true}, {ID: f.catB, Name: "출장"}, {ID: f.catB2, Name: "교육"}},
		f.a: {{ID: f.catA, Name: "기본", IsDefault: true}},
	}}
	f.svc = app.NewShares(app.SharesDeps{
		Tx: rqTx{}, Shares: f.repo, Members: f.members, Categories: f.cats, Zones: shZones{}, Clock: f.clk, LoginIDs: logins,
	})
	return f
}

func (f *shFixture) active(requester, sharer uuid.UUID, startedAt time.Time, scope ...uuid.UUID) domain.Share {
	sc, err := domain.NewShareScope(scope)
	if err != nil {
		panic(err)
	}
	s, err := domain.NewShare(uuid.NewV7(), requester, sharer, sc, startedAt)
	if err != nil {
		panic(err)
	}
	f.repo.rows = append(f.repo.rows, s)
	return s
}

func (f *shFixture) revoked(requester, sharer uuid.UUID, startedAt, revokedAt time.Time, reason domain.RevokeReason) domain.Share {
	s := f.active(requester, sharer, startedAt, uuid.NewV7())
	if err := s.Revoke(reason, revokedAt); err != nil {
		panic(err)
	}
	f.repo.rows[len(f.repo.rows)-1] = s
	return s
}

func TestOverview_AC63_BR46_ReceivingGivingAndRevokedHistory(t *testing.T) {
	f := newShFixture(t, nil)
	// A는 B에게서 공유받는 중(범위 출장·교육), C·D는 철회, E는 탈퇴한 공유자, F에게는 공유 중이다.
	seoul := time.Date(2027, 3, 1, 15, 0, 0, 0, time.UTC) // 서울 2027-03-02 00:00
	recvB := f.active(f.a, f.b, seoul, f.catB, f.catB2)
	cancel := f.revoked(f.a, f.c, seoul.Add(-48*time.Hour), time.Date(2027, 3, 2, 1, 0, 0, 0, time.UTC), domain.RevokeSharerCanceled)
	emptied := f.revoked(f.a, f.d, seoul.Add(-72*time.Hour), time.Date(2027, 2, 12, 14, 30, 0, 0, time.UTC), domain.RevokeScopeEmptied)
	gone := f.revoked(f.a, f.e, seoul.Add(-96*time.Hour), time.Date(2027, 2, 20, 3, 0, 0, 0, time.UTC), domain.RevokeMemberWithdrawn)
	give := f.active(f.f, f.a, seoul, f.catA)
	svc := app.NewShares(app.SharesDeps{
		Tx: rqTx{}, Shares: f.repo, Members: f.members, Categories: f.cats, Zones: shZones{}, Clock: f.clk,
		LoginIDs: shLoginIDs{ids: map[uuid.UUID]string{f.f: "seoyeon"}},
	})

	ov, err := svc.Overview(context.Background(), f.a)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Zone.Name != "America/New_York" {
		t.Errorf("zone = %q", ov.Zone.Name)
	}

	if len(ov.Receiving) != 1 || ov.Receiving[0].ShareID != recvB.ID {
		t.Fatalf("receiving = %+v", ov.Receiving)
	}
	r := ov.Receiving[0]
	if r.Sharer.DisplayName == nil || *r.Sharer.DisplayName != "김민호" || r.Sharer.Withdrawn || r.Sharer.LoginID != nil {
		t.Errorf("sharer = %+v, 표시 이름만 있어야 한다(Q-89)", r.Sharer)
	}
	// 범위는 공유자 카테고리 목록 순서('기본' 먼저, 이후 만든 순)를 따르고 이름이 붙는다.
	if len(r.Scope) != 2 || r.Scope[0].Name != "출장" || r.Scope[1].Name != "교육" {
		t.Errorf("scope = %+v", r.Scope)
	}

	// 철회 기록은 철회 최신순이며 사유와 철회 시각이 있다(BR-46, Q-174).
	gotIDs := make([]uuid.UUID, 0, 3)
	for _, v := range ov.Revoked {
		gotIDs = append(gotIDs, v.ShareID)
	}
	if want := []uuid.UUID{cancel.ID, gone.ID, emptied.ID}; !slices.Equal(gotIDs, want) {
		t.Fatalf("revoked 순서 = %v, want %v", gotIDs, want)
	}
	if v := ov.Revoked[0]; v.RevokeReason != domain.RevokeSharerCanceled || !v.RevokedAt.Equal(*cancel.RevokedAt) ||
		v.Sharer.DisplayName == nil || *v.Sharer.DisplayName != "박수진" {
		t.Errorf("C = %+v", v)
	}
	if v := ov.Revoked[2]; v.RevokeReason != domain.RevokeScopeEmptied || *v.Sharer.DisplayName != "한도윤" {
		t.Errorf("D = %+v", v)
	}
	// 탈퇴한 공유자는 이름 없이 withdrawn이다(BR-07).
	if v := ov.Revoked[1]; v.Sharer.DisplayName != nil || !v.Sharer.Withdrawn || v.RevokeReason != domain.RevokeMemberWithdrawn {
		t.Errorf("E = %+v", v)
	}

	// 공유 중 관계의 요청자에게는 로그인 식별자도 준다(Q-89).
	if len(ov.Giving) != 1 || ov.Giving[0].ShareID != give.ID {
		t.Fatalf("giving = %+v", ov.Giving)
	}
	g := ov.Giving[0]
	if g.Requester.LoginID == nil || *g.Requester.LoginID != "seoyeon" || *g.Requester.DisplayName != "이서연" {
		t.Errorf("requester = %+v", g.Requester)
	}
	if len(g.Scope) != 1 || g.Scope[0].Name != "기본" {
		t.Errorf("giving scope = %+v", g.Scope)
	}
	// B의 카테고리는 한 번만 읽는다.
	if n := countOf(f.cats.asked, f.b); n != 1 {
		t.Errorf("ListOwned(B) %d번", n)
	}
}

func countOf(ids []uuid.UUID, id uuid.UUID) int {
	n := 0
	for _, v := range ids {
		if v == id {
			n++
		}
	}
	return n
}

func TestOverview_Q213_SharerSeesNoRevokedHistoryAndEmptyListsAreNotNil(t *testing.T) {
	f := newShFixture(t, nil)
	f.revoked(f.a, f.b, f.clk.now.Add(-time.Hour), f.clk.now, domain.RevokeSharerCanceled)

	// B는 이 관계의 공유자다. 철회 기록은 요청자에게만 보인다.
	ov, err := f.svc.Overview(context.Background(), f.b)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Receiving == nil || ov.Giving == nil || ov.Revoked == nil {
		t.Errorf("빈 목록이 nil이다: %+v", ov)
	}
	if len(ov.Receiving)+len(ov.Giving)+len(ov.Revoked) != 0 {
		t.Errorf("공유자에게 철회 기록이 보인다: %+v", ov)
	}
}

func TestOverview_Q89_GivingWithoutLoginIDPortHasNullLoginID(t *testing.T) {
	f := newShFixture(t, nil)
	f.active(f.f, f.a, f.clk.now, f.catA)
	ov, err := f.svc.Overview(context.Background(), f.a)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Giving[0].Requester.LoginID != nil || ov.Giving[0].Requester.DisplayName == nil {
		t.Errorf("requester = %+v", ov.Giving[0].Requester)
	}
}

func TestOverview_UnknownCounterpartLooksWithdrawn_BR07(t *testing.T) {
	f := newShFixture(t, nil)
	f.active(f.a, uuid.NewV7(), f.clk.now, f.catB)
	ov, err := f.svc.Overview(context.Background(), f.a)
	if err != nil {
		t.Fatal(err)
	}
	if !ov.Receiving[0].Sharer.Withdrawn || ov.Receiving[0].Sharer.DisplayName != nil {
		t.Errorf("sharer = %+v", ov.Receiving[0].Sharer)
	}
	if len(ov.Receiving[0].Scope) != 0 {
		t.Errorf("알 수 없는 카테고리가 보인다: %+v", ov.Receiving[0].Scope)
	}
}

func TestOverview_RevokedWithoutRecordIsAnError(t *testing.T) {
	f := newShFixture(t, nil)
	s := f.revoked(f.a, f.b, f.clk.now, f.clk.now, domain.RevokeSharerCanceled)
	s.RevokedAt = nil
	f.repo.rows[0] = s
	if _, err := f.svc.Overview(context.Background(), f.a); err == nil {
		t.Error("철회 기록이 빠진 행이 조용히 통과했다")
	}
}

func TestOverview_PortErrorsAreWrapped(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name  string
		setup func(f *shFixture) *app.ShareService
	}{
		{"receiving", func(f *shFixture) *app.ShareService { f.repo.activeByRequesterErr = boom; return f.svc }},
		{"giving", func(f *shFixture) *app.ShareService { f.repo.activeBySharerErr = boom; return f.svc }},
		{"revoked", func(f *shFixture) *app.ShareService { f.repo.revokedListErr = boom; return f.svc }},
		{"names", func(f *shFixture) *app.ShareService {
			f.members.err = boom
			return app.NewShares(app.SharesDeps{Tx: rqTx{}, Shares: f.repo, Members: f.members, Categories: f.cats, Zones: shZones{}, Clock: f.clk})
		}},
		{"login ids", func(f *shFixture) *app.ShareService {
			return app.NewShares(app.SharesDeps{Tx: rqTx{}, Shares: f.repo, Members: f.members, Categories: f.cats, Zones: shZones{}, Clock: f.clk,
				LoginIDs: shLoginIDs{err: boom}})
		}},
		{"zone", func(f *shFixture) *app.ShareService {
			return app.NewShares(app.SharesDeps{Tx: rqTx{}, Shares: f.repo, Members: f.members, Categories: f.cats, Zones: shZones{err: boom}, Clock: f.clk})
		}},
		{"categories", func(f *shFixture) *app.ShareService { f.cats.err = boom; return f.svc }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newShFixture(t, nil)
			f.active(f.a, f.b, f.clk.now, f.catB)
			f.active(f.f, f.a, f.clk.now, f.catA)
			f.revoked(f.a, f.c, f.clk.now, f.clk.now, domain.RevokeSharerCanceled)
			svc := tc.setup(f)
			if _, err := svc.Overview(context.Background(), f.a); !errors.Is(err, boom) {
				t.Errorf("err = %v", err)
			}
		})
	}
	t.Run("categories of mine only", func(t *testing.T) {
		f := newShFixture(t, nil)
		f.active(f.f, f.a, f.clk.now, f.catA)
		f.cats.err = boom
		if _, err := f.svc.Overview(context.Background(), f.a); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestCancel_AC64_BR44_BR46_RevokesAndSecondCancelConflicts(t *testing.T) {
	f := newShFixture(t, nil)
	s := f.active(f.a, f.b, f.clk.now.Add(-time.Hour), f.catB)

	if err := f.svc.Cancel(context.Background(), f.b, s.ID); err != nil {
		t.Fatal(err)
	}
	// 관계 FOR UPDATE(LockAsSharer) 다음에 철회(범위 삭제 포함)다(데이터 모델 9.2절).
	if want := []string{"shares.LockAsSharer", "shares.Revoke"}; !slices.Equal(f.repo.calls, want) {
		t.Errorf("calls = %v, want %v", f.repo.calls, want)
	}
	got := f.repo.rows[0]
	if got.Status != domain.ShareRevoked || got.RevokeReason == nil || *got.RevokeReason != domain.RevokeSharerCanceled ||
		got.RevokedAt == nil || !got.RevokedAt.Equal(f.clk.now) || !got.Scope.IsEmpty() {
		t.Errorf("share = %+v", got)
	}

	err := f.svc.Cancel(context.Background(), f.b, s.ID)
	wantCode(t, err, "SHARE_ALREADY_REVOKED", domain.KindConflict)
	if !errors.Is(err, domain.ErrShareAlreadyRevoked) {
		t.Errorf("err = %v", err)
	}
	// 이미 철회된 관계는 다시 쓰지 않는다.
	if n := countOf2(f.repo.calls, "shares.Revoke"); n != 1 {
		t.Errorf("Revoke 호출 %d번", n)
	}
}

func countOf2(calls []string, name string) int {
	n := 0
	for _, c := range calls {
		if c == name {
			n++
		}
	}
	return n
}

func TestCancel_Q94_OnlyTheSharerCanCancel(t *testing.T) {
	f := newShFixture(t, nil)
	s := f.active(f.a, f.b, f.clk.now, f.catB)
	for name, who := range map[string]uuid.UUID{"requester": f.a, "stranger": f.c} {
		err := f.svc.Cancel(context.Background(), who, s.ID)
		wantCode(t, err, "SHARE_NOT_FOUND", "not_found")
		if !errors.Is(err, app.ErrShareNotFound) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	wantCode(t, f.svc.Cancel(context.Background(), f.b, uuid.NewV7()), "SHARE_NOT_FOUND", "not_found")
	if f.repo.rows[0].Status != domain.ShareActive {
		t.Error("남이 취소할 수 있다")
	}
}

func TestRelease_AC65_BR45_Q94_OnlyTheRequesterCanRelease(t *testing.T) {
	f := newShFixture(t, nil)
	s := f.active(f.a, f.b, f.clk.now.Add(-time.Hour), f.catB)

	// 공유자와 남은 해제할 수 없고, 공유가 있는지도 알 수 없다.
	for name, who := range map[string]uuid.UUID{"sharer": f.b, "stranger": f.c} {
		wantCode(t, f.svc.Release(context.Background(), who, s.ID), "SHARE_NOT_FOUND", "not_found")
		if f.repo.rows[0].Status != domain.ShareActive {
			t.Fatalf("%s가 해제했다", name)
		}
	}

	if err := f.svc.Release(context.Background(), f.a, s.ID); err != nil {
		t.Fatal(err)
	}
	got := f.repo.rows[0]
	if got.Status != domain.ShareRevoked || *got.RevokeReason != domain.RevokeRequesterReleased || !got.Scope.IsEmpty() {
		t.Errorf("share = %+v", got)
	}
	if !slices.Contains(f.repo.calls, "shares.LockAsRequester") {
		t.Errorf("calls = %v", f.repo.calls)
	}
	wantCode(t, f.svc.Release(context.Background(), f.a, s.ID), "SHARE_ALREADY_REVOKED", domain.KindConflict)
}

func TestRevoke_BR46_LostRaceIsAlreadyRevoked(t *testing.T) {
	f := newShFixture(t, nil)
	s := f.active(f.a, f.b, f.clk.now, f.catB)
	f.repo.revokeNotChanged = true
	wantCode(t, f.svc.Cancel(context.Background(), f.b, s.ID), "SHARE_ALREADY_REVOKED", domain.KindConflict)
}

func TestRevoke_PortErrorsAreWrapped(t *testing.T) {
	boom := errors.New("boom")
	f := newShFixture(t, nil)
	s := f.active(f.a, f.b, f.clk.now, f.catB)
	f.repo.lockErr = boom
	if err := f.svc.Cancel(context.Background(), f.b, s.ID); !errors.Is(err, boom) {
		t.Errorf("lock: err = %v", err)
	}
	f.repo.lockErr, f.repo.revokeErr = nil, boom
	if err := f.svc.Release(context.Background(), f.a, s.ID); !errors.Is(err, boom) {
		t.Errorf("revoke: err = %v", err)
	}
}
