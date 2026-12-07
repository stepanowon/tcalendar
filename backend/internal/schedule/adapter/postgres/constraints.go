package postgres

import "tcalendar/backend/internal/schedule/domain"

// 업무 의미가 있는 제약 이름(데이터 모델 4.4절, 00002_schedule.sql).
const (
	constraintCategoryNameKey    = "uq_categories_owner_name_key"
	constraintScheduleCategoryFK = "fk_schedules_category_owner"
	fieldScheduleCategoryID      = "categoryId"
	codeScheduleUnknownCategory  = "UNKNOWN_CATEGORY"
)

// errUnknownCategory는 남의 카테고리·없는 카테고리로 일정을 저장하려 했다는 필드 오류다(API 설계 7.2절).
// 존재 여부를 구분하지 않는다(BR-12, Q-94).
var errUnknownCategory = domain.NewFieldError(fieldScheduleCategoryID, codeScheduleUnknownCategory, nil)

// ConstraintErrors는 일정 컨텍스트의 제약 이름 → 도메인 오류 표다(CODE-06, Q-239).
// 조립 루트가 platform/db의 ErrorMapper에 등록한다.
//
// 업무 규칙이 직접 막는 경쟁만 넣는다. uq_categories_owner_default는 넣지 않는다. 기본 카테고리는 이름이
// '기본'으로 고정(ck_categories_default_name)이라 중복 생성은 항상 uq_categories_owner_name_key가 먼저 보고되고,
// 그 인덱스는 이를 뒷받침할 뿐이다. 사용자 입력으로는 닿을 수 없어 닿으면 호출 코드의 결함이므로 매핑하지 않고
// db.ErrUnmappedConstraint(500)로 올린다. 마찬가지로 CHECK 제약과 fk_*는 호출 코드나 마이그레이션의 결함이다.
func ConstraintErrors() map[string]error {
	return map[string]error{
		// 같은 이름(영문 대소문자 무시, '기본' 포함)의 동시 추가·수정 중 늦은 쪽이 걸린다(BR-14, NFR-14).
		constraintCategoryNameKey: domain.ErrCategoryNameDuplicate,
		// 일정 등록·수정의 categoryId가 내 카테고리가 아니다(BR-12, BR-20, Q-94). 422 VALIDATION_FAILED의 필드 오류다.
		// 같은 제약이 카테고리 삭제 때 일정 이동을 빠뜨린 결함(BR-15)도 잡지만 그 경로는 삭제 전에 일정을 옮겨
		// 정상 흐름에서 닿지 않는다. 일정 쓰기 쿼리(CreateSchedule, UpdateSchedule)가 이 제약을 거는 유일한 경로다.
		constraintScheduleCategoryFK: errUnknownCategory,
	}
}
