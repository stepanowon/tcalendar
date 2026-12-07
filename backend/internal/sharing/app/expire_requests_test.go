package app_test

// 만료 유스케이스 단위 시험(BE-38, UC-18, BR-35, DEP-05, PR-07).

import (
	"context"
	"errors"
	"testing"
	"time"

	"tcalendar/backend/internal/sharing/app"
)

type exTx struct{ calls int }

func (x *exTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	x.calls++
	return fn(ctx)
}

type exClock struct{ now time.Time }

func (c exClock) Now() time.Time { return c.now }

// exRequests는 ShareRequests 중 ExpireOverdue만 구현한다(나머지를 부르면 nil 포인터로 실패한다).
type exRequests struct {
	app.ShareRequests
	gotNow time.Time
	n      int64
	err    error
}

func (r *exRequests) ExpireOverdue(_ context.Context, now time.Time) (int64, error) {
	r.gotNow = now
	return r.n, r.err
}

func TestRequestExpirer_BR35_UsesClockNowInOneTransaction(t *testing.T) {
	now := time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC) // 뉴욕 DST 시작 직후
	tx, reqs := &exTx{}, &exRequests{n: 3}
	e := app.NewRequestExpirer(app.RequestExpirerDeps{Tx: tx, Requests: reqs, Clock: exClock{now}})

	n, err := e.ExpireOverdue(context.Background())
	if err != nil || n != 3 {
		t.Fatalf("ExpireOverdue = %d, %v, want 3, nil", n, err)
	}
	if tx.calls != 1 || !reqs.gotNow.Equal(now) {
		t.Fatalf("트랜잭션 %d회, 기준 시각 %v, want 1회, %v", tx.calls, reqs.gotNow, now)
	}
}

func TestRequestExpirer_UC18_WrapsFailure(t *testing.T) {
	boom := errors.New("db down")
	e := app.NewRequestExpirer(app.RequestExpirerDeps{Tx: &exTx{}, Requests: &exRequests{err: boom}, Clock: exClock{time.Time{}}})
	n, err := e.ExpireOverdue(context.Background())
	if n != 0 || !errors.Is(err, boom) {
		t.Fatalf("ExpireOverdue = %d, %v, want 0, 감싼 boom", n, err)
	}
}
