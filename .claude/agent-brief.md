# TCalendar 구현 에이전트 공통 지침 (develop-task)

이 파일은 오케스트레이터가 서브에이전트에게 주는 공통 지침이다. Task별 지시는 프롬프트에 있다.

## 공통
- 먼저 `AGENTS.md`, `docs/9-plan.md`의 해당 Task 절 전문, Task "근거" 칸의 ID가 가리키는 문서 절을 직접 읽는다. 문서가 원본이다. 문서에 없는 동작을 만들지 않는다. 문서끼리 모순이거나 모호하면 멈추지 말고 가장 보수적인 해석을 택해 구현한 뒤 보고에 "문서 확인 필요"로 적는다.
- 원칙: `docs/8-project-principle.md`(PR, DEP, CODE, TEST, OPS)를 따른다. 디렉터리는 7.2절(백엔드)·7.3절(프론트엔드).
- 다른 에이전트가 동시에 다른 파일을 작업 중이다. 프롬프트가 허락한 파일만 만들거나 고친다. 구현 에이전트는 시험 파일을 만들지 않고, 시험 에이전트는 구현 파일을 고치지 않는다(구현 문제는 보고만).
- 커밋하지 않는다. `docs/9-plan.md` 체크박스를 건드리지 않는다. `go mod tidy`를 하지 않는다(필요한 의존은 `go get pkg@ver`만, 정리는 오케스트레이터가 한다).
- 파일은 Write/Edit 도구로 쓰고 LF를 유지한다(Python으로 쓰면 CRLF가 생긴다).
- 보고는 간결하게: 바꾼 파일, 공개 API(계약과 다른 점), 실행한 확인과 결과, 문서와 다르거나 문서에 없어 정한 것.

## 백엔드 (Go)
- bash에서 `export PATH="/c/Program Files/Go/bin:/c/Users/stepa/go/bin:$PATH"`. 모듈 `tcalendar/backend`(backend/), Go 1.27.4.
- uuid는 Go 1.27 표준 패키지 `"uuid"`(github.com/google/uuid 아님, `uuid.Nil()`은 함수).
- 시계는 주입(`internal/platform/clock`), `time.Now`·`time.Since`·`time.Until` 금지. 난수·입출력도 주입(PR-07). 환경 변수는 `platform/config`만.
- 로그는 `log/slog`만, 메시지는 상수, 키는 snake_case 허용 목록(OPS-06: request_id, route, method, status, latency_ms, member_id, error_code, job_kind, job_id, attempt 등). 로그인 식별자·이메일·비밀번호·토큰·링크 값·본문·원 오류 문자열을 남기지 않는다.
- 오류: 도메인 오류는 `Code()`(API 설계 7장 코드)·`Kind()`(validation 422, malformed 400, unauthenticated 401, forbidden 403, not_found 404, conflict 409, rule 422, rate_limited 429)·필드 오류는 `Field()`·`Params()`. 여러 필드 오류는 `errors.Join`. `%w`로 감싼다.
- 트랜잭션: 유스케이스 메서드 1개 = `db.TxManager.InTx` 1개(DEP-05). 저장소는 `tx.DB(ctx)`로 DBTX를 얻어 `sqlc.New(dbtx)`. 제약 위반은 InTx가 ErrorMapper로 도메인 오류로 바꾼다(각 컨텍스트 adapter/postgres의 `ConstraintErrors()`를 `cmd/tcalendar/wire.go`의 `newErrorMapper`에 등록).
- HTTP: `internal/platform/httpx`(Server.Public/Protected 그룹, `WriteError`, `BindJSON`, `MemberID`, `RateLimitByIP`, `RateLimitByMember`, `RateLimitedError`). 인증: `internal/platform/auth`(Tokens, NewAuthenticator, RefreshCookie, Hasher, NewSecret/HashSecret/EqualHash). 작업 큐: `platform/jobs`(Client.EnqueueTx, MailArgs), 이벤트: `platform/events`, 메일: `platform/mail`.
- 공개 식별자에는 한글 문서 주석(revive exported, domain·app·api 패키지).
- 확인: `gofmt -l`, `go vet ./...`(통합 태그 포함 `-tags integration`), `golangci-lint run --allow-parallel-runners ./...`(필요하면 `--build-tags integration`), `go build ./...`.
- 통합 시험: 빌드 태그 `integration`, `TC_TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable`, `internal/testkit`(TempDatabase, Migrator, Pool). 메일 통합: `TC_TEST_SMTP_ADDR=127.0.0.1:1025`, `TC_TEST_MAILPIT_URL=http://127.0.0.1:8025`.
- 시험: 표 기반, 이름은 근거 ID로 시작(`TestX_AC12_...`, `TestX_BR14_...`). 시간 관련은 `TZ=UTC`와 `TZ=America/New_York` 두 번. 새·변경 코드 문장 커버리지 90% 이상(시간대·DST 계산 95%), 생성 코드 제외.

## 프론트엔드 (Next.js)
- `frontend/`, Node 24, npm, Next 16.3.8(정적 내보내기), React 19.3.1, TS 6.0.3, Tailwind 4.3, TanStack Query 5, React Hook Form 7, Zod 4, date-fns 4·@date-fns/tz. 버전은 범위 없이 정확히. `.npmrc`에 legacy-peer-deps=true.
- 경계: ESLint(`npm run lint`)가 DEP-07~DEP-11을 강제한다. 라우트 파일은 배치만, 기능 간 의존은 3.2절 표만 공개 진입점으로, 서버 호출은 `shared/api`만, 색 값은 `shared/ui/tokens`만, 로그는 `shared/lib` 로거만(운영 빌드 무출력), `console.*` 직접 금지.
- 스타일: `docs/10-style-guide.md`(의미 토큰만), 와이어프레임 `docs/4-wireframe.md`(SCR 배치, 상태, 6.7절 고정 문구, 반응형 4장), 색 외 구분.
- 확인: `npm run lint`, `npm run typecheck`, `npm run format:check`, `npm run build`, 시험은 Vitest+Testing Library(`npx vitest run`).

## 시간대 두 번 실행(중요)
- Windows의 Go는 `TZ` 환경 변수를 무시한다(time.Local은 항상 시스템 시간대 KST). 호스트에서 `TZ=America/New_York go test`는 의미가 없다.
- 기본 실행은 호스트에서 한다(로컬 KST, UTC 아님). America/New_York 실행은 WSL `Ubuntu-24.04`에서 한다(컨테이너는 쓰지 않는다, Q-308). WSL은 미러 네트워크 모드라 호스트의 PostgreSQL·Mailpit에 `127.0.0.1`로 닿는다.
  - 처음 한 번 WSL에 Go 1.27.4를 설치한다: `wsl -d Ubuntu-24.04 -- bash -lc 'curl -fsSL https://go.dev/dl/go1.27.4.linux-amd64.tar.gz | sudo tar -C /usr/local -xz'`
  - 실행: `wsl -d Ubuntu-24.04 --cd /mnt/d/dev/workspace/ai/tcalendar/backend -- env PATH=/usr/local/go/bin:/usr/bin:/bin TZ=America/New_York CGO_ENABLED=0 GOWORK=off TC_TEST_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:5432/postgres?sslmode=disable' go test -tags integration -count=1 -p 1 -timeout 1800s <패키지>`
- Mailpit이 필요하면 `TC_TEST_SMTP_ADDR=127.0.0.1:1025 TC_TEST_MAILPIT_URL=http://127.0.0.1:8025`를 `env` 뒤에 더한다(먼저 `pwsh deploy/local/dev.ps1 up`으로 Mailpit을 띄운다).
- 시험 코드는 time.Local에 기대지 말고 시간대를 이름으로 명시한다.
- sqlc는 `cd backend && GOWORK=off go tool sqlc generate`로 실행한다.
