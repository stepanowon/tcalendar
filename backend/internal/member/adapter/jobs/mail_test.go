package jobs

// 메일 발송 워커 단위 시험(BE-12, ADR-07, NFR-28, BR-09, Q-101, Q-105, Q-131, Q-207, OPS-03, OPS-06).
// 링크 발급·발송·템플릿을 가짜로 바꿔 워커의 판정(보냄, 안 보냄, 재시도, 취소)과 로그를 본다.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/clock"
	platformjobs "tcalendar/backend/internal/platform/jobs"
	"tcalendar/backend/internal/platform/mail"
)

const (
	mjOrigin = "https://tcalendar.example"
	mjEmail  = "private.person@example.com"
)

var mjNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

// mjIssuer는 호출마다 새 링크 값(value-1, value-2, ...)을 돌려주는 가짜 LinkIssuer다.
type mjIssuer struct {
	mu      sync.Mutex
	calls   []uuid.UUID
	purpose domain.LinkPurpose
	target  string
	err     error
}

func (i *mjIssuer) IssueLinkValue(_ context.Context, id uuid.UUID) (app.LinkIssue, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.calls = append(i.calls, id)
	if i.err != nil {
		return app.LinkIssue{}, i.err
	}
	return app.LinkIssue{Value: fmt.Sprintf("value-%d", len(i.calls)), Purpose: i.purpose, TargetEmail: i.target}, nil
}

// mjSender는 보낸 메일을 모으고, errs의 앞에서부터 하나씩 꺼내 실패시키는 가짜 MessageSender다.
type mjSender struct {
	mu   sync.Mutex
	sent []mail.Message
	errs []error
}

func (s *mjSender) Send(_ context.Context, m mail.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.errs) > 0 {
		err := s.errs[0]
		s.errs = s.errs[1:]
		if err != nil {
			return err
		}
	}
	s.sent = append(s.sent, m)
	return nil
}

// mjRenderErr는 항상 실패하는 MessageRenderer다.
type mjRenderErr struct{}

func (mjRenderErr) Render(string, any) (string, string, error) {
	return "", "", errors.New("render boom")
}

// mjLog는 동시 쓰기에 안전한 로그 버퍼다.
type mjLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *mjLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *mjLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// records는 로그 줄을 JSON 객체로 읽는다.
func (l *mjLog) records(t *testing.T) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(l.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("로그 줄이 JSON이 아니다: %q", line)
		}
		out = append(out, m)
	}
	return out
}

type mjEnv struct {
	issuer *mjIssuer
	sender *mjSender
	log    *mjLog
	clk    *clock.Fixed
	worker *MailWorker
}

func newMjEnv(t *testing.T, origin string) *mjEnv {
	t.Helper()
	templates, err := ParseTemplates()
	if err != nil {
		t.Fatal(err)
	}
	e := &mjEnv{issuer: &mjIssuer{}, sender: &mjSender{}, log: &mjLog{}, clk: clock.NewFixed(mjNow)}
	e.worker = NewMailWorker(MailWorkerDeps{
		Links: e.issuer, Sender: e.sender, Templates: templates, Origin: origin, Clock: e.clk,
		Logger: slog.New(slog.NewJSONHandler(e.log, nil)),
	})
	return e
}

func mjJob(mailType string, to string, attempt int, created time.Time) *river.Job[platformjobs.MailArgs] {
	return &river.Job[platformjobs.MailArgs]{
		JobRow: &rivertype.JobRow{ID: 42, Attempt: attempt, CreatedAt: created},
		Args:   platformjobs.MailArgs{MailType: mailType, RecordID: uuid.NewV7(), To: to},
	}
}

func isCancel(err error) bool {
	var ce *rivertype.JobCancelError
	return errors.As(err, &ce)
}

func TestMailTypeFor_Q105_MapsEveryMailKind(t *testing.T) {
	tests := []struct {
		kind app.MailKind
		want string
	}{
		{app.MailSignupVerification, "verify_email"},
		{app.MailSignupResend, "verify_email"},
		{app.MailEmailChangeRequest, "verify_email_change"},
		{app.MailPasswordReset, "reset_password"},
		{app.MailEmailInUseNotice, "email_in_use_notice"},
	}
	for _, tt := range tests {
		t.Run("Q105_"+string(tt.kind), func(t *testing.T) {
			got, err := MailTypeFor(tt.kind)
			if err != nil || got != tt.want {
				t.Fatalf("MailTypeFor(%s) = %q, %v, want %q", tt.kind, got, err, tt.want)
			}
		})
	}
	for _, kind := range []app.MailKind{"", "UNKNOWN", "signup_verification"} {
		t.Run("Q105_unknown_"+string(kind), func(t *testing.T) {
			got, err := MailTypeFor(kind)
			if err == nil || got != "" {
				t.Fatalf("MailTypeFor(%q) = %q, %v, want error", kind, got, err)
			}
		})
	}
}

func TestMailWorker_Q207_LinkMailsCarryTheValueInTheFragment(t *testing.T) {
	tests := []struct {
		name     string
		origin   string
		mailType string
		purpose  domain.LinkPurpose
		to       string
		target   string
		wantTo   string
		wantLink string
		subject  string
	}{
		{"가입 인증", mjOrigin, MailVerifyEmail, domain.LinkSignupVerification, mjEmail, "", mjEmail,
			mjOrigin + "/verify-email#value-1", "[TCalendar] 이메일 인증을 완료해 주세요"},
		{"이메일 변경은 작업 인자의 받는 주소가 없으면 링크 레코드의 새 주소", mjOrigin, MailVerifyEmailChange, domain.LinkEmailChange, "", "new@example.com", "new@example.com",
			mjOrigin + "/verify-email-change#value-1", "[TCalendar] 새 이메일 주소를 인증해 주세요"},
		{"이메일 변경에 받는 주소가 있으면 그 주소", mjOrigin, MailVerifyEmailChange, domain.LinkEmailChange, "arg@example.com", "new@example.com", "arg@example.com",
			mjOrigin + "/verify-email-change#value-1", "[TCalendar] 새 이메일 주소를 인증해 주세요"},
		{"비밀번호 재설정", mjOrigin, MailResetPassword, domain.LinkPasswordReset, mjEmail, "", mjEmail,
			mjOrigin + "/reset-password#value-1", "[TCalendar] 비밀번호 재설정 링크"},
		{"출처 끝의 슬래시는 한 번만 쓴다", mjOrigin + "/", MailVerifyEmail, domain.LinkSignupVerification, mjEmail, "", mjEmail,
			mjOrigin + "/verify-email#value-1", "[TCalendar] 이메일 인증을 완료해 주세요"},
	}
	for _, tt := range tests {
		t.Run("Q207_"+tt.name, func(t *testing.T) {
			e := newMjEnv(t, tt.origin)
			e.issuer.purpose, e.issuer.target = tt.purpose, tt.target
			job := mjJob(tt.mailType, tt.to, 1, mjNow)

			if err := e.worker.Work(context.Background(), job); err != nil {
				t.Fatalf("Work = %v", err)
			}
			if len(e.issuer.calls) != 1 || e.issuer.calls[0] != job.Args.RecordID {
				t.Fatalf("링크 발급 호출 = %v, want 레코드 ID %v 한 번", e.issuer.calls, job.Args.RecordID)
			}
			if len(e.sender.sent) != 1 {
				t.Fatalf("발송 수 = %d, want 1", len(e.sender.sent))
			}
			m := e.sender.sent[0]
			if m.To != tt.wantTo || m.Subject != tt.subject {
				t.Errorf("메일 = To %q Subject %q, want %q %q", m.To, m.Subject, tt.wantTo, tt.subject)
			}
			if !strings.Contains(m.TextBody, tt.wantLink+"\n") {
				t.Errorf("본문에 링크 %q가 줄 끝까지 있어야 한다:\n%s", tt.wantLink, m.TextBody)
			}
			if n := strings.Count(m.TextBody, "value-1"); n != 1 {
				t.Errorf("링크 값이 본문에 %d번 나온다, want 1", n)
			}
		})
	}
}

func TestMailWorker_BR09_Q101_NotSendableLinkEndsWithoutSending(t *testing.T) {
	e := newMjEnv(t, mjOrigin)
	e.issuer.err = fmt.Errorf("wrapped: %w", app.ErrLinkNotSendable)

	for _, mt := range []string{MailVerifyEmail, MailVerifyEmailChange, MailResetPassword} {
		if err := e.worker.Work(context.Background(), mjJob(mt, mjEmail, 1, mjNow)); err != nil {
			t.Errorf("%s: Work = %v, want nil(성공 종료, 재시도 없음)", mt, err)
		}
	}
	if len(e.sender.sent) != 0 {
		t.Fatalf("발송 수 = %d, want 0", len(e.sender.sent))
	}
	logs := e.log.String()
	if strings.Contains(logs, mjEmail) {
		t.Errorf("로그에 이메일이 있다: %s", logs)
	}
}

func TestMailWorker_Q131_IssuerFailureIsRetriedNotCancelled(t *testing.T) {
	e := newMjEnv(t, mjOrigin)
	boom := errors.New("db down")
	e.issuer.err = boom
	err := e.worker.Work(context.Background(), mjJob(MailVerifyEmail, mjEmail, 1, mjNow))
	if !errors.Is(err, boom) || isCancel(err) {
		t.Fatalf("Work = %v, want 재시도할 수 있는 오류(취소 아님)", err)
	}
	if len(e.sender.sent) != 0 {
		t.Fatalf("발송 수 = %d, want 0", len(e.sender.sent))
	}
}

func TestMailWorker_Q131_RetryIssuesFreshValueEachAttempt(t *testing.T) {
	e := newMjEnv(t, mjOrigin)
	e.issuer.purpose = domain.LinkSignupVerification
	e.sender.errs = []error{errors.New("smtp 451 " + mjEmail), nil}
	job := mjJob(MailVerifyEmail, mjEmail, 1, mjNow)

	err := e.worker.Work(context.Background(), job)
	if err == nil || isCancel(err) {
		t.Fatalf("1회차 Work = %v, want 재시도할 오류", err)
	}
	job.Attempt = 2
	if err := e.worker.Work(context.Background(), job); err != nil {
		t.Fatalf("2회차 Work = %v", err)
	}
	if len(e.issuer.calls) != 2 {
		t.Fatalf("링크 발급 = %d회, want 2(시도마다 새 값)", len(e.issuer.calls))
	}
	if len(e.sender.sent) != 1 {
		t.Fatalf("성공한 발송 = %d, want 1", len(e.sender.sent))
	}
	body := e.sender.sent[0].TextBody
	if !strings.Contains(body, "#value-2\n") || strings.Contains(body, "value-1") {
		t.Errorf("재시도 메일은 두 번째 값만 담아야 한다:\n%s", body)
	}
}

func TestMailWorker_OPS06_SendFailureLogsOnlyJobIdAttemptAndMailType(t *testing.T) {
	e := newMjEnv(t, mjOrigin)
	e.issuer.purpose = domain.LinkSignupVerification
	e.sender.errs = []error{errors.New("smtp refused for " + mjEmail)}
	job := mjJob(MailVerifyEmail, mjEmail, 3, mjNow)

	err := e.worker.Work(context.Background(), job)
	if err == nil || isCancel(err) {
		t.Fatalf("Work = %v, want 재시도할 오류", err)
	}
	if strings.Contains(err.Error(), "value-1") {
		t.Errorf("오류 문자열에 링크 값이 있다: %v", err)
	}
	logs := e.log.String()
	for _, secret := range []string{mjEmail, "value-1", "private.person"} {
		if strings.Contains(logs, secret) {
			t.Errorf("로그에 %q가 있다: %s", secret, logs)
		}
	}
	recs := e.log.records(t)
	if len(recs) != 1 {
		t.Fatalf("로그 줄 = %d, want 1: %s", len(recs), logs)
	}
	allowed := map[string]bool{"time": true, "level": true, "msg": true, "job_id": true, "attempt": true, "mail_type": true}
	for k := range recs[0] {
		if !allowed[k] {
			t.Errorf("허용 목록 밖의 로그 키 %q", k)
		}
	}
	if recs[0]["job_id"] != float64(42) || recs[0]["attempt"] != float64(3) || recs[0]["mail_type"] != MailVerifyEmail {
		t.Errorf("로그 = %v", recs[0])
	}
}

func TestMailWorker_Q131_LinkPurposeMismatchCancels(t *testing.T) {
	e := newMjEnv(t, mjOrigin)
	e.issuer.purpose = domain.LinkPasswordReset
	err := e.worker.Work(context.Background(), mjJob(MailVerifyEmail, mjEmail, 1, mjNow))
	if !isCancel(err) {
		t.Fatalf("Work = %v, want JobCancel", err)
	}
	if len(e.sender.sent) != 0 {
		t.Fatalf("발송 수 = %d, want 0", len(e.sender.sent))
	}
}

func TestMailWorker_Q131_LinkMailWithoutRecipientCancels(t *testing.T) {
	e := newMjEnv(t, mjOrigin)
	e.issuer.purpose = domain.LinkSignupVerification // 받는 주소도 대상 이메일도 없다
	err := e.worker.Work(context.Background(), mjJob(MailVerifyEmail, "", 1, mjNow))
	if !isCancel(err) {
		t.Fatalf("Work = %v, want JobCancel", err)
	}
	if len(e.sender.sent) != 0 {
		t.Fatalf("발송 수 = %d, want 0", len(e.sender.sent))
	}
}

func TestMailWorker_Q131_UnknownMailTypeCancels(t *testing.T) {
	for _, mt := range []string{"", "newsletter", "VERIFY_EMAIL"} {
		t.Run("Q131_"+mt, func(t *testing.T) {
			e := newMjEnv(t, mjOrigin)
			err := e.worker.Work(context.Background(), mjJob(mt, mjEmail, 1, mjNow))
			if !isCancel(err) {
				t.Fatalf("Work = %v, want JobCancel", err)
			}
			if len(e.sender.sent) != 0 || len(e.issuer.calls) != 0 {
				t.Fatalf("발송 %d, 발급 %d, want 0, 0", len(e.sender.sent), len(e.issuer.calls))
			}
			if strings.Contains(e.log.String(), mjEmail) {
				t.Errorf("로그에 이메일이 있다: %s", e.log.String())
			}
		})
	}
}

func TestMailWorker_Q131_RenderFailureCancels(t *testing.T) {
	e := newMjEnv(t, mjOrigin)
	e.worker.d.Templates = mjRenderErr{}
	e.issuer.purpose = domain.LinkSignupVerification
	err := e.worker.Work(context.Background(), mjJob(MailVerifyEmail, mjEmail, 1, mjNow))
	if !isCancel(err) {
		t.Fatalf("Work = %v, want JobCancel(렌더 실패는 재시도해도 같다)", err)
	}
	if len(e.sender.sent) != 0 {
		t.Fatalf("발송 수 = %d, want 0", len(e.sender.sent))
	}
}

func TestMailWorker_Q108_NoticeMailHasNoLinkValue(t *testing.T) {
	e := newMjEnv(t, mjOrigin)
	job := mjJob(MailEmailInUseNotice, mjEmail, 1, mjNow)
	if err := e.worker.Work(context.Background(), job); err != nil {
		t.Fatalf("Work = %v", err)
	}
	if len(e.issuer.calls) != 0 {
		t.Fatalf("안내 메일은 링크 값을 만들지 않는다: 발급 %d회", len(e.issuer.calls))
	}
	if len(e.sender.sent) != 1 {
		t.Fatalf("발송 수 = %d, want 1", len(e.sender.sent))
	}
	m := e.sender.sent[0]
	if m.To != mjEmail || m.Subject != "[TCalendar] 이미 가입된 이메일입니다" {
		t.Errorf("메일 = %q %q", m.To, m.Subject)
	}
	if !strings.Contains(m.TextBody, "비밀번호 재설정: "+mjOrigin+"/forgot-password\n") || strings.Contains(m.TextBody, "#") {
		t.Errorf("안내 메일 본문:\n%s", m.TextBody)
	}
}

func TestMailWorker_Q131_NoticeRetryWindowIs24HoursFromJobCreation(t *testing.T) {
	tests := []struct {
		name       string
		clockAfter time.Duration
		wantCancel bool
	}{
		{"등록 직후", 0, false},
		{"24시간 1나노초 전", 24*time.Hour - 1, false},
		{"정확히 24시간", 24 * time.Hour, true},
		{"24시간 지남", 24*time.Hour + time.Second, true},
		{"사흘 뒤", 72 * time.Hour, true},
	}
	for _, tt := range tests {
		t.Run("Q131_"+tt.name, func(t *testing.T) {
			e := newMjEnv(t, mjOrigin)
			created := mjNow.Add(-time.Hour)
			e.clk.Set(created.Add(tt.clockAfter))
			err := e.worker.Work(context.Background(), mjJob(MailEmailInUseNotice, mjEmail, 5, created))
			if tt.wantCancel {
				if !isCancel(err) {
					t.Fatalf("Work = %v, want JobCancel", err)
				}
				if len(e.sender.sent) != 0 {
					t.Errorf("발송 수 = %d, want 0", len(e.sender.sent))
				}
				if strings.Contains(e.log.String(), mjEmail) {
					t.Errorf("로그에 이메일이 있다: %s", e.log.String())
				}
				return
			}
			if err != nil || len(e.sender.sent) != 1 {
				t.Fatalf("Work = %v, 발송 %d, want nil, 1", err, len(e.sender.sent))
			}
		})
	}
}

func TestMailWorker_Q131_NoticeWithoutRecipientCancelsAndSendFailureRetries(t *testing.T) {
	e := newMjEnv(t, mjOrigin)
	if err := e.worker.Work(context.Background(), mjJob(MailEmailInUseNotice, "", 1, mjNow)); !isCancel(err) {
		t.Fatalf("받는 사람 없음: Work = %v, want JobCancel", err)
	}
	e.sender.errs = []error{errors.New("smtp down")}
	err := e.worker.Work(context.Background(), mjJob(MailEmailInUseNotice, mjEmail, 1, mjNow))
	if err == nil || isCancel(err) {
		t.Fatalf("SMTP 실패: Work = %v, want 재시도할 오류", err)
	}
}

func TestParseTemplates_Q158_RendersFourMailsWithFixedWording(t *testing.T) {
	templates, err := ParseTemplates()
	if err != nil {
		t.Fatal(err)
	}
	const link = "https://tcalendar.example/x#LINKVALUE"
	tests := []struct {
		name    string
		subject string
		phrases []string
	}{
		{MailVerifyEmail, "[TCalendar] 이메일 인증을 완료해 주세요", []string{
			"TCalendar 가입이 요청되었습니다.", "24시간 안에", "한 번만 쓸 수 있습니다", "이메일 인증하기: " + link, "요청하지 않았다면 이 메일을 무시해 주세요."}},
		{MailVerifyEmailChange, "[TCalendar] 새 이메일 주소를 인증해 주세요", []string{
			"이 주소로 TCalendar 이메일 변경이 요청되었습니다.", "24시간 안에", "이메일이 바뀝니다", "이메일 변경 확인하기: " + link, "요청하지 않았다면 무시해 주세요. 아무것도 바뀌지 않습니다."}},
		{MailResetPassword, "[TCalendar] 비밀번호 재설정 링크", []string{
			"30분 안에", "한 번만 쓸 수 있고", "이전 링크는 쓸 수 없습니다", "비밀번호 재설정하기: " + link, "요청하지 않았다면 무시해 주세요. 비밀번호는 바뀌지 않습니다."}},
		{MailEmailInUseNotice, "[TCalendar] 이미 가입된 이메일입니다", []string{
			"이미 가입된 이메일입니다", "본인이 요청한 것이 아니면 이 메일을 무시해 주세요.", "비밀번호를 잊으셨다면", "비밀번호 재설정: " + link}},
	}
	for _, tt := range tests {
		t.Run("Q158_"+tt.name, func(t *testing.T) {
			subject, body, err := templates.Render(tt.name, mailData{Link: link})
			if err != nil {
				t.Fatal(err)
			}
			if subject != tt.subject {
				t.Errorf("제목 = %q, want %q", subject, tt.subject)
			}
			for _, p := range tt.phrases {
				if !strings.Contains(body, p) {
					t.Errorf("본문에 %q가 없다:\n%s", p, body)
				}
			}
			// 메일에는 비밀번호, 로그인 식별자, 계정 상태를 쓰지 않는다(와이어프레임 6.7절).
			for _, banned := range []string{"로그인 식별자", "인증 대기", "{{"} {
				if strings.Contains(body, banned) {
					t.Errorf("본문에 쓰면 안 되는 %q가 있다", banned)
				}
			}
			if strings.Count(body, "LINKVALUE") != 1 {
				t.Errorf("링크는 한 번만 나와야 한다:\n%s", body)
			}
		})
	}
}
