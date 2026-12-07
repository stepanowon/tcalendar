// 소유자 정보 포트의 member/api 구현 단위 시험(BE-25). 가짜 memberapi.Lookup으로 변환·오류 규칙을 확인한다.
// 기대 동작은 도메인 BR-04, BR-07, 아키텍처 5.3·5.4절, DEP-03, Q-136에서 옮겼다.
package member_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/schedule/adapter/member"
	"tcalendar/backend/internal/schedule/app"
)

// fakeLookup은 memberapi.Lookup 가짜다. 호출 기록과 응답을 시험이 정한다.
type fakeLookup struct {
	zones       map[uuid.UUID]memberapi.TimeZoneInfo
	names       map[uuid.UUID]memberapi.MemberName
	zoneErr     error
	namesErr    error
	zoneCalls   []uuid.UUID
	namesCalls  [][]uuid.UUID
	unexpectedF int
}

var _ memberapi.Lookup = (*fakeLookup)(nil)

func (f *fakeLookup) TimeZoneOf(_ context.Context, id uuid.UUID) (memberapi.TimeZoneInfo, error) {
	f.zoneCalls = append(f.zoneCalls, id)
	if f.zoneErr != nil {
		return memberapi.TimeZoneInfo{}, f.zoneErr
	}
	z, ok := f.zones[id]
	if !ok {
		return memberapi.TimeZoneInfo{}, memberapi.ErrMemberNotFound
	}
	return z, nil
}

func (f *fakeLookup) DisplayNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]memberapi.MemberName, error) {
	f.namesCalls = append(f.namesCalls, slices.Clone(ids))
	if f.namesErr != nil {
		return nil, f.namesErr
	}
	out := map[uuid.UUID]memberapi.MemberName{}
	for _, id := range ids {
		if n, ok := f.names[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

func (f *fakeLookup) FindActiveByLoginID(context.Context, string) (memberapi.ActiveMember, error) {
	f.unexpectedF++
	return memberapi.ActiveMember{}, memberapi.ErrMemberNotFound
}

func (f *fakeLookup) FindActiveByEmail(context.Context, string) (memberapi.ActiveMember, error) {
	f.unexpectedF++
	return memberapi.ActiveMember{}, memberapi.ErrMemberNotFound
}

func mustLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation(%s) 실패: %v", name, err)
	}
	return loc
}

func TestOwnerProfiles_BR04_TimeZoneReturnsName(t *testing.T) {
	seoul, ny := uuid.NewV7(), uuid.NewV7()
	lookup := &fakeLookup{zones: map[uuid.UUID]memberapi.TimeZoneInfo{
		seoul: {Name: "Asia/Seoul", Location: mustLocation(t, "Asia/Seoul")},
		ny:    {Name: "America/New_York", Location: mustLocation(t, "America/New_York")},
	}}
	p := member.NewOwnerProfiles(lookup)

	for id, want := range map[uuid.UUID]string{seoul: "Asia/Seoul", ny: "America/New_York"} {
		got, err := p.TimeZone(context.Background(), id)
		if err != nil || got != want {
			t.Errorf("TimeZone(%v) = %q, %v, 기대 %q", id, got, err, want)
		}
	}
	if len(lookup.zoneCalls) != 2 {
		t.Errorf("조회 호출 = %v, 회원마다 한 번이어야 한다", lookup.zoneCalls)
	}
}

func TestOwnerProfiles_Q136_LocationFallsBackToUTC(t *testing.T) {
	seoulID, unreadable, nilLoc := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	seoul := mustLocation(t, "Asia/Seoul")
	lookup := &fakeLookup{zones: map[uuid.UUID]memberapi.TimeZoneInfo{
		seoulID: {Name: "Asia/Seoul", Location: seoul},
		// member/api는 이름을 읽지 못하면 UTC를 담는다(Q-136).
		unreadable: {Name: "Mars/Olympus", Location: time.UTC},
		// Location이 비어 있어도 어댑터가 UTC로 정한다.
		nilLoc: {Name: "Mars/Olympus"},
	}}
	p := member.NewOwnerProfiles(lookup)
	ctx := context.Background()

	cases := []struct {
		name     string
		id       uuid.UUID
		wantName string
		wantLoc  *time.Location
	}{
		{"읽을 수 있는 시간대는 그대로", seoulID, "Asia/Seoul", seoul},
		{"읽을 수 없는 이름은 UTC", unreadable, "Mars/Olympus", time.UTC},
		{"Location이 nil이면 UTC", nilLoc, "Mars/Olympus", time.UTC},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			loc, err := p.Location(ctx, c.id)
			if err != nil || loc != c.wantLoc {
				t.Errorf("Location = %v, %v, 기대 %v", loc, err, c.wantLoc)
			}
			// 이름은 읽을 수 없어도 저장된 값을 그대로 알려 준다.
			name, err := p.TimeZone(ctx, c.id)
			if err != nil || name != c.wantName {
				t.Errorf("TimeZone = %q, %v, 기대 %q", name, err, c.wantName)
			}
		})
	}
}

func TestOwnerProfiles_BR04_MissingMemberIsErrMemberNotFound(t *testing.T) {
	boom := errors.New("db down")
	cases := []struct {
		name         string
		lookupErr    error
		wantNotFound bool
		wantCause    error
	}{
		{"회원 없음", nil, true, memberapi.ErrMemberNotFound},
		{"조회 실패는 ErrMemberNotFound가 아니고 원인을 유지", boom, false, boom},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := member.NewOwnerProfiles(&fakeLookup{zoneErr: c.lookupErr})
			ctx := context.Background()
			id := uuid.NewV7()

			_, tzErr := p.TimeZone(ctx, id)
			loc, locErr := p.Location(ctx, id)
			for label, err := range map[string]error{"TimeZone": tzErr, "Location": locErr} {
				if err == nil {
					t.Errorf("%s: 오류가 없다", label)
					continue
				}
				if errors.Is(err, app.ErrMemberNotFound) != c.wantNotFound {
					t.Errorf("%s: ErrMemberNotFound 여부 = %v, 기대 %v (%v)", label, !c.wantNotFound, c.wantNotFound, err)
				}
				if c.lookupErr != nil && !errors.Is(err, c.wantCause) {
					t.Errorf("%s: 원인을 잃었다: %v", label, err)
				}
			}
			if loc != nil {
				t.Errorf("오류인데 Location = %v", loc)
			}
		})
	}
}

func TestOwnerProfiles_BR07_DisplayNames(t *testing.T) {
	alice, gone, missing := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	lookup := &fakeLookup{names: map[uuid.UUID]memberapi.MemberName{
		alice: {MemberID: alice, DisplayName: "앨리스"},
		gone:  {MemberID: gone, Withdrawn: true},
	}}
	p := member.NewOwnerProfiles(lookup)
	ctx := context.Background()

	t.Run("이름과 탈퇴 표시를 옮기고 없는 회원은 결과에 없다", func(t *testing.T) {
		got, err := p.DisplayNames(ctx, []uuid.UUID{alice, gone, missing})
		if err != nil {
			t.Fatalf("DisplayNames 실패: %v", err)
		}
		want := map[uuid.UUID]app.MemberName{
			alice: {DisplayName: "앨리스"},
			gone:  {Withdrawn: true},
		}
		if len(got) != len(want) || got[alice] != want[alice] || got[gone] != want[gone] {
			t.Errorf("DisplayNames = %+v, 기대 %+v", got, want)
		}
		if _, ok := got[missing]; ok {
			t.Errorf("없는 회원이 결과에 있다")
		}
	})

	t.Run("빈 목록은 조회하지 않고 빈 맵(nil 아님)", func(t *testing.T) {
		calls := len(lookup.namesCalls)
		for _, ids := range [][]uuid.UUID{nil, {}} {
			got, err := p.DisplayNames(ctx, ids)
			if err != nil || got == nil || len(got) != 0 {
				t.Errorf("빈 목록 결과 = %v, %v", got, err)
			}
		}
		if len(lookup.namesCalls) != calls {
			t.Errorf("빈 목록이 member/api를 호출했다")
		}
	})

	t.Run("조회 실패는 원인을 유지해 올린다", func(t *testing.T) {
		boom := errors.New("db down")
		q := member.NewOwnerProfiles(&fakeLookup{namesErr: boom})
		got, err := q.DisplayNames(ctx, []uuid.UUID{alice})
		if !errors.Is(err, boom) || got != nil {
			t.Errorf("DisplayNames = %v, %v, 기대 nil과 boom", got, err)
		}
	})
}

func TestOwnerProfiles_DEP03_OnlyUsesTimeZoneAndDisplayNames(t *testing.T) {
	id := uuid.NewV7()
	lookup := &fakeLookup{
		zones: map[uuid.UUID]memberapi.TimeZoneInfo{id: {Name: "UTC", Location: time.UTC}},
		names: map[uuid.UUID]memberapi.MemberName{id: {MemberID: id, DisplayName: "나"}},
	}
	p := member.NewOwnerProfiles(lookup)
	ctx := context.Background()
	if _, err := p.TimeZone(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Location(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := p.DisplayNames(ctx, []uuid.UUID{id}); err != nil {
		t.Fatal(err)
	}
	if lookup.unexpectedF != 0 {
		t.Errorf("로그인·이메일 조회를 호출했다: %d회", lookup.unexpectedF)
	}
}
