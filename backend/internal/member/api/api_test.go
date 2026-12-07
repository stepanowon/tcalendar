package api_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/api"
)

var fixedNow = time.Date(2027, 1, 12, 9, 0, 0, 0, time.UTC)

// fakeLookup은 Lookup 계약을 만족하는지 컴파일 시점에 확인하고 소비자가 쓰는 방식을 보인다.
type fakeLookup struct {
	members map[uuid.UUID]api.ActiveMember
}

var _ api.Lookup = fakeLookup{}

func (f fakeLookup) TimeZoneOf(_ context.Context, id uuid.UUID) (api.TimeZoneInfo, error) {
	if _, ok := f.members[id]; !ok {
		return api.TimeZoneInfo{}, api.ErrMemberNotFound
	}
	return api.TimeZoneInfo{Name: "UTC", Location: time.UTC}, nil
}

func (f fakeLookup) DisplayNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]api.MemberName, error) {
	out := map[uuid.UUID]api.MemberName{}
	for _, id := range ids {
		if m, ok := f.members[id]; ok {
			out[id] = api.MemberName{MemberID: id, DisplayName: m.DisplayName}
		}
	}
	return out, nil
}

func (f fakeLookup) FindActiveByLoginID(_ context.Context, loginID string) (api.ActiveMember, error) {
	for _, m := range f.members {
		if m.LoginID == loginID {
			return m, nil
		}
	}
	return api.ActiveMember{}, api.ErrMemberNotFound
}

func (f fakeLookup) FindActiveByEmail(context.Context, string) (api.ActiveMember, error) {
	return api.ActiveMember{}, api.ErrMemberNotFound
}

func TestLookup_BR30_Q89_ExactMatchAndNotFound(t *testing.T) {
	id := uuid.NewV7()
	var l api.Lookup = fakeLookup{members: map[uuid.UUID]api.ActiveMember{id: {MemberID: id, LoginID: "kim01", DisplayName: "김"}}}
	ctx := context.Background()

	got, err := l.FindActiveByLoginID(ctx, "kim01")
	if err != nil || got.MemberID != id {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if _, err := l.FindActiveByLoginID(ctx, "KIM01"); !errors.Is(err, api.ErrMemberNotFound) {
		t.Fatalf("정확 일치만 찾아야 한다: %v", err)
	}
	if _, err := l.TimeZoneOf(ctx, uuid.NewV7()); !errors.Is(err, api.ErrMemberNotFound) {
		t.Fatalf("err=%v", err)
	}
}

func TestEvents_BR06_BR07_BR10_Payloads(t *testing.T) {
	id := uuid.NewV7()
	act := api.MemberActivated{MemberID: id, At: fixedNow}
	wd := api.MemberWithdrawn{MemberID: id, At: fixedNow}
	tz := api.MemberTimeZoneChanged{MemberID: id, Old: "Asia/Seoul", New: "America/New_York", At: fixedNow}
	if act.MemberID != id || wd.MemberID != id || tz.Old != "Asia/Seoul" || tz.New != "America/New_York" || !tz.At.Equal(fixedNow) {
		t.Fatal("이벤트 필드가 계약과 다르다")
	}
}
