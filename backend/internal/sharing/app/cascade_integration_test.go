//go:build integration

// 카테고리 삭제·탈퇴의 공유 연쇄 통합 시험(BE-40). 실제 PostgreSQL, 동기 디스패처, 공유 구독자, 일정 구독자, 카테고리 서비스를 조립해
// 완료 조건을 증명한다: AC-16·AC-17 범위 축소와 SCOPE_EMPTIED 철회, EP-33 영향 응답, AC-10 탈퇴 연쇄(MEMBER_WITHDRAWN, CANCELED·EXPIRED,
// 보낸 메시지 NULL), 구독자 오류 시 호출자 트랜잭션 전체 되돌림(ADR-08), 같은 관계를 두고 경쟁하는 삭제의 잠금 순서(데이터 모델 9.1·9.2절).
// 시각은 UTC 순간이다.
package app_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	memberpg "tcalendar/backend/internal/member/adapter/postgres"
	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/platform/events"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	scheduleapi "tcalendar/backend/internal/schedule/api"
	scheduleapp "tcalendar/backend/internal/schedule/app"
	sharingmember "tcalendar/backend/internal/sharing/adapter/member"
	sharingschedule "tcalendar/backend/internal/sharing/adapter/schedule"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

type cascadeEvents struct{ d *events.Dispatcher }

func (c cascadeEvents) CategoryDeleted(ctx context.Context, categoryID, ownerID uuid.UUID, at time.Time) error {
	return c.d.Publish(ctx, scheduleapi.CategoryDeleted{CategoryID: categoryID, OwnerID: ownerID, At: at})
}

type cascadeEnv struct {
	*rcIntEnv
	d          *events.Dispatcher
	categories *scheduleapp.CategoryService
	members    *memberpg.MemberRepository
}

// newCascadeEnv는 조립 루트와 같은 구독 순서를 쓴다. extra가 있으면 맨 뒤 구독자로 둔다(실패 주입용).
func newCascadeEnv(t *testing.T, extra func(context.Context) error) *cascadeEnv {
	t.Helper()
	base := newRcIntEnv(t)
	facade := memberapi.NewFacade(memberpg.NewMemberRepository(base.tx))
	members := sharingmember.NewMembers(facade, facade)
	catRepo := schedulepg.NewCategoryRepository(base.tx)
	sharerCats := sharingschedule.NewCategories(schedulepg.NewCategoryFacade(catRepo))

	cascade := app.NewCascade(app.CascadeDeps{Shares: base.shares, Requests: base.reqs, Categories: sharerCats})
	impact := app.NewCategoryImpact(app.CategoryImpactDeps{
		Shares: base.shares, Members: members, Categories: sharerCats, LoginIDs: sharingmember.NewLoginIDs(facade),
	})
	d := events.NewDispatcher()
	events.Subscribe(d, "sharing.on_category_deleted", cascade.OnCategoryDeleted)
	// MemberWithdrawn: 공유 구독자가 일정 구독자보다 먼저다(아키텍처 5.5절).
	events.Subscribe(d, "sharing.on_member_withdrawn", cascade.OnMemberWithdrawn)
	events.Subscribe(d, "schedule.category.on_member_withdrawn",
		scheduleapp.NewCategorySubscribers(catRepo, schedulepg.NewOwnerScheduleRepository(base.tx), base.clk).OnMemberWithdrawn)
	if extra != nil {
		events.Subscribe(d, "test.fail_last", func(ctx context.Context, _ memberapi.MemberWithdrawn) error { return extra(ctx) })
		events.Subscribe(d, "test.fail_last_category", func(ctx context.Context, _ scheduleapi.CategoryDeleted) error { return extra(ctx) })
	}
	return &cascadeEnv{
		rcIntEnv: base, d: d, members: memberpg.NewMemberRepository(base.tx),
		categories: scheduleapp.NewCategories(scheduleapp.CategoriesDeps{
			Tx: base.tx, Categories: catRepo, Events: cascadeEvents{d: d}, Clock: base.clk,
			Shares: sharingschedule.NewCategoryImpacts(impact),
		}),
	}
}

// withdraw는 탈퇴 트랜잭션을 흉내 낸다. 회원 행을 잠그고 이벤트를 발행한 뒤 회원 상태를 WITHDRAWN으로 바꾼다(BE-20 순서).
func (e *cascadeEnv) withdraw(ctx context.Context, id uuid.UUID) error {
	return e.tx.InTx(ctx, func(ctx context.Context) error {
		dbtx, err := e.tx.DB(ctx)
		if err != nil {
			return err
		}
		if _, err := dbtx.Exec(ctx, `SELECT 1 FROM members WHERE id = $1 FOR UPDATE`, id); err != nil {
			return err
		}
		if err := e.d.Publish(ctx, memberapi.MemberWithdrawn{MemberID: id, At: e.clk.Now()}); err != nil {
			return err
		}
		return e.members.Withdraw(ctx, id, e.clk.Now())
	})
}

func (e *cascadeEnv) scopeOf(t *testing.T, shareID uuid.UUID) []uuid.UUID {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT category_id FROM share_scope_categories WHERE share_id = $1 ORDER BY category_id`, shareID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

func (e *cascadeEnv) categoryExists(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM categories WHERE id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func (e *cascadeEnv) message(t *testing.T, id uuid.UUID) *string {
	t.Helper()
	var m *string
	if err := e.pool.QueryRow(context.Background(), `SELECT message FROM share_requests WHERE id = $1`, id).Scan(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func (e *cascadeEnv) assertRevoked(t *testing.T, shareID uuid.UUID, reason string) {
	t.Helper()
	st, got, at := e.status(t, shareID)
	if st != "REVOKED" || got == nil || *got != reason || at == nil || !at.Equal(shT0) {
		t.Errorf("관계 %s = %s, %v, %v, want REVOKED, %s, %v", shareID, st, got, at, reason, shT0)
	}
	if n := e.scopeRows(t, shareID); n != 0 {
		t.Errorf("철회된 관계의 범위 행 = %d, want 0", n)
	}
}

func TestCategoryDeleteIntegration_AC16_AC17_BR16_BR47_ScopeReducedAndEmptiedAndImpact(t *testing.T) {
	e := newCascadeEnv(t, nil)
	ctx := context.Background()
	b := e.member(t, "minho_kim", "김민호", "Asia/Seoul")
	a := e.member(t, "jisu_lee", "지수", "America/New_York")
	c := e.member(t, "sujin_park", "박수진", "Asia/Seoul")
	d := e.member(t, "doyun_han", "한도윤", "Asia/Seoul")
	bDefault, bFit, bWork := e.category(t, b, "기본", true), e.category(t, b, "운동", false), e.category(t, b, "업무", false)
	onlyFit := e.share(t, a, b, shT0, bFit)           // {운동}뿐 → 철회
	fitAndWork := e.share(t, c, b, shT0, bFit, bWork) // {운동, 업무} → {업무}
	defaultOnly := e.share(t, d, b, shT0, bDefault)   // 영향 없음, 기본을 공유받음

	// EP-33: 영향받는 관계와 범위 소멸 여부.
	impact, err := e.categories.DeletionImpact(ctx, b, bFit)
	if err != nil {
		t.Fatal(err)
	}
	if len(impact.ShareImpacts) != 2 {
		t.Fatalf("영향 관계 = %+v, want 2건(운동을 범위에 둔 A, C)", impact.ShareImpacts)
	}
	byShare := map[uuid.UUID]scheduleapp.CategoryShareImpact{}
	for _, s := range impact.ShareImpacts {
		byShare[s.ShareID] = s
	}
	if got := byShare[onlyFit.ID]; got.Result != scheduleapp.ShareImpactRevoked || len(got.RemainingScope) != 0 || *got.Requester.DisplayName != "지수" || *got.Requester.LoginID != "jisu_lee" {
		t.Errorf("A 영향 = %+v, want REVOKED, 남는 범위 없음, 지수(jisu_lee)", got)
	}
	got := byShare[fitAndWork.ID]
	if got.Result != scheduleapp.ShareImpactScopeReduced || len(got.RemainingScope) != 1 || got.RemainingScope[0].ID != bWork || got.RemainingScope[0].Initial != "업" {
		t.Errorf("C 영향 = %+v, want SCOPE_REDUCED, 남는 범위 {업무}", got)
	}
	if len(impact.DefaultCategorySharedWith) != 1 || *impact.DefaultCategorySharedWith[0].DisplayName != "한도윤" {
		t.Errorf("기본을 공유받는 사람 = %+v, want 한도윤", impact.DefaultCategorySharedWith)
	}
	if st, _, _ := e.status(t, onlyFit.ID); st != "ACTIVE" {
		t.Errorf("영향 조회가 관계를 바꿨다: %s", st)
	}

	// 삭제: 같은 트랜잭션에서 범위 정리와 철회.
	if err := e.categories.Delete(ctx, b, bFit); err != nil {
		t.Fatalf("카테고리 삭제 실패: %v", err)
	}
	if e.categoryExists(t, bFit) {
		t.Error("카테고리가 남아 있다")
	}
	e.assertRevoked(t, onlyFit.ID, "SCOPE_EMPTIED")
	if st, reason, _ := e.status(t, fitAndWork.ID); st != "ACTIVE" || reason != nil {
		t.Errorf("{운동, 업무} 관계 = %s, %v, want ACTIVE", st, reason)
	}
	if scope := e.scopeOf(t, fitAndWork.ID); !slices.Equal(scope, []uuid.UUID{bWork}) {
		t.Errorf("{운동, 업무} 관계의 범위 = %v, want {업무}", scope)
	}
	if st, _, _ := e.status(t, defaultOnly.ID); st != "ACTIVE" || len(e.scopeOf(t, defaultOnly.ID)) != 1 {
		t.Errorf("무관한 관계가 바뀌었다: %s", st)
	}
}

func TestCategoryDeleteIntegration_ADR08_SubscriberFailureRollsBackDeleteAndCascade(t *testing.T) {
	boom := errors.New("뒤 구독자 실패")
	e := newCascadeEnv(t, func(context.Context) error { return boom })
	b := e.member(t, "minho_kim", "김민호", "Asia/Seoul")
	a := e.member(t, "jisu_lee", "지수", "Asia/Seoul")
	e.category(t, b, "기본", true)
	fit := e.category(t, b, "운동", false)
	sh := e.share(t, a, b, shT0, fit)

	err := e.categories.Delete(context.Background(), b, fit)
	if !errors.Is(err, boom) {
		t.Fatalf("Delete 오류 = %v, want boom", err)
	}
	if st, _, _ := e.status(t, sh.ID); st != "ACTIVE" || len(e.scopeOf(t, sh.ID)) != 1 || !e.categoryExists(t, fit) {
		t.Errorf("되돌려지지 않았다: 관계 %s, 범위 %d, 카테고리 %v", st, len(e.scopeOf(t, sh.ID)), e.categoryExists(t, fit))
	}
}

func TestCategoryDeleteIntegration_Q186_RacingDeletesOfTwoScopeCategoriesRevokeExactlyOnce(t *testing.T) {
	for i := 0; i < 4; i++ {
		e := newCascadeEnv(t, nil)
		b := e.member(t, "minho_kim", "김민호", "Asia/Seoul")
		a := e.member(t, "jisu_lee", "지수", "Asia/Seoul")
		e.category(t, b, "기본", true)
		fit, work := e.category(t, b, "운동", false), e.category(t, b, "업무", false)
		sh := e.share(t, a, b, shT0, fit, work)

		var wg sync.WaitGroup
		errs := make([]error, 2)
		for n, id := range []uuid.UUID{fit, work} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[n] = e.categories.Delete(context.Background(), b, id)
			}()
		}
		wg.Wait()
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("회차 %d: 동시 삭제 오류 = %v (교착 없이 둘 다 성공해야 한다)", i, errs)
		}
		e.assertRevoked(t, sh.ID, "SCOPE_EMPTIED")
	}
}

func TestCategoryDeleteIntegration_BR44_RacingSharerCancelAndCategoryDeleteEndRevokedWithoutDeadlock(t *testing.T) {
	for i := 0; i < 4; i++ {
		e := newCascadeEnv(t, nil)
		b := e.member(t, "minho_kim", "김민호", "Asia/Seoul")
		a := e.member(t, "jisu_lee", "지수", "Asia/Seoul")
		e.category(t, b, "기본", true)
		fit := e.category(t, b, "운동", false)
		sh := e.share(t, a, b, shT0, fit)

		var wg sync.WaitGroup
		var delErr, cancelErr error
		wg.Add(2)
		go func() { defer wg.Done(); delErr = e.categories.Delete(context.Background(), b, fit) }()
		go func() { defer wg.Done(); cancelErr = e.svc.Cancel(context.Background(), b, sh.ID) }()
		wg.Wait()
		if delErr != nil {
			t.Fatalf("회차 %d: 삭제 오류 = %v", i, delErr)
		}
		if cancelErr != nil && !errors.Is(cancelErr, domain.ErrShareAlreadyRevoked) {
			t.Fatalf("회차 %d: 취소 오류 = %v, want nil 또는 이미 철회됨", i, cancelErr)
		}
		st, reason, _ := e.status(t, sh.ID)
		if st != "REVOKED" || reason == nil || (*reason != "SCOPE_EMPTIED" && *reason != "SHARER_CANCELED") || e.categoryExists(t, fit) {
			t.Fatalf("회차 %d: 관계 = %s, %v", i, st, reason)
		}
	}
}

func TestWithdrawIntegration_AC10_BR07_Q188_SharesRevokedRequestsClosedMessagesErased(t *testing.T) {
	e := newCascadeEnv(t, nil)
	b := e.member(t, "minho_kim", "김민호", "Asia/Seoul")
	a := e.member(t, "jisu_lee", "지수", "America/New_York")
	c := e.member(t, "sujin_park", "박수진", "Asia/Seoul")
	d := e.member(t, "doyun_han", "한도윤", "Asia/Seoul")
	x := e.member(t, "eunseo_yoon", "윤은서", "Asia/Seoul") // AC-10의 E
	f := e.member(t, "late_user", "늦은 사람", "Asia/Seoul")
	bDefault, bWork := e.category(t, b, "기본", true), e.category(t, b, "업무", false)
	xCat := e.category(t, x, "개인", false)
	e.category(t, a, "기본", true)

	aToB := e.share(t, a, b, shT0, bDefault, bWork) // A→B: 공유자가 탈퇴
	bToX := e.share(t, b, x, shT0, xCat)            // B→E: 요청자가 탈퇴
	cToB := e.request(t, c, b, shT0)                // C→B: 받은 대기
	bToD := e.request(t, b, d, shT0)                // B→D: 보낸 대기
	bToF := e.request(t, b, f, shT0.Add(-200*time.Hour))
	approved := e.request(t, b, x, shT0.Add(-24*time.Hour)) // B→E 승인된 요청(메시지는 지워진다)
	e.exec(t, `UPDATE share_requests SET status = 'APPROVED', processed_at = requested_at + interval '1 hour' WHERE id = $1`, approved.ID)
	aToBRequest := e.request(t, a, b, shT0.Add(-48*time.Hour)) // 남의 요청 메시지는 그대로
	e.exec(t, `UPDATE share_requests SET status = 'APPROVED', processed_at = requested_at + interval '1 hour' WHERE id = $1`, aToBRequest.ID)

	if err := e.withdraw(context.Background(), b); err != nil {
		t.Fatalf("탈퇴 실패: %v", err)
	}

	e.assertRevoked(t, aToB.ID, "MEMBER_WITHDRAWN")
	e.assertRevoked(t, bToX.ID, "MEMBER_WITHDRAWN") // 일정 구독자가 카테고리를 지워도 사유가 SCOPE_EMPTIED가 아니다
	if e.categoryExists(t, bDefault) || e.categoryExists(t, bWork) {
		t.Error("일정 구독자가 탈퇴 회원의 카테고리를 지우지 않았다")
	}
	for name, id := range map[string]uuid.UUID{"C→B": cToB.ID, "B→D": bToD.ID} {
		if st := e.requestStatus(t, id); st != "CANCELED" {
			t.Errorf("%s 요청 = %s, want CANCELED", name, st)
		}
	}
	if st := e.requestStatus(t, bToF.ID); st != "EXPIRED" {
		t.Errorf("기한 지난 B→F 요청 = %s, want EXPIRED", st)
	}
	if st := e.requestStatus(t, approved.ID); st != "APPROVED" {
		t.Errorf("처리된 요청의 상태가 바뀌었다: %s", st)
	}
	for name, id := range map[string]uuid.UUID{"B→D": bToD.ID, "B→F": bToF.ID, "B→E": approved.ID} {
		if m := e.message(t, id); m != nil {
			t.Errorf("%s 요청 메시지 = %q, want NULL(Q-188)", name, *m)
		}
	}
	for name, id := range map[string]uuid.UUID{"C→B": cToB.ID, "A→B": aToBRequest.ID} {
		if m := e.message(t, id); m == nil {
			t.Errorf("%s 요청 메시지가 지워졌다(탈퇴 회원이 보낸 요청이 아니다)", name)
		}
	}
	// 철회된 관계는 요청자 쪽 철회 기록으로 남는다(BR-46).
	if st, _, _ := e.status(t, aToB.ID); st != "REVOKED" {
		t.Errorf("A→B = %s", st)
	}
}

func TestWithdrawIntegration_ADR08_SubscriberFailureRollsBackWholeWithdrawal(t *testing.T) {
	boom := errors.New("뒤 구독자 실패")
	e := newCascadeEnv(t, func(context.Context) error { return boom })
	b := e.member(t, "minho_kim", "김민호", "Asia/Seoul")
	a := e.member(t, "jisu_lee", "지수", "Asia/Seoul")
	d := e.member(t, "doyun_han", "한도윤", "Asia/Seoul")
	bCat := e.category(t, b, "업무", false)
	sh := e.share(t, a, b, shT0, bCat)
	req := e.request(t, b, d, shT0)

	if err := e.withdraw(context.Background(), b); !errors.Is(err, boom) {
		t.Fatalf("탈퇴 오류 = %v, want boom", err)
	}
	if st, _, _ := e.status(t, sh.ID); st != "ACTIVE" || len(e.scopeOf(t, sh.ID)) != 1 || !e.categoryExists(t, bCat) {
		t.Errorf("관계가 되돌려지지 않았다: %s", st)
	}
	if st, m := e.requestStatus(t, req.ID), e.message(t, req.ID); st != "PENDING" || m == nil {
		t.Errorf("요청이 되돌려지지 않았다: %s, %v", st, m)
	}
	var status string
	if err := e.pool.QueryRow(context.Background(), `SELECT status FROM members WHERE id = $1`, b).Scan(&status); err != nil || status != "ACTIVE" {
		t.Errorf("회원 상태 = %s, %v, want ACTIVE", status, err)
	}
}

// 잠금 순서(데이터 모델 9.1절): 탈퇴 구독자는 share_requests → categories → shares 순이므로, 같은 관계를 두고 경쟁하는
// 요청자·공유자 동시 탈퇴도 교착 없이 끝나야 한다. 회원 행은 각 탈퇴가 자기 것만 잠근다.
func TestWithdrawIntegration_Q186_RequesterAndSharerWithdrawingTogetherDoNotDeadlock(t *testing.T) {
	for i := 0; i < 4; i++ {
		e := newCascadeEnv(t, nil)
		a := e.member(t, "jisu_lee", "지수", "Asia/Seoul")
		b := e.member(t, "minho_kim", "김민호", "Asia/Seoul")
		aCat, bCat := e.category(t, a, "개인", false), e.category(t, b, "업무", false)
		ab := e.share(t, a, b, shT0, bCat)
		ba := e.share(t, b, a, shT0, aCat)
		e.request(t, a, b, shT0.Add(-time.Hour)) // 같은 쌍 반대 방향의 대기 요청도 잠금 대상이 된다

		var wg sync.WaitGroup
		errs := make([]error, 2)
		for n, id := range []uuid.UUID{a, b} {
			wg.Add(1)
			go func() { defer wg.Done(); errs[n] = e.withdraw(context.Background(), id) }()
		}
		wg.Wait()
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("회차 %d: 동시 탈퇴 오류 = %v", i, errs)
		}
		e.assertRevoked(t, ab.ID, "MEMBER_WITHDRAWN")
		e.assertRevoked(t, ba.ID, "MEMBER_WITHDRAWN")
	}
}
