# E2E 테스트 결과 보고서 (mobile)

| 항목 | 내용 |
|---|---|
| 대상 | TCalendar 개발 환경 https://localhost:9443 (`deploy/local/dev.ps1`로 호스트에 직접 띄운 구성: PostgreSQL 18·Go·Next.js 개발 서버·Caddy·Mailpit, 메일은 Mailpit) |
| 기준 문서 | docs/3-user-scenario.md v0.3 (SC-01 ~ SC-63) |
| 도구 | Playwright MCP `browser_run_code_unsafe` + `e2e/runner.js` |
| 화면 | 모바일 375×812, deviceScaleFactor 2, 터치(isMobile, hasTouch, Chromium) |
| 실행 | core(130초, 접미사 52), member(218초, 접미사 52), category(50초, 접미사 52), schedule(186초, 접미사 52), view(89초, 접미사 52), sharing(81초, 접미사 52) |
| 실행 완료 시각 | 2026-12-08T03:08:55.162Z (UTC) |
| 결과 | 전체 144단계: **통과 142**, **실패 0**, 실행 안 함 2 |

## 1. 요약

| 시나리오 | 제목 | 통과 | 실패 | 실행 안 함 |
|---|---|---:|---:|---:|
| [SC-01](#sc-01) | 민호의 시작: 가입부터 첫 일정까지 | 12 | 0 | 0 |
| [SC-02](#sc-02) | 지수의 요청: 휴대폰으로 가입하고 민호의 출장 일정 함께 보기 | 9 | 0 | 0 |
| [SC-03](#sc-03) | 공유 범위 바꾸기, 취소, 다시 공유받고 해제하기 | 8 | 0 | 0 |
| [SC-10](#sc-10) | 이메일 오타로 인증하지 못한 가입 | 4 | 0 | 1 |
| [SC-11](#sc-11) | 인증 링크가 만료된 가입자 | 6 | 0 | 0 |
| [SC-12](#sc-12) | 가입한 사실을 잊고 다시 가입한 회원의 계정 복구 | 7 | 0 | 0 |
| [SC-13](#sc-13) | 출장지의 시간대 안내와 회원 정보 수정 | 7 | 0 | 0 |
| [SC-14](#sc-14) | 이메일 주소 변경 | 4 | 0 | 0 |
| [SC-15](#sc-15) | 회원 탈퇴 | 6 | 0 | 0 |
| [SC-20](#sc-20) | 카테고리 추가와 이름 수정 | 6 | 0 | 0 |
| [SC-21](#sc-21) | 공유 중인 카테고리 삭제 | 6 | 0 | 0 |
| [SC-30](#sc-30) | 일정 등록과 입력 경계 | 6 | 0 | 0 |
| [SC-31](#sc-31) | 반복 일정 등록 | 6 | 0 | 0 |
| [SC-32](#sc-32) | 반복 일정 수정과 회차 완료 | 4 | 0 | 0 |
| [SC-33](#sc-33) | 휴대폰에서 터치로 일정 끌어 옮기기 | 5 | 0 | 0 |
| [SC-34](#sc-34) | 일광 절약 시간 전환일의 일정 | 6 | 0 | 0 |
| [SC-35](#sc-35) | 완료 표시, 카테고리 이동, 삭제와 공유 반영 | 6 | 0 | 0 |
| [SC-40](#sc-40) | 목록에서 기간과 필터로 조회하기 | 5 | 0 | 0 |
| [SC-41](#sc-41) | 반복 일정의 진행 상태 필터: 목록과 캘린더의 차이 | 2 | 0 | 0 |
| [SC-50](#sc-50) | 휴대폰에서 캘린더 뷰 전환과 필터 | 5 | 0 | 0 |
| [SC-51](#sc-51) | 시간대가 다른 공유 일정 보기와 읽기 전용 | 3 | 0 | 0 |
| [SC-60](#sc-60) | 공유 대상 찾기와 요청 입력 경계 | 8 | 0 | 0 |
| [SC-61](#sc-61) | 요청 취소, 거절과 다시 요청 | 4 | 0 | 0 |
| [SC-62](#sc-62) | 요청 만료와 동시 처리 | 2 | 0 | 1 |
| [SC-63](#sc-63) | 공유 관계 화면, 철회 기록과 공유 해제 | 5 | 0 | 0 |

## 2. 발견한 결함과 확인 사항

### 2.1 [높음] 하이드레이션 전에 제출하면 비밀번호가 URL 쿼리에 평문으로 남는다

- **상태**: 수정함 — 앱의 모든 `<form>`에 `method="post"`를 지정했다(11개 파일). 하이드레이션 전 제출은 POST /login으로 끝나 입력값이 URL에 남지 않는다. 재발 방지 정적 시험 frontend/src/shared/lib/formMethod.static.test.ts를 추가했다. SC-01 3x는 수정 후 재실행 결과다.
- **관련**: SC-01 3x · frontend/src/features/auth/ui/LoginForm.tsx:46 (SignupScreen.tsx:81, ResetPasswordScreen.tsx:89, member/ui/PasswordSection.tsx:59 등 비밀번호 입력 폼 공통)
- **재현**: /login을 연 직후(React 하이드레이션 전) 식별자·비밀번호를 넣고 [로그인]을 누른다. 개발 서버에서 load 이벤트(약 1.7초)부터 하이드레이션 완료(약 2.5초)까지 약 0.8초 구간에서 재현된다.
- **실제**: API 호출 없이 브라우저 기본 제출(GET)이 일어나 주소가 /login?loginId=…&password=… 이 된다. 비밀번호가 주소창, 방문 기록, 프록시·접근 로그에 남을 수 있다. 사용자에게는 아무 반응 없이 폼이 비워진 것으로 보인다. (스크린샷은 수정 후 재실행의 제출 직후 화면이다. 주소창은 캡처에 나오지 않아 단계 비고에 제출 뒤 URL을 남겼다.)
- **기대**: 하이드레이션 전에도 비밀번호가 URL에 실리지 않는다.
- **원인**: `<form>`에 method·action이 없어 JS가 붙기 전에는 기본값 GET으로 현재 주소에 제출된다.
- **제안**: 비밀번호를 담는 폼에 `method="post"`를 지정하거나(정적 호스팅이라 POST는 405로 끝나 값이 URL에 남지 않음), 하이드레이션 전에는 제출 버튼을 비활성화한다. 정적 내보내기 운영 빌드는 하이드레이션이 빠르지만 느린 회선에서는 같은 구간이 생긴다.

![SC-01_prehydration_password_in_url.png](screenshots/SC-01_prehydration_password_in_url.png)

### 2.2 [중간] 주뷰·일뷰에서 일정을 끌었다가 제자리에 놓아도 잡은 위치에 따라 시각이 바뀐다

- **상태**: 수정함 — 원인은 FullCalendar 7.1.5의 끌기 좌표 계산이다. 끌기 시작 칸은 누른 점에서 구하고, 이동 중 칸은 '일정 ∩ 시간 칸'의 가운데로 옮긴 점에서 구한다. 시간 칸이 1시간(48px)이고 끌기 단위가 15분이면 두 점이 다른 15분 단위를 가리켜, 잡은 위치만큼 시각이 바뀐다. 시간 칸을 끌기 단위와 같은 15분(12px)으로 바꾸고 시각 글자와 선은 1시간마다만 보이게 해 화면은 그대로 두었다(gridOptions.tsx: slotDuration 00:15, slotHeaderInterval 01:00, minorSlotClass). 빈 시간을 누르면 지금처럼 그 1시간 행의 정시로 등록한다. SC-33 4b는 수정 후 재실행 결과다(데스크톱·모바일 모두 가운데·위쪽·아래쪽 잡기에서 10:00 유지).
- **관련**: SC-33 4b · frontend/src/features/calendar/components/gridOptions.tsx (FullCalendar 끌기 설정. 수정 전 slotDuration 01:00·slotMinHeight 48·snapDuration 15분)
- **재현**: 주뷰에서 10:00~11:00 일정을 칩 위쪽(위 끝에서 4px)을 잡아 아래로 끌었다가 처음 위치로 되돌려 놓는다. 아래쪽(아래 끝에서 4px)을 잡아도 같은 방법으로 시험한다. 데스크톱(마우스)과 모바일(길게 눌러 끌기) 모두 재현된다.
- **실제**: 가운데를 잡으면 10:00 그대로지만, 위쪽을 잡으면 10:15(+15분), 아래쪽을 잡으면 09:30(−30분)으로 저장된다. 끌기 중 라벨도 같은 값을 보여 준다(라벨과 저장값은 일치). 수정 전에는 끌고 있는 일정이 10:00 자리에 그려져 있는데도 라벨은 '10:15 ~ 11:15 로 이동합니다'라고 안내했다(아래 스크린샷은 수정 후 재실행 화면으로, 위쪽을 잡고 제자리에 둔 상태에서 라벨이 '10:00 ~ 11:00'이다).
- **기대**: 잡은 지점과 놓은 지점이 같으면 이동량은 0이다. 시나리오처럼 '14:00 위치'에 놓으면 잡은 위치와 관계없이 14:00이 된다.
- **원인**: FullCalendar 7.1.5 HitDragging: initialHit는 누른 점에서, 이후 hit는 useEventCenter로 옮긴 점에서 계산한다(시간 칸 > 끌기 단위일 때 어긋남).
- **제안**: (반영함) 시간 칸을 끌기 단위와 같게 둔다. FullCalendar를 올릴 때 이 문제가 고쳐졌는지 확인하고, gridOptions.drag.test.tsx의 '칸 길이 = 끌기 단위' 시험과 E2E SC-33 4b로 회귀를 막는다.

![SC-33_drop_in_place_shift.png](screenshots/SC-33_drop_in_place_shift.png)

### 2.3 [낮음] 표시 이름이 같은 공유자는 필터 선택지에서 구별되지 않는다

- **관련**: SC-40·SC-50 시험 준비 중 관찰 · 필터 패널(공유자·카테고리)
- **재현**: 표시 이름이 '김민호'인 두 회원에게서 공유받는다.
- **실제**: 공유자 선택지에 '김민호'가 두 번, 카테고리에 '김민호 / 출장'이 두 번 보여 어느 쪽인지 알 수 없다.
- **기대**: 로그인 식별자 일부 등 구별 수단이 있으면 좋다. 다만 표시 이름만 보이는 것은 문서의 결정(ADR-05 등)과 충돌하지 않으므로 정책 판단이 필요하다.

### 2.4 [낮음] 375px 주뷰 제목의 날짜 범위가 중간에서 줄바뀜된다

- **관련**: 모바일 캘린더 도구 줄(CalendarToolbar)
- **실제**: '2027-01-10 ~ 2027-01-' / '16'처럼 날짜 중간에서 줄이 바뀐다.
- **기대**: 날짜 단위(예: '~' 앞뒤)로 줄바꿈되거나 한 줄에 들어간다.

![SC-02_filter_sharer.png](screenshots/SC-02_filter_sharer.png)

## 3. 시나리오별 결과

판정: PASS 통과, FAIL 실패, SKIP 실행 안 함(사유는 비고). 단계 번호는 시나리오 문서의 단계·예외 번호다.

### SC-01

**민호의 시작: 가입부터 첫 일정까지** · 묶음 `core`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1a 입력 오류 | 표시 이름 31자·비밀번호 7자는 입력 옆에 규칙을 안내하고 값을 유지한 채 거부 | ✅ PASS | 회원 가입 입력 내용을 확인해 주세요 (2건) 비밀번호: 비밀번호는 8~64자, 영문자와 숫자를 각각 1자 이상 입력해 주세요. 표시 이름: 표시 이름은 1~30자로 입력해 주세요. 로그인 식별자 * 4~20자, 영문 소문자, 숫자, 밑줄(_) 이메일 * 비밀번호 * 8~64자, 영문자와 숫자를 각각 1자 이상 비밀번호는 8~64자, 영문자와 숫자를 각각  |
| 1 가입 | 인증 대기 가입을 만들고 "인증 메일을 보냈습니다"와 입력한 이메일, 다시 가입 안내를 보인다 | ✅ PASS | 인증 메일을 보냈습니다 입력하신 이메일: minho_m52@example.com 메일의 링크를 24시간 안에 열어 인증을 마쳐 주세요. 주소가 틀렸다면 다른 로그인 식별자로 다시 가입해 주세요. 이 식별자는 가입 후 7일이 지나면 다시 쓸 수 있습니다. 회원 가입 메일이 오지 않나요? 로그인 식별자 비밀번호 인증 메일 다시 보내기 로그인으로 돌아가기 |
| 1b 식별자 중복 | 이미 쓰는 식별자는 사용할 수 없다고 안내 | ✅ PASS | 회원 가입 로그인 식별자 * 4~20자, 영문 소문자, 숫자, 밑줄(_) 사용할 수 없는 로그인 식별자입니다. 이메일 * 비밀번호 * 8~64자, 영문자와 숫자를 각각 1자 이상 보기 표시 이름 * 1~30자 (4/30) 안내: 시간대는 이 기기의 시간대(Asia/Seoul)로 정해지며 가입 후 회원 정보에서 바꿀 수 있습니다. 가입하기 이미 계정이 있나요 |
| 2 인증 링크 | 링크를 열면 활성 회원이 되고 인증 완료를 안내하며 로그인 화면으로 간다(자동 로그인 없음) | ✅ PASS | 메일 제목: [TCalendar] 이메일 인증을 완료해 주세요 / 화면: 안내: 이메일 인증이 완료되었습니다. 로그인해 주세요. 로그인 로그인 식별자 비밀번호 보기 로그인 비밀번호를 잊으셨나요? 회원 가입 / URL https://localhost:9443/login?done=verified |
| 3x 하이드레이션 전 제출(결함 1 회귀 확인) | 화면이 막 열린 직후 로그인을 눌러도 비밀번호가 주소(URL)에 남지 않는다 | ✅ PASS | 제출 뒤 URL: https://localhost:9443/login |
| 3 로그인 | 로그인하면 캘린더를 연다 | ✅ PASS |  |
| 4 카테고리 | '기본'만 있고 삭제·이름 변경 수단이 없다. '출장','교육','개인'을 추가한다 | ✅ PASS | 카테고리 새 카테고리 0/20 추가 내 카테고리 (4) 기 기본 일정 0건 읽기 전용 이름 변경과 삭제를 할 수 없습니다 출 출장 일정 0건 이름 수정 삭제 교 교육 일정 0건 이름 수정 삭제 개 개인 일정 0건 이름 수정 삭제 |
| 4a 이름 중복·공백 | '  출장  '은 공백 제거 후 같은 이름이라 거부 | ✅ PASS | 카테고리 새 카테고리 6/20 같은 이름의 카테고리가 이미 있습니다. 영문 대소문자는 구분하지 않습니다. 추가 내 카테고리 (4) 기 기본 일정 0건 읽기 전용 이름 변경과 삭제를 할 수 없습니다 출 출장 일정 0건 이름 수정 삭제 교 교육 일정 0건 이름 수정 삭제 개 개인 일정 0건 이름 수정 삭제 |
| 5 종일 일정 | '부산 출장'(출장, 2027-01-12~01-14, 시간 없음)을 종일 일정으로 저장 | ✅ PASS | {"allDay":true,"start":null,"end":null,"startDate":"2027-01-12","endDate":"2027-01-14"} |
| 5 시각 일정 | '고객사 화상 회의'(출장, 2027-01-13 15:00~16:00)를 서울 현지 시각으로 저장 | ✅ PASS | {"allDay":false,"start":"2027-01-13T15:00:00+09:00","end":"2027-01-13T16:00:00+09:00","startDate":null,"endDate":null} |
| 5 매주 반복 | 카테고리 미선택 매주 반복은 '기본'으로 등록되고 시작 요일 월요일이 자동 선택되어 해제할 수 없다 | ✅ PASS | 월 고정=true, 카테고리=기본 |
| 6 월뷰 | 월뷰(2027-01, 일요일 시작)에 '출'과 '기' 첫 글자가 표시된다 | ✅ PASS | 첫 열=일요일 일, 주간 영업 회의 회차 5개 |

<details open><summary>스크린샷</summary>

**1a 입력 오류** — `SC-01_signup_invalid.png`

<img src="screenshots/SC-01_signup_invalid.png" alt="SC-01_signup_invalid.png" width="360">

**1 가입** — `SC-01_signup_filled.png`

<img src="screenshots/SC-01_signup_filled.png" alt="SC-01_signup_filled.png" width="360">

**1 가입** — `SC-01_signup_sent.png`

<img src="screenshots/SC-01_signup_sent.png" alt="SC-01_signup_sent.png" width="360">

**1b 식별자 중복** — `SC-01_signup_duplicate_id.png`

<img src="screenshots/SC-01_signup_duplicate_id.png" alt="SC-01_signup_duplicate_id.png" width="360">

**2 인증 링크** — `SC-01_verify_done.png`

<img src="screenshots/SC-01_verify_done.png" alt="SC-01_verify_done.png" width="360">

**3x 하이드레이션 전 제출(결함 1 회귀 확인)** — `SC-01_prehydration_password_in_url.png`

<img src="screenshots/SC-01_prehydration_password_in_url.png" alt="SC-01_prehydration_password_in_url.png" width="360">

**3 로그인** — `SC-01_login_calendar.png`

<img src="screenshots/SC-01_login_calendar.png" alt="SC-01_login_calendar.png" width="360">

**4 카테고리** — `SC-01_categories_default.png`

<img src="screenshots/SC-01_categories_default.png" alt="SC-01_categories_default.png" width="360">

**4 카테고리** — `SC-01_categories_added.png`

<img src="screenshots/SC-01_categories_added.png" alt="SC-01_categories_added.png" width="360">

**4a 이름 중복·공백** — `SC-01_categories_duplicate.png`

<img src="screenshots/SC-01_categories_duplicate.png" alt="SC-01_categories_duplicate.png" width="360">

**5 종일 일정** — `SC-01_form_allday.png`

<img src="screenshots/SC-01_form_allday.png" alt="SC-01_form_allday.png" width="360">

**5 매주 반복** — `SC-01_form_weekly.png`

<img src="screenshots/SC-01_form_weekly.png" alt="SC-01_form_weekly.png" width="360">

**6 월뷰** — `SC-01_calendar_month.png`

<img src="screenshots/SC-01_calendar_month.png" alt="SC-01_calendar_month.png" width="360">

</details>

### SC-02

**지수의 요청: 휴대폰으로 가입하고 민호의 출장 일정 함께 보기** · 묶음 `core`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 가입·인증(뉴욕) | 브라우저 시간대 America/New_York로 활성 회원이 된다 | ✅ PASS | timeZone=America/New_York |
| 2a 부분 식별자 | 'minho'처럼 일부만 넣으면 찾을 수 없음 | ✅ PASS | 공유 요청 보내기 상대의 로그인 식별자 * 로그인 식별자를 정확히 입력해야 찾을 수 있습니다. 찾을 수 없습니다. 로그인 식별자를 정확히 입력해 주세요. 찾기 취소 |
| 2 대상 찾기 | 정확한 식별자를 넣으면 표시 이름 김민호만 보인다 | ✅ PASS | 공유 요청 보내기 상대의 로그인 식별자 * 로그인 식별자를 정확히 입력해야 찾을 수 있습니다. 찾기 찾은 사용자: 김민호 요청 메시지 * 0/200 취소 요청 보내기 |
| 3 요청 | 메시지를 넣어 요청하면 보낸 요청에 '김민호', 메시지, '대기 중', 만료 시각이 보인다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 + 공유 요청 김민호 대기 중 만료 2026-12-14 21:43 "1월 출장 일정에 맞춰 화상 회의를 잡으려고 합니다" 요청 시각 2026-12-07 21:43 요청 취소 |
| 4 받은 요청 | 민호의 받은 요청에 '이지수', 식별자, 메시지, 만료 시각이 보인다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 받은 요청 1건이 응답을 기다립니다 이지수 (jisu_m52) 만료 2026-12-15 11:43 "1월 출장 일정에 맞춰 화상 회의를 잡으려고 합니다" 요청 시각 2026-12-08 11:43 현재 공유 범위: 없음 거절 승인 |
| 5a 빈 범위 승인 | 카테고리를 하나도 고르지 않으면 승인할 수 없다 | ✅ PASS | 버튼 비활성=true  |
| 5 승인 | '출장'만 골라 승인하면 받은 요청에서 빠지고 범위 {출장}의 공유 관계가 생긴다 | ✅ PASS | {"receiving":[{"shareId":"01a25389-63ee-766d-8742-f5fe6816ac0b","sharer":{"displayName":"김민호","loginId":null,"withdrawn":false},"scope":[{"id":"01a25388-96df-771a-a069-3fe7fa92b12a","name":"출장","initi |
| 6 공유받은 일정(주뷰) | 주뷰 01-10~16에 '부산 출장' 종일, '고객사 화상 회의' 01-13 01:00~02:00이 보이고 '주간 영업 회의'는 없다 | ✅ PASS | 부산 출장, 2027-01-12 ~ 2027-01-14 종일, 시작 전, 공유받은 일정, 김민호, 읽기 전용 \| 고객사 화상 회의, 2027-01-13 01:00 ~ 02:00, 시작 전, 공유받은 일정, 김민호, 읽기 전용 |
| 7 공유자·카테고리 필터 | 공유자 선택지는 '나'와 '김민호'. 김민호만 켜면 민호의 일정만 보이고 카테고리에 '김민호 / 출장'이 있다 | ✅ PASS | 필터 (0) 공유자 (전체) 나 김민호 카테고리 (전체) 기본 김민호 / 출장 진행 상태 (전체) 반복 일정은 회차 기준 시작 전 진행 중 완료 기한 초과 종류가 다르면 모두 만족하는 일정만, 같은 종류 안에서는 하나라도 맞으면 보입니다. 초기화 결과 보기 |

<details open><summary>스크린샷</summary>

**2a 부분 식별자** — `SC-02_share_find_partial.png`

<img src="screenshots/SC-02_share_find_partial.png" alt="SC-02_share_find_partial.png" width="360">

**2 대상 찾기** — `SC-02_share_find_ok.png`

<img src="screenshots/SC-02_share_find_ok.png" alt="SC-02_share_find_ok.png" width="360">

**3 요청** — `SC-02_sent_pending.png`

<img src="screenshots/SC-02_sent_pending.png" alt="SC-02_sent_pending.png" width="360">

**4 받은 요청** — `SC-02_received.png`

<img src="screenshots/SC-02_received.png" alt="SC-02_received.png" width="360">

**5a 빈 범위 승인** — `SC-02_approve_empty.png`

<img src="screenshots/SC-02_approve_empty.png" alt="SC-02_approve_empty.png" width="360">

**5 승인** — `SC-02_approve_select.png`

<img src="screenshots/SC-02_approve_select.png" alt="SC-02_approve_select.png" width="360">

**5 승인** — `SC-02_approved.png`

<img src="screenshots/SC-02_approved.png" alt="SC-02_approved.png" width="360">

**6 공유받은 일정(주뷰)** — `SC-02_calendar_week_shared.png`

<img src="screenshots/SC-02_calendar_week_shared.png" alt="SC-02_calendar_week_shared.png" width="360">

**7 공유자·카테고리 필터** — `SC-02_filter_sharer.png`

<img src="screenshots/SC-02_filter_sharer.png" alt="SC-02_filter_sharer.png" width="360">

**7 공유자·카테고리 필터** — `SC-02_filter_applied.png`

<img src="screenshots/SC-02_filter_applied.png" alt="SC-02_filter_applied.png" width="360">

</details>

### SC-03

**공유 범위 바꾸기, 취소, 다시 공유받고 해제하기** · 묶음 `core`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 새 요청(ACTIVE 중) | ACTIVE 관계가 있어도 대기 중 요청이 없으면 새 요청이 된다 | ✅ PASS | HTTP 201 |
| 1a 중복 대기 요청 | 대기 중 요청이 있으면 새 요청은 거부된다 | ✅ PASS | 공유 요청 보내기 상대의 로그인 식별자 * 로그인 식별자를 정확히 입력해야 찾을 수 있습니다. 찾기 찾은 사용자: 김민호 요청 메시지 * 5/200 이 사용자에게 보낸 요청이 아직 응답을 기다리고 있습니다. 응답이 오거나 만료된 뒤 다시 요청할 수 있습니다. 취소 요청 보내기 |
| 2 범위 교체 승인 | 승인 화면에 현재 범위 {출장}이 미리 선택되어 있고 '교육'을 더해 승인하면 범위가 {출장, 교육}으로 교체된다 | ✅ PASS | 미리 선택=true |
| 3 교육 반영 | 지수의 카테고리 필터에 '김민호 / 교육'이 생긴다 | ✅ PASS | ["기본","김민호/출장","김민호/교육"] |
| 4 공유자 취소 | 민호가 공유 관계 화면에서 지수의 공유를 확인 후 취소하면 공유 중 목록에서 빠진다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 공유 관계가 없습니다. 공유 요청 보내기 공유받는 중 (0) 공유받는 관계가 없습니다. 내가 공유 중 (0) 공유 중인 관계가 없습니다. 철회된 관계 기록 (0) 철회된 관계가 없습니다. |
| 5 철회 기록 | 지수의 캘린더에서 민호 일정이 사라지고 공유 관계 화면에 '철회됨'(공유자 취소)이 보인다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 공유받는 중 (0) 공유받는 관계가 없습니다. 내가 공유 중 (0) 공유 중인 관계가 없습니다. 철회된 관계 기록 (1) 김민호 철회됨 \| 종료 사유: 공유자 취소 철회 시각 2026-12-07 21:44 |
| 6 재요청·새 관계 | 다시 요청하고 승인하면 미리 선택된 범위 없이 새 관계가 생기고 이전 철회 기록은 남는다 | ✅ PASS | 미리 선택=false / 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 공유받는 중 (1) 김민호 범위: 출장 공유 해제 내가 공유 중 (0) 공유 중인 관계가 없습니다. 철회된 관계 기록 (1) 김민호 철회됨 \| 종료 사유: 공유자 취소 철회 시각 2026-12-07 21:44 |
| 7 요청자 해제 | 지수가 확인 후 해제하면 철회됨(요청자 해제)이 되고 민호의 일정이 사라진다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 공유받는 중 (0) 공유받는 관계가 없습니다. 내가 공유 중 (0) 공유 중인 관계가 없습니다. 철회된 관계 기록 (2) 김민호 철회됨 \| 종료 사유: 요청자 해제 철회 시각 2026-12-07 21:44 김민호 철회됨 \| 종료 사유: 공유자 취소 철회 시각 2026-12-07 21:44 |

<details open><summary>스크린샷</summary>

**1a 중복 대기 요청** — `SC-03_request_duplicate.png`

<img src="screenshots/SC-03_request_duplicate.png" alt="SC-03_request_duplicate.png" width="360">

**2 범위 교체 승인** — `SC-03_approve_preselected.png`

<img src="screenshots/SC-03_approve_preselected.png" alt="SC-03_approve_preselected.png" width="360">

**4 공유자 취소** — `SC-03_cancel_confirm.png`

<img src="screenshots/SC-03_cancel_confirm.png" alt="SC-03_cancel_confirm.png" width="360">

**4 공유자 취소** — `SC-03_canceled_sharer_view.png`

<img src="screenshots/SC-03_canceled_sharer_view.png" alt="SC-03_canceled_sharer_view.png" width="360">

**5 철회 기록** — `SC-03_revoked_record.png`

<img src="screenshots/SC-03_revoked_record.png" alt="SC-03_revoked_record.png" width="360">

**6 재요청·새 관계** — `SC-03_reshared.png`

<img src="screenshots/SC-03_reshared.png" alt="SC-03_reshared.png" width="360">

**7 요청자 해제** — `SC-03_released.png`

<img src="screenshots/SC-03_released.png" alt="SC-03_released.png" width="360">

</details>

### SC-10

**이메일 오타로 인증하지 못한 가입** · 묶음 `member`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 오타 이메일 가입 | 형식 검사를 통과해 인증 대기 가입을 만들고 입력한 이메일(오타)과 다시 가입 안내를 보인다 | ✅ PASS | 인증 메일을 보냈습니다 입력하신 이메일: sujin_m52@example.con 메일의 링크를 24시간 안에 열어 인증을 마쳐 주세요. 주소가 틀렸다면 다른 로그인 식별자로 다시 가입해 주세요. 이 식별자는 가입 후 7일이 지나면 다시 쓸 수 있습니다. 회원 가입 메일이 오지 않나요? 로그인 식별자 비밀번호 인증 메일 다시 보내기 로그인으로 돌아가기 |
| 2 인증 전 로그인 | 토큰 없이 "이메일 인증 필요" 안내, 다시 보내기 수단, 입력한 이메일을 보인다 | ✅ PASS | 이메일 인증이 필요합니다 입력하신 이메일: sujin_m52@example.con 메일의 링크를 24시간 안에 열어 인증을 마쳐 주세요. 주소가 틀렸다면 다른 로그인 식별자로 다시 가입해 주세요. 이 식별자는 가입 후 7일이 지나면 다시 쓸 수 있습니다. 회원 가입 메일이 오지 않나요? 로그인 식별자 비밀번호 인증 메일 다시 보내기 로그인으로 돌아가기 |
| 2a 다시 보내기 | 다시 보내기를 누르면 같은 안내를 보이고 같은 주소로 다시 보낸다 | ✅ PASS | 이메일 인증이 필요합니다 입력하신 이메일: sujin_m52@example.con 메일의 링크를 24시간 안에 열어 인증을 마쳐 주세요. 주소가 틀렸다면 다른 로그인 식별자로 다시 가입해 주세요. 이 식별자는 가입 후 7일이 지나면 다시 쓸 수 있습니다. 회원 가입 메일이 오지 않나요? |
| 3 같은 식별자 재가입 | 인증 대기 가입이 쓰는 식별자로는 다시 가입할 수 없다 | ✅ PASS | 회원 가입 로그인 식별자 * 4~20자, 영문 소문자, 숫자, 밑줄(_) 사용할 수 없는 로그인 식별자입니다. 이메일 * 비밀번호 * 8~64자, 영문자와 숫자를 각각 1자 이상 보기 표시 이름 * 1~30자 (3/30) 안내: 시간대는 이 기기의 시간대(Asia/Seoul)로 정해지며 |
| 4 7일 뒤 삭제 | 인증하지 않은 가입은 7×24시간 뒤 삭제되어 식별자를 다시 쓸 수 있다 | ⏭ SKIP | 서버 시계를 7일 앞당길 수 없어 실행하지 않음(주기 작업은 백엔드 통합 시험으로 검증됨) |

<details open><summary>스크린샷</summary>

**1 오타 이메일 가입** — `SC-10_signup_typo.png`

<img src="screenshots/SC-10_signup_typo.png" alt="SC-10_signup_typo.png" width="360">

**2 인증 전 로그인** — `SC-10_login_unverified.png`

<img src="screenshots/SC-10_login_unverified.png" alt="SC-10_login_unverified.png" width="360">

**2a 다시 보내기** — `SC-10_resend.png`

<img src="screenshots/SC-10_resend.png" alt="SC-10_resend.png" width="360">

**3 같은 식별자 재가입** — `SC-10_signup_pending_id.png`

<img src="screenshots/SC-10_signup_pending_id.png" alt="SC-10_signup_pending_id.png" width="360">

</details>

### SC-11

**인증 링크가 만료된 가입자** · 묶음 `member`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 로그인 없이 캘린더 | 캘린더 주소로 들어가면 로그인 화면으로 보내고 데이터를 주지 않는다 | ✅ PASS | https://localhost:9443/login?next=%2Fcalendar%3Fview%3Dmonth%26date%3D2027-03-01&done=required |
| 3 유효하지 않은 링크 | 쓸 수 없는 인증 링크를 열면 "유효하지 않은 링크"와 다시 받기 수단을 보인다 | ✅ PASS | 24시간 경과는 시계 제어가 없어 쓸 수 없는 토큰으로 같은 화면을 확인. 이메일 인증 오류: 유효하지 않은 링크입니다. 인증 링크는 발급 후 24시간 동안만 유효하고 한 번만 쓸 수 있습니다. 인증 메일 다시 받기 |
| 4 다시 보내기 후 L1 무효 | 다시 보내면 새 링크 L2를 보내고 L1은 무효가 된다 | ✅ PASS | 이메일 인증 오류: 유효하지 않은 링크입니다. 인증 링크는 발급 후 24시간 동안만 유효하고 한 번만 쓸 수 있습니다. 인증 메일 다시 받기 |
| 5 L2로 인증 | L2를 열면 활성 회원이 되고 인증 완료를 안내하며 로그인할 수 있다 | ✅ PASS | 안내: 이메일 인증이 완료되었습니다. 로그인해 주세요. 로그인 로그인 식별자 비밀번호 보기 로그인 비밀번호를 잊으셨나요? 회원 가입 |
| 5a 쓴 링크 재사용 | 인증에 쓴 L2를 다시 열면 "유효하지 않은 링크"다 | ✅ PASS | 이메일 인증 오류: 유효하지 않은 링크입니다. 인증 링크는 발급 후 24시간 동안만 유효하고 한 번만 쓸 수 있습니다. 인증 메일 다시 받기 |
| 4a 다시 보내기 한도 | 60분 안에 다시 보내기 3번 뒤 4번째는 메일 없이 잠시 뒤 다시 시도하라고 안내한다 | ✅ PASS | 이메일 인증이 필요합니다 입력하신 이메일: ratelim_m52@example.com 메일의 링크를 24시간 안에 열어 인증을 마쳐 주세요. 주소가 틀렸다면 다른 로그인 식별자로 다시 가입해 주세요. 이 식별자는 가입 후 7일이 지나면 다시 쓸 수 있습니다. 회원 가입 메일이 오지 않나요? 로그인 식별자 비밀번호 인증 메일 다시 보내기 오류: 잠시 뒤 다시 |

<details open><summary>스크린샷</summary>

**1 로그인 없이 캘린더** — `SC-11_anon_redirect.png`

<img src="screenshots/SC-11_anon_redirect.png" alt="SC-11_anon_redirect.png" width="360">

**3 유효하지 않은 링크** — `SC-11_link_invalid.png`

<img src="screenshots/SC-11_link_invalid.png" alt="SC-11_link_invalid.png" width="360">

**4 다시 보내기 후 L1 무효** — `SC-11_L1_invalid.png`

<img src="screenshots/SC-11_L1_invalid.png" alt="SC-11_L1_invalid.png" width="360">

**5 L2로 인증** — `SC-11_L2_verified.png`

<img src="screenshots/SC-11_L2_verified.png" alt="SC-11_L2_verified.png" width="360">

**5a 쓴 링크 재사용** — `SC-11_L2_reused.png`

<img src="screenshots/SC-11_L2_reused.png" alt="SC-11_L2_reused.png" width="360">

**4a 다시 보내기 한도** — `SC-11_resend_limited.png`

<img src="screenshots/SC-11_resend_limited.png" alt="SC-11_resend_limited.png" width="360">

</details>

### SC-12

**가입한 사실을 잊고 다시 가입한 회원의 계정 복구** · 묶음 `member`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 이미 쓰는 이메일로 가입 | 정상 가입과 같은 안내와 입력한 그대로의 이메일을 보이고, 메일은 "이미 가입된 이메일" 안내가 간다 | ✅ PASS | 메일: [TCalendar] 이미 가입된 이메일입니다 |
| 2 로그인 5회 실패 후 잠금 | 5번 실패하면 매번 같은 메시지, 6번째부터 15분 동안 거부한다 | ✅ PASS | 로그인 로그인 식별자 비밀번호 보기 오류: 로그인 식별자 또는 비밀번호가 올바르지 않습니다. \| 로그인 로그인 식별자 비밀번호 보기 오류: 로그인 식별자 또는 비밀번호가 올바르지 않습니다. \| 로그인 로그인 식별자 비밀번호 보기 오류: 로그인 식별자 또는 비밀번호가 올바르지 않습니다. \| 로그인 로그인 식별자 비밀번호 보기 오류: 로그인 식별자 또는 비밀번호가 올바르지 않습니다. \| 로그인 로그인 식별자 비밀번호 보기 오류: 로그인 식별자 또는 비밀번호가 올바르지 않습니다. \| 로그인 로그인 식별자 비밀번호 보기 오류: 로 |
| 3 재설정 요청 | 이메일을 넣으면 계정 존재와 무관한 같은 안내를 보이고 재설정 링크를 보낸다 | ✅ PASS | 비밀번호 재설정 로그인 식별자 또는 이메일 * 재설정 링크 보내기 안내: 입력하신 정보와 일치하는 계정이 있으면 재설정 링크를 이메일로 보냈습니다. 링크는 30분 동안 유효합니다. 메일이 오지 않으면 잠시 뒤 다시 요청해 주세요. 로그인으로 돌아가기 |
| 3a 없는 계정 | 없는 식별자로 요청해도 같은 안내를 보인다 | ✅ PASS | 비밀번호 재설정 로그인 식별자 또는 이메일 * 재설정 링크 보내기 안내: 입력하신 정보와 일치하는 계정이 있으면 재설정 링크를 이메일로 보냈습니다. 링크는 30분 동안 유효합니다. 메일이 오지 않으면 잠시 뒤 다시  |
| 4 새 비밀번호 | 7자 비밀번호는 정책 안내와 함께 거부, 정책에 맞는 값이면 바뀌고 로그인 화면으로 간다 | ✅ PASS | 새 비밀번호 설정 새 비밀번호 * 8~64자, 영문자와 숫자를 각각 1자 이상 비밀번호는 8~64자, 영문자와 숫자를 각각 1자 이상 입력해 주세요. 보기 비밀번호 변경 → https://localhost:9443/login?done=reset |
| 5 새 비밀번호로 로그인 | 잠금이 풀리고 새 비밀번호로 바로 로그인된다 | ✅ PASS |  |
| 4b 쓴 재설정 링크 | 이미 쓴 R1을 다시 열면 "유효하지 않은 링크"와 재설정 다시 요청 수단을 보인다 | ✅ PASS | 새 비밀번호 설정 오류: 유효하지 않은 링크입니다. 재설정 링크는 30분 동안만 유효하고 한 번만 쓸 수 있습니다. 재설정 다시 요청 |

<details open><summary>스크린샷</summary>

**1 이미 쓰는 이메일로 가입** — `SC-12_signup_existing_email.png`

<img src="screenshots/SC-12_signup_existing_email.png" alt="SC-12_signup_existing_email.png" width="360">

**2 로그인 5회 실패 후 잠금** — `SC-12_login_locked.png`

<img src="screenshots/SC-12_login_locked.png" alt="SC-12_login_locked.png" width="360">

**3 재설정 요청** — `SC-12_reset_requested.png`

<img src="screenshots/SC-12_reset_requested.png" alt="SC-12_reset_requested.png" width="360">

**4 새 비밀번호** — `SC-12_reset_weak.png`

<img src="screenshots/SC-12_reset_weak.png" alt="SC-12_reset_weak.png" width="360">

**4 새 비밀번호** — `SC-12_reset_done.png`

<img src="screenshots/SC-12_reset_done.png" alt="SC-12_reset_done.png" width="360">

**4b 쓴 재설정 링크** — `SC-12_reset_reused.png`

<img src="screenshots/SC-12_reset_reused.png" alt="SC-12_reset_reused.png" width="360">

</details>

### SC-13

**출장지의 시간대 안내와 회원 정보 수정** · 묶음 `member`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 시간대 불일치 안내 | 브라우저(서울)와 회원(뉴욕) 시간대가 다르면 안내 띠를 보이고 일시는 뉴욕 기준이다 | ✅ PASS | TCalendar + 일정 안내: 이 브라우저의 시간대(Asia/Seoul)가 회원 시간대와 다릅니다. 회원 정보 < 2027-01-17 ~ 2027-01-23 > 오늘 월 주 일 필터 (0) 일 17 월 18 화 19 수 20 목 21 금 22 토 23 종일 서울 워크숍, 2027-0 |
| 2 회원 정보 수정 | 식별자는 수정 수단이 없고 표시 이름을 바꿀 수 있다 | ✅ PASS | displayName=이지수 PM |
| 3a 틀린 현재 비밀번호 | 현재 비밀번호를 틀리면 변경이 거부된다 | ✅ PASS | TCalendar + 일정 안내: 이 브라우저의 시간대(Asia/Seoul)가 회원 시간대와 다릅니다. 회원 정보 계정 회원 정보 계정 보안 비밀번호 변경 ▾ 현재 비밀번호 * 현재 비밀번호가 올바르지 않습니다. 새 비밀번호 * 8~64자, 영문자와 숫자 각 1자 이상 안내: 변경하면  |
| 3 비밀번호 변경 | 바꾸면 이 기기는 유지되고 다른 기기는 다음 갱신 때 로그인 화면으로 간다 | ✅ PASS | 다른 기기 갱신 401, 이 기기 갱신 200 |
| 2a 시간대 변경 | Asia/Seoul로 바꾸면 'NY 팀 주간 점검'은 23:00, '데일리 스탠드업'은 22:30~22:45이고 안내가 사라진다 | ✅ PASS | NY 팀 주간 점검, 2027-01-20 23:00 ~ 2027-01-21 00:00, 시작 전 \| 데일리 스탠드업, 2027-01-17 22:30 ~ 22:45, 시작 전, 반복 |
| 2b 다시 뉴욕으로 | 다시 America/New_York으로 바꾸면 '데일리 스탠드업'이 08:30~08:45로 돌아온다 | ✅ PASS | 2027-01-20T08:30:00-05:00 |
| 4 로그아웃 | 로그아웃하면 이 기기 세션만 끝나고 로그인 화면으로 간다 | ✅ PASS | https://localhost:9443/login |

<details open><summary>스크린샷</summary>

**1 시간대 불일치 안내** — `SC-13_tz_banner.png`

<img src="screenshots/SC-13_tz_banner.png" alt="SC-13_tz_banner.png" width="360">

**2 회원 정보 수정** — `SC-13_profile_saved.png`

<img src="screenshots/SC-13_profile_saved.png" alt="SC-13_profile_saved.png" width="360">

**3a 틀린 현재 비밀번호** — `SC-13_password_wrong_current.png`

<img src="screenshots/SC-13_password_wrong_current.png" alt="SC-13_password_wrong_current.png" width="360">

**3 비밀번호 변경** — `SC-13_password_changed.png`

<img src="screenshots/SC-13_password_changed.png" alt="SC-13_password_changed.png" width="360">

**2a 시간대 변경** — `SC-13_tz_changed.png`

<img src="screenshots/SC-13_tz_changed.png" alt="SC-13_tz_changed.png" width="360">

**4 로그아웃** — `SC-13_logged_out.png`

<img src="screenshots/SC-13_logged_out.png" alt="SC-13_logged_out.png" width="360">

</details>

### SC-14

**이메일 주소 변경** · 묶음 `member`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 이메일 변경 요청 | 현재 비밀번호를 확인받아 새 주소로 인증 링크를 보내고, 회원 정보에는 기존 주소만 보인다 | ✅ PASS | 계정 회원 정보 계정 보안 비밀번호 변경 ▸ 이메일 변경 ▾ 새 이메일 주소 * 현재 비밀번호 * 완료: 인증 메일을 보냈습니다. 새 주소로 간 링크를 24시간 안에 열면 이메일이 바뀌고, 그 전까지는 현재 이메일이 쓰입니다. 인증 메일 보내기 회원 탈퇴 ▸ |
| 2 변경 전 재설정 | 링크를 열기 전 재설정 메일은 기존 주소로 간다 | ✅ PASS | 기존 주소로 수신 |
| 3 링크로 변경 완료 | 새 주소의 링크를 열면 이메일이 바뀐다 | ✅ PASS | 이메일 변경 확인 완료: 이메일이 변경되었습니다. 로그인 |
| 1b 다른 회원이 쓰는 주소 | 화면은 정상 요청과 같은 안내이고 정보는 바뀌지 않는다 | ✅ PASS | 계정 회원 정보 계정 보안 비밀번호 변경 ▸ 이메일 변경 ▾ 새 이메일 주소 * 현재 비밀번호 * 완료: 인증 메일을 보냈습니다. 새 주소로 간 링크를 24시간 안에 열면 이메일이 바뀌고, 그 전까지는 현재 이메일이 |

<details open><summary>스크린샷</summary>

**1 이메일 변경 요청** — `SC-14_email_change_sent.png`

<img src="screenshots/SC-14_email_change_sent.png" alt="SC-14_email_change_sent.png" width="360">

**3 링크로 변경 완료** — `SC-14_email_changed.png`

<img src="screenshots/SC-14_email_changed.png" alt="SC-14_email_changed.png" width="360">

**1b 다른 회원이 쓰는 주소** — `SC-14_email_change_taken.png`

<img src="screenshots/SC-14_email_change_taken.png" alt="SC-14_email_change_taken.png" width="360">

</details>

### SC-15

**회원 탈퇴** · 묶음 `member`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 탈퇴 안내 | 탈퇴를 고르면 삭제·철회·취소와 되돌릴 수 없다는 안내를 보이고 비밀번호를 다시 확인받는다 | ✅ PASS | TCalendar + 일정 계정 회원 정보 계정 보안 비밀번호 변경 ▸ 이메일 변경 ▸ 회원 탈퇴 ▾ 탈퇴하면 다음과 같이 됩니다. 일정과 카테고리가 삭제됩니다. 공유 관계가 모두 철회됩니다. 대기 요청이 모두 취소됩니다. 보낸 요청의 메시지가 지워집니다. 이 로그인 식별자는 다시 쓸 수 없습니다. 되돌릴 수 없습니다. 회원 탈퇴 캘린더 목록 카테고리 공유 |
| 1a 틀린 비밀번호 | 비밀번호를 틀리면 탈퇴되지 않는다 | ✅ PASS | GET /me 200 |
| 2 탈퇴 | 비밀번호를 넣어 탈퇴하면 로그인이 끝난다 | ✅ PASS | URL https://localhost:9443/login?done=withdrawn, GET /me 401 |
| 3 요청자 화면 | 지수의 공유 관계 화면에 '철회됨'(회원 탈퇴), 상대 '탈퇴한 회원'이 보이고 도윤의 일정이 사라진다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 공유받는 중 (0) 공유받는 관계가 없습니다. 내가 공유 중 (0) 공유 중인 관계가 없습니다. 철회된 관계 기록 (1) 탈퇴한 회원 철회됨 \| 종료 사유: 회원 탈퇴 철회 시각 2026-12-07 21:49 |
| 4 민호·수진 화면 | 민호의 보낸 요청은 '취소됨'·'탈퇴한 회원', 수진의 받은 요청에서 도윤의 요청이 사라진다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 + 공유 요청 탈퇴한 회원 취소됨 "민호가 도윤에게" 요청 시각 2026-12-08 11:49 |
| 5 재가입 | 탈퇴한 식별자로는 다시 가입할 수 없고 새 식별자와 같은 이메일로는 가입된다 | ✅ PASS | 옛 식별자 409 LOGIN_ID_UNAVAILABLE, 새 식별자 202 |

<details open><summary>스크린샷</summary>

**1 탈퇴 안내** — `SC-15_withdraw_dialog.png`

<img src="screenshots/SC-15_withdraw_dialog.png" alt="SC-15_withdraw_dialog.png" width="360">

**1a 틀린 비밀번호** — `SC-15_withdraw_wrong_pw.png`

<img src="screenshots/SC-15_withdraw_wrong_pw.png" alt="SC-15_withdraw_wrong_pw.png" width="360">

**2 탈퇴** — `SC-15_withdrawn.png`

<img src="screenshots/SC-15_withdrawn.png" alt="SC-15_withdrawn.png" width="360">

**3 요청자 화면** — `SC-15_requester_after_withdraw.png`

<img src="screenshots/SC-15_requester_after_withdraw.png" alt="SC-15_requester_after_withdraw.png" width="360">

**4 민호·수진 화면** — `SC-15_sent_canceled_withdrawn.png`

<img src="screenshots/SC-15_sent_canceled_withdrawn.png" alt="SC-15_sent_canceled_withdrawn.png" width="360">

</details>

### SC-20

**카테고리 추가와 이름 수정** · 묶음 `category`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 기본만 | '기본'만 있고 삭제·이름 변경 수단이 없다 | ✅ PASS | 카테고리 새 카테고리 0/20 추가 내 카테고리 (1) 기 기본 일정 0건 읽기 전용 이름 변경과 삭제를 할 수 없습니다 카테고리를 추가해 일정을 분류해 보세요. |
| 2~4 추가·공백·대소문자 | '운동' 추가, '  Study  '는 'Study'로 저장, 'study'는 같은 이름이라 거부 | ✅ PASS | ["기본","운동","Study"] / 카테고리 새 카테고리 5/20 같은 이름의 카테고리가 이미 있습니다. 영문 대소문자는 구분하지 않습니다. 추가 내 카테고리 (3) 기 기본 일정 0건 읽기 전용 이름 변경과 삭제를 |
| 2a 경계 | 21자·공백만·기본은 거부하고 20자는 통과 | ✅ PASS | ["기본","운동","Study","나나나나나나나나나나나나나나나나나나나나"] |
| 5 자기 이름 대소문자 변경 | 'Study'를 'STUDY'로 바꾸는 것은 허용 | ✅ PASS |  |
| 6 이름 변경과 첫 글자 | '운동'을 '헬스'로 바꾸면 소속 일정의 캘린더 첫 글자가 '헬'로 바뀐다 | ✅ PASS |  |
| 6a 첫 글자 같은 카테고리 | '학교'와 '학원'을 함께 둘 수 있다 | ✅ PASS | 201, 201 |

<details open><summary>스크린샷</summary>

**1 기본만** — `SC-20_only_default.png`

<img src="screenshots/SC-20_only_default.png" alt="SC-20_only_default.png" width="360">

**2~4 추가·공백·대소문자** — `SC-20_duplicate_case.png`

<img src="screenshots/SC-20_duplicate_case.png" alt="SC-20_duplicate_case.png" width="360">

**2a 경계** — `SC-20_name_bounds.png`

<img src="screenshots/SC-20_name_bounds.png" alt="SC-20_name_bounds.png" width="360">

**5 자기 이름 대소문자 변경** — `SC-20_rename_case.png`

<img src="screenshots/SC-20_rename_case.png" alt="SC-20_rename_case.png" width="360">

**6 이름 변경과 첫 글자** — `SC-20_initial_changed.png`

<img src="screenshots/SC-20_initial_changed.png" alt="SC-20_initial_changed.png" width="360">

</details>

### SC-21

**공유 중인 카테고리 삭제** · 묶음 `category`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1a 기본 삭제 불가 | '기본'에는 삭제 수단이 없고 직접 요청도 거부된다 | ✅ PASS | DELETE 기본 → 422 DEFAULT_CATEGORY_PROTECTED |
| 1 삭제 영향 안내 | '교육' 삭제를 고르면 일정 4건 이동, 지수 범위 축소, 도윤 공유 종료를 안내하고 확인을 받는다 | ✅ PASS | '교육' 카테고리를 삭제할까요? 삭제하면 다음과 같이 바뀝니다. 일정 4건이 '기본' 카테고리로 옮겨집니다. 한도윤 님과의 공유는 범위가 비어 끝납니다(철회됨, 범위 소멸). 이지수 님과의 공유 범위가 '출장'으로 줄어듭니다. 이 작업은 되돌릴 수 없습니다. 취소 카테고리 삭제 |
| 1c 확인 단계 취소 | 취소하면 아무것도 바뀌지 않는다 | ✅ PASS |  |
| 2 삭제 확정 | 일정 4건은 '기본'으로 옮겨지고, 지수와의 관계는 {출장}, 도윤과의 관계는 철회됨(범위 소멸) | ✅ PASS | {"receiving":[{"shareId":"01a2538f-f16f-7cf6-a864-980b966b8009","sharer":{"displayName":"김민호","loginId":null,"withdrawn":false},"scope":[{"id":"01a2538f-f0eb-7952-bfb4-9f4242953a51","name":"출장","initi |
| 3 지수 조회 | 옮겨진 일정은 보이지 않고 카테고리 필터에서 '김민호 / 교육'이 사라진다 | ✅ PASS | ["기본","출장"] |
| 4 도윤 조회 | 민호의 일정과 공유자 '김민호'가 사라지고 공유 관계 화면에 철회됨(범위 소멸) | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 공유받는 중 (0) 공유받는 관계가 없습니다. 내가 공유 중 (0) 공유 중인 관계가 없습니다. 철회된 관계 기록 (1) 김민호 철회됨 \| 종료 사유: 범위 소멸 철회 시각 2026-12-08 11:51 |

<details open><summary>스크린샷</summary>

**1 삭제 영향 안내** — `SC-21_delete_impact.png`

<img src="screenshots/SC-21_delete_impact.png" alt="SC-21_delete_impact.png" width="360">

**2 삭제 확정** — `SC-21_deleted.png`

<img src="screenshots/SC-21_deleted.png" alt="SC-21_deleted.png" width="360">

**4 도윤 조회** — `SC-21_scope_vanished.png`

<img src="screenshots/SC-21_scope_vanished.png" alt="SC-21_scope_vanished.png" width="360">

</details>

### SC-30

**일정 등록과 입력 경계** · 묶음 `schedule`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 날짜를 눌러 등록 | 월뷰에서 3/5를 누르면 시작·종료 일자에 2027-03-05가 채워진다 | ✅ PASS | 2027-03-05 ~ 2027-03-05 |
| 2a 시작 시각만 | 시간은 둘 다 넣거나 둘 다 비워야 한다고 거부한다 | ✅ PASS | 일정 등록 제목 * 5/100 카테고리 기본 시작 일자 * 시작 시각 종료 일자 * 종료 시각 시작 시각과 종료 시각을 함께 입력해 주세요. 시간 지정 안 함(종일) 시간대: Asia/Seoul 반복 반복 안 함 매일 매주 매월 매년 메모 0/1000 취소 저장 |
| 2 카테고리 미선택 | '치과 예약' 10:00~11:00을 카테고리 없이 저장하면 '기본'으로 등록된다 | ✅ PASS | {"allDay":false,"start":"2027-03-05T10:00:00+09:00","end":"2027-03-05T11:00:00+09:00","startDate":null,"endDate":null} |
| 2b·2c 입력 경계 | 종료 일자가 시작보다 앞서거나 제목 101자·메모 1,001자는 입력 옆 안내와 함께 거부하고 값을 유지한다 | ✅ PASS | 제목 유지 길이 101 / 일정 등록 입력 내용을 확인해 주세요 (3건) 제목: 1~100자로 입력해 주세요. 종료 일자: 종료가 시작보다 앞설 수 없습니다. 메모: 1000자 이하로 입력해 주세요. 제목 * 101/100 1~100자로 입력해 주세요. 카테고리 기본 시작 일자 * 시작 시각 종료 일자 * 종료가 시작보다 앞설 수 없습니다. 종료 시각 시간 지정 안 함(종일) 시간대 |
| 3 여러 날 종일 | '제주 여행' 03-19~03-21 시간 없음은 종일 일정으로 월뷰에 3일에 걸쳐 보인다 | ✅ PASS | {"allDay":true,"start":null,"end":null,"startDate":"2027-03-19","endDate":"2027-03-21"} |
| 4 길이 0 일정 | '과제 제출 마감' 03-10 23:59~23:59는 시작=종료로 허용된다 | ✅ PASS | HTTP 201 |

<details open><summary>스크린샷</summary>

**1 날짜를 눌러 등록** — `SC-30_form_prefilled.png`

<img src="screenshots/SC-30_form_prefilled.png" alt="SC-30_form_prefilled.png" width="360">

**2a 시작 시각만** — `SC-30_only_start_time.png`

<img src="screenshots/SC-30_only_start_time.png" alt="SC-30_only_start_time.png" width="360">

**2b·2c 입력 경계** — `SC-30_input_bounds.png`

<img src="screenshots/SC-30_input_bounds.png" alt="SC-30_input_bounds.png" width="360">

**3 여러 날 종일** — `SC-30_multi_day.png`

<img src="screenshots/SC-30_multi_day.png" alt="SC-30_multi_day.png" width="360">

</details>

### SC-31

**반복 일정 등록** · 묶음 `schedule`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 매주 월·수·금 | 매주 반복에서 시작 요일 월요일은 자동 선택·해제 불가, 수·금을 더해 무기한 저장 | ✅ PASS | {"frequency":"WEEKLY","weekdays":["MON","WED","FRI"],"end":{"type":"NONE","untilDate":null}} |
| 2 매월 31일 보정 | '월세 이체' 03-31 매월은 04-30이고 2028-02는 02-29로 보정된다 | ✅ PASS | 04-30=true, 2028-02-29=true |
| 3 반복 종료일 포함 | '학기 수업' 화·목, 종료일 06-17이면 06-17 회차까지 포함한다 | ✅ PASS | 06-17 포함=true |
| 3a 종료일이 시작보다 앞섬 | 반복 종료일을 시작 일자보다 앞으로 넣으면 저장을 거부한다 | ✅ PASS | 일정 등록 제목 * 6/100 카테고리 기본 헬스 시작 일자 * 시작 시각 종료 일자 * 종료 시각 시간 지정 안 함(종일) 시간대: Asia/Seoul 반복 반복 안 함 매일 매주 매월 매년 요일 일 월 화(고정) 수 목 금 토 종료 무기한 종료일 반복 종료일 * 반복 종료일은 시작  |
| 1a 회차 겹침 | 매일 반복을 2일 종일로 저장하면 거부, 22:00~다음 날 06:00은 허용 | ✅ PASS | 2일 종일 422 VALIDATION_FAILED, 22~06시 201 |
| 4 목록과 캘린더 | 목록에는 반복 일정이 1건씩, 캘린더에는 회차마다 나온다 | ✅ PASS | 목록 1건, 주뷰 회차 3개 |

<details open><summary>스크린샷</summary>

**1 매주 월·수·금** — `SC-31_weekly_mwf.png`

<img src="screenshots/SC-31_weekly_mwf.png" alt="SC-31_weekly_mwf.png" width="360">

**3a 종료일이 시작보다 앞섬** — `SC-31_until_before_start.png`

<img src="screenshots/SC-31_until_before_start.png" alt="SC-31_until_before_start.png" width="360">

**4 목록과 캘린더** — `SC-31_list_recurring.png`

<img src="screenshots/SC-31_list_recurring.png" alt="SC-31_list_recurring.png" width="360">

**4 목록과 캘린더** — `SC-31_week_occurrences.png`

<img src="screenshots/SC-31_week_occurrences.png" alt="SC-31_week_occurrences.png" width="360">

</details>

### SC-32

**반복 일정 수정과 회차 완료** · 묶음 `schedule`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 회차 완료 | 03-01, 03-03 회차에 완료를 표시하면 그 회차만 완료로 기록된다 | ✅ PASS | 완료 회차 2개 |
| 3 회차만 수정 불가 | 특정 회차만 수정하는 수단은 없고 전체 수정만 있다 | ✅ PASS | 상세 버튼: ,<,>,완료 해제,수정,삭제 |
| 4 시각만 전체 수정 | 18:00~19:00으로 바꾸면 확인 없이 저장되고 완료 기록이 유지된다 | ✅ PASS | 확인 창=0, 2027-03-01T18:00:00+09:00 |
| 4a 요일 변경 시 확인 | 시작 03-02·화목으로 바꾸면 완료 기록 2건 삭제 확인을 받고, 취소하면 저장되지 않는다 | ✅ PASS | 완료 기록 2건이 지워집니다 기간 또는 반복 규칙을 바꾸면 새 회차와 맞지 않는 완료 표시 2건이 지워집니다. |

<details open><summary>스크린샷</summary>

**1 회차 완료** — `SC-32_occurrence_completed.png`

<img src="screenshots/SC-32_occurrence_completed.png" alt="SC-32_occurrence_completed.png" width="360">

**4a 요일 변경 시 확인** — `SC-32_completion_delete_confirm.png`

<img src="screenshots/SC-32_completion_delete_confirm.png" alt="SC-32_completion_delete_confirm.png" width="360">

</details>

### SC-33

**휴대폰에서 터치로 일정 끌어 옮기기** · 묶음 `schedule`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 2~3 날짜 칸으로 끌기 | '치과 예약'을 03-09 칸에 놓으면 2027-03-09 10:00~11:00으로 바뀌고 1초 안에 성공을 알린다 | ✅ PASS | 끌기 라벨: 2027-03-09 10:00 ~ 11:00 로 이동합니다 (놓으면 바로 저장)\| / {"allDay":false,"start":"2027-03-09T10:00:00+09:00","end":"2027-03-09T11:00:00+09:00","startDate":null,"endDate":null} |
| 1 쓸어 스크롤 | 끌기가 아닌 쓸기는 화면 스크롤이고 일정은 움직이지 않는다 | ✅ PASS | 쓸기 뒤 일정 2027-03-09T10:00:00+09:00 |
| 4 주뷰 15분 단위 | 주뷰에서 끌면서 라벨이 14:00 ~ 15:00을 가리킬 때 놓으면 15분 단위로 14:00~15:00이 된다 | ✅ PASS | 끌기 중 라벨 변화: 12:15 → 12:30 → 12:45 → 13:00 → 13:15 → 13:30 → 13:45 → 14:00 / 저장 2027-03-09T14:00:00+09:00 |
| 4b 제자리에 놓기(결함 2 회귀 확인) | 일정을 끌고 나갔다가 같은 자리에 놓으면 시각이 바뀌지 않는다(칩의 가운데·위쪽·아래쪽 어디를 잡아도) | ✅ PASS | 원래 10:00~11:00. center 잡기 → 끌기 라벨 10:00 ~ 11:00, 저장 10:00 / top 잡기 → 끌기 라벨 10:00 ~ 11:00, 저장 10:00 / bottom 잡기 → 끌기 라벨 10:00 ~ 11:00, 저장 10:00 |
| 2a 반복 회차 끌기 불가 | '헬스 PT' 회차는 끌기가 시작되지 않는다 | ✅ PASS | 라벨: "\|" |

<details open><summary>스크린샷</summary>

**2~3 날짜 칸으로 끌기** — `SC-33_dragging.png`

<img src="screenshots/SC-33_dragging.png" alt="SC-33_dragging.png" width="360">

**2~3 날짜 칸으로 끌기** — `SC-33_dropped.png`

<img src="screenshots/SC-33_dropped.png" alt="SC-33_dropped.png" width="360">

**4 주뷰 15분 단위** — `SC-33_week_dragging_14.png`

<img src="screenshots/SC-33_week_dragging_14.png" alt="SC-33_week_dragging_14.png" width="360">

**4 주뷰 15분 단위** — `SC-33_week_dropped.png`

<img src="screenshots/SC-33_week_dropped.png" alt="SC-33_week_dropped.png" width="360">

**4b 제자리에 놓기(결함 2 회귀 확인)** — `SC-33_drop_in_place_shift.png`

<img src="screenshots/SC-33_drop_in_place_shift.png" alt="SC-33_drop_in_place_shift.png" width="360">

</details>

### SC-34

**일광 절약 시간 전환일의 일정** · 묶음 `schedule`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1~2 DST 시작일 반복 회차 | 매일 02:30~04:00(03-08~03-19)의 03-14 회차는 03:30~05:00, 03-15부터 02:30~04:00 | ✅ PASS | 서울 회의 대응, 2027-03-14 03:30 ~ 05:00, 시작 전, 반복 \| 서울 회의 대응, 2027-03-15 02:30 ~ 04:00, 시작 전, 반복 |
| 1a 없는 시각 사전 안내 | 03-14 02:30~04:00 입력 시 시작이 03:30으로 정해진다는 안내를 보이고 저장하면 03:30~04:00 | ✅ PASS |  저장되는 시각은 03:30입니다. / 2027-03-14T03:30:00-04:00 |
| 1b 시작이 종료보다 늦어짐 | 02:30~03:15는 이유를 안내하고 저장을 거부하며 입력값을 유지한다 | ✅ PASS | 일정 등록 제목 * 6/100 카테고리 기본 시작 일자 * 시작 시각 종료 일자 * 종료 시각 시간 지정 안 함(종일) 시간대: America/New_York 안내: 시작 2027-03-14 02:30: America/New_York의 일광 절약 시간 시작으로 존재하지 않는 시각입니다. 저장되는 시각은 03:30입니다. 오류: 정해진 시작 03:30이 종료 03:15보다 늦어 저장할 수 없습 |
| 1c 반복 첫 회차 | '야간 서버 점검'(03-14 시작 매일 02:30~03:15)은 거부 없이 저장되고 첫 회차는 03:30~04:15 | ✅ PASS | HTTP 201 |
| 3~4 DST를 걸친 일정 끌기 | '데이터센터 이전 작업'(03-13 22:00~03-14 04:00)을 03-12로 끌면 03-12 22:00~03-13 04:00 | ✅ PASS | {"allDay":false,"start":"2027-03-12T22:00:00-05:00","end":"2027-03-13T04:00:00-05:00","startDate":null,"endDate":null} |
| 5 DST 종료일 반복 | '백업 확인'(매일 01:30~01:45)의 11-07 회차는 앞의 01:30(UTC-4)부터 | ✅ PASS | 2027-11-07T01:30:00-04:00 |

<details open><summary>스크린샷</summary>

**1~2 DST 시작일 반복 회차** — `SC-34_dst_week.png`

<img src="screenshots/SC-34_dst_week.png" alt="SC-34_dst_week.png" width="360">

**1a 없는 시각 사전 안내** — `SC-34_dst_notice.png`

<img src="screenshots/SC-34_dst_notice.png" alt="SC-34_dst_notice.png" width="360">

**1b 시작이 종료보다 늦어짐** — `SC-34_dst_reject.png`

<img src="screenshots/SC-34_dst_reject.png" alt="SC-34_dst_reject.png" width="360">

**3~4 DST를 걸친 일정 끌기** — `SC-34_dst_drag.png`

<img src="screenshots/SC-34_dst_drag.png" alt="SC-34_dst_drag.png" width="360">

</details>

### SC-35

**완료 표시, 카테고리 이동, 삭제와 공유 반영** · 묶음 `schedule`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 미리 완료 | 시작 전 일정 '출장비 정산'도 완료로 표시된다 | ✅ PASS |  |
| 2 요청자에게 완료로 보임 | 지수에게도 완료로 보이고 완료 표시 수단이 없다 | ✅ PASS | 일정 상세 김 출장비 정산 완료 읽기 전용 김민호 님이 공유한 일정 기간 2027-03-04 20:00 ~ 21:00 (America/New_York) 카테고리 김민호 / 출장 반복 없음 메모 (메모 없음) 닫기 |
| 3 완료 해제 | 완료를 해제하면 현재 시각 기준 시작 전으로 다시 판정한다 | ✅ PASS | 일정 상세 출 출장비 정산 시작 전 기간 2027-03-05 10:00 ~ 11:00 (Asia/Seoul) 카테고리 출장 반복 없음 메모 (메모 없음) 완료로 표시 수정 삭제 |
| 4 카테고리 이동 | '팀 회식'을 '개인'으로 바꾸면 지수의 다음 조회부터 빠진다 | ✅ PASS | ["출장비 정산","대전 출장"] |
| 5 삭제 | '대전 출장'을 확인 후 삭제하면 지수의 조회에서도 사라진다 | ✅ PASS | ["출장비 정산"] |
| 5a 요청자의 직접 요청 | 지수가 삭제·완료를 서버에 직접 요청하면 거부된다 | ✅ PASS | DELETE 404, 완료 404 |

<details open><summary>스크린샷</summary>

**1 미리 완료** — `SC-35_completed.png`

<img src="screenshots/SC-35_completed.png" alt="SC-35_completed.png" width="360">

**2 요청자에게 완료로 보임** — `SC-35_shared_completed.png`

<img src="screenshots/SC-35_shared_completed.png" alt="SC-35_shared_completed.png" width="360">

**4 카테고리 이동** — `SC-35_category_move.png`

<img src="screenshots/SC-35_category_move.png" alt="SC-35_category_move.png" width="360">

**5 삭제** — `SC-35_delete_confirm.png`

<img src="screenshots/SC-35_delete_confirm.png" alt="SC-35_delete_confirm.png" width="360">

</details>

### SC-40

**목록에서 기간과 필터로 조회하기** · 묶음 `view`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 필터 없는 목록 | 시작 일시 오름차순, 반복은 1건, 공유받은 카테고리는 '김민호 / 출장' | ✅ PASS | 등장 위치 56,111,165,216,283,327 |
| 2 기간 03-01~03-07 | '서울 고객 미팅'과 '주간 1:1'이 나오고 맞닿기만 한 일정과 '부산 출장'은 빠진다 | ✅ PASS | ["도윤 시안","주간 1:1","서울 고객 미팅"] |
| 3 공유자 필터 | 선택지는 '나', '김민호', '한도윤'(철회된 수진 없음). 김민호만 고르면 민호의 일정만 | ✅ PASS | 필터 (0) 공유자 (전체) 나 김민호 한도윤 카테고리 (전체) 기본 출장 김민호 / 출장 한도윤 / 디자인 진행 상태 (전체) 반복 일정은 전체 기준 시작 전 진행 중 완료 기한 초과 기간(종료일 포함) 시작 종료 종류가 다르면 모두 만족하는 일정만, 같은 종류 안에서는 하나라도 맞으 |
| 4~5 카테고리 필터와 AND | '출장'과 '김민호 / 출장'이 따로 있고, 공유자 {나,김민호}+카테고리 {출장(지수)}는 지수의 '출장'만 | ✅ PASS | ["뉴욕 출장 준비"] |
| 1a 종료 일시 정렬 | 종료 오름차순으로 바꾸면 뉴욕 출장 준비, 서울 고객 미팅, Q1 마감 알림, 부산 출장, 주간 1:1 순이고 새로고침해도 유지 | ✅ PASS | 유지=true, 위치 56,165,232,276,318 |

<details open><summary>스크린샷</summary>

**1 필터 없는 목록** — `SC-40_list_all.png`

<img src="screenshots/SC-40_list_all.png" alt="SC-40_list_all.png" width="360">

**2 기간 03-01~03-07** — `SC-40_list_period.png`

<img src="screenshots/SC-40_list_period.png" alt="SC-40_list_period.png" width="360">

**3 공유자 필터** — `SC-40_list_sharer_filter.png`

<img src="screenshots/SC-40_list_sharer_filter.png" alt="SC-40_list_sharer_filter.png" width="360">

**1a 종료 일시 정렬** — `SC-40_list_sort_end.png`

<img src="screenshots/SC-40_list_sort_end.png" alt="SC-40_list_sort_end.png" width="360">

</details>

### SC-41

**반복 일정의 진행 상태 필터: 목록과 캘린더의 차이** · 묶음 `view`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1~3 목록 상태 필터(일정 단위) | 기한 초과 → '비타민 먹기', 완료 → '오리엔테이션 과제', 진행 중 → '헬스 PT' | ✅ PASS | 기한 초과 ["비타민 먹기"], 완료 ["오리엔테이션 과제"], 진행 중 ["헬스 PT"]. 시나리오 날짜(2027-03) 대신 실행일(2026-12-08) 기준 상대 날짜로 준비 |
| 4~5 캘린더 상태 필터(회차 단위) | 기한 초과는 '비타민 먹기'의 미완료 회차만, 완료는 완료한 회차만 보인다 | ✅ PASS | 기한 초과 회차 "title":"비타민 먹기" / 완료 회차 "title":"비타민 먹기" |

<details open><summary>스크린샷</summary>

**1~3 목록 상태 필터(일정 단위)** — `SC-41_list_overdue.png`

<img src="screenshots/SC-41_list_overdue.png" alt="SC-41_list_overdue.png" width="360">

**4~5 캘린더 상태 필터(회차 단위)** — `SC-41_calendar_overdue.png`

<img src="screenshots/SC-41_calendar_overdue.png" alt="SC-41_calendar_overdue.png" width="360">

</details>

### SC-50

**휴대폰에서 캘린더 뷰 전환과 필터** · 묶음 `view`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 월뷰 | 내 일정에는 카테고리 첫 글자, 공유받은 일정에는 다른 표시가 보이고 페이지 가로 스크롤이 없다 | ✅ PASS |  |
| 2 주뷰와 소유자 | 주뷰의 01-13 01:00~02:00에 '고객사 화상 회의'가 있고 눌러서 소유자 '김민호'를 확인한다 | ✅ PASS | 고객사 화상 회의, 2027-01-13 01:00 ~ 02:00, 시작 전, 공유받은 일정, 김민호, 읽기 전용 |
| 3 일뷰 이동 | 일뷰로 바꾸고 다음 날, 오늘로 이동하면 해당 날짜가 보인다 | ✅ PASS | https://localhost:9443/calendar?view=day&date=2027-01-14 → https://localhost:9443/calendar?view=day&date=2026-12-07 |
| 4 필터 | 카테고리 '김민호 / 출장'만 고르면 민호의 '출장' 일정만 보인다 | ✅ PASS |  |
| 4a·1a 화면 회전과 320px | 가로로 돌려도 필터가 유지되고 320px에서도 가로 스크롤 없이 쓸 수 있다 | ✅ PASS | 필터 유지=true, 320px 월뷰 가로 스크롤 없음=true, 주뷰=true |

<details open><summary>스크린샷</summary>

**1 월뷰** — `SC-50_month.png`

<img src="screenshots/SC-50_month.png" alt="SC-50_month.png" width="360">

**2 주뷰와 소유자** — `SC-50_week_owner.png`

<img src="screenshots/SC-50_week_owner.png" alt="SC-50_week_owner.png" width="360">

**3 일뷰 이동** — `SC-50_day_today.png`

<img src="screenshots/SC-50_day_today.png" alt="SC-50_day_today.png" width="360">

**4 필터** — `SC-50_filter_sheet.png`

<img src="screenshots/SC-50_filter_sheet.png" alt="SC-50_filter_sheet.png" width="360">

**4 필터** — `SC-50_filtered.png`

<img src="screenshots/SC-50_filtered.png" alt="SC-50_filtered.png" width="360">

**4a·1a 화면 회전과 320px** — `SC-50_w320_month.png`

<img src="screenshots/SC-50_w320_month.png" alt="SC-50_w320_month.png" width="360">

**4a·1a 화면 회전과 320px** — `SC-50_w320_week.png`

<img src="screenshots/SC-50_w320_week.png" alt="SC-50_w320_week.png" width="360">

</details>

### SC-51

**시간대가 다른 공유 일정 보기와 읽기 전용** · 묶음 `core`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 3 읽기 전용 상세 | 공유받은 일정 상세에 '김민호 / 출장', 진행 상태가 보이고 수정·삭제·완료 수단이 없다 | ✅ PASS | 일정 상세 김 고객사 화상 회의 시작 전 읽기 전용 김민호 님이 공유한 일정 기간 2027-01-13 01:00 ~ 02:00 (America/New_York) 카테고리 김민호 / 출장 반복 없음 메모 (메모 없음) 닫기 |
| 3a 서버 직접 요청 | 공유받은 일정의 수정·삭제·완료 직접 요청은 모두 거부된다 | ✅ PASS | DELETE 404, PUT 404, 완료 404 |
| 4 끌기 불가 | 공유받은 일정은 끌 수 없다(끌기 표식 없음) | ✅ PASS | 커서=auto |

<details open><summary>스크린샷</summary>

**3 읽기 전용 상세** — `SC-51_detail_readonly.png`

<img src="screenshots/SC-51_detail_readonly.png" alt="SC-51_detail_readonly.png" width="360">

</details>

### SC-60

**공유 대상 찾기와 요청 입력 경계** · 묶음 `sharing`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 부분 식별자 | 일부만 넣으면 찾을 수 없음 | ✅ PASS | 공유 요청 보내기 상대의 로그인 식별자 * 로그인 식별자를 정확히 입력해야 찾을 수 있습니다. 찾을 수 없습니다. 로그인 식별자를 정확히 입력해 주세요. 찾기 취소 |
| 2 이메일 | 이메일로는 찾지 않는다 | ✅ PASS | 공유 요청 보내기 상대의 로그인 식별자 * 로그인 식별자를 정확히 입력해야 찾을 수 있습니다. 찾을 수 없습니다. 로그인 식별자를 정확히 입력해 주세요. 찾기 취소 |
| 3 자기 자신 | 자기 식별자에는 요청할 수 없다고 안내 | ✅ PASS | 공유 요청 보내기 상대의 로그인 식별자 * 로그인 식별자를 정확히 입력해야 찾을 수 있습니다. 자기 자신에게는 요청할 수 없습니다. 찾기 취소 |
| 1a 인증 대기 식별자 | 인증 대기 가입의 식별자도 찾을 수 없음 | ✅ PASS | 공유 요청 보내기 상대의 로그인 식별자 * 로그인 식별자를 정확히 입력해야 찾을 수 있습니다. 찾을 수 없습니다. 로그인 식별자를 정확히 입력해 주세요. 찾기 취소 |
| 4 정확한 식별자 | 표시 이름 '한도윤'만 보인다 | ✅ PASS |  |
| 5 메시지 경계 | 빈 메시지·공백만·201자는 거부하고 정상 메시지는 요청된다 | ✅ PASS | 빈 값·공백·201자: 버튼 비활성 / 버튼 비활성 / 버튼 비활성, 거부 뒤 요청 수 0,0,0, 201자 입력 길이 201, 정상 요청 뒤 1 |
| 6 만료 시각 표시 | 보낸 요청에 한도윤, 메시지, 대기 중, 만료 시각(요청+7×24시간)이 보인다 | ✅ PASS | 만료-요청 = 168시간. DST를 걸친 표시(시나리오 03-10→03-17)는 실행일 기준이라 재현하지 않음 |
| 6a 중복과 역방향 | 같은 방향 재요청은 거부, 도윤→지수 요청은 별개라 가능 | ✅ PASS | 재요청 409 SHARE_REQUEST_ALREADY_PENDING, 역방향 201 |

<details open><summary>스크린샷</summary>

**1 부분 식별자** — `SC-60_not_found_partial.png`

<img src="screenshots/SC-60_not_found_partial.png" alt="SC-60_not_found_partial.png" width="360">

**2 이메일** — `SC-60_not_found_email.png`

<img src="screenshots/SC-60_not_found_email.png" alt="SC-60_not_found_email.png" width="360">

**3 자기 자신** — `SC-60_self.png`

<img src="screenshots/SC-60_self.png" alt="SC-60_self.png" width="360">

**4 정확한 식별자** — `SC-60_found.png`

<img src="screenshots/SC-60_found.png" alt="SC-60_found.png" width="360">

**5 메시지 경계** — `SC-60_message_bounds.png`

<img src="screenshots/SC-60_message_bounds.png" alt="SC-60_message_bounds.png" width="360">

**6 만료 시각 표시** — `SC-60_sent.png`

<img src="screenshots/SC-60_sent.png" alt="SC-60_sent.png" width="360">

</details>

### SC-61

**요청 취소, 거절과 다시 요청** · 묶음 `sharing`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 요청 취소 | 대기 중 요청을 취소하면 취소됨이 되고 도윤의 받은 요청에서 빠진다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 + 공유 요청 한도윤 취소됨 "디자인 마감 일정을 맞추려고 합니다" 요청 시각 2026-12-07 22:08 |
| 2~3 재요청과 거절 | 다시 요청하고 도윤이 거절하면 지수의 보낸 요청에 '거절됨'이 보인다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 + 공유 요청 한도윤 거절됨 "프로젝트 일정 공유 부탁드립니다" 요청 시각 2026-12-07 22:08 한도윤 취소됨 "디자인 마감 일정을 맞추려고 합니다" 요청 시각 2026-12-07 22:08 |
| 4 재요청과 승인 | 다시 요청하고 도윤이 '디자인'을 골라 승인하면 새 ACTIVE 관계가 생긴다 | ✅ PASS | approval HTTP 200 |
| 4a 승인된 요청 취소 | 승인된 요청은 대기 중이 아니라 취소가 거부된다 | ✅ PASS | 409 SHARE_REQUEST_NOT_PENDING |

<details open><summary>스크린샷</summary>

**1 요청 취소** — `SC-61_canceled.png`

<img src="screenshots/SC-61_canceled.png" alt="SC-61_canceled.png" width="360">

**2~3 재요청과 거절** — `SC-61_received.png`

<img src="screenshots/SC-61_received.png" alt="SC-61_received.png" width="360">

**2~3 재요청과 거절** — `SC-61_rejected.png`

<img src="screenshots/SC-61_rejected.png" alt="SC-61_rejected.png" width="360">

</details>

### SC-62

**요청 만료와 동시 처리** · 묶음 `sharing`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1~2 7일 뒤 만료 | 요청 후 7×24시간이 지나면 받은 요청에서 빠지고 보낸 요청에 만료됨 | ⏭ SKIP | 서버 시계를 7일 앞당길 수 없어 실행하지 않음(만료 판정과 주기 작업은 백엔드 통합 시험으로 검증됨) |
| 3a 취소와 승인 동시 도착 | 먼저 처리된 하나만 성공하고 나머지는 이미 처리된 요청이라고 안내한다 | ✅ PASS | 취소 200 , 승인 409 SHARE_REQUEST_NOT_PENDING |
| 3b 승인 직전 카테고리 삭제 | 고른 카테고리가 승인 직전에 삭제되었으면 승인을 거부한다 | ✅ PASS | 409 SHARE_CATEGORY_UNAVAILABLE |

### SC-63

**공유 관계 화면, 철회 기록과 공유 해제** · 묶음 `sharing`

| 단계 | 기대 결과 | 판정 | 비고 |
|---|---|---|---|
| 1 요청자 화면 | 공유받는 '한도윤'(디자인)과 철회 기록 '김민호'(공유자 취소), '박수진'(범위 소멸)이 보인다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 공유받는 중 (1) 한도윤 범위: 디자인 공유 해제 내가 공유 중 (0) 공유 중인 관계가 없습니다. 철회된 관계 기록 (2) 박수진 철회됨 \| 종료 사유: 범위 소멸 철회 시각 2026-12-07 22:08 김민호 철회됨 \| 종료 사유: 공유자 취소 철회 시각 2026-12-07 22:08 |
| 2 공유자 화면 | 도윤에게 공유 중인 관계 '이지수'(디자인)가 보인다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 공유받는 중 (0) 공유받는 관계가 없습니다. 내가 공유 중 (1) 이지수 (jisu60_m52) 범위: 디자인 범위를 바꾸려면 상대의 새 요청을 승인하세요. 공유 취소 철회된 관계 기록 (0) 철회된 관계가 없습니다. |
| 3b 해제 확인 단계 취소 | 확인 단계에서 취소하면 공유는 그대로다 | ✅ PASS | 공유받는 중: ["한도윤"] |
| 3 공유 해제 | 확인 후 해제하면 철회됨(요청자 해제)이 되고 공유자 필터의 '한도윤'이 사라진다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 공유받는 중 (0) 공유받는 관계가 없습니다. 내가 공유 중 (0) 공유 중인 관계가 없습니다. 철회된 관계 기록 (3) 한도윤 철회됨 \| 종료 사유: 요청자 해제 철회 시각 2026-12-07 22:08 박수진 철회됨 \| 종료 사유: 범위 소멸 철회 시각 2026-12-07 22:08 김민호 철회 |
| 4 공유자 재조회 | 도윤의 공유 중 목록에서 지수가 빠지고 철회 기록은 보이지 않는다 | ✅ PASS | 공유 받은 받은 요청 보낸 요청 보낸 요청 관계 공유 관계 공유 관계가 없습니다. 공유 요청 보내기 공유받는 중 (0) 공유받는 관계가 없습니다. 내가 공유 중 (0) 공유 중인 관계가 없습니다. 철회된 관계 기록 (0) 철회된 관계가 없습니다. |

<details open><summary>스크린샷</summary>

**1 요청자 화면** — `SC-63_requester_view.png`

<img src="screenshots/SC-63_requester_view.png" alt="SC-63_requester_view.png" width="360">

**2 공유자 화면** — `SC-63_sharer_view.png`

<img src="screenshots/SC-63_sharer_view.png" alt="SC-63_sharer_view.png" width="360">

**3b 해제 확인 단계 취소** — `SC-63_release_confirm.png`

<img src="screenshots/SC-63_release_confirm.png" alt="SC-63_release_confirm.png" width="360">

**3 공유 해제** — `SC-63_released.png`

<img src="screenshots/SC-63_released.png" alt="SC-63_released.png" width="360">

**4 공유자 재조회** — `SC-63_sharer_after.png`

<img src="screenshots/SC-63_sharer_after.png" alt="SC-63_sharer_after.png" width="360">

</details>

## 4. 실행하지 않은 범위와 한계

- 시간 경과가 조건인 단계(인증 링크 24시간 만료, 인증 대기 가입 7일 삭제, 공유 요청 7일 만료)는 서버 시계를 바꿀 수 없어 SKIP 처리했다. 24시간 만료 화면은 쓸 수 없는 토큰으로 같은 안내가 나오는지만 확인했다. 해당 규칙의 판정과 주기 작업은 백엔드 통합 시험이 검증한다.
- 시나리오의 날짜(2027년)는 실행일(2026-12-07)보다 미래라 대부분 '시작 전'으로 판정된다. 진행 상태가 핵심인 SC-41은 실행일 기준 상대 날짜로 데이터를 준비했다.
- 시험 계정은 매 실행마다 고유 접미사(예 minho_d03)로 API·화면에서 새로 만들었고, 메일은 Mailpit으로 받았다(실행 동안 deploy/.env의 Gmail 설정을 잠시 껐다). 2026-12-08 컨테이너를 쓰지 않는 구성(deploy/local/dev.ps1)으로 바꾼 뒤 전체 묶음을 다시 실행했다.
- 화면 조작 전 React 하이드레이션 완료를 기다린다(실사용자 조건). 하이드레이션 전 조작은 결함 1 회귀 확인 단계(SC-01 3x)에서만 일부러 수행했다.
- 공유 관계·카테고리 등 시나리오의 사전 조건은 API로 준비하고, 시나리오의 주 흐름은 화면 조작으로 수행했다. 동시 처리(SC-62 3a)와 직접 요청 거부(SC-35 5a, SC-51 3a)는 API로 확인했다.
- 끌기 시험(SC-33)은 실제 사용처럼 일정 칩의 가운데를 잡는다. 잡는 위치(위쪽·가운데·아래쪽)에 따른 차이는 SC-33 4b(결함 2 회귀 확인)에서 따로 본다.
- Chromium만 사용했다. Safari·Firefox, 실제 터치 기기는 시험하지 않았다(모바일은 Chromium 터치 에뮬레이션).

