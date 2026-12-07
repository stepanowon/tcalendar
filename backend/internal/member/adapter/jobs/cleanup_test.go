package jobs

// 주기 정리 워커·등록·주기 구성 단위 시험(BE-12, UC-22, BR-50, Q-134, ADR-04, 아키텍처 7.5절, OPS-06).

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/clock"
)

// cuPurger는 호출을 세고 설정된 값이나 오류를 돌려주는 가짜 Purger다.
type cuPurger struct {
	pendingCalls, staleCalls int
	pendingN                 int64
	stale                    app.DailyPurgeResult
	err                      error
}

func (p *cuPurger) PurgeExpiredPending(context.Context) (int64, error) {
	p.pendingCalls++
	return p.pendingN, p.err
}

func (p *cuPurger) PurgeStale(context.Context) (app.DailyPurgeResult, error) {
	p.staleCalls++
	return p.stale, p.err
}

func cuLogger() (*slog.Logger, *mjLog) {
	l := &mjLog{}
	return slog.New(slog.NewJSONHandler(l, nil)), l
}

func TestPendingCleanupWorker_UC22_RunsPurgeAndLogsCount(t *testing.T) {
	p := &cuPurger{pendingN: 3}
	logger, logs := cuLogger()
	w := &PendingCleanupWorker{purger: p, logger: logger}
	job := &river.Job[PendingCleanupArgs]{JobRow: &rivertype.JobRow{ID: 9}}

	if err := w.Work(context.Background(), job); err != nil {
		t.Fatalf("Work = %v", err)
	}
	if p.pendingCalls != 1 || p.staleCalls != 0 {
		t.Fatalf("호출 = pending %d, stale %d, want 1, 0", p.pendingCalls, p.staleCalls)
	}
	recs := logs.records(t)
	if len(recs) != 1 || recs[0]["job_id"] != float64(9) || recs[0]["deleted"] != float64(3) {
		t.Fatalf("로그 = %v", recs)
	}
}

func TestPendingCleanupWorker_UC22_FailureIsReturnedForRetry(t *testing.T) {
	boom := errors.New("db down")
	w := &PendingCleanupWorker{purger: &cuPurger{err: boom}, logger: slog.New(slog.DiscardHandler)}
	err := w.Work(context.Background(), &river.Job[PendingCleanupArgs]{JobRow: &rivertype.JobRow{ID: 1}})
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "pending cleanup") {
		t.Fatalf("Work = %v, want 감싼 boom", err)
	}
}

func TestDailyCleanupWorker_ADR04_RunsPurgeAndLogsEachCount(t *testing.T) {
	p := &cuPurger{stale: app.DailyPurgeResult{Links: 1, Tokens: 2, Sessions: 3, MailRecords: 4, LoginFailures: 5, RecheckFailures: 6}}
	logger, logs := cuLogger()
	w := &DailyCleanupWorker{purger: p, logger: logger}

	if err := w.Work(context.Background(), &river.Job[DailyCleanupArgs]{JobRow: &rivertype.JobRow{ID: 11}}); err != nil {
		t.Fatalf("Work = %v", err)
	}
	if p.staleCalls != 1 || p.pendingCalls != 0 {
		t.Fatalf("호출 = pending %d, stale %d, want 0, 1", p.pendingCalls, p.staleCalls)
	}
	recs := logs.records(t)
	if len(recs) != 1 {
		t.Fatalf("로그 줄 = %d, want 1", len(recs))
	}
	want := map[string]float64{"job_id": 11, "links": 1, "tokens": 2, "sessions": 3, "mail_records": 4, "login_failures": 5, "recheck_failures": 6}
	for k, v := range want {
		if recs[0][k] != v {
			t.Errorf("로그 %s = %v, want %v", k, recs[0][k], v)
		}
	}
}

func TestDailyCleanupWorker_ADR04_FailureIsReturnedForRetry(t *testing.T) {
	boom := errors.New("db down")
	w := &DailyCleanupWorker{purger: &cuPurger{err: boom}, logger: slog.New(slog.DiscardHandler)}
	err := w.Work(context.Background(), &river.Job[DailyCleanupArgs]{JobRow: &rivertype.JobRow{ID: 1}})
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "daily cleanup") {
		t.Fatalf("Work = %v, want 감싼 boom", err)
	}
}

func cuDeps(t *testing.T) Deps {
	t.Helper()
	templates, err := ParseTemplates()
	if err != nil {
		t.Fatal(err)
	}
	logger, _ := cuLogger()
	return Deps{
		Mail: MailWorkerDeps{
			Links: &mjIssuer{}, Sender: &mjSender{}, Templates: templates, Origin: mjOrigin,
			Clock: clock.NewFixed(mjNow), Logger: logger,
		},
		Purger: &cuPurger{},
	}
}

func TestRegister_ADR07_AddsThreeWorkersOnceAndRejectsDuplicates(t *testing.T) {
	d := cuDeps(t)
	workers := river.NewWorkers()
	if err := Register(workers, d); err != nil {
		t.Fatalf("Register = %v", err)
	}
	if err := Register(workers, d); err == nil {
		t.Fatal("같은 workers에 두 번 등록하면 오류여야 한다")
	}

	// 어느 워커가 먼저 등록돼 있든 해당 워커의 등록 오류를 돌려준다.
	pre := []struct {
		name string
		add  func(w *river.Workers) error
		want string
	}{
		{"메일 워커", func(w *river.Workers) error { return river.AddWorkerSafely(w, NewMailWorker(d.Mail)) }, "mail worker"},
		{"미인증 가입 정리 워커", func(w *river.Workers) error { return river.AddWorkerSafely(w, &PendingCleanupWorker{}) }, "pending cleanup worker"},
		{"매일 정리 워커", func(w *river.Workers) error { return river.AddWorkerSafely(w, &DailyCleanupWorker{}) }, "daily cleanup worker"},
	}
	for _, tt := range pre {
		t.Run("ADR07_"+tt.name, func(t *testing.T) {
			w := river.NewWorkers()
			if err := tt.add(w); err != nil {
				t.Fatal(err)
			}
			err := Register(w, d)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Register = %v, want %q 오류", err, tt.want)
			}
		})
	}
}

func TestPeriodicJobs_UC22_ADR04_IntervalsAndRunOnStart(t *testing.T) {
	jobs := PeriodicJobs()
	if len(jobs) != 2 {
		t.Fatalf("주기 작업 = %d개, want 2", len(jobs))
	}
	want := []struct {
		name     string
		interval time.Duration
		kind     string
	}{
		{"member_pending_cleanup", 15 * time.Minute, "member_pending_cleanup"},
		{"member_daily_cleanup", 24 * time.Hour, "member_daily_cleanup"},
	}
	seen := map[string]bool{}
	for i, w := range want {
		j := jobs[i]
		if j.Name != w.name || j.Interval != w.interval || !j.RunOnStart || j.Args == nil || j.Args.Kind() != w.kind {
			t.Errorf("주기 작업[%d] = %+v, want 이름 %s 간격 %v 시작 즉시 실행 종류 %s", i, j, w.name, w.interval, w.kind)
		}
		if seen[j.Name] {
			t.Errorf("주기 작업 이름 %q 중복", j.Name)
		}
		seen[j.Name] = true
	}
	if PendingCleanupInterval != 15*time.Minute || DailyCleanupInterval != 24*time.Hour {
		t.Errorf("간격 상수 = %v, %v", PendingCleanupInterval, DailyCleanupInterval)
	}
}

func TestJobKinds_ADR04_NamesAreStable(t *testing.T) {
	if got := (PendingCleanupArgs{}).Kind(); got != "member_pending_cleanup" {
		t.Errorf("PendingCleanupArgs.Kind = %q", got)
	}
	if got := (DailyCleanupArgs{}).Kind(); got != "member_daily_cleanup" {
		t.Errorf("DailyCleanupArgs.Kind = %q", got)
	}
}
