package postgres

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/adapter/postgres/sqlc"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/db"
)

// LoginFailureRepository는 app.LoginFailures의 PostgreSQL 구현이다.
type LoginFailureRepository struct{ tx *db.TxManager }

// NewLoginFailureRepository는 로그인 실패 저장소를 만든다.
func NewLoginFailureRepository(tx *db.TxManager) *LoginFailureRepository {
	return &LoginFailureRepository{tx: tx}
}

// Get은 실패 계수를 읽는다. 행이 없으면 app.ErrNotFound다.
func (r *LoginFailureRepository) Get(ctx context.Context, loginID domain.LoginID) (app.FailureCount, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return app.FailureCount{}, fmt.Errorf("get login failure: %w", err)
	}
	row, err := q.GetLoginFailure(ctx, loginID.String())
	if err != nil {
		return app.FailureCount{}, wrap("get login failure", err)
	}
	return app.FailureCount{Count: int(row.FailureCount), LastFailedAt: row.LastFailedAt.UTC()}, nil
}

// Record는 실패 1회를 원자적으로 센다.
func (r *LoginFailureRepository) Record(ctx context.Context, loginID domain.LoginID, now time.Time) (app.FailureCount, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return app.FailureCount{}, fmt.Errorf("record login failure: %w", err)
	}
	row, err := q.UpsertLoginFailure(ctx, sqlc.UpsertLoginFailureParams{LoginID: loginID.String(), Now: now})
	if err != nil {
		return app.FailureCount{}, fmt.Errorf("record login failure: %w", err)
	}
	return app.FailureCount{Count: int(row.FailureCount), LastFailedAt: row.LastFailedAt.UTC()}, nil
}

// Clear는 그 식별자의 실패 행을 지운다. 행이 없어도 오류가 아니다.
func (r *LoginFailureRepository) Clear(ctx context.Context, loginID domain.LoginID) error {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("clear login failure: %w", err)
	}
	if _, err := q.DeleteLoginFailure(ctx, loginID.String()); err != nil {
		return fmt.Errorf("clear login failure: %w", err)
	}
	return nil
}

// DeleteStale은 마지막 실패 15분 지난 행을 지운다.
func (r *LoginFailureRepository) DeleteStale(ctx context.Context, now time.Time) (int64, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("delete stale login failures: %w", err)
	}
	n, err := q.DeleteStaleLoginFailures(ctx, now)
	if err != nil {
		return 0, fmt.Errorf("delete stale login failures: %w", err)
	}
	return n, nil
}

// RecheckFailureRepository는 app.RecheckFailures의 PostgreSQL 구현이다.
type RecheckFailureRepository struct{ tx *db.TxManager }

// NewRecheckFailureRepository는 재확인 실패 저장소를 만든다.
func NewRecheckFailureRepository(tx *db.TxManager) *RecheckFailureRepository {
	return &RecheckFailureRepository{tx: tx}
}

// Get은 실패 계수를 읽는다. 행이 없으면 app.ErrNotFound다.
func (r *RecheckFailureRepository) Get(ctx context.Context, memberID uuid.UUID) (app.FailureCount, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return app.FailureCount{}, fmt.Errorf("get recheck failure: %w", err)
	}
	row, err := q.GetPasswordRecheckFailure(ctx, memberID)
	if err != nil {
		return app.FailureCount{}, wrap("get recheck failure", err)
	}
	return app.FailureCount{Count: int(row.FailureCount), LastFailedAt: row.LastFailedAt.UTC()}, nil
}

// Record는 실패 1회를 원자적으로 센다.
func (r *RecheckFailureRepository) Record(ctx context.Context, memberID uuid.UUID, now time.Time) (app.FailureCount, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return app.FailureCount{}, fmt.Errorf("record recheck failure: %w", err)
	}
	row, err := q.UpsertPasswordRecheckFailure(ctx, sqlc.UpsertPasswordRecheckFailureParams{MemberID: memberID, Now: now})
	if err != nil {
		return app.FailureCount{}, fmt.Errorf("record recheck failure: %w", err)
	}
	return app.FailureCount{Count: int(row.FailureCount), LastFailedAt: row.LastFailedAt.UTC()}, nil
}

// Clear는 그 회원의 실패 행을 지운다. 행이 없어도 오류가 아니다.
func (r *RecheckFailureRepository) Clear(ctx context.Context, memberID uuid.UUID) error {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("clear recheck failure: %w", err)
	}
	if _, err := q.DeletePasswordRecheckFailure(ctx, memberID); err != nil {
		return fmt.Errorf("clear recheck failure: %w", err)
	}
	return nil
}

// DeleteStale은 마지막 실패 15분 지난 행을 지운다.
func (r *RecheckFailureRepository) DeleteStale(ctx context.Context, now time.Time) (int64, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("delete stale recheck failures: %w", err)
	}
	n, err := q.DeleteStalePasswordRecheckFailures(ctx, now)
	if err != nil {
		return 0, fmt.Errorf("delete stale recheck failures: %w", err)
	}
	return n, nil
}
