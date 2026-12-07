//go:build integration

// 공유 저장소 통합 시험(BE-34). 기대 동작은 데이터 모델(docs/6-erd.md) 3.10~3.12절·4.4절·6.2절·9.1~9.2절,
// 도메인 BR-07·BR-16·BR-31~BR-37·BR-42·BR-43·BR-46·BR-47, PRD AC-53·AC-56·AC-60·AC-62, API 설계 7장,
// Q-183·Q-186·Q-188에서 옮겼다. 회원·카테고리 행은 다른 컨텍스트 패키지 없이 SQL로 넣는다(DEP-04, 같은 패키지의
// queries_integration_test.go 도우미). 모든 업무 시각은 고정 UTC 값이다(Q-185).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -p 1 -tags integration ./internal/sharing/...
package postgres_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tcalendar/backend/internal/platform/db"
	sharingpg "tcalendar/backend/internal/sharing/adapter/postgres"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
	"tcalendar/backend/internal/testkit"
)

type repoEnv struct {
	pool   *pgxpool.Pool
	tx     *db.TxManager
	reqs   *sharingpg.RequestRepository
	shares *sharingpg.ShareRepository
}

func newRepoEnv(t *testing.T) *repoEnv {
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
	return &repoEnv{pool: pool, tx: tx, reqs: sharingpg.NewRequestRepository(tx), shares: sharingpg.NewShareRepository(tx)}
}

func (e *repoEnv) inTx(t *testing.T, fn func(ctx context.Context) error) error {
	t.Helper()
	return e.tx.InTx(context.Background(), fn)
}

func (e *repoEnv) mustTx(t *testing.T, fn func(ctx context.Context) error) {
	t.Helper()
	if err := e.inTx(t, fn); err != nil {
		t.Fatalf("트랜잭션 실패: %v", err)
	}
}

func rtMessage(t *testing.T, s string) domain.RequestMessage {
	t.Helper()
	m, err := domain.NewRequestMessage(s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func rtRequest(t *testing.T, requester, sharer uuid.UUID, at time.Time) domain.ShareRequest {
	t.Helper()
	r, err := domain.NewShareRequest(uuid.NewV7(), requester, sharer, rtMessage(t, "  일정 공유 부탁합니다  "), at)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (e *repoEnv) createRequest(t *testing.T, requester, sharer uuid.UUID, at time.Time) domain.ShareRequest {
	t.Helper()
	req := rtRequest(t, requester, sharer, at)
	var got domain.ShareRequest
	e.mustTx(t, func(ctx context.Context) error {
		var err error
		got, err = e.reqs.Create(ctx, req)
		return err
	})
	return got
}

func rtScope(t *testing.T, ids ...uuid.UUID) domain.ShareScope {
	t.Helper()
	s, err := domain.NewShareScope(ids)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (e *repoEnv) createShare(t *testing.T, requester, sharer uuid.UUID, at time.Time, cats ...uuid.UUID) domain.Share {
	t.Helper()
	s, err := domain.NewShare(uuid.NewV7(), requester, sharer, rtScope(t, cats...), at)
	if err != nil {
		t.Fatal(err)
	}
	e.mustTx(t, func(ctx context.Context) error { return e.shares.Create(ctx, s) })
	return s
}

// ---------------------------------------------------------------------
// 요청 저장소
// ---------------------------------------------------------------------

func TestRequestRepository_BR31_BR35_CreateRoundTripKeepsTrimmedMessageAndDeadline(t *testing.T) {
	e := newRepoEnv(t)
	a, b, c := insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "bobby01"), insertMember(t, e.pool, "carol01")
	got := e.createRequest(t, a, b, t0)

	if got.Message.String() != "일정 공유 부탁합니다" {
		t.Errorf("메시지 = %q, 기대 앞뒤 공백 제거(BR-31)", got.Message.String())
	}
	if got.Status != domain.ShareRequestPending || got.ProcessedAt != nil {
		t.Errorf("상태 = %s 처리 시각 %v", got.Status, got.ProcessedAt)
	}
	if !got.RequestedAt.Equal(t0) || !got.ExpiresAt.Equal(deadline) {
		t.Errorf("요청 %v 기한 %v, 기대 %v / %v(168시간, BR-35)", got.RequestedAt, got.ExpiresAt, t0, deadline)
	}

	e.mustTx(t, func(ctx context.Context) error {
		sent, err := e.reqs.SentByID(ctx, a, got.ID)
		if err != nil || sent.ID != got.ID || sent.SharerID != b {
			t.Errorf("SentByID = %+v, %v", sent, err)
		}
		recv, err := e.reqs.ReceivedByID(ctx, b, got.ID)
		if err != nil || recv.RequesterID != a {
			t.Errorf("ReceivedByID = %+v, %v", recv, err)
		}
		// 남의 요청은 없는 요청과 같다(Q-94).
		notFound := map[string]func() error{
			"요청자가 아닌 회원의 SentByID":     func() error { _, err := e.reqs.SentByID(ctx, c, got.ID); return err },
			"공유자가 아닌 회원의 ReceivedByID": func() error { _, err := e.reqs.ReceivedByID(ctx, c, got.ID); return err },
			"요청자가 ReceivedByID":        func() error { _, err := e.reqs.ReceivedByID(ctx, a, got.ID); return err },
			"없는 ID":                    func() error { _, err := e.reqs.SentByID(ctx, a, uuid.NewV7()); return err },
			"잠금도 공유자 조건":               func() error { _, err := e.reqs.LockReceivedForUpdate(ctx, c, got.ID); return err },
		}
		for name, call := range notFound {
			if err := call(); !errors.Is(err, app.ErrNotFound) {
				t.Errorf("%s 오류 = %v, 기대 ErrNotFound", name, err)
			}
		}
		return nil
	})
}

func TestRequestRepository_BR33_SequentialDuplicateAndReverseDirection(t *testing.T) {
	e := newRepoEnv(t)
	a, b := insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "bobby01")
	e.createRequest(t, a, b, t0)

	err := e.inTx(t, func(ctx context.Context) error {
		_, err := e.reqs.Create(ctx, rtRequest(t, a, b, t0.Add(time.Minute)))
		return err
	})
	if !errors.Is(err, app.ErrShareRequestAlreadyPending) {
		t.Fatalf("같은 방향 재요청 오류 = %v, 기대 SHARE_REQUEST_ALREADY_PENDING(AC-53)", err)
	}
	// B→A 요청은 성공한다(BR-33, AC-53).
	e.createRequest(t, b, a, t0.Add(time.Minute))

	// 기한 지난 대기 요청을 먼저 만료시키면 같은 방향 새 요청이 들어간다(EP-61, 데이터 모델 9.2절).
	e.mustTx(t, func(ctx context.Context) error {
		n, err := e.reqs.ExpireOverdueOfPair(ctx, a, b, deadline)
		if err != nil || n != 1 {
			t.Errorf("ExpireOverdueOfPair = %d, %v, 기대 1", n, err)
		}
		_, err = e.reqs.Create(ctx, rtRequest(t, a, b, deadline))
		return err
	})
}

func TestRequestRepository_BR33_ConcurrentDuplicateRequests_OnlyOneSucceeds(t *testing.T) {
	e := newRepoEnv(t)
	a, b := insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "bobby01")

	const n = 4
	errs := make([]error, n)
	reqs := make([]domain.ShareRequest, n)
	for i := range n {
		reqs[i] = rtRequest(t, a, b, t0)
	}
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
				_, err := e.reqs.Create(ctx, reqs[i])
				return err
			})
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()

	ok, pending := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, app.ErrShareRequestAlreadyPending):
			pending++
		default:
			t.Errorf("뜻밖의 오류: %v", err)
		}
	}
	if ok != 1 || pending != n-1 {
		t.Errorf("성공 %d·ALREADY_PENDING %d, 기대 1·%d(BR-33, NFR-14)", ok, pending, n-1)
	}
}

func TestRequestRepository_BR32_SelfRequestSafetyNetMapsToSelfShareRequest(t *testing.T) {
	e := newRepoEnv(t)
	a := insertMember(t, e.pool, "alice01")
	// 도메인 생성자를 거치지 않은 값이 저장소에 닿으면 제약이 막는다.
	bad := domain.ShareRequest{ID: uuid.NewV7(), RequesterID: a, SharerID: a, Message: rtMessage(t, "나에게"), RequestedAt: t0}
	err := e.inTx(t, func(ctx context.Context) error { _, err := e.reqs.Create(ctx, bad); return err })
	if !errors.Is(err, domain.ErrSelfShareRequest) {
		t.Errorf("오류 = %v, 기대 SELF_SHARE_REQUEST(BR-32)", err)
	}
}

func TestRequestRepository_Q188_RequesterWithdrawnConcurrently_MapsToConcurrentModification(t *testing.T) {
	e := newRepoEnv(t)
	a, b := insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "bobby01")
	// 요청자가 탈퇴한 뒤에 도착한 요청(데이터 모델 9.2절 탈퇴 행의 23503).
	if _, err := e.pool.Exec(context.Background(), `
UPDATE members SET status = 'WITHDRAWN', email = NULL, display_name = NULL, password_hash = NULL,
       time_zone = NULL, registered_at = NULL, activated_at = NULL, withdrawn_at = $2 WHERE id = $1`, a, t0); err != nil {
		t.Fatal(err)
	}
	err := e.inTx(t, func(ctx context.Context) error { _, err := e.reqs.Create(ctx, rtRequest(t, a, b, t0)); return err })
	if !errors.Is(err, db.ErrConcurrentModification) {
		t.Errorf("오류 = %v, 기대 CONCURRENT_MODIFICATION", err)
	}
}

func TestRequestRepository_AC56_AC60_AC62_ConditionalTransitions(t *testing.T) {
	e := newRepoEnv(t)
	a, b := insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "bobby01")
	justBefore := deadline.Add(-time.Microsecond) // timestamptz는 마이크로초 단위다

	t.Run("승인은 기한 직전까지, 정각에는 바뀐 행이 없다(AC-62)", func(t *testing.T) {
		r := e.createRequest(t, a, b, t0)
		e.mustTx(t, func(ctx context.Context) error {
			if err := e.reqs.MarkApproved(ctx, b, r.ID, deadline); !errors.Is(err, app.ErrNotChanged) {
				t.Errorf("기한 정각 승인 오류 = %v, 기대 ErrNotChanged", err)
			}
			if err := e.reqs.MarkApproved(ctx, a, r.ID, t0); !errors.Is(err, app.ErrNotChanged) {
				t.Errorf("내가 공유자가 아닌 승인 오류 = %v, 기대 ErrNotChanged", err)
			}
			if err := e.reqs.MarkApproved(ctx, b, r.ID, justBefore); err != nil {
				t.Errorf("기한 직전 승인 오류 = %v", err)
			}
			if err := e.reqs.MarkApproved(ctx, b, r.ID, t0); !errors.Is(err, app.ErrNotChanged) {
				t.Errorf("이미 승인된 요청 재승인 오류 = %v, 기대 ErrNotChanged(AC-60)", err)
			}
			got, err := e.reqs.SentByID(ctx, a, r.ID)
			if err != nil || got.Status != domain.ShareRequestApproved || got.ProcessedAt == nil || !got.ProcessedAt.Equal(justBefore) {
				t.Errorf("승인 뒤 = %+v, %v", got, err)
			}
			return nil
		})
	})

	t.Run("승인된 요청 취소는 바뀐 행이 없다(AC-56)", func(t *testing.T) {
		r := e.createRequest(t, b, a, t0)
		e.mustTx(t, func(ctx context.Context) error {
			if err := e.reqs.MarkApproved(ctx, a, r.ID, t0.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			if _, err := e.reqs.Cancel(ctx, b, r.ID, t0.Add(2*time.Hour)); !errors.Is(err, app.ErrNotChanged) {
				t.Errorf("승인된 요청 취소 오류 = %v, 기대 ErrNotChanged", err)
			}
			return nil
		})
	})

	t.Run("거절·취소·기한 정각의 취소", func(t *testing.T) {
		c := insertMember(t, e.pool, "carol01")
		rej := e.createRequest(t, c, a, t0)
		can := e.createRequest(t, c, b, t0)
		e.mustTx(t, func(ctx context.Context) error {
			if err := e.reqs.MarkRejected(ctx, b, rej.ID, t0); !errors.Is(err, app.ErrNotChanged) {
				t.Errorf("남의 요청 거절 오류 = %v", err)
			}
			if err := e.reqs.MarkRejected(ctx, a, rej.ID, t0.Add(time.Hour)); err != nil {
				t.Errorf("거절 오류 = %v", err)
			}
			if _, err := e.reqs.Cancel(ctx, c, can.ID, deadline); !errors.Is(err, app.ErrNotChanged) {
				t.Errorf("기한 정각 취소 오류 = %v, 기대 ErrNotChanged(AC-62)", err)
			}
			got, err := e.reqs.Cancel(ctx, c, can.ID, t0.Add(time.Hour))
			if err != nil || got.Status != domain.ShareRequestCanceled || got.ProcessedAt == nil {
				t.Errorf("Cancel = %+v, %v", got, err)
			}
			return nil
		})
	})

	t.Run("만료는 기한 정각부터이고 처리 시각은 기한이다(Q-134, Q-185)", func(t *testing.T) {
		d := insertMember(t, e.pool, "dave001")
		r := e.createRequest(t, d, a, t0)
		e.mustTx(t, func(ctx context.Context) error {
			if changed, err := e.reqs.Expire(ctx, r.ID, justBefore); err != nil || changed {
				t.Errorf("기한 직전 Expire = %v, %v, 기대 false", changed, err)
			}
			if changed, err := e.reqs.Expire(ctx, r.ID, deadline.Add(3*time.Hour)); err != nil || !changed {
				t.Errorf("기한 뒤 Expire = %v, %v, 기대 true", changed, err)
			}
			if changed, err := e.reqs.Expire(ctx, r.ID, deadline.Add(4*time.Hour)); err != nil || changed {
				t.Errorf("이미 만료된 Expire = %v, %v, 기대 false", changed, err)
			}
			got, err := e.reqs.SentByID(ctx, d, r.ID)
			if err != nil || got.Status != domain.ShareRequestExpired || got.ProcessedAt == nil || !got.ProcessedAt.Equal(deadline) {
				t.Errorf("만료 뒤 = %+v, %v", got, err)
			}
			return nil
		})
	})

	t.Run("일괄 만료", func(t *testing.T) {
		x, y := insertMember(t, e.pool, "xavier1"), insertMember(t, e.pool, "yuri001")
		e.createRequest(t, x, y, t0)
		e.mustTx(t, func(ctx context.Context) error {
			n, err := e.reqs.ExpireOverdue(ctx, deadline)
			if err != nil || n < 1 {
				t.Errorf("ExpireOverdue = %d, %v, 기대 1건 이상", n, err)
			}
			return nil
		})
	})
}

func TestRequestRepository_Q90_Q205_ListsAndCount(t *testing.T) {
	e := newRepoEnv(t)
	me := insertMember(t, e.pool, "alice01")
	others := insertMembers(t, e.pool, "peer", 3)

	// 보낸 요청 3건: 가장 오래된 것은 기한이 지났고(저장 상태는 PENDING), 나머지는 기한 전이다.
	r0 := e.createRequest(t, me, others[0], t0)
	r1 := e.createRequest(t, me, others[1], t0.Add(4*24*time.Hour))
	r2 := e.createRequest(t, me, others[2], t0.Add(5*24*time.Hour))
	now := t0.Add(8*24*time.Hour + time.Hour) // r0은 기한(+7일) 지남

	e.mustTx(t, func(ctx context.Context) error {
		page, err := e.reqs.ListSent(ctx, me, nil, now)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) != 3 || page[0].ID != r2.ID || page[1].ID != r1.ID || page[2].ID != r0.ID {
			t.Fatalf("보낸 요청 순서 = %v, 기대 요청 시각 최신순 [%v %v %v]", page, r2.ID, r1.ID, r0.ID)
		}
		if page[2].Status != domain.ShareRequestPending || page[2].DisplayStatus != domain.ShareRequestExpired {
			t.Errorf("기한 지난 대기 요청: 저장 %s 표시 %s, 기대 PENDING / EXPIRED(Q-90)", page[2].Status, page[2].DisplayStatus)
		}
		if page[0].DisplayStatus != domain.ShareRequestPending {
			t.Errorf("기한 전 대기 요청 표시 = %s", page[0].DisplayStatus)
		}

		// 커서는 앞 쪽 마지막 행의 (요청 시각, id)다.
		next, err := e.reqs.ListSent(ctx, me, &app.SentCursor{RequestedAt: page[0].RequestedAt, ID: page[0].ID}, now)
		if err != nil || len(next) != 2 || next[0].ID != r1.ID {
			t.Errorf("커서 다음 쪽 = %v, %v", next, err)
		}
		return nil
	})

	// 받은 요청: others가 me에게 보낸 3건(기한 오름차순). 기한 지난 것은 제외한다.
	s0 := e.createRequest(t, others[0], me, t0)
	s1 := e.createRequest(t, others[1], me, t0.Add(4*24*time.Hour))
	s2 := e.createRequest(t, others[2], me, t0.Add(5*24*time.Hour))
	e.mustTx(t, func(ctx context.Context) error {
		list, err := e.reqs.ListReceivedPending(ctx, me, nil, now)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 2 || list[0].ID != s1.ID || list[1].ID != s2.ID {
			t.Fatalf("받은 대기 요청 = %v, 기대 [%v %v](기한 전만, 만료가 가까운 순)", list, s1.ID, s2.ID)
		}
		next, err := e.reqs.ListReceivedPending(ctx, me, &app.ReceivedCursor{ExpiresAt: list[0].ExpiresAt, ID: list[0].ID}, now)
		if err != nil || len(next) != 1 || next[0].ID != s2.ID {
			t.Errorf("커서 다음 쪽 = %v, %v", next, err)
		}
		if n, err := e.reqs.CountReceivedPending(ctx, me, now); err != nil || n != 2 {
			t.Errorf("CountReceivedPending = %d, %v, 기대 2", n, err)
		}
		if n, err := e.reqs.CountReceivedPending(ctx, me, t0); err != nil || n != 3 {
			t.Errorf("요청 시각의 CountReceivedPending = %d, %v, 기대 3(s0 %v 포함)", n, err, s0.ID)
		}
		return nil
	})
}

func TestRequestRepository_BR07_Q188_WithdrawalCancelsPendingThenErasesSentMessages(t *testing.T) {
	e := newRepoEnv(t)
	m, p, q := insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "bobby01"), insertMember(t, e.pool, "carol01")
	now := t0.Add(time.Hour)
	sent := e.createRequest(t, m, p, t0)
	received := e.createRequest(t, q, m, t0)
	expired := e.createRequest(t, p, m, t0.Add(-8*24*time.Hour)) // now 기준 기한 지남

	e.mustTx(t, func(ctx context.Context) error {
		n, err := e.reqs.CancelPendingOfMember(ctx, m, now)
		if err != nil || n != 3 {
			t.Errorf("CancelPendingOfMember = %d, %v, 기대 3(보낸 1·받은 2)", n, err)
		}
		n, err = e.reqs.EraseSentMessages(ctx, m)
		if err != nil || n != 1 {
			t.Errorf("EraseSentMessages = %d, %v, 기대 1(보낸 요청만)", n, err)
		}
		gotSent, err := e.reqs.SentByID(ctx, m, sent.ID)
		if err != nil || gotSent.Status != domain.ShareRequestCanceled || gotSent.Message.String() != "" {
			t.Errorf("보낸 요청 = %+v, %v, 기대 CANCELED·메시지 없음(BR-07)", gotSent, err)
		}
		gotRecv, err := e.reqs.ReceivedByID(ctx, m, received.ID)
		if err != nil || gotRecv.Status != domain.ShareRequestCanceled || gotRecv.Message.String() == "" {
			t.Errorf("받은 요청 = %+v, %v, 기대 CANCELED·메시지 보존", gotRecv, err)
		}
		gotExp, err := e.reqs.ReceivedByID(ctx, m, expired.ID)
		if err != nil || gotExp.Status != domain.ShareRequestExpired {
			t.Errorf("기한 지난 받은 요청 = %+v, %v, 기대 EXPIRED", gotExp, err)
		}
		return nil
	})
}

// ---------------------------------------------------------------------
// 관계·범위 저장소
// ---------------------------------------------------------------------

func TestShareRepository_BR37_BR42_CreateRoundTripWithScope(t *testing.T) {
	e := newRepoEnv(t)
	req, sharer := insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "bobby01")
	c1, c2 := insertCategory(t, e.pool, sharer, "업무"), insertCategory(t, e.pool, sharer, "운동")
	created := e.createShare(t, req, sharer, t0, c1, c2, c1)

	e.mustTx(t, func(ctx context.Context) error {
		got, err := e.shares.LockActiveOfPair(ctx, req, sharer)
		if err != nil {
			t.Fatal(err)
		}
		want := []uuid.UUID{c1, c2}
		slices.SortFunc(want, cmpUUID)
		if got.ID != created.ID || got.Status != domain.ShareActive || !slices.Equal(got.Scope.IDs(), want) {
			t.Errorf("관계 = %+v, 기대 ACTIVE·범위 %v", got, want)
		}
		if !got.StartedAt.Equal(t0) || got.RevokedAt != nil || got.RevokeReason != nil {
			t.Errorf("시각·철회 필드 = %+v", got)
		}
		// 방향이 다르면 없다(BR-42는 방향별 쌍).
		if _, err := e.shares.LockActiveOfPair(ctx, sharer, req); !errors.Is(err, app.ErrNotFound) {
			t.Errorf("반대 방향 오류 = %v, 기대 ErrNotFound", err)
		}
		bySharer, err := e.shares.LockAsSharer(ctx, sharer, created.ID)
		if err != nil || bySharer.ID != created.ID {
			t.Errorf("LockAsSharer = %+v, %v", bySharer, err)
		}
		byReq, err := e.shares.LockAsRequester(ctx, req, created.ID)
		if err != nil || byReq.ID != created.ID {
			t.Errorf("LockAsRequester = %+v, %v", byReq, err)
		}
		notFound := map[string]func() error{
			"요청자가 공유자 조건": func() error { _, err := e.shares.LockAsSharer(ctx, req, created.ID); return err },
			"공유자가 요청자 조건": func() error { _, err := e.shares.LockAsRequester(ctx, sharer, created.ID); return err },
			"없는 관계":       func() error { _, err := e.shares.LockAsSharer(ctx, sharer, uuid.NewV7()); return err },
		}
		for name, call := range notFound {
			if err := call(); !errors.Is(err, app.ErrNotFound) {
				t.Errorf("%s 오류 = %v, 기대 ErrNotFound(Q-94)", name, err)
			}
		}
		return nil
	})
}

func TestShareRepository_BR37_AC60_ForeignOrDeletedCategoryInScope_MapsToUnavailable(t *testing.T) {
	e := newRepoEnv(t)
	req, sharer, other := insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "bobby01"), insertMember(t, e.pool, "carol01")
	mine, foreign, deleted := insertCategory(t, e.pool, sharer, "업무"), insertCategory(t, e.pool, other, "남의"), insertCategory(t, e.pool, sharer, "지움")
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM categories WHERE id = $1`, deleted); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		cats []uuid.UUID
	}{
		{"남의 카테고리", []uuid.UUID{mine, foreign}},
		{"삭제된 카테고리", []uuid.UUID{mine, deleted}},
		{"없는 카테고리", []uuid.UUID{uuid.NewV7()}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, err := domain.NewShare(uuid.NewV7(), req, sharer, rtScope(t, c.cats...), t0)
			if err != nil {
				t.Fatal(err)
			}
			err = e.inTx(t, func(ctx context.Context) error { return e.shares.Create(ctx, s) })
			if !errors.Is(err, app.ErrShareCategoryUnavailable) {
				t.Fatalf("오류 = %v, 기대 SHARE_CATEGORY_UNAVAILABLE", err)
			}
			var cu app.CategoryUnavailableError
			if !errors.As(err, &cu) || cu.Code() != "SHARE_CATEGORY_UNAVAILABLE" || cu.Kind() != domain.KindConflict {
				t.Errorf("오류 계약 = %v", cu)
			}
		})
	}
	// 실패한 트랜잭션은 관계 행도 남기지 않는다.
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM shares`).Scan(&n); err != nil || n != 0 {
		t.Errorf("shares 행 = %d, %v, 기대 0", n, err)
	}
}

func TestShareRepository_BR42_AC60_DuplicateActivePair_MapsToRequestNotPending(t *testing.T) {
	e := newRepoEnv(t)
	req, sharer := insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "bobby01")
	c1 := insertCategory(t, e.pool, sharer, "업무")
	e.createShare(t, req, sharer, t0, c1)

	dup, err := domain.NewShare(uuid.NewV7(), req, sharer, rtScope(t, c1), t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	err = e.inTx(t, func(ctx context.Context) error { return e.shares.Create(ctx, dup) })
	if !errors.Is(err, domain.ErrShareRequestNotPending) {
		t.Errorf("활성 관계 중복 오류 = %v, 기대 SHARE_REQUEST_NOT_PENDING(동시 승인의 패배, AC-60)", err)
	}

	// 철회된 뒤에는 같은 쌍의 새 ACTIVE 관계가 가능하다(BR-42).
	e.mustTx(t, func(ctx context.Context) error {
		cur, err := e.shares.LockActiveOfPair(ctx, req, sharer)
		if err != nil {
			return err
		}
		if err := cur.Revoke(domain.RevokeSharerCanceled, t0.Add(time.Minute)); err != nil {
			return err
		}
		if err := e.shares.Revoke(ctx, cur); err != nil {
			return err
		}
		return e.shares.Create(ctx, dup)
	})
}

func TestShareRepository_BR43_BR46_ReplaceScopeAndRevoke(t *testing.T) {
	e := newRepoEnv(t)
	req, sharer := insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "bobby01")
	c1, c2, c3 := insertCategory(t, e.pool, sharer, "업무"), insertCategory(t, e.pool, sharer, "운동"), insertCategory(t, e.pool, sharer, "취미")
	e.createShare(t, req, sharer, t0, c1, c2)

	later := t0.Add(2 * time.Hour)
	e.mustTx(t, func(ctx context.Context) error {
		s, err := e.shares.LockActiveOfPair(ctx, req, sharer)
		if err != nil {
			return err
		}
		if err := s.ReplaceScope(rtScope(t, c2, c3), later); err != nil {
			return err
		}
		return e.shares.ReplaceScope(ctx, s)
	})
	e.mustTx(t, func(ctx context.Context) error {
		s, err := e.shares.LockActiveOfPair(ctx, req, sharer)
		if err != nil {
			t.Fatal(err)
		}
		want := []uuid.UUID{c2, c3}
		slices.SortFunc(want, cmpUUID)
		if !slices.Equal(s.Scope.IDs(), want) || !s.UpdatedAt.Equal(later) {
			t.Errorf("교체 뒤 범위 %v 갱신 %v, 기대 %v / %v(합집합이 아님, BR-43)", s.Scope.IDs(), s.UpdatedAt, want, later)
		}

		// 철회: 범위 행이 사라지고 사유·시각이 남는다(BR-46, Q-183).
		revokeAt := later.Add(time.Hour)
		if err := s.Revoke(domain.RevokeRequesterReleased, revokeAt); err != nil {
			t.Fatal(err)
		}
		if err := e.shares.Revoke(ctx, s); err != nil {
			t.Fatal(err)
		}
		if err := e.shares.Revoke(ctx, s); !errors.Is(err, app.ErrNotChanged) {
			t.Errorf("이미 철회된 관계 Revoke 오류 = %v, 기대 ErrNotChanged", err)
		}
		stale := domain.Share{ID: s.ID, SharerID: sharer, Scope: rtScope(t, c1), UpdatedAt: revokeAt}
		if err := e.shares.ReplaceScope(ctx, stale); !errors.Is(err, app.ErrNotChanged) {
			t.Errorf("철회된 관계 ReplaceScope 오류 = %v, 기대 ErrNotChanged", err)
		}
		if err := e.shares.Revoke(ctx, domain.Share{ID: s.ID, Status: domain.ShareActive}); err == nil {
			t.Error("철회하지 않은 값으로 Revoke가 성공했다")
		}
		if err := e.shares.ReplaceScope(ctx, domain.Share{ID: s.ID}); err == nil {
			t.Error("빈 범위로 ReplaceScope가 성공했다(BR-37)")
		}
		if err := e.shares.Create(ctx, domain.Share{ID: uuid.NewV7()}); err == nil {
			t.Error("빈 범위로 Create가 성공했다(BR-37)")
		}
		return nil
	})

	e.mustTx(t, func(ctx context.Context) error {
		revoked, err := e.shares.RevokedByRequester(ctx, req)
		if err != nil || len(revoked) != 1 {
			t.Fatalf("RevokedByRequester = %v, %v", revoked, err)
		}
		r := revoked[0]
		if r.Status != domain.ShareRevoked || r.RevokeReason == nil || *r.RevokeReason != domain.RevokeRequesterReleased ||
			r.RevokedAt == nil || !r.Scope.IsEmpty() {
			t.Errorf("철회 기록 = %+v", r)
		}
		if active, err := e.shares.ActiveByRequester(ctx, req); err != nil || len(active) != 0 {
			t.Errorf("ActiveByRequester = %v, %v, 기대 비어 있음", active, err)
		}
		// 공유자에게는 철회 기록을 보이지 않는다(Q-89): 공유자 조건 목록은 ACTIVE만 읽는다.
		if bySharer, err := e.shares.ActiveBySharer(ctx, sharer); err != nil || len(bySharer) != 0 {
			t.Errorf("ActiveBySharer = %v, %v", bySharer, err)
		}
		return nil
	})
}

func TestShareRepository_BR40_BR49_ActiveListsAndScopesGroupedBySharer(t *testing.T) {
	e := newRepoEnv(t)
	viewer := insertMember(t, e.pool, "alice01")
	s1, s2 := insertMember(t, e.pool, "bobby01"), insertMember(t, e.pool, "carol01")
	a1, a2 := insertCategory(t, e.pool, s1, "업무"), insertCategory(t, e.pool, s1, "운동")
	b1 := insertCategory(t, e.pool, s2, "가족")
	share1 := e.createShare(t, viewer, s1, t0, a1, a2)
	share2 := e.createShare(t, viewer, s2, t0.Add(time.Hour), b1)

	e.mustTx(t, func(ctx context.Context) error {
		active, err := e.shares.ActiveByRequester(ctx, viewer)
		if err != nil || len(active) != 2 || active[0].ID != share2.ID || active[1].ID != share1.ID {
			t.Fatalf("ActiveByRequester = %v, %v, 기대 최신순 [%v %v]", active, err, share2.ID, share1.ID)
		}
		if active[1].Scope.Len() != 2 || active[0].Scope.Len() != 1 {
			t.Errorf("범위 크기 = %d, %d", active[0].Scope.Len(), active[1].Scope.Len())
		}
		given, err := e.shares.ActiveBySharer(ctx, s1)
		if err != nil || len(given) != 1 || given[0].RequesterID != viewer {
			t.Errorf("ActiveBySharer = %v, %v", given, err)
		}
		scopes, err := e.shares.ActiveScopesOfRequester(ctx, viewer)
		if err != nil || len(scopes) != 2 {
			t.Fatalf("ActiveScopesOfRequester = %v, %v", scopes, err)
		}
		for _, sc := range scopes {
			want := map[uuid.UUID]int{s1: 2, s2: 1}[sc.SharerID]
			if len(sc.CategoryIDs) != want {
				t.Errorf("공유자 %v 범위 %d개, 기대 %d개", sc.SharerID, len(sc.CategoryIDs), want)
			}
		}
		if none, err := e.shares.ActiveScopesOfRequester(ctx, s1); err != nil || len(none) != 0 {
			t.Errorf("공유받지 않는 회원의 범위 = %v, %v", none, err)
		}
		return nil
	})
}

func TestShareRepository_BR16_BR47_CategoryDeletionCascade(t *testing.T) {
	e := newRepoEnv(t)
	sharer, r1, r2 := insertMember(t, e.pool, "bobby01"), insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "carol01")
	c1, c2 := insertCategory(t, e.pool, sharer, "업무"), insertCategory(t, e.pool, sharer, "운동")
	keep := e.createShare(t, r1, sharer, t0, c1, c2)
	emptied := e.createShare(t, r2, sharer, t0, c1)
	at := t0.Add(time.Hour)

	e.mustTx(t, func(ctx context.Context) error {
		locked, err := e.shares.LockActiveByScopeCategory(ctx, sharer, c1)
		if err != nil || len(locked) != 2 {
			t.Fatalf("LockActiveByScopeCategory = %v, %v, 기대 2건", locked, err)
		}
		if cmpUUID(locked[0].ID, locked[1].ID) >= 0 {
			t.Errorf("잠금 순서 = %v, %v, 기대 id 오름차순(Q-186)", locked[0].ID, locked[1].ID)
		}
		if n, err := e.shares.RemoveCategoryFromScopes(ctx, sharer, c1); err != nil || n != 2 {
			t.Errorf("RemoveCategoryFromScopes = %d, %v, 기대 2", n, err)
		}
		revoked, err := e.shares.RevokeWithEmptyScope(ctx, []uuid.UUID{locked[0].ID, locked[1].ID}, at)
		if err != nil || len(revoked) != 1 || revoked[0].ID != emptied.ID {
			t.Fatalf("RevokeWithEmptyScope = %v, %v, 기대 범위가 빈 관계 1건", revoked, err)
		}
		if revoked[0].RevokeReason == nil || *revoked[0].RevokeReason != domain.RevokeScopeEmptied {
			t.Errorf("철회 사유 = %v, 기대 SCOPE_EMPTIED(BR-47)", revoked[0].RevokeReason)
		}
		return nil
	})
	// 범위에서 뺐으니 카테고리 삭제가 fk_share_scope_categories_category에 걸리지 않는다(BR-16).
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM categories WHERE id = $1`, c1); err != nil {
		t.Errorf("범위에서 뺀 카테고리 삭제 실패: %v", err)
	}
	e.mustTx(t, func(ctx context.Context) error {
		got, err := e.shares.LockActiveOfPair(ctx, r1, sharer)
		if err != nil || got.ID != keep.ID || !slices.Equal(got.Scope.IDs(), []uuid.UUID{c2}) {
			t.Errorf("남은 관계 = %+v, %v, 기대 범위 [%v]", got, err, c2)
		}
		return nil
	})
}

func TestShareRepository_BR07_WithdrawalRevokesWithMemberWithdrawn(t *testing.T) {
	e := newRepoEnv(t)
	m, p, q := insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "bobby01"), insertMember(t, e.pool, "carol01")
	cm, cp := insertCategory(t, e.pool, m, "내것"), insertCategory(t, e.pool, p, "상대")
	asSharer := e.createShare(t, p, m, t0, cm)
	asRequester := e.createShare(t, m, p, t0, cp)
	e.createShare(t, q, p, t0, cp) // 무관한 관계
	at := t0.Add(time.Hour)

	e.mustTx(t, func(ctx context.Context) error {
		locked, err := e.shares.LockActiveOfMember(ctx, m)
		if err != nil || len(locked) != 2 {
			t.Fatalf("LockActiveOfMember = %v, %v, 기대 2건", locked, err)
		}
		if n, err := e.shares.DeleteScopesOfMember(ctx, m); err != nil || n != 2 {
			t.Errorf("DeleteScopesOfMember = %d, %v, 기대 2", n, err)
		}
		revoked, err := e.shares.RevokeActiveOfMember(ctx, m, at)
		if err != nil || len(revoked) != 2 {
			t.Fatalf("RevokeActiveOfMember = %v, %v", revoked, err)
		}
		ids := []uuid.UUID{revoked[0].ID, revoked[1].ID}
		if !slices.Contains(ids, asSharer.ID) || !slices.Contains(ids, asRequester.ID) {
			t.Errorf("철회된 관계 = %v, 기대 [%v %v]", ids, asSharer.ID, asRequester.ID)
		}
		for _, r := range revoked {
			if r.RevokeReason == nil || *r.RevokeReason != domain.RevokeMemberWithdrawn {
				t.Errorf("철회 사유 = %v, 기대 MEMBER_WITHDRAWN", r.RevokeReason)
			}
		}
		return nil
	})
}

// ---------------------------------------------------------------------
// 잠금(Q-186, 데이터 모델 9.1절). 다른 연결의 NOWAIT은 이미 잠긴 행에서 55P03으로 실패한다.
// ---------------------------------------------------------------------

// nowaitFails는 별도 연결에서 sql(FOR UPDATE NOWAIT)을 실행해 잠금 충돌(55P03)인지 돌려준다. 다른 오류는 시험 실패다.
func nowaitFails(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) bool {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, sql, args...)
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
		return true
	}
	t.Fatalf("NOWAIT 쿼리 오류가 잠금 충돌이 아니다: %v", err)
	return false
}

func TestRepositories_Q186_LockMethodsHoldRowLocksUntilCommit(t *testing.T) {
	e := newRepoEnv(t)
	req, sharer := insertMember(t, e.pool, "alice01"), insertMember(t, e.pool, "bobby01")
	c1 := insertCategory(t, e.pool, sharer, "업무")
	r := e.createRequest(t, req, sharer, t0)
	s := e.createShare(t, req, sharer, t0, c1)

	const lockRequest = `SELECT 1 FROM share_requests WHERE id = $1 FOR UPDATE NOWAIT`
	const lockShare = `SELECT 1 FROM shares WHERE id = $1 FOR UPDATE NOWAIT`

	checks := []struct {
		name       string
		hold       func(ctx context.Context) error
		sql        string
		id         uuid.UUID
		wantLocked bool
	}{
		{"LockReceivedForUpdate", func(ctx context.Context) error { _, err := e.reqs.LockReceivedForUpdate(ctx, sharer, r.ID); return err }, lockRequest, r.ID, true},
		{"LockActiveOfPair", func(ctx context.Context) error { _, err := e.shares.LockActiveOfPair(ctx, req, sharer); return err }, lockShare, s.ID, true},
		{"LockAsSharer", func(ctx context.Context) error { _, err := e.shares.LockAsSharer(ctx, sharer, s.ID); return err }, lockShare, s.ID, true},
		{"LockAsRequester", func(ctx context.Context) error { _, err := e.shares.LockAsRequester(ctx, req, s.ID); return err }, lockShare, s.ID, true},
		{"LockActiveByScopeCategory", func(ctx context.Context) error {
			_, err := e.shares.LockActiveByScopeCategory(ctx, sharer, c1)
			return err
		}, lockShare, s.ID, true},
		{"LockActiveOfMember", func(ctx context.Context) error { _, err := e.shares.LockActiveOfMember(ctx, req); return err }, lockShare, s.ID, true},
		{"읽기만 하는 ReceivedByID는 잠그지 않는다", func(ctx context.Context) error { _, err := e.reqs.ReceivedByID(ctx, sharer, r.ID); return err }, lockRequest, r.ID, false},
		{"읽기만 하는 ActiveByRequester는 잠그지 않는다", func(ctx context.Context) error { _, err := e.shares.ActiveByRequester(ctx, req); return err }, lockShare, s.ID, false},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			e.mustTx(t, func(ctx context.Context) error {
				if err := c.hold(ctx); err != nil {
					return err
				}
				if got := nowaitFails(t, e.pool, c.sql, c.id); got != c.wantLocked {
					t.Errorf("다른 연결의 NOWAIT 실패 = %v, 기대 %v", got, c.wantLocked)
				}
				return nil
			})
			// 커밋 뒤에는 잠금이 풀린다.
			if nowaitFails(t, e.pool, c.sql, c.id) {
				t.Error("커밋 뒤에도 잠겨 있다")
			}
		})
	}
}

func TestRepositories_DEP05_RejectCallsOutsideTransaction(t *testing.T) {
	e := newRepoEnv(t)
	ctx := context.Background()
	if _, err := e.reqs.SentByID(ctx, uuid.NewV7(), uuid.NewV7()); !errors.Is(err, db.ErrNoTransaction) {
		t.Errorf("요청 저장소 오류 = %v, 기대 ErrNoTransaction", err)
	}
	if _, err := e.shares.ActiveByRequester(ctx, uuid.NewV7()); !errors.Is(err, db.ErrNoTransaction) {
		t.Errorf("관계 저장소 오류 = %v, 기대 ErrNoTransaction", err)
	}
}

// ---------------------------------------------------------------------
// 제약 매핑 표
// ---------------------------------------------------------------------

func TestConstraintErrors_Q239_NamesExistInMigratedSchemaAndRegisterWithoutDuplicates(t *testing.T) {
	e := newRepoEnv(t)
	table := sharingpg.ConstraintErrors()
	want := []string{
		"uq_share_requests_pending_pair", "uq_shares_active_pair", "fk_share_scope_categories_category",
		"fk_share_requests_requester", "ck_share_requests_not_self", "ck_shares_not_self",
	}
	for _, name := range want {
		if table[name] == nil {
			t.Errorf("매핑 표에 %s가 없다", name)
		}
	}
	if len(table) != len(want) {
		t.Errorf("매핑 표 항목 %d개, 기대 %d개(새 항목은 이 시험에 이유와 함께 추가한다)", len(table), len(want))
	}
	// 제약 이름 오타를 잡는다: 제약 또는 인덱스로 실제 존재해야 한다.
	rows, err := e.pool.Query(context.Background(), `
SELECT conname FROM pg_constraint
UNION ALL SELECT indexname FROM pg_indexes WHERE schemaname = current_schema()`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	exists := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		exists[n] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for name := range table {
		if !exists[name] {
			t.Errorf("제약 %s가 마이그레이션 스키마에 없다", name)
		}
	}
}

// ---------------------------------------------------------------------
// 오류 경로: 트랜잭션 밖 호출(DEP-05)과 DB 오류 전달
// ---------------------------------------------------------------------

// repoCalls는 저장소의 모든 포트 메서드를 같은 모양으로 부르는 호출 목록이다.
func repoCalls(e *repoEnv) map[string]func(ctx context.Context) error {
	id, id2, now := uuid.NewV7(), uuid.NewV7(), t0
	scope, _ := domain.NewShareScope([]uuid.UUID{id2})
	revoked := domain.RevokeSharerCanceled
	return map[string]func(ctx context.Context) error{
		"ExpireOverdueOfPair": func(ctx context.Context) error { _, err := e.reqs.ExpireOverdueOfPair(ctx, id, id2, now); return err },
		"Create": func(ctx context.Context) error {
			_, err := e.reqs.Create(ctx, domain.ShareRequest{ID: id, RequesterID: id, SharerID: id2, RequestedAt: now})
			return err
		},
		"SentByID":              func(ctx context.Context) error { _, err := e.reqs.SentByID(ctx, id, id2); return err },
		"ReceivedByID":          func(ctx context.Context) error { _, err := e.reqs.ReceivedByID(ctx, id, id2); return err },
		"LockReceivedForUpdate": func(ctx context.Context) error { _, err := e.reqs.LockReceivedForUpdate(ctx, id, id2); return err },
		"MarkApproved":          func(ctx context.Context) error { return e.reqs.MarkApproved(ctx, id, id2, now) },
		"MarkRejected":          func(ctx context.Context) error { return e.reqs.MarkRejected(ctx, id, id2, now) },
		"Cancel":                func(ctx context.Context) error { _, err := e.reqs.Cancel(ctx, id, id2, now); return err },
		"Expire":                func(ctx context.Context) error { _, err := e.reqs.Expire(ctx, id, now); return err },
		"ExpireOverdue":         func(ctx context.Context) error { _, err := e.reqs.ExpireOverdue(ctx, now); return err },
		"ListSent":              func(ctx context.Context) error { _, err := e.reqs.ListSent(ctx, id, nil, now); return err },
		"ListReceivedPending":   func(ctx context.Context) error { _, err := e.reqs.ListReceivedPending(ctx, id, nil, now); return err },
		"CountReceivedPending":  func(ctx context.Context) error { _, err := e.reqs.CountReceivedPending(ctx, id, now); return err },
		"CancelPendingOfMember": func(ctx context.Context) error { _, err := e.reqs.CancelPendingOfMember(ctx, id, now); return err },
		"EraseSentMessages":     func(ctx context.Context) error { _, err := e.reqs.EraseSentMessages(ctx, id); return err },
		"Shares.Create": func(ctx context.Context) error {
			return e.shares.Create(ctx, domain.Share{ID: id, RequesterID: id, SharerID: id2, Scope: scope, StartedAt: now})
		},
		"LockActiveOfPair": func(ctx context.Context) error { _, err := e.shares.LockActiveOfPair(ctx, id, id2); return err },
		"LockAsSharer":     func(ctx context.Context) error { _, err := e.shares.LockAsSharer(ctx, id, id2); return err },
		"LockAsRequester":  func(ctx context.Context) error { _, err := e.shares.LockAsRequester(ctx, id, id2); return err },
		"ReplaceScope": func(ctx context.Context) error {
			return e.shares.ReplaceScope(ctx, domain.Share{ID: id, SharerID: id2, Scope: scope, UpdatedAt: now})
		},
		"Revoke": func(ctx context.Context) error {
			return e.shares.Revoke(ctx, domain.Share{ID: id, Status: domain.ShareRevoked, RevokedAt: &now, RevokeReason: &revoked})
		},
		"ActiveByRequester":       func(ctx context.Context) error { _, err := e.shares.ActiveByRequester(ctx, id); return err },
		"ActiveBySharer":          func(ctx context.Context) error { _, err := e.shares.ActiveBySharer(ctx, id); return err },
		"RevokedByRequester":      func(ctx context.Context) error { _, err := e.shares.RevokedByRequester(ctx, id); return err },
		"ActiveScopesOfRequester": func(ctx context.Context) error { _, err := e.shares.ActiveScopesOfRequester(ctx, id); return err },
		"LockActiveByScopeCategory": func(ctx context.Context) error {
			_, err := e.shares.LockActiveByScopeCategory(ctx, id, id2)
			return err
		},
		"RemoveCategoryFromScopes": func(ctx context.Context) error { _, err := e.shares.RemoveCategoryFromScopes(ctx, id, id2); return err },
		"RevokeWithEmptyScope": func(ctx context.Context) error {
			_, err := e.shares.RevokeWithEmptyScope(ctx, []uuid.UUID{id}, now)
			return err
		},
		"LockActiveOfMember":   func(ctx context.Context) error { _, err := e.shares.LockActiveOfMember(ctx, id); return err },
		"DeleteScopesOfMember": func(ctx context.Context) error { _, err := e.shares.DeleteScopesOfMember(ctx, id); return err },
		"RevokeActiveOfMember": func(ctx context.Context) error { _, err := e.shares.RevokeActiveOfMember(ctx, id, now); return err },
	}
}

func TestRepositories_DEP05_EveryMethodRejectsCallsOutsideTransaction(t *testing.T) {
	e := newRepoEnv(t)
	for name, call := range repoCalls(e) {
		if err := call(context.Background()); !errors.Is(err, db.ErrNoTransaction) {
			t.Errorf("%s 트랜잭션 밖 오류 = %v, 기대 ErrNoTransaction", name, err)
		}
	}
}

func TestRepositories_DatabaseErrorsSurfaceFromEveryMethod(t *testing.T) {
	e := newRepoEnv(t)
	abort := errors.New("롤백용")
	// 트랜잭션을 깨뜨린 뒤(25P02) 부르면 쿼리가 모두 DB 오류로 실패한다. 행 없음(ErrNotFound)이나 성공으로 숨기지 않는다.
	for name, call := range repoCalls(e) {
		err := e.inTx(t, func(ctx context.Context) error {
			dbtx, err := e.tx.DB(ctx)
			if err != nil {
				return err
			}
			if _, err := dbtx.Exec(ctx, `SELECT * FROM no_such_table`); err == nil {
				t.Fatal("깨뜨리기 쿼리가 성공했다")
			}
			if err := call(ctx); err == nil || errors.Is(err, app.ErrNotFound) || errors.Is(err, app.ErrNotChanged) {
				t.Errorf("%s: 깨진 트랜잭션에서 오류 = %v, 기대 DB 오류", name, err)
			}
			return abort
		})
		if !errors.Is(err, abort) {
			t.Errorf("%s: 트랜잭션 결과 = %v", name, err)
		}
	}
}
