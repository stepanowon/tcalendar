package auth_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
)

const publicOrigin = "https://tcalendar.example"

type authEnv struct {
	handler http.Handler
	clk     *clock.Fixed
	tokens  *auth.Tokens
}

// newAuthEnv는 NewAuthenticator를 httpx 서버의 Authenticator로 연결한 시험 서버를 만든다.
func newAuthEnv(t *testing.T, isActive auth.MemberActiveFunc) *authEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	clk := clock.NewFixed(t0)
	tokens := newTokens(t, clk, &previousKey)
	srv, err := httpx.NewServer(httpx.Options{
		Logger:        slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
		Clock:         clk,
		PublicOrigin:  publicOrigin,
		Authenticator: auth.NewAuthenticator(tokens, isActive),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	srv.Protected.GET("/me", func(c *gin.Context) {
		id, ok := httpx.MemberID(c)
		c.JSON(http.StatusOK, gin.H{"memberId": id.String(), "ok": ok})
	})
	return &authEnv{handler: srv.Handler, clk: clk, tokens: tokens}
}

func (e *authEnv) get(authorization string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	if authorization != "" {
		r.Header.Set("Authorization", authorization)
	}
	w := httptest.NewRecorder()
	e.handler.ServeHTTP(w, r)
	return w
}

func assertUnauthenticated(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %s)", w.Code, w.Body.String())
	}
	var p struct {
		Code   string `json:"code"`
		Status int    `json:"status"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatalf("body is not JSON: %q", w.Body.String())
	}
	if p.Code != "UNAUTHENTICATED" || p.Status != http.StatusUnauthorized {
		t.Errorf("problem = %+v", p)
	}
}

func alwaysActive(context.Context, uuid.UUID) (bool, error) { return true, nil }

func TestAuthenticator_NFR23_ValidTokenReachesProtected(t *testing.T) {
	var seen uuid.UUID
	e := newAuthEnv(t, func(_ context.Context, id uuid.UUID) (bool, error) {
		seen = id
		return true, nil
	})
	id := uuid.NewV7()
	token, _, err := e.tokens.Issue(id)
	if err != nil {
		t.Fatal(err)
	}

	w := e.get("Bearer " + token)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		MemberID string `json:"memberId"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.MemberID != id.String() {
		t.Errorf("body = %s (%v)", w.Body.String(), err)
	}
	if seen != id {
		t.Errorf("isActive가 받은 ID = %v, want %v", seen, id)
	}
}

func TestAuthenticator_NFR23_PreviousKeyTokenPassesAfterRotation(t *testing.T) {
	e := newAuthEnv(t, alwaysActive)
	id := uuid.NewV7()
	token := forge(t, jwt.SigningMethodHS256, previousKey.Secret, previousKey.ID, claimsFor(id.String(), t0.Add(auth.AccessTokenTTL)))
	if w := e.get("Bearer " + token); w.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
}

func TestAuthenticator_NFR23_ExpiredTokenIs401(t *testing.T) {
	e := newAuthEnv(t, alwaysActive)
	token, _, err := e.tokens.Issue(uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(auth.AccessTokenTTL - time.Second)
	if w := e.get("Bearer " + token); w.Code != http.StatusOK {
		t.Fatalf("만료 직전 status = %d", w.Code)
	}
	e.clk.Advance(time.Second)
	assertUnauthenticated(t, e.get("Bearer "+token))
	e.clk.Advance(time.Hour)
	assertUnauthenticated(t, e.get("Bearer "+token))
}

func TestAuthenticator_NFR23_ForgedTokensAre401(t *testing.T) {
	e := newAuthEnv(t, alwaysActive)
	id := uuid.NewV7().String()
	exp := t0.Add(auth.AccessTokenTTL)
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	cases := map[string]string{
		"다른 키로 서명":     forge(t, jwt.SigningMethodHS256, []byte("another-secret-0123456789abcdefg"), currentKey.ID, claimsFor(id, exp)),
		"HS512":        forge(t, jwt.SigningMethodHS512, currentKey.Secret, currentKey.ID, claimsFor(id, exp)),
		"none":         forge(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, currentKey.ID, claimsFor(id, exp)),
		"RS256":        forge(t, jwt.SigningMethodRS256, rsaKey, currentKey.ID, claimsFor(id, exp)),
		"모르는 kid":      forge(t, jwt.SigningMethodHS256, currentKey.Secret, "k99", claimsFor(id, exp)),
		"sub가 UUID 아님": forge(t, jwt.SigningMethodHS256, currentKey.Secret, currentKey.ID, claimsFor("12345", exp)),
		"쓰레기":          "garbage",
	}
	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			assertUnauthenticated(t, e.get("Bearer "+token))
		})
	}
}

func TestAuthenticator_NFR23_OnlyBearerPrefixAccepted(t *testing.T) {
	e := newAuthEnv(t, alwaysActive)
	token, _, err := e.tokens.Issue(uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}
	for name, header := range map[string]string{
		"헤더 없음":        "",
		"접두사 없음":       token,
		"bearer 소문자":   "bearer " + token,
		"BEARER 대문자":   "BEARER " + token,
		"Basic":        "Basic " + token,
		"토큰이 빈 Bearer": "Bearer ",
		"Bearer만":      "Bearer",
		"Token 접두사":    "Token " + token,
	} {
		t.Run(name, func(t *testing.T) {
			assertUnauthenticated(t, e.get(header))
		})
	}
}

func TestAuthenticator_NFR25_WithdrawnOrFailingLookupIs401(t *testing.T) {
	token := func(e *authEnv) string {
		tok, _, err := e.tokens.Issue(uuid.NewV7())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}

	t.Run("탈퇴한 회원(isActive false)", func(t *testing.T) {
		e := newAuthEnv(t, func(context.Context, uuid.UUID) (bool, error) { return false, nil })
		assertUnauthenticated(t, e.get("Bearer "+token(e)))
	})
	t.Run("isActive 오류는 인증 실패로 닫는다", func(t *testing.T) {
		e := newAuthEnv(t, func(context.Context, uuid.UUID) (bool, error) { return false, errors.New("db down") })
		assertUnauthenticated(t, e.get("Bearer "+token(e)))
	})
	t.Run("isActive가 true와 오류를 함께 돌려줘도 통과시키지 않는다", func(t *testing.T) {
		e := newAuthEnv(t, func(context.Context, uuid.UUID) (bool, error) { return true, errors.New("partial") })
		assertUnauthenticated(t, e.get("Bearer "+token(e)))
	})
}
