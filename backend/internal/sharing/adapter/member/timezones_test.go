// 시간대 포트의 member/api 구현 단위 시험(BE-35). 오류 변환 규칙을 가짜 memberapi.Lookup으로 확인한다.
package member_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/sharing/adapter/member"
	"tcalendar/backend/internal/sharing/app"
)

type tzLookup struct {
	memberapi.Lookup
	info memberapi.TimeZoneInfo
	err  error
}

func (l tzLookup) TimeZoneOf(context.Context, uuid.UUID) (memberapi.TimeZoneInfo, error) {
	return l.info, l.err
}

func TestTimeZones_ZoneOf_PassesNameAndLocation(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	z, err := member.NewTimeZones(tzLookup{info: memberapi.TimeZoneInfo{Name: "America/New_York", Location: ny}}).ZoneOf(context.Background(), uuid.NewV7())
	if err != nil || z.Name != "America/New_York" || z.Location != ny {
		t.Errorf("zone = %+v, err = %v", z, err)
	}
}

func TestTimeZones_ZoneOf_BR07_MissingMemberMapsToAppError(t *testing.T) {
	_, err := member.NewTimeZones(tzLookup{err: memberapi.ErrMemberNotFound}).ZoneOf(context.Background(), uuid.NewV7())
	if !errors.Is(err, app.ErrMemberNotFound) {
		t.Errorf("err = %v", err)
	}
	boom := errors.New("boom")
	_, err = member.NewTimeZones(tzLookup{err: boom}).ZoneOf(context.Background(), uuid.NewV7())
	if !errors.Is(err, boom) || errors.Is(err, app.ErrMemberNotFound) {
		t.Errorf("err = %v", err)
	}
}
