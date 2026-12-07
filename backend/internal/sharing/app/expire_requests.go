package app

import (
	"context"
	"fmt"
	"time"
)

// ExpiryTx는 만료 작업의 트랜잭션 포트다(DEP-05). 구현은 db.TxManager다.
type ExpiryTx interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// ExpiryClock은 만료 작업의 시계 포트다(PR-07). 구현은 clock.Clock이다.
type ExpiryClock interface {
	Now() time.Time
}

// RequestExpirerDeps는 RequestExpirer의 의존이다.
type RequestExpirerDeps struct {
	Tx       ExpiryTx
	Requests ShareRequests
	Clock    ExpiryClock
}

// RequestExpirer는 기한 지난 대기 공유 요청을 일괄 만료하는 주기 작업 유스케이스다(UC-18, BR-35, ADR-04).
type RequestExpirer struct{ d RequestExpirerDeps }

// NewRequestExpirer는 만료 유스케이스를 만든다.
func NewRequestExpirer(d RequestExpirerDeps) *RequestExpirer { return &RequestExpirer{d: d} }

// ExpireOverdue는 `PENDING`이고 `expires_at <= 지금`인 요청을 EXPIRED로 바꾸고(처리 시각 = 기한, Q-185) 바꾼 건수를 돌려준다.
// 작업이 늦어도 결과가 같고, 작업이 돌기 전에도 승인은 기한으로 거절된다(AC-62, ADR-04).
func (e *RequestExpirer) ExpireOverdue(ctx context.Context) (int64, error) {
	var n int64
	err := e.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		n, err = e.d.Requests.ExpireOverdue(ctx, e.d.Clock.Now())
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("expire overdue share requests: %w", err)
	}
	return n, nil
}
