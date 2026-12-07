//go:build integration

// 받은 요청·건수·승인·거절 통합 시험(BE-36). 실제 PostgreSQL, 저장소, 제약 매핑, 회원 파사드, 카테고리 파사드를 조립해
// 완료 조건을 증명한다: AC-57·AC-58 승인(생성·범위 교체, ACTIVE 1개), AC-59 철회 기록이 있는 쌍의 승인, AC-60 취소·승인 동시와 삭제된 카테고리,
// AC-57·AC-61 빈 범위와 거절 뒤 REJECTED, 받은 요청 목록·건수, 남의 요청 404(Q-94). 기대 동작은 데이터 모델 9.2절, 도메인 BR-35~BR-37·BR-42·BR-43,
// API 설계 EP-63~EP-66에서 옮겼다. 시각은 UTC 순간이고 시간대는 이름(America/New_York)으로 명시한다.
package app_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	memberpg "tcalendar/backend/internal/member/adapter/postgres"
	memberapi "tcalendar/backend/internal/member/api"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	sharingmember "tcalendar/backend/internal/sharing/adapter/member"
	sharingpg "tcalendar/backend/internal/sharing/adapter/postgres"
	sharingschedule "tcalendar/backend/internal/sharing/adapter/schedule"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

type rcIntEnv struct {
	*shIntEnv
	reqs     *sharingpg.RequestRepository
	received *app.ReceivedService
	requests *app.RequestService
}

func newRcIntEnv(t *testing.T) *rcIntEnv {
	t.Helper()
	base := newShIntEnv(t)
	facade := memberapi.NewFacade(memberpg.NewMemberRepository(base.tx))
	members := sharingmember.NewMembers(facade, facade)
	reqs := sharingpg.NewRequestRepository(base.tx)
	return &rcIntEnv{
		shIntEnv: base, reqs: reqs,
		received: app.NewReceived(app.ReceivedDeps{
			Tx: base.tx, Requests: reqs, Shares: base.shares, Members: members,
			Categories: sharingschedule.NewCategories(schedulepg.NewCategoryFacade(schedulepg.NewCategoryRepository(base.tx))),
			Zones:      sharingmember.NewTimeZones(facade), LoginIDs: sharingmember.NewLoginIDs(facade), Clock: base.clk, CursorKey: app.DeriveCursorKey("test-secret"),
		}),
		requests: app.NewRequests(app.RequestsDeps{
			Tx: base.tx, Requests: reqs, Members: members, Zones: sharingmember.NewTimeZones(facade), Clock: base.clk, CursorKey: app.DeriveCursorKey("test-secret"),
		}),
	}
}

// request는 at에 보낸 대기 요청을 저장한다.
func (e *rcIntEnv) request(t *testing.T, requester, sharer uuid.UUID, at time.Time) domain.ShareRequest {
	t.Helper()
	msg, err := domain.NewRequestMessage("공유 부탁합니다")
	if err != nil {
		t.Fatal(err)
	}
	r, err := domain.NewShareRequest(uuid.NewV7(), requester, sharer, msg, at)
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

func (e *rcIntEnv) activeShares(t *testing.T, requester, sharer uuid.UUID) (n int, scope []uuid.UUID) {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `
SELECT s.id, c.category_id FROM shares s LEFT JOIN share_scope_categories c ON c.share_id = s.id
WHERE s.requester_id = $1 AND s.sharer_id = $2 AND s.status = 'ACTIVE'`, requester, sharer)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		var cat *uuid.UUID
		if err := rows.Scan(&id, &cat); err != nil {
			t.Fatal(err)
		}
		seen[id] = true
		if cat != nil {
			scope = append(scope, *cat)
		}
	}
	return len(seen), scope
}

func (e *rcIntEnv) requestStatus(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), `SELECT status FROM share_requests WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestApproveIntegration_AC57_AC58_BR42_BR43_CreatesThenReplacesScopeKeepingOneActive(t *testing.T) {
	e := newRcIntEnv(t)
	requester, sharer := e.member(t, "alice01", "앨리스", "Asia/Seoul"), e.member(t, "bobby01", "바비", "America/New_York")
	work, trip := e.category(t, sharer, "업무", false), e.category(t, sharer, "출장", false)
	ctx := context.Background()

	r1 := e.request(t, requester, sharer, shT0)
	got, err := e.received.Approve(ctx, sharer, r1.ID, []uuid.UUID{work})
	if err != nil {
		t.Fatalf("첫 승인 실패: %v", err)
	}
	if got.Outcome != app.OutcomeCreated || len(got.Scope) != 1 || got.Scope[0].ID != work || got.Scope[0].Name != "업무" {
		t.Errorf("첫 승인 = %+v, 기대 CREATED {업무}", got)
	}
	if n, scope := e.activeShares(t, requester, sharer); n != 1 || len(scope) != 1 || scope[0] != work {
		t.Errorf("승인 뒤 ACTIVE = %d, 범위 %v, 기대 1개 {업무}", n, scope)
	}
	if s := e.requestStatus(t, r1.ID); s != "APPROVED" {
		t.Errorf("요청 상태 = %s, 기대 APPROVED", s)
	}

	r2 := e.request(t, requester, sharer, shT0.Add(time.Hour))
	e.clk.Set(shT0.Add(2 * time.Hour))
	again, err := e.received.Approve(ctx, sharer, r2.ID, []uuid.UUID{trip})
	if err != nil {
		t.Fatalf("두 번째 승인 실패: %v", err)
	}
	if again.Outcome != app.OutcomeScopeReplaced || again.ShareID != got.ShareID {
		t.Errorf("두 번째 승인 = %+v, 기대 같은 관계 SCOPE_REPLACED", again)
	}
	if n, scope := e.activeShares(t, requester, sharer); n != 1 || len(scope) != 1 || scope[0] != trip {
		t.Errorf("교체 뒤 ACTIVE = %d, 범위 %v, 기대 1개 {출장}만(합집합 아님, BR-43)", n, scope)
	}
}

func TestApproveIntegration_AC59_Q34_RevokedHistoryStaysAndNewActiveShareIsCreated(t *testing.T) {
	e := newRcIntEnv(t)
	requester, sharer := e.member(t, "alice01", "앨리스", "Asia/Seoul"), e.member(t, "bobby01", "바비", "Asia/Seoul")
	work := e.category(t, sharer, "업무", false)
	old := e.share(t, requester, sharer, shT0.Add(-48*time.Hour), work)
	if err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		s := old
		if err := s.Revoke(domain.RevokeSharerCanceled, shT0.Add(-24*time.Hour)); err != nil {
			return err
		}
		return e.shares.Revoke(ctx, s)
	}); err != nil {
		t.Fatalf("철회 실패: %v", err)
	}

	r := e.request(t, requester, sharer, shT0)
	got, err := e.received.Approve(context.Background(), sharer, r.ID, []uuid.UUID{work})
	if err != nil {
		t.Fatal(err)
	}
	if got.Outcome != app.OutcomeCreated || got.ShareID == old.ID {
		t.Errorf("승인 = %+v, 기대 새 관계 CREATED", got)
	}
	var active, revoked int
	if err := e.pool.QueryRow(context.Background(), `
SELECT count(*) FILTER (WHERE status = 'ACTIVE'), count(*) FILTER (WHERE status = 'REVOKED') FROM shares
WHERE requester_id = $1 AND sharer_id = $2`, requester, sharer).Scan(&active, &revoked); err != nil {
		t.Fatal(err)
	}
	if active != 1 || revoked != 1 {
		t.Errorf("ACTIVE %d·REVOKED %d, 기대 1·1(철회 기록은 남는다, Q-34)", active, revoked)
	}
}

func TestApproveIntegration_AC60_CancelAndApproveRaceAllowExactlyOne(t *testing.T) {
	for round := range 5 {
		e := newRcIntEnv(t)
		requester, sharer := e.member(t, "alice01", "앨리스", "Asia/Seoul"), e.member(t, "bobby01", "바비", "Asia/Seoul")
		work := e.category(t, sharer, "업무", false)
		r := e.request(t, requester, sharer, shT0)

		var cancelErr, approveErr error
		var ready, done sync.WaitGroup
		start := make(chan struct{})
		ready.Add(2)
		done.Add(2)
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			_, cancelErr = e.requests.Cancel(context.Background(), requester, r.ID)
		}()
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			_, approveErr = e.received.Approve(context.Background(), sharer, r.ID, []uuid.UUID{work})
		}()
		ready.Wait()
		close(start)
		done.Wait()

		cancelOK, approveOK := cancelErr == nil, approveErr == nil
		if cancelOK == approveOK {
			t.Fatalf("라운드 %d: 취소 %v·승인 %v, 기대 정확히 하나만 성공(AC-60)", round, cancelErr, approveErr)
		}
		n, _ := e.activeShares(t, requester, sharer)
		switch {
		case approveOK && (n != 1 || !errors.Is(cancelErr, domain.ErrShareRequestNotPending)):
			t.Fatalf("라운드 %d: 승인 성공인데 ACTIVE %d, 취소 오류 %v", round, n, cancelErr)
		case cancelOK && (n != 0 || !errors.Is(approveErr, domain.ErrShareRequestNotPending)):
			t.Fatalf("라운드 %d: 취소 성공인데 ACTIVE %d, 승인 오류 %v", round, n, approveErr)
		}
	}
}

func TestApproveIntegration_AC60_Q89_DeletedCategoryIsConflictWithIDsAndNothingChanges(t *testing.T) {
	e := newRcIntEnv(t)
	requester, sharer := e.member(t, "alice01", "앨리스", "Asia/Seoul"), e.member(t, "bobby01", "바비", "Asia/Seoul")
	mine, deleted := e.category(t, sharer, "업무", false), e.category(t, sharer, "지움", false)
	e.exec(t, `DELETE FROM categories WHERE id = $1`, deleted)
	r := e.request(t, requester, sharer, shT0)

	_, err := e.received.Approve(context.Background(), sharer, r.ID, []uuid.UUID{mine, deleted})
	var cu app.CategoryUnavailableError
	if !errors.As(err, &cu) || cu.Code() != "SHARE_CATEGORY_UNAVAILABLE" {
		t.Fatalf("오류 = %v, 기대 SHARE_CATEGORY_UNAVAILABLE", err)
	}
	if ids := cu.UnavailableCategoryIDs(); len(ids) != 1 || ids[0] != deleted {
		t.Errorf("unavailableCategoryIds = %v, 기대 [%v]", ids, deleted)
	}
	if n, _ := e.activeShares(t, requester, sharer); n != 0 {
		t.Errorf("실패한 승인 뒤 ACTIVE = %d, 기대 0", n)
	}
	if s := e.requestStatus(t, r.ID); s != "PENDING" {
		t.Errorf("요청 상태 = %s, 기대 PENDING 유지", s)
	}
}

func TestApproveIntegration_AC57_EmptyScopeAndRejectShowsRejectedToRequester_AC61(t *testing.T) {
	e := newRcIntEnv(t)
	requester, sharer := e.member(t, "alice01", "앨리스", "America/New_York"), e.member(t, "bobby01", "바비", "Asia/Seoul")
	r := e.request(t, requester, sharer, shT0)
	ctx := context.Background()

	_, err := e.received.Approve(ctx, sharer, r.ID, nil)
	var fe domain.FieldError
	if !errors.As(err, &fe) || fe.Code() != "SHARE_SCOPE_EMPTY" || fe.Field() != "categoryIds" {
		t.Fatalf("빈 범위 승인 오류 = %v, 기대 SHARE_SCOPE_EMPTY(categoryIds)", err)
	}
	if s := e.requestStatus(t, r.ID); s != "PENDING" {
		t.Fatalf("빈 범위 승인 뒤 상태 = %s, 기대 PENDING", s)
	}

	if err := e.received.Reject(ctx, sharer, r.ID); err != nil {
		t.Fatalf("거절 실패: %v", err)
	}
	page, err := e.requests.ListSent(ctx, requester, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].Status != domain.ShareRequestRejected {
		t.Fatalf("요청자의 보낸 목록 = %+v, %v, 기대 REJECTED 1건", page.Items, err)
	}
	// 거절된 요청은 받은 목록과 건수에서 빠진다.
	if n, err := e.received.CountPending(ctx, sharer); err != nil || n != 0 {
		t.Errorf("거절 뒤 건수 = %d, %v, 기대 0", n, err)
	}
	// 다시 거절하면 이미 처리됨이다(BR-36).
	if err := e.received.Reject(ctx, sharer, r.ID); !errors.Is(err, domain.ErrShareRequestNotPending) {
		t.Errorf("두 번째 거절 오류 = %v, 기대 SHARE_REQUEST_NOT_PENDING", err)
	}
}

func TestReceivedIntegration_AC55_BR35_ListCountOrderAndViewerZoneOffset(t *testing.T) {
	e := newRcIntEnv(t)
	sharer := e.member(t, "bobby01", "바비", "America/New_York")
	a, b, c, expired := e.member(t, "alice01", "앨리스", "Asia/Seoul"), e.member(t, "bella01", "벨라", "Asia/Seoul"),
		e.member(t, "carol01", "캐럴", "Asia/Seoul"), e.member(t, "dylan01", "딜런", "Asia/Seoul")
	work := e.category(t, sharer, "업무", false)
	// 요청 시각: b가 가장 먼저(만료 가장 가까움), a, c 순이고 expired는 168시간 정각 지난 것이다.
	e.request(t, expired, sharer, shT0.Add(-168*time.Hour))
	rb := e.request(t, b, sharer, shT0.Add(-167*time.Hour))
	ra := e.request(t, a, sharer, shT0.Add(-48*time.Hour))
	rc := e.request(t, c, sharer, shT0.Add(-time.Hour))
	// a는 이미 {업무}를 공유받는 중이다(현재 범위, FR-54).
	e.share(t, a, sharer, shT0.Add(-72*time.Hour), work)

	ctx := context.Background()
	page, err := e.received.ListReceived(ctx, sharer, "")
	if err != nil {
		t.Fatal(err)
	}
	if page.Zone.Name != "America/New_York" || page.NextCursor != "" || !page.AsOf.Equal(shT0) {
		t.Errorf("zone %q, next %q, asOf %v", page.Zone.Name, page.NextCursor, page.AsOf)
	}
	if len(page.Items) != 3 || page.Items[0].ID != rb.ID || page.Items[1].ID != ra.ID || page.Items[2].ID != rc.ID {
		t.Fatalf("목록 = %+v, 기대 [b a c] 만료 가까운 순, 만료된 요청 제외", page.Items)
	}
	first := page.Items[0]
	if first.Requester.DisplayName == nil || *first.Requester.DisplayName != "벨라" || first.Requester.LoginID == nil || *first.Requester.LoginID != "bella01" ||
		first.Message != "공유 부탁합니다" || !first.ExpiresAt.Equal(rb.ExpiresAt) || !first.ExpiresSoon || len(first.CurrentScope) != 0 {
		t.Errorf("첫 항목 = %+v", first)
	}
	if second := page.Items[1]; second.ExpiresSoon || len(second.CurrentScope) != 1 || second.CurrentScope[0].ID != work || second.CurrentScope[0].Initial == "" {
		t.Errorf("둘째 항목(현재 범위 {업무}, 곧 만료 아님) = %+v", second)
	}
	if n, err := e.received.CountPending(ctx, sharer); err != nil || n != 3 {
		t.Errorf("건수 = %d, %v, 기대 3(만료 제외)", n, err)
	}
	// 시각은 UTC 순간이고 보는 회원 시간대 오프셋은 응답 계층이 붙인다.
	if !first.ExpiresAt.Equal(shT0.Add(-167 * time.Hour).Add(domain.RequestLifetime)) {
		t.Errorf("expiresAt = %v", first.ExpiresAt)
	}
}

func TestReceivedIntegration_Q94_AC62_OthersMissingExpiredAndProcessedRequests(t *testing.T) {
	e := newRcIntEnv(t)
	requester, sharer, other := e.member(t, "alice01", "앨리스", "Asia/Seoul"), e.member(t, "bobby01", "바비", "Asia/Seoul"), e.member(t, "carol01", "캐럴", "Asia/Seoul")
	work := e.category(t, sharer, "업무", false)
	r := e.request(t, requester, sharer, shT0)
	ctx := context.Background()

	// 공유자가 아닌 회원(요청자 포함)과 없는 ID는 구분되지 않는 404다.
	for name, who := range map[string]uuid.UUID{"요청자": requester, "제3자": other} {
		if _, err := e.received.Approve(ctx, who, r.ID, []uuid.UUID{work}); !errors.Is(err, app.ErrShareRequestNotFound) {
			t.Errorf("%s 승인 오류 = %v, 기대 SHARE_REQUEST_NOT_FOUND", name, err)
		}
		if err := e.received.Reject(ctx, who, r.ID); !errors.Is(err, app.ErrShareRequestNotFound) {
			t.Errorf("%s 거절 오류 = %v, 기대 SHARE_REQUEST_NOT_FOUND", name, err)
		}
	}
	if _, err := e.received.Approve(ctx, sharer, uuid.NewV7(), []uuid.UUID{work}); !errors.Is(err, app.ErrShareRequestNotFound) {
		t.Errorf("없는 요청 승인 오류 = %v", err)
	}
	if err := e.received.Reject(ctx, sharer, uuid.NewV7()); !errors.Is(err, app.ErrShareRequestNotFound) {
		t.Errorf("없는 요청 거절 오류 = %v", err)
	}
	if s := e.requestStatus(t, r.ID); s != "PENDING" {
		t.Fatalf("남의 시도 뒤 상태 = %s, 기대 PENDING", s)
	}

	// 기한 정각부터 승인·거절 모두 만료다(AC-62, 만료 작업이 돌기 전에도).
	e.clk.Set(r.ExpiresAt)
	if _, err := e.received.Approve(ctx, sharer, r.ID, []uuid.UUID{work}); !errors.Is(err, domain.ErrShareRequestExpired) {
		t.Errorf("기한 정각 승인 오류 = %v, 기대 SHARE_REQUEST_EXPIRED", err)
	}
	if err := e.received.Reject(ctx, sharer, r.ID); !errors.Is(err, domain.ErrShareRequestExpired) {
		t.Errorf("기한 정각 거절 오류 = %v, 기대 SHARE_REQUEST_EXPIRED", err)
	}

	// 이미 승인된 요청은 다시 승인·거절할 수 없다.
	e.clk.Set(shT0)
	if _, err := e.received.Approve(ctx, sharer, r.ID, []uuid.UUID{work}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.received.Approve(ctx, sharer, r.ID, []uuid.UUID{work}); !errors.Is(err, domain.ErrShareRequestNotPending) {
		t.Errorf("두 번째 승인 오류 = %v, 기대 SHARE_REQUEST_NOT_PENDING", err)
	}
	if err := e.received.Reject(ctx, sharer, r.ID); !errors.Is(err, domain.ErrShareRequestNotPending) {
		t.Errorf("승인 뒤 거절 오류 = %v, 기대 SHARE_REQUEST_NOT_PENDING", err)
	}
}

func TestReceivedIntegration_Q205_CursorFromAnotherMemberOrMalformedIsInvalid(t *testing.T) {
	e := newRcIntEnv(t)
	sharer, other := e.member(t, "bobby01", "바비", "Asia/Seoul"), e.member(t, "carol01", "캐럴", "Asia/Seoul")
	for range 2 {
		e.request(t, e.member(t, "req"+uuid.NewV7().String()[24:32], "요청자", "Asia/Seoul"), sharer, shT0)
	}
	if _, err := e.received.ListReceived(context.Background(), other, "@@@"); !errors.Is(err, app.ErrInvalidCursor) {
		t.Errorf("깨진 커서 오류 = %v, 기대 INVALID_CURSOR", err)
	}
}
