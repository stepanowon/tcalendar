package api_test

// 회원 조회 파사드 시험(아키텍처 5.3·5.4절, BR-04, BR-07, BR-30, BR-52, Q-89, Q-136).

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
)

type facadeMembers struct {
	byID   map[uuid.UUID]domain.Member
	err    error
	calls  int
	locked []uuid.UUID
}

func (f *facadeMembers) get(id uuid.UUID) (domain.Member, error) {
	f.calls++
	if f.err != nil {
		return domain.Member{}, f.err
	}
	m, ok := f.byID[id]
	if !ok {
		return domain.Member{}, app.ErrNotFound
	}
	return m, nil
}

func (f *facadeMembers) ByID(_ context.Context, id uuid.UUID) (domain.Member, error) {
	return f.get(id)
}

func (f *facadeMembers) ByLoginID(_ context.Context, l domain.LoginID) (domain.Member, error) {
	if f.err != nil {
		return domain.Member{}, f.err
	}
	for _, m := range f.byID {
		if m.LoginID == l {
			return m, nil
		}
	}
	return domain.Member{}, app.ErrNotFound
}

func (f *facadeMembers) ActiveByEmail(_ context.Context, e domain.Email) (domain.Member, error) {
	if f.err != nil {
		return domain.Member{}, f.err
	}
	for _, m := range f.byID {
		if m.Status == domain.StatusActive && m.Email.Key() == e.Key() {
			return m, nil
		}
	}
	return domain.Member{}, app.ErrNotFound
}

func (f *facadeMembers) LockShared(_ context.Context, id uuid.UUID) (domain.Member, error) {
	f.locked = append(f.locked, id)
	return f.get(id)
}

func mustMember(t *testing.T, login, email, name, tz string, status domain.MemberStatus) domain.Member {
	t.Helper()
	l, err := domain.NewLoginID(login)
	if err != nil {
		t.Fatal(err)
	}
	e, err := domain.NewEmail(email)
	if err != nil {
		t.Fatal(err)
	}
	n, err := domain.NewDisplayName(name)
	if err != nil {
		t.Fatal(err)
	}
	m := domain.Member{ID: uuid.NewV7(), LoginID: l, Email: e, DisplayName: n, TimeZone: tz, Status: status}
	if status == domain.StatusWithdrawn {
		m = domain.Member{ID: m.ID, LoginID: l, Status: status}
	}
	return m
}

func fixture(t *testing.T) (*facadeMembers, domain.Member, domain.Member, domain.Member) {
	active := mustMember(t, "alice01", "Alice@Example.com", "앨리스", "America/New_York", domain.StatusActive)
	pending := mustMember(t, "bob01", "bob@example.com", "밥", "Asia/Seoul", domain.StatusPendingVerification)
	gone := mustMember(t, "carol01", "carol@example.com", "캐럴", "UTC", domain.StatusWithdrawn)
	return &facadeMembers{byID: map[uuid.UUID]domain.Member{active.ID: active, pending.ID: pending, gone.ID: gone}}, active, pending, gone
}

func TestFacade_BR04_Q136_TimeZoneOf(t *testing.T) {
	ms, active, _, gone := fixture(t)
	f := api.NewFacade(ms)
	ctx := context.Background()

	got, err := f.TimeZoneOf(ctx, active.ID)
	if err != nil || got.Name != "America/New_York" || got.Location.String() != "America/New_York" {
		t.Fatalf("active: %+v %v", got, err)
	}
	if _, err := f.TimeZoneOf(ctx, gone.ID); !errors.Is(err, api.ErrMemberNotFound) {
		t.Fatalf("withdrawn: %v", err)
	}
	if _, err := f.TimeZoneOf(ctx, uuid.NewV7()); !errors.Is(err, api.ErrMemberNotFound) {
		t.Fatalf("missing: %v", err)
	}

	// 읽지 못하는 이름은 Location이 UTC다(Q-136).
	bad := active
	bad.ID, bad.TimeZone = uuid.NewV7(), "Mars/Olympus"
	ms.byID[bad.ID] = bad
	got, err = f.TimeZoneOf(ctx, bad.ID)
	if err != nil || got.Name != "Mars/Olympus" || got.Location.String() != "UTC" {
		t.Fatalf("unreadable: %+v %v", got, err)
	}

	ms.err = errors.New("db down")
	if _, err := f.TimeZoneOf(ctx, active.ID); err == nil || errors.Is(err, api.ErrMemberNotFound) {
		t.Fatalf("infra error must not be not-found: %v", err)
	}
}

func TestFacade_BR07_DisplayNames(t *testing.T) {
	ms, active, pending, gone := fixture(t)
	f := api.NewFacade(ms)
	missing := uuid.NewV7()

	got, err := f.DisplayNames(context.Background(), []uuid.UUID{active.ID, gone.ID, missing, active.ID, pending.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 entries, got %+v", got)
	}
	if got[active.ID] != (api.MemberName{MemberID: active.ID, DisplayName: "앨리스"}) {
		t.Errorf("active: %+v", got[active.ID])
	}
	if got[gone.ID] != (api.MemberName{MemberID: gone.ID, Withdrawn: true}) {
		t.Errorf("withdrawn: %+v", got[gone.ID])
	}
	if _, ok := got[missing]; ok {
		t.Error("missing id must be absent")
	}
	if ms.calls != 4 {
		t.Errorf("duplicate ids must be read once: calls=%d", ms.calls)
	}

	ms.err = errors.New("db down")
	if _, err := f.DisplayNames(context.Background(), []uuid.UUID{active.ID}); err == nil {
		t.Fatal("want error")
	}
}

func TestFacade_BR30_Q89_FindActiveByLoginID(t *testing.T) {
	ms, active, _, _ := fixture(t)
	f := api.NewFacade(ms)
	ctx := context.Background()

	got, err := f.FindActiveByLoginID(ctx, "alice01")
	if err != nil || got != (api.ActiveMember{MemberID: active.ID, LoginID: "alice01", DisplayName: "앨리스"}) {
		t.Fatalf("active: %+v %v", got, err)
	}
	for _, in := range []string{"bob01", "carol01", "nobody", "Alice01", "a", ""} {
		if _, err := f.FindActiveByLoginID(ctx, in); !errors.Is(err, api.ErrMemberNotFound) {
			t.Errorf("%q: want ErrMemberNotFound, got %v", in, err)
		}
	}
	ms.err = errors.New("db down")
	if _, err := f.FindActiveByLoginID(ctx, "alice01"); err == nil || errors.Is(err, api.ErrMemberNotFound) {
		t.Fatalf("infra: %v", err)
	}
}

func TestFacade_BR52_FindActiveByEmail(t *testing.T) {
	ms, active, _, _ := fixture(t)
	f := api.NewFacade(ms)
	ctx := context.Background()

	got, err := f.FindActiveByEmail(ctx, "alice@EXAMPLE.com")
	if err != nil || got.MemberID != active.ID {
		t.Fatalf("case-insensitive: %+v %v", got, err)
	}
	for _, in := range []string{"bob@example.com", "carol@example.com", "x@example.com", "not-an-email"} {
		if _, err := f.FindActiveByEmail(ctx, in); !errors.Is(err, api.ErrMemberNotFound) {
			t.Errorf("%q: want ErrMemberNotFound, got %v", in, err)
		}
	}
	ms.err = errors.New("db down")
	if _, err := f.FindActiveByEmail(ctx, "alice@example.com"); err == nil || errors.Is(err, api.ErrMemberNotFound) {
		t.Fatalf("infra: %v", err)
	}
}

func TestFacade_BR30_LockActiveShared(t *testing.T) {
	ms, active, pending, gone := fixture(t)
	f := api.NewFacade(ms)
	ctx := context.Background()

	if err := f.LockActiveShared(ctx, active.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{pending.ID, gone.ID, uuid.NewV7()} {
		if err := f.LockActiveShared(ctx, id); !errors.Is(err, api.ErrMemberNotFound) {
			t.Errorf("want ErrMemberNotFound, got %v", err)
		}
	}
	if len(ms.locked) != 4 {
		t.Errorf("every call must take the share lock: %d", len(ms.locked))
	}
	ms.err = errors.New("db down")
	if err := f.LockActiveShared(ctx, active.ID); err == nil || errors.Is(err, api.ErrMemberNotFound) {
		t.Fatalf("infra: %v", err)
	}
}

func TestFacade_Q89_LoginIDsOf(t *testing.T) {
	ms, active, pending, gone := fixture(t)
	f := api.NewFacade(ms)
	missing := uuid.NewV7()

	got, err := f.LoginIDsOf(context.Background(), []uuid.UUID{active.ID, pending.ID, gone.ID, missing, active.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[active.ID] != "alice01" || got[pending.ID] != "bob01" {
		t.Fatalf("got %v", got)
	}
	if _, ok := got[gone.ID]; ok {
		t.Error("withdrawn member must be absent")
	}
	if ms.calls != 4 {
		t.Errorf("duplicate ids must be read once: calls=%d", ms.calls)
	}
	ms.err = errors.New("db down")
	if _, err := f.LoginIDsOf(context.Background(), []uuid.UUID{active.ID}); err == nil {
		t.Fatal("want error")
	}
}
