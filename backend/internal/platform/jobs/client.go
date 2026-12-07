package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"tcalendar/backend/internal/platform/db"
)

// CompletedRetention은 완료된 River 작업의 보존 기간이다(데이터 모델 7.7절, 아키텍처 7.5절).
const CompletedRetention = 24 * time.Hour

// PeriodicJob은 주기 작업 한 건의 구성이다. 인스턴스가 여럿이어도 River 리더 선출로 한 곳에서만 등록·실행된다.
type PeriodicJob struct {
	Name       string        // 주기 작업 식별자(중복 불가)
	Interval   time.Duration // 실행 간격
	Args       river.JobArgs // 매번 등록할 작업 인자
	RunOnStart bool          // 리더가 시작될 때 즉시 한 번 등록
}

// Client는 River 클라이언트 래퍼다.
type Client struct {
	rc         *river.Client[pgx.Tx]
	insertOnly bool
}

// NewClient는 기본 큐 하나로 River 클라이언트를 만든다. workers가 nil이면 작업을 등록만 하는 클라이언트다
// (Start·Stop은 아무 일도 하지 않는다). 작업 로그는 job_kind, job_id, attempt 같은 snake_case 키만 쓰고
// 받는 주소는 남기지 않는다(OPS-06).
func NewClient(pool *pgxpool.Pool, workers *river.Workers, periodic []PeriodicJob, logger *slog.Logger) (*Client, error) {
	if pool == nil {
		return nil, errors.New("jobs: pool is nil")
	}
	cfg := &river.Config{
		CompletedJobRetentionPeriod: CompletedRetention,
		Logger:                      logger,
	}
	if workers != nil {
		cfg.Workers = workers
		cfg.Queues = map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 10}}
		for _, p := range periodic {
			if p.Interval <= 0 || p.Args == nil {
				return nil, fmt.Errorf("jobs: periodic job %q needs a positive interval and args", p.Name)
			}
			args := p.Args
			cfg.PeriodicJobs = append(cfg.PeriodicJobs, river.NewPeriodicJob(
				river.PeriodicInterval(p.Interval),
				func() (river.JobArgs, *river.InsertOpts) { return args, nil },
				&river.PeriodicJobOpts{ID: p.Name, RunOnStart: p.RunOnStart},
			))
		}
	}
	rc, err := river.NewClient(riverpgxv5.New(pool), cfg)
	if err != nil {
		return nil, fmt.Errorf("jobs: new river client: %w", err)
	}
	return &Client{rc: rc, insertOnly: workers == nil}, nil
}

// Start는 작업 처리를 시작한다. 등록 전용 클라이언트면 아무 일도 하지 않는다.
func (c *Client) Start(ctx context.Context) error {
	if c.insertOnly {
		return nil
	}
	return c.rc.Start(ctx)
}

// Stop은 진행 중인 작업이 끝나기를 기다려 정상 종료한다. 등록 전용 클라이언트면 아무 일도 하지 않는다.
func (c *Client) Stop(ctx context.Context) error {
	if c.insertOnly {
		return nil
	}
	return c.rc.Stop(ctx)
}

// EnqueueTx는 ctx의 트랜잭션으로 작업을 등록한다. 업무 트랜잭션이 커밋될 때만 작업이 보이고 되돌리면 사라진다(ADR-07).
// 트랜잭션이 없으면 db.ErrNoTransaction이다.
func (c *Client) EnqueueTx(ctx context.Context, args river.JobArgs) error {
	tx, ok := db.TxFromContext(ctx)
	if !ok {
		return db.ErrNoTransaction
	}
	if _, err := c.rc.InsertTx(ctx, tx, args, nil); err != nil {
		return fmt.Errorf("jobs: enqueue %s: %w", args.Kind(), err)
	}
	return nil
}
