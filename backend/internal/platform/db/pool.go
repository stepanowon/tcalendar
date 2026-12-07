package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool은 연결 풀을 만들고 Ping으로 확인한다. 세션 시간대는 UTC로 고정한다(Q-185).
// 오류 메시지에 접속 주소와 비밀번호를 넣지 않는다(OPS-06).
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// pgx의 해석 오류는 주소 조각을 담을 수 있어 원인을 버린다.
		return nil, errors.New("db: invalid database url")
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("db: create pool failed")
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping failed: %w", sanitizeConnError(err))
	}
	return pool, nil
}

// sanitizeConnError는 연결 오류에서 주소·사용자 정보를 뺀 요약만 남긴다.
func sanitizeConnError(err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	case errors.Is(err, context.Canceled):
		return context.Canceled
	default:
		return errors.New("connection failed")
	}
}
