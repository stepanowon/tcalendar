//go:build integration

package jobs_test

// 공유 요청 만료 작업 통합 시험(BE-38 완료 조건). 실제 PostgreSQL·저장소·유스케이스·워커를 조립한다.
// 기대 동작은 도메인 BR-35(기한 168시간, 정각부터 만료)·Q-185(처리 시각 = 기한), 데이터 모델 9.2절, PRD AC-62, ADR-04에서 옮겼다.

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/db"
	sharingjobs "tcalendar/backend/internal/sharing/adapter/jobs"
	sharingpg "tcalendar/backend/internal/sharing/adapter/postgres"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
	"tcalendar/backend/internal/testkit"
)

const exPwdHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNo"

var exT0 = time.Date(2026, 3, 1, 3, 0, 0, 0, time.UTC)

// exMembers는 승인 잠금용 시험 구현이다(회원 행 FOR SHARE). 카테고리·관계 포트는 기한 거절이 먼저라 쓰이지 않는다.
type exMembers struct{ tx *db.TxManager }

func (m exMembers) LockActiveShared(ctx context.Context, id uuid.UUID) error {
	dbtx, err := m.tx.DB(ctx)
	if err != nil {
		return err
	}
	var status string
	return dbtx.QueryRow(ctx, `SELECT status FROM members WHERE id = $1 FOR SHARE`, id).Scan(&status)
}

func (exMembers) FindActiveByLoginID(context.Context, string) (app.ActiveMember, error) {
	return app.ActiveMember{}, errors.New("사용하지 않는다")
}

func (exMembers) DisplayNames(context.Context, []uuid.UUID) (map[uuid.UUID]app.MemberName, error) {
	return nil, errors.New("사용하지 않는다")
}

type exEnv struct {
	pool *pgxpool.Pool
	tx   *db.TxManager
	reqs *sharingpg.RequestRepository
	clk  *clock.Fixed
	work *sharingjobs.ExpireRequestsWorker
}

func newExEnv(t *testing.T) *exEnv {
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
	reqs := sharingpg.NewRequestRepository(tx)
	clk := clock.NewFixed(exT0)
	expirer := app.NewRequestExpirer(app.RequestExpirerDeps{Tx: tx, Requests: reqs, Clock: clk})
	return &exEnv{pool: pool, tx: tx, reqs: reqs, clk: clk, work: sharingjobs.NewExpireRequestsWorker(expirer, slog.New(slog.DiscardHandler))}
}

func (e *exEnv) member(t *testing.T, loginID string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	if _, err := e.pool.Exec(context.Background(), `
INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone, registered_at, activated_at, updated_at)
VALUES ($1, $2, 'ACTIVE', $2 || '@example.com', $2, $3, 'Asia/Seoul', $4, $4, $4)`, id, loginID, exPwdHash, exT0); err != nil {
		t.Fatalf("회원 %s 삽입 실패: %v", loginID, err)
	}
	return id
}

// request는 requestedAt에 요청한 대기 요청을 저장한다(기한 = requestedAt + 168시간).
func (e *exEnv) request(t *testing.T, requester, sharer uuid.UUID, requestedAt time.Time) domain.ShareRequest {
	t.Helper()
	msg, err := domain.NewRequestMessage("공유 부탁합니다")
	if err != nil {
		t.Fatal(err)
	}
	r, err := domain.NewShareRequest(uuid.NewV7(), requester, sharer, msg, requestedAt)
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

func (e *exEnv) get(t *testing.T, r domain.ShareRequest) domain.ShareRequest {
	t.Helper()
	var got domain.ShareRequest
	if err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		got, err = e.reqs.SentByID(ctx, r.RequesterID, r.ID)
		return err
	}); err != nil {
		t.Fatalf("요청 조회 실패: %v", err)
	}
	return got
}

func (e *exEnv) run(t *testing.T) {
	t.Helper()
	job := &river.Job[sharingjobs.ExpireRequestsArgs]{JobRow: &rivertype.JobRow{ID: 1}}
	if err := e.work.Work(context.Background(), job); err != nil {
		t.Fatalf("Work 실패: %v", err)
	}
}

func TestExpireRequestsJob_BR35_Q185_ExpiresOverdueWithProcessedAtEqualToDeadline(t *testing.T) {
	// 같은 쌍은 대기 요청이 하나뿐이라(BR-33) 요청마다 다른 공유자를 쓴다.
	e := newExEnv(t)
	requester := e.member(t, "alice01")
	sharers := []uuid.UUID{e.member(t, "bobby01"), e.member(t, "carol01"), e.member(t, "dave001"), e.member(t, "erin001"), e.member(t, "frank01")}

	cases := []struct {
		name        string
		requestedAt time.Time // 기한 = +168시간, 작업 시각 = exT0
		wantExpired bool
	}{
		{"기한이 훨씬 지남", exT0.Add(-30 * 24 * time.Hour), true},
		{"기한 3시간 뒤(작업이 늦음)", exT0.Add(-168*time.Hour - 3*time.Hour), true},
		{"기한 정각", exT0.Add(-168 * time.Hour), true},
		{"기한 1마이크로초 전", exT0.Add(-168*time.Hour + time.Microsecond), false},
		{"방금 한 요청", exT0, false},
	}
	reqs := make([]domain.ShareRequest, len(cases))
	for i, c := range cases {
		reqs[i] = e.request(t, requester, sharers[i], c.requestedAt)
	}

	e.run(t)

	for i, c := range cases {
		got := e.get(t, reqs[i])
		if c.wantExpired {
			if got.Status != domain.ShareRequestExpired || got.ProcessedAt == nil || !got.ProcessedAt.Equal(reqs[i].ExpiresAt) {
				t.Errorf("%s: 상태 %s, 처리 시각 %v, 기대 EXPIRED·%v(처리 시각 = 기한)", c.name, got.Status, got.ProcessedAt, reqs[i].ExpiresAt)
			}
			continue
		}
		if got.Status != domain.ShareRequestPending || got.ProcessedAt != nil {
			t.Errorf("%s: 상태 %s, 처리 시각 %v, 기대 PENDING 그대로", c.name, got.Status, got.ProcessedAt)
		}
	}
}

func TestExpireRequestsJob_BR35_LeavesProcessedRequestsAndIsIdempotent(t *testing.T) {
	e := newExEnv(t)
	requester := e.member(t, "alice01")
	bob, carol, dave := e.member(t, "bobby01"), e.member(t, "carol01"), e.member(t, "dave001")
	old := exT0.Add(-20 * 24 * time.Hour)

	canceled := e.request(t, requester, bob, old)
	rejected := e.request(t, requester, carol, old)
	pending := e.request(t, requester, dave, old)
	// 기한 전에 처리된 요청은 처리 시각이 기한보다 앞이다.
	handledAt := old.Add(time.Hour)
	if err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		if _, err := e.reqs.Cancel(ctx, requester, canceled.ID, handledAt); err != nil {
			return err
		}
		return e.reqs.MarkRejected(ctx, carol, rejected.ID, handledAt)
	}); err != nil {
		t.Fatal(err)
	}

	e.run(t)

	for name, want := range map[string]struct {
		r      domain.ShareRequest
		status domain.ShareRequestStatus
		at     time.Time
	}{
		"취소된 요청":  {canceled, domain.ShareRequestCanceled, handledAt},
		"거절된 요청":  {rejected, domain.ShareRequestRejected, handledAt},
		"대기 중 요청": {pending, domain.ShareRequestExpired, pending.ExpiresAt},
	} {
		got := e.get(t, want.r)
		if got.Status != want.status || got.ProcessedAt == nil || !got.ProcessedAt.Equal(want.at) {
			t.Errorf("%s: 상태 %s, 처리 시각 %v, 기대 %s·%v", name, got.Status, got.ProcessedAt, want.status, want.at)
		}
	}

	// 다시 돌려도 이미 만료된 행의 처리 시각은 그대로다.
	e.clk.Advance(time.Hour)
	e.run(t)
	if got := e.get(t, pending); !got.ProcessedAt.Equal(pending.ExpiresAt) {
		t.Errorf("재실행 뒤 처리 시각 = %v, 기대 %v", got.ProcessedAt, pending.ExpiresAt)
	}
}

func TestExpireRequestsJob_BR35_ExpiredPairCanRequestAgain(t *testing.T) {
	// 만료 뒤에는 같은 쌍의 새 대기 요청을 만들 수 있다(uq_share_requests_pending_pair, BR-33).
	e := newExEnv(t)
	a, b := e.member(t, "alice01"), e.member(t, "bobby01")
	e.request(t, a, b, exT0.Add(-10*24*time.Hour))
	e.run(t)
	e.request(t, a, b, exT0)
}

func TestApprove_AC62_ADR04_OverdueRequestIsRejectedBeforeJobRuns(t *testing.T) {
	e := newExEnv(t)
	requester, sharer := e.member(t, "alice01"), e.member(t, "bobby01")
	req := e.request(t, requester, sharer, exT0)
	ports := app.ApprovalPorts{Members: exMembers{tx: e.tx}, Requests: e.reqs}
	in := func(now time.Time) app.ApprovalLockInput {
		return app.ApprovalLockInput{SharerID: sharer, RequestID: req.ID, CategoryIDs: []uuid.UUID{uuid.NewV7()}, Now: now}
	}

	for _, tc := range []struct {
		name string
		now  time.Time
	}{
		{"기한 정각", req.ExpiresAt},
		{"기한 하루 뒤", req.ExpiresAt.Add(24 * time.Hour)},
	} {
		err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
			_, err := app.LockForApproval(ctx, ports, in(tc.now))
			return err
		})
		var re domain.RuleError
		if !errors.Is(err, domain.ErrShareRequestExpired) || !errors.As(err, &re) || re.Code() != "SHARE_REQUEST_EXPIRED" || re.Kind() != domain.KindConflict {
			t.Errorf("%s: 작업 전 승인 오류 = %v, 기대 409 SHARE_REQUEST_EXPIRED", tc.name, err)
		}
	}
	// 거절했어도 저장 상태는 작업이 돌 때까지 PENDING이다.
	if got := e.get(t, req); got.Status != domain.ShareRequestPending {
		t.Errorf("작업 전 저장 상태 = %s, 기대 PENDING", got.Status)
	}

	// 작업이 돈 뒤에는 상태로 거절된다(이미 처리됨).
	e.clk.Set(req.ExpiresAt.Add(time.Minute))
	e.run(t)
	err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
		_, err := app.LockForApproval(ctx, ports, in(e.clk.Now()))
		return err
	})
	if !errors.Is(err, domain.ErrShareRequestNotPending) {
		t.Errorf("작업 뒤 승인 오류 = %v, 기대 SHARE_REQUEST_NOT_PENDING", err)
	}
}
