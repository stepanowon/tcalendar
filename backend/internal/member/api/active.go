package api

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
)

// ActiveTx는 읽기 1회를 트랜잭션 1개로 실행하는 포트다. 구현은 platform/db.TxManager다.
type ActiveTx interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// ActiveMembers는 회원을 기본 키로 읽는 포트다. 구현은 member/adapter/postgres의 회원 저장소다.
type ActiveMembers interface {
	ByID(ctx context.Context, id uuid.UUID) (domain.Member, error)
}

// MemberActive는 회원이 활성인지 돌려준다. 인증 미들웨어(platform/auth.MemberActiveFunc)에 주입한다.
type MemberActive func(ctx context.Context, memberID uuid.UUID) (bool, error)

// NewMemberActive는 매 요청 회원 상태를 기본 키로 조회하는 함수를 만든다(NFR-25, FR-07, 아키텍처 7.1절).
// 인증 미들웨어는 유스케이스 트랜잭션 밖에서 실행되므로 조회 1회마다 짧은 트랜잭션을 연다.
// 회원이 없거나 인증 대기·탈퇴 상태면 (false, nil)이다. 사유는 구분하지 않는다.
func NewMemberActive(tx ActiveTx, members ActiveMembers) MemberActive {
	return func(ctx context.Context, memberID uuid.UUID) (bool, error) {
		active := false
		err := tx.InTx(ctx, func(ctx context.Context) error {
			m, err := members.ByID(ctx, memberID)
			if errors.Is(err, app.ErrNotFound) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("get member: %w", err)
			}
			active = m.CanLogin()
			return nil
		})
		if err != nil {
			return false, err
		}
		return active, nil
	}
}
