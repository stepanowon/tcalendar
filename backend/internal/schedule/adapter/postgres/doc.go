// Package postgres는 schedule 컨텍스트 저장소의 PostgreSQL 구현을 둔다(8-project-principle 7.2절, ADR-09).
// 쿼리 코드는 하위 패키지 sqlc에 sqlc가 생성한다(db/queries/schedule.sql, DB-06~DB-08). 저장소 구현은 BE-18에서 추가한다.
package postgres
