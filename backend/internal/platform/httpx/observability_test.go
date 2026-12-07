package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/httpx"
)

var allowedLogKeys = map[string]bool{
	"time": true, "level": true, "msg": true,
	"request_id": true, "method": true, "route": true, "status": true,
	"latency_ms": true, "member_id": true, "error_code": true,
}

// observedEnv는 여러 상태 코드를 내는 라우트를 추가로 등록한 서버를 만든다.
func observedEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t, func(o *httpx.Options) {
		o.MemberLimiter = httpx.NewRateLimiter(o.Clock, 1000, time.Second)
	})
	e.srv.Public.GET("/boom", func(*gin.Context) { panic("kaboom-secret") })
	e.srv.Public.GET("/invalid", func(c *gin.Context) {
		httpx.WriteError(c, fieldErr{code: "REQUIRED", field: "title"})
	})
	limited := httpx.NewRateLimiter(e.clk, 1, time.Hour)
	e.srv.Public.GET("/once", httpx.RateLimitByIP(limited), okHandler)
	e.srv.Public.GET("/slow", func(c *gin.Context) {
		e.clk.Advance(250 * time.Millisecond)
		c.Status(http.StatusNoContent)
	})
	return e
}

func TestAccessLog_Q201_EveryResponseHasRequestIDAndNoStore(t *testing.T) {
	e := observedEnv(t)
	cases := []struct {
		name   string
		r      *http.Request
		status int
	}{
		{"200", req(http.MethodGet, "/api/v1/ping"), 200},
		{"401", req(http.MethodGet, "/api/v1/items/1"), 401},
		{"403 CSRF", req(http.MethodPost, "/api/v1/ping"), 403},
		{"404 NoRoute", req(http.MethodGet, "/api/v1/nope", aliceAuth...), 404},
		{"422", req(http.MethodGet, "/api/v1/invalid"), 422},
		{"200 첫 호출(제한 라우트)", req(http.MethodGet, "/api/v1/once"), 200},
		{"500 panic", req(http.MethodGet, "/api/v1/boom"), 500},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := e.serve(tc.r)
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d", w.Code, tc.status)
			}
			assertCommonHeaders(t, w, "rid-"+strconv.Itoa(i+1))
		})
	}
	t.Run("429", func(t *testing.T) {
		w := e.serve(req(http.MethodGet, "/api/v1/once"))
		if w.Code != http.StatusTooManyRequests {
			t.Fatalf("status = %d", w.Code)
		}
		assertCommonHeaders(t, w, "rid-"+strconv.Itoa(len(cases)+1))
	})
}

func TestAccessLog_Q201_IncomingRequestIDIsIgnored(t *testing.T) {
	e := newEnv(t, nil)
	w := e.get("/api/v1/ping", "X-Request-Id", "client-supplied-id")
	assertCommonHeaders(t, w, "rid-1")
	if lines := e.logLines(t); len(lines) != 1 || lines[0]["request_id"] != "rid-1" {
		t.Fatalf("log = %v", lines)
	}
}

func TestAccessLog_Q201_DefaultRequestIDIsGeneratedAndUnique(t *testing.T) {
	e := newEnv(t, func(o *httpx.Options) { o.NewRequestID = nil })
	a := e.get("/api/v1/ping", "X-Request-Id", "client-supplied-id").Header().Get("X-Request-Id")
	b := e.get("/api/v1/ping").Header().Get("X-Request-Id")
	if a == "" || b == "" || a == b || a == "client-supplied-id" {
		t.Fatalf("request ids = %q, %q", a, b)
	}
}

func TestAccessLog_OPS06_OneLineWithAllowedKeysOnly(t *testing.T) {
	e := observedEnv(t)
	for _, r := range []*http.Request{
		req(http.MethodGet, "/api/v1/ping"),
		req(http.MethodGet, "/api/v1/items/1", aliceAuth...),
		req(http.MethodGet, "/api/v1/items/1"),
		req(http.MethodPost, "/api/v1/ping"),
		req(http.MethodGet, "/api/v1/nope"),
		req(http.MethodGet, "/api/v1/invalid"),
		req(http.MethodGet, "/api/v1/boom"),
	} {
		e.logs.Reset()
		e.serve(r)
		lines := e.logLines(t)
		if len(lines) != 1 {
			t.Fatalf("%s %s: %d log lines, want 1: %s", r.Method, r.URL.Path, len(lines), e.logs.String())
		}
		rec := lines[0]
		if rec["msg"] != "http request" {
			t.Errorf("msg = %v", rec["msg"])
		}
		for k := range rec {
			if !allowedLogKeys[k] {
				keys := make([]string, 0, len(rec))
				for kk := range rec {
					keys = append(keys, kk)
				}
				sort.Strings(keys)
				t.Errorf("%s %s: unexpected key %q in %v", r.Method, r.URL.Path, k, keys)
			}
		}
		for _, k := range []string{"request_id", "method", "route", "status", "latency_ms"} {
			if _, ok := rec[k]; !ok {
				t.Errorf("%s %s: missing key %q", r.Method, r.URL.Path, k)
			}
		}
	}
}

func TestAccessLog_OPS06_FieldValues(t *testing.T) {
	e := observedEnv(t)

	t.Run("성공 요청은 route 템플릿과 member_id, error_code 없음", func(t *testing.T) {
		e.logs.Reset()
		e.get("/api/v1/items/12345", aliceAuth...)
		rec := e.logLines(t)[0]
		if rec["route"] != "/api/v1/items/:id" || rec["method"] != "GET" || rec["status"] != float64(200) {
			t.Errorf("rec = %v", rec)
		}
		if rec["member_id"] != aliceID.String() {
			t.Errorf("member_id = %v", rec["member_id"])
		}
		if _, has := rec["error_code"]; has {
			t.Errorf("error_code present: %v", rec["error_code"])
		}
		if rec["level"] != "INFO" {
			t.Errorf("level = %v", rec["level"])
		}
		if strings.Contains(e.logs.String(), "12345") {
			t.Error("raw path parameter leaked into log")
		}
	})

	t.Run("공개 요청은 member_id 없음", func(t *testing.T) {
		e.logs.Reset()
		e.get("/api/v1/ping")
		if _, has := e.logLines(t)[0]["member_id"]; has {
			t.Error("member_id present for anonymous request")
		}
	})

	t.Run("등록 안 된 경로는 unmatched와 error_code", func(t *testing.T) {
		e.logs.Reset()
		e.get("/api/v1/nope")
		rec := e.logLines(t)[0]
		if rec["route"] != "unmatched" || rec["status"] != float64(401) || rec["error_code"] != "UNAUTHENTICATED" {
			t.Errorf("rec = %v", rec)
		}
	})

	t.Run("오류 코드 기록", func(t *testing.T) {
		for _, tc := range []struct {
			r      *http.Request
			status float64
			code   string
		}{
			{req(http.MethodGet, "/api/v1/invalid"), 422, "VALIDATION_FAILED"},
			{req(http.MethodPost, "/api/v1/ping"), 403, "CSRF_REJECTED"},
			{req(http.MethodGet, "/api/v1/nope", aliceAuth...), 404, "NOT_FOUND"},
			{req(http.MethodGet, "/api/v1/boom"), 500, "INTERNAL_ERROR"},
		} {
			e.logs.Reset()
			e.serve(tc.r)
			rec := e.logLines(t)[0]
			if rec["status"] != tc.status || rec["error_code"] != tc.code {
				t.Errorf("%s: rec = %v", tc.r.URL.Path, rec)
			}
		}
	})

	t.Run("429는 RATE_LIMITED", func(t *testing.T) {
		e.get("/api/v1/once")
		e.logs.Reset()
		e.get("/api/v1/once")
		rec := e.logLines(t)[0]
		if rec["status"] != float64(429) || rec["error_code"] != "RATE_LIMITED" {
			t.Errorf("rec = %v", rec)
		}
	})

	t.Run("5xx는 ERROR, 그 밖은 ERROR가 아님", func(t *testing.T) {
		e.logs.Reset()
		e.get("/api/v1/boom")
		if lv := e.logLines(t)[0]["level"]; lv != "ERROR" {
			t.Errorf("5xx level = %v", lv)
		}
		for _, r := range []*http.Request{
			req(http.MethodGet, "/api/v1/ping"),
			req(http.MethodGet, "/api/v1/nope"),
			req(http.MethodGet, "/api/v1/invalid"),
		} {
			e.logs.Reset()
			e.serve(r)
			if lv := e.logLines(t)[0]["level"]; lv == "ERROR" {
				t.Errorf("%s level = ERROR", r.URL.Path)
			}
		}
	})

	t.Run("panic 뒤에도 서버가 계속 응답", func(t *testing.T) {
		w := e.get("/api/v1/boom")
		p := assertProblem(t, w, http.StatusInternalServerError, "INTERNAL_ERROR", "/api/v1/boom")
		if strings.Contains(w.Body.String(), "kaboom-secret") {
			t.Error("panic value leaked into body")
		}
		if _, has := p.raw["detail"]; has {
			t.Error("detail must be absent")
		}
		if w := e.get("/api/v1/ping"); w.Code != http.StatusOK {
			t.Fatalf("after panic: status = %d", w.Code)
		}
	})
}

func TestAccessLog_OPS06_LatencyComesFromInjectedClock(t *testing.T) {
	e := observedEnv(t)
	e.get("/api/v1/slow")
	rec := e.logLines(t)[0]
	if rec["latency_ms"] != float64(250) {
		t.Fatalf("latency_ms = %v, want 250", rec["latency_ms"])
	}
}

func TestAccessLog_OPS06_NoBodyCookieAuthorizationOrQueryValues(t *testing.T) {
	e := observedEnv(t)
	secrets := []string{
		"SECRET-BODY-xyz", "SECRET-COOKIE-abc", "alice-token", "Bearer",
		"QSECRET", "secret@x.com", "secret%40x.com",
	}
	requests := []*http.Request{
		httptest.NewRequest(http.MethodPost, "/api/v1/items/9?email=secret%40x.com&tok=QSECRET", strings.NewReader(`{"password":"SECRET-BODY-xyz"}`)),
		httptest.NewRequest(http.MethodGet, "/api/v1/nope?email=secret%40x.com&tok=QSECRET", nil),
		httptest.NewRequest(http.MethodPost, "/api/v1/ping?tok=QSECRET", strings.NewReader("SECRET-BODY-xyz")),
		httptest.NewRequest(http.MethodGet, "/api/v1/boom?tok=QSECRET", nil),
	}
	for _, r := range requests {
		r.Header.Set("Cookie", "__Secure-tc_rt=SECRET-COOKIE-abc")
		r.Header.Set("Authorization", "Bearer alice-token")
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/v1/items") {
			r.Header.Set("Origin", publicOrigin)
			r.Header.Set("X-TCalendar-CSRF", "1")
		}
		e.serve(r)
	}
	if lines := e.logLines(t); len(lines) != len(requests) {
		t.Fatalf("%d log lines, want %d", len(lines), len(requests))
	}
	for _, s := range secrets {
		if strings.Contains(e.logs.String(), s) {
			t.Errorf("log contains %q:\n%s", s, e.logs.String())
		}
	}
	if strings.Contains(e.logs.String(), "kaboom-secret") {
		// panic 값은 접근 로그에 없어야 한다(허용 키 목록 밖의 값).
		t.Errorf("log contains panic value:\n%s", e.logs.String())
	}
}
