-- 일정 컨텍스트(데이터 모델 3.7~3.9절, 4.1~4.3절, 5장, 8.5절, 부록 A)

-- +goose Up
-- BR-10, BR-12~BR-15, Q-39, Q-100, Q-181, Q-186
CREATE TABLE categories (
    id          uuid        NOT NULL DEFAULT uuidv7(),
    owner_id    uuid        NOT NULL,
    name        text        NOT NULL,
    -- Q-181: ASCII A~Z만 소문자로 접은 비교 키
    name_key    text        GENERATED ALWAYS AS (
                    translate(name, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz')
                ) STORED NOT NULL,  -- 3.7절: name이 NOT NULL이므로 NULL이 될 수 없다
    is_default  boolean     NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_categories PRIMARY KEY (id),
    CONSTRAINT uq_categories_id_owner UNIQUE (id, owner_id),                  -- 복합 FK 대상(BR-12)
    CONSTRAINT uq_categories_owner_name_key UNIQUE (owner_id, name_key),      -- BR-14, Q-39
    CONSTRAINT fk_categories_owner FOREIGN KEY (owner_id) REFERENCES members (id), -- NO ACTION(Q-186)
    CONSTRAINT ck_categories_name_length CHECK (char_length(name) BETWEEN 1 AND 20), -- BR-13
    CONSTRAINT ck_categories_default_name CHECK (NOT is_default OR name = '기본')     -- BR-10
);
-- BR-10: 회원당 기본 카테고리 1개
CREATE UNIQUE INDEX uq_categories_owner_default ON categories (owner_id) WHERE is_default;

-- BR-11, BR-12, BR-20~BR-22, BR-24, BR-26, BR-28, BR-60, BR-61, Q-182, Q-189
CREATE TABLE schedules (
    id                        uuid        NOT NULL DEFAULT uuidv7(),
    owner_id                  uuid        NOT NULL,
    category_id               uuid        NOT NULL,
    title                     text        NOT NULL,
    memo                      text,
    is_all_day                boolean     NOT NULL,
    start_at                  timestamptz,
    end_at                    timestamptz,
    start_date                date,
    end_date                  date,
    recurrence_frequency      text,
    -- 매주 반복 요일 비트 합(데이터 모델 5.3절, 도메인 4.4절 Weekday SUN~SAT 순서, Q-271).
    -- bit0=SUN(1), bit1=MON(2), bit2=TUE(4), bit3=WED(8), bit4=THU(16), bit5=FRI(32), bit6=SAT(64).
    -- 값 범위 1~127. 비트 번호는 extract(dow ...)의 값(일=0 ~ 토=6)과 같다.
    recurrence_weekdays       smallint,
    recurrence_until          date,
    is_recurring              boolean     NOT NULL,
    input_local_start         timestamp,
    input_local_end           timestamp,
    input_time_zone           text,
    base_time_zone            text,
    series_last_end_at        timestamptz,
    series_last_end_date      date,
    occurrence_count          integer,
    matched_completion_count  integer,
    range_end_at              timestamptz GENERATED ALWAYS AS (
                                  CASE WHEN recurrence_frequency IS NULL THEN end_at ELSE series_last_end_at END
                              ) STORED,
    range_end_date            date        GENERATED ALWAYS AS (
                                  CASE WHEN recurrence_frequency IS NULL THEN end_date ELSE series_last_end_date END
                              ) STORED,
    completed_at              timestamptz,
    created_at                timestamptz NOT NULL DEFAULT now(),
    updated_at                timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_schedules PRIMARY KEY (id),
    CONSTRAINT uq_schedules_id_recurring UNIQUE (id, is_recurring),           -- 복합 FK 대상(BR-60)
    -- BR-12, BR-15, BR-20: 같은 소유자의 카테고리에만, NO ACTION(Q-186)
    CONSTRAINT fk_schedules_category_owner FOREIGN KEY (category_id, owner_id)
        REFERENCES categories (id, owner_id),
    CONSTRAINT ck_schedules_title_length CHECK (char_length(title) BETWEEN 1 AND 100), -- BR-21
    CONSTRAINT ck_schedules_memo_length CHECK (char_length(memo) BETWEEN 1 AND 1000),  -- BR-21
    -- BR-22: 종일이면 날짜만, 시각이면 일시만
    CONSTRAINT ck_schedules_period_shape CHECK (
        (is_all_day AND start_date IS NOT NULL AND end_date IS NOT NULL AND start_at IS NULL AND end_at IS NULL)
        OR (NOT is_all_day AND start_at IS NOT NULL AND end_at IS NOT NULL AND start_date IS NULL AND end_date IS NULL)
    ),
    CONSTRAINT ck_schedules_period_order_at CHECK (start_at <= end_at),       -- BR-22, Q-11
    CONSTRAINT ck_schedules_period_order_date CHECK (start_date <= end_date), -- BR-22, Q-11
    CONSTRAINT ck_schedules_is_recurring CHECK (is_recurring = (recurrence_frequency IS NOT NULL)), -- Q-182
    -- BR-28: 도메인 4.4절 RecurrenceFrequency
    CONSTRAINT ck_schedules_frequency CHECK (recurrence_frequency IN ('YEARLY', 'MONTHLY', 'WEEKLY', 'DAILY')),
    CONSTRAINT ck_schedules_weekdays_presence CHECK (
        (recurrence_frequency IS NOT DISTINCT FROM 'WEEKLY') = (recurrence_weekdays IS NOT NULL)
    ),
    CONSTRAINT ck_schedules_weekdays_range CHECK (recurrence_weekdays BETWEEN 1 AND 127), -- SUN~SAT 7비트
    -- BR-28, Q-28: 종일 매주 반복은 시작일 요일 비트(dow: 일=0 ~ 토=6)를 포함. 시각 일정은 도메인 계층(4.5절)
    CONSTRAINT ck_schedules_weekly_includes_start_all_day CHECK (
        NOT is_all_day OR recurrence_weekdays IS NULL
        OR ((recurrence_weekdays::integer >> extract(dow FROM start_date)::integer) & 1) = 1
    ),
    CONSTRAINT ck_schedules_until_requires_recurrence CHECK (recurrence_until IS NULL OR recurrence_frequency IS NOT NULL),
    CONSTRAINT ck_schedules_until_after_start_all_day CHECK (NOT is_all_day OR recurrence_until >= start_date), -- Q-70
    -- Q-189: 입력 현지 일시·입력 시간대·계산 시간대는 시각 반복에만 4개 함께
    CONSTRAINT ck_schedules_input_local_all_or_none CHECK (
        num_nonnulls(input_local_start, input_local_end, input_time_zone, base_time_zone) IN (0, 4)
    ),
    CONSTRAINT ck_schedules_input_local_presence CHECK (
        (NOT is_all_day AND recurrence_frequency IS NOT NULL) = (input_local_start IS NOT NULL)
    ),
    CONSTRAINT ck_schedules_input_local_order CHECK (input_local_start <= input_local_end),
    CONSTRAINT ck_schedules_input_time_zone_length CHECK (char_length(input_time_zone) BETWEEN 1 AND 64),
    CONSTRAINT ck_schedules_base_time_zone_length CHECK (char_length(base_time_zone) BETWEEN 1 AND 64),
    -- Q-182: 파생 값(데이터 모델 5.4절)
    CONSTRAINT ck_schedules_series_last_end_at CHECK (
        (series_last_end_at IS NOT NULL) = (NOT is_all_day AND recurrence_until IS NOT NULL)
    ),
    CONSTRAINT ck_schedules_series_last_end_date CHECK (
        (series_last_end_date IS NOT NULL) = (is_all_day AND recurrence_until IS NOT NULL)
    ),
    CONSTRAINT ck_schedules_series_order_at CHECK (series_last_end_at >= end_at),
    CONSTRAINT ck_schedules_series_order_date CHECK (series_last_end_date >= end_date),
    CONSTRAINT ck_schedules_occurrence_count CHECK (
        (occurrence_count IS NOT NULL) = (recurrence_until IS NOT NULL) AND occurrence_count >= 1
    ),
    CONSTRAINT ck_schedules_matched_completion_count CHECK (
        (matched_completion_count IS NOT NULL) = (recurrence_frequency IS NOT NULL)
        AND matched_completion_count >= 0
        AND matched_completion_count <= occurrence_count
    ),
    -- BR-24, BR-60: 단일 완료 표시는 단일 일정에만
    CONSTRAINT ck_schedules_completed_single CHECK (completed_at IS NULL OR recurrence_frequency IS NULL)
);
-- 목록·캘린더(내 것과 공유받은 것), 카테고리 삭제 시 일정 이동, 카테고리 FK 검사(8.2절, 8.5절)
CREATE INDEX ix_schedules_category_start ON schedules (category_id, start_at);
-- 탈퇴 시 일정 삭제, 시간대 변경 시 시각 반복 일정 재계산(8.5절, 9.2절)
CREATE INDEX ix_schedules_owner ON schedules (owner_id);

-- BR-24, BR-60, Q-32
CREATE TABLE schedule_completions (
    schedule_id      uuid        NOT NULL,
    occurrence_date  date        NOT NULL,
    is_recurring     boolean     NOT NULL DEFAULT true,
    completed_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_schedule_completions PRIMARY KEY (schedule_id, occurrence_date),
    -- 일정 삭제 시 함께 삭제. 반복 → 단일 전환은 완료 기록을 먼저 지워야 한다(ON UPDATE NO ACTION, BR-60)
    CONSTRAINT fk_schedule_completions_schedule FOREIGN KEY (schedule_id, is_recurring)
        REFERENCES schedules (id, is_recurring) ON DELETE CASCADE,
    CONSTRAINT ck_schedule_completions_recurring CHECK (is_recurring)
);

-- +goose Down
DROP TABLE schedule_completions;
DROP TABLE schedules;
DROP TABLE categories;
