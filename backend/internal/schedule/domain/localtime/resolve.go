package localtime

import (
	"fmt"
	"time"
)

// LoadLocation은 IANA 시간대 이름을 읽는다. 빈 값과 "Local"은 거부한다
// (실행 환경 시간대에 의존하지 않는다). tzdata는 실행 파일이 time/tzdata로 내장한다.
func LoadLocation(name string) (*time.Location, error) {
	if name == "" || name == "Local" {
		return nil, fmt.Errorf("%w: %q", ErrInvalidLocation, name)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("%w: %q", ErrInvalidLocation, name)
	}
	return loc, nil
}

// Resolution은 현지 일시를 해석한 결과다.
type Resolution struct {
	// Instant는 정해진 절대 시각(UTC)이다.
	Instant time.Time
	// Shift는 없는 시각을 앞으로 민 폭이다. 없는 시각이 아니면 0이다.
	Shift time.Duration
	// Ambiguous는 현지 시각이 두 번 있어 앞의 것으로 정했는지 알려 준다.
	Ambiguous bool
	// Nonexistent는 현지 시각이 전환 공백에 있어 건너뛴 폭만큼 뒤로 정했는지 알려 준다.
	Nonexistent bool
}

// 전환 탐색 폭. 벽시계 값과 실제 시각의 차(최대 14시간)와 하루가 통째로 건너뛴 사례(24시간)를 덮는다.
const probe = 48 * time.Hour

// Resolve는 현지 일시를 loc 시간대의 절대 시각으로 해석한다(BR-61, Q-103, Q-111).
// 없거나 두 번 있는 현지 시각은 전환 직전 오프셋으로 해석한다.
//   - 없는 시각: 직전 오프셋으로 읽으므로 건너뛴 폭만큼 뒤의 시각이 된다
//     (뉴욕 2027-03-14 02:30 -> 03:30 EDT, Shift 1시간).
//   - 두 번 있는 시각: 앞의(첫 번째) 오프셋이므로 앞의 시각이다
//     (뉴욕 2027-11-07 01:30 -> 01:30 -04:00).
func Resolve(ldt LocalDateTime, loc *time.Location) Resolution {
	wall := ldt.Wall()
	// 벽시계 값을 UTC로 읽은 시각 주변의 전후 오프셋.
	before := offsetAt(wall.Add(-probe), loc)
	after := offsetAt(wall.Add(probe), loc)
	if before == after {
		return Resolution{Instant: shiftUTC(wall, before)}
	}
	c1 := shiftUTC(wall, before)
	c2 := shiftUTC(wall, after)
	ok1 := offsetAt(c1, loc) == before
	ok2 := offsetAt(c2, loc) == after
	switch {
	case ok1 && ok2:
		// 두 번 있는 시각: 앞(이른 절대 시각)을 고른다.
		if c2.Before(c1) {
			return Resolution{Instant: c2, Ambiguous: true}
		}
		return Resolution{Instant: c1, Ambiguous: true}
	case ok1:
		return Resolution{Instant: c1}
	case ok2:
		return Resolution{Instant: c2}
	default:
		// 없는 시각: 직전 오프셋으로 해석하면 공백 뒤 시각이 된다.
		return Resolution{
			Instant:     c1,
			Shift:       time.Duration(after-before) * time.Second,
			Nonexistent: true,
		}
	}
}

// offsetAt은 그 시각의 UTC 오프셋(초)이다.
func offsetAt(t time.Time, loc *time.Location) int {
	_, off := t.In(loc).Zone()
	return off
}

// shiftUTC는 벽시계 값에서 오프셋을 빼 절대 시각(UTC)을 만든다.
func shiftUTC(wall time.Time, offsetSeconds int) time.Time {
	return wall.Add(-time.Duration(offsetSeconds) * time.Second).UTC()
}

// ToLocal은 절대 시각을 loc 시간대의 현지 일시로 바꾼다(초 이하는 버린다).
func ToLocal(t time.Time, loc *time.Location) LocalDateTime {
	l := t.In(loc)
	return LocalDateTime{Date: dateOf(l), Hour: l.Hour(), Minute: l.Minute()}
}

// FormatOffset은 절대 시각을 loc 시간대의 오프셋 붙은 RFC 3339 현지 일시(초 단위)로 만든다
// (API 2.3절 응답 일시, 예 "2027-03-14T03:30:00-04:00").
func FormatOffset(t time.Time, loc *time.Location) string {
	return t.In(loc).Truncate(time.Second).Format(time.RFC3339)
}

// StartOfDay는 그 날짜 현지 0시의 절대 시각이다. 0시가 없으면 그 날 처음 존재하는 시각이다.
func StartOfDay(d Date, loc *time.Location) time.Time {
	return Resolve(LocalDateTime{Date: d}, loc).Instant
}

// DayRange는 하루 구간 [시작, 다음 날 시작)을 돌려준다(조회 기간 해석, Q-86, BR-29).
func DayRange(d Date, loc *time.Location) (start, end time.Time) {
	return StartOfDay(d, loc), StartOfDay(d.AddDays(1), loc)
}

// PeriodRange는 날짜 기간 [from 0시, to 다음 날 0시)를 돌려준다(to 포함, 조회 기간 해석).
func PeriodRange(from, to Date, loc *time.Location) (start, end time.Time) {
	return StartOfDay(from, loc), StartOfDay(to.AddDays(1), loc)
}
