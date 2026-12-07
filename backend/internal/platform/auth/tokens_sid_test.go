package auth_test

// 세션 ID(sid) 클레임 시험(BE-16, 아키텍처 7.1절, Q-79).
// VerifySession과 AuthenticateSession이 sid가 있을 때와 없을 때, 잘못된 토큰일 때 어떻게 동작하는지 본다.

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"

	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
)

func TestTokens_Q79_VerifySessionReturnsSID(t *testing.T) {
	clk := clock.NewFixed(t0)
	tk := newTokens(t, clk, nil)
	member, session := uuid.NewV7(), uuid.NewV7()

	t.Run("IssueForSession 토큰은 회원과 sid를 돌려준다", func(t *testing.T) {
		token, exp, err := tk.IssueForSession(member, session)
		if err != nil {
			t.Fatal(err)
		}
		if !exp.Equal(t0.Add(auth.AccessTokenTTL)) {
			t.Fatalf("exp = %v", exp)
		}
		gotMember, gotSession, err := tk.VerifySession(token)
		if err != nil || gotMember != member || gotSession != session {
			t.Fatalf("VerifySession = (%v, %v, %v), want (%v, %v, nil)", gotMember, gotSession, err, member, session)
		}
	})

	t.Run("Verify는 sid 토큰에서도 회원만 돌려준다", func(t *testing.T) {
		token, _, err := tk.IssueForSession(member, session)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := tk.Verify(token); err != nil || got != member {
			t.Fatalf("Verify = (%v, %v)", got, err)
		}
	})

	t.Run("Issue 토큰은 sid가 Nil이다", func(t *testing.T) {
		token, _, err := tk.Issue(member)
		if err != nil {
			t.Fatal(err)
		}
		gotMember, gotSession, err := tk.VerifySession(token)
		if err != nil || gotMember != member || gotSession != uuid.Nil() {
			t.Fatalf("VerifySession = (%v, %v, %v), want sid Nil", gotMember, gotSession, err)
		}
	})

	t.Run("sid 형식이 틀린 토큰은 sid Nil이고 인증은 유지된다", func(t *testing.T) {
		claims := claimsFor(member.String(), t0.Add(auth.AccessTokenTTL))
		claims["sid"] = "not-a-uuid"
		token := forge(t, jwt.SigningMethodHS256, currentKey.Secret, currentKey.ID, claims)
		gotMember, gotSession, err := tk.VerifySession(token)
		if err != nil || gotMember != member || gotSession != uuid.Nil() {
			t.Fatalf("VerifySession = (%v, %v, %v)", gotMember, gotSession, err)
		}
	})

	t.Run("sid가 있어도 만료·서명·sub 검증은 그대로다", func(t *testing.T) {
		expired := claimsFor(member.String(), t0)
		expired["sid"] = session.String()
		badSub := claimsFor("not-a-uuid", t0.Add(auth.AccessTokenTTL))
		badSub["sid"] = session.String()
		noExp := jwt.MapClaims{"sub": member.String(), "sid": session.String()}
		cases := map[string]string{
			"만료(exp == now)": forge(t, jwt.SigningMethodHS256, currentKey.Secret, currentKey.ID, expired),
			"다른 키 서명":        forge(t, jwt.SigningMethodHS256, []byte("another-secret-0123456789abcdef!!"), currentKey.ID, claimsFor(member.String(), t0.Add(time.Hour))),
			"sub 형식 오류":      forge(t, jwt.SigningMethodHS256, currentKey.Secret, currentKey.ID, badSub),
			"exp 없음":         forge(t, jwt.SigningMethodHS256, currentKey.Secret, currentKey.ID, noExp),
			"쓰레기":            "garbage",
		}
		for name, token := range cases {
			gotMember, gotSession, err := tk.VerifySession(token)
			if !errors.Is(err, auth.ErrInvalidToken) || gotMember != uuid.Nil() || gotSession != uuid.Nil() {
				t.Errorf("%s: VerifySession = (%v, %v, %v), want ErrInvalidToken and Nil ids", name, gotMember, gotSession, err)
			}
		}
	})
}

func TestAuthenticator_Q79_AuthenticateSession(t *testing.T) {
	clk := clock.NewFixed(t0)
	tk := newTokens(t, clk, nil)
	member, session := uuid.NewV7(), uuid.NewV7()
	active := func(context.Context, uuid.UUID) (bool, error) { return true, nil }
	inactive := func(context.Context, uuid.UUID) (bool, error) { return false, nil }
	failing := func(context.Context, uuid.UUID) (bool, error) { return false, errors.New("db down") }

	sessionToken, _, err := tk.IssueForSession(member, session)
	if err != nil {
		t.Fatal(err)
	}
	plainToken, _, err := tk.Issue(member)
	if err != nil {
		t.Fatal(err)
	}

	newSA := func(t *testing.T, f auth.MemberActiveFunc) httpx.SessionAuthenticator {
		t.Helper()
		sa, ok := auth.NewAuthenticator(tk, f).(httpx.SessionAuthenticator)
		if !ok {
			t.Fatal("NewAuthenticator의 결과가 httpx.SessionAuthenticator가 아니다")
		}
		return sa
	}

	t.Run("sid 토큰은 회원과 sid를 돌려준다", func(t *testing.T) {
		gotMember, gotSession, err := newSA(t, active).AuthenticateSession(context.Background(), "Bearer "+sessionToken)
		if err != nil || gotMember != member || gotSession != session {
			t.Fatalf("got (%v, %v, %v)", gotMember, gotSession, err)
		}
	})

	t.Run("Authenticate는 같은 토큰에서 회원만 돌려준다", func(t *testing.T) {
		got, err := newSA(t, active).Authenticate(context.Background(), "Bearer "+sessionToken)
		if err != nil || got != member {
			t.Fatalf("got (%v, %v)", got, err)
		}
	})

	t.Run("sid 없는 토큰은 sid가 Nil이다", func(t *testing.T) {
		gotMember, gotSession, err := newSA(t, active).AuthenticateSession(context.Background(), "Bearer "+plainToken)
		if err != nil || gotMember != member || gotSession != uuid.Nil() {
			t.Fatalf("got (%v, %v, %v)", gotMember, gotSession, err)
		}
	})

	t.Run("실패는 모두 Nil과 오류다", func(t *testing.T) {
		cases := []struct {
			name   string
			active auth.MemberActiveFunc
			header string
			is     error
		}{
			{"헤더 없음", active, "", auth.ErrInvalidToken},
			{"Bearer 아님", active, "Basic " + sessionToken, auth.ErrInvalidToken},
			{"빈 토큰", active, "Bearer ", auth.ErrInvalidToken},
			{"토큰에 공백", active, "Bearer " + sessionToken + " x", auth.ErrInvalidToken},
			{"무효 토큰", active, "Bearer garbage", auth.ErrInvalidToken},
			{"비활성 회원", inactive, "Bearer " + sessionToken, nil},
			{"활성 확인 함수 없음", nil, "Bearer " + sessionToken, nil},
			{"활성 확인 오류", failing, "Bearer " + sessionToken, nil},
		}
		for _, tc := range cases {
			gotMember, gotSession, err := newSA(t, tc.active).AuthenticateSession(context.Background(), tc.header)
			if err == nil || gotMember != uuid.Nil() || gotSession != uuid.Nil() {
				t.Errorf("%s: got (%v, %v, %v), want error and Nil ids", tc.name, gotMember, gotSession, err)
			}
			if tc.is != nil && !errors.Is(err, tc.is) {
				t.Errorf("%s: err = %v, want %v", tc.name, err, tc.is)
			}
		}
	})
}
