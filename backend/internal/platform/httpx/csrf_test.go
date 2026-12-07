package httpx_test

import (
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCSRF_NFR24_MutatingMethodsNeedOriginAndHeader(t *testing.T) {
	headerCases := []struct {
		name    string
		kv      []string
		allowed bool
	}{
		{"둘 다 맞음", []string{"Origin", publicOrigin, "X-TCalendar-CSRF", "1"}, true},
		{"Origin 없음", []string{"X-TCalendar-CSRF", "1"}, false},
		{"Origin 다름", []string{"Origin", "https://evil.example", "X-TCalendar-CSRF", "1"}, false},
		{"Origin 스킴 다름", []string{"Origin", "http://tcalendar.example", "X-TCalendar-CSRF", "1"}, false},
		{"Origin 끝 슬래시", []string{"Origin", publicOrigin + "/", "X-TCalendar-CSRF", "1"}, false},
		{"Origin 포트 다름", []string{"Origin", publicOrigin + ":8443", "X-TCalendar-CSRF", "1"}, false},
		{"Origin null", []string{"Origin", "null", "X-TCalendar-CSRF", "1"}, false},
		{"CSRF 헤더 없음", []string{"Origin", publicOrigin}, false},
		{"CSRF 헤더 0", []string{"Origin", publicOrigin, "X-TCalendar-CSRF", "0"}, false},
		{"CSRF 헤더 true", []string{"Origin", publicOrigin, "X-TCalendar-CSRF", "true"}, false},
		{"둘 다 없음", nil, false},
	}
	methods := []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

	e := newEnv(t, nil)
	var hits atomic.Int64
	e.srv.Public.Any("/count", func(c *gin.Context) { hits.Add(1); c.Status(http.StatusNoContent) })

	for _, m := range methods {
		for _, tc := range headerCases {
			t.Run(m+" "+tc.name, func(t *testing.T) {
				before := hits.Load()
				w := e.serve(req(m, "/api/v1/count", tc.kv...))
				if tc.allowed {
					if w.Code != http.StatusNoContent {
						t.Fatalf("status = %d, want 204", w.Code)
					}
					return
				}
				assertProblem(t, w, http.StatusForbidden, "CSRF_REJECTED", "/api/v1/count")
				assertCommonHeaders(t, w, w.Header().Get("X-Request-Id"))
				if hits.Load() != before {
					t.Error("handler ran despite CSRF rejection")
				}
			})
		}
	}
}

func TestCSRF_NFR24_GetIsNotChecked(t *testing.T) {
	e := newEnv(t, nil)
	for _, kv := range [][]string{nil, {"Origin", "https://evil.example"}, {"X-TCalendar-CSRF", "0"}} {
		if w := e.get("/api/v1/ping", kv...); w.Code != http.StatusOK {
			t.Fatalf("GET with %v: status = %d", kv, w.Code)
		}
	}
}

func TestCSRF_NFR24_AppliesToProtectedGroupToo(t *testing.T) {
	e := newEnv(t, nil)

	w := e.serve(req(http.MethodPost, "/api/v1/items/1", aliceAuth...))
	assertProblem(t, w, http.StatusForbidden, "CSRF_REJECTED", "/api/v1/items/1")

	w = e.serve(req(http.MethodPost, "/api/v1/items/1", join(aliceAuth, csrfOK)...))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
}
