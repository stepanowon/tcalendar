# TCalendar 데이터 모델

| 항목 | 내용 |
|---|---|
| 문서 버전 | v0.1 (초안) |
| 작성일 | 2026-12-06 |
| 최종 수정일 | 2026-12-06 |
| 변경 이력 | 아래 "변경 이력" 표 참조 |
| 입력 문서 | [도메인 정의서](1-domain-definition.md) v0.9 · [PRD](2-prd.md) v0.7 · [아키텍처](5-architecture.md) v0.3. 조회 패턴 확인용 참고: [사용자 시나리오](3-user-scenario.md) v0.2, [와이어프레임](4-wireframe.md) v0.3(목록 정렬 Q-173·Q-177, 철회 기록 표시 Q-174, 대기 요청 건수 Q-151, 100건 단위 불러오기 Q-167) |
| 범위 안내 | PostgreSQL 18 물리 데이터 모델(테이블, 컬럼, 제약, 인덱스), 시간·반복 값의 저장 방식, 상태와 보존·삭제, 인증 데이터 구조, 주요 조회와 인덱스, 동시성 처리, goose 마이그레이션 구성을 다룬다. API 엔드포인트·스키마와 화면은 다루지 않는다(API 설계는 6-api-design.md에서 병렬로 다룬다). 규칙과 요구사항은 다시 쓰지 않고 ID로 참조한다. |
| 표기 | **[결정]** 입력 문서가 데이터 모델 단계로 넘긴 사항을 이 문서가 정한 것(10.3절 Q-xx에 근거). **[가정]** 입력 문서와 결정으로 정해지지 않아 설계상 채운 해석. 10.4절(A-xx)에 모으며 확정이 필요하다. 표기가 없는 항목은 입력 문서의 규칙·요구사항·ADR을 그대로 옮긴 것이다. |
| ID 체계 | 참조: **BR-xx**, **UC-xx**(도메인 정의서) · **FR-xx**, **NFR-xx**, **AC-xx**(PRD) · **ADR-xx**(아키텍처) · **Q-xx** 결정, **A-xx** 가정(모든 문서에 걸친 하나의 순번). 번호: 이 문서는 새 결정을 **Q-181~Q-199**, 새 가정을 **A-91~A-100** 범위에서 매긴다(같은 때 작성되는 API 설계 문서와 번호가 겹치지 않도록 예약한 범위다). |

### 변경 이력

| 버전 | 날짜 | 변경 내용 | 관련 ID |
|---|---|---|---|
| v0.1 | 2026-12-06 | 최초 작성(도메인 정의서 v0.9, PRD v0.7, 아키텍처 v0.3 기준). 테이블 12개, 규칙 → 제약 대응표, 반복·시간대·DST 저장 방식, 탈퇴·철회 보관 구조, 인증 데이터 구조, 조회별 인덱스, 잠금 순서, goose 마이그레이션과 전체 DDL. 새 결정 6건, 새 가정 4건 | Q-181~Q-186, A-91~A-94 |

---

## 1. 개요

### 1.1 목적
도메인 정의서의 애그리거트와 불변식, PRD의 동시성·성능·보안 요구, 아키텍처의 저장 결정(ADR-03~ADR-07, ADR-09, ADR-10)을 PostgreSQL 스키마로 옮긴다. 동시 요청에서 깨지면 안 되는 규칙은 DB 제약으로 함께 지키고(Q-55, Q-93, NFR-14), 제약으로 표현할 수 없는 규칙은 어떤 트랜잭션과 잠금으로 지키는지 정한다.

### 1.2 입력 문서와의 관계

| 입력 | 이 문서가 따르는 것 | 이 문서가 정하는 것 |
|---|---|---|
| 도메인 정의서 | 애그리거트(4.1절), 값 객체, 상태 모델(6장), BR-xx | 애그리거트 → 테이블, 상태 → 컬럼, 규칙 → 제약 |
| PRD | NFR-12 기준 데이터량, NFR-14 DB 제약 대상, NFR-27 개인정보 삭제 대상, FR-30·Q-173 정렬, 8.4절 "데이터 모델" 항목 | 철회 기록·탈퇴 회원 보관 구조, Refresh Token·링크·요청 제한 기록 저장 구조 |
| 아키텍처 | PostgreSQL 18, sqlc + pgx, goose(ADR-09), UUIDv7(ADR-05), 만료 판정(ADR-04), 반복 파생 값(7.3절), 제약 대상(7.4절) | 테이블·컬럼, 제약 이름, 파생 값 저장 방식, 잠금 순서 |

### 1.3 범위

| 다루는 것 | 다루지 않는 것(담당) |
|---|---|
| 테이블·컬럼·제약·인덱스, 보존·삭제, 동시성 처리, 마이그레이션 순서 | 엔드포인트, 요청·응답 형식, 커서 인코딩, 오류 코드 목록(API 설계) |
| 조회 SQL의 골격(인덱스 근거를 보이는 수준) | 반복 회차 계산·DST 해석 알고리즘(백엔드 `localtime`, ADR-06) |
| 작업 큐 테이블의 존재 표시 | 작업 큐(River) 테이블의 구조(라이브러리 소유) |

### 1.4 명명 규칙

| 대상 | 규칙 | 예 |
|---|---|---|
| 테이블 | 영문 소문자 snake_case 복수형. 컨텍스트 접두사는 붙이지 않는다(컨텍스트 경계는 Go 패키지로 지킨다, ADR-01) | `members`, `share_requests` |
| 컬럼 | snake_case. 일시 `*_at`(timestamptz), 날짜 `*_date`(date), 불리언 `is_*`, 외래 키 `<대상>_id` | `expires_at`, `is_all_day` |
| 기본 키 | `id uuid`(UUIDv7, ADR-05). 애플리케이션이 `uuid.NewV7()`로 만들어 넣고, `DEFAULT uuidv7()`는 수동 입력·시험용 보조다 | |
| 상태·종류 값 | 도메인 모델의 영문 대문자 이름을 `text` + CHECK로 저장한다(PostgreSQL enum 타입을 쓰지 않아 값 추가가 일반 마이그레이션으로 되고 sqlc에서 문자열로 다룬다) | `'PENDING_VERIFICATION'` |
| 제약·인덱스 | `pk_<테이블>`, `fk_<테이블>_<대상>`, `uq_<테이블>_<내용>`, `ck_<테이블>_<규칙>`, `ix_<테이블>_<내용>`. 유일성 인덱스도 `uq_`를 쓴다. 제약 이름은 `platform/db`의 SQLSTATE → 도메인 오류 매핑 키다(아키텍처 7.4절) | `uq_shares_active_pair` |
| 감사 컬럼 | 변경되는 테이블에 `created_at`, `updated_at`(애플리케이션이 갱신, 트리거 없음). 업무 의미가 있는 시각(`registered_at`, `requested_at` 등)은 따로 둔다 | |

---

## 2. 개념 모델

### 2.1 애그리거트 → 테이블 매핑

| 도메인 모델(도메인 정의서 4장) | 종류 | 테이블·컬럼 | 비고 |
|---|---|---|---|
| Member | 애그리거트 루트 | `members` | 로그인 식별자, 이메일, 표시 이름, 비밀번호 해시, 시간대, 상태 |
| MemberStatus | 상태 | `members.status` | PENDING_VERIFICATION, ACTIVE, WITHDRAWN. "삭제됨"은 행 삭제(6.4절) |
| EmailVerificationLink, PasswordResetLink | 값 객체 | `member_links` (`purpose`) | 가입 인증, 이메일 변경, 비밀번호 재설정을 한 테이블에 둔다([결정] Q-184) |
| EmailInUseNotice, 요청 제한 | 정책 | `mail_send_records` | 발송 작업 등록 기록(Q-133) |
| (로그인 실패 제한, NFR-22) | 기술 | `login_failures` | |
| (로그인 세션, Refresh Token, ADR-10) | 기술 | `auth_sessions`, `refresh_tokens` | |
| Category | 애그리거트 루트 | `categories` | CategoryInitial은 저장하지 않고 백엔드가 계산(아키텍처 6.4절) |
| Schedule | 애그리거트 루트 | `schedules` | |
| SchedulePeriod | 값 객체 | `schedules.is_all_day`, `start_at`/`end_at` 또는 `start_date`/`end_date` | 5.1절 |
| RecurrenceRule | 값 객체 | `schedules.recurrence_*`, `base_*` | 5.3절. 회차(Occurrence)는 저장하지 않는다(BR-27) |
| Completion | 값 객체 | 단일 일정 `schedules.completed_at`, 반복 일정 `schedule_completions` | 5.5절 |
| ProgressStatus | 계산 상태 | 저장하지 않음(COMPLETED의 근거인 완료 기록만 저장) | 조회 시 계산(8.2절) |
| ShareRequest | 애그리거트 루트 | `share_requests` | |
| ShareRequestStatus | 상태 | `share_requests.status` | PENDING, APPROVED, REJECTED, CANCELED, EXPIRED |
| Share | 애그리거트 루트 | `shares` | |
| ShareStatus, RevokeReason | 상태 | `shares.status`, `shares.revoke_reason` | ACTIVE, REVOKED / SHARER_CANCELED, REQUESTER_RELEASED, SCOPE_EMPTIED, MEMBER_WITHDRAWN |
| ShareScope | 값 객체 | `share_scope_categories` | ACTIVE 동안만 행이 있다([결정] Q-183) |
| QueryPeriod, ScheduleFilter | 값 객체 | 저장하지 않음 | 조회 매개변수(8.1절) |
| (작업 큐, ADR-07) | 기술 | `river_*` 테이블 | River 소유. 이 문서의 DDL 밖(3.13절) |

### 2.2 ERD

```mermaid
erDiagram
    members ||--o{ member_links : "인증·재설정 링크"
    members ||--o{ mail_send_records : "메일 요청 제한 기록"
    members ||--o{ auth_sessions : "로그인 세션"
    auth_sessions ||--|{ refresh_tokens : "회전 이력"
    members ||--o{ categories : "소유"
    categories ||--o{ schedules : "소속(소유자 일치)"
    schedules ||--o{ schedule_completions : "반복 회차 완료"
    members ||--o{ share_requests : "요청자"
    members ||--o{ share_requests : "공유자"
    members ||--o{ shares : "요청자"
    members ||--o{ shares : "공유자"
    shares ||--o{ share_scope_categories : "공유 범위(ACTIVE만)"
    categories ||--o{ share_scope_categories : "범위에 포함"

    members {
        uuid id PK
        text login_id UK "Q-82 형식, 재사용 불가"
        text status "PENDING_VERIFICATION, ACTIVE, WITHDRAWN"
        text email "탈퇴 시 NULL"
        text email_key "생성 컬럼, ACTIVE 사이 유일"
        text display_name "1~30자"
        text password_hash "argon2id PHC"
        text time_zone "IANA 이름"
        timestamptz registered_at
        timestamptz activated_at
        timestamptz withdrawn_at
    }
    member_links {
        uuid id PK
        uuid member_id FK
        text purpose "SIGNUP_VERIFICATION, EMAIL_CHANGE, PASSWORD_RESET"
        text target_email "EMAIL_CHANGE만"
        bytea token_hash UK "워커가 기록"
        timestamptz issued_at
        timestamptz expires_at
        timestamptz used_at
        timestamptz superseded_at
    }
    mail_send_records {
        uuid id PK
        uuid member_id FK
        text kind
        timestamptz recorded_at
    }
    login_failures {
        text login_id PK
        int failure_count
        timestamptz last_failed_at
    }
    auth_sessions {
        uuid id PK
        uuid member_id FK
        timestamptz created_at
    }
    refresh_tokens {
        uuid id PK
        uuid session_id FK
        bytea token_hash UK
        timestamptz issued_at
        timestamptz expires_at
        timestamptz rotated_at
    }
    categories {
        uuid id PK
        uuid owner_id FK
        text name "1~20자"
        text name_key "생성 컬럼, 소유자 안 유일"
        boolean is_default
    }
    schedules {
        uuid id PK
        uuid owner_id FK "category와 함께 복합 FK"
        uuid category_id FK
        text title
        text memo
        boolean is_all_day
        timestamptz start_at
        timestamptz end_at
        date start_date
        date end_date
        text recurrence_frequency
        smallint recurrence_weekdays "요일 비트"
        date recurrence_until
        boolean is_recurring
        timestamp base_local_start "반복 기준 현지 일시"
        timestamp base_local_end
        text base_time_zone
        timestamptz series_last_end_at "파생"
        date series_last_end_date "파생"
        int occurrence_count "파생"
        int matched_completion_count "파생"
        timestamptz range_end_at "생성 컬럼"
        date range_end_date "생성 컬럼"
        timestamptz completed_at "단일 일정 완료"
    }
    schedule_completions {
        uuid schedule_id PK, FK
        date occurrence_date PK "회차 시작 일자"
        boolean is_recurring FK "항상 true"
        timestamptz completed_at
    }
    share_requests {
        uuid id PK
        uuid requester_id FK
        uuid sharer_id FK
        text message "1~200자"
        text status
        timestamptz requested_at
        timestamptz expires_at "requested_at + 168h"
        timestamptz processed_at
    }
    shares {
        uuid id PK
        uuid requester_id FK
        uuid sharer_id FK
        text status "ACTIVE, REVOKED"
        timestamptz started_at
        timestamptz revoked_at
        text revoke_reason
    }
    share_scope_categories {
        uuid share_id PK, FK
        uuid category_id PK, FK
        uuid sharer_id FK "공유자 = 카테고리 소유자"
        text share_status FK "항상 ACTIVE"
    }
```

- `login_failures`는 존재하지 않는 식별자의 실패도 세므로 `members`를 참조하지 않는다([가정] A-94).
- 컨텍스트 사이 외래 키(`categories.owner_id → members`, `share_scope_categories → categories`)는 DB 무결성을 위해 둔다. 코드에서 다른 컨텍스트의 테이블을 직접 읽고 쓰지 않는 원칙(아키텍처 5.3절)은 패키지 경계로 지키며, 외래 키는 그와 별개인 최종 방어선이다.

---

## 3. 테이블 정의

열 "NULL"은 NULL 허용 여부(Y 허용, N 불가)다. 기본값이 비어 있으면 애플리케이션이 값을 넣는다. 업무 시각은 애플리케이션 시계 값으로 넣는다([결정] Q-185). CHECK의 정확한 식은 부록 A에 있다.

### 3.1 members (회원)
**목적**: 회원 애그리거트. 인증 대기 가입, 활성 회원, 탈퇴 회원을 한 테이블에 두어 로그인 식별자 유일성(탈퇴·인증 대기 포함)을 유일 제약 하나로 지킨다(BR-02, Q-93).

| 컬럼 | 타입 | NULL | 기본값 | 설명 | 관련 BR·Q |
|---|---|---|---|---|---|
| id | uuid | N | uuidv7() | 회원 ID | ADR-05 |
| login_id | text | N | | 로그인 식별자. 4~20자 영문 소문자·숫자·밑줄. 변경하지 않는다 | BR-02, Q-82 |
| status | text | N | | PENDING_VERIFICATION / ACTIVE / WITHDRAWN | BR-01, BR-09, 6.4 |
| email | text | Y | | 입력한 표기 그대로(앞뒤 공백 제거 후) 저장. 3~254자. 탈퇴 시 NULL | BR-08, Q-104 |
| email_key | text | Y | 생성 컬럼 | `email`의 ASCII A~Z만 소문자로 바꾼 비교 키(STORED) | BR-08, Q-104, Q-181 |
| display_name | text | Y | | 1~30자(코드 포인트). 탈퇴 시 NULL | BR-03, Q-85 |
| password_hash | text | Y | | argon2id PHC 문자열(`$argon2id$`로 시작). 탈퇴 시 NULL | NFR-21, ADR-11 |
| time_zone | text | Y | | IANA 시간대 이름(받은 이름 그대로, 1~64자). 탈퇴 시 NULL | BR-04, Q-83, Q-136 |
| registered_at | timestamptz | Y | | 가입 시각. 미인증 삭제 기한의 기준. 탈퇴 시 NULL | BR-50, Q-183 |
| activated_at | timestamptz | Y | | 가입 인증 완료 시각. ACTIVE일 때만 값. 탈퇴 시 NULL | BR-09, Q-183 |
| withdrawn_at | timestamptz | Y | | 탈퇴 시각. WITHDRAWN일 때만 값 | BR-07 |
| updated_at | timestamptz | N | now() | 감사 | |

- 기본 키: `pk_members (id)`. 외래 키: 없음.
- 상태별 필수 값은 `ck_members_status_fields` 하나로 묶는다: 인증 대기·활성은 이메일·표시 이름·비밀번호 해시·시간대·가입 시각이 모두 있고, 탈퇴는 그 값과 가입·활성화 시각이 모두 NULL이다(Q-183).
- 이메일 변경 대기 중인 새 주소는 이 테이블이 아니라 `member_links.target_email`에 둔다(BR-51, 인증 전까지 기존 이메일 유지).

### 3.2 member_links (인증·재설정 링크)
**목적**: 가입 인증, 이메일 변경 인증, 비밀번호 재설정 링크 레코드. 링크 값의 해시만 저장한다(NFR-28, Q-105). 요청 트랜잭션은 값 없이 레코드를 만들고 워커가 발송 직전에 값을 만들어 해시를 기록한다(ADR-07).

| 컬럼 | 타입 | NULL | 기본값 | 설명 | 관련 BR·Q |
|---|---|---|---|---|---|
| id | uuid | N | uuidv7() | 링크 레코드 ID(작업 인자로 전달) | ADR-07 |
| member_id | uuid | N | | 대상 회원(인증 대기 가입 포함) | |
| purpose | text | N | | SIGNUP_VERIFICATION / EMAIL_CHANGE / PASSWORD_RESET | BR-09, BR-51, BR-53 |
| target_email | text | Y | | 이메일 변경의 새 주소. EMAIL_CHANGE일 때만 값 | BR-51 |
| token_hash | bytea | Y | | 링크 값의 SHA-256(32바이트). 워커가 기록하며 재시도마다 덮어쓴다 | NFR-28, Q-131 |
| issued_at | timestamptz | N | | 발급 시각 = 요청을 처리한 시각 | Q-133 |
| expires_at | timestamptz | N | | 재설정은 issued_at + 30분, 그 밖은 + 24시간(CHECK) | BR-09, BR-53 |
| used_at | timestamptz | Y | | 사용 시각(1회용) | BR-09, BR-53, Q-107 |
| superseded_at | timestamptz | Y | | 새 요청으로 무효가 된 시각 | Q-101, Q-108, Q-109 |

- 기본 키: `pk_member_links (id)`. 외래 키: `fk_member_links_member → members(id) ON DELETE CASCADE`(미인증 가입 삭제 때 함께 삭제, BR-50).
- 회원·용도별 살아 있는 링크는 1개다: `uq_member_links_current (member_id, purpose) WHERE used_at IS NULL AND superseded_at IS NULL`.
- 유효 판정: `token_hash = $h AND used_at IS NULL AND superseded_at IS NULL AND expires_at > $now`(Q-90).

### 3.3 mail_send_records (메일 요청 제한 기록)
**목적**: 메일을 보내는 요청의 최근 60분 횟수를 센다(Q-106, Q-110). "보낸 시점"은 발송 작업을 등록한 시점이다(Q-133).

| 컬럼 | 타입 | NULL | 기본값 | 설명 | 관련 BR·Q |
|---|---|---|---|---|---|
| id | uuid | N | uuidv7() | | |
| member_id | uuid | N | | 세는 기준 계정(종류별로 다름, 7.4절) | Q-106, Q-110 |
| kind | text | N | | SIGNUP_VERIFICATION / SIGNUP_RESEND / EMAIL_CHANGE_REQUEST / PASSWORD_RESET / EMAIL_IN_USE_NOTICE | Q-184 |
| recorded_at | timestamptz | N | | 작업 등록 시각 | Q-133 |

- 기본 키: `pk_mail_send_records (id)`. 외래 키: `fk_mail_send_records_member → members(id) ON DELETE CASCADE`.

### 3.4 login_failures (로그인 실패 기록)
**목적**: 로그인 식별자별 연속 실패 수와 마지막 실패 시각(NFR-22, Q-81).

| 컬럼 | 타입 | NULL | 기본값 | 설명 | 관련 BR·Q |
|---|---|---|---|---|---|
| login_id | text | N | | 입력한 로그인 식별자(형식이 맞는 값만, 존재 여부와 무관) | NFR-22, A-94 |
| failure_count | integer | N | | 연속 실패 수(1 이상) | Q-81 |
| last_failed_at | timestamptz | N | | 마지막 실패 시각. 잠금은 `failure_count >= 5 AND $now < last_failed_at + 15분` | Q-81 |

- 기본 키: `pk_login_failures (login_id)`. 외래 키: 없음(A-94). 로그인 성공·비밀번호 재설정 완료(Q-97) 때 행을 지운다.

### 3.5 auth_sessions (로그인 세션)
**목적**: 로그인 1회 = 세션 1개(ADR-10). Access Token의 세션 ID 클레임과 Refresh Token 회전 묶음의 기준이다. 폐기는 행 삭제로 한다([결정] Q-184).

| 컬럼 | 타입 | NULL | 기본값 | 설명 | 관련 BR·Q |
|---|---|---|---|---|---|
| id | uuid | N | uuidv7() | 세션 ID | ADR-10 |
| member_id | uuid | N | | 회원 | |
| created_at | timestamptz | N | now() | 로그인 시각 | |

- 기본 키: `pk_auth_sessions (id)`. 외래 키: `fk_auth_sessions_member → members(id) ON DELETE CASCADE`.
- IP, 기기 정보는 저장하지 않는다(NFR-27의 수집 항목 밖).

### 3.6 refresh_tokens (Refresh Token)
**목적**: Refresh Token 값의 SHA-256 해시와 회전 이력(NFR-23, Q-78).

| 컬럼 | 타입 | NULL | 기본값 | 설명 | 관련 BR·Q |
|---|---|---|---|---|---|
| id | uuid | N | uuidv7() | | |
| session_id | uuid | N | | 세션 | ADR-10 |
| token_hash | bytea | N | | 토큰 값의 SHA-256(32바이트) | ADR-10 |
| issued_at | timestamptz | N | | 발급 시각 | |
| expires_at | timestamptz | N | | issued_at + 336시간(14일, CHECK) | NFR-23, Q-78 |
| rotated_at | timestamptz | Y | | 회전되어 쓸 수 없게 된 시각. 이 값이 있는 토큰이 다시 오면 재사용이다 | Q-78 |

- 기본 키: `pk_refresh_tokens (id)`. 외래 키: `fk_refresh_tokens_session → auth_sessions(id) ON DELETE CASCADE`.
- 세션마다 현재 토큰은 1개다: `uq_refresh_tokens_current (session_id) WHERE rotated_at IS NULL`.

### 3.7 categories (카테고리)
**목적**: 카테고리 애그리거트이자 공유 권한의 단위(BR-41).

| 컬럼 | 타입 | NULL | 기본값 | 설명 | 관련 BR·Q |
|---|---|---|---|---|---|
| id | uuid | N | uuidv7() | | |
| owner_id | uuid | N | | 소유 회원 | BR-12 |
| name | text | N | | 앞뒤 공백 제거 후 1~20자, 입력한 대소문자 그대로 | BR-13, BR-14, Q-85 |
| name_key | text | N | 생성 컬럼 | `name`의 ASCII A~Z만 소문자로 바꾼 비교 키(STORED) | BR-14, Q-39, Q-181 |
| is_default | boolean | N | false | '기본' 카테고리 여부. 이름은 '기본'으로 고정(CHECK) | BR-10, Q-100 |
| created_at | timestamptz | N | now() | | |
| updated_at | timestamptz | N | now() | | |

- 기본 키: `pk_categories (id)`. 외래 키: `fk_categories_owner → members(id)`(NO ACTION).
- `uq_categories_id_owner (id, owner_id)`는 일정과 공유 범위가 "그 소유자의 카테고리"만 가리키게 하는 복합 외래 키의 대상이다.

### 3.8 schedules (일정)
**목적**: 일정 애그리거트. 반복 일정도 1행이며 회차는 저장하지 않는다(BR-27, Q-26). 목록 조회와 반복 일정 전체 판정을 SQL에서 하기 위한 파생 값을 함께 둔다([결정] Q-182, 아키텍처 7.3절).

| 컬럼 | 타입 | NULL | 기본값 | 설명 | 관련 BR·Q |
|---|---|---|---|---|---|
| id | uuid | N | uuidv7() | 등록 순서의 보조 정렬 키로도 쓴다 | Q-173 |
| owner_id | uuid | N | | 소유 회원 | BR-20 |
| category_id | uuid | N | | 소속 카테고리(같은 소유자의 것만, 복합 FK) | BR-11, BR-12 |
| title | text | N | | 1~100자 | BR-21, Q-10 |
| memo | text | Y | | 1~1,000자. 없으면 NULL | BR-21 |
| is_all_day | boolean | N | | 종일 일정 여부 | BR-22 |
| start_at / end_at | timestamptz | Y | | 시각 일정의 기간(반복은 첫 회차). BR-61로 정한 절대 시각 | BR-22, BR-61, Q-54 |
| start_date / end_date | date | Y | | 종일 일정의 기간(반복은 첫 회차) | BR-22, Q-08, Q-54 |
| recurrence_frequency | text | Y | | YEARLY / MONTHLY / WEEKLY / DAILY. NULL이면 단일 일정 | BR-28 |
| recurrence_weekdays | smallint | Y | | 매주 반복 요일 비트(일=1, 월=2, 화=4, … 토=64). WEEKLY일 때만 값 | BR-28, Q-28 |
| recurrence_until | date | Y | | 반복 종료일(그날 시작하는 회차까지). NULL이면 무기한 | BR-28, Q-27, Q-48 |
| is_recurring | boolean | N | | `recurrence_frequency IS NOT NULL`과 같은 값(CHECK). 완료 기록 외래 키의 대상 | BR-60, Q-182 |
| base_local_start / base_local_end | timestamp | Y | | 시각 반복 일정의 기준 현지 일시(반복 규칙의 현지 시각) | BR-28, BR-61, Q-111, Q-138, Q-182 |
| base_time_zone | text | Y | | 기준 현지 일시가 해석된 시간대(소유자 시간대 사본) | BR-06, Q-182 |
| series_last_end_at | timestamptz | Y | | [파생] 시각 반복의 마지막 회차 종료. 종료일 있을 때만 | BR-26, Q-111 |
| series_last_end_date | date | Y | | [파생] 종일 반복의 마지막 회차 종료일. 종료일 있을 때만 | BR-26 |
| occurrence_count | integer | Y | | [파생] 총 회차 수. 종료일 있을 때만 | BR-26 |
| matched_completion_count | integer | Y | | [파생] 현재 회차 집합과 일치하는 완료 기록 수. 반복 일정만 | BR-26, Q-138 |
| range_end_at | timestamptz | Y | 생성 컬럼 | 단일이면 `end_at`, 반복이면 `series_last_end_at`(무기한이면 NULL) | BR-26, BR-29, Q-173 |
| range_end_date | date | Y | 생성 컬럼 | 단일이면 `end_date`, 반복이면 `series_last_end_date` | BR-26, BR-29, Q-173 |
| completed_at | timestamptz | Y | | 단일 일정의 완료 표시 시각. 반복 일정은 NULL | BR-24, Q-20 |
| created_at | timestamptz | N | now() | 등록 시각(정렬 보조) | Q-173 |
| updated_at | timestamptz | N | now() | | |

- 기본 키: `pk_schedules (id)`. 외래 키: `fk_schedules_category_owner (category_id, owner_id) → categories(id, owner_id)`(NO ACTION, 카테고리 삭제 전에 일정을 '기본'으로 옮겨야 한다, BR-15).
- 소유자에서 회원으로의 무결성은 카테고리를 거쳐 보장되므로 `owner_id → members` 외래 키는 따로 두지 않는다.
- `uq_schedules_id_recurring (id, is_recurring)`는 반복 완료 기록이 반복 일정에만 달리게 하는 복합 외래 키의 대상이다(5.5절).

### 3.9 schedule_completions (반복 회차 완료 기록)
**목적**: 반복 일정의 완료된 회차 시작 일자 집합(BR-24, Q-32).

| 컬럼 | 타입 | NULL | 기본값 | 설명 | 관련 BR·Q |
|---|---|---|---|---|---|
| schedule_id | uuid | N | | 반복 일정 | BR-24 |
| occurrence_date | date | N | | 회차 시작 일자(소유자 현지 기준) | BR-24, Q-32, Q-138 |
| is_recurring | boolean | N | true | 항상 true(CHECK). 복합 외래 키용 | BR-60 |
| completed_at | timestamptz | N | now() | 완료 표시 시각(감사) | |

- 기본 키: `pk_schedule_completions (schedule_id, occurrence_date)`. 외래 키: `fk_schedule_completions_schedule (schedule_id, is_recurring) → schedules(id, is_recurring) ON DELETE CASCADE`(ON UPDATE NO ACTION).

### 3.10 share_requests (공유 요청)
**목적**: 공유 요청 애그리거트. 처리된 요청도 보낸 요청 목록에 계속 보이므로 남긴다(Q-89).

| 컬럼 | 타입 | NULL | 기본값 | 설명 | 관련 BR·Q |
|---|---|---|---|---|---|
| id | uuid | N | uuidv7() | | |
| requester_id | uuid | N | | 요청자 | BR-33, Q-44 |
| sharer_id | uuid | N | | 공유자(요청자와 다름) | BR-32 |
| message | text | N | | 1~200자 | BR-31, Q-13 |
| status | text | N | | PENDING / APPROVED / REJECTED / CANCELED / EXPIRED | 6.1, BR-36 |
| requested_at | timestamptz | N | | 요청 시각 | BR-35 |
| expires_at | timestamptz | N | | requested_at + 168시간(CHECK) | BR-35, Q-46 |
| processed_at | timestamptz | Y | | 상태가 PENDING을 벗어난 시각. EXPIRED는 `expires_at`과 같다 | BR-36, Q-185 |

- 기본 키: `pk_share_requests (id)`. 외래 키: `fk_share_requests_requester`, `fk_share_requests_sharer → members(id)`(NO ACTION).

### 3.11 shares (공유 관계)
**목적**: 공유 관계 애그리거트. 철회 기록은 이 행을 REVOKED로 남긴 것이다(BR-42, BR-46, Q-34).

| 컬럼 | 타입 | NULL | 기본값 | 설명 | 관련 BR·Q |
|---|---|---|---|---|---|
| id | uuid | N | uuidv7() | | |
| requester_id | uuid | N | | 요청자 | BR-42 |
| sharer_id | uuid | N | | 공유자 | BR-42 |
| status | text | N | | ACTIVE / REVOKED | 6.2 |
| started_at | timestamptz | N | | 관계 생성(승인) 시각 | BR-43 |
| revoked_at | timestamptz | Y | | 철회 시각. REVOKED일 때만 값 | BR-46, Q-174 |
| revoke_reason | text | Y | | SHARER_CANCELED / REQUESTER_RELEASED / SCOPE_EMPTIED / MEMBER_WITHDRAWN. REVOKED일 때만 값 | BR-46, Q-45 |
| updated_at | timestamptz | N | now() | 범위 교체·철회 때 갱신 | |

- 기본 키: `pk_shares (id)`. 외래 키: `fk_shares_requester`, `fk_shares_sharer → members(id)`(NO ACTION).
- `uq_shares_id_sharer_status (id, sharer_id, status)`는 공유 범위 행의 복합 외래 키 대상이다(3.12절).

### 3.12 share_scope_categories (공유 범위)
**목적**: ACTIVE 공유 관계에 포함된 공유자의 카테고리 집합(ShareScope).

| 컬럼 | 타입 | NULL | 기본값 | 설명 | 관련 BR·Q |
|---|---|---|---|---|---|
| share_id | uuid | N | | 공유 관계 | BR-43 |
| sharer_id | uuid | N | | 공유자. 관계의 공유자이자 카테고리 소유자여야 한다(복합 FK 2개) | BR-37 |
| share_status | text | N | 'ACTIVE' | 항상 ACTIVE(CHECK). 관계가 ACTIVE일 때만 범위 행이 있게 하는 복합 FK용 | Q-183 |
| category_id | uuid | N | | 공유자의 카테고리 | BR-37, BR-41 |

- 기본 키: `pk_share_scope_categories (share_id, category_id)`.
- 외래 키: `fk_share_scope_categories_share (share_id, sharer_id, share_status) → shares(id, sharer_id, status) ON DELETE CASCADE`(ON UPDATE NO ACTION), `fk_share_scope_categories_category (category_id, sharer_id) → categories(id, owner_id)`(NO ACTION, 카테고리 삭제 전에 공유 처리가 먼저 범위를 빼야 한다, BR-16).

### 3.13 작업 큐 테이블 (라이브러리 소유)
River(ADR-07)가 만드는 `river_` 접두사 테이블(`river_job`, `river_leader`, `river_queue`, `river_migration` 등)은 River 소유다. 구조는 River 버전이 정하며 River의 마이그레이터(`rivermigrate`)로만 만들고 바꾼다(10.1절). 이 문서의 DDL에 넣지 않고 업무 테이블에서 참조하지 않는다. 이 문서가 정하는 것은 작업 인자 규칙(7.6절)과 보존(6.4절, 7.7절)뿐이다.

---

## 4. 제약과 무결성

### 4.1 유일성·부분 유일 인덱스

| 이름 | 대상 | 조건 | 지키는 규칙 |
|---|---|---|---|
| uq_members_login_id | members(login_id) | 전체(인증 대기·탈퇴 포함) | BR-02, Q-93 |
| uq_members_active_email_key | members(email_key) | `status = 'ACTIVE'` | BR-08, Q-99, Q-104 |
| uq_member_links_current | member_links(member_id, purpose) | 미사용·미대체 | BR-09, BR-51, BR-53(최신 링크 1개) |
| uq_member_links_token_hash | member_links(token_hash) | 전체(NULL 여러 개 허용) | NFR-28(해시로 찾기) |
| uq_refresh_tokens_current | refresh_tokens(session_id) | `rotated_at IS NULL` | NFR-23(세션당 현재 토큰 1개) |
| uq_refresh_tokens_token_hash | refresh_tokens(token_hash) | 전체 | ADR-10 |
| uq_categories_owner_name_key | categories(owner_id, name_key) | 전체 | BR-14, Q-39 |
| uq_categories_owner_default | categories(owner_id) | `is_default` | BR-10 |
| uq_share_requests_pending_pair | share_requests(requester_id, sharer_id) | `status = 'PENDING'` | BR-33, Q-44 |
| uq_shares_active_pair | shares(requester_id, sharer_id) | `status = 'ACTIVE'` | BR-42, Q-34 |
| uq_categories_id_owner, uq_schedules_id_recurring, uq_shares_id_sharer_status | 복합 FK 대상 | 전체 | 4.3절 |

- **대소문자 무시 유일성**([결정] Q-181): 입력한 표기(`email`, `name`)를 그대로 저장하고, `translate(값, 'A…Z', 'a…z')`로 ASCII 영문만 소문자로 바꾼 STORED 생성 컬럼(`email_key`, `name_key`)에 유일 인덱스를 건다. `lower()`처럼 로캘에 따라 다른 문자를 접지 않으므로 "영문 대소문자만 무시"(BR-14, Q-104)와 정확히 같고, 정규화 값이 원래 값과 어긋날 수 없다. 앞뒤 공백 제거는 저장 전에 도메인 계층이 한다. 조회할 때 비교 키는 도메인 계층이 같은 규칙으로 만들어 넘긴다.
- **기한 지난 행**(ADR-04): 부분 유일 인덱스는 저장된 상태로 판정하므로, 기한이 지났지만 아직 상태가 바뀌지 않은 대기 요청과 인증 대기 가입이 새 쓰기를 막을 수 있다. 새 요청 생성은 같은 쌍의 기한 지난 대기 요청을 EXPIRED로, 가입은 같은 식별자의 기한 지난 인증 대기 가입을 삭제로 같은 트랜잭션에서 먼저 확정한다(9.2절).

### 4.2 CHECK

| 이름(요약) | 내용 | 관련 |
|---|---|---|
| ck_members_login_id_format | `^[a-z0-9_]{4,20}$` | Q-82 |
| ck_members_status / ck_members_status_fields | 상태 값, 상태별 필수·NULL 컬럼 | BR-07, BR-09, Q-183 |
| ck_members_email_length, ck_members_display_name_length, ck_members_time_zone_length | 3~254자, 1~30자, 1~64자(`char_length`는 코드 포인트 수) | Q-104, BR-03, Q-85 |
| ck_members_password_hash_format | `$argon2id$`로 시작(평문 저장 방지) | NFR-21, ADR-11 |
| ck_member_links_purpose / _target_email / _lifetime / _single_end / _token_hash_length | 용도 값, EMAIL_CHANGE만 새 주소, 30분·24시간, 사용과 대체 중 하나만, 32바이트 | BR-09, BR-51, BR-53, NFR-28 |
| ck_refresh_tokens_lifetime | 336시간(14일) | NFR-23 |
| ck_categories_name_length, ck_categories_default_name | 1~20자, 기본 카테고리 이름 '기본' 고정 | BR-13, BR-10 |
| ck_schedules_title_length, ck_schedules_memo_length | 1~100자, 1~1,000자 | BR-21 |
| ck_schedules_period_shape | 종일이면 날짜만, 시각이면 일시만 | BR-22 |
| ck_schedules_period_order_at / _date | 시작 ≤ 종료 | BR-22, Q-11 |
| ck_schedules_frequency, ck_schedules_weekdays_presence, ck_schedules_weekdays_range | 4종 주기, 요일은 매주만, 1~127 | BR-28 |
| ck_schedules_weekly_includes_start_all_day | 종일 매주 반복은 시작일 요일 포함 | BR-28, Q-28 |
| ck_schedules_until_requires_recurrence, ck_schedules_until_after_start_all_day | 종료일은 반복에만, 종일 반복은 종료일 ≥ 시작일 | BR-28, Q-70 |
| ck_schedules_is_recurring, ck_schedules_base_local_*, ck_schedules_series_*, ck_schedules_occurrence_count, ck_schedules_matched_completion_count | 파생·기준 값이 있어야 할 때만 있고 범위가 맞음 | Q-182 |
| ck_schedules_completed_single, ck_schedule_completions_recurring | 단일 완료는 단일 일정에만, 회차 완료는 반복 일정에만 | BR-24, BR-60 |
| ck_share_requests_not_self, ck_shares_not_self | 요청자 ≠ 공유자 | BR-32 |
| ck_share_requests_message_length | 1~200자 | BR-31 |
| ck_share_requests_expires_at | requested_at + 168시간 | BR-35, Q-46 |
| ck_share_requests_processed_presence / _processed_before_expiry / _expired_at_deadline | 처리 시각은 PENDING이 아닐 때만, 승인·거절·취소는 기한 전에만, 만료 처리 시각 = 기한 | BR-35, BR-36, AC-62, Q-185 |
| ck_shares_status, ck_shares_revoke_reason, ck_shares_revocation_fields, ck_shares_revoked_after_start | 상태 값, 사유 4종, 철회 시각·사유는 REVOKED일 때만 | BR-42, BR-46, Q-45 |
| ck_share_scope_categories_active | 범위 행은 ACTIVE 관계에만 | Q-183 |

- 시각 일정의 반복 종료일 ≥ 시작 일자, 시작일 요일 포함은 CHECK로 두지 않는다. 시간대 변경 뒤 기준 현지 일자가 바뀌어도 다시 검증하지 않기 때문이다(BR-06, Q-138, Q-141). 저장(등록, BR-60이 적용되는 수정) 때 도메인 계층이 검사한다.
- 기한 CHECK의 간격은 일(day) 단위가 아니라 시간 단위(`'168 hours'`, `'336 hours'`)로 쓴다. `timestamptz + '7 days'`는 세션 시간대의 DST에 따라 168시간이 아닐 수 있다([결정] Q-185).

### 4.3 외래 키와 삭제 동작

| 외래 키 | 삭제 동작 | 이유 |
|---|---|---|
| member_links, mail_send_records, auth_sessions → members | CASCADE | 미인증 가입 삭제(BR-50)에서 함께 지운다. 활성·탈퇴 회원 행은 지우지 않으므로 업무 데이터에 영향이 없다 |
| refresh_tokens → auth_sessions | CASCADE | 세션 폐기 = 세션 행 삭제(Q-184) |
| categories, share_requests, shares → members | NO ACTION | 업무 데이터는 회원 행 삭제로 연쇄 삭제되지 않게 막는다. 탈퇴는 회원 행을 남기고(Q-183), 삭제되는 인증 대기 가입은 업무 데이터를 갖지 않는다(Q-100, BR-30) |
| schedules (category_id, owner_id) → categories(id, owner_id) | NO ACTION | 소속 일정을 '기본'으로 옮긴 뒤에만 삭제된다(BR-15). 일정은 같은 소유자의 카테고리에만 속한다(BR-12, BR-20) |
| schedule_completions (schedule_id, is_recurring) → schedules(id, is_recurring) | CASCADE / ON UPDATE NO ACTION | 일정 삭제 시 함께 삭제. 반복을 단일로 바꾸려면 완료 기록을 먼저 지워야 한다(BR-60) |
| share_scope_categories (share_id, sharer_id, share_status) → shares(id, sharer_id, status) | CASCADE / ON UPDATE NO ACTION | 범위 행은 관계의 공유자 카테고리만 가리키고, 관계를 REVOKED로 바꾸려면 범위 행을 먼저 지워야 한다(Q-183) |
| share_scope_categories (category_id, sharer_id) → categories(id, owner_id) | NO ACTION | 공유자 자신의 카테고리만 범위에 들어간다(BR-37). 카테고리 삭제는 범위 처리(BR-16) 뒤에만 된다 |

### 4.4 규칙 ID → 제약 대응표

입력 문서가 DB 제약으로 보장하라고 한 규칙(NFR-14, Q-55, Q-93, Q-99, Q-104, 아키텍처 7.4절)은 ●, 이 문서가 두 겹 방어로 더한 것은 ○로 표시한다.

| 규칙 | 근거 문서 | 제약 | 위반 시(SQLSTATE → 도메인 오류) |
|---|---|---|---|
| ● 로그인 식별자 시스템 전체 유일(인증 대기·탈퇴 포함), 재사용 불가 | BR-02, Q-93, NFR-14, 아키텍처 7.4 | uq_members_login_id | 23505 → 사용할 수 없는 식별자 |
| ● 활성 회원 이메일 유일(대소문자 무시) | BR-08, Q-99, Q-104, NFR-14 | uq_members_active_email_key | 23505 → 가입·변경 인증 실패(요청 시점은 BR-54로 처리, 제약에 닿지 않음) |
| ● 카테고리명 회원 내 유일(대소문자 무시) | BR-14, Q-55, NFR-14 | uq_categories_owner_name_key | 23505 → 이름 중복 |
| ● 쌍당 대기 요청 1건 | BR-33, Q-55, NFR-14 | uq_share_requests_pending_pair | 23505 → 이미 대기 중인 요청 |
| ● 쌍당 ACTIVE 관계 1개 | BR-42, Q-55, NFR-14 | uq_shares_active_pair | 23505 → 동시 승인 중 하나만 성공(AC-60) |
| ● 대기 상태에서만 처리 | BR-36, AC-60, 아키텍처 7.4 | 조건부 갱신(6.2절) + ck_share_requests_processed_before_expiry | 바뀐 행 0건 → 이미 처리됨 / 23514 → 만료됨 |
| ● 승인과 카테고리 삭제 경쟁 | AC-60, 아키텍처 7.4 | fk_share_scope_categories_category + 행 잠금(9.2절) | 23503 → 삭제된 카테고리 포함, 승인 거부 |
| ● 메일 요청 제한 | Q-106, Q-110, 아키텍처 7.4 | 회원 행 잠금 + mail_send_records 개수(7.4절) | 제약 아님. 같은 안내·미발송 또는 "잠시 뒤" |
| ○ 공유 요청 7일 만료 | BR-35, Q-46 | ck_share_requests_expires_at, ck_share_requests_processed_before_expiry, ck_share_requests_expired_at_deadline | 23514 |
| ○ 자기 자신에게 요청 불가 | BR-32 | ck_share_requests_not_self, ck_shares_not_self | 23514 |
| ○ 요청 메시지 1~200자 | BR-31 | ck_share_requests_message_length | 23514 |
| ○ 승인 범위는 공유자 자신의 카테고리 | BR-37 | fk_share_scope_categories_category, fk_share_scope_categories_share | 23503 |
| ○ REVOKED는 범위가 없고 철회 시각·사유가 있다 | BR-46, Q-45, Q-183 | ck_shares_revocation_fields, ck_share_scope_categories_active + ON UPDATE NO ACTION | 23514, 23503(구현 결함) |
| ○ 기본 카테고리 회원당 1개, 이름 고정 | BR-10 | uq_categories_owner_default, ck_categories_default_name | 23505, 23514 |
| ○ 카테고리명 1~20자 | BR-13 | ck_categories_name_length | 23514 |
| ○ 일정은 소유자 자신의 카테고리에만 | BR-12, BR-20 | fk_schedules_category_owner | 23503 |
| ○ 카테고리 삭제 시 일정 이동 선행 | BR-15 | fk_schedules_category_owner(NO ACTION) | 23503(구현 결함) |
| ○ 제목·메모 길이 | BR-21 | ck_schedules_title_length, ck_schedules_memo_length | 23514 |
| ○ 기간 형식과 시작 ≤ 종료 | BR-22, Q-11 | ck_schedules_period_shape, ck_schedules_period_order_at, ck_schedules_period_order_date | 23514 |
| ○ 반복 주기·요일·종료일 형식 | BR-28, Q-27, Q-28, Q-70 | ck_schedules_frequency, ck_schedules_weekdays_*, ck_schedules_until_*, ck_schedules_weekly_includes_start_all_day | 23514 |
| ○ 완료 기록 단위(단일/회차)와 반복 해제 시 기록 삭제 | BR-24, BR-60 | ck_schedules_completed_single, fk_schedule_completions_schedule(ON UPDATE NO ACTION) | 23514, 23503(구현 결함) |
| ○ 표시 이름 1~30자 | BR-03 | ck_members_display_name_length | 23514 |
| ○ 탈퇴 회원은 로그인 식별자만 남김 | BR-07, NFR-27, Q-72 | ck_members_status_fields | 23514(구현 결함) |
| ○ 링크 유효 시간·1회용·최신 1개 | BR-09, BR-51, BR-53, Q-101 | ck_member_links_lifetime, ck_member_links_single_end, uq_member_links_current | 23514, 23505 |

- 23505·23514·23503은 `platform/db`가 제약 이름으로 도메인 오류에 매핑한다(아키텍처 7.4절). "구현 결함"으로 적은 것은 정상 흐름에서는 생기지 않으며, 생기면 규칙 위반으로 응답하지 않고 경보 대상 오류로 다룬다. 매핑 표의 응답 형식은 API 설계 단계에서 정한다.

### 4.5 제약으로 보장하지 못하는 규칙과 보장 방식

| 규칙 | 제약으로 못 하는 이유 | 보장 방식 |
|---|---|---|
| 상태 전이(대기에서만 처리 BR-36, REVOKED 되돌릴 수 없음 BR-42) | CHECK는 이전 값을 모른다 | 조건부 갱신 `UPDATE … WHERE status = '<기대 상태>'`, 바뀐 행 0건이면 이미 처리됨(6.2절) |
| ACTIVE 관계의 범위 1개 이상(BR-37, BR-47) | 여러 행에 걸친 조건 | 승인은 관계와 범위를 한 트랜잭션에 넣고, 범위를 빼는 트랜잭션은 남은 범위가 0이면 같은 트랜잭션에서 철회한다. 정합성 점검 쿼리를 주기 작업에 둔다(10.5절 #1) |
| 기본 카테고리 삭제·이름 변경 불가(BR-10) | 이름은 CHECK로 고정되지만 삭제는 탈퇴 때 허용해야 한다 | 카테고리 삭제 유스케이스가 `is_default = false` 조건으로만 지운다. 탈퇴만 기본 카테고리를 지운다 |
| 활성 회원은 기본 카테고리를 가진다(BR-10, Q-100) | 다른 테이블의 행 존재 | 가입 인증 트랜잭션에서 활성화와 기본 카테고리 생성을 함께 한다(아키텍처 5.5절) |
| 공유 대상은 활성 회원(BR-30), 탈퇴와 새 요청·승인의 경쟁 | 다른 행의 상태 | 요청 생성·승인 트랜잭션이 상대 회원 행을 `FOR SHARE`로 잠근 뒤 ACTIVE인지 확인(9.2절) |
| 시각 반복의 시작일 요일 포함, 종료일 ≥ 시작일, 회차 비겹침(BR-28) | 시간대 변경 뒤 다시 검증하지 않음(Q-141), 회차 계산 필요 | 저장(등록, BR-60이 적용되는 수정) 때 도메인 계층이 기준 현지 일시로 검사(Q-111 (3)) |
| 완료 기록 정리(BR-60)와 확인 수 재검사(Q-139) | 회차 계산 필요 | 일정 행 `FOR UPDATE` 후 지울 기록 수를 다시 계산·비교하고 같은 트랜잭션에서 삭제(9.2절) |
| 파생 값(판정 구간, 총 회차 수, 일치 완료 수)의 정확성 | 회차 계산 필요 | 일정 저장, 완료 표시·해제, 시간대 변경 트랜잭션에서 다시 계산(5.4절). 표본 재계산 점검을 시험·운영 점검에 둔다 |
| 링크 유효성(만료·사용·대체, BR-09, BR-53) | 현재 시각 비교 | 사용 처리 조건부 갱신 `… AND used_at IS NULL AND superseded_at IS NULL AND expires_at > $now` |
| 미인증 가입 7일 삭제(BR-50), 요청 7일 만료(BR-35)의 저장 | 시각 경과는 쓰기 없이 생긴다 | 판정은 매 조회·쓰기에서 시각 비교, 저장은 주기 작업(ADR-04, Q-134, 6.3절) |
| 이메일 사용 중 안내(BR-54)와 응답 구별 방지(NFR-29) | 요청 시점 판정은 제약 대상 아님(Q-99) | 활성 회원 이메일 조회 후 분기. 두 분기의 DB 작업 수를 맞춤(아키텍처 7.6절, 7.4절) |
| 소유자만 변경(BR-20), 공유 범위로만 조회(BR-40, BR-41) | 권한은 요청자 기준 | 모든 쿼리 조건에 소유자 ID 또는 보는 회원의 ACTIVE 범위를 넣는다(8장, NFR-26) |
| 로그인 실패 잠금(NFR-22), 메일 요청 제한(Q-106, Q-110) | 이동 창 개수 | 7.4절, 7.5절의 잠금·원자적 갱신 |

---

## 5. 시간과 반복 데이터 표현

### 5.1 시각 일정과 종일 일정

| 구분 | 저장 컬럼 | 의미 |
|---|---|---|
| 시각 일정 | `start_at`, `end_at` (timestamptz) | BR-61로 정한 절대 시각(Q-54). 반복이면 일정의 기간 = 첫 회차(Q-141) |
| 종일 일정 | `start_date`, `end_date` (date) | 시간대 변환 없는 날짜(Q-08). 시작일 00:00 ~ 종료일 24:00 |
| 길이 0 일정 | `start_at = end_at` | 허용(BR-22, Q-111 (1)의 03:30 ~ 03:30). 조회 포함 기준은 8.2절(Q-66) |

- 시각 일정의 현지 시각 해석(없는 시각은 건너뛴 폭만큼 뒤, 두 번 있으면 앞)과 단일 일정 거부(Q-111 (1))는 저장 전에 백엔드 `localtime`이 한다(ADR-06). DB에는 정해진 결과만 들어간다.
- DB 세션 시간대는 UTC로 고정하고(pgx 연결 매개변수 `TimeZone=UTC`), 업무 계산에 PostgreSQL의 시간대 변환을 쓰지 않는다. 예외는 목록 정렬 키 하나다([가정] A-91, 8.2절).

### 5.2 시간대
- 회원 시간대는 `members.time_zone`에 IANA 이름을 받은 그대로 저장한다(Q-136). 읽을 수 있는 이름인지는 Go 내장 tzdata로 검증하므로(아키텍처 7.3절) DB는 길이만 검사한다. `pg_timezone_names`와 대조하지 않는다(PostgreSQL과 Go의 tzdata 버전이 다를 수 있다).
- 공유받은 일정은 보는 회원의 시간대로 변환해 보여 주므로(BR-05) 일정에는 표시용 시간대를 저장하지 않는다.

### 5.3 반복 규칙 컬럼([결정] Q-182)

| 요소 | 컬럼 | 저장 방식 |
|---|---|---|
| 주기 | recurrence_frequency | 4종 문자열, NULL = 단일 일정 |
| 매주 반복 요일 | recurrence_weekdays | 요일 비트 합(일 1, 월 2, 화 4, 수 8, 목 16, 금 32, 토 64) |
| 종료 조건 | recurrence_until | NULL = 무기한(NONE), 날짜 = 종료일 지정(UNTIL_DATE). 종료일에 시작하는 회차 포함(Q-48) |
| 기준 현지 일시 | base_local_start, base_local_end (timestamp) | 시각 반복만. 회차 계산과 회차 비겹침 판정(BR-28, Q-111 (3))의 기준인 "반복 규칙의 현지 시각" |
| 기준 시간대 | base_time_zone | 기준 현지 일시가 해석된 시간대. 항상 소유자의 현재 시간대와 같게 유지한다 |

- **기준 현지 일시를 따로 두는 이유**: 첫 회차의 입력 시각이 DST로 존재하지 않으면 `start_at`은 밀린 시각(예: 뉴욕 2027-03-14 02:30 입력 → 03:30 EDT)이지만, 이후 회차는 입력한 현지 시각(02:30)으로 계산해야 한다(Q-111 (2), Q-112, PRD AC-79). `start_at`만으로는 02:30을 되살릴 수 없으므로 입력한 현지 시작·종료 일시를 저장한다.
- 반복 종일 일정은 `start_date`/`end_date`가 그대로 기준이므로 기준 현지 일시를 두지 않는다.
- 월말 보정(Q-29)은 기준 일자(`base_local_start`의 일 또는 `start_date`의 일)로 회차마다 계산하며 따로 저장하지 않는다.

### 5.4 반복 일정 파생 값([결정] Q-182, 아키텍처 7.3절)

| 컬럼 | 값 | 다시 계산하는 때 |
|---|---|---|
| series_last_end_at / series_last_end_date | 마지막 회차의 종료(시각 반복은 Q-111 (2)로 늘어난 종료 포함). 종료일이 있을 때만 | 일정 저장, 시간대 변경(시각 반복) |
| occurrence_count | 총 회차 수. 종료일이 있을 때만 | 일정 저장, 시간대 변경(시각 반복) |
| matched_completion_count | 현재 회차 시작 일자 집합과 일치하는 완료 기록 수 | 일정 저장, 완료 표시·해제, 시간대 변경(시각 반복) |
| range_end_at / range_end_date (생성 컬럼) | 단일이면 종료, 반복이면 마지막 회차 종료(무기한이면 NULL) | 자동 |

- 첫 회차 시작은 일정 기간의 시작(`start_at`, `start_date`) 그대로다(Q-141).
- 목록의 반복 일정 전체 판정(BR-26)은 "현재 ≥ 마지막 회차 종료이고 `matched_completion_count = occurrence_count`이면 완료"로 SQL에서 한다. 완료 기록 전체 수가 아니라 일치하는 수를 쓰는 이유는 시간대 변경 뒤 일치하지 않는 기록이 판정에 쓰이지 않기 때문이다(BR-06, Q-138).
- 무기한 반복은 마지막 회차가 없어 판정 구간이 끝나지 않는다. `matched_completion_count`는 유지하되 판정에는 쓰지 않는다.

### 5.5 완료 기록
- 단일 일정: `schedules.completed_at`(NULL = 미완료). 해제는 NULL로 되돌린다(BR-24).
- 반복 일정: `schedule_completions`의 (일정, 회차 시작 일자) 행. 해제는 행 삭제(BR-24, Q-32).
- 반복 ↔ 단일 전환(BR-60): 반복 → 단일은 완료 기록을 모두 지운 뒤에만 `is_recurring`을 false로 바꿀 수 있다(외래 키 ON UPDATE NO ACTION이 강제). 단일 → 반복은 `completed_at`을 NULL로 해야 한다(`ck_schedules_completed_single`이 강제).
- 기간·반복 규칙 수정 시 새 회차와 일치하지 않는 기록 삭제와 확인 수 재검사(BR-60, Q-113, Q-139)는 9.2절의 트랜잭션으로 한다.

### 5.6 DST와 시간대 변경에 필요한 저장 값

| 상황 | 필요한 저장 값 | 처리 |
|---|---|---|
| 단일 일정 입력 시각이 없음(Q-111 (1)) | `start_at`, `end_at`(정한 결과) | 저장 전 `localtime`이 정하고 BR-22 검사. 원래 입력값은 저장하지 않는다 |
| 반복 회차 시작이 밀림(Q-111 (2)) | `base_local_start`, `base_local_end`, `base_time_zone` | 조회 때 회차마다 기준 현지 일시를 해석하고 밀린 폭만큼 종료를 늦춘다. 판정 구간(`series_last_end_at`)은 늘어난 종료를 반영한다 |
| 회차 비겹침(BR-28, Q-111 (3)) | `base_local_start`, `base_local_end`, 반복 규칙 | 저장 때 현지 값으로만 판정. DB 제약 없음 |
| 드래그 이동(BR-23) | `start_at`, `end_at`, 소유자 시간대 | 현지 시작·종료를 같은 만큼 옮겨 다시 해석. 단일 일정만이라 기준 현지 일시가 필요 없다 |
| 회원 시간대 변경(BR-06, Q-138) | `members.time_zone`, 시각 반복 일정의 `base_*`와 파생 값 | 같은 트랜잭션에서 그 회원의 시각 반복 일정마다 `base_local_start/end`를 `start_at`/`end_at`을 새 시간대로 바꾼 현지 일시로, `base_time_zone`을 새 시간대로 바꾸고 파생 값 4개를 다시 계산한다. 요일 집합과 완료 기록은 바꾸지 않는다. 단일 일정과 종일 일정은 바꾸지 않는다 |
| 시간대 변경 뒤 시작일 요일이 요일 집합에 없음(Q-141) | 바꾸지 않음 | 일정 기간(`start_at`~`end_at`)이 첫 회차로 남는다. 이후 회차는 요일 집합으로 계산 |

- `base_time_zone`은 `members.time_zone`의 사본이다(비정규화). 회원 시간대를 바꾸는 트랜잭션만 둘을 함께 바꾸며, `base_time_zone <> members.time_zone`인 행은 결함이므로 정합성 점검 쿼리로 찾는다. 사본을 두는 이유는 파생 값이 어느 시간대 기준으로 계산되었는지 행만 보고 알 수 있게 하고, 시간대 변경 처리를 다시 실행해도 같은 결과가 나오게 하려는 것이다.
- 첫 회차가 DST로 밀린 시각 반복 일정의 시간대를 바꾸면 기준 현지 일시는 밀린 절대 시각(03:30 EDT)을 새 시간대로 바꾼 값이 된다([가정] A-93).

---

## 6. 상태, 만료, 삭제

### 6.1 상태 컬럼

| 애그리거트 | 상태 컬럼 | 값 | 부가 컬럼 |
|---|---|---|---|
| Member | members.status | PENDING_VERIFICATION, ACTIVE, WITHDRAWN | registered_at, activated_at, withdrawn_at |
| ShareRequest | share_requests.status | PENDING, APPROVED, REJECTED, CANCELED, EXPIRED | requested_at, expires_at, processed_at |
| Share | shares.status | ACTIVE, REVOKED | started_at, revoked_at, revoke_reason |
| Schedule | (저장 안 함) | 진행 상태는 계산(BR-25, BR-26) | completed_at, schedule_completions |

### 6.2 상태 전이의 저장 방식
모든 전이는 기대 상태를 조건에 넣은 조건부 갱신으로 한다. 바뀐 행이 0건이면 이미 다른 요청이 처리한 것이다(AC-60). `$now`는 애플리케이션 시계 값이다(Q-185).

| 전이 | 갱신 조건과 값 | 관련 |
|---|---|---|
| 가입 인증(PENDING_VERIFICATION → ACTIVE) | `WHERE id = $m AND status = 'PENDING_VERIFICATION' AND registered_at > $now - interval '168 hours'` → `status = 'ACTIVE', activated_at = $now`. 활성 이메일 중복이면 uq_members_active_email_key 위반 | BR-08, BR-09, BR-50 |
| 탈퇴(ACTIVE → WITHDRAWN) | `WHERE id = $m AND status = 'ACTIVE'` → 6.4절의 값 | BR-07 |
| 요청 승인·거절·취소(PENDING → APPROVED/REJECTED/CANCELED) | `WHERE id = $r AND status = 'PENDING' AND expires_at > $now` → `processed_at = $now` | BR-34, BR-36, AC-62 |
| 요청 만료(PENDING → EXPIRED) | `WHERE status = 'PENDING' AND expires_at <= $now` → `processed_at = expires_at` | BR-35, Q-134 |
| 탈퇴에 따른 요청 취소 | `WHERE (requester_id = $m OR sharer_id = $m) AND status = 'PENDING'` → 기한 전이면 CANCELED, 기한이 지났으면 EXPIRED(`processed_at = expires_at`) | BR-07 |
| 관계 생성(→ ACTIVE) | INSERT. 같은 쌍 ACTIVE가 있으면 uq_shares_active_pair 위반 | BR-42, Q-34 |
| 범위 교체(ACTIVE → ACTIVE) | 관계 행 `FOR UPDATE` 후 범위 행 전체 삭제·새 집합 삽입, `updated_at` 갱신 | BR-43 |
| 철회(ACTIVE → REVOKED) | 범위 행 삭제 후 `WHERE id = $s AND status = 'ACTIVE'` → `revoked_at = $now, revoke_reason = $reason` | BR-44~BR-47 |

### 6.3 만료와 미인증 가입 삭제(ADR-04)

| 대상 | 판정에 쓰는 컬럼 | 주기 작업과 인덱스 |
|---|---|---|
| 공유 요청 7일 만료(BR-35) | `status = 'PENDING' AND expires_at <= $now`이면 만료로 보인다 | 5분마다 EXPIRED로 저장(`processed_at = expires_at`). `ix_share_requests_pending_expires (expires_at) WHERE status = 'PENDING'` |
| 미인증 가입 7일 삭제(BR-50) | `status = 'PENDING_VERIFICATION' AND registered_at <= $now - interval '168 hours'`이면 없는 것으로 본다 | 15분마다 행 삭제(링크·발송 기록은 CASCADE). `ix_members_pending_registered_at (registered_at) WHERE status = 'PENDING_VERIFICATION'`. 지연 최대 1시간(Q-134) |

- 만료 처리 시각을 작업 실행 시각이 아니라 `expires_at`으로 저장해, 작업이 늦어도 기록되는 결과가 같다(Q-134, Q-185).
- 미인증 가입은 카테고리·일정·공유 데이터를 갖지 않으므로(Q-100, BR-30) 업무 테이블의 NO ACTION 외래 키에 걸리지 않는다.

### 6.4 탈퇴 처리 때 지우는 데이터와 남기는 데이터([결정] Q-183)

| 데이터 | 처리 | 근거 |
|---|---|---|
| members 행 | **남김**: id, login_id, status = WITHDRAWN, withdrawn_at, updated_at. **NULL로 지움**: email(→ email_key도 NULL), display_name, password_hash, time_zone, registered_at, activated_at | BR-02, BR-07, NFR-27, Q-72 |
| schedules, schedule_completions, categories(기본 포함) | 삭제 | BR-07 |
| shares(요청자 또는 공유자) | **남김**: ACTIVE는 REVOKED(MEMBER_WITHDRAWN)로 바꾸고 범위 행은 삭제. 이미 REVOKED인 기록은 그대로 | BR-07, BR-46, Q-45 |
| share_requests(보냄·받음) | **남김**: PENDING은 CANCELED(기한 지났으면 EXPIRED). 처리된 요청과 메시지는 그대로 | BR-07, Q-89, [가정] A-92 |
| member_links, mail_send_records, auth_sessions(→ refresh_tokens) | 삭제 | NFR-25, NFR-27 |
| login_failures(그 로그인 식별자) | 삭제 | NFR-27 |
| River 대기 작업 | 그 회원 ID를 인자로 가진 대기 메일 작업 취소. 완료·취소된 작업 행은 River 보존 설정(24시간)으로 지워진다 | 아키텍처 5.5절, ADR-07 |

- 남는 행에서 다른 회원이 보는 것은 상대가 탈퇴했다는 사실뿐이다. 화면은 `status = 'WITHDRAWN'`(표시 이름 NULL)인 상대를 '탈퇴한 회원'으로 표기한다(BR-07, AC-10).
- 미인증 가입 삭제는 탈퇴와 달리 회원 행 자체를 지워 로그인 식별자와 이메일을 다시 쓸 수 있게 한다(BR-50).

---

## 7. 인증·보안 데이터

### 7.1 비밀번호 해시
`members.password_hash`에 argon2id PHC 문자열(파라미터·솔트 포함, 예 `$argon2id$v=19$m=19456,t=2,p=1$…`)을 저장한다(ADR-11). 파라미터를 올리면 다음 로그인 때 다시 해시해 같은 컬럼을 바꾼다. `ck_members_password_hash_format`이 평문 저장을 막는다(NFR-21).

### 7.2 세션과 Refresh Token 회전([결정] Q-184)

| 동작 | 데이터 처리 |
|---|---|
| 로그인 | `auth_sessions` 1행 + `refresh_tokens` 1행(현재 토큰) |
| 갱신(회전) | 해시로 토큰 행을 `SELECT … FOR UPDATE`. 현재 토큰이고 만료 전이면 `rotated_at = $now`로 바꾸고 새 토큰 행을 넣는다. 같은 토큰의 동시 갱신은 행 잠금으로 직렬화되어 뒤의 요청은 회전된 토큰을 보게 된다 |
| 재사용 감지 | `rotated_at`이 있고 만료 전인 토큰이 오면 그 세션 행을 삭제(토큰 모두 CASCADE 삭제)(Q-78) |
| 로그아웃 | 현재 세션 행 삭제(Q-79) |
| 비밀번호 변경 | 그 회원의 현재 세션 외 세션 행 삭제(Q-79) |
| 비밀번호 재설정, 탈퇴 | 그 회원의 세션 행 모두 삭제(Q-79) |

- 회전된 토큰 행을 만료까지 남기는 이유는 재사용 감지 때문이다. 만료가 지나면 재사용이어도 단순 만료로 거부되므로 지워도 된다.
- 세션 단위 폐기를 "폐기 표시"가 아니라 삭제로 하므로, 폐기된 세션의 토큰은 "알 수 없는 토큰"이 되어 갱신에 실패한다(NFR-25). 폐기 사유의 감사는 로그(아키텍처 7.11절)에 남긴다.
- Access Token은 저장하지 않는다. 탈퇴 회원 요청 거부는 매 요청 `members` 기본 키 조회로 한다(아키텍처 7.1절).

### 7.3 인증·재설정 링크
- 레코드 1개 = 링크 1개(`member_links`). 요청 트랜잭션은 같은 회원·용도의 살아 있는 링크에 `superseded_at = $now`를 넣고 새 레코드를 만든다(Q-101, Q-109). 이메일 사용 중 안내(BR-54)로 처리된 다시 보내기·이메일 변경은 이전 링크만 대체하고 새 레코드를 만들지 않는다(Q-108, Q-109).
- `token_hash`는 워커가 발송 직전에 레코드가 아직 살아 있고 만료 전인지 확인한 뒤 기록한다. 재시도마다 새 값으로 덮어써 앞선 시도의 값은 쓸 수 없다(Q-131). 평문 링크 값은 어느 테이블에도, 작업 인자에도 없다(NFR-28).
- 사용은 조건부 갱신으로 1회만 성공한다. 비밀번호 재설정 링크는 비밀번호가 실제로 바뀌는 트랜잭션에서만 `used_at`을 넣는다(Q-107).

### 7.4 메일 요청 제한 기록
세는 기준 계정 행(`members`)을 `FOR UPDATE`로 잠근 뒤 최근 60분 기록을 세고, 한도 안이면 작업 등록과 기록 삽입을 같은 트랜잭션에서 한다(아키텍처 7.4절, 7.7절).

| kind | member_id(세는 기준) | 기록하는 때 | 제한 |
|---|---|---|---|
| SIGNUP_VERIFICATION | 새 인증 대기 가입 | 가입 시 인증 메일 작업을 등록할 때 | 세지 않음. 안내 메일 분기와 DB 작업 수를 맞추기 위한 기록(NFR-29) |
| SIGNUP_RESEND | 인증 대기 가입 | 다시 보내기 요청마다(인증 메일, 안내 메일, 받는 계정 한도로 미발송 모두) | 가입당 60분 3회(Q-106, Q-110 (2)) |
| EMAIL_CHANGE_REQUEST | 요청한 활성 회원 | 이메일 변경 요청마다(위와 같음) | 회원당 60분 3회(Q-106, Q-110 (2)) |
| PASSWORD_RESET | 대상 활성 회원 | 재설정 메일 작업을 등록할 때만 | 계정당 60분 3회, 식별자·이메일 요청 합산(Q-106, AC-76) |
| EMAIL_IN_USE_NOTICE | 그 주소를 쓰는 활성 회원(받는 계정) | 안내 메일 작업을 등록할 때만 | 받는 계정당 60분 3회(Q-110 (1)) |

- 판정 쿼리: `SELECT count(*) FROM mail_send_records WHERE member_id = $m AND kind = $k AND recorded_at > $now - interval '60 minutes'` → `ix_mail_send_records_member_kind_time`.
- 비인증 요청의 IP 제한(Q-132)은 인스턴스 메모리에 두므로 DB에 저장하지 않는다(ADR-03).

### 7.5 로그인 실패 잠금
- 실패: `INSERT … ON CONFLICT (login_id) DO UPDATE SET failure_count = CASE WHEN login_failures.last_failed_at <= $now - interval '15 minutes' THEN 1 ELSE login_failures.failure_count + 1 END, last_failed_at = $now` 한 문장으로 원자적으로 센다. 15분이 지난 뒤의 실패는 1부터 다시 센다.
- 잠금 판정: `failure_count >= 5 AND $now < last_failed_at + interval '15 minutes'`(Q-81). 성공하면 행 삭제, 비밀번호 재설정 완료 때도 그 회원의 로그인 식별자 행을 삭제(Q-97).
- 존재하지 않는 식별자도 같은 방식으로 기록해 잠금 응답으로 존재 여부가 드러나지 않게 한다([가정] A-94, NFR-22).

### 7.6 작업 큐 인자 규칙(River 소유 테이블)
메일 작업 인자에는 작업 종류, 대상 레코드 ID(링크 레코드 ID 또는 회원 ID), 회원 ID를 넣는다. 링크 값은 넣지 않는다(NFR-28). 받는 주소는 레코드에서 다시 읽을 수 없는 경우(이메일 변경 요청의 안내 메일처럼 변경 대기를 만들지 않는 경우)에만 넣는다. 회원 ID는 탈퇴 때 대기 작업을 찾아 취소하는 데 쓴다.

### 7.7 보존 기간

| 데이터 | 보존 | 정리 방법 |
|---|---|---|
| members(인증 대기) | 가입 후 168시간 | 15분 주기 삭제(6.3절) |
| members(탈퇴) | 무기한(로그인 식별자 재사용 방지) | 없음(A-92) |
| member_links | 만료 시각까지 | 매일 `expires_at < $now` 삭제(아키텍처 7.5절) |
| refresh_tokens | 만료 시각까지(최대 14일) | 매일 `expires_at < $now` 삭제(`ix_refresh_tokens_expires_at`), 토큰이 남지 않은 세션 삭제 |
| auth_sessions | 폐기 즉시 삭제 또는 토큰이 모두 만료될 때까지 | 위와 같음 |
| mail_send_records | 60분 | 매일 `recorded_at < $now - 60분` 삭제 |
| login_failures | 마지막 실패 후 15분 | 매일 `last_failed_at < $now - 15분` 삭제 |
| River 작업 | 완료 후 24시간 | River 설정(아키텍처 7.5절) |
| share_requests, shares(REVOKED) | 무기한 | 없음([가정] A-92) |

---

## 8. 주요 조회와 인덱스

### 8.1 공통 매개변수
조회 기간과 현재 시각의 해석은 백엔드가 하고(ADR-06, Q-86) SQL에는 결과 값만 넘긴다.

| 매개변수 | 값 |
|---|---|
| `$viewer` | 보는 회원 ID |
| `$tz` | 보는 회원의 시간대(정렬 키의 종일 일정 변환에만, A-91) |
| `$now`, `$today` | 현재 절대 시각, 보는 회원 시간대의 오늘 날짜(종일 일정 진행 상태, Q-22) |
| `$qs`, `$qe` | 조회 기간의 절대 구간 [시작일 00:00, 종료일 다음 날 00:00)(보는 회원 시간대, Q-86) |
| `$d1`, `$d2` | 조회 기간의 날짜 [시작일, 종료일](종일 일정 비교용) |

### 8.2 일정 목록(FR-30~FR-35, Q-173)

아래는 인덱스 근거를 보이기 위한 골격이다. 매개변수는 이름(`$viewer` 등)으로 적었고, sqlc 쿼리로 옮길 때 선택 인자(`sqlc.narg`)로 바꾼다.

```sql
WITH visible_categories AS (           -- 내 카테고리 + ACTIVE 공유 범위(BR-40, BR-41)
    SELECT c.id AS category_id FROM categories c WHERE c.owner_id = $viewer
    UNION ALL
    SELECT ssc.category_id
    FROM shares sh JOIN share_scope_categories ssc ON ssc.share_id = sh.id
    WHERE sh.requester_id = $viewer AND sh.status = 'ACTIVE'
), candidates AS (
    SELECT s.*,
           CASE WHEN s.is_all_day THEN s.start_date::timestamp AT TIME ZONE $tz
                ELSE s.start_at END                                             AS sort_start,
           COALESCE(CASE WHEN s.is_all_day THEN (s.range_end_date + 1)::timestamp AT TIME ZONE $tz
                         ELSE s.range_end_at END, 'infinity')                   AS sort_end,
           CASE
             WHEN s.completed_at IS NOT NULL THEN 'COMPLETED'
             WHEN CASE WHEN s.is_all_day THEN $today < s.start_date ELSE $now < s.start_at END
                  THEN 'NOT_STARTED'
             WHEN CASE WHEN s.is_all_day THEN s.range_end_date IS NULL OR $today <= s.range_end_date
                       ELSE s.range_end_at IS NULL OR $now < s.range_end_at END
                  THEN 'IN_PROGRESS'
             WHEN s.is_recurring AND s.matched_completion_count = s.occurrence_count THEN 'COMPLETED'
             ELSE 'OVERDUE'
           END                                                                  AS list_status
    FROM schedules s
    JOIN visible_categories v ON v.category_id = s.category_id
    WHERE $qs IS NULL OR CASE
          WHEN s.is_all_day THEN s.start_date <= $d2
                                 AND (s.range_end_date IS NULL OR s.range_end_date >= $d1)
          ELSE s.start_at < $qe
               AND (s.range_end_at IS NULL OR s.range_end_at >= $qs)
               AND (s.is_recurring OR s.end_at > $qs OR s.start_at = s.end_at)
          END
)
SELECT * FROM candidates
WHERE ($statuses IS NULL OR list_status = ANY ($statuses))      -- 진행 상태(BR-26)
  AND ($owners IS NULL OR owner_id = ANY ($owners))              -- 공유자('나' 포함, BR-49)
  AND ($categories IS NULL OR category_id = ANY ($categories))   -- 카테고리(BR-18)
  AND (sort_start, sort_end, created_at, id) > ($c1, $c2, $c3, $c4)  -- 커서(두 번째 페이지부터)
ORDER BY sort_start, sort_end, created_at, id
LIMIT 101;
```

- **기간 조건**(BR-29, Q-40, Q-66): 단일 시각 일정은 `start_at < $qe AND (end_at > $qs OR (start_at = end_at AND start_at >= $qs))`와 같은 식으로 정확히 거른다. 종일 일정은 날짜 비교로 정확하다. 반복 일정은 판정 구간으로 넓게 거른 뒤 백엔드가 겹치는 회차가 실제로 있는지 확인해 없으면 빼고, 100건이 찰 때까지 커서로 이어서 가져온다(조회 기간 안에서만 회차 계산, NFR-13).
- **진행 상태**: 단일·반복 모두 SQL에서 판정한다(BR-25, BR-26). 반복 일정의 COMPLETED는 판정 구간이 끝난 뒤에만 나온다.
- **정렬**(Q-173): 정렬 키는 단일은 시작·종료, 반복은 첫 회차 시작과 마지막 회차 종료(무기한은 `'infinity'`로 맨 뒤), 종일은 보는 회원 시간대의 시작일 00:00 ~ 종료일 24:00이다. 같으면 반대쪽 일시, 등록 시각(`created_at`), `id` 순이라 순서가 고정된다(AC-93). 시작 일시 내림차순은 `ORDER BY sort_start DESC, sort_end, created_at, id`, 종료 일시 오름차순은 `ORDER BY sort_end, sort_start, created_at, id`이고 커서 조건도 그 순서에 맞춘다(내림차순이 섞이면 행 값 비교 대신 풀어 쓴 조건). 커서 인코딩은 API 설계에서 정한다.
- **인덱스**: `visible_categories`의 카테고리마다 `ix_schedules_category_start (category_id, start_at)`로 일정을 읽는다. 정렬 키가 보는 회원의 시간대에 따라 달라지는 식이라 인덱스로 정렬을 대신하지 않고 상위 N 정렬(LIMIT 101)로 처리한다.

### 8.3 캘린더 기간 조회(FR-40~FR-43)
- 8.2절의 `candidates`와 같은 범위·기간 조건으로 후보를 가져오고(정렬·LIMIT 없음), 백엔드가 회차를 펼쳐 회차별 진행 상태를 판정한다(BR-25). 조회 시작 직전 회차의 늘어난 종료(Q-111 (2))도 판정 구간(`range_end_at >= $qs`)이 포함하므로 빠지지 않는다.
- 회차 완료 여부: `SELECT schedule_id, occurrence_date FROM schedule_completions WHERE schedule_id = ANY ($ids) AND occurrence_date BETWEEN $d1 - 1 AND $d2 + 1` → `pk_schedule_completions`. 회차 시작 일자는 소유자 현지 기준이라 보는 회원 날짜와 하루 어긋날 수 있어 앞뒤 하루를 더 읽는다.

### 8.4 공유 관련 조회

| 조회 | 조건 | 인덱스 | 근거 |
|---|---|---|---|
| 공유 대상 찾기 | `login_id = $id AND status = 'ACTIVE'` | uq_members_login_id | BR-30, Q-12 |
| 받은 대기 요청 건수 | `sharer_id = $viewer AND status = 'PENDING' AND expires_at > $now` 개수 | ix_share_requests_sharer_status | Q-151 |
| 받은 대기 요청 목록 | 위 조건, `ORDER BY expires_at` | ix_share_requests_sharer_status | FR-52, AC-55 |
| 보낸 요청 목록 | `requester_id = $viewer ORDER BY requested_at DESC, id DESC LIMIT 101`. 기한 지난 PENDING은 EXPIRED로 바꿔 보인다 | ix_share_requests_requester_requested | FR-52, Q-89, Q-167 |
| 공유받는 관계·공유자 필터 선택지 | `requester_id = $viewer AND status = 'ACTIVE'` + 공유자 표시 이름 | uq_shares_active_pair | BR-49, FR-57 |
| 철회 기록 | `requester_id = $viewer AND status = 'REVOKED' ORDER BY revoked_at DESC` | ix_shares_requester_status | FR-57, Q-89, Q-174 |
| 공유 중인 관계(공유자 화면) | `sharer_id = $viewer AND status = 'ACTIVE'` | ix_shares_sharer_status | FR-57 |
| 카테고리 필터 선택지 | 내 카테고리 + ACTIVE 범위 카테고리와 소유자 표시 이름 | uq_categories_owner_name_key, pk_share_scope_categories | BR-18, Q-42 |
| 삭제할 카테고리를 포함한 관계 | `share_scope_categories WHERE category_id = $c` | ix_share_scope_categories_category | BR-16 |

### 8.5 인덱스 목록과 대상 쿼리

| 인덱스 | 대상 쿼리 | 쓰기 비용 판단 |
|---|---|---|
| ix_members_pending_registered_at | 미인증 가입 삭제 작업 | 인증 대기 행만 들어가 작다 |
| ix_member_links_member | 링크 대체, 회원 삭제 CASCADE | 작은 테이블 |
| ix_mail_send_records_member_kind_time | 요청 제한 개수 | 60분 지난 행을 매일 지워 작다 |
| ix_auth_sessions_member | 회원 세션 일괄 삭제, CASCADE | |
| ix_refresh_tokens_session / _expires_at | 세션 삭제 CASCADE / 만료 정리 | 갱신마다 1행 삽입(15분마다). 회원 500명 동시 접속에서 하루 수만 행 수준 |
| ix_schedules_category_start | 목록·캘린더(내 것과 공유받은 것), 카테고리 삭제 시 일정 이동 | 일정 쓰기마다 갱신. 조회 대상의 핵심이라 유지 |
| ix_schedules_owner | 탈퇴 시 일정 삭제, 시간대 변경 시 시각 반복 일정 재계산 | 위와 같음 |
| ix_share_requests_sharer_status | 받은 요청 건수·목록, 회원 FK 검사 | 요청 수가 작다 |
| ix_share_requests_requester_requested | 보낸 요청 목록, 회원 FK 검사 | |
| ix_share_requests_pending_expires | 만료 작업 | 대기 행만 |
| ix_shares_requester_status / ix_shares_sharer_status | 관계 화면, 철회 기록, 회원 FK 검사 | 관계 수가 작다 |
| ix_share_scope_categories_category | 카테고리 삭제의 범위 처리, 카테고리 FK 검사 | |

- `members`를 참조하는 외래 키의 참조 쪽 컬럼에는 모두 앞 열이 같은 전체 인덱스가 있어, 미인증 가입 삭제의 외래 키 검사가 전체 스캔을 하지 않는다(부분 인덱스로는 외래 키 검사를 하지 못한다).

### 8.6 PRD 기준 데이터량에서의 예상(NFR-10, NFR-12)
기준: 회원당 일정 5,000건(반복 500건), 카테고리 50개, 공유받는 ACTIVE 관계 20개.

| 조회 | 후보 행(최악) | 예상 실행 계획과 비용 |
|---|---|---|
| 목록(내 일정만) | 5,000 | 카테고리 50개 × 인덱스 스캔 → 식 계산 → 상위 101건 정렬. 수 ms~수십 ms |
| 목록(내 일정 + 공유 20명이 모든 카테고리 공유) | 105,000 | 카테고리 최대 1,050개 × 인덱스 스캔(Nested Loop) → 식 계산 → 상위 N 정렬. 행 크기 약 300바이트로 데이터 약 30MB가 캐시에 있다고 보면 수십~150ms 수준으로, 조회 p95 800ms 안으로 본다 |
| 캘린더 월뷰 | 위 중 `start_at < $qe`인 행 | 인덱스 범위 조건이 위쪽 경계만 줄인다. 반복 일정 최대 10,500건의 회차 계산은 한 달 범위로 제한된다(NFR-13) |
| 받은 요청 건수, 공유 관계 | 수십 행 | 인덱스만으로 1ms 미만 |

- 위 수치는 계획 기반 추정이며 이 문서 작성 환경에서 실행 계획(EXPLAIN ANALYZE)으로 측정하지 못했다. 구현 단계에서 NFR-12 데이터량의 합성 데이터로 측정해 p95를 확인한다(10.6절). 측정에서 목록 최악 사례가 기준을 넘으면, 시각 일정의 판정 구간을 범위 타입 생성 컬럼으로 두고 `(category_id, 범위)` GiST 인덱스(btree_gist)를 더하는 안을 검토한다.

---

## 9. 동시성과 트랜잭션

### 9.1 원칙
- 격리 수준은 READ COMMITTED다(아키텍처 5.5절, ADR-09). 유스케이스 1개 = 트랜잭션 1개이며 동기 이벤트 구독자도 같은 트랜잭션에서 실행된다(ADR-08).
- 직렬화·교착 오류(40001, 40P01)는 `platform/db`가 한 번 재시도한다(아키텍처 7.4절).
- **잠금 순서**([결정] Q-186): 여러 행을 잠그는 트랜잭션은 아래 순서로만 잠근다. 같은 종류 안에서는 `id` 오름차순이다. 쓰기 순서가 아키텍처 5.5절과 달라도 잠금은 먼저 이 순서로 확보한다.

  `members` → `share_requests` → `categories` → `shares` → `share_scope_categories` → `schedules` → `schedule_completions`

- 다른 회원 행에 영향을 주는 쓰기(공유 요청 생성, 승인)는 상대 회원 행을 `FOR SHARE`로 잠근 뒤 ACTIVE인지 확인한다. 탈퇴는 자기 회원 행을 `FOR UPDATE`로 먼저 잠그므로 둘이 직렬화되어, 탈퇴한 회원에게 대기 요청이나 ACTIVE 관계가 남지 않는다(BR-07, BR-30). 외래 키 검사만으로는 부족하다. 탈퇴한 회원의 행도 남아 있어(Q-183) 탈퇴가 먼저 커밋되어도 외래 키 검사는 통과하므로, 잠금을 얻은 뒤 상태를 다시 확인해야 한다.

### 9.2 유스케이스별 잠금과 처리

| 유스케이스 | 잠금과 처리 순서 | 경쟁 상대와 결과 |
|---|---|---|
| 공유 요청 생성(UC-14) | 상대 회원 `FOR SHARE`(ACTIVE 확인) → 같은 쌍 기한 지난 PENDING을 EXPIRED로 → INSERT | 동시 요청 2건: uq_share_requests_pending_pair로 1건만 성공(BR-33) |
| 승인(UC-16) | 요청자 회원 `FOR SHARE` → 요청 행 `FOR UPDATE`(PENDING, 기한 전 확인) → 고른 카테고리 `FOR SHARE`(id 순, 소유·존재 확인) → 같은 쌍 ACTIVE 관계 `FOR UPDATE` → 관계 INSERT 또는 범위 교체 → 요청 조건부 갱신 | 취소·거절·만료와 동시: 요청 행 잠금과 조건부 갱신으로 먼저 처리된 하나만 성공(AC-60). 카테고리 삭제와 동시: 삭제가 먼저면 카테고리가 없어 거부, 승인이 먼저면 삭제가 기다린 뒤 새 범위 행을 보고 처리(AC-60). ACTIVE 관계 중복은 uq_shares_active_pair가 막는다 |
| 거절·취소(UC-15, UC-17) | 요청 조건부 갱신 1문장 | 위와 같음 |
| 만료 작업(UC-18) | `UPDATE … WHERE status = 'PENDING' AND expires_at <= $now` | 승인은 `expires_at > $now` 조건과 ck_share_requests_processed_before_expiry로 기한 뒤 성공하지 못한다(AC-62) |
| 공유 취소·해제(UC-19, UC-20) | 관계 행 `FOR UPDATE`(ACTIVE 확인) → 범위 행 삭제 → 철회 | 동시 취소·해제: 하나만 바뀐 행 1건, 나머지는 이미 철회됨 |
| 카테고리 삭제(UC-07) | 대상 카테고리 `FOR UPDATE`(기본 아님) → 그 카테고리를 범위에 가진 ACTIVE 관계 `FOR UPDATE`(id 순) → 일정을 기본 카테고리로 이동 → 범위 행 삭제, 남은 범위 0이면 철회(SCOPE_EMPTIED) → 카테고리 삭제 | 승인과 동시: 위 승인 항목. 일정 등록과 동시: 등록의 외래 키 `FOR KEY SHARE`와 충돌해 순서가 정해지며, 삭제 뒤 등록은 23503으로 실패한다 |
| 탈퇴(UC-04) | 자기 회원 `FOR UPDATE` → 대기 요청 CANCELED/EXPIRED → 자기 카테고리 `FOR UPDATE` → 관련 ACTIVE 관계 `FOR UPDATE` → 범위 행 삭제 → 관계 철회(MEMBER_WITHDRAWN) → 일정·카테고리 삭제 → 인증 데이터 삭제 → 회원 행 정리 → 대기 메일 작업 취소 | 공유를 먼저 처리해 종료 사유가 범위 소멸이 아니라 회원 탈퇴로 남는다(아키텍처 5.5절). 일정 최대 5,000건 삭제를 한 트랜잭션에서 한다 |
| 가입(UC-01) | 같은 로그인 식별자의 기한 지난 인증 대기 가입 삭제 → INSERT → (분기) 링크 레코드·작업·발송 기록 또는 받는 계정 행 `FOR UPDATE` 후 한도 확인·안내 작업·발송 기록 | 같은 식별자 동시 가입: uq_members_login_id로 1건만 성공 |
| 가입 인증(UC-21) | 링크 사용 조건부 갱신 → 회원 조건부 활성화 → 기본 카테고리 INSERT | 같은 이메일 동시 인증: uq_members_active_email_key로 1건만 성공, 나머지는 인증 실패 |
| 다시 보내기·이메일 변경 요청(UC-21, UC-23) | 자기 회원 `FOR UPDATE` → 최근 60분 기록 개수 → 이전 링크 대체 → (분기) 새 링크 또는 받는 계정 `FOR UPDATE` 후 안내 | 같은 회원 동시 요청이 한도를 넘지 않는다(7.4절) |
| 이메일 변경 인증(UC-23) | 링크 사용 조건부 갱신 → `members.email` 갱신 | 같은 주소 동시 인증: uq_members_active_email_key |
| 비밀번호 재설정 요청·완료(UC-24) | 요청: 대상 회원 `FOR UPDATE` → 개수 → 링크 대체·생성. 완료: 링크 사용 조건부 갱신 → 해시 갱신 → 세션 삭제 → 로그인 실패 행 삭제 | |
| 토큰 갱신 | 7.2절 | |
| 일정 수정(UC-09, BR-60, Q-139) | 일정 행 `FOR UPDATE` → 새 규칙으로 지울 완료 기록 수 계산, 확인 값과 비교(다르면 "확인 필요"로 중단) → 기록 삭제 → 일정·파생 값 갱신 | 다른 기기의 완료 표시와 동시: 완료 표시도 일정 행을 잠그므로 직렬화되어 확인하지 않은 기록이 지워지지 않는다 |
| 완료 표시·해제(UC-11) | 일정 행 `FOR UPDATE` → 완료 행 INSERT/DELETE(또는 `completed_at`) → `matched_completion_count` 갱신 | 같은 회차 동시 표시: pk_schedule_completions, `ON CONFLICT DO NOTHING` |
| 드래그 이동(UC-10) | 일정 행 조건부 갱신(소유자, 단일 일정) | |
| 시간대 변경(UC-03) | 자기 회원 `FOR UPDATE` → 시각 반복 일정 `FOR UPDATE`(ix_schedules_owner, 최대 500건) → 기준 값·파생 값 재계산(5.6절) | 같은 회원의 일정 수정과 동시: 일정 행 잠금으로 직렬화 |
| 미인증 가입 삭제(UC-22) | `DELETE … WHERE status = 'PENDING_VERIFICATION' AND registered_at <= $now - 168시간` | 가입 인증과 동시: 두 조건이 시각으로 겹치지 않는다(AC-69) |

---

## 10. 마이그레이션과 의사결정 기록

### 10.1 goose 마이그레이션 구성

| 순서 | 파일 | 내용 |
|---|---|---|
| 1 | `00001_member.sql` | members, member_links, mail_send_records, login_failures, auth_sessions, refresh_tokens |
| 2 | `00002_schedule.sql` | categories, schedules, schedule_completions |
| 3 | `00003_sharing.sql` | share_requests, shares, share_scope_categories |
| (별도) | River 마이그레이션 | `migrate` 실행 모드가 goose 적용 뒤 River의 `rivermigrate`로 적용한다. River 버전을 고정하고 버전을 올릴 때 함께 적용한다 |

- 파일은 `-- +goose Up` / `-- +goose Down`을 가지며 기본(트랜잭션 안)으로 실행한다. Down은 테이블을 삭제하므로 운영 데이터에서 실행하면 데이터가 모두 사라진다. 운영에서는 Down을 쓰지 않고 앞으로 고치는 마이그레이션으로 되돌린다.
- 초기 마이그레이션 뒤의 변경은 배포 순서(마이그레이션 → 애플리케이션, 아키텍처 4.3절)에 맞춰 하위 호환으로만 한다. 큰 테이블(`schedules`, `schedule_completions`, `refresh_tokens`)의 인덱스 추가는 `-- +goose NO TRANSACTION`과 `CREATE INDEX CONCURRENTLY`로, NOT NULL·CHECK 추가는 `NOT VALID` 후 `VALIDATE CONSTRAINT`로 나눠 긴 잠금을 피한다.
- 확장(extension)은 쓰지 않는다. `uuidv7()`는 PostgreSQL 18 내장이다.

### 10.2 초기 데이터
없다. '기본' 카테고리는 가입 인증 트랜잭션이 회원마다 만든다(BR-10, Q-100). 상태·종류 값은 CHECK 목록이 원본이며 코드 테이블을 두지 않는다. DB 세션 시간대(UTC)는 마이그레이션이 아니라 연결 설정으로 정한다(5.1절).

### 10.3 결정 사항 (Q-xx)
입력 문서가 데이터 모델 단계로 넘긴 사항(PRD 8.4절, 아키텍처 10.1절)을 이 문서가 정한 것이다.

| ID | 질문 | 결정 | 관련 |
|---|---|---|---|
| Q-181 | 대소문자를 무시하는 유일성(이메일, 카테고리명)의 비교 키를 어떻게 저장하는가? | 입력한 표기를 그대로 저장하고, `translate(값, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz')`로 ASCII 영문만 소문자로 바꾼 STORED 생성 컬럼(`email_key`, `name_key`)에 유일 인덱스를 건다. 앞뒤 공백 제거는 도메인 계층이 저장 전에 한다. 근거: 아키텍처 7.4절의 "ASCII 영문만 소문자화한 정규화 값에 유일 제약"과 같은 결과를 내면서, 값을 DB가 계산해 원래 값과 어긋날 수 없고 로캘의 영향도 받지 않는다. | BR-08, BR-14, Q-39, Q-104, NFR-14, 아키텍처 7.4 |
| Q-182 | 반복 일정과 완료 기록은 어떻게 저장하는가? | (1) 일정 1행에 주기·요일 비트·종료일을 둔다. (2) 시각 반복은 반복 규칙의 현지 시각인 기준 현지 시작·종료 일시와 그 시간대(소유자 시간대 사본)를 저장하고, 시간대 변경 때 Q-138대로 다시 쓴다. (3) 조회용 파생 값으로 마지막 회차 종료, 총 회차 수, 일치하는 완료 기록 수를 저장하고, 단일·반복 공통 종료 키를 생성 컬럼으로 둔다. (4) 단일 일정 완료는 `completed_at`, 반복 회차 완료는 별도 테이블의 회차 시작 일자 행이며, 복합 외래 키로 회차 완료가 반복 일정에만 달리게 한다. 근거: 첫 회차가 DST로 밀려도 이후 회차의 현지 시각을 지켜야 하고(Q-111, AC-79), 목록의 기간·상태 필터와 정렬을 SQL에서 해야 100건 단위 불러오기가 된다(NFR-13, 아키텍처 7.3). | BR-24, BR-26~BR-28, BR-60, BR-61, Q-111, Q-138, Q-141, Q-173, 5장 |
| Q-183 | 탈퇴 회원과 철회 기록은 어떤 구조로 남기는가? | (1) 탈퇴 회원 행에는 ID, 로그인 식별자, 상태, 탈퇴 시각만 남기고 이메일·표시 이름·비밀번호 해시·시간대·가입 시각·활성화 시각은 NULL로 지운다(CHECK로 강제). (2) 공유 요청과 공유 관계 행은 지우지 않고 상태로 남긴다. (3) 공유 범위 행은 ACTIVE 동안만 두고 철회 때 지운다. 철회 기록은 상대, 철회 시각, 종료 사유만 가진다(복합 외래 키로 강제). (4) 인증 데이터(링크, 발송 기록, 세션, 로그인 실패)는 지운다. 근거: BR-07의 "로그인 식별자만 남김"을 행 단위로 검증할 수 있고, 철회 기록 화면(FR-57, Q-174)은 범위를 보이지 않으므로 범위를 남길 필요가 없다. | BR-02, BR-07, BR-46, NFR-27, Q-72, Q-89, Q-174, 6.4 |
| Q-184 | Refresh Token, 링크, 요청 제한 기록의 저장 구조는? | (1) 세션 1행과 토큰 회전 이력을 두고 세션당 현재 토큰 1개를 부분 유일 인덱스로 지킨다. 회전된 토큰은 만료까지 남겨 재사용을 감지하며, 세션 폐기는 세션 행 삭제(토큰 CASCADE)로 한다. (2) 세 가지 링크를 `member_links` 한 테이블에 두고 회원·용도별 살아 있는 링크 1개를 부분 유일 인덱스로 지킨다. 대체는 `superseded_at`, 사용은 `used_at`, 값의 해시는 워커가 기록한다. (3) 메일 요청 제한은 종류별 발송 기록 행을 세는 기준 계정에 달아 최근 60분 개수로 판정한다. (4) 로그인 실패는 로그인 식별자 문자열을 키로 한 행에 연속 실패 수와 마지막 실패 시각을 둔다. | ADR-03, ADR-07, ADR-10, NFR-22, NFR-23, NFR-28, Q-78, Q-101, Q-105, Q-106, Q-110, Q-133, 7장 |
| Q-185 | DB의 시각 값과 기한은 어떻게 다루는가? | DB 세션 시간대는 UTC로 고정한다. 업무 시각(가입, 요청, 처리, 발급, 만료)은 애플리케이션 시계 값을 매개변수로 넣고, `now()` 기본값은 감사 컬럼에만 쓴다. 기한은 저장 컬럼(`expires_at`)으로 두고 시간 단위 간격의 CHECK로 계산식을 고정한다(168시간, 336시간, 24시간, 30분). 만료로 처리한 요청의 처리 시각은 기한 시각으로 저장하고, 승인·거절·취소의 처리 시각은 기한 전이어야 한다. 근거: 주입 가능한 시계로 경계 시험(AC-62, AC-69)을 재현하고, 일 단위 간격의 DST 차이를 없애며, 작업 지연과 무관하게 결과를 같게 한다(ADR-04, Q-134). | BR-35, BR-50, Q-46, Q-90, Q-134, ADR-04, AC-62, AC-69 |
| Q-186 | 연쇄 처리의 삭제 동작과 잠금 순서는? | 업무 테이블에서 회원으로의 외래 키는 연쇄 삭제하지 않고(NO ACTION), 인증 데이터만 CASCADE다. 카테고리를 가리키는 일정·공유 범위의 외래 키도 NO ACTION이라, 카테고리 삭제는 일정 이동과 범위 처리가 끝난 뒤에만 성공한다. 여러 행을 잠그는 트랜잭션은 회원 → 공유 요청 → 카테고리 → 공유 관계 → 공유 범위 → 일정 → 완료 기록 순, 같은 종류 안에서는 ID 순으로 잠그고, 다른 회원에게 영향을 주는 쓰기는 상대 회원 행을 `FOR SHARE`로 잠근다. 근거: 연쇄 규칙(BR-07, BR-15, BR-16)이 이벤트 처리 순서를 빠뜨려도 DB가 실패로 드러내고, 교착 가능성을 순서로 없앤다(ADR-08, ADR-09). | BR-07, BR-15, BR-16, BR-30, AC-60, ADR-08, ADR-09, 9장 |

### 10.4 [가정] 목록 (A-xx)

| ID | 가정 | 근거와 영향 | 확인 필요 사항 |
|---|---|---|---|
| A-91 | 목록 정렬 키에서 종일 일정의 "보는 회원 시간대의 시작일 00:00"과 "종료일 24:00"을 절대 시각으로 바꾸는 계산만 PostgreSQL의 `AT TIME ZONE`(PostgreSQL tzdata)으로 한다. 진행 상태·기간 판정은 백엔드가 넘긴 값으로 한다 | ADR-06은 시간대 계산을 백엔드 단독으로 정했지만, 정렬 키는 행마다 보는 회원 시간대에 따라 달라져 SQL에서 계산해야 100건 단위 정렬이 된다. 영향은 PostgreSQL과 Go의 tzdata가 다를 때 종일 일정과 같은 날 0시 무렵 시각 일정의 순서뿐이다 | ADR-06의 예외로 받아들이는지. 안 되면 정렬을 백엔드로 옮기고 페이지 나누기 방식을 바꿔야 한다 |
| A-92 | 공유 요청(메시지 포함), 철회된 공유 관계, 탈퇴 회원 행의 보존 기간은 무기한이다(MVP). 탈퇴 회원이 보낸 요청의 메시지도 지우지 않는다 | 입력 문서는 기록을 남긴다고만 하고 기간을 정하지 않았다. NFR-27의 탈퇴 삭제 대상에 요청 메시지는 없다. 탈퇴 회원이 보낸 요청은 볼 수 있는 사람이 없다(받은 요청은 대기 중만 보이고, 보낸 사람은 탈퇴했다) | 보존 기간을 둘지, 탈퇴 회원이 보낸 요청의 메시지를 지울지(지우면 `message`를 NULL 허용으로 바꾸고 CHECK를 상태별로 나눈다) |
| A-93 | 첫 회차가 DST로 밀린 시각 반복 일정(예: 뉴욕 매일 02:30 시작, 첫 회차 03:30 EDT)의 소유자가 시간대를 바꾸면, 기준 현지 일시는 밀린 절대 시각을 새 시간대로 바꾼 값이 되고 시간대를 되돌려도 02:30으로 돌아가지 않는다(03:30이 된다) | Q-138 (1)의 "시작 일시(절대 시각)를 새 시간대로 바꾼 현지 일자·시각"을 그대로 따른 결과다. 원래 입력한 현지 시각을 따로 보관하면 되돌릴 수 있지만 규칙에 없는 값이 하나 더 생긴다 | 이 결과를 받아들이는지. 받아들이지 않으면 도메인 정의서 Q-138의 보완이 필요하다 |
| A-94 | 로그인 실패 기록은 존재하지 않는 로그인 식별자(형식이 맞는 것)에도 같은 방식으로 남겨, 5회 실패 잠금 응답이 존재 여부를 드러내지 않게 한다. 형식이 맞지 않는 입력은 계정이 될 수 없으므로 기록하지 않는다 | NFR-22의 "존재 여부를 드러내지 않는다"를 잠금 응답에도 적용한 해석이다. 응답 형식은 와이어프레임 8.4절 #2에 따라 API 설계에서 정한다 | API 설계의 잠금 응답 결정과 일치하는지 |

### 10.5 미결 사항

| # | 사항 | 선택지와 권장 | 영향 |
|---|---|---|---|
| 1 | ACTIVE 공유 관계의 범위 1개 이상(BR-37, BR-47)과 기본 카테고리 보호(BR-10)를 지연 제약 트리거로도 보장할지 | (a) MVP는 트랜잭션 처리 + 주기 정합성 점검 쿼리(권장. 규칙을 도메인 계층 한 곳에 둔다는 아키텍처 원칙 P2와 맞음) (b) `DEFERRABLE INITIALLY DEFERRED` 제약 트리거 추가 | 4.5절. 결정 전까지 (a)로 구현 |

### 10.6 다음 단계로 넘기는 사항

| 단계 | 넘기는 사항 |
|---|---|
| API 설계 | 목록 커서의 내용(정렬 키 2개, `created_at`, `id`)과 인코딩, 제약 이름 → 오류 코드 매핑(4.4절), 로그인 잠금 응답(A-94), 보낸 요청의 기한 지난 PENDING 표시(8.4절) |
| 구현 | sqlc 동적 필터 쿼리(8.2절 골격), `localtime`과 파생 값 계산·재계산, 정합성 점검 쿼리(파생 값 표본 재계산, `base_time_zone` 불일치, 범위 없는 ACTIVE 관계), pgx 연결의 `TimeZone=UTC`, River 버전 고정과 마이그레이션 |
| 구현·시험 | NFR-12 데이터량 합성 데이터로 목록·캘린더 조회 EXPLAIN ANALYZE와 p95 측정(8.6절), NFR-14 동시 요청 100건 시험에서 23505·23503 응답 매핑 확인, 탈퇴 트랜잭션 시간 측정(일정 5,000건) |

---

## 부록 A. 전체 DDL (PostgreSQL 18)

goose 마이그레이션 파일 3개를 순서대로 이어 붙인 것이다(10.1절). 각 파일의 `-- +goose Up`부터 `-- +goose Down` 앞까지가 적용 SQL이다.

```sql
-- =====================================================================
-- 00001_member.sql  (회원 컨텍스트)
-- =====================================================================
-- +goose Up
CREATE TABLE members (
    id             uuid        NOT NULL DEFAULT uuidv7(),
    login_id       text        NOT NULL,
    status         text        NOT NULL,
    email          text,
    email_key      text        GENERATED ALWAYS AS (
                       translate(email, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz')
                   ) STORED,
    display_name   text,
    password_hash  text,
    time_zone      text,
    registered_at  timestamptz,
    activated_at   timestamptz,
    withdrawn_at   timestamptz,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_members PRIMARY KEY (id),
    CONSTRAINT uq_members_login_id UNIQUE (login_id),
    CONSTRAINT ck_members_login_id_format CHECK (login_id ~ '^[a-z0-9_]{4,20}$'),
    CONSTRAINT ck_members_status CHECK (status IN ('PENDING_VERIFICATION', 'ACTIVE', 'WITHDRAWN')),
    CONSTRAINT ck_members_email_length CHECK (char_length(email) BETWEEN 3 AND 254),
    CONSTRAINT ck_members_display_name_length CHECK (char_length(display_name) BETWEEN 1 AND 30),
    CONSTRAINT ck_members_password_hash_format CHECK (password_hash LIKE '$argon2id$%'),
    CONSTRAINT ck_members_time_zone_length CHECK (char_length(time_zone) BETWEEN 1 AND 64),
    CONSTRAINT ck_members_status_fields CHECK (
        CASE status
            WHEN 'WITHDRAWN' THEN
                email IS NULL AND display_name IS NULL AND password_hash IS NULL
                AND time_zone IS NULL AND registered_at IS NULL AND activated_at IS NULL
                AND withdrawn_at IS NOT NULL
            ELSE
                email IS NOT NULL AND display_name IS NOT NULL AND password_hash IS NOT NULL
                AND time_zone IS NOT NULL AND registered_at IS NOT NULL AND withdrawn_at IS NULL
                AND (status = 'ACTIVE') = (activated_at IS NOT NULL)
        END
    )
);
CREATE UNIQUE INDEX uq_members_active_email_key ON members (email_key) WHERE status = 'ACTIVE';
CREATE INDEX ix_members_pending_registered_at ON members (registered_at) WHERE status = 'PENDING_VERIFICATION';

CREATE TABLE member_links (
    id             uuid        NOT NULL DEFAULT uuidv7(),
    member_id      uuid        NOT NULL,
    purpose        text        NOT NULL,
    target_email   text,
    token_hash     bytea,
    issued_at      timestamptz NOT NULL,
    expires_at     timestamptz NOT NULL,
    used_at        timestamptz,
    superseded_at  timestamptz,
    CONSTRAINT pk_member_links PRIMARY KEY (id),
    CONSTRAINT fk_member_links_member FOREIGN KEY (member_id) REFERENCES members (id) ON DELETE CASCADE,
    CONSTRAINT uq_member_links_token_hash UNIQUE (token_hash),
    CONSTRAINT ck_member_links_purpose CHECK (purpose IN ('SIGNUP_VERIFICATION', 'EMAIL_CHANGE', 'PASSWORD_RESET')),
    CONSTRAINT ck_member_links_target_email CHECK ((purpose = 'EMAIL_CHANGE') = (target_email IS NOT NULL)),
    CONSTRAINT ck_member_links_target_email_length CHECK (char_length(target_email) BETWEEN 3 AND 254),
    CONSTRAINT ck_member_links_token_hash_length CHECK (octet_length(token_hash) = 32),
    CONSTRAINT ck_member_links_lifetime CHECK (
        expires_at = issued_at + CASE purpose WHEN 'PASSWORD_RESET' THEN interval '30 minutes'
                                              ELSE interval '24 hours' END
    ),
    CONSTRAINT ck_member_links_single_end CHECK (used_at IS NULL OR superseded_at IS NULL)
);
CREATE UNIQUE INDEX uq_member_links_current ON member_links (member_id, purpose)
    WHERE used_at IS NULL AND superseded_at IS NULL;
CREATE INDEX ix_member_links_member ON member_links (member_id);

CREATE TABLE mail_send_records (
    id           uuid        NOT NULL DEFAULT uuidv7(),
    member_id    uuid        NOT NULL,
    kind         text        NOT NULL,
    recorded_at  timestamptz NOT NULL,
    CONSTRAINT pk_mail_send_records PRIMARY KEY (id),
    CONSTRAINT fk_mail_send_records_member FOREIGN KEY (member_id) REFERENCES members (id) ON DELETE CASCADE,
    CONSTRAINT ck_mail_send_records_kind CHECK (kind IN (
        'SIGNUP_VERIFICATION', 'SIGNUP_RESEND', 'EMAIL_CHANGE_REQUEST', 'PASSWORD_RESET', 'EMAIL_IN_USE_NOTICE'))
);
CREATE INDEX ix_mail_send_records_member_kind_time ON mail_send_records (member_id, kind, recorded_at);

CREATE TABLE login_failures (
    login_id        text        NOT NULL,
    failure_count   integer     NOT NULL,
    last_failed_at  timestamptz NOT NULL,
    CONSTRAINT pk_login_failures PRIMARY KEY (login_id),
    CONSTRAINT ck_login_failures_login_id_format CHECK (login_id ~ '^[a-z0-9_]{4,20}$'),
    CONSTRAINT ck_login_failures_count CHECK (failure_count >= 1)
);

CREATE TABLE auth_sessions (
    id          uuid        NOT NULL DEFAULT uuidv7(),
    member_id   uuid        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_auth_sessions PRIMARY KEY (id),
    CONSTRAINT fk_auth_sessions_member FOREIGN KEY (member_id) REFERENCES members (id) ON DELETE CASCADE
);
CREATE INDEX ix_auth_sessions_member ON auth_sessions (member_id);

CREATE TABLE refresh_tokens (
    id          uuid        NOT NULL DEFAULT uuidv7(),
    session_id  uuid        NOT NULL,
    token_hash  bytea       NOT NULL,
    issued_at   timestamptz NOT NULL,
    expires_at  timestamptz NOT NULL,
    rotated_at  timestamptz,
    CONSTRAINT pk_refresh_tokens PRIMARY KEY (id),
    CONSTRAINT fk_refresh_tokens_session FOREIGN KEY (session_id) REFERENCES auth_sessions (id) ON DELETE CASCADE,
    CONSTRAINT uq_refresh_tokens_token_hash UNIQUE (token_hash),
    CONSTRAINT ck_refresh_tokens_token_hash_length CHECK (octet_length(token_hash) = 32),
    CONSTRAINT ck_refresh_tokens_lifetime CHECK (expires_at = issued_at + interval '336 hours'),
    CONSTRAINT ck_refresh_tokens_rotated_order CHECK (rotated_at >= issued_at)
);
CREATE UNIQUE INDEX uq_refresh_tokens_current ON refresh_tokens (session_id) WHERE rotated_at IS NULL;
CREATE INDEX ix_refresh_tokens_session ON refresh_tokens (session_id);
CREATE INDEX ix_refresh_tokens_expires_at ON refresh_tokens (expires_at);

-- +goose Down
DROP TABLE refresh_tokens;
DROP TABLE auth_sessions;
DROP TABLE login_failures;
DROP TABLE mail_send_records;
DROP TABLE member_links;
DROP TABLE members;

-- =====================================================================
-- 00002_schedule.sql  (일정 컨텍스트, 카테고리 포함)
-- =====================================================================
-- +goose Up
CREATE TABLE categories (
    id          uuid        NOT NULL DEFAULT uuidv7(),
    owner_id    uuid        NOT NULL,
    name        text        NOT NULL,
    name_key    text        GENERATED ALWAYS AS (
                    translate(name, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz')
                ) STORED,
    is_default  boolean     NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_categories PRIMARY KEY (id),
    CONSTRAINT uq_categories_id_owner UNIQUE (id, owner_id),
    CONSTRAINT uq_categories_owner_name_key UNIQUE (owner_id, name_key),
    CONSTRAINT fk_categories_owner FOREIGN KEY (owner_id) REFERENCES members (id),
    CONSTRAINT ck_categories_name_length CHECK (char_length(name) BETWEEN 1 AND 20),
    CONSTRAINT ck_categories_default_name CHECK (NOT is_default OR name = '기본')
);
CREATE UNIQUE INDEX uq_categories_owner_default ON categories (owner_id) WHERE is_default;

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
    recurrence_weekdays       smallint,
    recurrence_until          date,
    is_recurring              boolean     NOT NULL,
    base_local_start          timestamp,
    base_local_end            timestamp,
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
    CONSTRAINT uq_schedules_id_recurring UNIQUE (id, is_recurring),
    CONSTRAINT fk_schedules_category_owner FOREIGN KEY (category_id, owner_id)
        REFERENCES categories (id, owner_id),
    CONSTRAINT ck_schedules_title_length CHECK (char_length(title) BETWEEN 1 AND 100),
    CONSTRAINT ck_schedules_memo_length CHECK (char_length(memo) BETWEEN 1 AND 1000),
    CONSTRAINT ck_schedules_period_shape CHECK (
        (is_all_day AND start_date IS NOT NULL AND end_date IS NOT NULL AND start_at IS NULL AND end_at IS NULL)
        OR (NOT is_all_day AND start_at IS NOT NULL AND end_at IS NOT NULL AND start_date IS NULL AND end_date IS NULL)
    ),
    CONSTRAINT ck_schedules_period_order_at CHECK (start_at <= end_at),
    CONSTRAINT ck_schedules_period_order_date CHECK (start_date <= end_date),
    CONSTRAINT ck_schedules_is_recurring CHECK (is_recurring = (recurrence_frequency IS NOT NULL)),
    CONSTRAINT ck_schedules_frequency CHECK (recurrence_frequency IN ('YEARLY', 'MONTHLY', 'WEEKLY', 'DAILY')),
    CONSTRAINT ck_schedules_weekdays_presence CHECK (
        (recurrence_frequency IS NOT DISTINCT FROM 'WEEKLY') = (recurrence_weekdays IS NOT NULL)
    ),
    CONSTRAINT ck_schedules_weekdays_range CHECK (recurrence_weekdays BETWEEN 1 AND 127),
    CONSTRAINT ck_schedules_weekly_includes_start_all_day CHECK (
        NOT is_all_day OR recurrence_weekdays IS NULL
        OR ((recurrence_weekdays::integer >> extract(dow FROM start_date)::integer) & 1) = 1
    ),
    CONSTRAINT ck_schedules_until_requires_recurrence CHECK (recurrence_until IS NULL OR recurrence_frequency IS NOT NULL),
    CONSTRAINT ck_schedules_until_after_start_all_day CHECK (NOT is_all_day OR recurrence_until >= start_date),
    CONSTRAINT ck_schedules_base_local_all_or_none CHECK (
        num_nonnulls(base_local_start, base_local_end, base_time_zone) IN (0, 3)
    ),
    CONSTRAINT ck_schedules_base_local_presence CHECK (
        (NOT is_all_day AND recurrence_frequency IS NOT NULL) = (base_local_start IS NOT NULL)
    ),
    CONSTRAINT ck_schedules_base_local_order CHECK (base_local_start <= base_local_end),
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
    CONSTRAINT ck_schedules_completed_single CHECK (completed_at IS NULL OR recurrence_frequency IS NULL)
);
CREATE INDEX ix_schedules_category_start ON schedules (category_id, start_at);
CREATE INDEX ix_schedules_owner ON schedules (owner_id);

CREATE TABLE schedule_completions (
    schedule_id      uuid        NOT NULL,
    occurrence_date  date        NOT NULL,
    is_recurring     boolean     NOT NULL DEFAULT true,
    completed_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_schedule_completions PRIMARY KEY (schedule_id, occurrence_date),
    CONSTRAINT fk_schedule_completions_schedule FOREIGN KEY (schedule_id, is_recurring)
        REFERENCES schedules (id, is_recurring) ON DELETE CASCADE,
    CONSTRAINT ck_schedule_completions_recurring CHECK (is_recurring)
);

-- +goose Down
DROP TABLE schedule_completions;
DROP TABLE schedules;
DROP TABLE categories;

-- =====================================================================
-- 00003_sharing.sql  (공유 컨텍스트)
-- =====================================================================
-- +goose Up
CREATE TABLE share_requests (
    id            uuid        NOT NULL DEFAULT uuidv7(),
    requester_id  uuid        NOT NULL,
    sharer_id     uuid        NOT NULL,
    message       text        NOT NULL,
    status        text        NOT NULL,
    requested_at  timestamptz NOT NULL,
    expires_at    timestamptz NOT NULL,
    processed_at  timestamptz,
    CONSTRAINT pk_share_requests PRIMARY KEY (id),
    CONSTRAINT fk_share_requests_requester FOREIGN KEY (requester_id) REFERENCES members (id),
    CONSTRAINT fk_share_requests_sharer FOREIGN KEY (sharer_id) REFERENCES members (id),
    CONSTRAINT ck_share_requests_not_self CHECK (requester_id <> sharer_id),
    CONSTRAINT ck_share_requests_message_length CHECK (char_length(message) BETWEEN 1 AND 200),
    CONSTRAINT ck_share_requests_status CHECK (
        status IN ('PENDING', 'APPROVED', 'REJECTED', 'CANCELED', 'EXPIRED')
    ),
    CONSTRAINT ck_share_requests_expires_at CHECK (expires_at = requested_at + interval '168 hours'),
    CONSTRAINT ck_share_requests_processed_presence CHECK ((status = 'PENDING') = (processed_at IS NULL)),
    CONSTRAINT ck_share_requests_processed_before_expiry CHECK (
        status IN ('PENDING', 'EXPIRED') OR processed_at < expires_at
    ),
    CONSTRAINT ck_share_requests_expired_at_deadline CHECK (status <> 'EXPIRED' OR processed_at = expires_at)
);
CREATE UNIQUE INDEX uq_share_requests_pending_pair ON share_requests (requester_id, sharer_id)
    WHERE status = 'PENDING';
CREATE INDEX ix_share_requests_sharer_status ON share_requests (sharer_id, status, expires_at);
CREATE INDEX ix_share_requests_requester_requested ON share_requests (requester_id, requested_at DESC, id DESC);
CREATE INDEX ix_share_requests_pending_expires ON share_requests (expires_at) WHERE status = 'PENDING';

CREATE TABLE shares (
    id             uuid        NOT NULL DEFAULT uuidv7(),
    requester_id   uuid        NOT NULL,
    sharer_id      uuid        NOT NULL,
    status         text        NOT NULL,
    started_at     timestamptz NOT NULL,
    revoked_at     timestamptz,
    revoke_reason  text,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_shares PRIMARY KEY (id),
    CONSTRAINT uq_shares_id_sharer_status UNIQUE (id, sharer_id, status),
    CONSTRAINT fk_shares_requester FOREIGN KEY (requester_id) REFERENCES members (id),
    CONSTRAINT fk_shares_sharer FOREIGN KEY (sharer_id) REFERENCES members (id),
    CONSTRAINT ck_shares_not_self CHECK (requester_id <> sharer_id),
    CONSTRAINT ck_shares_status CHECK (status IN ('ACTIVE', 'REVOKED')),
    CONSTRAINT ck_shares_revoke_reason CHECK (
        revoke_reason IN ('SHARER_CANCELED', 'REQUESTER_RELEASED', 'SCOPE_EMPTIED', 'MEMBER_WITHDRAWN')
    ),
    CONSTRAINT ck_shares_revocation_fields CHECK (
        (status = 'REVOKED') = (revoked_at IS NOT NULL)
        AND (status = 'REVOKED') = (revoke_reason IS NOT NULL)
    ),
    CONSTRAINT ck_shares_revoked_after_start CHECK (revoked_at >= started_at)
);
CREATE UNIQUE INDEX uq_shares_active_pair ON shares (requester_id, sharer_id) WHERE status = 'ACTIVE';
CREATE INDEX ix_shares_requester_status ON shares (requester_id, status, revoked_at DESC);
CREATE INDEX ix_shares_sharer_status ON shares (sharer_id, status);

CREATE TABLE share_scope_categories (
    share_id      uuid NOT NULL,
    sharer_id     uuid NOT NULL,
    share_status  text NOT NULL DEFAULT 'ACTIVE',
    category_id   uuid NOT NULL,
    CONSTRAINT pk_share_scope_categories PRIMARY KEY (share_id, category_id),
    CONSTRAINT fk_share_scope_categories_share FOREIGN KEY (share_id, sharer_id, share_status)
        REFERENCES shares (id, sharer_id, status) ON DELETE CASCADE,
    CONSTRAINT fk_share_scope_categories_category FOREIGN KEY (category_id, sharer_id)
        REFERENCES categories (id, owner_id),
    CONSTRAINT ck_share_scope_categories_active CHECK (share_status = 'ACTIVE')
);
CREATE INDEX ix_share_scope_categories_category ON share_scope_categories (category_id, sharer_id);

-- +goose Down
DROP TABLE share_scope_categories;
DROP TABLE shares;
DROP TABLE share_requests;
```
