//go:build integration

// 공유 요청 유스케이스 통합 시험(BE-35). 실제 PostgreSQL, 실제 저장소·제약 매핑, 실제 memberapi.NewFacade(회원 저장소)를 조립한다.
// 기대 동작은 데이터 모델 9.1절·9.2절(상대 FOR SHARE → 같은 쌍 기한 지난 대기 만료 → 삽입), 도메인 BR-30~BR-34·BR-36·BR-38,
// PRD AC-51~AC-56·AC-62·AC-72에서 옮겼다. 시간 계산은 UTC 순간으로 하고 시간대는 이름으로 명시한다.
package app_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	memberpg "tcalendar/backend/internal/member/adapter/postgres"
	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/db"
	sharingmember "tcalendar/backend/internal/sharing/adapter/member"
	sharingpg "tcalendar/backend/internal/sharing/adapter/postgres"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
	"tcalendar/backend/internal/testkit"
)

const rqPwdHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNo"

type rqIntEnv struct {
	pool *pgxpool.Pool
	tx   *db.TxManager
	reqs *sharingpg.RequestRepository
	svc  *app.RequestService
	clk  *clock.Fixed
}

func newRqIntEnv(t *testing.T) *rqIntEnv {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 Up 실패: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	mapper := db.NewErrorMapper()
	for name, e := range sharingpg.ConstraintErrors() {
		if err := mapper.Register(name, e); err != nil {
			t.Fatal(err)
		}
	}
	tx := db.NewTxManager(pool, mapper)
	facade := memberapi.NewFacade(memberpg.NewMemberRepository(tx))
	e := &rqIntEnv{pool: pool, tx: tx, reqs: sharingpg.NewRequestRepository(tx), clk: clock.NewFixed(rqT0)}
	e.svc = app.NewRequests(app.RequestsDeps{
		Tx: tx, Requests: e.reqs, Members: sharingmember.NewMembers(facade, facade),
		Zones: sharingmember.NewTimeZones(facade), Clock: e.clk, CursorKey: app.DeriveCursorKey("test-secret"),
	})
	return e
}

func (e *rqIntEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("SQL 실패: %v\n%s", err, sql)
	}
}

func (e *rqIntEnv) activeMember(t *testing.T, loginID, name string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	e.exec(t, `
INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone, registered_at, activated_at, updated_at)
VALUES ($1, $2, 'ACTIVE', $2 || '@example.com', $3, $4, 'America/New_York', $5, $5, $5)`, id, loginID, name, rqPwdHash, rqT0)
	return id
}

func (e *rqIntEnv) pendingMember(t *testing.T, loginID string) {
	t.Helper()
	e.exec(t, `
INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone, registered_at, updated_at)
VALUES ($1, $2, 'PENDING_VERIFICATION', $2 || '@example.com', '대기', $3, 'Asia/Seoul', $4, $4)`, uuid.NewV7(), loginID, rqPwdHash, rqT0)
}

func (e *rqIntEnv) withdrawnMember(t *testing.T, loginID string) {
	t.Helper()
	e.exec(t, `INSERT INTO members (id, login_id, status, withdrawn_at, updated_at) VALUES ($1, $2, 'WITHDRAWN', $3, $3)`,
		uuid.NewV7(), loginID, rqT0)
}

func TestFindTargetIntegration_AC51_AC72_BR30_BR32(t *testing.T) {
	e := newRqIntEnv(t)
	me := e.activeMember(t, "jisu_lee", "이지수")
	e.activeMember(t, "kim01", "김민호")
	e.withdrawnMember(t, "gone_user")
	e.pendingMember(t, "wait_user")
	ctx := context.Background()

	for _, in := range []string{"kim", "gone_user", "wait_user", "kim01@example.com", "KIM01", "kim0", "k"} {
		if _, err := e.svc.FindTarget(ctx, me, in); !errors.Is(err, app.ErrShareTargetNotFound) {
			t.Errorf("%q: err = %v, want SHARE_TARGET_NOT_FOUND", in, err)
		}
	}
	got, err := e.svc.FindTarget(ctx, me, "kim01")
	if err != nil || got.DisplayName != "김민호" {
		t.Errorf("kim01: %+v, %v", got, err)
	}
	if _, err := e.svc.FindTarget(ctx, me, "jisu_lee"); !errors.Is(err, domain.ErrSelfShareRequest) {
		t.Errorf("자기 식별자: %v", err)
	}
}

func TestSendIntegration_AC53_BR33_PendingPairConflictAndReverseAllowed(t *testing.T) {
	e := newRqIntEnv(t)
	a, b := e.activeMember(t, "alice01", "앨리스"), e.activeMember(t, "bobby01", "밥")
	ctx := context.Background()

	one, err := e.svc.Send(ctx, a, "bobby01", "  디자인 마감 일정을 맞추려고 합니다 ")
	if err != nil {
		t.Fatal(err)
	}
	if one.Item.Status != domain.ShareRequestPending || one.Item.Message != "디자인 마감 일정을 맞추려고 합니다" ||
		*one.Item.Sharer.DisplayName != "밥" || one.Zone.Name != "America/New_York" ||
		!one.Item.ExpiresAt.Equal(rqT0.Add(168*time.Hour)) {
		t.Errorf("item = %+v zone = %+v", one.Item, one.Zone)
	}
	if _, err := e.svc.Send(ctx, a, "bobby01", "다시"); !errors.Is(err, app.ErrShareRequestAlreadyPending) {
		t.Errorf("A→B 재요청: %v, want SHARE_REQUEST_ALREADY_PENDING", err)
	}
	if _, err := e.svc.Send(ctx, b, "alice01", "맞요청"); err != nil {
		t.Errorf("B→A: %v", err)
	}
	if _, err := e.svc.Send(ctx, a, "alice01", "나에게"); !errors.Is(err, domain.ErrSelfShareRequest) {
		t.Errorf("자기 자신: %v", err)
	}
	if _, err := e.svc.Send(ctx, a, "nobody1", "안녕"); !errors.Is(err, app.ErrShareTargetNotFound) {
		t.Errorf("없는 대상: %v", err)
	}
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM share_requests`).Scan(&n); err != nil || n != 2 {
		t.Errorf("저장된 요청 = %d (%v), 성공한 2건만 있어야 한다", n, err)
	}
}

func TestSendIntegration_BR33_OverduePendingOfPairIsExpiredThenNewRequestSucceeds(t *testing.T) {
	e := newRqIntEnv(t)
	a := e.activeMember(t, "alice01", "앨리스")
	e.activeMember(t, "bobby01", "밥")
	ctx := context.Background()
	first, err := e.svc.Send(ctx, a, "bobby01", "첫 요청")
	if err != nil {
		t.Fatal(err)
	}
	// 기한(168시간) 정각에는 아직 상태가 PENDING으로 저장돼 있어도 새 요청을 막지 않는다(AC-62, ADR-04).
	e.clk.Set(rqT0.Add(168 * time.Hour))
	second, err := e.svc.Send(ctx, a, "bobby01", "두 번째 요청")
	if err != nil {
		t.Fatalf("기한 지난 대기 요청이 새 요청을 막았다: %v", err)
	}
	var status string
	var processed time.Time
	if err := e.pool.QueryRow(ctx, `SELECT status, processed_at FROM share_requests WHERE id = $1`, first.Item.ID).Scan(&status, &processed); err != nil {
		t.Fatal(err)
	}
	if status != "EXPIRED" || !processed.Equal(rqT0.Add(168*time.Hour)) {
		t.Errorf("이전 요청 status=%s processed_at=%v, EXPIRED이고 처리 시각은 기한이어야 한다(Q-185)", status, processed)
	}
	if second.Item.Status != domain.ShareRequestPending {
		t.Errorf("새 요청 = %+v", second.Item)
	}
}

func TestSendIntegration_BR33_ConcurrentSamePairAllowsExactlyOne(t *testing.T) {
	e := newRqIntEnv(t)
	a := e.activeMember(t, "alice01", "앨리스")
	e.activeMember(t, "bobby01", "밥")
	const n = 6
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.svc.Send(context.Background(), a, "bobby01", "동시 요청")
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, app.ErrShareRequestAlreadyPending):
			t.Errorf("예상 밖 오류: %v", err)
		}
	}
	if ok != 1 {
		t.Errorf("성공 %d건, 정확히 1건이어야 한다", ok)
	}
}

func TestCancelIntegration_AC56_AC62_BR34_BR36(t *testing.T) {
	e := newRqIntEnv(t)
	a := e.activeMember(t, "alice01", "앨리스")
	b := e.activeMember(t, "bobby01", "밥")
	c := e.activeMember(t, "carol01", "캐롤")
	d := e.activeMember(t, "dave001", "데이브")
	ctx := context.Background()

	pending, _ := e.svc.Send(ctx, a, "bobby01", "취소될 요청")
	approved, _ := e.svc.Send(ctx, a, "carol01", "승인될 요청")
	stale, _ := e.svc.Send(ctx, a, "dave001", "기한 지날 요청")
	if err := e.tx.InTx(ctx, func(ctx context.Context) error { return e.reqs.MarkApproved(ctx, c, approved.Item.ID, rqT0) }); err != nil {
		t.Fatal(err)
	}

	got, err := e.svc.Cancel(ctx, a, pending.Item.ID)
	if err != nil || got.Item.Status != domain.ShareRequestCanceled {
		t.Fatalf("대기 요청 취소: %+v, %v", got.Item, err)
	}
	if _, err := e.svc.Cancel(ctx, a, approved.Item.ID); !errors.Is(err, domain.ErrShareRequestNotPending) {
		t.Errorf("승인된 요청 취소: %v, want SHARE_REQUEST_NOT_PENDING", err)
	}
	if _, err := e.svc.Cancel(ctx, a, pending.Item.ID); !errors.Is(err, domain.ErrShareRequestNotPending) {
		t.Errorf("이미 취소된 요청: %v", err)
	}
	if _, err := e.svc.Cancel(ctx, b, stale.Item.ID); !errors.Is(err, app.ErrShareRequestNotFound) {
		t.Errorf("공유자가 취소: %v, 요청자가 아니면 404", err)
	}
	if _, err := e.svc.Cancel(ctx, d, uuid.NewV7()); !errors.Is(err, app.ErrShareRequestNotFound) {
		t.Errorf("없는 요청: %v", err)
	}

	// 기한 경계(AC-62): 기한 1초 전은 취소되고 정각부터 만료다. 저장은 PENDING이든 EXPIRED든 같은 오류다.
	e.clk.Set(rqT0.Add(200 * time.Hour))
	r1, err := e.svc.Send(ctx, a, "dave001", "경계 1")
	if err != nil {
		t.Fatal(err)
	}
	r2, err := e.svc.Send(ctx, a, "carol01", "경계 2")
	if err != nil {
		t.Fatal(err)
	}
	e.clk.Set(r1.Item.ExpiresAt.Add(-time.Second))
	if _, err := e.svc.Cancel(ctx, a, r1.Item.ID); err != nil {
		t.Fatalf("기한 1초 전 취소: %v", err)
	}
	e.clk.Set(r2.Item.ExpiresAt)
	if _, err := e.svc.Cancel(ctx, a, r2.Item.ID); !errors.Is(err, domain.ErrShareRequestExpired) {
		t.Errorf("기한 정각 취소(PENDING 저장): %v, want SHARE_REQUEST_EXPIRED", err)
	}
	if err := e.tx.InTx(ctx, func(ctx context.Context) error { _, err := e.reqs.Expire(ctx, r2.Item.ID, e.clk.Now()); return err }); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Cancel(ctx, a, r2.Item.ID); !errors.Is(err, domain.ErrShareRequestExpired) {
		t.Errorf("EXPIRED 저장 요청 취소: %v, want SHARE_REQUEST_EXPIRED", err)
	}
}

func TestListSentIntegration_AC55_Q90_Q205_PagesByRequestedAtDesc(t *testing.T) {
	e := newRqIntEnv(t)
	a := e.activeMember(t, "alice01", "앨리스")
	b := e.activeMember(t, "bobby01", "밥")
	gone := uuid.NewV7()
	e.exec(t, `INSERT INTO members (id, login_id, status, withdrawn_at, updated_at) VALUES ($1, 'gone_one', 'WITHDRAWN', $2, $2)`, gone, rqT0)
	ctx := context.Background()

	// 요청 시각 i분 전. 같은 시각 2건씩 넣어 id 내림차순 동점 처리를 본다. 103건 = 100 + 3.
	ids := make([]uuid.UUID, 0, 103)
	for i := range 103 {
		id := uuid.NewV7()
		ids = append(ids, id)
		at := rqT0.Add(-time.Duration(i/2) * time.Minute)
		sharer := b
		status, processed := "APPROVED", any(at)
		if i == 102 {
			sharer = gone // 탈퇴한 공유자의 요청(BR-07)
		}
		if i == 49 {
			status, processed = "PENDING", nil
		}
		// 대기 요청은 쌍당 1건이라 서로 다른 공유자가 필요하다. 아래에서 나머지는 상태를 직접 쓴다.
		e.exec(t, `INSERT INTO share_requests (id, requester_id, requester_status, sharer_id, message, status, requested_at, expires_at, processed_at)
VALUES ($1, $2, 'ACTIVE', $3, '부탁', $4, $5, $6, $7)`, id, a, sharer, status, at, at.Add(168*time.Hour), processed)
	}

	var all []app.SentView
	cursor := ""
	var sizes []int
	for range 3 {
		page, err := e.svc.ListSent(ctx, a, cursor)
		if err != nil {
			t.Fatal(err)
		}
		sizes = append(sizes, len(page.Items))
		all = append(all, page.Items...)
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
		e.clk.Advance(30 * 24 * time.Hour) // 판정 시각은 첫 쪽의 것이다: 이후 기한 지난 PENDING 수가 쪽마다 달라지면 안 된다.
	}
	if !slices.Equal(sizes, []int{100, 3}) || len(all) != 103 {
		t.Fatalf("쪽 크기 = %v", sizes)
	}
	seen := map[uuid.UUID]bool{}
	for i, v := range all {
		if seen[v.ID] {
			t.Fatalf("중복 %v", v.ID)
		}
		seen[v.ID] = true
		if i > 0 && (all[i-1].RequestedAt.Before(v.RequestedAt) || (all[i-1].RequestedAt.Equal(v.RequestedAt) && all[i-1].ID.String() < v.ID.String())) {
			t.Fatalf("%d번째가 요청 시각 최신순·ID 내림차순을 어겼다", i)
		}
	}
	for _, v := range all {
		if v.ID == ids[49] && v.Status != domain.ShareRequestPending {
			t.Errorf("기한 전 PENDING = %v", v.Status)
		}
		if v.ID == ids[102] && (!v.Sharer.Withdrawn || v.Sharer.DisplayName != nil) {
			t.Errorf("탈퇴 공유자 = %+v", v.Sharer)
		}
	}
	// 첫 쪽 판정 시각이 모든 쪽에 쓰였는지: 다음 달에 새로 첫 쪽을 읽으면 기한 지난 PENDING이 EXPIRED로 보인다.
	page, err := e.svc.ListSent(ctx, a, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range page.Items {
		if v.ID == ids[49] && v.Status != domain.ShareRequestExpired {
			t.Errorf("기한 지난 PENDING은 EXPIRED로 보여야 한다: %v", v.Status)
		}
	}
}
