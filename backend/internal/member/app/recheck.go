package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tcalendar/backend/internal/member/domain"
)

// 현재 비밀번호 재확인 실패 잠금(Q-223, 데이터 모델 7.8절). 로그인 실패 잠금과 계수가 따로다.
const (
	// RecheckFailureLimit는 잠금이 걸리는 연속 실패 수다.
	RecheckFailureLimit = 5
	// RecheckLockDuration은 마지막 실패 뒤 잠금이 유지되는 시간이다.
	RecheckLockDuration = 15 * time.Minute
)

const (
	codeCurrentPasswordIncorrect = "CURRENT_PASSWORD_INCORRECT"
	codeCurrentPasswordLocked    = "CURRENT_PASSWORD_LOCKED"
)

// ErrCurrentPasswordIncorrect는 현재 비밀번호가 틀렸다는 뜻이다(403, 재확인 실패 수 1 증가, Q-223).
var ErrCurrentPasswordIncorrect error = AuthError{codeCurrentPasswordIncorrect, kindForbidden, "current password incorrect"}

// CurrentPasswordLockedError는 재확인 잠금이다(429 CURRENT_PASSWORD_LOCKED). After는 잠금이 풀릴 때까지 남은 시간이다.
// 잠금 중에도 로그인 세션은 유지된다(Q-223).
type CurrentPasswordLockedError struct{ After time.Duration }

// Error는 오류 설명이다.
func (CurrentPasswordLockedError) Error() string { return "current password locked" }

// Code는 API 오류 코드다.
func (CurrentPasswordLockedError) Code() string { return codeCurrentPasswordLocked }

// Kind는 오류 종류다.
func (CurrentPasswordLockedError) Kind() string { return kindRateLimited }

// RetryAfter는 잠금이 풀릴 때까지 남은 시간이다.
func (e CurrentPasswordLockedError) RetryAfter() time.Duration { return e.After }

// PasswordVerifier는 비밀번호 검증 포트다. 구현은 platform/auth.Hasher다.
type PasswordVerifier interface {
	// Verify는 일치 여부와 재해시 필요 여부를 돌려준다.
	Verify(ctx context.Context, password, encoded string) (ok, needsRehash bool, err error)
}

// RecheckDeps는 Recheck의 의존이다.
type RecheckDeps struct {
	Failures RecheckFailures
	Verifier PasswordVerifier
	Clock    Clock
}

// Recheck는 로그인한 회원의 현재 비밀번호 재확인이다(EP-22 비밀번호 변경, EP-23 이메일 변경, EP-24 탈퇴 공용, Q-223).
type Recheck struct{ d RecheckDeps }

// NewRecheck는 재확인 서비스를 만든다.
func NewRecheck(deps RecheckDeps) *Recheck { return &Recheck{d: deps} }

// Check는 현재 비밀번호를 확인한다. 호출자의 트랜잭션 안에서, 그 회원 행을 Members.Lock으로 잠근 뒤 불러야 한다
// (동시 시도가 잠금 한도를 넘지 않게 직렬화한다).
//
// 판정 순서: 잠금 중이면 올바른 비밀번호도 거부하고(CurrentPasswordLockedError), 틀리면 실패를 1 세고
// ErrCurrentPasswordIncorrect, 맞으면 계수를 지운다(재확인 실패 행 삭제).
//
// 판정 실패(outcome)는 실패 기록이 커밋돼야 하므로 인프라 오류(err)와 따로 돌려준다. 호출자는 outcome이 있어도
// 트랜잭션 함수에서 nil을 돌려주고 트랜잭션 밖에서 outcome을 돌려준다. err이면 롤백한다.
func (r *Recheck) Check(ctx context.Context, m domain.Member, password string) (outcome, err error) {
	now := r.d.Clock.Now()
	fc, err := r.d.Failures.Get(ctx, m.ID)
	switch {
	case err == nil:
		if locked, after := recheckLockState(fc, now); locked {
			return CurrentPasswordLockedError{After: after}, nil
		}
	case !errors.Is(err, ErrNotFound):
		return nil, fmt.Errorf("get recheck failure: %w", err)
	}
	ok, _, err := r.d.Verifier.Verify(ctx, password, m.PasswordHash)
	if err != nil {
		return nil, fmt.Errorf("verify current password: %w", err)
	}
	if !ok {
		if _, err := r.d.Failures.Record(ctx, m.ID, now); err != nil {
			return nil, fmt.Errorf("record recheck failure: %w", err)
		}
		return ErrCurrentPasswordIncorrect, nil
	}
	if err := r.d.Failures.Clear(ctx, m.ID); err != nil {
		return nil, fmt.Errorf("clear recheck failure: %w", err)
	}
	return nil, nil
}

// recheckLockState는 실패 계수가 잠금 상태인지와 풀릴 때까지 남은 시간을 돌려준다(데이터 모델 7.8절).
func recheckLockState(fc FailureCount, now time.Time) (locked bool, after time.Duration) {
	until := fc.LastFailedAt.Add(RecheckLockDuration)
	if fc.Count >= RecheckFailureLimit && now.Before(until) {
		return true, until.Sub(now)
	}
	return false, 0
}
