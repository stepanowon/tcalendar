package app

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/domain"
)

// MailRequestLimit은 받는 계정당 최근 60분 안내 메일 한도다(Q-110). 도달하면 응답은 그대로이고 메일만 등록하지 않는다.
const MailRequestLimit = 3

// TxRunner는 유스케이스 1개를 트랜잭션 1개로 묶는 실행기다(DEP-05). 구현은 platform/db.TxManager다.
type TxRunner interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// PasswordHasher는 비밀번호 해시 포트다(argon2id, ADR-11). 구현은 platform/auth.Hasher다.
type PasswordHasher interface {
	Hash(ctx context.Context, password string) (string, error)
}

// SecretHasher는 링크 값 같은 비밀의 저장용 해시 포트다(OPS-03). 구현은 platform/auth.HashSecret이다.
type SecretHasher interface {
	Hash(secret string) []byte
}

// MailQueue는 메일 작업 등록 포트다. 호출자의 트랜잭션에 등록한다(ADR-07, NFR-29).
// recordID는 SIGNUP_VERIFICATION이면 링크 레코드 ID, EMAIL_IN_USE_NOTICE이면 가입 회원 ID다. 링크 값은 담지 않는다(NFR-28).
type MailQueue interface {
	EnqueueMail(ctx context.Context, kind MailKind, recordID uuid.UUID, to string) error
}

// Events는 회원 컨텍스트가 내보내는 도메인 이벤트 발행 포트다. 같은 트랜잭션에서 동기로 실행된다(ADR-08).
// app은 member/api를 가져올 수 없어(DEP-02) 이벤트 값 대신 메서드로 받고, 조립 루트가 api 이벤트로 바꿔 발행한다.
type Events interface {
	// MemberActivated는 회원 활성화됨 이벤트를 발행한다(BR-10).
	MemberActivated(ctx context.Context, memberID uuid.UUID, at time.Time) error
}

// Clock은 현재 시각 포트다(PR-07).
type Clock interface {
	Now() time.Time
}

// SignupDeps는 Signup의 의존이다. NewID가 nil이면 uuid.NewV7을 쓴다.
type SignupDeps struct {
	Tx          TxRunner
	Members     Members
	Links       Links
	MailRecords MailRecords
	Hasher      PasswordHasher
	Secrets     SecretHasher
	Mail        MailQueue
	Events      Events
	Clock       Clock
	NewID       func() uuid.UUID
}

// Signup은 회원 가입(UC-01)과 가입 인증(UC-21) 유스케이스다.
type Signup struct{ d SignupDeps }

// NewSignup은 가입 유스케이스를 만든다.
func NewSignup(deps SignupDeps) *Signup {
	if deps.NewID == nil {
		deps.NewID = uuid.NewV7
	}
	return &Signup{d: deps}
}

// SignupInput은 가입 요청 입력이다(EP-10). 검증은 RegisterMember가 한다.
type SignupInput struct {
	LoginID     string
	Password    string
	Email       string
	DisplayName string
	TimeZone    string
}

// SignupResult는 가입 응답에 쓸 값이다. 이메일 사용 여부와 무관하게 같은 모양이다(2.11절, BR-54).
type SignupResult struct {
	LoginID string
	// Email은 입력한 이메일이다(앞뒤 공백만 제거, 대소문자 그대로, Q-115).
	Email string
	// TimeZone은 적용한 시간대다. 지원하지 않는 입력은 UTC다(Q-83).
	TimeZone string
	// TimeZoneFallback은 입력 시간대가 지원되지 않아 UTC로 바뀌었는지 나타낸다.
	TimeZoneFallback bool
}

// RegisterMember는 인증 대기 가입을 만든다(UC-01, BR-01, BR-02, BR-09, BR-50, BR-54).
//
// 입력 검증 실패는 식별자 사용 여부를 확인하기 전에 돌려준다(EP-10). 트랜잭션 안의 순서:
//  1. 같은 식별자의 기한 지난 인증 대기 가입 삭제
//  2. 인증 대기 가입 생성(식별자 충돌은 ErrLoginIDUnavailable)
//  3. 이메일을 쓰는 활성 회원 조회·잠금
//  4. 미사용: 링크 레코드 생성 → 인증 메일 작업 등록 → SIGNUP_VERIFICATION 기록
//     사용 중: 받는 계정 한도 확인 → (한도 안이면) 안내 메일 작업 등록 → EMAIL_IN_USE_NOTICE 기록
//
// 두 분기는 쓰기 3건(한도 초과 시 0건)과 읽기 1건으로 DB 작업 수가 같다(NFR-29).
func (s *Signup) RegisterMember(ctx context.Context, in SignupInput) (SignupResult, error) {
	su, err := domain.ValidateSignUp(in.LoginID, in.Email, in.DisplayName, in.Password, in.TimeZone)
	if err != nil {
		return SignupResult{}, err
	}
	// 비밀번호 해시는 비싸므로 트랜잭션 밖에서 한다. 두 분기가 모두 거친다.
	hash, err := s.d.Hasher.Hash(ctx, su.Password)
	if err != nil {
		return SignupResult{}, fmt.Errorf("hash password: %w", err)
	}

	err = s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		now := s.d.Clock.Now()
		if _, err := s.d.Members.DeleteExpiredPendingByLoginID(ctx, su.LoginID, now); err != nil {
			return fmt.Errorf("delete expired pending signup: %w", err)
		}
		m, err := s.d.Members.Create(ctx, domain.NewPendingMember(s.d.NewID(), su, hash, now))
		if err != nil {
			return fmt.Errorf("create pending member: %w", err)
		}
		holder, err := s.d.Members.LockActiveByEmail(ctx, su.Email)
		switch {
		case errors.Is(err, ErrNotFound):
			return s.sendVerification(ctx, m, now)
		case err != nil:
			return fmt.Errorf("lock active member by email: %w", err)
		}
		return s.sendInUseNotice(ctx, m, holder, now)
	})
	if err != nil {
		return SignupResult{}, err
	}
	return SignupResult{
		LoginID: su.LoginID.String(), Email: su.Email.String(),
		TimeZone: su.TimeZone, TimeZoneFallback: su.TimeZoneFallback,
	}, nil
}

// sendVerification은 이메일을 아무도 쓰지 않을 때 가입 인증 링크 레코드와 메일 작업을 등록한다(BR-09).
// 링크 값은 워커가 발송 직전에 만든다(NFR-28).
func (s *Signup) sendVerification(ctx context.Context, m domain.Member, now time.Time) error {
	link, err := domain.NewLink(domain.LinkSignupVerification, domain.Email{}, now)
	if err != nil {
		return fmt.Errorf("new signup link: %w", err)
	}
	rec, err := s.d.Links.Create(ctx, LinkRecord{ID: s.d.NewID(), MemberID: m.ID, Link: link})
	if err != nil {
		return fmt.Errorf("create signup link: %w", err)
	}
	if err := s.d.Mail.EnqueueMail(ctx, MailSignupVerification, rec.ID, m.Email.String()); err != nil {
		return fmt.Errorf("enqueue signup verification mail: %w", err)
	}
	if err := s.d.MailRecords.Record(ctx, m.ID, MailSignupVerification, now); err != nil {
		return fmt.Errorf("record signup verification mail: %w", err)
	}
	return nil
}

// sendInUseNotice는 다른 활성 회원이 이메일을 쓸 때 받는 계정 한도 안에서 안내 메일 작업을 등록한다(BR-54, Q-108, Q-110).
// 가입은 정상 가입처럼 만들어졌고 링크 레코드는 없다. 한도(최근 60분 3회)에 도달하면 작업·기록 없이 정상 응답이다.
func (s *Signup) sendInUseNotice(ctx context.Context, m, holder domain.Member, now time.Time) error {
	n, err := s.d.MailRecords.CountRecent(ctx, holder.ID, MailEmailInUseNotice, now)
	if err != nil {
		return fmt.Errorf("count in-use notices: %w", err)
	}
	if n >= MailRequestLimit {
		return nil
	}
	if err := s.d.Mail.EnqueueMail(ctx, MailEmailInUseNotice, m.ID, m.Email.String()); err != nil {
		return fmt.Errorf("enqueue in-use notice mail: %w", err)
	}
	if err := s.d.MailRecords.Record(ctx, holder.ID, MailEmailInUseNotice, now); err != nil {
		return fmt.Errorf("record in-use notice mail: %w", err)
	}
	return nil
}

// VerifySignup은 가입 인증 링크로 인증 대기 가입을 활성화한다(UC-21, BR-09, BR-10, BR-08).
// 링크를 조건부로 사용 처리하고 → 활성화하고 → MemberActivated를 같은 트랜잭션에서 발행한다. 토큰은 발급하지 않는다(Q-114).
// 만료·사용됨·대체됨·모르는 값·다른 용도·가입 기한 지남·이메일 선점은 모두 ErrLinkInvalid다(Q-163).
// 실패하면 트랜잭션이 되돌아가 링크와 가입은 그대로다.
func (s *Signup) VerifySignup(ctx context.Context, token string) error {
	if token == "" {
		return domain.ErrLinkInvalid
	}
	hash := s.d.Secrets.Hash(token)
	return s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		now := s.d.Clock.Now()
		rec, err := s.d.Links.Use(ctx, hash, domain.LinkSignupVerification, now)
		if err != nil {
			return linkInvalidIfAbsent(err, "use signup link")
		}
		if err := s.d.Members.Activate(ctx, rec.MemberID, now); err != nil {
			return linkInvalidIfAbsent(err, "activate member")
		}
		if err := s.d.Events.MemberActivated(ctx, rec.MemberID, now); err != nil {
			return fmt.Errorf("publish member activated: %w", err)
		}
		return nil
	})
}

// linkInvalidIfAbsent는 대상 없음·기대 상태 아님을 사유를 숨긴 LINK_INVALID로 바꾼다.
func linkInvalidIfAbsent(err error, op string) error {
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrNotUpdated) {
		return domain.ErrLinkInvalid
	}
	return fmt.Errorf("%s: %w", op, err)
}
