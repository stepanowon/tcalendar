package auth_test

import (
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"

	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
)

var (
	t0 = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

	currentKey  = auth.Key{ID: "k2", Secret: []byte("current-secret-0123456789abcdef!")}
	previousKey = auth.Key{ID: "k1", Secret: []byte("previous-secret-0123456789abcde!")}
)

// forge는 임의의 알고리즘과 키로 토큰을 만든다. 서명 방식 혼동 공격 시험용이다.
func forge(t *testing.T, method jwt.SigningMethod, key any, kid string, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(method, claims)
	if kid != "" {
		tok.Header["kid"] = kid
	}
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return s
}

func claimsFor(sub string, exp time.Time) jwt.MapClaims {
	return jwt.MapClaims{"sub": sub, "exp": exp.Unix(), "iat": t0.Unix()}
}

func newTokens(t *testing.T, clk clock.Clock, prev *auth.Key) *auth.Tokens {
	t.Helper()
	tk, err := auth.NewTokens(clk, currentKey, prev)
	if err != nil {
		t.Fatalf("NewTokens: %v", err)
	}
	return tk
}

func TestTokens_NFR23_NewTokensRejectsInvalidKeys(t *testing.T) {
	clk := clock.NewFixed(t0)
	good := auth.Key{ID: "a", Secret: make([]byte, 32)}
	cases := []struct {
		name    string
		current auth.Key
		prev    *auth.Key
	}{
		{"현재 키 ID가 빈 값", auth.Key{ID: "", Secret: make([]byte, 32)}, nil},
		{"현재 키 비밀이 31바이트", auth.Key{ID: "a", Secret: make([]byte, 31)}, nil},
		{"현재 키 비밀이 비어 있음", auth.Key{ID: "a"}, nil},
		{"이전 키 ID가 빈 값", good, &auth.Key{ID: "", Secret: make([]byte, 32)}},
		{"이전 키 비밀이 짧음", good, &auth.Key{ID: "b", Secret: make([]byte, 8)}},
		{"현재·이전 키 ID 중복", good, &auth.Key{ID: "a", Secret: make([]byte, 32)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tk, err := auth.NewTokens(clk, tc.current, tc.prev); err == nil || tk != nil {
				t.Fatalf("NewTokens = (%v, %v), want error", tk, err)
			}
		})
	}

	t.Run("32바이트 비밀과 이전 키 없음은 통과", func(t *testing.T) {
		if _, err := auth.NewTokens(clk, good, nil); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("이전 키가 있으면 통과", func(t *testing.T) {
		if _, err := auth.NewTokens(clk, currentKey, &previousKey); err != nil {
			t.Fatal(err)
		}
	})
}

func TestTokens_NFR23_IssueSetsFifteenMinuteExpiryAndRoundTrips(t *testing.T) {
	clk := clock.NewFixed(t0)
	tk := newTokens(t, clk, nil)
	id := uuid.NewV7()

	token, expiresAt, err := tk.Issue(id)
	if err != nil {
		t.Fatal(err)
	}
	if want := t0.Add(auth.AccessTokenTTL); !expiresAt.Equal(want) {
		t.Errorf("expiresAt = %v, want %v", expiresAt, want)
	}
	if auth.AccessTokenTTL != 15*time.Minute {
		t.Errorf("AccessTokenTTL = %v", auth.AccessTokenTTL)
	}
	if n := strings.Count(token, "."); n != 2 {
		t.Fatalf("token has %d dots", n)
	}

	// 헤더와 클레임 확인: HS256, kid, sub, exp.
	parsed, _, err := jwt.NewParser().ParseUnverified(token, jwt.MapClaims{})
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Header["alg"] != "HS256" || parsed.Header["kid"] != currentKey.ID {
		t.Errorf("header = %v", parsed.Header)
	}
	claims := parsed.Claims.(jwt.MapClaims)
	if claims["sub"] != id.String() {
		t.Errorf("sub = %v", claims["sub"])
	}
	if exp, _ := claims["exp"].(float64); int64(exp) != expiresAt.Unix() {
		t.Errorf("exp = %v, want %d", claims["exp"], expiresAt.Unix())
	}

	got, err := tk.Verify(token)
	if err != nil {
		t.Fatal(err)
	}
	if got != id {
		t.Errorf("Verify = %v, want %v", got, id)
	}
}

func TestTokens_NFR23_VerifyExpiryBoundary(t *testing.T) {
	clk := clock.NewFixed(t0)
	tk := newTokens(t, clk, nil)
	token, _, err := tk.Issue(uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}

	clk.Advance(auth.AccessTokenTTL - time.Second)
	if _, err := tk.Verify(token); err != nil {
		t.Fatalf("만료 1초 전에는 유효해야 한다: %v", err)
	}
	clk.Advance(time.Second) // now == exp
	if _, err := tk.Verify(token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("정확히 15분 시점은 거부해야 한다: %v", err)
	}
	clk.Advance(time.Hour)
	if _, err := tk.Verify(token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("만료 후: %v", err)
	}
}

func TestTokens_NFR23_VerifyRejectsForgedAndMalformed(t *testing.T) {
	clk := clock.NewFixed(t0)
	tk := newTokens(t, clk, &previousKey)
	id := uuid.NewV7().String()
	exp := t0.Add(auth.AccessTokenTTL)

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	valid := forge(t, jwt.SigningMethodHS256, currentKey.Secret, currentKey.ID, claimsFor(id, exp))
	if _, err := tk.Verify(valid); err != nil {
		t.Fatalf("기준 토큰이 유효하지 않다: %v", err)
	}

	cases := map[string]string{
		"빈 문자열":             "",
		"JWT 형식이 아님":        "not-a-jwt",
		"점 두 개만":            "..",
		"서명 변조":             valid[:len(valid)-2] + "AA",
		"다른 비밀로 서명":         forge(t, jwt.SigningMethodHS256, []byte("another-secret-0123456789abcdefg"), currentKey.ID, claimsFor(id, exp)),
		"HS512":             forge(t, jwt.SigningMethodHS512, currentKey.Secret, currentKey.ID, claimsFor(id, exp)),
		"HS384":             forge(t, jwt.SigningMethodHS384, currentKey.Secret, currentKey.ID, claimsFor(id, exp)),
		"alg none":          forge(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, currentKey.ID, claimsFor(id, exp)),
		"RS256":             forge(t, jwt.SigningMethodRS256, rsaKey, currentKey.ID, claimsFor(id, exp)),
		"모르는 kid":           forge(t, jwt.SigningMethodHS256, currentKey.Secret, "k99", claimsFor(id, exp)),
		"kid 없음":            forge(t, jwt.SigningMethodHS256, currentKey.Secret, "", claimsFor(id, exp)),
		"sub가 UUID 아님":      forge(t, jwt.SigningMethodHS256, currentKey.Secret, currentKey.ID, claimsFor("not-a-uuid", exp)),
		"sub가 빈 값":          forge(t, jwt.SigningMethodHS256, currentKey.Secret, currentKey.ID, claimsFor("", exp)),
		"sub 없음":            forge(t, jwt.SigningMethodHS256, currentKey.Secret, currentKey.ID, jwt.MapClaims{"exp": exp.Unix()}),
		"만료된 토큰":            forge(t, jwt.SigningMethodHS256, currentKey.Secret, currentKey.ID, claimsFor(id, t0.Add(-time.Second))),
		"정확히 exp인 토큰":       forge(t, jwt.SigningMethodHS256, currentKey.Secret, currentKey.ID, claimsFor(id, t0)),
		"kid는 현재, 비밀은 이전 키": forge(t, jwt.SigningMethodHS256, previousKey.Secret, currentKey.ID, claimsFor(id, exp)),
	}
	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := tk.Verify(token)
			if !errors.Is(err, auth.ErrInvalidToken) {
				t.Fatalf("Verify = (%v, %v), want ErrInvalidToken", got, err)
			}
			if got != (uuid.UUID{}) {
				t.Errorf("실패 시 회원 ID는 0 값이어야 한다: %v", got)
			}
		})
	}
}

func TestTokens_NFR23_PreviousKeyAcceptedOnlyWhenConfigured(t *testing.T) {
	clk := clock.NewFixed(t0)
	id := uuid.NewV7()
	old, err := auth.NewTokens(clk, previousKey, nil)
	if err != nil {
		t.Fatal(err)
	}
	oldToken, _, err := old.Issue(id)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("키 교체 후 이전 키 토큰도 통과", func(t *testing.T) {
		rotated := newTokens(t, clk, &previousKey)
		got, err := rotated.Verify(oldToken)
		if err != nil || got != id {
			t.Fatalf("Verify = (%v, %v)", got, err)
		}
		// 새 토큰은 현재 키로 발급된다.
		fresh, _, err := rotated.Issue(id)
		if err != nil {
			t.Fatal(err)
		}
		p, _, err := jwt.NewParser().ParseUnverified(fresh, jwt.MapClaims{})
		if err != nil {
			t.Fatal(err)
		}
		if p.Header["kid"] != currentKey.ID {
			t.Errorf("kid = %v, want %s", p.Header["kid"], currentKey.ID)
		}
	})
	t.Run("이전 키를 빼면 거부", func(t *testing.T) {
		if _, err := newTokens(t, clk, nil).Verify(oldToken); !errors.Is(err, auth.ErrInvalidToken) {
			t.Fatalf("Verify err = %v", err)
		}
	})
}
