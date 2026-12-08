#!/usr/bin/env bash
# TCalendar 배포·롤백(OPS-09, Q-307). Linux(systemd) 서버에서 root로 실행한다. 최초 준비는 install.sh.
#   배포:   sudo ./deploy.sh tcalendar-<버전>-linux-amd64.tar.gz
#   롤백:   sudo ./deploy.sh --rollback        (직전 릴리스로 되돌린다. 스키마는 되돌리지 않는다)
# 순서: 릴리스 풀기 → 마이그레이션(tcalendar-migrate) → Go 인스턴스 순차 교체(8081 → 8082, 응답 확인)
#       → Caddy 설정 갱신·정적 자산 링크 교체(프록시) 순이다. 중간에 실패하면 직전 릴리스로 되돌린다.
# 디렉터리: /srv/tcalendar/releases/<버전>/{bin/tcalendar, web/, deploy/}
#           /srv/tcalendar/current → Go가 쓰는 릴리스, /srv/tcalendar/web → Caddy가 내보내는 정적 자산
set -euo pipefail

ROOT=/srv/tcalendar
PORTS=(8081 8082)
KEEP=5

die() { echo "배포 실패: $*" >&2; exit 1; }
[[ ${EUID} -eq 0 ]] || die "root로 실행한다"

switch_link() { # 링크 이름, 대상 — 원자적으로 바꾼다
	ln -sfn "$2" "$1.tmp"
	mv -Tf "$1.tmp" "$1"
}

wait_ready() { # 포트 — 응답 코드가 오면(어떤 상태든) 떠 있는 것으로 본다
	local port=$1 code
	for _ in $(seq 1 30); do
		code=$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${port}/api/v1/" || true)
		[[ ${code} != "000" ]] && return 0
		sleep 1
	done
	return 1
}

restart_api() {
	for port in "${PORTS[@]}"; do
		systemctl restart "tcalendar@${port}.service"
		wait_ready "${port}" || return 1
	done
}

apply_proxy() { # 릴리스 디렉터리 — Caddy 설정을 갱신하고 정적 자산 링크를 바꾼 뒤 다시 읽힌다
	local rel=$1
	install -m 0644 "${rel}/deploy/caddy/Caddyfile" /etc/caddy/Caddyfile
	install -m 0644 "${rel}"/deploy/caddy/snippets/*.caddy /etc/caddy/snippets/
	caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile --envfile /etc/caddy/tcalendar.env >/dev/null
	switch_link "${ROOT}/web" "${rel}/web"
	systemctl reload caddy.service
}

previous_release() {
	local cur
	cur=$(readlink -f "${ROOT}/current" || true)
	ls -1dt "${ROOT}"/releases/*/ 2>/dev/null | sed 's#/$##' | grep -vx "${cur}" | head -n1
}

rollback_to() { # 릴리스 디렉터리
	local rel=$1
	echo "되돌리는 대상: ${rel}"
	switch_link "${ROOT}/current" "${rel}"
	restart_api || die "되돌린 릴리스도 응답하지 않는다. journalctl -u 'tcalendar@*' 를 확인한다"
	apply_proxy "${rel}"
}

if [[ ${1:-} == "--rollback" ]]; then
	prev=$(previous_release)
	[[ -n ${prev} ]] || die "되돌릴 직전 릴리스가 없다"
	rollback_to "${prev}"
	echo "롤백 완료: ${prev}"
	exit 0
fi

bundle=${1:-}
[[ -f ${bundle} ]] || die "사용법: $0 <릴리스 묶음.tar.gz> | --rollback"
name=$(basename "${bundle}" .tar.gz)
rel="${ROOT}/releases/${name}"
[[ -e ${rel} ]] && die "이미 있는 릴리스다: ${rel}"

install -d -m 0755 "${rel}"
tar -xzf "${bundle}" -C "${rel}" --strip-components=1
[[ -f ${rel}/bin/tcalendar && -f ${rel}/web/index.html ]] || die "묶음 구성이 맞지 않는다(bin/tcalendar, web/index.html)"
chown -R root:root "${rel}"
# Windows에서 만든 묶음은 실행 권한이 빠질 수 있다
chmod 0755 "${rel}/bin/tcalendar" "${rel}"/deploy/linux/*.sh

prev=$(readlink -f "${ROOT}/current" 2>/dev/null || true)
switch_link "${ROOT}/current" "${rel}"

if ! systemctl start tcalendar-migrate.service; then
	[[ -n ${prev} ]] && switch_link "${ROOT}/current" "${prev}"
	die "마이그레이션 실패. journalctl -u tcalendar-migrate 를 확인한다(Go 인스턴스는 그대로다)"
fi

if ! restart_api; then
	[[ -n ${prev} ]] && rollback_to "${prev}"
	die "새 Go 애플리케이션이 응답하지 않아 직전 릴리스로 되돌렸다"
fi

apply_proxy "${rel}"

# 오래된 릴리스 정리(최근 KEEP개 유지)
ls -1dt "${ROOT}"/releases/*/ | tail -n +$((KEEP + 1)) | xargs -r rm -rf --
echo "배포 완료: ${name}"
