-- 일정 컨텍스트 쿼리(DB-06~DB-08). 소유 테이블 3개만 참조한다(DEP-04, 데이터 모델 2.1절):
-- categories, schedules, schedule_completions.
-- 모든 쿼리는 소유자 ID 조건을 가진다. 남의 행은 0행이 된다(BR-20, NFR-26, 데이터 모델 4.5절).
-- 업무 시각은 애플리케이션 시계 값 sqlc.arg(now)로 받는다. DB 시계 함수를 쓰지 않는다(Q-185).
-- 여러 행 잠금은 id 오름차순이며, 카테고리 → 일정 → 완료 기록 순으로 잠근다(Q-186, 데이터 모델 9.1절).

-- =====================================================================
-- 카테고리(DB-06)
-- =====================================================================

-- ---------------------------------------------------------------------
-- categories: 조회
-- ---------------------------------------------------------------------

-- name: ListCategoriesByOwner :many
-- UC-05~UC-07, FR-10, AC-12, EP-30: 내 카테고리 목록과 소속 일정 수. '기본'이 맨 앞, 나머지는 만든 순서(created_at, 같으면 UUIDv7 id).
-- 일정 수는 ix_schedules_category_start(category_id 앞 열)로 센다(데이터 모델 8.5절).
SELECT c.id, c.owner_id, c.name, c.name_key, c.is_default, c.created_at, c.updated_at,
       count(s.id) AS schedule_count
FROM categories c
LEFT JOIN schedules s
       ON s.category_id = c.id
      AND s.owner_id = c.owner_id
WHERE c.owner_id = sqlc.arg(owner_id)
GROUP BY c.id
ORDER BY c.is_default DESC, c.created_at ASC, c.id ASC;

-- name: GetCategory :one
-- UC-06, UC-07, EP-32·EP-33: 소유자 조건 단건 조회. 남의 것·없는 것은 0행(CATEGORY_NOT_FOUND, BR-12).
SELECT * FROM categories
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id);

-- name: GetDefaultCategory :one
-- BR-10, BR-11, Q-100: 소유자의 기본 카테고리(uq_categories_owner_default로 최대 1개).
SELECT * FROM categories
WHERE owner_id = sqlc.arg(owner_id)
  AND is_default;

-- name: CountSchedulesInCategory :one
-- UC-07, BR-15, EP-33(movedScheduleCount), EP-31·EP-32(scheduleCount): 카테고리 소속 일정 수(삭제 영향).
-- ix_schedules_category_start를 쓴다.
SELECT count(*) AS schedule_count
FROM schedules
WHERE owner_id = sqlc.arg(owner_id)
  AND category_id = sqlc.arg(category_id);

-- ---------------------------------------------------------------------
-- categories: 잠금(Q-186, 데이터 모델 9.1절·9.2절)
-- ---------------------------------------------------------------------

-- name: LockCategoryForUpdate :one
-- UC-07, 데이터 모델 9.2절(카테고리 삭제): 대상 카테고리 FOR UPDATE. 기본 여부는 반환 행의 is_default로 확인(BR-10).
SELECT * FROM categories
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
FOR UPDATE;

-- name: LockCategoriesForShare :many
-- UC-16, BR-41, 데이터 모델 9.2절(승인): 고른 카테고리 FOR SHARE, id 오름차순(Q-186).
-- 반환 행 수가 요청한 고유 ID 수보다 적으면 남의 것이거나 없는 카테고리가 섞인 것이다.
SELECT * FROM categories
WHERE owner_id = sqlc.arg(owner_id)
  AND id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id ASC
FOR SHARE;

-- name: LockCategoriesForUpdate :many
-- Q-186: 소유자의 여러 카테고리 FOR UPDATE, id 오름차순. 여러 카테고리를 바꾸는 유스케이스용.
SELECT * FROM categories
WHERE owner_id = sqlc.arg(owner_id)
  AND id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id ASC
FOR UPDATE;

-- name: LockOwnerCategoriesForUpdate :many
-- UC-04, BR-07, 데이터 모델 9.2절(탈퇴): 자기 카테고리 전체(기본 포함) FOR UPDATE, id 오름차순(Q-186).
SELECT * FROM categories
WHERE owner_id = sqlc.arg(owner_id)
ORDER BY id ASC
FOR UPDATE;

-- ---------------------------------------------------------------------
-- categories: 생성·변경
-- ---------------------------------------------------------------------

-- name: CreateDefaultCategory :one
-- UC-21, BR-10, Q-100, 데이터 모델 9.2절(가입 인증): 활성화와 같은 트랜잭션에서 '기본' 카테고리 생성.
-- 중복 생성은 23505로 거부된다. 이름이 '기본'으로 고정(ck_categories_default_name)되어 실제로는 uq_categories_owner_name_key가 먼저 보고되고, uq_categories_owner_default는 이를 뒷받침한다.
INSERT INTO categories (
    id, owner_id, name, is_default, created_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(owner_id), '기본', true, sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz
)
RETURNING *;

-- name: CreateCategory :one
-- UC-05, FR-11, BR-13, BR-14, AC-13, AC-14, EP-31: 카테고리 추가(기본 아님). 이름은 앞뒤 공백을 제거해 넘긴다(Q-85).
-- 길이는 ck_categories_name_length(BR-13), 대소문자 무시 중복('기본' 포함)은 uq_categories_owner_name_key 위반(BR-14, Q-39, Q-181).
INSERT INTO categories (
    id, owner_id, name, is_default, created_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(name)::text, false, sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz
)
RETURNING *;

-- name: RenameCategory :execrows
-- UC-06, FR-12, BR-10, BR-13, BR-14, AC-15, EP-32, 데이터 모델 4.5절: 기본 아닌 카테고리 이름 변경.
-- is_default = false 조건으로 기본 카테고리는 0행(DEFAULT_CATEGORY_PROTECTED 또는 CATEGORY_NOT_FOUND는 앱이 구분).
-- 중복은 uq_categories_owner_name_key 위반. 자기 자신과만 같은 이름(대소문자만 변경)은 허용된다(Q-85).
UPDATE categories
SET name = sqlc.arg(name)::text,
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
  AND is_default = false;

-- name: MoveSchedulesToDefaultCategory :execrows
-- UC-07, BR-15, AC-16, 데이터 모델 9.2절(카테고리 삭제): 소속 일정을 같은 소유자의 기본 카테고리로 이동.
-- 대상 카테고리를 FOR UPDATE로 잠근 뒤 실행한다(카테고리 → 일정 잠금 순서, Q-186). ix_schedules_category_start를 쓴다.
-- 기본 카테고리가 없으면 category_id가 NULL이 되어 NOT NULL 위반으로 실패한다(BR-10 위반을 드러냄).
UPDATE schedules
SET category_id = (
        SELECT d.id FROM categories d
        WHERE d.owner_id = sqlc.arg(owner_id)
          AND d.is_default
    ),
    updated_at = sqlc.arg(now)::timestamptz
WHERE owner_id = sqlc.arg(owner_id)
  AND category_id = sqlc.arg(category_id);

-- name: DeleteNonDefaultCategory :execrows
-- UC-07, FR-13, BR-10, BR-15, BR-16, AC-16, EP-34, 데이터 모델 4.5절: 기본 아닌 카테고리 삭제(is_default = false 조건).
-- 일정 이동과 공유 범위 처리가 끝난 뒤 실행한다. 남은 참조가 있으면 fk_schedules_category_owner 또는
-- share_scope_categories 외래 키(NO ACTION) 위반으로 실패한다(Q-186).
DELETE FROM categories
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
  AND is_default = false;

-- ---------------------------------------------------------------------
-- 탈퇴(UC-04, BR-07, Q-183, 데이터 모델 6.4절·9.2절): 일정 → 카테고리 순으로 삭제
-- ---------------------------------------------------------------------

-- name: DeleteOwnerSchedules :execrows
-- UC-04, BR-07, 데이터 모델 6.4절: 탈퇴 회원의 일정 전체 삭제(최대 5,000건). 반복 완료 기록은
-- fk_schedule_completions_schedule ON DELETE CASCADE로 함께 지워진다. ix_schedules_owner를 쓴다.
DELETE FROM schedules
WHERE owner_id = sqlc.arg(owner_id);

-- name: DeleteOwnerCategories :execrows
-- UC-04, BR-07, BR-10, 데이터 모델 4.5절·6.4절: 탈퇴 회원의 카테고리 전체(기본 포함) 삭제. 기본 카테고리를 지우는 유일한 쿼리다.
-- DeleteOwnerSchedules와 공유 범위 행 삭제(공유 컨텍스트) 뒤에 실행한다(외래 키 NO ACTION, Q-186).
DELETE FROM categories
WHERE owner_id = sqlc.arg(owner_id);

-- =====================================================================
-- 일정 저장·완료(DB-07)
-- 데이터 모델 3.8~3.9절, 5.3~5.6절, 9.2절(일정 등록·수정, 완료 표시·해제, 드래그 이동, 시간대 변경).
-- 반복 규칙·입력 기준 일시·파생 값은 백엔드 localtime이 계산해 넘긴다(ADR-06, Q-182, Q-189). SQL은 저장만 한다.
-- 완료 기록(schedule_completions)에는 소유자 컬럼이 없으므로 schedules와 조인하거나 EXISTS로 소유자를 확인한다.
-- =====================================================================

-- ---------------------------------------------------------------------
-- schedules: 조회·잠금
-- ---------------------------------------------------------------------

-- name: GetSchedule :one
-- UC-09~UC-12, BR-20, NFR-26, Q-94: 소유자 조건 단건 조회. 남의 것·없는 것은 0행(SCHEDULE_NOT_FOUND, 존재 비노출).
SELECT * FROM schedules
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id);

-- name: GetSharedSchedule :one
-- UC-13, FR-22, BR-40, BR-41, Q-90, Q-94: 공유받은 일정 단건 조회. 일정의 카테고리가 백엔드가 넘긴 ACTIVE 공유 범위 안일 때만 1행이다.
-- 범위 밖·없는 일정은 0행(SCHEDULE_NOT_FOUND, 존재 비노출).
SELECT * FROM schedules
WHERE id = sqlc.arg(id)
  AND category_id = ANY(sqlc.arg(category_ids)::uuid[]);

-- name: LockScheduleForUpdate :one
-- UC-09, UC-11, BR-24, BR-60, Q-139, 데이터 모델 9.2절(일정 수정, 완료 표시·해제): 일정 행 FOR UPDATE.
-- 완료 표시와 수정이 이 잠금으로 직렬화되어 확인하지 않은 완료 기록이 지워지지 않는다. 남의 일정은 0행.
SELECT * FROM schedules
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
FOR UPDATE;

-- name: LockOwnerTimedRecurringSchedulesForUpdate :many
-- UC-03, BR-06, Q-138, Q-189, 데이터 모델 5.6절 (2)·9.2절(시간대 변경): 소유자의 시각 반복 일정 FOR UPDATE,
-- id 오름차순(Q-186), 최대 500건(BR-27 일정 수 상한 안). ix_schedules_owner를 쓴다. 회원 행 FOR UPDATE 뒤에 실행한다.
SELECT * FROM schedules
WHERE owner_id = sqlc.arg(owner_id)
  AND NOT is_all_day
  AND is_recurring
ORDER BY id ASC
FOR UPDATE;

-- ---------------------------------------------------------------------
-- schedules: 등록·수정·삭제
-- ---------------------------------------------------------------------

-- name: CreateSchedule :one
-- UC-08, FR-20, BR-11, BR-12, BR-20~BR-22, BR-27, BR-28, BR-61, Q-182, Q-189, 데이터 모델 3.8절·5.3절·5.4절: 일정 등록.
-- 입력 기준 일시(input_local_*, input_time_zone)와 base_time_zone은 시각 반복만 4개 함께 값(그때 입력값·소유자 현재 시간대),
-- 나머지는 NULL(ck_schedules_input_local_*). 파생 값은 백엔드가 계산(ck_schedules_series_*, occurrence_count, matched_completion_count).
-- 남의 카테고리는 fk_schedules_category_owner 위반(23503, BR-12). range_end_*는 생성 컬럼이다.
INSERT INTO schedules (
    id, owner_id, category_id, title, memo, is_all_day,
    start_at, end_at, start_date, end_date,
    recurrence_frequency, recurrence_weekdays, recurrence_until, is_recurring,
    input_local_start, input_local_end, input_time_zone, base_time_zone,
    series_last_end_at, series_last_end_date, occurrence_count, matched_completion_count,
    completed_at, created_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(category_id), sqlc.arg(title)::text, sqlc.narg(memo), sqlc.arg(is_all_day),
    sqlc.narg(start_at), sqlc.narg(end_at), sqlc.narg(start_date), sqlc.narg(end_date),
    sqlc.narg(recurrence_frequency), sqlc.narg(recurrence_weekdays), sqlc.narg(recurrence_until), sqlc.arg(is_recurring),
    sqlc.narg(input_local_start), sqlc.narg(input_local_end), sqlc.narg(input_time_zone), sqlc.narg(base_time_zone),
    sqlc.narg(series_last_end_at), sqlc.narg(series_last_end_date), sqlc.narg(occurrence_count), sqlc.narg(matched_completion_count),
    sqlc.narg(completed_at), sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz
)
RETURNING *;

-- name: UpdateSchedule :one
-- UC-09, FR-23, BR-20, BR-24, BR-28, BR-60, Q-139, Q-182, Q-189, 데이터 모델 5.3절·5.5절·9.2절(일정 수정): 일정 전체 갱신(소유자 조건).
-- LockScheduleForUpdate 뒤에 실행한다. 기간·반복 규칙을 바꾸는 저장이면 입력값을 그때 입력값·현재 시간대로 덮어쓰고,
-- 제목·메모·카테고리만 바꾸면 읽은 입력값을 그대로 넘긴다(Q-189). 반복 → 단일 전환은 완료 기록을 먼저 지워야 한다
-- (fk_schedule_completions_schedule ON UPDATE NO ACTION, BR-60). 단일 → 반복은 completed_at을 NULL로 넘긴다(ck_schedules_completed_single).
-- 남의 일정은 0행(BR-20, NFR-26, Q-94).
UPDATE schedules
SET category_id = sqlc.arg(category_id),
    title = sqlc.arg(title)::text,
    memo = sqlc.narg(memo),
    is_all_day = sqlc.arg(is_all_day),
    start_at = sqlc.narg(start_at),
    end_at = sqlc.narg(end_at),
    start_date = sqlc.narg(start_date),
    end_date = sqlc.narg(end_date),
    recurrence_frequency = sqlc.narg(recurrence_frequency),
    recurrence_weekdays = sqlc.narg(recurrence_weekdays),
    recurrence_until = sqlc.narg(recurrence_until),
    is_recurring = sqlc.arg(is_recurring),
    input_local_start = sqlc.narg(input_local_start),
    input_local_end = sqlc.narg(input_local_end),
    input_time_zone = sqlc.narg(input_time_zone),
    base_time_zone = sqlc.narg(base_time_zone),
    series_last_end_at = sqlc.narg(series_last_end_at),
    series_last_end_date = sqlc.narg(series_last_end_date),
    occurrence_count = sqlc.narg(occurrence_count),
    matched_completion_count = sqlc.narg(matched_completion_count),
    completed_at = sqlc.narg(completed_at),
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
RETURNING *;

-- name: DeleteSchedule :execrows
-- UC-12, FR-24, BR-20, NFR-26, Q-94: 일정 삭제(소유자 조건). 완료 기록은 ON DELETE CASCADE로 함께 지워진다. 남의 일정은 0행.
DELETE FROM schedules
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id);

-- name: MoveSchedulePeriod :execrows
-- UC-10, FR-25, BR-23, BR-61, Q-140, EP-47, 데이터 모델 5.6절·9.2절(드래그 이동): 단일 일정의 기간만 조건부 갱신.
-- 소유자, 단일 일정(is_recurring = false), 종류 유지(is_all_day 일치, ALL_DAY_CONVERSION_NOT_ALLOWED) 조건. 0행이면 없음·남의 것·반복·종류 불일치.
-- 시각 일정은 start_at/end_at, 종일 일정은 start_date/end_date만 값을 넘긴다(ck_schedules_period_shape).
UPDATE schedules
SET start_at = sqlc.narg(start_at),
    end_at = sqlc.narg(end_at),
    start_date = sqlc.narg(start_date),
    end_date = sqlc.narg(end_date),
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
  AND is_recurring = false
  AND is_all_day = sqlc.arg(is_all_day);

-- ---------------------------------------------------------------------
-- 완료 표시·해제(UC-11, BR-24, BR-60, 데이터 모델 5.5절·9.2절): 일정 행 FOR UPDATE 뒤 실행
-- ---------------------------------------------------------------------

-- name: SetScheduleCompletedAt :execrows
-- UC-11, FR-26, BR-24, Q-20: 단일 일정의 완료 표시(completed_at = now) 또는 해제(NULL). 소유자, 단일 일정 조건.
-- 반복 일정은 0행(ck_schedules_completed_single도 막는다).
UPDATE schedules
SET completed_at = sqlc.narg(completed_at),
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
  AND is_recurring = false;

-- name: InsertScheduleCompletion :execrows
-- UC-11, FR-26, BR-24, Q-32, 데이터 모델 9.2절: 반복 회차 완료 표시. 소유자의 반복 일정일 때만 삽입한다.
-- 같은 회차 동시 표시는 pk_schedule_completions와 ON CONFLICT DO NOTHING으로 1건만 남는다(0행 = 이미 완료 또는 대상 아님).
INSERT INTO schedule_completions (schedule_id, occurrence_date, is_recurring, completed_at)
SELECT s.id, sqlc.arg(occurrence_date)::date, true, sqlc.arg(now)::timestamptz
FROM schedules s
WHERE s.id = sqlc.arg(schedule_id)
  AND s.owner_id = sqlc.arg(owner_id)
  AND s.is_recurring
ON CONFLICT (schedule_id, occurrence_date) DO NOTHING;

-- name: DeleteScheduleCompletion :execrows
-- UC-11, FR-26, BR-24, Q-32: 반복 회차 완료 해제(행 삭제). 소유자 확인은 EXISTS. 0행 = 이미 해제 또는 남의 일정.
DELETE FROM schedule_completions c
WHERE c.schedule_id = sqlc.arg(schedule_id)
  AND c.occurrence_date = sqlc.arg(occurrence_date)::date
  AND EXISTS (
      SELECT 1 FROM schedules s
      WHERE s.id = c.schedule_id
        AND s.owner_id = sqlc.arg(owner_id)
  );

-- name: DeleteScheduleCompletionsByDates :execrows
-- UC-09, BR-60, Q-113, Q-139, 데이터 모델 5.5절·9.2절(일정 수정): 새 회차와 일치하지 않는 완료 기록 삭제.
-- 지울 회차 시작 일자는 백엔드가 계산하고 확인 값과 비교한 뒤 넘긴다. 반환 행 수가 계산한 수와 같아야 한다.
DELETE FROM schedule_completions c
WHERE c.schedule_id = sqlc.arg(schedule_id)
  AND c.occurrence_date = ANY(sqlc.arg(occurrence_dates)::date[])
  AND EXISTS (
      SELECT 1 FROM schedules s
      WHERE s.id = c.schedule_id
        AND s.owner_id = sqlc.arg(owner_id)
  );

-- name: DeleteAllScheduleCompletions :execrows
-- UC-09, BR-60, Q-139, 데이터 모델 5.5절: 일정의 완료 기록 전체 삭제(반복 → 단일 전환 전, 또는 모든 기록이 불일치할 때).
DELETE FROM schedule_completions c
WHERE c.schedule_id = sqlc.arg(schedule_id)
  AND EXISTS (
      SELECT 1 FROM schedules s
      WHERE s.id = c.schedule_id
        AND s.owner_id = sqlc.arg(owner_id)
  );

-- name: ListScheduleCompletions :many
-- UC-09, UC-11, BR-24, BR-60, Q-138, Q-139, 데이터 모델 5.4절: 일정의 완료 기록 전체(회차 시작 일자 순).
-- 수정 때 지울 기록 수 계산, 완료 표시·해제 뒤 matched_completion_count 재계산에 쓴다. pk_schedule_completions를 쓴다.
SELECT c.schedule_id, c.occurrence_date, c.completed_at
FROM schedule_completions c
JOIN schedules s ON s.id = c.schedule_id
WHERE c.schedule_id = sqlc.arg(schedule_id)
  AND s.owner_id = sqlc.arg(owner_id)
ORDER BY c.occurrence_date ASC;

-- name: ListOwnerTimedRecurringScheduleCompletions :many
-- UC-03, BR-06, Q-138, Q-189, 데이터 모델 5.6절 (4): 시간대 변경 때 소유자의 시각 반복 일정 완료 기록을 한 번에 읽는다
-- (새 회차 시작 일자 집합과 일치하는 수 계산). LockOwnerTimedRecurringSchedulesForUpdate 뒤에 실행한다. 완료 기록은 읽기만 한다.
SELECT c.schedule_id, c.occurrence_date, c.completed_at
FROM schedule_completions c
JOIN schedules s ON s.id = c.schedule_id
WHERE s.owner_id = sqlc.arg(owner_id)
  AND NOT s.is_all_day
  AND s.is_recurring
ORDER BY c.schedule_id ASC, c.occurrence_date ASC;

-- name: UpdateScheduleMatchedCompletionCount :execrows
-- UC-11, BR-24, BR-26, Q-138, 데이터 모델 5.4절·9.2절(완료 표시·해제): 반복 일정의 일치 완료 기록 수 갱신(백엔드 계산 값).
-- 소유자, 반복 일정 조건. ck_schedules_matched_completion_count(0 이상, occurrence_count 이하)가 범위를 지킨다.
UPDATE schedules
SET matched_completion_count = sqlc.arg(matched_completion_count)::integer,
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
  AND is_recurring;

-- ---------------------------------------------------------------------
-- 시간대 변경(UC-03, BR-06, Q-138, Q-189, 데이터 모델 5.6절·9.2절)
-- ---------------------------------------------------------------------

-- name: UpdateScheduleBaseTimeZone :execrows
-- UC-03, BR-06, Q-138, Q-182, Q-189, 데이터 모델 5.6절 (5): 시각 반복 일정의 계산 시간대와 파생 값만 갱신.
-- input_local_start, input_local_end, input_time_zone, start_at, end_at, 반복 규칙, 완료 기록은 바꾸지 않는다(Q-189, BR-06).
-- range_end_at은 생성 컬럼이라 series_last_end_at을 따라 바뀐다. 소유자, 시각 반복 조건이라 단일·종일 일정은 0행.
UPDATE schedules
SET base_time_zone = sqlc.arg(base_time_zone)::text,
    series_last_end_at = sqlc.narg(series_last_end_at),
    occurrence_count = sqlc.narg(occurrence_count),
    matched_completion_count = sqlc.arg(matched_completion_count)::integer,
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND owner_id = sqlc.arg(owner_id)
  AND NOT is_all_day
  AND is_recurring;

-- =====================================================================
-- 목록·캘린더 조회(DB-08)
-- 데이터 모델 8.1~8.3절·8.5~8.6절, API 설계 2.5절·2.6절, EP-40·EP-50·EP-51, BR-26, BR-27, BR-29, Q-173, Q-187.
-- 보이는 범위는 카테고리 ID 배열(category_ids)로 받는다: 내 카테고리 + 백엔드가 공유 컨텍스트에서 읽어 넘긴
-- ACTIVE 공유 범위 카테고리(DEP-04: 이 파일은 공유 테이블을 참조하지 않는다). 공유자(sharer)·카테고리(category)
-- 필터는 백엔드가 이 배열을 좁혀 적용한다(카테고리마다 소유자가 하나라 공유자 필터도 카테고리 집합으로 표현된다,
-- 선택지에 없는 값 제외는 Q-216). 소유자 조건 대신 이 배열이 권한 범위다.
-- 조회 기간·현재 시각·오늘 날짜는 백엔드가 보는 회원 시간대로 해석해 넘긴다(8.1절, ADR-06, PR-03):
--   period_start/period_end = [시작일 00:00, 종료일 다음 날 00:00) 절대 구간, period_start_date/period_end_date = [시작일, 종료일].
-- =====================================================================

-- ---------------------------------------------------------------------
-- 일정 목록(EP-40, FR-30~FR-35, 데이터 모델 8.2절): 정렬 3종마다 쿼리 1개, 키셋 커서, 101건(100건 + 다음 표시)
--   공통 CTE candidates: 범위·기간 조건, 정렬 키(sort_start, sort_end), 진행 상태(progress_status).
--   AT TIME ZONE은 종일 일정 정렬 키 변환에만 쓴다([결정] Q-187, PR-03 예외는 이 ListSchedules* 쿼리에만).
--   진행 상태·기간 판정은 백엔드 값(now, today, period_*)으로 한다.
--   반복 일정은 판정 구간(range_end_*)으로 넓게 거르므로, 기간 지정 시 백엔드가 겹치는 회차가 실제로 있는지 확인해
--   없으면 빼고 100건이 찰 때까지 커서로 이어 읽는다(8.2절 기간 조건).
--   정렬 키(API 설계 2.6절 표): 1·2차 = 시작·종료(반대쪽 오름차순), 3차 = id 오름차순(UUIDv7 = 등록 순).
--   종료 없음(무기한 반복, sort_end NULL)은 'infinity'로 비교해 종료 오름차순에서 맨 뒤다.
--   커서(cursor_*)는 앞 페이지 마지막 행의 sort_start, sort_end(NULL 그대로), id다. cursor_id가 NULL이면 첫 페이지.
--   인덱스: category_id = ANY(...)로 ix_schedules_category_start를 읽는다. 정렬 키가 보는 회원 시간대에 따른 식이라
--   인덱스 순서로 정렬을 대신하지 않고 상위 N 정렬(LIMIT 101)로 처리한다(8.2절·8.6절).
-- ---------------------------------------------------------------------

-- name: ListSchedulesStartAsc :many
-- UC-12, FR-30, Q-173, AC-91~AC-93, EP-40 sort=startAsc(기본): 시작 오름차순, 종료 오름차순(종료 없음 맨 뒤), id 오름차순.
WITH candidates AS (
    SELECT s.id, s.owner_id, s.category_id, s.title, s.memo, s.is_all_day,
           s.start_at, s.end_at, s.start_date, s.end_date,
           s.recurrence_frequency, s.recurrence_weekdays, s.recurrence_until, s.is_recurring,
           s.input_local_start, s.input_local_end, s.input_time_zone, s.base_time_zone,
           s.series_last_end_at, s.series_last_end_date, s.occurrence_count, s.matched_completion_count,
           s.range_end_at, s.range_end_date, s.completed_at, s.created_at, s.updated_at,
           -- 정렬 키(Q-173, Q-187). 종일 일정만 보는 회원 시간대의 시작일 00:00 / 종료일 다음 날 00:00으로 바꾼다.
           (CASE WHEN s.is_all_day THEN s.start_date::timestamp AT TIME ZONE sqlc.arg(time_zone)::text
                 ELSE s.start_at END)::timestamptz AS sort_start,
           -- NULL = 종료 없음(무기한 반복). 정렬·커서에서는 'infinity'로 맨 뒤에 둔다. ck_schedules_period_shape·
           -- ck_schedules_series_last_end_*로 range_end_at은 시각 일정만, range_end_date는 종일 일정만 값이 있어
           -- COALESCE가 종류별 값을 고른다(CASE를 쓰면 sqlc가 타입을 정하지 못해 interface{}가 된다).
           COALESCE(s.range_end_at,
                    ((s.range_end_date + 1)::timestamp AT TIME ZONE sqlc.arg(time_zone)::text)::timestamptz) AS sort_end,
           -- 진행 상태(BR-25, 반복은 전체 판정 BR-26, 데이터 모델 5.4절). 기준 시각은 백엔드 값($now, $today).
           (CASE
              WHEN s.completed_at IS NOT NULL THEN 'COMPLETED'
              WHEN CASE WHEN s.is_all_day THEN sqlc.arg(today)::date < s.start_date
                        ELSE sqlc.arg(now)::timestamptz < s.start_at END
                   THEN 'NOT_STARTED'
              WHEN CASE WHEN s.is_all_day THEN s.range_end_date IS NULL OR sqlc.arg(today)::date <= s.range_end_date
                        ELSE s.range_end_at IS NULL OR sqlc.arg(now)::timestamptz < s.range_end_at END
                   THEN 'IN_PROGRESS'
              WHEN s.is_recurring AND s.matched_completion_count = s.occurrence_count THEN 'COMPLETED'
              ELSE 'OVERDUE'
            END)::text AS progress_status
    FROM schedules s
    WHERE s.category_id = ANY(sqlc.arg(category_ids)::uuid[])
      -- 기간 겹침(BR-29, Q-40, Q-66, 데이터 모델 8.2절). period_start가 NULL이면 기간 조건 없음.
      AND (sqlc.narg(period_start)::timestamptz IS NULL OR CASE
             WHEN s.is_all_day THEN s.start_date <= sqlc.narg(period_end_date)::date
                                    AND (s.range_end_date IS NULL OR s.range_end_date >= sqlc.narg(period_start_date)::date)
             ELSE s.start_at < sqlc.narg(period_end)::timestamptz
                  AND (s.range_end_at IS NULL OR s.range_end_at >= sqlc.narg(period_start)::timestamptz)
                  AND (s.is_recurring OR s.end_at > sqlc.narg(period_start)::timestamptz OR s.start_at = s.end_at)
           END)
)
SELECT c.*
FROM candidates c
WHERE (sqlc.narg(statuses)::text[] IS NULL OR c.progress_status = ANY(sqlc.narg(statuses)::text[]))
  AND (sqlc.narg(cursor_id)::uuid IS NULL
       OR (c.sort_start, COALESCE(c.sort_end, 'infinity'), c.id) > (sqlc.narg(cursor_start)::timestamptz, COALESCE(sqlc.narg(cursor_end)::timestamptz, 'infinity'), sqlc.narg(cursor_id)::uuid))
ORDER BY c.sort_start ASC, c.sort_end ASC NULLS LAST, c.id ASC
LIMIT 101;

-- name: ListSchedulesStartDesc :many
-- UC-12, FR-30, Q-173, AC-91~AC-93, EP-40 sort=startDesc: 시작 내림차순, 종료 오름차순(종료 없음 맨 뒤), id 오름차순.
-- 방향이 섞여 행 값 비교 대신 풀어 쓴 커서 조건을 쓴다(데이터 모델 8.2절).
WITH candidates AS (
    SELECT s.id, s.owner_id, s.category_id, s.title, s.memo, s.is_all_day,
           s.start_at, s.end_at, s.start_date, s.end_date,
           s.recurrence_frequency, s.recurrence_weekdays, s.recurrence_until, s.is_recurring,
           s.input_local_start, s.input_local_end, s.input_time_zone, s.base_time_zone,
           s.series_last_end_at, s.series_last_end_date, s.occurrence_count, s.matched_completion_count,
           s.range_end_at, s.range_end_date, s.completed_at, s.created_at, s.updated_at,
           -- 정렬 키(Q-173, Q-187). 종일 일정만 보는 회원 시간대의 시작일 00:00 / 종료일 다음 날 00:00으로 바꾼다.
           (CASE WHEN s.is_all_day THEN s.start_date::timestamp AT TIME ZONE sqlc.arg(time_zone)::text
                 ELSE s.start_at END)::timestamptz AS sort_start,
           -- NULL = 종료 없음(무기한 반복). 정렬·커서에서는 'infinity'로 맨 뒤에 둔다. ck_schedules_period_shape·
           -- ck_schedules_series_last_end_*로 range_end_at은 시각 일정만, range_end_date는 종일 일정만 값이 있어
           -- COALESCE가 종류별 값을 고른다(CASE를 쓰면 sqlc가 타입을 정하지 못해 interface{}가 된다).
           COALESCE(s.range_end_at,
                    ((s.range_end_date + 1)::timestamp AT TIME ZONE sqlc.arg(time_zone)::text)::timestamptz) AS sort_end,
           -- 진행 상태(BR-25, 반복은 전체 판정 BR-26, 데이터 모델 5.4절). 기준 시각은 백엔드 값($now, $today).
           (CASE
              WHEN s.completed_at IS NOT NULL THEN 'COMPLETED'
              WHEN CASE WHEN s.is_all_day THEN sqlc.arg(today)::date < s.start_date
                        ELSE sqlc.arg(now)::timestamptz < s.start_at END
                   THEN 'NOT_STARTED'
              WHEN CASE WHEN s.is_all_day THEN s.range_end_date IS NULL OR sqlc.arg(today)::date <= s.range_end_date
                        ELSE s.range_end_at IS NULL OR sqlc.arg(now)::timestamptz < s.range_end_at END
                   THEN 'IN_PROGRESS'
              WHEN s.is_recurring AND s.matched_completion_count = s.occurrence_count THEN 'COMPLETED'
              ELSE 'OVERDUE'
            END)::text AS progress_status
    FROM schedules s
    WHERE s.category_id = ANY(sqlc.arg(category_ids)::uuid[])
      -- 기간 겹침(BR-29, Q-40, Q-66, 데이터 모델 8.2절). period_start가 NULL이면 기간 조건 없음.
      AND (sqlc.narg(period_start)::timestamptz IS NULL OR CASE
             WHEN s.is_all_day THEN s.start_date <= sqlc.narg(period_end_date)::date
                                    AND (s.range_end_date IS NULL OR s.range_end_date >= sqlc.narg(period_start_date)::date)
             ELSE s.start_at < sqlc.narg(period_end)::timestamptz
                  AND (s.range_end_at IS NULL OR s.range_end_at >= sqlc.narg(period_start)::timestamptz)
                  AND (s.is_recurring OR s.end_at > sqlc.narg(period_start)::timestamptz OR s.start_at = s.end_at)
           END)
)
SELECT c.*
FROM candidates c
WHERE (sqlc.narg(statuses)::text[] IS NULL OR c.progress_status = ANY(sqlc.narg(statuses)::text[]))
  AND (sqlc.narg(cursor_id)::uuid IS NULL
       OR (c.sort_start < sqlc.narg(cursor_start)::timestamptz
       OR (c.sort_start = sqlc.narg(cursor_start)::timestamptz
           AND (COALESCE(c.sort_end, 'infinity'), c.id) > (COALESCE(sqlc.narg(cursor_end)::timestamptz, 'infinity'), sqlc.narg(cursor_id)::uuid))))
ORDER BY c.sort_start DESC, c.sort_end ASC NULLS LAST, c.id ASC
LIMIT 101;

-- name: ListSchedulesEndAsc :many
-- UC-12, FR-30, Q-173, AC-91~AC-93, EP-40 sort=endAsc: 종료 오름차순(종료 없음 맨 뒤), 시작 오름차순, id 오름차순.
WITH candidates AS (
    SELECT s.id, s.owner_id, s.category_id, s.title, s.memo, s.is_all_day,
           s.start_at, s.end_at, s.start_date, s.end_date,
           s.recurrence_frequency, s.recurrence_weekdays, s.recurrence_until, s.is_recurring,
           s.input_local_start, s.input_local_end, s.input_time_zone, s.base_time_zone,
           s.series_last_end_at, s.series_last_end_date, s.occurrence_count, s.matched_completion_count,
           s.range_end_at, s.range_end_date, s.completed_at, s.created_at, s.updated_at,
           -- 정렬 키(Q-173, Q-187). 종일 일정만 보는 회원 시간대의 시작일 00:00 / 종료일 다음 날 00:00으로 바꾼다.
           (CASE WHEN s.is_all_day THEN s.start_date::timestamp AT TIME ZONE sqlc.arg(time_zone)::text
                 ELSE s.start_at END)::timestamptz AS sort_start,
           -- NULL = 종료 없음(무기한 반복). 정렬·커서에서는 'infinity'로 맨 뒤에 둔다. ck_schedules_period_shape·
           -- ck_schedules_series_last_end_*로 range_end_at은 시각 일정만, range_end_date는 종일 일정만 값이 있어
           -- COALESCE가 종류별 값을 고른다(CASE를 쓰면 sqlc가 타입을 정하지 못해 interface{}가 된다).
           COALESCE(s.range_end_at,
                    ((s.range_end_date + 1)::timestamp AT TIME ZONE sqlc.arg(time_zone)::text)::timestamptz) AS sort_end,
           -- 진행 상태(BR-25, 반복은 전체 판정 BR-26, 데이터 모델 5.4절). 기준 시각은 백엔드 값($now, $today).
           (CASE
              WHEN s.completed_at IS NOT NULL THEN 'COMPLETED'
              WHEN CASE WHEN s.is_all_day THEN sqlc.arg(today)::date < s.start_date
                        ELSE sqlc.arg(now)::timestamptz < s.start_at END
                   THEN 'NOT_STARTED'
              WHEN CASE WHEN s.is_all_day THEN s.range_end_date IS NULL OR sqlc.arg(today)::date <= s.range_end_date
                        ELSE s.range_end_at IS NULL OR sqlc.arg(now)::timestamptz < s.range_end_at END
                   THEN 'IN_PROGRESS'
              WHEN s.is_recurring AND s.matched_completion_count = s.occurrence_count THEN 'COMPLETED'
              ELSE 'OVERDUE'
            END)::text AS progress_status
    FROM schedules s
    WHERE s.category_id = ANY(sqlc.arg(category_ids)::uuid[])
      -- 기간 겹침(BR-29, Q-40, Q-66, 데이터 모델 8.2절). period_start가 NULL이면 기간 조건 없음.
      AND (sqlc.narg(period_start)::timestamptz IS NULL OR CASE
             WHEN s.is_all_day THEN s.start_date <= sqlc.narg(period_end_date)::date
                                    AND (s.range_end_date IS NULL OR s.range_end_date >= sqlc.narg(period_start_date)::date)
             ELSE s.start_at < sqlc.narg(period_end)::timestamptz
                  AND (s.range_end_at IS NULL OR s.range_end_at >= sqlc.narg(period_start)::timestamptz)
                  AND (s.is_recurring OR s.end_at > sqlc.narg(period_start)::timestamptz OR s.start_at = s.end_at)
           END)
)
SELECT c.*
FROM candidates c
WHERE (sqlc.narg(statuses)::text[] IS NULL OR c.progress_status = ANY(sqlc.narg(statuses)::text[]))
  AND (sqlc.narg(cursor_id)::uuid IS NULL
       OR (COALESCE(c.sort_end, 'infinity'), c.sort_start, c.id) > (COALESCE(sqlc.narg(cursor_end)::timestamptz, 'infinity'), sqlc.narg(cursor_start)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY c.sort_end ASC NULLS LAST, c.sort_start ASC, c.id ASC
LIMIT 101;

-- ---------------------------------------------------------------------
-- 캘린더 기간 조회(EP-50, FR-40~FR-43, 데이터 모델 8.3절): 후보 일정과 그 완료 기록. 회차 펼침·회차별 진행 상태(BR-25)·
-- 정렬은 백엔드가 한다(ADR-06, PR-03). 기간은 필수이고 최대 42일이다(Q-220, 백엔드 검증).
-- ---------------------------------------------------------------------

-- name: ListCalendarScheduleCandidates :many
-- UC-13, FR-40~FR-43, BR-27, BR-29, 데이터 모델 8.3절: 목록(8.2절)과 같은 범위·기간 조건으로 후보를 가져온다(정렬·LIMIT 없음).
-- 시각 일정은 start_at < period_end이고 판정 구간(range_end_at, 반복은 Q-111 (2)로 늘어난 마지막 회차 종료)이 조회 시작에
-- 닿는 것, 종일 일정은 날짜 비교다. 조회 시작 직전 회차의 늘어난 종료도 range_end_at >= period_start가 포함한다.
-- 반복 일정은 넓게 거른 후보이며 겹치는 회차는 백엔드가 계산한다. ix_schedules_category_start(category_id)를 쓴다.
SELECT s.*
FROM schedules s
WHERE s.category_id = ANY(sqlc.arg(category_ids)::uuid[])
  AND CASE
        WHEN s.is_all_day THEN s.start_date <= sqlc.arg(period_end_date)::date
                               AND (s.range_end_date IS NULL OR s.range_end_date >= sqlc.arg(period_start_date)::date)
        ELSE s.start_at < sqlc.arg(period_end)::timestamptz
             AND (s.range_end_at IS NULL OR s.range_end_at >= sqlc.arg(period_start)::timestamptz)
             AND (s.is_recurring OR s.end_at > sqlc.arg(period_start)::timestamptz OR s.start_at = s.end_at)
      END;

-- name: ListCalendarScheduleCompletions :many
-- UC-13, BR-24, BR-25, Q-32, 데이터 모델 8.3절: 후보 반복 일정의 회차 완료 기록. 회차 시작 일자는 소유자 현지 기준이라
-- 보는 회원 날짜와 하루 어긋날 수 있어 [period_start_date - 1, period_end_date + 1]을 읽는다. pk_schedule_completions로
-- 기록을 찾고 일정은 기본 키로 확인한다.
-- 권한 범위는 목록과 같은 category_ids다(내 카테고리 + 백엔드가 넘긴 ACTIVE 공유 범위, BR-20, DEP-04).
-- 공유받은 일정이 섞이므로 소유자 하나로 거르지 않고 카테고리 범위로 거른다.
SELECT c.schedule_id, c.occurrence_date, c.completed_at
FROM schedule_completions c
JOIN schedules s ON s.id = c.schedule_id
WHERE c.schedule_id = ANY(sqlc.arg(schedule_ids)::uuid[])
  AND c.occurrence_date BETWEEN sqlc.arg(period_start_date)::date - 1 AND sqlc.arg(period_end_date)::date + 1
  AND s.category_id = ANY(sqlc.arg(category_ids)::uuid[])
ORDER BY c.schedule_id ASC, c.occurrence_date ASC;

-- ---------------------------------------------------------------------
-- 필터 선택지(EP-51, BR-18, BR-49, Q-42, 데이터 모델 8.4절 "카테고리 필터 선택지")
-- 공유자 목록과 소유자 표시 이름은 공유·회원 컨텍스트가 준다(DEP-04). 이 파일은 카테고리 행만 읽는다.
-- ---------------------------------------------------------------------

-- name: ListOwnerCategoryOptions :many
-- UC-12, UC-13, BR-18, EP-51 categories[](owner: null): 내 카테고리 선택지. 순서는 EP-30과 같다('기본' 먼저, 만든 순서, id).
SELECT c.id, c.owner_id, c.name, c.is_default
FROM categories c
WHERE c.owner_id = sqlc.arg(owner_id)
ORDER BY c.is_default DESC, c.created_at ASC, c.id ASC;

-- name: ListCategoryOptionsByIDs :many
-- UC-12, UC-13, BR-18, BR-41, Q-42, EP-51 categories[](owner 있음): 백엔드가 넘긴 ACTIVE 공유 범위 카테고리 ID의 id·이름·소유자.
-- 없는 ID(그 사이 삭제)는 0행이라 빠진다. 소유자 표시 이름 결합과 공유자별 순서는 백엔드가 정한다. pk_categories를 쓴다.
SELECT c.id, c.owner_id, c.name, c.is_default
FROM categories c
WHERE c.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY c.owner_id ASC, c.is_default DESC, c.created_at ASC, c.id ASC;
