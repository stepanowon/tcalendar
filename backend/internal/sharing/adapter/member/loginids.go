package member

import (
	"context"
	"fmt"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/sharing/app"
)

var _ app.LoginIDs = (*LoginIDs)(nil)

// LoginIDs는 app.LoginIDs의 member/api 구현이다(공유 중 관계의 요청자 식별자, Q-89, EP-70).
type LoginIDs struct{ reader memberapi.LoginIDReader }

// NewLoginIDs는 회원 파사드로 로그인 식별자 포트를 만든다.
func NewLoginIDs(reader memberapi.LoginIDReader) *LoginIDs { return &LoginIDs{reader: reader} }

// LoginIDsOf는 회원별 로그인 식별자다. 없는 ID와 탈퇴한 회원은 결과에 없다.
func (l *LoginIDs) LoginIDsOf(ctx context.Context, memberIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	if len(memberIDs) == 0 {
		return map[uuid.UUID]string{}, nil
	}
	got, err := l.reader.LoginIDsOf(ctx, memberIDs)
	if err != nil {
		return nil, fmt.Errorf("sharing login ids: %w", err)
	}
	return got, nil
}
