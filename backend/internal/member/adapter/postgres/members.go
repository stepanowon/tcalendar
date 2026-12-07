package postgres

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/adapter/postgres/sqlc"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/db"
)

// MemberRepository는 app.Members의 PostgreSQL 구현이다.
type MemberRepository struct{ tx *db.TxManager }

// NewMemberRepository는 회원 저장소를 만든다.
func NewMemberRepository(tx *db.TxManager) *MemberRepository { return &MemberRepository{tx: tx} }

// toMember는 sqlc 행을 도메인 회원으로 바꾼다. 탈퇴 회원의 NULL 컬럼은 영값이 된다(BR-07).
// 저장된 값은 도메인 검증을 통과한 값이라 재검증 실패는 데이터 손상이다.
func toMember(r sqlc.Member) (domain.Member, error) {
	loginID, err := domain.NewLoginID(r.LoginID)
	if err != nil {
		return domain.Member{}, fmt.Errorf("stored login id: %w", err)
	}
	m := domain.Member{
		ID:           r.ID,
		LoginID:      loginID,
		PasswordHash: r.PasswordHash.String,
		TimeZone:     r.TimeZone.String,
		Status:       domain.MemberStatus(r.Status),
	}
	if r.Email.Valid {
		if m.Email, err = domain.NewEmail(r.Email.String); err != nil {
			return domain.Member{}, fmt.Errorf("stored email: %w", err)
		}
	}
	if r.DisplayName.Valid {
		if m.DisplayName, err = domain.NewDisplayName(r.DisplayName.String); err != nil {
			return domain.Member{}, fmt.Errorf("stored display name: %w", err)
		}
	}
	if t := optTime(r.RegisteredAt); t != nil {
		m.RegisteredAt = *t
	}
	if t := optTime(r.ActivatedAt); t != nil {
		m.ActivatedAt = *t
	}
	if t := optTime(r.WithdrawnAt); t != nil {
		m.WithdrawnAt = *t
	}
	return m, nil
}

func (r *MemberRepository) one(ctx context.Context, op string,
	get func(*sqlc.Queries) (sqlc.Member, error)) (domain.Member, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return domain.Member{}, fmt.Errorf("%s: %w", op, err)
	}
	row, err := get(q)
	if err != nil {
		return domain.Member{}, wrap(op, err)
	}
	m, err := toMember(row)
	if err != nil {
		return domain.Member{}, fmt.Errorf("%s: %w", op, err)
	}
	return m, nil
}

// Create는 인증 대기 가입을 저장한다.
func (r *MemberRepository) Create(ctx context.Context, m domain.Member) (domain.Member, error) {
	return r.one(ctx, "create member", func(q *sqlc.Queries) (sqlc.Member, error) {
		return q.CreateMember(ctx, sqlc.CreateMemberParams{
			ID: m.ID, LoginID: m.LoginID.String(), Email: m.Email.String(),
			DisplayName: m.DisplayName.String(), PasswordHash: m.PasswordHash,
			TimeZone: m.TimeZone, Now: m.RegisteredAt,
		})
	})
}

// ByID는 회원을 읽는다.
func (r *MemberRepository) ByID(ctx context.Context, id uuid.UUID) (domain.Member, error) {
	return r.one(ctx, "get member", func(q *sqlc.Queries) (sqlc.Member, error) { return q.GetMemberByID(ctx, id) })
}

// ByLoginID는 식별자로 회원을 읽는다.
func (r *MemberRepository) ByLoginID(ctx context.Context, loginID domain.LoginID) (domain.Member, error) {
	return r.one(ctx, "get member by login id", func(q *sqlc.Queries) (sqlc.Member, error) {
		return q.GetMemberByLoginID(ctx, loginID.String())
	})
}

// ActiveByEmail은 이메일 키가 같은 활성 회원을 읽는다.
func (r *MemberRepository) ActiveByEmail(ctx context.Context, email domain.Email) (domain.Member, error) {
	return r.one(ctx, "find active member by email", func(q *sqlc.Queries) (sqlc.Member, error) {
		return q.FindActiveMemberByEmailKey(ctx, email.String())
	})
}

// LockActiveByEmail은 이메일 키가 같은 활성 회원을 FOR UPDATE로 읽는다.
func (r *MemberRepository) LockActiveByEmail(ctx context.Context, email domain.Email) (domain.Member, error) {
	return r.one(ctx, "lock active member by email", func(q *sqlc.Queries) (sqlc.Member, error) {
		return q.LockActiveMemberByEmailKeyForUpdate(ctx, email.String())
	})
}

// Lock은 회원 행에 FOR UPDATE를 건다.
func (r *MemberRepository) Lock(ctx context.Context, id uuid.UUID) (domain.Member, error) {
	return r.one(ctx, "lock member", func(q *sqlc.Queries) (sqlc.Member, error) { return q.LockMemberForUpdate(ctx, id) })
}

// LockShared는 회원 행에 FOR SHARE를 건다.
func (r *MemberRepository) LockShared(ctx context.Context, id uuid.UUID) (domain.Member, error) {
	return r.one(ctx, "lock member for share", func(q *sqlc.Queries) (sqlc.Member, error) {
		return q.LockMemberForShare(ctx, id)
	})
}

// DeleteExpiredPendingByLoginID는 같은 식별자의 기한 지난 인증 대기 가입을 지운다.
func (r *MemberRepository) DeleteExpiredPendingByLoginID(ctx context.Context, loginID domain.LoginID, now time.Time) (bool, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return false, fmt.Errorf("delete expired pending member: %w", err)
	}
	n, err := q.DeleteExpiredPendingMemberByLoginID(ctx, sqlc.DeleteExpiredPendingMemberByLoginIDParams{LoginID: loginID.String(), Now: now})
	if err != nil {
		return false, fmt.Errorf("delete expired pending member: %w", err)
	}
	return n > 0, nil
}

// DeleteExpiredPending은 기한 지난 인증 대기 가입을 모두 지운다.
func (r *MemberRepository) DeleteExpiredPending(ctx context.Context, now time.Time) (int64, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("delete expired pending members: %w", err)
	}
	n, err := q.DeleteExpiredPendingMembers(ctx, now)
	if err != nil {
		return 0, fmt.Errorf("delete expired pending members: %w", err)
	}
	return n, nil
}

// update는 조건부 갱신 쿼리를 실행하고 0행이면 ErrNotUpdated를 돌려준다.
func (r *MemberRepository) update(ctx context.Context, op string, exec func(*sqlc.Queries) (int64, error)) error {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	n, err := exec(q)
	return expectOne(op, n, err)
}

// Activate는 기한 안의 인증 대기 회원을 ACTIVE로 바꾼다.
func (r *MemberRepository) Activate(ctx context.Context, id uuid.UUID, now time.Time) error {
	return r.update(ctx, "activate member", func(q *sqlc.Queries) (int64, error) {
		return q.ActivateMember(ctx, sqlc.ActivateMemberParams{ID: id, Now: now})
	})
}

// ChangeEmail은 활성 회원의 이메일을 바꾼다.
func (r *MemberRepository) ChangeEmail(ctx context.Context, id uuid.UUID, email domain.Email, now time.Time) error {
	return r.update(ctx, "change member email", func(q *sqlc.Queries) (int64, error) {
		return q.UpdateMemberEmail(ctx, sqlc.UpdateMemberEmailParams{ID: id, Email: email.String(), Now: now})
	})
}

// ChangePasswordHash는 활성 회원의 비밀번호 해시를 바꾼다.
func (r *MemberRepository) ChangePasswordHash(ctx context.Context, id uuid.UUID, hash string, now time.Time) error {
	return r.update(ctx, "change member password hash", func(q *sqlc.Queries) (int64, error) {
		return q.UpdateMemberPasswordHash(ctx, sqlc.UpdateMemberPasswordHashParams{ID: id, PasswordHash: hash, Now: now})
	})
}

// ChangeDisplayName은 활성 회원의 표시 이름을 바꾼다.
func (r *MemberRepository) ChangeDisplayName(ctx context.Context, id uuid.UUID, name domain.DisplayName, now time.Time) error {
	return r.update(ctx, "change member display name", func(q *sqlc.Queries) (int64, error) {
		return q.UpdateMemberDisplayName(ctx, sqlc.UpdateMemberDisplayNameParams{ID: id, DisplayName: name.String(), Now: now})
	})
}

// ChangeTimeZone은 활성 회원의 시간대를 바꾼다.
func (r *MemberRepository) ChangeTimeZone(ctx context.Context, id uuid.UUID, timeZone string, now time.Time) error {
	return r.update(ctx, "change member time zone", func(q *sqlc.Queries) (int64, error) {
		return q.UpdateMemberTimeZone(ctx, sqlc.UpdateMemberTimeZoneParams{ID: id, TimeZone: timeZone, Now: now})
	})
}

// Withdraw는 활성 회원을 WITHDRAWN으로 바꾸고 식별자 외 정보를 지운다.
func (r *MemberRepository) Withdraw(ctx context.Context, id uuid.UUID, now time.Time) error {
	return r.update(ctx, "withdraw member", func(q *sqlc.Queries) (int64, error) {
		return q.WithdrawMember(ctx, sqlc.WithdrawMemberParams{ID: id, Now: now})
	})
}
