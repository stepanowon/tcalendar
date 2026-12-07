package clock_test

import (
	"sync"
	"testing"
	"time"

	"tcalendar/backend/internal/platform/clock"
)

func TestReal_CODE09_ReturnsUTC(t *testing.T) {
	var c clock.Clock = clock.Real{}
	got := c.Now()
	if got.Location() != time.UTC {
		t.Fatalf("location = %v, want UTC", got.Location())
	}
	if got.IsZero() {
		t.Fatal("zero time")
	}
	// 단조 증가(같거나 이후)
	if next := c.Now(); next.Before(got) {
		t.Fatalf("clock went backwards: %v < %v", next, got)
	}
}

func TestFixed_CODE09_Now(t *testing.T) {
	seoul := time.FixedZone("KST", 9*3600)
	start := time.Date(2027, 1, 1, 8, 0, 0, 0, seoul)
	var c clock.Clock = clock.NewFixed(start)
	if got := c.Now(); !got.Equal(start) {
		t.Fatalf("Now = %v, want %v", got, start)
	}
	if a, b := c.Now(), c.Now(); !a.Equal(b) {
		t.Fatalf("fixed clock moved: %v vs %v", a, b)
	}
}

func TestFixed_CODE09_SetAndAdvance(t *testing.T) {
	base := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		do   func(f *clock.Fixed)
		want time.Time
	}{
		{"Set", func(f *clock.Fixed) { f.Set(base.Add(72 * time.Hour)) }, base.Add(72 * time.Hour)},
		{"Advance 양수", func(f *clock.Fixed) { f.Advance(24 * time.Hour) }, base.Add(24 * time.Hour)},
		{"Advance 음수", func(f *clock.Fixed) { f.Advance(-time.Hour) }, base.Add(-time.Hour)},
		{"Advance 0", func(f *clock.Fixed) { f.Advance(0) }, base},
		{"Advance 두 번", func(f *clock.Fixed) { f.Advance(time.Hour); f.Advance(30 * time.Minute) }, base.Add(90 * time.Minute)},
		{"Set 후 Advance", func(f *clock.Fixed) { f.Set(base.Add(time.Hour)); f.Advance(time.Hour) }, base.Add(2 * time.Hour)},
	}
	for _, tt := range tests {
		t.Run("CODE-09 "+tt.name, func(t *testing.T) {
			f := clock.NewFixed(base)
			tt.do(f)
			if got := f.Now(); !got.Equal(tt.want) {
				t.Fatalf("Now = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFixed_CODE09_ConcurrentAdvance(t *testing.T) {
	base := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	f := clock.NewFixed(base)
	const goroutines, perG = 50, 100
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < perG; j++ {
				f.Advance(time.Second)
				_ = f.Now()
			}
		}()
	}
	wg.Wait()
	want := base.Add(goroutines * perG * time.Second)
	if got := f.Now(); !got.Equal(want) {
		t.Fatalf("Now = %v, want %v", got, want)
	}
}
