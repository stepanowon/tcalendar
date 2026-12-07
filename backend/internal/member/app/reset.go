package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"tcalendar/backend/internal/member/domain"
)

// 비밀번호 재설정 요청 필드 이름(API 설계 EP-14).
const fieldLoginIDOrEmail = "loginIdOrEmail"

// ResetDeps는 PasswordReset의 의존이다. NewID가 nil이면 uuid.NewV7을 쓴다.
type ResetDeps struct {
	Tx              TxRunner
	Members         Members
	Links           Links
	MailRecords     MailRecords
	Sessions        Sessions
	LoginFailures   LoginFailures
	RecheckFailures RecheckFailures
	Hasher          PasswordHasher
	Secrets         SecretHasher
	Mail            MailQueue
	Clock           Clock
	NewID           func() uuid.UUID
}

// PasswordReset은 비밀번호 재설정 유스케이스다(UC-24, FR-09, EP-14~EP-16).
type PasswordReset struct{ d ResetDeps }

// NewPasswordReset은 재설정 유스케이스를 만든다.
func NewPasswordReset(deps ResetDeps) *PasswordReset {
	if deps.NewID == nil {
		deps.NewID = uuid.NewV7
	}
	return &PasswordReset{d: deps}
}

// RequestReset은 재설정 링크를 요청한다(EP-14, BR-52, BR-53, Q-102, Q-106).
//
// '@'가 있으면 이메일(ASCII 대소문자 무시), 없으면 로그인 식별자로 한 번 조회한다. 형식이 맞지 않는 값도 같은 조회 단계를
// 거쳐 "없음"이 된다(빈 값만 REQUIRED 필드 오류). 활성 회원이고 최근 60분 PASSWORD_RESET 기록이 3건 미만일 때만
// 회원 행 잠금 → 이전 링크 대체 → 새 링크 레코드 → 메일 작업 → 발송 기록을 한다. 그 밖의 모든 경우는 오류 없이 돌아가
// 호출자가 항상 같은 응답(202)을 낸다(2.11절, NFR-29). 한도는 대상 회원 기준이라 식별자 요청과 이메일 요청을 합산한다.
func (r *PasswordReset) RequestReset(ctx context.Context, loginIDOrEmail string) error {
	v := strings.TrimSpace(loginIDOrEmail)
	if v == "" {
		_, err := domain.NewLoginID("")
		return renameField(err, fieldLoginIDOrEmail)
	}
	return r.d.Tx.InTx(ctx, func(ctx context.Context) error {
		now := r.d.Clock.Now()
		found, ok, err := r.lookup(ctx, v)
		if err != nil || !ok {
			return err
		}
		// 조회 뒤 회원 행을 잠그고 상태를 다시 읽는다(탈퇴와 경쟁, 데이터 모델 7.4절·9.2절).
		m, err := r.d.Members.Lock(ctx, found.ID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock member: %w", err)
		}
		if m.Status != domain.StatusActive {
			return nil
		}
		n, err := r.d.MailRecords.CountRecent(ctx, m.ID, MailPasswordReset, now)
		if err != nil {
			return fmt.Errorf("count reset requests: %w", err)
		}
		if n >= MailRequestLimit {
			return nil
		}
		if _, err := r.d.Links.SupersedeCurrent(ctx, m.ID, domain.LinkPasswordReset, now); err != nil {
			return fmt.Errorf("supersede reset link: %w", err)
		}
		link, err := domain.NewLink(domain.LinkPasswordReset, domain.Email{}, now)
		if err != nil {
			return fmt.Errorf("new reset link: %w", err)
		}
		rec, err := r.d.Links.Create(ctx, LinkRecord{ID: r.d.NewID(), MemberID: m.ID, Link: link})
		if err != nil {
			return fmt.Errorf("create reset link: %w", err)
		}
		if err := r.d.Mail.EnqueueMail(ctx, MailPasswordReset, rec.ID, m.Email.String()); err != nil {
			return fmt.Errorf("enqueue reset mail: %w", err)
		}
		if err := r.d.MailRecords.Record(ctx, m.ID, MailPasswordReset, now); err != nil {
			return fmt.Errorf("record reset mail: %w", err)
		}
		return nil
	})
}

// lookup은 입력 한 번으로 회원을 찾는다. 없거나 형식이 틀리면 ok가 false다. 상태 판정은 호출자 몫이다.
func (r *PasswordReset) lookup(ctx context.Context, v string) (m domain.Member, ok bool, err error) {
	if strings.Contains(v, "@") {
		email, perr := domain.NewEmail(v)
		if perr != nil {
			return domain.Member{}, false, nil // 형식이 틀린 입력은 없는 계정과 같다(존재 비노출).
		}
		m, err = r.d.Members.ActiveByEmail(ctx, email)
	} else {
		id, perr := domain.NewLoginID(v)
		if perr != nil {
			return domain.Member{}, false, nil
		}
		m, err = r.d.Members.ByLoginID(ctx, id)
	}
	if errors.Is(err, ErrNotFound) {
		return domain.Member{}, false, nil
	}
	if err != nil {
		return domain.Member{}, false, fmt.Errorf("find member for reset: %w", err)
	}
	return m, true, nil
}

// CheckResetLink는 재설정 링크를 소모하지 않고 쓸 수 있는지 확인한다(EP-15, Q-207).
// 만료·사용됨·대체됨·모르는 값·다른 용도·활성이 아닌 회원은 모두 domain.ErrLinkInvalid다.
func (r *PasswordReset) CheckResetLink(ctx context.Context, token string) error {
	if token == "" {
		return domain.ErrLinkInvalid
	}
	hash := r.d.Secrets.Hash(token)
	return r.d.Tx.InTx(ctx, func(ctx context.Context) error {
		rec, err := r.d.Links.FindValid(ctx, hash, domain.LinkPasswordReset, r.d.Clock.Now())
		if err != nil {
			return linkInvalidIfAbsent(err, "find reset link")
		}
		m, err := r.d.Members.ByID(ctx, rec.MemberID)
		if err != nil {
			return linkInvalidIfAbsent(err, "get member")
		}
		if m.Status != domain.StatusActive {
			return domain.ErrLinkInvalid
		}
		return nil
	})
}

// CompleteReset은 유효한 링크로 새 비밀번호를 정한다(EP-16, BR-53, Q-79, Q-97, Q-107).
//
// 순서: 링크 조건부 사용 → 새 비밀번호 정책(그 회원의 로그인 식별자와 다름) → 해시 갱신 → 회원의 모든 세션 삭제 →
// 로그인 실패 행·재확인 실패 행 삭제. 한 트랜잭션이라 정책 위반이나 오류면 링크는 사용되지 않은 채로 남는다(Q-107).
// 링크를 쓸 수 없으면 domain.ErrLinkInvalid, 정책 위반은 newPassword 필드 오류다. 토큰은 발급하지 않는다.
//
// 요청(RequestReset)은 회원 행을 먼저 잠그고 링크를 대체한다. 완료가 링크를 먼저 사용 처리하고 회원 행을 쓰면 둘이 서로를
// 기다려 교착이 생기므로(데이터 모델 9장 잠금 순서), 링크 사용 전에 링크 소유 회원 행을 먼저 잠근다.
func (r *PasswordReset) CompleteReset(ctx context.Context, token, newPassword string) error {
	if token == "" {
		return domain.ErrLinkInvalid
	}
	hash := r.d.Secrets.Hash(token)
	return r.d.Tx.InTx(ctx, func(ctx context.Context) error {
		now := r.d.Clock.Now()
		pending, err := r.d.Links.FindValid(ctx, hash, domain.LinkPasswordReset, now)
		if err != nil {
			return linkInvalidIfAbsent(err, "find reset link")
		}
		m, err := r.d.Members.Lock(ctx, pending.MemberID)
		if err != nil {
			return linkInvalidIfAbsent(err, "lock member")
		}
		if _, err := r.d.Links.Use(ctx, hash, domain.LinkPasswordReset, now); err != nil {
			return linkInvalidIfAbsent(err, "use reset link")
		}
		if m.Status != domain.StatusActive {
			return domain.ErrLinkInvalid
		}
		if err := domain.ValidatePasswordFor(newPassword, m.LoginID); err != nil {
			return renameField(err, fieldNewPassword)
		}
		pwHash, err := r.d.Hasher.Hash(ctx, newPassword)
		if err != nil {
			return fmt.Errorf("hash password: %w", err)
		}
		if err := m.ChangePasswordHash(pwHash); err != nil {
			return fmt.Errorf("change password hash: %w", err)
		}
		if err := r.d.Members.ChangePasswordHash(ctx, m.ID, pwHash, now); err != nil {
			return linkInvalidIfAbsent(err, "store password hash")
		}
		if _, err := r.d.Sessions.DeleteByMember(ctx, m.ID); err != nil {
			return fmt.Errorf("delete sessions: %w", err)
		}
		if err := r.d.LoginFailures.Clear(ctx, m.LoginID); err != nil {
			return fmt.Errorf("clear login failures: %w", err)
		}
		if err := r.d.RecheckFailures.Clear(ctx, m.ID); err != nil {
			return fmt.Errorf("clear recheck failures: %w", err)
		}
		return nil
	})
}
