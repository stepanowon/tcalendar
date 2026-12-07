package api

import (
	"time"

	"uuid"
)

// CategoryDeleted는 카테고리가 삭제됐다는 이벤트다. 공유 컨텍스트가 공유 범위에서 그 카테고리를 빼고,
// 범위가 비면 관계를 철회한다(BR-15, BR-16, BR-47).
// 탈퇴로 인한 카테고리 삭제에는 발행하지 않는다(BR-07, 아키텍처 5.5절).
type CategoryDeleted struct {
	CategoryID uuid.UUID
	OwnerID    uuid.UUID
	At         time.Time
}
