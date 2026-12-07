package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"uuid"

	"tcalendar/backend/internal/platform/clock"
)

// AccessTokenTTL은 Access Token의 수명이다(NFR-23).
const AccessTokenTTL = 15 * time.Minute

const minSecretLen = 32

// ErrInvalidToken은 모든 토큰 검증 실패를 뜻한다. 사유는 구분하지 않는다(NFR-25).
var ErrInvalidToken = errors.New("invalid access token")

// Key는 서명 키 하나이다. Secret은 32바이트 이상이어야 한다.
type Key struct {
	ID     string
	Secret []byte
}

// Tokens는 Access Token을 발급하고 검증한다.
type Tokens struct {
	clk     clock.Clock
	current Key
	keys    map[string][]byte
}

// NewTokens는 현재 키와 선택적 이전 키로 Tokens를 만든다(무중단 키 교체, 아키텍처 7.10절).
func NewTokens(clk clock.Clock, current Key, previous *Key) (*Tokens, error) {
	if clk == nil {
		return nil, errors.New("auth: clock is required")
	}
	keys := make(map[string][]byte, 2)
	for _, k := range []*Key{&current, previous} {
		if k == nil {
			continue
		}
		if k.ID == "" {
			return nil, errors.New("auth: key id is empty")
		}
		if len(k.Secret) < minSecretLen {
			return nil, fmt.Errorf("auth: key %q secret is shorter than %d bytes", k.ID, minSecretLen)
		}
		if _, dup := keys[k.ID]; dup {
			return nil, fmt.Errorf("auth: duplicate key id %q", k.ID)
		}
		keys[k.ID] = k.Secret
	}
	return &Tokens{clk: clk, current: current, keys: keys}, nil
}

type claims struct {
	jwt.RegisteredClaims
	SessionID string `json:"sid,omitempty"`
}

// Issue는 회원 ID의 Access Token을 발급한다(HS256, 헤더 kid, 클레임 sub·iat·exp).
func (t *Tokens) Issue(memberID uuid.UUID) (string, time.Time, error) {
	return t.issue(memberID, "")
}

// IssueForSession은 Issue와 같되 세션 ID 클레임(sid)을 함께 싣는다(아키텍처 7.1절).
func (t *Tokens) IssueForSession(memberID, sessionID uuid.UUID) (string, time.Time, error) {
	return t.issue(memberID, sessionID.String())
}

func (t *Tokens) issue(memberID uuid.UUID, sid string) (string, time.Time, error) {
	now := t.clk.Now().UTC()
	exp := now.Add(AccessTokenTTL)
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   memberID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
		SessionID: sid,
	})
	tok.Header["kid"] = t.current.ID
	signed, err := tok.SignedString(t.current.Secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("auth: sign access token: %w", err)
	}
	return signed, exp, nil
}

// Verify는 토큰을 검증해 회원 ID를 돌려준다. 실패는 모두 ErrInvalidToken이다.
func (t *Tokens) Verify(token string) (uuid.UUID, error) {
	id, _, err := t.VerifySession(token)
	return id, err
}

// VerifySession은 Verify와 같되 세션 ID 클레임(sid)도 돌려준다. sid가 없거나 형식이 틀리면 uuid.Nil()이다
// (세션 없이 발급한 토큰). 서명·만료 검증은 Verify와 같다.
func (t *Tokens) VerifySession(token string) (memberID, sessionID uuid.UUID, err error) {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithoutClaimsValidation(),
	)
	var c claims
	parsed, err := parser.ParseWithClaims(token, &c, func(tk *jwt.Token) (any, error) {
		kid, ok := tk.Header["kid"].(string)
		if !ok {
			return nil, ErrInvalidToken
		}
		secret, ok := t.keys[kid]
		if !ok {
			return nil, ErrInvalidToken
		}
		return secret, nil
	})
	if err != nil || !parsed.Valid {
		return uuid.Nil(), uuid.Nil(), ErrInvalidToken
	}
	if c.ExpiresAt == nil || !t.clk.Now().Before(c.ExpiresAt.Time) {
		return uuid.Nil(), uuid.Nil(), ErrInvalidToken
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return uuid.Nil(), uuid.Nil(), ErrInvalidToken
	}
	sid := uuid.Nil()
	if c.SessionID != "" {
		if parsedSID, err := uuid.Parse(c.SessionID); err == nil {
			sid = parsedSID
		}
	}
	return id, sid, nil
}
