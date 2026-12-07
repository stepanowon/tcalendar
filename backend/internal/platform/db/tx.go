package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DBTX는 sqlc가 생성하는 DBTX 인터페이스와 호환되는 쿼리 실행 인터페이스다.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type txKey struct{ m *TxManager }

// txKeyAny는 관리자와 무관하게 현재 트랜잭션을 찾는 키다(TxFromContext).
type txKeyAny struct{}

// TxManager는 context에 트랜잭션을 실어 나르는 관리자다(DEP-05).
type TxManager struct {
	pool   *pgxpool.Pool
	mapper *ErrorMapper
}

// NewTxManager는 풀과 오류 매퍼로 관리자를 만든다.
func NewTxManager(pool *pgxpool.Pool, mapper *ErrorMapper) *TxManager {
	return &TxManager{pool: pool, mapper: mapper}
}

// InTx는 READ COMMITTED 트랜잭션에서 fn을 실행한다. fn이 오류를 내면 롤백, 아니면 커밋한다.
// 이 관리자의 트랜잭션이 ctx에 이미 있으면 그 트랜잭션으로 fn만 실행한다(중첩 = 같은 트랜잭션).
// 최상위 호출에서 40001·40P01이면 fn까지 통째로 1회 재시도하고, 다시 실패하면 ErrConcurrentModification이다.
// 반환 오류는 mapper.Translate를 거친다. fn이 panic하면 롤백 뒤 다시 panic한다.
func (m *TxManager) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{m}).(pgx.Tx); ok {
		return fn(ctx)
	}
	const maxAttempts = 2
	var err error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		err = m.runOnce(ctx, fn)
		if err == nil {
			return nil
		}
		if !isRetryable(err) || ctx.Err() != nil {
			break
		}
	}
	return m.mapper.Translate(err)
}

func (m *TxManager) runOnce(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	tx, err := m.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	done := false
	defer func() {
		if done {
			return
		}
		// panic 경로: 취소된 ctx에서도 롤백되도록 취소를 분리한다.
		_ = tx.Rollback(context.WithoutCancel(ctx))
	}()

	txCtx := context.WithValue(context.WithValue(ctx, txKey{m}, tx), txKeyAny{}, tx)
	if err = fn(txCtx); err != nil {
		done = true
		_ = tx.Rollback(context.WithoutCancel(ctx))
		return err
	}
	done = true
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return nil
}

// DB는 ctx의 트랜잭션을 돌려준다. 없으면 ErrNoTransaction이다(트랜잭션 없는 풀 접근 금지, DEP-05).
func (m *TxManager) DB(ctx context.Context) (DBTX, error) {
	tx, ok := ctx.Value(txKey{m}).(pgx.Tx)
	if !ok {
		return nil, ErrNoTransaction
	}
	return tx, nil
}

// TxFromContext는 어느 TxManager가 ctx에 실었든 그 트랜잭션을 돌려준다.
// 작업 큐가 업무 트랜잭션과 같은 트랜잭션으로 작업을 등록할 때 쓴다(ADR-07). 없으면 false다.
func TxFromContext(ctx context.Context) (pgx.Tx, bool) {
	tx, ok := ctx.Value(txKeyAny{}).(pgx.Tx)
	return tx, ok
}
