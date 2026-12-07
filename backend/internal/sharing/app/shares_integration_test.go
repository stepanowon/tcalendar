//go:build integration

// 공유 관계 조회·공유 취소·공유 해제 통합 시험(BE-37). 실제 PostgreSQL, 저장소, 제약 매핑, 회원 파사드, 카테고리 파사드를 조립해
// 완료 조건을 증명한다: AC-63 조회(공유 중 B, 철회됨 C·D), AC-64 취소 뒤 REVOKED·범위 행 없음·두 번째 취소 409,
// AC-65 요청자가 아닌 회원의 해제 404, 탈퇴한 상대의 MemberRef, 동시 취소·해제에서 1건만 성공(데이터 모델 9.2절).
// 시각은 UTC 순간이고 시간대는 이름(America/New_York)으로 명시한다.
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
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/db"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	sharingmember "tcalendar/backend/internal/sharing/adapter/member"
	sharingpg "tcalendar/backend/internal/sharing/adapter/postgres"
	sharingschedule "tcalendar/backend/internal/sharing/adapter/schedule"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
	"tcalendar/backend/internal/testkit"

	"github.com/jackc/pgx/v5/pgxpool"
)

const shPwdHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNo"

var shT0 = time.Date(2027, 3, 1, 15, 0, 0, 0, time.UTC) // 서울 2027-03-02 00:00, 뉴욕 03-01 10:00

type shIntEnv struct {
	pool   *pgxpool.Pool
	tx     *db.TxManager
	shares *sharingpg.ShareRepository
	svc    *app.ShareService
	clk    *clock.Fixed
}

func newShIntEnv(t *testing.T) *shIntEnv {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 Up 실패: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	mapper := db.NewErrorMapper()
	for _, table := range []map[string]error{sharingpg.ConstraintErrors(), schedulepg.ConstraintErrors()} {
		for name, e := range table {
			if err := mapper.Register(name, e); err != nil {
				t.Fatal(err)
			}
		}
	}
	tx := db.NewTxManager(pool, mapper)
	facade := memberapi.NewFacade(memberpg.NewMemberRepository(tx))
	e := &shIntEnv{pool: pool, tx: tx, shares: sharingpg.NewShareRepository(tx), clk: clock.NewFixed(shT0)}
	e.svc = app.NewShares(app.SharesDeps{
		Tx: tx, Shares: e.shares, Members: sharingmember.NewMembers(facade, facade),
		Categories: sharingschedule.NewCategories(schedulepg.NewCategoryFacade(schedulepg.NewCategoryRepository(tx))),
		Zones:      sharingmember.NewTimeZones(facade), Clock: e.clk,
	})
	return e
}

func (e *shIntEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("SQL 실패: %v\n%s", err, sql)
	}
}

func (e *shIntEnv) member(t *testing.T, loginID, name, zone string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	e.exec(t, `
INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone, registered_at, activated_at, updated_at)
VALUES ($1, $2, 'ACTIVE', $2 || '@example.com', $3, $4, $5, $6, $6, $6)`, id, loginID, name, shPwdHash, zone, shT0)
	return id
}

func (e *shIntEnv) category(t *testing.T, owner uuid.UUID, name string, isDefault bool) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	e.exec(t, `INSERT INTO categories (id, owner_id, name, is_default, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`,
		id, owner, name, isDefault, shT0)
	return id
}

// share는 ACTIVE 관계와 범위 행을 저장한다.
func (e *shIntEnv) share(t *testing.T, requester, sharer uuid.UUID, at time.Time, cats ...uuid.UUID) domain.Share {
	t.Helper()
	scope, err := domain.NewShareScope(cats)
	if err != nil {
		t.Fatal(err)
	}
	s, err := domain.NewShare(uuid.NewV7(), requester, sharer, scope, at)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.tx.InTx(context.Background(), func(ctx context.Context) error { return e.shares.Create(ctx, s) }); err != nil {
		t.Fatalf("관계 저장 실패: %v", err)
	}
	return s
}

func (e *shIntEnv) scopeRows(t *testing.T, shareID uuid.UUID) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM share_scope_categories WHERE share_id = $1`, shareID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *shIntEnv) status(t *testing.T, shareID uuid.UUID) (status string, reason *string, revokedAt *time.Time) {
	t.Helper()
	if err := e.pool.QueryRow(context.Background(), `SELECT status, revoke_reason, revoked_at FROM shares WHERE id = $1`, shareID).
		Scan(&status, &reason, &revokedAt); err != nil {
		t.Fatal(err)
	}
	return status, reason, revokedAt
}

func TestOverviewIntegration_AC63_BR46_ActiveRevokedAndWithdrawnCounterpart(t *testing.T) {
	e := newShIntEnv(t)
	a := e.member(t, "jisu_lee", "지수", "America/New_York")
	b := e.member(t, "minho_kim", "김민호", "Asia/Seoul")
	c := e.member(t, "sujin_park", "박수진", "Asia/Seoul")
	d := e.member(t, "doyun_han", "한도윤", "Asia/Seoul")
	w := e.member(t, "gone_user", "곧 탈퇴", "Asia/Seoul")
	f := e.member(t, "seoyeon_lee", "이서연", "Asia/Seoul")
	bDefault, bTrip, bEdu := e.category(t, b, "기본", true), e.category(t, b, "출장", false), e.category(t, b, "교육", false)
	cCat, dCat, wCat := e.category(t, c, "업무", false), e.category(t, d, "디자인", false), e.category(t, w, "개인", false)
	aCat := e.category(t, a, "내 일정", false)

	// B: 공유 중(출장·교육). C: 공유자가 취소. D: 범위가 비어 철회. W: 공유자 탈퇴로 철회. F는 A에게서 공유받는 중이다.
	early := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) // 모든 철회 시각보다 앞선다(ck_shares_revoked_after_start)
	recvB := e.share(t, a, b, shT0.Add(-time.Hour), bEdu, bTrip)
	_ = bDefault
	shC := e.share(t, a, c, early, cCat)
	shD := e.share(t, a, d, early, dCat)
	shW := e.share(t, a, w, early, wCat)
	givingF := e.share(t, f, a, shT0.Add(-2*time.Hour), aCat)

	ctx := context.Background()
	e.clk.Set(time.Date(2027, 3, 2, 1, 0, 0, 0, time.UTC)) // 뉴욕 03-01 20:00
	if err := e.svc.Cancel(ctx, c, shC.ID); err != nil {
		t.Fatal(err)
	}
	e.clk.Set(time.Date(2027, 2, 12, 14, 30, 0, 0, time.UTC)) // 뉴욕 02-12 09:30. 범위 소진은 카테고리 삭제 경로(BR-47)다.
	if err := e.tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := e.shares.RemoveCategoryFromScopes(ctx, d, dCat); err != nil {
			return err
		}
		revoked, err := e.shares.RevokeWithEmptyScope(ctx, []uuid.UUID{shD.ID}, e.clk.Now())
		if len(revoked) != 1 {
			t.Errorf("범위 소진 철회 %d건", len(revoked))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e.clk.Set(time.Date(2027, 2, 20, 3, 0, 0, 0, time.UTC))
	if err := e.tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := e.shares.DeleteScopesOfMember(ctx, w); err != nil {
			return err
		}
		_, err := e.shares.RevokeActiveOfMember(ctx, w, e.clk.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE members SET status = 'WITHDRAWN', email = NULL, display_name = NULL, password_hash = NULL, time_zone = NULL,
registered_at = NULL, activated_at = NULL, withdrawn_at = $2, updated_at = $2 WHERE id = $1`, w, e.clk.Now())

	ov, err := e.svc.Overview(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Zone.Name != "America/New_York" {
		t.Errorf("zone = %q", ov.Zone.Name)
	}
	if len(ov.Receiving) != 1 || ov.Receiving[0].ShareID != recvB.ID || *ov.Receiving[0].Sharer.DisplayName != "김민호" {
		t.Fatalf("receiving = %+v", ov.Receiving)
	}
	var scopeNames []string
	for _, c := range ov.Receiving[0].Scope {
		scopeNames = append(scopeNames, c.Name)
	}
	if !slices.Equal(scopeNames, []string{"출장", "교육"}) {
		t.Errorf("범위 = %v ('기본'은 범위에 없고 만든 순서를 따른다)", scopeNames)
	}

	if len(ov.Giving) != 1 || ov.Giving[0].ShareID != givingF.ID || *ov.Giving[0].Requester.DisplayName != "이서연" ||
		len(ov.Giving[0].Scope) != 1 || ov.Giving[0].Scope[0].Name != "내 일정" {
		t.Errorf("giving = %+v", ov.Giving)
	}

	// 철회 최신순: C(03-02 01:00Z) → W(02-20) → D(02-12). 보는 회원 오프셋으로 표기하면 C는 뉴욕 03-01 20:00이다.
	if len(ov.Revoked) != 3 || ov.Revoked[0].ShareID != shC.ID || ov.Revoked[1].ShareID != shW.ID || ov.Revoked[2].ShareID != shD.ID {
		t.Fatalf("revoked = %+v", ov.Revoked)
	}
	rc := ov.Revoked[0]
	if rc.RevokeReason != domain.RevokeSharerCanceled || *rc.Sharer.DisplayName != "박수진" ||
		rc.RevokedAt.In(ov.Zone.Location).Format(time.RFC3339) != "2027-03-01T20:00:00-05:00" {
		t.Errorf("C = %+v", rc)
	}
	if ov.Revoked[2].RevokeReason != domain.RevokeScopeEmptied {
		t.Errorf("D = %+v", ov.Revoked[2])
	}
	// 탈퇴한 상대는 이름 없이 withdrawn이다(BR-07).
	if rw := ov.Revoked[1]; rw.RevokeReason != domain.RevokeMemberWithdrawn || rw.Sharer.DisplayName != nil || !rw.Sharer.Withdrawn {
		t.Errorf("W = %+v", rw)
	}

	// 공유자(B)의 화면에는 철회 기록이 없고, 철회된 C의 화면에도 관계가 없다(Q-213).
	for _, who := range []uuid.UUID{b, c, d} {
		got, err := e.svc.Overview(ctx, who)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Revoked) != 0 || len(got.Receiving) != 0 {
			t.Errorf("%v: %+v", who, got)
		}
	}
	if got, _ := e.svc.Overview(ctx, b); len(got.Giving) != 1 || got.Giving[0].ShareID != recvB.ID {
		t.Errorf("B giving = %+v", got.Giving)
	}
	if got, _ := e.svc.Overview(ctx, c); len(got.Giving) != 0 {
		t.Errorf("취소된 C의 giving = %+v", got.Giving)
	}
}

func TestCancelIntegration_AC64_BR44_RevokedWithoutScopeAndSecondCancelConflicts(t *testing.T) {
	e := newShIntEnv(t)
	requester := e.member(t, "jisu_lee", "지수", "America/New_York")
	sharer := e.member(t, "minho_kim", "김민호", "Asia/Seoul")
	stranger := e.member(t, "other_one", "남", "Asia/Seoul")
	cat1, cat2 := e.category(t, sharer, "출장", false), e.category(t, sharer, "교육", false)
	s := e.share(t, requester, sharer, shT0.Add(-time.Hour), cat1, cat2)
	if n := e.scopeRows(t, s.ID); n != 2 {
		t.Fatalf("범위 행 %d", n)
	}
	ctx := context.Background()

	// 요청자도 남도 취소할 수 없다(Q-94).
	for _, who := range []uuid.UUID{requester, stranger} {
		if err := e.svc.Cancel(ctx, who, s.ID); !errors.Is(err, app.ErrShareNotFound) {
			t.Errorf("err = %v", err)
		}
	}
	if st, _, _ := e.status(t, s.ID); st != "ACTIVE" {
		t.Fatalf("권한 없는 취소가 철회했다: %s", st)
	}

	e.clk.Set(shT0)
	if err := e.svc.Cancel(ctx, sharer, s.ID); err != nil {
		t.Fatal(err)
	}
	st, reason, at := e.status(t, s.ID)
	if st != "REVOKED" || reason == nil || *reason != "SHARER_CANCELED" || at == nil || !at.Equal(shT0) {
		t.Errorf("status=%s reason=%v at=%v", st, reason, at)
	}
	if n := e.scopeRows(t, s.ID); n != 0 {
		t.Errorf("범위 행 %d, 철회 뒤에는 없어야 한다", n)
	}
	if err := e.svc.Cancel(ctx, sharer, s.ID); !errors.Is(err, domain.ErrShareAlreadyRevoked) {
		t.Errorf("두 번째 취소 err = %v", err)
	}
	if err := e.svc.Release(ctx, requester, s.ID); !errors.Is(err, domain.ErrShareAlreadyRevoked) {
		t.Errorf("취소 뒤 해제 err = %v", err)
	}
	// 철회 기록은 남고 같은 쌍의 새 ACTIVE 관계는 만들 수 있다(BR-42, Q-34).
	e.share(t, requester, sharer, shT0.Add(time.Hour), cat1)
}

func TestReleaseIntegration_AC65_BR45_Q94_OnlyTheRequesterCanRelease(t *testing.T) {
	e := newShIntEnv(t)
	requester := e.member(t, "jisu_lee", "지수", "America/New_York")
	sharer := e.member(t, "minho_kim", "김민호", "Asia/Seoul")
	stranger := e.member(t, "other_one", "남", "Asia/Seoul")
	s := e.share(t, requester, sharer, shT0.Add(-time.Hour), e.category(t, sharer, "출장", false))
	ctx := context.Background()

	for name, who := range map[string]uuid.UUID{"sharer": sharer, "stranger": stranger} {
		if err := e.svc.Release(ctx, who, s.ID); !errors.Is(err, app.ErrShareNotFound) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if err := e.svc.Release(ctx, requester, uuid.NewV7()); !errors.Is(err, app.ErrShareNotFound) {
		t.Errorf("없는 관계 err = %v", err)
	}
	if st, _, _ := e.status(t, s.ID); st != "ACTIVE" {
		t.Fatalf("요청자가 아닌 회원이 해제했다: %s", st)
	}

	if err := e.svc.Release(ctx, requester, s.ID); err != nil {
		t.Fatal(err)
	}
	st, reason, _ := e.status(t, s.ID)
	if st != "REVOKED" || reason == nil || *reason != "REQUESTER_RELEASED" || e.scopeRows(t, s.ID) != 0 {
		t.Errorf("status=%s reason=%v scope=%d", st, reason, e.scopeRows(t, s.ID))
	}
	if err := e.svc.Release(ctx, requester, s.ID); !errors.Is(err, domain.ErrShareAlreadyRevoked) {
		t.Errorf("두 번째 해제 err = %v", err)
	}
}

func TestRevokeIntegration_BR46_ConcurrentCancelAndReleaseAllowExactlyOne(t *testing.T) {
	e := newShIntEnv(t)
	requester := e.member(t, "jisu_lee", "지수", "America/New_York")
	sharer := e.member(t, "minho_kim", "김민호", "Asia/Seoul")
	s := e.share(t, requester, sharer, shT0.Add(-time.Hour), e.category(t, sharer, "출장", false), e.category(t, sharer, "교육", false))

	const n = 8
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				errs[i] = e.svc.Cancel(context.Background(), sharer, s.ID)
			} else {
				errs[i] = e.svc.Release(context.Background(), requester, s.ID)
			}
		}()
	}
	wg.Wait()

	winner := -1
	for i, err := range errs {
		switch {
		case err == nil:
			if winner >= 0 {
				t.Errorf("성공이 둘 이상이다: %d, %d", winner, i)
			}
			winner = i
		case !errors.Is(err, domain.ErrShareAlreadyRevoked):
			t.Errorf("예상 밖 오류: %v", err)
		}
	}
	if winner < 0 {
		t.Fatal("성공이 없다")
	}
	want := "REQUESTER_RELEASED"
	if winner%2 == 0 {
		want = "SHARER_CANCELED"
	}
	st, reason, _ := e.status(t, s.ID)
	if st != "REVOKED" || reason == nil || *reason != want || e.scopeRows(t, s.ID) != 0 {
		t.Errorf("status=%s reason=%v(want %s) scope=%d", st, reason, want, e.scopeRows(t, s.ID))
	}
}

func TestRevokeIntegration_Q186_CancelHoldsTheShareRowLockUntilCommit(t *testing.T) {
	e := newShIntEnv(t)
	requester := e.member(t, "jisu_lee", "지수", "America/New_York")
	sharer := e.member(t, "minho_kim", "김민호", "Asia/Seoul")
	s := e.share(t, requester, sharer, shT0.Add(-time.Hour), e.category(t, sharer, "출장", false))
	ctx := context.Background()

	// 한 트랜잭션이 관계를 FOR UPDATE로 잡고 있는 동안 다른 요청의 해제는 기다리고,
	// 점유가 풀리면 이미 철회된 것을 보고 409를 받는다(잠금 → 확인 → 철회, 데이터 모델 9.2절).
	hold, release := make(chan struct{}), make(chan struct{})
	held := make(chan error, 1)
	go func() {
		held <- e.tx.InTx(ctx, func(ctx context.Context) error {
			sh, err := e.shares.LockAsSharer(ctx, sharer, s.ID)
			if err != nil {
				return err
			}
			if err := sh.Revoke(domain.RevokeSharerCanceled, shT0); err != nil {
				return err
			}
			close(hold)
			<-release
			return e.shares.Revoke(ctx, sh)
		})
	}()
	<-hold
	done := make(chan error, 1)
	go func() { done <- e.svc.Release(ctx, requester, s.ID) }()
	select {
	case err := <-done:
		t.Fatalf("잠금이 풀리기 전에 해제가 끝났다: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	if err := <-held; err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, domain.ErrShareAlreadyRevoked) {
		t.Errorf("대기한 해제 err = %v", err)
	}
	if _, reason, _ := e.status(t, s.ID); reason == nil || *reason != "SHARER_CANCELED" {
		t.Errorf("reason = %v", reason)
	}
}
