package app

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// 일정 필드 오류(API 설계 7.2절). 카테고리 소유 위반은 저장소 제약(fk_schedules_category_owner)이 막는 경쟁에서도
// 같은 오류로 바뀐다(adapter/postgres constraints.go).
const (
	fieldCategoryID     = "categoryId"
	codeUnknownCategory = "UNKNOWN_CATEGORY"
)

// ScheduleTxRunner는 일정 유스케이스 1개를 트랜잭션 1개로 묶는 실행기다(DEP-05). 구현은 platform/db.TxManager다.
type ScheduleTxRunner interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// ScheduleInput은 일정 등록·수정 요청 값이다(API 설계 ScheduleInput). 시각은 소유자 시간대의 현지 값이다.
type ScheduleInput struct {
	Title string
	// Memo는 메모 없음(null)이면 빈 문자열이다.
	Memo string
	// CategoryID가 nil이면 '기본'이다(BR-11). 값이 있으면 내 카테고리여야 한다(BR-12).
	CategoryID *uuid.UUID
	Period     domain.PeriodInput
	// Recurrence가 nil이면 반복 없음이다.
	Recurrence *domain.RecurrenceInput
}

func (in ScheduleInput) toDomain(categoryID uuid.UUID) domain.ScheduleInput {
	return domain.ScheduleInput{
		Title: in.Title, Memo: in.Memo, CategoryID: categoryID, Period: in.Period, Recurrence: in.Recurrence,
	}
}

// SchedulesDeps는 ScheduleService의 의존이다. NewID가 nil이면 uuid.NewV7을 쓴다.
type SchedulesDeps struct {
	Tx        ScheduleTxRunner
	Schedules Schedules
	// Completions는 반복 일정의 완료 기록 저장소다(상세·수정, BE-27).
	Completions Completions
	Categories  Categories
	Owners      OwnerProfiles
	Clock       Clock
	NewID       func() uuid.UUID
	// ShareScopes는 보는 회원의 ACTIVE 공유 범위 포트다(목록 EP-40, BE-30). nil이면 NoShareScope다(M4 전).
	ShareScopes ShareScopeProvider
	// CursorKey는 목록 커서 서명 키다(Q-205). app.DeriveCursorKey(비밀 값)으로 만든다.
	// 비어 있으면 다음 쪽이 있는 목록 조회와 커서를 받은 조회가 서버 오류로 실패한다(서명하지 않은 커서를 내보내지 않는다).
	CursorKey []byte
}

// ScheduleService는 일정 유스케이스(UC-08~UC-12)다. 저장소 포트 Schedules와 이름이 겹쳐 서비스 쪽을 ScheduleService로 한다.
type ScheduleService struct{ d SchedulesDeps }

// NewSchedules는 일정 유스케이스를 만든다.
func NewSchedules(deps SchedulesDeps) *ScheduleService {
	if deps.NewID == nil {
		deps.NewID = uuid.NewV7
	}
	if deps.ShareScopes == nil {
		deps.ShareScopes = NoShareScope{}
	}
	return &ScheduleService{d: deps}
}

var errUnknownCategory error = domain.NewFieldError(fieldCategoryID, codeUnknownCategory, nil)

// ownerCategory는 입력의 카테고리를 정한다. nil이면 소유자의 '기본'이고(BR-11), 값이 있으면 내 카테고리다.
// 없거나 남의 것이면 구분하지 않고 unknown이 true다(BR-12, Q-94). lock이 true이면 FOR SHARE로 잠가
// 저장하는 동안 삭제를 막는다(카테고리 → 일정 순서, Q-186).
func (s *ScheduleService) ownerCategory(ctx context.Context, ownerID uuid.UUID, id *uuid.UUID, lock bool) (cat domain.Category, unknown bool, err error) {
	if id == nil {
		cat, err = s.d.Categories.DefaultByOwner(ctx, ownerID)
		if err != nil {
			return domain.Category{}, false, fmt.Errorf("get default category: %w", err)
		}
		return cat, false, nil
	}
	if lock {
		cats, err := s.d.Categories.LockShared(ctx, ownerID, []uuid.UUID{*id})
		if err != nil {
			return domain.Category{}, false, fmt.Errorf("lock category: %w", err)
		}
		if len(cats) == 0 {
			return domain.Category{}, true, nil
		}
		return cats[0], false, nil
	}
	cat, err = s.d.Categories.ByID(ctx, ownerID, *id)
	if errors.Is(err, ErrNotFound) {
		return domain.Category{}, true, nil
	}
	if err != nil {
		return domain.Category{}, false, fmt.Errorf("get category: %w", err)
	}
	return cat, false, nil
}

// ownerLocation은 소유자의 현재 시간대다. 입력 시각은 이 시간대로 해석한다(BR-04, BR-61).
func (s *ScheduleService) ownerLocation(ctx context.Context, ownerID uuid.UUID) (*time.Location, error) {
	loc, err := s.d.Owners.Location(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("owner location: %w", err)
	}
	return loc, nil
}

// RegisterSchedule은 일정을 등록한다(EP-41, UC-08). 한 트랜잭션에서 소유자 시간대 읽기 → 카테고리 확인(미지정이면 '기본') →
// 입력 검증과 BR-61 해석 → 파생 값 계산 → 저장 순으로 실행한다. 시각 반복은 입력 현지 일시와 입력 시간대를 함께 저장한다(Q-225).
// 응답은 반복이면 Q-217의 기본 회차를 담는다. 검증 실패는 모든 필드 오류를 한 번에 돌려준다(BR-21, BR-22, BR-28).
func (s *ScheduleService) RegisterSchedule(ctx context.Context, ownerID uuid.UUID, in ScheduleInput) (ScheduleView, error) {
	var out ScheduleView
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		loc, err := s.ownerLocation(ctx, ownerID)
		if err != nil {
			return err
		}
		cat, unknown, err := s.ownerCategory(ctx, ownerID, in.CategoryID, true)
		if err != nil {
			return err
		}
		v, verr := domain.ValidateScheduleInput(in.toDomain(cat.ID), loc, domain.ValidateOptions{})
		if unknown {
			verr = withUnknownCategory(verr)
		}
		if verr != nil {
			return verr
		}

		now := s.d.Clock.Now()
		sch := domain.NewSchedule(s.d.NewID(), ownerID, v, now)
		sch.Derived = domain.ComputeDerived(sch.Period, sch.Recurrence, loc, nil)
		created, err := s.d.Schedules.Create(ctx, sch)
		if err != nil {
			return fmt.Errorf("create schedule: %w", err)
		}
		out = newScheduleView(created, cat, loc, now, false)
		return nil
	})
	if err != nil {
		return ScheduleView{}, err
	}
	return out, nil
}

// ValidateRegistration은 등록 검증 전용이다(EP-42, Q-112, Q-206). 저장하지 않고 BR-61로 정한 기간(반복은 첫 회차),
// 없는 현지 시각이 바뀐 곳, 규칙 위반을 돌려준다. 위반이 있어도 오류가 아니라 결과의 Errors다.
func (s *ScheduleService) ValidateRegistration(ctx context.Context, ownerID uuid.UUID, in ScheduleInput) (ValidationResult, error) {
	var out ValidationResult
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		loc, err := s.ownerLocation(ctx, ownerID)
		if err != nil {
			return err
		}
		cat, unknown, err := s.ownerCategory(ctx, ownerID, in.CategoryID, false)
		if err != nil {
			return err
		}
		_, verr := domain.ValidateScheduleInput(in.toDomain(cat.ID), loc, domain.ValidateOptions{})
		if unknown {
			verr = withUnknownCategory(verr)
		}
		issues, err := fieldIssues(verr)
		if err != nil {
			return err
		}
		period, adjustments := resolveInputPeriod(in.Period, in.Recurrence != nil, loc)
		out = ValidationResult{
			Valid: len(issues) == 0, ResolvedPeriod: period, DstAdjustments: adjustments, Errors: issues,
		}
		return nil
	})
	if err != nil {
		return ValidationResult{}, err
	}
	return out, nil
}

// withUnknownCategory는 검증 오류(없을 수 있다)에 UNKNOWN_CATEGORY를 더한다. 다른 오류가 없으면 그 오류 자체다.
func withUnknownCategory(verr error) error {
	if verr == nil {
		return errUnknownCategory
	}
	return errors.Join(verr, errUnknownCategory)
}

// fieldProblem은 도메인 필드 오류가 만족하는 모양이다(domain.FieldError).
type fieldProblem interface {
	error
	Field() string
	Code() string
	Params() map[string]any
}

// fieldIssues는 errors.Join으로 묶인 필드 오류를 풀어 응답 값으로 바꾼다. 오류가 없으면 빈 슬라이스다.
// 필드 오류가 아닌 오류가 섞여 있으면 그 오류를 그대로 돌려준다(검증 전용 응답으로 숨기지 않는다).
func fieldIssues(err error) ([]FieldIssue, error) {
	issues := []FieldIssue{}
	var walk func(error) error
	walk = func(e error) error {
		if j, ok := e.(interface{ Unwrap() []error }); ok {
			for _, inner := range j.Unwrap() {
				if err := walk(inner); err != nil {
					return err
				}
			}
			return nil
		}
		var fp fieldProblem
		if !errors.As(e, &fp) {
			return e
		}
		issues = append(issues, FieldIssue{Field: fp.Field(), Code: fp.Code(), Params: fp.Params()})
		return nil
	}
	if err == nil {
		return issues, nil
	}
	if werr := walk(err); werr != nil {
		return nil, fmt.Errorf("validate schedule: %w", werr)
	}
	return issues, nil
}

// resolveInputPeriod는 입력 기간을 소유자 시간대로 BR-61에 따라 해석한다. 규칙 위반(시작 > 종료 등)이 있어도
// 날짜·시각 형식이 맞으면 해석한 값을 돌려준다. 계산할 수 없으면(형식 오류, 시각이 하나만) nil이다.
// 반복 일정은 시작이 밀린 폭만큼 종료도 밀어 해석한다(Q-111). domain.NewSchedulePeriod와 같은 해석이다.
func resolveInputPeriod(in domain.PeriodInput, recurring bool, loc *time.Location) (*PeriodView, []DstAdjustment) {
	adjustments := []DstAdjustment{}
	startDate, err1 := localtime.ParseDate(in.StartDate)
	endDate, err2 := localtime.ParseDate(in.EndDate)
	if err1 != nil || err2 != nil || (in.StartTime == "") != (in.EndTime == "") {
		return nil, adjustments
	}
	if in.StartTime == "" {
		v := allDayPeriodView(startDate, endDate)
		return &v, adjustments
	}
	sh, sm, err1 := localtime.ParseTimeOfDay(in.StartTime)
	eh, em, err2 := localtime.ParseTimeOfDay(in.EndTime)
	if err1 != nil || err2 != nil {
		return nil, adjustments
	}
	start := localtime.LocalDateTime{Date: startDate, Hour: sh, Minute: sm}
	end := localtime.LocalDateTime{Date: endDate, Hour: eh, Minute: em}

	sr := localtime.Resolve(start, loc)
	endWall := end
	if recurring {
		endWall = end.AddWall(sr.Shift)
	}
	er := localtime.Resolve(endWall, loc)

	if sr.Nonexistent {
		adjustments = append(adjustments, DstAdjustment{
			Field: domain.FieldPeriodStartTime, LocalDateTime: start.String(),
			Resolved: localtime.FormatOffset(sr.Instant, loc), Reason: DstReasonNonexistentLocalTime,
		})
	}
	switch {
	case recurring && sr.Shift > 0:
		adjustments = append(adjustments, DstAdjustment{
			Field: domain.FieldPeriodEndTime, LocalDateTime: end.String(),
			Resolved: localtime.FormatOffset(er.Instant, loc), Reason: DstReasonShiftedWithStart,
		})
	case er.Nonexistent:
		adjustments = append(adjustments, DstAdjustment{
			Field: domain.FieldPeriodEndTime, LocalDateTime: end.String(),
			Resolved: localtime.FormatOffset(er.Instant, loc), Reason: DstReasonNonexistentLocalTime,
		})
	}
	v := timedPeriodView(sr.Instant, er.Instant, loc)
	return &v, adjustments
}
