package app

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/domain"
)

// WithdrawEvents는 탈퇴 이벤트 발행 포트다. 같은 트랜잭션에서 동기로 실행되고, 구독자가 실패하면 탈퇴 전체가 되돌아간다(ADR-08).
// 조립 루트가 member/api.MemberWithdrawn으로 바꿔 발행한다(DEP-02).
type WithdrawEvents interface {
	// MemberWithdrawn은 회원 탈퇴됨 이벤트를 발행한다. 공유·일정 컨텍스트가 자기 데이터를 정리한다(BR-07).
	MemberWithdrawn(ctx context.Context, memberID uuid.UUID, at time.Time) error
}

// LinkRecordLister는 회원의 링크 레코드 ID 조회 포트다. 대기 메일 작업은 링크 레코드 ID를 인자로 가지므로
// 링크를 지우기 전에 읽어 둔다. 구현은 postgres.LinkRepository다.
type LinkRecordLister interface {
	// IDsByMember는 회원의 링크 레코드 ID를 모두 돌려준다.
	IDsByMember(ctx context.Context, memberID uuid.UUID) ([]uuid.UUID, error)
}

// PendingMailCanceler는 대기 중인 메일 작업 취소 포트다. 업무 트랜잭션에서 실행한다(ADR-07).
// 구현은 postgres.MailJobRepository다.
type PendingMailCanceler interface {
	// CancelPending은 recordIDs(링크 레코드 ID 또는 회원 ID)를 대상으로 하는 실행 전 메일 작업을 취소하고 건수를 돌려준다.
	CancelPending(ctx context.Context, recordIDs []uuid.UUID, now time.Time) (int64, error)
}

// WithdrawalDeps는 Withdrawal의 의존이다.
type WithdrawalDeps struct {
	Tx              TxRunner
	Members         Members
	Sessions        Sessions
	Links           Links
	LinkIDs         LinkRecordLister
	MailRecords     MailRecords
	LoginFailures   LoginFailures
	RecheckFailures RecheckFailures
	MailJobs        PendingMailCanceler
	Recheck         *Recheck
	Events          WithdrawEvents
	Clock           Clock
}

// Withdrawal은 회원 탈퇴 유스케이스다(UC-04, FR-06, EP-24).
type Withdrawal struct{ d WithdrawalDeps }

// NewWithdrawal은 탈퇴 유스케이스를 만든다.
func NewWithdrawal(deps WithdrawalDeps) *Withdrawal { return &Withdrawal{d: deps} }

// WithdrawMember는 현재 비밀번호를 확인하고 회원을 탈퇴시킨다(EP-24, BR-07, Q-72, Q-79, Q-183, Q-188, Q-223).
//
// 판정 순서(API 설계 EP-24): 빈 값(REQUIRED) → 재확인 잠금(429) → 현재 비밀번호 틀림(403, 실패 수 +1). 재확인 결과는
// 오류여도 커밋돼야 하므로 판정 결과를 트랜잭션 밖에서 오류로 바꾼다.
//
// 처리 순서(아키텍처 5.5절, 데이터 모델 9.2절)는 하나의 트랜잭션 안에서 다음과 같다. 순서가 곧 규칙이다.
//  1. 재확인(자기 회원 행 FOR UPDATE 뒤)
//  2. MemberWithdrawn 발행: 공유 구독자 → 일정 구독자 순으로 동기 실행한다(실패하면 전체 롤백)
//  3. 로그인 식별자 외 정보 삭제와 WITHDRAWN 전환(회원 행 정리는 구독자 처리 뒤여야 한다, Q-188)
//  4. 세션·Refresh Token, 링크, 발송 기록, 로그인·재확인 실패 행 삭제(NFR-25, NFR-27)
//  5. 대기 중인 메일 작업 취소
func (w *Withdrawal) WithdrawMember(ctx context.Context, memberID uuid.UUID, password string) error {
	if password == "" {
		return domain.ValidatePassword("")
	}
	var outcome error
	err := w.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		outcome, err = w.withdraw(ctx, memberID, password)
		return err
	})
	if err != nil {
		return err
	}
	return outcome
}

// withdraw는 트랜잭션 안의 본체다. 재확인 실패는 outcome으로, 인프라 오류는 err로 돌려준다(err이면 롤백).
func (w *Withdrawal) withdraw(ctx context.Context, memberID uuid.UUID, password string) (outcome, err error) {
	now := w.d.Clock.Now()
	m, err := w.d.Members.Lock(ctx, memberID)
	if err != nil {
		return nil, fmt.Errorf("lock member: %w", err)
	}
	if !m.CanLogin() {
		return nil, fmt.Errorf("withdraw member: %w", domain.ErrInvalidTransition)
	}
	if outcome, err := w.d.Recheck.Check(ctx, m, password); err != nil || outcome != nil {
		return outcome, err
	}

	if err := w.d.Events.MemberWithdrawn(ctx, m.ID, now); err != nil {
		return nil, fmt.Errorf("publish member withdrawn: %w", err)
	}

	loginID := m.LoginID
	if err := m.Withdraw(now); err != nil {
		return nil, fmt.Errorf("withdraw member: %w", err)
	}
	if err := w.d.Members.Withdraw(ctx, m.ID, now); err != nil {
		return nil, fmt.Errorf("store withdrawn member: %w", err)
	}

	linkIDs, err := w.d.LinkIDs.IDsByMember(ctx, m.ID)
	if err != nil {
		return nil, fmt.Errorf("list member links: %w", err)
	}
	if err := w.deleteAuthData(ctx, m.ID, loginID); err != nil {
		return nil, err
	}
	if _, err := w.d.MailJobs.CancelPending(ctx, append(linkIDs, m.ID), now); err != nil {
		return nil, fmt.Errorf("cancel pending mail jobs: %w", err)
	}
	return nil, nil
}

// deleteAuthData는 인증 데이터와 실패 계수를 지운다(NFR-25, NFR-27, Q-183, Q-192).
func (w *Withdrawal) deleteAuthData(ctx context.Context, id uuid.UUID, loginID domain.LoginID) error {
	steps := []struct {
		name string
		run  func() error
	}{
		{"sessions", func() error { _, err := w.d.Sessions.DeleteByMember(ctx, id); return err }},
		{"links", func() error { _, err := w.d.Links.DeleteByMember(ctx, id); return err }},
		{"mail records", func() error { _, err := w.d.MailRecords.DeleteByMember(ctx, id); return err }},
		{"login failures", func() error { return w.d.LoginFailures.Clear(ctx, loginID) }},
		{"recheck failures", func() error { return w.d.RecheckFailures.Clear(ctx, id) }},
	}
	for _, s := range steps {
		if err := s.run(); err != nil {
			return fmt.Errorf("delete member %s: %w", s.name, err)
		}
	}
	return nil
}
