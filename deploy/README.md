# TCalendar 운영 배포 안내

운영·스테이징은 Linux 서버에 컨테이너 없이 올린다(아키텍처 4.3절, Q-307). 로컬 개발은 저장소 루트의 [README.md](../README.md)와 `deploy/local/dev.ps1`을 본다.

## 구성

| 대상 | 실행 방식 | 위치 |
|---|---|---|
| Go 애플리케이션 2개 | systemd 템플릿 유닛 `tcalendar@8081`, `tcalendar@8082`(루프백에만 연다) | `/srv/tcalendar/current/bin/tcalendar serve` |
| 마이그레이션 | systemd 1회 실행 유닛 `tcalendar-migrate` | `/srv/tcalendar/current/bin/tcalendar migrate` |
| Caddy 2.11 | 배포판 패키지의 `caddy.service` | `/etc/caddy/Caddyfile`, `/etc/caddy/snippets/` |
| 정적 자산 | Caddy가 직접 내보낸다 | `/srv/tcalendar/web` → 릴리스의 `web/` |
| PostgreSQL 18 | 관리형이든 별도 설치든 `TC_DATABASE_URL`로 가리킨다 | - |

| 경로 | 내용 |
|---|---|
| `/srv/tcalendar/releases/<버전>/` | 릴리스 묶음을 푼 디렉터리(`bin/tcalendar`, `web/`, `deploy/`). 최근 5개를 남긴다 |
| `/srv/tcalendar/current` | Go 애플리케이션이 쓰는 릴리스(심볼릭 링크) |
| `/srv/tcalendar/web` | Caddy가 내보내는 정적 자산(심볼릭 링크) |
| `/etc/tcalendar/tcalendar.env` | Go 애플리케이션 환경 변수(비밀 포함, `root:tcalendar 0640`). 예시: `linux/tcalendar.env.example` |
| `/etc/caddy/tcalendar.env` | Caddy가 쓰는 값(`TC_SITE_ADDRESS`, `TC_CSP_SCRIPT_HASHES`). 예시: `linux/caddy.env.example` |
| `/etc/caddy/tcalendar.d/*.caddy` | 서버별 Caddy 전역 옵션(ACME 이메일, 시험용 CA, DNS 인증). 배포가 덮어쓰지 않는다([tls-certificate.md](tls-certificate.md)) |
| `/var/log/tcalendar/` | 애플리케이션 로그 파일(일 단위, `TC_LOG_RETENTION_DAYS` 동안 보존) |
| `/var/log/caddy/tcalendar-access.log` | Caddy 접근 로그 |

## 1. 릴리스 묶음 만들기

Go, Node.js 24, `tar`가 있는 Linux·macOS 또는 Git Bash에서 저장소 루트에서 실행한다.

```bash
deploy/build-release.sh            # 버전을 비우면 git describe 값
```

`dist/tcalendar-<버전>-linux-amd64.tar.gz`가 생긴다. 안에는 Go 바이너리(linux/amd64, 정적 링크), `next build` 정적 내보내기(`web/`), `deploy/caddy`, `deploy/linux`, 이 문서가 들어 있다. 스테이징과 운영에는 같은 묶음을 쓴다(OPS-02, OPS-09).

## 2. 서버 최초 준비 (한 번)

1. Caddy 2.11을 배포판 패키지로 설치한다(https://caddyserver.com/docs/install). `caddy.service`가 함께 설치된다.
2. PostgreSQL 18 DB와 애플리케이션 계정을 준비한다(관리형 또는 같은 서버 설치). 서버 시간대와 상관없이 접속 주소에 `timezone=UTC`를 붙인다.
3. 묶음을 서버로 옮겨 풀고 설치 스크립트를 실행한다.

   ```bash
   tar -xzf tcalendar-<버전>-linux-amd64.tar.gz
   cd tcalendar-<버전>-linux-amd64
   sudo ./deploy/linux/install.sh
   ```

   `tcalendar` 시스템 계정, 디렉터리, systemd 유닛, Caddy 설정과 drop-in(`/etc/systemd/system/caddy.service.d/tcalendar.conf`)을 설치하고 서비스를 부팅 시 시작하도록 켠다. 다시 실행해도 되며 있는 환경 파일은 덮어쓰지 않는다.
4. 환경 파일을 채운다.
   - `/etc/tcalendar/tcalendar.env`: `TC_DATABASE_URL`, `TC_PUBLIC_ORIGIN`, `TC_JWT_KEY_ID`·`TC_JWT_SECRET`(32바이트 이상, 예: `openssl rand -base64 48`), SMTP 값. `TC_HTTP_ADDR`는 넣지 않는다(유닛 이름의 포트를 쓴다).
   - `/etc/caddy/tcalendar.env`: `TC_SITE_ADDRESS`(서비스 도메인). Caddy가 공인 인증서를 자동으로 받으므로 80·443 포트를 연다. DNS·방화벽 준비, ACME 이메일, 시험용 CA, 발급 확인은 [tls-certificate.md](tls-certificate.md)를 본다.

## 3. 배포

```bash
sudo ./deploy/linux/deploy.sh tcalendar-<버전>-linux-amd64.tar.gz
```

처음에는 묶음을 푼 디렉터리에서, 그 뒤로는 `/srv/tcalendar/current/deploy/linux/deploy.sh`로 실행해도 된다. 순서는 OPS-09를 따른다.

1. 묶음을 `/srv/tcalendar/releases/<버전>/`에 풀고 `current` 링크를 새 릴리스로 바꾼다.
2. `tcalendar-migrate`로 마이그레이션을 적용한다. 실패하면 `current`를 되돌리고 멈춘다(Go 인스턴스는 그대로다).
3. Go 인스턴스를 하나씩 재시작한다(8081 → 8082). 각 인스턴스가 응답해야 다음으로 넘어간다. 응답이 없으면 직전 릴리스로 되돌린다.
4. Caddy 설정을 설치해 `caddy validate`로 확인하고, 정적 자산 링크(`/srv/tcalendar/web`)를 바꾼 뒤 `systemctl reload caddy`로 다시 읽힌다.
5. 최근 5개를 넘는 오래된 릴리스를 지운다.

마이그레이션은 하위 호환이어야 한다(OPS-08). 이전 버전 Go가 새 스키마에서 잠시 함께 돈다.

## 4. 롤백

```bash
sudo /srv/tcalendar/current/deploy/linux/deploy.sh --rollback
```

직전 릴리스로 `current`와 정적 자산 링크를 되돌리고 Go를 재시작한다. 스키마는 되돌리지 않는다.

## 5. 상태와 로그

```bash
systemctl status 'tcalendar@*' caddy
journalctl -u 'tcalendar@8081' -u 'tcalendar@8082' -f    # 시작 실패·표준 출력
journalctl -u tcalendar-migrate                         # 마이그레이션 결과
ls /var/log/tcalendar/                                  # 애플리케이션 로그 파일
tail -f /var/log/caddy/tcalendar-access.log             # 접근 로그
```

## 6. JWT 서명 키 교체

1. `/etc/tcalendar/tcalendar.env`에서 지금 키를 `TC_JWT_PREVIOUS_KEY_ID`·`TC_JWT_PREVIOUS_SECRET`로 옮기고 새 키를 `TC_JWT_KEY_ID`·`TC_JWT_SECRET`에 넣는다.
2. `sudo systemctl restart tcalendar@8081 && sudo systemctl restart tcalendar@8082`로 하나씩 재시작한다.
3. 접근 토큰 수명이 지난 뒤 이전 키 두 줄을 지우고 다시 하나씩 재시작한다.
