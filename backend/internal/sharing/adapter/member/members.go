// Package member는 sharing app의 회원 조회 포트를 member/api 파사드로 구현한다(DEP-03, 아키텍처 5.3·5.4절).
package member

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/sharing/app"
)

var _ app.Members = (*Members)(nil)

// Members는 app.Members의 member/api 구현이다.
type Members struct {
	lookup memberapi.Lookup
	locker memberapi.ActiveLocker
}

// NewMembers는 회원 조회·잠금 파사드로 회원 포트를 만든다. 두 파사드를 한 구현이 함께 맡아도 된다.
func NewMembers(lookup memberapi.Lookup, locker memberapi.ActiveLocker) *Members {
	return &Members{lookup: lookup, locker: locker}
}

// FindActiveByLoginID는 로그인 식별자가 정확히 같은 활성 회원을 찾는다. 입력을 가공하지 않고 넘긴다(BR-30).
func (m *Members) FindActiveByLoginID(ctx context.Context, loginID string) (app.ActiveMember, error) {
	found, err := m.lookup.FindActiveByLoginID(ctx, loginID)
	if errors.Is(err, memberapi.ErrMemberNotFound) {
		return app.ActiveMember{}, fmt.Errorf("find active member: %w", app.ErrMemberNotFound)
	}
	if err != nil {
		return app.ActiveMember{}, fmt.Errorf("find active member: %w", err)
	}
	return app.ActiveMember{ID: found.MemberID, LoginID: found.LoginID, DisplayName: found.DisplayName}, nil
}

// LockActiveShared는 상대 회원 행에 FOR SHARE를 걸고 활성인지 확인한다.
func (m *Members) LockActiveShared(ctx context.Context, memberID uuid.UUID) error {
	err := m.locker.LockActiveShared(ctx, memberID)
	if errors.Is(err, memberapi.ErrMemberNotFound) {
		return fmt.Errorf("lock active member: %w", app.ErrMemberNotFound)
	}
	if err != nil {
		return fmt.Errorf("lock active member: %w", err)
	}
	return nil
}

// DisplayNames는 여러 회원의 표시 이름이다. 없는 ID는 결과에 없다.
func (m *Members) DisplayNames(ctx context.Context, memberIDs []uuid.UUID) (map[uuid.UUID]app.MemberName, error) {
	if len(memberIDs) == 0 {
		return map[uuid.UUID]app.MemberName{}, nil
	}
	names, err := m.lookup.DisplayNames(ctx, memberIDs)
	if err != nil {
		return nil, fmt.Errorf("member display names: %w", err)
	}
	out := make(map[uuid.UUID]app.MemberName, len(names))
	for id, n := range names {
		out[id] = app.MemberName{DisplayName: n.DisplayName, Withdrawn: n.Withdrawn}
	}
	return out, nil
}
