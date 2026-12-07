package domain

import (
	"time"

	"tcalendar/backend/internal/schedule/domain/localtime"
)

// 드래그 이동·완료 표시 오류(API 설계 7장, 7.2절).
const (
	// CodeScheduleNotMovable은 반복 일정의 이동 요청이다(422, BR-23).
	CodeScheduleNotMovable = "SCHEDULE_NOT_MOVABLE"
	// CodeCompletionTargetMismatch는 완료 표시 경로가 일정 종류와 맞지 않다(422, BR-24).
	CodeCompletionTargetMismatch = "COMPLETION_TARGET_MISMATCH"
	// CodeAllDayConversionNotAllowed는 드래그로 종일 일정과 시각 일정을 바꾸려 했다(422 필드 오류, Q-87).
	CodeAllDayConversionNotAllowed = "ALL_DAY_CONVERSION_NOT_ALLOWED"
)

// 이동·완료 요청 필드 이름(EP-47, EP-48, EP-49).
const (
	FieldStartDate = "startDate"
	FieldStartTime = "startTime"
	FieldCompleted = "completed"
)

var (
	// ErrScheduleNotMovable은 반복 일정은 옮길 수 없다는 오류다(422, BR-23, Q-31).
	ErrScheduleNotMovable error = NewRuleError(CodeScheduleNotMovable, KindRule, "schedule not movable")
	// ErrCompletionTargetMismatch는 단일 일정에 회차 완료 경로를, 반복 일정에 단일 완료 경로를 쓴 오류다(422, BR-24).
	ErrCompletionTargetMismatch error = NewRuleError(CodeCompletionTargetMismatch, KindRule, "completion target mismatch")
)

// MoveInput은 드래그 이동 요청 값이다(EP-47). StartTime이 빈 문자열이면 종일 일정의 이동이다.
type MoveInput struct {
	StartDate string // YYYY-MM-DD
	StartTime string // HH:mm 또는 ""
}

// MovedPeriod는 단일 일정을 in의 새 현지 시작으로 옮긴 기간을 돌려준다(BR-23, BR-61, Q-87, Q-111, Q-140).
// loc는 소유자의 현재 시간대다.
//
//   - 반복 일정은 ErrScheduleNotMovable이다.
//   - 시각 일정은 현지 시작·종료를 같은 벽시계 길이만큼 옮긴다. 새 시작과 종료를 각각 BR-61로 정한 뒤
//     시작이 종료보다 늦으면 period 필드의 START_AFTER_END로 거부한다(기간은 바뀌지 않는다).
//   - 종일 일정은 시작일과 종료일을 같은 일수만큼 옮긴다. 종일 일정에 시각이 있거나 시각 일정에 시각이 없으면
//     startTime 필드의 ALL_DAY_CONVERSION_NOT_ALLOWED다.
//   - 날짜·시각 형식 오류는 startDate, startTime 필드 오류이며 모아서 errors.Join으로 돌려준다.
func (s Schedule) MovedPeriod(in MoveInput, loc *time.Location) (SchedulePeriod, error) {
	if s.Recurrence != nil {
		return SchedulePeriod{}, ErrScheduleNotMovable
	}
	if loc == nil {
		return SchedulePeriod{}, ErrNilLocation
	}
	var errs []error
	date, err := parseDateField(in.StartDate, FieldStartDate)
	if err != nil {
		errs = append(errs, err)
	}
	hour, minute := 0, 0
	if in.StartTime != "" {
		var perr error
		if hour, minute, perr = localtime.ParseTimeOfDay(in.StartTime); perr != nil {
			errs = append(errs, NewFieldError(FieldStartTime, CodeFormatInvalid, nil))
		}
	}
	if s.Period.AllDay != (in.StartTime == "") {
		errs = append(errs, NewFieldError(FieldStartTime, CodeAllDayConversionNotAllowed, nil))
	}
	if len(errs) > 0 {
		return SchedulePeriod{}, joinErrors(errs)
	}

	p := s.Period
	if p.AllDay {
		days := localtime.DaysBetween(p.StartDate, date)
		p.StartDate, p.EndDate = date, p.EndDate.AddDays(days)
		return p, nil
	}

	oldStart, oldEnd := localtime.ToLocal(p.StartAt, loc), localtime.ToLocal(p.EndAt, loc)
	length := oldEnd.Wall().Sub(oldStart.Wall())
	start := localtime.LocalDateTime{Date: date, Hour: hour, Minute: minute}
	sr, er := localtime.Resolve(start, loc), localtime.Resolve(start.AddWall(length), loc)
	if sr.Instant.After(er.Instant) {
		return SchedulePeriod{}, startAfterEnd(sr.Instant, er.Instant, loc)
	}
	p.StartAt, p.EndAt, p.Shift, p.EndShift = sr.Instant, er.Instant, sr.Shift, er.Shift
	return p, nil
}
