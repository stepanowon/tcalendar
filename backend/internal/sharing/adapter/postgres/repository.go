package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/sharing/adapter/postgres/sqlc"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

// 컴파일 시점에 포트 구현을 확인한다.
var (
	_ app.ShareRequests = (*RequestRepository)(nil)
	_ app.Shares        = (*ShareRepository)(nil)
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

// expectOne은 조건부 변경이 1행에 닿았는지 본다. 0행이면 app.ErrNotChanged다(이미 처리됨·기한 지남·내 것이 아님).
func expectOne(op string, rows int64, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	if rows == 0 {
		return fmt.Errorf("%s: %w", op, app.ErrNotChanged)
	}
	return nil
}

func tstz(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func optTime(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.UTC()
	return &v
}

// toRequest는 sqlc 행을 도메인 공유 요청으로 바꾼다. 메시지가 NULL(요청자 탈퇴)이면 빈 메시지다(BR-07, Q-188).
// 저장된 메시지는 도메인 검증을 통과한 값이라 재검증 실패는 데이터 손상이다.
func toRequest(r sqlc.ShareRequest) (domain.ShareRequest, error) {
	var msg domain.RequestMessage
	if r.Message.Valid {
		m, err := domain.NewRequestMessage(r.Message.String)
		if err != nil {
			return domain.ShareRequest{}, fmt.Errorf("stored request message: %w", err)
		}
		msg = m
	}
	return domain.ShareRequest{
		ID:          r.ID,
		RequesterID: r.RequesterID,
		SharerID:    r.SharerID,
		Message:     msg,
		Status:      domain.ShareRequestStatus(r.Status),
		RequestedAt: r.RequestedAt.UTC(),
		ExpiresAt:   r.ExpiresAt.UTC(),
		ProcessedAt: optTime(r.ProcessedAt),
	}, nil
}

// toShare는 sqlc 행과 범위 카테고리 ID로 도메인 공유 관계를 만든다. ids가 비면(철회된 관계) 범위는 빈 값이다.
func toShare(r sqlc.Share, ids []uuid.UUID) domain.Share {
	var scope domain.ShareScope
	if len(ids) > 0 {
		// 저장된 범위는 비어 있지 않고 PK로 중복이 없다. 오류는 나올 수 없다.
		scope, _ = domain.NewShareScope(ids)
	}
	var reason *domain.RevokeReason
	if r.RevokeReason.Valid {
		v := domain.RevokeReason(r.RevokeReason.String)
		reason = &v
	}
	return domain.Share{
		ID:           r.ID,
		RequesterID:  r.RequesterID,
		SharerID:     r.SharerID,
		Status:       domain.ShareStatus(r.Status),
		Scope:        scope,
		StartedAt:    r.StartedAt.UTC(),
		RevokedAt:    optTime(r.RevokedAt),
		RevokeReason: reason,
		UpdatedAt:    r.UpdatedAt.UTC(),
	}
}

// isNotFound는 wrap이 만든 행 없음 오류인지 본다.
func isNotFound(err error) bool { return errors.Is(err, app.ErrNotFound) }
