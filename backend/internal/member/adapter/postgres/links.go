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

// LinkRepository는 app.Links의 PostgreSQL 구현이다.
type LinkRepository struct{ tx *db.TxManager }

// NewLinkRepository는 링크 저장소를 만든다.
func NewLinkRepository(tx *db.TxManager) *LinkRepository { return &LinkRepository{tx: tx} }

func toLinkRecord(r sqlc.MemberLink) (app.LinkRecord, error) {
	link := domain.Link{
		Purpose:      domain.LinkPurpose(r.Purpose),
		IssuedAt:     r.IssuedAt.UTC(),
		ExpiresAt:    r.ExpiresAt.UTC(),
		UsedAt:       optTime(r.UsedAt),
		SupersededAt: optTime(r.SupersededAt),
	}
	if r.TargetEmail.Valid {
		email, err := domain.NewEmail(r.TargetEmail.String)
		if err != nil {
			return app.LinkRecord{}, fmt.Errorf("stored link target email: %w", err)
		}
		link.TargetEmail = email
	}
	return app.LinkRecord{ID: r.ID, MemberID: r.MemberID, TokenHash: r.TokenHash, Link: link}, nil
}

func (r *LinkRepository) one(ctx context.Context, op string,
	get func(*sqlc.Queries) (sqlc.MemberLink, error)) (app.LinkRecord, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return app.LinkRecord{}, fmt.Errorf("%s: %w", op, err)
	}
	row, err := get(q)
	if err != nil {
		return app.LinkRecord{}, wrap(op, err)
	}
	rec, err := toLinkRecord(row)
	if err != nil {
		return app.LinkRecord{}, fmt.Errorf("%s: %w", op, err)
	}
	return rec, nil
}

// Create는 값 없는 링크 레코드를 저장한다. 만료 시각은 DB가 ck_member_links_lifetime과 같은 식으로 계산한다.
func (r *LinkRepository) Create(ctx context.Context, rec app.LinkRecord) (app.LinkRecord, error) {
	return r.one(ctx, "create member link", func(q *sqlc.Queries) (sqlc.MemberLink, error) {
		return q.CreateMemberLink(ctx, sqlc.CreateMemberLinkParams{
			ID: rec.ID, MemberID: rec.MemberID, Purpose: string(rec.Purpose),
			TargetEmail: textOrNull(rec.TargetEmail.String()), Now: rec.IssuedAt,
		})
	})
}

// SupersedeCurrent는 같은 회원·용도의 살아 있는 링크를 무효로 한다.
func (r *LinkRepository) SupersedeCurrent(ctx context.Context, memberID uuid.UUID, purpose domain.LinkPurpose, now time.Time) (int64, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("supersede member link: %w", err)
	}
	n, err := q.SupersedeCurrentMemberLink(ctx, sqlc.SupersedeCurrentMemberLinkParams{MemberID: memberID, Purpose: string(purpose), Now: now})
	if err != nil {
		return 0, fmt.Errorf("supersede member link: %w", err)
	}
	return n, nil
}

// RecordTokenHash는 살아 있고 만료 전인 레코드에만 해시를 기록한다.
func (r *LinkRepository) RecordTokenHash(ctx context.Context, id uuid.UUID, hash []byte, now time.Time) (app.LinkRecord, error) {
	return r.one(ctx, "record member link token hash", func(q *sqlc.Queries) (sqlc.MemberLink, error) {
		return q.RecordMemberLinkTokenHash(ctx, sqlc.RecordMemberLinkTokenHashParams{ID: id, TokenHash: hash, Now: now})
	})
}

// FindValid는 유효 링크를 사용하지 않고 읽는다.
func (r *LinkRepository) FindValid(ctx context.Context, hash []byte, purpose domain.LinkPurpose, now time.Time) (app.LinkRecord, error) {
	return r.one(ctx, "find valid member link", func(q *sqlc.Queries) (sqlc.MemberLink, error) {
		return q.GetValidMemberLinkByTokenHash(ctx, sqlc.GetValidMemberLinkByTokenHashParams{TokenHash: hash, Purpose: string(purpose), Now: now})
	})
}

// Use는 유효 링크를 1회용으로 사용 처리한다.
func (r *LinkRepository) Use(ctx context.Context, hash []byte, purpose domain.LinkPurpose, now time.Time) (app.LinkRecord, error) {
	return r.one(ctx, "use member link", func(q *sqlc.Queries) (sqlc.MemberLink, error) {
		return q.UseMemberLink(ctx, sqlc.UseMemberLinkParams{TokenHash: hash, Purpose: string(purpose), Now: now})
	})
}

// DeleteByMember는 회원의 링크를 모두 지운다.
func (r *LinkRepository) DeleteByMember(ctx context.Context, memberID uuid.UUID) (int64, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("delete member links: %w", err)
	}
	n, err := q.DeleteMemberLinksByMember(ctx, memberID)
	if err != nil {
		return 0, fmt.Errorf("delete member links: %w", err)
	}
	return n, nil
}

// DeleteExpired는 만료된 링크를 지운다.
func (r *LinkRepository) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("delete expired member links: %w", err)
	}
	n, err := q.DeleteExpiredMemberLinks(ctx, now)
	if err != nil {
		return 0, fmt.Errorf("delete expired member links: %w", err)
	}
	return n, nil
}

// IDsByMember는 회원의 링크 레코드 ID를 모두 읽는다(탈퇴 때 대기 메일 작업을 찾는 데 쓴다, 링크 삭제 전에 읽는다).
func (r *LinkRepository) IDsByMember(ctx context.Context, memberID uuid.UUID) ([]uuid.UUID, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return nil, fmt.Errorf("list member link ids: %w", err)
	}
	ids, err := q.ListMemberLinkIDsByMember(ctx, memberID)
	if err != nil {
		return nil, fmt.Errorf("list member link ids: %w", err)
	}
	return ids, nil
}
