# TCalendar 작업 실행 계획

| 항목 | 내용 |
|---|---|
| 문서 버전 | v0.6 (초안) |
| 작성일 | 2026-12-06 |
| 최종 수정일 | 2026-12-08 |
| 변경 이력 | 아래 "변경 이력" 표 참조 |
| 입력 문서 | [도메인 정의서](1-domain-definition.md) v0.11 · [PRD](2-prd.md) v0.7 · [사용자 시나리오](3-user-scenario.md) v0.2 · [와이어프레임](4-wireframe.md) v0.6 · [아키텍처](5-architecture.md) v0.6 · [데이터 모델](6-erd.md) v0.3 · [API 설계](7-api-design.md) v0.3 · [프로젝트 구조 원칙](8-project-principle.md) v0.9 |
| 범위 안내 | MVP(Q-60)를 구현하는 데이터베이스·백엔드·프론트엔드 작업을 1~3일 단위 Task로 나누고, 수행 작업·완료 조건·선행 관계·마일스톤을 정한다. 테스트 코드와 테스트 환경, CI 워크플로, 배포·호스팅·인프라, 모니터링·경보·로그 수집, 운영 점검 작업은 다루지 않고 7.4절에 별도 계획으로 넘긴다. 규칙과 요구사항은 다시 쓰지 않고 ID로 참조한다. |
| 표기 | **[결정]** 입력 문서에 없던 정책으로 이해관계자가 확정한 것(7.1절 Q-xx, v0.1 기준 없음). **[가정]** 입력 문서에 없어 계획 수립에 필요해 직접 정한 값이나 해석(7.2절 A-xx). 확정이 필요하다. 모든 Task의 "예상 규모(일)"는 [가정] A-121이다. 표기가 없는 항목은 입력 문서의 규칙·요구사항·결정이다. |
| ID 체계 | 이 문서에서 정의: **DB-xx** 데이터베이스 Task, **BE-xx** 백엔드 Task, **FE-xx** 프론트엔드 Task(번호는 대체로 진행 순서). 참조: **BR-xx**, **UC-xx**(도메인 정의서) · **FR-xx**, **AC-xx**, **NFR-xx**, 마일스톤 **M1~M4**(PRD) · **SC-xx**(사용자 시나리오) · **SCR-xx**(와이어프레임) · **ADR-xx**(아키텍처) · **EP-xx**와 오류 코드(API 설계) · **PR-xx**, **DEP-xx**, **CODE-xx**, **OPS-xx**(프로젝트 구조 원칙) · **Q-xx** 결정, **A-xx** 가정(모든 문서에 걸친 하나의 순번). 번호: docs/ 전체에서 마지막으로 쓴 결정은 Q-271(도메인 정의서 v0.11, 예약 범위 Q-243~Q-269 포함), 가정은 예약 범위 끝 A-120(프로젝트 구조 원칙 A-111~A-120)이므로 이 문서는 Q-272, A-121부터 매긴다. |

### 변경 이력

| 버전 | 날짜 | 변경 내용 | 관련 ID |
|---|---|---|---|
| v0.1 | 2026-12-06 | 최초 작성(입력 문서 8개 기준). Task 74개(DB 9, BE 40, FE 25), 마일스톤별 진행 순서와 주 경로, 추적표(테이블 13개, EP 44개, SCR 17개, MVP FR 44개). 새 결정 없음, 새 가정 11건 | DB-01~DB-09, BE-01~BE-40, FE-01~FE-25, A-121~A-131 |
| v0.2 | 2026-12-06 | 로그 출력 위치 변경(아키텍처 Q-272) 반영: BE-01에 `internal/platform/logging`(개발 콘솔, 운영 파일 날짜 롤링·보존 정리), FE-06에 `shared/lib/logger`(운영 빌드 로깅 안 함)와 완료 조건 추가. 입력 문서를 아키텍처 v0.5, 구조 원칙 v0.4로 갱신 | Q-272, BE-01, FE-06 |
| v0.3 | 2026-12-06 | FE-04에 스타일 가이드 토큰(`shared/ui/tokens`, `shared/ui/fonts`)과 색 하드코딩 금지 린트(CODE-10, Q-299), FE-19에 오늘 강조·현재 시각 선(Q-298) 반영. 입력 문서 버전 갱신(와이어프레임 v0.6, 구조 원칙 v0.5) | Q-298, Q-299, FE-04, FE-19 |
| v0.4 | 2026-12-06 | 구현 중 확인한 완료 조건 문구 정정(정책 변경 없음): DB-01의 마이그레이션 상태 확인을 `goose version`으로(goose v3.28은 빈 디렉터리에서 `status`가 오류), BE-08의 엔드포인트 수를 API 설계 3.2절대로 21개로(EP-01~03, EP-10~16, EP-20~25, EP-30~34) | DB-01, BE-08 |
| v0.5 | 2026-12-07 | BE-25 완료 조건 2 문구 정정: BE-18 구독자가 `schedule/app`에서 `member/api` 이벤트 타입을 받고, 원칙 3.1절 표가 app의 Y/api 가져오기를 허용하므로(원칙 v0.6, Q-302) `member/api` 호출 위치(조회 포트는 어댑터만)와 `schedule/app`의 허용 범위(이벤트 타입만)를 구분해 적음 | BE-25, BE-18, DEP-03, Q-302 |
| v0.6 | 2026-12-08 | 컨테이너를 쓰지 않기로 함(사용자 결정, 아키텍처 v0.6 Q-307·Q-308, 원칙 v0.9 Q-309). 로컬 실행 구성을 `deploy/compose.yaml`에서 호스트 설치 도구 + `deploy/local/dev.ps1`로 바꾸고 DB-01·BE-06·BE-07의 수행 작업·완료 조건을 고쳐 다시 확인함(완료 유지). 1.3·1.4절, A-127, 7.4절 테스트 환경·배포·인프라 행 수정. 운영 Caddyfile·systemd 유닛·설치·배포 스크립트·릴리스 빌드 스크립트는 이번 변경에서 Task 밖으로 추가(7.4절 배포·인프라 행에 기록) | Q-307, Q-308, Q-309, A-127, DB-01, BE-06, BE-07 |

---

## 1. 개요

### 1.1 목적
- 설계 문서(1~8)를 구현 작업으로 옮겨, 한 사람이 1~3일 안에 끝내고 하나의 PR로 검토할 수 있는 Task 목록과 그 순서를 정한다.
- 각 Task의 완료를 다른 사람이 판단할 수 있게 완료 조건을 결과 상태로 쓰고, 나중에 테스트 계획을 세울 수 있게 관련 AC를 붙인다.

### 1.2 입력 문서와의 관계

| 입력 | 이 계획에서 쓰는 것 |
|---|---|
| 도메인 정의서 v0.11 | 규칙 BR-xx, 유스케이스 UC-xx, 도메인 이벤트, 열거형 영문 값(4.4절) |
| PRD v0.7 | MVP FR-xx(전부 MVP, Q-60), AC-xx, NFR-xx, 마일스톤 M1~M4와 진행 순서(9.1절, Q-96) |
| 사용자 시나리오 v0.2 | 화면 흐름 확인용(SC-xx). Task 근거로는 직접 쓰지 않음 |
| 와이어프레임 v0.6 | 화면 SCR-01~SCR-17, 공통 레이아웃(4장), 공통 컴포넌트(6장), 고정 문구·메일 문구(6.7절) |
| 아키텍처 v0.5 | 백엔드 구조(5장), 프론트엔드 구조(6장), 횡단 관심사(7장), 기술 스택(8장), ADR-01~ADR-12 |
| 데이터 모델 v0.3 | 테이블 13개, 제약(4장), 조회와 인덱스(8장), 잠금 순서(9장), 마이그레이션 구성(10.1절), 부록 A DDL |
| API 설계 v0.3 | 엔드포인트 EP-01~EP-72(44개), 공통 규칙(2장), 오류 코드(7장) |
| 프로젝트 구조 원칙 v0.5 | 디렉터리 구조(7장, 수행 작업의 경로 기준), PR-xx, DEP-xx, CODE-xx, OPS-xx |

### 1.3 범위와 제외 범위

| 포함 | 제외(7.4절 별도 계획) |
|---|---|
| goose 마이그레이션 3개, sqlc 쿼리 파일과 생성 코드(DB) | 테스트 코드 작성(단위·통합·계약·E2E·접근성), 테스트 환경 구성(`internal/testkit`, `contract/test-vectors`, `vitest.config.ts`, `playwright.config.ts`, CI의 E2E 실행 구성) |
| 컨텍스트별 도메인·유스케이스·어댑터, `platform` 기반, 주기 작업과 메일 워커(BE) | CI 워크플로(`.github/workflows/`), PR 템플릿, Dependabot, 브랜치 보호 규칙 |
| 화면 17개, 공통 레이아웃·컴포넌트, API 클라이언트(FE) | 배포·호스팅·인프라(배포 워크플로, 서버 준비, 비밀 주입). 운영 Caddyfile·systemd 유닛·설치·배포 스크립트·릴리스 빌드는 v0.6에서 Task 밖으로 추가했다(7.4절) |
| 코드 안 횡단 관심사: 설정 읽기, 로깅 호출(접근 로그, 요청 ID), 요청 제한, CSRF, 오류 응답 | 모니터링·경보·로그 수집(Prometheus 지표, 경보, 생존·준비 확인 엔드포인트) |
| 구현에 필요한 생성물과 구조 강제 설정: sqlc 생성, OpenAPI 명세와 TS 타입 생성, depguard·forbidigo·ESLint 경계 규칙, 로컬 같은 출처 실행 구성([가정] A-127) | 운영 점검(정합성 점검 C1~C5, 비기능 측정, 취약점 점검, [가정] A-128) |

### 1.4 Task ID 체계
- **DB-xx**: `backend/db/migrations/`, `backend/db/queries/`, `backend/sqlc.yaml`, sqlc 생성 코드, 로컬 PostgreSQL 구성.
- **BE-xx**: `backend/`의 Go 코드, `contract/openapi/openapi.yaml`, 로컬 같은 출처 실행 구성(`deploy/local/dev.ps1`, `deploy/caddy/Caddyfile.local`, v0.6부터 컨테이너 없음).
- **FE-xx**: `frontend/`의 Next.js 코드와 설정, `scripts/`의 프론트 금지 파일 점검.
- 한 Task는 한 영역만 바꾼다. 다른 영역의 Task를 선행으로 둘 수 있다(예: BE가 DB를, FE가 BE를 선행으로 둠).

### 1.5 Task 작성 형식

```
#### BE-xx 제목
- 영역 / 마일스톤 / 예상 규모(일)
- 근거: 관련 문서 ID(BR, FR, AC, EP, SCR, ADR, 원칙 ID 등)
- 선행 Task: DB-xx, BE-xx … 또는 없음
- 수행 작업:
  - 구체적인 작업(8-project-principle.md 7장 기준 경로)
- 완료 조건:
  - [ ] 확인할 수 있는 결과 (관련 ID)
```

- "근거"의 AC-xx는 그 Task가 만드는 동작을 확인하는 인수 조건이며, 테스트 계획(7.4절)의 입력이다.
- 완료 조건은 테스트 코드를 요구하지 않는다. 로컬 실행 구성(BE-07)에서 마이그레이션 실행, API 직접 호출, 화면 조작으로 확인할 수 있는 상태로 쓴다([가정] A-131).
- 경로는 저장소 루트 기준이다. `X`는 컨텍스트(`member`, `schedule`, `sharing`)다.

---

## 2. 마일스톤과 진행 순서

### 2.1 마일스톤별 목표와 포함 Task

PRD 9.1절의 M1~M4와 진행 순서(회원·카테고리 → 일정 → 목록·캘린더 → 공유, Q-96)를 따른다. 각 영역의 기반 작업(프로젝트 골격, 공통 모듈, 공통 컴포넌트)은 M1 앞부분에 둔다([가정] A-122).

| 마일스톤 | 목표(PRD 9.1절) | 완료 기준 | 포함 Task | Task 수 | 규모(일) |
|---|---|---|---|---|---|
| M1 | 기반 + 회원·인증(이메일 인증, 비밀번호 재설정 포함), 카테고리(FR-01~FR-13) | M1 Task 완료 조건 충족(AC 통과 확인은 별도 테스트 계획) | DB-01~DB-03, DB-05, DB-06 · BE-01~BE-20 · FE-01~FE-13 | 38 | 74 |
| M2 | 일정, 반복, 드래그(서버), 완료, 시간대(FR-20~FR-28) | 위와 같음 | DB-07 · BE-21~BE-29 · FE-14~FE-16 | 13 | 28 |
| M3 | 목록·필터, 캘린더(FR-30~FR-35, FR-40~FR-44), 드래그 화면(FR-25, [가정] A-123) | 위와 같음 | DB-08 · BE-30, BE-31 · FE-17~FE-20 | 7 | 18.5 |
| M4 | 공유(FR-50~FR-59, FR-29), 카테고리 삭제·탈퇴의 공유 연쇄([가정] A-124) | 위와 같음 | DB-04, DB-09 · BE-32~BE-40 · FE-21~FE-25 | 16 | 33.5 |
| 합계 | | | | 74 | 154 |

- M1~M4는 MVP 안의 내부 마일스톤이며 따로 출시하지 않는다(PRD 9.1절).
- M1의 카테고리 삭제(FR-13)와 탈퇴(FR-06)는 이벤트 발행과 일정 컨텍스트 처리까지 하고, 공유 범위·공유 관계 처리는 공유 테이블이 생기는 M4의 BE-40이 붙인다([가정] A-124). AC-10, AC-16, AC-17의 공유 부분은 M4에서 완료된다.
- 영역별 진행: DB는 마이그레이션과 쿼리가 각 마일스톤 BE Task보다 앞서고, FE 화면 Task는 같은 기능의 BE 엔드포인트 Task 뒤에 둔다.

### 2.2 선행 관계와 주 경로

모든 Task와 선행 관계(6.1절 표의 "선행 Task" 열과 같다)를 그린다. 굵은 화살표(`==>`)와 굵은 테두리 노드가 주 경로다.

```mermaid
flowchart LR
    classDef db fill:#e8f1fb,stroke:#3a6ea5
    classDef be fill:#eaf6ea,stroke:#3c8a3c
    classDef fe fill:#fdf1e3,stroke:#c07a1c
    classDef crit stroke:#c00000,stroke-width:4px

    subgraph M1["M1 기반 + 회원·카테고리"]
        DB01["DB-01 로컬 DB·마이그레이션 골격"]
        DB02["DB-02 00001_member.sql"]
        DB03["DB-03 00002_schedule.sql"]
        DB05["DB-05 회원 쿼리"]
        DB06["DB-06 카테고리 쿼리"]
        BE01["BE-01 백엔드 골격·설정·시계"]
        BE02["BE-02 백엔드 린터·의존 규칙"]
        BE03["BE-03 DB 접근 기반·migrate"]
        BE04["BE-04 HTTP 공통 기반"]
        BE05["BE-05 인증·암호 기반"]
        BE06["BE-06 이벤트·작업 큐·메일 기반"]
        BE07["BE-07 로컬 같은 출처 실행 구성"]
        BE08["BE-08 OpenAPI 공통·회원·카테고리"]
        BE09["BE-09 회원 도메인"]
        BE10["BE-10 회원 저장소"]
        BE11["BE-11 가입·가입 인증"]
        BE12["BE-12 메일 워커·회원 주기 작업"]
        BE13["BE-13 로그인·갱신·로그아웃"]
        BE14["BE-14 인증 메일 다시 보내기"]
        BE15["BE-15 비밀번호 재설정"]
        BE16["BE-16 내 정보·비밀번호 변경"]
        BE17["BE-17 이메일 변경"]
        BE18["BE-18 카테고리 도메인·저장소·구독"]
        BE19["BE-19 카테고리 API"]
        BE20["BE-20 회원 탈퇴"]
        FE01["FE-01 프론트 골격"]
        FE02["FE-02 프론트 린터·경계 규칙"]
        FE03["FE-03 API 클라이언트·세션"]
        FE04["FE-04 공통 틀·탐색·토큰"]
        FE05["FE-05 공통 UI 컴포넌트"]
        FE06["FE-06 문구·오류 매핑·유틸"]
        FE07["FE-07 SCR-01 로그인"]
        FE08["FE-08 SCR-02·03 가입·인증 안내"]
        FE09["FE-09 SCR-04 인증 링크 확인"]
        FE10["FE-10 SCR-05·06 재설정"]
        FE11["FE-11 SCR-16 회원 정보"]
        FE12["FE-12 SCR-17 계정 보안"]
        FE13["FE-13 SCR-11 카테고리 관리"]
    end

    subgraph M2["M2 일정"]
        DB07["DB-07 일정 저장·완료 쿼리"]
        BE21["BE-21 OpenAPI 일정·캘린더"]
        BE22["BE-22 localtime"]
        BE23["BE-23 기간·반복 규칙 모델"]
        BE24["BE-24 회차·파생 값·진행 상태"]
        BE25["BE-25 일정 저장소·시간대 포트"]
        BE26["BE-26 일정 등록·검증"]
        BE27["BE-27 상세·수정·삭제"]
        BE28["BE-28 드래그 이동·완료 표시"]
        BE29["BE-29 시간대 변경 재계산"]
        FE14["FE-14 SCR-10 일정 폼 기본"]
        FE15["FE-15 반복·DST 안내·완료 확인"]
        FE16["FE-16 SCR-09 일정 상세"]
    end

    subgraph M3["M3 목록·캘린더"]
        DB08["DB-08 목록·캘린더 조회 쿼리"]
        BE30["BE-30 일정 목록 EP-40"]
        BE31["BE-31 캘린더·필터 선택지"]
        FE17["FE-17 필터 패널·시트"]
        FE18["FE-18 SCR-08 일정 목록"]
        FE19["FE-19 SCR-07 캘린더"]
        FE20["FE-20 캘린더 드래그"]
    end

    subgraph M4["M4 공유"]
        DB04["DB-04 00003_sharing.sql"]
        DB09["DB-09 공유 쿼리"]
        BE32["BE-32 OpenAPI 공유"]
        BE33["BE-33 공유 도메인"]
        BE34["BE-34 공유 저장소·포트"]
        BE35["BE-35 대상 찾기·요청·보낸 요청"]
        BE36["BE-36 받은 요청·승인·거절"]
        BE37["BE-37 공유 관계·취소·해제"]
        BE38["BE-38 요청 만료 작업"]
        BE39["BE-39 공유받은 일정 조회"]
        BE40["BE-40 공유 연쇄 처리"]
        FE21["FE-21 SCR-12·14 요청·보낸 요청"]
        FE22["FE-22 SCR-13 받은 요청"]
        FE23["FE-23 SCR-15 공유 관계"]
        FE24["FE-24 공유 배지·안내 띠"]
        FE25["FE-25 공유받은 일정 표시"]
    end

    BE01 ==> DB01
    DB01 ==> DB02
    DB02 ==> DB03
    DB03 ==> DB06
    DB06 ==> BE18
    BE18 ==> BE25
    BE25 ==> BE26
    BE26 ==> BE27
    BE27 ==> BE30
    BE30 ==> BE31
    BE31 ==> FE17
    FE17 ==> FE19
    FE19 ==> FE20
    FE20 ==> FE25

    DB02 --> DB05
    DB03 --> DB04
    DB04 --> DB09
    DB06 --> DB07
    DB07 --> DB08
    BE01 --> BE02
    BE01 --> BE03
    DB01 --> BE03
    BE01 --> BE04
    BE04 --> BE05
    BE03 --> BE06
    BE01 --> BE07
    DB01 --> BE07
    FE01 --> BE07
    BE01 --> BE09
    BE09 --> BE10
    BE03 --> BE10
    DB05 --> BE10
    BE10 --> BE11
    BE05 --> BE11
    BE06 --> BE11
    BE11 --> BE12
    BE06 --> BE12
    BE10 --> BE13
    BE05 --> BE13
    BE11 --> BE14
    BE13 --> BE14
    BE13 --> BE15
    BE12 --> BE15
    BE13 --> BE16
    BE16 --> BE17
    BE12 --> BE17
    BE09 --> BE18
    BE03 --> BE18
    BE18 --> BE19
    BE05 --> BE19
    BE16 --> BE20
    BE18 --> BE20
    BE08 --> BE21
    BE01 --> BE22
    BE22 --> BE23
    BE23 --> BE24
    BE23 --> BE25
    DB07 --> BE25
    BE24 --> BE26
    BE05 --> BE26
    BE26 --> BE28
    BE24 --> BE29
    BE25 --> BE29
    BE16 --> BE29
    DB08 --> BE30
    BE21 --> BE32
    BE01 --> BE33
    BE33 --> BE34
    BE19 --> BE34
    DB09 --> BE34
    BE34 --> BE35
    BE35 --> BE36
    BE34 --> BE37
    BE34 --> BE38
    BE06 --> BE38
    BE34 --> BE39
    BE31 --> BE39
    BE34 --> BE40
    BE20 --> BE40
    FE01 --> FE02
    FE01 --> FE03
    BE08 --> FE03
    FE03 --> FE04
    FE04 --> FE05
    FE03 --> FE06
    FE05 --> FE07
    FE06 --> FE07
    BE13 --> FE07
    FE05 --> FE08
    FE06 --> FE08
    BE11 --> FE08
    BE14 --> FE08
    FE08 --> FE09
    BE17 --> FE09
    FE05 --> FE10
    FE06 --> FE10
    BE15 --> FE10
    FE05 --> FE11
    FE06 --> FE11
    BE16 --> FE11
    FE11 --> FE12
    BE17 --> FE12
    BE20 --> FE12
    FE05 --> FE13
    FE06 --> FE13
    BE19 --> FE13
    FE13 --> FE14
    BE27 --> FE14
    FE14 --> FE15
    FE14 --> FE16
    BE28 --> FE16
    FE05 --> FE17
    FE06 --> FE17
    FE17 --> FE18
    FE16 --> FE18
    BE30 --> FE18
    FE16 --> FE19
    BE31 --> FE19
    BE28 --> FE20
    FE05 --> FE21
    FE06 --> FE21
    BE35 --> FE21
    FE21 --> FE22
    FE13 --> FE22
    BE36 --> FE22
    FE21 --> FE23
    BE37 --> FE23
    FE22 --> FE24
    FE18 --> FE25
    FE19 --> FE25
    BE39 --> FE25

    class DB01,DB02,DB03,DB04,DB05,DB06,DB07,DB08,DB09 db
    class BE01,BE02,BE03,BE04,BE05,BE06,BE07,BE08,BE09,BE10,BE11,BE12,BE13,BE14,BE15,BE16,BE17,BE18,BE19,BE20 be
    class BE21,BE22,BE23,BE24,BE25,BE26,BE27,BE28,BE29,BE30,BE31,BE32,BE33,BE34,BE35,BE36,BE37,BE38,BE39,BE40 be
    class FE01,FE02,FE03,FE04,FE05,FE06,FE07,FE08,FE09,FE10,FE11,FE12,FE13,FE14,FE15,FE16,FE17,FE18,FE19,FE20,FE21,FE22,FE23,FE24,FE25 fe
    class BE01,DB01,DB02,DB03,DB06,BE18,BE25,BE26,BE27,BE30,BE31,FE17,FE19,FE20,FE25 crit
```

**주 경로**(선행 관계를 따라 예상 규모를 더한 가장 긴 경로, 15개 Task, 31.5일 [가정] A-121):

BE-01(1.5) → DB-01(1) → DB-02(2) → DB-03(2) → DB-06(1) → BE-18(2) → BE-25(1.5) → BE-26(2) → BE-27(3) → BE-30(3) → BE-31(3) → FE-17(2.5) → FE-19(3) → FE-20(2) → FE-25(2)

- 주 경로는 스키마 → 카테고리 → 일정 저장·수정 → 목록·캘린더 조회 → 필터 → 캘린더 화면 → 드래그 → 공유받은 일정 표시로 이어진다. 회원·인증 줄기(BE-09~BE-17, FE-07~FE-12)와 공유 줄기(BE-33~BE-38, FE-21~FE-24)는 여유가 있어 병렬로 진행할 수 있다.
- 주 경로를 줄이려면 BE-27(3일)과 BE-30·BE-31(각 3일)을 먼저 착수하고, FE-17의 필터 UI를 BE-31 응답 형식(OpenAPI, BE-21)만으로 먼저 만들어 두는 방식이 있다(선행 관계는 바꾸지 않음).
- 달력 일정(시작일·종료일)은 담당 인원과 병렬 수가 정해지지 않아 산정하지 않는다(7.3절 미결 #1).

---

## 3. 데이터베이스 Task (DB-xx)

#### DB-01 로컬 PostgreSQL과 마이그레이션 디렉터리 골격
- 데이터베이스 / M1 / 1일 [가정]
- 근거: 데이터 모델 1.4절·10.1절·Q-185, ADR-09, OPS-08, DEP-12, Q-247
- 선행 Task: BE-01
- 수행 작업:
  - 로컬 PostgreSQL 18은 개발 기기에 직접 설치한다(v0.6, 아키텍처 Q-308). 로컬 실행 스크립트 `deploy/local/dev.ps1`이 `deploy/.env`의 `TC_DEV_DB_*`로 접속해 DB(`tcalendar`)가 없으면 만들고 `TC_DATABASE_URL`을 만들어 넘긴다. 키는 `deploy/.env.example`과 `backend/.env.example`에 둔다
  - `backend/db/migrations/`, `backend/db/queries/`, `backend/db/embed.go`(마이그레이션 파일 embed) 생성
  - goose 실행 방법을 `go tool goose`(BE-01의 `tool` 지시어)로 고정
- 완료 조건:
  - [x] `pwsh deploy/local/dev.ps1 migrate`가 호스트의 PostgreSQL 18에 접속해 DB를 만들거나 확인하고 마이그레이션을 오류 없이 마친다 (Q-247, Q-308)
  - [x] 빈 마이그레이션 디렉터리에 `go tool goose version`이 DB에 연결해 버전 0을 오류 없이 보인다(goose v3.28의 `status`는 마이그레이션 파일이 없으면 "no migration files found"로 끝나므로 `status`는 DB-02 이후 확인) (OPS-08)
  - [x] `backend/db/embed.go`가 `go build ./...`에 포함되어 빌드된다 (데이터 모델 10.1절)

#### DB-02 회원 컨텍스트 마이그레이션 00001_member.sql
- 데이터베이스 / M1 / 2일 [가정]
- 근거: 데이터 모델 3.1~3.6절·3.14절·4.1~4.3절·부록 A, BR-02, BR-07~BR-09, BR-50~BR-53, NFR-14, NFR-21~NFR-23, NFR-28, Q-181, Q-183~Q-185, Q-190, Q-192 · AC-02, AC-04, AC-69, AC-73
- 선행 Task: DB-01
- 수행 작업:
  - `backend/db/migrations/00001_member.sql`에 `members`, `member_links`, `mail_send_records`, `login_failures`, `auth_sessions`, `refresh_tokens`, `password_recheck_failures` 7개 테이블을 부록 A DDL대로 작성(`-- +goose Up` / `-- +goose Down`)
  - 4.1절 유일·부분 유일 인덱스(`uq_members_login_id`, `uq_members_active_email_key`, `uq_members_id_status` 등), 4.2절 CHECK(`ck_members_*`, `ck_member_links_*`, `ck_refresh_tokens_lifetime`, `ck_password_recheck_failures_count`), 4.3절 외래 키 삭제 동작, 8.5절 인덱스
  - `email_key` STORED 생성 컬럼(`translate`로 ASCII 영문만 소문자, Q-181)
- 완료 조건:
  - [x] 빈 DB에 00001이 적용되고(Up) 되돌려지고(Down) 다시 적용된다 (OPS-08, 데이터 모델 10.1절)
  - [x] 7개 테이블의 컬럼·제약·인덱스 이름이 데이터 모델 3장·4장·8.5절과 같다 (데이터 모델 1.4절)
  - [x] `members.status`, `member_links.purpose`의 CHECK 값이 도메인 정의서 4.4절 영문 값(PASSWORD_RESET 포함)과 같다 (CODE-04, Q-271)
  - [x] 같은 `login_id` 두 번째 삽입이 `uq_members_login_id` 위반(23505)으로, ACTIVE 두 행의 대소문자만 다른 이메일이 `uq_members_active_email_key` 위반으로 거부된다 (BR-02, BR-08, NFR-14)

#### DB-03 일정 컨텍스트 마이그레이션 00002_schedule.sql
- 데이터베이스 / M1 / 2일 [가정]
- 근거: 데이터 모델 3.7~3.9절·4장·5장·부록 A, BR-10, BR-13~BR-15, BR-21, BR-22, BR-24, BR-28, BR-60, Q-181, Q-182, Q-187, Q-189 · AC-12~AC-14, AC-18, AC-19, AC-22, AC-23
- 선행 Task: DB-02
- 수행 작업:
  - `backend/db/migrations/00002_schedule.sql`에 `categories`, `schedules`, `schedule_completions`를 부록 A DDL대로 작성
  - `name_key` 생성 컬럼과 `uq_categories_owner_name_key`, `uq_categories_owner_default`, `ck_categories_default_name`, 일정 CHECK 묶음(`ck_schedules_period_*`, `ck_schedules_frequency`, `ck_schedules_weekdays_*`, `ck_schedules_until_*`, `ck_schedules_input_local_*`, `ck_schedules_series_*`, `ck_schedules_completed_single` 등), 복합 외래 키(`fk_schedules_category_owner`, `schedule_completions → schedules(id, is_recurring)`)
  - 8.5절 인덱스 `ix_schedules_category_start`, `ix_schedules_owner`
- 완료 조건:
  - [x] 00001 다음에 00002가 Up/Down/Up 된다 (OPS-08)
  - [x] 3개 테이블의 컬럼·제약·인덱스 이름이 데이터 모델 3.7~3.9절, 4장, 8.5절과 같다 (데이터 모델 1.4절)
  - [x] 같은 소유자의 'Work'와 'work' 두 번째 삽입이 23505, 기본 카테고리 두 번째 삽입이 23505, 종일 일정 시작 > 종료가 23514로 거부된다 (BR-10, BR-14, BR-22)
  - [x] 요일 비트 1~127 범위와 비트 순서가 도메인 정의서 4.4절 Weekday(SUN~SAT) 순서로 주석에 적혀 있다 (Q-271, 데이터 모델 5.3절)

#### DB-04 공유 컨텍스트 마이그레이션 00003_sharing.sql
- 데이터베이스 / M4 / 1.5일 [가정]
- 근거: 데이터 모델 3.10~3.12절·4장·부록 A, BR-31~BR-33, BR-35~BR-37, BR-42, BR-46, Q-183, Q-185, Q-188, Q-270 · AC-10, AC-53, AC-57~AC-60, AC-62
- 선행 Task: DB-03
- 수행 작업:
  - `backend/db/migrations/00003_sharing.sql`에 `share_requests`, `shares`, `share_scope_categories`를 부록 A DDL대로 작성
  - `uq_share_requests_pending_pair`, `uq_shares_active_pair`, `ck_share_requests_*`(기한 168시간, 처리 시각, 메시지·요청자 상태), `ck_shares_*`(사유 4종, 철회 필드), `ck_share_scope_categories_active`, 복합 외래 키(`requester_id, requester_status → members(id, status)` ON UPDATE CASCADE, 범위 → 관계·카테고리)
  - 8.5절 인덱스 `ix_share_requests_*`, `ix_shares_*`, `ix_share_scope_categories_category`
- 완료 조건:
  - [x] 00001~00003이 빈 DB에 Up, 전체 Down, 다시 Up 된다 (OPS-08)
  - [x] `shares.revoke_reason` CHECK 값이 SHARER_CANCELED, REQUESTER_RELEASED, SCOPE_EMPTIED, MEMBER_WITHDRAWN이다 (Q-270, CODE-04)
  - [x] 같은 쌍의 두 번째 PENDING 요청과 두 번째 ACTIVE 관계가 23505로 거부된다 (BR-33, BR-42, NFR-14)
  - [x] 요청자 회원 상태를 WITHDRAWN으로 바꿀 때 메시지가 남은 요청이 있으면 23514로 실패한다 (BR-07, Q-188)

#### DB-05 회원 쿼리와 sqlc 설정
- 데이터베이스 / M1 / 2일 [가정]
- 근거: 데이터 모델 6.3절·7장·9.2절, ADR-09, DEP-04, DEP-12, BR-09, BR-50~BR-53, NFR-22, NFR-23, Q-106, Q-110, Q-133, Q-184, Q-190, Q-192 · AC-04, AC-05, AC-68, AC-69, AC-76
- 선행 Task: DB-02
- 수행 작업:
  - `backend/sqlc.yaml` 작성(pgx/v5, `member` 블록: 입력 `db/queries/member.sql`, 출력 `internal/member/adapter/postgres/sqlc`, uuid·timestamptz·date 타입 매핑). 다른 블록은 DB-06, DB-09에서 추가
  - `backend/db/queries/member.sql`: 회원 삽입·조회(식별자, 이메일 키, ID `FOR UPDATE`/`FOR SHARE`), 기한 지난 같은 식별자 인증 대기 가입 삭제, 조건부 활성화, 탈퇴 정리, 링크 생성·대체·사용 조건부 갱신·해시 기록, 최근 60분 발송 기록 개수와 삽입, 로그인 실패·재확인 실패 upsert·삭제, 세션·토큰 생성·회전·`FOR UPDATE` 조회·세션 삭제, 정리용 삭제(미인증 가입 168시간, 만료 링크·토큰, 60분 지난 발송 기록, 15분 지난 실패 행)
  - `sqlc generate`로 생성 코드 커밋
- 완료 조건:
  - [x] `go tool sqlc generate`가 오류 없이 끝나고 생성 코드가 `internal/member/adapter/postgres/sqlc`에만 생긴다 (DEP-04, ADR-09)
  - [x] `member.sql`이 회원 컨텍스트 소유 테이블 7개 외의 테이블을 참조하지 않는다 (DEP-04, 데이터 모델 2.1절)
  - [x] 업무 시각 비교가 모두 `$now` 매개변수를 쓰고 `now()`를 쓰지 않는다 (Q-185)
  - [x] 쿼리 이름이 PascalCase 동사로 시작한다 (CODE-03)

#### DB-06 카테고리 쿼리
- 데이터베이스 / M1 / 1일 [가정]
- 근거: 데이터 모델 8.4절·9.2절(카테고리 삭제, 탈퇴), BR-10, BR-12~BR-15, Q-186 · AC-12~AC-16
- 선행 Task: DB-03
- 수행 작업:
  - `backend/sqlc.yaml`에 `schedule` 블록 추가(입력 `db/queries/schedule.sql`, 출력 `internal/schedule/adapter/postgres/sqlc`)
  - `backend/db/queries/schedule.sql`의 카테고리 쿼리: 소유자별 목록, 기본 카테고리 생성, 추가, 이름 변경(`is_default = false`), `FOR UPDATE`·`FOR SHARE`(ID 순) 잠금, 소속 일정 수 집계(삭제 영향), 소속 일정의 기본 카테고리 이동, 기본 아닌 카테고리 삭제, 탈퇴 시 소유자 일정·카테고리 전체 삭제
  - `sqlc generate`
- 완료 조건:
  - [x] `sqlc generate` 후 카테고리 쿼리 함수가 `internal/schedule/adapter/postgres/sqlc`에 생긴다 (ADR-09)
  - [x] 이름 변경·삭제 쿼리가 `is_default = false` 조건을 가져 기본 카테고리를 바꾸지 못한다 (BR-10, 데이터 모델 4.5절)
  - [x] 여러 카테고리 잠금 쿼리가 `id` 오름차순으로 잠근다 (Q-186)

#### DB-07 일정 저장·완료 쿼리
- 데이터베이스 / M2 / 1.5일 [가정]
- 근거: 데이터 모델 5.3~5.6절·9.2절(일정 수정, 완료 표시, 드래그, 시간대 변경), BR-24, BR-27, BR-60, Q-139, Q-182, Q-189 · AC-25, AC-28, AC-31, AC-32, AC-86, AC-89
- 선행 Task: DB-06
- 수행 작업:
  - `backend/db/queries/schedule.sql`에 일정 삽입·전체 갱신(입력 기준 일시·파생 값 포함)·삭제, 소유자 조건 단건 조회와 `FOR UPDATE`, 드래그용 조건부 기간 갱신(소유자, 단일 일정), 단일 완료(`completed_at`) 갱신, 회차 완료 삽입(`ON CONFLICT DO NOTHING`)·삭제·전체 삭제·목록, `matched_completion_count` 갱신, 소유자의 시각 반복 일정 `FOR UPDATE`(id 순)와 `base_time_zone`·파생 값 갱신
  - `sqlc generate`
- 완료 조건:
  - [x] 단건 조회·변경 쿼리가 모두 소유자 ID 조건을 가져 남의 일정은 0행이 된다 (BR-20, NFR-26, Q-94)
  - [x] 시간대 변경용 갱신 쿼리가 `input_local_*`, `input_time_zone`, `start_at`, `end_at`을 바꾸지 않는다 (Q-189)
  - [x] `sqlc generate`가 오류 없이 끝난다 (ADR-09)

#### DB-08 일정 목록·캘린더 조회 쿼리
- 데이터베이스 / M3 / 2.5일 [가정]
- 근거: 데이터 모델 8.1~8.3절·8.6절, BR-26, BR-27, BR-29, Q-173, Q-187, PR-03, NFR-10, NFR-13, API 설계 2.5절·2.6절 · AC-39~AC-45, AC-47, AC-78, AC-91~AC-93
- 선행 Task: DB-07
- 수행 작업:
  - `backend/db/queries/schedule.sql`에 이름 있는 목록 쿼리 작성: 카테고리 ID 배열(내 것 + 백엔드가 넘긴 공유 범위), 기간 겹침(반열린 구간, 길이 0 포함), 진행 상태 필터 입력(백엔드가 넘긴 판정 기준), 정렬 3종(`startAsc`, `startDesc`, `endAsc`)과 동점 처리, 키셋 커서 조건, 101건 조회
  - 종일 일정 정렬 키 변환만 `AT TIME ZONE`으로(Q-187, PR-03 예외는 이 쿼리에만)
  - 캘린더 기간 후보 조회(`start_at < $qe`, 반복 판정 구간 겹침), 필터 선택지용 내 카테고리·범위 카테고리 조회
  - `sqlc generate`
- 완료 조건:
  - [x] `AT TIME ZONE`이 `schedule.sql`의 이름 있는 목록 쿼리에만 있다 (PR-03, Q-187)
  - [x] 목록 쿼리가 `ix_schedules_category_start`를 쓰는 실행 계획(EXPLAIN)을 보인다 (데이터 모델 8.5절)
  - [x] 정렬 3종의 1·2·3차 키와 무기한 반복의 위치가 API 설계 2.6절 표와 같다 (Q-173)
  - [x] `sqlc generate`가 오류 없이 끝난다 (ADR-09)

#### DB-09 공유 쿼리
- 데이터베이스 / M4 / 2.5일 [가정]
- 근거: 데이터 모델 6.2절·8.4절·9.2절(공유 요청, 승인, 거절·취소, 만료, 취소·해제, 카테고리 삭제, 탈퇴), BR-07, BR-16, BR-30~BR-47, Q-183, Q-186, Q-188 · AC-10, AC-16, AC-17, AC-51~AC-65
- 선행 Task: DB-04
- 수행 작업:
  - `backend/sqlc.yaml`에 `sharing` 블록 추가(출력 `internal/sharing/adapter/postgres/sqlc`)
  - `backend/db/queries/sharing.sql`: 요청 삽입, 같은 쌍 기한 지난 PENDING의 EXPIRED 전환, 요청 `FOR UPDATE`, 상태 조건부 갱신(승인·거절·취소·만료), 보낸 요청·받은 대기 요청 커서 목록, 받은 대기 건수, 관계 생성·`FOR UPDATE`·철회, 범위 행 삽입·삭제·교체, 보는 회원의 ACTIVE 범위(공유자별 카테고리 ID), 카테고리를 포함한 ACTIVE 관계, 탈퇴용(대기 요청 취소·만료, 보낸 요청 메시지 NULL, 관련 ACTIVE 관계 철회), 기한 지난 대기 요청 일괄 만료
  - `sqlc generate`
- 완료 조건:
  - [x] 승인·거절·취소 조건부 갱신이 `status = 'PENDING' AND expires_at > $now` 조건을 가진다 (BR-35, BR-36, AC-62)
  - [x] `sharing.sql`이 공유 컨텍스트 소유 테이블 3개 외를 참조하지 않는다 (DEP-04)
  - [x] `sqlc generate`가 오류 없이 끝난다 (ADR-09)

---

## 4. 백엔드 Task (BE-xx)

### 4.1 기반 (M1)

#### BE-01 백엔드 프로젝트 골격과 설정·시계
- 백엔드 / M1 / 1.5일 [가정]
- 근거: 8-project-principle 7.2절, PR-01, PR-05, PR-07, OPS-01, OPS-02, DEP-12, CODE-09, Q-236, Q-241, Q-248, 아키텍처 5.6절·7.10절
- 선행 Task: 없음
- 수행 작업:
  - `backend/go.mod`(모듈 `tcalendar/backend`, `go 1.27`, `toolchain`, `tool` 지시어로 sqlc·goose 고정)
  - `backend/cmd/tcalendar/main.go`(실행 모드 `serve` | `migrate` 분기, `time/tzdata` 내장), `wire.go`(조립 루트 빈 골격)
  - 컨텍스트·계층 디렉터리(`internal/{member,schedule,sharing}/{domain,app,adapter,api}`, `internal/platform/*`) 생성
  - `internal/platform/config`: `TC_` 환경 변수 읽기·형식 검증, 빠지면 기동 실패. `.env.example`(키만)
  - `internal/platform/clock`: 실제 시계와 고정 시계
  - `internal/platform/logging`: `log/slog` JSON 로거 구성. `TC_ENV=development`는 콘솔(표준 출력), `production`은 `TC_LOG_DIR`의 `tcalendar-YYYY-MM-DD.log`에 쓰고 날짜(UTC)가 바뀌면 새 파일로 롤링, 보존 기간(기본 30일, 설정 `TC_LOG_RETENTION_DAYS`)이 지난 파일 삭제 (아키텍처 Q-272, OPS-06)
- 완료 조건:
  - [x] `go build ./...`와 `go vet ./...`가 통과한다 (CODE-01)
  - [x] `TC_ENV=development`에서는 로그가 콘솔에, `production`에서는 `TC_LOG_DIR`의 날짜별 파일에 남고, 날짜가 바뀌면 새 파일로 롤링되며 보존 기간이 지난 파일이 지워진다 (Q-272, OPS-06)
  - [x] 필수 설정이 빠지면 `tcalendar serve`가 빠진 키 이름을 로그로 남기고 0이 아닌 코드로 끝난다 (OPS-01)
  - [x] `go tool sqlc version`, `go tool goose -version`이 `go.mod`에 고정된 버전으로 실행된다 (DEP-12)

#### BE-02 백엔드 린터와 의존 방향 규칙
- 백엔드 / M1 / 1일 [가정]
- 근거: DEP-01~DEP-06, CODE-01, CODE-05, CODE-08, CODE-09, OPS-01, Q-249, Q-257, 8-project-principle 3.4절·8.4절
- 선행 Task: BE-01
- 수행 작업:
  - `backend/.golangci.yml`: `depguard`(컨텍스트 × 계층 허용표 3.1절, 외부 모듈 위치 DEP-06), `forbidigo`(`time.Now`·`time.Since`·`time.Until`은 `platform/clock` 밖, `os.Getenv`는 `platform/config` 밖, `pgxpool.Pool` 직접 호출은 `platform/db` 밖, `log.`·`fmt.Print`·`slog.Default` 금지), `sloglint`, `errorlint`, `revive` exported(`domain`·`app`·`api`), `godox`
  - `scripts/`에 테이블 소유 점검 Go 스크립트(`db/queries/X.sql`이 소유 테이블만 참조, Q-249, Q-257). CI 연결은 제외(7.4절)
- 완료 조건:
  - [x] `golangci-lint run`이 골격 코드에서 위반 0건이다 (CODE-01)
  - [x] `member/app`에서 `platform`을 가져오는 임시 코드가 depguard 위반으로 보고된다 (DEP-02)
  - [x] `go run ./scripts/...` 테이블 소유 점검이 남의 테이블을 참조한 임시 쿼리를 위반으로 보고한다 (DEP-04)

#### BE-03 DB 접근 기반과 migrate 실행 모드
- 백엔드 / M1 / 1.5일 [가정]
- 근거: ADR-09, 아키텍처 7.4절, DEP-05, CODE-06, Q-185, Q-186, Q-239, OPS-08, 데이터 모델 10.1절
- 선행 Task: BE-01, DB-01
- 수행 작업:
  - `internal/platform/db`: pgx 풀(`TimeZone=UTC`), `context` 기반 트랜잭션 관리자(READ COMMITTED), 제약 이름 → 도메인 오류 매핑 등록·변환(23505, 23503, 23514), 40001·40P01 1회 재시도 후 `CONCURRENT_MODIFICATION` 오류
  - `cmd/tcalendar` `migrate` 모드: embed한 goose 마이그레이션 적용 후 River 마이그레이션(`rivermigrate`, 버전 고정)
- 완료 조건:
  - [x] `tcalendar migrate`가 빈 DB에 goose 마이그레이션과 River 테이블을 순서대로 적용하고, 다시 실행하면 변경 없이 끝난다 (OPS-08)
  - [x] 등록된 제약 이름의 위반이 매핑된 도메인 오류로, 등록되지 않은 제약 위반은 내부 오류로 바뀐다 (Q-239, CODE-06)
  - [x] 연결 세션 시간대가 UTC다(`SHOW TimeZone`) (Q-185)

#### BE-04 HTTP 공통 기반
- 백엔드 / M1 / 2.5일 [가정]
- 근거: API 설계 2.1절·2.2절(CSRF)·2.9절·2.10절, 아키텍처 7.7절·7.8절·7.11절, PR-06, CODE-06, CODE-08, OPS-04, OPS-06, Q-132, Q-201, Q-202, Q-224, NFR-24, NFR-26 · AC-11
- 선행 Task: BE-01
- 수행 작업:
  - `internal/platform/httpx`: Gin 엔진, `/api/v1` 아래 공개 그룹·인증 필요 그룹 분리(기본 인증 필요, PR-06), 요청 ID(`X-Request-Id`), `Cache-Control: no-store`, 접근 로그(slog, 허용 키만, OPS-06), panic → `500 INTERNAL_ERROR`
  - Problem Details 변환(`Code()`·`Kind()`·`Field()` 인터페이스만 보고 상태 코드 결정, `errors[]`, `requestId`), 바인딩 실패 `400 MALFORMED_REQUEST`, 형식 오류 `422 VALIDATION_FAILED`
  - CSRF 미들웨어(변경 메서드에 `Origin` 일치 + `X-TCalendar-CSRF: 1`, 아니면 `403 CSRF_REJECTED`), 신뢰 프록시 헤더 설정
  - 요청 제한: IP 토큰 버킷(1분 20회, Q-132)과 회원 토큰 버킷 미들웨어(1분 300회, 추가 버킷 등록 가능, Q-224), `429 RATE_LIMITED`와 `Retry-After`·`retryAfterSeconds`
- 완료 조건:
  - [x] 등록되지 않은 경로와 인증 필요 그룹의 경로가 토큰 없이 `401 UNAUTHENTICATED` 형식(Problem Details)으로 응답한다 (FR-07, AC-11, PR-06)
  - [x] `Origin`이나 `X-TCalendar-CSRF` 없는 `POST`가 `403 CSRF_REJECTED`로 응답한다 (NFR-24)
  - [x] 같은 IP에서 공개 엔드포인트 21번째 요청이 1분 안에 `429 RATE_LIMITED`와 `Retry-After`로 응답한다 (Q-132)
  - [x] 모든 응답에 `X-Request-Id`, `Cache-Control: no-store`가 있고 접근 로그 줄에 본문·쿠키·Authorization 값이 없다 (Q-201, OPS-06)

#### BE-05 인증·암호 기반
- 백엔드 / M1 / 2일 [가정]
- 근거: ADR-10, ADR-11, 아키텍처 7.1절·7.9절·7.10절, API 설계 2.2절, OPS-03, NFR-21, NFR-23~NFR-25, NFR-28, Q-203
- 선행 Task: BE-04
- 수행 작업:
  - `internal/platform/auth`: HS256 JWT 서명·검증(키 ID, 현재·이전 키, 알고리즘 고정, 15분), 인증 미들웨어(조립 루트에서 주입한 회원 상태 확인 함수로 탈퇴 회원 거부)
  - Refresh Token 쿠키 생성·삭제 함수 1개(`__Secure-tc_rt`, `HttpOnly; Secure; SameSite=Strict; Path=/api/v1/auth/sessions; Max-Age=1209600`)
  - argon2id 해시·검증(m=19 MiB, t=2, p=1, PHC 문자열, CPU 수 세마포어, 더미 해시), 256비트 무작위 값 생성과 SHA-256 해시, 상수 시간 비교
- 완료 조건:
  - [x] 만료·서명 불일치·알고리즘이 다른 Access Token이 인증 그룹에서 `401 UNAUTHENTICATED`가 된다 (NFR-23, NFR-25)
  - [x] 쿠키 속성이 API 설계 2.2절과 글자 그대로 같다 (Q-203, OPS-03)
  - [x] 해시 결과가 `$argon2id$`로 시작하고 파라미터를 담는다 (ADR-11, NFR-21)

#### BE-06 이벤트·작업 큐·메일 발송 기반
- 백엔드 / M1 / 2일 [가정]
- 근거: ADR-07, ADR-08, 아키텍처 5.4절·7.5절·7.6절, DEP-04, DEP-05, DEP-06, PR-05, Q-131, Q-133
- 선행 Task: BE-03
- 수행 작업:
  - `internal/platform/events`: 프로세스 내 동기 이벤트 디스패처(조립 루트에서 등록한 순서대로 같은 트랜잭션에서 실행, 구독자 오류 시 전체 되돌림)
  - `internal/platform/jobs`: River 클라이언트, 트랜잭션 안 작업 등록, 주기 작업 등록(리더 선출), 작업 인자 규칙(레코드 ID와 받는 주소만)
  - `internal/platform/mail`: go-mail SMTP 제출(587 STARTTLS / 465 TLS 설정), 텍스트 템플릿 렌더링
  - 로컬 실행 스크립트(`deploy/local/dev.ps1`)가 호스트에 설치한 Mailpit을 띄운다(v0.6, 실제 SMTP를 지정하지 않았을 때)
- 완료 조건:
  - [x] 트랜잭션 안에서 등록한 작업이 커밋되면 실행되고, 되돌리면 실행되지 않는다 (ADR-07)
  - [x] 구독자 하나가 오류를 내면 발행한 트랜잭션 전체가 되돌려진다 (ADR-08)
  - [x] 로컬에서 보낸 메일이 Mailpit에 도착한다 (아키텍처 4.3절)

#### BE-07 로컬 같은 출처 실행 구성
- 백엔드 / M1 / 1일 [가정]
- 근거: 아키텍처 4.3절·6.1절, ADR-02, OPS-02, Q-252, NFR-24, [가정] A-127
- 선행 Task: BE-01, DB-01, FE-01
- 수행 작업:
  - `deploy/local/dev.ps1`(PowerShell 7)이 Go 애플리케이션(빌드·`migrate`·`serve`, `backend/` 소스가 바뀌면 다시 빌드해 자동 재시작), Next.js 개발 서버, Caddy를 호스트 프로세스로 띄우고 끝낸다(`up`·`down`·`status`·`restart-api`·`restart-web`·`logs`). Go와 Next.js 개발 서버는 루프백에만 연다(v0.6, 아키텍처 Q-308)
  - `deploy/caddy/Caddyfile.local`(`/` → Next.js 개발 서버, `/api` → Go), `deploy/caddy/snippets/`(보안 헤더, `Referrer-Policy: no-referrer`, CSP 초안, `/api` 전달 규칙). 운영 `Caddyfile`은 제외(7.4절)
- 완료 조건:
  - [x] `pwsh deploy/local/dev.ps1 up` 후 한 출처(`https://localhost:9443`)에서 `/`는 웹 앱, `/api/v1/...`은 Go가 응답한다 (ADR-02, Q-252, Q-308)
  - [x] 응답에 snippets의 보안 헤더와 `Referrer-Policy: no-referrer`가 붙는다 (OPS-02, 아키텍처 7.6절)
  - [x] `frontend/next.config.ts`에 `rewrites`·`redirects`·`headers`가 없다 (OPS-02)

#### BE-08 OpenAPI 명세: 공통·인증·회원·카테고리
- 백엔드 / M1 / 2.5일 [가정]
- 근거: API 설계 2장·3장·4.1~4.4절·7장, TEST-05의 계약 원본 위치, Q-237, Q-244, CODE-03, CODE-04, [가정] A-126
- 선행 Task: 없음
- 수행 작업:
  - `contract/openapi/openapi.yaml`(OpenAPI 3.1): 서버 `/api/v1`, 보안 스키마(Bearer, 쿠키), 공통 자료형(Member, TokenResponse, MemberRef, OwnerRef, CategoryRef, Period, PeriodInput, Recurrence, 열거 값), Problem Details와 오류 코드 열거(7장 전부)
  - EP-01~EP-03, EP-10~EP-16, EP-20~EP-25, EP-30~EP-34의 요청·응답·오류
- 완료 조건:
  - [x] 명세가 OpenAPI 3.1 검증 도구에서 오류 0건이다 (Q-237)
  - [x] 오류 코드 열거가 API 설계 7.1·7.2절 표와 같은 집합이다 (CODE-03)
  - [x] 열거 값이 도메인 정의서 4.4절 값과 같다 (CODE-04, Q-270, Q-271)
  - [x] EP-01~EP-34의 21개 엔드포인트가 모두 경로·메서드와 함께 있다 (API 설계 3.2절)

### 4.2 회원 (M1)

#### BE-09 회원 도메인 모델
- 백엔드 / M1 / 2일 [가정]
- 근거: 도메인 정의서 4.1~4.4절, BR-01~BR-09, BR-50~BR-54, Q-80, Q-82, Q-85, Q-104, Q-136, CODE-02, CODE-06, CODE-09 · AC-02, AC-03, AC-66
- 선행 Task: BE-01
- 수행 작업:
  - `internal/member/domain`: Member, MemberStatus, LoginId(Q-82 형식), Email(Q-104 형식, 비교 키), DisplayName(1~30 코드 포인트), Password 정책(Q-80), TimeZone(tzdata로 읽기, 실패 시 UTC, Q-136), EmailVerificationLink·PasswordResetLink 규칙(24시간·30분, 1회용, 대체), 도메인 오류(`Code()`, `Kind()`, `Field()`)
  - `internal/member/api`: 이벤트 타입 MemberActivated, MemberWithdrawn, MemberTimeZoneChanged와 공개 조회 파사드 인터페이스(시간대, 표시 이름, 활성 회원 정확 일치)
- 완료 조건:
  - [x] 표시 이름 30자/31자, 비밀번호 8자(영문+숫자)/7자 입력이 각각 통과/`VALIDATION_FAILED` 필드 오류로 판정된다 (AC-03, BR-03, Q-80)
  - [x] 'Kim@Example.com'과 'kim@example.com'의 비교 키가 같고 비ASCII 문자는 접지 않는다 (BR-08, Q-104, Q-181)
  - [x] `member/domain`이 표준 라이브러리 외를 가져오지 않는다(depguard 통과) (DEP-02)

#### BE-10 회원 저장소와 제약 매핑
- 백엔드 / M1 / 1.5일 [가정]
- 근거: ADR-09, CODE-06, Q-239, 데이터 모델 4.4절, NFR-14
- 선행 Task: BE-09, BE-03, DB-05
- 수행 작업:
  - `internal/member/adapter/postgres`: DB-05 생성 코드를 쓰는 저장소(회원, 링크, 발송 기록, 로그인 실패, 재확인 실패, 세션·토큰)
  - 제약 매핑 표(`uq_members_login_id` → LOGIN_ID_UNAVAILABLE, `uq_members_active_email_key` → 인증 실패 등)와 `cmd/tcalendar/wire.go` 등록
- 완료 조건:
  - [x] 같은 로그인 식별자 동시 저장 중 하나가 `LOGIN_ID_UNAVAILABLE` 도메인 오류가 되고 500이 나지 않는다 (BR-02, NFR-14)
  - [x] `member/adapter/postgres`가 다른 컨텍스트의 생성 코드를 가져오지 않는다 (DEP-04, DEP-06)

#### BE-11 회원 가입과 가입 인증
- 백엔드 / M1 / 2.5일 [가정]
- 근거: UC-01, UC-21, FR-01, FR-08, BR-01, BR-02, BR-04, BR-08~BR-10, BR-50, BR-54, EP-10, EP-12, Q-100, Q-108, Q-110, Q-114, API 설계 2.11절, 아키텍처 5.5절·7.6절, NFR-29 · AC-01, AC-02, AC-66, AC-67, AC-69, AC-82, AC-84
- 선행 Task: BE-10, BE-05, BE-06
- 수행 작업:
  - `internal/member/app`: `RegisterMember`(기한 지난 같은 식별자 인증 대기 가입 삭제 → 생성 → 이메일 사용 여부 분기: 링크 레코드 + 인증 메일 작업 + 발송 기록 / 받는 계정 한도 확인 후 안내 메일 작업 + 발송 기록, 두 분기 DB 작업 수 동일), `VerifySignup`(링크 조건부 사용 → 활성화 → MemberActivated 발행, 토큰 미발급)
  - `internal/member/adapter/http`: EP-10(`202`, 입력 이메일·적용 시간대), EP-12(`204`, `400 LINK_INVALID` 단일화), 존재 비노출 응답을 한 함수에서 생성
- 완료 조건:
  - [x] 아무도 안 쓰는 이메일과 다른 활성 회원이 쓰는 이메일로 한 가입이 같은 상태 코드·본문 형식으로 응답하고, 둘 다 인증 대기 가입이 생기며 메일 작업 종류만 다르다 (AC-66, AC-84, BR-54, Q-108)
  - [x] 활성·인증 대기·탈퇴 회원의 식별자로 한 가입이 모두 `409 LOGIN_ID_UNAVAILABLE`이고, 기한(가입 + 168시간)이 지난 인증 대기 가입의 식별자는 가입된다 (AC-02, AC-69, BR-50)
  - [x] 유효한 가입 인증 링크로 `204`가 되고 회원이 ACTIVE가 되며 토큰·쿠키가 응답에 없다. 만료·사용·대체 링크는 `400 LINK_INVALID`이다 (AC-67, Q-114)
  - [x] 활성화 트랜잭션에서 MemberActivated가 발행된다(기본 카테고리 생성은 BE-18) (BR-10, Q-100)

#### BE-12 메일 발송 워커와 회원 주기 작업
- 백엔드 / M1 / 2.5일 [가정]
- 근거: ADR-04, ADR-07, 아키텍처 7.5절·7.6절, 데이터 모델 6.3절·7.7절, 와이어프레임 6.7절 메일 문구(Q-158), UC-22, BR-09, BR-50, BR-53, BR-54, NFR-28, Q-105, Q-131, Q-134, Q-207, OPS-03, OPS-06 · AC-67~AC-69, AC-75
- 선행 Task: BE-11, BE-06
- 수행 작업:
  - `internal/member/adapter/jobs`: 메일 발송 워커(링크 레코드가 최신·유효할 때만 128비트 이상 링크 값 생성 → 해시 기록 → 발송, 링크 주소는 Q-207 프래그먼트 형식, 재시도는 링크 유효 시간 안·안내 메일 24시간, 재시도마다 새 값)
  - 메일 템플릿 4종(가입 인증, 이메일 변경 인증, 비밀번호 재설정, 이미 가입된 이메일 안내), 와이어프레임 6.7절 문구
  - 주기 작업: 미인증 가입 삭제 15분(UC-22), 매일 만료 링크·만료 토큰·60분 지난 발송 기록·15분 지난 실패 행 정리
- 완료 조건:
  - [x] Mailpit에 도착한 인증 메일 링크가 `https://<도메인>/verify-email#<값>` 형식이고, DB·작업 인자·로그 어디에도 평문 링크 값이 없다 (NFR-28, Q-105, OPS-03)
  - [x] 발송 전에 다시 보내기로 대체된 링크 레코드의 작업은 메일을 보내지 않는다 (BR-09, Q-101)
  - [x] 가입 후 168시간이 지난 인증 대기 가입이 주기 작업 뒤 링크·발송 기록과 함께 없어진다 (UC-22, BR-50, Q-134)

#### BE-13 로그인·토큰 갱신·로그아웃
- 백엔드 / M1 / 3일 [가정]
- 근거: UC-02, FR-02, FR-03, FR-07, EP-01~EP-03, NFR-22~NFR-25, ADR-10, 아키텍처 7.1절, API 설계 5.4절·2.11절, Q-78, Q-79, Q-81, Q-107, Q-115, Q-184, Q-190, Q-209 · AC-04~AC-06, AC-11, AC-70, AC-84
- 선행 Task: BE-10, BE-05
- 수행 작업:
  - `internal/member/app`: 자격 증명 확인(형식 맞는 식별자 실패 기록, 5회·15분 잠금, 없는 식별자 더미 해시), 로그인(세션 생성, Refresh Token 해시 저장), 갱신(토큰 행 `FOR UPDATE`, 회전, 재사용 시 세션 전체 폐기), 로그아웃(현재 세션 삭제)
  - `internal/member/adapter/http`: EP-01(`TokenResponse` + 쿠키, 인증 대기 + 올바른 비밀번호는 `403 EMAIL_VERIFICATION_REQUIRED`와 입력 이메일), EP-02, EP-03(항상 `204`, 쿠키 삭제)
  - 인증 미들웨어용 회원 상태 확인 함수를 `member/api`로 공개하고 `wire.go`에서 `platform/auth`에 주입
- 완료 조건:
  - [x] 틀린 비밀번호 5회 뒤 올바른 비밀번호가 15분 동안 `429 LOGIN_LOCKED`이고, 1~5회 실패와 없는 식별자는 같은 `401 INVALID_CREDENTIALS` 본문이다 (AC-04, NFR-22, Q-209)
  - [x] 인증 대기 가입의 올바른 비밀번호 로그인이 토큰 없이 `403 EMAIL_VERIFICATION_REQUIRED`와 그 가입에 입력한 이메일을 준다 (AC-70, AC-84, Q-115)
  - [x] 회전된 Refresh Token으로 갱신하면 `401 REFRESH_TOKEN_INVALID`이고 그 세션의 최신 토큰도 쓸 수 없게 된다 (AC-05, Q-78)
  - [x] 기기 X 로그아웃 뒤 X의 갱신은 거부되고 Y의 갱신은 성공한다 (AC-06, Q-79)

#### BE-14 가입 인증 메일 다시 보내기
- 백엔드 / M1 / 1.5일 [가정]
- 근거: UC-21, FR-02, FR-08, EP-11, BR-09, BR-54, Q-101, Q-106, Q-108, Q-110, Q-162, Q-208, Q-209 · AC-68, AC-70, AC-85
- 선행 Task: BE-11, BE-13
- 수행 작업:
  - `internal/member/app`: `ResendSignupVerification`(자격 증명 확인과 로그인 실패 계수 공유, 회원 행 `FOR UPDATE` → 최근 60분 3회 확인 → 이전 링크 대체 → 그 시점의 이메일 사용 여부로 인증 메일 또는 안내 메일)
  - `internal/member/adapter/http`: EP-11(`202` + 입력 이메일, `409 ALREADY_VERIFIED`, `429 EMAIL_REQUEST_LIMITED`)
- 완료 조건:
  - [x] 다시 보내기 뒤 이전 링크 L1이 `400 LINK_INVALID`가 된다 (AC-68, BR-09)
  - [x] 최근 60분 안 네 번째 요청이 메일 작업 없이 `429 EMAIL_REQUEST_LIMITED`이고, 주소 사용 여부와 관계없이 같은 시점에 걸린다 (AC-68, AC-85, Q-110)
  - [x] 사용 중이던 주소가 비면 다음 다시 보내기에 인증 메일 작업이 등록된다 (AC-85, Q-108)

#### BE-15 비밀번호 재설정
- 백엔드 / M1 / 2일 [가정]
- 근거: UC-24, FR-09, EP-14~EP-16, BR-52, BR-53, Q-64, Q-79, Q-97, Q-102, Q-106, Q-107, Q-207, API 설계 5.6절·2.11절, NFR-29 · AC-74~AC-77
- 선행 Task: BE-13, BE-12
- 수행 작업:
  - `internal/member/app`: 재설정 요청(`@` 유무로 이메일/식별자 조회, 활성 회원이고 계정당 60분 3회 미만이면 이전 링크 대체·새 링크·작업, 모든 분기 같은 조회 단계), 링크 확인(소모 없음), 완료(링크 조건부 사용 → 해시 갱신 → 모든 세션 삭제 → 로그인 실패·재확인 실패 행 삭제)
  - `internal/member/adapter/http`: EP-14(`202`), EP-15(`204`/`400 LINK_INVALID`), EP-16(`204` + 쿠키 삭제)
- 완료 조건:
  - [x] 활성 회원·없는 식별자·인증 대기·탈퇴 회원 요청이 모두 같은 `202` 응답이고 메일 작업은 활성 회원에만 생긴다 (AC-74, BR-52)
  - [x] 식별자와 이메일 요청이 합산되어 60분 안 네 번째는 응답은 같고 메일 작업이 없다 (AC-76, Q-106)
  - [x] 30분 지난 링크, 쓴 링크, 새 요청으로 대체된 링크가 `400 LINK_INVALID`이고 비밀번호가 바뀌지 않는다 (AC-75, BR-53)
  - [x] 재설정 완료 뒤 모든 기기의 갱신이 실패하고 로그인 잠금이 풀린다 (AC-77, Q-79, Q-97)

#### BE-16 내 정보·시간대 목록·비밀번호 변경
- 백엔드 / M1 / 2.5일 [가정]
- 근거: UC-03, FR-04, FR-05, FR-28, EP-20~EP-22, EP-25, BR-03, BR-04, BR-06, Q-79, Q-83, Q-136, Q-211, Q-223, 아키텍처 5.5절, 데이터 모델 7.8절 · AC-07~AC-09, AC-36
- 선행 Task: BE-13
- 수행 작업:
  - `internal/member/app`: 내 정보 조회, 표시 이름·시간대 수정(시간대 변경 시 MemberTimeZoneChanged 발행), 현재 비밀번호 재확인(회원당 연속 5회·15분 잠금, 로그인 실패와 별도 계수, EP-22~EP-24 공용), 비밀번호 변경(다른 세션 삭제, 현재 세션 새 토큰)
  - 지원 시간대 목록 생성(빌드 때 tzdata에서 대표 이름 추출, Q-211)
  - `internal/member/adapter/http`: EP-20, EP-21, EP-22, EP-25
- 완료 조건:
  - [x] EP-20 응답에 이메일은 현재 인증된 주소만 있고 변경 대기 정보가 없다 (AC-07, BR-54, Q-108)
  - [x] 지원하지 않는 시간대 수정은 `TIME_ZONE_UNSUPPORTED` 필드 오류이고, 지원하는 값은 저장되며 MemberTimeZoneChanged가 발행된다 (BR-06, Q-136)
  - [x] 현재 비밀번호 5회 연속 틀림 뒤 `429 CURRENT_PASSWORD_LOCKED`가 되고 로그인 세션은 유지된다 (Q-223)
  - [x] 비밀번호 변경 뒤 다른 기기의 갱신은 실패하고 현재 기기는 새 토큰으로 계속 쓴다 (AC-09, Q-79)

#### BE-17 이메일 변경 요청과 인증
- 백엔드 / M1 / 2일 [가정]
- 근거: UC-23, FR-04, FR-08, EP-23, EP-13, BR-08, BR-51, BR-54, Q-99, Q-106, Q-109, Q-110, Q-223, API 설계 5.7절 · AC-71, AC-83
- 선행 Task: BE-16, BE-12
- 수행 작업:
  - `internal/member/app`: 이메일 변경 요청(재확인 → 회원 행 잠금 → 60분 3회 확인 → 이전 변경 링크 대체 → 새 주소 사용 여부 분기, 사용 중이면 변경 대기 없이 안내 메일), 변경 인증(링크 사용 → 이메일 갱신, 동시 인증은 유일 제약)
  - `internal/member/adapter/http`: EP-23(`202` 본문 없음), EP-13(`204`/`400 LINK_INVALID`)
- 완료 조건:
  - [x] 다른 활성 회원 주소로 한 요청과 미사용 주소 요청이 같은 `202`이고 앞의 경우 변경 대기 링크가 생기지 않으며 이전 변경 링크는 둘 다 무효가 된다 (AC-71, AC-83, BR-54, Q-109)
  - [x] 링크를 열기 전에는 이메일이 기존 주소이고, 연 뒤 새 주소로 바뀐다. 그사이 다른 회원이 그 주소로 인증을 마쳤으면 `400 LINK_INVALID`이다 (AC-71, BR-08)

#### BE-18 카테고리 도메인·저장소와 회원 이벤트 구독
- 백엔드 / M1 / 2일 [가정]
- 근거: UC-04~UC-07, UC-21, BR-07, BR-10, BR-12~BR-15, BR-17, Q-85, Q-100, ADR-08, 아키텍처 5.5절, DEP-03 · AC-01, AC-12~AC-15
- 선행 Task: BE-09, BE-03, DB-06
- 수행 작업:
  - `internal/schedule/domain`: Category, CategoryName(앞뒤 공백 제거, 1~20 코드 포인트, 비교 키), CategoryInitial(첫 사용자 인지 문자, Q-85), 기본 카테고리 보호 오류(`DEFAULT_CATEGORY_PROTECTED`)
  - `internal/schedule/adapter/postgres`: 카테고리 저장소와 제약 매핑(`uq_categories_owner_name_key` → CATEGORY_NAME_DUPLICATE)
  - `internal/schedule/app` 구독자: MemberActivated → 기본 카테고리 생성, MemberWithdrawn → 소유 일정·카테고리 삭제(카테고리 삭제됨 이벤트 없음). `schedule/api`에 CategoryDeleted 이벤트 타입
  - `wire.go`에 구독 등록
- 완료 조건:
  - [x] 가입 인증을 마친 회원의 카테고리가 '기본' 1개다 (AC-01, AC-12, BR-10, Q-100)
  - [x] '  Study  '가 'Study'로 저장되고 'work'가 있을 때 'Work' 추가가 CATEGORY_NAME_DUPLICATE가 된다 (AC-13, BR-13, BR-14)
  - [x] '업무'의 첫 글자가 '업'으로 계산된다 (AC-15, BR-17)

#### BE-19 카테고리 API
- 백엔드 / M1 / 2.5일 [가정]
- 근거: UC-05~UC-07, FR-10~FR-13, EP-30~EP-34, BR-10, BR-12~BR-16, Q-92, Q-94, 아키텍처 5.5절, 데이터 모델 9.2절 · AC-12~AC-17
- 선행 Task: BE-18, BE-05
- 수행 작업:
  - `internal/schedule/app`: 목록, 추가, 이름 수정(기본 불가, 자기와만 같은 대소문자 변경 허용), 삭제 영향 조회(소속 일정 수 + 공유 영향 포트, M1은 빈 구현), 삭제(대상 `FOR UPDATE` → 일정 기본 이동 → CategoryDeleted 발행 → 삭제)
  - `internal/schedule/adapter/http`: EP-30~EP-34(남의 것·없는 것 `404 CATEGORY_NOT_FOUND`)
- 완료 조건:
  - [x] 기본 카테고리 이름 수정·삭제 직접 요청이 `422 DEFAULT_CATEGORY_PROTECTED`이다 (AC-12, BR-10)
  - [x] 20자 통과, 21자·공백만·'기본'이 거부된다 (AC-14, BR-13, BR-14)
  - [x] 일정 3건이 있는 카테고리 삭제 뒤 3건이 '기본'에 있고 CategoryDeleted가 발행된다(공유 처리는 BE-40) (AC-16, BR-15)
  - [x] 다른 회원의 카테고리 ID로 한 수정·삭제가 `404 CATEGORY_NOT_FOUND`이다 (NFR-26, Q-94)

#### BE-20 회원 탈퇴
- 백엔드 / M1 / 2일 [가정]
- 근거: UC-04, FR-06, EP-24, BR-02, BR-07, BR-08, NFR-25, NFR-27, Q-72, Q-79, Q-183, Q-188, Q-223, 아키텍처 5.5절, 데이터 모델 6.4절·9.2절 · AC-10, AC-73
- 선행 Task: BE-16, BE-18
- 수행 작업:
  - `internal/member/app`: `WithdrawMember`(재확인 → 자기 회원 `FOR UPDATE` → MemberWithdrawn 발행 → 로그인 식별자 외 정보 삭제·WITHDRAWN → 인증 데이터·재확인 실패 행 삭제 → 대기 메일 작업 취소)
  - `wire.go`에 MemberWithdrawn 구독 순서 등록(공유 구독자 자리 → 일정 구독자, 공유 구독자는 BE-40)
  - `internal/member/adapter/http`: EP-24(`204` + 쿠키 삭제)
- 완료 조건:
  - [x] 탈퇴 뒤 회원 행에 ID·로그인 식별자·상태·탈퇴 시각만 남고 일정·카테고리·세션이 없다 (AC-10, BR-07, NFR-27, Q-183)
  - [x] 탈퇴한 회원의 Access Token 요청이 `401 UNAUTHENTICATED`, Refresh Token 갱신이 실패한다 (NFR-25)
  - [x] 탈퇴한 회원의 식별자로 가입은 거부되고 이메일로는 가입된다 (AC-73, BR-02, BR-08)

### 4.3 일정 (M2)

#### BE-21 OpenAPI 명세: 일정·캘린더
- 백엔드 / M2 / 2일 [가정]
- 근거: API 설계 2.5절·2.6절·4.5절·4.6절·6장, Q-205, Q-206, Q-216, Q-220, [가정] A-126
- 선행 Task: BE-08
- 수행 작업:
  - `contract/openapi/openapi.yaml`에 EP-40~EP-51 추가(필터·정렬·커서 파라미터, `meta.asOf`, `meta.ignoredFilters`, ScheduleAccess, 검증 전용 응답, 확인 필요 확장 필드 `clearedCompletionCount`)
- 완료 조건:
  - [x] 명세 검증 오류 0건, EP-40~EP-51의 12개 엔드포인트가 모두 있다 (Q-237)
  - [x] 목록·캘린더 쿼리 파라미터 이름과 반복 규칙이 API 설계 2.6절 표와 같다 (BR-29)

#### BE-22 현지 시각 해석 패키지 localtime
- 백엔드 / M2 / 2일 [가정]
- 근거: ADR-06, 아키텍처 7.3절, BR-04, BR-22, BR-61, Q-103, Q-111, PR-03, CODE-09 · AC-79, AC-80, AC-87, AC-88
- 선행 Task: BE-01
- 수행 작업:
  - `internal/schedule/domain/localtime`: 현지 일자·시각 + IANA 시간대 → 절대 시각(없거나 두 번 있는 시각은 전환 직전 오프셋으로 해석)과 밀린 폭 반환, 절대 시각 → 보는 회원 시간대 현지 일시(오프셋 포함), 날짜 값 타입
- 완료 조건:
  - [x] 뉴욕 2027-03-14 02:30이 03:30 EDT(밀린 폭 1시간), 2027-11-07 01:30이 앞의 01:30(-04:00)으로 해석된다 (BR-61, Q-103)
  - [x] 실행 환경 `TZ`를 UTC와 America/New_York으로 바꿔도 같은 결과를 낸다 (ADR-06)
  - [x] 패키지가 표준 라이브러리만 가져온다 (DEP-02)

#### BE-23 일정 기간·반복 규칙 모델과 저장 검증
- 백엔드 / M2 / 2.5일 [가정]
- 근거: 도메인 정의서 4.2·4.3절, BR-06, BR-11, BR-21, BR-22, BR-27, BR-28, BR-61, Q-70, Q-88, Q-111, Q-141, Q-189, Q-225 · AC-18, AC-19, AC-21~AC-23, AC-87
- 선행 Task: BE-22
- 수행 작업:
  - `internal/schedule/domain`: Schedule, Title·Memo(코드 포인트), SchedulePeriod(시각 쌍, 종일, BR-61로 정한 시작·종료와 단일 일정 시작 > 종료 거부), RecurrenceRule(주기, Weekday 집합, NONE/UNTIL_DATE, 종료일 ≥ 시작일, 시작일 요일 포함, 반복 규칙 현지 시각 기준 회차 겹침), RecurrenceInputBase(입력 현지 일시·입력 시간대, `baseIn`)
  - 검사 범위 구분: 기간·반복 규칙을 바꾸는 저장에서만 요일 포함·겹침 검사(Q-141)
- 완료 조건:
  - [x] 시작 시간만 입력, 시작 일자 > 종료 일자가 각각 `TIME_PAIR_INCOMPLETE`, `START_AFTER_END`이고 시간 없는 같은 날은 종일이다 (AC-19, BR-22)
  - [x] 매일 2027-03-01~03-02 종일 반복은 `RECURRENCE_OCCURRENCES_OVERLAP`, 03-01 10:00~03-02 10:00은 허용된다 (AC-22, BR-28)
  - [x] 뉴욕 02:30~03:15 단일 일정은 `START_AFTER_END`(정한 시작 03:30 포함), 02:30~03:30은 길이 0으로 허용된다 (AC-87, Q-111)
  - [x] 반복 종료일이 시작 일자보다 앞서면 `RECURRENCE_UNTIL_BEFORE_START`이다 (AC-23, Q-70)

#### BE-24 회차 계산·파생 값·진행 상태
- 백엔드 / M2 / 3일 [가정]
- 근거: BR-06, BR-24~BR-28, BR-60, BR-61, Q-111, Q-138, Q-141, Q-182, Q-189, Q-225, 아키텍처 7.3절, 데이터 모델 5.4절·5.7절 · AC-20, AC-23, AC-25, AC-31~AC-34, AC-42, AC-47, AC-79, AC-81, AC-88
- 선행 Task: BE-23
- 수행 작업:
  - `internal/schedule/domain`: 조회 기간과 겹치는 회차 계산(월말 보정, 종료일 포함, 밀린 시작만큼 종료 연장, 직전 회차 연장 종료 확인), 파생 값(판정 구간 끝, 총 회차 수, 일치하는 완료 기록 수), 진행 상태(BR-25 회차·단일, BR-26 반복 전체, 종일은 보는 회원 시간대), 완료 기록 정리 계산(BR-60, 지워질 수)
- 완료 조건:
  - [x] 2027-01-31 시작 매월 회차가 2/28, 3/31, 4/30이고 2028-02-29 시작 매년 회차가 2029~2031년 2/28, 2032년 2/29이다 (AC-20, BR-28)
  - [x] 뉴욕 매일 02:30~04:00의 2027-03-14 회차가 03:30~05:00이다 (AC-79, Q-111)
  - [x] 서울 2027-01-04(월) 08:00 입력 매주 월요일 반복을 뉴욕 기준으로 계산하면 기준이 2027-01-03 18:00이고, 서울로 돌아오면 입력값이 복원된다 (BR-06, Q-225, 데이터 모델 5.7절)
  - [x] 시각만 바꾼 수정은 지워질 기록 0건, 시작 요일을 바꾼 수정은 일치하지 않는 기록 수를 돌려준다 (AC-25, AC-86, BR-60)

#### BE-25 일정 저장소·제약 매핑과 소유자 시간대 포트
- 백엔드 / M2 / 1.5일 [가정]
- 근거: ADR-09, DEP-03, CODE-06, 아키텍처 5.3절·5.4절, 데이터 모델 4.4절, BR-04, BR-12, BR-20
- 선행 Task: BE-23, BE-18, DB-07
- 수행 작업:
  - `internal/schedule/adapter/postgres`: 일정·완료 기록 저장소, 제약 매핑(`fk_schedules_category_owner` → UNKNOWN_CATEGORY 등)
  - `internal/schedule/app` 포트 선언(소유자 시간대·표시 이름, 공유 범위 ShareScopeProvider)과 `internal/schedule/adapter/member`(member/api 호출) 구현, 공유 범위 포트의 빈 구현(M4에서 BE-39가 교체), 경계 타입은 `schedule/api`
- 완료 조건:
  - [x] 남의 카테고리 ID로 일정 저장 시 UNKNOWN_CATEGORY 필드 오류가 되고 500이 나지 않는다 (BR-12, Q-94)
  - [x] member 조회 포트(OwnerProfiles)의 `member/api` 호출은 `schedule/adapter/member`에만 있고, `schedule/app`은 `member/api`의 이벤트 타입(MemberActivated·MemberWithdrawn 구독)만 쓴다(depguard 통과) (DEP-03, 원칙 3.1절)

#### BE-26 일정 등록과 등록 검증 전용
- 백엔드 / M2 / 2일 [가정]
- 근거: UC-08, FR-20, FR-21, EP-41, EP-42, BR-11, BR-21, BR-22, BR-27, BR-28, BR-61, Q-112, Q-189, Q-206, Q-215, API 설계 6.5절 · AC-18, AC-19, AC-21~AC-23, AC-87, AC-88
- 선행 Task: BE-24, BE-25, BE-05
- 수행 작업:
  - `internal/schedule/app`: `RegisterSchedule`(카테고리 미지정 시 기본, 소유자 현재 시간대로 해석, 시각 반복은 입력 기준 일시 저장, 파생 값 계산), 등록 검증 전용(저장 없이 정한 시작·종료, BR-22 위반, 안내 여부)
  - `internal/schedule/adapter/http`: EP-41(`201` + `Location`), EP-42
- 완료 조건:
  - [x] 카테고리 없이 제목 100자·메모 1,000자 등록이 '기본'에 저장되고, 101자·1,001자·공백 제목이 필드 오류이다 (AC-18, BR-11, BR-21)
  - [x] EP-42가 뉴욕 2027-03-14 02:30 입력에 정한 시작 03:30을 돌려주고 DB에 행을 만들지 않는다 (AC-87, Q-112, Q-206)
  - [x] 2027-03-14 시작 매일 02:30~03:15 반복이 저장되고 첫 회차가 03:30~04:15로 응답된다 (AC-88)

#### BE-27 일정 상세·수정·수정 검증·삭제
- 백엔드 / M2 / 3일 [가정]
- 근거: UC-09, FR-21~FR-24, EP-43~EP-46, BR-20, BR-27, BR-41, BR-60, Q-113, Q-139, Q-189, Q-206, Q-214, 데이터 모델 9.2절 · AC-24~AC-27, AC-86, AC-89
- 선행 Task: BE-26
- 수행 작업:
  - `internal/schedule/app`: 상세(반복은 회차 기준, 진행 상태, ScheduleAccess), 수정(일정 `FOR UPDATE` → 지워질 완료 기록 수 재계산 → 확인 값과 비교 → 기록 삭제 → 갱신, 기간·반복 변경 시 입력 기준 일시 재설정), 수정 검증 전용(지워질 수 포함), 삭제
  - `internal/schedule/adapter/http`: EP-43, EP-44, EP-45, EP-46
- 완료 조건:
  - [x] 지워질 기록이 1건 이상인데 확인 수가 없거나 다르면 `409 COMPLETION_DELETION_CONFIRMATION_REQUIRED`와 현재 수를 주고 아무것도 지우지 않는다 (AC-89, Q-139)
  - [x] 시각만 바꾼 수정은 확인 없이 저장되고 3/3 기록이 유지된다. 반복 제거 확인 뒤 기록이 모두 지워진다 (AC-25, AC-86, BR-60)
  - [x] 다른 회원의 일정 조회·수정·삭제가 `404 SCHEDULE_NOT_FOUND`이다 (AC-27, NFR-26, Q-94)
  - [x] 반복 일정 삭제가 일정과 완료 기록을 모두 지운다 (BR-27, FR-24)

#### BE-28 드래그 이동과 완료 표시
- 백엔드 / M2 / 2일 [가정]
- 근거: UC-10, UC-11, FR-25, FR-26, EP-47~EP-49, BR-20, BR-22~BR-24, BR-61, Q-87, Q-111, Q-140, 아키텍처 6.4절 · AC-28~AC-32, AC-80, AC-90
- 선행 Task: BE-26
- 수행 작업:
  - `internal/schedule/app`: 드래그 이동(새 현지 시작만 받아 현지 길이 유지, BR-61로 정한 뒤 시작 > 종료면 거부, 반복 일정은 `SCHEDULE_NOT_MOVABLE`, 종일·시각 전환 거부), 단일 완료 표시·해제, 회차 완료 표시·해제(회차 존재 확인, 일치 완료 수 갱신)
  - `internal/schedule/adapter/http`: EP-47, EP-48, EP-49
- 완료 조건:
  - [x] 2027-03-03 10:00~03-04 12:00을 3/5로 옮기면 03-05 10:00~03-06 12:00이 된다 (AC-28, BR-23)
  - [x] 뉴욕 2027-03-13 02:30~03:15를 3/14로 옮기면 거부되고 원래 기간이 남는다. 02:30~04:00은 03:30~04:00이 된다 (AC-90, Q-140)
  - [x] 반복 일정 이동 요청이 `422 SCHEDULE_NOT_MOVABLE`이다 (AC-29)
  - [x] 매일 반복의 3/3 회차만 완료 기록이 남고 같은 요청 반복은 같은 결과다. 회차가 없는 날짜는 `NOT_AN_OCCURRENCE`이다 (AC-32, BR-24)

#### BE-29 시간대 변경에 따른 반복 일정 재계산
- 백엔드 / M2 / 1.5일 [가정]
- 근거: UC-03, BR-06, Q-138, Q-141, Q-189, Q-225, 아키텍처 5.5절·7.3절, 데이터 모델 5.6절·9.2절 · AC-08
- 선행 Task: BE-24, BE-25, BE-16
- 수행 작업:
  - `internal/schedule/app` 구독자: MemberTimeZoneChanged → 소유자의 시각 반복 일정 `FOR UPDATE`(id 순) → `base_time_zone`과 파생 값 재계산(입력값·절대 시각·요일·완료 기록은 그대로)
  - `wire.go` 구독 등록
- 완료 조건:
  - [x] 서울 회원이 뉴욕으로 바꾸면 시각 반복 일정의 `base_time_zone`이 America/New_York이 되고 판정 구간·총 회차 수·일치 완료 수가 새 기준으로 다시 계산된다. 종일 일정 행은 바뀌지 않는다 (AC-08, BR-06, Q-138)
  - [x] 재계산 뒤 `input_local_*`, `input_time_zone`, `start_at`, `end_at`, 완료 기록이 바뀌지 않는다 (Q-189)

### 4.4 목록·캘린더 (M3)

#### BE-30 일정 목록 조회
- 백엔드 / M3 / 3일 [가정]
- 근거: UC-12, FR-27, FR-30~FR-35, EP-40, BR-18, BR-26, BR-27, BR-29, BR-49, Q-76, Q-86, Q-173, Q-205, Q-216, API 설계 2.5절·2.6절·6장 · AC-39~AC-45, AC-78, AC-91~AC-93
- 선행 Task: BE-27, DB-08
- 수행 작업:
  - `internal/schedule/app`: 필터 해석(`sharer`, `category`, `status`, `from`·`to`를 보는 회원 시간대의 반열린 구간으로), 선택지에 없는 값 제외와 `meta.ignoredFilters`, 공유 범위 포트로 카테고리 집합 구성, 정렬, 100건 커서(마지막 키·ID·`asOf`·조건 지문, 위변조 방지 인코딩), 반복 일정 1건 전체 판정
  - `internal/schedule/adapter/http`: EP-40
- 완료 조건:
  - [x] 30회차 반복 1건과 단일 2건이 3건으로 시작 일시 오름차순으로 나온다 (AC-39, BR-27)
  - [x] 서울 회원 조회 기간 2027-03-01~03-07에 Q·S만 나오고 맞닿은 P·R은 빠지며, 길이 0 일정 U는 포함, T는 제외된다 (AC-43, AC-78, BR-29)
  - [x] 정렬 3종 결과가 AC-91 순서와 같다 (AC-91, Q-173)
  - [x] 시작 일시가 같은 250건이 100·100·50건으로 중복·누락 없이 나오고, 조건을 바꾼 커서는 `400 INVALID_CURSOR`이다 (AC-93, Q-205)

#### BE-31 캘린더 회차 조회와 필터 선택지
- 백엔드 / M3 / 3일 [가정]
- 근거: UC-13, FR-27, FR-31, FR-32, FR-35, FR-40~FR-43, EP-50, EP-51, BR-17, BR-18, BR-25, BR-27, BR-29, BR-49, Q-71, Q-220, NFR-13, 아키텍처 6.4절 · AC-40, AC-41, AC-45~AC-49, AC-81
- 선행 Task: BE-30
- 수행 작업:
  - `internal/schedule/app`: 조회 기간(42일 한도)의 회차 펼침, 회차별 진행 상태와 상태 필터, 내 일정 카테고리 첫 글자, 응답 일시는 보는 회원 오프셋, 필터 선택지('나' + 공유 범위 포트의 ACTIVE 공유자, 내 카테고리 + 공유받은 카테고리와 소유자 표시 이름)
  - `internal/schedule/adapter/http`: EP-50, EP-51
- 완료 조건:
  - [x] 매주 수요일 반복의 월 조회에서 모든 수요일 회차가 나오고 완료·기한 초과·시작 전이 회차별로 판정된다 (AC-47, BR-25)
  - [x] 주 조회에서 상태 필터 '기한 초과'만 고르면 03-02, 03-03 회차만 나온다 (AC-81, Q-71)
  - [x] 43일 기간 요청이 `QUERY_PERIOD_TOO_LONG` 필드 오류다 (Q-220)
  - [x] EP-51의 공유자 선택지가 M3 시점에 '나'만 있다(공유자는 BE-39에서 채워짐) (BR-49)

### 4.5 공유 (M4)

#### BE-32 OpenAPI 명세: 공유
- 백엔드 / M4 / 1.5일 [가정]
- 근거: API 설계 4.7절·4.8절, Q-212, Q-213, Q-218, [가정] A-126
- 선행 Task: BE-21
- 수행 작업:
  - `contract/openapi/openapi.yaml`에 EP-60~EP-67, EP-70~EP-72 추가(승인 결과 `outcome`, `unavailableCategoryIds`, 철회 기록 필드)
- 완료 조건:
  - [x] 명세 검증 오류 0건, 44개 엔드포인트 전부가 명세에 있다 (Q-237, API 설계 3.2절)
  - [x] RevokeReason 열거가 도메인 정의서 4.4절 값과 같다 (Q-270)

#### BE-33 공유 도메인 모델
- 백엔드 / M4 / 2일 [가정]
- 근거: 도메인 정의서 4.1절·6.1절·6.2절, BR-30~BR-47, Q-34, Q-43~Q-46, Q-270 · AC-52~AC-54, AC-56~AC-62
- 선행 Task: BE-01
- 수행 작업:
  - `internal/sharing/domain`: ShareRequest(메시지 1~200 코드 포인트, 자기 요청 금지 `SELF_SHARE_REQUEST`, 요청 시각 + 168시간 만료, PENDING에서만 전이), Share(ACTIVE/REVOKED, 범위 교체, 범위 제외와 비면 철회), ShareScope(1개 이상, `SHARE_SCOPE_EMPTY`), RevokeReason, 도메인 오류
- 완료 조건:
  - [x] 메시지 0자·공백만·201자가 필드 오류, 200자가 통과한다 (AC-52, BR-31)
  - [x] 요청 시각 + 168시간 정각부터 만료로 판정된다 (AC-62, BR-35)
  - [x] 범위 교체가 합집합이 아니라 새 집합이다 (AC-58, BR-43)

#### BE-34 공유 저장소와 컨텍스트 포트
- 백엔드 / M4 / 2.5일 [가정]
- 근거: DEP-03, ADR-08, ADR-09, 아키텍처 5.3절·5.4절, 데이터 모델 9.1절·9.2절, BR-30, BR-37, Q-186, Q-188
- 선행 Task: BE-33, BE-19, DB-09
- 수행 작업:
  - `internal/sharing/adapter/postgres`: 요청·관계·범위 저장소와 제약 매핑(`uq_share_requests_pending_pair` → SHARE_REQUEST_ALREADY_PENDING, `uq_shares_active_pair`, `fk_share_scope_categories_category` → SHARE_CATEGORY_UNAVAILABLE 등)
  - `internal/sharing/adapter/member`: 활성 회원 정확 일치 조회, 상대 회원 `FOR SHARE`, 표시 이름(member/api)
  - `schedule/api`에 카테고리 확인·잠금 파사드 추가, `internal/sharing/adapter/schedule`에서 호출
- 완료 조건:
  - [x] `sharing/app`이 다른 컨텍스트를 `api` 경유 포트로만 쓰고 depguard 위반이 없다 (DEP-01, DEP-03)
  - [x] 승인 트랜잭션이 회원 → 공유 요청 → 카테고리 → 공유 관계 순으로 잠근다(코드 순서 확인) (Q-186)

#### BE-35 공유 대상 찾기·공유 요청·보낸 요청·요청 취소
- 백엔드 / M4 / 2.5일 [가정]
- 근거: UC-14, UC-15, UC-18, FR-50~FR-53, FR-56, EP-60~EP-62, EP-67, BR-08, BR-30~BR-34, BR-36, BR-38, Q-89, Q-224, API 설계 2.9절·2.11절 · AC-51~AC-56, AC-72
- 선행 Task: BE-34
- 수행 작업:
  - `internal/sharing/app`: 대상 찾기(활성 회원 정확 일치만), 요청(상대 `FOR SHARE` → 같은 쌍 기한 지난 대기 만료 → 삽입), 보낸 요청 커서 목록(기한 지난 PENDING은 EXPIRED로 표시), 취소(조건부 갱신)
  - `internal/sharing/adapter/http`: EP-60, EP-61, EP-62, EP-67. EP-60·EP-61 합산 회원 버킷(1분 10회) 등록
- 완료 조건:
  - [x] 'kim'·탈퇴·인증 대기·이메일 입력이 모두 같은 `404 SHARE_TARGET_NOT_FOUND`이고 'kim01'은 표시 이름을 준다. 자기 식별자는 `422 SELF_SHARE_REQUEST`이다 (AC-51, AC-72, BR-30, BR-32)
  - [x] A→B 대기 중 재요청은 `409 SHARE_REQUEST_ALREADY_PENDING`, B→A 요청은 성공한다 (AC-53, BR-33)
  - [x] 승인된 요청 취소는 `409 SHARE_REQUEST_NOT_PENDING`, 만료된 요청 취소는 `409 SHARE_REQUEST_EXPIRED`이다 (AC-56, AC-62)
  - [x] EP-60·EP-61 합산 11번째 요청이 1분 안에 `429 RATE_LIMITED`이다 (Q-224)

#### BE-36 받은 요청·건수·승인·거절
- 백엔드 / M4 / 3일 [가정]
- 근거: UC-16, UC-17, FR-52, FR-54~FR-56, EP-63~EP-66, BR-35~BR-37, BR-42, BR-43, Q-55, Q-89, Q-212, Q-218, 데이터 모델 9.2절 · AC-55, AC-57~AC-62
- 선행 Task: BE-35
- 수행 작업:
  - `internal/sharing/app`: 받은 대기 요청 커서 목록(요청자 표시 이름·로그인 식별자·메시지·만료 시각), 대기 건수, 승인(요청자 `FOR SHARE` → 요청 `FOR UPDATE` → 카테고리 `FOR SHARE` → ACTIVE 관계 `FOR UPDATE` → 생성 또는 범위 교체 → 요청 조건부 갱신), 거절
  - `internal/sharing/adapter/http`: EP-63, EP-64, EP-65, EP-66
- 완료 조건:
  - [x] ACTIVE 관계가 없을 때 {업무} 승인이 새 관계를, 있을 때 {출장} 승인이 범위를 {출장}으로 교체하고 ACTIVE는 1개다 (AC-57, AC-58, BR-42, BR-43)
  - [x] 철회 기록이 있는 쌍의 승인이 새 ACTIVE 관계를 만들고 철회 기록은 남는다 (AC-59, Q-34)
  - [x] 취소와 승인이 동시에 오면 하나만 성공하고, 승인 직전 삭제된 카테고리가 있으면 `409 SHARE_CATEGORY_UNAVAILABLE`과 ID를 준다 (AC-60)
  - [x] 카테고리 0개 승인이 `SHARE_SCOPE_EMPTY`, 거절 뒤 요청자 목록에 REJECTED가 보인다 (AC-57, AC-61)

#### BE-37 공유 관계 조회·공유 취소·공유 해제
- 백엔드 / M4 / 2일 [가정]
- 근거: UC-19, UC-20, FR-57~FR-59, EP-70~EP-72, BR-42, BR-44~BR-46, Q-174, Q-213 · AC-63~AC-65
- 선행 Task: BE-34
- 수행 작업:
  - `internal/sharing/app`: 관계 조회(공유받는 중·공유 중·철회 기록, 상대 MemberRef, 범위, 철회 시각·사유), 공유 취소(공유자, SHARER_CANCELED), 공유 해제(요청자, REQUESTER_RELEASED): 관계 `FOR UPDATE` → 범위 삭제 → 철회
  - `internal/sharing/adapter/http`: EP-70, EP-71, EP-72
- 완료 조건:
  - [x] AC-63의 A 조회에 B(공유 중, 범위)와 C·D("철회됨", 사유 SHARER_CANCELED·SCOPE_EMPTIED)가 나온다 (AC-63, BR-46)
  - [x] 공유자 취소 뒤 관계가 REVOKED이고 범위 행이 없으며, 두 번째 취소는 `409 SHARE_ALREADY_REVOKED`이다 (AC-64, BR-44)
  - [x] 요청자가 아닌 회원의 해제 요청이 `404 SHARE_NOT_FOUND`이다 (AC-65, Q-94)

#### BE-38 공유 요청 만료 주기 작업
- 백엔드 / M4 / 1일 [가정]
- 근거: UC-18, FR-56, BR-35, ADR-04, Q-185, 아키텍처 7.5절, 데이터 모델 9.2절 · AC-62
- 선행 Task: BE-34, BE-06
- 수행 작업:
  - `internal/sharing/adapter/jobs`: 5분마다 `status = 'PENDING' AND expires_at <= $now`를 EXPIRED로(처리 시각 = 기한), `wire.go` 주기 작업 등록
- 완료 조건:
  - [x] 기한이 지난 대기 요청이 작업 실행 뒤 EXPIRED이고 처리 시각이 `expires_at`과 같다 (BR-35, Q-185)
  - [x] 작업이 돌기 전에도 기한 지난 요청의 승인은 `409 SHARE_REQUEST_EXPIRED`이다 (AC-62, ADR-04)

#### BE-39 공유받은 일정 조회 연결
- 백엔드 / M4 / 2.5일 [가정]
- 근거: FR-22, FR-27, FR-29, FR-31, FR-32, FR-42, BR-05, BR-18, BR-40, BR-41, BR-48, BR-49, DEP-03, Q-90, API 설계 6.4절 · AC-24, AC-26, AC-27, AC-34, AC-35, AC-37, AC-38, AC-40, AC-41, AC-48, AC-49
- 선행 Task: BE-34, BE-31
- 수행 작업:
  - `internal/sharing/adapter/schedule`: schedule의 ShareScopeProvider 구현(보는 회원의 ACTIVE 범위, 공유자 표시 이름, 요청마다 조회)으로 BE-25의 빈 구현 교체(`wire.go`)
  - `internal/schedule/app`: EP-40·EP-43·EP-50·EP-51에서 범위 일정을 SHARED_READ_ONLY와 OwnerRef로 응답, 범위 밖·변경 요청은 404
- 완료 조건:
  - [x] 뉴욕 회원 A가 서울 B의 15:00~16:00 일정을 01:00~02:00, 종일 일정은 같은 날짜로 받는다 (AC-35, BR-05)
  - [x] A의 공유받은 일정 수정·삭제·이동·완료 요청이 모두 `404 SCHEDULE_NOT_FOUND`이다 (AC-27, AC-37, BR-40)
  - [x] B가 일정 카테고리를 범위 밖으로 옮기면 A의 다음 조회에서 빠지고, 범위에 새 일정을 넣으면 나타난다 (AC-26, AC-38, BR-41, Q-90)
  - [x] EP-51 선택지에 ACTIVE 공유자와 '표시 이름 / 카테고리명'이 나오고 철회된 공유자는 없다 (AC-40, AC-41, BR-18, BR-49)

#### BE-40 카테고리 삭제·탈퇴의 공유 연쇄 처리
- 백엔드 / M4 / 2.5일 [가정]
- 근거: UC-04, UC-07, FR-06, FR-13, BR-07, BR-16, BR-47, Q-92, Q-183, Q-186, Q-188, Q-226, 아키텍처 5.5절, 데이터 모델 9.2절, [가정] A-124 · AC-10, AC-16, AC-17
- 선행 Task: BE-34, BE-20
- 수행 작업:
  - `internal/sharing/app` 구독자: CategoryDeleted → 그 카테고리를 가진 ACTIVE 관계 `FOR UPDATE` → 범위 행 삭제 → 비면 SCOPE_EMPTIED 철회. MemberWithdrawn → 대기 요청 CANCELED(기한 지났으면 EXPIRED) → 보낸 요청 메시지 삭제 → 관련 ACTIVE 관계 MEMBER_WITHDRAWN 철회
  - `wire.go` 구독 순서: MemberWithdrawn은 공유 구독자가 일정 구독자보다 먼저(아키텍처 5.5절)
  - 카테고리 삭제 영향 포트 구현(영향받는 관계와 범위 소멸 여부, Q-92)
- 완료 조건:
  - [x] 범위가 {운동}뿐인 관계는 '운동' 삭제 뒤 SCOPE_EMPTIED로 철회되고, {운동, 업무}는 {업무}로 줄고 ACTIVE로 남는다 (AC-16, AC-17, BR-16, BR-47)
  - [x] AC-10의 탈퇴 뒤 A→B, B→E 관계가 MEMBER_WITHDRAWN, C→B·B→D 요청이 CANCELED이고 B가 보낸 요청 메시지가 모두 NULL이다 (AC-10, BR-07, Q-188)
  - [x] EP-33 응답에 영향받는 공유 관계와 범위 소멸 여부가 나온다 (AC-17, Q-92)

---

## 5. 프론트엔드 Task (FE-xx)

### 5.1 기반 (M1)

#### FE-01 프론트엔드 프로젝트 골격
- 프론트엔드 / M1 / 2일 [가정]
- 근거: 8-project-principle 7.3절, ADR-02, ADR-12, DEP-10, DEP-12, CODE-01, Q-236, Q-246, 아키텍처 6.1절·6.6절·8장
- 선행 Task: 없음
- 수행 작업:
  - `frontend/package.json`(정확한 버전: Next.js 16.3.x, React 19.3.x, TypeScript 6.0.x, TanStack Query 5, React Hook Form 7, Zod 4, date-fns 4·@date-fns/tz, Tailwind CSS 4.3, FullCalendar 7.1, openapi-typescript, Prettier), `package-lock.json`, `.nvmrc`(Node.js 24)
  - `next.config.ts`(`output: 'export'`, `images.unoptimized`, `rewrites`·`redirects`·`headers` 없음), `tsconfig.json`(`strict`, `noUncheckedIndexedAccess`, `@/`), Tailwind 설정
  - `src/app/layout.tsx`, `src/app/page.tsx`, `(public)`·`(member)` 라우트 디렉터리와 7.3절 세그먼트별 빈 `page.tsx`, `src/features/{auth,member,category,schedule,calendar,sharing}/index.ts`, `src/shared/{api,lib,messages,ui}`
- 완료 조건:
  - [x] `npm ci` 후 `next build`가 `out/`에 정적 파일을 만든다 (ADR-02, DEP-10)
  - [x] `tsc --noEmit`과 Prettier 점검이 통과한다 (CODE-01, Q-246)
  - [x] 라우트 세그먼트가 8-project-principle 7.3절 표와 같다 (Q-236)

#### FE-02 프론트엔드 린터와 경계 규칙
- 프론트엔드 / M1 / 1일 [가정]
- 근거: DEP-07~DEP-11, CODE-01, CODE-09, OPS-03, Q-238, Q-241, Q-249, Q-257
- 선행 Task: FE-01
- 수행 작업:
  - `frontend/eslint.config.mjs`: typescript-eslint 타입 기반 규칙, `no-restricted-imports`(계층 방향, 기능 간 허용 의존 표와 공개 진입점, 금지 패키지, `next/headers`·`next/server`, `@date-fns/tz`는 `shared/lib/date`만), `no-restricted-globals`(`fetch`는 `shared/api`만, `localStorage`·`sessionStorage`·`indexedDB` 금지), `no-restricted-syntax`(`"use server"`)
  - `scripts/`에 금지 파일 점검 Go 스크립트(`route.ts`, 미들웨어 파일, `[` 동적 세그먼트). CI 연결은 제외
- 완료 조건:
  - [x] `npm run lint`가 골격에서 위반 0건이다 (CODE-01)
  - [x] `features/schedule`에서 `features/sharing`을 가져오는 임시 코드와 컴포넌트의 직접 `fetch`가 위반으로 보고된다 (DEP-08, DEP-09)
  - [x] 임시 `route.ts`를 두면 금지 파일 점검이 실패한다 (DEP-10)

#### FE-03 API 클라이언트·세션·타입 생성
- 프론트엔드 / M1 / 2.5일 [가정]
- 근거: 아키텍처 6.2절·6.3절·7.1절, API 설계 2.2절·2.10절, DEP-09, CODE-07, OPS-03, NFR-24, Q-202, Q-215, Q-224, Q-237, Q-244 · AC-05, AC-11
- 선행 Task: FE-01, BE-08
- 수행 작업:
  - `src/shared/api/generated/`: `contract/openapi/openapi.yaml`에서 openapi-typescript로 타입 생성(npm 스크립트)
  - `src/shared/api`: fetch 클라이언트(`/api/v1`, Bearer 첨부, 변경 메서드에 `X-TCalendar-CSRF: 1`, `401 UNAUTHENTICATED`에만 EP-02 갱신 후 1회 재시도, Web Locks로 탭 간 갱신 직렬화, 변경 요청·429 자동 재시도 없음), Problem Details → `ApiError`, 세션 Context(Access Token·회원 정보 메모리 보관). 갱신·재시도의 실제 동작 확인은 로그인 엔드포인트가 생긴 뒤 FE-07 완료 조건에서 한다
- 완료 조건:
  - [x] 생성 타입을 다시 만들어도 작업 트리 차이가 없다 (Q-237)
  - [x] 클라이언트가 보내는 변경 요청에 `X-TCalendar-CSRF: 1`이, 세션이 있으면 `Authorization: Bearer`가 붙는다(개발자 도구 네트워크 확인) (NFR-24, Q-203)
  - [x] Problem Details 응답이 `ApiError`(status, code, errors, requestId)로 바뀌고 `title`·`detail`은 화면에 쓰이지 않는다 (CODE-07)
  - [x] 브라우저 저장소에 토큰을 두는 코드가 없다(린트 통과) (NFR-24, OPS-03)

#### FE-04 디자인 토큰·공통 틀·탐색
- 프론트엔드 / M1 / 2.5일 [가정]
- 근거: 와이어프레임 4.1~4.3절·4.5절, 아키텍처 6.2절·6.5절, FR-07, FR-44, NFR-02, NFR-04, NFR-33, Q-159~Q-161 · AC-11, AC-50
- 선행 Task: FE-03
- 수행 작업:
  - `src/shared/ui/tokens`: 스타일 가이드(`docs/10-style-guide.md`)의 팔레트·의미 토큰(CSS 변수, Tailwind `@theme`), 터치 대상 44px, 중단점(320~767 / 768~1023 / 1024+). `src/shared/ui/fonts`: Pretendard 자체 호스팅. ESLint 색 하드코딩 금지 규칙(CODE-10, Q-299)
  - `src/app/(member)/layout.tsx`: 토큰 없으면 갱신 1회, 실패 시 `/login`. 데스크톱 상단 바(탐색 5개, `[+ 일정]`, 사용자 메뉴), 모바일·태블릿 하단 탭 바, 토스트 영역, 안내 띠 ⑤⑥과 공유 배지의 자리(내용은 FE-11, FE-24)
  - `src/app/(public)/layout.tsx`: 단순 틀, 로그인 상태면 `/calendar`
- 완료 조건:
  - [x] 색·글꼴·간격이 스타일 가이드의 의미 토큰으로 적용되고, `shared/ui/tokens` 밖의 HEX 색 값이 린트에서 거부된다 (CODE-10, Q-299)
  - [x] 로그인 없이 `/calendar`를 열면 `/login`으로 간다 (AC-11, FR-07)
  - [x] 1024px 이상은 상단 탐색, 그 미만은 하단 탭 바 5개가 같은 순서로 보이고 320px에서 가로 스크롤이 없다 (Q-161, NFR-02)
  - [x] 탭 순서가 상단 바 → 안내 띠 → 필터 → 본문 순이고 포커스가 항상 보인다 (NFR-31, 와이어프레임 4.5절)

#### FE-05 공통 UI 컴포넌트
- 프론트엔드 / M1 / 3일 [가정]
- 근거: 와이어프레임 6.1절·6.4절·6.5절·6.8절, 4.5절, NFR-30~NFR-33, NFR-50, NFR-51, NFR-53, Q-156
- 선행 Task: FE-04
- 수행 작업:
  - `src/shared/ui`: 대화상자·시트·패널(포커스 가둠, Esc 닫기, 연 요소로 포커스 복귀), 확인 대화상자(6.1절, `[[! ]]` 확정 버튼), 토스트·안내 메시지(6.4절, 글자와 아이콘), 필드 오류·오류 요약(6.5절), 불러오는 중·빈 상태·오류·권한 없음·긴 내용 상태(6.8절), 진행 상태 기호와 라벨, 내 일정 배지·공유받은 일정 배지
- 완료 조건:
  - [x] 키보드만으로 대화상자를 열고 닫을 수 있고 포커스가 항상 보이며 닫으면 연 요소로 돌아간다 (NFR-31, 와이어프레임 4.5절)
  - [x] 진행 상태와 배지가 흑백 화면에서도 기호·모양·글자로 구분된다 (NFR-32, Q-156)
  - [x] 오류 2건 이상인 폼에 오류 요약과 필드별 안내가 함께 보이고 입력값이 유지된다 (NFR-51)

#### FE-06 고정 문구·오류 매핑·공용 유틸
- 프론트엔드 / M1 / 2일 [가정]
- 근거: 와이어프레임 6.7절, CODE-07, CODE-09, NFR-43, Q-85, Q-158, Q-180, Q-230, Q-238, Q-241, API 설계 7장
- 선행 Task: FE-03
- 수행 작업:
  - `src/shared/messages`: 고정 문구(6.7절), 최상위·필드 오류 코드 → 문구 매핑(모르는 코드는 일반 오류, 서버 `title`·`detail` 미사용)
  - `src/shared/lib/logger`: 개발 빌드에서만 콘솔에 남기고 운영 빌드에서는 아무것도 하지 않는 로거. ESLint `no-console`로 이 파일 밖의 `console.*` 직접 호출 금지 (Q-272, OPS-06)
  - `src/shared/lib`: 코드 포인트 길이, 날짜 `YYYY-MM-DD`·24시간제 표시. `src/shared/lib/date`: 회원 시간대 기준 "오늘"과 날짜 이동(@date-fns/tz)
- 완료 조건:
  - [x] 개발 빌드에서는 로거 호출이 콘솔에 남고, 운영 빌드(`next build`)에서는 아무것도 남지 않으며, 로거 밖의 `console.*` 호출이 린트에서 거부된다 (Q-272, OPS-06)
  - [x] API 설계 7.1·7.2절의 모든 코드에 문구가 있다 (CODE-07)
  - [x] 이모지·결합 문자를 포함한 입력의 길이가 코드 포인트로 계산된다 (Q-85, NFR-43)
  - [x] `@date-fns/tz`가 `shared/lib/date` 밖에서 쓰이지 않는다(린트 통과) (CODE-09)

### 5.2 회원·카테고리 화면 (M1)

#### FE-07 SCR-01 로그인
- 프론트엔드 / M1 / 1.5일 [가정]
- 근거: SCR-01, UC-02, FR-02, FR-03, FR-07, EP-01, EP-02, NFR-22, NFR-23, Q-107, Q-114 · AC-04, AC-05, AC-70, AC-84
- 선행 Task: FE-05, FE-06, BE-13
- 수행 작업:
  - `src/features/auth`: 로그인 폼(Zod), EP-01 호출과 세션 저장, `EMAIL_VERIFICATION_REQUIRED` → SCR-03(입력 이메일 전달), `LOGIN_LOCKED`·`INVALID_CREDENTIALS` 고정 문구, 완료 안내 한 줄(인증·재설정·탈퇴 뒤)
  - `src/app/(public)/login/page.tsx` 배치
- 완료 조건:
  - [x] SCR-01이 데스크톱·모바일 배치로 표시되고 로그인 성공 시 `/calendar`(또는 원래 가려던 화면)로 간다 (SCR-01, FR-02)
  - [x] 인증 대기 가입의 올바른 비밀번호 로그인이 SCR-03으로 가고 입력한 이메일이 그대로 보인다 (AC-70, AC-84, Q-115)
  - [x] 실패 문구가 식별자 존재와 관계없이 같고 실패 뒤 비밀번호 칸이 비워진다 (AC-04, NFR-22)
  - [x] 로그인 뒤 Access Token이 만료되어도 갱신 후 원 요청이 이어지고, 새 탭을 열어도 다시 로그인하지 않으며 두 탭이 동시에 갱신해도 로그아웃되지 않는다 (AC-05, FR-03, 아키텍처 7.1절)

#### FE-08 SCR-02 회원 가입·SCR-03 이메일 인증 안내
- 프론트엔드 / M1 / 2일 [가정]
- 근거: SCR-02, SCR-03, UC-01, UC-21, FR-01, FR-02, FR-08, EP-10, EP-11, BR-54, Q-115, Q-162 · AC-01~AC-03, AC-66, AC-68, AC-85
- 선행 Task: FE-05, FE-06, BE-11, BE-14
- 수행 작업:
  - `src/features/auth`: 가입 폼(식별자, 이메일, 비밀번호, 표시 이름. 시간대는 입력 없이 브라우저 IANA 이름 전송), `LOGIN_ID_UNAVAILABLE` 필드 안내, 성공 시 SCR-03
  - SCR-03: 입력 이메일 표시, 다시 보내기(식별자·비밀번호, EP-11), `ALREADY_VERIFIED`·`EMAIL_REQUEST_LIMITED` 안내, 재가입 안내 문구
  - `(public)/signup`, `(public)/resend-verification` 배치
- 완료 조건:
  - [x] SCR-02, SCR-03이 데스크톱·모바일 배치로 표시되고 가입 화면에 시간대 입력이 없다 (AC-01, Q-69)
  - [x] 이메일 사용 여부와 관계없이 같은 "인증 메일을 보냈습니다" 화면으로 간다 (AC-66, BR-54)
  - [x] 표시 이름 31자, 비밀번호 7자가 해당 입력 아래에 안내되고 입력이 유지된다 (AC-03, NFR-51)

#### FE-09 SCR-04 인증 링크 확인
- 프론트엔드 / M1 / 1일 [가정]
- 근거: SCR-04, UC-21, UC-23, FR-08, EP-12, EP-13, Q-114, Q-163, Q-207, OPS-03 · AC-67, AC-71
- 선행 Task: FE-08, BE-17
- 수행 작업:
  - `src/features/auth`: 프래그먼트에서 링크 값 읽기 → `history.replaceState`로 주소에서 제거 → EP-12/EP-13 호출, 성공·실패(상태 B) 표시, 가입 인증 성공은 `/login`(완료 안내), 이메일 변경 성공은 로그인 상태면 SCR-16
  - `(public)/verify-email`, `(public)/verify-email-change` 배치
- 완료 조건:
  - [x] 링크를 열면 주소창에서 `#` 뒤 값이 사라지고 결과가 표시된다 (Q-207, NFR-28)
  - [x] 만료 링크는 "유효하지 않은 링크"와 인증 메일 다시 받기 수단을 보인다 (AC-67, Q-163)
  - [x] SCR-04가 데스크톱·모바일 배치로 표시된다 (SCR-04)

#### FE-10 SCR-05 비밀번호 재설정 요청·SCR-06 새 비밀번호 설정
- 프론트엔드 / M1 / 1.5일 [가정]
- 근거: SCR-05, SCR-06, UC-24, FR-09, EP-14~EP-16, BR-52, BR-53, Q-107, Q-207, Q-222 · AC-74, AC-75, AC-77
- 선행 Task: FE-05, FE-06, BE-15
- 수행 작업:
  - `src/features/auth`: 재설정 요청 폼(항상 같은 안내), 새 비밀번호 화면(열 때 EP-15로 상태 확인, 제출 EP-16, 정책 위반은 입력 아래 안내, 성공 시 `/login`)
  - `(public)/forgot-password`, `(public)/reset-password` 배치
- 완료 조건:
  - [x] 어떤 입력이든 SCR-05가 같은 안내를 보인다 (AC-74, BR-52)
  - [x] 쓸 수 없는 링크로 연 SCR-06이 상태 B와 다시 요청 수단을 보인다 (AC-75)
  - [x] SCR-05, SCR-06이 데스크톱·모바일 배치로 표시된다 (SCR-05, SCR-06)

#### FE-11 SCR-16 회원 정보와 로그아웃
- 프론트엔드 / M1 / 2일 [가정]
- 근거: SCR-16, 와이어프레임 4.1절 ⑥, UC-03, FR-03, FR-04, FR-28, EP-03, EP-20, EP-21, EP-25, BR-06, NFR-41, Q-84, Q-136, Q-176, Q-178 · AC-06~AC-08, AC-36
- 선행 Task: FE-05, FE-06, BE-16
- 수행 작업:
  - `src/features/member`: 회원 정보 표시(식별자 수정 수단 없음), 표시 이름·시간대 수정(EP-25 목록), 시간대 변경 안내(Q-176, Q-178), 로그아웃(EP-03, 세션 비움, 사용자 메뉴와 SCR-16)
  - 시간대 불일치 안내 띠 ⑥(EP-20 시간대와 브라우저 시간대 이름 비교, 자동 변경 없음)을 FE-04 공통 틀의 자리에 연결
  - `(member)/account/page.tsx` 배치
- 완료 조건:
  - [x] 식별자·이메일·표시 이름·시간대가 보이고 식별자는 수정 수단이 없다 (AC-07)
  - [x] 회원 시간대가 서울, 브라우저가 뉴욕이면 로그인 후 화면에 안내 띠 ⑥이 보이고 "회원 정보"로 SCR-16에 가며 시간대는 바뀌지 않는다 (AC-36, Q-84)
  - [x] 로그아웃 뒤 `/login`으로 가고 같은 기기의 갱신이 실패한다 (AC-06)
  - [x] SCR-16이 데스크톱·모바일 배치로 표시된다 (SCR-16)

#### FE-12 SCR-17 계정 보안
- 프론트엔드 / M1 / 2.5일 [가정]
- 근거: SCR-17, UC-03, UC-04, UC-23, FR-04~FR-06, EP-22~EP-24, NFR-50, Q-92, Q-180, Q-223, Q-231 · AC-09, AC-10, AC-71, AC-83
- 선행 Task: FE-11, BE-17, BE-20
- 수행 작업:
  - `src/features/member`: 비밀번호 변경(새 Access Token으로 세션 갱신), 이메일 변경 요청(항상 같은 안내, 대기 주소 미표시), 탈퇴(영향 안내 확인 대화상자, 비밀번호 재확인, 완료 뒤 `/login`), `CURRENT_PASSWORD_INCORRECT`·`CURRENT_PASSWORD_LOCKED` 안내
  - `(member)/account/security/page.tsx` 배치
- 완료 조건:
  - [x] 현재 비밀번호가 틀리면 입력 아래 안내와 입력 유지, 5회 뒤 잠금 문구가 보이고 로그아웃되지 않는다 (AC-09, Q-223, Q-180)
  - [x] 이메일 변경 요청 뒤 회원 정보에 기존 이메일만 보인다 (AC-83, BR-54)
  - [x] 탈퇴는 확인 대화상자 없이 실행되지 않는다 (NFR-50, AC-10)
  - [x] SCR-17이 데스크톱·모바일 배치로 표시된다 (SCR-17)

#### FE-13 SCR-11 카테고리 관리
- 프론트엔드 / M1 / 2.5일 [가정]
- 근거: SCR-11, UC-05~UC-07, FR-10~FR-13, EP-30~EP-34, BR-10, BR-13, BR-14, NFR-50, Q-92 · AC-12~AC-17
- 선행 Task: FE-05, FE-06, BE-19
- 수행 작업:
  - `src/features/category`: 목록(기본은 수정·삭제 수단 없음), 추가, 이름 수정, 삭제(EP-33 영향 안내 확인 대화상자), 카테고리 선택 컴포넌트와 훅을 공개 진입점으로 노출(일정·공유 기능용)
  - `(member)/categories/page.tsx` 배치
- 완료 조건:
  - [x] '기본'에 수정·삭제 수단이 없다 (AC-12)
  - [x] 'Work' 중복 추가가 이름 입력 아래 안내되고 입력이 유지된다 (AC-13, NFR-51)
  - [x] 삭제 전 영향(소속 일정 수, 공유 영향)이 확인 대화상자에 보인다 (AC-16, AC-17, Q-92)
  - [x] SCR-11이 데스크톱·모바일 배치로 표시된다 (SCR-11)

### 5.3 일정 화면 (M2)

#### FE-14 SCR-10 일정 등록·수정 폼 기본
- 프론트엔드 / M2 / 2.5일 [가정]
- 근거: SCR-10, UC-08, UC-09, FR-20, FR-23, EP-41, EP-44, BR-11, BR-21, BR-22, NFR-04, NFR-51, Q-166 · AC-18, AC-19
- 선행 Task: FE-13, BE-27
- 수행 작업:
  - `src/features/schedule`: 일정 폼(React Hook Form + Zod: 카테고리, 제목, 메모, 시작·종료 일자, 선택 시각), EP-41/EP-44 저장, 서버 필드 오류 매핑, 검색 파라미터로 여는 오버레이(데스크톱 대화상자, 모바일 전체 화면 시트, Q-166), `[+ 일정]`과 연결
  - 오버레이 검색 파라미터 이름 확정(8-project-principle 8.4절)
- 완료 조건:
  - [x] SCR-10이 데스크톱 대화상자·모바일 시트로 표시되고 화면 회전·크기 변경에도 입력이 유지된다 (NFR-04)
  - [x] 카테고리 없이 저장하면 '기본'으로 등록된다 (AC-18, BR-11)
  - [x] 시작 시간만 입력하면 입력 가까이에 안내되고 저장되지 않는다 (AC-19, NFR-51)

#### FE-15 반복 규칙 입력·DST 사전 안내·완료 기록 삭제 확인
- 프론트엔드 / M2 / 2.5일 [가정]
- 근거: SCR-10, FR-20, FR-21, FR-23, EP-42, EP-45, BR-28, BR-60, BR-61, NFR-50, Q-88, Q-112, Q-113, Q-139, Q-175, 와이어프레임 6.1절·6.4절 · AC-21, AC-22, AC-86~AC-89
- 선행 Task: FE-14
- 수행 작업:
  - `src/features/schedule`: 반복 입력(주기, 매주 요일·시작일 요일 자동 선택·해제 불가, 무기한/종료일), 입력 변경 시 지연 호출로 EP-42/EP-45 → DST로 정한 시각 안내, 지워질 완료 기록 수 확인 대화상자와 `COMPLETION_DELETION_CONFIRMATION_REQUIRED` 시 새 수로 재확인
- 완료 조건:
  - [x] 시작일이 수요일이면 매주 반복에서 수요일이 선택되고 해제할 수 없다 (AC-21, Q-88)
  - [x] 뉴욕 회원이 2027-03-14 02:30을 입력하면 저장 전에 03:30 안내가 입력 가까이에 보인다 (AC-87, Q-112)
  - [x] 완료 기록 2건이 지워지는 수정은 확인 대화상자를 거치고, 저장 시 수가 달라지면 새 수로 다시 확인받으며 입력이 유지된다 (AC-86, AC-89, Q-139)

#### FE-16 SCR-09 일정 상세
- 프론트엔드 / M2 / 2일 [가정]
- 근거: SCR-09, UC-09, UC-11, FR-22, FR-24, FR-26, FR-27, EP-43, EP-46, EP-48, EP-49, BR-24, BR-40, NFR-50, NFR-52, Q-166 · AC-24, AC-27, AC-31, AC-32
- 선행 Task: FE-14, BE-28
- 수행 작업:
  - `src/features/schedule`: 상세 오버레이(데스크톱 오른쪽 패널, 모바일 시트): 제목, 메모, 기간, 카테고리, 반복 규칙, 진행 상태, 완료 표시·해제(단일·회차), 수정(SCR-10), 삭제 확인. `access`가 SHARED_READ_ONLY면 변경 수단을 숨기고 읽기 전용 표시
- 완료 조건:
  - [x] 완료 표시 후 해제하면 상태가 '시작 전'으로 다시 보인다 (AC-31)
  - [x] 반복 회차 상세에서 그 회차만 완료 표시된다 (AC-32)
  - [x] 삭제는 확인 대화상자를 거친다 (NFR-50)
  - [x] SCR-09가 데스크톱 패널·모바일 시트로 표시된다 (SCR-09)

### 5.4 목록·캘린더 화면 (M3)

#### FE-17 필터 패널·시트
- 프론트엔드 / M3 / 2.5일 [가정]
- 근거: 와이어프레임 4.4절·6.3절, FR-31~FR-35, FR-43, FR-44, EP-51, API 설계 2.6절, NFR-04, Q-155, Q-164, Q-216 · AC-40, AC-41, AC-45, AC-49, AC-50
- 선행 Task: FE-05, FE-06, BE-31
- 수행 작업:
  - `src/features/schedule`: 필터 상태를 주소 검색 파라미터(`sharer`, `category`, `status`, `from`, `to`)로 읽고 쓰기, EP-51 선택지, 데스크톱 접는 패널과 모바일 `[필터 (n)]` 시트, 초기화, `meta.ignoredFilters` 값을 주소에서 제거
- 완료 조건:
  - [x] 공유자·카테고리·상태 선택이 즉시 주소에 반영되고 새로고침 뒤에도 유지된다 (NFR-04)
  - [x] 320px에서 시트로 같은 선택지를 모두 쓸 수 있다 (AC-50, Q-155)
  - [x] 선택 수가 `[필터 (n)]`에 보이고 0이면 "전체"로 본다 (Q-164)

#### FE-18 SCR-08 일정 목록
- 프론트엔드 / M3 / 2.5일 [가정]
- 근거: SCR-08, UC-12, FR-27, FR-30, FR-34, EP-40, BR-26, BR-27, Q-167, Q-173, Q-177, 와이어프레임 6.2절 · AC-39, AC-42~AC-44, AC-91~AC-93
- 선행 Task: FE-17, FE-16, BE-30
- 수행 작업:
  - `src/features/schedule`: 목록(데스크톱 2줄 행, 모바일 4줄 카드), 정렬 선택(Q-177, 주소 파라미터 `sort`), 기간(종료일 포함) 입력, `[ 더 보기 ]`(커서), `INVALID_CURSOR` 시 처음부터, 행 선택 시 SCR-09
  - `(member)/schedules/page.tsx` 배치
- 완료 조건:
  - [x] 반복 일정이 1건으로 나오고 반복 표시가 있다 (AC-39)
  - [x] 정렬을 바꾸면 처음부터 새 순서로 다시 불러오고 새로고침·회전 뒤에도 정렬과 필터가 유지된다 (AC-92, NFR-04)
  - [x] `[ 더 보기 ]`로 이어 불러와도 중복이 없다 (AC-93)
  - [x] SCR-08이 데스크톱·모바일 배치로 표시된다 (SCR-08)

#### FE-19 SCR-07 캘린더 월·주·일뷰
- 프론트엔드 / M3 / 3일 [가정]
- 근거: SCR-07, UC-13, FR-27, FR-40~FR-44, EP-50, BR-17, BR-25, ADR-12, 아키텍처 6.4절, 와이어프레임 4.4절·6.2절, NFR-11, NFR-33, NFR-41, Q-91, Q-155 · AC-46~AC-48, AC-50, AC-81
- 선행 Task: FE-17, FE-16, BE-31
- 수행 작업:
  - `src/features/calendar`: FullCalendar v7(dayGrid, timeGrid, interaction) 지연 로딩, 주소 파라미터 `view`·`date`로 보이는 범위 계산 → EP-50 `from`·`to`, 받은 현지 일시를 변환 없이 배치, 일정 칩·블록 렌더링(상태 기호, 카테고리 첫 글자 배지, 제목, 접근성 이름), 이전·다음·오늘, 일요일 시작, 범례
  - 모바일: 월뷰 날짜 선택 시 "선택한 날" 목록과 `[+ 이 날 일정 등록]`, 주뷰 격자 안 가로 밀기, 도구 줄 2줄. 빈 날짜·시간 선택 시 SCR-10, 칩 선택 시 SCR-09
  - `(member)/calendar/page.tsx` 배치
- 완료 조건:
  - [x] 오늘 날짜가 글자 "오늘"(모바일 `<11>`)과 강조 모양으로 표시되고, 주·일뷰에서 오늘이 보이면 회원 시간대 기준 현재 시각 선이 보인다 (와이어프레임 Q-298, NFR-32)
  - [x] 월·주·일뷰 전환과 이전·다음·오늘 이동이 되고 월·주뷰가 일요일부터 시작한다 (AC-46, Q-91)
  - [x] 매주 수요일 반복의 회차가 모든 수요일에 회차별 상태로 보인다 (AC-47)
  - [x] 브라우저 시간대가 달라도 회원 시간대 기준 시각으로 배치된다 (AC-36, NFR-41)
  - [x] SCR-07이 데스크톱·모바일(320px) 배치로 표시되고 페이지 가로 스크롤이 없다 (AC-50, NFR-02)

#### FE-20 캘린더 드래그 이동
- 프론트엔드 / M3 / 2일 [가정]
- 근거: SCR-07, 와이어프레임 6.6절, UC-10, FR-25, EP-47, BR-23, BR-40, NFR-03, NFR-53, Q-50, Q-87, Q-140, Q-157, [가정] A-123 · AC-28~AC-30, AC-80, AC-90
- 선행 Task: FE-19, BE-28
- 수행 작업:
  - `src/features/calendar`: 내 단일 일정만 끌기 허용(반복 회차·공유받은 일정 비활성), 월뷰 날짜·주뷰/일뷰 15분 스냅, 터치 길게 눌러 시작, 놓으면 새 현지 시작만 EP-47로 전송, 실패 시 원위치와 이유 안내(1초 안), 드래그 중 표시(Q-157)
- 완료 조건:
  - [x] 월뷰에서 3/3 일정을 3/5로 끌면 3/5 10:00~3/6 12:00으로 보인다 (AC-28)
  - [x] 반복 회차는 끌기가 시작되지 않는다 (AC-29)
  - [x] 뉴욕 B 일정을 3/14로 놓으면 원래 자리로 돌아오고 이유가 1초 안에 보인다 (AC-90, NFR-53)
  - [x] 터치 끌기 중 화면 스크롤이 일어나지 않는다 (AC-30, Q-87)

### 5.5 공유 화면 (M4)

#### FE-21 SCR-12 공유 요청 보내기·SCR-14 보낸 요청
- 프론트엔드 / M4 / 2.5일 [가정]
- 근거: SCR-12, SCR-14, UC-14, UC-15, UC-18, FR-50~FR-53, FR-56, EP-60~EP-62, EP-67, BR-30~BR-34, Q-89, Q-231 · AC-51~AC-56, AC-62
- 선행 Task: FE-05, FE-06, BE-35
- 수행 작업:
  - `src/features/sharing`: 공유 탭 머리(받은 요청 / 보낸 요청 / 공유 관계), 대상 찾기(정확 일치, 표시 이름 확인), 메시지 입력(1~200자, 글자 수), 요청 제출 후 SCR-14, 보낸 요청 목록(상태, 만료 시각, `[ 더 보기 ]`, '탈퇴한 회원' 표기), 대기 요청 취소(확인 없음)
  - `(member)/sharing/new`, `(member)/sharing/sent` 배치
- 완료 조건:
  - [x] 'kim'·탈퇴·인증 대기 식별자가 같은 "찾을 수 없음"으로 안내되고 입력이 유지된다 (AC-51)
  - [x] 대기 중 요청이 있는 상대에게 다시 요청하면 안내가 보인다 (AC-53)
  - [x] 보낸 요청에 상대 표시 이름, 메시지, 상태, 만료 시각이 보인다 (AC-55)
  - [x] SCR-12, SCR-14가 데스크톱·모바일 배치로 표시된다 (SCR-12, SCR-14)

#### FE-22 SCR-13 받은 요청
- 프론트엔드 / M4 / 2.5일 [가정]
- 근거: SCR-13, UC-16, UC-17, FR-52, FR-54~FR-56, EP-30, EP-63, EP-65, EP-66, BR-36, BR-37, BR-43, Q-89, Q-179, Q-231 · AC-55, AC-57, AC-58, AC-60~AC-62
- 선행 Task: FE-21, FE-13, BE-36
- 수행 작업:
  - `src/features/sharing`: 받은 대기 요청 목록(요청자 표시 이름·로그인 식별자·메시지·만료 시각, `[ 더 보기 ]`), 승인(카테고리 선택 1개 이상, ACTIVE 관계면 현재 범위 미리 선택), 거절(사유 없음), `SHARE_REQUEST_NOT_PENDING`·`SHARE_REQUEST_EXPIRED`·`SHARE_CATEGORY_UNAVAILABLE` 처리(목록 갱신, 선택지 재조회)
  - `(member)/sharing/received` 배치
- 완료 조건:
  - [x] 카테고리를 하나도 고르지 않으면 승인할 수 없다 (AC-57)
  - [x] ACTIVE 관계가 있는 요청자의 승인 화면에 현재 범위가 미리 선택되어 있다 (AC-58)
  - [x] 승인 직전 삭제된 카테고리가 있으면 안내 후 다시 고르게 한다 (AC-60)
  - [x] SCR-13이 데스크톱·모바일 배치로 표시된다 (SCR-13)

#### FE-23 SCR-15 공유 관계
- 프론트엔드 / M4 / 2일 [가정]
- 근거: SCR-15, UC-19, UC-20, FR-57~FR-59, EP-70~EP-72, BR-44~BR-46, NFR-50, Q-174 · AC-63~AC-65
- 선행 Task: FE-21, BE-37
- 수행 작업:
  - `src/features/sharing`: 공유받는 관계(공유자, 범위, 해제), 공유 중인 관계(요청자, 범위, 취소), 철회 기록("철회됨", 철회 시각, 종료 사유, '탈퇴한 회원'), 취소·해제 확인 대화상자
  - `(member)/sharing/shares` 배치
- 완료 조건:
  - [x] 철회 기록에 "철회됨", 철회 시각, 종료 사유가 글자로 보인다 (AC-63, Q-174)
  - [x] 공유 취소·해제는 확인 대화상자를 거치고 완료 뒤 목록이 갱신된다 (AC-64, AC-65, NFR-50)
  - [x] SCR-15가 데스크톱·모바일 배치로 표시된다 (SCR-15)

#### FE-24 받은 요청 배지·안내 띠·공유 기본 탭
- 프론트엔드 / M4 / 1일 [가정]
- 근거: 와이어프레임 4.1절 ②⑤·4.2절, FR-52, EP-64, Q-116, Q-151, Q-168
- 선행 Task: FE-22
- 수행 작업:
  - `src/features/sharing`: EP-64 건수로 탐색 "공유[n]" 배지와 스크린 리더 문구, SCR-07·SCR-08 상단 받은 요청 안내 띠 ⑤(닫으면 이 세션 동안 숨김, 건수가 늘면 다시 표시), `(member)/sharing/page.tsx` 기본 탭(대기 요청 있으면 받은 요청, 없으면 공유 관계)
  - FE-04 공통 틀의 배지·띠 자리에 연결
- 완료 조건:
  - [x] 받은 대기 요청 1건이 있으면 배지 `[1]`과 안내 띠가 보이고 "확인"이 SCR-13으로 간다 (Q-151, Q-116)
  - [x] 탐색 "공유"가 대기 요청 유무에 따라 받은 요청 또는 공유 관계 탭을 연다 (Q-168)

#### FE-25 공유받은 일정 읽기 전용 표시
- 프론트엔드 / M4 / 2일 [가정]
- 근거: FR-22, FR-29, FR-42, BR-40, BR-48, NFR-32, NFR-33, NFR-52, Q-156, 와이어프레임 1.3절 읽기 전용 표시·6.2절, SCR-07~SCR-09 · AC-24, AC-35, AC-37, AC-41, AC-48, AC-49
- 선행 Task: FE-18, FE-19, FE-20, BE-39
- 수행 작업:
  - `src/features/calendar`, `src/features/schedule`: SHARED_READ_ONLY 일정의 원형 소유자 배지, 점선 윤곽, "읽기 전용" 라벨, 소유자 표시 이름, 다른 색상, 끌기·완료·수정·삭제 수단 숨김, 공유받은 카테고리 '표시 이름 / 카테고리명' 표기
- 완료 조건:
  - [x] 공유받은 일정 상세에 '김민호 / 출장'과 진행 상태가 보이고 변경 수단이 없다 (AC-24, AC-37, NFR-52)
  - [x] 캘린더에서 내 일정은 '업' 배지, 공유받은 일정은 다른 색과 원형 배지·글자로 구분되고 흑백에서도 구분된다 (AC-48, NFR-32)
  - [x] 화면 낭독기가 공유받은 일정의 제목, 기간, 진행 상태, 소유자를 읽는다 (NFR-33)

---

## 6. Task 요약과 추적표

### 6.1 전체 Task 요약

예상 규모는 모두 [가정] A-121이다.

| ID | 제목 | 영역 | 마일스톤 | 선행 Task | 예상 규모(일) |
|---|---|---|---|---|---|
| DB-01 | 로컬 PostgreSQL과 마이그레이션 디렉터리 골격 | DB | M1 | BE-01 | 1 |
| DB-02 | 회원 컨텍스트 마이그레이션 00001_member.sql | DB | M1 | DB-01 | 2 |
| DB-03 | 일정 컨텍스트 마이그레이션 00002_schedule.sql | DB | M1 | DB-02 | 2 |
| DB-04 | 공유 컨텍스트 마이그레이션 00003_sharing.sql | DB | M4 | DB-03 | 1.5 |
| DB-05 | 회원 쿼리와 sqlc 설정 | DB | M1 | DB-02 | 2 |
| DB-06 | 카테고리 쿼리 | DB | M1 | DB-03 | 1 |
| DB-07 | 일정 저장·완료 쿼리 | DB | M2 | DB-06 | 1.5 |
| DB-08 | 일정 목록·캘린더 조회 쿼리 | DB | M3 | DB-07 | 2.5 |
| DB-09 | 공유 쿼리 | DB | M4 | DB-04 | 2.5 |
| BE-01 | 백엔드 프로젝트 골격과 설정·시계 | BE | M1 | 없음 | 1.5 |
| BE-02 | 백엔드 린터와 의존 방향 규칙 | BE | M1 | BE-01 | 1 |
| BE-03 | DB 접근 기반과 migrate 실행 모드 | BE | M1 | BE-01, DB-01 | 1.5 |
| BE-04 | HTTP 공통 기반 | BE | M1 | BE-01 | 2.5 |
| BE-05 | 인증·암호 기반 | BE | M1 | BE-04 | 2 |
| BE-06 | 이벤트·작업 큐·메일 발송 기반 | BE | M1 | BE-03 | 2 |
| BE-07 | 로컬 같은 출처 실행 구성 | BE | M1 | BE-01, DB-01, FE-01 | 1 |
| BE-08 | OpenAPI 명세: 공통·인증·회원·카테고리 | BE | M1 | 없음 | 2.5 |
| BE-09 | 회원 도메인 모델 | BE | M1 | BE-01 | 2 |
| BE-10 | 회원 저장소와 제약 매핑 | BE | M1 | BE-09, BE-03, DB-05 | 1.5 |
| BE-11 | 회원 가입과 가입 인증 | BE | M1 | BE-10, BE-05, BE-06 | 2.5 |
| BE-12 | 메일 발송 워커와 회원 주기 작업 | BE | M1 | BE-11, BE-06 | 2.5 |
| BE-13 | 로그인·토큰 갱신·로그아웃 | BE | M1 | BE-10, BE-05 | 3 |
| BE-14 | 가입 인증 메일 다시 보내기 | BE | M1 | BE-11, BE-13 | 1.5 |
| BE-15 | 비밀번호 재설정 | BE | M1 | BE-13, BE-12 | 2 |
| BE-16 | 내 정보·시간대 목록·비밀번호 변경 | BE | M1 | BE-13 | 2.5 |
| BE-17 | 이메일 변경 요청과 인증 | BE | M1 | BE-16, BE-12 | 2 |
| BE-18 | 카테고리 도메인·저장소와 회원 이벤트 구독 | BE | M1 | BE-09, BE-03, DB-06 | 2 |
| BE-19 | 카테고리 API | BE | M1 | BE-18, BE-05 | 2.5 |
| BE-20 | 회원 탈퇴 | BE | M1 | BE-16, BE-18 | 2 |
| BE-21 | OpenAPI 명세: 일정·캘린더 | BE | M2 | BE-08 | 2 |
| BE-22 | 현지 시각 해석 패키지 localtime | BE | M2 | BE-01 | 2 |
| BE-23 | 일정 기간·반복 규칙 모델과 저장 검증 | BE | M2 | BE-22 | 2.5 |
| BE-24 | 회차 계산·파생 값·진행 상태 | BE | M2 | BE-23 | 3 |
| BE-25 | 일정 저장소·제약 매핑과 소유자 시간대 포트 | BE | M2 | BE-23, BE-18, DB-07 | 1.5 |
| BE-26 | 일정 등록과 등록 검증 전용 | BE | M2 | BE-24, BE-25, BE-05 | 2 |
| BE-27 | 일정 상세·수정·수정 검증·삭제 | BE | M2 | BE-26 | 3 |
| BE-28 | 드래그 이동과 완료 표시 | BE | M2 | BE-26 | 2 |
| BE-29 | 시간대 변경에 따른 반복 일정 재계산 | BE | M2 | BE-24, BE-25, BE-16 | 1.5 |
| BE-30 | 일정 목록 조회 | BE | M3 | BE-27, DB-08 | 3 |
| BE-31 | 캘린더 회차 조회와 필터 선택지 | BE | M3 | BE-30 | 3 |
| BE-32 | OpenAPI 명세: 공유 | BE | M4 | BE-21 | 1.5 |
| BE-33 | 공유 도메인 모델 | BE | M4 | BE-01 | 2 |
| BE-34 | 공유 저장소와 컨텍스트 포트 | BE | M4 | BE-33, BE-19, DB-09 | 2.5 |
| BE-35 | 공유 대상 찾기·공유 요청·보낸 요청·요청 취소 | BE | M4 | BE-34 | 2.5 |
| BE-36 | 받은 요청·건수·승인·거절 | BE | M4 | BE-35 | 3 |
| BE-37 | 공유 관계 조회·공유 취소·공유 해제 | BE | M4 | BE-34 | 2 |
| BE-38 | 공유 요청 만료 주기 작업 | BE | M4 | BE-34, BE-06 | 1 |
| BE-39 | 공유받은 일정 조회 연결 | BE | M4 | BE-34, BE-31 | 2.5 |
| BE-40 | 카테고리 삭제·탈퇴의 공유 연쇄 처리 | BE | M4 | BE-34, BE-20 | 2.5 |
| FE-01 | 프론트엔드 프로젝트 골격 | FE | M1 | 없음 | 2 |
| FE-02 | 프론트엔드 린터와 경계 규칙 | FE | M1 | FE-01 | 1 |
| FE-03 | API 클라이언트·세션·타입 생성 | FE | M1 | FE-01, BE-08 | 2.5 |
| FE-04 | 디자인 토큰·공통 틀·탐색 | FE | M1 | FE-03 | 2.5 |
| FE-05 | 공통 UI 컴포넌트 | FE | M1 | FE-04 | 3 |
| FE-06 | 고정 문구·오류 매핑·공용 유틸 | FE | M1 | FE-03 | 2 |
| FE-07 | SCR-01 로그인 | FE | M1 | FE-05, FE-06, BE-13 | 1.5 |
| FE-08 | SCR-02 회원 가입·SCR-03 이메일 인증 안내 | FE | M1 | FE-05, FE-06, BE-11, BE-14 | 2 |
| FE-09 | SCR-04 인증 링크 확인 | FE | M1 | FE-08, BE-17 | 1 |
| FE-10 | SCR-05 비밀번호 재설정 요청·SCR-06 새 비밀번호 설정 | FE | M1 | FE-05, FE-06, BE-15 | 1.5 |
| FE-11 | SCR-16 회원 정보와 로그아웃 | FE | M1 | FE-05, FE-06, BE-16 | 2 |
| FE-12 | SCR-17 계정 보안 | FE | M1 | FE-11, BE-17, BE-20 | 2.5 |
| FE-13 | SCR-11 카테고리 관리 | FE | M1 | FE-05, FE-06, BE-19 | 2.5 |
| FE-14 | SCR-10 일정 등록·수정 폼 기본 | FE | M2 | FE-13, BE-27 | 2.5 |
| FE-15 | 반복 규칙 입력·DST 사전 안내·완료 기록 삭제 확인 | FE | M2 | FE-14 | 2.5 |
| FE-16 | SCR-09 일정 상세 | FE | M2 | FE-14, BE-28 | 2 |
| FE-17 | 필터 패널·시트 | FE | M3 | FE-05, FE-06, BE-31 | 2.5 |
| FE-18 | SCR-08 일정 목록 | FE | M3 | FE-17, FE-16, BE-30 | 2.5 |
| FE-19 | SCR-07 캘린더 월·주·일뷰 | FE | M3 | FE-17, FE-16, BE-31 | 3 |
| FE-20 | 캘린더 드래그 이동 | FE | M3 | FE-19, BE-28 | 2 |
| FE-21 | SCR-12 공유 요청 보내기·SCR-14 보낸 요청 | FE | M4 | FE-05, FE-06, BE-35 | 2.5 |
| FE-22 | SCR-13 받은 요청 | FE | M4 | FE-21, FE-13, BE-36 | 2.5 |
| FE-23 | SCR-15 공유 관계 | FE | M4 | FE-21, BE-37 | 2 |
| FE-24 | 받은 요청 배지·안내 띠·공유 기본 탭 | FE | M4 | FE-22 | 1 |
| FE-25 | 공유받은 일정 읽기 전용 표시 | FE | M4 | FE-18, FE-19, FE-20, BE-39 | 2 |

**영역 × 마일스톤 집계**(Task 수 / 규모 일)

| 영역 | M1 | M2 | M3 | M4 | 합계 |
|---|---|---|---|---|---|
| DB | 5 / 8 | 1 / 1.5 | 1 / 2.5 | 2 / 4 | 9 / 16 |
| BE | 20 / 40 | 9 / 19.5 | 2 / 6 | 9 / 19.5 | 40 / 85 |
| FE | 13 / 26 | 3 / 7 | 4 / 10 | 5 / 10 | 25 / 53 |
| 합계 | 38 / 74 | 13 / 28 | 7 / 18.5 | 16 / 33.5 | 74 / 154 |

### 6.2 테이블 → DB Task (데이터 모델 13개)

| 테이블 | 스키마 Task | 쿼리 Task |
|---|---|---|
| members | DB-02 | DB-05 |
| member_links | DB-02 | DB-05 |
| mail_send_records | DB-02 | DB-05 |
| login_failures | DB-02 | DB-05 |
| auth_sessions | DB-02 | DB-05 |
| refresh_tokens | DB-02 | DB-05 |
| password_recheck_failures | DB-02 | DB-05 |
| categories | DB-03 | DB-06, DB-08 |
| schedules | DB-03 | DB-06, DB-07, DB-08 |
| schedule_completions | DB-03 | DB-07 |
| share_requests | DB-04 | DB-09 |
| shares | DB-04 | DB-09 |
| share_scope_categories | DB-04 | DB-09 |

- River 소유 `river_*` 테이블(데이터 모델 3.13절)은 13개에 들지 않으며 BE-03의 `migrate` 모드가 적용한다.

### 6.3 EP-xx → BE Task (API 설계 44개)

| EP | 구현 Task | 명세 Task | EP | 구현 Task | 명세 Task |
|---|---|---|---|---|---|
| EP-01 | BE-13 | BE-08 | EP-41 | BE-26 | BE-21 |
| EP-02 | BE-13 | BE-08 | EP-42 | BE-26 | BE-21 |
| EP-03 | BE-13 | BE-08 | EP-43 | BE-27, BE-39 | BE-21 |
| EP-10 | BE-11 | BE-08 | EP-44 | BE-27 | BE-21 |
| EP-11 | BE-14 | BE-08 | EP-45 | BE-27 | BE-21 |
| EP-12 | BE-11 | BE-08 | EP-46 | BE-27 | BE-21 |
| EP-13 | BE-17 | BE-08 | EP-47 | BE-28 | BE-21 |
| EP-14 | BE-15 | BE-08 | EP-48 | BE-28 | BE-21 |
| EP-15 | BE-15 | BE-08 | EP-49 | BE-28 | BE-21 |
| EP-16 | BE-15 | BE-08 | EP-50 | BE-31, BE-39 | BE-21 |
| EP-20 | BE-16 | BE-08 | EP-51 | BE-31, BE-39 | BE-21 |
| EP-21 | BE-16 | BE-08 | EP-60 | BE-35 | BE-32 |
| EP-22 | BE-16 | BE-08 | EP-61 | BE-35 | BE-32 |
| EP-23 | BE-17 | BE-08 | EP-62 | BE-35 | BE-32 |
| EP-24 | BE-20 | BE-08 | EP-63 | BE-36 | BE-32 |
| EP-25 | BE-16 | BE-08 | EP-64 | BE-36 | BE-32 |
| EP-30 | BE-19 | BE-08 | EP-65 | BE-36 | BE-32 |
| EP-31 | BE-19 | BE-08 | EP-66 | BE-36 | BE-32 |
| EP-32 | BE-19 | BE-08 | EP-67 | BE-35 | BE-32 |
| EP-33 | BE-19, BE-40 | BE-08 | EP-70 | BE-37 | BE-32 |
| EP-34 | BE-19 | BE-08 | EP-71 | BE-37 | BE-32 |
| EP-40 | BE-30, BE-39 | BE-21 | EP-72 | BE-37 | BE-32 |

### 6.4 SCR-xx → FE Task (와이어프레임 17개)

| SCR | 화면 | FE Task |
|---|---|---|
| SCR-01 | 로그인 | FE-07 |
| SCR-02 | 회원 가입 | FE-08 |
| SCR-03 | 이메일 인증 안내 | FE-08 |
| SCR-04 | 인증 링크 확인 | FE-09 |
| SCR-05 | 비밀번호 재설정 요청 | FE-10 |
| SCR-06 | 새 비밀번호 설정 | FE-10 |
| SCR-07 | 캘린더 | FE-19, FE-20, FE-24, FE-25 |
| SCR-08 | 일정 목록 | FE-18, FE-24, FE-25 |
| SCR-09 | 일정 상세 | FE-16, FE-25 |
| SCR-10 | 일정 등록·수정 | FE-14, FE-15 |
| SCR-11 | 카테고리 관리 | FE-13 |
| SCR-12 | 공유 요청 보내기 | FE-21 |
| SCR-13 | 받은 요청 | FE-22, FE-24 |
| SCR-14 | 보낸 요청 | FE-21 |
| SCR-15 | 공유 관계 | FE-23 |
| SCR-16 | 회원 정보 | FE-11 |
| SCR-17 | 계정 보안 | FE-12 |

- 공통 레이아웃(와이어프레임 4장)은 FE-04, 공통 컴포넌트(6.1·6.4·6.5·6.8절)는 FE-05, 필터(6.3절)는 FE-17, 드래그 표시(6.6절)는 FE-20, 고정 문구(6.7절)는 FE-06(화면)과 BE-12(메일)가 맡는다.

### 6.5 MVP FR-xx → Task (PRD 44개)

| FR | Task | FR | Task |
|---|---|---|---|
| FR-01 | DB-02, BE-11, FE-08 | FR-29 | BE-39, FE-25 |
| FR-02 | BE-13, BE-14, FE-07, FE-08 | FR-30 | DB-08, BE-30, FE-18 |
| FR-03 | BE-13, FE-03, FE-11 | FR-31 | BE-30, BE-31, FE-17 |
| FR-04 | BE-16, BE-17, FE-11, FE-12 | FR-32 | BE-31, FE-17 |
| FR-05 | BE-16, FE-12 | FR-33 | BE-30, FE-17 |
| FR-06 | BE-20, BE-40, FE-12 | FR-34 | DB-08, BE-30, FE-17, FE-18 |
| FR-07 | BE-04, BE-05, FE-04 | FR-35 | BE-30, BE-31, FE-17 |
| FR-08 | BE-11, BE-12, BE-14, BE-17, FE-08, FE-09 | FR-40 | FE-19 |
| FR-09 | BE-15, FE-10 | FR-41 | BE-31, FE-19 |
| FR-10 | BE-18, BE-19, FE-13 | FR-42 | BE-31, BE-39, FE-19, FE-25 |
| FR-11 | BE-18, BE-19, FE-13 | FR-43 | BE-31, FE-17, FE-19 |
| FR-12 | BE-19, FE-13 | FR-44 | FE-04, FE-17, FE-19 |
| FR-13 | BE-19, BE-40, FE-13 | FR-50 | BE-35, FE-21 |
| FR-20 | BE-23, BE-26, FE-14, FE-15 | FR-51 | BE-35, FE-21 |
| FR-21 | BE-23, BE-24, BE-26, BE-27, FE-15 | FR-52 | BE-35, BE-36, FE-21, FE-22, FE-24 |
| FR-22 | BE-27, BE-39, FE-16, FE-25 | FR-53 | BE-35, FE-21 |
| FR-23 | BE-27, FE-14, FE-15 | FR-54 | BE-36, FE-22 |
| FR-24 | BE-27, FE-16 | FR-55 | BE-36, FE-22 |
| FR-25 | BE-28, FE-20 | FR-56 | BE-35, BE-36, BE-38, FE-21, FE-22 |
| FR-26 | BE-28, FE-16 | FR-57 | BE-37, FE-23 |
| FR-27 | BE-24, BE-30, BE-31, FE-16, FE-18, FE-19 | FR-58 | BE-37, FE-23 |
| FR-28 | BE-16, BE-22, BE-29, FE-11, FE-19 | FR-59 | BE-37, FE-23 |

### 6.6 점검 결과

| 점검 | 결과 |
|---|---|
| 테이블 → DB Task | 13개 모두 스키마 Task와 쿼리 Task에 연결됨. 누락 0 |
| EP → BE Task | 44개 모두 구현 Task와 명세 Task에 연결됨. 누락 0 |
| SCR → FE Task | 17개 모두 연결됨. 누락 0 |
| MVP FR → Task | FR-01~FR-09, FR-10~FR-13, FR-20~FR-29, FR-30~FR-35, FR-40~FR-44, FR-50~FR-59 44개 모두 연결됨. 누락 0 |
| 선행 Task ID 존재 | 6.1절 "선행 Task" 열의 ID가 모두 DB-01~DB-09, BE-01~BE-40, FE-01~FE-25 안에 있음. 없는 ID 0 |
| 선행 관계 순환 | 6.1절 순서대로 가장 이른 완료 시점을 계산할 때 모든 선행 Task가 먼저 계산되어(위상 순서 존재) 순환 없음 |
| 2.2절 그림과 표 일치 | 6.1절 선행 관계 131쌍이 Mermaid 화살표 131개(굵은 화살표 14 + 일반 화살표 117)와 하나씩 대응하고 방향이 같음 |
| 주 경로 | BE-01 → DB-01 → DB-02 → DB-03 → DB-06 → BE-18 → BE-25 → BE-26 → BE-27 → BE-30 → BE-31 → FE-17 → FE-19 → FE-20 → FE-25, 31.5일 |

---

## 7. 의사결정 기록과 미결 사항

### 7.1 결정 사항 (Q-xx)

이 문서에서 새로 정한 결정은 없다. 계획 수립에 필요해 직접 정한 것은 모두 7.2절의 [가정]으로 두었다. v0.2의 로거 작업은 아키텍처의 결정(Q-272)을 반영한 것이다. 가정이 확정되면 그때 쓰인 마지막 번호 다음부터 매긴다.

### 7.2 [가정] 목록 (A-xx)

| ID | 가정 | 근거·이유 | 영향 Task |
|---|---|---|---|
| A-121 | 예상 규모(일)는 구현에 익숙한 1인 기준 작업일이며 리뷰 대기 시간을 넣지 않고 0.5일 단위로 잡는다 | 입력 문서에 규모 기준이 없다. 실행 계획 정책의 "1~3일"에 맞춰 나눴다 | 전부 |
| A-122 | 각 영역의 기반 작업은 별도 마일스톤(M0)을 만들지 않고 M1 앞부분에 둔다 | PRD 9.1절은 M1~M4만 정의한다 | DB-01, BE-01~BE-08, FE-01~FE-06 |
| A-123 | 드래그 이동은 서버(BE-28)를 M2, 화면(FE-20)을 M3에 둔다 | PRD M2에 FR-25가 있으나 드래그 화면은 M3의 캘린더(FR-40, FE-19)가 있어야 만들 수 있다 | BE-28, FE-20 |
| A-124 | 카테고리 삭제(FR-13)와 탈퇴(FR-06)의 공유 처리(범위 제외·철회, 대기 요청 취소, 메시지 삭제, 삭제 영향의 공유 부분)와 00003_sharing.sql은 M4에서 한다. M1은 이벤트 발행과 일정 컨텍스트 처리까지다 | Q-96의 진행 순서(공유는 마지막)와 테이블 선행 관계. 결과로 AC-10, AC-16, AC-17의 공유 부분은 M4에서 완료된다 | DB-04, BE-19, BE-20, BE-40 |
| A-125 | sqlc 입력 쿼리 파일(`db/queries/*.sql`)과 생성 코드는 DB 영역 Task로 두고, 저장소 구현은 BE 영역에 둔다 | 데이터 모델 8장(주요 조회와 인덱스)이 쿼리 골격을 정하고, 실행 계획 정책이 DB·BE를 나누라고 한다 | DB-05~DB-09, BE-10, BE-25, BE-34 |
| A-126 | OpenAPI 명세(`contract/openapi/openapi.yaml`) 작성은 BE 영역 Task로 두고 마일스톤별 3개(BE-08, BE-21, BE-32)로 나눈다 | API 설계 9.4절이 구현 단계로 넘겼고 프론트 타입 생성(FE-03)의 선행이다 | BE-08, BE-21, BE-32, FE-03 |
| A-127 | 로컬 개발 구성(v0.6부터 `deploy/local/dev.ps1`, `deploy/.env.example`, `deploy/caddy/Caddyfile.local`, `deploy/caddy/snippets/`)은 같은 출처 쿠키·CSRF 동작을 확인하는 데 필요한 구현 설정으로 보아 포함한다. 운영 배포 구성은 Task에서 제외한다(v0.6에서 Task 밖으로 추가, 7.4절) | 아키텍처 4.3절·Q-252. 실행 계획 정책은 배포·인프라를 제외하나 로컬 실행 없이는 완료 조건을 확인할 수 없다 | DB-01, BE-06, BE-07 |
| A-128 | 정합성 점검(데이터 모델 Q-191의 C1~C5: `internal/consistency`, `db/queries/consistency.sql`, sqlc `consistency` 블록과 depguard 전용 규칙, `schedule/adapter/jobs`의 C4)은 "운영 점검 작업"으로 보아 이 계획에서 제외하고 별도 계획으로 넘긴다 | 실행 계획 정책의 제외 범위. 결과를 경보로만 내는 운영 점검이다 | 7.4절 |
| A-129 | 지표(Prometheus), 생존·준비 확인 엔드포인트, 경보는 모니터링으로 보아 제외하고, 접근 로그·요청 ID·오류 로그 호출은 포함한다 | 실행 계획 정책(로깅 호출은 구현 Task에 포함) | BE-04, 7.4절 |
| A-130 | `scripts/` 점검 중 구조 강제(테이블 소유 DEP-04, 금지 파일 DEP-10)는 스크립트 작성까지 포함하고, AC 추적 점검(TEST-02)과 CI 연결은 제외한다 | 사용자 지시: 의존 방향 린터 설정은 포함, CI·테스트 구성은 제외 | BE-02, FE-02 |
| A-131 | 완료 조건은 로컬 실행 구성(BE-07)에서 마이그레이션 실행, API 직접 호출(Mailpit 확인 포함), 화면 조작으로 확인한다. 같은 조건을 자동 시험으로 만드는 것은 별도 테스트 계획이다 | 실행 계획 정책(완료 조건은 테스트 작성을 요구하지 않음) | 전부 |

### 7.3 미결 사항

| # | 사항 | 선택지와 권장 | 영향 |
|---|---|---|---|
| 1 | 담당 인원 수와 영역별 배정(달력 일정 산정) | (a) 영역별 1인씩 3인(권장: 주 경로가 DB→BE→FE를 오가므로 영역 담당이 넘겨받기 쉽다) (b) 1~2인 순차 진행 | 착수일·종료일, 주 경로 단축 방법(2.2절) |
| 2 | 서비스 도메인 이름(아키텍처 10.5절 #3, API 설계 9.3절 #3, 배포 전 결정 필요) | 구현은 설정 값(`TC_` 환경 변수)으로 두고 진행할 수 있다. 결정은 배포 계획에서 한다 | 메일 링크 호스트(BE-12), CSRF `Origin` 비교 값(BE-04) |
| 3 | 메일 발송 사업자·발신 도메인, 호스팅 사업자·리전(아키텍처 10.5절 #1, #2) | 구현은 SMTP 제출 설정으로 사업자 독립. 배포 계획에서 결정 | 운영 메일 발송(BE-06, BE-12의 설정 값만) |

**구현 Task에서 정하는 사항**(입력 문서가 구현 단계로 넘긴 것. 해당 Task의 PR에서 정하고 필요하면 원본 문서를 고친다, PR-08)

| 사항 | 근거 | Task |
|---|---|---|
| depguard 규칙 본문, ESLint 기능별 `files` 설정 본문 | 8-project-principle 8.4절 | BE-02, FE-02 |
| CSP 정책 본문 | 아키텍처 6.1절·10.6절 | BE-07 |
| 커서 인코딩·서명 방식, 조건 지문 계산 | API 설계 Q-205·9.4절 | BE-30 |
| 지원 시간대 목록 생성 방법 | API 설계 Q-211·9.4절 | BE-16 |
| 회원 요청 제한 토큰 버킷 구현(키, 오래 쓰지 않은 버킷 정리) | API 설계 Q-224·9.4절 | BE-04 |
| SCR-09·SCR-10 오버레이의 검색 파라미터 이름과 형식 | 와이어프레임 Q-166, 8-project-principle 8.4절 | FE-14 |
| 오류 `title` 문구 | API 설계 9.4절 | BE-08 |

### 7.4 이 계획에서 제외해 별도 계획으로 넘기는 작업

| 계획 | 작업 | 근거 |
|---|---|---|
| 테스트 계획 | 백엔드 단위 시험(`domain`, `localtime` 표 기반, `app`), DB 통합 시험(제약 → 오류 매핑, NFR-14 동시 요청 100건, 마이그레이션 Up/Down/Up), 계약 시험(kin-openapi), 프론트 단위 시험(Vitest·Testing Library), E2E·접근성(Playwright, axe, SC-01~SC-03), AC 연결(TEST-02, 각 Task "근거"의 AC 목록이 입력) | TEST-01~TEST-07, Q-240, Q-243, Q-244, Q-247 |
| 테스트 환경 | `internal/testkit`, `contract/test-vectors/`(NFR-43 공통 벡터), `vitest.config.ts`, `playwright.config.ts`, `frontend/tests/`, CI E2E 실행 구성(러너에 설치한 PostgreSQL 18·Caddy·Mailpit과 릴리스 묶음, Q-309), 커버리지 하한(Q-273, 변경 코드 90%) | TEST-04~TEST-07, Q-250 |
| CI | `.github/workflows/pr.yml`, `main-nightly.yml`, PR 템플릿, `dependabot.yml`, 브랜치 보호 규칙, 생성물 최신성 점검 단계, `scripts/` 점검의 CI 연결과 AC 추적 점검 | TEST-08, TEST-09, Q-251, Q-253, Q-258 |
| 배포·인프라 | 컨테이너 없음(Q-307). v0.6에서 추가함: 운영·스테이징 `deploy/caddy/Caddyfile`, systemd 유닛(`deploy/linux/tcalendar@.service`, `tcalendar-migrate.service`), 서버 준비·배포·롤백 스크립트(`deploy/linux/install.sh`, `deploy.sh`), 릴리스 묶음 빌드(`deploy/build-release.sh`), 환경 파일 예시. 남은 작업: CI 배포 워크플로(묶음을 서버로 옮겨 `deploy.sh` 실행), 서버 비밀 주입 절차, JWT 키 교체 절차, 호스팅·메일 사업자·도메인 결정 | OPS-09, 아키텍처 4장·10.5절, Q-307 |
| 모니터링 | Prometheus 지표(경로별 지연, 오류율, DB 풀, 작업 큐 지연, 메일 성공·실패), 경보 3종, 생존·준비 확인 엔드포인트(내부 포트), 로그 수집·30일 보존 | OPS-07, 아키텍처 7.11절, Q-135, [가정] A-129 |
| 운영 점검 | 정합성 점검 C1·C2·C3·C5(`internal/consistency`, `consistency.sql`, sqlc 블록, depguard 전용 규칙), C4 표본 재계산(`schedule/adapter/jobs`), NFR-10·NFR-12 지연 측정과 합성 데이터, NFR-29 응답 시간 차 측정과 최소 응답 시간, Lighthouse LCP(NFR-11), `govulncheck`·`npm audit`, 실기기 브라우저 수동 점검 | 데이터 모델 Q-191·4.6절, Q-254, Q-255, OPS-05, [가정] A-128 |
