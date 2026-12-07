package app

import (
	"context"
	"uuid"

	"tcalendar/backend/internal/schedule/api"
)

// NoShareScope는 공유 범위가 없는 ShareScopeProvider 빈 구현이다.
// 공유 컨텍스트가 구현되기 전(M2~M3)에 조립 루트가 쓰며, 보는 회원은 자기 일정만 본다.
// M4에서 sharing/adapter/schedule 구현으로 교체한다(BE-39).
type NoShareScope struct{}

var _ ShareScopeProvider = NoShareScope{}

// ActiveScopes는 항상 빈 범위를 돌려준다.
func (NoShareScope) ActiveScopes(context.Context, uuid.UUID) ([]api.SharedScope, error) {
	return nil, nil
}
