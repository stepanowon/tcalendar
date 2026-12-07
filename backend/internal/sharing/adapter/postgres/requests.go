package postgres

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/sharing/adapter/postgres/sqlc"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

// RequestRepository는 app.ShareRequests의 PostgreSQL 구현이다.
type RequestRepository struct{ tx *db.TxManager }

// NewRequestRepository는 공유 요청 저장소를 만든다.
func NewRequestRepository(tx *db.TxManager) *RequestRepository { return &RequestRepository{tx: tx} }

// ExpireOverdueOfPair는 같은 쌍의 기한 지난 대기 요청을 EXPIRED로 바꾼다.
func (r *RequestRepository) ExpireOverdueOfPair(ctx context.Context, requesterID, sharerID uuid.UUID, now time.Time) (int64, error) {
	const op = "expire overdue share request of pair"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.ExpireOverduePendingShareRequestOfPair(ctx, sqlc.ExpireOverduePendingShareRequestOfPairParams{
		RequesterID: requesterID, SharerID: sharerID, Now: now,
	})
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return n, nil
}

// Create는 대기 요청을 저장한다. 기한은 DB가 요청 시각 + 168시간으로 정한다(Q-46).
func (r *RequestRepository) Create(ctx context.Context, req domain.ShareRequest) (domain.ShareRequest, error) {
	const op = "create share request"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return domain.ShareRequest{}, fmt.Errorf("%s: %w", op, err)
	}
	row, err := q.CreateShareRequest(ctx, sqlc.CreateShareRequestParams{
		ID: req.ID, RequesterID: req.RequesterID, SharerID: req.SharerID,
		Message: req.Message.String(), Now: req.RequestedAt,
	})
	if err != nil {
		return domain.ShareRequest{}, wrap(op, err)
	}
	out, err := toRequest(row)
	if err != nil {
		return domain.ShareRequest{}, fmt.Errorf("%s: %w", op, err)
	}
	return out, nil
}

func (r *RequestRepository) one(ctx context.Context, op string,
	get func(*sqlc.Queries) (sqlc.ShareRequest, error)) (domain.ShareRequest, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return domain.ShareRequest{}, fmt.Errorf("%s: %w", op, err)
	}
	row, err := get(q)
	if err != nil {
		return domain.ShareRequest{}, wrap(op, err)
	}
	out, err := toRequest(row)
	if err != nil {
		return domain.ShareRequest{}, fmt.Errorf("%s: %w", op, err)
	}
	return out, nil
}

// SentByID는 요청자 조건 단건 조회다.
func (r *RequestRepository) SentByID(ctx context.Context, requesterID, id uuid.UUID) (domain.ShareRequest, error) {
	return r.one(ctx, "get sent share request", func(q *sqlc.Queries) (sqlc.ShareRequest, error) {
		return q.GetSentShareRequest(ctx, sqlc.GetSentShareRequestParams{ID: id, RequesterID: requesterID})
	})
}

// ReceivedByID는 공유자 조건 단건 조회다.
func (r *RequestRepository) ReceivedByID(ctx context.Context, sharerID, id uuid.UUID) (domain.ShareRequest, error) {
	return r.one(ctx, "get received share request", func(q *sqlc.Queries) (sqlc.ShareRequest, error) {
		return q.GetReceivedShareRequest(ctx, sqlc.GetReceivedShareRequestParams{ID: id, SharerID: sharerID})
	})
}

// LockReceivedForUpdate는 공유자 조건으로 요청 행에 FOR UPDATE를 건다.
func (r *RequestRepository) LockReceivedForUpdate(ctx context.Context, sharerID, id uuid.UUID) (domain.ShareRequest, error) {
	return r.one(ctx, "lock received share request", func(q *sqlc.Queries) (sqlc.ShareRequest, error) {
		return q.LockReceivedShareRequestForUpdate(ctx, sqlc.LockReceivedShareRequestForUpdateParams{ID: id, SharerID: sharerID})
	})
}

// MarkApproved는 PENDING·기한 전 요청을 APPROVED로 바꾼다.
func (r *RequestRepository) MarkApproved(ctx context.Context, sharerID, id uuid.UUID, now time.Time) error {
	const op = "approve share request"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.MarkShareRequestApproved(ctx, sqlc.MarkShareRequestApprovedParams{Now: now, ID: id, SharerID: sharerID})
	return expectOne(op, n, err)
}

// MarkRejected는 PENDING·기한 전 요청을 REJECTED로 바꾼다.
func (r *RequestRepository) MarkRejected(ctx context.Context, sharerID, id uuid.UUID, now time.Time) error {
	const op = "reject share request"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.MarkShareRequestRejected(ctx, sqlc.MarkShareRequestRejectedParams{Now: now, ID: id, SharerID: sharerID})
	return expectOne(op, n, err)
}

// Cancel은 요청자의 PENDING·기한 전 요청을 CANCELED로 바꾸고 바뀐 요청을 돌려준다. 바뀐 행이 없으면 app.ErrNotChanged다.
func (r *RequestRepository) Cancel(ctx context.Context, requesterID, id uuid.UUID, now time.Time) (domain.ShareRequest, error) {
	const op = "cancel share request"
	req, err := r.one(ctx, op, func(q *sqlc.Queries) (sqlc.ShareRequest, error) {
		return q.CancelShareRequest(ctx, sqlc.CancelShareRequestParams{Now: now, ID: id, RequesterID: requesterID})
	})
	if err != nil {
		// 조건부 갱신의 행 없음은 "없음"이 아니라 "바뀐 행 없음"이다(GetSentShareRequest로 사유를 가른다).
		if isNotFound(err) {
			return domain.ShareRequest{}, fmt.Errorf("%s: %w", op, app.ErrNotChanged)
		}
		return domain.ShareRequest{}, err
	}
	return req, nil
}

// Expire는 기한이 지난 대기 요청 1건을 EXPIRED로 바꾼다.
func (r *RequestRepository) Expire(ctx context.Context, id uuid.UUID, now time.Time) (bool, error) {
	const op = "expire share request"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return false, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.ExpireShareRequest(ctx, sqlc.ExpireShareRequestParams{ID: id, Now: now})
	if err != nil {
		return false, fmt.Errorf("%s: %w", op, err)
	}
	return n > 0, nil
}

// ExpireOverdue는 기한 지난 모든 대기 요청을 EXPIRED로 바꾼다.
func (r *RequestRepository) ExpireOverdue(ctx context.Context, now time.Time) (int64, error) {
	const op = "expire overdue share requests"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.ExpireOverduePendingShareRequests(ctx, now)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return n, nil
}

// ListSent는 보낸 요청을 요청 시각 최신순으로 읽는다(최대 ListLimit+1건).
func (r *RequestRepository) ListSent(ctx context.Context, requesterID uuid.UUID, cursor *app.SentCursor, now time.Time) ([]app.SentRequest, error) {
	const op = "list sent share requests"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	p := sqlc.ListSentShareRequestsParams{Now: now, RequesterID: requesterID}
	if cursor != nil {
		p.CursorID = pgtype.UUID{Bytes: cursor.ID, Valid: true}
		p.CursorRequestedAt = tstz(cursor.RequestedAt)
	}
	rows, err := q.ListSentShareRequests(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	out := make([]app.SentRequest, 0, len(rows))
	for _, row := range rows {
		req, err := toRequest(sqlc.ShareRequest{
			ID: row.ID, RequesterID: row.RequesterID, RequesterStatus: row.RequesterStatus, SharerID: row.SharerID,
			Message: row.Message, Status: row.Status, RequestedAt: row.RequestedAt, ExpiresAt: row.ExpiresAt, ProcessedAt: row.ProcessedAt,
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", op, err)
		}
		out = append(out, app.SentRequest{ShareRequest: req, DisplayStatus: domain.ShareRequestStatus(row.DisplayStatus)})
	}
	return out, nil
}

// ListReceivedPending은 받은 기한 전 대기 요청을 만료가 가까운 순으로 읽는다(최대 ListLimit+1건).
func (r *RequestRepository) ListReceivedPending(ctx context.Context, sharerID uuid.UUID, cursor *app.ReceivedCursor, now time.Time) ([]domain.ShareRequest, error) {
	const op = "list received pending share requests"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	p := sqlc.ListReceivedPendingShareRequestsParams{SharerID: sharerID, Now: now}
	if cursor != nil {
		p.CursorID = pgtype.UUID{Bytes: cursor.ID, Valid: true}
		p.CursorExpiresAt = tstz(cursor.ExpiresAt)
	}
	rows, err := q.ListReceivedPendingShareRequests(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	out := make([]domain.ShareRequest, 0, len(rows))
	for _, row := range rows {
		req, err := toRequest(row)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", op, err)
		}
		out = append(out, req)
	}
	return out, nil
}

// CountReceivedPending은 받은 기한 전 대기 요청 수다.
func (r *RequestRepository) CountReceivedPending(ctx context.Context, sharerID uuid.UUID, now time.Time) (int, error) {
	const op = "count received pending share requests"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.CountReceivedPendingShareRequests(ctx, sqlc.CountReceivedPendingShareRequestsParams{SharerID: sharerID, Now: now})
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return int(n), nil
}

// CancelPendingOfMember는 탈퇴 회원의 대기 요청을 취소(기한 지났으면 만료)한다.
func (r *RequestRepository) CancelPendingOfMember(ctx context.Context, memberID uuid.UUID, now time.Time) (int64, error) {
	const op = "cancel pending share requests of member"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.CancelPendingShareRequestsOfMember(ctx, sqlc.CancelPendingShareRequestsOfMemberParams{Now: now, MemberID: memberID})
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return n, nil
}

// EraseSentMessages는 탈퇴 회원이 보낸 모든 요청의 메시지를 지운다.
func (r *RequestRepository) EraseSentMessages(ctx context.Context, requesterID uuid.UUID) (int64, error) {
	const op = "erase sent share request messages"
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	n, err := q.EraseSentShareRequestMessages(ctx, requesterID)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return n, nil
}
