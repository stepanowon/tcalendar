package domain

import (
	"time"

	"tcalendar/backend/internal/schedule/domain/localtime"
)

// Frequency는 반복 주기다(도메인 4.4절 RecurrenceFrequency).
type Frequency string

// 반복 주기 값.
const (
	FrequencyYearly  Frequency = "YEARLY"
	FrequencyMonthly Frequency = "MONTHLY"
	FrequencyWeekly  Frequency = "WEEKLY"
	FrequencyDaily   Frequency = "DAILY"
)

// Valid는 알려진 주기인지 알려 준다.
func (f Frequency) Valid() bool {
	switch f {
	case FrequencyYearly, FrequencyMonthly, FrequencyWeekly, FrequencyDaily:
		return true
	}
	return false
}

// Weekday는 요일이다(도메인 4.4절 Weekday).
type Weekday string

// 요일 값.
const (
	WeekdaySun Weekday = "SUN"
	WeekdayMon Weekday = "MON"
	WeekdayTue Weekday = "TUE"
	WeekdayWed Weekday = "WED"
	WeekdayThu Weekday = "THU"
	WeekdayFri Weekday = "FRI"
	WeekdaySat Weekday = "SAT"
)

// allWeekdays는 비트 순서(일 1, 월 2, ..., 토 64, 데이터 모델 5.3절)대로 나열한 요일이다.
var allWeekdays = [7]Weekday{WeekdaySun, WeekdayMon, WeekdayTue, WeekdayWed, WeekdayThu, WeekdayFri, WeekdaySat}

// WeekdayOf는 time.Weekday를 Weekday로 바꾼다.
func WeekdayOf(w time.Weekday) Weekday { return allWeekdays[int(w)%7] }

// WeekdaySet은 요일 집합이다. 비트 합(일 1, 월 2, 화 4, 수 8, 목 16, 금 32, 토 64)으로 저장한다(데이터 모델 5.3절).
type WeekdaySet uint8

// ParseWeekday는 요일 문자열을 읽는다.
func ParseWeekday(s string) (Weekday, bool) {
	for _, w := range allWeekdays {
		if string(w) == s {
			return w, true
		}
	}
	return "", false
}

func (w Weekday) bit() WeekdaySet {
	for i, x := range allWeekdays {
		if x == w {
			return 1 << i
		}
	}
	return 0
}

// NewWeekdaySet은 요일들로 집합을 만든다(중복은 하나로 본다, 모르는 값은 무시한다).
func NewWeekdaySet(days ...Weekday) WeekdaySet {
	var s WeekdaySet
	for _, d := range days {
		s |= d.bit()
	}
	return s
}

// WeekdaySetFromBits는 저장된 비트 합을 집합으로 읽는다(범위 밖 비트는 버린다).
func WeekdaySetFromBits(b int) WeekdaySet { return WeekdaySet(b) & 0x7F }

// Bits는 저장용 비트 합이다.
func (s WeekdaySet) Bits() int { return int(s) }

// Has는 요일이 집합에 있는지 알려 준다.
func (s WeekdaySet) Has(d Weekday) bool { return d.bit() != 0 && s&d.bit() != 0 }

// HasTime은 time.Weekday가 집합에 있는지 알려 준다.
func (s WeekdaySet) HasTime(w time.Weekday) bool { return s&(1<<(int(w)%7)) != 0 }

// Len은 집합의 요일 수다.
func (s WeekdaySet) Len() int {
	n := 0
	for i := range allWeekdays {
		if s&(1<<i) != 0 {
			n++
		}
	}
	return n
}

// Weekdays는 일요일부터 순서대로 요일을 돌려준다. 비면 빈 슬라이스다(API 배열은 null이 아니다).
func (s WeekdaySet) Weekdays() []Weekday {
	out := make([]Weekday, 0, 7)
	for i, w := range allWeekdays {
		if s&(1<<i) != 0 {
			out = append(out, w)
		}
	}
	return out
}

// minGapDays는 집합의 요일 사이 가장 짧은 간격(일)이다. 요일이 하나면 7이다.
func (s WeekdaySet) minGapDays() int {
	if s.Len() <= 1 {
		return 7
	}
	best := 7
	for i := 0; i < 7; i++ {
		if s&(1<<i) == 0 {
			continue
		}
		for d := 1; d <= 7; d++ {
			if s&(1<<((i+d)%7)) != 0 {
				if d < best {
					best = d
				}
				break
			}
		}
	}
	return best
}

// RecurrenceEndType은 반복 종료 조건의 종류다(도메인 4.4절 RecurrenceEnd).
type RecurrenceEndType string

// 반복 종료 조건 값.
const (
	// EndNone은 무기한이다.
	EndNone RecurrenceEndType = "NONE"
	// EndUntilDate는 반복 종료일을 지정한다(종료일에 시작하는 회차까지 포함, Q-48).
	EndUntilDate RecurrenceEndType = "UNTIL_DATE"
)

// RecurrenceEnd는 반복 종료 조건이다. UntilDate는 UNTIL_DATE일 때만 값이 있다.
type RecurrenceEnd struct {
	Type      RecurrenceEndType
	UntilDate localtime.Date
}

// RecurrenceInput은 요청 반복 규칙(API 설계 Recurrence)이다. 반복 없음은 nil 포인터로 나타낸다.
// EndType은 "NONE" 또는 "UNTIL_DATE", UntilDate는 YYYY-MM-DD 또는 ""(null)이다.
type RecurrenceInput struct {
	Frequency string
	Weekdays  []string
	EndType   string
	UntilDate string
}

// RecurrenceRule은 검증을 마친 반복 규칙이다(BR-28). Weekdays는 WEEKLY만 값이 있다.
type RecurrenceRule struct {
	Frequency Frequency
	Weekdays  WeekdaySet
	End       RecurrenceEnd
}

// parseRecurrence는 기간과 무관한 값 검증과 구조 검증(주기·요일 조합, 종료 조건)을 한다.
func parseRecurrence(in RecurrenceInput) (RecurrenceRule, []error) {
	var errs []error
	var r RecurrenceRule

	switch {
	case in.Frequency == "":
		errs = append(errs, NewFieldError(FieldRecurrenceFrequency, CodeRequired, nil))
	case !Frequency(in.Frequency).Valid():
		errs = append(errs, NewFieldError(FieldRecurrenceFrequency, CodeFormatInvalid, nil))
	default:
		r.Frequency = Frequency(in.Frequency)
	}

	weekdaysFormatOK := true
	for _, s := range in.Weekdays {
		w, ok := ParseWeekday(s)
		if !ok {
			weekdaysFormatOK = false
			continue
		}
		r.Weekdays |= w.bit()
	}
	if !weekdaysFormatOK {
		errs = append(errs, NewFieldError(FieldRecurrenceWeekdays, CodeFormatInvalid, nil))
	} else if r.Frequency.Valid() {
		// 매주만 요일이 1개 이상, 그 외 주기는 요일이 없다(API 설계 Recurrence, Q-88).
		if (r.Frequency == FrequencyWeekly) == (r.Weekdays == 0) {
			errs = append(errs, NewFieldError(FieldRecurrenceWeekdays, CodeRecurrenceWeekdaysInvalid, nil))
		}
	}

	switch RecurrenceEndType(in.EndType) {
	case "":
		errs = append(errs, NewFieldError(FieldRecurrenceEndType, CodeRequired, nil))
	case EndNone:
		r.End.Type = EndNone
		if in.UntilDate != "" {
			errs = append(errs, NewFieldError(FieldRecurrenceEndUntilDay, CodeFormatInvalid, nil))
		}
	case EndUntilDate:
		r.End.Type = EndUntilDate
		d, err := parseDateField(in.UntilDate, FieldRecurrenceEndUntilDay)
		if err != nil {
			errs = append(errs, err)
		} else {
			r.End.UntilDate = d
		}
	default:
		errs = append(errs, NewFieldError(FieldRecurrenceEndType, CodeFormatInvalid, nil))
	}
	return r, errs
}

// checkAgainstPeriod는 기간이 필요한 검사를 한다.
//   - 종료일 >= 시작 일자(RECURRENCE_UNTIL_BEFORE_START, 항상 검사, Q-70)
//   - 시작일 요일 포함(RECURRENCE_WEEKDAYS_INVALID)과 회차 비겹침(RECURRENCE_OCCURRENCES_OVERLAP)은
//     full일 때만 검사한다(기간·반복 규칙을 바꾸는 저장, Q-141).
func (r RecurrenceRule) checkAgainstPeriod(p SchedulePeriod, full bool) []error {
	var errs []error
	if r.End.Type == EndUntilDate && r.End.UntilDate.Before(p.startLocalDate()) {
		errs = append(errs, NewFieldError(FieldRecurrenceEndUntilDay, CodeRecurrenceUntilBeforeStart, nil))
	}
	if !full {
		return errs
	}
	if r.Frequency == FrequencyWeekly && r.Weekdays != 0 && !r.Weekdays.HasTime(p.startLocalDate().Weekday()) {
		errs = append(errs, NewFieldError(FieldRecurrenceWeekdays, CodeRecurrenceWeekdaysInvalid, nil))
	}
	if r.occurrencesOverlap(p) {
		errs = append(errs, NewFieldError(FieldRecurrence, CodeRecurrenceOccurrencesOverlap, nil))
	}
	return errs
}

// NewRecurrenceRule은 반복 규칙을 검증한다(ScopeFull, 즉 기간·반복 규칙을 바꾸는 저장 기준).
// 값·구조 오류와 기간 기준 오류를 모아 errors.Join으로 돌려준다.
// period는 NewSchedulePeriod(…, recurring=true)의 결과여야 한다.
// 검사 범위를 좁히려면 ValidateScheduleInput의 ScopeNonPeriod를 쓴다.
func NewRecurrenceRule(in RecurrenceInput, period SchedulePeriod) (RecurrenceRule, error) {
	return newRecurrenceRule(in, period, ScopeFull)
}

func newRecurrenceRule(in RecurrenceInput, period SchedulePeriod, scope ValidationScope) (RecurrenceRule, error) {
	r, errs := parseRecurrence(in)
	if len(errs) == 0 {
		errs = r.checkAgainstPeriod(period, scope == ScopeFull)
	}
	if len(errs) > 0 {
		return RecurrenceRule{}, joinErrors(errs)
	}
	return r, nil
}

// 회차 사이 가장 짧은 시작 간격(일)의 하한. 월말·윤년 보정(Q-29)으로 달라지는 간격 중 가장 짧은 값이다
// (매월: 비윤년 2월 1일 -> 3월 1일 28일, 매년: 비윤년 연속 365일).
const (
	monthlyMinGapDays = 28
	yearlyMinGapDays  = 365
)

// occurrencesOverlap은 회차가 다음 회차와 겹치는지 판정한다(BR-28, Q-47, Q-111 (3)).
// 반복 규칙의 현지 시각(시간대 해석 전 값)으로 판정하며 DST로 밀린 폭은 보지 않는다.
// 길이가 가장 짧은 시작 간격보다 길면 겹침이고, 같으면(경계가 맞닿음) 겹침이 아니다.
// 종일 일정은 길이를 (종료일 - 시작일 + 1)일로 본다(시작일 00:00 ~ 종료일 24:00).
// 종료일 지정으로 실제 회차가 적어도 규칙의 가장 짧은 간격으로 판정한다.
func (r RecurrenceRule) occurrencesOverlap(p SchedulePeriod) bool {
	var length time.Duration
	if p.AllDay {
		length = time.Duration(localtime.DaysBetween(p.StartDate, p.EndDate)+1) * 24 * time.Hour
	} else {
		length = p.InputEnd.Wall().Sub(p.InputStart.Wall())
	}
	var gap int
	switch r.Frequency {
	case FrequencyDaily:
		gap = 1
	case FrequencyWeekly:
		gap = r.Weekdays.minGapDays()
	case FrequencyMonthly:
		gap = monthlyMinGapDays
	case FrequencyYearly:
		gap = yearlyMinGapDays
	default:
		return false
	}
	return length > time.Duration(gap)*24*time.Hour
}
