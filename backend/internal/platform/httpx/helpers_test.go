package httpx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
)

const publicOrigin = "https://tcalendar.example"

var (
	t0      = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	aliceID = uuid.NewV7()
	bobID   = uuid.NewV7()

	aliceAuth = []string{"Authorization", "Bearer alice-token"}
	bobAuth   = []string{"Authorization", "Bearer bob-token"}
	csrfOK    = []string{"Origin", publicOrigin, "X-TCalendar-CSRF", "1"}
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

// fakeAuth는 Authorization 헤더 값 전체를 키로 회원을 찾는 시험용 Authenticator이다.
type fakeAuth map[string]uuid.UUID

func (a fakeAuth) Authenticate(_ context.Context, authorization string) (uuid.UUID, error) {
	if id, ok := a[authorization]; ok {
		return id, nil
	}
	return uuid.UUID{}, httpx.ErrUnauthenticated
}

type env struct {
	srv  *httpx.Server
	clk  *clock.Fixed
	logs *bytes.Buffer
}

// newEnv는 표준 시험 서버를 만든다. 공개 /ping(모든 메서드)과 보호 /items/:id(모든 메서드)가 등록되어 있다.
func newEnv(t *testing.T, mod func(*httpx.Options)) *env {
	t.Helper()
	logs := &bytes.Buffer{}
	clk := clock.NewFixed(t0)
	var n atomic.Int64
	opts := httpx.Options{
		Logger:        slog.New(slog.NewJSONHandler(logs, nil)),
		Clock:         clk,
		PublicOrigin:  publicOrigin,
		Authenticator: fakeAuth{"Bearer alice-token": aliceID, "Bearer bob-token": bobID},
		NewRequestID:  func() string { return fmt.Sprintf("rid-%d", n.Add(1)) },
	}
	if mod != nil {
		mod(&opts)
	}
	srv, err := httpx.NewServer(opts)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	e := &env{srv: srv, clk: clk, logs: logs}
	srv.Public.Any("/ping", okHandler)
	srv.Protected.Any("/items/:id", memberHandler)
	return e
}

func okHandler(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) }

func memberHandler(c *gin.Context) {
	id, ok := httpx.MemberID(c)
	c.JSON(http.StatusOK, gin.H{"memberId": id.String(), "ok": ok})
}

func req(method, target string, kv ...string) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	for i := 0; i+1 < len(kv); i += 2 {
		r.Header.Set(kv[i], kv[i+1])
	}
	return r
}

func join(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func (e *env) serve(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	e.srv.Handler.ServeHTTP(w, r)
	return w
}

func (e *env) get(target string, kv ...string) *httptest.ResponseRecorder {
	return e.serve(req(http.MethodGet, target, kv...))
}

type problem struct {
	Type              string `json:"type"`
	Title             string `json:"title"`
	Status            int    `json:"status"`
	Code              string `json:"code"`
	Detail            string `json:"detail"`
	Instance          string `json:"instance"`
	RequestID         string `json:"requestId"`
	RetryAfterSeconds *int   `json:"retryAfterSeconds"`
	Errors            []struct {
		Field  string         `json:"field"`
		Code   string         `json:"code"`
		Params map[string]any `json:"params"`
	} `json:"errors"`
	raw map[string]any
}

func decodeProblem(t *testing.T, w *httptest.ResponseRecorder) problem {
	t.Helper()
	var p problem
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatalf("body is not JSON: %q: %v", w.Body.String(), err)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &p.raw); err != nil {
		t.Fatal(err)
	}
	return p
}

// assertProblem은 Problem Details 공통 필드(API 설계 2.10절)를 검사한다. code가 ""이면 code 값은 검사하지 않는다.
func assertProblem(t *testing.T, w *httptest.ResponseRecorder, status int, code, instance string) problem {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", w.Code, status, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	p := decodeProblem(t, w)
	if p.Status != status {
		t.Errorf("body status = %d, want %d", p.Status, status)
	}
	if code != "" {
		if p.Code != code {
			t.Errorf("code = %q, want %q", p.Code, code)
		}
		if want := "urn:tcalendar:error:" + code; p.Type != want {
			t.Errorf("type = %q, want %q", p.Type, want)
		}
	}
	if p.Title == "" {
		t.Error("title is empty")
	}
	if p.Instance != instance {
		t.Errorf("instance = %q, want %q", p.Instance, instance)
	}
	rid := w.Header().Get("X-Request-Id")
	if rid == "" || p.RequestID != rid {
		t.Errorf("requestId = %q, header = %q", p.RequestID, rid)
	}
	return p
}

func assertCommonHeaders(t *testing.T, w *httptest.ResponseRecorder, wantRID string) {
	t.Helper()
	if got := w.Header().Get("X-Request-Id"); got != wantRID {
		t.Errorf("X-Request-Id = %q, want %q", got, wantRID)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

// logLines는 로그 버퍼를 한 줄씩 JSON으로 읽는다.
func (e *env) logLines(t *testing.T) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(e.logs.String(), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line is not JSON: %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}
