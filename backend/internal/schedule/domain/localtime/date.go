// Package localtime는 현지 일자·시각을 시간대에 따라 절대 시각으로 해석하는 한 곳이다
// (ADR-06, 아키텍처 7.3절, BR-61, Q-103, Q-111).
//
// 실행 환경의 시간대(time.Local)와 현재 시각에는 의존하지 않는다.
package localtime

import (
	"errors"
	"fmt"
	"time"
)

// 날짜 오류. errors.Is로 구분한다.
var (
	// ErrInvalidDate는 실재하지 않거나 형식이 틀린 날짜를 뜻한다.
	ErrInvalidDate = errors.New("localtime: 올바르지 않은 날짜")
	// ErrInvalidTime는 HH:mm 형식이나 범위가 틀린 시각을 뜻한다.
	ErrInvalidTime = errors.New("localtime: 올바르지 않은 시각")
	// ErrInvalidLocalDateTime는 현지 일시 형식이 틀렸음을 뜻한다.
	ErrInvalidLocalDateTime = errors.New("localtime: 올바르지 않은 현지 일시")
	// ErrInvalidLocation는 IANA 시간대 이름을 읽을 수 없음을 뜻한다.
	ErrInvalidLocation = errors.New("localtime: 올바르지 않은 시간대")
)

const (
	minYear = 1
	maxYear = 9999
)

// Date는 시간대 없는 달력 날짜다(종일 일정, 조회 기간, 회차 시작 일자, 반복 종료일).
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// NewDate는 실재하는 날짜만 받아 Date를 만든다.
func NewDate(y int, m time.Month, d int) (Date, error) {
	if y < minYear || y > maxYear || m < time.January || m > time.December || d < 1 || d > 31 {
		return Date{}, fmt.Errorf("%w: %04d-%02d-%02d", ErrInvalidDate, y, int(m), d)
	}
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if t.Year() != y || t.Month() != m || t.Day() != d {
		return Date{}, fmt.Errorf("%w: %04d-%02d-%02d", ErrInvalidDate, y, int(m), d)
	}
	return Date{Year: y, Month: m, Day: d}, nil
}

// ParseDate는 "YYYY-MM-DD" 형식만 엄격하게 읽는다.
func ParseDate(s string) (Date, error) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return Date{}, fmt.Errorf("%w: %q", ErrInvalidDate, s)
	}
	y, ok1 := atoi(s[0:4])
	m, ok2 := atoi(s[5:7])
	d, ok3 := atoi(s[8:10])
	if !ok1 || !ok2 || !ok3 {
		return Date{}, fmt.Errorf("%w: %q", ErrInvalidDate, s)
	}
	date, err := NewDate(y, time.Month(m), d)
	if err != nil {
		return Date{}, fmt.Errorf("%w: %q", ErrInvalidDate, s)
	}
	return date, nil
}

// atoi는 ASCII 숫자로만 이루어진 문자열을 정수로 바꾼다(부호·공백 불허).
func atoi(s string) (int, bool) {
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// String은 "YYYY-MM-DD"를 돌려준다.
func (d Date) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

// IsZero는 값이 비어 있는지 알려 준다.
func (d Date) IsZero() bool { return d == Date{} }

// utc는 날짜를 UTC 자정 시각으로 바꾼다(날짜 계산 전용).
func (d Date) utc() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// dateOf는 시각의 연·월·일을 Date로 옮긴다.
func dateOf(t time.Time) Date {
	y, m, day := t.Date()
	return Date{Year: y, Month: m, Day: day}
}

// AddDays는 n일 뒤(음수면 앞)의 날짜를 돌려준다.
func (d Date) AddDays(n int) Date {
	return dateOf(d.utc().AddDate(0, 0, n))
}

// Weekday는 날짜의 요일을 돌려준다.
func (d Date) Weekday() time.Weekday {
	return d.utc().Weekday()
}

// Compare는 d가 o보다 앞이면 -1, 같으면 0, 뒤이면 1을 돌려준다.
func (d Date) Compare(o Date) int {
	switch {
	case d.Year != o.Year:
		return cmpInt(d.Year, o.Year)
	case d.Month != o.Month:
		return cmpInt(int(d.Month), int(o.Month))
	default:
		return cmpInt(d.Day, o.Day)
	}
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// Before는 d가 o보다 앞서는지 알려 준다.
func (d Date) Before(o Date) bool { return d.Compare(o) < 0 }

// DaysBetween은 a에서 b까지의 일수(b - a)를 돌려준다.
func DaysBetween(a, b Date) int {
	return int(b.utc().Sub(a.utc()) / (24 * time.Hour))
}
