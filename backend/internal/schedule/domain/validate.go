package domain

import (
	"strings"
	"time"
	"unicode/utf8"
	"uuid"
)

// 제목·메모 길이(BR-21, 코드 포인트 기준, Q-85).
const (
	TitleMinLen = 1
	TitleMaxLen = 100
	MemoMinLen  = 0
	MemoMaxLen  = 1000
)

// Title은 앞뒤 공백을 제거한 1~100 코드 포인트 제목이다.
type Title struct{ v string }

// NewTitle은 앞뒤 공백을 제거한 뒤 길이를 검사한다. 공백만 있으면 REQUIRED다(BR-21, Q-85).
func NewTitle(s string) (Title, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Title{}, NewFieldError(FieldTitle, CodeRequired, nil)
	}
	if utf8.RuneCountInString(s) > TitleMaxLen {
		return Title{}, NewFieldError(FieldTitle, CodeLengthOutOfRange,
			map[string]any{"min": TitleMinLen, "max": TitleMaxLen})
	}
	return Title{v: s}, nil
}

// String은 제목 문자열이다.
func (t Title) String() string { return t.v }

// Memo는 선택 입력인 최대 1,000 코드 포인트 메모다. 빈 값은 메모 없음이다.
// Q-85는 메모의 앞뒤 공백을 다루지 않으므로 입력 그대로 둔다.
type Memo struct{ v string }

// NewMemo는 길이를 검사한다. 빈 문자열이면 메모 없음이다(BR-21).
func NewMemo(s string) (Memo, error) {
	if utf8.RuneCountInString(s) > MemoMaxLen {
		return Memo{}, NewFieldError(FieldMemo, CodeLengthOutOfRange,
			map[string]any{"min": MemoMinLen, "max": MemoMaxLen})
	}
	return Memo{v: s}, nil
}

// String은 메모 문자열이다. 메모가 없으면 빈 문자열이다.
func (m Memo) String() string { return m.v }

// IsEmpty는 메모가 없는지 알려 준다.
func (m Memo) IsEmpty() bool { return m.v == "" }

// ValidationScope는 일정 저장 검증의 범위다(Q-141).
type ValidationScope int

const (
	// ScopeFull은 기간이나 반복 규칙을 바꾸는 저장(등록, BR-60이 적용되는 수정)이다.
	// 시작일 요일 포함과 회차 비겹침(BR-28)까지 검사한다.
	ScopeFull ValidationScope = iota
	// ScopeNonPeriod는 제목·메모·카테고리만 바꾸는 수정이다. 시작일 요일 포함과 회차 비겹침은 검사하지 않는다
	// (시간대 변경 뒤 요일 집합에 시작일 요일이 없어도 거부하지 않는다, Q-141).
	// 값·형식, 주기와 요일의 조합, 종료일 >= 시작 일자는 계속 검사한다.
	ScopeNonPeriod
)

// ValidateOptions는 일정 입력 검증 옵션이다. 영값은 ScopeFull이다.
type ValidateOptions struct {
	Scope ValidationScope
}

// ScheduleInput은 일정 등록·수정 요청 본문(API 설계 ScheduleInput)에서 검증에 필요한 값이다.
type ScheduleInput struct {
	Title      string
	Memo       string
	CategoryID uuid.UUID
	Period     PeriodInput
	Recurrence *RecurrenceInput // nil이면 반복 없음
}

// ValidatedSchedule은 검증을 마친 일정 입력이다. 카테고리의 소유 확인(BR-12)과
// 기본 카테고리 적용(BR-11)은 호출한 유스케이스가 한다.
type ValidatedSchedule struct {
	Title      Title
	Memo       Memo
	CategoryID uuid.UUID
	Period     SchedulePeriod
	Recurrence *RecurrenceRule
}

// ValidateScheduleInput은 일정 입력을 검증한다(BR-21, BR-22, BR-28, BR-61).
// 모든 필드 오류를 errors.Join으로 한 번에 돌려준다(하나뿐이면 그 오류 자체). 각 오류는 FieldError다.
// 기간 형식이 틀리면 기간이 필요한 반복 규칙 검사(종료일, 요일 포함, 겹침)는 건너뛴다.
func ValidateScheduleInput(in ScheduleInput, loc *time.Location, opts ValidateOptions) (ValidatedSchedule, error) {
	if loc == nil {
		return ValidatedSchedule{}, ErrNilLocation
	}
	var errs []error
	var v ValidatedSchedule
	v.CategoryID = in.CategoryID

	title, err := NewTitle(in.Title)
	if err != nil {
		errs = append(errs, err)
	}
	v.Title = title
	memo, err := NewMemo(in.Memo)
	if err != nil {
		errs = append(errs, err)
	}
	v.Memo = memo

	period, perr := NewSchedulePeriod(in.Period, loc, in.Recurrence != nil && !allDayInput(in.Period))
	if perr != nil {
		errs = append(errs, perr)
	}
	v.Period = period

	if in.Recurrence != nil {
		rule, errsR := parseRecurrence(*in.Recurrence)
		if len(errsR) == 0 && perr == nil {
			errsR = rule.checkAgainstPeriod(period, opts.Scope == ScopeFull)
		}
		errs = append(errs, errsR...)
		v.Recurrence = &rule
	}
	if len(errs) > 0 {
		return ValidatedSchedule{}, joinErrors(flatten(errs))
	}
	return v, nil
}

// allDayInput은 두 시간이 모두 비어 종일인지 본다(recurring 해석 여부를 정할 때 쓴다).
func allDayInput(p PeriodInput) bool { return p.StartTime == "" && p.EndTime == "" }

// flatten은 errors.Join으로 묶인 오류를 평평하게 풀어 한 번만 합치게 한다.
func flatten(errs []error) []error {
	var out []error
	for _, e := range errs {
		if j, ok := e.(interface{ Unwrap() []error }); ok {
			out = append(out, flatten(j.Unwrap())...)
			continue
		}
		out = append(out, e)
	}
	return out
}
