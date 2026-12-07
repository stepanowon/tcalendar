package member_test

// 로그인 식별자 포트의 member/api 구현 단위 시험(BE-37, Q-89, EP-70 giving[].requester.loginId).

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"tcalendar/backend/internal/sharing/adapter/member"
)

type fakeLoginReader struct {
	got   map[uuid.UUID]string
	err   error
	calls int
}

func (f *fakeLoginReader) LoginIDsOf(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		if v, ok := f.got[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

func TestLoginIDs_Q89_PassesThroughAndSkipsEmpty(t *testing.T) {
	bob, gone := uuid.NewV7(), uuid.NewV7()
	r := &fakeLoginReader{got: map[uuid.UUID]string{bob: "bob_b"}}
	l := member.NewLoginIDs(r)

	got, err := l.LoginIDsOf(context.Background(), []uuid.UUID{bob, gone})
	if err != nil || len(got) != 1 || got[bob] != "bob_b" {
		t.Fatalf("got %v, %v", got, err)
	}
	empty, err := l.LoginIDsOf(context.Background(), nil)
	if err != nil || len(empty) != 0 || r.calls != 1 {
		t.Fatalf("empty input must not call the facade: %v %v calls=%d", empty, err, r.calls)
	}
	r.err = errors.New("db down")
	if _, err := l.LoginIDsOf(context.Background(), []uuid.UUID{bob}); !errors.Is(err, r.err) {
		t.Fatalf("want wrapped error, got %v", err)
	}
}
