package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"uuid"

	"github.com/riverqueue/river"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	platformjobs "tcalendar/backend/internal/platform/jobs"
	"tcalendar/backend/internal/platform/mail"
)

// LinkIssuer는 링크 값을 발송 직전에 만들어 해시를 기록하는 유스케이스다. 구현은 app.MailJobs다.
type LinkIssuer interface {
	IssueLinkValue(ctx context.Context, recordID uuid.UUID) (app.LinkIssue, error)
}

// MessageSender는 메일 한 통을 SMTP로 제출한다. 구현은 platform/mail.Sender다.
type MessageSender interface {
	Send(ctx context.Context, m mail.Message) error
}

// MessageRenderer는 이름으로 템플릿을 채운다. 구현은 platform/mail.Templates다.
type MessageRenderer interface {
	Render(name string, data any) (subject, body string, err error)
}

// MailWorkerDeps는 MailWorker의 의존이다. Origin은 링크에 쓰는 공개 출처(TC_PUBLIC_ORIGIN)다.
type MailWorkerDeps struct {
	Links     LinkIssuer
	Sender    MessageSender
	Templates MessageRenderer
	Origin    string
	Clock     app.Clock
	Logger    *slog.Logger
}

// MailWorker는 메일 발송 작업을 처리한다(ADR-07, 아키텍처 7.6절).
//
// 링크 메일: 링크 레코드가 최신이고 유효할 때만 링크 값을 만들어 해시를 기록한 뒤 보낸다. 대체·사용·만료·삭제된 레코드는
// 보내지 않고 작업을 성공으로 끝낸다(재시도 없음, BR-09, Q-101). SMTP 실패는 오류로 돌려 River가 지수 백오프로 재시도한다.
// 재시도마다 새 값을 만들어 이전 해시를 덮어쓰므로 앞선 시도의 값은 쓸 수 없다. 레코드가 만료되면(재설정 30분, 인증 24시간)
// 다음 시도가 "보내지 않음"으로 끝나 재시도는 링크 유효 시간 안에서만 이뤄진다(Q-131).
//
// 안내 메일: 링크 값이 없다. 작업 등록 후 24시간이 지나면 재시도를 멈춘다(Q-131).
type MailWorker struct {
	river.WorkerDefaults[platformjobs.MailArgs]
	d MailWorkerDeps
}

// NewMailWorker는 메일 워커를 만든다.
func NewMailWorker(d MailWorkerDeps) *MailWorker {
	d.Origin = strings.TrimRight(d.Origin, "/")
	return &MailWorker{d: d}
}

// mailData는 템플릿에 채우는 값이다. 링크 값은 이 값에만 있고 저장·로그에 남지 않는다.
type mailData struct{ Link string }

// Work는 작업 한 건을 처리한다.
func (w *MailWorker) Work(ctx context.Context, job *river.Job[platformjobs.MailArgs]) error {
	args := job.Args
	if spec, ok := linkPath[args.MailType]; ok {
		return w.workLink(ctx, job, spec.path, spec.purpose)
	}
	if args.MailType == MailEmailInUseNotice {
		return w.workNotice(ctx, job)
	}
	w.d.Logger.Error("mail job has an unknown mail type", "job_id", job.ID, "mail_type", args.MailType)
	return river.JobCancel(errors.New("unknown mail type"))
}

func (w *MailWorker) workLink(ctx context.Context, job *river.Job[platformjobs.MailArgs], path string, want domain.LinkPurpose) error {
	issue, err := w.d.Links.IssueLinkValue(ctx, job.Args.RecordID)
	switch {
	case errors.Is(err, app.ErrLinkNotSendable):
		// 대체·사용·만료된 링크다. 보내지 않고 정상 종료한다(Q-101, Q-131).
		w.d.Logger.Info("mail skipped because the link is no longer current", "job_id", job.ID, "mail_type", job.Args.MailType)
		return nil
	case err != nil:
		return fmt.Errorf("issue link value: %w", err)
	}
	if issue.Purpose != want {
		return river.JobCancel(errors.New("link purpose does not match mail type"))
	}
	to := job.Args.To
	if to == "" {
		to = issue.TargetEmail
	}
	return w.send(ctx, job, to, w.d.Origin+path+"#"+issue.Value)
}

func (w *MailWorker) workNotice(ctx context.Context, job *river.Job[platformjobs.MailArgs]) error {
	if !w.d.Clock.Now().Before(job.CreatedAt.Add(noticeRetryWindow)) {
		w.d.Logger.Error("mail retry window has passed", "job_id", job.ID, "attempt", job.Attempt)
		return river.JobCancel(errors.New("notice retry window has passed"))
	}
	return w.send(ctx, job, job.Args.To, w.d.Origin+noticeLinkPath)
}

func (w *MailWorker) send(ctx context.Context, job *river.Job[platformjobs.MailArgs], to, link string) error {
	if to == "" {
		return river.JobCancel(errors.New("mail has no recipient"))
	}
	subject, body, err := w.d.Templates.Render(job.Args.MailType, mailData{Link: link})
	if err != nil {
		return river.JobCancel(fmt.Errorf("render mail: %w", err))
	}
	if err := w.d.Sender.Send(ctx, mail.Message{To: to, Subject: subject, TextBody: body}); err != nil {
		// 받는 주소와 링크 값은 오류 문자열과 로그에 남기지 않는다(OPS-06, NFR-28).
		w.d.Logger.Warn("mail send failed", "job_id", job.ID, "attempt", job.Attempt, "mail_type", job.Args.MailType)
		return fmt.Errorf("send mail: %w", err)
	}
	return nil
}
