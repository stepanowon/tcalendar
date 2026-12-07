package api

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
)

// FacadeMembers는 파사드가 쓰는 회원 저장소 포트다. 구현은 member/adapter/postgres의 회원 저장소다.
type FacadeMembers interface {
	ByID(ctx context.Context, id uuid.UUID) (domain.Member, error)
	ByLoginID(ctx context.Context, loginID domain.LoginID) (domain.Member, error)
	ActiveByEmail(ctx context.Context, email domain.Email) (domain.Member, error)
	LockShared(ctx context.Context, id uuid.UUID) (domain.Member, error)
}

// Facade는 Lookup과 ActiveLocker를 함께 구현한다(아키텍처 5.3·5.4절).
// 호출자의 트랜잭션 안에서 실행되며 트랜잭션을 열지 않는다(DEP-05).
type Facade struct{ members FacadeMembers }

// LoginIDReader는 회원 ID로 로그인 식별자를 읽는 파사드다. 공유 중 관계의 요청자에게만 식별자를 보이는 데 쓴다(Q-89, EP-70).
type LoginIDReader interface {
	// LoginIDsOf는 회원별 로그인 식별자다. 없는 ID와 탈퇴한 회원은 결과에 없다(BR-07).
	LoginIDsOf(ctx context.Context, memberIDs []uuid.UUID) (map[uuid.UUID]string, error)
}

var (
	_ Lookup        = (*Facade)(nil)
	_ ActiveLocker  = (*Facade)(nil)
	_ LoginIDReader = (*Facade)(nil)
)

// NewFacade는 회원 조회 파사드를 만든다.
func NewFacade(members FacadeMembers) *Facade { return &Facade{members: members} }

// notFound는 저장소의 행 없음을 ErrMemberNotFound로 바꾼다. 다른 오류는 문맥과 함께 감싼다.
func notFound(op string, err error) error {
	if errors.Is(err, app.ErrNotFound) {
		return ErrMemberNotFound
	}
	return fmt.Errorf("%s: %w", op, err)
}

// TimeZoneOf는 회원의 시간대를 돌려준다. 탈퇴한 회원은 시간대가 없으므로 ErrMemberNotFound다(BR-04, BR-07).
// 이름을 읽지 못하면 Location은 UTC다(Q-136).
func (f *Facade) TimeZoneOf(ctx context.Context, memberID uuid.UUID) (TimeZoneInfo, error) {
	m, err := f.members.ByID(ctx, memberID)
	if err != nil {
		return TimeZoneInfo{}, notFound("member time zone", err)
	}
	if m.Status == domain.StatusWithdrawn {
		return TimeZoneInfo{}, ErrMemberNotFound
	}
	return TimeZoneInfo{Name: m.TimeZone, Location: domain.LoadTimeZone(m.TimeZone)}, nil
}

// DisplayNames는 여러 회원의 표시 이름을 돌려준다. 없는 ID는 결과에 없고, 탈퇴한 회원은 Withdrawn이다(BR-07).
func (f *Facade) DisplayNames(ctx context.Context, memberIDs []uuid.UUID) (map[uuid.UUID]MemberName, error) {
	out := make(map[uuid.UUID]MemberName, len(memberIDs))
	for _, id := range memberIDs {
		if _, done := out[id]; done {
			continue
		}
		m, err := f.members.ByID(ctx, id)
		if errors.Is(err, app.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("member display names: %w", err)
		}
		if m.Status == domain.StatusWithdrawn {
			out[id] = MemberName{MemberID: id, Withdrawn: true}
			continue
		}
		out[id] = MemberName{MemberID: id, DisplayName: m.DisplayName.String()}
	}
	return out, nil
}

// LoginIDsOf는 회원별 로그인 식별자를 돌려준다. 없는 ID와 탈퇴한 회원은 결과에 없다.
func (f *Facade) LoginIDsOf(ctx context.Context, memberIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string, len(memberIDs))
	for _, id := range memberIDs {
		if _, done := out[id]; done {
			continue
		}
		m, err := f.members.ByID(ctx, id)
		if errors.Is(err, app.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("member login ids: %w", err)
		}
		if m.Status == domain.StatusWithdrawn {
			continue
		}
		out[id] = m.LoginID.String()
	}
	return out, nil
}

// FindActiveByLoginID는 식별자가 정확히 같은 활성 회원을 찾는다. 형식이 틀린 식별자도 사유 없이 ErrMemberNotFound다(BR-30, Q-89).
func (f *Facade) FindActiveByLoginID(ctx context.Context, loginID string) (ActiveMember, error) {
	id, err := domain.NewLoginID(loginID)
	if err != nil {
		return ActiveMember{}, ErrMemberNotFound
	}
	m, err := f.members.ByLoginID(ctx, id)
	if err != nil {
		return ActiveMember{}, notFound("find member by login id", err)
	}
	return activeMember(m)
}

// FindActiveByEmail은 이메일(ASCII 대소문자 무시)이 같은 활성 회원을 찾는다(BR-52).
func (f *Facade) FindActiveByEmail(ctx context.Context, email string) (ActiveMember, error) {
	e, err := domain.NewEmail(email)
	if err != nil {
		return ActiveMember{}, ErrMemberNotFound
	}
	m, err := f.members.ActiveByEmail(ctx, e)
	if err != nil {
		return ActiveMember{}, notFound("find member by email", err)
	}
	return activeMember(m)
}

// LockActiveShared는 회원 행에 FOR SHARE를 걸고 활성인지 확인한다(데이터 모델 9.1절).
func (f *Facade) LockActiveShared(ctx context.Context, memberID uuid.UUID) error {
	m, err := f.members.LockShared(ctx, memberID)
	if err != nil {
		return notFound("lock member", err)
	}
	if !m.CanLogin() {
		return ErrMemberNotFound
	}
	return nil
}

func activeMember(m domain.Member) (ActiveMember, error) {
	if !m.CanLogin() {
		return ActiveMember{}, ErrMemberNotFound
	}
	return ActiveMember{MemberID: m.ID, LoginID: m.LoginID.String(), DisplayName: m.DisplayName.String()}, nil
}
