// Package jobs는 member 컨텍스트의 River 워커를 둔다. 메일 발송 워커와 회원 주기 정리 작업이다(ADR-04, ADR-07).
package jobs

import (
	"embed"
	"fmt"
	"io/fs"
	"time"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/mail"
)

// 메일 종류 문자열이다. platform/jobs.MailArgs.MailType 값이며 템플릿 이름과 같다.
const (
	// MailVerifyEmail은 가입 인증 메일이다(링크 레코드 ID가 RecordID).
	MailVerifyEmail = "verify_email"
	// MailVerifyEmailChange는 이메일 변경 인증 메일이다(링크 레코드 ID가 RecordID).
	MailVerifyEmailChange = "verify_email_change"
	// MailResetPassword는 비밀번호 재설정 메일이다(링크 레코드 ID가 RecordID).
	MailResetPassword = "reset_password"
	// MailEmailInUseNotice는 이미 가입된 이메일 안내 메일이다(가입 회원 ID가 RecordID, 링크 값 없음).
	MailEmailInUseNotice = "email_in_use_notice"
)

// MailTypeFor는 발송 기록 종류를 작업의 메일 종류 문자열로 바꾼다.
// 가입 인증 최초 발송(SIGNUP_VERIFICATION)과 다시 보내기(SIGNUP_RESEND)는 같은 가입 인증 메일이다.
func MailTypeFor(kind app.MailKind) (string, error) {
	switch kind {
	case app.MailSignupVerification, app.MailSignupResend:
		return MailVerifyEmail, nil
	case app.MailEmailChangeRequest:
		return MailVerifyEmailChange, nil
	case app.MailPasswordReset:
		return MailResetPassword, nil
	case app.MailEmailInUseNotice:
		return MailEmailInUseNotice, nil
	}
	return "", fmt.Errorf("member jobs: unknown mail kind %q", kind)
}

// linkPath는 링크 메일의 화면 경로다(API 설계 2.2절, Q-207). 링크 값은 프래그먼트로 붙는다.
var linkPath = map[string]struct {
	path    string
	purpose domain.LinkPurpose
}{
	MailVerifyEmail:       {"/verify-email", domain.LinkSignupVerification},
	MailVerifyEmailChange: {"/verify-email-change", domain.LinkEmailChange},
	MailResetPassword:     {"/reset-password", domain.LinkPasswordReset},
}

// noticeLinkPath는 이미 가입된 이메일 안내 메일의 비밀번호 재설정 요청 화면(SCR-05) 경로다. 링크 값은 없다.
const noticeLinkPath = "/forgot-password"

// noticeRetryWindow는 안내 메일을 재시도하는 최대 시간이다(Q-131).
const noticeRetryWindow = 24 * time.Hour

//go:embed templates/*.txt
var templateFS embed.FS

// ParseTemplates는 메일 템플릿 4종을 읽는다. 시작 시 한 번 부르며 오류는 조립 오류다.
func ParseTemplates() (*mail.Templates, error) {
	sub, err := fs.Sub(templateFS, "templates")
	if err != nil {
		return nil, fmt.Errorf("member jobs: templates: %w", err)
	}
	return mail.ParseTemplates(sub)
}

// 주기 작업 인자다. River 작업 종류 이름은 member_ 접두사를 쓴다.
type (
	// PendingCleanupArgs는 만료된 인증 대기 가입 정리(15분 주기) 작업 인자다.
	PendingCleanupArgs struct{}
	// DailyCleanupArgs는 만료 링크·토큰·발송 기록·실패 행 정리(매일) 작업 인자다.
	DailyCleanupArgs struct{}
)

// Kind는 River 작업 종류다.
func (PendingCleanupArgs) Kind() string { return "member_pending_cleanup" }

// Kind는 River 작업 종류다.
func (DailyCleanupArgs) Kind() string { return "member_daily_cleanup" }

// 주기 작업 간격이다(아키텍처 7.5절).
const (
	PendingCleanupInterval = 15 * time.Minute
	DailyCleanupInterval   = 24 * time.Hour
)
