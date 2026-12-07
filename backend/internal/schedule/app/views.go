package app

import (
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// ScheduleAccessOwner는 내 일정의 접근 구분이다(API 설계 ScheduleAccess, BR-20).
const ScheduleAccessOwner = "OWNER"

// PeriodView는 응답 기간이다(API 설계 Period, BR-22). 시각 일정은 Start·End(보는 회원 시간대 오프셋 포함 RFC 3339),
// 종일은 StartDate·EndDate(YYYY-MM-DD, 종료일 포함)만 값이 있고 나머지는 nil이다.
type PeriodView struct {
	AllDay    bool
	Start     *string
	End       *string
	StartDate *string
	EndDate   *string
}

// RecurrenceEndView는 반복 종료 조건 응답이다. UntilDate는 UNTIL_DATE일 때만 값이 있다.
type RecurrenceEndView struct {
	Type      string
	UntilDate *string
}

// RecurrenceView는 반복 규칙 응답이다. Weekdays는 매주만 값이 있고 나머지는 빈 배열이다(nil 아님).
type RecurrenceView struct {
	Frequency string
	Weekdays  []string
	End       RecurrenceEndView
}

// OwnerView는 공유받은 일정의 소유자 표시다(API 설계 OwnerRef). 내 일정은 ScheduleView.Owner가 nil이다.
type OwnerView struct {
	DisplayName string
	Initial     string
}

// OccurrenceView는 상세가 보고 있는 반복 회차다(API 설계 ScheduleOccurrence). 이전·다음 회차가 없으면 nil이다.
type OccurrenceView struct {
	OccurrenceStartDate         string
	Period                      PeriodView
	PreviousOccurrenceStartDate *string
	NextOccurrenceStartDate     *string
}

// ScheduleView는 일정 상세 응답 값이다(API 설계 ScheduleDetail, EP-41, EP-43, EP-44).
// Period는 일정 자체의 기간(반복은 첫 회차)이며 보는 회원 시간대로 나타낸다.
// ProgressStatus와 Completed는 단일 일정 또는 보고 있는 회차의 값이다(BR-25).
type ScheduleView struct {
	ID             uuid.UUID
	Title          string
	Memo           *string
	Access         string
	Owner          *OwnerView
	Category       CategoryRef
	Period         PeriodView
	Recurrence     *RecurrenceView
	Occurrence     *OccurrenceView
	Completed      bool
	ProgressStatus string
}

// DstAdjustment 사유(API 설계 DstAdjustmentReason).
const (
	// DstReasonNonexistentLocalTime은 없는 현지 시각이 바뀐 것이다.
	DstReasonNonexistentLocalTime = "NONEXISTENT_LOCAL_TIME"
	// DstReasonShiftedWithStart는 반복 회차의 종료가 시작과 같은 폭만큼 밀린 것이다(Q-111).
	DstReasonShiftedWithStart = "SHIFTED_WITH_START"
)

// DstAdjustment는 없는 현지 시각이 바뀐 곳이다(API 설계 DstAdjustment). 정보이며 저장을 막지 않는다.
type DstAdjustment struct {
	// Field는 period.startTime 또는 period.endTime이다.
	Field string
	// LocalDateTime은 입력한 현지 일시 YYYY-MM-DDTHH:mm이다.
	LocalDateTime string
	// Resolved는 정해진 일시(보는 회원 시간대 오프셋 포함)다.
	Resolved string
	Reason   string
}

// FieldIssue는 검증 전용 응답의 필드 오류 한 건이다(EP-41의 errors[] 항목과 같은 구조).
type FieldIssue struct {
	Field  string
	Code   string
	Params map[string]any
}

// ValidationResult는 검증 전용 응답이다(API 설계 ValidationResult, EP-42, EP-45, Q-206). 위반이 있어도 오류가 아니다.
type ValidationResult struct {
	// Valid는 그대로 저장하면 성공하는지다.
	Valid bool
	// ResolvedPeriod는 BR-61로 정한 기간(반복은 첫 회차)이다. 날짜·시각 형식이 틀려 계산할 수 없으면 nil이다.
	ResolvedPeriod *PeriodView
	// DstAdjustments는 없는 현지 시각이 바뀐 곳이다(없으면 빈 슬라이스).
	DstAdjustments []DstAdjustment
	// Errors는 필드 오류다(없으면 빈 슬라이스).
	Errors []FieldIssue
	// ClearedCompletionCount는 수정이면 지워질 완료 기록 수이고 등록은 항상 0이다.
	ClearedCompletionCount int
}

func strPtr(s string) *string { return &s }

// timedPeriodView는 시각 기간을 loc 시간대 오프셋 붙은 문자열로 나타낸다.
func timedPeriodView(start, end time.Time, loc *time.Location) PeriodView {
	return PeriodView{
		Start: strPtr(localtime.FormatOffset(start, loc)),
		End:   strPtr(localtime.FormatOffset(end, loc)),
	}
}

func allDayPeriodView(start, end localtime.Date) PeriodView {
	return PeriodView{AllDay: true, StartDate: strPtr(start.String()), EndDate: strPtr(end.String())}
}

// periodViewOf는 일정 자체의 기간(반복은 첫 회차)을 loc 시간대로 나타낸다.
func periodViewOf(p domain.SchedulePeriod, loc *time.Location) PeriodView {
	if p.AllDay {
		return allDayPeriodView(p.StartDate, p.EndDate)
	}
	return timedPeriodView(p.StartAt, p.EndAt, loc)
}

// occurrencePeriodView는 회차의 기간을 loc 시간대로 나타낸다.
func occurrencePeriodView(o domain.Occurrence, loc *time.Location) PeriodView {
	if o.AllDay {
		return allDayPeriodView(o.StartDateAllDay, o.EndDateAllDay)
	}
	return timedPeriodView(o.StartAt, o.EndAt, loc)
}

func recurrenceViewOf(r *domain.RecurrenceRule) *RecurrenceView {
	if r == nil {
		return nil
	}
	days := r.Weekdays.Weekdays()
	weekdays := make([]string, 0, len(days))
	for _, d := range days {
		weekdays = append(weekdays, string(d))
	}
	end := RecurrenceEndView{Type: string(r.End.Type)}
	if r.End.Type == domain.EndUntilDate {
		end.UntilDate = strPtr(r.End.UntilDate.String())
	}
	return &RecurrenceView{Frequency: string(r.Frequency), Weekdays: weekdays, End: end}
}

// occurrenceSearchDays는 이웃 회차를 찾는 구간 길이(일)다. 가장 긴 회차 간격(매년, 윤년 366일)보다 길다.
const occurrenceSearchDays = 400

// occurrenceStart는 회차 시작의 절대 시각이다. 종일 회차는 loc 시간대의 시작일 0시다.
func occurrenceStart(o domain.Occurrence, loc *time.Location) time.Time {
	if o.AllDay {
		return localtime.StartOfDay(o.StartDateAllDay, loc)
	}
	return o.StartAt
}

// defaultOccurrence는 회차를 지정하지 않고 반복 일정을 열 때 보이는 회차다(Q-217, Q-170).
// loc 시간대로 오늘 00:00 이후에 시작하는 첫 회차이고, 없으면 마지막 회차다. 종료일이 없는 반복은 항상 앞의 것이 있다.
func defaultOccurrence(s domain.Schedule, now time.Time, loc *time.Location) (domain.Occurrence, bool) {
	from := localtime.StartOfDay(localtime.ToLocal(now, loc).Date, loc)
	for _, o := range s.Occurrences(from, from.AddDate(0, 0, occurrenceSearchDays), loc) {
		if !occurrenceStart(o, loc).Before(from) {
			return o, true
		}
	}
	return lastOccurrence(s, loc)
}

// lastOccurrence는 종료일이 있는 반복 일정의 마지막 회차다. 파생 값(마지막 회차 종료)을 쓴다.
func lastOccurrence(s domain.Schedule, loc *time.Location) (domain.Occurrence, bool) {
	if s.Recurrence == nil || s.Recurrence.End.Type != domain.EndUntilDate {
		return domain.Occurrence{}, false
	}
	var from, to time.Time
	if s.Period.AllDay {
		from, to = localtime.PeriodRange(s.Derived.LastEndDate, s.Derived.LastEndDate, loc)
	} else {
		from, to = s.Derived.LastEndAt.Add(-time.Second), s.Derived.LastEndAt.Add(time.Second)
	}
	occs := s.Occurrences(from, to, loc)
	if len(occs) == 0 {
		return domain.Occurrence{}, false
	}
	return occs[len(occs)-1], true
}

// neighborOccurrences는 회차 o의 이전·다음 회차 시작 일자다. 없으면 nil이다.
func neighborOccurrences(s domain.Schedule, o domain.Occurrence, loc *time.Location) (prev, next *string) {
	at := occurrenceStart(o, loc)
	for _, x := range s.Occurrences(at.AddDate(0, 0, -occurrenceSearchDays), at, loc) {
		if x.StartDate.Before(o.StartDate) {
			prev = strPtr(x.StartDate.String())
		}
	}
	for _, x := range s.Occurrences(at, at.AddDate(0, 0, occurrenceSearchDays), loc) {
		if o.StartDate.Before(x.StartDate) {
			next = strPtr(x.StartDate.String())
			break
		}
	}
	return prev, next
}

// newScheduleView는 내 일정의 상세 응답 값을 만든다. 반복 일정이면 Q-217의 기본 회차를 보이고,
// occurrenceCompleted는 그 회차의 완료 기록 유무다(단일 일정은 CompletedAt을 본다).
func newScheduleView(s domain.Schedule, cat domain.Category, loc *time.Location, now time.Time, occurrenceCompleted bool) ScheduleView {
	var occ *domain.Occurrence
	if s.Recurrence != nil {
		if o, ok := defaultOccurrence(s, now, loc); ok {
			occ = &o
		}
	}
	return newScheduleViewAt(s, cat, loc, now, occ, occurrenceCompleted)
}

// newScheduleViewAt은 보고 있는 회차 occ로 내 일정의 상세 응답 값을 만든다(EP-43, EP-44).
// 반복 일정에서 occ가 nil이면 회차 정보 없이 일정 자체만 담는다. 단일 일정은 occ와 occurrenceCompleted를 쓰지 않는다.
func newScheduleViewAt(s domain.Schedule, cat domain.Category, loc *time.Location, now time.Time, occ *domain.Occurrence, occurrenceCompleted bool) ScheduleView {
	v := ScheduleView{
		ID:         s.ID,
		Title:      s.Title.String(),
		Access:     ScheduleAccessOwner,
		Category:   CategoryRef{ID: cat.ID, Name: cat.Name.String(), Initial: domain.CategoryInitial(cat.Name)},
		Period:     periodViewOf(s.Period, loc),
		Recurrence: recurrenceViewOf(s.Recurrence),
	}
	if !s.Memo.IsEmpty() {
		v.Memo = strPtr(s.Memo.String())
	}
	if s.Recurrence == nil {
		v.Completed = s.CompletedAt != nil
		v.ProgressStatus = string(domain.SingleProgress(s.Period, v.Completed, now, loc))
		return v
	}
	if occ == nil {
		return v
	}
	prev, next := neighborOccurrences(s, *occ, loc)
	v.Occurrence = &OccurrenceView{
		OccurrenceStartDate:         occ.StartDate.String(),
		Period:                      occurrencePeriodView(*occ, loc),
		PreviousOccurrenceStartDate: prev,
		NextOccurrenceStartDate:     next,
	}
	v.Completed = occurrenceCompleted
	v.ProgressStatus = string(domain.OccurrenceProgress(*occ, occurrenceCompleted, now, loc))
	return v
}
