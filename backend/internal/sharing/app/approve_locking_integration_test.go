//go:build integration

// 승인 잠금 통합 시험(BE-34 완료 조건 2). 실제 저장소·어댑터(회원 → 공유 요청 → 카테고리 → 공유 관계)를 조립해
// LockForApproval이 실제 행 잠금을 걸고 놓는지, 동시 승인에서 하나만 성공하는지 확인한다.
// 기대 동작은 데이터 모델 9.1절·9.2절(승인 행), 도메인 BR-35~BR-37·BR-42·BR-43, PRD AC-60, API 설계 7장에서 옮겼다.
// member 컨텍스트의 memberapi 구현이 아직 없어 회원은 SQL을 읽는 시험용 구현을 쓴다(sharing/adapter/member 통합 시험과 같다).
// 순서 자체는 approve_locking_test.go가 포트 호출 기록으로 확인하고, 이 시험은 그 잠금이 실제 DB 잠금임을 확인한다.
package app_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/platform/db"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	sharingmember "tcalendar/backend/internal/sharing/adapter/member"
	sharingpg "tcalendar/backend/internal/sharing/adapter/postgres"
	sharingschedule "tcalendar/backend/internal/sharing/adapter/schedule"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
	"tcalendar/backend/internal/testkit"
)

const apPwdHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNo"

// apSQLMembers는 시험용 memberapi.Lookup·ActiveLocker다(승인 잠금에는 LockActiveShared만 쓴다).
type apSQLMembers struct{ tx *db.TxManager }

var (
	_ memberapi.Lookup       = apSQLMembers{}
	_ memberapi.ActiveLocker = apSQLMembers{}
)

func (m apSQLMembers) LockActiveShared(ctx context.Context, id uuid.UUID) error {
	dbtx, err := m.tx.DB(ctx)
	if err != nil {
		return err
	}
	var status string
	err = dbtx.QueryRow(ctx, `SELECT status FROM members WHERE id = $1 FOR SHARE`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "ACTIVE") {
		return memberapi.ErrMemberNotFound
	}
	return err
}

func (apSQLMembers) TimeZoneOf(context.Context, uuid.UUID) (memberapi.TimeZoneInfo, error) {
	return memberapi.TimeZoneInfo{}, errors.New("사용하지 않는다")
}

func (apSQLMembers) DisplayNames(context.Context, []uuid.UUID) (map[uuid.UUID]memberapi.MemberName, error) {
	return nil, errors.New("사용하지 않는다")
}

func (apSQLMembers) FindActiveByLoginID(context.Context, string) (memberapi.ActiveMember, error) {
	return memberapi.ActiveMember{}, errors.New("사용하지 않는다")
}

func (apSQLMembers) FindActiveByEmail(context.Context, string) (memberapi.ActiveMember, error) {
	return memberapi.ActiveMember{}, errors.New("사용하지 않는다")
}

type apEnv struct {
	pool   *pgxpool.Pool
	tx     *db.TxManager
	ports  app.ApprovalPorts
	reqs   *sharingpg.RequestRepository
	shares *sharingpg.ShareRepository
}

func newApEnv(t *testing.T) *apEnv {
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
	sm := apSQLMembers{tx: tx}
	reqs, shares := sharingpg.NewRequestRepository(tx), sharingpg.NewShareRepository(tx)
	cats := sharingschedule.NewCategories(schedulepg.NewCategoryFacade(schedulepg.NewCategoryRepository(tx)))
	return &apEnv{
		pool: pool, tx: tx, reqs: reqs, shares: shares,
		ports: app.ApprovalPorts{Members: sharingmember.NewMembers(sm, sm), Requests: reqs, Categories: cats, Shares: shares},
	}
}

func (e *apEnv) member(t *testing.T, loginID string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	if _, err := e.pool.Exec(context.Background(), `
INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone, registered_at, activated_at, updated_at)
VALUES ($1, $2, 'ACTIVE', $2 || '@example.com', $2, $3, 'Asia/Seoul', $4, $4, $4)`, id, loginID, apPwdHash, apT0); err != nil {
		t.Fatalf("회원 %s 삽입 실패: %v", loginID, err)
	}
	return id
}

func (e *apEnv) category(t *testing.T, owner uuid.UUID, name string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	if _, err := e.pool.Exec(context.Background(), `
INSERT INTO categories (id, owner_id, name, is_default, created_at, updated_at) VALUES ($1, $2, $3, false, $4, $4)`,
		id, owner, name, apT0); err != nil {
		t.Fatalf("카테고리 %s 삽입 실패: %v", name, err)
	}
	return id
}

func (e *apEnv) request(t *testing.T, requester, sharer uuid.UUID) domain.ShareRequest {
	t.Helper()
	msg, err := domain.NewRequestMessage("공유 부탁합니다")
	if err != nil {
		t.Fatal(err)
	}
	r, err := domain.NewShareRequest(uuid.NewV7(), requester, sharer, msg, apT0)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		_, err := e.reqs.Create(ctx, r)
		return err
	}); err != nil {
		t.Fatalf("요청 저장 실패: %v", err)
	}
	return r
}

// approve는 승인 유스케이스의 뼈대다: 잠금 → 관계 생성 또는 범위 교체 → 요청 조건부 갱신(데이터 모델 9.2절).
func (e *apEnv) approve(ctx context.Context, in app.ApprovalLockInput) (outcome string, err error) {
	locked, err := app.LockForApproval(ctx, e.ports, in)
	if err != nil {
		return "", err
	}
	if locked.Existing == nil {
		s, err := domain.NewShare(uuid.NewV7(), locked.Request.RequesterID, in.SharerID, locked.Scope, in.Now)
		if err != nil {
			return "", err
		}
		if err := e.shares.Create(ctx, s); err != nil {
			return "", err
		}
		outcome = "CREATED"
	} else {
		s := *locked.Existing
		if err := s.ReplaceScope(locked.Scope, in.Now); err != nil {
			return "", err
		}
		if err := e.shares.ReplaceScope(ctx, s); err != nil {
			return "", err
		}
		outcome = "SCOPE_REPLACED"
	}
	return outcome, e.reqs.MarkApproved(ctx, in.SharerID, in.RequestID, in.Now)
}

// apNowaitFails는 별도 연결에서 sql(NOWAIT)이 잠금 충돌(55P03)로 실패하는지 돌려준다.
func apNowaitFails(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) bool {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, sql, args...); err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
		return true
	}
	t.Fatalf("NOWAIT 쿼리 오류가 잠금 충돌이 아니다: %v", err)
	return false
}

func TestLockForApproval_Q186_HoldsRealLocksOnMemberRequestCategoriesShare(t *testing.T) {
	e := newApEnv(t)
	requester, sharer := e.member(t, "alice01"), e.member(t, "bobby01")
	c1, c2 := e.category(t, sharer, "업무"), e.category(t, sharer, "운동")
	untouched := e.category(t, sharer, "손대지 않음")
	req := e.request(t, requester, sharer)
	// 같은 쌍의 기존 ACTIVE 관계(범위 교체 경로, BR-43)
	existing, err := domain.NewShare(uuid.NewV7(), requester, sharer, mustScope(t, untouched), apT0)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.tx.InTx(context.Background(), func(ctx context.Context) error { return e.shares.Create(ctx, existing) }); err != nil {
		t.Fatal(err)
	}

	in := app.ApprovalLockInput{SharerID: sharer, RequestID: req.ID, CategoryIDs: []uuid.UUID{c1, c2}, Now: apT0.Add(time.Hour)}
	err = e.tx.InTx(context.Background(), func(ctx context.Context) error {
		locked, err := app.LockForApproval(ctx, e.ports, in)
		if err != nil {
			return err
		}
		if locked.Existing == nil || locked.Existing.ID != existing.ID || len(locked.Categories) != 2 {
			t.Errorf("잠금 결과 = %+v", locked)
		}
		forUpdate := func(table string) string { return `SELECT 1 FROM ` + table + ` WHERE id = $1 FOR UPDATE NOWAIT` }
		forShare := func(table string) string { return `SELECT 1 FROM ` + table + ` WHERE id = $1 FOR SHARE NOWAIT` }
		held := []struct {
			what  string
			table string
			id    uuid.UUID
			kind  string // "share": 다른 연결의 FOR SHARE는 통과, FOR UPDATE는 막힘 / "update": 둘 다 막힘
		}{
			{"요청자 회원 행(FOR SHARE)", "members", requester, "share"},
			{"공유 요청 행(FOR UPDATE)", "share_requests", req.ID, "update"},
			{"고른 카테고리 1(FOR SHARE)", "categories", c1, "share"},
			{"고른 카테고리 2(FOR SHARE)", "categories", c2, "share"},
			{"기존 ACTIVE 관계(FOR UPDATE)", "shares", existing.ID, "update"},
		}
		for _, h := range held {
			if !apNowaitFails(t, e.pool, forUpdate(h.table), h.id) {
				t.Errorf("%s: 다른 연결의 FOR UPDATE가 통과했다", h.what)
			}
			if got := apNowaitFails(t, e.pool, forShare(h.table), h.id); got != (h.kind == "update") {
				t.Errorf("%s: 다른 연결의 FOR SHARE 실패 = %v, 기대 %v", h.what, got, h.kind == "update")
			}
		}
		// 잠그지 않은 행은 자유롭다(고르지 않은 카테고리, 공유자 회원 행).
		if apNowaitFails(t, e.pool, forUpdate("categories"), untouched) {
			t.Error("고르지 않은 카테고리가 잠겼다")
		}
		if apNowaitFails(t, e.pool, forUpdate("members"), sharer) {
			t.Error("공유자 자신의 회원 행이 잠겼다(상대 회원만 FOR SHARE, 9.1절)")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("트랜잭션 실패: %v", err)
	}
	// 커밋 뒤 모두 풀린다.
	for table, id := range map[string]uuid.UUID{"members": requester, "share_requests": req.ID, "categories": c1, "shares": existing.ID} {
		if apNowaitFails(t, e.pool, `SELECT 1 FROM `+table+` WHERE id = $1 FOR UPDATE NOWAIT`, id) {
			t.Errorf("커밋 뒤에도 %s 행이 잠겨 있다", table)
		}
	}
}

func mustScope(t *testing.T, ids ...uuid.UUID) domain.ShareScope {
	t.Helper()
	s, err := domain.NewShareScope(ids)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestApprove_BR42_BR43_CreatesThenReplacesScope(t *testing.T) {
	e := newApEnv(t)
	requester, sharer := e.member(t, "alice01"), e.member(t, "bobby01")
	c1, c2 := e.category(t, sharer, "업무"), e.category(t, sharer, "운동")

	first := e.request(t, requester, sharer)
	var outcome string
	err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		outcome, err = e.approve(ctx, app.ApprovalLockInput{SharerID: sharer, RequestID: first.ID, CategoryIDs: []uuid.UUID{c1}, Now: apT0.Add(time.Hour)})
		return err
	})
	if err != nil || outcome != "CREATED" {
		t.Fatalf("첫 승인 = %q, %v, 기대 CREATED", outcome, err)
	}

	// 두 번째 요청의 승인은 범위를 합집합이 아니라 새 집합으로 교체한다(BR-43, AC-58).
	second := e.request(t, requester, sharer)
	err = e.tx.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		outcome, err = e.approve(ctx, app.ApprovalLockInput{SharerID: sharer, RequestID: second.ID, CategoryIDs: []uuid.UUID{c2}, Now: apT0.Add(2 * time.Hour)})
		return err
	})
	if err != nil || outcome != "SCOPE_REPLACED" {
		t.Fatalf("두 번째 승인 = %q, %v, 기대 SCOPE_REPLACED", outcome, err)
	}
	err = e.tx.InTx(context.Background(), func(ctx context.Context) error {
		active, err := e.shares.ActiveByRequester(ctx, requester)
		if err != nil || len(active) != 1 || active[0].Scope.Len() != 1 || !active[0].Scope.Contains(c2) {
			t.Errorf("승인 뒤 관계 = %+v, %v, 기대 ACTIVE 1건·범위 [%v]", active, err, c2)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestApprove_AC60_ConcurrentApprovalsOfSameRequest_OnlyOneSucceeds(t *testing.T) {
	e := newApEnv(t)
	requester, sharer := e.member(t, "alice01"), e.member(t, "bobby01")
	c1 := e.category(t, sharer, "업무")
	req := e.request(t, requester, sharer)

	const n = 4
	errs := make([]error, n)
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	ready.Add(n)
	done.Add(n)
	for i := range n {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			errs[i] = e.tx.InTx(context.Background(), func(ctx context.Context) error {
				_, err := e.approve(ctx, app.ApprovalLockInput{SharerID: sharer, RequestID: req.ID, CategoryIDs: []uuid.UUID{c1}, Now: apT0.Add(time.Hour)})
				return err
			})
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()

	ok, notPending := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, domain.ErrShareRequestNotPending):
			notPending++
		default:
			t.Errorf("뜻밖의 오류: %v", err)
		}
	}
	if ok != 1 || notPending != n-1 {
		t.Errorf("성공 %d·SHARE_REQUEST_NOT_PENDING %d, 기대 1·%d(AC-60)", ok, notPending, n-1)
	}
	var shares int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM shares WHERE status = 'ACTIVE'`).Scan(&shares); err != nil || shares != 1 {
		t.Errorf("ACTIVE 관계 = %d, %v, 기대 1", shares, err)
	}
}

func TestApprove_BR37_AC60_DeletedOrForeignCategoryRejectedAndNothingChanges(t *testing.T) {
	e := newApEnv(t)
	requester, sharer, other := e.member(t, "alice01"), e.member(t, "bobby01"), e.member(t, "carol01")
	mine, deleted, foreign := e.category(t, sharer, "업무"), e.category(t, sharer, "지움"), e.category(t, other, "남의")
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM categories WHERE id = $1`, deleted); err != nil {
		t.Fatal(err)
	}
	req := e.request(t, requester, sharer)

	err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		_, err := e.approve(ctx, app.ApprovalLockInput{
			SharerID: sharer, RequestID: req.ID, CategoryIDs: []uuid.UUID{mine, deleted, foreign}, Now: apT0.Add(time.Hour),
		})
		return err
	})
	var cu app.CategoryUnavailableError
	if !errors.As(err, &cu) {
		t.Fatalf("오류 = %v, 기대 SHARE_CATEGORY_UNAVAILABLE", err)
	}
	want := app.NewCategoryUnavailableError([]uuid.UUID{deleted, foreign}).UnavailableCategoryIDs()
	got := cu.UnavailableCategoryIDs()
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("unavailableCategoryIds = %v, 기대 %v(삭제된 것과 남의 것, 내 것은 제외)", got, want)
	}
	// 롤백되어 요청은 여전히 대기 중이다.
	if err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		r, err := e.reqs.SentByID(ctx, requester, req.ID)
		if err != nil || r.Status != domain.ShareRequestPending {
			t.Errorf("요청 = %+v, %v, 기대 PENDING 유지", r, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestApprove_AC62_ExpiredRequestCannotBeApproved(t *testing.T) {
	e := newApEnv(t)
	requester, sharer := e.member(t, "alice01"), e.member(t, "bobby01")
	c1 := e.category(t, sharer, "업무")
	req := e.request(t, requester, sharer)

	err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		_, err := e.approve(ctx, app.ApprovalLockInput{SharerID: sharer, RequestID: req.ID, CategoryIDs: []uuid.UUID{c1}, Now: req.ExpiresAt})
		return err
	})
	if !errors.Is(err, domain.ErrShareRequestExpired) {
		t.Errorf("기한 정각 승인 오류 = %v, 기대 SHARE_REQUEST_EXPIRED", err)
	}
	// 남의 요청·없는 요청은 ErrNotFound다(Q-94).
	err = e.tx.InTx(context.Background(), func(ctx context.Context) error {
		_, err := e.approve(ctx, app.ApprovalLockInput{SharerID: requester, RequestID: req.ID, CategoryIDs: []uuid.UUID{c1}, Now: apT0})
		return err
	})
	if !errors.Is(err, app.ErrNotFound) {
		t.Errorf("공유자가 아닌 회원의 승인 오류 = %v, 기대 ErrNotFound", err)
	}
}
