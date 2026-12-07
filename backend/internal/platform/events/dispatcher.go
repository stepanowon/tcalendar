package events

import (
	"context"
	"fmt"
	"reflect"
	"sync"
)

type subscriber struct {
	name string
	fn   func(ctx context.Context, event any) error
}

// Dispatcher는 프로세스 내 동기 이벤트 디스패처다(ADR-08).
// 구독자는 조립 루트에서 등록한 순서대로, 발행한 고루틴에서, 발행자의 ctx(= 같은 트랜잭션)로 실행한다.
// Dispatcher는 트랜잭션을 시작하지 않는다. 구독자 오류는 발행자에게 돌려주고 되돌림은 호출자의 InTx가 한다(DEP-05).
type Dispatcher struct {
	mu   sync.RWMutex
	subs map[reflect.Type][]subscriber
}

// NewDispatcher는 빈 디스패처를 만든다.
func NewDispatcher() *Dispatcher {
	return &Dispatcher{subs: make(map[reflect.Type][]subscriber)}
}

// Subscribe는 이벤트 타입 E의 구독자를 등록 순서대로 추가한다. name은 오류 메시지에 쓴다.
// 조립 루트에서만 호출한다.
func Subscribe[E any](d *Dispatcher, name string, fn func(ctx context.Context, e E) error) {
	t := reflect.TypeFor[E]()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.subs[t] = append(d.subs[t], subscriber{
		name: name,
		fn: func(ctx context.Context, event any) error {
			return fn(ctx, event.(E))
		},
	})
}

// Publish는 event의 구체 타입에 등록된 구독자를 등록 순서대로 실행한다.
// 첫 오류에서 멈추고 `event <타입> subscriber <이름>: <원 오류>`로 감싸 돌려준다(errors.Is로 원 오류 확인 가능).
// 구독자가 없으면 nil이다.
func (d *Dispatcher) Publish(ctx context.Context, event any) error {
	d.mu.RLock()
	subs := d.subs[reflect.TypeOf(event)]
	d.mu.RUnlock()
	for _, s := range subs {
		if err := s.fn(ctx, event); err != nil {
			return fmt.Errorf("event %T subscriber %s: %w", event, s.name, err)
		}
	}
	return nil
}
