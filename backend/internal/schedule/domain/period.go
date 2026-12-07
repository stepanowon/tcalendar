package domain

import (
	"errors"
	"time"

	"tcalendar/backend/internal/schedule/domain/localtime"
)

// ErrNilLocation은 소유자 시간대 없이 기간을 해석하려 했음을 뜻하는 프로그래밍 오류다.
var ErrNilLocation = errors.New("schedule: 시간대가 없다")

// PeriodInput은 요청 기간(API 설계 PeriodInput, BR-22)이다. 값은 API 문자열 그대로이며,
// 시간 필드가 빈 문자열이면 시간 없음(null)이다. 종일 여부 필드는 따로 없고 두 시간이 모두 없으면 종일이다.
type PeriodInput struct {
	StartDate string // YYYY-MM-DD
	StartTime string // HH:mm 또는 ""
	EndDate   string // YYYY-MM-DD
	EndTime   string // HH:mm 또는 ""
}

// SchedulePeriod는 검증을 마친 일정 기간이다(BR-22, BR-61).
//
// 종일이면 StartDate와 EndDate(시작일 00:00 ~ 종료일 24:00)만 채워진다.
// 시각 일정이면 StartAt과 EndAt(BR-61로 정한 절대 시각, UTC)이 채워진다.
// 시각 반복 일정이면 추가로 입력 현지 일시와 입력 시간대(RecurrenceInputBase, Q-225)가 채워진다.
type SchedulePeriod struct {
	AllDay bool

	// 종일 일정의 시작·종료 일자(시간대 변환 없음).
	StartDate, EndDate localtime.Date

	// 시각 일정의 시작·종료 절대 시각(UTC). 반복이면 첫 회차(Q-141)다.
	StartAt, EndAt time.Time

	// 시각 반복 일정의 입력 현지 시작·종료 일시(DST로 정하기 전 값)와 입력 시간대(Q-225).
	InputStart, InputEnd localtime.LocalDateTime
	InputTimeZone        string

	// Shift는 입력한 시작이 없는 현지 시각이라 뒤로 밀린 폭(BR-61)이다. 밀리지 않았으면 0이다.
	Shift time.Duration
	// EndShift는 입력한 종료가 없는 현지 시각이라 뒤로 밀린 폭이다. 반복 일정에서는 종료를
	// 시작과 같은 폭만큼 밀어 해석하므로(Q-111 (2)) 이 값은 그 해석 자체가 만든 폭이다.
	EndShift time.Duration
}

// startLocalDate는 규칙 검사에 쓰는 "일정 시작 일자"다(종일은 시작일, 시각은 입력한 시작 일자).
func (p SchedulePeriod) startLocalDate() localtime.Date {
	if p.AllDay {
		return p.StartDate
	}
	return p.InputStart.Date
}

// NewSchedulePeriod는 요청 기간을 검증해 SchedulePeriod로 만든다(BR-22, BR-61, Q-111).
//
// 필드 오류는 모아서 errors.Join으로 돌려준다(하나뿐이면 그 오류 자체).
//   - 날짜 필수·형식: period.startDate, period.endDate의 REQUIRED, FORMAT_INVALID
//   - 시간 형식: period.startTime, period.endTime의 FORMAT_INVALID
//   - 시작·종료 시간 중 하나만 있음: period의 TIME_PAIR_INCOMPLETE
//   - 시작 > 종료: period의 START_AFTER_END. 시각 일정은 BR-61로 정한 시각으로 비교하고
//     params에 resolvedStart, resolvedEnd(오프셋 붙은 현지 일시 문자열)를 담는다.
//
// recurring이 true인 시각 일정은 회차 해석(Q-111 (2))을 따른다. 시작이 밀리면 종료도 같은 폭만큼
// 밀어 해석하므로, 단일 일정과 달리 02:30 ~ 03:15는 거부되지 않는다. 입력 자체가 시작 > 종료이면 거부한다.
func NewSchedulePeriod(in PeriodInput, loc *time.Location, recurring bool) (SchedulePeriod, error) {
	if loc == nil {
		return SchedulePeriod{}, ErrNilLocation
	}
	var errs []error
	startDate, err := parseDateField(in.StartDate, FieldPeriodStartDate)
	if err != nil {
		errs = append(errs, err)
	}
	endDate, err := parseDateField(in.EndDate, FieldPeriodEndDate)
	if err != nil {
		errs = append(errs, err)
	}

	hasStart, hasEnd := in.StartTime != "", in.EndTime != ""
	var sh, sm, eh, em int
	timeOK := true
	if hasStart {
		var perr error
		if sh, sm, perr = localtime.ParseTimeOfDay(in.StartTime); perr != nil {
			errs = append(errs, NewFieldError(FieldPeriodStartTime, CodeFormatInvalid, nil))
			timeOK = false
		}
	}
	if hasEnd {
		var perr error
		if eh, em, perr = localtime.ParseTimeOfDay(in.EndTime); perr != nil {
			errs = append(errs, NewFieldError(FieldPeriodEndTime, CodeFormatInvalid, nil))
			timeOK = false
		}
	}
	if hasStart != hasEnd {
		errs = append(errs, NewFieldError(FieldPeriod, CodeTimePairIncomplete, nil))
	}
	if len(errs) > 0 || !timeOK {
		return SchedulePeriod{}, joinErrors(errs)
	}

	if !hasStart { // 종일
		if endDate.Before(startDate) {
			return SchedulePeriod{}, NewFieldError(FieldPeriod, CodeStartAfterEnd, nil)
		}
		return SchedulePeriod{AllDay: true, StartDate: startDate, EndDate: endDate}, nil
	}

	start := localtime.LocalDateTime{Date: startDate, Hour: sh, Minute: sm}
	end := localtime.LocalDateTime{Date: endDate, Hour: eh, Minute: em}
	sr := localtime.Resolve(start, loc)

	p := SchedulePeriod{Shift: sr.Shift}
	var er localtime.Resolution
	if recurring {
		// 회차: 입력 자체가 시작 > 종료이면 거부하고, 아니면 종료를 시작이 밀린 폭만큼 밀어 해석한다.
		if start.Compare(end) > 0 {
			return SchedulePeriod{}, startAfterEnd(sr.Instant, localtime.Resolve(end, loc).Instant, loc)
		}
		er = localtime.Resolve(end.AddWall(sr.Shift), loc)
		p.EndShift = er.Shift
		p.InputStart, p.InputEnd, p.InputTimeZone = start, end, loc.String()
	} else {
		er = localtime.Resolve(end, loc)
		p.EndShift = er.Shift
		if sr.Instant.After(er.Instant) {
			return SchedulePeriod{}, startAfterEnd(sr.Instant, er.Instant, loc)
		}
	}
	p.StartAt, p.EndAt = sr.Instant, er.Instant
	return p, nil
}

func startAfterEnd(start, end time.Time, loc *time.Location) error {
	return NewFieldError(FieldPeriod, CodeStartAfterEnd, map[string]any{
		"resolvedStart": localtime.FormatOffset(start, loc),
		"resolvedEnd":   localtime.FormatOffset(end, loc),
	})
}

// parseDateField는 필수 날짜 필드를 읽는다. 비면 REQUIRED, 형식이 틀리면 FORMAT_INVALID다.
func parseDateField(s, field string) (localtime.Date, error) {
	if s == "" {
		return localtime.Date{}, NewFieldError(field, CodeRequired, nil)
	}
	d, err := localtime.ParseDate(s)
	if err != nil {
		return localtime.Date{}, NewFieldError(field, CodeFormatInvalid, nil)
	}
	return d, nil
}
