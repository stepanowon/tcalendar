# E2E 테스트 (사용자 시나리오 기반)

`docs/3-user-scenario.md`(v0.3)의 시나리오 SC-01 ~ SC-63을 실제 개발 스택(https://localhost:9443)에서 데스크톱과 모바일 화면으로 수행한 결과다.

## 결과 요약 (2026-12-08 갱신)

| 화면 | 단계 | 통과 | 실패 | 실행 안 함 | 보고서 |
|---|---:|---:|---:|---:|---|
| 데스크톱 1440×900, 마우스 | 144 | 141 | 0 | 3 | [desktop/report.md](desktop/report.md) |
| 모바일 375×812, 터치 | 144 | 142 | 0 | 2 | [mobile/report.md](mobile/report.md) |

컨테이너를 걷어 낸 뒤(2026-12-08) `deploy/local/dev.ps1`로 띄운 호스트 구성에서 두 화면의 6개 묶음을 모두 다시 실행했고 결과는 위와 같다.

E2E에서 앱 결함 2건을 찾았고(두 화면 공통) 둘 다 수정했다. 수정 뒤 해당 묶음(결함 1은 core, 결함 2는 schedule·view)을 다시 실행해 결함을 재현하던 단계가 통과하는 것을 확인했다. 두 단계는 회귀 확인 단계로 남겨 두었다.

| 등급 | 결함 | 확인 단계 |
|---|---|---|
| 높음 | 하이드레이션 전에 로그인을 누르면 폼이 GET으로 제출되어 비밀번호가 URL 쿼리(`?loginId=…&password=…`)에 평문으로 남는다 → **수정함**(모든 폼에 `method="post"`) | SC-01 3x |
| 중간 | 주뷰·일뷰에서 일정을 끌었다가 제자리에 놓아도 잡은 위치에 따라 시각이 바뀐다(위쪽 +15분, 아래쪽 −30분) → **수정함**(FullCalendar 끌기 좌표 문제를 피하려고 시간 칸을 15분으로 바꿈) | SC-33 4b |

이 밖에 낮은 등급의 확인 사항이 2건 있다. 하나는 표시 이름이 같은 공유자를 필터에서 구별할 수 없다는 것이고, 다른 하나는 375px 주뷰 제목의 날짜가 중간에서 줄바뀜된다는 것이다. 자세한 내용은 각 보고서의 2장에 있다.

실행 안 함(SKIP)은 시간 경과가 조건인 단계다. 7일 뒤 미인증 가입 삭제(SC-10 4)와 7일 뒤 요청 만료(SC-62 1~2)는 서버 시계를 바꿀 수 없어 실행하지 않았다. 터치 전용 단계인 쓸어 스크롤(SC-33 1)은 데스크톱에서만 SKIP이다.

## 구성

| 파일 | 내용 |
|---|---|
| `runner.js` | Playwright MCP `browser_run_code_unsafe`로 실행하는 시나리오 스크립트(묶음 core·member·category·schedule·view·sharing) |
| `findings.json` | 결함·확인 사항·한계(보고서 2장과 4장의 원본) |
| `make_report.py` | `<화면>/results/*.json`과 `findings.json`으로 `<화면>/report.md`를 만든다 |
| `show.py` | 묶음 결과를 터미널에 요약한다 |
| `desktop/`, `mobile/` | `report.md`(보고서), `results/*.json`(묶음별 원자료), `screenshots/*.png`(주요 화면·엣지 케이스 캡처) |

## 다시 실행하는 방법

1. 개발 스택을 띄운다(`README.md` 2절). 메일은 Mailpit으로 받아야 하므로 `deploy/.env`의 실제 SMTP(`TC_DEV_MAIL_*`) 설정을 주석 처리한 뒤 `pwsh deploy/local/dev.ps1 restart-api`(처음이면 `up`)를 실행한다. `dev.ps1 status`에 mailpit이 "실행 중"이어야 한다.
2. Playwright MCP에서 페이지를 `about:blank#<desktop|mobile>:<묶음>:<접미사>`로 연다. 접미사는 시험 계정 식별자 끝에 붙는 값이므로 실행할 때마다 새 값을 쓴다(예 `about:blank#mobile:core:21`).
3. `browser_run_code_unsafe`에 `filename: e2e/runner.js`를 넘겨 실행한다. 결과는 `e2e/<화면>/results/<묶음>.json`에, 캡처는 `e2e/<화면>/screenshots/`에 저장된다. 모든 요청이 같은 주소(127.0.0.1)에서 오므로 IP별 요청 제한(가입·로그인, 20회 후 3초에 1회 회복)에 걸리지 않도록 묶음 사이에 1분쯤 쉰다. 제한에 걸리면 가입 메일이 오지 않아 단계가 "중단"으로 끝난다.
4. `python e2e/make_report.py desktop`, `python e2e/make_report.py mobile`로 보고서를 다시 만든다.

실행할 때마다 시험 계정(`<이름>_<d|m><접미사>`, 이메일 `@example.com`)이 개발 DB에 새로 생긴다.
