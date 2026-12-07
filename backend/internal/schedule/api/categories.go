package api

import (
	"context"

	"uuid"
)

// CategoryInfo는 다른 컨텍스트가 보는 카테고리다. 소유자는 호출 인자로 이미 알고 있어 담지 않는다.
type CategoryInfo struct {
	ID        uuid.UUID
	Name      string
	IsDefault bool
	// Initial은 이름의 첫 사용자 인지 문자다(BR-17, Q-85). 공유자 자신의 화면(EP-70 giving[].scope)에만 쓴다.
	Initial string
}

// Categories는 다른 컨텍스트(공유)에 공개하는 카테고리 확인·잠금 파사드다(아키텍처 5.3·5.4절, DEP-03).
// 소비자는 자기 app에 포트를 선언하고 adapter에서 이 인터페이스를 호출해 구현한다. 호출자의 트랜잭션 안에서 실행된다.
//
// 이 패키지는 schedule/app을 가져오지 않는다(원칙 3.1절 Q-302: schedule에서는 app이 api를 가져온다). 그래서 이곳에는
// 인터페이스와 타입만 두고, 구현은 schedule/adapter/postgres(CategoryFacade)가 schedule/app 저장소 포트로 한다.
//
// 모든 메서드는 소유자 조건을 가진다. 남의 카테고리는 없는 카테고리와 같다(BR-12, BR-37, Q-94).
type Categories interface {
	// LockSharedOwned는 소유자의 고른 카테고리에 FOR SHARE를 id 오름차순으로 건다(공유 승인, UC-16).
	// 요청한 고유 ID보다 적게 돌려주면 없거나 남의 것이 섞인 것이다. 호출자가 판단한다.
	LockSharedOwned(ctx context.Context, ownerID uuid.UUID, ids []uuid.UUID) ([]CategoryInfo, error)
	// LockAllOwnedForUpdate는 소유자의 모든 카테고리에 FOR UPDATE를 id 오름차순으로 건다(탈퇴, UC-04).
	LockAllOwnedForUpdate(ctx context.Context, ownerID uuid.UUID) ([]CategoryInfo, error)
	// ListOwned는 소유자의 카테고리를 잠금 없이 '기본' 먼저, 나머지는 만든 순서로 돌려준다(공유 범위의 이름·선택지).
	ListOwned(ctx context.Context, ownerID uuid.UUID) ([]CategoryInfo, error)
}
