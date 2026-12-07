// 이벤트 디스패처 단위 시험(BE-06, ADR-08, 아키텍처 5.4절).
package events_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"tcalendar/backend/internal/platform/events"
)

type memberRegistered struct{ ID string }

type otherEvent struct{ N int }

func TestPublish_ADR08_RunsSubscribersInRegistrationOrder(t *testing.T) {
	d := events.NewDispatcher()
	var calls []string
	for _, name := range []string{"first", "second", "third"} {
		events.Subscribe(d, name, func(_ context.Context, _ memberRegistered) error {
			calls = append(calls, name)
			return nil
		})
	}
	if err := d.Publish(context.Background(), memberRegistered{ID: "m1"}); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if want := []string{"first", "second", "third"}; !slices.Equal(calls, want) {
		t.Fatalf("호출 순서 = %v, want %v", calls, want)
	}
}

func TestPublish_ADR08_PassesEventValueAndContext(t *testing.T) {
	type ctxKey struct{}
	d := events.NewDispatcher()
	var got memberRegistered
	var val any
	events.Subscribe(d, "capture", func(ctx context.Context, e memberRegistered) error {
		got, val = e, ctx.Value(ctxKey{})
		return nil
	})
	ctx := context.WithValue(context.Background(), ctxKey{}, "v")
	if err := d.Publish(ctx, memberRegistered{ID: "m1"}); err != nil {
		t.Fatal(err)
	}
	if got.ID != "m1" || val != "v" {
		t.Fatalf("event=%+v ctxValue=%v", got, val)
	}
}

func TestPublish_ADR08_StopsAtFirstErrorAndWraps(t *testing.T) {
	boom := errors.New("boom")
	d := events.NewDispatcher()
	var calls []string
	events.Subscribe(d, "a", func(context.Context, memberRegistered) error {
		calls = append(calls, "a")
		return nil
	})
	events.Subscribe(d, "b", func(context.Context, memberRegistered) error {
		calls = append(calls, "b")
		return fmt.Errorf("구독자 실패: %w", boom)
	})
	events.Subscribe(d, "c", func(context.Context, memberRegistered) error {
		calls = append(calls, "c")
		return nil
	})
	err := d.Publish(context.Background(), memberRegistered{})
	if err == nil {
		t.Fatal("오류가 없다")
	}
	if !errors.Is(err, boom) {
		t.Fatalf("errors.Is(err, boom) = false, err=%v", err)
	}
	if want := []string{"a", "b"}; !slices.Equal(calls, want) {
		t.Fatalf("호출 = %v, want %v (오류 뒤 구독자는 호출하지 않는다)", calls, want)
	}
}

func TestPublish_ADR08_NoSubscribersReturnsNil(t *testing.T) {
	d := events.NewDispatcher()
	if err := d.Publish(context.Background(), memberRegistered{}); err != nil {
		t.Fatalf("구독자 없음 = %v, want nil", err)
	}
}

func TestPublish_ADR08_OnlySubscribersOfSameTypeRun(t *testing.T) {
	d := events.NewDispatcher()
	var member, other int
	events.Subscribe(d, "member", func(context.Context, memberRegistered) error { member++; return nil })
	events.Subscribe(d, "other", func(context.Context, otherEvent) error { other++; return nil })

	if err := d.Publish(context.Background(), otherEvent{N: 1}); err != nil {
		t.Fatal(err)
	}
	if member != 0 || other != 1 {
		t.Fatalf("member=%d other=%d, want 0/1", member, other)
	}
	// 값 타입과 포인터 타입은 다른 이벤트다.
	if err := d.Publish(context.Background(), &otherEvent{N: 2}); err != nil {
		t.Fatal(err)
	}
	if other != 1 {
		t.Fatalf("포인터 이벤트가 값 구독자를 호출했다: other=%d", other)
	}
}

func TestPublish_ADR08_SameSubscriberRunsForEachPublish(t *testing.T) {
	d := events.NewDispatcher()
	n := 0
	events.Subscribe(d, "count", func(context.Context, otherEvent) error { n++; return nil })
	for i := 0; i < 3; i++ {
		if err := d.Publish(context.Background(), otherEvent{N: i}); err != nil {
			t.Fatal(err)
		}
	}
	if n != 3 {
		t.Fatalf("n = %d, want 3", n)
	}
}
