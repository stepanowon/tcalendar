package schedule_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"uuid"

	scheduleapp "tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/sharing/adapter/schedule"
	"tcalendar/backend/internal/sharing/app"
)

// 공유 범위 제공자(ShareScopeProvider) 구현 시험(BE-39, BR-40, BR-41, Q-90, DEP-03).

type fakeScopes struct {
	out   []app.ScopeOfSharer
	err   error
	calls int
}

func (f *fakeScopes) ActiveScopesOfRequester(context.Context, uuid.UUID) ([]app.ScopeOfSharer, error) {
	f.calls++
	return f.out, f.err
}

type fakeNames struct {
	out map[uuid.UUID]app.MemberName
	err error
	got []uuid.UUID
}

func (f *fakeNames) DisplayNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]app.MemberName, error) {
	f.got = ids
	return f.out, f.err
}

func TestShareScopes_BR40_MapsScopesWithSharerNamesInGivenOrder(t *testing.T) {
	b, c := uuid.NewV7(), uuid.NewV7()
	c1, c2, c3 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	scopes := &fakeScopes{out: []app.ScopeOfSharer{
		{ShareID: uuid.NewV7(), SharerID: b, CategoryIDs: []uuid.UUID{c1, c2}},
		{ShareID: uuid.NewV7(), SharerID: c, CategoryIDs: []uuid.UUID{c3}},
	}}
	names := &fakeNames{out: map[uuid.UUID]app.MemberName{b: {DisplayName: "김민호"}, c: {DisplayName: "박수진"}}}
	p := schedule.NewShareScopes(scopes, names)

	got, err := p.ActiveScopes(context.Background(), uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].SharerID != b || got[0].SharerName != "김민호" || !slices.Equal(got[0].CategoryIDs, []uuid.UUID{c1, c2}) ||
		got[1].SharerID != c || got[1].SharerName != "박수진" || !slices.Equal(got[1].CategoryIDs, []uuid.UUID{c3}) {
		t.Fatalf("got %+v", got)
	}
	if !slices.Equal(names.got, []uuid.UUID{b, c}) {
		t.Errorf("이름 조회 대상 = %v", names.got)
	}
}

func TestShareScopes_Q90_NoCacheAndEmptyScopeSkipsNameLookup(t *testing.T) {
	scopes := &fakeScopes{}
	names := &fakeNames{err: errors.New("must not be called")}
	p := schedule.NewShareScopes(scopes, names)
	for i := 0; i < 2; i++ {
		got, err := p.ActiveScopes(context.Background(), uuid.NewV7())
		if err != nil || len(got) != 0 {
			t.Fatalf("got %v, %v", got, err)
		}
	}
	if scopes.calls != 2 {
		t.Errorf("저장소 호출 = %d, want 2(요청마다 조회, 캐시 없음)", scopes.calls)
	}
	if names.got != nil {
		t.Errorf("범위가 없으면 이름을 읽지 않는다")
	}
}

func TestShareScopes_BR07_BR47_SkipsWithdrawnMissingNameAndEmptyScope(t *testing.T) {
	ok, gone, withdrawn, empty := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	cat := uuid.NewV7()
	scopes := &fakeScopes{out: []app.ScopeOfSharer{
		{SharerID: ok, CategoryIDs: []uuid.UUID{cat}},
		{SharerID: gone, CategoryIDs: []uuid.UUID{cat}},
		{SharerID: withdrawn, CategoryIDs: []uuid.UUID{cat}},
		{SharerID: empty, CategoryIDs: nil},
	}}
	names := &fakeNames{out: map[uuid.UUID]app.MemberName{
		ok: {DisplayName: "정상"}, withdrawn: {Withdrawn: true}, empty: {DisplayName: "빈 범위"},
	}}
	got, err := schedule.NewShareScopes(scopes, names).ActiveScopes(context.Background(), uuid.NewV7())
	if err != nil || len(got) != 1 || got[0].SharerID != ok {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestShareScopes_ErrorsAreWrapped(t *testing.T) {
	boom := errors.New("db down")
	sid := uuid.NewV7()
	one := []app.ScopeOfSharer{{SharerID: sid, CategoryIDs: []uuid.UUID{uuid.NewV7()}}}
	if _, err := schedule.NewShareScopes(&fakeScopes{err: boom}, &fakeNames{}).ActiveScopes(context.Background(), uuid.NewV7()); !errors.Is(err, boom) {
		t.Errorf("범위 조회 오류 = %v", err)
	}
	if _, err := schedule.NewShareScopes(&fakeScopes{out: one}, &fakeNames{err: boom}).ActiveScopes(context.Background(), uuid.NewV7()); !errors.Is(err, boom) {
		t.Errorf("이름 조회 오류 = %v", err)
	}
}

// ShareScopes는 일정 컨텍스트가 정의한 포트의 구현이다(DEP-03 역방향).
var _ scheduleapp.ShareScopeProvider = (*schedule.ShareScopes)(nil)
