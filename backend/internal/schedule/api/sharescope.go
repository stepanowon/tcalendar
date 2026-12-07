package api

import "uuid"

// SharedScope는 보는 회원이 공유자 한 명에게서 받은 ACTIVE 공유 범위다(BR-40, BR-41).
// 공유 컨텍스트가 만들어 일정 조회에 넘기는 경계 타입이며, 일정 컨텍스트는 공유를 모른다(DEP-03, 아키텍처 5.3절).
type SharedScope struct {
	// SharerID는 공유자(카테고리 소유자)다.
	SharerID uuid.UUID
	// SharerName은 공유자의 표시 이름이다(필터 선택지, 공유받은 일정 표시).
	SharerName string
	// CategoryIDs는 공유자의 공유된 카테고리 ID 집합이다. 비어 있지 않다(BR-37, BR-47).
	CategoryIDs []uuid.UUID
}
