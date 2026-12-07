package api

import (
	"context"

	"uuid"
)

// ActiveLocker는 다른 컨텍스트가 회원 행에 FOR SHARE를 거는 파사드다(데이터 모델 9.1절, BR-07, BR-30).
// 다른 회원에게 영향을 주는 쓰기(공유 요청 생성, 승인) 전에 상대 회원이 활성인지 잠금과 함께 확인한다.
// 탈퇴는 자기 회원 행을 FOR UPDATE로 먼저 잠그므로 둘이 직렬화된다. 호출자의 트랜잭션 안에서 실행된다.
// Lookup과 한 구조체가 함께 구현해도 된다.
type ActiveLocker interface {
	// LockActiveShared는 회원 행에 FOR SHARE를 걸고 활성이면 nil을 돌려준다.
	// 회원이 없거나 인증 대기·탈퇴 상태이면 ErrMemberNotFound다. 사유를 구분하지 않는다(BR-30, Q-89).
	LockActiveShared(ctx context.Context, memberID uuid.UUID) error
}
