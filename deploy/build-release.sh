#!/usr/bin/env bash
# 배포 묶음 만들기(OPS-09, Q-307). 모든 환경(스테이징, 운영)에 같은 묶음을 쓴다.
# 결과: dist/tcalendar-<버전>-linux-amd64.tar.gz
#   bin/tcalendar   Go 애플리케이션(linux/amd64, CGO 없음, serve·migrate 모드)
#   web/            Next.js 정적 내보내기(frontend/out)
#   deploy/         Caddy 설정과 Linux 설치·배포 스크립트(deploy/caddy, deploy/linux)
# 필요: Go(backend/go.mod의 toolchain), Node 24 + npm, tar. Linux·macOS·Git Bash(Windows)에서 실행한다.
# 사용법: ./deploy/build-release.sh [버전]   (버전을 비우면 git describe 값)
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
version=${1:-$(git -C "${repo}" describe --tags --always --dirty)}
name="tcalendar-${version}-linux-amd64"
stage="${repo}/dist/${name}"

rm -rf "${stage}"
mkdir -p "${stage}/bin" "${stage}/deploy"

echo "1/3 Go 애플리케이션 빌드(${version})"
(
	cd "${repo}/backend"
	GOWORK=off GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
		go build -trimpath -ldflags "-s -w" -o "${stage}/bin/tcalendar" ./cmd/tcalendar
)

echo "2/3 웹 앱 정적 내보내기"
(
	cd "${repo}/frontend"
	npm ci --no-audit --no-fund
	npm run build
)
cp -R "${repo}/frontend/out" "${stage}/web"

echo "3/3 배포 구성 묶기"
cp -R "${repo}/deploy/caddy" "${repo}/deploy/linux" "${stage}/deploy/"
cp "${repo}/deploy/README.md" "${repo}/deploy/tls-certificate.md" "${stage}/deploy/"
chmod +x "${stage}/deploy/linux/"*.sh "${stage}/bin/tcalendar"

tar -C "${repo}/dist" -czf "${repo}/dist/${name}.tar.gz" "${name}"
rm -rf "${stage}"
echo "완료: dist/${name}.tar.gz"
