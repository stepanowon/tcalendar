// Package member는 schedule app의 회원 조회 포트를 member/api 파사드로 구현한다(DEP-03, 아키텍처 5.3·5.4절).
package member

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/schedule/app"
)

var _ app.OwnerProfiles = (*OwnerProfiles)(nil)

// OwnerProfiles는 app.OwnerProfiles의 member/api 구현이다.
type OwnerProfiles struct{ lookup memberapi.Lookup }

// NewOwnerProfiles는 회원 조회 파사드로 소유자 정보 포트를 만든다.
func NewOwnerProfiles(lookup memberapi.Lookup) *OwnerProfiles { return &OwnerProfiles{lookup: lookup} }

func (p *OwnerProfiles) zone(ctx context.Context, memberID uuid.UUID) (memberapi.TimeZoneInfo, error) {
	info, err := p.lookup.TimeZoneOf(ctx, memberID)
	if errors.Is(err, memberapi.ErrMemberNotFound) {
		return memberapi.TimeZoneInfo{}, fmt.Errorf("owner time zone: %w", app.ErrMemberNotFound)
	}
	if err != nil {
		return memberapi.TimeZoneInfo{}, fmt.Errorf("owner time zone: %w", err)
	}
	return info, nil
}

// TimeZone은 회원의 시간대 이름이다.
func (p *OwnerProfiles) TimeZone(ctx context.Context, memberID uuid.UUID) (string, error) {
	info, err := p.zone(ctx, memberID)
	if err != nil {
		return "", err
	}
	return info.Name, nil
}

// Location은 회원의 시간대 *time.Location이다. 읽지 못하면 UTC다(Q-136).
func (p *OwnerProfiles) Location(ctx context.Context, memberID uuid.UUID) (*time.Location, error) {
	info, err := p.zone(ctx, memberID)
	if err != nil {
		return nil, err
	}
	if info.Location == nil {
		return time.UTC, nil
	}
	return info.Location, nil
}

// DisplayNames는 여러 회원의 표시 이름이다. 없는 ID는 결과에 없다.
func (p *OwnerProfiles) DisplayNames(ctx context.Context, memberIDs []uuid.UUID) (map[uuid.UUID]app.MemberName, error) {
	if len(memberIDs) == 0 {
		return map[uuid.UUID]app.MemberName{}, nil
	}
	names, err := p.lookup.DisplayNames(ctx, memberIDs)
	if err != nil {
		return nil, fmt.Errorf("member display names: %w", err)
	}
	out := make(map[uuid.UUID]app.MemberName, len(names))
	for id, n := range names {
		out[id] = app.MemberName{DisplayName: n.DisplayName, Withdrawn: n.Withdrawn}
	}
	return out, nil
}
