package app_test

// 회원 탈퇴 유스케이스 단위 시험(BE-20, UC-04, FR-06, EP-24, BR-07, Q-183, Q-188, Q-223, TEST-01).
// 포트는 호출 순서를 기록하는 메모리 가짜다. 실제 DB·Dispatcher·일정 구독자 위의 같은 시나리오(AC-10, AC-73, NFR-25)는
// withdraw_integration_test.go가 맡는다.

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/clock"
)

var (
	wdNow     = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	errWd     = errors.New("injected")
	wdCorrect = "Passw0rd123"
)

// wdWorld는 가짜 포트가 공유하는 상태다. log는 호출 순서, fail은 연산 이름 → 주입 오류, inTx는 트랜잭션 안인지다.
type wdWorld struct {
	member    domain.Member
	log       []string
	fail      map[string]error
	inTx      bool
	failures  app.FailureCount
	hasFail   bool
	cleared   []string
	canceled  []uuid.UUID
	linkIDs   []uuid.UUID
	eventAt   time.Time
	eventSeen uuid.UUID

	// clearCalls는 RecheckFailures.Clear 호출 수, failSecondClear는 두 번째 호출(탈퇴 단계)에 줄 오류다.
	clearCalls      int
	failSecondClear error
}

func (w *wdWorld) op(name string) error {
	w.log = append(w.log, name)
	return w.fail[name]
}

type wdTx struct{ w *wdWorld }

func (t wdTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	t.w.inTx = true
	defer func() { t.w.inTx = false }()
	if err := t.w.fail["Tx"]; err != nil {
		return err
	}
	return fn(ctx)
}

type wdMembers struct {
	app.Members
	w *wdWorld
}

func (f wdMembers) Lock(_ context.Context, id uuid.UUID) (domain.Member, error) {
	if err := f.w.op("Members.Lock"); err != nil {
		return domain.Member{}, err
	}
	if id != f.w.member.ID {
		return domain.Member{}, app.ErrNotFound
	}
	return f.w.member, nil
}

func (f wdMembers) Withdraw(_ context.Context, id uuid.UUID, now time.Time) error {
	if err := f.w.op("Members.Withdraw"); err != nil {
		return err
	}
	return f.w.member.Withdraw(now)
}

type wdSessions struct {
	app.Sessions
	w *wdWorld
}

func (f wdSessions) DeleteByMember(context.Context, uuid.UUID) (int64, error) {
	return 1, f.w.op("Sessions.DeleteByMember")
}

type wdLinks struct {
	app.Links
	w *wdWorld
}

func (f wdLinks) DeleteByMember(context.Context, uuid.UUID) (int64, error) {
	return 1, f.w.op("Links.DeleteByMember")
}

type wdLinkIDs struct{ w *wdWorld }

func (f wdLinkIDs) IDsByMember(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return f.w.linkIDs, f.w.op("Links.IDsByMember")
}

type wdMailRecords struct {
	app.MailRecords
	w *wdWorld
}

func (f wdMailRecords) DeleteByMember(context.Context, uuid.UUID) (int64, error) {
	return 1, f.w.op("MailRecords.DeleteByMember")
}

type wdLoginFailures struct {
	app.LoginFailures
	w *wdWorld
}

func (f wdLoginFailures) Clear(_ context.Context, id domain.LoginID) error {
	f.w.cleared = append(f.w.cleared, id.String())
	return f.w.op("LoginFailures.Clear")
}

type wdRecheckFailures struct {
	app.RecheckFailures
	w *wdWorld
}

func (f wdRecheckFailures) Get(context.Context, uuid.UUID) (app.FailureCount, error) {
	if !f.w.hasFail {
		return app.FailureCount{}, app.ErrNotFound
	}
	return f.w.failures, nil
}

func (f wdRecheckFailures) Record(_ context.Context, _ uuid.UUID, now time.Time) (app.FailureCount, error) {
	f.w.log = append(f.w.log, "Recheck.Record")
	f.w.failures = app.FailureCount{Count: f.w.failures.Count + 1, LastFailedAt: now}
	f.w.hasFail = true
	return f.w.failures, nil
}

func (f wdRecheckFailures) Clear(context.Context, uuid.UUID) error {
	f.w.clearCalls++
	if f.w.clearCalls == 2 && f.w.failSecondClear != nil {
		f.w.log = append(f.w.log, "RecheckFailures.Clear")
		return f.w.failSecondClear
	}
	f.w.hasFail = false
	f.w.failures = app.FailureCount{}
	return f.w.op("RecheckFailures.Clear")
}

type wdVerifier struct{ w *wdWorld }

func (f wdVerifier) Verify(_ context.Context, password, _ string) (bool, bool, error) {
	f.w.log = append(f.w.log, "Verify")
	return password == wdCorrect, false, f.w.fail["Verify"]
}

type wdEvents struct{ w *wdWorld }

func (f wdEvents) MemberWithdrawn(_ context.Context, id uuid.UUID, at time.Time) error {
	f.w.eventSeen, f.w.eventAt = id, at
	if !f.w.inTx {
		return errors.New("이벤트가 트랜잭션 밖에서 발행됐다")
	}
	return f.w.op("Events.MemberWithdrawn")
}

type wdMailJobs struct{ w *wdWorld }

func (f wdMailJobs) CancelPending(_ context.Context, ids []uuid.UUID, _ time.Time) (int64, error) {
	f.w.canceled = ids
	return int64(len(ids)), f.w.op("MailJobs.CancelPending")
}

func newWdEnv(t *testing.T) (*app.Withdrawal, *wdWorld) {
	t.Helper()
	su, err := domain.ValidateSignUp("kimtest", "kim@example.com", "표시", wdCorrect, "Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	m := domain.NewPendingMember(uuid.NewV7(), su, "hash", wdNow.Add(-time.Hour))
	m.Status = domain.StatusActive
	w := &wdWorld{member: m, fail: map[string]error{}, linkIDs: []uuid.UUID{uuid.NewV7(), uuid.NewV7()}}
	clk := clock.NewFixed(wdNow)
	svc := app.NewWithdrawal(app.WithdrawalDeps{
		Tx: wdTx{w}, Members: wdMembers{w: w}, Sessions: wdSessions{w: w}, Links: wdLinks{w: w}, LinkIDs: wdLinkIDs{w},
		MailRecords: wdMailRecords{w: w}, LoginFailures: wdLoginFailures{w: w}, RecheckFailures: wdRecheckFailures{w: w},
		MailJobs: wdMailJobs{w}, Events: wdEvents{w}, Clock: clk,
		Recheck: app.NewRecheck(app.RecheckDeps{Failures: wdRecheckFailures{w: w}, Verifier: wdVerifier{w}, Clock: clk}),
	})
	return svc, w
}

func TestWithdraw_BR07_Q188_StepsRunInTheDocumentedOrder(t *testing.T) {
	svc, w := newWdEnv(t)
	if err := svc.WithdrawMember(context.Background(), w.member.ID, wdCorrect); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Members.Lock", "Verify", "RecheckFailures.Clear", // 재확인(통과하면 실패 계수 삭제)
		"Events.MemberWithdrawn",                                                        // 구독자(공유 → 일정)
		"Members.Withdraw",                                                              // 로그인 식별자 외 정보 삭제 · WITHDRAWN
		"Links.IDsByMember",                                                             // 취소 대상 수집(링크 삭제 전)
		"Sessions.DeleteByMember", "Links.DeleteByMember", "MailRecords.DeleteByMember", // 인증 데이터
		"LoginFailures.Clear", "RecheckFailures.Clear", // 실패 계수
		"MailJobs.CancelPending", // 대기 메일 작업 취소(마지막)
	}
	if !reflect.DeepEqual(w.log, want) {
		t.Fatalf("호출 순서\n got  %v\n want %v", w.log, want)
	}
	m := w.member
	if m.Status != domain.StatusWithdrawn || m.WithdrawnAt != wdNow || m.LoginID.String() != "kimtest" ||
		m.Email.String() != "" || m.PasswordHash != "" {
		t.Fatalf("탈퇴 뒤 회원 = %+v", m)
	}
	if w.eventSeen != m.ID || w.eventAt != wdNow {
		t.Fatalf("이벤트 = %v %v", w.eventSeen, w.eventAt)
	}
	if !reflect.DeepEqual(w.cleared, []string{"kimtest"}) {
		t.Fatalf("로그인 실패 삭제 대상 = %v", w.cleared)
	}
}

func TestWithdraw_Q79_CancelsJobsOfEveryLinkAndTheMember(t *testing.T) {
	svc, w := newWdEnv(t)
	want := append(append([]uuid.UUID{}, w.linkIDs...), w.member.ID)
	if err := svc.WithdrawMember(context.Background(), w.member.ID, wdCorrect); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w.canceled, want) {
		t.Fatalf("취소 대상 = %v, want %v", w.canceled, want)
	}
}

func TestWithdraw_Q223_RecheckFailuresStopBeforeAnyWithdrawal(t *testing.T) {
	t.Run("틀린 비밀번호는 403이고 실패 수만 늘고 이벤트도 탈퇴도 없다", func(t *testing.T) {
		svc, w := newWdEnv(t)
		err := svc.WithdrawMember(context.Background(), w.member.ID, "Wr0ngPassw0rd")
		if !errors.Is(err, app.ErrCurrentPasswordIncorrect) {
			t.Fatalf("err = %v", err)
		}
		if w.failures.Count != 1 || w.member.Status != domain.StatusActive {
			t.Fatalf("실패 수=%d, 상태=%s", w.failures.Count, w.member.Status)
		}
		want := []string{"Members.Lock", "Verify", "Recheck.Record"}
		if !reflect.DeepEqual(w.log, want) {
			t.Fatalf("호출 = %v, want %v", w.log, want)
		}
	})
	t.Run("실패 5회 뒤에는 올바른 비밀번호도 429 잠금이다", func(t *testing.T) {
		svc, w := newWdEnv(t)
		w.hasFail, w.failures = true, app.FailureCount{Count: app.RecheckFailureLimit, LastFailedAt: wdNow.Add(-time.Minute)}
		err := svc.WithdrawMember(context.Background(), w.member.ID, wdCorrect)
		var locked app.CurrentPasswordLockedError
		if !errors.As(err, &locked) || locked.After != app.RecheckLockDuration-time.Minute {
			t.Fatalf("err = %v", err)
		}
		if w.member.Status != domain.StatusActive {
			t.Fatal("잠금인데 탈퇴했다")
		}
	})
}

func TestWithdraw_REQUIRED_EmptyPasswordIsAFieldError(t *testing.T) {
	svc, w := newWdEnv(t)
	err := svc.WithdrawMember(context.Background(), w.member.ID, "")
	var fe domain.FieldError
	if !errors.As(err, &fe) || fe.Field() != "password" || fe.Code() != "REQUIRED" {
		t.Fatalf("err = %v", err)
	}
	if len(w.log) != 0 {
		t.Fatalf("빈 값인데 포트를 불렀다: %v", w.log)
	}
}

func TestWithdraw_BR07_NonActiveOrMissingMemberFails(t *testing.T) {
	t.Run("활성이 아니면 상태 전이 오류다", func(t *testing.T) {
		svc, w := newWdEnv(t)
		w.member.Status = domain.StatusWithdrawn
		if err := svc.WithdrawMember(context.Background(), w.member.ID, wdCorrect); !errors.Is(err, domain.ErrInvalidTransition) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("없는 회원은 not found를 감싼다", func(t *testing.T) {
		svc, _ := newWdEnv(t)
		if err := svc.WithdrawMember(context.Background(), uuid.NewV7(), wdCorrect); !errors.Is(err, app.ErrNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
}

// 단계마다 오류를 주입하면 그 단계에서 멈추고 오류가 올라온다(트랜잭션 경계가 전체를 되돌린다).
func TestWithdraw_ADR08_AnyStepFailureStopsTheRestAndSurfaces(t *testing.T) {
	steps := []struct {
		fail string
		last string // 오류가 난 단계가 마지막 호출이어야 한다
	}{
		{"Members.Lock", "Members.Lock"},
		{"Verify", "Verify"},
		{"RecheckFailures.Clear", "RecheckFailures.Clear"}, // 재확인 통과 후 계수 삭제 실패
		{"Events.MemberWithdrawn", "Events.MemberWithdrawn"},
		{"Members.Withdraw", "Members.Withdraw"},
		{"Links.IDsByMember", "Links.IDsByMember"},
		{"Sessions.DeleteByMember", "Sessions.DeleteByMember"},
		{"Links.DeleteByMember", "Links.DeleteByMember"},
		{"MailRecords.DeleteByMember", "MailRecords.DeleteByMember"},
		{"LoginFailures.Clear", "LoginFailures.Clear"},
		{"MailJobs.CancelPending", "MailJobs.CancelPending"},
		{"Tx", ""},
	}
	for _, s := range steps {
		t.Run(s.fail, func(t *testing.T) {
			svc, w := newWdEnv(t)
			w.fail[s.fail] = errWd
			err := svc.WithdrawMember(context.Background(), w.member.ID, wdCorrect)
			if !errors.Is(err, errWd) {
				t.Fatalf("err = %v", err)
			}
			if s.last != "" && w.log[len(w.log)-1] != s.last {
				t.Fatalf("마지막 호출 = %s, want %s (전체 %v)", w.log[len(w.log)-1], s.last, w.log)
			}
		})
	}
	t.Run("탈퇴 단계의 재확인 실패 행 삭제(두 번째 Clear)가 실패해도 오류다", func(t *testing.T) {
		svc, w := newWdEnv(t)
		w.failSecondClear = errWd
		err := svc.WithdrawMember(context.Background(), w.member.ID, wdCorrect)
		if !errors.Is(err, errWd) || w.log[len(w.log)-1] != "RecheckFailures.Clear" || w.log[len(w.log)-2] != "LoginFailures.Clear" {
			t.Fatalf("err = %v, 호출 = %v", err, w.log)
		}
	})
}
