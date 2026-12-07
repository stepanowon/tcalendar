package postgres

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/platform/db"
)

// cancelPendingMailSQL은 아직 실행 전인 메일 작업을 취소 상태로 바꾼다. River의 JobCancelTx가 실행 중이 아닌 작업에 하는 일과
// 같다(state = cancelled, finalized_at, metadata.cancel_attempted_at). 실행 중인 작업은 건드리지 않는다.
// 작업 인자의 record_id가 대상 레코드(링크 레코드 ID 또는 회원 ID)다(platform/jobs.MailArgs).
const cancelPendingMailSQL = `
UPDATE river_job
SET state = 'cancelled',
    finalized_at = $2::timestamptz,
    metadata = metadata || jsonb_build_object('cancel_attempted_at', to_jsonb($2::timestamptz))
WHERE kind = 'mail'
  AND state IN ('available', 'pending', 'retryable', 'scheduled')
  AND args->>'record_id' = ANY($1::text[])`

// MailJobRepository는 app.PendingMailCanceler의 PostgreSQL 구현이다. River 작업 행을 업무 트랜잭션에서 취소한다(ADR-07).
type MailJobRepository struct{ tx *db.TxManager }

// NewMailJobRepository는 메일 작업 취소 저장소를 만든다.
func NewMailJobRepository(tx *db.TxManager) *MailJobRepository { return &MailJobRepository{tx: tx} }

// CancelPending은 대상 레코드 ID를 인자로 가진 대기 메일 작업을 취소하고 건수를 돌려준다.
func (r *MailJobRepository) CancelPending(ctx context.Context, recordIDs []uuid.UUID, now time.Time) (int64, error) {
	if len(recordIDs) == 0 {
		return 0, nil
	}
	dbtx, err := r.tx.DB(ctx)
	if err != nil {
		return 0, fmt.Errorf("cancel pending mail jobs: %w", err)
	}
	ids := make([]string, len(recordIDs))
	for i, id := range recordIDs {
		ids[i] = id.String()
	}
	tag, err := dbtx.Exec(ctx, cancelPendingMailSQL, ids, now)
	if err != nil {
		return 0, fmt.Errorf("cancel pending mail jobs: %w", err)
	}
	return tag.RowsAffected(), nil
}
