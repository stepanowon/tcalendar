package auth

import (
	"context"
	"errors"
	"strings"

	"uuid"

	"tcalendar/backend/internal/platform/httpx"
)

// MemberActiveFunc는 회원이 활성(탈퇴하지 않음) 상태인지 돌려준다. 조립 루트가 주입한다.
type MemberActiveFunc func(ctx context.Context, memberID uuid.UUID) (bool, error)

var errInactiveMember = errors.New("member is not active")

const bearerPrefix = "Bearer "

type authenticator struct {
	tokens   *Tokens
	isActive MemberActiveFunc
}

// NewAuthenticator는 "Bearer <토큰>" 헤더로 회원을 확인하는 httpx.Authenticator를 만든다.
// 돌려주는 값은 httpx.SessionAuthenticator도 구현한다(세션 ID 클레임을 컨텍스트에 싣는다).
func NewAuthenticator(t *Tokens, isActive MemberActiveFunc) httpx.Authenticator {
	return &authenticator{tokens: t, isActive: isActive}
}

func (a *authenticator) Authenticate(ctx context.Context, authorization string) (uuid.UUID, error) {
	id, _, err := a.AuthenticateSession(ctx, authorization)
	return id, err
}

// AuthenticateSession은 Authenticate와 같되 Access Token의 세션 ID(sid)도 돌려준다. sid가 없으면 uuid.Nil()이다.
func (a *authenticator) AuthenticateSession(ctx context.Context, authorization string) (uuid.UUID, uuid.UUID, error) {
	if !strings.HasPrefix(authorization, bearerPrefix) {
		return uuid.Nil(), uuid.Nil(), ErrInvalidToken
	}
	token := authorization[len(bearerPrefix):]
	if token == "" || strings.ContainsAny(token, " \t") {
		return uuid.Nil(), uuid.Nil(), ErrInvalidToken
	}
	id, sid, err := a.tokens.VerifySession(token)
	if err != nil {
		return uuid.Nil(), uuid.Nil(), err
	}
	if a.isActive == nil {
		return uuid.Nil(), uuid.Nil(), errInactiveMember
	}
	active, err := a.isActive(ctx, id)
	if err != nil {
		return uuid.Nil(), uuid.Nil(), err
	}
	if !active {
		return uuid.Nil(), uuid.Nil(), errInactiveMember
	}
	return id, sid, nil
}
