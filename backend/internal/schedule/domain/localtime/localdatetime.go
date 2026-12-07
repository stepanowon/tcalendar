package localtime

import (
	"fmt"
	"time"
)

// LocalDateTime은 시간대 없는 현지 일자와 시각(초 없음, API 2.3절의 HH:mm)이다.
type LocalDateTime struct {
	Date   Date
	Hour   int
	Minute int
}

// NewLocalDateTime은 시(0~23)와 분(0~59) 범위를 검사해 값을 만든다.
func NewLocalDateTime(d Date, hour, minute int) (LocalDateTime, error) {
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return LocalDateTime{}, fmt.Errorf("%w: %02d:%02d", ErrInvalidTime, hour, minute)
	}
	return LocalDateTime{Date: d, Hour: hour, Minute: minute}, nil
}

// ParseTimeOfDay는 "HH:mm"(24시간제, 초 없음)을 시와 분으로 읽는다.
func ParseTimeOfDay(s string) (hour, minute int, err error) {
	if len(s) != 5 || s[2] != ':' {
		return 0, 0, fmt.Errorf("%w: %q", ErrInvalidTime, s)
	}
	h, ok1 := atoi(s[0:2])
	m, ok2 := atoi(s[3:5])
	if !ok1 || !ok2 || h > 23 || m > 59 {
		return 0, 0, fmt.Errorf("%w: %q", ErrInvalidTime, s)
	}
	return h, m, nil
}

// ParseLocalDateTime은 "YYYY-MM-DDTHH:mm" 형식의 현지 일시를 읽는다.
// API는 날짜와 시각을 나눠 받으므로 보통 ParseDate와 ParseTimeOfDay를 쓴다.
func ParseLocalDateTime(s string) (LocalDateTime, error) {
	if len(s) != 16 || s[10] != 'T' {
		return LocalDateTime{}, fmt.Errorf("%w: %q", ErrInvalidLocalDateTime, s)
	}
	d, err := ParseDate(s[:10])
	if err != nil {
		return LocalDateTime{}, fmt.Errorf("%w: %q", ErrInvalidLocalDateTime, s)
	}
	h, m, err := ParseTimeOfDay(s[11:])
	if err != nil {
		return LocalDateTime{}, fmt.Errorf("%w: %q", ErrInvalidLocalDateTime, s)
	}
	return LocalDateTime{Date: d, Hour: h, Minute: m}, nil
}

// String은 "YYYY-MM-DDTHH:mm"을 돌려준다.
func (l LocalDateTime) String() string {
	return fmt.Sprintf("%sT%02d:%02d", l.Date, l.Hour, l.Minute)
}

// TimeOfDay는 "HH:mm"을 돌려준다.
func (l LocalDateTime) TimeOfDay() string {
	return fmt.Sprintf("%02d:%02d", l.Hour, l.Minute)
}

// Wall은 현지 일시를 UTC 필드로 옮긴 벽시계 값이다(timestamp without time zone 입출력과
// 현지 일시끼리의 간격 계산용). 절대 시각이 아니다.
func (l LocalDateTime) Wall() time.Time {
	return time.Date(l.Date.Year, l.Date.Month, l.Date.Day, l.Hour, l.Minute, 0, 0, time.UTC)
}

// FromWall은 벽시계 값(필드를 그대로 읽음, 초 이하는 버림)을 현지 일시로 바꾼다.
func FromWall(t time.Time) LocalDateTime {
	return LocalDateTime{Date: dateOf(t), Hour: t.Hour(), Minute: t.Minute()}
}

// AddWall은 벽시계 기준으로 d만큼 더한 현지 일시를 돌려준다(분 단위로 버림).
// 반복 회차의 "현지 종료 시각 + 밀린 폭"(Q-111)처럼 시간대 규칙을 적용하기 전 계산에 쓴다.
func (l LocalDateTime) AddWall(d time.Duration) LocalDateTime {
	return FromWall(l.Wall().Add(d))
}

// Compare는 현지 일시를 시계 값으로 비교한다(-1, 0, 1).
func (l LocalDateTime) Compare(o LocalDateTime) int {
	if c := l.Date.Compare(o.Date); c != 0 {
		return c
	}
	if c := cmpInt(l.Hour, o.Hour); c != 0 {
		return c
	}
	return cmpInt(l.Minute, o.Minute)
}
