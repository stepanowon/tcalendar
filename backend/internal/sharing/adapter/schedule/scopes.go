package schedule

import (
	"context"
	"fmt"
	"uuid"

	scheduleapi "tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/sharing/app"
)

// ScopeReader는 보는 회원의 ACTIVE 공유 범위 저장 포트다. app.Shares가 만족한다.
type ScopeReader interface {
	ActiveScopesOfRequester(ctx context.Context, requesterID uuid.UUID) ([]app.ScopeOfSharer, error)
}

// NameReader는 회원 표시 이름 포트다. app.Members가 만족한다.
type NameReader interface {
	DisplayNames(ctx context.Context, memberIDs []uuid.UUID) (map[uuid.UUID]app.MemberName, error)
}

// ShareScopes는 schedule/app의 ShareScopeProvider를 sharing 저장소로 구현한다(역방향 포트, DEP-03, BE-39).
// 조립 루트가 scheduleapp.SchedulesDeps.ShareScopes에 넣어 M2~M3의 빈 구현(NoShareScope)을 바꾼다.
// 요청마다 읽고 캐시하지 않으므로 철회·범위 변경이 다음 조회부터 반영된다(Q-90, BR-41).
// 호출자(일정 유스케이스)의 트랜잭션 안에서 실행된다.
type ShareScopes struct {
	shares ScopeReader
	names  NameReader
}

// NewShareScopes는 공유 저장소와 회원 이름 포트로 범위 제공자를 만든다.
func NewShareScopes(shares ScopeReader, names NameReader) *ShareScopes {
	return &ShareScopes{shares: shares, names: names}
}

// ActiveScopes는 viewerID가 받은 ACTIVE 공유 범위를 공유자별로 돌려준다(공유자 ID 오름차순). 없으면 빈 결과다.
// 표시 이름을 읽지 못한 공유자(탈퇴 경쟁)와 빈 범위는 뺀다(BR-07, BR-47).
func (s *ShareScopes) ActiveScopes(ctx context.Context, viewerID uuid.UUID) ([]scheduleapi.SharedScope, error) {
	scopes, err := s.shares.ActiveScopesOfRequester(ctx, viewerID)
	if err != nil {
		return nil, fmt.Errorf("active share scopes: %w", err)
	}
	if len(scopes) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(scopes))
	for i, sc := range scopes {
		ids[i] = sc.SharerID
	}
	names, err := s.names.DisplayNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("sharer display names: %w", err)
	}
	out := make([]scheduleapi.SharedScope, 0, len(scopes))
	for _, sc := range scopes {
		name, ok := names[sc.SharerID]
		if !ok || name.Withdrawn || len(sc.CategoryIDs) == 0 {
			continue
		}
		out = append(out, scheduleapi.SharedScope{SharerID: sc.SharerID, SharerName: name.DisplayName, CategoryIDs: sc.CategoryIDs})
	}
	return out, nil
}
