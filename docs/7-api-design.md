# TCalendar API 설계

| 항목 | 내용 |
|---|---|
| 문서 버전 | v0.5 |
| 작성일 | 2026-12-06 |
| 최종 수정일 | 2026-12-07 |
| 변경 이력 | 아래 "변경 이력" 표 참조 |
| 입력 문서 | [도메인 정의서](1-domain-definition.md) v0.11(4.4절·Q-270·Q-271 열거형 영문 값. v0.10의 Q-225 입력 기준 일시, Q-226 탈퇴 요청자 메시지 삭제는 API 계약을 바꾸지 않음: 입력 기준 일시는 응답에 내보내지 않고, 메시지가 지워진 요청은 보낸 회원이 탈퇴했고 받은 쪽에는 대기 요청만 보이므로 응답에 나타나지 않는다) · [PRD](2-prd.md) v0.7 · [사용자 시나리오](3-user-scenario.md) v0.2 · [와이어프레임](4-wireframe.md) v0.3 · [아키텍처](5-architecture.md) v0.3. 데이터 모델(6-erd.md)은 같은 단계에서 따로 작성 중이라 입력으로 쓰지 않았다. |
| 범위 안내 | 웹 앱이 쓰는 HTTP API의 계약(경로, 메서드, 요청·응답 필드, 상태 코드, 오류 코드, 인증·쿠키, 페이지 나눔, 존재 여부 비노출)만 다룬다. 테이블·컬럼은 데이터 모델 단계, 화면 문구와 배치는 와이어프레임, 구현 방식(라이브러리, 트랜잭션)은 아키텍처 문서가 원본이다. 규칙은 다시 쓰지 않고 ID로 참조한다. OpenAPI 파일은 구현 단계에서 이 문서로 만든다. |
| 표기 | **[결정]** 입력 문서가 "API 설계 단계에서 정한다"고 넘긴 사항이나, 이 문서의 가정·미결을 확정한 것(9.1절 Q-xx). **[가정]** 입력 문서에 없어 설계상 필요해 직접 정한 값이나 방식(9.2절 A-xx). 확정이 필요하다(v0.2 기준 없음). 결정이 필요한 사항은 9.3절 미결 사항에 둔다. 표기가 없는 항목은 입력 문서의 규칙·요구사항·결정이다. |
| ID 체계 | 이 문서에서 정의: **EP-xx** 엔드포인트(인증·세션 EP-0x, 가입·인증 메일·재설정 EP-1x, 내 정보 EP-2x, 카테고리 EP-3x, 일정 EP-4x, 캘린더·필터 EP-5x, 공유 요청 EP-6x, 공유 관계 EP-7x) · **오류 코드** 영문 대문자와 밑줄(UPPER_SNAKE_CASE). 응답의 최상위 `code`와 필드 오류의 `errors[].code` 두 층이 있다(2.10절, 7장). 참조: **BR-xx**, **UC-xx**(도메인 정의서) · **FR-xx**, **AC-xx**, **NFR-xx**(PRD) · **SC-xx**(사용자 시나리오) · **SCR-xx**(와이어프레임) · **ADR-xx**(아키텍처) · **Q-xx** 결정, **A-xx** 가정(모든 문서에 걸친 하나의 순번). **번호 예약: 다른 문서와 번호가 겹치지 않도록 이 문서의 새 결정은 Q-201부터, 새 가정은 A-101부터 매긴다(v0.2는 Q-224, A-109까지 썼다).** Q-225~Q-226은 그 뒤 도메인 정의서 v0.10이 썼으므로, 이 문서의 새 번호는 쓰기 전에 문서 전체의 마지막 번호를 확인한다. v0.3은 새 번호를 쓰지 않았다(열거형 영문 값의 결정은 도메인 정의서 Q-270, Q-271). v0.4는 Q-301을, v0.5는 Q-304를 썼다. |

### 변경 이력

| 버전 | 날짜 | 변경 내용 | 관련 ID |
|---|---|---|---|
| v0.1 | 2026-12-06 | 최초 작성(도메인 정의서 v0.9, PRD v0.7, 사용자 시나리오 v0.2, 와이어프레임 v0.3, 아키텍처 v0.3 기준). 엔드포인트 44개, 공통 규칙, 인증·계정 흐름, 일정 조회 모델, 오류 코드, 추적표. PRD 8.4절, 아키텍처 10.1절, 와이어프레임 8.4절이 넘긴 사항을 Q-201~Q-213으로 정하고, 직접 정한 값은 A-101~A-109로 둠 | EP-01~EP-72, Q-201~Q-213, A-101~A-109 |
| v0.2 | 2026-12-06 | 가정 A-101~A-109를 모두 문서의 제안대로 확정해 Q-214~Q-222로 옮김(내용 변경 없음, 본문 참조를 Q로 바꿈). 미결 #1을 Q-223(현재 비밀번호 재확인 실패 제한: 회원당 연속 5회, 마지막 실패 후 15분, 로그인 잠금과 별도 계수, 새 오류 코드 `429 CURRENT_PASSWORD_LOCKED`)으로, 미결 #2를 Q-224(로그인 후 회원당 요청 제한: 전체 1분 300회, 공유 대상 찾기·공유 요청 합산 1분 10회, `429 RATE_LIMITED` 의미 확장)로 결정. 2.9절, 2.11절, EP-22~EP-24, EP-60, EP-61, 5.5·5.7·5.8절, 7.1절 반영. 미결 #3(서비스 도메인 이름)은 배포 전 결정으로 남김. [가정] 없음 | Q-214~Q-224, A-101~A-109, EP-22~EP-24, EP-60, EP-61 |
| v0.3 | 2026-12-06 | 도메인 정의서 v0.11의 열거형 영문 값(4.4절)에 맞춤. RevokeReason을 도메인 Q-270의 값으로 바꿈: `CANCELED_BY_SHARER` → `SHARER_CANCELED`, `RELEASED_BY_REQUESTER` → `REQUESTER_RELEASED`(`SCOPE_EMPTIED`, `MEMBER_WITHDRAWN`은 그대로). 2.4절 열거 값 표, EP-70 응답 예시, EP-71·EP-72 설명 반영. 2.1절·2.4절의 열거 값 원본을 도메인 4.4절로 적고, Recurrence의 `weekdays`(Weekday)와 `end.type`(RecurrenceEnd) 값이 도메인 값과 같음을 확인해 참조 추가(Q-271). 입력 문서를 도메인 정의서 v0.11로 갱신(v0.10 변경은 API 계약 영향 없음). 오류 코드 변경 없음 | Q-270, Q-271, 2.1, 2.4, EP-70, EP-71, EP-72 |
| v0.4 | 2026-12-06 | 구현(BE-04) 중 확인한 빈칸을 정함: 등록되지 않은 경로는 인증 필요로 다뤄(PR-06 기본 거부) 토큰이 없거나 무효면 `401 UNAUTHENTICATED`, 유효하면 새 오류 코드 `404 NOT_FOUND`로 응답한다. 405는 쓰지 않는다. 2.1절, 7.1절 반영 | Q-301, 2.1, 7.1 |
| v0.5 | 2026-12-07 | 구현 단계로 넘긴 커서 인코딩 형식과 조건 지문 계산(9.4절)을 BE-30 구현 중 Q-304로 확정(HMAC-SHA256 서명, JWT 비밀에서 용도별 키 파생, 지문에 보는 회원 시간대 포함). 9.4절에서 해당 항목을 지움. 오류 코드 변경 없음 | Q-304, Q-205, 2.5, 9.4, EP-40, EP-62, EP-63 |

---

## 1. 개요

### 1.1 목적
- TCalendar 웹 앱(SCR-01~SCR-17)이 필요한 모든 조회·변경을 하나의 일관된 HTTP API 계약으로 정한다.
- 도메인 규칙(BR-xx)이 깨지는 모든 경우에 화면이 문구를 고를 수 있는 안정적인 오류 코드를 정하고, 계정·자원의 존재 여부가 상태 코드·본문·응답 시간으로 드러나지 않게 한다(BR-52, BR-54, NFR-26, NFR-29).
- 시간대·반복·DST 계산은 서버만 하고(ADR-06) 화면은 받은 값을 그대로 표시할 수 있게 응답 형식을 정한다.

### 1.2 입력 문서와의 관계

| 입력 | 이 문서에서 쓰는 것 |
|---|---|
| 도메인 정의서 v0.11 | 리소스와 필드 이름(영문 모델명), 열거형 영문 값(4.4절: ShareRequestStatus, RevokeReason, ProgressStatus, RecurrenceFrequency, RecurrenceEnd, Weekday 등), 규칙 BR-xx, 유스케이스 UC-xx |
| PRD v0.7 | 기능 범위(FR-xx), 인수 조건(AC-xx), 보안·성능 기준(NFR-xx), 토큰·제한·비밀번호 정책(Q-76~Q-81, Q-106, Q-110), 정렬(Q-173), 8.4절의 "API 설계로 넘기는 결정" |
| 사용자 시나리오 v0.2 | 예시 인물·일시, 흐름의 시스템 반응(SC-xx). API 설계로 넘긴 사항은 없다 |
| 와이어프레임 v0.3 | 화면별 필요한 조회·변경, 고정 문구(6.7절)와 결정 Q-151~Q-177, 8.4절의 "API 설계로 넘기는 사항" #1~#4 |
| 아키텍처 v0.3 | 같은 출처 `/api`(ADR-02), UUIDv7(ADR-05), 백엔드 단독 시간 계산(ADR-06), 토큰 방식(ADR-10), 오류 원칙(7.8절), 요청 제한(7.7절), 링크 프래그먼트(7.6절), 검증 전용 호출(7.3절), 10.1절의 "API 설계로 넘기는 사항" |

### 1.3 범위

| 다루는 것 | 다루지 않는 것(담당) |
|---|---|
| 웹 앱이 호출하는 `/api/v1` 아래 엔드포인트 44개(3장) | 테이블·컬럼·인덱스(데이터 모델), OpenAPI 파일(구현) |
| 인증·쿠키·요청 위조 방어, 오류 형식, 페이지 나눔, 필터·정렬, 동시 수정, 멱등성, 요청 제한, 존재 비노출(2장) | 화면 문구·배치(와이어프레임 6.7절), 메일 문구 |
| 인증 화면 링크 주소 형식(2.2절, Q-207) | 상세 화면 주소 형식(와이어프레임 Q-166이 구현 단계로 넘김) |
| | 운영용 상태 확인 엔드포인트(아키텍처 7.11절, 프록시 밖에 공개하지 않음, 구현 단계) |

---

## 2. 공통 규칙

### 2.1 기본 경로와 버전 [결정] Q-201
- 모든 API는 웹 앱과 같은 출처의 `/api/v1` 아래에 둔다(ADR-02). 이 문서의 경로는 `/api/v1`을 뺀 나머지만 쓴다(예: `POST /schedules` = `POST /api/v1/schedules`). CORS는 열지 않는다.
- 통신은 HTTPS의 JSON(`Content-Type: application/json; charset=utf-8`)이다. 오류는 `application/problem+json`이다(2.10절).
- 경로는 소문자 복수 명사와 하이픈(`share-requests`), JSON 필드와 쿼리 파라미터는 camelCase, 열거 값은 도메인 정의서 4.4절의 대문자 값(`IN_PROGRESS`)을 그대로 쓴다(Q-270, Q-271). 도메인 열거형이 아닌 API 전용 값(ScheduleAccess, 승인 결과 `outcome`, 카테고리 삭제 영향 `result`)은 이 문서가 정한다.
- **하위 호환 규칙**: 응답에 필드 추가, 선택 요청 필드 추가, 새 엔드포인트, 새 오류 코드 추가는 같은 버전에서 한다. 클라이언트는 모르는 응답 필드를 무시하고, 모르는 열거 값·오류 코드는 일반 오류로 처리한다. 서버는 모르는 요청 필드를 무시한다. 필드 삭제·이름 변경·의미 변경·필수 추가는 하위 호환을 깨므로 `/api/v2`를 새로 두고 두 버전을 함께 운영한다.
- 배포 순서가 Go 애플리케이션 → 정적 자산이므로(아키텍처 4.3절) 새 백엔드는 직전 웹 앱 빌드가 보내는 요청을 그대로 받아야 한다.
- 모든 응답에 `Cache-Control: no-store`와 요청 ID 헤더 `X-Request-Id`를 붙인다.
- [결정] 등록되지 않은 경로(메서드가 다른 경우 포함)는 인증 필요 엔드포인트처럼 다룬다. 유효한 Access Token이 없으면 `401 UNAUTHENTICATED`, 있으면 `404 NOT_FOUND`다. `405`는 쓰지 않는다(Q-301).

### 2.2 인증·쿠키·요청 위조 방어 [결정] Q-203, Q-207

**토큰 전달(ADR-10, NFR-23, NFR-24)**

| 대상 | 전달 방식 |
|---|---|
| Access Token | 로그인·갱신·비밀번호 변경 응답 본문의 `accessToken`(HS256 JWT, 15분). 웹 앱은 메모리에만 두고 요청마다 `Authorization: Bearer <토큰>`으로 보낸다 |
| Refresh Token | Go 백엔드가 `Set-Cookie`로만 발급·삭제한다. 본문에 싣지 않는다 |
| 쿠키 | 이름 `__Secure-tc_rt`, 속성 `HttpOnly; Secure; SameSite=Strict; Path=/api/v1/auth/sessions; Max-Age=1209600`(14일), Domain 미지정(호스트 전용). 삭제는 같은 이름·경로에 `Max-Age=0` |

- 경로를 `/api/v1/auth/sessions`로 한정해 갱신(EP-02)과 로그아웃(EP-03) 요청에만 쿠키가 실린다. 비밀번호 변경(EP-22)과 비밀번호 재설정 완료(EP-16), 탈퇴(EP-24)는 다른 경로지만 응답의 `Set-Cookie`(같은 경로 지정)로 쿠키를 바꾸거나 지운다.
- 인증이 필요한 엔드포인트(3장의 "AT")는 유효한 Access Token이 없거나, 만료되었거나, 그 회원이 탈퇴했으면 `401 UNAUTHENTICATED`다(NFR-25, FR-07). 웹 앱은 이 응답에서만 갱신(EP-02) 후 원 요청을 1회 재시도한다. 로그인·갱신 등 인증 엔드포인트의 `401`은 재시도 대상이 아니다.
- 인증이 필요 없는 엔드포인트에 Access Token이 함께 와도 무시한다.

**요청 위조 방어(NFR-24)**
- 상태를 바꾸는 모든 메서드(`POST`, `PUT`, `PATCH`, `DELETE`)는 (1) `Origin` 헤더가 서비스 출처와 같고 (2) 사용자 지정 헤더 `X-TCalendar-CSRF: 1`이 있어야 한다. 하나라도 없거나 다르면 `403 CSRF_REJECTED`다. 쿠키를 쓰는 EP-02, EP-03에는 필수이고, 나머지 변경 요청에도 같은 규칙을 적용해 클라이언트 처리를 하나로 둔다.
- `GET`은 상태를 바꾸지 않는다.

**인증 화면 링크 주소(Q-207, 아키텍처 7.6절, 와이어프레임 Q-163)**

| 용도 | 메일 링크 주소(웹 앱 화면) | 화면이 부르는 API |
|---|---|---|
| 가입 인증 | `https://<서비스 도메인>/verify-email#<링크 값>` | EP-12 |
| 이메일 변경 인증 | `https://<서비스 도메인>/verify-email-change#<링크 값>` | EP-13 |
| 비밀번호 재설정 | `https://<서비스 도메인>/reset-password#<링크 값>` | EP-15, EP-16 |

- 링크 값은 URL 프래그먼트에만 둔다. 화면은 값을 읽어 API 요청 본문(`token`)으로 보내고 `history.replaceState`로 주소에서 지운다. 링크 값은 쿼리 문자열·경로에 넣지 않는다(NFR-28).
- 용도는 화면 주소가 구별하고 API도 용도별로 나눈다. 다른 용도의 링크 값을 보내면 `400 LINK_INVALID`다(용도를 알려 주지 않는다).
- 판정 시점: 가입 인증·이메일 변경 인증은 화면을 열 때 한 번의 호출로 판정하고 처리한다. 비밀번호 재설정은 열 때 소모하지 않는 확인(EP-15)으로 입력 전에 상태 B를 보이고, 제출할 때(EP-16) 다시 판정해 최종 결정한다(Q-207).
- 서비스 도메인 이름은 **배포 전 결정 필요** 사항이다(아키텍처 10.5절 #3, 9.3절 #3).

### 2.3 식별자·일시·날짜·시간대 표현 [결정] Q-204

| 종류 | 형식 | 예 |
|---|---|---|
| 식별자 | UUIDv7 소문자 하이픈 문자열(ADR-05). 사람이 다루는 식별자는 로그인 식별자뿐이다 | `01a24a10-3e00-7a01-8c11-d56a03f1a420` |
| 응답 일시 | 오프셋을 포함한 RFC 3339, 초 단위. 오프셋은 **보는 회원의 시간대**(회원 정보의 `timeZone`)의 그 시각 오프셋이다. 화면은 앞부분(현지 날짜·시각)을 시간대 변환 없이 그대로 표시한다(ADR-06, NFR-41) | `2027-01-13T01:00:00-05:00` |
| 요청 현지 일시 | 날짜 `YYYY-MM-DD`와 시각 `HH:mm`(24시간제, 초 없음)을 나눠 보낸다. 오프셋을 보내지 않으며 **소유자(= 요청한 회원)의 시간대**로 서버가 해석한다. 없거나 두 번 있는 현지 시각은 BR-61로 정한다 | `"startDate": "2027-03-14", "startTime": "02:30"` |
| 날짜 | `YYYY-MM-DD`. 종일 일정의 기간, 조회 기간, 회차 시작 일자, 반복 종료일 | `2027-01-12` |
| 시간대 | IANA 이름 문자열. 받은 이름 그대로 저장한다(별칭 정규화 없음, Q-136, Q-211) | `America/New_York` |
| 기간(시각) | `"allDay": false`와 `start`, `end`(응답 일시) | `start` = `end`이면 길이 0(BR-22) |
| 기간(종일) | `"allDay": true`와 `startDate`, `endDate`(포함, 시작일 00:00 ~ 종료일 24:00, BR-22). 시간대 변환 없이 같은 날짜다(BR-05) | `"startDate": "2027-01-12", "endDate": "2027-01-14"` |

- 서버가 만든 시각(요청 시각 `requestedAt`, 만료 시각 `expiresAt`, 철회 시각 `revokedAt`, 판정 기준 시각 `asOf`)도 보는 회원 시간대의 오프셋으로 준다. 만료 시각은 절대 시각 + 7×24시간이므로 DST 전환을 지나면 현지 시각이 1시간 달라 보인다(예: 2027-03-10T09:00:00-05:00 요청의 만료는 2027-03-17T10:00:00-04:00, SC-60).
- 두 번 있는 현지 시각(뉴욕 2027-11-07 01:30)은 앞의 것으로 정해 `-04:00`으로 응답한다(BR-61).
- 진행 상태 등 "현재"에 따라 달라지는 값은 요청을 처리한 시각으로 판정하고 조회 응답의 `meta.asOf`에 그 시각을 준다.

### 2.4 공통 자료형

**Member**(본인 정보. 본인에게만 준다)

| 필드 | 형식 | 설명 |
|---|---|---|
| id | UUID | 회원 ID |
| loginId | string | 로그인 식별자(BR-02, 변경 불가) |
| email | string | 현재 인증된 이메일. 변경 대기 여부·새 주소는 어디에도 주지 않는다(BR-08, BR-54, Q-108) |
| displayName | string | 1~30자(BR-03) |
| timeZone | string | IANA 시간대(BR-04) |

**TokenResponse**: `accessToken`(string), `tokenType`(`"Bearer"`), `expiresIn`(초, 900), `member`(Member).

**MemberRef**(다른 회원 표시용): `displayName`(string, 탈퇴 회원이면 null), `loginId`(string 또는 null. Q-89가 허용한 곳에서만 값이 있다: 받은 요청의 요청자, 공유 중 관계의 요청자), `withdrawn`(boolean, BR-07. 화면은 '탈퇴한 회원'으로 표기). 이메일과 회원 ID는 넣지 않는다(BR-08, ADR-05).

**OwnerRef**(공유받은 일정의 소유자): `displayName`(string), `initial`(string, 표시 이름의 첫 사용자 인지 문자, Q-85, Q-156).

**CategoryRef**: `id`(UUID), `name`(string), `initial`(string, 내 카테고리만 값이 있고 공유받은 카테고리는 null, BR-17).

**Period**(응답 기간): `allDay`(boolean), `start`·`end`(응답 일시, 시각 일정만, 종일이면 null), `startDate`·`endDate`(날짜, 종일만, 시각 일정이면 null).

**PeriodInput**(요청 기간, BR-22): `startDate`(필수), `startTime`(`HH:mm` 또는 null), `endDate`(필수), `endTime`(`HH:mm` 또는 null). 두 시각이 모두 null이면 종일, 하나만 있으면 `TIME_PAIR_INCOMPLETE`다. 종일 여부 필드는 따로 두지 않는다.

**Recurrence**(BR-28, 값은 도메인 4.4절 RecurrenceFrequency·Weekday·RecurrenceEnd): `frequency`(`YEARLY`|`MONTHLY`|`WEEKLY`|`DAILY`), `weekdays`(배열, `SUN`~`SAT`, `WEEKLY`만 1개 이상이고 시작일 요일 포함, 그 외 주기는 빈 배열), `end`(`{"type": "NONE", "untilDate": null}` 또는 `{"type": "UNTIL_DATE", "untilDate": "YYYY-MM-DD"}`). 반복 없음은 `recurrence: null`.

**열거 값**

| 이름 | 값 | 원본 |
|---|---|---|
| ProgressStatus | `NOT_STARTED`, `IN_PROGRESS`, `COMPLETED`, `OVERDUE` | 도메인 4.4절, BR-25 |
| ShareRequestStatus | `PENDING`, `APPROVED`, `REJECTED`, `CANCELED`, `EXPIRED` | 도메인 4.4절, 6.1 |
| RevokeReason | `SHARER_CANCELED`(공유자 취소), `REQUESTER_RELEASED`(요청자 해제), `SCOPE_EMPTIED`(범위 소멸), `MEMBER_WITHDRAWN`(회원 탈퇴) | 도메인 4.4절, 6.2, Q-270 |
| ScheduleAccess | `OWNER`(내 일정), `SHARED_READ_ONLY`(공유받은 일정, BR-40) | 이 문서 6.4절 |

**컬렉션 응답**: 목록은 항상 객체로 감싼다. 나눠 불러오는 목록은 `{"items": [...], "nextCursor": "..." 또는 null, "meta": {...}}`, 나누지 않는 목록은 `{"items": [...]}`이다. 배열 필드는 null 대신 빈 배열을 준다.

### 2.5 페이지 나눔 [결정] Q-205
- 대상: 일정 목록(EP-40), 보낸 요청(EP-62), 받은 대기 요청(EP-63, [결정] Q-218). 한 번에 **100건**이며(Q-76, Q-167, NFR-13) 페이지 크기는 바꿀 수 없다.
- **커서 방식**이다. 첫 요청은 `cursor` 없이 보내고, 응답의 `nextCursor`를 다음 요청의 `cursor`로 그대로 보낸다. `nextCursor`가 null이면 끝이다. 커서는 서버만 해석하는 불투명 문자열이다.
- 커서에는 마지막 항목의 정렬 키, ID, 첫 페이지의 판정 기준 시각(`asOf`), 조회 조건의 지문을 담는다. 그래서 (1) 다음 페이지도 첫 페이지와 같은 시각으로 진행 상태를 판정·필터링하고, (2) 같은 정렬 키의 항목이 페이지 경계에서 겹치거나 빠지지 않는다(AC-93). 커서의 형식과 서명은 Q-304를 따른다. 조회 조건(필터, 정렬)이 커서와 다르거나 커서가 손상되었으면 `400 INVALID_CURSOR`이고 화면은 처음부터 다시 불러온다.
- 전체 건수는 주지 않는다(받은 대기 요청 건수만 EP-64로 따로 준다). 화면의 `[ 더 보기 ]`는 `nextCursor`가 있을 때만 보인다.
- 캘린더(EP-50)는 나누지 않고 조회 기간의 회차를 모두 준다(NFR-13, [결정] Q-220의 기간 한도).

### 2.6 필터·정렬 파라미터

일정 목록(EP-40)과 캘린더(EP-50)는 같은 이름의 쿼리 파라미터를 쓴다(BR-29, FR-35). 웹 앱은 **화면 주소의 검색 파라미터에도 같은 이름과 값**을 쓴다(NFR-04, 와이어프레임 6.3절, ADR-12). 캘린더 화면 주소의 `view`(month|week|day)와 `date`(기준 날짜)는 화면 전용이며, 화면이 이 둘로 보이는 날짜 범위를 계산해 `from`, `to`로 보낸다.

| 파라미터 | 값 | 반복 | 목록 | 캘린더 | 규칙 |
|---|---|---|---|---|---|
| `sharer` | `me` 또는 공유자 회원 ID(EP-51의 선택지) | 여러 번(OR) | O | O | BR-49, AC-40 |
| `category` | 카테고리 ID(내 것 또는 공유받은 것) | 여러 번(OR) | O | O | BR-18, AC-41 |
| `status` | ProgressStatus 값 | 여러 번(OR) | O(반복 일정 전체 판정, BR-26) | O(회차별, BR-25) | BR-29, Q-71 |
| `from`, `to` | 날짜. 보는 회원 시간대의 [from 00:00, to 다음 날 00:00)(Q-86) | 1번 | 선택(둘 다 있거나 둘 다 없음) | 필수 | BR-29, 6.2절 |
| `sort` | `startAsc`(기본), `startDesc`, `endAsc` | 1번 | O | - | Q-173 |
| `cursor` | 2.5절 | 1번 | O | - | Q-205 |

- 예: `GET /schedules?sharer=me&sharer=01a248a6-7c01-7b2e-9f10-4c8d2a6e1b01&status=OVERDUE&sort=endAsc`
- 종류 사이는 AND, 같은 종류 안은 OR, 없는 종류는 전체다(BR-29, FR-35). 정렬은 필터 종류가 아니다(Q-177).
- **선택지에 없는 값**(철회된 공유자, 삭제되었거나 남의 카테고리, 없는 ID)은 오류로 거부하지 않고 빼고 적용하며, 뺀 값을 `meta.ignoredFilters`(`{"sharer": [...], "category": [...]}`)로 알려 준다. 한 종류의 값이 모두 빠지면 그 종류는 전체가 된다. 화면은 그 값을 주소 파라미터에서 지운다(와이어프레임 6.3절 "선택이 풀린다"). 없는 것과 권한 없는 것을 같게 다룬다([결정] Q-216, NFR-26). 형식이 틀린 값(UUID가 아님, 모르는 상태 값)은 `422 VALIDATION_FAILED`다.
- **정렬 기준**(Q-173): 단일 일정은 자신의 시작·종료, 반복 일정은 시작 = 첫 회차 시작, 종료 = 마지막 회차 종료(무기한은 종료 없음). 종일은 보는 회원 시간대의 시작일 00:00 ~ 종료일 다음 날 00:00으로 비교한다. 동점은 반대쪽 일시 오름차순, 그다음 ID 오름차순(UUIDv7 생성 순 = 등록 순)으로 끊는다.

| `sort` | 1차 | 2차 | 3차 | 무기한 반복 |
|---|---|---|---|---|
| `startAsc` | 시작 오름차순 | 종료 오름차순 | ID 오름차순 | 종료 없음은 2차에서 맨 뒤 |
| `startDesc` | 시작 내림차순 | 종료 오름차순 | ID 오름차순 | 같음 |
| `endAsc` | 종료 오름차순(종료 없음은 맨 뒤) | 시작 오름차순 | ID 오름차순 | 1차에서 맨 뒤 |

### 2.7 동시 수정 처리

| 상황 | 처리 | 응답 |
|---|---|---|
| 유일성 규칙(로그인 식별자, 카테고리명, 쌍당 대기 요청 1건, 쌍당 ACTIVE 1개) | 애플리케이션 검증 + DB 제약(NFR-14, 아키텍처 7.4절). 제약 위반도 규칙 위반으로 응답 | `409`(LOGIN_ID_UNAVAILABLE, CATEGORY_NAME_DUPLICATE, SHARE_REQUEST_ALREADY_PENDING) |
| 상태 전이(공유 요청 승인·거절·취소, 공유 취소·해제) | 조건부 갱신. 먼저 도착한 하나만 성공(BR-36, AC-60) | `409 SHARE_REQUEST_NOT_PENDING`, `409 SHARE_REQUEST_EXPIRED`, `409 SHARE_ALREADY_REVOKED` |
| 승인과 카테고리 삭제 경쟁 | 승인 트랜잭션에서 고른 카테고리를 확인(AC-60, Q-89) | `409 SHARE_CATEGORY_UNAVAILABLE`(`unavailableCategoryIds`) |
| 일정 수정으로 지워질 완료 기록 | 확인한 수를 함께 보내고 저장 시 다시 계산(Q-139, 6.5절) | `409 COMPLETION_DELETION_CONFIRMATION_REQUIRED` |
| DB 직렬화·교착 오류 | 서버가 1회 재시도 후에도 실패(아키텍처 7.4절) | `409 CONCURRENT_MODIFICATION`(5xx로 내보내지 않음) |
| 그 밖의 필드 수정(일정 제목·기간, 카테고리 이름, 표시 이름·시간대) | 버전 검사 없이 나중에 저장한 것이 남는다(마지막 저장 우선). 다른 회원·기기의 변경은 다음 조회부터 보인다(Q-90) | 성공 응답 | 

- 마지막 저장 우선은 [결정] Q-214다. 완료 기록처럼 되돌릴 수 없는 손실은 위 확인 절차로 막는다.

### 2.8 멱등성

| 종류 | 엔드포인트 | 반복 요청 시 |
|---|---|---|
| 조회 | 모든 `GET` | 상태를 바꾸지 않는다 |
| 멱등 변경 | `PUT`(EP-22 제외), `PATCH`, EP-47 재배치, EP-48·EP-49 완료 표시 | 같은 결과. 완료 표시는 `completed` 값으로 정하므로 두 번 보내도 같다 |
| 삭제 | `DELETE`(EP-34, EP-46) | 두 번째는 `404`. 화면은 이미 지워진 것으로 처리한다. EP-03 로그아웃은 항상 `204` |
| 상태 전이 | EP-65~EP-67, EP-71, EP-72 | 두 번째는 `409`(이미 처리됨, 이미 철회됨). 화면은 목록을 다시 불러온다 |
| 메일을 부르는 요청 | EP-10, EP-11, EP-14, EP-23 | 멱등이 아니다. 반복하면 요청 제한(2.9절)에 센다 |
| 생성 | EP-31, EP-41, EP-61 | 멱등이 아니다. EP-31, EP-61은 유일성 규칙이 중복을 막는다. EP-41은 `Idempotency-Key`를 두지 않으며 웹 앱은 자동으로 재전송하지 않는다([결정] Q-215) |
| 비밀번호 변경 | EP-22 | 두 번째는 현재 비밀번호가 바뀌었으므로 `403 CURRENT_PASSWORD_INCORRECT`(재확인 실패 수에 1 더함, Q-223) |

### 2.9 요청 제한 [결정] Q-223, Q-224

| 제한 | 대상 | 기준 | 초과 시 응답 | 근거 |
|---|---|---|---|---|
| IP 제한 | EP-01, EP-02, EP-10~EP-16 | IP당 1분 20회 | `429 RATE_LIMITED` | Q-132 |
| 회원 요청 제한(전체) | AT가 필요한 모든 엔드포인트(EP-20~EP-72) | **회원당 1분 300회**(토큰 버킷: 용량 300, 초당 5개 채움) | `429 RATE_LIMITED` | Q-224 |
| Q-301 | 등록되지 않은 경로와 메서드는 어떻게 응답하는가? (v0.4, BE-04 구현 중 결정) | 인증 필요 엔드포인트처럼 다룬다(PR-06 기본 거부). 유효한 Access Token이 없거나 무효면 `401 UNAUTHENTICATED`, 유효하면 `404 NOT_FOUND`. `405`와 `Allow` 헤더는 쓰지 않는다 | 토큰 없는 요청에 어떤 경로가 있는지 드러내지 않고(경로 탐색 차단), 웹 앱은 401에서 갱신 후 재시도하는 한 가지 처리만 갖는다. 인증된 요청의 404는 클라이언트 결함이라 화면은 일반 오류로 처리한다 | 2.1절, 7.1절, PR-06, NFR-26 |
| Q-304 | 목록 커서의 인코딩 형식과 위·변조 방지는? (v0.5, 9.4절 항목을 BE-30 구현 중 확정, 2026-12-07) | 커서는 `base64url(JSON 본문).base64url(HMAC-SHA256 서명)`이다. 본문에는 마지막 항목의 정렬 키·ID, 첫 페이지의 판정 시각(`asOf`), 조회 조건의 지문을 담는다. 지문은 보는 회원 ID와 정규화한 조회 조건(정렬, 필터 값을 정렬·중복 제거한 것, 기간, 보는 회원 시간대)의 SHA-256 앞 12바이트다. 서명 키는 JWT 서명 비밀(`TC_JWT_SECRET`)에서 목록마다 다른 용도 라벨로 HMAC 파생하며, 따로 환경 변수를 두지 않는다. 서명·형식·지문 중 하나라도 맞지 않으면 `400 INVALID_CURSOR`다. 일정 목록(EP-40), 보낸 요청(EP-62), 받은 대기 요청(EP-63)에 같이 적용한다 | 서명으로 다른 회원의 커서나 고친 커서를 거부하고, 지문에 시간대를 넣어 페이지 사이에 시간대가 바뀌면 처음부터 다시 불러온다(기간 해석이 달라지므로). JWT 비밀을 바꾸면 이전 커서가 무효가 되지만 화면은 처음부터 다시 불러오므로(2.5절) 영향이 작다 | 2.5절, 9.4절, Q-205, AC-93 |
| 회원 요청 제한(공유 대상) | EP-60, EP-61(합산) | **회원당 1분 10회**(토큰 버킷: 용량 10, 6초에 1개 채움). 전체 한도에도 함께 센다 | `429 RATE_LIMITED` | BR-30, BR-54, Q-224 |
| 로그인 실패 | EP-01, EP-11 | **로그인 식별자 문자열**당 연속 5회 실패, 마지막 실패 후 15분(없는 식별자에도 같게 셈) | `429 LOGIN_LOCKED` | NFR-22, Q-81, Q-209 |
| 현재 비밀번호 재확인 실패 | EP-22, EP-23, EP-24(합산) | **회원**당 연속 5회 실패, 마지막 실패 후 15분. 로그인 실패 계수와 따로 센다 | `429 CURRENT_PASSWORD_LOCKED` | Q-81, Q-223 |
| 다시 보내기 | EP-11 | 가입당 최근 60분 3회(안내 메일·미발송도 1회) | `429 EMAIL_REQUEST_LIMITED` | Q-106, Q-110 |
| 이메일 변경 | EP-23 | 회원당 최근 60분 3회(같은 방식) | `429 EMAIL_REQUEST_LIMITED` | Q-106, Q-110 |
| 재설정 메일 | EP-14 | 대상 계정당 최근 60분 발송 3회 | 응답은 `202` 그대로, 메일만 보내지 않음 | BR-52, Q-106 |
| 안내 메일 | EP-10, EP-11, EP-23 | 받는 계정당 최근 60분 발송 3회 | 응답은 그대로, 메일만 보내지 않음 | Q-110 |

- `429` 응답은 `Retry-After` 헤더(초)와 본문 `retryAfterSeconds`를 함께 준다. 값은 제한이 풀리는 시각까지 남은 초다. 같은 제한은 계정의 존재·이메일 사용 여부와 관계없이 같게 세므로 값도 같은 방식으로 나온다.
- 발송 수는 작업을 등록한 시점으로 센다(Q-133).
- **회원 요청 제한(Q-224)**: Access Token을 검증한 뒤 그 회원 ID로 세고, 요청 본문 검증·자원 조회보다 먼저 판정한다. 그래서 EP-60·EP-61의 `429`는 대상 식별자의 존재와 관계없이 같은 기준으로 나온다(2.11절). 토큰이 없거나 무효인 요청은 `401`이 먼저이며 세지 않는다. 저장은 IP 제한과 같은 인스턴스 메모리 토큰 버킷이라 인스턴스 수만큼 느슨해지며 이를 감수한다(아키텍처 7.7절). 웹 앱은 `RATE_LIMITED`에 자동 재시도하지 않고 안내만 보인다.
- **재확인 실패 제한(Q-223)**: 로그인 잠금(Q-81, Q-209)과 같은 방식이되 계수 키는 회원 ID이고 로그인 실패 계수와 섞지 않는다. 잠금 판정은 현재 비밀번호 확인 전에 하며 잠금 중에는 올바른 비밀번호도 거부한다. 올바른 비밀번호는 계수를 0으로 되돌리고, 비밀번호 재설정 완료(EP-16)도 0으로 되돌린다(Q-97과 같은 취지). 잠금 중에도 로그인 세션(Access Token, Refresh Token)은 유지되고 다른 기능은 그대로 쓴다. 로그인 실패 잠금이 걸려도 이 계수는 바뀌지 않는다.

### 2.10 오류 응답 형식과 상태 코드 사용 원칙 [결정] Q-202

**형식**: RFC 9457 Problem Details(`Content-Type: application/problem+json`)에 확장 필드를 더한다.

| 필드 | 형식 | 설명 |
|---|---|---|
| type | string | `urn:tcalendar:error:<code>` |
| title | string | 코드별 고정 요약(개발자용). 화면 문구로 쓰지 않는다 |
| status | number | HTTP 상태 코드 |
| code | string | 안정적인 최상위 오류 코드(7장). 화면은 이 값으로 문구를 고른다(와이어프레임 6.5, 6.7절) |
| detail | string 또는 없음 | 개발자용 설명. 계정·자원 존재 여부를 담지 않는다 |
| instance | string | 요청 경로(쿼리 제외) |
| requestId | string | `X-Request-Id`와 같은 값. 로그와 연결한다(아키텍처 7.8절) |
| errors | 배열 | 필드 오류. `field`(점 경로, 예 `period.endTime`), `code`(7.2절 필드 코드), `params`(선택, 예 `{"min": 1, "max": 100}`). `VALIDATION_FAILED`와 필드에 연결되는 `409`에 있다 |
| (코드별 확장) | - | 예: `retryAfterSeconds`, `clearedCompletionCount`, `unavailableCategoryIds`, `loginId`·`email`(EMAIL_VERIFICATION_REQUIRED) |

```json
{
  "type": "urn:tcalendar:error:VALIDATION_FAILED",
  "title": "Request validation failed",
  "status": 422,
  "code": "VALIDATION_FAILED",
  "instance": "/api/v1/schedules",
  "requestId": "01a24f0e-5b3c-7d21-9e44-6a1f0c2b7d90",
  "errors": [
    { "field": "title", "code": "LENGTH_OUT_OF_RANGE", "params": { "min": 1, "max": 100 } },
    { "field": "period", "code": "START_AFTER_END" }
  ]
}
```

**상태 코드 사용 원칙**

| 상태 | 쓰는 경우 |
|---|---|
| 200 | 조회 성공, 결과를 돌려주는 변경 성공 |
| 201 | 자원 생성(`Location` 헤더에 새 자원 경로) |
| 202 | 메일 발송이 따르는 요청을 받았음(EP-10, EP-11, EP-14, EP-23). 메일 결과와 무관하다(NFR-29) |
| 204 | 본문 없는 성공 |
| 400 | JSON·파라미터 형식이 깨짐(`MALFORMED_REQUEST`), 쓸 수 없는 커서(`INVALID_CURSOR`), 쓸 수 없는 링크(`LINK_INVALID`) |
| 401 | Access Token 없음·만료·탈퇴(`UNAUTHENTICATED`), 로그인 실패(`INVALID_CREDENTIALS`), 갱신 실패(`REFRESH_TOKEN_INVALID`) |
| 403 | 요청 위조 방어 실패, 현재 비밀번호 재확인 실패, 인증 대기 가입의 로그인. **권한 없는 자원에는 쓰지 않는다**(404) |
| 404 | 없는 자원과 권한 없는 자원(남의 것, 공유받은 일정의 변경 시도)을 같게(Q-94, NFR-26) |
| 409 | 현재 상태와 충돌(유일성, 이미 처리됨, 이미 철회됨, 확인 필요, 동시 수정) |
| 422 | 입력이 규칙에 어긋남(`VALIDATION_FAILED`와 필드 코드), 대상의 성격상 할 수 없는 작업(`DEFAULT_CATEGORY_PROTECTED`, `SCHEDULE_NOT_MOVABLE` 등) |
| 429 | 요청 제한(2.9절) |
| 500 | 예기치 못한 오류(`INTERNAL_ERROR`). `requestId`만 준다 |

- 검증 순서: 형식(422) → 권한·존재(404) → 대상 규칙(422) → 상태 충돌(409). 형식 오류는 가능한 한 모든 필드를 한 번에 돌려준다(와이어프레임 6.5절 오류 요약).

### 2.11 존재 여부 비노출 원칙

같은 묶음 안의 경우들은 **상태 코드, 본문(필드 구성과 값), 헤더, 응답 시간**이 모두 같아야 한다(NFR-22, NFR-26, NFR-29). 응답 시간은 분기마다 같은 DB 작업 수를 거치게 하고, 측정에서 중앙값 차가 50ms를 넘으면 최소 응답 시간을 적용한다(아키텍처 7.6절, 10.6절).

| 묶음 | 같게 응답하는 경우 | 응답 | 근거 |
|---|---|---|---|
| 가입(EP-10) | 이메일을 아무도 안 씀 / 다른 활성 회원이 씀 / 안내 메일 한도 초과 | `202` + 입력한 이메일·적용 시간대 | BR-54, Q-108, AC-66, AC-84 |
| 가입 재사용(EP-10) | 로그인 식별자가 활성·인증 대기(사용 중 안내로 만든 가입 포함)·탈퇴 회원의 것 | `409 LOGIN_ID_UNAVAILABLE`(사유 구분 없음) | BR-02, AC-02, AC-84 |
| 로그인(EP-01) | 틀린 비밀번호 / 없는 식별자 / 탈퇴 / 기한 지난 가입 / 인증 대기 + 틀린 비밀번호 | `401 INVALID_CREDENTIALS`(없는 식별자는 더미 해시 검증) | NFR-22, AC-70 |
| 로그인 잠금(EP-01, EP-11) | 있는 식별자 / 없는 식별자 | 같은 계수, `429 LOGIN_LOCKED` | Q-209 |
| 인증 대기 로그인(EP-01) | 정상 가입 / 이메일 사용 중 안내로 만든 가입 | `403 EMAIL_VERIFICATION_REQUIRED` + 그 가입에 입력한 이메일 | Q-107, Q-108, Q-115 |
| 다시 보내기(EP-11) | 주소 미사용 / 사용 중 / 안내 메일 한도 초과 | `202` + 그 가입에 입력한 이메일. 가입당 3회 한도는 같게 셈 | BR-54, AC-85 |
| 이메일 변경 요청(EP-23) | 새 주소 미사용 / 사용 중 / 안내 메일 한도 초과 | `202`(본문 없음). 회원당 3회 한도는 같게 셈. 변경 대기는 EP-20에 나오지 않음 | BR-54, Q-109, AC-71, AC-83 |
| 재설정 요청(EP-14) | 활성 회원 / 없음 / 인증 대기 / 탈퇴 / 계정당 한도 초과 | `202`(본문 없음) | BR-52, AC-74, AC-76 |
| 링크(EP-12, EP-13, EP-15, EP-16) | 만료 / 사용됨 / 대체됨 / 인증 시점 이메일 사용 중 / 다른 용도 / 형식 틀림 | `400 LINK_INVALID` | Q-107, Q-163 |
| 공유 대상(EP-60, EP-61) | 없음 / 탈퇴 / 인증 대기 / 부분 입력 / 이메일 입력 | `404 SHARE_TARGET_NOT_FOUND` | BR-30, Q-89, AC-51, AC-72 |
| 자원(일정, 카테고리, 공유 요청, 공유 관계) | 없음 / 남의 것 / 공유 범위 밖 / 공유받았지만 변경 시도 | `404 <자원>_NOT_FOUND` | Q-94, NFR-26, AC-27, AC-37 |
| 필터 값(EP-40, EP-50) | 없는 ID / 철회된 공유자 / 남의 카테고리 | 빼고 적용, `meta.ignoredFilters` | Q-216 |

- 계정 존재와 무관한 IP 제한 `429 RATE_LIMITED`는 어느 경우에나 같은 기준이라 비노출을 해치지 않는다(Q-132). 회원 요청 제한(Q-224)도 요청한 회원 기준으로만 세고 대상 조회 전에 판정하므로 같다.
- 로그인 식별자 거부(EP-10)와 공유 대상 찾기의 "찾음"은 의도적으로 존재를 알린다(BR-54의 근거: 로그인 식별자는 BR-30으로도 알 수 있음).

---

## 3. 리소스와 엔드포인트 목록

### 3.1 리소스

| 리소스 | 도메인 모델 | 식별 | 접근 주체 |
|---|---|---|---|
| 세션 `auth/sessions` | (토큰 세션, ADR-10) | `current` | 로그인한 회원 본인 |
| 가입 `signups` | Member(PENDING_VERIFICATION), SignupVerification | 없음(로그인 식별자 + 비밀번호, 링크 값) | 방문자 |
| 이메일 변경 `me/email-changes`, `email-changes` | EmailChange | 링크 값 | 회원 본인 / 링크를 가진 사람 |
| 비밀번호 재설정 `password-resets` | PasswordReset, PasswordResetLink | 링크 값 | 방문자 |
| 내 정보 `me` | Member | 토큰의 회원 | 회원 본인(BR-03) |
| 카테고리 `categories` | Category | UUID | 소유자(BR-12) |
| 일정 `schedules` | Schedule, RecurrenceRule, Completion, Occurrence | UUID, 회차는 회차 시작 일자 | 소유자(변경), 소유자와 ACTIVE 공유의 요청자(조회, BR-40) |
| 캘린더 회차 `calendar/occurrences` | Occurrence | (일정 ID, 회차 시작 일자) | 같음 |
| 조회 필터 선택지 `schedule-filters` | ScheduleFilter, SharerFilter, CategoryFilter | 없음 | 회원 본인 |
| 공유 대상 `share-targets` | Member(ACTIVE) | 로그인 식별자 | 회원(BR-30) |
| 공유 요청 `share-requests` | ShareRequest | UUID | 요청자, 공유자 |
| 공유 관계 `shares` | Share, ShareScope | UUID | 요청자, 공유자(철회 기록은 요청자만, Q-89) |

### 3.2 엔드포인트

"인증": **불필요** = 방문자 가능, **AT** = Access Token 필요, **쿠키** = Refresh Token 쿠키 필요.

**인증·세션(EP-0x)**

| ID | 메서드 | 경로 | 설명 | 인증 | UC | FR | SCR |
|---|---|---|---|---|---|---|---|
| EP-01 | POST | `/auth/sessions` | 로그인(토큰 발급) | 불필요 | UC-02, UC-21 | FR-02, FR-03 | SCR-01 |
| EP-02 | POST | `/auth/sessions/current/refresh` | 토큰 갱신(회전) | 쿠키 | UC-02 | FR-03 | 공통(SCR-01로 이동) |
| EP-03 | DELETE | `/auth/sessions/current` | 로그아웃(현재 세션) | 쿠키 | UC-02 | FR-03 | SCR-16, 사용자 메뉴 |

**가입·인증 메일·비밀번호 재설정(EP-1x)**

| ID | 메서드 | 경로 | 설명 | 인증 | UC | FR | SCR |
|---|---|---|---|---|---|---|---|
| EP-10 | POST | `/signups` | 회원 가입 | 불필요 | UC-01 | FR-01, FR-08 | SCR-02 |
| EP-11 | POST | `/signups/verification-emails` | 가입 인증 메일 다시 보내기 | 불필요 | UC-21 | FR-02, FR-08 | SCR-03 |
| EP-12 | POST | `/signups/verifications` | 가입 인증(링크) | 불필요 | UC-21 | FR-08 | SCR-04 |
| EP-13 | POST | `/email-changes/verifications` | 이메일 변경 인증(링크) | 불필요 | UC-23 | FR-04, FR-08 | SCR-04 |
| EP-14 | POST | `/password-resets` | 비밀번호 재설정 요청 | 불필요 | UC-24 | FR-09 | SCR-05 |
| EP-15 | POST | `/password-resets/token-checks` | 재설정 링크 확인(소모하지 않음) | 불필요 | UC-24 | FR-09 | SCR-06 |
| EP-16 | POST | `/password-resets/completions` | 새 비밀번호 설정 | 불필요 | UC-24 | FR-09 | SCR-06 |

**내 정보(EP-2x)**

| ID | 메서드 | 경로 | 설명 | 인증 | UC | FR | SCR |
|---|---|---|---|---|---|---|---|
| EP-20 | GET | `/me` | 내 정보 조회 | AT | UC-03 | FR-04, FR-28 | SCR-16, 공통(시간대 불일치 띠) |
| EP-21 | PATCH | `/me` | 표시 이름·시간대 수정 | AT | UC-03 | FR-04, FR-28 | SCR-16 |
| EP-22 | PUT | `/me/password` | 비밀번호 변경 | AT | UC-03 | FR-05 | SCR-17 |
| EP-23 | POST | `/me/email-changes` | 이메일 변경 요청 | AT | UC-23 | FR-04, FR-08 | SCR-17 |
| EP-24 | POST | `/me/withdrawal` | 회원 탈퇴 | AT | UC-04 | FR-06 | SCR-17 |
| EP-25 | GET | `/time-zones` | 지원 시간대 목록 | AT | UC-03 | FR-28 | SCR-16 |

**카테고리(EP-3x)**

| ID | 메서드 | 경로 | 설명 | 인증 | UC | FR | SCR |
|---|---|---|---|---|---|---|---|
| EP-30 | GET | `/categories` | 내 카테고리 목록 | AT | UC-05~UC-07 | FR-10 | SCR-11, SCR-10, SCR-13 |
| EP-31 | POST | `/categories` | 카테고리 추가 | AT | UC-05 | FR-11 | SCR-11 |
| EP-32 | PATCH | `/categories/{categoryId}` | 이름 수정 | AT | UC-06 | FR-12 | SCR-11 |
| EP-33 | GET | `/categories/{categoryId}/deletion-impact` | 삭제 영향 조회 | AT | UC-07 | FR-13 | SCR-11 |
| EP-34 | DELETE | `/categories/{categoryId}` | 카테고리 삭제 | AT | UC-07 | FR-13 | SCR-11 |

**일정(EP-4x)**

| ID | 메서드 | 경로 | 설명 | 인증 | UC | FR | SCR |
|---|---|---|---|---|---|---|---|
| EP-40 | GET | `/schedules` | 일정 목록(필터, 정렬, 100건) | AT | UC-12 | FR-27, FR-29~FR-35, FR-42 | SCR-08 |
| EP-41 | POST | `/schedules` | 일정 등록 | AT | UC-08 | FR-20, FR-21 | SCR-10 |
| EP-42 | POST | `/schedules/validations` | 등록 검증 전용(저장 안 함) | AT | UC-08 | FR-20, FR-21 | SCR-10 |
| EP-43 | GET | `/schedules/{scheduleId}` | 일정 상세(반복은 회차) | AT | UC-09, UC-11~UC-13 | FR-22, FR-27, FR-29 | SCR-09, SCR-10 |
| EP-44 | PUT | `/schedules/{scheduleId}` | 일정 수정(반복은 전체) | AT | UC-09 | FR-21, FR-23 | SCR-10 |
| EP-45 | POST | `/schedules/{scheduleId}/validations` | 수정 검증 전용(저장 안 함) | AT | UC-09 | FR-21, FR-23 | SCR-10 |
| EP-46 | DELETE | `/schedules/{scheduleId}` | 일정 삭제 | AT | UC-09 | FR-24 | SCR-09 |
| EP-47 | POST | `/schedules/{scheduleId}/reschedule` | 드래그 이동 | AT | UC-10 | FR-25 | SCR-07 |
| EP-48 | PUT | `/schedules/{scheduleId}/completion` | 단일 일정 완료 표시·해제 | AT | UC-11 | FR-26 | SCR-09 |
| EP-49 | PUT | `/schedules/{scheduleId}/occurrences/{occurrenceStartDate}/completion` | 반복 회차 완료 표시·해제 | AT | UC-11 | FR-26 | SCR-09 |

**캘린더·필터(EP-5x)**

| ID | 메서드 | 경로 | 설명 | 인증 | UC | FR | SCR |
|---|---|---|---|---|---|---|---|
| EP-50 | GET | `/calendar/occurrences` | 캘린더 회차 조회(펼침) | AT | UC-13 | FR-27~FR-29, FR-35, FR-40~FR-43 | SCR-07 |
| EP-51 | GET | `/schedule-filters` | 공유자·카테고리 필터 선택지 | AT | UC-12, UC-13 | FR-31, FR-32, FR-43 | SCR-07, SCR-08 |

**공유 요청(EP-6x)**

| ID | 메서드 | 경로 | 설명 | 인증 | UC | FR | SCR |
|---|---|---|---|---|---|---|---|
| EP-60 | GET | `/share-targets/{loginId}` | 공유 대상 찾기(정확 일치) | AT | UC-14 | FR-50 | SCR-12 |
| EP-61 | POST | `/share-requests` | 공유 요청 | AT | UC-14 | FR-51 | SCR-12 |
| EP-62 | GET | `/share-requests/sent` | 보낸 요청 목록(100건) | AT | UC-14~UC-18 | FR-52, FR-56 | SCR-14 |
| EP-63 | GET | `/share-requests/received` | 받은 대기 요청 목록 | AT | UC-16, UC-17 | FR-52, FR-54, FR-56 | SCR-13 |
| EP-64 | GET | `/share-requests/received/count` | 받은 대기 요청 건수 | AT | UC-16 | FR-52 | 공통(공유 배지, 안내 띠), SCR-13 |
| EP-65 | POST | `/share-requests/{shareRequestId}/approval` | 승인 | AT | UC-16 | FR-54, FR-56 | SCR-13 |
| EP-66 | POST | `/share-requests/{shareRequestId}/rejection` | 거절 | AT | UC-17 | FR-55, FR-56 | SCR-13 |
| EP-67 | POST | `/share-requests/{shareRequestId}/cancellation` | 요청 취소(요청자) | AT | UC-15 | FR-53, FR-56 | SCR-14 |

**공유 관계(EP-7x)**

| ID | 메서드 | 경로 | 설명 | 인증 | UC | FR | SCR |
|---|---|---|---|---|---|---|---|
| EP-70 | GET | `/shares` | 공유받는 중·공유 중·철회 기록 | AT | UC-19, UC-20 | FR-57 | SCR-15 |
| EP-71 | POST | `/shares/{shareId}/cancellation` | 공유 취소(공유자) | AT | UC-19 | FR-58 | SCR-15 |
| EP-72 | POST | `/shares/{shareId}/release` | 공유 해제(요청자) | AT | UC-20 | FR-59 | SCR-15 |

---

## 4. 엔드포인트 상세

- 공통 오류(모든 엔드포인트에 해당하며 표에서 생략): `400 MALFORMED_REQUEST`, `403 CSRF_REJECTED`(변경 메서드), `401 UNAUTHENTICATED`(AT 필요한 것), `409 CONCURRENT_MODIFICATION`(변경), `500 INTERNAL_ERROR`. IP 제한 대상과 AT가 필요한 모든 엔드포인트(2.9절)는 `429 RATE_LIMITED`도 있다(Q-132, Q-224).
- 예시의 회원: 민호(`minho_kim`, '김민호', Asia/Seoul), 지수(`jisu_lee`, '이지수', America/New_York), 도윤(`doyun_han`, '한도윤', Asia/Seoul). 사용자 시나리오·와이어프레임과 같은 값이다.

### 4.1 인증·세션

#### EP-01 `POST /auth/sessions` 로그인
- 목적: 활성 회원에게 Access Token과 Refresh Token 쿠키를 발급한다. 인증 대기 가입은 토큰 없이 인증 필요를 알린다(BR-01, BR-09, Q-107).
- 요청 본문

| 필드 | 형식 | 필수 | 설명 |
|---|---|---|---|
| loginId | string | O | 앞뒤 공백 제거. 빈 값만 검사하고 형식은 검사하지 않는다(와이어프레임 SCR-01 ①) |
| password | string | O | |

```json
{ "loginId": "jisu_lee", "password": "seoulNY2027" }
```
- 응답 `200` TokenResponse + `Set-Cookie: __Secure-tc_rt=...`

```json
{
  "accessToken": "eyJhbGciOiJIUzI1NiIsImtpZCI6ImsxIn0...",
  "tokenType": "Bearer",
  "expiresIn": 900,
  "member": {
    "id": "01a248a6-7c03-7d55-b4c6-6e0f4c8a3d03",
    "loginId": "jisu_lee",
    "email": "jisu@example.com",
    "displayName": "이지수",
    "timeZone": "America/New_York"
  }
}
```
- 오류

| 상태 | 코드 | 조건 | 규칙 |
|---|---|---|---|
| 422 | VALIDATION_FAILED | loginId·password 빈 값(`REQUIRED`) | - |
| 429 | LOGIN_LOCKED | 그 식별자 문자열이 잠금 중(비밀번호 확인 전에 판정, 올바른 비밀번호도 거부) | NFR-22, Q-81, Q-209 |
| 403 | EMAIL_VERIFICATION_REQUIRED | 기한 안의 인증 대기 가입 + 올바른 비밀번호. 확장 필드 `loginId`, `email`(그 가입에 입력한 값 그대로) | BR-09, Q-107, Q-115 |
| 401 | INVALID_CREDENTIALS | 그 밖의 모든 실패(2.11절). 실패 수 1 증가, 5회째에 잠금 시작 | NFR-22 |

```json
{
  "type": "urn:tcalendar:error:EMAIL_VERIFICATION_REQUIRED",
  "title": "Email verification required",
  "status": 403,
  "code": "EMAIL_VERIFICATION_REQUIRED",
  "instance": "/api/v1/auth/sessions",
  "requestId": "01a24f0e-5b3c-7d21-9e44-6a1f0c2b7d91",
  "loginId": "doyun_h",
  "email": "Doyun@Example.com"
}
```
- 올바른 비밀번호(활성, 인증 대기)는 그 식별자의 연속 실패 수를 0으로 되돌린다. 비밀번호 재설정 완료(EP-16)도 잠금을 푼다(Q-97).
- 관련 AC: AC-04, AC-70, AC-77, AC-84

#### EP-02 `POST /auth/sessions/current/refresh` 토큰 갱신
- 목적: Refresh Token 쿠키로 새 Access Token을 받고 Refresh Token을 회전한다(NFR-23, Q-78).
- 요청: 본문 없음. 쿠키 `__Secure-tc_rt`, `Origin`, `X-TCalendar-CSRF: 1` 필수.
- 응답 `200` TokenResponse(EP-01과 같은 모양) + `Set-Cookie` 새 쿠키. 새 탭은 이 응답의 `member`로 시작한다.
- 오류

| 상태 | 코드 | 조건 | 규칙 |
|---|---|---|---|
| 401 | REFRESH_TOKEN_INVALID | 쿠키 없음, 만료, 폐기(로그아웃·비밀번호 변경·재설정·탈퇴), 이미 회전된 토큰(그 세션 전체 폐기). 응답에 쿠키 삭제 `Set-Cookie` | NFR-23, NFR-25, Q-78, Q-79 |

- 관련 AC: AC-05, AC-06, AC-09, AC-77

#### EP-03 `DELETE /auth/sessions/current` 로그아웃
- 목적: 현재 세션의 Refresh Token만 폐기한다(Q-79).
- 요청: 본문 없음. 쿠키, `Origin`, `X-TCalendar-CSRF` 필수. Access Token은 없어도 된다(만료 뒤에도 로그아웃 가능).
- 응답 `204` + 쿠키 삭제 `Set-Cookie`. 쿠키가 없거나 이미 무효여도 `204`다.
- 관련 AC: AC-06

### 4.2 가입·인증 메일·비밀번호 재설정

#### EP-10 `POST /signups` 회원 가입
- 목적: 인증 대기 가입을 만들고 가입 인증 메일(또는 이미 가입된 이메일 안내 메일)을 등록한다(UC-01, BR-09, BR-54).
- 요청 본문

| 필드 | 형식 | 필수 | 설명 |
|---|---|---|---|
| loginId | string | O | 4~20자, 영문 소문자·숫자·밑줄(Q-82) |
| email | string | O | 앞뒤 공백 제거 후 최대 254자, 기본 형식(Q-104). 대소문자 그대로 저장 |
| password | string | O | 8~64자, 영문자·숫자 각 1자 이상, 로그인 식별자와 다름(Q-80) |
| displayName | string | O | 앞뒤 공백 제거 후 1~30자(BR-03, Q-85) |
| timeZone | string | X | 브라우저 `Intl` 시간대. 없거나 지원하지 않으면 UTC로 정한다(오류 아님, Q-83, Q-136) |

```json
{
  "loginId": "doyun_h",
  "email": "Doyun@Example.com",
  "password": "design2027",
  "displayName": "한도윤",
  "timeZone": "Asia/Seoul"
}
```
- 응답 `202`. 이메일 사용 여부와 관계없이 같은 모양(2.11절).

| 필드 | 설명 |
|---|---|
| loginId | 가입한 로그인 식별자(SCR-03 ⑤를 채움) |
| email | 입력한 이메일(앞뒤 공백만 제거, 대소문자 그대로, Q-115) |
| timeZone | 적용된 시간대(UTC로 바뀌었으면 화면이 SCR-02 ⑥ 안내를 보인다) |

```json
{ "loginId": "doyun_h", "email": "Doyun@Example.com", "timeZone": "Asia/Seoul" }
```
- 오류

| 상태 | 코드 | 조건 | 규칙 |
|---|---|---|---|
| 422 | VALIDATION_FAILED | 필수·형식·길이·비밀번호 정책(`REQUIRED`, `FORMAT_INVALID`, `LENGTH_OUT_OF_RANGE`, `PASSWORD_POLICY_VIOLATION`, `PASSWORD_SAME_AS_LOGIN_ID`). 이때는 식별자 사용 여부를 검사하지 않는다 | BR-01, BR-03, Q-80, Q-82, Q-104 |
| 409 | LOGIN_ID_UNAVAILABLE | 형식은 맞고 식별자를 활성·기한 안 인증 대기·탈퇴 회원이 씀. `errors: [{"field": "loginId", "code": "LOGIN_ID_UNAVAILABLE"}]` | BR-02, BR-50 |

- 관련 AC: AC-01~AC-03, AC-66, AC-69, AC-73, AC-82, AC-84

#### EP-11 `POST /signups/verification-emails` 가입 인증 메일 다시 보내기
- 목적: 인증 대기 가입이 인증 메일을 다시 받는다. 본인 확인은 로그인 식별자 + 비밀번호다(와이어프레임 Q-162, [결정] Q-208).
- 요청 본문: `loginId`(필수), `password`(필수)

```json
{ "loginId": "doyun_h", "password": "design2027" }
```
- 응답 `202`. 이전 링크를 무효로 하고 그 시점의 이메일 사용 여부로 인증 메일 또는 안내 메일을 등록한다(BR-09, BR-54, Q-108). 본문은 그 가입에 입력한 이메일(SCR-04에서 온 경우 SCR-03 ②에 표시).

```json
{ "email": "Doyun@Example.com" }
```
- 오류(판정 순서대로)

| 상태 | 코드 | 조건 | 규칙 |
|---|---|---|---|
| 422 | VALIDATION_FAILED | 빈 값 | - |
| 429 | LOGIN_LOCKED | 그 식별자 문자열이 잠금 중(EP-01과 같은 계수) | Q-209 |
| 401 | INVALID_CREDENTIALS | 비밀번호 틀림, 없는 식별자, 탈퇴, 기한 지난 가입. 로그인 실패 수 1 증가 | NFR-22, BR-50, Q-208 |
| 409 | ALREADY_VERIFIED | 활성 회원 + 올바른 비밀번호 | Q-162, Q-208 |
| 429 | EMAIL_REQUEST_LIMITED | 가입당 최근 60분 3회 도달(메일 없음, 같은 방식으로 셈) | Q-106, Q-110 |

- 관련 AC: AC-68, AC-70, AC-85

#### EP-12 `POST /signups/verifications` 가입 인증
- 목적: 가입 인증 링크로 인증 대기 가입을 활성 회원으로 만든다. '기본' 카테고리가 생긴다(BR-09, BR-10).
- 요청 본문: `token`(string, 필수, 프래그먼트에서 읽은 링크 값)

```json
{ "token": "q3V9mJ0b7Zk1xR8fT2nYc4LwHs6pAe5u" }
```
- 응답 `204`. 토큰·쿠키를 발급하지 않는다(Q-114). 로그인 상태였어도 바뀌지 않는다.
- 오류: `400 LINK_INVALID`(만료, 사용됨, 다시 보내기로 대체됨, 가입 기한 지남, 인증 시점에 다른 활성 회원이 그 이메일 사용, 다른 용도 링크, BR-08, BR-09, BR-50, Q-163). 가입은 인증 대기로 남는다.
- 관련 AC: AC-01, AC-67, AC-68, AC-85

#### EP-13 `POST /email-changes/verifications` 이메일 변경 인증
- 목적: 새 주소로 간 링크로 회원 이메일을 바꾼다(BR-51). 로그인 없이도 열 수 있다(SCR-04).
- 요청 본문: `token`(필수). 예시는 EP-12와 같다.
- 응답 `204`. 로그인 상태이면 화면은 EP-20을 다시 불러 SCR-16으로 간다.
- 오류: `400 LINK_INVALID`(만료, 사용됨, 새 변경 요청으로 대체됨, 인증 시점에 다른 활성 회원이 새 주소 사용, 회원 탈퇴, 다른 용도, BR-08, BR-51, Q-109, Q-163). 이메일은 기존 주소로 남는다.
- 관련 AC: AC-71

#### EP-14 `POST /password-resets` 비밀번호 재설정 요청
- 목적: 로그인 식별자 또는 이메일로 재설정 링크를 요청한다(BR-52).
- 요청 본문: `loginIdOrEmail`(string, 필수). `@`가 있으면 이메일(대소문자 무시), 없으면 로그인 식별자로 찾는다(Q-82). 빈 값만 검사한다.

```json
{ "loginIdOrEmail": "kim@example.com" }
```
- 응답 `202`, 본문 없음. 해당 활성 회원이 있고 계정당 한도 안이면 이전 링크를 무효로 하고 재설정 메일을 등록한다(BR-53, Q-106). 그 밖의 모든 경우도 같은 응답이다(2.11절).
- 오류: `422 VALIDATION_FAILED`(빈 값), `429 RATE_LIMITED`(IP).
- 관련 AC: AC-74, AC-76

#### EP-15 `POST /password-resets/token-checks` 재설정 링크 확인
- 목적: SCR-06을 열 때 링크가 쓸 수 있는지 미리 확인한다. 링크를 소모하지 않는다(Q-207).
- 요청 본문: `token`(필수)
- 응답 `204`(쓸 수 있음). 오류 `400 LINK_INVALID`(만료, 사용됨, 새 요청으로 대체됨, 회원 탈퇴, BR-53). 화면은 상태 B로 바꾼다.
- 관련 AC: AC-75

#### EP-16 `POST /password-resets/completions` 새 비밀번호 설정
- 목적: 유효한 재설정 링크로 비밀번호를 바꾼다. 모든 세션 폐기, 로그인 잠금 해제(Q-79, Q-97).
- 요청 본문

| 필드 | 형식 | 필수 | 설명 |
|---|---|---|---|
| token | string | O | 링크 값 |
| newPassword | string | O | Q-80 정책(그 회원의 로그인 식별자와 다름) |

```json
{ "token": "Zp7Kd2WqLx9Bn4Vt1Rm8Yc3Hf6Js0Ga5", "newPassword": "newSeoul2027" }
```
- 응답 `204` + 쿠키 삭제 `Set-Cookie`. 토큰을 발급하지 않는다(Q-107).
- 오류(판정 순서대로)

| 상태 | 코드 | 조건 | 규칙 |
|---|---|---|---|
| 400 | LINK_INVALID | 링크를 쓸 수 없음(제출 시점 판정이 최종) | BR-53, Q-207 |
| 422 | VALIDATION_FAILED | 새 비밀번호 정책 위반. 링크는 소모되지 않아 30분 안에서 다시 제출할 수 있다 | Q-80, Q-107 |

- 관련 AC: AC-75, AC-77

### 4.3 내 정보

#### EP-20 `GET /me` 내 정보 조회
- 목적: 회원 정보 화면과 시간대 불일치 안내(Q-84, 이름 비교 Q-136)에 쓴다. 본인 것만 있다(BR-03).
- 요청: 없음. 응답 `200` Member(2.4절)

```json
{
  "id": "01a248a6-7c03-7d55-b4c6-6e0f4c8a3d03",
  "loginId": "jisu_lee",
  "email": "jisu@example.com",
  "displayName": "이지수",
  "timeZone": "America/New_York"
}
```
- 다른 회원의 정보를 조회하는 API는 없다(AC-07).
- 관련 AC: AC-07, AC-36, AC-71, AC-83

#### EP-21 `PATCH /me` 표시 이름·시간대 수정
- 요청 본문(보낸 필드만 바꾼다): `displayName`(1~30자), `timeZone`(IANA, 지원 이름)

```json
{ "timeZone": "Asia/Seoul" }
```
- 응답 `200` Member. 시간대가 바뀌면 이후 모든 조회가 새 시간대로 계산된다(BR-06, Q-138).
- 오류: `422 VALIDATION_FAILED`(`displayName`: `REQUIRED`·`LENGTH_OUT_OF_RANGE`, `timeZone`: `TIME_ZONE_UNSUPPORTED`. 가입과 달리 UTC로 바꾸지 않고 거부한다). 이메일·로그인 식별자 필드는 무시한다.
- 관련 AC: AC-07, AC-08

#### EP-22 `PUT /me/password` 비밀번호 변경
- 요청 본문: `currentPassword`(필수), `newPassword`(필수, Q-80)

```json
{ "currentPassword": "seoulNY2027", "newPassword": "seoulNY2028" }
```
- 응답 `200` TokenResponse + `Set-Cookie` 새 쿠키. 다른 세션의 Refresh Token은 모두 폐기하고, 현재 세션은 새 토큰으로 유지한다(Q-79, PRD 8.2절).
- 오류(판정 순서대로)

| 상태 | 코드 | 조건 | 규칙 |
|---|---|---|---|
| 422 | VALIDATION_FAILED | `currentPassword`·`newPassword` 빈 값(`REQUIRED`) | - |
| 429 | CURRENT_PASSWORD_LOCKED | 재확인 잠금 중(현재 비밀번호 확인 전에 판정, 올바른 비밀번호도 거부). `retryAfterSeconds` | Q-223 |
| 403 | CURRENT_PASSWORD_INCORRECT | 현재 비밀번호 틀림(변경 거부). 재확인 실패 수 1 증가, 5회째에 잠금 시작 | Q-223 |
| 422 | VALIDATION_FAILED | 새 비밀번호 정책 위반(`PASSWORD_POLICY_VIOLATION`, `PASSWORD_SAME_AS_LOGIN_ID`). 현재 비밀번호는 맞았으므로 실패 수는 0으로 | Q-80 |

- 관련 AC: AC-09

#### EP-23 `POST /me/email-changes` 이메일 변경 요청
- 요청 본문: `newEmail`(필수, Q-104), `currentPassword`(필수, Q-107)

```json
{ "newEmail": "new@example.com", "currentPassword": "seoulNY2027" }
```
- 응답 `202`, 본문 없음. 이전 변경 요청의 링크는 결과와 관계없이 무효가 된다(BR-51, Q-109). 새 주소를 다른 활성 회원이 쓰면 변경 대기를 만들지 않고 안내 메일을 등록한다(BR-54). 두 경우 응답이 같다.
- 오류(판정 순서대로)

| 상태 | 코드 | 조건 | 규칙 |
|---|---|---|---|
| 422 | VALIDATION_FAILED | `newEmail` 필수·형식·길이 | Q-104 |
| 429 | CURRENT_PASSWORD_LOCKED | 재확인 잠금 중(현재 비밀번호 확인 전에 판정). `retryAfterSeconds` | Q-223 |
| 403 | CURRENT_PASSWORD_INCORRECT | 현재 비밀번호 틀림. 시간당 3회 한도에는 세지 않고 재확인 실패 수에 1 더함 | Q-107, Q-223 |
| 429 | EMAIL_REQUEST_LIMITED | 회원당 최근 60분 3회 도달(사용 중 주소 요청도 1회) | Q-106, Q-110 |

- 관련 AC: AC-71, AC-83

#### EP-24 `POST /me/withdrawal` 회원 탈퇴
- 요청 본문: `password`(필수, Q-92)

```json
{ "password": "seoulNY2027" }
```
- 응답 `204` + 쿠키 삭제 `Set-Cookie`. BR-07의 연쇄 처리와 모든 Refresh Token 폐기가 한 트랜잭션이다. 이후 그 회원의 Access Token은 `401 UNAUTHENTICATED`다(NFR-25).
- 오류(판정 순서대로): `422 VALIDATION_FAILED`(빈 값), `429 CURRENT_PASSWORD_LOCKED`(재확인 잠금 중, 비밀번호 확인 전에 판정, Q-223), `403 CURRENT_PASSWORD_INCORRECT`(탈퇴하지 않음, 재확인 실패 수 1 증가, Q-223).
- 관련 AC: AC-10, AC-73

#### EP-25 `GET /time-zones` 지원 시간대 목록 [결정] Q-211
- 목적: SCR-16 ⑤의 시간대 선택지. 서버 내장 tzdata의 대표 이름(별칭 제외, `Local` 제외)을 이름순으로 준다. 입력은 별칭도 받는다(Q-136).
- 응답 `200` `{"items": [string]}`. 정적 자료라 `Cache-Control: private, max-age=86400`(2.1절의 `no-store` 예외)로 둔다.

```json
{ "items": ["Africa/Abidjan", "America/New_York", "Asia/Seoul", "Europe/London", "UTC"] }
```
- 관련 AC: AC-08, AC-36

### 4.4 카테고리

**Category**(EP-30~EP-32 응답): `id`, `name`(입력 대소문자 그대로), `initial`(첫 사용자 인지 문자, BR-17, Q-85), `isDefault`(boolean), `scheduleCount`(소속 일정 수, SCR-11 ④).

#### EP-30 `GET /categories` 내 카테고리 목록
- 응답 `200` `{"items": [Category]}`. '기본'이 맨 앞, 나머지는 만든 순서다. 공유받은 카테고리는 없다(EP-51 참조).

```json
{
  "items": [
    { "id": "01a248a7-1a03-7142-bd54-a23d80ce7113", "name": "기본", "initial": "기", "isDefault": true, "scheduleCount": 1 },
    { "id": "01a248a7-1a01-7f22-9b32-801b6eac5f11", "name": "출장", "initial": "출", "isDefault": false, "scheduleCount": 2 },
    { "id": "01a248a7-1a02-7031-ac43-912c7fbd6012", "name": "교육", "initial": "교", "isDefault": false, "scheduleCount": 4 },
    { "id": "01a248a7-1a04-7253-8e65-b34e91df8214", "name": "개인", "initial": "개", "isDefault": false, "scheduleCount": 0 }
  ]
}
```
- 관련 AC: AC-12

#### EP-31 `POST /categories` 카테고리 추가
- 요청 본문: `name`(필수, 앞뒤 공백 제거 후 1~20자, BR-13)

```json
{ "name": "  Study  " }
```
- 응답 `201`, `Location: /api/v1/categories/{id}`, 본문 Category(`"name": "Study"`).
- 오류: `422 VALIDATION_FAILED`(`REQUIRED`, `LENGTH_OUT_OF_RANGE`), `409 CATEGORY_NAME_DUPLICATE`(대소문자 무시, '기본' 포함, `errors`에 `name` 필드, BR-14).
- 관련 AC: AC-13, AC-14

#### EP-32 `PATCH /categories/{categoryId}` 이름 수정
- 요청 본문: `name`(필수). 자기 자신과만 같은 이름(대소문자만 변경)은 허용한다(Q-85).

```json
{ "name": "Work" }
```
- 응답 `200` Category(`initial` 재계산, BR-17).
- 오류: `404 CATEGORY_NOT_FOUND`, `422 DEFAULT_CATEGORY_PROTECTED`(BR-10), `422 VALIDATION_FAILED`, `409 CATEGORY_NAME_DUPLICATE`.
- 관련 AC: AC-12, AC-15

#### EP-33 `GET /categories/{categoryId}/deletion-impact` 삭제 영향 조회
- 목적: 삭제 확인 대화상자(와이어프레임 6.1절, Q-92)의 안내 값을 준다. 조회 시점 기준이며 삭제(EP-34)는 다시 확인을 요구하지 않는다(Q-139의 대상 아님).
- 응답 `200`

| 필드 | 설명 |
|---|---|
| categoryId, name | 대상 |
| movedScheduleCount | '기본'으로 옮겨질 일정 수(BR-15) |
| shareImpacts[] | 이 카테고리를 범위에 둔 ACTIVE 공유: `shareId`, `requester`(MemberRef, 표시 이름·로그인 식별자), `result`(`SCOPE_REDUCED` 또는 `REVOKED`), `remainingScope`(CategoryRef 배열, `REVOKED`면 빈 배열)(BR-16, BR-47) |
| defaultCategorySharedWith[] | '기본'을 범위에 둔 ACTIVE 공유의 요청자(MemberRef). 옮겨진 일정이 그 사람에게 보이게 됨(AC-17) |

```json
{
  "categoryId": "01a248a7-1a02-7031-ac43-912c7fbd6012",
  "name": "교육",
  "movedScheduleCount": 4,
  "shareImpacts": [
    {
      "shareId": "01a24c30-6003-7fde-99ee-a237d0ce17fd",
      "requester": { "displayName": "이지수", "loginId": "jisu_lee", "withdrawn": false },
      "result": "SCOPE_REDUCED",
      "remainingScope": [ { "id": "01a248a7-1a01-7f22-9b32-801b6eac5f11", "name": "출장", "initial": "출" } ]
    },
    {
      "shareId": "01a24c30-6004-70ef-aaff-b348e1df280e",
      "requester": { "displayName": "한도윤", "loginId": "doyun_han", "withdrawn": false },
      "result": "REVOKED",
      "remainingScope": []
    }
  ],
  "defaultCategorySharedWith": []
}
```
- 오류: `404 CATEGORY_NOT_FOUND`, `422 DEFAULT_CATEGORY_PROTECTED`.
- 관련 AC: AC-16, AC-17

#### EP-34 `DELETE /categories/{categoryId}` 카테고리 삭제
- 응답 `204`. 소속 일정은 '기본'으로 옮기고, 공유 범위에서 빼며, 범위가 비면 철회(`SCOPE_EMPTIED`)한다(BR-15, BR-16, BR-47). 상대방에게는 다음 조회부터 보인다(Q-90).
- 오류: `404 CATEGORY_NOT_FOUND`, `422 DEFAULT_CATEGORY_PROTECTED`.
- 관련 AC: AC-12, AC-16, AC-17

### 4.5 일정

**ScheduleInput**(EP-41, EP-42, EP-44, EP-45 요청)

| 필드 | 형식 | 필수 | 설명 |
|---|---|---|---|
| categoryId | UUID 또는 null | X | 내 카테고리. null이면 '기본'(BR-11). 남의 것·없는 것은 `UNKNOWN_CATEGORY` |
| title | string | O | 앞뒤 공백 제거 후 1~100자(BR-21, Q-85) |
| memo | string 또는 null | X | 최대 1,000자(BR-21) |
| period | PeriodInput | O | 2.4절. 소유자 시간대의 현지 값 |
| recurrence | Recurrence 또는 null | X | 2.4절(BR-28) |
| confirmedClearedCompletionCount | integer | X | EP-44만. 화면이 확인받은 "지워질 완료 기록 수"(6.5절, Q-206) |

**ScheduleSummary**(EP-40 항목): `id`, `title`, `access`(ScheduleAccess), `owner`(OwnerRef, 내 일정이면 null), `category`(CategoryRef), `period`(Period, 반복 일정은 첫 회차 = 일정 자체의 기간), `recurrence`(Recurrence 또는 null), `progressStatus`(단일은 BR-25, 반복은 전체 판정 BR-26).

**ScheduleDetail**(EP-41, EP-43, EP-44 응답)

| 필드 | 설명 |
|---|---|
| id, title, memo, access, owner, category, recurrence | ScheduleSummary와 같음. `memo`는 공유받은 일정에도 준다(FR-22) |
| period | 일정 자체의 기간(수정 화면의 입력값, 보는 회원 = 소유자 시간대) |
| occurrence | 반복 일정이면 보고 있는 회차 `{occurrenceStartDate, period, previousOccurrenceStartDate, nextOccurrenceStartDate}`(이전·다음이 없으면 null), 단일이면 null |
| completed | 단일 일정 또는 보고 있는 회차의 완료 여부(BR-24) |
| progressStatus | 단일 일정 또는 보고 있는 회차의 상태(BR-25) |

#### EP-40 `GET /schedules` 일정 목록
- 목적: SCR-08. 내 일정과 공유받은 일정을 1건씩(반복 일정 1건, BR-27) 필터·정렬해 100건씩 준다.
- 쿼리: 2.6절(`sharer`, `category`, `status`, `from`, `to`, `sort`, `cursor`). `status`는 반복 일정 전체 판정(BR-26)으로 적용한다.
- 응답 `200` `{"items": [ScheduleSummary], "nextCursor", "meta"}`. `meta`: `timeZone`(보는 회원 시간대), `asOf`, `sort`, `ignoredFilters`.

`GET /schedules?sort=startAsc` (지수, 현재 2027-01-11 08:00 뉴욕)

```json
{
  "items": [
    {
      "id": "01a24a10-3e00-7a01-8c11-d56a03f1a420",
      "title": "주간 1:1",
      "access": "OWNER",
      "owner": null,
      "category": { "id": "01a248a7-1a00-7e10-8a21-7f1a5d9b4e10", "name": "기본", "initial": "기" },
      "period": { "allDay": false, "start": "2027-01-06T10:00:00-05:00", "end": "2027-01-06T10:30:00-05:00", "startDate": null, "endDate": null },
      "recurrence": { "frequency": "WEEKLY", "weekdays": ["WED"], "end": { "type": "NONE", "untilDate": null } },
      "progressStatus": "IN_PROGRESS"
    },
    {
      "id": "01a24a10-3e01-7b12-9d22-e67b1402b531",
      "title": "부산 출장",
      "access": "SHARED_READ_ONLY",
      "owner": { "displayName": "김민호", "initial": "김" },
      "category": { "id": "01a248a7-1a01-7f22-9b32-801b6eac5f11", "name": "출장", "initial": null },
      "period": { "allDay": true, "start": null, "end": null, "startDate": "2027-01-12", "endDate": "2027-01-14" },
      "recurrence": null,
      "progressStatus": "NOT_STARTED"
    },
    {
      "id": "01a24a10-3e02-7c23-ae33-f78c2513c642",
      "title": "고객사 화상 회의",
      "access": "SHARED_READ_ONLY",
      "owner": { "displayName": "김민호", "initial": "김" },
      "category": { "id": "01a248a7-1a01-7f22-9b32-801b6eac5f11", "name": "출장", "initial": null },
      "period": { "allDay": false, "start": "2027-01-13T01:00:00-05:00", "end": "2027-01-13T02:00:00-05:00", "startDate": null, "endDate": null },
      "recurrence": null,
      "progressStatus": "NOT_STARTED"
    },
    {
      "id": "01a24a10-3e03-7d34-bf44-089d3624d753",
      "title": "NY 팀 주간 점검",
      "access": "OWNER",
      "owner": null,
      "category": { "id": "01a248a7-1a00-7e10-8a21-7f1a5d9b4e10", "name": "기본", "initial": "기" },
      "period": { "allDay": false, "start": "2027-01-20T09:00:00-05:00", "end": "2027-01-20T10:00:00-05:00", "startDate": null, "endDate": null },
      "recurrence": null,
      "progressStatus": "NOT_STARTED"
    }
  ],
  "nextCursor": null,
  "meta": { "timeZone": "America/New_York", "asOf": "2027-01-11T08:00:00-05:00", "sort": "startAsc", "ignoredFilters": { "sharer": [], "category": [] } }
}
```
- 오류: `422 VALIDATION_FAILED`(`from`·`to` 형식, 하나만 있음, `QUERY_PERIOD_INVALID`(from > to), 모르는 `status`·`sort` 값), `400 INVALID_CURSOR`.
- 관련 AC: AC-34, AC-39~AC-45, AC-78, AC-91~AC-93

#### EP-41 `POST /schedules` 일정 등록
- 요청 본문: ScheduleInput(`confirmedClearedCompletionCount` 없음). 수진(Asia/Seoul)의 SC-31 예:

```json
{
  "categoryId": "01a248a7-1a05-7364-9f76-c45fa2e09316",
  "title": "헬스 PT",
  "memo": null,
  "period": { "startDate": "2027-03-01", "startTime": "07:00", "endDate": "2027-03-01", "endTime": "08:00" },
  "recurrence": { "frequency": "WEEKLY", "weekdays": ["MON", "WED", "FRI"], "end": { "type": "NONE", "untilDate": null } }
}
```
- 응답 `201`, `Location`, 본문 ScheduleDetail(반복이면 `occurrence`는 Q-217의 기본 회차).
- 오류: `422 VALIDATION_FAILED`

| 필드 | 코드 | 조건 | 규칙 |
|---|---|---|---|
| title, memo | REQUIRED, LENGTH_OUT_OF_RANGE | 길이 | BR-21, Q-85 |
| categoryId | UNKNOWN_CATEGORY | 내 카테고리가 아님 | BR-12, Q-94 |
| period | TIME_PAIR_INCOMPLETE | 시각이 하나만 | BR-22 |
| period | START_AFTER_END | 시작 > 종료(DST로 정한 값 기준, `params.resolvedStart`·`resolvedEnd`) | BR-22, BR-61, Q-111 |
| recurrence.end.untilDate | RECURRENCE_UNTIL_BEFORE_START | 종료일 < 시작 일자 | BR-28, Q-70 |
| recurrence.weekdays | RECURRENCE_WEEKDAYS_INVALID | 매주인데 비었거나 시작일 요일 없음, 매주가 아닌데 값 있음 | BR-28, Q-88 |
| recurrence | RECURRENCE_OCCURRENCES_OVERLAP | 반복 규칙의 현지 시각으로 회차가 다음 회차와 겹침 | BR-28, Q-111 |

- 관련 AC: AC-18~AC-23, AC-87, AC-88

#### EP-42 `POST /schedules/validations` 등록 검증 전용
- 목적: 저장하지 않고 DST로 정해질 기간과 규칙 위반을 미리 계산한다(Q-112, 아키텍처 7.3절, [결정] Q-206). 화면은 입력이 바뀔 때 지연 호출한다.
- 요청 본문: ScheduleInput
- 응답 `200` ValidationResult(위반이 있어도 200)

| 필드 | 설명 |
|---|---|
| valid | 그대로 저장하면 성공하는지 |
| resolvedPeriod | BR-61로 정한 기간(반복은 첫 회차, Period). 날짜·시각 형식이 틀려 계산할 수 없으면 null |
| dstAdjustments[] | 없는 현지 시각이 바뀐 곳: `field`(`period.startTime`/`period.endTime`), `localDateTime`(입력, `YYYY-MM-DDTHH:mm`), `resolved`(응답 일시), `reason`(`NONEXISTENT_LOCAL_TIME` 또는 반복 회차의 종료가 시작과 같은 폭만큼 밀린 `SHIFTED_WITH_START`) |
| errors[] | EP-41의 필드 오류와 같은 구조 |
| clearedCompletionCount | 등록은 항상 0 |

뉴욕 회원, 2027-03-14 02:30 ~ 03:15 단일 일정(AC-87 셋째):

```json
{
  "valid": false,
  "resolvedPeriod": { "allDay": false, "start": "2027-03-14T03:30:00-04:00", "end": "2027-03-14T03:15:00-04:00", "startDate": null, "endDate": null },
  "dstAdjustments": [
    { "field": "period.startTime", "localDateTime": "2027-03-14T02:30", "resolved": "2027-03-14T03:30:00-04:00", "reason": "NONEXISTENT_LOCAL_TIME" }
  ],
  "errors": [
    { "field": "period", "code": "START_AFTER_END", "params": { "resolvedStart": "2027-03-14T03:30:00-04:00", "resolvedEnd": "2027-03-14T03:15:00-04:00" } }
  ],
  "clearedCompletionCount": 0
}
```
같은 회원, 2027-03-14 시작 매일 02:30 ~ 03:15 반복(AC-88 첫째)은 `valid: true`, `resolvedPeriod` 03:30 ~ 04:15(`-04:00`), `dstAdjustments`에 시작(`NONEXISTENT_LOCAL_TIME`)과 종료(`SHIFTED_WITH_START`, `2027-03-14T04:15:00-04:00`) 2건이다.
- 오류: 형식이 깨진 JSON만 `400 MALFORMED_REQUEST`.
- 관련 AC: AC-87, AC-88

#### EP-43 `GET /schedules/{scheduleId}` 일정 상세
- 목적: SCR-09와 수정 화면(SCR-10)의 입력값. 내 일정과 ACTIVE 공유 범위의 일정만 보인다(BR-40, BR-41).
- 쿼리: `occurrenceStartDate`(날짜, 반복 일정만. 없으면 [결정] Q-217의 기본 회차: 보는 회원 시간대로 오늘 00:00 이후 시작하는 첫 회차, 없으면 마지막 회차, Q-170). 회차 시작 일자는 소유자 시간대의 일자다(도메인 Occurrence).
- 응답 `200` ScheduleDetail. 민호(Asia/Seoul)가 2027-01-04(월) 09:30에 연 회차(와이어프레임 SCR-09):

`GET /schedules/01a24a10-3e04-7e45-8055-19ae4735e864?occurrenceStartDate=2027-01-04`

```json
{
  "id": "01a24a10-3e04-7e45-8055-19ae4735e864",
  "title": "주간 영업 회의",
  "memo": "영업 현황 공유",
  "access": "OWNER",
  "owner": null,
  "category": { "id": "01a248a7-1a03-7142-bd54-a23d80ce7113", "name": "기본", "initial": "기" },
  "period": { "allDay": false, "start": "2027-01-04T09:00:00+09:00", "end": "2027-01-04T10:00:00+09:00", "startDate": null, "endDate": null },
  "recurrence": { "frequency": "WEEKLY", "weekdays": ["MON"], "end": { "type": "NONE", "untilDate": null } },
  "occurrence": {
    "occurrenceStartDate": "2027-01-04",
    "period": { "allDay": false, "start": "2027-01-04T09:00:00+09:00", "end": "2027-01-04T10:00:00+09:00", "startDate": null, "endDate": null },
    "previousOccurrenceStartDate": null,
    "nextOccurrenceStartDate": "2027-01-11"
  },
  "completed": false,
  "progressStatus": "IN_PROGRESS"
}
```
- 오류: `404 SCHEDULE_NOT_FOUND`(없음, 남의 것, 공유 범위 밖, Q-94), `422 VALIDATION_FAILED`(`occurrenceStartDate`: `NOT_AN_OCCURRENCE`).
- 관련 AC: AC-24, AC-31~AC-33, AC-37

#### EP-44 `PUT /schedules/{scheduleId}` 일정 수정
- 목적: 소유자가 일정을 전체 단위로 수정한다(BR-27). 본문 전체로 교체한다.
- 요청 본문: ScheduleInput + `confirmedClearedCompletionCount`. AC-89(서울 회원, 2027-03-03(수) 시작 매주 수요일 10:00 ~ 11:00, 3/3·3/10 완료 기록)를 목요일 반복으로 바꾸는 예:

```json
{
  "categoryId": "01a248a7-1a03-7142-bd54-a23d80ce7113",
  "title": "주간 리뷰",
  "memo": null,
  "period": { "startDate": "2027-03-04", "startTime": "10:00", "endDate": "2027-03-04", "endTime": "11:00" },
  "recurrence": { "frequency": "WEEKLY", "weekdays": ["THU"], "end": { "type": "NONE", "untilDate": null } },
  "confirmedClearedCompletionCount": 2
}
```
- 처리: (1) 입력을 해석한 기간·반복 규칙을 저장된 값과 비교해 "기간·반복 규칙 변경" 여부를 정한다([결정] Q-221). 변경이 없으면 BR-28의 시작일 요일 검사와 BR-60 정리를 하지 않는다(Q-141). (2) 변경이 있으면 저장 트랜잭션에서 지워질 완료 기록 수 n을 다시 계산한다. n ≥ 1이고 `confirmedClearedCompletionCount`가 없거나 n과 다르면 저장하지 않고 `409`다. n = 0이면 확인 값과 관계없이 저장한다(Q-113, Q-139).
- 응답 `200` ScheduleDetail.
- 오류

| 상태 | 코드 | 조건 | 규칙 |
|---|---|---|---|
| 404 | SCHEDULE_NOT_FOUND | 없음, 남의 것, 공유받은 일정 | BR-20, BR-40, Q-94 |
| 422 | VALIDATION_FAILED | EP-41과 같음 | BR-21, BR-22, BR-28, BR-61 |
| 409 | COMPLETION_DELETION_CONFIRMATION_REQUIRED | 위 (2). 확장 필드 `clearedCompletionCount`(저장 시점 수). 입력은 저장되지 않음 | BR-60, Q-113, Q-139 |

확인 후 그사이 3/17 회차가 완료 표시된 경우(AC-89):

```json
{
  "type": "urn:tcalendar:error:COMPLETION_DELETION_CONFIRMATION_REQUIRED",
  "title": "Completion deletion confirmation required",
  "status": 409,
  "code": "COMPLETION_DELETION_CONFIRMATION_REQUIRED",
  "instance": "/api/v1/schedules/01a24a10-3e07-7178-b388-4cd17a68b197",
  "requestId": "01a24f0e-5b3c-7d21-9e44-6a1f0c2b7d92",
  "clearedCompletionCount": 3
}
```
- 관련 AC: AC-25, AC-26, AC-86, AC-89

#### EP-45 `POST /schedules/{scheduleId}/validations` 수정 검증 전용
- 목적: 수정 입력의 DST 결과, 규칙 위반, **지워질 완료 기록 수**를 저장 없이 계산한다(Q-112, Q-113, Q-206). 수만 주고 회차 날짜 목록은 주지 않는다(Q-175).
- 요청 본문: ScheduleInput(`confirmedClearedCompletionCount`는 무시). 응답 `200` ValidationResult(EP-42와 같은 구조, `clearedCompletionCount`가 의미를 가짐). EP-44 예시 입력이면:

```json
{
  "valid": true,
  "resolvedPeriod": { "allDay": false, "start": "2027-03-04T10:00:00+09:00", "end": "2027-03-04T11:00:00+09:00", "startDate": null, "endDate": null },
  "dstAdjustments": [],
  "errors": [],
  "clearedCompletionCount": 2
}
```
- 오류: `404 SCHEDULE_NOT_FOUND`.
- 관련 AC: AC-86, AC-89

#### EP-46 `DELETE /schedules/{scheduleId}` 일정 삭제
- 응답 `204`. 반복 일정은 모든 회차가 삭제된다(BR-27). 확인은 화면에서 받는다(NFR-50).
- 오류: `404 SCHEDULE_NOT_FOUND`(공유받은 일정 포함, AC-27).
- 관련 AC: AC-27

#### EP-47 `POST /schedules/{scheduleId}/reschedule` 드래그 이동
- 목적: 단일 일정을 현지 시각 기준 길이를 유지해 옮긴다(BR-23, BR-61). 종료와 DST는 서버가 정한다(아키텍처 6.4절). 사전 안내는 없다(Q-140).
- 요청 본문: `startDate`(필수), `startTime`(시각 일정은 필수, 종일은 null. 종류를 바꿀 수 없음, Q-87)

```json
{ "startDate": "2027-03-09", "startTime": "10:00" }
```
- 응답 `200` ScheduleSummary(새 `period`, `progressStatus`). SC-33(수진, Asia/Seoul)의 '치과 예약' 2027-03-05(금) 10:00 ~ 11:00을 03-09(화)로:

```json
{
  "id": "01a24a10-3e06-7067-a277-3bc06957a086",
  "title": "치과 예약",
  "access": "OWNER",
  "owner": null,
  "category": { "id": "01a248a7-1a06-7475-a087-d560b3f1a417", "name": "기본", "initial": "기" },
  "period": { "allDay": false, "start": "2027-03-09T10:00:00+09:00", "end": "2027-03-09T11:00:00+09:00", "startDate": null, "endDate": null },
  "recurrence": null,
  "progressStatus": "NOT_STARTED"
}
```
- 오류

| 상태 | 코드 | 조건 | 규칙 |
|---|---|---|---|
| 404 | SCHEDULE_NOT_FOUND | 없음, 남의 것, 공유받은 일정 | BR-40, AC-29 |
| 422 | SCHEDULE_NOT_MOVABLE | 반복 일정(회차는 옮길 수 없음) | BR-23, AC-29 |
| 422 | VALIDATION_FAILED | `startTime`: `ALL_DAY_CONVERSION_NOT_ALLOWED`(종류 변경), `period`: `START_AFTER_END`(DST로 정한 시작 > 종료. 예: 뉴욕 2027-03-13 02:30 ~ 03:15를 03-14로 → 03:30 > 03:15) | BR-22, BR-61, Q-87, Q-111, Q-140 |

- 관련 AC: AC-28~AC-30, AC-80, AC-90

#### EP-48 `PUT /schedules/{scheduleId}/completion` 단일 일정 완료 표시·해제
- 요청 본문: `completed`(boolean, 필수)

```json
{ "completed": true }
```
- 응답 `200` `{"completed": true, "progressStatus": "COMPLETED"}`. 해제하면 현재 시각으로 다시 판정한다(BR-24, BR-25).
- 오류: `404 SCHEDULE_NOT_FOUND`(공유받은 일정 포함), `422 COMPLETION_TARGET_MISMATCH`(반복 일정은 EP-49).
- 관련 AC: AC-31, AC-33, AC-37

#### EP-49 `PUT /schedules/{scheduleId}/occurrences/{occurrenceStartDate}/completion` 회차 완료 표시·해제
- 경로: `occurrenceStartDate`(소유자 시간대의 회차 시작 일자, BR-24). 요청 본문: `completed`(boolean)
- 응답 `200` `{"occurrenceStartDate": "2027-03-03", "completed": true, "progressStatus": "COMPLETED"}`
- 오류: `404 SCHEDULE_NOT_FOUND`, `422 COMPLETION_TARGET_MISMATCH`(단일 일정은 EP-48), `422 VALIDATION_FAILED`(`occurrenceStartDate`: `NOT_AN_OCCURRENCE`).
- 관련 AC: AC-32, AC-47, AC-81

### 4.6 캘린더·필터

#### EP-50 `GET /calendar/occurrences` 캘린더 회차 조회
- 목적: SCR-07의 월·주·일뷰. 조회 기간과 겹치는 일정을 회차마다 펼쳐 준다(BR-27, FR-41).
- 쿼리: `from`, `to`(필수, 날짜, 최대 42일, [결정] Q-220), `sharer`, `category`, `status`(회차별 판정, BR-25, Q-71). 정렬은 시작 오름차순 고정, 나누지 않는다. 월뷰는 화면이 6주 격자 범위를 보낸다(예: 2027-01 → `from=2026-12-27&to=2027-02-06`).
- 응답 `200` `{"items": [OccurrenceItem], "meta": {timeZone, asOf, from, to, ignoredFilters}}`

| OccurrenceItem 필드 | 설명 |
|---|---|
| scheduleId | 일정 ID(상세 EP-43, 드래그 EP-47의 대상) |
| occurrenceStartDate | 반복 회차의 시작 일자(소유자 시간대), 단일 일정은 null |
| recurring | 반복 일정의 회차인지. `access`가 `OWNER`이고 `recurring`이 false인 것만 끌 수 있다(BR-23, BR-40) |
| title, access, owner, category | ScheduleSummary와 같음. 내 일정은 `category.initial`, 공유받은 일정은 `owner.initial`로 배지를 그린다(BR-17, Q-156) |
| period | 회차 기간(보는 회원 시간대, Q-111의 연장 반영) |
| completed, progressStatus | 회차별(BR-24, BR-25) |

`GET /calendar/occurrences?from=2027-01-10&to=2027-01-16` (지수, 현재 2027-01-11 08:00 뉴욕, 일부)

```json
{
  "items": [
    {
      "scheduleId": "01a24a10-3e01-7b12-9d22-e67b1402b531",
      "occurrenceStartDate": null,
      "recurring": false,
      "title": "부산 출장",
      "access": "SHARED_READ_ONLY",
      "owner": { "displayName": "김민호", "initial": "김" },
      "category": { "id": "01a248a7-1a01-7f22-9b32-801b6eac5f11", "name": "출장", "initial": null },
      "period": { "allDay": true, "start": null, "end": null, "startDate": "2027-01-12", "endDate": "2027-01-14" },
      "completed": false,
      "progressStatus": "NOT_STARTED"
    },
    {
      "scheduleId": "01a24a10-3e02-7c23-ae33-f78c2513c642",
      "occurrenceStartDate": null,
      "recurring": false,
      "title": "고객사 화상 회의",
      "access": "SHARED_READ_ONLY",
      "owner": { "displayName": "김민호", "initial": "김" },
      "category": { "id": "01a248a7-1a01-7f22-9b32-801b6eac5f11", "name": "출장", "initial": null },
      "period": { "allDay": false, "start": "2027-01-13T01:00:00-05:00", "end": "2027-01-13T02:00:00-05:00", "startDate": null, "endDate": null },
      "completed": false,
      "progressStatus": "NOT_STARTED"
    },
    {
      "scheduleId": "01a24a10-3e00-7a01-8c11-d56a03f1a420",
      "occurrenceStartDate": "2027-01-13",
      "recurring": true,
      "title": "주간 1:1",
      "access": "OWNER",
      "owner": null,
      "category": { "id": "01a248a7-1a00-7e10-8a21-7f1a5d9b4e10", "name": "기본", "initial": "기" },
      "period": { "allDay": false, "start": "2027-01-13T10:00:00-05:00", "end": "2027-01-13T10:30:00-05:00", "startDate": null, "endDate": null },
      "completed": false,
      "progressStatus": "NOT_STARTED"
    }
  ],
  "meta": { "timeZone": "America/New_York", "asOf": "2027-01-11T08:00:00-05:00", "from": "2027-01-10", "to": "2027-01-16", "ignoredFilters": { "sharer": [], "category": [] } }
}
```
(민호의 서울 2027-01-13 15:00 회의가 뉴욕 01:00으로, 종일 일정은 같은 날짜로 보인다. BR-05, AC-35)
- 오류: `422 VALIDATION_FAILED`(`from`·`to`: `REQUIRED`, `FORMAT_INVALID`, `QUERY_PERIOD_INVALID`, `QUERY_PERIOD_TOO_LONG`).
- 관련 AC: AC-35, AC-46~AC-49, AC-78, AC-79, AC-81

#### EP-51 `GET /schedule-filters` 필터 선택지
- 목적: 공유자·카테고리 필터의 선택지(BR-18, BR-49). 진행 상태 4종은 고정이라 주지 않는다.
- 응답 `200`

| 필드 | 설명 |
|---|---|
| sharers[] | 첫 항목은 `{"value": "me", "displayName": null}`('나'), 이어서 ACTIVE 공유자 `{"value": <회원 ID>, "displayName"}`. 회원 ID는 필터 값으로만 쓴다(ADR-05) |
| categories[] | 내 카테고리(`owner: null`), 이어서 공유받은 카테고리(`owner: {"displayName"}`). 화면은 '표시 이름 / 카테고리명'으로 표시(Q-42) |

```json
{
  "sharers": [
    { "value": "me", "displayName": null },
    { "value": "01a248a6-7c01-7b2e-9f10-4c8d2a6e1b01", "displayName": "김민호" }
  ],
  "categories": [
    { "id": "01a248a7-1a00-7e10-8a21-7f1a5d9b4e10", "name": "기본", "owner": null },
    { "id": "01a248a7-1a01-7f22-9b32-801b6eac5f11", "name": "출장", "owner": { "displayName": "김민호" } }
  ]
}
```
- 관련 AC: AC-40, AC-41, AC-49, AC-57

### 4.7 공유 요청

**SentShareRequest**(EP-61, EP-62, EP-67 응답): `id`, `sharer`(MemberRef, 표시 이름만, `loginId`는 null, Q-89), `message`, `status`(ShareRequestStatus. 기한이 지난 대기 요청은 저장 상태와 관계없이 `EXPIRED`, Q-90), `requestedAt`, `expiresAt`.

**ReceivedShareRequest**(EP-63 항목): `id`, `requester`(MemberRef, 표시 이름 + 로그인 식별자, Q-89), `message`, `requestedAt`, `expiresAt`, `expiresSoon`(만료까지 24시간 미만, Q-151), `currentScope`(이 요청자와의 ACTIVE 공유 범위 CategoryRef 배열, 없으면 빈 배열, FR-54).

#### EP-60 `GET /share-targets/{loginId}` 공유 대상 찾기
- 경로: `loginId`(앞뒤 공백 제거, 정확 일치. 부분 검색·이메일 검색 없음, BR-30)
- 응답 `200` `{"displayName": "한도윤"}`. 표시 이름만 준다(Q-89).
- 오류: `404 SHARE_TARGET_NOT_FOUND`(2.11절), `422 SELF_SHARE_REQUEST`(자기 식별자, BR-32), `429 RATE_LIMITED`(EP-61과 합산 회원당 1분 10회, 대상 조회 전에 판정, Q-224).
- 관련 AC: AC-51, AC-72

#### EP-61 `POST /share-requests` 공유 요청
- 요청 본문: `sharerLoginId`(필수), `message`(필수, 앞뒤 공백 제거 후 1~200자, BR-31)

```json
{ "sharerLoginId": "doyun_han", "message": "디자인 마감 일정을 맞추려고 합니다" }
```
- 응답 `201`, 본문 SentShareRequest. 지수가 2027-03-10 09:00(뉴욕)에 요청한 예(SC-60):

```json
{
  "id": "01a24b20-5f00-7a89-8499-5de28b79c2a8",
  "sharer": { "displayName": "한도윤", "loginId": null, "withdrawn": false },
  "message": "디자인 마감 일정을 맞추려고 합니다",
  "status": "PENDING",
  "requestedAt": "2027-03-10T09:00:00-05:00",
  "expiresAt": "2027-03-17T10:00:00-04:00"
}
```
- 오류: `404 SHARE_TARGET_NOT_FOUND`, `422 SELF_SHARE_REQUEST`, `422 VALIDATION_FAILED`(`message`), `409 SHARE_REQUEST_ALREADY_PENDING`(같은 방향 쌍의 대기 요청, 기한 지난 것은 먼저 만료 처리, BR-33). `429 RATE_LIMITED`(EP-60과 합산 회원당 1분 10회, Q-224). ACTIVE 공유가 있어도 요청할 수 있다(BR-43).
- 관련 AC: AC-52~AC-54

#### EP-62 `GET /share-requests/sent` 보낸 요청 목록
- 쿼리: `cursor`. 정렬은 요청 시각 최신순, 동점은 ID 내림차순(와이어프레임 SCR-14). 100건씩(Q-167).
- 응답 `200` `{"items": [SentShareRequest], "nextCursor", "meta": {"timeZone", "asOf"}}`. 처리된 요청도 결과 상태로 계속 보인다(Q-89).
- 관련 AC: AC-55, AC-56, AC-62

#### EP-63 `GET /share-requests/received` 받은 대기 요청 목록
- 쿼리: `cursor`. 대기 중이고 기한 전인 요청만, 요청 시각 오름차순(만료가 가까운 것 먼저), 100건씩([결정] Q-218). `nextCursor`가 있으면 화면은 SCR-13에 `[ 더 보기 ]`를 보인다(화면 추가는 와이어프레임이 반영한다).
- 응답 `200` `{"items": [ReceivedShareRequest], "nextCursor", "meta"}`. 민호(서울)가 2027-01-06 10:20에 본 예(SC-02):

```json
{
  "items": [
    {
      "id": "01a24b20-5f01-7b9a-95aa-6ef39c8ad3b9",
      "requester": { "displayName": "이지수", "loginId": "jisu_lee", "withdrawn": false },
      "message": "1월 출장 일정에 맞춰 화상 회의를 잡으려고 합니다",
      "requestedAt": "2027-01-06T10:15:00+09:00",
      "expiresAt": "2027-01-13T10:15:00+09:00",
      "expiresSoon": false,
      "currentScope": []
    }
  ],
  "nextCursor": null,
  "meta": { "timeZone": "Asia/Seoul", "asOf": "2027-01-06T10:20:00+09:00" }
}
```
- 관련 AC: AC-55, AC-58, AC-62

#### EP-64 `GET /share-requests/received/count` 받은 대기 요청 건수 [결정] Q-212
- 목적: 탐색 "공유" 배지 `[n]`, SCR-07·SCR-08 안내 띠, SCR-13 건수 헤더, 공유 탭 기본 선택(Q-151, Q-168). 화면 진입·뷰 전환·새로고침 때 부른다(실시간 아님, Q-90).
- 응답 `200` `{"pendingCount": 1}`
- 관련 AC: AC-55

#### EP-65 `POST /share-requests/{shareRequestId}/approval` 승인
- 요청 본문: `categoryIds`(UUID 배열, 1개 이상, 내 카테고리, BR-37)

```json
{ "categoryIds": ["01a248a7-1a01-7f22-9b32-801b6eac5f11"] }
```
- 응답 `200`: `shareId`, `outcome`(`CREATED`: ACTIVE 관계 새로 생성 / `SCOPE_REPLACED`: 범위 교체, BR-42, BR-43), `scope`(CategoryRef 배열)

```json
{
  "shareId": "01a24c30-6005-71f0-bb00-c459f2e0391f",
  "outcome": "CREATED",
  "scope": [ { "id": "01a248a7-1a01-7f22-9b32-801b6eac5f11", "name": "출장", "initial": "출" } ]
}
```
- 오류

| 상태 | 코드 | 조건 | 규칙 |
|---|---|---|---|
| 404 | SHARE_REQUEST_NOT_FOUND | 없음, 내가 공유자가 아님 | Q-94 |
| 422 | VALIDATION_FAILED | `categoryIds`: `SHARE_SCOPE_EMPTY` | BR-37, AC-57 |
| 409 | SHARE_REQUEST_EXPIRED | 현재 ≥ 요청 시각 + 7×24시간 | BR-35, Q-90, AC-62 |
| 409 | SHARE_REQUEST_NOT_PENDING | 이미 승인·거절·취소됨(동시 처리 포함) | BR-36, AC-60 |
| 409 | SHARE_CATEGORY_UNAVAILABLE | 고른 카테고리 중 삭제됨(또는 내 것이 아님). 확장 `unavailableCategoryIds` | Q-89, AC-60 |

- 관련 AC: AC-57~AC-60, AC-62

#### EP-66 `POST /share-requests/{shareRequestId}/rejection` 거절
- 요청: 본문 없음(사유 없음, BR-36). 응답 `204`.
- 오류: `404 SHARE_REQUEST_NOT_FOUND`, `409 SHARE_REQUEST_EXPIRED`, `409 SHARE_REQUEST_NOT_PENDING`.
- 관련 AC: AC-61, AC-62

#### EP-67 `POST /share-requests/{shareRequestId}/cancellation` 요청 취소
- 요청: 본문 없음. 요청자만 할 수 있다(BR-34). 응답 `200` SentShareRequest(`status: "CANCELED"`).
- 오류: `404 SHARE_REQUEST_NOT_FOUND`(내가 요청자가 아님), `409 SHARE_REQUEST_EXPIRED`, `409 SHARE_REQUEST_NOT_PENDING`(승인된 요청 취소 포함, AC-56).
- 관련 AC: AC-56, AC-60, AC-62

### 4.8 공유 관계

#### EP-70 `GET /shares` 공유 관계와 철회 기록 [결정] Q-213
- 목적: SCR-15의 세 영역을 한 번에 준다. 나눠 불러오지 않는다([결정] Q-219).
- 응답 `200`

| 필드 | 항목 필드 | 정렬 |
|---|---|---|
| receiving[] (내가 요청자, ACTIVE) | `shareId`, `sharer`(MemberRef, 표시 이름만), `scope`(CategoryRef) | 관계 생성 최신순 |
| giving[] (내가 공유자, ACTIVE) | `shareId`, `requester`(MemberRef, 표시 이름 + 로그인 식별자), `scope` | 관계 생성 최신순 |
| revoked[] (내가 요청자, REVOKED. 공유자에게는 항상 빈 배열, Q-89) | `shareId`, `sharer`(MemberRef, 탈퇴면 `withdrawn: true`), `revokedAt`, `revokeReason`(RevokeReason) | `revokedAt` 최신순(Q-174) |

지수(뉴욕)의 화면(SCR-15, SC-63 1단계):

```json
{
  "receiving": [
    {
      "shareId": "01a24c30-6000-7cab-a6bb-7f04ad9be4ca",
      "sharer": { "displayName": "한도윤", "loginId": null, "withdrawn": false },
      "scope": [ { "id": "01a248a7-1a07-7586-b198-e671c4f2b528", "name": "디자인", "initial": null } ]
    }
  ],
  "giving": [],
  "revoked": [
    {
      "shareId": "01a24c30-6001-7dbc-b7cc-8015beacf5db",
      "sharer": { "displayName": "김민호", "loginId": null, "withdrawn": false },
      "revokedAt": "2027-03-01T20:00:00-05:00",
      "revokeReason": "SHARER_CANCELED"
    },
    {
      "shareId": "01a24c30-6002-7ecd-88dd-9126cfbd06ec",
      "sharer": { "displayName": "박수진", "loginId": null, "withdrawn": false },
      "revokedAt": "2027-02-12T09:30:00-05:00",
      "revokeReason": "SCOPE_EMPTIED"
    }
  ]
}
```
(민호가 서울 2027-03-02 10:00에 취소한 시각이 뉴욕 2027-03-01 20:00으로 보인다. SC-03)
- 관련 AC: AC-10, AC-63

#### EP-71 `POST /shares/{shareId}/cancellation` 공유 취소(공유자)
- 요청: 본문 없음. 응답 `204`. 요청자 동의 없이 즉시 `SHARER_CANCELED`로 철회된다(BR-44, BR-46).
- 오류: `404 SHARE_NOT_FOUND`(없음, 내가 공유자가 아님), `409 SHARE_ALREADY_REVOKED`.
- 관련 AC: AC-64

#### EP-72 `POST /shares/{shareId}/release` 공유 해제(요청자)
- 요청: 본문 없음. 응답 `204`. `REQUESTER_RELEASED`로 철회된다(BR-45, BR-46).
- 오류: `404 SHARE_NOT_FOUND`(내가 요청자가 아님), `409 SHARE_ALREADY_REVOKED`.
- 관련 AC: AC-65

---

## 5. 인증·계정 흐름

### 5.1 단계별 쿠키·토큰과 존재 비노출

| 단계 | API | Access Token | Refresh Token 쿠키 | 존재 비노출 처리 |
|---|---|---|---|---|
| 가입 | EP-10 | 없음 | 없음 | 이메일 사용 여부와 무관하게 같은 `202`(2.11절) |
| 다시 보내기 | EP-11 | 없음 | 없음 | 비밀번호를 아는 사람에게만 상태를 알림. 실패는 로그인과 같은 응답·계수 |
| 가입 인증 | EP-12 | 없음(Q-114) | 없음 | 실패 사유 구분 없음 |
| 로그인 | EP-01 | 발급 | 발급(새 세션) | 실패·잠금은 식별자 존재와 무관 |
| 토큰 갱신 | EP-02 | 새로 발급 | 회전 | - |
| 로그아웃 | EP-03 | (만료까지 유효, PRD 8.3절) | 현재 세션 폐기, 삭제 | - |
| 비밀번호 변경 | EP-22 | 새로 발급 | 현재 세션 회전, 다른 세션 폐기 | - |
| 비밀번호 재설정 요청 | EP-14 | 없음 | 없음 | 항상 같은 `202` |
| 비밀번호 재설정 완료 | EP-15, EP-16 | 없음(Q-107) | 그 회원의 모든 세션 폐기, 이 브라우저 쿠키 삭제 | 링크 실패 사유 구분 없음 |
| 이메일 변경 | EP-23, EP-13 | 변화 없음 | 변화 없음 | 새 주소 사용 여부와 무관하게 같은 `202`, 변경 대기 비표시 |
| 탈퇴 | EP-24 | 이후 요청 거부(NFR-25) | 모든 세션 폐기, 삭제 | - |

### 5.2 가입과 가입 인증

```mermaid
sequenceDiagram
    actor V as 방문자
    participant W as 웹 앱
    participant A as API
    participant K as 메일 워커
    V->>W: 로그인 식별자, 이메일, 비밀번호, 표시 이름 입력(SCR-02)
    W->>A: POST /signups (브라우저 시간대 포함)
    alt 형식 위반
        A-->>W: 422 VALIDATION_FAILED
    else 로그인 식별자 사용 불가(사용 중, 인증 대기, 탈퇴)
        A-->>W: 409 LOGIN_ID_UNAVAILABLE
    else 그 밖의 모든 경우(이메일 사용 여부 무관)
        A->>A: 인증 대기 가입 생성, 인증 메일 또는 안내 메일 작업 등록(같은 DB 작업 수)
        A-->>W: 202 입력한 이메일, 적용 시간대
        W-->>V: SCR-03 인증 메일을 보냈습니다
    end
    K-->>V: 인증 링크 메일 또는 이미 가입된 이메일 안내 메일
    V->>W: 메일 링크 열기(verify-email, 링크 값은 프래그먼트)
    W->>W: 링크 값을 읽고 주소에서 지움
    W->>A: POST /signups/verifications (token)
    alt 유효한 링크이고 그 이메일을 다른 활성 회원이 쓰지 않음
        A->>A: 활성화, 기본 카테고리 생성
        A-->>W: 204 (토큰, 쿠키 없음)
        W-->>V: SCR-01 이메일 인증이 완료되었습니다
    else 만료, 사용됨, 대체됨, 이메일 사용 중, 가입 기한 지남
        A-->>W: 400 LINK_INVALID
        W-->>V: SCR-04 상태 B, 인증 메일 다시 받기
    end
```

### 5.3 인증 메일 다시 보내기 [결정] Q-208

```mermaid
sequenceDiagram
    actor V as 인증 대기 가입자
    participant W as 웹 앱(SCR-03)
    participant A as API
    V->>W: 로그인 식별자, 비밀번호 입력
    W->>A: POST /signups/verification-emails
    alt 그 식별자 문자열이 잠금 중
        A-->>W: 429 LOGIN_LOCKED
    else 비밀번호 틀림, 없는 식별자, 탈퇴, 기한 지난 가입
        A->>A: 로그인 실패 수 1 증가
        A-->>W: 401 INVALID_CREDENTIALS (로그인 실패와 같은 문구)
    else 활성 회원이고 비밀번호 일치
        A-->>W: 409 ALREADY_VERIFIED
    else 인증 대기, 가입당 최근 60분 3회 도달
        A-->>W: 429 EMAIL_REQUEST_LIMITED
    else 인증 대기, 한도 안
        A->>A: 이전 링크 무효, 그 시점 이메일 사용 여부로 인증 메일 또는 안내 메일 등록
        A-->>W: 202 그 가입에 입력한 이메일
    end
```

### 5.4 로그인, 토큰 갱신, 로그아웃 [결정] Q-203, Q-209

```mermaid
sequenceDiagram
    actor U as 회원
    participant W as 웹 앱
    participant A as API
    U->>W: 로그인 식별자, 비밀번호 입력(SCR-01)
    W->>A: POST /auth/sessions (Origin, X-TCalendar-CSRF)
    alt 그 식별자 문자열이 잠금 중(없는 식별자 포함)
        A-->>W: 429 LOGIN_LOCKED
    else 활성 회원, 비밀번호 일치
        A-->>W: 200 accessToken, member, Set-Cookie 갱신 쿠키
    else 인증 대기 가입, 비밀번호 일치
        A-->>W: 403 EMAIL_VERIFICATION_REQUIRED (입력한 이메일, 토큰 없음)
        W-->>U: SCR-03 이메일 인증이 필요합니다
    else 그 밖의 모든 실패
        A->>A: 실패 수 1 증가(없는 식별자도 같게), 더미 해시 검증
        A-->>W: 401 INVALID_CREDENTIALS
    end
    W->>A: API 요청(Authorization Bearer)
    A-->>W: 401 UNAUTHENTICATED (만료)
    W->>W: Web Locks로 탭 사이 갱신 직렬화
    W->>A: POST /auth/sessions/current/refresh (쿠키, Origin, X-TCalendar-CSRF)
    alt 최신이고 유효한 쿠키
        A-->>W: 200 새 accessToken, Set-Cookie 회전된 쿠키
        W->>A: 원래 요청 1회 재시도
    else 만료, 폐기, 이미 회전된 쿠키(그 세션 전체 폐기)
        A-->>W: 401 REFRESH_TOKEN_INVALID, 쿠키 삭제
        W-->>U: SCR-01 로그인이 필요합니다
    end
    U->>W: 로그아웃
    W->>A: DELETE /auth/sessions/current (쿠키, Origin, X-TCalendar-CSRF)
    A-->>W: 204 현재 세션 폐기, 쿠키 삭제
```

### 5.5 비밀번호 변경

```mermaid
sequenceDiagram
    actor U as 회원(기기 X)
    participant W as 웹 앱(SCR-17)
    participant A as API
    U->>W: 현재 비밀번호, 새 비밀번호 입력
    W->>A: PUT /me/password (Authorization Bearer)
    alt 재확인 잠금 중(회원당 연속 5회 실패, 15분)
        A-->>W: 429 CURRENT_PASSWORD_LOCKED (세션 유지)
    else 현재 비밀번호 틀림
        A->>A: 재확인 실패 수 1 증가(로그인 실패 계수와 별도)
        A-->>W: 403 CURRENT_PASSWORD_INCORRECT
    else 새 비밀번호 정책 위반
        A-->>W: 422 VALIDATION_FAILED
    else 성공
        A->>A: 해시 갱신, 다른 세션 Refresh Token 모두 폐기, 현재 세션 회전
        A-->>W: 200 새 accessToken, Set-Cookie 새 쿠키
    end
    Note over W,A: 기기 Y는 다음 갱신(EP-02)에서 401 REFRESH_TOKEN_INVALID
```

### 5.6 비밀번호 재설정 [결정] Q-207, Q-210

```mermaid
sequenceDiagram
    actor V as 방문자
    participant W as 웹 앱
    participant A as API
    participant K as 메일 워커
    V->>W: 로그인 식별자 또는 이메일 입력(SCR-05)
    W->>A: POST /password-resets
    alt 활성 회원이고 계정당 최근 60분 3회 미만
        A->>A: 이전 재설정 링크 무효, 새 링크 레코드, 메일 작업 등록
    else 없음, 인증 대기, 탈퇴, 한도 초과
        A->>A: 같은 조회 단계만 거침
    end
    A-->>W: 202 (항상 같음)
    K-->>V: 재설정 링크 메일(해당할 때만)
    V->>W: 링크 열기(reset-password, 링크 값은 프래그먼트)
    W->>A: POST /password-resets/token-checks (token)
    alt 쓸 수 있음
        A-->>W: 204
        V->>W: 새 비밀번호 입력
        W->>A: POST /password-resets/completions (token, newPassword)
        alt 정책 위반
            A-->>W: 422 VALIDATION_FAILED (링크 소모 안 됨)
        else 링크가 그사이 무효가 됨
            A-->>W: 400 LINK_INVALID
        else 성공
            A->>A: 비밀번호 변경, 링크 사용 처리, 모든 세션 폐기, 로그인 잠금 해제
            A-->>W: 204 쿠키 삭제, 토큰 없음
            W-->>V: SCR-01 비밀번호가 변경되었습니다
        end
    else 만료, 사용됨, 대체됨
        A-->>W: 400 LINK_INVALID
        W-->>V: SCR-06 상태 B, 재설정 다시 요청
    end
```

### 5.7 이메일 변경

```mermaid
sequenceDiagram
    actor U as 회원
    participant W as 웹 앱
    participant A as API
    participant K as 메일 워커
    U->>W: 새 이메일, 현재 비밀번호 입력(SCR-17)
    W->>A: POST /me/email-changes
    alt 재확인 잠금 중
        A-->>W: 429 CURRENT_PASSWORD_LOCKED
    else 현재 비밀번호 틀림
        A->>A: 재확인 실패 수 1 증가
        A-->>W: 403 CURRENT_PASSWORD_INCORRECT
    else 회원당 최근 60분 3회 도달
        A-->>W: 429 EMAIL_REQUEST_LIMITED
    else 새 주소를 다른 활성 회원이 사용
        A->>A: 이전 변경 링크 무효, 변경 대기 없음, 안내 메일 등록(받는 계정 한도 안)
        A-->>W: 202
    else 새 주소 미사용
        A->>A: 이전 변경 링크 무효, 변경 링크 레코드, 인증 메일 등록
        A-->>W: 202
    end
    K-->>U: 새 주소로 인증 링크 메일(미사용인 경우)
    U->>W: 링크 열기(verify-email-change, 링크 값은 프래그먼트)
    W->>A: POST /email-changes/verifications (token)
    alt 유효하고 그 주소를 다른 활성 회원이 쓰지 않음
        A-->>W: 204 이메일 변경
        W-->>U: SCR-04 상태 A, 로그인 상태면 회원 정보로
    else 만료, 사용됨, 대체됨, 주소 사용 중
        A-->>W: 400 LINK_INVALID (이메일은 기존 주소)
    end
```

### 5.8 탈퇴

```mermaid
sequenceDiagram
    actor U as 회원
    participant W as 웹 앱(SCR-17)
    participant A as API
    U->>W: 영향 안내 확인, 비밀번호 입력
    W->>A: POST /me/withdrawal (password)
    alt 재확인 잠금 중
        A-->>W: 429 CURRENT_PASSWORD_LOCKED (탈퇴 안 함)
    else 비밀번호 틀림
        A->>A: 재확인 실패 수 1 증가
        A-->>W: 403 CURRENT_PASSWORD_INCORRECT (탈퇴 안 함)
    else 성공
        A->>A: 공유 철회(회원 탈퇴), 대기 요청 취소, 일정과 카테고리 삭제
        A->>A: 로그인 식별자 외 정보 삭제, 모든 Refresh Token 폐기, 대기 메일 작업 취소
        A-->>W: 204 쿠키 삭제
        W-->>U: SCR-01 탈퇴가 완료되었습니다
    end
    Note over W,A: 이 회원의 남은 Access Token 요청은 401 UNAUTHENTICATED
```

---

## 6. 일정 조회 모델

### 6.1 목록(반복 일정 1건)과 캘린더(회차 펼침)의 차이

| 항목 | 일정 목록 EP-40 | 캘린더 EP-50 |
|---|---|---|
| 단위 | 일정 1건(반복 일정도 1건, BR-27) | 회차(단일 일정은 1개, 반복은 조회 기간과 겹치는 회차마다) |
| 항목 | ScheduleSummary(`id`) | OccurrenceItem(`scheduleId` + `occurrenceStartDate`) |
| 기간 표시 | 일정 자체의 기간(반복은 첫 회차) | 회차 기간 |
| 반복 일정 포함 조건(기간 지정 시) | 조회 기간과 겹치는 회차가 하나라도 있으면 1건(BR-29, AC-44) | 겹치는 회차만 |
| 진행 상태와 `status` 필터 | 반복은 전체 판정(BR-26), 단일은 BR-25 | 회차별(BR-25, Q-71) |
| 조회 기간 | 선택 | 필수, 최대 42일(Q-220) |
| 정렬 | `sort` 3가지(Q-173) | 시작 오름차순 고정 |
| 페이지 | 100건 커서(Q-205) | 나누지 않음 |
| 끌기 가능 여부 | 해당 없음 | `access = OWNER`이고 `recurring = false` |

- 목록에서 반복 일정을 누르면 EP-43을 `occurrenceStartDate` 없이 불러 기본 회차(Q-217)로 열고, 캘린더에서 누르면 그 회차의 `occurrenceStartDate`로 연다(Q-170). 상세의 `[<]` `[>]`는 `previousOccurrenceStartDate`·`nextOccurrenceStartDate`로 다시 부른다.

### 6.2 기간 조회의 반열린 구간
- `from`, `to`는 날짜이며 서버가 **보는 회원 시간대**로 [from 00:00, to 다음 날 00:00)으로 해석한다(Q-86, BR-29). DST 전환일이 들어 있어도 현지 자정 기준이므로 그날의 길이(23시간·25시간)가 그대로 반영된다.
- 일정(또는 회차)이 구간과 겹치면 포함하고, 맞닿기만 하면(일정 시작 = 구간 끝, 일정 끝 = 구간 시작) 제외한다. 길이 0인 시각 일정은 그 시각이 구간 안(시작 ≤ 시각 < 끝)일 때 포함한다(BR-29, Q-66).
- 종일 일정은 보는 회원 시간대의 [시작일 00:00, 종료일 다음 날 00:00)으로 비교한다(Q-86).
- 예(AC-43, 서울 회원, `from=2027-03-01&to=2027-03-07` → [2027-03-01T00:00:00+09:00, 2027-03-08T00:00:00+09:00)): P(02-28 23:00 ~ 03-01 00:00)와 R(03-08 00:00 ~ 01:00)은 맞닿기만 해 제외, Q(03-07 23:00 ~ 03-08 01:00)와 S(03-07 종일)는 포함. 길이 0인 U(03-01 00:00)는 포함, T(03-08 00:00)는 제외(AC-78).

### 6.3 진행 상태 판정 결과 표현
- `progressStatus`는 서버가 요청 처리 시각(`meta.asOf`)으로 판정한 값이다(ADR-06). 화면은 계산하지 않고 표시만 하며, 시간이 지나면 다시 조회해야 바뀐다(Q-90).
- `completed`는 저장된 완료 표시(단일 일정 또는 회차)이고, `COMPLETED`는 완료 표시가 있으면 가장 먼저 정해진다(BR-25). 목록의 반복 일정은 `completed`를 주지 않고 `progressStatus`만 준다(BR-26: 반복이 끝난 뒤 모든 회차 완료면 `COMPLETED`).
- 종일 일정은 보는 회원 시간대로 판정하므로 같은 일정도 회원마다 상태가 다를 수 있다(AC-34).
- 나눠 불러오는 목록은 커서에 첫 페이지의 `asOf`를 담아 모든 페이지를 같은 시각으로 판정한다(2.5절).

### 6.4 공유받은 일정의 읽기 전용 표현
- `access: "SHARED_READ_ONLY"`, `owner`(표시 이름, 첫 글자), `category.initial = null`로 내 일정과 구분한다(BR-48, Q-156). 화면은 이 값으로 변경 수단을 숨긴다(NFR-52).
- 제목, 메모, 기간, 카테고리, 반복 규칙, 완료 여부, 진행 상태를 내 일정과 같은 필드로 준다(BR-40, FR-22). 시각은 보는 회원 시간대로 변환하고 종일은 날짜 그대로다(BR-05).
- 변경 엔드포인트(EP-44~EP-49)는 공유받은 일정에 `404 SCHEDULE_NOT_FOUND`로 응답한다(아키텍처 7.2절: 소유자 조건 조회). 화면에서 수단을 숨겨도 서버가 다시 막는다(AC-37).
- 공유 범위는 요청마다 다시 조회하므로 철회·범위 교체·카테고리 이동은 다음 조회부터 반영된다(BR-41, Q-90). 열려 있는 상세는 갱신되지 않고, 다시 열면 `404`일 수 있다.

### 6.5 검증 전용 호출과 확인 필요 오류 [결정] Q-206
- 검증 전용: 등록 EP-42, 수정 EP-45. 저장하지 않고 `ValidationResult`(정해진 기간, DST 조정, 규칙 위반, 지워질 완료 기록 수)를 `200`으로 준다. 화면은 입력이 바뀔 때·포커스가 빠질 때·저장 직전에 지연 호출하고(와이어프레임 Q-153), 정보(`dstAdjustments`)는 저장을 막지 않으며 `errors`만 막는다.
- 확인 값: 수정 저장 EP-44에 `confirmedClearedCompletionCount`(화면이 확인 대화상자에 보인 수)를 보낸다. 서버는 저장 트랜잭션에서 다시 계산해, 1건 이상인데 값이 없거나 다르면 `409 COMPLETION_DELETION_CONFIRMATION_REQUIRED`(`clearedCompletionCount` = 현재 수)로 거부한다. 지워질 기록이 0건이면 확인 값과 관계없이 저장한다(Q-113, Q-139). 날짜 목록은 주지 않는다(Q-175).
- 검증 전용 호출은 정확성에 필수가 아니다. 호출 없이 저장해도 서버가 같은 규칙으로 판정해 `422` 또는 `409`로 돌려준다(NFR-51). 드래그(EP-47)에는 검증 전용 호출이 없다(Q-140).

```mermaid
sequenceDiagram
    actor U as 회원
    participant W as 웹 앱(SCR-10)
    participant A as API
    U->>W: 기간 또는 반복 규칙 변경
    W->>A: POST /schedules/일정 ID/validations (지연 호출)
    A-->>W: 200 정해진 기간, DST 조정, 오류, 지워질 기록 2건
    U->>W: 저장
    W-->>U: 확인 대화상자(완료 기록 2건이 지워집니다)
    U->>W: 기록 삭제하고 저장
    W->>A: PUT /schedules/일정 ID (confirmedClearedCompletionCount 2)
    alt 저장 시점 지워질 기록 0건
        A-->>W: 200 저장(확인 값 무시)
    else 저장 시점 수가 확인 값과 같음
        A-->>W: 200 저장, 기록 2건 삭제
    else 저장 시점 수가 다름(다른 기기에서 3/17 완료 표시, 3건)
        A-->>W: 409 COMPLETION_DELETION_CONFIRMATION_REQUIRED (3)
        W-->>U: 같은 대화상자를 3건으로 다시 표시, 입력 유지
    end
```

---

## 7. 오류 코드 목록

### 7.1 최상위 오류 코드(`code`)

| 코드 | 상태 | 의미 | 화면 처리 방향 | 관련 규칙 |
|---|---|---|---|---|
| MALFORMED_REQUEST | 400 | JSON·파라미터 형식이 깨짐 | 일반 오류 안내, 입력 유지 | - |
| INVALID_CURSOR | 400 | 커서가 손상되었거나 조건과 다름 | 목록을 처음부터 다시 불러옴 | Q-205 |
| LINK_INVALID | 400 | 인증·재설정 링크를 쓸 수 없음(사유 구분 없음) | SCR-04·SCR-06 상태 B "유효하지 않은 링크입니다." | BR-09, BR-51, BR-53, Q-107, Q-163 |
| UNAUTHENTICATED | 401 | Access Token 없음·만료·무효·탈퇴 회원 | 갱신(EP-02) 후 1회 재시도, 실패 시 SCR-01 | FR-07, NFR-25 |
| INVALID_CREDENTIALS | 401 | 로그인(또는 다시 보내기) 실패 | SCR-01 ④ / SCR-03 ⑥ 고정 문구, 비밀번호 비움 | NFR-22, Q-107, Q-158 |
| REFRESH_TOKEN_INVALID | 401 | 갱신 쿠키 없음·만료·폐기·재사용 | SCR-01 "로그인이 필요합니다." | NFR-23, Q-78, Q-79 |
| EMAIL_VERIFICATION_REQUIRED | 403 | 인증 대기 가입 + 올바른 비밀번호(`loginId`, `email`) | SCR-03 "이메일 인증이 필요합니다" + 입력한 이메일 | BR-09, Q-107, Q-115 |
| CURRENT_PASSWORD_INCORRECT | 403 | 비밀번호 재확인 실패(재확인 실패 수 1 증가) | 해당 입력 아래 안내, 입력 유지 | FR-04~FR-06, Q-92, Q-107, Q-223 |
| CSRF_REJECTED | 403 | Origin 또는 `X-TCalendar-CSRF` 없음·불일치 | 일반 오류(새로고침 권유) | NFR-24 |
| SCHEDULE_NOT_FOUND | 404 | 일정이 없거나 볼·바꿀 권한 없음 | "일정을 찾을 수 없습니다." 닫기, 목록 갱신 | Q-94, NFR-26, BR-20, BR-40 |
| CATEGORY_NOT_FOUND | 404 | 카테고리가 없거나 남의 것 | 목록 갱신 후 안내 | Q-94, BR-12 |
| SHARE_REQUEST_NOT_FOUND | 404 | 공유 요청이 없거나 처리 권한 없음 | 목록 갱신 | Q-94 |
| SHARE_NOT_FOUND | 404 | 공유 관계가 없거나 권한 없음 | 목록 갱신 | Q-94 |
| SHARE_TARGET_NOT_FOUND | 404 | 공유 대상을 찾을 수 없음(사유 구분 없음) | SCR-12 ③ 고정 문구 | BR-30, Q-89 |
| NOT_FOUND | 404 | 등록되지 않은 경로(유효한 Access Token이 있을 때. 없으면 `401 UNAUTHENTICATED`) | 일반 오류(클라이언트 결함) | Q-301, PR-06 |
| LOGIN_ID_UNAVAILABLE | 409 | 사용할 수 없는 로그인 식별자 | SCR-02 ① 아래 고정 문구 | BR-02, BR-50 |
| ALREADY_VERIFIED | 409 | 이미 활성인 회원의 다시 보내기 | "이미 인증된 계정입니다. 로그인해 주세요." | Q-162, Q-208 |
| CATEGORY_NAME_DUPLICATE | 409 | 같은 이름(대소문자 무시) 카테고리 있음 | 이름 입력 아래 안내 | BR-14 |
| SHARE_REQUEST_ALREADY_PENDING | 409 | 같은 방향 쌍에 대기 요청 있음 | SCR-12 ⑥ 안내 | BR-33 |
| SHARE_REQUEST_NOT_PENDING | 409 | 이미 처리된 요청 | "이미 처리된 요청입니다." 목록 갱신 | BR-36 |
| SHARE_REQUEST_EXPIRED | 409 | 만료된 요청 | "만료된 요청입니다." 목록 갱신 | BR-35, Q-90 |
| SHARE_CATEGORY_UNAVAILABLE | 409 | 고른 카테고리가 삭제됨(`unavailableCategoryIds`) | 선택지를 새로 불러와 다시 고르게 함 | Q-89, AC-60 |
| SHARE_ALREADY_REVOKED | 409 | 이미 철회된 공유 | "이미 철회된 공유입니다." 목록 갱신 | BR-42, BR-46 |
| COMPLETION_DELETION_CONFIRMATION_REQUIRED | 409 | 지워질 완료 기록 수 확인 필요(`clearedCompletionCount`) | 확인 대화상자를 새 수로 다시 띄움, 입력 유지 | BR-60, Q-113, Q-139 |
| CONCURRENT_MODIFICATION | 409 | 동시 처리 충돌(서버 재시도 후) | "잠시 뒤 다시 시도해 주세요." 입력 유지 | NFR-14 |
| VALIDATION_FAILED | 422 | 입력이 규칙에 어긋남(`errors[]`) | 필드 아래 안내, 2건 이상이면 요약(와이어프레임 6.5절) | NFR-51, 7.2절 |
| DEFAULT_CATEGORY_PROTECTED | 422 | '기본' 카테고리 이름 변경·삭제 | 수단 숨김(직접 요청만 발생) | BR-10 |
| SELF_SHARE_REQUEST | 422 | 자기 자신에게 요청 | "자기 자신에게는 요청할 수 없습니다." | BR-32 |
| SCHEDULE_NOT_MOVABLE | 422 | 반복 일정 드래그 | 원위치(직접 요청만 발생) | BR-23 |
| COMPLETION_TARGET_MISMATCH | 422 | 단일·반복과 완료 경로가 맞지 않음 | 일반 오류(클라이언트 결함) | BR-24 |
| LOGIN_LOCKED | 429 | 로그인 식별자 잠금(`retryAfterSeconds`) | "로그인 시도가 너무 많습니다. 15분 뒤에 다시 시도하거나 비밀번호를 재설정해 주세요." | NFR-22, Q-81, Q-209 |
| CURRENT_PASSWORD_LOCKED | 429 | 현재 비밀번호 재확인 잠금(회원당 연속 5회 실패, 마지막 실패 후 15분, `retryAfterSeconds`). 로그인 세션은 유지 | 해당 입력 아래 "잠시 뒤 다시 시도" 성격의 안내(고정 문구는 와이어프레임 6.7절), 입력 유지, 로그아웃하지 않음 | Q-81, Q-223 |
| EMAIL_REQUEST_LIMITED | 429 | 다시 보내기·이메일 변경 시간당 3회 | "잠시 뒤 다시 시도해 주세요." | Q-106, Q-110 |
| RATE_LIMITED | 429 | 요청 빈도 제한: IP 제한(비인증 엔드포인트) 또는 회원 요청 제한(AT 엔드포인트 전체 1분 300회, EP-60·EP-61 합산 1분 10회) | "잠시 뒤 다시 시도해 주세요." 자동 재시도하지 않음 | Q-132, Q-224 |
| INTERNAL_ERROR | 500 | 예기치 못한 오류(`requestId`만) | 일반 오류, 입력 유지 | 아키텍처 7.8절 |

### 7.2 필드 오류 코드(`errors[].code`)

| 코드 | 의미(`params`) | 쓰는 필드 | 관련 규칙 |
|---|---|---|---|
| REQUIRED | 필수 값 없음·공백만 | 대부분 | Q-85 |
| LENGTH_OUT_OF_RANGE | 길이 범위 밖(`min`, `max`, 코드 포인트 기준) | displayName, email, name, title, memo, message | BR-03, BR-13, BR-21, BR-31, Q-85, Q-104 |
| FORMAT_INVALID | 형식 위반(로그인 식별자, 이메일, 날짜, 시각, UUID, 열거 값) | loginId, email, 날짜·시각, 필터 값 | Q-82, Q-104 |
| PASSWORD_POLICY_VIOLATION | 비밀번호 정책 위반(`minLength`, `maxLength`) | password, newPassword | Q-80 |
| PASSWORD_SAME_AS_LOGIN_ID | 비밀번호가 로그인 식별자와 같음 | password, newPassword | Q-80 |
| LOGIN_ID_UNAVAILABLE | 사용할 수 없는 식별자(409와 함께) | loginId | BR-02 |
| CATEGORY_NAME_DUPLICATE | 이름 중복(409와 함께) | name | BR-14 |
| TIME_ZONE_UNSUPPORTED | 지원하지 않는 시간대 | timeZone | Q-83, Q-136 |
| UNKNOWN_CATEGORY | 내 카테고리가 아님(없음과 같게) | categoryId | BR-12, Q-94 |
| TIME_PAIR_INCOMPLETE | 시각이 하나만 있음 | period | BR-22 |
| START_AFTER_END | 시작 > 종료(`resolvedStart`, `resolvedEnd`, DST로 정한 값) | period | BR-22, BR-61, Q-111 |
| RECURRENCE_UNTIL_BEFORE_START | 반복 종료일 < 시작 일자 | recurrence.end.untilDate | BR-28, Q-70 |
| RECURRENCE_WEEKDAYS_INVALID | 매주 요일이 비었거나 시작일 요일 없음, 매주가 아닌데 요일 있음 | recurrence.weekdays | BR-28, Q-88, Q-141 |
| RECURRENCE_OCCURRENCES_OVERLAP | 회차가 다음 회차와 겹침 | recurrence | BR-28, Q-111 |
| ALL_DAY_CONVERSION_NOT_ALLOWED | 드래그로 종일·시각 전환 | startTime | Q-87 |
| NOT_AN_OCCURRENCE | 그 날짜에 시작하는 회차가 없음 | occurrenceStartDate | BR-24, BR-27 |
| QUERY_PERIOD_INVALID | from > to, 하나만 지정 | from, to | BR-29 |
| QUERY_PERIOD_TOO_LONG | 캘린더 조회 기간 42일 초과 | to | Q-220 |
| SHARE_SCOPE_EMPTY | 승인 카테고리 0개 | categoryIds | BR-37 |

---

## 8. 추적표

### 8.1 SCR → API

| 화면 | API |
|---|---|
| SCR-01 로그인 | EP-01 (세션 만료 시 EP-02 실패로 진입) |
| SCR-02 회원 가입 | EP-10 |
| SCR-03 이메일 인증 안내 | EP-11 (가입 직후 값은 EP-10 응답, 로그인 시도 값은 EP-01의 403 본문) |
| SCR-04 인증 링크 확인 | EP-12, EP-13 |
| SCR-05 비밀번호 재설정 요청 | EP-14 |
| SCR-06 새 비밀번호 설정 | EP-15, EP-16 |
| SCR-07 캘린더 | EP-50, EP-51, EP-47, EP-64(안내 띠), EP-20(시간대 불일치) |
| SCR-08 일정 목록 | EP-40, EP-51, EP-64(안내 띠) |
| SCR-09 일정 상세 | EP-43, EP-48, EP-49, EP-46 |
| SCR-10 일정 등록·수정 | EP-30(카테고리 선택), EP-41, EP-42, EP-43, EP-44, EP-45 |
| SCR-11 카테고리 관리 | EP-30, EP-31, EP-32, EP-33, EP-34 |
| SCR-12 공유 요청 보내기 | EP-60, EP-61 |
| SCR-13 받은 요청 | EP-63, EP-64, EP-65, EP-66, EP-30(승인 카테고리 선택지) |
| SCR-14 보낸 요청 | EP-62, EP-67 |
| SCR-15 공유 관계 | EP-70, EP-71, EP-72 |
| SCR-16 회원 정보 | EP-20, EP-21, EP-25, EP-03 |
| SCR-17 계정 보안 | EP-22, EP-23, EP-24 |
| 공통(로그인 후 틀) | EP-02(새 탭·만료 시 갱신), EP-64(공유 배지, 공유 탭 기본 선택 Q-168), EP-03(사용자 메뉴 로그아웃) |

### 8.2 FR → API (화면이 필요한 MVP FR 전체)

| FR | API | FR | API |
|---|---|---|---|
| FR-01 | EP-10 | FR-28 | EP-20, EP-21, EP-25, 2.3절(모든 일시 응답) |
| FR-02 | EP-01, EP-11 | FR-29 | EP-40, EP-43, EP-50 |
| FR-03 | EP-01, EP-02, EP-03 | FR-30 | EP-40 |
| FR-04 | EP-20, EP-21, EP-23, EP-13 | FR-31 | EP-40, EP-50, EP-51 |
| FR-05 | EP-22 | FR-32 | EP-40, EP-50, EP-51 |
| FR-06 | EP-24 | FR-33 | EP-40 |
| FR-07 | 2.2절(AT 필요한 모든 엔드포인트의 401), EP-02 | FR-34 | EP-40 |
| FR-08 | EP-10, EP-11, EP-12, EP-13, EP-23 | FR-35 | EP-40, EP-50 |
| FR-09 | EP-14, EP-15, EP-16 | FR-40 | EP-50 |
| FR-10 | EP-30 | FR-41 | EP-50 |
| FR-11 | EP-31 | FR-42 | EP-50, EP-40, EP-43(`initial`, `owner`) |
| FR-12 | EP-32 | FR-43 | EP-50, EP-51 |
| FR-13 | EP-33, EP-34 | FR-44 | EP-40, EP-50(폭과 무관하게 같은 데이터. 배치는 화면 책임) |
| FR-20 | EP-41, EP-42, EP-30 | FR-50 | EP-60 |
| FR-21 | EP-41, EP-42, EP-44, EP-45, EP-50 | FR-51 | EP-61 |
| FR-22 | EP-43 | FR-52 | EP-62, EP-63, EP-64 |
| FR-23 | EP-43, EP-44, EP-45 | FR-53 | EP-67 |
| FR-24 | EP-46 | FR-54 | EP-65, EP-63, EP-30 |
| FR-25 | EP-47 | FR-55 | EP-66 |
| FR-26 | EP-48, EP-49 | FR-56 | EP-62, EP-63, EP-65, EP-66, EP-67(만료 판정) |
| FR-27 | EP-40, EP-43, EP-50 | FR-57 | EP-70 |
| | | FR-58 | EP-71 |
| | | FR-59 | EP-72 |

### 8.3 다른 문서가 API 설계로 넘긴 사항 → 해결 위치

| 출처 | 넘긴 사항 | 해결 | 위치 |
|---|---|---|---|
| PRD 8.4절 | 엔드포인트 | 44개 | 3장, 4장 |
| PRD 8.4절 | 요청·응답 스키마 | 공통 자료형과 엔드포인트별 필드 표 | 2.4절, 4장 |
| PRD 8.4절 | 오류 코드와 메시지 체계 | RFC 9457 + 안정 코드, 문구는 화면이 코드로 고름 | 2.10절, 7장, Q-202 |
| PRD 8.4절 | 목록 페이지 나누기 방식 | 100건 커서, 판정 시각 고정 | 2.5절, Q-205 |
| PRD 8.4절 | 토큰 전달 방식 상세 | 본문 + Authorization, Go 발급 쿠키 | 2.2절, 5장, Q-203 |
| PRD 8.4절 | 인증·재설정 링크 주소 형식 | 용도별 화면 주소 + 프래그먼트 | 2.2절, Q-207 |
| 아키텍처 10.1절 | 오류 코드 체계(규칙 ID 대응) | 7장의 "관련 규칙" 열 | 7장, Q-202 |
| 아키텍처 10.1절 | 일시 형식(오프셋 붙은 현지 일시, 날짜) | 응답은 보는 회원 오프셋, 요청은 오프셋 없는 현지 값 | 2.3절, Q-204 |
| 아키텍처 10.1절 | 목록 페이지 나누기(100건, 커서 권장) | 권장대로 커서 | 2.5절, Q-205 |
| 아키텍처 10.1절 | Refresh Token 쿠키 이름·경로 | `__Secure-tc_rt`, `Path=/api/v1/auth/sessions` | 2.2절, Q-203 |
| 아키텍처 10.1절 | CSRF 헤더 이름 | `X-TCalendar-CSRF: 1` + Origin | 2.2절, Q-203 |
| 아키텍처 10.1절 | 링크 주소 형식(프래그먼트) | `/verify-email#`, `/verify-email-change#`, `/reset-password#` | 2.2절, Q-207 |
| 아키텍처 10.1절 | 429 응답 형식 | Problem + `Retry-After` + `retryAfterSeconds` | 2.9절, 2.10절, Q-202 |
| 아키텍처 10.1절 | 시간대 목록 제공 여부 | 제공(EP-25) | 4.3절, Q-211 |
| 아키텍처 10.1절 | 검증 전용 호출과 "확인 필요" 응답·확인 값 형식 | EP-42, EP-45, `confirmedClearedCompletionCount`, 409 | 6.5절, Q-206 |
| 아키텍처 10.1절 | 가입 인증·재설정 완료 응답(토큰 없음) | `204`, 토큰 없음, 재설정은 쿠키 삭제 | EP-12, EP-16, Q-210 |
| 아키텍처 Q-136 | 시간대 별칭 정규화가 필요하면 API 설계에서 | MVP는 정규화하지 않음, 목록은 대표 이름만 | EP-25, Q-211 |
| 아키텍처 6.1절, 7.8절, 6.3절 | 상세 주소 형식 / 오류 코드 → 입력 필드 매핑 | 상세 주소는 와이어프레임 Q-166이 구현 단계로 넘김(API 영향 없음) / `errors[].field` 점 경로 | 9.4절 / 2.10절 |
| 와이어프레임 8.4절 #1 | 다시 보내기 본인 확인과 이미 활성인 회원 응답, Q-107과의 일관성 | 식별자 + 비밀번호, 로그인과 같은 실패·잠금 계수, 활성은 `409 ALREADY_VERIFIED`. 비밀번호를 아는 사람에게만 상태를 알려 Q-107과 일관 | EP-11, 5.3절, Q-208 |
| 와이어프레임 8.4절 #2 | 로그인 잠금이 존재를 드러내지 않는 응답 형식 | 식별자 문자열 기준 계수(없는 식별자 포함), 같은 `429 LOGIN_LOCKED` | EP-01, 2.9절, Q-209 |
| 와이어프레임 8.4절 #3 | 링크 판정 시점, 용도 구별 주소 | 가입·변경 인증은 열 때, 재설정은 열 때 확인 + 제출 때 최종 판정, 용도별 주소 | 2.2절, EP-15, EP-16, Q-207 |
| 와이어프레임 8.4절 #4 | 완료 기록 삭제 확인용 건수 응답과 불일치 응답(날짜 목록 없음) | `clearedCompletionCount`, `409 COMPLETION_DELETION_CONFIRMATION_REQUIRED` | 6.5절, Q-206 |
| 와이어프레임 8.4절 #4 | 대기 요청 건수 조회 | EP-64 | Q-212 |
| 와이어프레임 8.4절 #4 | 일정 목록과 보낸 요청의 100건 단위 | EP-40, EP-62 커서 | 2.5절, Q-205 |
| 와이어프레임 8.4절 #4 | 정렬 3가지와 같은 기준 일시의 순서(Q-173, AC-91~AC-93) | `sort` 값과 동점 규칙 | 2.6절, Q-205 |
| 와이어프레임 8.4절 #4 | 철회 시각의 보관과 응답(Q-174) | `revokedAt`, `revokeReason`, 최신순. 보관 구조는 데이터 모델 단계 | EP-70, Q-213 |
| 이 문서 v0.1 미결 #1, #2 | 로그인 후 현재 비밀번호 재확인 실패 제한, 로그인 후 일반 요청 제한 | 회원당 연속 5회·15분(로그인 계수와 별도), 회원당 1분 300회·공유 대상 1분 10회 | 2.9절, Q-223, Q-224 |
| 와이어프레임 v0.3, PRD v0.7 변경 | 목록 정렬 선택을 주소 파라미터로, 철회 기록의 시각·사유, 완료 기록 확인은 건수만 | `sort` 파라미터(화면 주소와 같은 이름), `revokedAt`·`revokeReason`, 건수만 | 2.6절, EP-70, 6.5절 |
| 도메인 정의서, 사용자 시나리오 | API 설계로 넘긴 사항 없음 | - | - |

### 8.4 점검 결과
- 화면이 필요한 MVP FR 44건(FR-01~FR-09, FR-10~FR-13, FR-20~FR-29, FR-30~FR-35, FR-40~FR-44, FR-50~FR-59)이 모두 하나 이상의 엔드포인트에 연결된다(8.2절). FR-07은 공통 인증 규칙, FR-44는 화면 배치 요구라 데이터 엔드포인트(EP-40, EP-50)로 연결했다.
- 와이어프레임 화면 SCR-01~SCR-17이 모두 필요한 API를 가진다(8.1절). 모든 엔드포인트가 하나 이상의 화면에 쓰인다(EP-02, EP-64는 공통 틀).
- UC-01~UC-24 중 화면 없는 시스템 유스케이스 UC-18(만료), UC-22(미인증 가입 삭제)는 별도 엔드포인트 없이 조회·쓰기 시점의 판정(`EXPIRED` 상태, `409 SHARE_REQUEST_EXPIRED`, 기한 지난 가입의 `401`·식별자 재사용)으로 드러난다(아키텍처 ADR-04).
- 입력 문서들이 API 설계로 넘긴 사항은 모두 8.3절에서 해결 위치를 가진다.
- 이 문서가 참조하는 BR, UC, FR, AC, NFR, SC, SCR, ADR, Q, A는 입력 문서에 있는 ID다. Q-201~Q-224는 9장에서 정의한다. 이 문서의 A-xx(A-101~A-109)는 v0.2에서 모두 Q로 옮겨 본문에 남아 있지 않다(변경 이력과 9.1절의 대응표만 당시 번호를 둔다).

---

## 9. 의사결정 기록과 미결 사항

### 9.1 결정 사항 (Q-xx)

입력 문서가 "API 설계 단계에서 정한다"고 넘긴 사항을 정한 기록이다. 번호는 예약 범위 Q-201부터 매겼다. v0.2에서 확정한 Q-214~Q-224는 아래 "v0.2에서 확정한 결정"에 있다.

| ID | 질문 | 결정 | 관련 |
|---|---|---|---|
| Q-201 | API 기본 경로, 버전, 호환성은? | `/api/v1` 아래 같은 출처. 필드 추가는 같은 버전, 깨는 변경은 `/api/v2`를 함께 운영. 클라이언트는 모르는 필드·값을 무시, 서버는 모르는 요청 필드를 무시. 백엔드는 직전 웹 앱 빌드와 호환 | 2.1절, ADR-02 |
| Q-202 | 오류 응답 형식과 상태 코드는? | RFC 9457 Problem Details + `code`(안정 코드), `errors[]`(필드, 코드, 파라미터), `requestId`. 404는 없음·권한 없음 공용, 422는 규칙 위반, 409는 상태 충돌, 429는 `Retry-After`와 `retryAfterSeconds`. 화면 문구는 코드로 고르고 서버 `title`·`detail`은 표시하지 않음 | 2.10절, 7장, 아키텍처 7.8절, Q-94 |
| Q-203 | 토큰 전달과 쿠키·요청 위조 방어 상세는? | Access Token은 응답 본문 → `Authorization: Bearer`. Refresh Token은 `__Secure-tc_rt`(HttpOnly, Secure, SameSite=Strict, `Path=/api/v1/auth/sessions`, 14일, 호스트 전용). 갱신 `POST /auth/sessions/current/refresh`, 로그아웃 `DELETE /auth/sessions/current`. 모든 변경 메서드에 Origin 일치 + `X-TCalendar-CSRF: 1`. 비밀번호 변경은 현재 세션 회전 후 새 토큰 반환 | 2.2절, 5장, ADR-10, NFR-24, Q-79 |
| Q-204 | 일시·날짜·시간대 표현은? | 응답 일시는 보는 회원 시간대 오프셋의 RFC 3339(초 단위), 종일·조회 기간·회차는 `YYYY-MM-DD`, 요청 현지 일시는 날짜 + `HH:mm`(오프셋 없음, 소유자 시간대로 서버 해석), 기간은 `allDay`로 구분, 시간대는 IANA 이름 그대로 | 2.3절, ADR-06, BR-61 |
| Q-205 | 목록 페이지 나눔과 정렬 파라미터는? | 100건 고정 커서. 커서에 정렬 키, ID, 첫 페이지 판정 시각, 조건 지문을 담아 페이지 사이 중복·누락과 상태 판정 흔들림을 막음. `sort` = `startAsc`(기본)·`startDesc`·`endAsc`, 동점은 반대쪽 일시 오름차순 → ID 오름차순. 필터·정렬 파라미터 이름은 화면 주소와 같음 | 2.5절, 2.6절, Q-76, Q-167, Q-173, Q-177, AC-93 |
| Q-206 | 저장 전 안내·확인 호출 형식은? | 검증 전용 `POST /schedules/validations`, `POST /schedules/{id}/validations`가 `ValidationResult`(정해진 기간, DST 조정, 오류, 지워질 기록 수)를 200으로. 수정 저장에 `confirmedClearedCompletionCount`를 보내고 서버 재계산 수가 1 이상이며 다르면 `409 COMPLETION_DELETION_CONFIRMATION_REQUIRED`(현재 수). 날짜 목록은 주지 않음 | 6.5절, Q-112, Q-113, Q-139, Q-175, 아키텍처 7.3절 |
| Q-207 | 인증·재설정 링크의 주소와 판정 시점은? | 화면 주소 `/verify-email#값`, `/verify-email-change#값`, `/reset-password#값`으로 용도 구별, API도 용도별. 가입·변경 인증은 열 때 한 번에 판정·처리. 재설정은 열 때 소모하지 않는 확인(EP-15) + 제출 때 최종 판정(EP-16). 실패는 모두 `400 LINK_INVALID` | 2.2절, Q-163, NFR-28, 아키텍처 7.6절, 와이어프레임 8.4절 #3 |
| Q-208 | 인증 메일 다시 보내기의 본인 확인과 응답은? | 로그인 식별자 + 비밀번호(Q-162). 틀림·없음·탈퇴·기한 지남은 `401 INVALID_CREDENTIALS`로 로그인과 같고 **로그인 실패 계수를 공유**해 비밀번호 대입 우회를 막음. 잠금 중이면 `429 LOGIN_LOCKED`. 활성 회원 + 올바른 비밀번호는 `409 ALREADY_VERIFIED`. 성공은 `202` + 입력한 이메일. Q-107과의 일관성: 상태는 비밀번호를 아는 사람에게만 알려 로그인 응답과 같은 범위다 | EP-11, 5.3절, Q-107, Q-162, 와이어프레임 8.4절 #1 |
| Q-209 | 로그인 잠금 응답이 존재를 드러내지 않게 하려면? | 실패 계수의 키는 입력한 로그인 식별자 문자열이며 없는 식별자에도 같게 센다. 잠금 판정은 비밀번호 확인 전에 하고, 있든 없든 같은 `429 LOGIN_LOCKED`(같은 `Retry-After` 계산). 올바른 비밀번호는 계수를 0으로, 재설정 완료는 잠금 해제 | EP-01, 2.9절, NFR-22, Q-81, Q-97, 와이어프레임 8.4절 #2 |
| Q-210 | 가입 인증·재설정 완료 응답은? | 둘 다 `204`, 토큰을 발급하지 않음. 재설정 완료는 이 브라우저의 쿠키도 지움(모든 세션 폐기 반영) | EP-12, EP-16, Q-107, Q-114 |
| Q-211 | 시간대 목록을 제공하는가, 별칭은? | 제공한다(`GET /time-zones`, 내장 tzdata 대표 이름). 입력은 별칭도 받고 받은 이름 그대로 저장하며 MVP에서 정규화하지 않음(Q-136 유지). 가입은 지원하지 않는 값을 UTC로, 회원 정보 수정은 거부 | EP-25, EP-10, EP-21, Q-83, Q-136 |
| Q-212 | 받은 대기 요청 건수는 어떻게 조회하는가? | 전용 `GET /share-requests/received/count`(`pendingCount`)로 화면 진입·전환·새로고침 때 조회 | EP-64, Q-151, Q-168, Q-90 |
| Q-213 | 철회 기록은 어떻게 응답하는가? | `GET /shares`의 `revoked[]`에 `sharer`, `revokedAt`(보는 회원 오프셋), `revokeReason`을 `revokedAt` 최신순으로. 요청자에게만 주고 공유자에게는 빈 배열 | EP-70, Q-89, Q-174, BR-46 |

#### v0.2에서 확정한 결정 (Q-214~Q-224)

v0.1의 가정 A-101~A-109는 v0.2에서 모두 문서의 제안대로 확정해 Q-214~Q-222로 옮겼다(내용은 바꾸지 않았다). 같은 때 미결 #1·#2의 결과를 Q-223, Q-224로 정했다.

| 가정 | 결정 | 가정 | 결정 | 가정 | 결정 |
|---|---|---|---|---|---|
| A-101 | Q-214 | A-104 | Q-217 | A-107 | Q-220 |
| A-102 | Q-215 | A-105 | Q-218 | A-108 | Q-221 |
| A-103 | Q-216 | A-106 | Q-219 | A-109 | Q-222 |

| ID | 결정 | 근거와 영향 | 관련 |
|---|---|---|---|
| Q-214 | 일반 필드 수정(일정, 카테고리 이름, 표시 이름·시간대)은 버전 검사 없이 마지막 저장이 남는다. 되돌릴 수 없는 완료 기록 삭제만 확인 값으로 보호한다 (v0.2, A-101 확정) | 입력 문서에 낙관적 잠금 요구가 없고 Q-90이 실시간 반영을 하지 않는다. 필요해지면 `version` 필드와 `If-Match`를 하위 호환으로 추가할 수 있다(데이터 모델에 버전 값 필요) | 2.7절 |
| Q-215 | 일정 등록(EP-41)에 `Idempotency-Key`를 두지 않고, 웹 앱은 변경 POST를 자동 재전송하지 않는다 (v0.2, A-102 확정) | 다른 생성 요청은 유일성 규칙이 중복을 막는다. 네트워크 재전송으로 일정이 두 번 생길 위험은 남는다 | 2.8절, EP-41 |
| Q-216 | 필터 값 중 선택지에 없는 값(없는 ID, 철회된 공유자, 남의 카테고리)은 빼고 적용하고 `meta.ignoredFilters`로 알린다. 한 종류가 모두 빠지면 그 종류는 전체가 된다 (v0.2, A-103 확정) | 와이어프레임 6.3절 "철회되면 선택이 풀린다"를 서버 동작으로 옮긴 것. 오류로 거부하면 주소 파라미터로 열 때 화면이 깨지고, 없는 것과 남의 것을 같게 다뤄야 한다(NFR-26) | 2.6절, 2.11절, EP-40, EP-50 |
| Q-217 | 반복 일정 상세를 회차 지정 없이 열면 보는 회원 시간대로 오늘 00:00 이후에 시작하는 첫 회차, 없으면 마지막 회차를 보인다 (v0.2, A-104 확정) | Q-170의 "오늘 이후 첫 회차"를 오늘 진행 중인 회차를 포함하는 기준으로 해석 | EP-41, EP-43, 6.1절, Q-170 |
| Q-218 | 받은 대기 요청(EP-63)도 100건 커서로 나누고 요청 시각 오름차순(만료가 가까운 것 먼저)으로 준다. `nextCursor`가 있으면 화면은 `[ 더 보기 ]`를 보인다 (v0.2, A-105 확정) | 대기 요청 수에 상한이 없다. 와이어프레임 SCR-13에 `[ 더 보기 ]`가 추가된다(와이어프레임이 반영) | 2.5절, EP-63, SCR-13 |
| Q-219 | 공유 관계와 철회 기록(EP-70)은 나눠 불러오지 않는다 (v0.2, A-106 확정) | ACTIVE는 기준 데이터량 20개(NFR-12)이고 철회 기록은 요청자 쪽에만 쌓여 많지 않다. 와이어프레임 SCR-15에 더 보기가 없다 | EP-70 |
| Q-220 | 캘린더 조회 기간(EP-50)은 최대 42일이다 (v0.2, A-107 확정) | 월뷰 6주 격자가 42일이다. 무기한 반복 펼침 부하(NFR-13)에 상한을 둔다 | 2.5절, EP-50, 6.1절, 7.2절 |
| Q-221 | 일정 수정(EP-44)이 "기간이나 반복 규칙을 바꾸는 수정"인지는 입력을 해석한 기간·반복 규칙을 저장된 값과 비교해 서버가 정한다 (v0.2, A-108 확정) | PUT은 전체를 보내므로 필드 유무로 알 수 없다. 시간대 변경 뒤(Q-138) 제목만 고친 저장이 BR-28 시작일 요일 검사·BR-60 정리를 받지 않게 한다(Q-141) | EP-44 |
| Q-222 | SCR-06에서 링크 값은 메모리에만 두므로, 입력 중 새로고침하면 값이 없어 상태 B를 보이고 메일의 링크를 다시 열게 한다 (v0.2, A-109 확정) | 아키텍처 7.6절(값을 읽고 주소에서 지움)과 NFR-24(브라우저 저장소 미사용)를 따른 결과. 링크는 30분 동안 다시 열 수 있다 | 2.2절, EP-15, EP-16 |
| Q-223 | 로그인한 회원의 현재 비밀번호 재확인(EP-22 비밀번호 변경, EP-23 이메일 변경, EP-24 탈퇴) 실패에 제한을 두는가? (v0.1 미결 #1) 결정: 둔다. 세 엔드포인트를 합산해 **회원당 연속 5회 실패하면 마지막 실패 후 15분 동안** 재확인을 거부하고 `429 CURRENT_PASSWORD_LOCKED`(`Retry-After`, `retryAfterSeconds`)로 응답한다. 로그인 잠금(Q-81, Q-209)과 같은 방식(판정은 비밀번호 확인 전, 잠금 중에는 올바른 비밀번호도 거부, 올바른 비밀번호는 계수 0, 비밀번호 재설정 완료도 계수 0)이되 계수 키는 회원 ID이고 로그인 실패 계수와 섞지 않는다. 잠금 중에도 로그인 세션은 유지된다 | 탈취된 Access Token으로 현재 비밀번호를 대입해 계정을 넘겨받는 것(비밀번호·이메일 변경)을 막는다. 로그인 계수와 섞으면 본인의 다음 로그인까지 막히고, 로그인 식별자만 아는 제3자가 이 기능에 영향을 주는 경로가 생긴다. 저장은 로그인 실패처럼 PostgreSQL에 회원별 실패 수와 마지막 실패 시각(구조는 데이터 모델 단계) | 2.9절, EP-22~EP-24, 5.5·5.7·5.8절, 7.1절, Q-81, Q-97, Q-209 |
| Q-224 | 로그인 후 일반 요청에 제한을 두는가, 한도는? (v0.1 미결 #2) 결정: 둔다. Access Token을 검증한 뒤 **회원 ID 기준**으로 센다. (1) AT가 필요한 모든 엔드포인트 합산 **회원당 1분 300회**(토큰 버킷 용량 300, 초당 5개 채움). (2) 남용 소지가 있는 공유 대상 찾기(EP-60)와 공유 요청(EP-61)은 합산 **회원당 1분 10회**(용량 10, 6초에 1개)를 따로 두고 (1)에도 함께 센다. 초과는 `429 RATE_LIMITED`(`Retry-After`, `retryAfterSeconds`)로, IP 제한과 같은 코드의 의미를 "요청 빈도 제한"으로 넓힌다(화면 처리가 같아 코드를 나누지 않음). 판정은 본문 검증·자원 조회 전이라 대상의 존재를 드러내지 않는다. 저장은 Q-132와 같은 인스턴스 메모리 토큰 버킷이고, 웹 앱은 자동 재시도하지 않는다 | (1) 정상 사용에서 호출이 가장 많은 경우는 캘린더 화면 진입·뷰 전환 1회당 4건(EP-50, EP-51, EP-64, EP-20)과 등록·수정 화면의 지연 검증 호출(EP-42, EP-45)이다. 뷰를 1초에 한 번씩 넘겨도 분당 약 240건이고 보통은 분당 수십 건이라, 여러 탭을 함께 써도 막히지 않으면서 스크립트 폭주는 끊는 값으로 300을 정했다(v0.1 권장 예시의 60은 빠른 뷰 전환을 막을 수 있어 올렸다). (2) 공유 대상 한 명에 찾기 1회 + 요청 1회가 정상 흐름이라 오타 재시도를 포함해도 10회면 충분하다. EP-61도 대상이 없으면 `404 SHARE_TARGET_NOT_FOUND`로 존재를 알리므로 EP-60과 합산해야 우회가 없다. 로그인 식별자 존재는 숨기지 않지만(BR-54) 한 계정의 수집 속도를 하루 최대 약 1만 4천 건으로 묶고, 계정을 늘리는 길은 이메일 인증과 가입 IP 제한(Q-132)이 막는다. 인스턴스 수만큼 느슨해지는 것은 Q-132처럼 감수한다 | 2.9절, 2.11절, EP-60, EP-61, 7.1절, BR-30, BR-54, Q-132, 아키텍처 7.7절 |

### 9.2 [가정] 목록 (A-xx)

v0.2 기준 [가정]은 없다. v0.1의 A-101~A-109는 모두 Q-214~Q-222로 옮겼다(9.1절 대응표). 다음 가정은 A-110부터 매긴다.

### 9.3 미결 사항

| # | 사항 | 선택지와 권장 | 영향 | 상태 |
|---|---|---|---|---|
| 1 | 로그인한 회원의 현재 비밀번호 재확인(EP-22, EP-23, EP-24) 실패에 횟수 제한을 둘지 | 권장 (a) 회원당 연속 5회·15분, 로그인 잠금과 별개 | EP-22~EP-24 오류, 데이터 모델의 실패 기록 | 해결됨(v0.2, Q-223) |
| 2 | 로그인한 요청의 일반 요청 제한(예: EP-60 공유 대상 찾기의 대량 조회) | 권장 (a) 완만한 회원당 한도 | 2.9절, 인스턴스 메모리 제한(Q-132 방식) | 해결됨(v0.2, Q-224: 전체 1분 300회, EP-60·EP-61 합산 1분 10회) |
| 3 | 서비스 도메인 이름(아키텍처 10.5절 #3) | - | 링크 주소의 호스트(Q-207), `Origin` 비교 값(Q-203) | **배포 전 결정 필요** |

### 9.4 구현 단계로 넘기는 사항

| 사항 | 근거 |
|---|---|
| 이 문서로 OpenAPI 3.1 명세를 만들고, 프론트엔드 타입과 Zod 스키마·백엔드 바인딩을 그 명세와 맞추는 검사 | 필수 사항, 아키텍처 6.3절 |
| NFR-29 응답 시간 측정과, 넘을 때의 최소 응답 시간 값 | 2.11절, 아키텍처 10.6절 |
| 시간대 목록 생성 방법(빌드 때 tzdata에서 대표 이름 추출) | Q-211 |
| 오류 `title` 문구와 화면의 코드 → 문구 매핑(와이어프레임 6.7절 고정 문구) | Q-202 |
| 상세·수정 화면의 주소 형식(정적 내보내기, `?id=` 또는 패널) | 와이어프레임 Q-166, 아키텍처 6.1절 |
| 운영용 생존·준비 확인 엔드포인트(프록시 밖 비공개) | 아키텍처 7.11절 |
| 철회 시각, 실패 계수 키(로그인 식별자 문자열), 회원별 현재 비밀번호 재확인 실패 수와 마지막 실패 시각, 발송 기록의 저장 구조 | 데이터 모델 단계(Q-209, Q-213, Q-223) |
| 회원 요청 제한의 토큰 버킷 구현(회원 ID 키, 오래 쓰지 않은 버킷 정리) | Q-224, 아키텍처 7.7절 |
