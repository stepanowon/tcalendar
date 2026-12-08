# TCalendar 프로젝트 구조 설계 원칙

| 항목 | 내용 |
|---|---|
| 문서 버전 | v0.9 (초안) |
| 작성일 | 2026-12-06 |
| 최종 수정일 | 2026-12-08 |
| 변경 이력 | 아래 "변경 이력" 표 참조 |
| 입력 문서 | [도메인 정의서](1-domain-definition.md) v0.11 · [PRD](2-prd.md) v0.7 · [사용자 시나리오](3-user-scenario.md) v0.2 · [와이어프레임](4-wireframe.md) v0.5 · [아키텍처](5-architecture.md) v0.6 · [데이터 모델](6-erd.md) v0.3(Q-187 정렬 키 예외, Q-191 정합성 점검 반영) · [API 설계](7-api-design.md) v0.3. 상위 근거는 아키텍처 문서 4장(배포 구성), 5장(백엔드 구조), 6장(프론트엔드 구조), 7장(횡단 관심사), 8장(기술 스택), 9장(ADR)이다. 버전은 읽은 시점의 것이며, 도메인 정의서 v0.10의 변경(반복 일정의 입력 기준 일시 기억, 탈퇴 시 보낸 요청 메시지 삭제)과 같은 때 진행 중인 공유 종료 사유(RevokeReason) 영문 값 통일(도메인 정의서 v0.11, 데이터 모델·API 설계 동반 개정)은 이 문서의 원칙 수준에 영향이 없다(CODE-04는 통일된 값을 따른다). |
| 범위 안내 | 구현을 시작하기 전에 사람과 AI 에이전트가 같은 기준으로 코드를 배치하고 작성하고 검증하도록 원칙, 강제 수단, 디렉터리 구조를 정한다. 아키텍처 결정(모듈러 모놀리스, 계층과 의존 방향, 기술 선택, 정적 내보내기 등)은 바꾸지 않고 구현 규칙으로 구체화한다. 테이블·API 계약·화면은 각 원본 문서가 정하며 여기서는 ID로 참조만 한다. 아키텍처 문서와 다르게 정해야 할 것은 바꾸지 않고 8.3절 미결 사항에 둔다. |
| 표기 | **[결정]** 입력 문서에 없던 구현 수준 정책으로 이 문서가 정하고 사용자가 확정한 것(8.1절 Q-xx에 근거). **[가정]** 입력 문서에 없어 직접 정한 값이나 도구로 확정이 필요한 것. 8.2절(A-xx)에 모은다(v0.2 기준 없음). 표기가 없는 항목은 입력 문서의 결정을 구현 규칙으로 옮긴 것이다. |
| ID 체계 | 이 문서에서 정의: **PR-xx** 최상위 원칙, **DEP-xx** 의존성·레이어 원칙, **CODE-xx** 코드·네이밍 원칙, **TEST-xx** 테스트·품질 원칙, **OPS-xx** 설정·보안·운영 원칙. PR-xx 접두사는 사용자 시나리오의 페르소나 P-xx, 아키텍처 2.1절의 원칙 P1~P8과 구별하려는 것이다(v0.1의 P-xx를 v0.2에서 PR-xx로 바꿈, 번호는 같다). 참조: **BR-xx**, **UC-xx**(도메인 정의서) · **FR-xx**, **AC-xx**, **NFR-xx**(PRD) · **SC-xx**(사용자 시나리오) · **SCR-xx**(와이어프레임) · **ADR-xx**(아키텍처) · **EP-xx**와 오류 코드(API 설계) · **Q-xx** 결정, **A-xx** 가정(모든 문서에 걸친 하나의 순번). **번호 예약: 다른 문서와 겹치지 않도록 이 문서의 새 결정은 Q-235~Q-242(v0.1), Q-243~Q-269(v0.2부터, 아키텍처 v0.4의 Q-252 포함), 새 가정은 A-111~A-120 범위에서 매긴다(v0.1: Q-235~Q-242, A-111~A-119 / v0.2: Q-243~Q-254 / v0.9: Q-309, 그때까지 쓰인 마지막 번호 다음).** |

### 변경 이력

| 버전 | 날짜 | 변경 내용 | 관련 ID |
|---|---|---|---|
| v0.1 | 2026-12-06 | 최초 작성(도메인 정의서 v0.9, PRD v0.7, 사용자 시나리오 v0.2, 와이어프레임 v0.5, 아키텍처 v0.3, 데이터 모델 v0.2, API 설계 v0.2 기준). 최상위 원칙 8개, 의존성·레이어 원칙 12개, 코드·네이밍 원칙 9개, 테스트·품질 원칙 9개, 설정·보안·운영 원칙 9개와 저장소·백엔드·프론트엔드 디렉터리 구조. 새 결정 8건, 새 가정 9건, 미결 4건(데이터 모델 v0.2의 Q-187을 PR-03(당시 P-03) 예외로, Q-191을 따름) | P-01~P-08(v0.2부터 PR-01~PR-08), DEP-01~DEP-12, CODE-01~CODE-09, TEST-01~TEST-09, OPS-01~OPS-09, Q-235~Q-242, A-111~A-119 |
| v0.2 | 2026-12-06 | 사용자 확정 반영. (1) 최상위 원칙 접두사를 P-xx → PR-xx로 바꾸고 문서 안 참조를 모두 교체(번호 유지). (2) 가정 A-111~A-119를 제안대로 확정(A-111→Q-243, A-112→Q-244, A-113→Q-245, A-114→Q-246, A-115→Q-247, A-116→Q-248, A-117→Q-249, A-118→Q-250, A-119→Q-251)하고 본문 참조를 Q로 교체, [가정] 목록을 비움. (3) 미결 #2 해결: 로컬 개발도 Caddy가 Next.js 개발 서버와 Go 앞에서 같은 출처를 제공(아키텍처 v0.4 Q-252, 4.3절 문구 수정). OPS-02, 7.1절 `deploy/` 구성 보완. (4) 미결 #3 해결: 저장소 GitHub, CI GitHub Actions([결정] Q-253). TEST-08·TEST-09, 5.3절 워크플로 구성 신설, 최상위 트리에 `.github/` 추가. Go 모듈 경로는 `tcalendar/backend` 유지(Q-248). (5) 미결 #4 해결: 정합성 점검 전용 읽기 패키지 `internal/consistency`를 DEP-04의 문서화된 예외로 둠([결정] Q-254). DEP-04·DEP-06, 3.1절 허용표, 7.2절 트리, 8.4절 보완. (6) 미결 #1(RevokeReason)은 도메인 정의서 v0.11에서 영문 값을 정하고 데이터 모델·API 설계를 맞추는 것으로 해결 표시(다른 문서에서 처리). 입력 문서를 도메인 정의서 v0.10 이상, 아키텍처 v0.4로 갱신 | PR-01~PR-08, DEP-04, DEP-06, DEP-11, CODE-01, CODE-04, TEST-04~TEST-09, OPS-02, OPS-05, Q-243~Q-254, A-111~A-119, 3.1, 5.3, 7.1, 7.2, 8.1~8.4 |
| v0.3 | 2026-12-06 | 구현 단계 결정 4건 확정: 정합성 점검 C4 위치(Q-255), Go 모듈 경로 유지(Q-256), 스크립트 언어 Go(Q-257), Dependabot으로 의존성 자동 갱신(Q-258). 디렉터리 트리와 표에 `.github/dependabot.yml` 추가, 8.4절에서 확정된 2행 삭제 | Q-255~Q-258 |
| v0.4 | 2026-12-06 | 커버리지 기준을 변경 코드 90% 이상으로 바꿈(Q-273, Q-245 대체, TEST-07). 로그 출력 위치 변경 반영(아키텍처 Q-272, OPS-06: 백엔드 운영은 파일 날짜 롤링, 프론트엔드 운영은 로깅 안 함). 디렉터리 트리에 `internal/platform/logging/` 추가 | Q-272, Q-273 |
| v0.5 | 2026-12-06 | 프론트엔드 트리에 `shared/ui/tokens/`·`shared/ui/fonts/` 추가, CODE-10(시각 표현 값은 의미 토큰만, 색 하드코딩 금지 린트) 추가(Q-299, 스타일 가이드 제안 확정) | Q-299, CODE-10 |
| v0.6 | 2026-12-07 | 3.1절 허용표 조정(BE-25 구현 중 DEP-03과 허용표 충돌을 사용자가 허용 추가로 결정, Q-302): `X/app`이 `X/api`의 경계 타입(DEP-03 역방향 포트가 주고받는 타입)을 가져올 수 있게 하고, 이때 `X/api`는 `X/app`을 가져오지 않아 같은 컨텍스트 안 app↔api 순환을 금지한다. `X/api`의 `X/app` 가져오기는 이를 어기지 않는 경우로 조건을 명시. DEP-03에 연결 문구 추가 | Q-302, DEP-03, 3.1 |
| v0.7 | 2026-12-07 | 8.4절의 "SCR-09·SCR-10 오버레이의 검색 파라미터 이름과 형식"을 FE-14 구현 중 확정해 8.1절 Q-303으로 옮김(`?schedule=new`·`?schedule=<id>`·`&edit=1`, 일자·시각 채우기 파라미터) | Q-303, Q-166, FE-14 |
| v0.8 | 2026-12-07 | Q-303을 보완해 반복 일정 회차 상세의 검색 파라미터 `occurrence=YYYY-MM-DD`를 Q-305로 확정(FE-16 구현 중) | Q-305, Q-303, FE-16 |
| v0.9 | 2026-12-08 | 컨테이너를 쓰지 않기로 함(사용자 결정, 아키텍처 v0.6 Q-307·Q-308). CI도 서비스 컨테이너·이미지 빌드 없이 러너에 PostgreSQL 18·Caddy·Mailpit을 설치하고 릴리스 묶음을 빌드해 E2E에 쓴다(Q-309). OPS-02·OPS-09, 5.2·5.3절, 7.1절 `deploy/` 트리·표, Q-247·Q-250·Q-253 갱신, 8.4절 배포 워크플로 항목 수정 | Q-309, Q-307, Q-308, Q-247, Q-250, Q-253 |

---

## 1. 개요

### 1.1 목적
- 구현 전에 코드를 **어디에 두고(7장), 어떻게 쓰고(4장), 무엇에 의존하고(3장), 어떻게 검증하고(5장), 어떻게 설정·배포하는지(6장)** 를 하나의 기준으로 정한다.
- 각 원칙은 "한다 / 하지 않는다"로 확인할 수 있게 쓰고, 가능한 것은 린터 규칙, 테스트, CI 단계로 자동 강제한다. 자동화할 수 없는 것만 코드 리뷰 점검 항목(TEST-08)에 둔다.

### 1.2 입력 문서와의 관계

| 입력 | 이 문서가 따르는 것 | 이 문서가 정하는 것 |
|---|---|---|
| 도메인 정의서 | 유비쿼터스 언어와 영문 모델명(2장), 바운디드 컨텍스트(3장), BR-xx, UC-xx, 도메인 이벤트(7.2절) | 이름 규칙, 규칙 구현 위치, 금지 동의어 |
| PRD | AC-xx, NFR-xx, 마일스톤 M1~M4(9.1절), 확정 기술(8.1절) | AC와 테스트의 연결, NFR 측정 시험의 위치 |
| 사용자 시나리오 | SC-01~SC-03 핵심 여정 | 핵심 E2E 시나리오 |
| 와이어프레임 | SCR-01~SCR-17, 상세·편집 오버레이(Q-166), 고정 문구(6.7절) | 라우트 세그먼트, 문구 위치 |
| 아키텍처 | 5~9장 전부(모듈러 모놀리스, 계층, 의존 방향, 횡단 관심사, 버전, ADR-01~ADR-12) | 의존 규칙의 린터 설정, 하위 디렉터리, 외부 라이브러리 위치 제한 |
| 데이터 모델 | 명명 규칙(1.4절), 테이블 소유(2.1절), 제약 이름(4장), 마이그레이션 구성(10.1절), Q-185(DB 시각) | 마이그레이션 파일·쿼리 파일 배치와 운영 규칙 |
| API 설계 | `/api/v1`과 호환 규칙(Q-201), 오류 형식과 코드(Q-202, 7장), 엔드포인트 영역 EP-0x~EP-7x, OpenAPI 작성(9.4절) | 계약 원본 위치, 핸들러 배치, 계약 시험 |

### 1.3 적용 범위
- 적용: `backend/`(Go), `frontend/`(Next.js), `contract/`, `deploy/`, `scripts/`, `.github/`(CI 워크플로, PR 템플릿). 사람과 AI 에이전트가 쓴 코드에 똑같이 적용한다.
- 제외: `docs/`, `prompts/`의 작성 규칙(AGENTS.md가 정한다), 시각 디자인 값, 운영 사업자 선택(아키텍처 10.5절 #1~#3).

### 1.4 원칙 ID와 표기
- 원칙 표의 열: **ID / 원칙(한다·하지 않는다) / 근거 / 강제 수단**. 강제 수단이 "리뷰"인 것은 자동화하지 못한 것이다.
- 원칙을 바꾸거나 없앨 때는 ID를 재사용하지 않고 변경 이력에 남긴다.

---

## 2. 최상위 원칙

모든 스택(백엔드, 프론트엔드, 마이그레이션, 배포 설정)에 공통이다.

| ID | 원칙 | 이유 | 위반 예시 | 근거 |
|---|---|---|---|---|
| PR-01 | **도메인 우선.** 코드 구조는 바운디드 컨텍스트(회원/일정/공유)로 먼저 나누고, 이름은 유비쿼터스 언어의 영문 모델명을 쓴다. 기술 계층(handler/service/repository)으로 최상위를 나누지 않는다 | 규칙이 어느 컨텍스트의 것인지 코드 위치만으로 알 수 있어야 경계가 유지된다 | `internal/handlers/`, `internal/services/` 최상위 패키지. `User`, `Event`, `Friend` 같은 모델명 | 도메인 정의서 2·3장, ADR-01 |
| PR-02 | **규칙의 단일 원본.** 규칙(BR-xx)의 판정은 백엔드 해당 컨텍스트의 `domain`(불변식)과 `app`(권한·트랜잭션 조건) 한 곳에서 한다. 프론트엔드는 입력 편의용 화면 검증만 두고 최종 판정은 서버다. 문서 쪽 원본은 규칙=도메인 정의서, 계약=API 설계, 스키마=데이터 모델이다 | 판정이 두 곳에 있으면 결과가 어긋난다(NFR-43, NFR-51) | 화면에서 반복 회차 겹침(BR-28)을 계산해 저장을 막음. 카테고리명 최대 길이 상수를 Go 두 파일에 각각 선언 | 아키텍처 P2, Q-52, NFR-51 |
| PR-03 | **시간 계산은 백엔드 한 곳.** 시간대 해석, 회차, DST, 진행 상태, 조회 기간 해석은 Go 백엔드만 한다. 프론트엔드는 받은 오프셋 붙은 현지 일시를 변환 없이 표시한다. 유일한 예외는 목록 정렬 키의 종일 일정 변환(PostgreSQL `AT TIME ZONE`, Q-187)이며 `schedule` 쿼리 파일의 이름 있는 목록 쿼리에만 둔다 | 브라우저마다 tzdata가 다르고 결함 목표가 0건이다 | 브라우저 `Intl`로 오프셋을 계산해 요청에 붙임. 프론트에서 rrule 계열 라이브러리로 회차 계산. 진행 상태 판정을 SQL `AT TIME ZONE`으로 함 | 아키텍처 P5, ADR-06, NFR-41, NFR-42, Q-187 |
| PR-04 | **가장 단순한 구조.** 실행 단위, 저장소, 추상화 계층을 늘리지 않는다. 새 실행 단위·인프라·전역 추상화는 아키텍처 문서 개정(ADR)으로만 들인다. 인터페이스는 경계(포트)에서만 만든다 | 규모(NFR-12)에 비해 복잡도가 비용이다 | Redis·메시지 브로커 추가. 구현이 하나뿐인 내부 서비스에 인터페이스와 팩토리. 제네릭 저장소 | 아키텍처 P1, ADR-01, ADR-03 |
| PR-05 | **명시성.** SQL, 잠금, 트랜잭션, 의존 연결, 이벤트 구독 순서가 코드에 그대로 보이게 한다. 리플렉션 기반 DI, `init()` 등록, ORM, 전역 가변 상태를 쓰지 않는다 | 동시성 규칙(NFR-14)과 연쇄 순서(BR-07)를 리뷰로 확인할 수 있어야 한다 | `init()`에서 이벤트 구독 등록. 패키지 전역 `var DB *pgxpool.Pool` | ADR-08, ADR-09, 아키텍처 5.3·5.5절 |
| PR-06 | **보안 기본값.** 기본은 거부다. 새 엔드포인트는 인증 필요 그룹에 등록하고, 인증 불필요는 API 설계의 "불필요" 엔드포인트만이다. 권한 없음과 없음은 같은 응답이다. 비밀 값은 저장·기록·전달 경로 어디에도 평문으로 남기지 않는다 | 화면 제어에 의존하지 않는 서버 검사가 요구된다 | 새 조회를 공개 그룹에 등록. 남의 일정에 403. 링크 값을 쿼리 문자열로 받음 | NFR-20~NFR-29, Q-94, API 설계 2.2·2.11절 |
| PR-07 | **결정론.** 현재 시각, 무작위 값, 외부 I/O(메일, DB)는 주입하고 직접 호출하지 않는다 | 기한 경계(AC-62, AC-69)와 DST 사례를 재현 가능한 시험으로 고정해야 한다 | 도메인 코드에서 `time.Now()`. 링크 값 생성 함수를 시험에서 바꿀 수 없음 | 아키텍처 7.3절, Q-185 |
| PR-08 | **문서와 코드의 추적성.** 규칙을 구현한 코드, 그 시험, PR은 근거 ID(BR, AC, EP, Q)를 적는다. 동작을 바꾸는 변경은 원본 문서를 먼저(또는 같은 PR에서) 고친다. 문서에 없는 정책을 코드로 먼저 만들지 않는다 | 문서가 원본이라는 전제(AGENTS.md)가 코드에서도 지켜져야 한다 | BR-35 기한을 바꾸는 코드인데 도메인 정의서 무변경. 시험 이름에 AC 없음 | AGENTS.md 문서 규칙, TEST-02 |

---

## 3. 의존성·레이어 원칙

### 3.1 백엔드: 컨텍스트와 계층

**계층별 의존 허용표**(아키텍처 5.2·5.3절을 린터 규칙으로 옮긴 것. `X`는 컨텍스트 자신, `Y`는 의존 방향상 허용된 다른 컨텍스트)

| 패키지 | 가져올 수 있는 것 | 가져올 수 없는 것 |
|---|---|---|
| `internal/X/domain` | Go 표준 라이브러리, `X/domain`의 하위 패키지(예: `schedule/domain/localtime`) | 외부 모듈 전부, `platform`, 다른 컨텍스트, `X/app`·`X/adapter`·`X/api` |
| `internal/X/app` | `X/domain`, `Y/api`, `X/api`의 경계 타입(DEP-03 역방향 포트가 주고받는 타입. 이때 `X/api`는 `X/app`을 가져오지 않아 순환이 없어야 한다, Q-302), Go 표준 라이브러리 | `platform`, `X/adapter`, `Y/domain`·`Y/app`·`Y/adapter`, Gin·pgx·River 등 외부 모듈 |
| `internal/X/api` | `X/domain`, Go 표준 라이브러리, `X/app`(단 `X/app`이 `X/api`를 가져오는 컨텍스트는 제외. 같은 컨텍스트 안 app↔api 순환 금지, Q-302) | `X/adapter`, `platform`, 다른 컨텍스트 |
| `internal/X/adapter/...` | `X/app`, `X/domain`, `Y/api`, `platform/...`, DEP-06이 허용한 외부 모듈 | `Y/domain`·`Y/app`·`Y/adapter`, 다른 컨텍스트의 sqlc 생성 코드 |
| `internal/platform/...` | Go 표준 라이브러리, 외부 모듈, `platform`의 다른 하위 패키지 | 모든 컨텍스트 패키지 |
| `internal/consistency/...` | Go 표준 라이브러리, `platform/db`·`platform/jobs`·`platform/clock`, 자기 `sqlc/` 생성 코드, pgx·River·Prometheus | 모든 컨텍스트 패키지(`domain`·`app`·`adapter`·`api` 전부), 다른 sqlc 생성 코드. 쓰기 SQL([결정] Q-254, DEP-04 예외) |
| `internal/testkit` | 전부(시험 전용) | 시험이 아닌 코드에서 가져오기 |
| `cmd/tcalendar` | 전부(조립 루트) | - |

| ID | 원칙 | 근거 | 강제 수단 |
|---|---|---|---|
| DEP-01 | 컨텍스트 간 컴파일 의존은 `sharing → schedule → member` 한 방향만 둔다. `member`는 다른 컨텍스트를 가져오지 않는다. `platform`은 어떤 컨텍스트도 가져오지 않는다 | ADR-01, 아키텍처 5.3절 | golangci-lint `depguard`(컨텍스트별 규칙), `go build`(순환 금지) |
| DEP-02 | 계층은 위 허용표를 따른다. `domain`은 표준 라이브러리만 쓴다(UUID는 Go 1.27 표준 `uuid`). `app`은 기술 기반이 필요하면(트랜잭션 실행, 시계, 이벤트 발행, 작업 등록) **자기 `app`에 포트 인터페이스를 선언**하고 `platform` 구현을 조립 루트에서 주입받는다 | 아키텍처 5.2절(app의 의존 대상은 자기 domain과 다른 컨텍스트 api뿐) | `depguard` |
| DEP-03 | 컨텍스트 간 조회 포트는 소비자 `app`이 선언한다. 순방향(소비자 → 제공자)은 **소비자의 `adapter/<제공자>`가 제공자 `api`를 호출**해 구현한다(예: `schedule/adapter/member`). 역방향(아키텍처 5.3절의 "ACTIVE 공유 범위"처럼 제공자가 의존 방향상 소비자보다 위인 경우)만 **제공자의 `adapter/<소비자>`가 구현**하고, 그 포트가 주고받는 경계 타입은 소비자 `api`에 둔다(예: 공유 범위 타입은 `schedule/api`, 구현은 `sharing/adapter/schedule`). 소비자 `app`이 소비자 `api`의 경계 타입을 쓰는 것은 3.1절 허용표가 허용하며(Q-302), 그 `api`는 `app`을 가져오지 않는다(예: `schedule/api`는 표준 라이브러리와 uuid만 쓴다. `member/api`는 `member/app`·`domain`을 쓰므로 `member/app`이 `member/api`를 가져오지 않는다) | 아키텍처 5.3·5.4절, ADR-08 | `depguard`, 리뷰 |
| DEP-04 | 컨텍스트 간 통신은 세 방식만 쓴다: (1) 동기 조회 포트 (2) 같은 트랜잭션 안의 동기 도메인 이벤트(아키텍처 5.4절의 4종만) (3) River 아웃박스 작업(메일만). 다른 컨텍스트의 테이블을 SQL로 읽거나 쓰지 않는다. 쿼리 파일 `db/queries/X.sql`은 데이터 모델 2.1절에서 X가 소유한 테이블만 참조한다. **유일한 예외**는 데이터 모델 Q-191의 정합성 점검 중 SQL로 하는 C1, C2, C3, C5이며, 읽기 전용 점검 패키지 `internal/consistency`와 쿼리 파일 `db/queries/consistency.sql`에만 둔다(아래 조건, [결정] Q-254). 조건: (1) `SELECT`만 쓰고 쓰기 SQL(`INSERT`, `UPDATE`, `DELETE`, `MERGE`, DDL, `SELECT ... FOR UPDATE/SHARE`)을 두지 않으며, 점검은 읽기 전용 트랜잭션(`READ ONLY`)에서 실행한다 (2) 어느 컨텍스트의 `domain`·`app`·`adapter`·`api`도 가져오지 않고, 다른 패키지도 `internal/consistency`를 가져오지 않는다(조립 루트만 예외) (3) 결과는 WARN 로그(레코드 ID만)와 지표·경보로만 내고 자동 수정하지 않는다(데이터 모델 Q-191). 도메인 계산이 필요한 C4(파생 값 표본 재계산)는 예외가 아니며 `schedule/adapter/jobs`가 한다 | 아키텍처 P3, 5.3·5.4절, ADR-07, ADR-08, 데이터 모델 Q-191·4.6절 | sqlc 설정을 컨텍스트별로 분리(생성 코드가 다른 컨텍스트 패키지에 없음), `depguard`(`internal/consistency` 전용 규칙: 컨텍스트 패키지 전부 거부, 다른 패키지의 `internal/consistency` 가져오기 거부, `cmd/tcalendar`만 허용), `scripts/` 테이블 소유 점검([결정] Q-249. `consistency.sql`은 소유 검사 대신 `SELECT` 전용 검사), 읽기 전용 트랜잭션(쓰기 시도는 DB가 25006으로 거부), 리뷰 |
| DEP-05 | **유스케이스 메서드 1개 = 트랜잭션 1개.** 트랜잭션은 `app` 서비스 메서드가 시작·종료한다. 핸들러, 저장소, 이벤트 구독자는 트랜잭션을 시작하지 않고 전달받은 `context.Context`의 트랜잭션을 쓴다. 이벤트 구독 순서는 조립 루트에서만 등록한다(탈퇴 순서는 아키텍처 5.5절) | ADR-08, 아키텍처 5.5절, Q-186(잠금 순서) | 저장소 함수 시그니처(트랜잭션 없는 풀 직접 접근 금지, `forbidigo`로 `pgxpool.Pool` 직접 호출을 `platform/db` 밖에서 금지), 통합 시험 |
| DEP-06 | 외부 라이브러리는 정해진 패키지에서만 가져온다: Gin → `X/adapter/http`, `platform/httpx`, `platform/auth` · pgx, sqlc 생성 코드 → `X/adapter/postgres`, `platform/db`, `internal/consistency`(자기 생성 코드만, Q-254) · River → `X/adapter/jobs`, `platform/jobs`, `internal/consistency`(점검 주기 작업 워커) · go-mail → `platform/mail` · golang-jwt → `platform/auth` · argon2(`x/crypto`) → `platform/auth`(`member/app`의 해시 포트 구현) · Prometheus → `platform/httpx`, `platform/jobs`, `internal/consistency`(점검 결과 지표) | 교체·업그레이드 영향 범위를 한정한다(ADR-09, ADR-10, ADR-11) | `depguard`(모듈별 허용 경로) |

### 3.2 프론트엔드: 화면·기능·공용·API 클라이언트

**계층 방향**: `app`(화면·라우트) → `features`(기능) → `shared`(공용: `ui`, `lib`, `messages`, `api`). 반대 방향과 같은 계층의 임의 참조는 금지다.

**기능 사이 허용 의존**([결정] Q-238). 표에 없는 방향은 금지다. 다른 기능은 그 기능의 `index.ts`(공개 진입점)로만 가져온다.

| 기능 | 가져올 수 있는 다른 기능 | 이유 |
|---|---|---|
| `auth`(SCR-01~SCR-06) | 없음 | 로그인 전 화면 |
| `member`(SCR-16, SCR-17) | 없음 | 세션은 `shared/api`에 있다 |
| `category`(SCR-11) | 없음 | |
| `schedule`(SCR-08~SCR-10, 조회 필터) | `category` | 등록·수정의 카테고리 선택 |
| `calendar`(SCR-07) | `schedule`, `category` | 같은 필터(API 설계 2.6절)와 상세·편집 오버레이 재사용 |
| `sharing`(SCR-12~SCR-15) | `category` | 승인 시 카테고리 선택(EP-30) |

| ID | 원칙 | 근거 | 강제 수단 |
|---|---|---|---|
| DEP-07 | `app/` 아래 라우트 파일(`page.tsx`, `layout.tsx`)은 기능 컴포넌트를 배치하고 주소 검색 파라미터를 넘기는 일만 한다. 데이터 호출, 검증 스키마, 오류 문구를 두지 않는다. `shared`는 `features`·`app`을, `features`는 `app`을 가져오지 않는다 | 아키텍처 6.6절 | ESLint `no-restricted-imports`(경로 패턴별 `files` 설정) |
| DEP-08 | 기능 사이 의존은 위 표만 허용하고 공개 진입점(`@/features/<기능>`)으로만 가져온다. 깊은 경로(`@/features/schedule/components/...`)는 그 기능 안에서만 쓴다 | 기능 경계 유지 | ESLint `no-restricted-imports`(기능별 `files` 설정) |
| DEP-09 | 서버 호출은 `shared/api`의 클라이언트로만 한다(Access Token 첨부, 401 갱신 후 1회 재시도, Web Locks 직렬화, `X-TCalendar-CSRF` 헤더, Problem Details 변환). 기능의 `api/`는 엔드포인트 함수만, `hooks/`는 TanStack Query 훅만 둔다. 컴포넌트에서 `fetch`를 직접 부르지 않는다 | 아키텍처 6.2·6.3·7.1절, API 설계 2.2절 | ESLint `no-restricted-globals`(`fetch`를 `shared/api` 밖에서 금지) |
| DEP-10 | Next.js 서버 기능을 쓰지 않는다: Route Handler(`route.ts`), Server Action(`"use server"`), 미들웨어·프록시 파일, `next/headers`, `next/server`, 동적 라우트 세그먼트(`[id]`), 이미지 최적화 서버. 상세·편집은 같은 화면 위 오버레이와 검색 파라미터로 연다(Q-166) | ADR-02, Q-52, 아키텍처 6.1절 | `output: 'export'` 빌드 실패, ESLint `no-restricted-imports`·`no-restricted-syntax`, CI의 금지 파일 점검(`scripts/`) |

### 3.3 외부 라이브러리 도입 기준과 버전 고정

| ID | 원칙 | 근거 | 강제 수단 |
|---|---|---|---|
| DEP-11 | 쓸 수 있는 라이브러리는 아키텍처 8장 표와 이 문서가 확정한 도구(Q-243 Vitest·Testing Library, Q-244 openapi-typescript·kin-openapi·govulncheck, Q-246 Prettier)뿐이다. 새 라이브러리는 (1) 표준 라이브러리나 이미 쓰는 라이브러리로 할 수 없고 (2) 최근 1년 안에 출시가 있으며 (3) 라이선스가 MIT·BSD·Apache-2.0 계열이고 (4) 프론트엔드면 첫 화면 번들에 넣지 않을 수 있을 때만 들이며, 아키텍처 8장 개정(또는 이 문서의 결정 추가)과 같은 PR에서 추가한다. 시간대 계산 라이브러리(rrule, Luxon, Moment, Day.js 등)와 전역 상태 라이브러리는 들이지 않는다. GitHub Actions의 외부 액션도 같은 기준을 따르며 커밋 SHA로 고정한다(5.3절) | PR-04, ADR-06, ADR-12 | 리뷰(의존성 파일 변경은 문서 변경 동반 필수), ESLint `no-restricted-imports`(금지 패키지 목록) |
| DEP-12 | 버전을 고정한다. Go: `go.mod`의 `go 1.27`과 `toolchain`, `go.sum` 커밋, 코드 생성·마이그레이션 도구(sqlc, goose)는 `go.mod`의 `tool` 지시어로 고정. River는 버전을 고정하고 올릴 때 River 마이그레이션을 함께 적용(데이터 모델 10.1절). golangci-lint는 CI에서 고정 버전 바이너리. 프론트엔드: `package.json`에 범위 없는 정확한 버전, 잠금 파일 커밋, Node.js 24 LTS를 `engines`와 버전 파일로 지정. 개발·CI·운영에 설치하는 외부 프로그램(PostgreSQL 18, Caddy 2.11, Mailpit)은 부 버전까지 README·설치 명령에 적어 맞춘다(컨테이너를 쓰지 않음, Q-307~Q-309) | 아키텍처 8장, 10.6절(버전 비호환 위험) | CI에서 잠금 파일 기준 설치(`npm ci`, `go mod verify`), 잠금 파일과 선언 불일치 시 실패 |

### 3.4 강제 수단 요약

| 대상 | 도구·규칙 | 단계 |
|---|---|---|
| 컨텍스트·계층·외부 모듈 위치(DEP-01, DEP-02, DEP-03, DEP-06), 정합성 점검 예외(DEP-04, Q-254) | golangci-lint `depguard`(`backend/.golangci.yml`에 컨텍스트 × 계층 규칙과 `internal/consistency` 전용 규칙을 나열) | CI 정적 점검 |
| 풀 직접 접근, 시계 직접 호출, 표준 `log`·`fmt.Print` 사용(DEP-05, CODE-08, CODE-09) | golangci-lint `forbidigo` | CI 정적 점검 |
| 프론트 계층·기능 경계·금지 패키지·서버 기능(DEP-07~DEP-11) | ESLint `no-restricted-imports`, `no-restricted-globals`, `no-restricted-syntax`(`frontend/eslint.config.mjs`) | CI 정적 점검 |
| 정적 내보내기 성립(DEP-10) | `next build`(`output: 'export'`)와 `out/` 산출 확인 | CI 빌드 |
| 버전 고정(DEP-12) | `npm ci`, `go mod verify`, `go mod tidy` 후 변경 없음 확인 | CI 준비 |

---

## 4. 코드·네이밍 원칙

| ID | 원칙 | 근거 | 강제 수단 |
|---|---|---|---|
| CODE-01 | **언어별 스타일 기준.** Go: `gofmt`·`goimports` 형식, Effective Go와 Go Code Review Comments 관례, golangci-lint 기본 린터(`govet`, `errcheck`, `staticcheck`, `ineffassign`, `unused`)와 `errorlint`, `sloglint`, `forbidigo`, `depguard`. TypeScript: `strict`와 `noUncheckedIndexedAccess`를 켠 `tsconfig`, ESLint + typescript-eslint의 타입 정보 기반 권장 규칙, Prettier 형식([결정] Q-246). `any`와 `@ts-ignore`는 쓰지 않는다(불가피하면 `@ts-expect-error`와 이유) | 아키텍처 8장(정적 분석) | golangci-lint, ESLint, `tsc --noEmit`, Prettier 점검 |
| CODE-02 | **유비쿼터스 언어.** 타입·함수·변수·파일·테이블·API 필드는 도메인 정의서 2장의 영문 모델명을 쓴다. 아래 "금지 동의어"를 쓰지 않는다. 한글 용어는 화면 문구와 주석에만 쓴다 | PR-01, 도메인 정의서 2장 | 리뷰, ESLint·golangci-lint의 식별자 금지어 규칙(`forbidigo`, `id-denylist`)으로 대표 동의어 차단 |
| CODE-03 | **이름 규칙**은 아래 "이름 규칙 표"를 따른다. 테이블·컬럼·제약 이름은 데이터 모델 1.4절, API 경로·필드·열거 값은 API 설계 2.1절, 오류 코드는 API 설계 2.10절·7장이 원본이며 코드는 그 이름을 그대로 쓴다 | 데이터 모델 1.4절, Q-201, Q-202 | 계약 시험(TEST-05), sqlc 생성 코드, 리뷰 |
| CODE-04 | **열거 값 문자열은 한 벌.** 상태·종류 값(MemberStatus, ShareRequestStatus, ShareStatus, RevokeReason, ProgressStatus 등)은 도메인 상수, DB CHECK 값, API 값, 프론트 타입이 같은 문자열이다. 계층 사이 값 변환 표를 두지 않는다 | 데이터 모델 1.4절(도메인 모델의 대문자 이름 저장), API 설계 2.1절 | 통합 시험(도메인 상수 목록 = DB CHECK 목록), 계약 시험(= OpenAPI enum). RevokeReason 영문 값은 도메인 정의서 v0.11이 정하고 데이터 모델·API 설계가 맞춘다(8.3절 미결 #1, 해결) |
| CODE-05 | **주석·문서화.** 규칙을 구현한 지점에는 규칙 ID를 적고(`// BR-22, Q-111: ...`) 규칙 문장을 옮겨 쓰지 않는다. 주석은 "왜"를 쓴다. `domain`, `app`, `api`의 공개 식별자에는 Go 문서 주석을 단다. `TODO`는 근거 ID나 이슈를 붙인다(`TODO(Q-xxx): ...`). 별도 설계 문서를 코드 저장소 안에 새로 만들지 않고 `docs/`를 고친다 | PR-08 | golangci-lint `revive`의 exported 규칙(`domain`, `app`, `api` 한정), `godox`(ID 없는 TODO 금지), 리뷰 |
| CODE-06 | **백엔드 오류 처리.** (1) 도메인 오류는 각 컨텍스트 `domain`이 정의하고 `Code() string`(API 설계 7장 코드)과 `Kind() string`(validation, not_found, conflict, rule, rate_limited 등)을 구현한다. 필드 오류는 `Field() string`도 구현한다. (2) `platform/httpx`는 이 메서드 집합(인터페이스)만 보고 상태 코드와 Problem Details를 만든다(컨텍스트를 가져오지 않음). (3) 제약 위반(23505, 23503)의 제약 이름 → 도메인 오류 매핑 표는 각 컨텍스트 `adapter/postgres`가 갖고 조립 루트에서 `platform/db`에 등록한다. (4) 오류는 `%w`로 감싸 전달하고, 같은 오류를 기록하고 다시 반환하지 않는다(기록은 경계에서 한 번). (5) 제어 흐름에 `panic`을 쓰지 않으며 남은 panic은 미들웨어가 500 `INTERNAL_ERROR`로 바꾼다. (6) 존재 비노출 묶음(API 설계 2.11절)은 응답을 한 함수에서 만든다 | 아키텍처 7.4·7.8절, Q-202, [결정] Q-239 | `errorlint`, `errcheck`, 통합 시험(모든 제약 이름에 매핑 존재), 계약 시험 |
| CODE-07 | **프론트엔드 오류 처리.** API 클라이언트는 Problem Details를 `ApiError`(status, code, errors, requestId, 확장 필드)로 바꾼다. 화면 문구는 `code`로 `shared/messages`에서 고르고 서버 `title`·`detail`은 표시하지 않는다. 모르는 코드는 일반 오류로 처리한다. 필드 오류는 `errors[].field` 점 경로로 폼 필드에 붙인다. 변경 요청과 `429`는 자동 재시도하지 않는다 | Q-202, Q-215, Q-224, API 설계 2.1절, 와이어프레임 6.5·6.7절 | 단위 시험(코드 → 문구 매핑이 API 설계 7장의 코드를 모두 덮음), ESLint(`title`·`detail` 필드 렌더링 금지 규칙은 리뷰) |
| CODE-08 | **로깅 작성.** 로그는 `log/slog`로만 쓰고, 요청 범위 로거를 `context`에서 꺼내 쓴다. 메시지는 상수 문자열, 키는 snake_case이며 허용 키 목록(OPS-06)에 있는 것만 쓴다. 수준: ERROR는 500과 작업 최종 실패, WARN은 재시도한 실패와 정합성 점검 불일치, INFO는 접근 로그와 작업 완료, DEBUG는 로컬 전용 | 아키텍처 7.11절, NFR-21, NFR-28 | `sloglint`(키 형식·상수 메시지), `forbidigo`(`log.`·`fmt.Print`·`slog.Default` 금지), 로그 키 허용 목록 단위 시험 |
| CODE-09 | **시간·식별자 코드.** 현재 시각은 주입된 시계로만 얻는다(`time.Now`, `time.Since`, `time.Until`은 `platform/clock` 밖에서 금지). 절대 시각은 `time.Time`(UTC), 종일 일정·조회 기간·회차 시작 일자는 날짜 값 타입으로 다루고 섞지 않는다. 현지 시각 → 절대 시각 변환은 `schedule/domain/localtime`만 한다. ID는 `uuid.NewV7()`로 애플리케이션이 만든다. 프론트엔드는 `@date-fns/tz`를 `shared/lib/date`에서만 쓰고 표시 보조("오늘" 계산, 날짜 이동)에만 쓴다 | PR-03, PR-07, ADR-05, ADR-06, Q-185, [결정] Q-241 | `forbidigo`, ESLint `no-restricted-imports`(`@date-fns/tz`를 `shared/lib/date` 밖에서 금지) |
| CODE-10 | **시각 표현 값.** 프론트엔드의 색·글꼴·간격·반경·그림자는 스타일 가이드(`docs/10-style-guide.md`)의 의미 토큰만 쓴다. HEX·`rgb()`·`hsl()` 색 값과 Tailwind 임의 색 값(`bg-[#...]`)은 `src/shared/ui/tokens/` 밖에서 쓰지 않는다([결정] Q-299). 와이어프레임에 없는 화면 요소를 새로 만들지 않는다 | 스타일 가이드, 와이어프레임, Q-299 | ESLint `no-restricted-syntax`(문자열·템플릿의 색 값 패턴), Tailwind 테마에 의미 토큰만 등록 |

**금지 동의어**(CODE-02)

| 모델명 | 쓰지 않는 말 |
|---|---|
| Member | User, Account(코드 식별자로), Customer |
| Schedule | Event, Appointment, Task, Todo |
| Occurrence | Instance, Recurrence(회차의 뜻으로) |
| Category | Tag, Label, Group |
| ShareRequest / Share / ShareScope | Invitation, Friend, Follow, Permission, Grant |
| Requester / Sharer | Viewer·Subscriber / Owner·Publisher(공유자 뜻으로) |
| Completion | Done, Check |

**이름 규칙 표**(CODE-03)

| 대상 | 규칙 | 예 |
|---|---|---|
| Go 패키지 | 소문자 한 단어, 밑줄 없음. 컨텍스트·계층 이름은 7.2절 트리와 같게 | `member`, `localtime`, `httpx` |
| Go 파일 | snake_case. 애그리거트·유스케이스 단위(`share_request.go`, `approve_share_request.go`). 시험은 `_test.go`, DB 통합 시험은 `_integration_test.go` | |
| Go 타입 | 모델명 PascalCase. 포트는 역할 이름(`CategoryRepository`, `MemberDirectory`, `ShareScopeProvider`). 오류 타입은 `...Error`, 센티넬은 `Err...` | `ShareRequest`, `ErrShareRequestExpired` |
| Go 유스케이스 메서드 | UC 동사 + 모델명 | `RegisterSchedule`(UC-08), `ApproveShareRequest`(UC-16) |
| Go 핸들러 | 엔드포인트 ID를 주석에 적는다 | `// EP-65` |
| TS 파일 | kebab-case. 컴포넌트 파일도 kebab-case, 컴포넌트 이름은 PascalCase | `schedule-form.tsx` → `ScheduleForm` |
| TS 훅·스키마·쿼리 키 | 훅 `useXxx`, Zod 스키마 `xxxSchema`, 쿼리 키는 기능별 키 팩토리(`scheduleKeys.list(filter)`) | `useApproveShareRequest` |
| TS 타입 | API 응답 타입은 OpenAPI 생성 타입 이름을 그대로 쓴다(`Member`, `Period`, `ShareRequestStatus`) | |
| 라우트 세그먼트 | kebab-case 영문, 7.3절 표의 값만 | `/verify-email-change` |
| 테이블·컬럼·제약·인덱스 | 데이터 모델 1.4절 | `share_requests`, `uq_shares_active_pair` |
| 마이그레이션 파일 | 5자리 순번 + 컨텍스트 + 내용(OPS-08) | `00004_schedule_add_xxx.sql` |
| 쿼리 파일·sqlc 쿼리 | `db/queries/<컨텍스트>.sql`, 쿼리 이름 PascalCase 동사 시작 | `-- name: LockShareRequestForUpdate :one` |
| API 경로·필드·열거 값 | API 설계 2.1절(경로 소문자 복수 하이픈, 필드 camelCase, 열거 값 대문자) | `/share-requests`, `startDate`, `IN_PROGRESS` |
| 오류 코드 | API 설계 2.10절·7장의 UPPER_SNAKE_CASE. 새 코드는 API 설계 문서에 먼저 추가 | `SHARE_REQUEST_EXPIRED` |
| Go 모듈 경로 | `tcalendar/backend`([결정] Q-248) | `tcalendar/backend/internal/member/app` |
| 환경 변수 | `TC_` 접두사 + UPPER_SNAKE_CASE([결정] Q-248) | `TC_DATABASE_URL` |
| GitHub Actions 워크플로 | `.github/workflows/` 아래 kebab-case, 실행 시점을 이름에 둔다(5.3절) | `pr.yml`, `main-nightly.yml` |
| 시험 이름 | 근거 ID로 시작(TEST-02) | `t.Run("AC-62 기한 시각에 승인하면 만료", ...)` |

---

## 5. 테스트·품질 원칙

### 5.1 테스트 피라미드

| 층 | 대상과 종류 | 도구 | 위치 | 비중 |
|---|---|---|---|---|
| 단위(백엔드) | `domain`의 규칙·값 객체·`localtime`·회차 계산(표 기반), `app` 서비스(포트를 가짜 구현으로) | Go `testing` | 대상 옆 `_test.go` | 가장 많음 |
| 단위(프론트) | Zod 스키마, `shared/lib`(코드 포인트 길이, 날짜 표시), 오류 코드 → 문구 매핑, API 클라이언트의 갱신·재시도 | Vitest, Testing Library([결정] Q-243) | 대상 옆 `*.test.ts(x)` | 많음 |
| DB 통합 | 저장소(sqlc 쿼리), 제약 → 오류 매핑, 잠금·조건부 갱신, 이벤트 연쇄 트랜잭션, River 작업 등록, 마이그레이션 | Go `testing` + 실제 PostgreSQL 18 | `adapter/postgres`, `app` 옆 `_integration_test.go`(빌드 태그 `integration`) | 중간 |
| 계약(API) | 엔드포인트별 상태 코드·본문·헤더가 OpenAPI와 일치 | `net/http/httptest` + OpenAPI 검증(kin-openapi, [결정] Q-244) | `adapter/http` 옆 시험 | 엔드포인트마다 |
| E2E·접근성 | SC-01~SC-03 핵심 여정, 브라우저별 동작, SCR별 axe 점검 | Playwright, axe-core | `frontend/tests/e2e` | 적음 |
| 비기능 측정 | NFR-10·NFR-12 지연, NFR-14 동시 요청, NFR-29 응답 시간 차, NFR-11 LCP | 통합 시험 + Lighthouse | 8.4절 참조 | 정기 실행 |

(DB 통합 시험의 위치 열에서 `internal/consistency`의 점검 쿼리 시험도 `_integration_test.go`로 둔다: 결함 행을 넣으면 C1, C2, C3, C5가 그 ID를 찾는지 확인한다.)

| ID | 원칙 | 근거 | 강제 수단 |
|---|---|---|---|
| TEST-01 | 규칙은 그 규칙을 판정하는 가장 낮은 층에서 시험한다. 같은 규칙을 E2E에서 다시 경우별로 시험하지 않는다. E2E는 화면 연결, 브라우저 차이, 접근성만 맡는다 | 피라미드, 실행 시간 | 리뷰 |
| TEST-02 | **AC 연결.** 모든 MVP AC는 하나 이상의 시험을 가진다. 시험 이름(Go 하위 시험 이름, Playwright 시험 제목)은 `AC-xx`로 시작하고, AC가 없는 규칙 시험은 `BR-xx`·`Q-xx`로 시작한다. Playwright는 `@AC-xx`, `@M1`~`@M4` 태그를 붙인다. 마일스톤(M1~M4) 완료 기준은 그 마일스톤 AC가 모두 시험에 연결되고 통과하는 것이다 | PRD 6장·9.1절, PR-08, [결정] Q-240 | `scripts/`의 AC 추적 점검(PRD의 AC 목록과 시험 이름의 ID 비교, 빠진 AC 보고. M 단위로 실패 처리) |
| TEST-03 | **시계 주입과 시간대·DST.** 시험은 고정 시계를 주입한다. `localtime`과 회차 계산은 표 기반 시험으로 AC-20, AC-22, AC-23, AC-79, AC-80, AC-87, AC-88과 Q-111, Q-138, Q-141 사례를 고정한다. 백엔드 시험은 실행 환경 시간대에 의존하지 않음을 보이려고 CI에서 `TZ=UTC`와 `TZ=America/New_York` 두 번 실행한다. 기한 경계(AC-62, AC-69)는 기한 직전·정각·직후 세 시각으로 시험한다. E2E는 브라우저 시간대(`timezoneId`)를 회원 시간대와 다르게 두는 경우를 포함하고(AC-36) Playwright 시계 제어로 현재 시각을 고정한다 | ADR-06, 아키텍처 7.3절, Q-185 | CI 시험 행렬, TEST-02 점검 |
| TEST-04 | **DB 통합 시험.** 가짜 DB를 쓰지 않고 PostgreSQL 18에 goose와 River 마이그레이션을 적용한 DB로 한다. 시험마다 트랜잭션을 되돌리거나 별도 스키마를 쓴다. 데이터 모델 4장의 모든 `uq_`·`ck_`·`fk_` 제약은 위반 시 의도한 도메인 오류로 바뀌는지 시험한다. NFR-14는 같은 규칙에 동시 요청 100건을 보내 위반 0건, 5xx 0건을 확인한다. 마이그레이션은 빈 DB에 Up, 전체 Down, 다시 Up이 되는지 시험한다 | NFR-14, ADR-09, 데이터 모델 4장·10.1절, [결정] Q-247 | CI 통합 시험 단계 |
| TEST-05 | **계약 시험.** `contract/openapi/openapi.yaml`이 API 설계 문서의 기계용 사본이다. 백엔드는 엔드포인트(EP-01~EP-72)마다 정상·대표 오류 응답을 OpenAPI로 검증한다. 프론트엔드 API 타입은 이 파일에서 생성하고 손으로 쓰지 않는다. OpenAPI의 오류 코드 열거는 API 설계 7장과 같아야 한다. 화면·서버 길이 판정(NFR-43)은 `contract/test-vectors`의 JSON을 Go와 Vitest가 함께 읽어 검증한다 | API 설계 9.4절, 아키텍처 6.3절, NFR-43, [결정] Q-237 | CI 계약 시험, 생성물 최신성 점검(생성 후 차이 없음) |
| TEST-06 | **E2E·접근성.** E2E는 로컬 구성과 같은 전체 스택(Caddy 같은 출처, Go, PostgreSQL, Mailpit)에서 돌리고 메일 링크는 Mailpit API로 얻는다. 브라우저는 Chromium, Firefox, WebKit과 320px 폭 모바일 에뮬레이션이다. 모든 SCR은 기본 상태와 오류 상태에서 axe 위반 0건이어야 한다. 키보드만으로 하는 흐름(NFR-31)을 핵심 여정마다 하나 둔다. Playwright 엔진이 대신하지 못하는 실기기 Safari(iOS)·Chrome(Android)·Edge는 릴리스 전 수동 점검으로 보완한다 | NFR-01~NFR-03, NFR-30, NFR-31, 아키텍처 4.3절·8장, [결정] Q-250, Q-252 | CI E2E 단계 |
| TEST-07 | **품질 기준.** 린트 위반 0, 타입 오류 0, 형식 차이 0, 건너뛴 시험은 근거 ID 주석이 있을 때만 허용. 커버리지(문장 기준)는 Task나 PR이 만들거나 바꾼 코드 기준 90% 이상이다. 생성 코드(sqlc, OpenAPI 타입)와 실행 로직이 없는 조립 코드는 집계에서 뺀다. `schedule/domain/localtime`은 95% 이상을 유지한다([결정] Q-245, Q-273). 커버리지는 하한 점검이지 목표가 아니다 | PR-08 | CI 품질 관문 |
| TEST-08 | **코드 리뷰와 PR.** PR은 한 가지 목적이며 생성 코드를 뺀 변경 400줄 이하를 권장한다. PR 설명에 근거 ID(BR, UC, AC, EP, Q)와 바꾼 문서를 적는다. 승인 1명 이상과 PR 필수 검사(5.3절) 통과 후 병합한다([결정] Q-251). 리뷰 점검 항목: 컨텍스트·계층 위치(7장), 권한 검사가 `app`에 있는지(NFR-26), 트랜잭션 경계와 잠금 순서(Q-186), 존재 비노출 묶음(API 설계 2.11절), 로그에 금지 값이 없는지(OPS-06), 새 의존성의 문서 동반(DEP-11), 동작 변경의 문서 선행(PR-08), `internal/consistency` 변경이 Q-254 조건을 지키는지 | PR-08, DEP-11 | GitHub 브랜치 보호 규칙(`main`: PR 필수, 승인 1명, 필수 검사 통과, 최신 기준 브랜치와 병합, 강제 푸시·삭제 금지, [결정] Q-253), PR 템플릿(`.github/pull_request_template.md`) |
| TEST-09 | **CI 단계**는 5.2절, 실행 구성은 5.3절(GitHub Actions)을 따른다. PR마다 1~7단계, `main` 병합 뒤와 매일 8~9단계를 돌린다. 1~7단계 실패는 병합을, 8~9단계 실패는 배포를 막는다 | 아키텍처 7.11절, 10.6절, [결정] Q-253 | `.github/workflows/`의 워크플로, 브랜치 보호 규칙의 필수 검사 |

### 5.2 CI 단계

| # | 단계 | 내용 | 실행 |
|---|---|---|---|
| 1 | 준비 | `go mod verify`, `npm ci`, 잠금 파일 일치 확인 | PR |
| 2 | 정적 점검 | golangci-lint(depguard, forbidigo, sloglint 등), ESLint, `tsc --noEmit`, Prettier 점검, 금지 파일 점검(`route.ts`, 미들웨어 파일, `[` 동적 세그먼트) | PR |
| 3 | 생성물 최신성 | `sqlc generate`, OpenAPI 타입 생성 후 작업 트리 차이 없음 | PR |
| 4 | 단위 시험 | `go test`(`TZ` 두 가지), Vitest, 커버리지 하한 | PR |
| 5 | 통합·계약 시험 | 러너에 설치한 PostgreSQL 18 + 마이그레이션 적용, `go test -tags integration`(제약 매핑, 동시성 NFR-14, 마이그레이션 Up/Down), OpenAPI 계약 시험 | PR |
| 6 | 빌드 | 릴리스 묶음 빌드(`deploy/build-release.sh`: Go 바이너리 linux/amd64 + `next build` 정적 내보내기 + 배포 구성) | PR |
| 7 | E2E·접근성(축소) | Chromium 데스크톱 + 320px 모바일, 핵심 여정 SC-01~SC-03과 바뀐 기능의 `@M` 태그, axe | PR |
| 8 | E2E 전체 | Chromium, Firefox, WebKit 전체 E2E와 axe, AC 추적 점검(TEST-02) | 병합 뒤, 매일 |
| 9 | 비기능·보안 | Lighthouse 모바일 LCP(NFR-11), NFR-29 응답 시간 차, NFR-10 지연(기준 데이터량 합성 데이터), `govulncheck`, `npm audit`(OPS-05) | 매일, 배포 전 |

### 5.3 GitHub Actions 워크플로 구성 [결정] Q-253

저장소는 GitHub, CI는 GitHub Actions다. 5.2절 단계를 아래 두 워크플로로 실행한다. 배포 워크플로는 호스팅 사업자가 정해진 뒤(아키텍처 10.5절 #1) 같은 디렉터리에 추가한다.

| 파일 | 트리거 | 단계 | 비고 |
|---|---|---|---|
| `.github/workflows/pr.yml` | `pull_request`(대상 `main`) | 1~7 | 결과가 브랜치 보호 규칙의 필수 검사가 된다 |
| `.github/workflows/main-nightly.yml` | `push`(`main`, 병합 뒤), `schedule`(매일 1회, UTC 18:00 = KST 03:00), `workflow_dispatch`(배포 전 수동 실행) | 8~9 | 실패하면 그 커밋은 배포하지 않는다. 매일 실행은 마지막 `main` 커밋 기준 |

**`pr.yml` 작업(job)과 5.2절 단계 대응**

| 작업 | 단계 | 내용 | 의존 |
|---|---|---|---|
| `backend-static` | 1, 2, 3 | `go mod verify`, `go mod tidy` 후 차이 없음, golangci-lint(고정 버전), 테이블 소유·`consistency.sql` SELECT 전용 점검(`scripts/`), 배포된 마이그레이션 파일 변경 감지(OPS-08), `sqlc generate` 후 차이 없음 | - |
| `frontend-static` | 1, 2, 3 | `npm ci`, ESLint, `tsc --noEmit`, Prettier 점검, 금지 파일 점검(`scripts/`), OpenAPI 타입 생성 후 차이 없음 | - |
| `backend-unit` | 4 | 행렬 `TZ: [UTC, America/New_York]`, `go test` + 커버리지 하한(Q-245) | `backend-static` |
| `frontend-unit` | 4 | Vitest + 커버리지 하한 | `frontend-static` |
| `backend-integration` | 5 | 러너에 설치한 PostgreSQL 18(아래 표)에 goose·River 마이그레이션 적용, `go test -tags integration`(제약 매핑, NFR-14 동시성, 마이그레이션 Up/Down/Up, 정합성 점검 쿼리), OpenAPI 계약 시험 | `backend-static` |
| `build` | 6 | `deploy/build-release.sh`로 릴리스 묶음(`tcalendar-<커밋>-linux-amd64.tar.gz`: Go 바이너리, `out/` 정적 내보내기, `deploy/caddy`·`deploy/linux`)을 만들고 작업 산출물로 넘긴다. 배포에도 같은 묶음을 쓴다(OPS-09) | 4·5단계 작업 |
| `e2e-smoke` | 7 | `build`의 릴리스 묶음을 풀어 러너에서 직접 띄운다: PostgreSQL 18, Mailpit, `tcalendar migrate`·`serve`(백그라운드), 운영 Caddyfile과 같은 조각을 쓰는 Caddy(`tls internal`, 정적 자산 `web/`). Playwright(Chromium 데스크톱, 320px 모바일) 핵심 여정·바뀐 기능 `@M` 태그·axe | `build` |

**`main-nightly.yml` 작업**: `e2e-full`(8단계, 행렬 `browser: [chromium, firefox, webkit]`, axe), `ac-trace`(8단계, TEST-02 AC 추적 점검), `nonfunctional`(9단계, 기준 데이터량 합성 데이터로 NFR-10·NFR-29 측정, Lighthouse 모바일 LCP), `security`(9단계, `govulncheck`, `npm audit --omit=dev`).

| 항목 | 구성 |
|---|---|
| 실행 환경 | `runs-on: ubuntu-24.04`(버전 고정, `ubuntu-latest` 금지). 작업마다 `timeout-minutes`를 둔다 |
| PostgreSQL 18(컨테이너 없음, [결정] Q-309) | 작업 첫 단계에서 PostgreSQL 공식 APT 저장소(`apt.postgresql.org`)로 `postgresql-18`을 설치해 시작하고(부 버전 고정, DEP-12), `postgres` 사용자 비밀번호를 시험 전용 값(비밀 아님)으로 정한 뒤 `pg_isready`로 준비를 기다린다. 서버 시간대는 UTC로 둔다. 연결 문자열은 `TC_TEST_DATABASE_URL`(통합 시험)·`TC_DATABASE_URL`(E2E)로 넘긴다. 시험마다 트랜잭션 되돌림 또는 별도 DB(TEST-04) |
| Caddy·Mailpit(E2E 작업) | 공식 배포판 저장소·릴리스 바이너리를 버전 고정으로 설치한다(DEP-12). Mailpit은 백그라운드 프로세스로 띄우고 메일 링크는 Mailpit API로 얻는다(Q-250) |
| 캐시 | Go: `actions/setup-go`의 모듈·빌드 캐시(키: `backend/go.sum`) · npm: `actions/setup-node`의 npm 캐시(키: `frontend/package-lock.json`, `node_modules`는 캐시하지 않고 `npm ci`) · golangci-lint: 공식 액션의 분석 캐시 · Playwright 브라우저: `~/.cache/ms-playwright`(키: Playwright 버전) · APT 패키지: 캐시하지 않고 설치(설치 시간이 짧다) |
| 도구 버전 | Go는 `go.mod`의 `toolchain`, Node.js는 버전 파일(`.nvmrc`)에서 읽는다. 외부 액션은 커밋 SHA로 고정하고 갱신은 PR로 한다(DEP-12) |
| 권한·보안 | 워크플로 기본 `permissions: contents: read`, 필요한 작업만 넓힌다. PR 워크플로는 비밀 값을 쓰지 않는다(포크 PR 포함). `pull_request_target`은 쓰지 않는다 |
| 동시 실행 | `concurrency`(그룹: 워크플로 + PR 번호, `cancel-in-progress: true`)로 같은 PR의 이전 실행을 취소한다. `main-nightly`는 취소하지 않는다 |
| 산출물 | 커버리지 보고, Playwright 보고서·추적 파일(실패 시), Lighthouse 결과를 작업 산출물로 올린다(보존 14일) |

**브랜치 보호 규칙(`main`)**: PR을 통해서만 병합, 승인 1명 이상(Q-251), 필수 검사 = `pr.yml`의 `backend-static`, `frontend-static`, `backend-unit (UTC)`, `backend-unit (America/New_York)`, `frontend-unit`, `backend-integration`, `build`, `e2e-smoke`, 병합 전 최신 `main` 반영 필수, 강제 푸시·브랜치 삭제 금지, 관리자에게도 적용. 작업 이름을 바꾸면 필수 검사 목록도 같은 PR에서 고친다.

---

## 6. 설정·보안·운영 원칙

| ID | 원칙 | 근거 | 강제 수단 |
|---|---|---|---|
| OPS-01 | **설정과 비밀 분리.** 설정은 환경 변수로만 받고 `platform/config`가 시작 시 한 번 읽어 형식·필수 여부를 검증한다. 빠지거나 틀리면 기동하지 않는다. 다른 패키지는 환경 변수를 직접 읽지 않는다. 비밀(DB 비밀번호, JWT 서명 키 현재·이전, SMTP 자격 증명)은 실행 환경의 비밀 저장소에서 주입하고 저장소·이미지·로그에 두지 않는다. 저장소에는 값 없는 `.env.example`만 둔다 | 아키텍처 7.10절 | `forbidigo`(`os.Getenv`를 `platform/config` 밖에서 금지), 설정 검증 단위 시험, 비밀 탐지 점검(리뷰·`.gitignore`) |
| OPS-02 | **환경별 설정.** 환경은 로컬, 스테이징, 운영 세 가지다(아키텍처 4.3절). 같은 릴리스 묶음을 모든 환경(스테이징, 운영)에 쓰고 차이는 설정 값으로만 둔다(코드 안 환경 분기 금지). 컨테이너는 쓰지 않는다(아키텍처 [결정] Q-307, Q-308). 로컬은 호스트에 설치한 PostgreSQL 18·Caddy·Mailpit과 실행 스크립트 `deploy/local/dev.ps1`로 띄운다. 로컬도 Caddy가 Next.js 개발 서버(`/`)와 Go(`/api`) 앞에서 같은 출처를 제공한다(아키텍처 4.3절, [결정] Q-252). Next.js `rewrites`·`redirects`·`headers` 설정은 쓰지 않는다(`output: 'export'`에서 지원되지 않아 개발에서만 동작하는 경로가 생긴다). 로컬 Caddyfile(`deploy/caddy/Caddyfile.local`)은 운영 Caddyfile과 보안 헤더·CSP·`/api` 경로 규칙 조각을 공유하고, 차이는 TLS(로컬 내부 인증서 또는 HTTP)와 상위 대상(개발 서버, 정적 파일)만 둔다. 스테이징 메일은 샌드박스 또는 허용 수신자 제한이다. 웹 앱 빌드에는 공개 값만 넣는다 | 아키텍처 4.3절, 6.1절, 7.10절, ADR-02, Q-252 | 리뷰, `forbidigo`(환경 이름 문자열 비교 금지는 리뷰), ESLint·리뷰(`next.config.ts`에 `rewrites`·`redirects`·`headers` 없음) |
| OPS-03 | **비밀번호·토큰·링크 처리.** 비밀번호는 argon2id(ADR-11 파라미터, 동시 해시 제한)로만 해시한다. Refresh Token과 링크 값은 SHA-256 해시만 저장하고 비교는 상수 시간으로 한다. 링크 값은 워커가 발송 직전에 만들고 작업 인자·DB·로그에 평문을 두지 않는다. 링크 값은 URL 프래그먼트로만 오가며 화면은 읽은 뒤 주소에서 지우고 메모리에만 둔다(Q-207, Q-222). 쿠키 속성(`__Secure-tc_rt`, Q-203)은 `platform/auth`의 한 함수에서만 만든다. 토큰을 브라우저 저장소(localStorage, sessionStorage, IndexedDB)에 두지 않는다 | NFR-21, NFR-23, NFR-24, NFR-28, ADR-07, ADR-10, ADR-11 | ESLint `no-restricted-globals`(`localStorage`, `sessionStorage`, `indexedDB`), 통합 시험(DB에 평문 링크 0건, 로그 캡처에 토큰 0건), 리뷰 |
| OPS-04 | **입력 검증과 존재 비노출.** 검증 순서는 형식(422) → 권한·존재(404) → 대상 규칙(422) → 상태 충돌(409)이다(API 설계 2.10절). 형식 검증은 `adapter/http`의 요청 바인딩, 규칙 검증은 `domain`이 한다. 회원 요청 제한은 본문 검증 전에 판정한다(Q-224). 존재 비노출 묶음(API 설계 2.11절)은 같은 응답 함수와 같은 DB 작업 수를 거치고, 응답 시간 차를 시험으로 측정한다(NFR-29) | NFR-22, NFR-26, NFR-29, Q-94, 아키텍처 7.6·7.8절 | 계약 시험(묶음 안 응답 동일), 비기능 측정(5.2절 9단계) |
| OPS-05 | **의존성 취약점 점검.** Go는 `govulncheck`, 프론트엔드는 `npm audit --omit=dev`로 매일과 배포 전에 점검한다. 호출 경로가 있는 높음 이상 취약점은 배포를 막는다. Next.js 보안 릴리스처럼 아키텍처 8장에 "반영 필요"로 적힌 패치는 구현 시작 때 맞춘다 | 아키텍처 8장, 10.6절, [결정] Q-244 | CI 9단계(`main-nightly.yml`의 `security` 작업) |
| OPS-06 | **로깅·개인정보 마스킹.** 로그 키는 허용 목록 방식이다: 요청 ID, 경로 템플릿, 메서드, 상태 코드, 지연 시간, 회원 ID(있으면), 오류 코드, 작업 종류·ID·시도 횟수. 요청·응답 본문, 쿠키, Authorization 헤더, 링크 값, 이메일 주소, 비밀번호, 로그인 식별자(이메일을 잘못 넣는 경우가 있음), 표시 이름, 일정 제목·메모, 요청 메시지는 기록하지 않는다. 작업 인자에는 레코드 ID와 받는 주소만 두고 완료 후 24시간에 지운다. 로그 보존은 30일이다. 백엔드 개발 환경은 콘솔, 운영 환경은 파일 시스템(`TC_LOG_DIR`)에 날짜 단위로 롤링하며 보존 기간이 지난 파일을 지운다. 프론트엔드는 `shared/lib` 로거 한 곳만 거치고(`console.*` 직접 호출 금지), 운영 빌드에서는 로깅하지 않는다 | NFR-21, NFR-27, NFR-28, 아키텍처 7.11절, Q-135, Q-272 | 로그 키 허용 목록 단위 시험, `sloglint`, 통합 시험(로그 캡처 점검) |
| OPS-07 | **관측(지표·추적).** 지표는 Prometheus 형식으로 아키텍처 7.11절 목록(경로별 지연 히스토그램, 오류율, DB 풀 사용률, 작업 큐 지연, 메일 발송 성공·실패)을 내고 경보 3종(메일 최종 실패, 작업 지연 10분 초과, 5xx 1% 초과)을 건다. 추적은 단일 프로세스이므로 분산 추적을 두지 않고, 요청 ID(`X-Request-Id`)를 로그·오류 응답·작업 로그에 이어 붙이는 것으로 한다. 지표, 생존·준비 확인 엔드포인트는 `/api` 밖 내부 포트로 두고 프록시가 외부에 공개하지 않는다 | 아키텍처 7.11절, API 설계 1.3·9.4절, PR-04 | 통합 시험(지표 이름 존재), Caddy 설정 리뷰 |
| OPS-08 | **마이그레이션.** goose SQL 파일을 `backend/db/migrations`에 5자리 순번으로 둔다. 초기 3개는 데이터 모델 10.1절(`00001_member.sql`, `00002_schedule.sql`, `00003_sharing.sql`)이고 이후는 `{순번}_{컨텍스트}_{내용}.sql`이다. 배포된 파일은 고치지 않고 새 파일로 고친다. 변경은 하위 호환으로만 한다(추가 → 애플리케이션 전환 → 다음 배포에서 제거). 큰 테이블 인덱스는 `NO TRANSACTION`과 `CREATE INDEX CONCURRENTLY`, 제약 추가는 `NOT VALID` 후 `VALIDATE`로 한다. 운영에서 Down을 실행하지 않는다. 확장(extension)을 쓰지 않는다. 적용은 바이너리의 `migrate` 모드가 goose 다음 River 마이그레이션 순으로 한다 | 데이터 모델 10.1절, 아키텍처 4.1·4.3절, [결정] Q-242 | 통합 시험(Up/Down/Up), 리뷰(배포된 파일 수정 금지는 CI에서 기본 브랜치 대비 기존 파일 변경 감지) |
| OPS-09 | **배포·롤백.** 배포 단위는 릴리스 묶음 하나(Go 바이너리 + 정적 자산 + `deploy/caddy`·`deploy/linux`, `deploy/build-release.sh`)이고 모든 환경에 같은 묶음을 쓴다. 서버에서는 `deploy/linux/deploy.sh`가 순서를 지킨다: 마이그레이션(systemd `tcalendar-migrate`) → Go 애플리케이션 순차 교체(`tcalendar@8081` → `tcalendar@8082`, 응답 확인) → 프록시(Caddy 설정 다시 읽기, 정적 자산 링크 교체). 새 백엔드는 직전 웹 앱 빌드의 요청을 받아야 한다(Q-201). 롤백은 직전 릴리스 디렉터리로 링크를 되돌리고 Go를 다시 시작하는 것이며(`deploy.sh --rollback`) 스키마는 되돌리지 않는다(하위 호환 마이그레이션이 이를 가능하게 한다). JWT 서명 키는 현재·이전 두 개로 무중단 교체한다. tzdata 갱신은 Go 패치 갱신과 재배포로 한다 | 아키텍처 4.3·7.3·7.10절, Q-307, Q-201 | 배포 스크립트 순서(`deploy/linux/deploy.sh`), 계약 시험(직전 버전 OpenAPI 대비 깨는 변경 감지는 구현 단계) |

---

## 7. 저장소와 디렉터리 구조

### 7.1 저장소 구성 [결정] Q-235

하나의 저장소(모노레포)에 백엔드, 프론트엔드, 계약, 배포 설정, 문서를 둔다. 웹 앱과 API를 같은 출처로 함께 배포하고(ADR-02), 계약(OpenAPI)과 공통 시험 벡터를 두 스택이 함께 읽으며, 문서와 코드를 같은 PR에서 고쳐야 하기 때문이다(PR-08). 백엔드와 프론트엔드는 각자의 빌드 도구(Go 모듈, npm)를 쓰고 저장소 전체를 묶는 빌드 도구를 두지 않는다(PR-04). 저장소는 GitHub에 두고 CI는 GitHub Actions로 한다([결정] Q-253).

```text
tcalendar/
├─ AGENTS.md                 # 에이전트·사람 공통 작업 규칙
├─ .github/
│  ├─ workflows/
│  │  ├─ pr.yml              # PR마다 CI 1~7단계(5.3절)
│  │  └─ main-nightly.yml    # main 병합 뒤·매일·수동 CI 8~9단계
│  ├─ dependabot.yml           # Go 모듈, npm, GitHub Actions 주간 갱신 PR(Q-258)
│  └─ pull_request_template.md  # 근거 ID, 바꾼 문서, 리뷰 점검 항목(TEST-08)
├─ docs/                     # 설계 문서(원본)
├─ prompts/                  # 문서 생성 프롬프트
├─ backend/                  # Go 애플리케이션(7.2절)
├─ frontend/                 # Next.js 정적 웹 앱(7.3절)
├─ contract/
│  ├─ openapi/openapi.yaml   # API 설계 문서의 기계용 사본(OpenAPI 3.1)
│  └─ test-vectors/          # 화면·서버 공통 시험 벡터 JSON(코드 포인트 길이 등)
├─ deploy/                  # 실행 구성(컨테이너 없음, Q-307·Q-308)
│  ├─ .env.example           # 로컬 개발 설정 예시(dev.ps1이 읽는 TC_DEV_*)
│  ├─ build-release.sh       # 릴리스 묶음 빌드: Go 바이너리 + 정적 자산(out/) + 배포 구성
│  ├─ caddy/
│  │  ├─ Caddyfile           # 운영·스테이징: TLS, 정적 자산(/srv/tcalendar/web), /api → Go 2개
│  │  ├─ Caddyfile.local     # 로컬: / → Next.js 개발 서버, /api → Go (Q-252)
│  │  └─ snippets/           # 두 Caddyfile이 import하는 공통 조각: 보안 헤더, CSP, HSTS, /api 전달 규칙
│  ├─ linux/                 # 운영 서버(systemd): tcalendar@.service, tcalendar-migrate.service,
│  │                         # 환경 파일 예시, install.sh(최초 준비), deploy.sh(배포·롤백)
│  ├─ local/dev.ps1          # 로컬 개발 실행 스크립트(PowerShell 7): DB 준비, Go·Next.js·Caddy·Mailpit 시작·종료
│  └─ README.md              # 운영 서버 설치·배포·롤백 안내
└─ scripts/                  # CI 보조 점검(AC 추적, 금지 파일, 테이블 소유·consistency.sql SELECT 전용, 생성물 최신성)
```

| 디렉터리 | 역할 | 둘 수 있는 것 | 둘 수 없는 것 |
|---|---|---|---|
| `docs/`, `prompts/` | 설계 원본과 생성 프롬프트 | AGENTS.md 문서 규칙을 따르는 문서 | 코드, 생성물, 회의록 |
| `backend/` | Go 애플리케이션 하나(API + 워커 + migrate 모드) | 7.2절 구조 | 프론트엔드 자산, 배포 비밀 |
| `frontend/` | 정적 내보내기 웹 앱 | 7.3절 구조 | 서버 실행 코드(DEP-10), 비밀 값 |
| `contract/` | 두 스택이 함께 읽는 계약과 시험 데이터 | OpenAPI, 시험 벡터 JSON | 스택 전용 코드, 생성 코드 |
| `deploy/` | 실행 구성 | Caddy 설정(운영·로컬, 공통 조각), systemd 유닛과 설치·배포 스크립트, 릴리스 빌드 스크립트, 로컬 실행 스크립트, 설정 예시 파일 | 컨테이너 정의(Dockerfile, Compose), 비밀 값, 환경별 비밀이 담긴 파일, 로컬에서만 쓰는 보안 헤더·CSP 변형(공통 조각을 고친다) |
| `scripts/` | 저장소 단위 점검 스크립트 | CI가 부르는 작은 점검 | 애플리케이션 로직, 운영 데이터 변경 |
| `.github/` | CI 워크플로, PR 템플릿, Dependabot 설정 | 5.3절 워크플로, PR 템플릿, `dependabot.yml` | 비밀 값, 점검 로직 본문(`scripts/`에 두고 호출만), 배포 비밀이 필요한 단계의 PR 워크플로 배치 |

### 7.2 백엔드(Go) 디렉터리 구조

아키텍처 5.6절 예시를 그대로 따르고, 예시에서 생략된 하위 디렉터리를 아래처럼 정한다([결정] Q-236).

```text
backend/
├─ go.mod                    # go 1.27, toolchain, tool 지시어(sqlc, goose)
├─ .golangci.yml             # depguard·forbidigo·sloglint 규칙(DEP, CODE)
├─ sqlc.yaml                 # sql 블록 4개: 컨텍스트별 3개 + consistency 1개(queries, out 분리)
├─ cmd/tcalendar/
│  ├─ main.go                # 실행 모드 serve(HTTP + 워커) | migrate, time/tzdata 내장
│  └─ wire.go                # 조립 루트: 포트 구현 연결, 이벤트 구독 순서, 제약 매핑 등록, 라우트·작업 등록
├─ internal/
│  ├─ member/
│  │  ├─ domain/             # Member, LoginId, Email, 링크 규칙, 도메인 이벤트, 도메인 오류
│  │  ├─ app/                # UC-01~UC-04, UC-21~UC-24 서비스, 포트(저장소, 시계, 트랜잭션, 이벤트, 작업, 해시)
│  │  ├─ adapter/
│  │  │  ├─ http/            # EP-01~EP-03, EP-10~EP-16, EP-20~EP-25 핸들러와 DTO
│  │  │  ├─ postgres/        # 저장소 구현, 제약 매핑 표
│  │  │  │  └─ sqlc/         # sqlc 생성 코드(손으로 고치지 않음)
│  │  │  └─ jobs/            # River 워커: 메일 발송(링크 값 생성), 미인증 가입 삭제, 링크·토큰·발송 기록 정리
│  │  └─ api/                # 공개 조회 파사드(시간대, 표시 이름, 활성 회원 정확 일치), 이벤트 타입
│  ├─ schedule/
│  │  ├─ domain/             # Category, Schedule, RecurrenceRule, Occurrence, ProgressStatus
│  │  │  └─ localtime/       # 현지 시각 ↔ 절대 시각, BR-61·Q-111 해석
│  │  ├─ app/                # UC-05~UC-13 서비스, 포트(공유 범위 등)
│  │  ├─ adapter/
│  │  │  ├─ http/            # EP-30~EP-34, EP-40~EP-49, EP-50~EP-51
│  │  │  ├─ postgres/        # (+ sqlc/)
│  │  │  └─ member/          # member/api를 호출해 schedule 포트 구현(DEP-03 순방향)
│  │  └─ api/                # 카테고리 확인·잠금 파사드, 공유 범위 경계 타입, CategoryDeleted 이벤트 타입
│  ├─ sharing/
│  │  ├─ domain/             # ShareRequest, Share, ShareScope
│  │  ├─ app/                # UC-14~UC-20 서비스
│  │  ├─ adapter/
│  │  │  ├─ http/            # EP-60~EP-67, EP-70~EP-72
│  │  │  ├─ postgres/        # (+ sqlc/)
│  │  │  ├─ jobs/            # 기한 지난 공유 요청 만료 주기 작업
│  │  │  ├─ member/          # member/api를 호출해 sharing 포트 구현
│  │  │  └─ schedule/        # schedule/api 호출 + schedule의 공유 범위 포트 구현(DEP-03 역방향)
│  │  └─ api/                # (다른 컨텍스트에 공개할 것이 생길 때만)
│  ├─ platform/
│  │  ├─ db/                 # pgx 풀(TimeZone=UTC), 트랜잭션 관리자, 제약 매핑 등록·변환, 40001·40P01 1회 재시도
│  │  ├─ events/             # 프로세스 내 동기 이벤트 디스패처
│  │  ├─ jobs/               # River 클라이언트, 주기 작업 등록, 작업 지표
│  │  ├─ mail/               # SMTP 발송(go-mail), 메일 템플릿 렌더링
│  │  ├─ auth/               # JWT 서명·검증(키 ID), 인증 미들웨어, Refresh Token 쿠키, argon2id 해시(동시 해시 제한)
│  │  ├─ httpx/              # Problem Details, 요청 ID, 접근 로그, CSRF, IP·회원 요청 제한, 보안 미들웨어, HTTP 지표
│  │  ├─ clock/              # 시계 구현(실제, 고정)
│  │  ├─ config/             # 환경 변수 읽기와 검증
│  │  └─ logging/            # slog 구성: 개발 콘솔, 운영 파일 날짜 롤링·보존 정리(Q-272)
│  ├─ consistency/           # 정합성 점검 C1·C2·C3·C5(데이터 모델 4.6절) 읽기 전용 주기 작업. DEP-04 예외(Q-254)
│  │  └─ sqlc/               # consistency.sql 생성 코드(SELECT만)
│  └─ testkit/               # 시험 전용: DB 준비·정리, 고정 시계, 시험 벡터 로더, 메일 가짜
└─ db/
   ├─ embed.go               # 마이그레이션 파일 embed(migrate 모드가 사용)
   ├─ migrations/            # 00001_member.sql, 00002_schedule.sql, 00003_sharing.sql, 이후 순번
   └─ queries/               # member.sql, schedule.sql, sharing.sql, consistency.sql(여러 컨텍스트 테이블 SELECT 전용)
```

| 디렉터리 | 역할 | 둘 수 있는 것 | 둘 수 없는 것 |
|---|---|---|---|
| `cmd/tcalendar` | 실행 진입점, 조립 루트 | 설정 로드, 객체 생성·연결, 구독 순서, 실행 모드 분기 | 규칙, SQL, 핸들러 본문 |
| `X/domain` | 애그리거트, 값 객체, 규칙, 이벤트·오류 정의 | 순수 Go 코드와 표 기반 시험 | DB·HTTP·시계 호출, 외부 모듈, 다른 컨텍스트 |
| `X/app` | 유스케이스, 권한 검사, 트랜잭션 경계, 포트 선언, 다른 컨텍스트 이벤트 구독 처리 | 서비스, 포트 인터페이스, 가짜 포트를 쓴 시험 | SQL, Gin 타입, `platform` 가져오기 |
| `X/adapter/http` | 요청 바인딩·형식 검증, 응답 변환 | 핸들러, DTO, 라우트 등록 함수, 계약 시험 | 규칙 판정, 권한 판단, 트랜잭션 시작 |
| `X/adapter/postgres` | 저장소 구현, 제약 매핑 표 | 저장소, `sqlc/` 생성 코드, 통합 시험 | 다른 컨텍스트 테이블 접근, 규칙 판정 |
| `X/adapter/jobs` | River 워커와 주기 작업 본문 | 워커, 작업 인자 타입(평문 링크 값 없음) | HTTP 처리, 다른 컨텍스트 저장소 |
| `X/adapter/<컨텍스트>` | 컨텍스트 간 포트 구현(DEP-03) | 상대 `api` 호출 코드, 경계 타입 변환 | 상대의 `domain`·`app`·`adapter` 가져오기 |
| `X/api` | 다른 컨텍스트에 공개하는 것 | 이벤트 타입, 경계 DTO, 자기 `app`을 감싼 얇은 조회 파사드 | 도메인 타입 그대로 노출, `adapter` 가져오기 |
| `platform/*` | 도메인 지식 없는 기술 기반 | 아키텍처 5.1절 목록의 구현 | 컨텍스트 가져오기, BR 판정 |
| `consistency` | 데이터 모델 Q-191 정합성 점검 중 SQL로 하는 C1, C2, C3, C5(읽기 전용, [결정] Q-254) | 점검 쿼리를 부르는 River 주기 작업(매일 1회), 결과 지표, WARN 로그(레코드 ID만), 통합 시험 | 쓰기 SQL과 행 잠금, 자동 수정, 컨텍스트 패키지 가져오기, 도메인 계산(C4는 `schedule/adapter/jobs`), 다른 패키지에서 가져오기(조립 루트 제외) |
| `testkit` | 시험 도우미 | 시험에서만 쓰는 코드 | 운영 코드에서 가져오기 |
| `db/migrations` | goose SQL(OPS-08) | 순번 SQL 파일 | 배포된 파일 수정, 데이터 보정 외 애플리케이션 로직 |
| `db/queries` | sqlc 입력 SQL, 컨텍스트별 파일 1개 + `consistency.sql` | 소유 테이블 쿼리(DEP-04), `consistency.sql`에는 점검용 `SELECT`만 | 다른 컨텍스트 소유 테이블 참조(`consistency.sql` 제외) |

### 7.3 프론트엔드(Next.js) 디렉터리 구조

아키텍처 6.6절 예시를 따르고, 라우트 세그먼트와 생략된 하위 디렉터리를 아래처럼 정한다([결정] Q-236, Q-237, Q-238).

```text
frontend/
├─ package.json              # 정확한 버전, engines: node 24
├─ package-lock.json
├─ .nvmrc                    # Node.js 24(로컬과 GitHub Actions가 함께 읽음)
├─ next.config.ts            # output: 'export', images.unoptimized. rewrites·redirects·headers 없음(OPS-02)
├─ tsconfig.json             # strict, noUncheckedIndexedAccess, 경로 별칭 @/
├─ eslint.config.mjs         # DEP-07~DEP-11, CODE-09, OPS-03 규칙
├─ vitest.config.ts
├─ playwright.config.ts      # chromium, firefox, webkit, 320px 모바일
├─ public/
├─ src/
│  ├─ app/
│  │  ├─ layout.tsx          # 전역 Provider(TanStack Query, 세션 Context)
│  │  ├─ page.tsx            # / → /calendar 또는 /login(클라이언트 이동)
│  │  ├─ (public)/
│  │  │  ├─ login/                # SCR-01
│  │  │  ├─ signup/               # SCR-02
│  │  │  ├─ resend-verification/  # SCR-03
│  │  │  ├─ verify-email/         # SCR-04 가입 인증(#링크 값, Q-207)
│  │  │  ├─ verify-email-change/  # SCR-04 이메일 변경 인증(#링크 값, Q-207)
│  │  │  ├─ forgot-password/      # SCR-05
│  │  │  └─ reset-password/       # SCR-06(#링크 값, Q-207)
│  │  └─ (member)/
│  │     ├─ layout.tsx            # 토큰 없으면 갱신 1회 시도, 실패 시 /login. 공통 틀(탐색, 안내 띠)
│  │     ├─ calendar/             # SCR-07 (+ SCR-09·SCR-10 오버레이, 검색 파라미터)
│  │     ├─ schedules/            # SCR-08 (+ SCR-09·SCR-10 오버레이)
│  │     ├─ categories/           # SCR-11
│  │     ├─ sharing/              # 공유 탭 진입(기본 탭 선택, Q-168)
│  │     │  ├─ received/          # SCR-13
│  │     │  ├─ sent/              # SCR-14
│  │     │  ├─ shares/            # SCR-15
│  │     │  └─ new/               # SCR-12
│  │     └─ account/              # SCR-16
│  │        └─ security/          # SCR-17
│  ├─ features/
│  │  ├─ auth/  member/  category/  schedule/  calendar/  sharing/
│  │  │   ├─ components/     # 기능 컴포넌트
│  │  │   ├─ hooks/          # TanStack Query 훅, 쿼리 키 팩토리
│  │  │   ├─ api/            # 엔드포인트 함수(shared/api 클라이언트 사용)
│  │  │   ├─ schemas/        # Zod 화면 검증 스키마
│  │  │   └─ index.ts        # 공개 진입점(DEP-08)
│  └─ shared/
│     ├─ api/                # fetch 클라이언트, 세션 Context, 토큰 갱신·Web Locks, ApiError 변환
│     │  └─ generated/       # OpenAPI 생성 타입(손으로 고치지 않음)
│     ├─ lib/                # 코드 포인트 길이, 날짜 표시 형식(YYYY-MM-DD, 24시간제), logger(개발 빌드만 콘솔, Q-272)
│     │  └─ date/            # @date-fns/tz 사용 유일 위치(표시 보조)
│     ├─ messages/           # 고정 문구(와이어프레임 6.7절), 오류 코드 → 문구 매핑
│     └─ ui/                 # 공통 컴포넌트
│        ├─ tokens/          # 디자인 토큰(팔레트·의미 토큰 CSS 변수, Tailwind @theme), 스타일 가이드(Q-299)
│        └─ fonts/           # 자체 호스팅 글꼴(Pretendard)과 @font-face
└─ tests/
   ├─ e2e/                   # Playwright 시나리오(SC-xx, AC-xx 태그), axe 점검
   └─ support/               # Mailpit 링크 조회, 시험 데이터 준비, 시계 고정
```

| 디렉터리 | 역할 | 둘 수 있는 것 | 둘 수 없는 것 |
|---|---|---|---|
| `src/app/(public)` | 로그인 전 라우트(FR-07 허용 범위) | `page.tsx`, `layout.tsx`, 기능 컴포넌트 배치 | 데이터 호출, 검증 스키마, `route.ts`, 동적 세그먼트 |
| `src/app/(member)` | 로그인 후 라우트, 인증 확인 레이아웃 | 위와 같음, 검색 파라미터 → 기능 props 전달 | 위와 같음, 토큰 직접 처리 |
| `src/features/<기능>` | 화면 기능 단위 | 컴포넌트, Query 훅, 엔드포인트 함수, Zod 스키마, 단위 시험 | 다른 기능의 깊은 경로 가져오기, 직접 `fetch`, 시간대 계산 |
| `src/shared/api` | 서버 통신과 세션 | 클라이언트, 세션 Context, 생성 타입 | 기능별 화면 로직 |
| `src/shared/lib` | 순수 유틸리티 | 길이·날짜 표시 함수, 로거(`console.*`을 쓰는 유일한 곳, OPS-06), 시험 | React 컴포넌트, 서버 호출 |
| `src/shared/messages` | 화면 문구 원본 | 고정 문구, 오류 코드 → 문구 | 서버 `title`·`detail` 사용 |
| `src/shared/ui` | 공통 UI | 공통 컴포넌트, 디자인 토큰(`tokens/`), 글꼴(`fonts/`). 색·간격 값(HEX, `rgb()`, Tailwind 임의 값 `[#...]`)은 `tokens/`에만 둔다(Q-299) | 기능별 상태, 서버 호출 |
| `tests/e2e`, `tests/support` | E2E·접근성 시험 | 시나리오, 도우미 | 단위 시험(대상 옆에 둔다) |

---

## 8. 의사결정 기록과 미결 사항

### 8.1 결정 사항 (Q-xx)

입력 문서가 정하지 않고 구현 단계로 넘긴 구조·규칙을 이 문서가 정한 것이다.

| ID | 질문 | 결정 | 관련 |
|---|---|---|---|
| Q-235 | 저장소를 어떻게 구성하는가? | 하나의 모노레포에 `backend/`, `frontend/`, `contract/`, `deploy/`, `scripts/`, `docs/`, `prompts/`를 둔다. 저장소 전체 빌드 도구는 두지 않는다. 근거: 같은 출처 배포(ADR-02), 계약·시험 벡터 공유(NFR-43), 문서와 코드의 동시 수정(PR-08) | 7.1절, ADR-02, PR-04 |
| Q-236 | 아키텍처 예시에서 생략된 하위 디렉터리와 라우트는? | 백엔드: `adapter/jobs`(River 워커), `adapter/<상대 컨텍스트>`(포트 구현), `adapter/postgres/sqlc`(생성 코드), `internal/testkit`, `db/embed.go`. 프론트엔드 라우트: `(public)`에 아키텍처 6.6절 5개 + `verify-email-change`(API Q-207의 링크 주소) + `forgot-password`(SCR-05. `reset-password`는 SCR-06의 링크 주소라 Q-222의 새로고침 동작 때문에 같은 라우트를 쓸 수 없음). `(member)`의 `sharing`은 `received`, `sent`, `shares`, `new` 하위 라우트, `account`는 `security` 하위 라우트. SCR-09·SCR-10은 라우트 없이 검색 파라미터 오버레이(Q-166) | 7.2·7.3절, 아키텍처 5.6·6.6절, Q-166, Q-207, Q-222 |
| Q-237 | API 계약과 공통 시험 데이터의 원본 위치와 사용 방식은? | `contract/openapi/openapi.yaml`(OpenAPI 3.1)을 API 설계 문서에서 만든 기계용 사본으로 두고, 둘이 다르면 API 설계 문서가 우선이며 같은 PR에서 맞춘다. 프론트 타입은 이 파일에서 생성하고, 백엔드는 계약 시험으로 응답을 검증한다(Go 서버 코드 생성은 하지 않음: 핸들러는 Gin으로 직접 쓴다). 화면·서버 공통 시험 벡터는 `contract/test-vectors/`에 둔다 | TEST-05, API 설계 9.4절, 아키텍처 6.3절, NFR-43 |
| Q-238 | 프론트엔드 기능 사이 의존과 화면 문구 위치는? | 기능 사이 허용 의존은 3.2절 표만(`schedule → category`, `calendar → schedule·category`, `sharing → category`), 공개 진입점 `index.ts`로만. 고정 문구와 오류 코드 → 문구 매핑은 `shared/messages` 한 곳 | DEP-08, CODE-07, 와이어프레임 6.7절 |
| Q-239 | `platform`이 컨텍스트를 모르면서 도메인 오류를 HTTP 응답으로, 제약 위반을 도메인 오류로 바꾸는 방법은? | 도메인 오류는 `Code()`·`Kind()`(필드 오류는 `Field()`) 메서드를 구현하고 `platform/httpx`는 그 메서드 집합으로만 판단한다. 제약 이름 → 도메인 오류 표는 각 컨텍스트 `adapter/postgres`가 갖고 조립 루트에서 `platform/db`에 등록한다. 아키텍처 7.4절의 "platform/db가 매핑"을 의존 방향(DEP-01)을 지키며 구현한 것이다 | CODE-06, 아키텍처 7.4·7.8절, Q-202 |
| Q-240 | AC와 시험을 어떻게 연결하고 확인하는가? | 시험 이름을 근거 ID로 시작하고 Playwright는 `@AC-xx`, `@M1`~`@M4` 태그를 붙인다. `scripts/`의 점검이 PRD AC 목록과 비교해 빠진 AC를 보고하고, 마일스톤 단위로 빠짐이 있으면 실패 처리한다 | TEST-02, PRD 6장·9.1절 |
| Q-241 | 시각·시간대 관련 코드를 어떻게 제한하는가? | 백엔드는 `time.Now`·`time.Since`·`time.Until`을 `platform/clock` 밖에서, `os.Getenv`를 `platform/config` 밖에서 금지한다(`forbidigo`). 프론트엔드는 `@date-fns/tz`를 `shared/lib/date`에서만 쓰고 시간대 계산 라이브러리를 금지한다. 백엔드 시험은 `TZ` 두 값으로 실행한다 | CODE-09, TEST-03, ADR-06, Q-185 |
| Q-242 | 초기 이후 마이그레이션 파일의 명명과 운영 규칙은? | `{5자리 순번}_{컨텍스트}_{내용}.sql`, 배포된 파일은 고치지 않음, 하위 호환(추가 → 전환 → 제거)만, 운영 Down 금지, migrate 모드가 goose 다음 River 순으로 적용 | OPS-08, 데이터 모델 10.1절 |
| Q-243 | 프론트엔드 단위 시험 도구는? (v0.2, A-111 확정) | Vitest와 Testing Library. 근거: 아키텍처 8장에 프론트 단위 시험 도구가 없고, 화면 검증 스키마와 공통 시험 벡터(NFR-43) 검증에 필요하다. Vite 기반이라 설정이 작고 TypeScript를 바로 실행한다(대안 Jest는 변환 설정이 더 든다) | 5.1절, TEST-05, DEP-11 |
| Q-244 | 계약·보안 점검 도구는? (v0.2, A-112 확정) | OpenAPI → TS 타입 생성은 openapi-typescript, 백엔드 응답의 OpenAPI 검증은 kin-openapi(시험 전용 의존성), 취약점 점검은 `govulncheck`와 `npm audit`. 근거: API 설계 9.4절이 OpenAPI 명세와 타입·스키마 일치 검사를 요구하나 도구를 정하지 않았고, 런타임 의존성이 늘지 않는 도구만 골랐다 | TEST-05, OPS-05, DEP-11 |
| Q-245 | 커버리지 하한은? (v0.2, A-113 확정. v0.4에서 Q-273으로 대체) | 문장 기준으로 백엔드 `domain` 90%, `schedule/domain/localtime` 95%, `app` 80%, 백엔드 전체 70%, 프론트 `shared/lib`·`features/*/schemas` 90%. 근거: 규칙이 몰린 계층을 높게, 생성 코드·어댑터는 통합 시험이 맡으므로 전체는 낮게 잡았다 | TEST-07 |
| Q-246 | TypeScript 형식 도구와 엄격 설정은? (v0.2, A-114 확정) | Prettier, `tsconfig`에 `strict`와 `noUncheckedIndexedAccess`. 근거: 형식 논쟁을 없애고 배열·맵 접근의 undefined를 타입으로 드러낸다 | CODE-01, DEP-11 |
| Q-247 | DB 통합 시험 환경은? (v0.2, A-115 확정. v0.9에서 실행 위치를 Q-309로 갱신) | 로컬은 호스트에 설치한 PostgreSQL 18, CI는 러너에 설치한 PostgreSQL 18을 쓰고(v0.2의 "로컬 Compose, CI 서비스 컨테이너"를 대체) 빌드 태그 `integration`으로 단위 시험과 나눈다. 시험 컨테이너 라이브러리는 들이지 않는다. 근거: 추가 의존성 없이 실제 DB로 제약·잠금을 시험한다(PR-04) | TEST-04, 5.3절 |
| Q-248 | Go 모듈 경로, 환경 변수 접두사, 프론트 패키지 관리자는? (v0.2, A-116 확정) | Go 모듈 경로 `tcalendar/backend`, 환경 변수 접두사 `TC_`, 프론트 패키지 관리자 npm(Node.js 24 동봉). 저장소 호스팅이 GitHub로 정해졌으나(Q-253) 이 모듈은 외부에서 가져오지 않는 애플리케이션이므로 호스팅 주소를 모듈 경로에 넣지 않는다. 근거: 조직·저장소 이름이 바뀌어도 import 경로와 depguard 규칙이 바뀌지 않는다. 영향: `go get`으로 외부에서 가져올 수 없으나 그럴 필요가 없다 | 4장 이름 규칙 표, DEP-01, OPS-01 |
| Q-249 | 기존 린터로 표현할 수 없는 저장소 단위 점검은 어디에 두는가? (v0.2, A-117 확정) | 테이블 소유 점검(DEP-04, `consistency.sql`은 `SELECT` 전용 검사), 금지 파일 점검(DEP-10), AC 추적 점검(TEST-02)은 `scripts/`의 작은 스크립트로 하고 워크플로는 호출만 한다. 스크립트 언어(Go 또는 Node.js)는 구현 단계에서 정한다 | DEP-04, DEP-10, TEST-02, 5.3절 |
| Q-250 | E2E 실행 환경과 실기기 점검은? (v0.2, A-118 확정) | E2E는 로컬 구성(Q-252)과 같은 같은 출처 전체 스택에서 돌리고 메일 링크는 Mailpit API로 얻는다. CI에서는 빌드한 릴리스 묶음을 러너에서 직접 띄운다(v0.9, Q-309). 실기기 Safari(iOS)·Chrome(Android)·Edge는 릴리스 전 수동 점검으로 보완한다. 근거: Caddy가 운영과 같은 보안 헤더·CSP를 재현하고, Playwright 엔진은 NFR-01의 실제 브라우저를 대신하지 못한다. 로컬 같은 출처 구성 자체는 아키텍처 문서의 Q-252가 정한다 | TEST-06, 5.3절, NFR-01, Q-252 |
| Q-251 | PR 병합 기준은? (v0.2, A-119 확정) | 생성 코드를 뺀 변경 400줄 이하 권장, 승인 1명 이상, PR 필수 검사(5.3절) 통과 후 병합. GitHub 브랜치 보호 규칙으로 강제한다(Q-253). 근거: 작은 PR이 리뷰 점검 항목(TEST-08)을 지키기 쉽다. 팀 인원이 늘면 승인 수를 이 결정의 개정으로 올린다 | TEST-08 |
| Q-252 | 로컬 개발에서 화면과 `/api`를 어떻게 같은 출처로 제공하는가? (v0.2, 미결 #2 해결. **정의 위치는 [아키텍처](5-architecture.md) v0.4 10.3절**, 여기서는 구현 규칙 반영만) | 로컬에서도 Caddy를 Next.js 개발 서버와 Go 앞에 두어 `/`는 개발 서버, `/api`는 Go로 전달한다. Next.js `rewrites`는 쓰지 않는다 | OPS-02, TEST-06, 7.1절, 아키텍처 4.3절 |
| Q-253 | 저장소 호스팅과 CI 서비스, CI 실행 구성은? (v0.2, 미결 #3 해결) | 저장소는 GitHub, CI는 GitHub Actions. 워크플로는 `.github/workflows/`의 `pr.yml`(PR마다 1~7단계)과 `main-nightly.yml`(`main` 병합 뒤·매일·수동, 8~9단계) 2개. 통합 시험은 러너에 설치한 PostgreSQL 18(v0.9 Q-309로 서비스 컨테이너를 대체), 캐시는 setup-go·setup-node 내장 캐시와 Playwright 브라우저 캐시, 외부 액션은 커밋 SHA 고정, 기본 권한 `contents: read`. `main` 브랜치 보호 규칙의 필수 검사는 `pr.yml`의 작업 8개(행렬 포함). 배포 워크플로는 호스팅 사업자 결정 후 추가. 근거: 저장소와 CI를 한 곳에 두면 필수 검사·PR 템플릿·보호 규칙을 별도 연동 없이 쓰고, 러너에 PostgreSQL을 설치해 Q-247의 실제 DB 시험을 추가 도구 없이 할 수 있다(PR-04). 대안: GitLab CI(저장소 이전 필요), 별도 CI 서비스(연동·비밀 관리 추가) | TEST-08, TEST-09, 5.3절, 7.1절, DEP-12 |
| Q-254 | 여러 컨텍스트의 테이블을 함께 읽는 정합성 점검(데이터 모델 Q-191의 C2, C3)은 어디에 두는가? (v0.2, 미결 #4 해결) | 읽기 전용 점검 전용 패키지 `internal/consistency`(+ `db/queries/consistency.sql`, 자기 `sqlc/`)를 DEP-04의 문서화된 유일 예외로 둔다. SQL로 하는 점검 C1, C2, C3, C5를 모두 여기에 모아 하나의 River 주기 작업(매일 1회)으로 실행한다. 조건: `SELECT`만(쓰기·DDL·행 잠금 금지, `READ ONLY` 트랜잭션), 어떤 컨텍스트의 `domain`·`app`·`adapter`·`api`도 가져오지 않음, 다른 패키지는 이 패키지를 가져오지 않음(조립 루트만), 결과는 WARN 로그(레코드 ID만)·지표·경보만이고 자동 수정 없음. depguard에 이 패키지 전용 규칙을 둔다. 도메인 계산이 필요한 C4는 예외에 넣지 않고 `schedule/adapter/jobs`가 `localtime`으로 한다. 근거: 점검 SQL이 한곳에 모이고 업무 코드의 컨텍스트 경계는 그대로이며, 대안(컨텍스트별 점검 + `api` 파사드 대조)은 전체 스캔 결과를 프로세스 안에서 맞대야 해 비용이 크다. 감수하는 비용: 이 패키지는 여러 컨텍스트의 스키마를 알아 컬럼 변경 시 함께 고쳐야 한다(통합 시험이 잡는다). 아키텍처 원칙 P3의 예외이며 아키텍처 v0.4 5.3절에 같은 내용을 적었다 | DEP-04, DEP-06, 3.1절 허용표, 7.2절, 데이터 모델 Q-191·4.6절, 아키텍처 5.3절 |
| Q-255 | 정합성 점검 C4(파생 값 표본 재계산)는 어디에 두는가? (v0.3, 사용자 확인) | 도메인 계산(`localtime`)이 필요하므로 읽기 전용 점검 패키지(Q-254)에 두지 않고 `schedule/adapter/jobs`의 주기 작업으로 둔다. C1·C2·C3·C5만 `internal/consistency`에 둔다. 표본 크기와 경보 지표 이름은 구현 단계(8.4절)에서 정한다 | Q-254, 데이터 모델 Q-191 |
| Q-256 | Go 모듈 경로를 GitHub 경로로 바꾸는가? (v0.3, 사용자 확인) | 바꾸지 않는다. `tcalendar/backend`를 유지한다(Q-248). 외부에서 가져다 쓰는 라이브러리가 아닌 애플리케이션이라 원격 경로가 필요 없다 | Q-248, Q-253 |
| Q-257 | `scripts/`의 저장소 점검 스크립트 언어는? (v0.3, 사용자 확인) | Go로 쓴다(`go run ./scripts/...`). 백엔드 툴체인 하나로 CI 실행 환경을 단순하게 유지하고, Node.js 의존을 프론트엔드 안으로 한정한다 | Q-249, DEP-12 |
| Q-258 | 의존성 자동 갱신은 어떻게 하는가? (v0.3, 사용자 확인) | Dependabot을 쓴다. `.github/dependabot.yml`에서 Go 모듈(`backend/`), npm(`frontend/`), GitHub Actions(커밋 SHA 고정 포함)를 매주 갱신 PR로 받는다. 갱신 PR도 일반 PR과 같은 필수 검사와 리뷰(TEST-08)를 거치며 자동 병합하지 않는다 | DEP-12, OPS-05, Q-253 |
| Q-273 | 커버리지 기준은? (v0.4, 사용자 결정, Q-245 대체) | 문장 기준으로 Task나 PR이 만들거나 바꾼 코드의 커버리지가 90% 이상이어야 한다. 생성 코드와 실행 로직이 없는 조립 코드는 집계에서 빼고, 뺀 대상을 PR에 적는다. 마이그레이션 SQL·설정처럼 잴 수 없는 산출물은 완료 조건 검증으로 판정한다. `schedule/domain/localtime`은 DST·시간대 계산이 몰려 있어 95% 이상을 유지한다. 근거: develop-task 스킬의 Task 단위 검증 기준과 맞춘다 | TEST-07, Q-245, .claude/skills/develop-task |
| Q-299 | 디자인 토큰을 어디에 두고 어떻게 강제하는가? (v0.5, 스타일 가이드 v0.1 제안을 사용자 확정) | 토큰은 `src/shared/ui/tokens/`, 자체 호스팅 글꼴은 `src/shared/ui/fonts/`에 둔다. 색 값은 토큰 폴더 밖에서 쓰지 않고 ESLint로 막는다(CODE-10). 컴포넌트는 의미 토큰만 쓴다 | CODE-10, 스타일 가이드 8장 |
| Q-302 | `X/app`이 같은 컨텍스트 `X/api`의 경계 타입을 가져올 수 있는가? (v0.6, BE-25 구현 중 DEP-03과 3.1절 표가 충돌해 사용자 결정, 2026-12-07) | 가져올 수 있다. 3.1절 `X/app` 행에 `X/api`의 경계 타입을 추가한다. 같은 컨텍스트 안 `X/app`↔`X/api` 순환은 금지하므로, `X/app`이 가져오는 `X/api`(예: `schedule/api`)는 `X/app`을 가져오지 않고, `X/api`가 `X/app`을 가져오는 컨텍스트(예: `member/api`의 `active.go`·조회 파사드)에서는 `X/app`이 `X/api`를 가져오지 않는다. `backend/.golangci.yml`의 schedule-app depguard 허용 목록에는 `schedule/api`가 이미 추가되어 있다 | DEP-03, 3.1, BE-25 |
| Q-303 | SCR-09·SCR-10 오버레이의 검색 파라미터 이름과 형식은? (v0.7, 8.4절 항목을 FE-14 구현 중 확정, 2026-12-07) | 일정 ID는 `schedule` 하나로 둔다. 등록은 `?schedule=new`(선택으로 `startDate=YYYY-MM-DD`, `startTime=HH:mm`를 붙여 값을 채움, 이름은 API 필드와 같음), 상세(SCR-09)는 `?schedule=<일정 UUID>`, 편집(SCR-10)은 `?schedule=<일정 UUID>&edit=1`이다. 모르는 값, UUID가 아닌 ID, 잘못된 일자·시각은 열지 않거나 채우지 않는다. 열 때는 기록을 쌓고(뒤로 가기로 닫힘), 닫을 때는 현재 기록을 바꾼다(뒤로 가기가 폼을 다시 열지 않음). 필터 파라미터(API 설계 2.6절)와 겹치지 않고 열고 닫을 때 보존한다. 근거: 정적 내보내기라 동적 경로를 쓸 수 없고(DEP-10, Q-166), 상세와 편집이 같은 ID를 공유해 오가기 쉽다. 상수는 `shared/ui`의 `nav.ts`에 두어 `[+ 일정]`(AppShell)과 `features/schedule`이 함께 쓴다 | Q-166, DEP-10, 8.4 |
| Q-305 | 반복 일정의 특정 회차 상세(SCR-09)는 어떤 검색 파라미터로 여는가? (v0.8, Q-303 보완, FE-16 구현 중 확정, 2026-12-07) | `?schedule=<일정 UUID>&occurrence=YYYY-MM-DD`(회차 시작 일자, EP-43의 회차 지정과 같은 값)이다. 값이 없거나 형식이 틀리면 서버의 기본 회차(Q-217)를 연다. 처음 열 때는 기록을 쌓고, 상세 안에서 이전·다음 회차로 옮길 때는 현재 기록을 바꾸며, 닫거나 편집(`edit=1`)을 열 때는 `occurrence`를 지운다. 상수는 Q-303의 다른 오버레이 파라미터와 같은 곳(`features/schedule`의 `overlayParams.ts`)에 둔다 | 회차 이동마다 기록이 쌓이면 뒤로 가기가 회차를 하나씩 되돌려 닫기 어렵다. 편집은 일정 전체 단위라 회차가 필요 없다 | Q-303, Q-217, EP-43, FE-16 |
| Q-309 | CI에서 컨테이너 없이 DB·E2E 시험을 어떻게 돌리는가? (v0.9, 사용자 결정 "CI도 컨테이너 제거", 2026-12-08) | GitHub Actions 서비스 컨테이너와 이미지 빌드를 쓰지 않는다. 통합 시험 작업은 러너(`ubuntu-24.04`)에 PostgreSQL 공식 APT 저장소의 `postgresql-18`을 설치해 쓰고, `build` 작업은 릴리스 묶음을 만들며, E2E 작업은 그 묶음의 Go 바이너리·정적 자산과 러너에 설치한 Caddy·Mailpit·PostgreSQL 18로 같은 출처 스택을 띄운다. 근거: 운영(Q-307)과 로컬(Q-308)이 컨테이너를 쓰지 않으므로 CI도 같은 묶음·같은 Caddy 설정으로 시험해야 배포물과 시험 대상이 같다. 감수하는 비용: 작업마다 패키지 설치 시간이 들고 버전 고정을 설치 명령에서 직접 관리한다 | 5.2, 5.3절, Q-247, Q-250, Q-253, 아키텍처 Q-307·Q-308 |

### 8.2 [가정] 목록 (A-xx)

**확정 기록.** v0.1의 가정은 v0.2에서 모두 제안대로 확정했다. 확정이 필요한 가정은 없다.

| 가정 | 결정 | 확정 문서 |
|---|---|---|
| A-111 | Q-243 | 이 문서 v0.2 |
| A-112 | Q-244 | 이 문서 v0.2 |
| A-113 | Q-245 | 이 문서 v0.2 |
| A-114 | Q-246 | 이 문서 v0.2 |
| A-115 | Q-247 | 이 문서 v0.2 |
| A-116 | Q-248 | 이 문서 v0.2 |
| A-117 | Q-249 | 이 문서 v0.2 |
| A-118 | Q-250 (로컬 같은 출처 구성은 아키텍처 v0.4 Q-252) | 이 문서 v0.2 |
| A-119 | Q-251 | 이 문서 v0.2 |

### 8.3 미결 사항

| # | 사항 | 선택지와 권장 | 영향 | 상태 |
|---|---|---|---|---|
| 1 | RevokeReason 값이 문서마다 다르다: 데이터 모델 2.1절·CHECK는 `SHARER_CANCELED`, `REQUESTER_RELEASED`, API 설계 2.4절은 `CANCELED_BY_SHARER`, `RELEASED_BY_REQUESTER`(`SCOPE_EMPTIED`, `MEMBER_WITHDRAWN`은 같음). 도메인 정의서 6.2절은 영문 값을 정하지 않았다 | (a) 한 벌로 맞춘다(권장, CODE-04). 어느 값을 쓸지는 도메인 정의서 6.2절에 영문 값을 정하고 데이터 모델·API 설계를 맞춘다 (b) 어댑터에서 변환(CODE-04 예외, 비권장) | 데이터 모델 CHECK, API enum, 프론트 타입 | 해결됨(v0.2): (a). 도메인 정의서 v0.11에서 영문 값을 정하고 데이터 모델·API 설계를 맞춤(다른 문서에서 처리). 이 문서는 CODE-04대로 그 값을 따른다 |
| 2 | 로컬 개발의 같은 출처 구성(아키텍처 4.3절 "Next.js 개발 서버 프록시 설정") | (a) Caddy를 로컬에도 두어 Next.js 개발 서버와 Go를 묶는다(권장) (b) Next.js rewrites(`output: 'export'`에서 지원되지 않아 `next dev`에서 오류) | `deploy/compose.yaml`, `deploy/caddy/`, 아키텍처 4.3절 문구 | 해결됨(v0.2): (a). 아키텍처 v0.4 Q-252로 4.3절 수정, OPS-02·7.1절 반영. v0.9부터 Compose 대신 `deploy/local/dev.ps1`(아키텍처 Q-308) |
| 3 | CI 서비스와 저장소 호스팅 | 저장소 호스팅에 맞는 CI 서비스를 고른다. 5.2절 단계는 서비스와 무관하다 | CI 정의 파일 위치, Go 모듈 경로(Q-248), 보호 규칙 | 해결됨(v0.2): GitHub + GitHub Actions(Q-253, 5.3절, `.github/`) |
| 4 | 데이터 모델 Q-191의 매일 정합성 점검 중 여러 컨텍스트의 테이블을 함께 읽는 것(C2 기본 카테고리 없는 활성 회원: `members` + `categories`, C3 계산 시간대 불일치: `schedules` + `members`)의 코드 위치가 DEP-04(다른 컨텍스트 테이블 SQL 금지)와 걸린다 | (a) 읽기 전용 점검 전용 패키지를 두고 DEP-04의 문서화된 예외로 depguard에서 허용, 쓰기 금지(권장: 점검 SQL이 한곳에 모이고 업무 코드 경계는 그대로) (b) 컨텍스트별 점검으로 나누고 `api` 파사드로 대조(경계는 지키나 전체 스캔 비용이 큼) | DEP-04, 7.2절 트리, 데이터 모델 4.6절 | 해결됨(v0.2): (a). `internal/consistency`에 C1, C2, C3, C5(Q-254). C4는 `schedule/adapter/jobs` |

미결 사항은 없다. 데이터 모델 Q-191(트리거 없이 트랜잭션 처리 + 정합성 점검)은 PR-02와 맞으며 이 문서는 그 결정을 따른다. 데이터 모델 Q-187(목록 정렬 키의 `AT TIME ZONE`)은 PR-03의 예외로 반영했다.

**아키텍처 문서와 다르게 정한 것**: 아키텍처 원칙 P3(다른 컨텍스트 테이블 직접 접근 금지)의 예외로 읽기 전용 정합성 점검 패키지 `internal/consistency`를 둔다(Q-254). 아키텍처 v0.4 5.3·5.6절에 같은 예외를 적어 두 문서가 맞다. 그 밖에 아키텍처 예시에 없는 하위 디렉터리와 라우트(Q-236), `shared/messages`(Q-238), 오류·제약 매핑의 등록 방식(Q-239)은 예시를 확장하거나 의존 방향을 지키도록 구체화한 것이다. 로컬 구성은 아키텍처 v0.4 4.3절(Q-252)과 같다.

### 8.4 구현 단계에서 정할 사항

| 사항 | 근거 |
|---|---|
| `.golangci.yml`의 depguard 규칙 본문(컨텍스트 × 계층 나열)과 ESLint 기능별 `files` 설정 본문 | DEP-01~DEP-10 |
| 커서 인코딩·서명 방식, 조건 지문 계산 | API 설계 Q-205, 9.4절 |
| NFR-10·NFR-12 지연 측정 방법(합성 데이터 생성기, 부하 도구)과 NFR-29 최소 응답 시간 값 | 아키텍처 10.6절, 데이터 모델 10.6절 |
| 직전 OpenAPI 대비 깨는 변경 자동 감지 도구 | Q-201, OPS-09 |
| CSP 정책 본문(해시 기반 또는 `script-src 'self'`) | 아키텍처 6.1절, 10.6절 |
| C4 표본 재계산 작업(`schedule/adapter/jobs`, 매일 1회, Q-255로 위치 확정)의 표본 크기와, 정합성 점검 결과 경보의 지표 이름 | 데이터 모델 Q-191, 4.6절, Q-254 |
| 배포 워크플로(릴리스 묶음을 서버로 옮겨 `deploy/linux/deploy.sh` 실행, 8~9단계 성공 확인) | OPS-09, Q-253, Q-309, 아키텍처 10.5절 #1 |
