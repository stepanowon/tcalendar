// 공유 범위 빈 구현 단위 시험(BE-25). 기대 동작은 도메인 BR-40, BR-41, 아키텍처 5.3절, DEP-03, Q-90에서 옮겼다.
package app_test

import (
	"context"
	"testing"
	"uuid"

	"tcalendar/backend/internal/schedule/app"
)

func TestNoShareScope_BR40_BR41_ReturnsNoScopes(t *testing.T) {
	var provider app.ShareScopeProvider = app.NoShareScope{}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	cases := []struct {
		name   string
		ctx    context.Context
		viewer uuid.UUID
	}{
		{"보통 회원", context.Background(), uuid.NewV7()},
		{"영 UUID", context.Background(), uuid.Nil()},
		{"취소된 ctx에서도 저장소를 건드리지 않으므로 같은 결과", canceled, uuid.NewV7()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := provider.ActiveScopes(c.ctx, c.viewer)
			if err != nil {
				t.Fatalf("ActiveScopes 오류: %v", err)
			}
			if len(got) != 0 {
				t.Errorf("공유 범위 = %+v, 기대 없음(보는 회원은 자기 일정만 본다)", got)
			}
		})
	}
}

func TestNoShareScope_Q90_ZeroValueIsUsable(t *testing.T) {
	// 조립 루트가 값으로도 포인터로도 쓸 수 있다. 요청마다 호출해도 상태가 없다.
	providers := []app.ShareScopeProvider{app.NoShareScope{}, &app.NoShareScope{}}
	for i, p := range providers {
		for range 3 {
			if got, err := p.ActiveScopes(context.Background(), uuid.NewV7()); err != nil || len(got) != 0 {
				t.Errorf("제공자 %d: ActiveScopes = %v, %v", i, got, err)
			}
		}
	}
}
