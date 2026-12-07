package domain

import (
	"time"

	"tcalendar/backend/internal/schedule/domain/localtime"
)

// maxYear는 날짜가 표현하는 마지막 연도다(localtime.NewDate와 같은 범위).
const maxYear = 9999

// Occurrence는 일정의 한 회차(단일 일정은 유일한 회차)다(BR-27).
type Occurrence struct {
	// StartDate는 회차 시작 일자이며 완료 기록의 키다(BR-24). 시각 반복은 계산 시간대(소유자 현재
	// 시간대)의 현지 일자, 종일은 시작일이다. 단일 일정에서는 완료 기록 키로 쓰지 않는다.
	StartDate localtime.Date
	// AllDay는 종일 회차인지 알려 준다.
	AllDay bool
	// StartDateAllDay, EndDateAllDay는 종일 회차의 시작·종료 일자(종료일 포함)다. 종일일 때만 채운다.
	StartDateAllDay, EndDateAllDay localtime.Date
	// StartAt, EndAt은 시각 회차의 시작·종료 절대 시각(UTC)이다. 시각 회차일 때만 채운다.
	StartAt, EndAt time.Time
	// Shifted는 시각 회차의 시작이 없는 현지 시각이라 뒤로 밀렸는지 알려 준다(BR-61).
	Shifted bool
}

// seriesCalc는 반복 일정의 회차 계산기다. 계산 시간대(base)의 현지 일자와 시각을 기준으로 한다
// (BR-06, 데이터 모델 5.3절).
type seriesCalc struct {
	rule   RecurrenceRule
	period SchedulePeriod
	allDay bool
	base   *time.Location

	// d0는 첫 회차 시작 일자(종일은 시작일, 시각은 기준 현지 시작 일자)다.
	d0 localtime.Date
	// span은 회차 종료 일자와 시작 일자의 차(일)다.
	span int
	// bs, be는 시각 반복의 기준 현지 시작·종료 일시다.
	bs, be localtime.LocalDateTime
}

func newSeriesCalc(p SchedulePeriod, rule RecurrenceRule, base *time.Location) seriesCalc {
	c := seriesCalc{rule: rule, period: p, allDay: p.AllDay, base: base}
	if p.AllDay {
		c.d0 = p.StartDate
		c.span = localtime.DaysBetween(p.StartDate, p.EndDate)
		return c
	}
	if c.base == nil {
		c.base = time.UTC
	}
	c.bs, c.be = BaseLocalRange(p, c.base)
	c.d0 = c.bs.Date
	c.span = localtime.DaysBetween(c.bs.Date, c.be.Date)
	return c
}

// baseLocation은 일정의 계산 시간대를 정한다. 파생 값의 BaseTimeZone, 없으면 입력 시간대를 읽는다.
// 읽지 못하면 UTC다(저장된 값은 검증을 거친 IANA 이름이므로 정상 데이터에서는 일어나지 않는다).
func (s Schedule) baseLocation() *time.Location {
	for _, name := range []string{s.Derived.BaseTimeZone, s.Period.InputTimeZone} {
		if name == "" {
			continue
		}
		if loc, err := localtime.LoadLocation(name); err == nil {
			return loc
		}
	}
	return time.UTC
}

// Occurrences는 조회 구간 [from, to)(UTC)와 겹치는 회차를 시작 순서로 돌려준다(BR-27, BR-29).
//
//   - 단일 일정은 0~1개다. 반복 일정은 구간 안에서만 계산하므로 무기한 반복에도 안전하다.
//   - 시각 회차는 절대 시각으로 겹침을 판정한다. 길이 0 회차는 from <= 시각 < to이면 포함한다.
//   - 종일 회차는 보는 회원(viewer)의 시간대에서 시작일 0시 ~ 종료일 다음 날 0시로 판정한다(아키텍처 7.3절).
//   - 이전 회차가 구간 시작 전에 시작해 연장된 종료로 구간에 걸치면 포함한다(Q-111 (2)).
//
// viewer가 nil이면 UTC로 본다.
func (s Schedule) Occurrences(from, to time.Time, viewer *time.Location) []Occurrence {
	if viewer == nil {
		viewer = time.UTC
	}
	if from.After(to) {
		return nil
	}
	if s.Recurrence == nil {
		o := singleOccurrence(s.Period, viewer)
		if o.overlaps(from, to, viewer) {
			return []Occurrence{o}
		}
		return nil
	}
	return s.recurringOccurrences(from, to, viewer)
}

func singleOccurrence(p SchedulePeriod, viewer *time.Location) Occurrence {
	if p.AllDay {
		return Occurrence{StartDate: p.StartDate, AllDay: true, StartDateAllDay: p.StartDate, EndDateAllDay: p.EndDate}
	}
	return Occurrence{
		StartDate: localtime.ToLocal(p.StartAt, viewer).Date,
		StartAt:   p.StartAt,
		EndAt:     p.EndAt,
		Shifted:   p.Shift != 0,
	}
}

func (s Schedule) recurringOccurrences(from, to time.Time, viewer *time.Location) []Occurrence {
	c := newSeriesCalc(s.Period, *s.Recurrence, s.baseLocation())
	// 후보 시작 일자 범위: 회차 길이와 밀림 여유(2일)만큼 구간 앞쪽을 넓힌다.
	win := c.base
	if c.allDay {
		win = viewer
	}
	lo := localtime.ToLocal(from, win).Date.AddDays(-(c.span + 2))
	hi := localtime.ToLocal(to, win).Date.AddDays(1)

	var out []Occurrence
	if first := c.occurrenceAt(c.d0); first.overlaps(from, to, viewer) {
		out = append(out, first)
	}
	c.eachStart(lo, hi, func(d localtime.Date) bool {
		if o := c.occurrenceAt(d); o.overlaps(from, to, viewer) {
			out = append(out, o)
		}
		return true
	})
	return out
}

// occurrenceAt은 시작 일자 d의 회차를 만든다. 첫 회차(d0)는 일정의 기간을 그대로 쓴다(Q-141).
func (c seriesCalc) occurrenceAt(d localtime.Date) Occurrence {
	if c.allDay {
		return Occurrence{
			StartDate: d, AllDay: true,
			StartDateAllDay: d, EndDateAllDay: d.AddDays(c.span),
		}
	}
	start := localtime.LocalDateTime{Date: d, Hour: c.bs.Hour, Minute: c.bs.Minute}
	sr := localtime.Resolve(start, c.base)
	// 시작이 밀리면 종료도 같은 폭만큼 밀어 해석해 길이를 유지한다(BR-61, Q-111 (2)).
	end := localtime.LocalDateTime{Date: d.AddDays(c.span), Hour: c.be.Hour, Minute: c.be.Minute}.AddWall(sr.Shift)
	er := localtime.Resolve(end, c.base)
	o := Occurrence{StartDate: d, StartAt: sr.Instant, EndAt: er.Instant, Shifted: sr.Shift > 0}
	if d == c.d0 {
		o.StartAt, o.EndAt = c.period.StartAt, c.period.EndAt
	}
	return o
}

// overlaps는 회차가 [from, to)와 겹치는지 판정한다(BR-29).
func (o Occurrence) overlaps(from, to time.Time, viewer *time.Location) bool {
	start, end := o.instants(viewer)
	if start.Equal(end) { // 길이 0
		return !start.Before(from) && start.Before(to)
	}
	return start.Before(to) && end.After(from)
}

// instants는 회차의 시작·끝 절대 시각이다. 종일은 viewer 시간대의 날짜 범위로 정한다.
func (o Occurrence) instants(viewer *time.Location) (start, end time.Time) {
	if o.AllDay {
		return localtime.PeriodRange(o.StartDateAllDay, o.EndDateAllDay, viewer)
	}
	return o.StartAt, o.EndAt
}

// eachStart는 첫 회차(d0) 뒤의 규칙 회차 시작 일자를 [lo, hi] 안에서 오름차순으로 fn에 넘긴다.
// 반복 종료일을 넘는 일자는 넘기지 않는다(종료일에 시작하는 회차는 포함, Q-48). fn이 false를 돌려주면 멈춘다.
// 월말 보정(Q-29)은 기준 일(d0의 일)로 달마다 따로 한다.
func (c seriesCalc) eachStart(lo, hi localtime.Date, fn func(localtime.Date) bool) {
	if lo.Compare(c.d0) <= 0 {
		lo = c.d0.AddDays(1)
	}
	if c.rule.End.Type == EndUntilDate && c.rule.End.UntilDate.Compare(hi) < 0 {
		hi = c.rule.End.UntilDate
	}
	if hi.Compare(lo) < 0 {
		return
	}
	switch c.rule.Frequency {
	case FrequencyDaily:
		for n, end := dayNumber(lo), dayNumber(hi); n <= end; n++ {
			if !fn(dateOfDay(n)) {
				return
			}
		}
	case FrequencyWeekly:
		for n, end := dayNumber(lo), dayNumber(hi); n <= end; n++ {
			if c.rule.Weekdays.HasTime(weekdayOfDay(n)) && !fn(dateOfDay(n)) {
				return
			}
		}
	case FrequencyMonthly:
		i0 := monthIndex(c.d0)
		for k := max(1, monthIndex(lo)-i0); ; k++ {
			idx := i0 + k
			y, m := idx/12, idx%12+1
			if y > maxYear {
				return
			}
			d := localtime.Date{Year: y, Month: time.Month(m), Day: min(c.d0.Day, daysIn(y, time.Month(m)))}
			if d.Compare(hi) > 0 {
				return
			}
			if d.Compare(lo) >= 0 && !fn(d) {
				return
			}
		}
	case FrequencyYearly:
		for k := max(1, lo.Year-c.d0.Year); ; k++ {
			y := c.d0.Year + k
			if y > maxYear {
				return
			}
			d := localtime.Date{Year: y, Month: c.d0.Month, Day: min(c.d0.Day, daysIn(y, c.d0.Month))}
			if d.Compare(hi) > 0 {
				return
			}
			if d.Compare(lo) >= 0 && !fn(d) {
				return
			}
		}
	}
}

// isStart는 d가 실제 회차 시작 일자인지 알려 준다. 첫 회차(d0)는 요일 집합과 무관하게 회차다(Q-141).
func (c seriesCalc) isStart(d localtime.Date) bool {
	switch cmp := d.Compare(c.d0); {
	case cmp == 0:
		return true
	case cmp < 0:
		return false
	}
	if c.rule.End.Type == EndUntilDate && d.Compare(c.rule.End.UntilDate) > 0 {
		return false
	}
	switch c.rule.Frequency {
	case FrequencyDaily:
		return true
	case FrequencyWeekly:
		return c.rule.Weekdays.HasTime(d.Weekday())
	case FrequencyMonthly:
		return d.Day == min(c.d0.Day, daysIn(d.Year, d.Month))
	case FrequencyYearly:
		return d.Month == c.d0.Month && d.Day == min(c.d0.Day, daysIn(d.Year, d.Month))
	}
	return false
}

// dayNumber는 날짜를 1970-01-01 기준 일수로 바꾼다(반복 계산용 정수 날짜).
func dayNumber(d localtime.Date) int {
	return int(time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

func dateOfDay(n int) localtime.Date {
	t := time.Unix(int64(n)*86400, 0).UTC()
	return localtime.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// weekdayOfDay는 일수의 요일이다(1970-01-01은 목요일).
func weekdayOfDay(n int) time.Weekday { return time.Weekday(((n % 7) + 7 + 4) % 7) }

func monthIndex(d localtime.Date) int { return d.Year*12 + int(d.Month) - 1 }

func daysIn(y int, m time.Month) int { return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day() }
