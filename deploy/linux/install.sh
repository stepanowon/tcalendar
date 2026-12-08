#!/usr/bin/env bash
# TCalendar 서버 최초 준비(아키텍처 4.3절, Q-307). Linux(systemd) 서버에서 root로 한 번 실행한다.
# 미리 설치할 것: Caddy 2.11(배포판 패키지, caddy.service 포함). PostgreSQL 18은 관리형이든 같은 서버든 TC_DATABASE_URL로 가리킨다.
# 사용법: 릴리스 묶음을 푼 디렉터리에서  sudo ./deploy/linux/install.sh
# 다시 실행해도 된다(있는 환경 파일은 덮어쓰지 않는다).
set -euo pipefail

if [[ ${EUID} -ne 0 ]]; then
	echo "root로 실행한다: sudo $0" >&2
	exit 1
fi
command -v systemctl >/dev/null || { echo "systemd가 필요하다" >&2; exit 1; }
command -v caddy >/dev/null || { echo "Caddy를 먼저 설치한다(https://caddyserver.com/docs/install)" >&2; exit 1; }

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
caddy_src="$(cd "${here}/../caddy" && pwd)"

# 실행 계정(로그인 불가)과 디렉터리
if ! id tcalendar >/dev/null 2>&1; then
	useradd --system --home-dir /srv/tcalendar --no-create-home --shell /usr/sbin/nologin tcalendar
fi
install -d -o root -g root -m 0755 /srv/tcalendar /srv/tcalendar/releases
install -d -o tcalendar -g tcalendar -m 0750 /var/log/tcalendar
install -d -o root -g tcalendar -m 0750 /etc/tcalendar

# 환경 파일(비밀 포함). 처음에만 예시를 복사하고 값은 운영자가 채운다.
if [[ ! -f /etc/tcalendar/tcalendar.env ]]; then
	install -o root -g tcalendar -m 0640 "${here}/tcalendar.env.example" /etc/tcalendar/tcalendar.env
	echo "/etc/tcalendar/tcalendar.env 를 만들었다. 값을 채운 뒤 deploy.sh를 실행한다."
fi
if [[ ! -f /etc/caddy/tcalendar.env ]]; then
	install -o root -g root -m 0644 "${here}/caddy.env.example" /etc/caddy/tcalendar.env
	echo "/etc/caddy/tcalendar.env 를 만들었다. TC_SITE_ADDRESS를 채운다."
fi

# systemd 유닛
install -o root -g root -m 0644 "${here}/tcalendar@.service" /etc/systemd/system/tcalendar@.service
install -o root -g root -m 0644 "${here}/tcalendar-migrate.service" /etc/systemd/system/tcalendar-migrate.service
install -d -o root -g root -m 0755 /etc/systemd/system/caddy.service.d
cat >/etc/systemd/system/caddy.service.d/tcalendar.conf <<'EOF'
[Service]
EnvironmentFile=/etc/caddy/tcalendar.env
EOF

# Caddy 설정(운영 Caddyfile과 공통 조각)
install -d -o root -g root -m 0755 /etc/caddy/snippets
# 서버별 Caddy 전역 옵션(ACME 이메일 등, deploy/tls-certificate.md). 배포가 덮어쓰지 않는다.
install -d -o root -g root -m 0755 /etc/caddy/tcalendar.d
install -o root -g root -m 0644 "${caddy_src}/Caddyfile" /etc/caddy/Caddyfile
install -o root -g root -m 0644 "${caddy_src}"/snippets/*.caddy /etc/caddy/snippets/

systemctl daemon-reload
systemctl enable tcalendar@8081.service tcalendar@8082.service caddy.service
echo "준비 완료. 환경 파일을 채운 뒤: sudo ./deploy/linux/deploy.sh <릴리스 묶음.tar.gz>"
