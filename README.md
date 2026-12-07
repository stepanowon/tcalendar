# TCalendar

인증된 사용자가 카테고리별로 개인 일정을 관리하고, 공유 요청과 승인을 거쳐 다른 사용자와 일정을 공유하는 일정관리 애플리케이션이다.

- 백엔드: Go + Gin (`backend/`)
- 프론트엔드: Next.js + TypeScript, 정적 내보내기 (`frontend/`)
- 데이터베이스: PostgreSQL 18
- API 명세: `contract/openapi/openapi.yaml`

설계 문서는 `docs/`에 있다. 문서 목록과 작업 규칙은 [AGENTS.md](AGENTS.md)를 본다.

## 개발 모드 실행

### 준비물

| 도구 | 버전 | 용도 |
|---|---|---|
| Docker Desktop(또는 Docker Engine + Compose v2) | 최신 | 개발 환경 전체 실행(필수) |
| Go | 1.27 (toolchain go1.27.4) | 호스트에서 백엔드 직접 실행·시험(선택) |
| Node.js | 24.x | 호스트에서 린트·시험·타입 생성(선택) |

### 1. 환경 파일 만들기 (처음 한 번)

```bash
cp deploy/.env.example deploy/.env
```

`deploy/.env`의 `TC_DEV_JWT_SECRET`에 32바이트 이상의 임의 값을 넣는다. 이 값이 없으면 백엔드가 시작되지 않는다.

```bash
openssl rand -base64 48
```

`deploy/.env`는 로컬 전용 파일이라 커밋하지 않는다(`.gitignore`에 들어 있다).

### 2. 전체 실행 (권장)

```bash
cd deploy
docker compose --profile dev up -d --build
```

`dev` 프로필은 다음 컨테이너를 띄운다.

| 서비스 | 역할 | 개발 모드 동작 |
|---|---|---|
| `postgres` | PostgreSQL 18 | 데이터는 볼륨에 남는다 |
| `mailpit` | 개발용 메일 수신기 | 외부로 메일을 보내지 않는다 |
| `migrate` | 마이그레이션(goose, River) 적용 후 종료 | `app`보다 먼저 실행된다 |
| `app` | 백엔드 API 서버(`serve`) | `TC_ENV=development`이라 로그를 콘솔에 남긴다 |
| `frontend` | Next.js 개발 서버(`next dev`) | 소스를 고치면 바로 반영된다(핫 리로드) |
| `caddy` | 같은 출처 HTTPS 프록시 | `/api`는 `app`으로, 나머지는 `frontend`로 보낸다 |

### 3. 접속 주소

| 주소 | 내용 |
|---|---|
| https://localhost:9443 | 애플리케이션(화면과 `/api`가 같은 출처) |
| http://127.0.0.1:8025 | Mailpit 웹 화면(가입 인증, 비밀번호 재설정 메일 확인) |
| `127.0.0.1:5433` | PostgreSQL (사용자·비밀번호 `postgres`, DB `tcalendar`) |
| `127.0.0.1:1025` | Mailpit SMTP |

- 포트는 `deploy/.env`의 `TC_DEV_HTTPS_PORT`, `TC_DEV_DB_PORT`, `TC_DEV_SMTP_PORT`, `TC_DEV_MAILPIT_UI_PORT`로 바꿀 수 있다.
- Caddy는 자체 내부 인증서(`tls internal`)를 쓴다. 처음 접속할 때 브라우저가 경고를 보이면 예외로 허용한다.
- 가입하면 인증 메일이 Mailpit으로 온다. 메일 안의 링크를 열어 인증을 마친 뒤 로그인한다.

### 4. 자주 쓰는 명령

`deploy/` 디렉터리에서 실행한다.

```bash
docker compose --profile dev ps                       # 상태 확인
docker compose --profile dev logs -f app              # 백엔드 로그
docker compose --profile dev logs -f frontend         # 프론트엔드 개발 서버 로그
docker compose --profile dev up -d --build migrate app   # 백엔드 코드를 바꾼 뒤 다시 빌드
docker compose --profile dev restart frontend         # 새 파일·라우트가 반영되지 않을 때
docker compose --profile dev down                     # 중지(데이터 유지)
docker compose --profile dev down -v                  # 중지하고 DB·인증서 볼륨까지 삭제
```

- **백엔드**는 컨테이너 이미지로 빌드되므로 코드를 바꾸면 `up -d --build`로 다시 빌드해야 한다. 마이그레이션 파일을 바꿨다면 `migrate`도 함께 다시 실행한다.
- **프론트엔드**는 `../frontend`를 볼륨으로 연결하고 파일 감시(`WATCHPACK_POLLING`)를 켜 두어 저장하면 바로 반영된다. Windows에서 새 파일이 인식되지 않으면 `restart frontend`를 한다.
- `package.json`의 의존성을 바꿨다면 `docker compose --profile dev up -d --build frontend`로 이미지를 다시 만든다.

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

3. 백엔드를 다시 만든다: `docker compose --profile dev up -d app`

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

### 6. 백엔드를 호스트에서 직접 실행 (선택)

디버거를 붙이거나 빌드 없이 빠르게 고쳐 보려면 Compose의 `postgres`와 `mailpit`만 띄우고 백엔드를 호스트에서 실행한다.

```bash
cd deploy && docker compose --profile dev up -d postgres mailpit && cd ../backend

export TC_ENV=development
export TC_HTTP_ADDR=:8080
export TC_DATABASE_URL='postgres://postgres:postgres@localhost:5433/tcalendar?sslmode=disable'
export TC_PUBLIC_ORIGIN=https://localhost:9443
export TC_JWT_KEY_ID=dev-1
export TC_JWT_SECRET='<deploy/.env의 TC_DEV_JWT_SECRET 값>'
export TC_SMTP_HOST=localhost TC_SMTP_PORT=1025 TC_SMTP_TLS=none
export TC_SMTP_FROM='TCalendar <no-reply@tcalendar.localhost>'

go run ./cmd/tcalendar migrate
go run ./cmd/tcalendar serve
```

- 이 서버는 `http://localhost:8080`에서 API만 제공한다. 호출할 때는 5절의 헤더를 붙인다.
- Caddy는 컨테이너 `app:8080`으로만 보낸다. 따라서 https://localhost:9443 의 화면은 호스트에서 띄운 서버를 쓰지 않는다. 화면까지 함께 개발하려면 2절 방식을 쓴다.

### 7. 프론트엔드를 호스트에서 실행할 때 주의

`frontend/`에서 `npm run dev`로 http://localhost:3000 에 띄울 수는 있지만 API는 동작하지 않는다. 화면은 같은 출처의 `/api/v1/...`를 부르는데, 정적 내보내기 원칙(ADR-02, OPS-02) 때문에 Next.js에 프록시(`rewrites`)를 두지 않기 때문이다. 화면 개발은 2절의 Compose 방식(https://localhost:9443)으로 한다.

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
TC_TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5433/postgres?sslmode=disable' \
  go test -tags integration -p 1 ./...           # 통합 시험(실제 PostgreSQL 필요)
```

- 통합 시험은 `TC_TEST_DATABASE_URL`이 가리키는 서버에 시험용 DB를 만들어 쓴다. Compose의 `postgres`(5433)를 써도 된다.
- 메일 시험은 `TC_TEST_SMTP_ADDR=localhost:1025`, `TC_TEST_MAILPIT_URL=http://localhost:8025`를 함께 주면 Mailpit으로 실제 발송을 확인한다.
- 시간대 계산은 `TZ=UTC`와 `TZ=America/New_York`에서 모두 통과해야 한다.

### 프론트엔드

```bash
cd frontend
npm test
npm run test:coverage
```
