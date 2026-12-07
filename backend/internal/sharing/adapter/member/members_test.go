// 회원 포트의 member/api 구현 단위 시험(BE-34). 가짜 memberapi.Lookup·ActiveLocker로 변환·오류 규칙을 확인한다.
// 기대 동작은 도메인 BR-07, BR-30, Q-89, 데이터 모델 9.1절(상대 회원 FOR SHARE), DEP-03에서 옮겼다.
package member_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/sharing/adapter/member"
	"tcalendar/backend/internal/sharing/app"
)

type fakeLookup struct {
	byLoginID  map[string]memberapi.ActiveMember
	names      map[uuid.UUID]memberapi.MemberName
	findErr    error
	namesErr   error
	findInputs []string
	nameCalls  int
}

var _ memberapi.Lookup = (*fakeLookup)(nil)

func (f *fakeLookup) TimeZoneOf(context.Context, uuid.UUID) (memberapi.TimeZoneInfo, error) {
	panic("sharing은 시간대를 읽지 않는다")
}

func (f *fakeLookup) DisplayNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]memberapi.MemberName, error) {
	f.nameCalls++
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

func (f *fakeLookup) FindActiveByLoginID(_ context.Context, loginID string) (memberapi.ActiveMember, error) {
	f.findInputs = append(f.findInputs, loginID)
	if f.findErr != nil {
		return memberapi.ActiveMember{}, f.findErr
	}
	m, ok := f.byLoginID[loginID]
	if !ok {
		return memberapi.ActiveMember{}, memberapi.ErrMemberNotFound
	}
	return m, nil
}

func (f *fakeLookup) FindActiveByEmail(context.Context, string) (memberapi.ActiveMember, error) {
	panic("이메일 입력은 대상 찾기에서 조회하지 않는다(BR-30)")
}

type fakeLocker struct {
	err    error
	locked []uuid.UUID
}

var _ memberapi.ActiveLocker = (*fakeLocker)(nil)

func (f *fakeLocker) LockActiveShared(_ context.Context, id uuid.UUID) error {
	f.locked = append(f.locked, id)
	return f.err
}

func TestMembers_BR30_FindActiveByLoginIDPassesInputUnchanged(t *testing.T) {
	id := uuid.NewV7()
	lookup := &fakeLookup{byLoginID: map[string]memberapi.ActiveMember{
		"kim01": {MemberID: id, LoginID: "kim01", DisplayName: "김철수"},
	}}
	m := member.NewMembers(lookup, &fakeLocker{})

	got, err := m.FindActiveByLoginID(context.Background(), "kim01")
	if err != nil {
		t.Fatal(err)
	}
	if got != (app.ActiveMember{ID: id, LoginID: "kim01", DisplayName: "김철수"}) {
		t.Errorf("결과 = %+v", got)
	}

	// 부분 일치·대소문자·공백·이메일 모양은 가공 없이 파사드에 넘기고, 파사드가 못 찾으면 모두 같은 ErrMemberNotFound다.
	for _, in := range []string{"kim", "KIM01", " kim01", "kim01@example.com", ""} {
		_, err := m.FindActiveByLoginID(context.Background(), in)
		if !errors.Is(err, app.ErrMemberNotFound) {
			t.Errorf("FindActiveByLoginID(%q) 오류 = %v, 기대 ErrMemberNotFound", in, err)
		}
	}
	want := []string{"kim01", "kim", "KIM01", " kim01", "kim01@example.com", ""}
	if !slices.Equal(lookup.findInputs, want) {
		t.Errorf("파사드에 넘긴 입력 = %q, 기대 %q(가공 금지)", lookup.findInputs, want)
	}
}

func TestMembers_BR30_UnexpectedLookupErrorIsNotMemberNotFound(t *testing.T) {
	boom := errors.New("boom")
	m := member.NewMembers(&fakeLookup{findErr: boom}, &fakeLocker{})
	_, err := m.FindActiveByLoginID(context.Background(), "kim01")
	if !errors.Is(err, boom) || errors.Is(err, app.ErrMemberNotFound) {
		t.Errorf("오류 = %v, 기대 boom(ErrMemberNotFound 아님)", err)
	}
}

func TestMembers_BR07_BR30_LockActiveSharedMapsNotFound(t *testing.T) {
	id := uuid.NewV7()
	boom := errors.New("boom")
	cases := []struct {
		name    string
		locker  *fakeLocker
		wantErr error
		notIs   error
	}{
		{"활성 회원", &fakeLocker{}, nil, nil},
		{"없음·인증 대기·탈퇴", &fakeLocker{err: memberapi.ErrMemberNotFound}, app.ErrMemberNotFound, nil},
		{"그 밖의 오류", &fakeLocker{err: boom}, boom, app.ErrMemberNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := member.NewMembers(&fakeLookup{}, c.locker).LockActiveShared(context.Background(), id)
			if c.wantErr == nil {
				if err != nil {
					t.Fatalf("오류 = %v", err)
				}
			} else if !errors.Is(err, c.wantErr) {
				t.Fatalf("오류 = %v, 기대 %v", err, c.wantErr)
			}
			if c.notIs != nil && errors.Is(err, c.notIs) {
				t.Errorf("오류 %v가 %v로 바뀌면 안 된다", err, c.notIs)
			}
			if !slices.Equal(c.locker.locked, []uuid.UUID{id}) {
				t.Errorf("잠근 회원 = %v, 기대 [%v]", c.locker.locked, id)
			}
		})
	}
}

func TestMembers_BR07_DisplayNamesKeepWithdrawnAndSkipEmptyInput(t *testing.T) {
	a, w, none := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	lookup := &fakeLookup{names: map[uuid.UUID]memberapi.MemberName{
		a: {MemberID: a, DisplayName: "김철수"},
		w: {MemberID: w, Withdrawn: true},
	}}
	m := member.NewMembers(lookup, &fakeLocker{})

	got, err := m.DisplayNames(context.Background(), []uuid.UUID{a, w, none})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[a] != (app.MemberName{DisplayName: "김철수"}) || got[w] != (app.MemberName{Withdrawn: true}) {
		t.Errorf("표시 이름 = %+v", got)
	}

	empty, err := m.DisplayNames(context.Background(), nil)
	if err != nil || len(empty) != 0 || lookup.nameCalls != 1 {
		t.Errorf("빈 입력: 결과 %v, 오류 %v, 파사드 호출 %d회(기대 0회 추가)", empty, err, lookup.nameCalls)
	}

	boom := errors.New("boom")
	if _, err := member.NewMembers(&fakeLookup{namesErr: boom}, &fakeLocker{}).DisplayNames(context.Background(), []uuid.UUID{a}); !errors.Is(err, boom) {
		t.Errorf("오류 = %v, 기대 boom", err)
	}
}
