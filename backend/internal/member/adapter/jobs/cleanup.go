package jobs

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/riverqueue/river"

	"tcalendar/backend/internal/member/app"
	platformjobs "tcalendar/backend/internal/platform/jobs"
)

// Purger는 주기 정리 유스케이스다. 구현은 app.MailJobs다.
type Purger interface {
	PurgeExpiredPending(ctx context.Context) (int64, error)
	PurgeStale(ctx context.Context) (app.DailyPurgeResult, error)
}

// PendingCleanupWorker는 기한이 지난 인증 대기 가입을 링크·발송 기록과 함께 지운다(UC-22, BR-50, Q-134).
type PendingCleanupWorker struct {
	river.WorkerDefaults[PendingCleanupArgs]
	purger Purger
	logger *slog.Logger
}

// Work는 정리를 한 번 실행한다.
func (w *PendingCleanupWorker) Work(ctx context.Context, job *river.Job[PendingCleanupArgs]) error {
	n, err := w.purger.PurgeExpiredPending(ctx)
	if err != nil {
		return fmt.Errorf("pending cleanup: %w", err)
	}
	w.logger.Info("expired pending signups purged", "job_id", job.ID, "deleted", n)
	return nil
}

// DailyCleanupWorker는 만료 링크·토큰(과 토큰 없는 세션)·60분 지난 발송 기록·15분 지난 실패 행을 지운다(ADR-04).
type DailyCleanupWorker struct {
	river.WorkerDefaults[DailyCleanupArgs]
	purger Purger
	logger *slog.Logger
}

// Work는 정리를 한 번 실행한다.
func (w *DailyCleanupWorker) Work(ctx context.Context, job *river.Job[DailyCleanupArgs]) error {
	res, err := w.purger.PurgeStale(ctx)
	if err != nil {
		return fmt.Errorf("daily cleanup: %w", err)
	}
	w.logger.Info("stale member rows purged", "job_id", job.ID,
		"links", res.Links, "tokens", res.Tokens, "sessions", res.Sessions,
		"mail_records", res.MailRecords, "login_failures", res.LoginFailures, "recheck_failures", res.RecheckFailures)
	return nil
}

// Deps는 member 워커 등록에 필요한 의존이다.
type Deps struct {
	Mail   MailWorkerDeps
	Purger Purger
}

// Register는 메일 워커와 주기 정리 워커를 workers에 등록한다.
func Register(workers *river.Workers, d Deps) error {
	if err := river.AddWorkerSafely(workers, NewMailWorker(d.Mail)); err != nil {
		return fmt.Errorf("register mail worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, &PendingCleanupWorker{purger: d.Purger, logger: d.Mail.Logger}); err != nil {
		return fmt.Errorf("register pending cleanup worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, &DailyCleanupWorker{purger: d.Purger, logger: d.Mail.Logger}); err != nil {
		return fmt.Errorf("register daily cleanup worker: %w", err)
	}
	return nil
}

// PeriodicJobs는 member 주기 작업 구성이다. 시작할 때 한 번 바로 실행하고 이후 간격마다 등록한다.
func PeriodicJobs() []platformjobs.PeriodicJob {
	return []platformjobs.PeriodicJob{
		{Name: "member_pending_cleanup", Interval: PendingCleanupInterval, Args: PendingCleanupArgs{}, RunOnStart: true},
		{Name: "member_daily_cleanup", Interval: DailyCleanupInterval, Args: DailyCleanupArgs{}, RunOnStart: true},
	}
}
