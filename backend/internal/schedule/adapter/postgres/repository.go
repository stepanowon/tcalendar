package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/schedule/adapter/postgres/sqlc"
	"tcalendar/backend/internal/schedule/app"
)

// 컴파일 시점에 포트 구현을 확인한다.
var (
	_ app.Categories     = (*CategoryRepository)(nil)
	_ app.OwnerSchedules = (*OwnerScheduleRepository)(nil)
)

// queries는 ctx의 트랜잭션으로 sqlc 쿼리 묶음을 만든다. 트랜잭션이 없으면 db.ErrNoTransaction이다(DEP-05).
func queries(ctx context.Context, tx *db.TxManager) (*sqlc.Queries, error) {
	dbtx, err := tx.DB(ctx)
	if err != nil {
		return nil, err
	}
	return sqlc.New(dbtx), nil
}

// wrap은 pgx 오류를 문맥과 함께 감싼다. 행 없음은 app.ErrNotFound다.
// 제약 위반(*pgconn.PgError)은 errors.As로 찾을 수 있게 %w로 두고, 도메인 오류로의 변환은 트랜잭션 경계가 한다(CODE-06).
func wrap(op string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", op, app.ErrNotFound)
	}
	return fmt.Errorf("%s: %w", op, err)
}

// expectOne은 조건부 변경이 1행에 닿았는지 본다. 0행이면 app.ErrNotFound다(없거나 남의 것이거나 기본).
func expectOne(op string, rows int64, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	if rows == 0 {
		return fmt.Errorf("%s: %w", op, app.ErrNotFound)
	}
	return nil
}
