// Package db는 goose 마이그레이션 파일을 바이너리에 넣는다(데이터 모델 10.1절, OPS-08).
// migrate 실행 모드가 Migrations를 goose에 넘긴다(BE-03).
package db

import "embed"

// Migrations는 migrations/ 디렉터리다. goose는 .sql 파일만 읽는다.
// all: 접두사로 아직 SQL이 없을 때(.gitkeep만 있을 때)도 빌드된다.
//
//go:embed all:migrations
var Migrations embed.FS
