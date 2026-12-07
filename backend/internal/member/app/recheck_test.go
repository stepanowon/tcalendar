package app_test

// 현재 비밀번호 재확인(Recheck) 단위 시험(BE-16, Q-223, 데이터 모델 7.8절, EP-22~EP-24 공용).
// 계수 저장소는 메모리 가짜이고 실제 SQL과 같은 규칙(마지막 실패 15분 뒤의 실패는 1부터)을 흉내 낸다.
// 실제 DB 위의 같은 시나리오는 profile_integration_test.go가 맡는다.

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/clock"
)

// rcFailures는 회원 ID를 키로 계수를 두는 app.RecheckFailures 가짜다.
type rcFailures struct {
	rows map[uuid.UUID]app.FailureCount
	fail map[string]error
}

func newRcFailures() *rcFailures {
	return &rcFailures{rows: map[uuid.UUID]app.FailureCount{}, fail: map[string]error{}}
}

func (f *rcFailures) Get(_ context.Context, id uuid.UUID) (app.FailureCount, error) {
	if err := f.fail["Get"]; err != nil {
		return app.FailureCount{}, err
	}
	fc, ok := f.rows[id]
	if !ok {
		return app.FailureCount{}, app.ErrNotFound
	}
	return fc, nil
}

func (f *rcFailures) Record(_ context.Context, id uuid.UUID, now time.Time) (app.FailureCount, error) {
	if err := f.fail["Record"]; err != nil {
		return app.FailureCount{}, err
	}
	fc := f.rows[id]
	if fc.Count == 0 || !fc.LastFailedAt.Add(app.RecheckLockDuration).After(now) {
		fc.Count = 0
	}
	fc.Count++
	fc.LastFailedAt = now
	f.rows[id] = fc
	return fc, nil
}

func (f *rcFailures) Clear(_ context.Context, id uuid.UUID) error {
	if err := f.fail["Clear"]; err != nil {
		return err
	}
	delete(f.rows, id)
	return nil
}

func (f *rcFailures) DeleteStale(context.Context, time.Time) (int64, error) { return 0, nil }

// rcVerifier는 해시 "h(비밀번호)"와 일치하는지만 본다. 호출 수를 센다.
type rcVerifier struct {
	calls int
	err   error
}

func (v *rcVerifier) Verify(_ context.Context, password, encoded string) (ok, needsRehash bool, err error) {
	v.calls++
	if v.err != nil {
		return false, false, v.err
	}
	return encoded == auHash(password), false, nil
}

type rcEnv struct {
	r      *app.Recheck
	f      *rcFailures
	v      *rcVerifier
	clk    *clock.Fixed
	member domain.Member
}

func newRcEnv(t *testing.T) *rcEnv {
	t.Helper()
	f, v, clk := newRcFailures(), &rcVerifier{}, clock.NewFixed(auNow)
	su, err := domain.ValidateSignUp("kimtest", "kim@example.com", "표시", auPass, "Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	m := domain.NewPendingMember(uuid.NewV7(), su, auHash(auPass), auNow.Add(-time.Hour))
	m.Status = domain.StatusActive
	return &rcEnv{r: app.NewRecheck(app.RecheckDeps{Failures: f, Verifier: v, Clock: clk}), f: f, v: v, clk: clk, member: m}
}

func (e *rcEnv) check(t *testing.T, password string) error {
	t.Helper()
	outcome, err := e.r.Check(context.Background(), e.member, password)
	if err != nil {
		t.Fatalf("Check 인프라 오류: %v", err)
	}
	return outcome
}

// fails는 틀린 비밀번호를 n번 보낸다.
func (e *rcEnv) fails(t *testing.T, n int) {
	t.Helper()
	for range n {
		_ = e.check(t, auOther)
	}
}

func (e *rcEnv) count() int { return e.f.rows[e.member.ID].Count }

func rcRequireLocked(t *testing.T, label string, outcome error, after time.Duration) {
	t.Helper()
	var le app.CurrentPasswordLockedError
	if !errors.As(outcome, &le) {
		t.Fatalf("%s: outcome = %v, want CurrentPasswordLockedError", label, outcome)
	}
	if le.After != after || le.RetryAfter() != after {
		t.Fatalf("%s: After = %v (RetryAfter %v), want %v", label, le.After, le.RetryAfter(), after)
	}
}

func TestRecheckErrors_Q223_CodesAndKinds(t *testing.T) {
	incorrect := auAsCoded(t, app.ErrCurrentPasswordIncorrect)
	if incorrect.Code() != "CURRENT_PASSWORD_INCORRECT" || incorrect.Kind() != "forbidden" || incorrect.Error() == "" {
		t.Errorf("incorrect = %s %s %q", incorrect.Code(), incorrect.Kind(), incorrect.Error())
	}
	locked := app.CurrentPasswordLockedError{After: time.Minute}
	if locked.Code() != "CURRENT_PASSWORD_LOCKED" || locked.Kind() != "rate_limited" || locked.Error() == "" {
		t.Errorf("locked = %s %s %q", locked.Code(), locked.Kind(), locked.Error())
	}
	if app.RecheckFailureLimit != 5 || app.RecheckLockDuration != 15*time.Minute {
		t.Errorf("limit=%d duration=%v, want 5 and 15m", app.RecheckFailureLimit, app.RecheckLockDuration)
	}
}

func TestRecheck_Q223_FifthFailureIs403AndThen429(t *testing.T) {
	e := newRcEnv(t)
	for i := 1; i <= 5; i++ {
		if err := e.check(t, auOther); !errors.Is(err, app.ErrCurrentPasswordIncorrect) {
			t.Fatalf("%d번째 실패: outcome = %v, want ErrCurrentPasswordIncorrect(403)", i, err)
		}
		if e.count() != i {
			t.Fatalf("%d번째 실패 뒤 계수 = %d", i, e.count())
		}
	}
	verifyBefore := e.v.calls
	// 6번째부터 429이고 남은 시간은 마지막 실패 15분 뒤까지다.
	rcRequireLocked(t, "6번째(틀린 비밀번호)", e.check(t, auOther), 15*time.Minute)
	e.clk.Advance(4 * time.Minute)
	rcRequireLocked(t, "4분 뒤(틀린 비밀번호)", e.check(t, auOther), 11*time.Minute)
	if e.count() != 5 {
		t.Fatalf("잠금 중 시도가 계수를 올렸다: %d", e.count())
	}
	if e.v.calls != verifyBefore {
		t.Fatal("잠금 중에는 비밀번호를 검증하지 않아야 한다(판정은 확인 전)")
	}
}

func TestRecheck_Q223_LockRejectsTheCorrectPasswordToo(t *testing.T) {
	e := newRcEnv(t)
	e.fails(t, app.RecheckFailureLimit)
	rcRequireLocked(t, "올바른 비밀번호", e.check(t, auPass), app.RecheckLockDuration)
	if e.count() != 5 {
		t.Fatalf("잠금 중 올바른 비밀번호가 계수를 지웠다: %d", e.count())
	}
}

func TestRecheck_Q223_LockEndsExactlyAfterFifteenMinutes(t *testing.T) {
	t.Run("14분 59.999999999초에는 잠겨 있다", func(t *testing.T) {
		e := newRcEnv(t)
		e.fails(t, app.RecheckFailureLimit)
		e.clk.Advance(app.RecheckLockDuration - time.Nanosecond)
		rcRequireLocked(t, "정각 직전", e.check(t, auPass), time.Nanosecond)
	})
	t.Run("15분 정각에 풀리고 올바른 비밀번호는 계수를 지운다", func(t *testing.T) {
		e := newRcEnv(t)
		e.fails(t, app.RecheckFailureLimit)
		e.clk.Advance(app.RecheckLockDuration)
		if err := e.check(t, auPass); err != nil {
			t.Fatalf("정각 outcome = %v, want nil", err)
		}
		if _, ok := e.f.rows[e.member.ID]; ok {
			t.Fatal("성공했는데 계수가 남았다")
		}
	})
	t.Run("15분 뒤의 틀린 비밀번호는 1부터 다시 센다", func(t *testing.T) {
		e := newRcEnv(t)
		e.fails(t, app.RecheckFailureLimit)
		e.clk.Advance(app.RecheckLockDuration)
		if err := e.check(t, auOther); !errors.Is(err, app.ErrCurrentPasswordIncorrect) {
			t.Fatalf("outcome = %v, want ErrCurrentPasswordIncorrect", err)
		}
		if e.count() != 1 {
			t.Fatalf("계수 = %d, want 1", e.count())
		}
	})
}

func TestRecheck_Q223_SuccessResetsTheCount(t *testing.T) {
	e := newRcEnv(t)
	e.fails(t, app.RecheckFailureLimit-1)
	if err := e.check(t, auPass); err != nil {
		t.Fatalf("성공이어야 한다: %v", err)
	}
	if e.count() != 0 {
		t.Fatalf("성공 뒤 계수 = %d, want 0", e.count())
	}
	// 초기화됐으므로 4번 더 틀려도 잠기지 않는다.
	for i := range app.RecheckFailureLimit - 1 {
		if err := e.check(t, auOther); !errors.Is(err, app.ErrCurrentPasswordIncorrect) {
			t.Fatalf("%d번째: outcome = %v", i+1, err)
		}
	}
}

func TestRecheck_Q223_CountsAreKeyedByMember(t *testing.T) {
	e := newRcEnv(t)
	e.fails(t, app.RecheckFailureLimit)
	other := e.member
	other.ID = uuid.NewV7()
	if outcome, err := e.r.Check(context.Background(), other, auPass); err != nil || outcome != nil {
		t.Fatalf("다른 회원은 잠기지 않아야 한다: outcome=%v err=%v", outcome, err)
	}
}

func TestRecheck_NFR21_InfrastructureErrorsAreNotOutcomes(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name     string
		setup    func(e *rcEnv)
		password string
	}{
		{"계수 읽기", func(e *rcEnv) { e.f.fail["Get"] = boom }, auPass},
		{"검증", func(e *rcEnv) { e.v.err = boom }, auPass},
		{"실패 기록", func(e *rcEnv) { e.f.fail["Record"] = boom }, auOther},
		{"계수 지우기", func(e *rcEnv) { e.f.fail["Clear"] = boom }, auPass},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newRcEnv(t)
			tc.setup(e)
			outcome, err := e.r.Check(context.Background(), e.member, tc.password)
			if outcome != nil || !errors.Is(err, boom) {
				t.Fatalf("outcome=%v err=%v, want nil and boom", outcome, err)
			}
		})
	}
}
