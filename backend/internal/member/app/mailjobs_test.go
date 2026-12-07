package app_test

// 워커용 유스케이스 MailJobs 단위 시험(BE-12, NFR-28, BR-09, BR-50, Q-101, Q-131, Q-134, ADR-04, 데이터 모델 7.7절).
// 저장소는 필요한 메서드만 구현한 가짜다(나머지는 nil 인터페이스를 내장해 호출하면 즉시 실패한다).

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
)

var mjNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

// mjLog는 호출 순서와 시각을 기록한다.
type mjLog struct {
	calls []string
	times []time.Time
	txs   int
	inTx  bool
	// calledOutsideTx는 트랜잭션 밖에서 저장소가 불렸는지다.
	calledOutsideTx bool
}

func (l *mjLog) record(name string, now time.Time) {
	l.calls = append(l.calls, name)
	l.times = append(l.times, now)
	if !l.inTx {
		l.calledOutsideTx = true
	}
}

type mjTx struct{ l *mjLog }

func (t mjTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	t.l.txs++
	t.l.inTx = true
	defer func() { t.l.inTx = false }()
	return fn(ctx)
}

type mjLinks struct {
	app.Links
	l       *mjLog
	gotHash []byte
	gotID   uuid.UUID
	rec     app.LinkRecord
	err     error
	failOn  string
}

func (f *mjLinks) RecordTokenHash(_ context.Context, id uuid.UUID, hash []byte, now time.Time) (app.LinkRecord, error) {
	f.l.record("RecordTokenHash", now)
	f.gotID, f.gotHash = id, hash
	return f.rec, f.err
}

func (f *mjLinks) DeleteExpired(_ context.Context, now time.Time) (int64, error) {
	f.l.record("links", now)
	if f.failOn == "links" {
		return 0, errors.New("boom links")
	}
	return 1, nil
}

type mjMembers struct {
	app.Members
	l   *mjLog
	n   int64
	err error
}

func (f *mjMembers) DeleteExpiredPending(_ context.Context, now time.Time) (int64, error) {
	f.l.record("pending", now)
	return f.n, f.err
}

type mjSessions struct {
	app.Sessions
	l      *mjLog
	failOn string
}

func (f *mjSessions) DeleteExpiredTokens(_ context.Context, now time.Time) (int64, error) {
	f.l.record("tokens", now)
	if f.failOn == "tokens" {
		return 0, errors.New("boom tokens")
	}
	return 2, nil
}

func (f *mjSessions) DeleteSessionsWithoutTokens(context.Context) (int64, error) {
	f.l.record("sessions", time.Time{})
	if f.failOn == "sessions" {
		return 0, errors.New("boom sessions")
	}
	return 3, nil
}

type mjMailRecords struct {
	app.MailRecords
	l      *mjLog
	failOn string
}

func (f *mjMailRecords) DeleteOld(_ context.Context, now time.Time) (int64, error) {
	f.l.record("mail records", now)
	if f.failOn == "mail records" {
		return 0, errors.New("boom mail records")
	}
	return 4, nil
}

type mjLoginFailures struct {
	app.LoginFailures
	l      *mjLog
	failOn string
}

func (f *mjLoginFailures) DeleteStale(_ context.Context, now time.Time) (int64, error) {
	f.l.record("login failures", now)
	if f.failOn == "login failures" {
		return 0, errors.New("boom login failures")
	}
	return 5, nil
}

type mjRecheckFailures struct {
	app.RecheckFailures
	l      *mjLog
	failOn string
}

func (f *mjRecheckFailures) DeleteStale(_ context.Context, now time.Time) (int64, error) {
	f.l.record("recheck failures", now)
	if f.failOn == "recheck failures" {
		return 0, errors.New("boom recheck failures")
	}
	return 6, nil
}

type mjGen struct {
	value string
	err   error
	calls int
}

func (g *mjGen) New() (string, error) {
	g.calls++
	return g.value, g.err
}

type mjHasher struct{}

func (mjHasher) Hash(s string) []byte { return auth.HashSecret(s) }

type mjEnv struct {
	l       *mjLog
	links   *mjLinks
	members *mjMembers
	sess    *mjSessions
	mailRec *mjMailRecords
	login   *mjLoginFailures
	recheck *mjRecheckFailures
	gen     *mjGen
	svc     *app.MailJobs
}

func newMjEnv() *mjEnv {
	l := &mjLog{}
	e := &mjEnv{
		l: l, links: &mjLinks{l: l}, members: &mjMembers{l: l}, sess: &mjSessions{l: l},
		mailRec: &mjMailRecords{l: l}, login: &mjLoginFailures{l: l}, recheck: &mjRecheckFailures{l: l},
		gen: &mjGen{value: "generated-value"},
	}
	e.svc = app.NewMailJobs(app.MailJobsDeps{
		Tx: mjTx{l: l}, Links: e.links, Secrets: mjHasher{}, Generator: e.gen, Clock: clock.NewFixed(mjNow),
		Members: e.members, MailRecords: e.mailRec, LoginFailures: e.login, RecheckFailures: e.recheck, Sessions: e.sess,
	})
	return e
}

func TestMailJobs_NFR28_IssueLinkValueRecordsOnlyTheHash(t *testing.T) {
	tests := []struct {
		name    string
		rec     app.LinkRecord
		wantTo  string
		purpose domain.LinkPurpose
	}{
		{"가입 인증", app.LinkRecord{Link: domain.Link{Purpose: domain.LinkSignupVerification}}, "", domain.LinkSignupVerification},
		{"비밀번호 재설정", app.LinkRecord{Link: domain.Link{Purpose: domain.LinkPasswordReset}}, "", domain.LinkPasswordReset},
		{"이메일 변경은 새 주소를 돌려준다", app.LinkRecord{Link: domain.Link{
			Purpose: domain.LinkEmailChange, TargetEmail: mustMjEmail(t, "New@Example.com")}}, "New@Example.com", domain.LinkEmailChange},
	}
	for _, tt := range tests {
		t.Run("NFR28_"+tt.name, func(t *testing.T) {
			e := newMjEnv()
			e.links.rec = tt.rec
			id := uuid.NewV7()

			got, err := e.svc.IssueLinkValue(context.Background(), id)
			if err != nil {
				t.Fatalf("IssueLinkValue = %v", err)
			}
			if got.Value != "generated-value" || got.Purpose != tt.purpose || got.TargetEmail != tt.wantTo {
				t.Errorf("결과 = %+v", got)
			}
			if e.links.gotID != id || !auth.EqualHash(e.links.gotHash, auth.HashSecret("generated-value")) {
				t.Errorf("기록한 해시가 값의 SHA-256이 아니다: id %v hash %x", e.links.gotID, e.links.gotHash)
			}
			if strings.Contains(string(e.links.gotHash), "generated-value") {
				t.Errorf("저장소에 평문이 갔다")
			}
			if e.l.txs != 1 || e.l.calledOutsideTx || !e.l.times[0].Equal(mjNow) {
				t.Errorf("트랜잭션 %d개, 밖 호출 %v, 시각 %v, want 1개, 없음, %v", e.l.txs, e.l.calledOutsideTx, e.l.times, mjNow)
			}
		})
	}
}

func mustMjEmail(t *testing.T, s string) domain.Email {
	t.Helper()
	em, err := domain.NewEmail(s)
	if err != nil {
		t.Fatal(err)
	}
	return em
}

func TestMailJobs_Q101_IssueLinkValueNotFoundMeansNotSendable(t *testing.T) {
	e := newMjEnv()
	e.links.err = app.ErrNotFound
	got, err := e.svc.IssueLinkValue(context.Background(), uuid.NewV7())
	if !errors.Is(err, app.ErrLinkNotSendable) || got.Value != "" {
		t.Fatalf("IssueLinkValue = %+v, %v, want ErrLinkNotSendable과 빈 값", got, err)
	}
}

func TestMailJobs_Q131_IssueLinkValueOtherFailuresAreRetriable(t *testing.T) {
	t.Run("저장소 오류는 감싸서 돌려주고 보낼 수 없음이 아니다", func(t *testing.T) {
		e := newMjEnv()
		boom := errors.New("db down")
		e.links.err = boom
		_, err := e.svc.IssueLinkValue(context.Background(), uuid.NewV7())
		if !errors.Is(err, boom) || errors.Is(err, app.ErrLinkNotSendable) {
			t.Fatalf("IssueLinkValue = %v", err)
		}
	})
	t.Run("값 생성 실패는 트랜잭션을 열기 전에 끝난다", func(t *testing.T) {
		e := newMjEnv()
		boom := errors.New("rng down")
		e.gen.err = boom
		_, err := e.svc.IssueLinkValue(context.Background(), uuid.NewV7())
		if !errors.Is(err, boom) || e.l.txs != 0 {
			t.Fatalf("IssueLinkValue = %v, 트랜잭션 %d, want 오류, 0", err, e.l.txs)
		}
	})
}

func TestMailJobs_UC22_PurgeExpiredPendingUsesClockAndOneTx(t *testing.T) {
	e := newMjEnv()
	e.members.n = 7
	n, err := e.svc.PurgeExpiredPending(context.Background())
	if err != nil || n != 7 {
		t.Fatalf("PurgeExpiredPending = %d, %v, want 7, nil", n, err)
	}
	if e.l.txs != 1 || !slices.Equal(e.l.calls, []string{"pending"}) || !e.l.times[0].Equal(mjNow) || e.l.calledOutsideTx {
		t.Errorf("트랜잭션 %d, 호출 %v, 시각 %v", e.l.txs, e.l.calls, e.l.times)
	}

	boom := errors.New("db down")
	e.members.err = boom
	n, err = e.svc.PurgeExpiredPending(context.Background())
	if !errors.Is(err, boom) || n != 0 {
		t.Fatalf("실패: PurgeExpiredPending = %d, %v, want 0, boom", n, err)
	}
}

func TestMailJobs_ADR04_PurgeStaleRunsSixStepsInOneTransaction(t *testing.T) {
	e := newMjEnv()
	got, err := e.svc.PurgeStale(context.Background())
	if err != nil {
		t.Fatalf("PurgeStale = %v", err)
	}
	want := app.DailyPurgeResult{Links: 1, Tokens: 2, Sessions: 3, MailRecords: 4, LoginFailures: 5, RecheckFailures: 6}
	if got != want {
		t.Errorf("결과 = %+v, want %+v", got, want)
	}
	// 토큰을 먼저 지운 뒤 토큰 없는 세션을 지운다(데이터 모델 7.7절).
	wantCalls := []string{"links", "tokens", "sessions", "mail records", "login failures", "recheck failures"}
	if !slices.Equal(e.l.calls, wantCalls) {
		t.Errorf("호출 순서 = %v, want %v", e.l.calls, wantCalls)
	}
	if e.l.txs != 1 || e.l.calledOutsideTx {
		t.Errorf("트랜잭션 %d개, 밖 호출 %v, want 1개, 없음", e.l.txs, e.l.calledOutsideTx)
	}
	for i, ts := range e.l.times {
		// 세션 정리는 시각 인자가 없다.
		if e.l.calls[i] != "sessions" && !ts.Equal(mjNow) {
			t.Errorf("%s의 기준 시각 = %v, want %v", e.l.calls[i], ts, mjNow)
		}
	}
}

func TestMailJobs_ADR04_PurgeStaleStopsAtTheFailingStepAndReturnsZeroResult(t *testing.T) {
	steps := []string{"links", "tokens", "sessions", "mail records", "login failures", "recheck failures"}
	for i, step := range steps {
		t.Run("ADR04_"+step, func(t *testing.T) {
			e := newMjEnv()
			e.links.failOn, e.sess.failOn, e.mailRec.failOn, e.login.failOn, e.recheck.failOn = step, step, step, step, step
			got, err := e.svc.PurgeStale(context.Background())
			if err == nil || !strings.Contains(err.Error(), step) {
				t.Fatalf("PurgeStale = %v, want 단계 %q를 알리는 오류", err, step)
			}
			if got != (app.DailyPurgeResult{}) {
				t.Errorf("실패하면 빈 결과여야 한다(트랜잭션이 되돌아간다): %+v", got)
			}
			if !slices.Equal(e.l.calls, steps[:i+1]) {
				t.Errorf("호출 = %v, want %v까지만", e.l.calls, steps[:i+1])
			}
		})
	}
}
