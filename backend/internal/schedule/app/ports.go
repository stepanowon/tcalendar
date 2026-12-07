package app

import (
	"context"
	"errors"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// 저장소 포트의 공통 규칙(DEP-02, DEP-05).
//   - 모든 메서드는 ctx의 트랜잭션에서 실행한다. 트랜잭션은 유스케이스(app 서비스)가 시작한다.
//   - 업무 시각은 인자로 받는다(Q-185). 저장소는 시계를 읽지 않는다.
//   - 모든 조회·변경은 소유자 ID 조건을 가진다. 남의 행은 없는 행과 같이 ErrNotFound다(BR-12, NFR-26).
//   - 제약 위반은 감싼 pgx 오류로 올라가며, 트랜잭션 경계(db.TxManager.InTx)가 등록된 표로 도메인 오류로 바꾼다(CODE-06).
var (
	// ErrNotFound는 조회·잠금·변경 대상이 없거나 남의 것이라는 뜻이다. 호출자가 CATEGORY_NOT_FOUND 등으로 바꾼다.
	ErrNotFound = errors.New("schedule: not found")
)

// Clock은 업무 시각 공급자다. platform/clock.Clock이 만족한다(DEP-02: app은 platform을 가져오지 않는다).
type Clock interface {
	Now() time.Time
}

// CategorySummary는 목록용 카테고리와 소속 일정 수다(EP-30).
type CategorySummary struct {
	domain.Category
	ScheduleCount int
}

// Categories는 카테고리 저장소 포트다.
type Categories interface {
	// CreateDefault는 회원의 '기본' 카테고리를 만든다(UC-21, BR-10, Q-100). 이미 있으면 같은 이름 중복으로 실패한다.
	CreateDefault(ctx context.Context, id, ownerID uuid.UUID, now time.Time) (domain.Category, error)
	// Create는 기본이 아닌 카테고리를 만든다(UC-05). c.ID, c.OwnerID, c.Name, c.CreatedAt을 쓴다.
	// 같은 이름(대소문자 무시, '기본' 포함)은 CATEGORY_NAME_DUPLICATE가 된다(BR-14).
	Create(ctx context.Context, c domain.Category) (domain.Category, error)
	// ByID는 소유자 범위로 카테고리를 읽는다. 없거나 남의 것이면 ErrNotFound.
	ByID(ctx context.Context, ownerID, id uuid.UUID) (domain.Category, error)
	// DefaultByOwner는 소유자의 '기본' 카테고리를 읽는다. 없으면 ErrNotFound.
	DefaultByOwner(ctx context.Context, ownerID uuid.UUID) (domain.Category, error)
	// ListByOwner는 소유자의 카테고리와 소속 일정 수를 '기본' 먼저, 나머지는 만든 순서로 돌려준다(EP-30).
	ListByOwner(ctx context.Context, ownerID uuid.UUID) ([]CategorySummary, error)
	// CountSchedules는 카테고리 소속 일정 수다(삭제 영향, EP-33).
	CountSchedules(ctx context.Context, ownerID, id uuid.UUID) (int, error)

	// LockForUpdate는 대상 카테고리에 FOR UPDATE를 걸고 읽는다(삭제·수정). 없거나 남의 것이면 ErrNotFound.
	LockForUpdate(ctx context.Context, ownerID, id uuid.UUID) (domain.Category, error)
	// LockShared는 고른 카테고리에 FOR SHARE를 id 오름차순으로 건다(공유 승인, UC-16). 중복 ID는 한 번만 센다.
	// 요청한 고유 ID보다 적게 돌려주면 없거나 남의 것이 섞인 것이다. 호출자가 판단한다.
	LockShared(ctx context.Context, ownerID uuid.UUID, ids []uuid.UUID) ([]domain.Category, error)
	// LockManyForUpdate는 고른 카테고리에 FOR UPDATE를 id 오름차순으로 건다.
	LockManyForUpdate(ctx context.Context, ownerID uuid.UUID, ids []uuid.UUID) ([]domain.Category, error)
	// LockAllForUpdate는 소유자의 모든 카테고리에 FOR UPDATE를 id 오름차순으로 건다(탈퇴).
	LockAllForUpdate(ctx context.Context, ownerID uuid.UUID) ([]domain.Category, error)

	// Rename은 c.Name과 c.UpdatedAt을 저장한다(UC-06). 기본 카테고리·없는·남의 것은 ErrNotFound다
	// (기본 보호는 domain.Category.Rename이 먼저 막는다). 중복은 CATEGORY_NAME_DUPLICATE다.
	Rename(ctx context.Context, c domain.Category) error
	// MoveSchedulesToDefault는 소속 일정을 소유자의 기본 카테고리로 옮기고 옮긴 건수를 돌려준다(UC-07, BR-15).
	// 대상 카테고리를 LockForUpdate한 뒤 부른다(카테고리 → 일정 잠금 순서, Q-186).
	MoveSchedulesToDefault(ctx context.Context, ownerID, id uuid.UUID, now time.Time) (int64, error)
	// Delete는 기본이 아닌 카테고리를 지운다(UC-07). 기본·없는·남의 것은 ErrNotFound다.
	Delete(ctx context.Context, ownerID, id uuid.UUID) error
	// DeleteByOwner는 소유자의 모든 카테고리(기본 포함)를 지운다(탈퇴, BR-07). 일정을 먼저 지운 뒤 부른다.
	DeleteByOwner(ctx context.Context, ownerID uuid.UUID) (int64, error)
}

// ScheduleSort는 일정 목록 정렬이다(EP-40, Q-173).
type ScheduleSort string

// 일정 목록 정렬 값. 앞 두 키 뒤에는 항상 id 오름차순이다.
const (
	// SortStartAsc는 시작 오름차순, 종료 오름차순(종료 없음 맨 뒤)이다. 기본값이다.
	SortStartAsc ScheduleSort = "startAsc"
	// SortStartDesc는 시작 내림차순, 종료 오름차순이다.
	SortStartDesc ScheduleSort = "startDesc"
	// SortEndAsc는 종료 오름차순(종료 없음 맨 뒤), 시작 오름차순이다.
	SortEndAsc ScheduleSort = "endAsc"
)

// ScheduleListLimit는 목록 한 쪽의 건수다. 저장소는 다음 쪽 유무를 알 수 있게 1건을 더 읽는다(100건 + 1).
const ScheduleListLimit = 100

// ScheduleCursor는 앞 쪽 마지막 행의 정렬 키다(키셋 페이지 나눔, 데이터 모델 8.2절).
// End가 nil이면 종료 없음(무기한 반복)이다.
type ScheduleCursor struct {
	Start time.Time
	End   *time.Time
	ID    uuid.UUID
}

// Period는 보는 회원 시간대로 해석한 조회 기간이다. 절대 구간은 [Start, End), 날짜 구간은 [StartDate, EndDate]다(데이터 모델 8.1절).
type Period struct {
	Start, End         time.Time
	StartDate, EndDate localtime.Date
}

// ScheduleListQuery는 일정 목록 조회 조건이다(EP-40). 권한 범위는 CategoryIDs다(내 카테고리 + 공유받은 범위, BR-20, BR-41).
type ScheduleListQuery struct {
	// CategoryIDs는 보이는 카테고리 집합이다. 비면 결과도 비어 있다.
	CategoryIDs []uuid.UUID
	Sort        ScheduleSort
	// Period가 nil이면 기간 조건이 없다.
	Period *Period
	// Statuses가 비어 있으면 진행 상태 조건이 없다(NOT_STARTED, IN_PROGRESS, COMPLETED, OVERDUE).
	Statuses []string
	// Cursor가 nil이면 첫 쪽이다.
	Cursor *ScheduleCursor
	// TimeZone은 보는 회원 시간대 이름이다(종일 일정 정렬 키 변환, Q-187).
	TimeZone string
	// Now와 Today는 진행 상태 판정 기준이다(Today는 보는 회원 시간대의 오늘).
	Now   time.Time
	Today localtime.Date
}

// ScheduleListItem은 목록 한 행이다. 정렬 키와 진행 상태는 저장소(SQL)가 계산한 값이다.
type ScheduleListItem struct {
	Schedule domain.Schedule
	// SortStart와 SortEnd는 다음 쪽 커서가 되는 정렬 키다. SortEnd가 nil이면 종료 없음이다.
	SortStart time.Time
	SortEnd   *time.Time
	// ProgressStatus는 NOT_STARTED, IN_PROGRESS, COMPLETED, OVERDUE 중 하나다(BR-25, BR-26).
	ProgressStatus string
}

// CalendarQuery는 캘린더 후보 일정 조회 조건이다(EP-50). 회차 펼침은 호출자가 한다.
type CalendarQuery struct {
	CategoryIDs []uuid.UUID
	Period      Period
}

// CategoryOption은 필터 선택지용 카테고리 요약이다(EP-51).
type CategoryOption struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	Name      string
	IsDefault bool
}

// Schedules는 일정 저장소 포트다. 공통 규칙은 이 파일 위쪽 설명을 따른다.
// 잠금 순서는 카테고리 → 일정 → 완료 기록이고 여러 행은 id 오름차순이다(Q-186).
type Schedules interface {
	// Create는 s를 저장한다. s.CreatedAt을 등록·수정 시각으로 쓴다. 남의 카테고리·없는 카테고리는
	// fk_schedules_category_owner 위반이며 트랜잭션 경계가 UNKNOWN_CATEGORY 필드 오류로 바꾼다(BR-12, Q-94).
	Create(ctx context.Context, s domain.Schedule) (domain.Schedule, error)
	// ByID는 소유자 범위로 일정을 읽는다. 없거나 남의 것이면 ErrNotFound.
	ByID(ctx context.Context, ownerID, id uuid.UUID) (domain.Schedule, error)
	// SharedByID는 공유받은 일정을 읽는다. 일정의 카테고리가 categoryIDs(보는 회원의 ACTIVE 공유 범위)에 있을 때만 돌려주고
	// 범위 밖이거나 없으면 ErrNotFound다(BR-40, BR-41, Q-94). 읽기 전용이며 잠그지 않는다.
	SharedByID(ctx context.Context, categoryIDs []uuid.UUID, id uuid.UUID) (domain.Schedule, error)
	// LockForUpdate는 일정 행에 FOR UPDATE를 걸고 읽는다(수정, 완료 표시·해제). 없거나 남의 것이면 ErrNotFound.
	LockForUpdate(ctx context.Context, ownerID, id uuid.UUID) (domain.Schedule, error)
	// Update는 일정 전체를 저장한다(s.UpdatedAt이 갱신 시각). LockForUpdate 뒤에 부른다. 없거나 남의 것이면 ErrNotFound.
	// 반복 → 단일 전환은 완료 기록을 먼저 지워야 한다(BR-60). 남의 카테고리는 Create와 같이 UNKNOWN_CATEGORY다.
	Update(ctx context.Context, s domain.Schedule) (domain.Schedule, error)
	// Delete는 일정을 지운다. 완료 기록은 연쇄 삭제다(UC-12). 없거나 남의 것이면 ErrNotFound.
	Delete(ctx context.Context, ownerID, id uuid.UUID) error
	// MovePeriod는 단일 일정의 기간만 바꾼다(드래그 이동, UC-10). 일정 종류(종일 여부)는 period가 현재와 같아야 한다.
	// 없거나 남의 것·반복 일정·종류 불일치면 ErrNotFound이므로 호출자가 먼저 읽어 구분한다.
	MovePeriod(ctx context.Context, ownerID, id uuid.UUID, period domain.SchedulePeriod, now time.Time) error
	// SetCompletedAt은 단일 일정의 완료 시각을 저장한다(nil이면 해제, UC-11). 반복 일정·없는·남의 것은 ErrNotFound다.
	SetCompletedAt(ctx context.Context, ownerID, id uuid.UUID, completedAt *time.Time, now time.Time) error
	// SetMatchedCompletionCount는 반복 일정의 일치 완료 기록 수를 저장한다(완료 표시·해제 뒤 재계산 값).
	SetMatchedCompletionCount(ctx context.Context, ownerID, id uuid.UUID, count int, now time.Time) error
	// LockOwnerTimedRecurring은 소유자의 시각 반복 일정을 id 오름차순으로 잠그고 읽는다(시간대 변경, UC-03).
	// 회원 행을 잠근 뒤에 부른다.
	LockOwnerTimedRecurring(ctx context.Context, ownerID uuid.UUID) ([]domain.Schedule, error)
	// UpdateBaseTimeZone은 시각 반복 일정의 계산 시간대와 파생 값(d)만 바꾼다. 입력 값·완료 기록은 그대로다(BR-06, Q-189).
	// 단일·종일 일정이거나 없는·남의 것이면 ErrNotFound다.
	UpdateBaseTimeZone(ctx context.Context, ownerID, id uuid.UUID, d domain.SeriesDerived, now time.Time) error

	// List는 일정 목록 한 쪽을 읽는다. 최대 ScheduleListLimit+1건이다(EP-40).
	List(ctx context.Context, q ScheduleListQuery) ([]ScheduleListItem, error)
	// CalendarCandidates는 기간과 겹칠 수 있는 후보 일정을 정렬 없이 읽는다(EP-50). 반복 일정은 넓게 거른 후보다.
	CalendarCandidates(ctx context.Context, q CalendarQuery) ([]domain.Schedule, error)

	// OwnerCategoryOptions는 소유자의 카테고리 선택지다('기본' 먼저, 만든 순서, EP-51).
	OwnerCategoryOptions(ctx context.Context, ownerID uuid.UUID) ([]CategoryOption, error)
	// CategoryOptionsByIDs는 공유받은 카테고리 선택지다. 없는 ID는 빠진다. 소유자·'기본'·만든 순서다.
	CategoryOptionsByIDs(ctx context.Context, ids []uuid.UUID) ([]CategoryOption, error)
}

// Completion은 반복 일정의 회차 완료 기록이다(BR-24). OccurrenceDate는 회차 시작 일자(소유자 현지)다.
type Completion struct {
	ScheduleID     uuid.UUID
	OccurrenceDate localtime.Date
	CompletedAt    time.Time
}

// CalendarCompletionQuery는 캘린더 후보 반복 일정의 완료 기록 조회 조건이다(EP-50).
type CalendarCompletionQuery struct {
	ScheduleIDs []uuid.UUID
	// CategoryIDs는 권한 범위다(Schedules 후보 조회와 같은 집합).
	CategoryIDs []uuid.UUID
	// Period의 날짜 구간 앞뒤 하루를 읽는다(소유자 현지와 보는 회원 날짜의 차).
	Period Period
}

// Completions는 반복 일정 회차 완료 기록 저장소 포트다. 단일 일정의 완료는 Schedules.SetCompletedAt이다.
// 변경은 일정 행을 LockForUpdate한 뒤 부른다(데이터 모델 9.2절).
type Completions interface {
	// ListBySchedule은 일정의 완료 기록을 회차 시작 일자 순으로 돌려준다. 남의 일정이면 빈 결과다.
	ListBySchedule(ctx context.Context, ownerID, scheduleID uuid.UUID) ([]Completion, error)
	// ListByOwnerTimedRecurring은 소유자의 시각 반복 일정 전체의 완료 기록이다(시간대 변경, 일정·일자 순).
	ListByOwnerTimedRecurring(ctx context.Context, ownerID uuid.UUID) ([]Completion, error)
	// ListForCalendar는 후보 반복 일정의 완료 기록이다(일정·일자 순).
	ListForCalendar(ctx context.Context, q CalendarCompletionQuery) ([]Completion, error)
	// Set은 회차를 완료로 표시한다. 새로 만들었으면 true, 이미 완료이거나 반복 일정이 아니거나 남의 일정이면 false다.
	Set(ctx context.Context, ownerID, scheduleID uuid.UUID, date localtime.Date, now time.Time) (bool, error)
	// Clear는 회차 완료를 해제한다. 지웠으면 true, 이미 해제이거나 남의 일정이면 false다.
	Clear(ctx context.Context, ownerID, scheduleID uuid.UUID, date localtime.Date) (bool, error)
	// DeleteDates는 지정한 회차 시작 일자의 기록을 지우고 건수를 돌려준다(수정, BR-60). 호출자가 계산한 수와 비교한다(Q-139).
	DeleteDates(ctx context.Context, ownerID, scheduleID uuid.UUID, dates []localtime.Date) (int64, error)
	// DeleteAll은 일정의 완료 기록 전체를 지운다(반복 → 단일 전환, BR-60).
	DeleteAll(ctx context.Context, ownerID, scheduleID uuid.UUID) (int64, error)
}

// ErrMemberNotFound는 회원이 없거나 활성이 아님을 뜻한다(OwnerProfiles). 사유를 구분하지 않는다(BR-04).
var ErrMemberNotFound = errors.New("schedule: member not found")

// MemberName은 다른 회원에게 보이는 이름이다. 탈퇴 회원은 Withdrawn이 true이고 DisplayName이 비어 있다(BR-07).
type MemberName struct {
	DisplayName string
	Withdrawn   bool
}

// OwnerProfiles는 회원 컨텍스트에서 읽는 소유자 정보 포트다(아키텍처 5.3·5.4절). 구현은 adapter/member다(DEP-03).
// 호출자의 트랜잭션 안에서 실행된다.
type OwnerProfiles interface {
	// TimeZone은 회원의 IANA 시간대 이름이다(BR-04). 회원이 없으면 ErrMemberNotFound다.
	TimeZone(ctx context.Context, memberID uuid.UUID) (string, error)
	// Location은 TimeZone을 읽은 *time.Location이다. 이름을 읽지 못하면 UTC다(Q-136).
	Location(ctx context.Context, memberID uuid.UUID) (*time.Location, error)
	// DisplayNames는 여러 회원의 표시 이름을 한 번에 돌려준다. 없는 ID는 결과에 없다.
	DisplayNames(ctx context.Context, memberIDs []uuid.UUID) (map[uuid.UUID]MemberName, error)
}

// ShareScopeProvider는 보는 회원의 ACTIVE 공유 범위를 주는 포트다(BR-40, BR-41, 아키텍처 5.3절).
// 일정 컨텍스트가 정의하고 공유 컨텍스트의 어댑터가 구현한다(DEP-03 역방향). 경계 타입은 schedule/api다.
// 철회가 다음 조회부터 반영되도록 요청마다 호출한다(Q-90). M4 전에는 NoShareScope를 쓴다.
type ShareScopeProvider interface {
	// ActiveScopes는 viewerID가 받은 ACTIVE 공유 범위를 공유자별로 돌려준다(공유자 ID 오름차순). 없으면 빈 결과다.
	ActiveScopes(ctx context.Context, viewerID uuid.UUID) ([]api.SharedScope, error)
}

// OwnerSchedules는 회원 탈퇴가 쓰는 일정 삭제 포트다. 일정 저장 포트는 이후 Task에서 확장한다.
type OwnerSchedules interface {
	// DeleteByOwner는 소유자의 일정 전체를 지우고 건수를 돌려준다(반복 완료 기록은 연쇄 삭제, BR-07).
	DeleteByOwner(ctx context.Context, ownerID uuid.UUID) (int64, error)
}
