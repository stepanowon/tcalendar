package app

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/domain"
)

// 이메일 변경 요청 필드 이름(API 설계 EP-23).
const fieldNewEmail = "newEmail"

// EmailChangeDeps는 EmailChange의 의존이다. NewID가 nil이면 uuid.NewV7을 쓴다.
// Recheck는 EP-22·EP-24와 같은 인스턴스를 공유한다(Q-223).
type EmailChangeDeps struct {
	Tx          TxRunner
	Members     Members
	Links       Links
	MailRecords MailRecords
	Secrets     SecretHasher
	Mail        MailQueue
	Recheck     *Recheck
	Clock       Clock
	NewID       func() uuid.UUID
}

// EmailChange는 이메일 변경 요청(EP-23)과 변경 인증(EP-13) 유스케이스다(UC-23, FR-04, FR-08).
type EmailChange struct {
	d EmailChangeDeps
	// notice는 안내 메일 분기(받는 계정 한도 확인, 작업 등록, 기록)를 가입과 같은 코드로 처리한다.
	notice *Signup
}

// NewEmailChange는 이메일 변경 유스케이스를 만든다.
func NewEmailChange(deps EmailChangeDeps) *EmailChange {
	if deps.NewID == nil {
		deps.NewID = uuid.NewV7
	}
	return &EmailChange{d: deps, notice: NewSignup(SignupDeps{
		Tx: deps.Tx, Members: deps.Members, Links: deps.Links, MailRecords: deps.MailRecords,
		Mail: deps.Mail, Clock: deps.Clock, NewID: deps.NewID,
	})}
}

// RequestEmailChange는 로그인한 회원의 이메일 변경을 요청한다(EP-23, BR-08, BR-51, BR-54, Q-106, Q-107, Q-109, Q-110, Q-223).
//
// 판정 순서(API 설계 EP-23)
//  1. 새 주소 형식(newEmail)·현재 비밀번호 빈 값(currentPassword)은 필드 오류다.
//  2. 자기 회원 행을 FOR UPDATE로 잠근다(9.2절). 재확인 잠금이면 CurrentPasswordLockedError,
//     현재 비밀번호가 틀리면 ErrCurrentPasswordIncorrect다(재확인 실패 수만 센다. 요청 기록에는 세지 않는다).
//  3. 최근 60분 EMAIL_CHANGE_REQUEST 기록이 3건이면 EmailRequestLimitedError다. 새 주소 사용 여부와 무관하다.
//  4. 이전 변경 링크를 새 주소 사용 여부와 관계없이 대체하고(Q-109) 요청을 기록한다.
//  5. 새 주소를 쓰는 활성 회원이 없으면 변경 링크 레코드(대상 주소 포함)와 새 주소로 가는 인증 메일 작업을 등록한다.
//     있으면 변경 대기 없이 받는 계정 한도 안에서 안내 메일 작업만 등록한다(BR-54). 두 경우 응답은 같다.
//
// 인증 전까지 이메일은 기존 주소다(BR-51). 재확인 결과와 한도 판정은 오류여도 실패 기록이 커밋돼야 하므로
// 판정 결과를 트랜잭션 밖에서 오류로 바꾼다.
func (e *EmailChange) RequestEmailChange(ctx context.Context, memberID uuid.UUID, newEmail, currentPassword string) error {
	var errs []error
	email, err := domain.NewEmail(newEmail)
	if err != nil {
		errs = append(errs, renameField(err, fieldNewEmail))
	}
	if currentPassword == "" {
		errs = append(errs, renameField(domain.ValidatePassword(""), fieldCurrentPassword))
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	var outcome error
	err = e.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		outcome, err = e.request(ctx, memberID, email, currentPassword)
		return err
	})
	if err != nil {
		return err
	}
	return outcome
}

// request는 트랜잭션 안의 본체다. 도메인 판정 실패는 outcome으로, 인프라 오류는 err로 돌려준다(err이면 롤백).
func (e *EmailChange) request(ctx context.Context, memberID uuid.UUID, email domain.Email, password string) (outcome, err error) {
	now := e.d.Clock.Now()
	m, err := e.d.Members.Lock(ctx, memberID)
	if err != nil {
		return nil, fmt.Errorf("lock member: %w", err)
	}
	if !m.CanLogin() {
		return nil, fmt.Errorf("request email change: %w", domain.ErrInvalidTransition)
	}
	if outcome, err := e.d.Recheck.Check(ctx, m, password); err != nil || outcome != nil {
		return outcome, err
	}

	n, err := e.d.MailRecords.CountRecent(ctx, m.ID, MailEmailChangeRequest, now)
	if err != nil {
		return nil, fmt.Errorf("count email change requests: %w", err)
	}
	if n >= MailRequestLimit {
		oldest, err := e.d.MailRecords.OldestRecent(ctx, m.ID, MailEmailChangeRequest, now)
		if err != nil {
			return nil, fmt.Errorf("oldest email change request: %w", err)
		}
		return EmailRequestLimitedError{After: oldest.Add(MailRequestWindow).Sub(now)}, nil
	}
	if _, err := e.d.Links.SupersedeCurrent(ctx, m.ID, domain.LinkEmailChange, now); err != nil {
		return nil, fmt.Errorf("supersede email change link: %w", err)
	}
	if err := e.d.MailRecords.Record(ctx, m.ID, MailEmailChangeRequest, now); err != nil {
		return nil, fmt.Errorf("record email change request: %w", err)
	}

	holder, err := e.d.Members.LockActiveByEmail(ctx, email)
	switch {
	case errors.Is(err, ErrNotFound):
		return nil, e.sendVerification(ctx, m, email, now)
	case err != nil:
		return nil, fmt.Errorf("lock active member by email: %w", err)
	}
	// 안내 메일은 새 주소로 가고, 그 주소를 쓰는 회원이 한도를 센다. 받는 사람 표기만 새 주소로 바꿔 넘긴다.
	target := m
	target.Email = email
	return nil, e.notice.sendInUseNotice(ctx, target, holder, now)
}

// sendVerification은 새 주소를 대상으로 하는 변경 링크 레코드와 인증 메일 작업을 등록한다(BR-51). 링크 값은 워커가 만든다(NFR-28).
func (e *EmailChange) sendVerification(ctx context.Context, m domain.Member, email domain.Email, now time.Time) error {
	link, err := domain.NewLink(domain.LinkEmailChange, email, now)
	if err != nil {
		return fmt.Errorf("new email change link: %w", err)
	}
	rec, err := e.d.Links.Create(ctx, LinkRecord{ID: e.d.NewID(), MemberID: m.ID, Link: link})
	if err != nil {
		return fmt.Errorf("create email change link: %w", err)
	}
	if err := e.d.Mail.EnqueueMail(ctx, MailEmailChangeRequest, rec.ID, email.String()); err != nil {
		return fmt.Errorf("enqueue email change mail: %w", err)
	}
	return nil
}

// VerifyEmailChange는 새 주소로 간 링크로 회원 이메일을 바꾼다(EP-13, BR-08, BR-51, Q-109, Q-163).
// 만료·사용됨·대체됨·모르는 값·다른 용도·탈퇴·인증 시점의 이메일 선점은 모두 domain.ErrLinkInvalid이고 이메일은 기존 주소로 남는다.
// 토큰은 발급하지 않는다.
//
// 요청(RequestEmailChange)은 회원 행을 먼저 잠그고 링크를 대체한다. 인증이 링크를 먼저 사용 처리하고 회원 행을 쓰면
// 둘이 서로를 기다려 교착이 생기므로(데이터 모델 9장 잠금 순서), 링크 사용 전에 링크 소유 회원 행을 먼저 잠근다.
// 같은 새 주소로 동시에 인증하는 두 회원은 활성 이메일 유일 제약에서 하나만 성공한다(InTx가 LINK_INVALID로 바꾼다).
func (e *EmailChange) VerifyEmailChange(ctx context.Context, token string) error {
	if token == "" {
		return domain.ErrLinkInvalid
	}
	hash := e.d.Secrets.Hash(token)
	return e.d.Tx.InTx(ctx, func(ctx context.Context) error {
		now := e.d.Clock.Now()
		pending, err := e.d.Links.FindValid(ctx, hash, domain.LinkEmailChange, now)
		if err != nil {
			return linkInvalidIfAbsent(err, "find email change link")
		}
		m, err := e.d.Members.Lock(ctx, pending.MemberID)
		if err != nil {
			return linkInvalidIfAbsent(err, "lock member")
		}
		rec, err := e.d.Links.Use(ctx, hash, domain.LinkEmailChange, now)
		if err != nil {
			return linkInvalidIfAbsent(err, "use email change link")
		}
		if m.Status != domain.StatusActive || rec.TargetEmail.String() == "" {
			return domain.ErrLinkInvalid
		}
		if err := m.ChangeEmail(rec.TargetEmail); err != nil {
			return fmt.Errorf("change email: %w", err)
		}
		if err := e.d.Members.ChangeEmail(ctx, m.ID, rec.TargetEmail, now); err != nil {
			return linkInvalidIfAbsent(err, "store email")
		}
		return nil
	})
}
