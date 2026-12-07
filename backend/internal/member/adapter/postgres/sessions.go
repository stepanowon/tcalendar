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

// SessionRepository는 app.Sessions의 PostgreSQL 구현이다.
type SessionRepository struct{ tx *db.TxManager }

// NewSessionRepository는 세션·토큰 저장소를 만든다.
func NewSessionRepository(tx *db.TxManager) *SessionRepository { return &SessionRepository{tx: tx} }

// Create는 세션을 저장한다.
func (r *SessionRepository) Create(ctx context.Context, s app.Session) (app.Session, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return app.Session{}, fmt.Errorf("create auth session: %w", err)
	}
	row, err := q.CreateAuthSession(ctx, sqlc.CreateAuthSessionParams{ID: s.ID, MemberID: s.MemberID, Now: s.CreatedAt})
	if err != nil {
		return app.Session{}, fmt.Errorf("create auth session: %w", err)
	}
	return app.Session{ID: row.ID, MemberID: row.MemberID, CreatedAt: row.CreatedAt.UTC()}, nil
}

// IssueToken은 세션의 현재 Refresh Token 행을 저장한다. 회원 ID는 채우지 않는다(호출자가 세션에서 안다).
func (r *SessionRepository) IssueToken(ctx context.Context, sessionID uuid.UUID, hash []byte, now time.Time) (app.RefreshToken, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return app.RefreshToken{}, fmt.Errorf("issue refresh token: %w", err)
	}
	row, err := q.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{SessionID: sessionID, TokenHash: hash, Now: now})
	if err != nil {
		return app.RefreshToken{}, fmt.Errorf("issue refresh token: %w", err)
	}
	return app.RefreshToken{
		ID: row.ID, SessionID: row.SessionID, TokenHash: row.TokenHash,
		IssuedAt: row.IssuedAt.UTC(), ExpiresAt: row.ExpiresAt.UTC(), RotatedAt: optTime(row.RotatedAt),
	}, nil
}

// LockToken은 해시로 토큰 행에 FOR UPDATE를 건다.
func (r *SessionRepository) LockToken(ctx context.Context, hash []byte) (app.RefreshToken, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return app.RefreshToken{}, fmt.Errorf("lock refresh token: %w", err)
	}
	row, err := q.LockRefreshTokenByHashForUpdate(ctx, hash)
	if err != nil {
		return app.RefreshToken{}, wrap("lock refresh token", err)
	}
	return app.RefreshToken{
		ID: row.ID, SessionID: row.SessionID, MemberID: row.MemberID, TokenHash: row.TokenHash,
		IssuedAt: row.IssuedAt.UTC(), ExpiresAt: row.ExpiresAt.UTC(), RotatedAt: optTime(row.RotatedAt),
	}, nil
}

// RotateToken은 현재이고 만료 전인 토큰만 회전 표시한다.
func (r *SessionRepository) RotateToken(ctx context.Context, tokenID uuid.UUID, now time.Time) error {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return fmt.Errorf("rotate refresh token: %w", err)
	}
	n, err := q.RotateRefreshToken(ctx, sqlc.RotateRefreshTokenParams{ID: tokenID, Now: now})
	return expectOne("rotate refresh token", n, err)
}

// Delete는 회원의 세션 하나를 지운다. 지웠으면 true다.
func (r *SessionRepository) Delete(ctx context.Context, sessionID, memberID uuid.UUID) (bool, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return false, fmt.Errorf("delete auth session: %w", err)
	}
	n, err := q.DeleteAuthSession(ctx, sqlc.DeleteAuthSessionParams{ID: sessionID, MemberID: memberID})
	if err != nil {
		return false, fmt.Errorf("delete auth session: %w", err)
	}
	return n > 0, nil
}

// DeleteOthers는 현재 세션 외 회원의 세션을 지운다.
func (r *SessionRepository) DeleteOthers(ctx context.Context, memberID, currentSessionID uuid.UUID) (int64, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("delete other auth sessions: %w", err)
	}
	n, err := q.DeleteOtherAuthSessions(ctx, sqlc.DeleteOtherAuthSessionsParams{MemberID: memberID, CurrentSessionID: currentSessionID})
	if err != nil {
		return 0, fmt.Errorf("delete other auth sessions: %w", err)
	}
	return n, nil
}

// DeleteByMember는 회원의 세션을 모두 지운다.
func (r *SessionRepository) DeleteByMember(ctx context.Context, memberID uuid.UUID) (int64, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("delete member auth sessions: %w", err)
	}
	n, err := q.DeleteAuthSessionsByMember(ctx, memberID)
	if err != nil {
		return 0, fmt.Errorf("delete member auth sessions: %w", err)
	}
	return n, nil
}

// DeleteExpiredTokens는 만료 토큰을 지운다.
func (r *SessionRepository) DeleteExpiredTokens(ctx context.Context, now time.Time) (int64, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("delete expired refresh tokens: %w", err)
	}
	n, err := q.DeleteExpiredRefreshTokens(ctx, now)
	if err != nil {
		return 0, fmt.Errorf("delete expired refresh tokens: %w", err)
	}
	return n, nil
}

// DeleteSessionsWithoutTokens는 토큰이 남지 않은 세션을 지운다.
func (r *SessionRepository) DeleteSessionsWithoutTokens(ctx context.Context) (int64, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return 0, fmt.Errorf("delete sessions without tokens: %w", err)
	}
	n, err := q.DeleteAuthSessionsWithoutTokens(ctx)
	if err != nil {
		return 0, fmt.Errorf("delete sessions without tokens: %w", err)
	}
	return n, nil
}

// RotateCurrent는 회원의 세션에 있는 현재 Refresh Token을 회전 표시한다(비밀번호 변경, Q-79). 회전했으면 true,
// 세션이 없거나 다른 회원의 것이거나 현재 토큰이 없으면 false다.
func (r *SessionRepository) RotateCurrent(ctx context.Context, sessionID, memberID uuid.UUID, now time.Time) (bool, error) {
	q, err := queries(ctx, r.tx)
	if err != nil {
		return false, fmt.Errorf("rotate current refresh token: %w", err)
	}
	n, err := q.RotateCurrentRefreshTokenOfSession(ctx, sqlc.RotateCurrentRefreshTokenOfSessionParams{
		Now: now, SessionID: sessionID, MemberID: memberID,
	})
	if err != nil {
		return false, fmt.Errorf("rotate current refresh token: %w", err)
	}
	return n > 0, nil
}
