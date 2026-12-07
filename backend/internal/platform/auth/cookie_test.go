package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"tcalendar/backend/internal/platform/auth"
)

const (
	wantIssued  = "__Secure-tc_rt=abc123_-XYZ; HttpOnly; Secure; SameSite=Strict; Path=/api/v1/auth/sessions; Max-Age=1209600"
	wantCleared = "__Secure-tc_rt=; HttpOnly; Secure; SameSite=Strict; Path=/api/v1/auth/sessions; Max-Age=0"
)

func TestRefreshCookie_Q203_IssuedStringMatchesSpecExactly(t *testing.T) {
	if got := auth.RefreshCookie("abc123_-XYZ"); got != wantIssued {
		t.Errorf("RefreshCookie =\n  %q\nwant\n  %q", got, wantIssued)
	}
	if auth.RefreshCookieName != "__Secure-tc_rt" || auth.RefreshCookiePath != "/api/v1/auth/sessions" {
		t.Errorf("name/path = %q %q", auth.RefreshCookieName, auth.RefreshCookiePath)
	}
}

func TestRefreshCookie_Q203_EmptyValueDeletesCookie(t *testing.T) {
	if got := auth.RefreshCookie(""); got != wantCleared {
		t.Errorf("RefreshCookie(\"\") =\n  %q\nwant\n  %q", got, wantCleared)
	}
}

func TestRefreshCookie_OPS03_ParsedAttributes(t *testing.T) {
	t.Run("발급", func(t *testing.T) {
		c, err := http.ParseSetCookie(auth.RefreshCookie("abc123_-XYZ"))
		if err != nil {
			t.Fatal(err)
		}
		if c.Name != "__Secure-tc_rt" || c.Value != "abc123_-XYZ" {
			t.Errorf("name/value = %q/%q", c.Name, c.Value)
		}
		if !c.HttpOnly || !c.Secure {
			t.Errorf("HttpOnly=%v Secure=%v", c.HttpOnly, c.Secure)
		}
		if c.SameSite != http.SameSiteStrictMode {
			t.Errorf("SameSite = %v", c.SameSite)
		}
		if c.Path != "/api/v1/auth/sessions" {
			t.Errorf("Path = %q", c.Path)
		}
		if c.MaxAge != 14*24*60*60 {
			t.Errorf("MaxAge = %d", c.MaxAge)
		}
		if c.Domain != "" {
			t.Errorf("Domain은 비워야 한다(호스트 한정): %q", c.Domain)
		}
	})
	t.Run("삭제", func(t *testing.T) {
		c, err := http.ParseSetCookie(auth.RefreshCookie(""))
		if err != nil {
			t.Fatal(err)
		}
		if c.Value != "" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/api/v1/auth/sessions" {
			t.Errorf("cookie = %+v", c)
		}
		// net/http는 "Max-Age=0"을 MaxAge < 0(즉시 삭제)으로 해석한다.
		if c.MaxAge >= 0 {
			t.Errorf("MaxAge = %d, want < 0 (Max-Age=0)", c.MaxAge)
		}
	})
}

func TestRefreshCookie_Q203_ReadRefreshCookie(t *testing.T) {
	cases := []struct {
		name    string
		cookies []*http.Cookie
		want    string
		wantOK  bool
	}{
		{"쿠키 없음", nil, "", false},
		{"있음", []*http.Cookie{{Name: "__Secure-tc_rt", Value: "tok"}}, "tok", true},
		{"다른 이름만", []*http.Cookie{{Name: "tc_rt", Value: "tok"}, {Name: "session", Value: "x"}}, "", false},
		{"다른 쿠키와 함께", []*http.Cookie{{Name: "theme", Value: "dark"}, {Name: "__Secure-tc_rt", Value: "tok2"}}, "tok2", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sessions/refresh", nil)
			for _, c := range tc.cookies {
				r.AddCookie(c)
			}
			got, ok := auth.ReadRefreshCookie(r)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("ReadRefreshCookie = (%q, %v), want (%q, %v)", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
