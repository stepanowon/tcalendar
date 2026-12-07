package postgres

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/adapter/postgres/sqlc"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/db"
)

// MailRecordRepository는 app.MailRecords의 PostgreSQL 구현이다.
type MailRecordRepository struct{ tx *db.TxManager }

// NewMailRecordRepository는 발송 기록 저장소를 만든다.
func NewMailRecordRepository(tx *db.TxManager) *MailRecordRepository {
	return &MailRecordRepository{tx: tx}
}

// CountRecent는 회원·종류별 최근 60분 기록 수를 센다.
func (r *MailRecordRepository) CountRecent(ctx context.Context, memberID uuid.UUID, kind app.MailKind, now time.Time) (int, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("count recent mail records: %w", err)
	}
	n, err := q.CountRecentMailSendRecords(ctx, sqlc.CountRecentMailSendRecordsParams{MemberID: memberID, Kind: string(kind), Now: now})
	if err != nil {
		return 0, fmt.Errorf("count recent mail records: %w", err)
	}
	return int(n), nil
}

// OldestRecent는 최근 60분 창 안 가장 오래된 기록 시각을 돌려준다. 없으면 app.ErrNotFound다.
func (r *MailRecordRepository) OldestRecent(ctx context.Context, memberID uuid.UUID, kind app.MailKind, now time.Time) (time.Time, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return time.Time{}, fmt.Errorf("oldest recent mail record: %w", err)
	}
	at, err := q.GetOldestRecentMailSendRecord(ctx, sqlc.GetOldestRecentMailSendRecordParams{MemberID: memberID, Kind: string(kind), Now: now})
	if err != nil {
		return time.Time{}, wrap("oldest recent mail record", err)
	}
	return at.UTC(), nil
}

// Record는 발송 기록을 남긴다.
func (r *MailRecordRepository) Record(ctx context.Context, memberID uuid.UUID, kind app.MailKind, now time.Time) error {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("record mail send: %w", err)
	}
	if err := q.CreateMailSendRecord(ctx, sqlc.CreateMailSendRecordParams{MemberID: memberID, Kind: string(kind), Now: now}); err != nil {
		return fmt.Errorf("record mail send: %w", err)
	}
	return nil
}

// DeleteByMember는 회원의 기록을 모두 지운다.
func (r *MailRecordRepository) DeleteByMember(ctx context.Context, memberID uuid.UUID) (int64, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("delete mail records: %w", err)
	}
	n, err := q.DeleteMailSendRecordsByMember(ctx, memberID)
	if err != nil {
		return 0, fmt.Errorf("delete mail records: %w", err)
	}
	return n, nil
}

// DeleteOld는 60분 지난 기록을 지운다.
func (r *MailRecordRepository) DeleteOld(ctx context.Context, now time.Time) (int64, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("delete old mail records: %w", err)
	}
	n, err := q.DeleteOldMailSendRecords(ctx, now)
	if err != nil {
		return 0, fmt.Errorf("delete old mail records: %w", err)
	}
	return n, nil
}
