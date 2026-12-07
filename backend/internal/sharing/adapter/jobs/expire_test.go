package jobs

// 공유 요청 만료 워커·등록·주기 구성 단위 시험(BE-38, UC-18, BR-35, ADR-04, 아키텍처 7.5절, OPS-06).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

type exFake struct {
	calls int
	n     int64
	err   error
}

func (f *exFake) ExpireOverdue(context.Context) (int64, error) {
	f.calls++
	return f.n, f.err
}

func exJob(id int64) *river.Job[ExpireRequestsArgs] {
	return &river.Job[ExpireRequestsArgs]{JobRow: &rivertype.JobRow{ID: id}}
}

func TestExpireRequestsWorker_UC18_RunsExpiryAndLogsCount(t *testing.T) {
	f := &exFake{n: 4}
	var buf bytes.Buffer
	w := NewExpireRequestsWorker(f, slog.New(slog.NewJSONHandler(&buf, nil)))

	if err := w.Work(context.Background(), exJob(7)); err != nil {
		t.Fatalf("Work = %v", err)
	}
	if f.calls != 1 {
		t.Fatalf("호출 = %d, want 1", f.calls)
	}
	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("로그 해석 실패: %v (%q)", err, buf.String())
	}
	if rec["job_id"] != float64(7) || rec["expired"] != float64(4) {
		t.Fatalf("로그 = %v", rec)
	}
}

func TestExpireRequestsWorker_UC18_FailureIsReturnedForRetry(t *testing.T) {
	boom := errors.New("db down")
	w := NewExpireRequestsWorker(&exFake{err: boom}, slog.New(slog.DiscardHandler))
	err := w.Work(context.Background(), exJob(1))
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "expire share requests") {
		t.Fatalf("Work = %v, want 감싼 boom", err)
	}
}

func TestRegister_ADR07_AddsWorkerOnceAndRejectsDuplicate(t *testing.T) {
	workers := river.NewWorkers()
	f := &exFake{}
	if err := Register(workers, f, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("Register = %v", err)
	}
	err := Register(workers, f, slog.New(slog.DiscardHandler))
	if err == nil || !strings.Contains(err.Error(), "expire share requests worker") {
		t.Fatalf("두 번째 Register = %v, want 등록 오류", err)
	}
}

func TestPeriodicJobs_UC18_ADR04_FiveMinutesAndRunOnStart(t *testing.T) {
	jobs := PeriodicJobs()
	if len(jobs) != 1 {
		t.Fatalf("주기 작업 = %d개, want 1", len(jobs))
	}
	j := jobs[0]
	if j.Name != "sharing_request_expiry" || j.Interval != 5*time.Minute || !j.RunOnStart || j.Args == nil || j.Args.Kind() != "sharing_request_expiry" {
		t.Errorf("주기 작업 = %+v, want 이름·종류 sharing_request_expiry, 5분, 시작 즉시 실행", j)
	}
	if ExpireRequestsInterval != 5*time.Minute {
		t.Errorf("간격 상수 = %v", ExpireRequestsInterval)
	}
}
