# 공인 무료 TLS 인증서 적용 가이드 (Caddy)

운영·스테이징 서버의 Caddy가 무료 공인 인증서(Let's Encrypt 등)를 받아 HTTPS를 제공하도록 설정하는 방법이다. 서버 설치와 배포 절차 전체는 [README.md](README.md)를 본다.

## 1. 동작 방식

이 프로젝트의 운영 Caddyfile(`deploy/caddy/Caddyfile`)은 사이트 주소를 환경 변수 `TC_SITE_ADDRESS`로 받는다. 이 값이 **도메인 이름**이면 Caddy가 다음을 스스로 처리한다. 별도 인증서 도구(certbot 등)나 크론 작업은 필요 없다.

| 단계 | Caddy가 하는 일 |
|---|---|
| 발급 | ACME 프로토콜로 공인 인증 기관에서 인증서를 받는다. 기본은 Let's Encrypt다. 실패하면 다른 무료 기관(ZeroSSL)으로 다시 시도한다 |
| 도메인 확인 | 기관이 서버에 접속해 도메인 소유를 확인한다(HTTP-01은 80 포트, TLS-ALPN-01은 443 포트) |
| 적용 | 받은 인증서로 443 포트에서 HTTPS를 제공하고, 80 포트의 HTTP 요청은 HTTPS로 넘긴다 |
| 갱신 | 만료되기 전에 자동으로 다시 받는다. 재시작이나 수동 작업이 없다 |
| 보관 | 인증서와 계정 키를 Caddy 데이터 디렉터리에 둔다(배포판 패키지 기준 `/var/lib/caddy/.local/share/caddy`) |

> 로컬 개발(`https://localhost:9443`)은 공인 인증서를 받을 수 없다. 공인 기관은 `localhost`나 사설 IP에 인증서를 내주지 않는다. 로컬은 `Caddyfile.local`의 `tls internal`(자체 인증서)을 쓰고, 브라우저 경고를 없애려면 개발 기기에서 한 번 `caddy trust`를 실행한다.

## 2. 사전 준비

| 항목 | 내용 | 확인 방법 |
|---|---|---|
| 도메인 | 서비스에 쓸 도메인(예: `calendar.example.com`)을 준비한다 | - |
| DNS 레코드 | 도메인의 A 레코드(IPv6을 쓰면 AAAA도)가 서버의 공인 IP를 가리키게 한다. 서버가 가지지 않은 IPv6 주소를 AAAA로 남겨 두면 발급이 실패할 수 있다 | `dig +short calendar.example.com A`, `dig +short calendar.example.com AAAA` |
| 포트 | 인터넷에서 서버의 **80/tcp와 443/tcp**에 닿아야 한다. 클라우드 보안 그룹과 서버 방화벽 모두 연다. HTTP/3을 쓰려면 443/udp도 연다 | 다른 네트워크에서 `curl -I http://calendar.example.com` |
| 포트 점유 | 서버에서 다른 웹 서버(nginx, apache 등)가 80·443을 쓰고 있지 않아야 한다 | `sudo ss -ltnp '( sport = :80 or sport = :443 )'` |
| CAA 레코드 | 도메인에 CAA 레코드가 있다면 `letsencrypt.org`를 허용해야 한다(ZeroSSL 대비로 `sectigo.com`도). CAA 레코드가 없으면 할 일이 없다 | `dig +short calendar.example.com CAA` |
| Caddy 설치 | 배포판 패키지로 설치하고 `deploy/linux/install.sh`를 실행해 둔다 | `systemctl status caddy` |

방화벽 예(ufw):

```bash
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw allow 443/udp   # HTTP/3(선택)
```

## 3. 적용 절차

### 3.1 사이트 주소 지정 (필수)

`/etc/caddy/tcalendar.env`에 도메인을 넣는다. 스킴과 포트는 붙이지 않는다.

```bash
TC_SITE_ADDRESS=calendar.example.com
```

Go 애플리케이션의 출처도 같은 도메인으로 맞춘다(`/etc/tcalendar/tcalendar.env`). 메일 속 링크와 출처 검사에 쓰인다.

```bash
TC_PUBLIC_ORIGIN=https://calendar.example.com
```

### 3.2 ACME 계정 이메일 지정 (권장)

이메일을 지정하면 인증 기관에 계정 연락처가 등록되고, Caddy가 ZeroSSL을 대체 기관으로 쓸 수 있다. 서버별 전역 옵션 파일을 만든다. 이 디렉터리는 배포 스크립트가 덮어쓰지 않는다.

```bash
sudo install -d -m 0755 /etc/caddy/tcalendar.d
sudo tee /etc/caddy/tcalendar.d/acme.caddy >/dev/null <<'EOF'
{
	email ops@example.com
}
EOF
```

- 운영 Caddyfile의 첫 줄이 `import /etc/caddy/tcalendar.d/*.caddy`라서 이 파일을 전역 옵션으로 읽는다. 파일이 없으면 경고만 남기고 건너뛴다.
- 이 디렉터리에는 **전역 옵션 블록 하나만** 둔다. 파일을 여러 개 만들어 블록이 둘 이상 되면 Caddy가 설정을 거부한다.

### 3.3 처음 적용할 때는 시험용 CA로 확인 (권장)

Let's Encrypt 운영 기관에는 발급 횟수 제한이 있다(5절). DNS·방화벽 설정이 맞는지 먼저 시험용(staging) 기관으로 확인하면 제한에 걸릴 위험이 없다. 시험용 인증서는 브라우저가 신뢰하지 않으므로 확인용으로만 쓴다.

```bash
sudo tee /etc/caddy/tcalendar.d/acme.caddy >/dev/null <<'EOF'
{
	email ops@example.com
	acme_ca https://acme-staging-v02.api.letsencrypt.org/directory
}
EOF
```

발급이 되는 것을 확인한 뒤(4절) `acme_ca` 줄을 지우고 다시 읽힌다. 운영 기관으로 새 인증서를 받는다.

### 3.4 설정 확인과 반영

```bash
sudo caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile --envfile /etc/caddy/tcalendar.env
sudo systemctl reload caddy
```

- 정적 자산(`/srv/tcalendar/web`)이 아직 없으면 먼저 `deploy.sh`로 첫 배포를 한다. 배포 스크립트도 마지막 단계에서 같은 검증과 `reload`를 한다.
- 환경 파일(`/etc/caddy/tcalendar.env`)을 바꿨다면 `reload`가 아니라 `sudo systemctl restart caddy`를 한다. 환경 변수는 프로세스를 시작할 때만 읽는다.

## 4. 발급 확인

```bash
# 발급 진행 로그. "certificate obtained successfully"가 나오면 성공이다
sudo journalctl -u caddy -f

# 인증서 발급자와 유효 기간
echo | openssl s_client -connect calendar.example.com:443 -servername calendar.example.com 2>/dev/null \
  | openssl x509 -noout -issuer -subject -dates

# HTTP → HTTPS 전환과 보안 헤더
curl -sI http://calendar.example.com | head -3
curl -sI https://calendar.example.com | grep -iE '^(HTTP|strict-transport-security|content-security-policy)'
```

발급자(issuer)가 Let's Encrypt(시험용 CA라면 `(STAGING)`이 붙은 이름)이면 정상이다. 브라우저에서 `https://calendar.example.com`을 열어 경고가 없는지도 확인한다.

## 5. 주의 사항

- **발급 횟수 제한:** Let's Encrypt는 같은 도메인에 대한 발급 횟수를 제한한다(예: 같은 도메인 묶음의 중복 인증서는 주당 5개). 설정이 틀린 채 Caddy를 여러 번 재시작하면 제한에 걸려 한동안 발급을 받지 못한다. 처음에는 3.3절의 시험용 CA를 쓴다. 정확한 수치는 https://letsencrypt.org/docs/rate-limits/ 를 본다.
- **데이터 디렉터리를 지우지 않는다:** `/var/lib/caddy`를 지우면 인증서를 처음부터 다시 받는다(제한에 걸릴 수 있다). 서버를 옮길 때는 이 디렉터리를 함께 옮기면 재발급 없이 쓸 수 있다.
- **HSTS:** 운영 Caddyfile은 `Strict-Transport-Security: max-age=31536000; includeSubDomains`를 보낸다(`snippets/hsts.caddy`). 한 번 접속한 브라우저는 1년 동안 이 도메인과 **모든 하위 도메인**을 HTTPS로만 연다. HTTPS가 없는 하위 도메인을 함께 쓰는 도메인이라면 적용 전에 확인한다.
- **만료 안내 메일은 오지 않는다:** Let's Encrypt는 인증서 만료 안내 메일을 더 이상 보내지 않는다. 갱신은 Caddy가 자동으로 하므로, 갱신 실패는 4절의 로그와 인증서 만료일로 확인한다(모니터링에서 만료일을 확인 항목에 넣는 것을 권장한다).
- **로드밸런서·CDN 뒤에 둘 때:** 서버 앞에서 다른 장비가 TLS를 끝내면 이 가이드 대신 그 장비에 인증서를 둔다. 이때 Go 애플리케이션의 `TC_TRUSTED_PROXIES`와 Caddy의 신뢰 프록시 설정을 그 구성에 맞게 바꿔야 한다.

## 6. 80 포트를 열 수 없을 때: DNS 인증

회사 방화벽 등으로 80·443 포트를 인터넷에 열 수 없으면 DNS-01 방식을 쓴다. 인증 기관이 서버 대신 DNS TXT 레코드로 소유를 확인한다.

1. 배포판 패키지의 Caddy에는 DNS 사업자 모듈이 없다. 사용하는 DNS 사업자의 모듈(예: `github.com/caddy-dns/cloudflare`)을 넣은 Caddy를 `xcaddy build --with <모듈>`로 빌드하거나 https://caddyserver.com/download 에서 받아 `/usr/bin/caddy`를 바꾼다. 패키지를 업데이트하면 원래 바이너리로 돌아가므로 `apt-mark hold caddy`로 고정하거나 `dpkg-divert`로 바꿔치기한다(Caddy 문서의 "Package support files for custom builds" 참고).
2. DNS 사업자의 API 토큰(해당 영역의 DNS 편집 권한만)을 만든다.
3. 토큰은 환경 파일에 넣고, 전역 옵션에서 참조한다.

   ```bash
   # /etc/caddy/tcalendar.env 에 추가(파일 권한을 0640 이하로 바꾼다. 비밀 값이다)
   CF_API_TOKEN=<토큰>
   ```

   ```caddyfile
   # /etc/caddy/tcalendar.d/acme.caddy
   {
   	email ops@example.com
   	acme_dns cloudflare {env.CF_API_TOKEN}
   }
   ```

4. `sudo systemctl restart caddy` 후 4절로 확인한다.

## 7. 문제 해결

| 증상(로그) | 원인 | 조치 |
|---|---|---|
| `Timeout during connect`, `Connection refused` | 인증 기관이 80·443 포트에 닿지 못한다 | 클라우드 보안 그룹·방화벽에서 80/tcp, 443/tcp를 연다. 다른 프로그램이 포트를 쓰는지 확인한다 |
| `DNS problem: NXDOMAIN` | 도메인 레코드가 없거나 아직 퍼지지 않았다 | A 레코드를 확인하고 전파될 때까지 기다린다 |
| `Incorrect validation certificate`, 다른 서버의 응답 | DNS가 다른 서버를 가리킨다(오래된 AAAA 레코드 포함) | A·AAAA 레코드가 이 서버만 가리키게 한다 |
| `CAA record ... prevents issuance` | CAA 레코드가 Let's Encrypt를 허용하지 않는다 | CAA에 `letsencrypt.org`를 추가한다 |
| `too many certificates`, `rateLimited` | 발급 횟수 제한에 걸렸다 | 로그에 나온 시각까지 기다린다. 그동안 시험용 CA로 설정을 확인한다 |
| 브라우저가 `localhost` 인증서 또는 자체 인증서를 보인다 | `TC_SITE_ADDRESS`가 비었거나 IP·`localhost`다 | 3.1절대로 도메인을 넣고 `sudo systemctl restart caddy` |
| `permission denied` (`/var/lib/caddy`) | 데이터 디렉터리 권한이 바뀌었다 | `sudo chown -R caddy:caddy /var/lib/caddy` |

참고 문서: Caddy Automatic HTTPS(https://caddyserver.com/docs/automatic-https), Caddyfile 전역 옵션(https://caddyserver.com/docs/caddyfile/options), Let's Encrypt 문서(https://letsencrypt.org/docs/).
