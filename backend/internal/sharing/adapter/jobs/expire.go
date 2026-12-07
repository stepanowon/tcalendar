// Package jobs는 sharing 컨텍스트의 River 워커를 둔다. 기한 지난 공유 요청 만료 주기 작업이다(UC-18, ADR-04, 아키텍처 7.5절).
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	platformjobs "tcalendar/backend/internal/platform/jobs"
)

// ExpireRequestsArgs는 기한 지난 공유 요청 만료(5분 주기) 작업 인자다.
type ExpireRequestsArgs struct{}

// Kind는 River 작업 종류다.
func (ExpireRequestsArgs) Kind() string { return "sharing_request_expiry" }

// ExpireRequestsInterval은 만료 작업 간격이다(아키텍처 7.5절).
const ExpireRequestsInterval = 5 * time.Minute

// Expirer는 일괄 만료 유스케이스다. 구현은 app.RequestExpirer다.
type Expirer interface {
	ExpireOverdue(ctx context.Context) (int64, error)
}

// ExpireRequestsWorker는 기한 지난 대기 공유 요청을 EXPIRED로 바꾼다(UC-18, BR-35, Q-185).
type ExpireRequestsWorker struct {
	river.WorkerDefaults[ExpireRequestsArgs]
	expirer Expirer
	logger  *slog.Logger
}

// NewExpireRequestsWorker는 만료 워커를 만든다.
func NewExpireRequestsWorker(expirer Expirer, logger *slog.Logger) *ExpireRequestsWorker {
	return &ExpireRequestsWorker{expirer: expirer, logger: logger}
}

// Work는 만료를 한 번 실행한다. 실패는 River가 재시도한다.
func (w *ExpireRequestsWorker) Work(ctx context.Context, job *river.Job[ExpireRequestsArgs]) error {
	n, err := w.expirer.ExpireOverdue(ctx)
	if err != nil {
		return fmt.Errorf("expire share requests: %w", err)
	}
	w.logger.Info("overdue share requests expired", "job_id", job.ID, "expired", n)
	return nil
}

// Register는 만료 워커를 workers에 등록한다.
func Register(workers *river.Workers, expirer Expirer, logger *slog.Logger) error {
	if err := river.AddWorkerSafely(workers, NewExpireRequestsWorker(expirer, logger)); err != nil {
		return fmt.Errorf("register expire share requests worker: %w", err)
	}
	return nil
}

// PeriodicJobs는 sharing 주기 작업 구성이다. 시작할 때 한 번 바로 실행하고 이후 5분마다 등록한다.
func PeriodicJobs() []platformjobs.PeriodicJob {
	return []platformjobs.PeriodicJob{
		{Name: "sharing_request_expiry", Interval: ExpireRequestsInterval, Args: ExpireRequestsArgs{}, RunOnStart: true},
	}
}
