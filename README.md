# TCalendar

인증된 사용자가 카테고리별로 개인 일정을 관리하고, 공유 요청과 승인을 거쳐 다른 사용자와 일정을 공유하는 일정관리 애플리케이션이다.

- 백엔드: Go + Gin (`backend/`)
- 프론트엔드: Next.js + TypeScript, 정적 내보내기 (`frontend/`)
- 데이터베이스: PostgreSQL 18
- API 명세: `contract/openapi/openapi.yaml`

설계 문서는 `docs/`에 있다. 문서 목록과 작업 규칙은 [AGENTS.md](AGENTS.md)를 본다.

## 개발 모드 실행

컨테이너(Docker)는 쓰지 않는다. 필요한 프로그램을 개발 기기에 직접 설치하고 실행 스크립트 `deploy/local/dev.ps1` 하나로 띄운다(아키텍처 Q-308).

### 준비물

| 도구 | 버전 | 용도 | 설치 예(Windows, winget) |
|---|---|---|---|
| PostgreSQL | 18.x | 데이터베이스(서비스로 실행) | `winget install PostgreSQL.PostgreSQL.18` |
| Go | 1.27 (toolchain go1.27.4) | 백엔드 빌드·실행·시험 | `winget install GoLang.Go` |
| Node.js | 24.x | Next.js 개발 서버, 린트·시험 | `winget install OpenJS.NodeJS.LTS` |
| Caddy | 2.11.x | 같은 출처 HTTPS 프록시 | `winget install CaddyServer.Caddy` |
| Mailpit | 1.x | 개발용 메일 수신기 | `winget install axllent.mailpit` |
| PowerShell | 7.x | 실행 스크립트 | `winget install Microsoft.PowerShell` |

- macOS·Linux에서는 같은 프로그램을 Homebrew나 배포판 패키지로 설치하고 `pwsh`로 같은 스크립트를 실행한다.
- `psql`, `go`, `npm`, `caddy`, `mailpit`이 `PATH`에 있어야 한다(winget은 설치 후 새 터미널부터 `PATH`에 잡힌다). PostgreSQL의 `bin` 폴더는 직접 `PATH`에 넣어야 할 수 있다.
- PostgreSQL은 `localhost:5432`, 사용자·비밀번호 `postgres`를 기본으로 본다. 다르면 `deploy/.env`의 `TC_DEV_DB_*`를 고친다.

### 1. 환경 파일 만들기 (처음 한 번)

```bash
cp deploy/.env.example deploy/.env
```

`deploy/.env`의 `TC_DEV_JWT_SECRET`에 32바이트 이상의 임의 값을 넣는다. 이 값이 없으면 백엔드가 시작되지 않는다.

```bash
openssl rand -base64 48
```

`deploy/.env`는 로컬 전용 파일이라 커밋하지 않는다(`.gitignore`에 들어 있다).

### 2. 전체 실행

```powershell
pwsh deploy/local/dev.ps1 up
```

`up`은 다음을 차례로 한다.

| 순서 | 대상 | 동작 |
|---|---|---|
| 1 | PostgreSQL | `deploy/.env`의 접속 정보로 연결하고 DB(`tcalendar`)가 없으면 만든다 |
| 2 | Mailpit | 실제 SMTP를 지정하지 않았으면 SMTP `127.0.0.1:1025`, 웹 화면 `127.0.0.1:8025`로 띄운다 |
| 3 | Go 백엔드 | `deploy/local/.run/tcalendar.exe`로 빌드하고 `migrate`(goose, River) 뒤 `serve`를 `127.0.0.1:8080`에 띄운다. 소스 감시 프로세스(`watch`)도 함께 띄운다(아래 "코드 변경 반영") |
| 4 | Next.js 개발 서버 | `node_modules`가 없으면 `npm ci` 후 `127.0.0.1:3000`에 띄운다(핫 리로드) |
| 5 | Caddy | `deploy/caddy/Caddyfile.local`로 `https://localhost:9443`을 연다. `/api`는 Go로, 나머지는 개발 서버로 보낸다 |

프로세스 번호와 로그는 `deploy/local/.run/`에 남는다(커밋하지 않음).

### 3. 접속 주소

| 주소 | 내용 |
|---|---|
| https://localhost:9443 | 애플리케이션(화면과 `/api`가 같은 출처) |
| http://127.0.0.1:8025 | Mailpit 웹 화면(가입 인증, 비밀번호 재설정 메일 확인) |
| `localhost:5432` | PostgreSQL (기본 사용자·비밀번호 `postgres`, DB `tcalendar`) |
| `127.0.0.1:1025` | Mailpit SMTP |

- 포트는 `deploy/.env`의 `TC_DEV_HTTPS_PORT`, `TC_DEV_API_PORT`, `TC_DEV_WEB_PORT`, `TC_DEV_DB_PORT`, `TC_DEV_SMTP_PORT`, `TC_DEV_MAILPIT_UI_PORT`로 바꿀 수 있다.
- Caddy는 자체 내부 인증서(`tls internal`)를 쓰고 시스템 신뢰 저장소에 설치하지 않는다. 처음 접속할 때 브라우저가 경고를 보이면 예외로 허용하거나, 한 번 `caddy trust`를 실행해 로컬 루트 인증서를 신뢰하게 한다.
- 가입하면 인증 메일이 Mailpit으로 온다. 메일 안의 링크를 열어 인증을 마친 뒤 로그인한다.

### 4. 자주 쓰는 명령

```powershell
pwsh deploy/local/dev.ps1 status        # 각 프로세스 상태
pwsh deploy/local/dev.ps1 logs watch -Follow   # 백엔드 자동 재빌드·재시작 기록 보기
pwsh deploy/local/dev.ps1 logs api      # 로그 보기(api | watch | web | caddy | mailpit), -Follow로 계속 보기
pwsh deploy/local/dev.ps1 restart-api   # 백엔드 코드·마이그레이션을 바꾼 뒤 다시 빌드·적용·시작
pwsh deploy/local/dev.ps1 restart-web   # 새 파일·라우트가 반영되지 않을 때 개발 서버 재시작
pwsh deploy/local/dev.ps1 migrate       # 마이그레이션만 적용
pwsh deploy/local/dev.ps1 down          # 모두 중지(DB 데이터는 PostgreSQL에 남는다)
```

#### 구성 요소를 하나씩 포그라운드로 실행 (`run`)

`up`은 프로세스를 셸에서 떼어 띄우므로 세션을 닫아도 계속 돈다. 터미널 탭, IDE 작업, Claude Code 백그라운드 작업처럼 실행 도구가 프로세스를 직접 관리하게 하려면 구성 요소마다 `run`으로 띄운다. 출력은 그 콘솔로 나오고, 셸을 끝내면 함께 끝난다.

```powershell
pwsh deploy/local/dev.ps1 run api      # DB 준비·빌드·마이그레이션 후 serve, 소스 감시 포함(-NoWatch로 끔)
pwsh deploy/local/dev.ps1 run web      # Next.js 개발 서버
pwsh deploy/local/dev.ps1 run caddy    # https://localhost:9443
pwsh deploy/local/dev.ps1 run mailpit  # 실제 SMTP를 지정하지 않았을 때만
```

`status`와 `down`은 두 방식 모두에 쓴다.

#### 코드 변경 반영

- **백엔드**는 저장하면 자동으로 반영된다. `up`이 띄운 감시 프로세스(`watch`)가 `backend/` 아래 `.go`, `.sql`(마이그레이션·쿼리), `go.mod`, `go.sum`의 변경을 1초 간격으로 확인한다. 바뀌면 새 바이너리를 빌드하고, 성공하면 서버를 멈춘 뒤 마이그레이션을 적용하고 새 바이너리로 다시 띄운다(보통 10초 안팎, 그동안 API는 잠시 응답하지 않는다).
- 빌드가 실패하면 지금 서버를 그대로 둔다. 컴파일 오류는 `deploy/local/.run/watch.log.err`에 남고, 소스를 고쳐 저장하면 다시 빌드한다.
- 감시를 원하지 않으면 `up -NoWatch`로 띄우고 바꾼 뒤 `restart-api`를 실행한다. `deploy/.env`를 바꿨을 때도 `restart-api`가 필요하다(감시 대상이 아니다).
- **프론트엔드**는 저장하면 바로 반영된다. `package.json`의 의존성을 바꿨다면 `frontend/`에서 `npm ci` 후 `restart-web`을 한다.
- DB를 처음부터 다시 만들려면 `down` 후 `psql -U postgres -c "DROP DATABASE tcalendar"`를 하고 다시 `up`한다.

### 메일을 실제 주소로 보내기 (Gmail SMTP)

기본 설정에서는 모든 메일이 Mailpit(http://127.0.0.1:8025)으로만 간다. 실제 받은편지함으로 보내려면 `deploy/.env`에 SMTP 값을 넣는다. 아래는 Gmail 예시다.

1. Google 계정에서 2단계 인증을 켜고 **앱 비밀번호**(16자리)를 만든다(Google 계정 → 보안 → 앱 비밀번호).
2. `deploy/.env` 끝의 주석 처리된 `TC_DEV_MAIL_*` 줄의 주석을 풀고 값을 채운다.

   ```
   TC_DEV_MAIL_HOST=smtp.gmail.com
   TC_DEV_MAIL_PORT=587
   TC_DEV_MAIL_TLS=starttls
   TC_DEV_MAIL_USERNAME=<Gmail 주소>
   TC_DEV_MAIL_PASSWORD=<앱 비밀번호 16자리, 공백 없이>
   TC_DEV_SMTP_FROM=TCalendar <Gmail 주소>
   ```

3. 백엔드를 다시 시작한다: `pwsh deploy/local/dev.ps1 restart-api`(Mailpit 대신 지정한 SMTP를 쓴다)

- 보내는 사람은 로그인한 Gmail 주소여야 한다. Gmail은 하루 발송량이 제한되므로 개인 시험용으로만 쓴다.
- 메일 속 링크는 `TC_PUBLIC_ORIGIN`(기본 `https://localhost:9443`)을 가리키므로 이 컴퓨터에서 열어야 한다.
- 다시 Mailpit으로 돌리려면 `TC_DEV_MAIL_*` 줄을 주석 처리하고 3번을 다시 한다.
- `deploy/.env`는 커밋하지 않는다. 앱 비밀번호가 들어 있다.

### 5. API를 직접 호출할 때

같은 출처와 CSRF를 검사하므로 변경 요청(POST, PUT, PATCH, DELETE)에는 다음 헤더가 필요하다.

```
Origin: https://localhost:9443
X-TCalendar-CSRF: 1
```

예: 로그인 (`-k`는 내부 인증서 허용)

```bash
curl -k https://localhost:9443/api/v1/auth/sessions \
  -H 'Content-Type: application/json' \
  -H 'Origin: https://localhost:9443' -H 'X-TCalendar-CSRF: 1' \
  -d '{"loginId":"<로그인 ID>","password":"<비밀번호>"}'
```

엔드포인트와 요청 형식은 `contract/openapi/openapi.yaml`과 `docs/7-api-design.md`를 본다.

### 6. 백엔드를 직접 실행 (디버거를 붙일 때)

`dev.ps1`이 띄운 백엔드 대신 IDE나 `go run`으로 띄울 수 있다. Caddy는 `127.0.0.1:8080`으로 보내므로 같은 포트에 띄우면 화면(https://localhost:9443)도 그 서버를 쓴다.

```bash
pwsh deploy/local/dev.ps1 up            # 전체를 띄운 뒤
# dev.ps1이 띄운 백엔드만 끈다: deploy/local/.run/api.pid의 프로세스를 끝낸다
cd backend
export TC_ENV=development
export TC_HTTP_ADDR=127.0.0.1:8080
export TC_DATABASE_URL='postgres://postgres:postgres@localhost:5432/tcalendar?sslmode=disable&timezone=UTC'
export TC_PUBLIC_ORIGIN=https://localhost:9443
export TC_TRUSTED_PROXIES=127.0.0.1,::1
export TC_JWT_KEY_ID=dev-1
export TC_JWT_SECRET='<deploy/.env의 TC_DEV_JWT_SECRET 값>'
export TC_SMTP_HOST=127.0.0.1 TC_SMTP_PORT=1025 TC_SMTP_TLS=none
export TC_SMTP_FROM='TCalendar <no-reply@tcalendar.localhost>'

go run ./cmd/tcalendar migrate
go run ./cmd/tcalendar serve
```

PowerShell에서는 `export` 대신 `$env:TC_ENV = 'development'`처럼 쓴다. 끝나면 `pwsh deploy/local/dev.ps1 restart-api`로 스크립트의 백엔드로 되돌린다.

### 7. 프론트엔드만 띄울 때 주의

`frontend/`에서 `npm run dev`로 http://localhost:3000 에 바로 접속하면 API가 동작하지 않는다. 화면은 같은 출처의 `/api/v1/...`를 부르는데, 정적 내보내기 원칙(ADR-02, OPS-02) 때문에 Next.js에 프록시(`rewrites`)를 두지 않기 때문이다. 화면 개발은 Caddy를 거치는 https://localhost:9443 으로 한다.

호스트의 Node.js는 다음 작업에 쓴다.

```bash
cd frontend
npm ci
npm run lint && npm run typecheck && npm run format:check
npm test                 # Vitest
npm run gen:api          # OpenAPI 명세로 API 타입 다시 생성
npm run build            # 정적 내보내기 빌드
```

## 시험 실행

### 백엔드

```bash
cd backend
go vet ./...
golangci-lint run
go test ./...                                    # 단위 시험
TC_TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
  go test -tags integration -p 1 ./...           # 통합 시험(실제 PostgreSQL 필요)
```

- 통합 시험은 `TC_TEST_DATABASE_URL`이 가리키는 서버에 시험용 DB를 만들어 쓴다. 개발용으로 설치한 PostgreSQL 18(5432)을 그대로 써도 된다.
- 메일 시험은 `TC_TEST_SMTP_ADDR=localhost:1025`, `TC_TEST_MAILPIT_URL=http://localhost:8025`를 함께 주면 Mailpit으로 실제 발송을 확인한다.
- 시간대 계산은 `TZ=UTC`와 `TZ=America/New_York`에서 모두 통과해야 한다. Windows의 Go는 `TZ`를 무시하므로 `America/New_York` 실행은 WSL(예: Ubuntu 24.04에 Go 설치)에서 `TZ=America/New_York go test ./...`로 한다.

### 프론트엔드

```bash
cd frontend
npm test
npm run test:coverage
```

## 운영 배포

운영은 Linux 서버(systemd)에 컨테이너 없이 올린다(아키텍처 Q-307). 자세한 절차는 [deploy/README.md](deploy/README.md)를, 공인 무료 인증서(Let's Encrypt) 적용은 [deploy/tls-certificate.md](deploy/tls-certificate.md)를 본다.

```bash
deploy/build-release.sh                      # dist/tcalendar-<버전>-linux-amd64.tar.gz 생성
# 서버에서 묶음을 푼 디렉터리에서
sudo ./deploy/linux/install.sh               # 최초 한 번: 사용자·디렉터리·systemd 유닛·Caddy 설정 설치
sudo ./deploy/linux/deploy.sh ../tcalendar-<버전>-linux-amd64.tar.gz   # 배포마다
sudo /srv/tcalendar/current/deploy/linux/deploy.sh --rollback   # 직전 릴리스로 되돌림
```
