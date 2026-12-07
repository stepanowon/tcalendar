package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
)

func near(got, want time.Duration) bool {
	d := got - want
	if d < 0 {
		d = -d
	}
	return d <= time.Millisecond
}

func TestRateLimit_Q132_Constants(t *testing.T) {
	if httpx.IPLimitCapacity != 20 || httpx.IPLimitRefill != 3*time.Second {
		t.Errorf("IP limit = %d/%v", httpx.IPLimitCapacity, httpx.IPLimitRefill)
	}
	if httpx.MemberLimitCapacity != 300 || httpx.MemberLimitRefill != 200*time.Millisecond {
		t.Errorf("member limit = %d/%v", httpx.MemberLimitCapacity, httpx.MemberLimitRefill)
	}
	if httpx.ShareTargetLimitCapacity != 10 || httpx.ShareTargetLimitRefill != 6*time.Second {
		t.Errorf("share target limit = %d/%v", httpx.ShareTargetLimitCapacity, httpx.ShareTargetLimitRefill)
	}
}

func TestRateLimiter_Q132_CapacityRefillAndRetryAfter(t *testing.T) {
	clk := clock.NewFixed(t0)
	l := httpx.NewRateLimiter(clk, 3, time.Second)

	for i := 0; i < 3; i++ {
		ok, wait := l.Allow("a")
		if !ok || wait != 0 {
			t.Fatalf("call %d: ok=%v wait=%v", i, ok, wait)
		}
	}
	ok, wait := l.Allow("a")
	if ok || !near(wait, time.Second) {
		t.Fatalf("4th: ok=%v wait=%v, want denied/1s", ok, wait)
	}

	clk.Advance(400 * time.Millisecond)
	ok, wait = l.Allow("a")
	if ok || !near(wait, 600*time.Millisecond) {
		t.Fatalf("after 400ms: ok=%v wait=%v, want denied/600ms", ok, wait)
	}

	clk.Advance(600 * time.Millisecond)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("after 1s: want allowed")
	}
	if ok, wait := l.Allow("a"); ok || !near(wait, time.Second) {
		t.Fatalf("right after: ok=%v wait=%v", ok, wait)
	}
}

func TestRateLimiter_Q132_RefillIsCappedAtCapacity(t *testing.T) {
	clk := clock.NewFixed(t0)
	l := httpx.NewRateLimiter(clk, 3, time.Second)
	for i := 0; i < 3; i++ {
		l.Allow("a")
	}
	clk.Advance(time.Hour)
	allowed := 0
	for i := 0; i < 10; i++ {
		if ok, _ := l.Allow("a"); ok {
			allowed++
		}
	}
	if allowed != 3 {
		t.Fatalf("allowed after long idle = %d, want 3", allowed)
	}
}

func TestRateLimiter_Q132_KeysAreIndependent(t *testing.T) {
	clk := clock.NewFixed(t0)
	l := httpx.NewRateLimiter(clk, 1, time.Minute)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("a first")
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("a second should be denied")
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("b must not be affected by a")
	}
}

func TestRateLimiter_Q132_ConcurrentAllowsExactlyCapacity(t *testing.T) {
	clk := clock.NewFixed(t0)
	const capacity, callers = 50, 400
	l := httpx.NewRateLimiter(clk, capacity, time.Hour)
	var allowed atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := l.Allow("same"); ok {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()
	if allowed.Load() != capacity {
		t.Fatalf("allowed = %d, want %d", allowed.Load(), capacity)
	}
}

func ipLimitedEnv(t *testing.T, trusted []string) *env {
	t.Helper()
	e := newEnv(t, func(o *httpx.Options) { o.TrustedProxies = trusted })
	l := httpx.NewRateLimiter(e.clk, httpx.IPLimitCapacity, httpx.IPLimitRefill)
	e.srv.Public.GET("/limited", httpx.RateLimitByIP(l), okHandler)
	return e
}

func fromIP(addr string, kv ...string) *http.Request {
	r := req(http.MethodGet, "/api/v1/limited", kv...)
	r.RemoteAddr = addr
	return r
}

func TestRateLimit_Q132_TwentyFirstRequestFromSameIPIs429(t *testing.T) {
	e := ipLimitedEnv(t, nil)
	for i := 1; i <= 20; i++ {
		// 포트는 요청마다 달라도 같은 IP다.
		w := e.serve(fromIP("192.0.2.1:" + strconv.Itoa(1000+i)))
		if w.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d", i, w.Code)
		}
	}
	w := e.serve(fromIP("192.0.2.1:2000"))
	p := assertProblem(t, w, http.StatusTooManyRequests, "RATE_LIMITED", "/api/v1/limited")
	assertCommonHeaders(t, w, w.Header().Get("X-Request-Id"))
	if got := w.Header().Get("Retry-After"); got != "3" {
		t.Errorf("Retry-After = %q, want 3", got)
	}
	if p.RetryAfterSeconds == nil || *p.RetryAfterSeconds != 3 {
		t.Errorf("retryAfterSeconds = %v, want 3", p.RetryAfterSeconds)
	}

	t.Run("다른 IP는 영향 없음", func(t *testing.T) {
		if w := e.serve(fromIP("192.0.2.2:1")); w.Code != http.StatusOK {
			t.Fatalf("status = %d", w.Code)
		}
	})

	t.Run("시계를 3초 진행하면 1회 허용", func(t *testing.T) {
		e.clk.Advance(httpx.IPLimitRefill)
		if w := e.serve(fromIP("192.0.2.1:3000")); w.Code != http.StatusOK {
			t.Fatalf("after refill: status = %d", w.Code)
		}
		if w := e.serve(fromIP("192.0.2.1:3001")); w.Code != http.StatusTooManyRequests {
			t.Fatalf("second after refill: status = %d, want 429", w.Code)
		}
	})
}

func TestRateLimit_Q132_UntrustedProxyHeaderCannotEvadeLimit(t *testing.T) {
	e := ipLimitedEnv(t, nil)
	for i := 1; i <= 20; i++ {
		r := fromIP("192.0.2.1:1", "X-Forwarded-For", "203.0.113."+strconv.Itoa(i))
		if w := e.serve(r); w.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d", i, w.Code)
		}
	}
	w := e.serve(fromIP("192.0.2.1:1", "X-Forwarded-For", "203.0.113.200"))
	assertProblem(t, w, http.StatusTooManyRequests, "RATE_LIMITED", "/api/v1/limited")
}

func TestRateLimit_Q132_TrustedProxyUsesForwardedClient(t *testing.T) {
	e := ipLimitedEnv(t, []string{"10.0.0.1"})
	const proxy = "10.0.0.1:4444"
	for i := 1; i <= 20; i++ {
		if w := e.serve(fromIP(proxy, "X-Forwarded-For", "203.0.113.5")); w.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d", i, w.Code)
		}
	}
	if w := e.serve(fromIP(proxy, "X-Forwarded-For", "203.0.113.5")); w.Code != http.StatusTooManyRequests {
		t.Fatalf("21st: status = %d, want 429", w.Code)
	}
	// 같은 프록시 뒤의 다른 클라이언트는 따로 센다.
	if w := e.serve(fromIP(proxy, "X-Forwarded-For", "203.0.113.6")); w.Code != http.StatusOK {
		t.Fatalf("other client: status = %d", w.Code)
	}
	// 신뢰하지 않는 주소가 보낸 헤더는 무시한다.
	for i := 1; i <= 21; i++ {
		w := e.serve(fromIP("198.51.100.9:1", "X-Forwarded-For", "203.0.113."+strconv.Itoa(100+i)))
		if i <= 20 && w.Code != http.StatusOK {
			t.Fatalf("untrusted %d: status = %d", i, w.Code)
		}
		if i == 21 && w.Code != http.StatusTooManyRequests {
			t.Fatalf("untrusted 21st: status = %d, want 429", w.Code)
		}
	}
}

func TestRateLimit_Q224_MemberLimit300ThenIndependentAndUnauthenticatedNotCounted(t *testing.T) {
	e := newEnv(t, func(o *httpx.Options) {
		o.MemberLimiter = httpx.NewRateLimiter(o.Clock, httpx.MemberLimitCapacity, httpx.MemberLimitRefill)
	})
	call := func(auth []string) *httptest.ResponseRecorder { return e.get("/api/v1/items/1", auth...) }

	// 토큰 없는 요청·무효 토큰 요청은 401이며 버킷을 쓰지 않는다.
	for i := 0; i < 50; i++ {
		call(nil)
		call([]string{"Authorization", "Bearer wrong"})
	}
	for i := 1; i <= 300; i++ {
		if w := call(aliceAuth); w.Code != http.StatusOK {
			t.Fatalf("alice %d: status = %d", i, w.Code)
		}
	}
	w := call(aliceAuth)
	p := assertProblem(t, w, http.StatusTooManyRequests, "RATE_LIMITED", "/api/v1/items/1")
	assertCommonHeaders(t, w, w.Header().Get("X-Request-Id"))
	if got := w.Header().Get("Retry-After"); got != "1" {
		t.Errorf("Retry-After = %q, want 1 (200ms 올림)", got)
	}
	if p.RetryAfterSeconds == nil || *p.RetryAfterSeconds != 1 {
		t.Errorf("retryAfterSeconds = %v, want 1", p.RetryAfterSeconds)
	}

	if w := call(bobAuth); w.Code != http.StatusOK {
		t.Fatalf("bob: status = %d, want 200", w.Code)
	}
	e.clk.Advance(httpx.MemberLimitRefill)
	if w := call(aliceAuth); w.Code != http.StatusOK {
		t.Fatalf("alice after refill: status = %d", w.Code)
	}
}

func TestRateLimit_Q224_ShareTargetLimitIsPerMemberAndRouteBucket(t *testing.T) {
	e := newEnv(t, func(o *httpx.Options) {
		o.MemberLimiter = httpx.NewRateLimiter(o.Clock, httpx.MemberLimitCapacity, httpx.MemberLimitRefill)
	})
	share := httpx.NewRateLimiter(e.clk, httpx.ShareTargetLimitCapacity, httpx.ShareTargetLimitRefill)
	e.srv.Protected.POST("/share-targets", httpx.RateLimitByMember(share), okHandler)
	post := func(auth []string) *httptest.ResponseRecorder {
		return e.serve(req(http.MethodPost, "/api/v1/share-targets", join(auth, csrfOK)...))
	}

	for i := 1; i <= 10; i++ {
		if w := post(aliceAuth); w.Code != http.StatusOK {
			t.Fatalf("alice %d: status = %d", i, w.Code)
		}
	}
	w := post(aliceAuth)
	assertProblem(t, w, http.StatusTooManyRequests, "RATE_LIMITED", "/api/v1/share-targets")
	if got := w.Header().Get("Retry-After"); got != "6" {
		t.Errorf("Retry-After = %q, want 6", got)
	}
	if w := post(bobAuth); w.Code != http.StatusOK {
		t.Fatalf("bob: status = %d", w.Code)
	}
	// 공유 대상 한도에 걸려도 전체 한도의 다른 라우트는 쓸 수 있다.
	if w := e.get("/api/v1/items/1", aliceAuth...); w.Code != http.StatusOK {
		t.Fatalf("other route: status = %d", w.Code)
	}
}

func TestRateLimit_Q224_RateLimitByMemberPassesWhenNoMember(t *testing.T) {
	e := newEnv(t, nil)
	l := httpx.NewRateLimiter(e.clk, 1, time.Hour)
	e.srv.Public.GET("/nomember", httpx.RateLimitByMember(l), okHandler)
	for i := 0; i < 5; i++ {
		if w := e.get("/api/v1/nomember"); w.Code != http.StatusOK {
			t.Fatalf("call %d: status = %d", i, w.Code)
		}
	}
}

func TestRateLimit_Q202_RetryAfterRoundsUpToSeconds(t *testing.T) {
	cases := []struct {
		after time.Duration
		want  string
	}{
		{100 * time.Millisecond, "1"},
		{time.Second, "1"},
		{1500 * time.Millisecond, "2"},
		{3 * time.Second, "3"},
		{15 * time.Minute, "900"},
	}
	e := newEnv(t, nil)
	for _, tc := range cases {
		e.srv.Public.GET("/after/"+tc.want+"/"+strconv.Itoa(int(tc.after.Milliseconds())), func(c *gin.Context) {
			httpx.WriteError(c, httpx.RateLimitedError{After: tc.after})
		})
	}
	for _, tc := range cases {
		path := "/api/v1/after/" + tc.want + "/" + strconv.Itoa(int(tc.after.Milliseconds()))
		w := e.get(path)
		p := assertProblem(t, w, http.StatusTooManyRequests, "RATE_LIMITED", path)
		if got := w.Header().Get("Retry-After"); got != tc.want {
			t.Errorf("%v: Retry-After = %q, want %q", tc.after, got, tc.want)
		}
		if p.RetryAfterSeconds == nil || strconv.Itoa(*p.RetryAfterSeconds) != tc.want {
			t.Errorf("%v: retryAfterSeconds = %v, want %s", tc.after, p.RetryAfterSeconds, tc.want)
		}
	}
}
