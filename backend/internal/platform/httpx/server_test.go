package httpx_test

import (
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
)

func TestServer_AC11_UnregisteredAndProtectedWithoutTokenAre401(t *testing.T) {
	e := newEnv(t, nil)
	cases := []struct{ name, path string }{
		{"등록 안 된 /api/v1 경로", "/api/v1/nope"},
		{"등록 안 된 /api 밖 경로", "/other"},
		{"Protected 라우트", "/api/v1/items/abc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := e.get(tc.path)
			p := assertProblem(t, w, http.StatusUnauthorized, "UNAUTHENTICATED", tc.path)
			if p.Type != "urn:tcalendar:error:UNAUTHENTICATED" {
				t.Errorf("type = %q", p.Type)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("Cache-Control = %q", w.Header().Get("Cache-Control"))
			}
		})
	}
}

func TestServer_AC11_InvalidTokenIs401(t *testing.T) {
	e := newEnv(t, nil)
	for _, path := range []string{"/api/v1/items/abc", "/api/v1/nope", "/other"} {
		for _, authz := range []string{"Bearer wrong", "Basic YWxpY2U6eA==", ""} {
			w := e.get(path, "Authorization", authz)
			assertProblem(t, w, http.StatusUnauthorized, "UNAUTHENTICATED", path)
		}
	}
}

func TestServer_AC11_ValidTokenReachesProtectedAndNoRouteIs404(t *testing.T) {
	e := newEnv(t, nil)

	t.Run("Protected는 200이고 핸들러가 회원 ID를 받는다", func(t *testing.T) {
		for _, tc := range []struct {
			auth []string
			want string
		}{{aliceAuth, aliceID.String()}, {bobAuth, bobID.String()}} {
			w := e.get("/api/v1/items/1", tc.auth...)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", w.Code, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), tc.want) || !strings.Contains(w.Body.String(), `"ok":true`) {
				t.Errorf("body = %s, want member %s", w.Body.String(), tc.want)
			}
		}
	})

	t.Run("등록 안 된 경로는 404 NOT_FOUND", func(t *testing.T) {
		for _, path := range []string{"/api/v1/nope", "/other"} {
			w := e.get(path, aliceAuth...)
			assertProblem(t, w, http.StatusNotFound, "NOT_FOUND", path)
		}
	})
}

func TestServer_AC11_PublicGroupNeedsNoTokenAndIgnoresInvalidOne(t *testing.T) {
	e := newEnv(t, nil)
	for _, kv := range [][]string{nil, {"Authorization", "Bearer wrong"}, aliceAuth} {
		w := e.get("/api/v1/ping", kv...)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d with %v", w.Code, kv)
		}
	}
}

func TestServer_AC11_RoutesLiveUnderAPIV1(t *testing.T) {
	e := newEnv(t, nil)
	// 그룹 접두사 밖의 경로는 등록한 라우트와 이름이 같아도 일치하지 않는다.
	w := e.get("/ping", aliceAuth...)
	assertProblem(t, w, http.StatusNotFound, "NOT_FOUND", "/ping")
}

func TestServer_AC11_NilAuthenticatorRejectsAllProtected(t *testing.T) {
	e := newEnv(t, func(o *httpx.Options) { o.Authenticator = nil })
	for _, path := range []string{"/api/v1/items/1", "/api/v1/nope"} {
		w := e.get(path, aliceAuth...)
		assertProblem(t, w, http.StatusUnauthorized, "UNAUTHENTICATED", path)
	}
	if w := e.get("/api/v1/ping"); w.Code != http.StatusOK {
		t.Fatalf("public status = %d", w.Code)
	}
}

func TestServer_PR06_MemberIDIsAbsentOutsideProtected(t *testing.T) {
	e := newEnv(t, nil)
	e.srv.Public.GET("/who", func(c *gin.Context) {
		_, ok := httpx.MemberID(c)
		if ok {
			c.String(http.StatusOK, "member")
			return
		}
		c.String(http.StatusOK, "anonymous")
	})
	w := e.get("/api/v1/who")
	if w.Body.String() != "anonymous" {
		t.Fatalf("body = %q", w.Body.String())
	}
}

func TestNewServer_OptionErrors(t *testing.T) {
	lg := slog.New(slog.NewJSONHandler(&strings.Builder{}, nil))
	clk := clock.NewFixed(t0)
	base := func() httpx.Options {
		return httpx.Options{Logger: lg, Clock: clk, PublicOrigin: publicOrigin}
	}
	bad := map[string]func(*httpx.Options){
		"Logger nil":         func(o *httpx.Options) { o.Logger = nil },
		"Clock nil":          func(o *httpx.Options) { o.Clock = nil },
		"PublicOrigin 빈 값":   func(o *httpx.Options) { o.PublicOrigin = "" },
		"PublicOrigin 스킴 없음": func(o *httpx.Options) { o.PublicOrigin = "tcalendar.example" },
		"PublicOrigin 경로 포함": func(o *httpx.Options) { o.PublicOrigin = "https://tcalendar.example/app" },
		"PublicOrigin 끝 슬래시": func(o *httpx.Options) { o.PublicOrigin = "https://tcalendar.example/" },
		"PublicOrigin 쿼리 포함": func(o *httpx.Options) { o.PublicOrigin = "https://tcalendar.example?a=1" },
	}
	for name, mod := range bad {
		t.Run(name, func(t *testing.T) {
			o := base()
			mod(&o)
			srv, err := httpx.NewServer(o)
			if err == nil {
				t.Fatalf("want error, got server %v", srv)
			}
		})
	}

	good := map[string]func(*httpx.Options){
		"기본":                 func(*httpx.Options) {},
		"localhost 포트":       func(o *httpx.Options) { o.PublicOrigin = "http://localhost:3000" },
		"신뢰 프록시 CIDR":        func(o *httpx.Options) { o.TrustedProxies = []string{"10.0.0.0/8"} },
		"요청 ID 생성기 nil(기본값)": func(o *httpx.Options) { o.NewRequestID = nil },
	}
	for name, mod := range good {
		t.Run("ok "+name, func(t *testing.T) {
			o := base()
			mod(&o)
			srv, err := httpx.NewServer(o)
			if err != nil {
				t.Fatalf("NewServer: %v", err)
			}
			if srv.Handler == nil || srv.Public == nil || srv.Protected == nil {
				t.Fatalf("incomplete server: %+v", srv)
			}
		})
	}
}
