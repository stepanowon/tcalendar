package member

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/sharing/app"
)

var _ app.TimeZones = (*TimeZones)(nil)

// TimeZones는 app.TimeZones의 member/api 구현이다. 보낸 요청 응답의 시각 표기에 쓴다.
type TimeZones struct{ lookup memberapi.Lookup }

// NewTimeZones는 회원 조회 파사드로 시간대 포트를 만든다.
func NewTimeZones(lookup memberapi.Lookup) *TimeZones { return &TimeZones{lookup: lookup} }

// ZoneOf는 회원의 시간대를 돌려준다. 활성 회원이 아니면 app.ErrMemberNotFound다.
func (t *TimeZones) ZoneOf(ctx context.Context, memberID uuid.UUID) (app.Zone, error) {
	info, err := t.lookup.TimeZoneOf(ctx, memberID)
	if errors.Is(err, memberapi.ErrMemberNotFound) {
		return app.Zone{}, fmt.Errorf("member time zone: %w", app.ErrMemberNotFound)
	}
	if err != nil {
		return app.Zone{}, fmt.Errorf("member time zone: %w", err)
	}
	return app.Zone{Name: info.Name, Location: info.Location}, nil
}
