// Package clock은 현재 시각을 주입하기 위한 시계 구현을 둔다(PR-07, CODE-09).
// time.Now는 이 패키지에서만 호출한다.
package clock

import (
	"sync"
	"time"
)

// Clock은 현재 시각(UTC)을 돌려주는 의존이다.
type Clock interface {
	Now() time.Time
}

// Real은 실제 시스템 시각을 UTC로 돌려준다.
type Real struct{}

// Now는 현재 시각을 UTC로 돌려준다.
func (Real) Now() time.Time { return time.Now().UTC() }

// Fixed는 시험용 고정 시계이다. 동시 사용에 안전하다.
type Fixed struct {
	mu  sync.Mutex
	now time.Time
}

// NewFixed는 t(UTC로 정규화)를 현재 시각으로 하는 고정 시계를 만든다.
func NewFixed(t time.Time) *Fixed { return &Fixed{now: t.UTC()} }

// Now는 설정된 시각을 돌려준다.
func (f *Fixed) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

// Set은 현재 시각을 t로 바꾼다.
func (f *Fixed) Set(t time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = t.UTC()
}

// Advance는 현재 시각을 d만큼 옮긴다.
func (f *Fixed) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}
