package httpx

import (
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/clock"
)

// 요청 제한 기본값(API 설계 2.9절). 토큰 버킷이며 저장은 인스턴스 메모리다(아키텍처 7.7절).
const (
	// IPLimitCapacity·IPLimitRefill: 비인증 요청 IP당 1분 20회(Q-132).
	IPLimitCapacity = 20
	IPLimitRefill   = 3 * time.Second
	// MemberLimitCapacity·MemberLimitRefill: 회원당 전체 1분 300회, 초당 5개 채움(Q-224).
	MemberLimitCapacity = 300
	MemberLimitRefill   = 200 * time.Millisecond
	// ShareTargetLimitCapacity·ShareTargetLimitRefill: 공유 대상 찾기 회원당 1분 10회, 6초에 1개 채움(Q-224).
	ShareTargetLimitCapacity = 10
	ShareTargetLimitRefill   = 6 * time.Second
)

// sweepInterval은 가득 찬 버킷을 지우는 간격이다(Allow 호출 중에 확인한다).
const sweepInterval = time.Minute

// bucket은 키 하나의 토큰 상태다. level은 "토큰 수 x refillInterval"로 정수 연산해 오차가 없다.
type bucket struct {
	level time.Duration
	last  time.Time
}

// RateLimiter는 키별 토큰 버킷이다. 동시에 써도 안전하다.
type RateLimiter struct {
	clk      clock.Clock
	max      time.Duration // capacity x refillInterval
	interval time.Duration

	mu        sync.Mutex
	buckets   map[string]*bucket
	lastSweep time.Time
}

// NewRateLimiter는 refillInterval마다 토큰 1개를 채우고 최대 capacity개를 담는 제한기를 만든다.
// capacity가 1보다 작거나 refillInterval이 0 이하면 각각 1과 1ns로 보정한다.
func NewRateLimiter(clk clock.Clock, capacity int, refillInterval time.Duration) *RateLimiter {
	if capacity < 1 {
		capacity = 1
	}
	if refillInterval <= 0 {
		refillInterval = time.Nanosecond
	}
	return &RateLimiter{
		clk:       clk,
		max:       time.Duration(capacity) * refillInterval,
		interval:  refillInterval,
		buckets:   make(map[string]*bucket),
		lastSweep: clk.Now(),
	}
}

// Allow는 key의 토큰 1개를 쓴다. 거부하면 다음 토큰까지 남은 시간(0보다 큼)을 함께 돌려준다.
func (l *RateLimiter) Allow(key string) (ok bool, retryAfter time.Duration) {
	now := l.clk.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	l.sweep(now)

	b, found := l.buckets[key]
	if !found {
		b = &bucket{level: l.max, last: now}
		l.buckets[key] = b
	} else {
		l.refill(b, now)
	}
	if b.level >= l.interval {
		b.level -= l.interval
		return true, 0
	}
	return false, l.interval - b.level
}

// refill은 마지막 갱신 뒤 지난 시간만큼 채운다. 시계가 거꾸로 가면 채우지 않는다.
func (l *RateLimiter) refill(b *bucket, now time.Time) {
	if elapsed := now.Sub(b.last); elapsed > 0 {
		b.level += elapsed
		if b.level > l.max || b.level < 0 { // 음수는 오버플로
			b.level = l.max
		}
		b.last = now
	}
}

// sweep은 sweepInterval마다 가득 찬 버킷을 지운다(새 버킷과 같은 상태이므로 잃는 것이 없다). mu를 잡고 부른다.
func (l *RateLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < sweepInterval {
		return
	}
	l.lastSweep = now
	for k, b := range l.buckets {
		l.refill(b, now)
		if b.level >= l.max {
			delete(l.buckets, k)
		}
	}
}

// RateLimitByIP는 c.ClientIP()별로 제한한다. 비인증 엔드포인트(EP-01, EP-02, EP-10~EP-16)의 라우트에 붙인다(Q-132).
// l이 nil이면 제한하지 않는다.
func RateLimitByIP(l *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if l != nil {
			if ok, after := l.Allow(c.ClientIP()); !ok {
				WriteError(c, RateLimitedError{After: after})
				return
			}
		}
		c.Next()
	}
}

// RateLimitByMember는 인증된 회원 ID별로 제한한다. 인증 그룹 안에서만 뜻이 있으며 회원 ID가 없으면 통과한다.
// l이 nil이면 제한하지 않는다.
func RateLimitByMember(l *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if l != nil {
			if id, found := MemberID(c); found {
				if allowed, after := l.Allow(id.String()); !allowed {
					WriteError(c, RateLimitedError{After: after})
					return
				}
			}
		}
		c.Next()
	}
}
