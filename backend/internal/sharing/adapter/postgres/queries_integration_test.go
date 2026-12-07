//go:build integration

// 공유 sqlc 쿼리 통합 시험(DB-09, TEST-03, TEST-04).
// 기대 동작은 데이터 모델(docs/6-erd.md) 3.10~3.12절·4.1~4.4절·6.2~6.4절·8.4절·9.1~9.2절,
// API 설계 2.5절(커서)·EP-61~EP-72, 도메인 BR-07·BR-16·BR-30~BR-47, PRD AC-51~AC-65(특히 AC-62 기한 경계),
// Q-183·Q-186·Q-188에서 옮겼다.
// 회원·카테고리 행은 다른 컨텍스트 패키지를 들이지 않고(DEP-04) pool.Exec로 직접 넣는다.
// 모든 업무 시각은 고정 UTC 리터럴을 $now로 넘긴다(Q-185, PR-07).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/sharing/...
package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tcalendar/backend/internal/sharing/adapter/postgres/sqlc"
	"tcalendar/backend/internal/testkit"
)

// t0은 AC-62의 요청 시각(2027-03-01 09:00:00 UTC)이고 deadline은 그 기한(+168시간, BR-35)이다.
var (
	t0       = time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	deadline = time.Date(2027, 3, 8, 9, 0, 0, 0, time.UTC)
)

const (
	testPwdHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNo"
	testMessage = "일정 공유 부탁합니다"
)

// ---------------------------------------------------------------------
// 도우미
// ---------------------------------------------------------------------

func setup(t *testing.T) (*pgxpool.Pool, *sqlc.Queries) {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 Up 실패: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	return pool, sqlc.New(pool)
}

// insertMember는 활성 회원 행을 SQL로 직접 넣는다(DEP-04).
func insertMember(t *testing.T, pool *pgxpool.Pool, loginID string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	_, err := pool.Exec(context.Background(), `
INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone,
                     registered_at, activated_at, updated_at)
VALUES ($1, $2, 'ACTIVE', $3, $4, $5, 'Asia/Seoul', $6, $6, $6)`,
		id, loginID, loginID+"@example.com", "시험 "+loginID, testPwdHash, t0)
	if err != nil {
		t.Fatalf("회원 %s 삽입 실패: %v", loginID, err)
	}
	return id
}

// insertMembers는 활성 회원 n명을 넣고 ID를 돌려준다(로그인 식별자 prefix0000…).
func insertMembers(t *testing.T, pool *pgxpool.Pool, prefix string, n int) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, n)
	for i := range n {
		ids[i] = insertMember(t, pool, fmt.Sprintf("%s%04d", prefix, i))
	}
	return ids
}

// insertCategory는 owner의 일반 카테고리를 넣는다(일정 컨텍스트 패키지를 쓰지 않음, DEP-04).
func insertCategory(t *testing.T, pool *pgxpool.Pool, owner uuid.UUID, name string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	_, err := pool.Exec(context.Background(), `
INSERT INTO categories (id, owner_id, name, is_default, created_at, updated_at)
VALUES ($1, $2, $3, false, $4, $4)`, id, owner, name, t0)
	if err != nil {
		t.Fatalf("카테고리 %s 삽입 실패: %v", name, err)
	}
	return id
}

// insertShareRequest는 공유 요청 행을 직접 넣는다(목록 시험의 대량·과거 데이터용, 3.10절 CHECK를 만족하는 값).
// PENDING은 처리 시각 NULL, EXPIRED는 처리 시각 = 기한, 그 밖의 상태는 요청 1분 뒤 처리.
func insertShareRequest(t *testing.T, pool *pgxpool.Pool, id, requester, sharer uuid.UUID, status string, requestedAt time.Time) {
	t.Helper()
	expires := requestedAt.Add(168 * time.Hour)
	var processed pgtype.Timestamptz
	switch status {
	case "PENDING":
	case "EXPIRED":
		processed = tstz(expires)
	default:
		processed = tstz(requestedAt.Add(time.Minute))
	}
	_, err := pool.Exec(context.Background(), `
INSERT INTO share_requests (id, requester_id, sharer_id, message, status, requested_at, expires_at, processed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, id, requester, sharer, testMessage, status, requestedAt, expires, processed)
	if err != nil {
		t.Fatalf("공유 요청 삽입 실패(%s): %v", status, err)
	}
}

func tstz(tm time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: tm, Valid: true} }
func pgUUID(id uuid.UUID) pgtype.UUID      { return pgtype.UUID{Bytes: id, Valid: true} }

func cmpUUID(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) }

// sortedIDs는 n개의 UUIDv7을 바이트 오름차순(PostgreSQL uuid 비교 순서)으로 돌려준다.
func sortedIDs(n int) []uuid.UUID {
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = uuid.NewV7()
	}
	slices.SortFunc(ids, cmpUUID)
	return ids
}

func execRows(t *testing.T, label string, want, n int64, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s 오류: %v", label, err)
	}
	if n != want {
		t.Errorf("%s 바뀐 행 = %d, 기대 %d", label, n, want)
	}
}

func requireNoRows(t *testing.T, label string, err error) {
	t.Helper()
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("%s: 기대 pgx.ErrNoRows, 실제 %v", label, err)
	}
}

// requirePgError는 err가 code이고 제약 이름이 constraints 중 하나인지 본다(constraints가 비면 코드만).
func requirePgError(t *testing.T, err error, code string, constraints ...string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("기대 PgError %s%v, 실제 %v", code, constraints, err)
	}
	if pgErr.Code != code || (len(constraints) > 0 && !slices.Contains(constraints, pgErr.ConstraintName)) {
		t.Errorf("PgError = %s(%s), 기대 %s%v", pgErr.Code, pgErr.ConstraintName, code, constraints)
	}
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("행 수 조회 실패(%s): %v", sql, err)
	}
	return n
}

func getRequest(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) sqlc.ShareRequest {
	t.Helper()
	var r sqlc.ShareRequest
	err := pool.QueryRow(context.Background(), `
SELECT id, requester_id, requester_status, sharer_id, message, status, requested_at, expires_at, processed_at
FROM share_requests WHERE id = $1`, id).Scan(&r.ID, &r.RequesterID, &r.RequesterStatus, &r.SharerID,
		&r.Message, &r.Status, &r.RequestedAt, &r.ExpiresAt, &r.ProcessedAt)
	if err != nil {
		t.Fatalf("공유 요청 %v 조회 실패: %v", id, err)
	}
	return r
}

func getShare(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) sqlc.Share {
	t.Helper()
	var s sqlc.Share
	err := pool.QueryRow(context.Background(), `
SELECT id, requester_id, sharer_id, status, started_at, revoked_at, revoke_reason, updated_at
FROM shares WHERE id = $1`, id).Scan(&s.ID, &s.RequesterID, &s.SharerID, &s.Status, &s.StartedAt,
		&s.RevokedAt, &s.RevokeReason, &s.UpdatedAt)
	if err != nil {
		t.Fatalf("공유 관계 %v 조회 실패: %v", id, err)
	}
	return s
}

func requireRequestState(t *testing.T, label string, r sqlc.ShareRequest, status string, processed *time.Time) {
	t.Helper()
	if r.Status != status {
		t.Errorf("%s status = %s, 기대 %s", label, r.Status, status)
	}
	switch {
	case processed == nil && r.ProcessedAt.Valid:
		t.Errorf("%s processed_at = %v, 기대 NULL", label, r.ProcessedAt.Time)
	case processed != nil && (!r.ProcessedAt.Valid || !r.ProcessedAt.Time.Equal(*processed)):
		t.Errorf("%s processed_at = %+v, 기대 %v", label, r.ProcessedAt, *processed)
	}
}

// createRequest는 CreateShareRequest로 대기 요청을 만든다.
func createRequest(t *testing.T, q *sqlc.Queries, requester, sharer uuid.UUID, now time.Time) sqlc.ShareRequest {
	t.Helper()
	r, err := q.CreateShareRequest(context.Background(), sqlc.CreateShareRequestParams{
		ID: uuid.NewV7(), RequesterID: requester, SharerID: sharer, Message: testMessage, Now: now,
	})
	if err != nil {
		t.Fatalf("CreateShareRequest 실패: %v", err)
	}
	return r
}

func createShare(t *testing.T, q *sqlc.Queries, id, requester, sharer uuid.UUID, now time.Time, cats ...uuid.UUID) sqlc.Share {
	t.Helper()
	ctx := context.Background()
	s, err := q.CreateShare(ctx, sqlc.CreateShareParams{ID: id, RequesterID: requester, SharerID: sharer, Now: now})
	if err != nil {
		t.Fatalf("CreateShare 실패: %v", err)
	}
	if len(cats) > 0 {
		n, err := q.InsertShareScopeCategories(ctx, sqlc.InsertShareScopeCategoriesParams{ShareID: id, SharerID: sharer, CategoryIds: cats})
		execRows(t, "InsertShareScopeCategories", int64(len(cats)), n, err)
	}
	return s
}

// inTx는 fn을 트랜잭션에서 실행하고 되돌린다.
func inTx(t *testing.T, pool *pgxpool.Pool, fn func(tx pgx.Tx, q *sqlc.Queries)) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin 실패: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	fn(tx, sqlc.New(tx))
}

// requireLocked는 다른 연결에서 행을 FOR UPDATE NOWAIT로 잠가 보고 이미 잠겨 있는지(55P03) 본다.
func requireLocked(t *testing.T, pool *pgxpool.Pool, table string, id uuid.UUID) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `SELECT 1 FROM `+table+` WHERE id = $1 FOR UPDATE NOWAIT`, id)
	requirePgError(t, err, "55P03")
}

func shareIDs(ss []sqlc.Share) []uuid.UUID {
	ids := make([]uuid.UUID, len(ss))
	for i, s := range ss {
		ids[i] = s.ID
	}
	return ids
}

// ---------------------------------------------------------------------
// 요청 생성과 같은 쌍 대기 요청(UC-14, BR-32, BR-33, BR-35, 데이터 모델 4.1절·9.2절)
// ---------------------------------------------------------------------

func TestShareRequestQueries_CreateDuplicateAndExpireOfPair(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	a := insertMember(t, pool, "jisu_lee")
	b := insertMember(t, pool, "doyun_han")

	r := createRequest(t, q, a, b, t0)
	t.Run("삽입 값: PENDING, 기한 = 요청 + 168시간, 요청자 상태 ACTIVE", func(t *testing.T) {
		if r.Status != "PENDING" || r.RequesterStatus != "ACTIVE" || r.ProcessedAt.Valid ||
			!r.RequestedAt.Equal(t0) || !r.ExpiresAt.Equal(deadline) || r.Message.String != testMessage {
			t.Errorf("CreateShareRequest = %+v", r)
		}
	})

	t.Run("BR-33 같은 방향 쌍 대기 요청 중복은 23505", func(t *testing.T) {
		_, err := q.CreateShareRequest(ctx, sqlc.CreateShareRequestParams{
			ID: uuid.NewV7(), RequesterID: a, SharerID: b, Message: testMessage, Now: t0.Add(time.Hour),
		})
		requirePgError(t, err, "23505", "uq_share_requests_pending_pair")
	})

	t.Run("반대 방향 쌍은 별개", func(t *testing.T) {
		createRequest(t, q, b, a, t0)
	})

	t.Run("BR-32 자기 자신에게 요청은 23514", func(t *testing.T) {
		_, err := q.CreateShareRequest(ctx, sqlc.CreateShareRequestParams{
			ID: uuid.NewV7(), RequesterID: a, SharerID: a, Message: testMessage, Now: t0,
		})
		requirePgError(t, err, "23514", "ck_share_requests_not_self")
	})

	t.Run("BR-31 메시지 201자는 23514", func(t *testing.T) {
		c := insertMember(t, pool, "minho_kim")
		long := string(slices.Repeat([]rune("가"), 201))
		_, err := q.CreateShareRequest(ctx, sqlc.CreateShareRequestParams{
			ID: uuid.NewV7(), RequesterID: c, SharerID: b, Message: long, Now: t0,
		})
		requirePgError(t, err, "23514", "ck_share_requests_message_length")
	})

	t.Run("기한 1초 전에는 같은 쌍 만료 0행이라 새 요청이 여전히 23505", func(t *testing.T) {
		n, err := q.ExpireOverduePendingShareRequestOfPair(ctx, sqlc.ExpireOverduePendingShareRequestOfPairParams{
			RequesterID: a, SharerID: b, Now: deadline.Add(-time.Second),
		})
		execRows(t, "ExpireOverduePendingShareRequestOfPair(기한-1초)", 0, n, err)
		_, err = q.CreateShareRequest(ctx, sqlc.CreateShareRequestParams{
			ID: uuid.NewV7(), RequesterID: a, SharerID: b, Message: testMessage, Now: deadline.Add(-time.Second),
		})
		requirePgError(t, err, "23505", "uq_share_requests_pending_pair")
	})

	t.Run("정확히 기한 시각에 같은 쌍 만료 1행(처리 시각 = 기한) 뒤 새 요청 가능", func(t *testing.T) {
		n, err := q.ExpireOverduePendingShareRequestOfPair(ctx, sqlc.ExpireOverduePendingShareRequestOfPairParams{
			RequesterID: a, SharerID: b, Now: deadline,
		})
		execRows(t, "ExpireOverduePendingShareRequestOfPair(기한)", 1, n, err)
		requireRequestState(t, "만료된 요청", getRequest(t, pool, r.ID), "EXPIRED", &deadline)
		// 반대 방향(b→a) 대기 요청은 건드리지 않는다
		if got := countRows(t, pool, `SELECT count(*) FROM share_requests WHERE requester_id = $1 AND status = 'PENDING'`, b); got != 1 {
			t.Errorf("반대 방향 대기 요청 수 = %d, 기대 1", got)
		}
		r2 := createRequest(t, q, a, b, deadline)
		if !r2.ExpiresAt.Equal(deadline.Add(168 * time.Hour)) {
			t.Errorf("새 요청 기한 = %v", r2.ExpiresAt)
		}
	})

	t.Run("23503 탈퇴한 요청자의 새 요청(요청자 상태 사본 ACTIVE, Q-188)", func(t *testing.T) {
		w := insertMember(t, pool, "gone_user")
		if _, err := pool.Exec(ctx, `UPDATE members SET status = 'WITHDRAWN', email = NULL, display_name = NULL,
password_hash = NULL, time_zone = NULL, registered_at = NULL, activated_at = NULL, withdrawn_at = $2 WHERE id = $1`, w, t0); err != nil {
			t.Fatalf("탈퇴 처리 실패: %v", err)
		}
		_, err := q.CreateShareRequest(ctx, sqlc.CreateShareRequestParams{
			ID: uuid.NewV7(), RequesterID: w, SharerID: b, Message: testMessage, Now: t0,
		})
		requirePgError(t, err, "23503", "fk_share_requests_requester")
	})
}

// ---------------------------------------------------------------------
// 승인·거절·취소·만료 조건부 갱신과 AC-62 경계(BR-34~BR-36, 데이터 모델 6.2절)
// ---------------------------------------------------------------------

func TestShareRequestQueries_AC62_ConditionalUpdatesBoundary(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	a := insertMember(t, pool, "jisu_lee")
	b := insertMember(t, pool, "doyun_han")
	other := insertMember(t, pool, "minho_kim")

	type op struct {
		name   string
		status string
		// run은 actor(공유자 또는 요청자 자리)로 처리하고 바뀐 행 수를 돌려준다.
		run func(id, actor uuid.UUID, now time.Time) (int64, error)
		// actor는 정상 처리 주체다(승인·거절은 공유자, 취소는 요청자, BR-34).
		actor uuid.UUID
	}
	ops := []op{
		{name: "승인", status: "APPROVED", actor: b, run: func(id, actor uuid.UUID, now time.Time) (int64, error) {
			return q.MarkShareRequestApproved(ctx, sqlc.MarkShareRequestApprovedParams{Now: now, ID: id, SharerID: actor})
		}},
		{name: "거절", status: "REJECTED", actor: b, run: func(id, actor uuid.UUID, now time.Time) (int64, error) {
			return q.MarkShareRequestRejected(ctx, sqlc.MarkShareRequestRejectedParams{Now: now, ID: id, SharerID: actor})
		}},
		{name: "취소", status: "CANCELED", actor: a, run: func(id, actor uuid.UUID, now time.Time) (int64, error) {
			_, err := q.CancelShareRequest(ctx, sqlc.CancelShareRequestParams{Now: now, ID: id, RequesterID: actor})
			if errors.Is(err, pgx.ErrNoRows) {
				return 0, nil
			}
			return 1, err
		}},
	}

	for _, o := range ops {
		t.Run(o.name, func(t *testing.T) {
			// 쌍당 대기 요청 1건이므로 앞 단계 요청은 처리 뒤 새로 만든다.
			r := createRequest(t, q, a, b, t0)

			n, err := o.run(r.ID, o.actor, deadline)
			execRows(t, "AC-62 정확히 기한 시각", 0, n, err)
			n, err = o.run(r.ID, o.actor, deadline.Add(time.Second))
			execRows(t, "AC-62 기한 1초 뒤", 0, n, err)
			n, err = o.run(r.ID, other, deadline.Add(-time.Second))
			execRows(t, "Q-94 처리 주체가 아닌 회원", 0, n, err)
			requireRequestState(t, "거부된 뒤", getRequest(t, pool, r.ID), "PENDING", nil)

			justBefore := deadline.Add(-time.Second)
			n, err = o.run(r.ID, o.actor, justBefore)
			execRows(t, "AC-62 기한 1초 전", 1, n, err)
			requireRequestState(t, "처리된 요청", getRequest(t, pool, r.ID), o.status, &justBefore)

			for _, o2 := range ops {
				n, err := o2.run(r.ID, o2.actor, justBefore)
				execRows(t, "BR-36 이미 "+o.name+"된 요청을 "+o2.name, 0, n, err)
			}
			requireRequestState(t, "다시 처리 뒤", getRequest(t, pool, r.ID), o.status, &justBefore)
		})
	}

	t.Run("CancelShareRequest는 갱신한 행을 돌려준다(EP-67 응답)", func(t *testing.T) {
		r := createRequest(t, q, a, b, t0)
		got, err := q.CancelShareRequest(ctx, sqlc.CancelShareRequestParams{Now: t0.Add(time.Hour), ID: r.ID, RequesterID: a})
		if err != nil || got.ID != r.ID || got.Status != "CANCELED" || !got.ProcessedAt.Time.Equal(t0.Add(time.Hour)) {
			t.Errorf("CancelShareRequest = %+v, %v", got, err)
		}
		_, err = q.CancelShareRequest(ctx, sqlc.CancelShareRequestParams{Now: t0.Add(time.Hour), ID: r.ID, RequesterID: a})
		requireNoRows(t, "이미 취소된 요청 취소", err)
	})

	t.Run("ExpireShareRequest: 기한 1초 전 0행, 정확히 기한 1행(처리 시각 = 기한), 그 뒤 승인 0행", func(t *testing.T) {
		r := createRequest(t, q, a, b, t0)
		n, err := q.ExpireShareRequest(ctx, sqlc.ExpireShareRequestParams{ID: r.ID, Now: deadline.Add(-time.Second)})
		execRows(t, "ExpireShareRequest(기한-1초)", 0, n, err)
		n, err = q.ExpireShareRequest(ctx, sqlc.ExpireShareRequestParams{ID: r.ID, Now: deadline})
		execRows(t, "ExpireShareRequest(기한)", 1, n, err)
		requireRequestState(t, "만료", getRequest(t, pool, r.ID), "EXPIRED", &deadline)
		n, err = q.MarkShareRequestApproved(ctx, sqlc.MarkShareRequestApprovedParams{Now: deadline.Add(-time.Second), ID: r.ID, SharerID: b})
		execRows(t, "만료된 요청 승인", 0, n, err)
	})

	t.Run("Get·Lock 단건 조회는 당사자 조건(Q-94)", func(t *testing.T) {
		r := createRequest(t, q, a, b, t0)
		if got, err := q.GetSentShareRequest(ctx, sqlc.GetSentShareRequestParams{ID: r.ID, RequesterID: a}); err != nil || got.ID != r.ID {
			t.Errorf("GetSentShareRequest = %+v, %v", got, err)
		}
		_, err := q.GetSentShareRequest(ctx, sqlc.GetSentShareRequestParams{ID: r.ID, RequesterID: b})
		requireNoRows(t, "공유자가 GetSentShareRequest", err)
		if got, err := q.GetReceivedShareRequest(ctx, sqlc.GetReceivedShareRequestParams{ID: r.ID, SharerID: b}); err != nil || got.ID != r.ID {
			t.Errorf("GetReceivedShareRequest = %+v, %v", got, err)
		}
		_, err = q.GetReceivedShareRequest(ctx, sqlc.GetReceivedShareRequestParams{ID: r.ID, SharerID: a})
		requireNoRows(t, "요청자가 GetReceivedShareRequest", err)

		inTx(t, pool, func(_ pgx.Tx, tq *sqlc.Queries) {
			_, err := tq.LockReceivedShareRequestForUpdate(ctx, sqlc.LockReceivedShareRequestForUpdateParams{ID: r.ID, SharerID: a})
			requireNoRows(t, "요청자가 LockReceivedShareRequestForUpdate", err)
			got, err := tq.LockReceivedShareRequestForUpdate(ctx, sqlc.LockReceivedShareRequestForUpdateParams{ID: r.ID, SharerID: b})
			if err != nil || got.ID != r.ID {
				t.Fatalf("LockReceivedShareRequestForUpdate = %+v, %v", got, err)
			}
			requireLocked(t, pool, "share_requests", r.ID)
		})
	})
}

// ---------------------------------------------------------------------
// 일괄 만료(UC-18, BR-35, Q-134, 데이터 모델 6.3절)
// ---------------------------------------------------------------------

func TestShareRequestQueries_ExpireOverduePendingBoundary(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	sharer := insertMember(t, pool, "doyun_han")
	reqs := insertMembers(t, pool, "req_", 4)
	now := deadline // 기준 작업 시각

	ids := sortedIDs(4)
	// 기한 = now-1초(만료), now(만료, 경계), now+1초(남음), 이미 취소됨(그대로)
	insertShareRequest(t, pool, ids[0], reqs[0], sharer, "PENDING", t0.Add(-time.Second))
	insertShareRequest(t, pool, ids[1], reqs[1], sharer, "PENDING", t0)
	insertShareRequest(t, pool, ids[2], reqs[2], sharer, "PENDING", t0.Add(time.Second))
	insertShareRequest(t, pool, ids[3], reqs[3], sharer, "CANCELED", t0.Add(-time.Hour))

	n, err := q.ExpireOverduePendingShareRequests(ctx, now)
	execRows(t, "ExpireOverduePendingShareRequests", 2, n, err)
	e0, e1 := now.Add(-time.Second), now
	requireRequestState(t, "기한 1초 지남", getRequest(t, pool, ids[0]), "EXPIRED", &e0)
	requireRequestState(t, "정확히 기한", getRequest(t, pool, ids[1]), "EXPIRED", &e1)
	requireRequestState(t, "기한 1초 전", getRequest(t, pool, ids[2]), "PENDING", nil)
	canceled := t0.Add(-time.Hour + time.Minute)
	requireRequestState(t, "이미 취소", getRequest(t, pool, ids[3]), "CANCELED", &canceled)

	n, err = q.ExpireOverduePendingShareRequests(ctx, now)
	execRows(t, "다시 실행(멱등)", 0, n, err)

	// 작업이 늦게 돌아도 처리 시각은 기한(Q-134)
	n, err = q.ExpireOverduePendingShareRequests(ctx, now.Add(24*time.Hour))
	execRows(t, "늦은 실행", 1, n, err)
	e2 := now.Add(time.Second)
	requireRequestState(t, "늦게 만료", getRequest(t, pool, ids[2]), "EXPIRED", &e2)
}

// ---------------------------------------------------------------------
// 보낸 요청·받은 대기 요청 커서 목록과 건수(EP-62~EP-64, API 설계 2.5절, 데이터 모델 8.4절)
// ---------------------------------------------------------------------

const pageSize = 100 // API 설계 2.5절, 쿼리 LIMIT 101

func TestShareRequestQueries_SentListCursor(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	a := insertMember(t, pool, "jisu_lee")
	sharers := insertMembers(t, pool, "sh_", 5)
	stranger := insertMember(t, pool, "minho_kim")
	asOf := deadline.Add(time.Hour)

	// 205건: 요청 시각은 3건씩 같다(동점은 id 내림차순, EP-62). 처리된 요청과 대기 요청을 섞는다.
	type row struct {
		id     uuid.UUID
		at     time.Time
		status string
	}
	var want []row
	for i := range 205 {
		id := uuid.NewV7()
		at := t0.Add(-time.Duration(i/3) * time.Hour)
		status := []string{"APPROVED", "REJECTED", "CANCELED", "EXPIRED"}[i%4]
		insertShareRequest(t, pool, id, a, sharers[i%5], status, at)
		want = append(want, row{id, at, status})
	}
	// 대기 요청 2건: 기한이 asOf 이전(만료로 보임)과 이후(대기로 보임). 쌍당 1건이라 다른 공유자.
	pendExpired, pendLive := uuid.NewV7(), uuid.NewV7()
	other1, other2 := insertMember(t, pool, "pend_one"), insertMember(t, pool, "pend_two")
	insertShareRequest(t, pool, pendExpired, a, other1, "PENDING", asOf.Add(-168*time.Hour)) // 기한 = asOf(경계)
	insertShareRequest(t, pool, pendLive, a, other2, "PENDING", asOf.Add(-168*time.Hour+time.Second))
	want = append(want, row{pendExpired, asOf.Add(-168 * time.Hour), "EXPIRED"},
		row{pendLive, asOf.Add(-168*time.Hour + time.Second), "PENDING"})
	// 다른 요청자의 요청은 나오지 않는다
	insertShareRequest(t, pool, uuid.NewV7(), stranger, sharers[0], "REJECTED", t0)

	slices.SortFunc(want, func(x, y row) int {
		if c := y.at.Compare(x.at); c != 0 {
			return c
		}
		return cmpUUID(y.id, x.id)
	})

	var got []sqlc.ListSentShareRequestsRow
	var cursorID pgtype.UUID
	var cursorAt pgtype.Timestamptz
	pages := 0
	for {
		page, err := q.ListSentShareRequests(ctx, sqlc.ListSentShareRequestsParams{
			Now: asOf, RequesterID: a, CursorID: cursorID, CursorRequestedAt: cursorAt,
		})
		if err != nil {
			t.Fatalf("ListSentShareRequests 실패: %v", err)
		}
		pages++
		if len(page) > pageSize+1 {
			t.Fatalf("페이지 크기 %d > 101", len(page))
		}
		more := len(page) == pageSize+1
		if more {
			page = page[:pageSize]
		}
		got = append(got, page...)
		if !more {
			break
		}
		last := page[len(page)-1]
		cursorID, cursorAt = pgUUID(last.ID), tstz(last.RequestedAt)
		if pages > 10 {
			t.Fatal("페이지가 끝나지 않는다")
		}
	}
	if pages != 3 {
		t.Errorf("페이지 수 = %d, 기대 3(207건)", pages)
	}
	if len(got) != len(want) {
		t.Fatalf("이어 붙인 건수 = %d, 기대 %d", len(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i].id {
			t.Fatalf("%d번째 id 불일치(정렬 requested_at DESC, id DESC): got %v(%v), want %v(%v)",
				i, got[i].ID, got[i].RequestedAt, want[i].id, want[i].at)
		}
		if got[i].DisplayStatus != want[i].status {
			t.Errorf("%v display_status = %s, 기대 %s", got[i].ID, got[i].DisplayStatus, want[i].status)
		}
	}
	// 저장 상태는 그대로 PENDING(Q-90: 보이는 값만 EXPIRED)
	if s := getRequest(t, pool, pendExpired).Status; s != "PENDING" {
		t.Errorf("목록 조회가 저장 상태를 바꿨다: %s", s)
	}
}

func TestShareRequestQueries_ReceivedPendingListCursorAndCount(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	b := insertMember(t, pool, "doyun_han")
	otherSharer := insertMember(t, pool, "minho_kim")
	reqs := insertMembers(t, pool, "rq_", 215)
	asOf := t0.Add(48 * time.Hour)

	type row struct {
		id      uuid.UUID
		expires time.Time
	}
	var want []row
	// 205건 대기(기한 전): 요청 시각이 3건씩 같다(동점은 id 오름차순).
	for i := range 205 {
		id := uuid.NewV7()
		at := t0.Add(time.Duration(i/3) * time.Minute)
		insertShareRequest(t, pool, id, reqs[i], b, "PENDING", at)
		want = append(want, row{id, at.Add(168 * time.Hour)})
	}
	// 제외: 기한 정확히 asOf(만료로 판정, Q-90), 기한 지남, 처리됨, 다른 공유자 앞
	insertShareRequest(t, pool, uuid.NewV7(), reqs[205], b, "PENDING", asOf.Add(-168*time.Hour))
	insertShareRequest(t, pool, uuid.NewV7(), reqs[206], b, "PENDING", asOf.Add(-169*time.Hour))
	insertShareRequest(t, pool, uuid.NewV7(), reqs[207], b, "APPROVED", t0)
	insertShareRequest(t, pool, uuid.NewV7(), reqs[208], b, "EXPIRED", t0.Add(-200*time.Hour))
	insertShareRequest(t, pool, uuid.NewV7(), reqs[209], otherSharer, "PENDING", t0)
	// 포함 경계: 기한 asOf+1초
	edge := uuid.NewV7()
	insertShareRequest(t, pool, edge, reqs[210], b, "PENDING", asOf.Add(-168*time.Hour+time.Second))
	want = append(want, row{edge, asOf.Add(time.Second)})

	slices.SortFunc(want, func(x, y row) int {
		if c := x.expires.Compare(y.expires); c != 0 {
			return c
		}
		return cmpUUID(x.id, y.id)
	})

	t.Run("EP-64 건수는 기한 전 대기 요청만(데이터 모델 8.4절, Q-151)", func(t *testing.T) {
		n, err := q.CountReceivedPendingShareRequests(ctx, sqlc.CountReceivedPendingShareRequestsParams{SharerID: b, Now: asOf})
		if err != nil || n != int64(len(want)) {
			t.Errorf("CountReceivedPendingShareRequests = %d, %v, 기대 %d", n, err, len(want))
		}
		n, err = q.CountReceivedPendingShareRequests(ctx, sqlc.CountReceivedPendingShareRequestsParams{SharerID: b, Now: asOf.Add(time.Second)})
		if err != nil || n != int64(len(want)-1) {
			t.Errorf("1초 뒤 건수 = %d, %v, 기대 %d(경계 요청 만료)", n, err, len(want)-1)
		}
	})

	t.Run("EP-63 커서 이어 붙이기: 기한(=요청 시각) 오름차순, 동점 id 오름차순, 중복·누락 없음", func(t *testing.T) {
		var got []sqlc.ShareRequest
		var cursorID pgtype.UUID
		var cursorAt pgtype.Timestamptz
		pages := 0
		for {
			page, err := q.ListReceivedPendingShareRequests(ctx, sqlc.ListReceivedPendingShareRequestsParams{
				SharerID: b, Now: asOf, CursorID: cursorID, CursorExpiresAt: cursorAt,
			})
			if err != nil {
				t.Fatalf("ListReceivedPendingShareRequests 실패: %v", err)
			}
			pages++
			more := len(page) == pageSize+1
			if more {
				page = page[:pageSize]
			}
			got = append(got, page...)
			if !more {
				break
			}
			last := page[len(page)-1]
			cursorID, cursorAt = pgUUID(last.ID), tstz(last.ExpiresAt)
			if pages > 10 {
				t.Fatal("페이지가 끝나지 않는다")
			}
		}
		if pages != 3 {
			t.Errorf("페이지 수 = %d, 기대 3(206건)", pages)
		}
		if len(got) != len(want) {
			t.Fatalf("이어 붙인 건수 = %d, 기대 %d", len(got), len(want))
		}
		for i := range want {
			if got[i].ID != want[i].id {
				t.Fatalf("%d번째 id 불일치: got %v(%v), want %v(%v)", i, got[i].ID, got[i].ExpiresAt, want[i].id, want[i].expires)
			}
			if got[i].Status != "PENDING" || !got[i].Message.Valid {
				t.Errorf("%v: 대기·메시지 있음 기대, %+v", got[i].ID, got[i])
			}
		}
	})
}

// ---------------------------------------------------------------------
// 공유 관계·범위(UC-16, UC-19, UC-20, BR-37, BR-42~BR-46, 데이터 모델 6.2절)
// ---------------------------------------------------------------------

func TestShareQueries_CreateLockScopeRevoke(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	a := insertMember(t, pool, "jisu_lee")  // 요청자
	b := insertMember(t, pool, "doyun_han") // 공유자
	c := insertMember(t, pool, "minho_kim")
	c1, c2, c3 := insertCategory(t, pool, b, "디자인"), insertCategory(t, pool, b, "출장"), insertCategory(t, pool, b, "회의")
	catA := insertCategory(t, pool, a, "개인")

	sid := uuid.NewV7()
	s := createShare(t, q, sid, a, b, t0)
	if s.Status != "ACTIVE" || !s.StartedAt.Equal(t0) || !s.UpdatedAt.Equal(t0) || s.RevokedAt.Valid || s.RevokeReason.Valid {
		t.Errorf("CreateShare = %+v", s)
	}

	t.Run("BR-42 같은 쌍 ACTIVE 중복은 23505, 반대 방향은 별개", func(t *testing.T) {
		_, err := q.CreateShare(ctx, sqlc.CreateShareParams{ID: uuid.NewV7(), RequesterID: a, SharerID: b, Now: t0})
		requirePgError(t, err, "23505", "uq_shares_active_pair")
		createShare(t, q, uuid.NewV7(), b, a, t0, catA)
	})

	t.Run("범위 삽입: 중복 ID는 한 번, 남의 카테고리는 23503(BR-37)", func(t *testing.T) {
		n, err := q.InsertShareScopeCategories(ctx, sqlc.InsertShareScopeCategoriesParams{ShareID: sid, SharerID: b, CategoryIds: []uuid.UUID{c2, c1, c1}})
		execRows(t, "InsertShareScopeCategories", 2, n, err)
		_, err = q.InsertShareScopeCategories(ctx, sqlc.InsertShareScopeCategoriesParams{ShareID: sid, SharerID: b, CategoryIds: []uuid.UUID{catA}})
		requirePgError(t, err, "23503", "fk_share_scope_categories_category")
		// 관계의 공유자가 아닌 sharer_id
		_, err = q.InsertShareScopeCategories(ctx, sqlc.InsertShareScopeCategoriesParams{ShareID: sid, SharerID: a, CategoryIds: []uuid.UUID{catA}})
		requirePgError(t, err, "23503", "fk_share_scope_categories_share", "fk_share_scope_categories_category")
		rows, err := q.ListShareScopeCategoriesByShareIDs(ctx, []uuid.UUID{sid})
		if err != nil {
			t.Fatal(err)
		}
		wantCats := []uuid.UUID{c1, c2}
		slices.SortFunc(wantCats, cmpUUID)
		var gotCats []uuid.UUID
		for _, r := range rows {
			gotCats = append(gotCats, r.CategoryID)
		}
		if !slices.Equal(gotCats, wantCats) {
			t.Errorf("범위 = %v, 기대 %v", gotCats, wantCats)
		}
	})

	t.Run("범위 교체: FOR UPDATE → 삭제 → 삽입 → updated_at(BR-43)", func(t *testing.T) {
		replacedAt := t0.Add(time.Hour)
		inTx(t, pool, func(tx pgx.Tx, tq *sqlc.Queries) {
			got, err := tq.LockActiveShareOfPairForUpdate(ctx, sqlc.LockActiveShareOfPairForUpdateParams{RequesterID: a, SharerID: b})
			if err != nil || got.ID != sid {
				t.Fatalf("LockActiveShareOfPairForUpdate = %+v, %v", got, err)
			}
			requireLocked(t, pool, "shares", sid)
			n, err := tq.DeleteShareScopeCategories(ctx, sid)
			execRows(t, "DeleteShareScopeCategories", 2, n, err)
			n, err = tq.InsertShareScopeCategories(ctx, sqlc.InsertShareScopeCategoriesParams{ShareID: sid, SharerID: b, CategoryIds: []uuid.UUID{c3}})
			execRows(t, "InsertShareScopeCategories", 1, n, err)
			n, err = tq.TouchShare(ctx, sqlc.TouchShareParams{Now: replacedAt, ID: sid})
			execRows(t, "TouchShare", 1, n, err)
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		})
		if got := countRows(t, pool, `SELECT count(*) FROM share_scope_categories WHERE share_id = $1 AND category_id = $2`, sid, c3); got != 1 ||
			countRows(t, pool, `SELECT count(*) FROM share_scope_categories WHERE share_id = $1`, sid) != 1 {
			t.Error("범위가 {c3}로 교체되지 않았다")
		}
		if s := getShare(t, pool, sid); !s.UpdatedAt.Equal(replacedAt) {
			t.Errorf("updated_at = %v, 기대 %v", s.UpdatedAt, replacedAt)
		}
	})

	t.Run("당사자 조건 잠금(Q-94)", func(t *testing.T) {
		inTx(t, pool, func(_ pgx.Tx, tq *sqlc.Queries) {
			_, err := tq.LockShareAsSharerForUpdate(ctx, sqlc.LockShareAsSharerForUpdateParams{ID: sid, SharerID: a})
			requireNoRows(t, "요청자가 LockShareAsSharerForUpdate", err)
			_, err = tq.LockShareAsRequesterForUpdate(ctx, sqlc.LockShareAsRequesterForUpdateParams{ID: sid, RequesterID: c})
			requireNoRows(t, "제3자가 LockShareAsRequesterForUpdate", err)
			got, err := tq.LockShareAsRequesterForUpdate(ctx, sqlc.LockShareAsRequesterForUpdateParams{ID: sid, RequesterID: a})
			if err != nil || got.ID != sid {
				t.Fatalf("LockShareAsRequesterForUpdate = %+v, %v", got, err)
			}
			requireLocked(t, pool, "shares", sid)
		})
		inTx(t, pool, func(_ pgx.Tx, tq *sqlc.Queries) {
			got, err := tq.LockShareAsSharerForUpdate(ctx, sqlc.LockShareAsSharerForUpdateParams{ID: sid, SharerID: b})
			if err != nil || got.ID != sid {
				t.Fatalf("LockShareAsSharerForUpdate = %+v, %v", got, err)
			}
			requireLocked(t, pool, "shares", sid)
		})
	})

	t.Run("Q-183 범위가 남은 관계 철회는 23503(범위 먼저 삭제)", func(t *testing.T) {
		_, err := q.RevokeShare(ctx, sqlc.RevokeShareParams{Now: t0.Add(2 * time.Hour), RevokeReason: "SHARER_CANCELED", ID: sid})
		requirePgError(t, err, "23503", "fk_share_scope_categories_share")
		if s := getShare(t, pool, sid); s.Status != "ACTIVE" {
			t.Errorf("실패한 철회 뒤 상태 = %s", s.Status)
		}
	})

	t.Run("철회: 범위 삭제 → RevokeShare 1행, 다시 0행(BR-46)", func(t *testing.T) {
		revokedAt := t0.Add(2 * time.Hour)
		n, err := q.DeleteShareScopeCategories(ctx, sid)
		execRows(t, "DeleteShareScopeCategories", 1, n, err)
		n, err = q.RevokeShare(ctx, sqlc.RevokeShareParams{Now: revokedAt, RevokeReason: "SHARER_CANCELED", ID: sid})
		execRows(t, "RevokeShare", 1, n, err)
		n, err = q.RevokeShare(ctx, sqlc.RevokeShareParams{Now: revokedAt.Add(time.Minute), RevokeReason: "REQUESTER_RELEASED", ID: sid})
		execRows(t, "RevokeShare(이미 철회)", 0, n, err)
		s := getShare(t, pool, sid)
		if s.Status != "REVOKED" || s.RevokeReason.String != "SHARER_CANCELED" || !s.RevokedAt.Time.Equal(revokedAt) || !s.UpdatedAt.Equal(revokedAt) {
			t.Errorf("철회된 관계 = %+v", s)
		}
		_, err = q.LockActiveShareOfPairForUpdate(ctx, sqlc.LockActiveShareOfPairForUpdateParams{RequesterID: a, SharerID: b})
		requireNoRows(t, "철회 뒤 LockActiveShareOfPairForUpdate", err)
		n, err = q.TouchShare(ctx, sqlc.TouchShareParams{Now: revokedAt, ID: sid})
		execRows(t, "철회된 관계 TouchShare", 0, n, err)
		_, err = q.InsertShareScopeCategories(ctx, sqlc.InsertShareScopeCategoriesParams{ShareID: sid, SharerID: b, CategoryIds: []uuid.UUID{c1}})
		requirePgError(t, err, "23503", "fk_share_scope_categories_share")
		// 철회 뒤 같은 쌍 새 관계 가능(BR-42)
		createShare(t, q, uuid.NewV7(), a, b, revokedAt, c1)
	})

	t.Run("revoke_reason 4종(Q-270)과 그 밖의 값 23514", func(t *testing.T) {
		for i, reason := range []string{"SHARER_CANCELED", "REQUESTER_RELEASED", "SCOPE_EMPTIED", "MEMBER_WITHDRAWN"} {
			r := insertMember(t, pool, fmt.Sprintf("reason_%d", i))
			id := uuid.NewV7()
			createShare(t, q, id, r, b, t0)
			n, err := q.RevokeShare(ctx, sqlc.RevokeShareParams{Now: t0.Add(time.Minute), RevokeReason: reason, ID: id})
			execRows(t, "RevokeShare("+reason+")", 1, n, err)
			if s := getShare(t, pool, id); s.RevokeReason.String != reason {
				t.Errorf("revoke_reason = %q, 기대 %q", s.RevokeReason.String, reason)
			}
		}
		id := uuid.NewV7()
		createShare(t, q, id, c, b, t0)
		_, err := q.RevokeShare(ctx, sqlc.RevokeShareParams{Now: t0.Add(time.Minute), RevokeReason: "EXPIRED", ID: id})
		requirePgError(t, err, "23514", "ck_shares_revoke_reason")
		// 철회 시각이 시작보다 앞서면 23514
		_, err = q.RevokeShare(ctx, sqlc.RevokeShareParams{Now: t0.Add(-time.Second), RevokeReason: "SHARER_CANCELED", ID: id})
		requirePgError(t, err, "23514", "ck_shares_revoked_after_start")
	})
}

// TestShareQueries_ActiveScopesAndLists는 보는 회원의 ACTIVE 범위와 관계 목록 정렬을 본다
// (BR-40, BR-41, BR-49, 데이터 모델 8.4절, EP-70).
func TestShareQueries_ActiveScopesAndLists(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	v := insertMember(t, pool, "viewer")
	s1, s2, s3 := insertMember(t, pool, "sharer_one"), insertMember(t, pool, "sharer_two"), insertMember(t, pool, "sharer_three")
	a1, a2 := insertCategory(t, pool, s1, "가"), insertCategory(t, pool, s1, "나")
	b1 := insertCategory(t, pool, s2, "다")
	c1 := insertCategory(t, pool, s3, "라")
	vCat := insertCategory(t, pool, v, "내것")

	sh1 := createShare(t, q, uuid.NewV7(), v, s1, t0, a1, a2)
	sh2 := createShare(t, q, uuid.NewV7(), v, s2, t0.Add(time.Hour), b1)
	sh3 := createShare(t, q, uuid.NewV7(), v, s3, t0.Add(2*time.Hour), c1)
	// sh3 철회
	if n, err := q.DeleteShareScopeCategories(ctx, sh3.ID); err != nil || n != 1 {
		t.Fatalf("범위 삭제 %d, %v", n, err)
	}
	execRowsRevoke := func(id uuid.UUID, at time.Time, reason string) {
		n, err := q.RevokeShare(ctx, sqlc.RevokeShareParams{Now: at, RevokeReason: reason, ID: id})
		execRows(t, "RevokeShare", 1, n, err)
	}
	execRowsRevoke(sh3.ID, t0.Add(3*time.Hour), "SHARER_CANCELED")
	// v가 공유자인 관계(공유받는 범위에 나오면 안 됨)
	giving := createShare(t, q, uuid.NewV7(), s1, v, t0.Add(4*time.Hour), vCat)
	// 두 번째 철회 기록(더 늦음)
	sh4 := createShare(t, q, uuid.NewV7(), v, s3, t0.Add(5*time.Hour))
	execRowsRevoke(sh4.ID, t0.Add(6*time.Hour), "REQUESTER_RELEASED")

	t.Run("ListActiveShareScopesByRequester: 공유자별 카테고리 ID, 철회·공유하는 쪽 제외", func(t *testing.T) {
		rows, err := q.ListActiveShareScopesByRequester(ctx, v)
		if err != nil {
			t.Fatal(err)
		}
		type key struct{ share, sharer, cat uuid.UUID }
		want := []key{{sh1.ID, s1, a1}, {sh1.ID, s1, a2}, {sh2.ID, s2, b1}}
		slices.SortFunc(want, func(x, y key) int {
			if c := cmpUUID(x.sharer, y.sharer); c != 0 {
				return c
			}
			return cmpUUID(x.cat, y.cat)
		})
		var got []key
		for _, r := range rows {
			got = append(got, key{r.ShareID, r.SharerID, r.CategoryID})
		}
		if !slices.Equal(got, want) {
			t.Errorf("ACTIVE 범위 = %v, 기대 %v", got, want)
		}
	})

	t.Run("EP-70 receiving·giving·revoked 정렬", func(t *testing.T) {
		recv, err := q.ListActiveSharesByRequester(ctx, v)
		if err != nil || !slices.Equal(shareIDs(recv), []uuid.UUID{sh2.ID, sh1.ID}) {
			t.Errorf("ListActiveSharesByRequester = %v, %v", shareIDs(recv), err)
		}
		give, err := q.ListActiveSharesBySharer(ctx, v)
		if err != nil || !slices.Equal(shareIDs(give), []uuid.UUID{giving.ID}) {
			t.Errorf("ListActiveSharesBySharer = %v, %v", shareIDs(give), err)
		}
		rev, err := q.ListRevokedSharesByRequester(ctx, v)
		if err != nil || !slices.Equal(shareIDs(rev), []uuid.UUID{sh4.ID, sh3.ID}) {
			t.Errorf("ListRevokedSharesByRequester = %v, %v", shareIDs(rev), err)
		}
		rev, err = q.ListRevokedSharesByRequester(ctx, s3)
		if err != nil || len(rev) != 0 {
			t.Errorf("공유자의 철회 기록 = %v, 기대 빈 목록(Q-89)", shareIDs(rev))
		}
	})
}

// TestShareQueries_CategoryDeletionCascade는 카테고리를 포함한 ACTIVE 관계 조회와 범위 소멸 철회를 본다
// (UC-07, BR-16, BR-47, AC-16, AC-17, 데이터 모델 9.2절 "카테고리 삭제", Q-186 id 순 잠금).
func TestShareQueries_CategoryDeletionCascade(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	b := insertMember(t, pool, "doyun_han")
	reqs := insertMembers(t, pool, "rq_", 4)
	c1, c2 := insertCategory(t, pool, b, "디자인"), insertCategory(t, pool, b, "출장")

	// 생성 순서와 id 순서를 반대로 둬 ORDER BY id를 확인한다.
	ids := sortedIDs(4)
	onlyC1 := createShare(t, q, ids[3], reqs[0], b, t0, c1)
	both := createShare(t, q, ids[1], reqs[1], b, t0, c1, c2)
	onlyC2 := createShare(t, q, ids[2], reqs[2], b, t0, c2)
	revoked := createShare(t, q, ids[0], reqs[3], b, t0)
	if n, err := q.RevokeShare(ctx, sqlc.RevokeShareParams{Now: t0, RevokeReason: "SHARER_CANCELED", ID: revoked.ID}); err != nil || n != 1 {
		t.Fatalf("RevokeShare %d, %v", n, err)
	}

	t.Run("범위 처리 전 카테고리 삭제는 23503(BR-16)", func(t *testing.T) {
		_, err := pool.Exec(ctx, `DELETE FROM categories WHERE id = $1`, c1)
		requirePgError(t, err, "23503", "fk_share_scope_categories_category")
	})

	inTx(t, pool, func(tx pgx.Tx, tq *sqlc.Queries) {
		locked, err := tq.LockActiveSharesByScopeCategoryForUpdate(ctx, sqlc.LockActiveSharesByScopeCategoryForUpdateParams{SharerID: b, CategoryID: c1})
		if err != nil {
			t.Fatal(err)
		}
		if want := []uuid.UUID{both.ID, onlyC1.ID}; !slices.Equal(shareIDs(locked), want) {
			t.Errorf("LockActiveSharesByScopeCategoryForUpdate = %v, 기대 id 오름차순 %v", shareIDs(locked), want)
		}
		for _, s := range locked {
			requireLocked(t, pool, "shares", s.ID)
		}
		n, err := tq.DeleteShareScopeCategoryFromAllShares(ctx, sqlc.DeleteShareScopeCategoryFromAllSharesParams{CategoryID: c1, SharerID: b})
		execRows(t, "DeleteShareScopeCategoryFromAllShares", 2, n, err)
		emptied, err := tq.RevokeSharesWithEmptyScope(ctx, sqlc.RevokeSharesWithEmptyScopeParams{Now: t0.Add(time.Hour), ShareIds: shareIDs(locked)})
		if err != nil {
			t.Fatal(err)
		}
		if len(emptied) != 1 || emptied[0].ID != onlyC1.ID || emptied[0].RevokeReason.String != "SCOPE_EMPTIED" || emptied[0].Status != "REVOKED" {
			t.Errorf("RevokeSharesWithEmptyScope = %+v, 기대 onlyC1만 SCOPE_EMPTIED", emptied)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM categories WHERE id = $1`, c1); err != nil {
			t.Errorf("범위 처리 뒤 카테고리 삭제 실패: %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	})
	if s := getShare(t, pool, both.ID); s.Status != "ACTIVE" {
		t.Errorf("범위가 남은 관계 상태 = %s, 기대 ACTIVE", s.Status)
	}
	if s := getShare(t, pool, onlyC2.ID); s.Status != "ACTIVE" {
		t.Errorf("무관한 관계 상태 = %s", s.Status)
	}
	if s := getShare(t, pool, revoked.ID); s.RevokeReason.String != "SHARER_CANCELED" {
		t.Errorf("이미 철회된 관계가 바뀌었다: %+v", s)
	}
}

// ---------------------------------------------------------------------
// 탈퇴(UC-04, BR-07, Q-183, Q-188, 데이터 모델 6.4절·9.2절)
// ---------------------------------------------------------------------

type withdrawFixture struct {
	m, x, y, z, w                uuid.UUID
	sentLive, sentOverdue, recv  uuid.UUID
	sentDone, recvByOther        uuid.UUID
	shareAsReq, shareAsShr, prev uuid.UUID
	mCat                         uuid.UUID
	now                          time.Time
}

func newWithdrawFixture(t *testing.T, pool *pgxpool.Pool, q *sqlc.Queries) withdrawFixture {
	t.Helper()
	f := withdrawFixture{now: deadline.Add(-time.Hour)}
	f.m = insertMember(t, pool, "leaving")
	f.x, f.y, f.z, f.w = insertMember(t, pool, "xxxx"), insertMember(t, pool, "yyyy"), insertMember(t, pool, "zzzz"), insertMember(t, pool, "wwww")
	f.sentLive, f.sentOverdue, f.recv, f.sentDone, f.recvByOther = uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	insertShareRequest(t, pool, f.sentLive, f.m, f.x, "PENDING", t0)                      // 기한 전 → CANCELED
	insertShareRequest(t, pool, f.sentOverdue, f.m, f.y, "PENDING", t0.Add(-2*time.Hour)) // 기한 지남 → EXPIRED
	insertShareRequest(t, pool, f.recv, f.z, f.m, "PENDING", t0)                          // 받은 대기 → CANCELED, 메시지 유지
	insertShareRequest(t, pool, f.sentDone, f.m, f.w, "REJECTED", t0.Add(-240*time.Hour)) // 처리됨, 메시지 지움
	insertShareRequest(t, pool, f.recvByOther, f.x, f.y, "PENDING", t0)                   // 무관
	xCat, mCat := insertCategory(t, pool, f.x, "엑스"), insertCategory(t, pool, f.m, "내것")
	f.mCat = mCat
	f.shareAsReq, f.shareAsShr, f.prev = uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	createShare(t, q, f.shareAsReq, f.m, f.x, t0, xCat)
	createShare(t, q, f.shareAsShr, f.z, f.m, t0, mCat)
	createShare(t, q, f.prev, f.m, f.w, t0)
	if n, err := q.RevokeShare(context.Background(), sqlc.RevokeShareParams{Now: t0, RevokeReason: "SHARER_CANCELED", ID: f.prev}); err != nil || n != 1 {
		t.Fatalf("이전 철회 기록 준비 실패: %d, %v", n, err)
	}
	return f
}

// withdrawMemberRow는 회원 행 정리(WITHDRAWN, 6.4절)를 회원 컨텍스트 대신 SQL로 한다.
const withdrawMemberRow = `UPDATE members SET status = 'WITHDRAWN', email = NULL, display_name = NULL, password_hash = NULL,
time_zone = NULL, registered_at = NULL, activated_at = NULL, withdrawn_at = $2, updated_at = $2
WHERE id = $1 AND status = 'ACTIVE'`

func TestSharingQueries_WithdrawalOrder(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	f := newWithdrawFixture(t, pool, q)

	cancel := func(tq *sqlc.Queries) (int64, error) {
		return tq.CancelPendingShareRequestsOfMember(ctx, sqlc.CancelPendingShareRequestsOfMemberParams{Now: f.now, MemberID: f.m})
	}

	t.Run("Q-188 순서 위반은 실패", func(t *testing.T) {
		t.Run("회원 상태를 먼저 바꾸면 23514", func(t *testing.T) {
			inTx(t, pool, func(tx pgx.Tx, _ *sqlc.Queries) {
				_, err := tx.Exec(ctx, withdrawMemberRow, f.m, f.now)
				requirePgError(t, err, "23514", "ck_share_requests_pending_requester_active", "ck_share_requests_withdrawn_message_erased")
			})
		})
		t.Run("대기 요청 취소 전에 메시지를 지우면 23514", func(t *testing.T) {
			inTx(t, pool, func(_ pgx.Tx, tq *sqlc.Queries) {
				_, err := tq.EraseSentShareRequestMessages(ctx, f.m)
				requirePgError(t, err, "23514", "ck_share_requests_pending_message")
			})
		})
		t.Run("취소만 하고 메시지를 남기면 회원 정리가 23514", func(t *testing.T) {
			inTx(t, pool, func(tx pgx.Tx, tq *sqlc.Queries) {
				if _, err := cancel(tq); err != nil {
					t.Fatal(err)
				}
				_, err := tx.Exec(ctx, withdrawMemberRow, f.m, f.now)
				requirePgError(t, err, "23514", "ck_share_requests_withdrawn_message_erased")
			})
		})
		t.Run("범위를 지우기 전에 관계를 철회하면 23503", func(t *testing.T) {
			inTx(t, pool, func(_ pgx.Tx, tq *sqlc.Queries) {
				_, err := tq.RevokeActiveSharesOfMember(ctx, sqlc.RevokeActiveSharesOfMemberParams{Now: f.now, MemberID: f.m})
				requirePgError(t, err, "23503", "fk_share_scope_categories_share")
			})
		})
	})

	t.Run("9.2절 순서대로 하면 회원 WITHDRAWN 성공", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		tq := sqlc.New(tx)
		if _, err := tx.Exec(ctx, `SELECT 1 FROM members WHERE id = $1 FOR UPDATE`, f.m); err != nil {
			t.Fatal(err)
		}
		n, err := cancel(tq)
		execRows(t, "CancelPendingShareRequestsOfMember", 3, n, err)
		n, err = tq.EraseSentShareRequestMessages(ctx, f.m)
		execRows(t, "EraseSentShareRequestMessages", 3, n, err)
		if _, err := tx.Exec(ctx, `SELECT 1 FROM categories WHERE owner_id = $1 ORDER BY id FOR UPDATE`, f.m); err != nil {
			t.Fatal(err)
		}
		locked, err := tq.LockActiveSharesOfMemberForUpdate(ctx, f.m)
		if err != nil {
			t.Fatal(err)
		}
		wantLocked := []uuid.UUID{f.shareAsReq, f.shareAsShr}
		slices.SortFunc(wantLocked, cmpUUID)
		if !slices.Equal(shareIDs(locked), wantLocked) {
			t.Errorf("LockActiveSharesOfMemberForUpdate = %v, 기대 id 오름차순 %v(철회 기록 제외)", shareIDs(locked), wantLocked)
		}
		for _, id := range wantLocked {
			requireLocked(t, pool, "shares", id)
		}
		n, err = tq.DeleteShareScopeCategoriesOfMember(ctx, f.m)
		execRows(t, "DeleteShareScopeCategoriesOfMember", 2, n, err)
		revoked, err := tq.RevokeActiveSharesOfMember(ctx, sqlc.RevokeActiveSharesOfMemberParams{Now: f.now, MemberID: f.m})
		if err != nil {
			t.Fatal(err)
		}
		got := shareIDs(revoked)
		slices.SortFunc(got, cmpUUID)
		if !slices.Equal(got, wantLocked) {
			t.Errorf("RevokeActiveSharesOfMember = %v, 기대 %v", got, wantLocked)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM categories WHERE owner_id = $1`, f.m); err != nil {
			t.Fatalf("탈퇴 회원 카테고리 삭제 실패: %v", err)
		}
		if _, err := tx.Exec(ctx, withdrawMemberRow, f.m, f.now); err != nil {
			t.Fatalf("Q-188 순서를 지킨 회원 정리가 실패했다: %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}

		dl := t0.Add(-2*time.Hour + 168*time.Hour)
		cases := []struct {
			label     string
			id        uuid.UUID
			status    string
			processed time.Time
			message   bool
			reqStatus string
		}{
			{"보낸 대기(기한 전)", f.sentLive, "CANCELED", f.now, false, "WITHDRAWN"},
			{"보낸 대기(기한 지남)", f.sentOverdue, "EXPIRED", dl, false, "WITHDRAWN"},
			{"받은 대기", f.recv, "CANCELED", f.now, true, "ACTIVE"},
			{"보낸 처리됨", f.sentDone, "REJECTED", t0.Add(-240*time.Hour + time.Minute), false, "WITHDRAWN"},
		}
		for _, c := range cases {
			r := getRequest(t, pool, c.id)
			requireRequestState(t, c.label, r, c.status, &c.processed)
			if r.Message.Valid != c.message || r.RequesterStatus != c.reqStatus {
				t.Errorf("%s message.Valid = %v, requester_status = %s, 기대 %v, %s", c.label, r.Message.Valid, r.RequesterStatus, c.message, c.reqStatus)
			}
		}
		if r := getRequest(t, pool, f.recvByOther); r.Status != "PENDING" || !r.Message.Valid {
			t.Errorf("무관한 요청이 바뀌었다: %+v", r)
		}
		for _, id := range []uuid.UUID{f.shareAsReq, f.shareAsShr} {
			if s := getShare(t, pool, id); s.Status != "REVOKED" || s.RevokeReason.String != "MEMBER_WITHDRAWN" || !s.RevokedAt.Time.Equal(f.now) {
				t.Errorf("관계 %v = %+v, 기대 MEMBER_WITHDRAWN", id, s)
			}
		}
		if s := getShare(t, pool, f.prev); s.RevokeReason.String != "SHARER_CANCELED" || !s.RevokedAt.Time.Equal(t0) {
			t.Errorf("이전 철회 기록이 바뀌었다: %+v", s)
		}
		if n := countRows(t, pool, `SELECT count(*) FROM share_scope_categories`); n != 0 {
			t.Errorf("남은 범위 행 = %d, 기대 0", n)
		}
	})
}
