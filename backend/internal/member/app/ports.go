package app

import (
	"context"
	"errors"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/domain"
)

// 저장소 포트의 공통 규칙(DEP-02, DEP-05).
//   - 모든 메서드는 ctx의 트랜잭션에서 실행한다. 트랜잭션은 유스케이스(app 서비스)가 시작한다.
//   - 업무 시각은 인자로 받는다(Q-185). 저장소는 시계를 읽지 않는다.
//   - 조회 대상이 없으면 ErrNotFound, 기대 상태가 아니라 바뀐 행이 0건이면 ErrNotUpdated다.
//   - 제약 위반은 감싼 pgx 오류로 올라가며, 트랜잭션 경계(db.TxManager.InTx)가 등록된 표로 도메인 오류로 바꾼다(CODE-06).
var (
	// ErrNotFound는 조회·잠금·조건부 읽기 대상이 없다는 뜻이다.
	ErrNotFound = errors.New("member: not found")
	// ErrNotUpdated는 기대 상태를 조건에 둔 갱신이 0행에 닿았다는 뜻이다. 이미 처리됐거나 기한이 지났다(AC-60).
	ErrNotUpdated = errors.New("member: no row in the expected state")
)

// MailKind는 메일 요청 제한을 세는 발송 기록의 종류다(데이터 모델 3.4절). 문자열은 DB와 같다.
type MailKind string

// 발송 기록 종류.
const (
	MailSignupVerification MailKind = "SIGNUP_VERIFICATION"
	MailSignupResend       MailKind = "SIGNUP_RESEND"
	MailEmailChangeRequest MailKind = "EMAIL_CHANGE_REQUEST"
	MailPasswordReset      MailKind = "PASSWORD_RESET"
	MailEmailInUseNotice   MailKind = "EMAIL_IN_USE_NOTICE"
)

// LinkRecord는 저장된 링크 레코드다. 링크 값은 모르고 해시만 있다(NFR-28). 해시는 워커가 기록하기 전에는 nil이다.
type LinkRecord struct {
	ID        uuid.UUID
	MemberID  uuid.UUID
	TokenHash []byte
	domain.Link
}

// FailureCount는 연속 실패 계수다(로그인 실패 NFR-22, 재확인 실패 Q-192). 잠금 판정은 호출자가 한다.
type FailureCount struct {
	Count        int
	LastFailedAt time.Time
}

// Session은 로그인 1회에 만든 세션이다(ADR-10).
type Session struct {
	ID        uuid.UUID
	MemberID  uuid.UUID
	CreatedAt time.Time
}

// RefreshToken은 저장된 Refresh Token 행이다. 해시만 있다(NFR-23). 현재 토큰은 RotatedAt이 nil이다.
type RefreshToken struct {
	ID        uuid.UUID
	SessionID uuid.UUID
	MemberID  uuid.UUID
	TokenHash []byte
	IssuedAt  time.Time
	ExpiresAt time.Time
	RotatedAt *time.Time
}

// Members는 회원 저장소 포트다.
type Members interface {
	// Create는 인증 대기 가입을 저장한다(m.RegisteredAt이 가입 시각). 같은 식별자는 LOGIN_ID_UNAVAILABLE이 된다(BR-02).
	Create(ctx context.Context, m domain.Member) (domain.Member, error)
	// ByID는 회원을 읽는다. 상태와 무관하다(매 요청 상태 확인). 없으면 ErrNotFound.
	ByID(ctx context.Context, id uuid.UUID) (domain.Member, error)
	// ByLoginID는 식별자로 회원을 읽는다. 기한 지난 인증 대기 판정은 호출자 몫이다(BR-50). 없으면 ErrNotFound.
	ByLoginID(ctx context.Context, loginID domain.LoginID) (domain.Member, error)
	// ActiveByEmail은 이메일 키가 같은 활성 회원을 읽는다(BR-08). 없으면 ErrNotFound.
	ActiveByEmail(ctx context.Context, email domain.Email) (domain.Member, error)
	// LockActiveByEmail은 ActiveByEmail에 FOR UPDATE를 건다(받는 계정 한도 확인용, 데이터 모델 7.4절).
	LockActiveByEmail(ctx context.Context, email domain.Email) (domain.Member, error)
	// Lock은 자기 회원 행에 FOR UPDATE를 건다(탈퇴·다시 보내기·이메일 변경 요청·시간대 변경). 없으면 ErrNotFound.
	Lock(ctx context.Context, id uuid.UUID) (domain.Member, error)
	// LockShared는 회원 행에 FOR SHARE를 건다(다른 컨텍스트 쓰기 전 ACTIVE 확인, BR-07). 없으면 ErrNotFound.
	LockShared(ctx context.Context, id uuid.UUID) (domain.Member, error)

	// DeleteExpiredPendingByLoginID는 같은 식별자의 기한 지난 인증 대기 가입을 지운다(BR-50). 지웠으면 true.
	DeleteExpiredPendingByLoginID(ctx context.Context, loginID domain.LoginID, now time.Time) (bool, error)
	// DeleteExpiredPending은 기한 지난 인증 대기 가입을 모두 지우고 건수를 돌려준다(UC-22).
	DeleteExpiredPending(ctx context.Context, now time.Time) (int64, error)

	// Activate는 기한 안의 인증 대기 회원을 ACTIVE로 바꾼다. 아니면 ErrNotUpdated.
	// 활성 이메일이 겹치면 인증 실패(LINK_INVALID)가 된다(BR-08).
	Activate(ctx context.Context, id uuid.UUID, now time.Time) error
	// ChangeEmail은 활성 회원의 이메일을 바꾼다. 겹치면 LINK_INVALID(BR-08). 활성이 아니면 ErrNotUpdated.
	ChangeEmail(ctx context.Context, id uuid.UUID, email domain.Email, now time.Time) error
	// ChangePasswordHash는 활성 회원의 비밀번호 해시를 바꾼다. 활성이 아니면 ErrNotUpdated.
	ChangePasswordHash(ctx context.Context, id uuid.UUID, hash string, now time.Time) error
	// ChangeDisplayName은 활성 회원의 표시 이름을 바꾼다. 활성이 아니면 ErrNotUpdated.
	ChangeDisplayName(ctx context.Context, id uuid.UUID, name domain.DisplayName, now time.Time) error
	// ChangeTimeZone은 활성 회원의 시간대를 바꾼다. 활성이 아니면 ErrNotUpdated.
	ChangeTimeZone(ctx context.Context, id uuid.UUID, timeZone string, now time.Time) error
	// Withdraw는 활성 회원을 WITHDRAWN으로 바꾸고 식별자 외 정보를 지운다(BR-07). 활성이 아니면 ErrNotUpdated.
	Withdraw(ctx context.Context, id uuid.UUID, now time.Time) error
}

// Links는 인증·재설정 링크 레코드 저장소 포트다.
type Links interface {
	// Create는 값 없는 링크 레코드를 저장한다. 레코드는 domain.NewLink가 만든 용도·발급 시각·대상 이메일을 담는다.
	Create(ctx context.Context, rec LinkRecord) (LinkRecord, error)
	// SupersedeCurrent는 같은 회원·용도의 살아 있는 링크를 새 요청으로 무효로 하고 건수를 돌려준다(Q-101).
	SupersedeCurrent(ctx context.Context, memberID uuid.UUID, purpose domain.LinkPurpose, now time.Time) (int64, error)
	// RecordTokenHash는 살아 있고 만료 전인 레코드에만 해시를 기록한다(발송 직전, Q-131). 아니면 ErrNotFound.
	RecordTokenHash(ctx context.Context, id uuid.UUID, hash []byte, now time.Time) (LinkRecord, error)
	// FindValid는 해시와 용도가 맞는 유효 링크를 사용하지 않고 읽는다. 없으면 ErrNotFound.
	FindValid(ctx context.Context, hash []byte, purpose domain.LinkPurpose, now time.Time) (LinkRecord, error)
	// Use는 유효 링크를 1회용으로 사용 처리한다. 무효·만료·사용됨·대체됨은 ErrNotFound다(호출자가 LINK_INVALID로 바꾼다).
	Use(ctx context.Context, hash []byte, purpose domain.LinkPurpose, now time.Time) (LinkRecord, error)
	// DeleteByMember는 회원의 링크를 모두 지운다(탈퇴).
	DeleteByMember(ctx context.Context, memberID uuid.UUID) (int64, error)
	// DeleteExpired는 만료된 링크를 지운다(매일).
	DeleteExpired(ctx context.Context, now time.Time) (int64, error)
}

// MailRecords는 메일 요청 제한(최근 60분)용 발송 기록 저장소 포트다.
type MailRecords interface {
	// CountRecent는 회원·종류별 최근 60분 기록 수를 센다. 호출 전 기준 회원 행을 Lock해야 한다(Q-133).
	CountRecent(ctx context.Context, memberID uuid.UUID, kind MailKind, now time.Time) (int, error)
	// OldestRecent는 회원·종류별 최근 60분 창 안 가장 오래된 기록 시각을 돌려준다(429 Retry-After 계산). 없으면 ErrNotFound.
	OldestRecent(ctx context.Context, memberID uuid.UUID, kind MailKind, now time.Time) (time.Time, error)
	// Record는 발송 기록을 남긴다. 메일 작업 등록과 같은 트랜잭션에서 부른다(NFR-29).
	Record(ctx context.Context, memberID uuid.UUID, kind MailKind, now time.Time) error
	// DeleteByMember는 회원의 기록을 모두 지운다(탈퇴).
	DeleteByMember(ctx context.Context, memberID uuid.UUID) (int64, error)
	// DeleteOld는 60분 지난 기록을 지운다(매일).
	DeleteOld(ctx context.Context, now time.Time) (int64, error)
}

// LoginFailures는 로그인 식별자별 실패 잠금 저장소 포트다(NFR-22).
type LoginFailures interface {
	// Get은 실패 계수를 읽는다. 행이 없으면 ErrNotFound(실패 0회). 잠금 판정은 호출자 몫이다.
	Get(ctx context.Context, loginID domain.LoginID) (FailureCount, error)
	// Record는 실패 1회를 원자적으로 센다. 마지막 실패 15분 뒤의 실패는 1부터다(Q-190).
	Record(ctx context.Context, loginID domain.LoginID, now time.Time) (FailureCount, error)
	// Clear는 로그인 성공·재설정 완료·탈퇴 때 실패 행을 지운다.
	Clear(ctx context.Context, loginID domain.LoginID) error
	// DeleteStale은 마지막 실패 15분 지난 행을 지운다(매일).
	DeleteStale(ctx context.Context, now time.Time) (int64, error)
}

// RecheckFailures는 회원별 현재 비밀번호 재확인 실패 잠금 저장소 포트다(Q-192, Q-223).
type RecheckFailures interface {
	// Get은 실패 계수를 읽는다. 행이 없으면 ErrNotFound(실패 0회).
	Get(ctx context.Context, memberID uuid.UUID) (FailureCount, error)
	// Record는 실패 1회를 원자적으로 센다. 마지막 실패 15분 뒤의 실패는 1부터다.
	Record(ctx context.Context, memberID uuid.UUID, now time.Time) (FailureCount, error)
	// Clear는 올바른 비밀번호·재설정 완료·탈퇴 때 실패 행을 지운다.
	Clear(ctx context.Context, memberID uuid.UUID) error
	// DeleteStale은 마지막 실패 15분 지난 행을 지운다(매일).
	DeleteStale(ctx context.Context, now time.Time) (int64, error)
}

// Sessions는 로그인 세션과 Refresh Token 저장소 포트다(ADR-10, NFR-23).
type Sessions interface {
	// Create는 세션을 저장한다(s.CreatedAt이 시각).
	Create(ctx context.Context, s Session) (Session, error)
	// IssueToken은 세션의 현재 Refresh Token 행을 저장한다(해시만, 수명 336시간). 세션에 현재 토큰이 있으면 회전 먼저다.
	IssueToken(ctx context.Context, sessionID uuid.UUID, hash []byte, now time.Time) (RefreshToken, error)
	// LockToken은 해시로 토큰 행에 FOR UPDATE를 건다. 현재·만료·재사용 판정은 호출자 몫이다. 없으면 ErrNotFound.
	LockToken(ctx context.Context, hash []byte) (RefreshToken, error)
	// RotateToken은 현재이고 만료 전인 토큰만 회전 표시한다. 아니면 ErrNotUpdated.
	RotateToken(ctx context.Context, tokenID uuid.UUID, now time.Time) error
	// Delete는 회원의 세션 하나를 지운다(토큰은 함께). 지웠으면 true(로그아웃·재사용 감지).
	Delete(ctx context.Context, sessionID, memberID uuid.UUID) (bool, error)
	// DeleteOthers는 현재 세션 외 회원의 세션을 지운다(비밀번호 변경).
	DeleteOthers(ctx context.Context, memberID, currentSessionID uuid.UUID) (int64, error)
	// DeleteByMember는 회원의 세션을 모두 지운다(비밀번호 재설정·탈퇴).
	DeleteByMember(ctx context.Context, memberID uuid.UUID) (int64, error)
	// DeleteExpiredTokens는 만료 토큰을 지운다(매일). 이어서 DeleteSessionsWithoutTokens를 부른다.
	DeleteExpiredTokens(ctx context.Context, now time.Time) (int64, error)
	// DeleteSessionsWithoutTokens는 토큰이 남지 않은 세션을 지운다(매일).
	DeleteSessionsWithoutTokens(ctx context.Context) (int64, error)
}
