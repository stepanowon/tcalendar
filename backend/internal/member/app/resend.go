package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/domain"
)

// MailRequestWindow는 메일 요청 제한을 세는 이동 창이다(Q-110, 데이터 모델 7.4절).
const MailRequestWindow = time.Hour

const codeEmailRequestLimited = "EMAIL_REQUEST_LIMITED"

// EmailRequestLimitedError는 가입당 최근 60분 3회 다시 보내기 한도에 닿았다는 뜻이다(429, Q-106, Q-110).
// After는 다음 요청이 가능해질 때까지 남은 시간이다: 창 안 가장 오래된 기록 + 60분 - 지금(2.9절).
// 주소를 쓰는 회원이 있든 없든 같은 값이다. httpx가 초로 올림하고 하한은 1초다.
type EmailRequestLimitedError struct{ After time.Duration }

// Error는 오류 설명이다.
func (EmailRequestLimitedError) Error() string { return "email request limited" }

// Code는 API 오류 코드다.
func (EmailRequestLimitedError) Code() string { return codeEmailRequestLimited }

// Kind는 오류 종류다.
func (EmailRequestLimitedError) Kind() string { return kindRateLimited }

// RetryAfter는 다음 요청이 가능해질 때까지 남은 시간이다.
func (e EmailRequestLimitedError) RetryAfter() time.Duration { return e.After }

// ResendDeps는 Resend의 의존이다. NewID가 nil이면 uuid.NewV7을 쓴다.
type ResendDeps struct {
	Tx            TxRunner
	Members       Members
	Links         Links
	MailRecords   MailRecords
	LoginFailures LoginFailures
	Hasher        AuthPasswordVerifier
	Mail          MailQueue
	Clock         Clock
	NewID         func() uuid.UUID
}

// Resend는 가입 인증 메일 다시 보내기 유스케이스다(UC-21, EP-11).
type Resend struct {
	d ResendDeps
	// notice는 안내 메일 분기(받는 계정 한도 확인, 작업 등록, 기록)를 가입과 같은 코드로 처리한다.
	notice *Signup
}

// NewResend는 다시 보내기 유스케이스를 만든다.
func NewResend(deps ResendDeps) *Resend {
	if deps.NewID == nil {
		deps.NewID = uuid.NewV7
	}
	return &Resend{d: deps, notice: NewSignup(SignupDeps{
		Tx: deps.Tx, Members: deps.Members, Links: deps.Links, MailRecords: deps.MailRecords,
		Mail: deps.Mail, Clock: deps.Clock, NewID: deps.NewID,
	})}
}

// ResendResult는 다시 보내기 응답에 쓸 값이다. 주소 사용 여부와 무관하게 같은 모양이다(BR-54).
type ResendResult struct {
	// Email은 그 가입에 입력한 이메일이다(저장된 표기 그대로, Q-115).
	Email string
}

// ResendSignupVerification은 인증 대기 가입의 인증 메일을 다시 보낸다(EP-11, BR-09, BR-54, Q-108, Q-110, Q-208).
//
// 판정 순서(API 설계 EP-11)
//  1. 빈 값은 REQUIRED 필드 오류다.
//  2. 로그인 실패 잠금(로그인과 같은 계수, Q-209)이면 LoginLockedError다. 비밀번호 확인 전에 판정한다.
//  3. 없는 식별자·탈퇴·기한 지난 가입·틀린 비밀번호는 실패로 세고 ErrInvalidCredentials다.
//  4. 올바른 비밀번호는 계수를 지운다. 활성 회원이면 domain.ErrAlreadyVerified다.
//  5. 가입 회원 행을 FOR UPDATE로 잠그고 최근 60분 SIGNUP_RESEND 기록이 3건이면 EmailRequestLimitedError다.
//     주소를 쓰는 회원이 있는지와 무관하게 같은 시점에 걸린다.
//  6. 이전 가입 인증 링크를 대체하고 SIGNUP_RESEND를 기록한다.
//  7. 그 시점에 이메일을 쓰는 활성 회원이 없으면 새 링크 레코드와 인증 메일 작업, 있으면 받는 계정 한도 안에서
//     안내 메일 작업을 등록한다(새 링크 없음).
//
// 실패 기록과 계수 삭제는 오류를 돌려줘도 커밋돼야 하므로 판정 결과를 트랜잭션 밖에서 오류로 바꾼다.
func (r *Resend) ResendSignupVerification(ctx context.Context, loginID, password string) (ResendResult, error) {
	loginID = strings.TrimSpace(loginID)
	var errs []error
	if loginID == "" {
		_, err := domain.NewLoginID("")
		errs = append(errs, err)
	}
	if password == "" {
		errs = append(errs, domain.ValidatePassword(""))
	}
	if len(errs) > 0 {
		return ResendResult{}, errors.Join(errs...)
	}

	var (
		res     ResendResult
		outcome error
	)
	err := r.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		res, outcome, err = r.resend(ctx, loginID, password)
		return err
	})
	if err != nil {
		return ResendResult{}, err
	}
	if outcome != nil {
		return ResendResult{}, outcome
	}
	return res, nil
}

// resend는 트랜잭션 안의 본체다. 도메인 판정 실패는 outcome으로, 인프라 오류는 err로 돌려준다(err이면 롤백).
func (r *Resend) resend(ctx context.Context, rawLoginID, password string) (res ResendResult, outcome, err error) {
	now := r.d.Clock.Now()
	m, outcome, err := r.authenticate(ctx, rawLoginID, password, now)
	if outcome != nil || err != nil {
		return ResendResult{}, outcome, err
	}

	// 자격 증명 확인 뒤 회원 행을 잠그고 상태를 다시 읽는다(동시 인증·정리 작업 경쟁).
	m, err = r.d.Members.Lock(ctx, m.ID)
	if errors.Is(err, ErrNotFound) {
		return ResendResult{}, ErrInvalidCredentials, nil
	}
	if err != nil {
		return ResendResult{}, nil, fmt.Errorf("lock member: %w", err)
	}
	switch {
	case m.Status == domain.StatusActive:
		return ResendResult{}, domain.ErrAlreadyVerified, nil
	case m.Status != domain.StatusPendingVerification || m.VerificationExpired(now):
		return ResendResult{}, ErrInvalidCredentials, nil
	}

	n, err := r.d.MailRecords.CountRecent(ctx, m.ID, MailSignupResend, now)
	if err != nil {
		return ResendResult{}, nil, fmt.Errorf("count resend requests: %w", err)
	}
	if n >= MailRequestLimit {
		oldest, err := r.d.MailRecords.OldestRecent(ctx, m.ID, MailSignupResend, now)
		if err != nil {
			return ResendResult{}, nil, fmt.Errorf("oldest resend request: %w", err)
		}
		// 가장 오래된 기록이 창(60분)을 벗어나면 세는 수가 줄어 다시 보낼 수 있다.
		return ResendResult{}, EmailRequestLimitedError{After: oldest.Add(MailRequestWindow).Sub(now)}, nil
	}
	if _, err := r.d.Links.SupersedeCurrent(ctx, m.ID, domain.LinkSignupVerification, now); err != nil {
		return ResendResult{}, nil, fmt.Errorf("supersede signup link: %w", err)
	}
	if err := r.d.MailRecords.Record(ctx, m.ID, MailSignupResend, now); err != nil {
		return ResendResult{}, nil, fmt.Errorf("record resend request: %w", err)
	}

	holder, err := r.d.Members.LockActiveByEmail(ctx, m.Email)
	switch {
	case errors.Is(err, ErrNotFound):
		err = r.sendVerification(ctx, m, now)
	case err != nil:
		err = fmt.Errorf("lock active member by email: %w", err)
	default:
		err = r.notice.sendInUseNotice(ctx, m, holder, now)
	}
	if err != nil {
		return ResendResult{}, nil, err
	}
	return ResendResult{Email: m.Email.String()}, nil, nil
}

// authenticate는 식별자와 비밀번호를 확인한다. 로그인과 같은 실패 계수를 쓴다(Q-208, Q-209).
// 인증 대기이거나 활성인 회원만 outcome 없이 돌아온다(활성 여부는 호출자가 잠근 뒤 판정한다).
func (r *Resend) authenticate(ctx context.Context, rawLoginID, password string, now time.Time) (m domain.Member, outcome, err error) {
	id, idErr := domain.NewLoginID(rawLoginID)
	formatOK := idErr == nil

	if formatOK {
		fc, err := r.d.LoginFailures.Get(ctx, id)
		switch {
		case err == nil:
			if locked, after := loginLockState(fc, now); locked {
				return domain.Member{}, LoginLockedError{After: after}, nil
			}
		case !errors.Is(err, ErrNotFound):
			return domain.Member{}, nil, fmt.Errorf("get login failure: %w", err)
		}
	}

	fail := func() (domain.Member, error, error) {
		if formatOK {
			if _, err := r.d.LoginFailures.Record(ctx, id, now); err != nil {
				return domain.Member{}, nil, fmt.Errorf("record login failure: %w", err)
			}
		}
		return domain.Member{}, ErrInvalidCredentials, nil
	}

	if !formatOK {
		r.d.Hasher.VerifyDummy(ctx, password)
		return fail()
	}
	m, err = r.d.Members.ByLoginID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		r.d.Hasher.VerifyDummy(ctx, password)
		return fail()
	}
	if err != nil {
		return domain.Member{}, nil, fmt.Errorf("get member by login id: %w", err)
	}
	// 탈퇴, 기한 지난 인증 대기 가입은 없는 식별자처럼 다룬다(BR-50, 2.11절).
	if m.Status == domain.StatusWithdrawn || m.VerificationExpired(now) || m.PasswordHash == "" {
		r.d.Hasher.VerifyDummy(ctx, password)
		return fail()
	}
	ok, _, err := r.d.Hasher.Verify(ctx, password, m.PasswordHash)
	if err != nil {
		return domain.Member{}, nil, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return fail()
	}
	if err := r.d.LoginFailures.Clear(ctx, id); err != nil {
		return domain.Member{}, nil, fmt.Errorf("clear login failure: %w", err)
	}
	return m, nil, nil
}

// sendVerification은 새 가입 인증 링크 레코드와 인증 메일 작업을 등록한다(BR-09). 링크 값은 워커가 만든다(NFR-28).
// 한도는 SIGNUP_RESEND 기록이 세므로 SIGNUP_VERIFICATION 기록은 남기지 않는다(데이터 모델 7.4절).
func (r *Resend) sendVerification(ctx context.Context, m domain.Member, now time.Time) error {
	link, err := domain.NewLink(domain.LinkSignupVerification, domain.Email{}, now)
	if err != nil {
		return fmt.Errorf("new signup link: %w", err)
	}
	rec, err := r.d.Links.Create(ctx, LinkRecord{ID: r.d.NewID(), MemberID: m.ID, Link: link})
	if err != nil {
		return fmt.Errorf("create signup link: %w", err)
	}
	if err := r.d.Mail.EnqueueMail(ctx, MailSignupVerification, rec.ID, m.Email.String()); err != nil {
		return fmt.Errorf("enqueue signup verification mail: %w", err)
	}
	return nil
}
