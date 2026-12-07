package app

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/sharing/domain"
)

// ErrShareNotFound는 공유 관계가 없거나 내가 그 역할(공유 취소는 공유자, 공유 해제는 요청자)이 아니다(404). 구분하지 않는다(Q-94, AC-65).
var ErrShareNotFound error = domain.NewRuleError("SHARE_NOT_FOUND", kindNotFound, "share not found")

// LoginIDs는 회원의 로그인 식별자를 읽는 선택 포트다. 공유 중 관계의 요청자에게만 로그인 식별자를 보인다(Q-89, EP-70 giving[]).
// 회원 파사드가 아직 ID로 식별자를 주지 않아 nil이면 loginId가 null이다.
type LoginIDs interface {
	// LoginIDsOf는 회원별 로그인 식별자다. 없는 ID는 결과에 없다.
	LoginIDsOf(ctx context.Context, memberIDs []uuid.UUID) (map[uuid.UUID]string, error)
}

// SharesDeps는 ShareService의 의존이다. LoginIDs는 nil이어도 된다.
type SharesDeps struct {
	Tx         RequestTxRunner
	Shares     Shares
	Members    Members
	Categories SharerCategories
	Zones      TimeZones
	Clock      Clock
	LoginIDs   LoginIDs
}

// ShareService는 공유 관계 조회·공유 취소·공유 해제 유스케이스(UC-19, UC-20)다.
type ShareService struct{ d SharesDeps }

// NewShares는 서비스를 만든다.
func NewShares(deps SharesDeps) *ShareService { return &ShareService{d: deps} }

// MemberRef는 관계의 상대 회원 표시용 값이다. 탈퇴한 회원이면 DisplayName이 nil이고 Withdrawn이 true다(BR-07).
// LoginID는 공유 중 관계의 요청자에게만 값이 있다(Q-89). 이메일과 회원 ID는 담지 않는다(BR-08).
type MemberRef struct {
	DisplayName *string
	LoginID     *string
	Withdrawn   bool
}

// ScopeCategory는 관계 범위의 카테고리다. Initial은 공유자 자신의 화면(giving)에서만 응답에 싣는다.
// 공유받는 카테고리는 이니셜을 보이지 않는다(BR-17).
type ScopeCategory struct {
	ID      uuid.UUID
	Name    string
	Initial string
}

// ReceivingShare는 공유받는 중인 관계다(내가 요청자, ACTIVE).
type ReceivingShare struct {
	ShareID uuid.UUID
	Sharer  MemberRef
	Scope   []ScopeCategory
}

// GivingShare는 공유 중인 관계다(내가 공유자, ACTIVE).
type GivingShare struct {
	ShareID   uuid.UUID
	Requester MemberRef
	Scope     []ScopeCategory
}

// RevokedShare는 철회 기록이다(내가 요청자, REVOKED). 시각은 UTC다.
type RevokedShare struct {
	ShareID      uuid.UUID
	Sharer       MemberRef
	RevokedAt    time.Time
	RevokeReason domain.RevokeReason
}

// ShareOverview는 EP-70의 세 영역이다. 세 목록 모두 nil이 아니다. Zone은 보는 회원의 시간대다.
type ShareOverview struct {
	Receiving []ReceivingShare
	Giving    []GivingShare
	Revoked   []RevokedShare
	Zone      Zone
}

// Overview는 공유받는 중·공유 중·철회 기록을 한 번에 돌려준다(UC-19, UC-20, EP-70, BR-46).
// 관계는 생성 최신순, 철회 기록은 철회 최신순이다(Q-174). 철회 기록은 요청자만 보므로 공유자에게는 비어 있다(Q-89, Q-213).
func (s *ShareService) Overview(ctx context.Context, me uuid.UUID) (ShareOverview, error) {
	var out ShareOverview
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		receiving, err := s.d.Shares.ActiveByRequester(ctx, me)
		if err != nil {
			return fmt.Errorf("list receiving shares: %w", err)
		}
		giving, err := s.d.Shares.ActiveBySharer(ctx, me)
		if err != nil {
			return fmt.Errorf("list giving shares: %w", err)
		}
		revoked, err := s.d.Shares.RevokedByRequester(ctx, me)
		if err != nil {
			return fmt.Errorf("list revoked shares: %w", err)
		}
		names, err := s.names(ctx, receiving, giving, revoked)
		if err != nil {
			return err
		}
		logins, err := s.loginIDs(ctx, giving)
		if err != nil {
			return err
		}
		zone, err := s.d.Zones.ZoneOf(ctx, me)
		if err != nil {
			return fmt.Errorf("member zone: %w", err)
		}

		out = ShareOverview{
			Receiving: make([]ReceivingShare, 0, len(receiving)),
			Giving:    make([]GivingShare, 0, len(giving)),
			Revoked:   make([]RevokedShare, 0, len(revoked)),
			Zone:      zone,
		}
		catsOf := map[uuid.UUID][]Category{}
		for _, sh := range receiving {
			scope, err := s.scope(ctx, catsOf, sh.SharerID, sh.Scope)
			if err != nil {
				return err
			}
			out.Receiving = append(out.Receiving, ReceivingShare{ShareID: sh.ID, Sharer: memberRef(names, sh.SharerID, nil), Scope: scope})
		}
		for _, sh := range giving {
			scope, err := s.scope(ctx, catsOf, me, sh.Scope)
			if err != nil {
				return err
			}
			var login *string
			if l, ok := logins[sh.RequesterID]; ok {
				login = &l
			}
			out.Giving = append(out.Giving, GivingShare{ShareID: sh.ID, Requester: memberRef(names, sh.RequesterID, login), Scope: scope})
		}
		for _, sh := range revoked {
			if sh.RevokedAt == nil || sh.RevokeReason == nil {
				return fmt.Errorf("revoked share %s has no revoke record", sh.ID)
			}
			out.Revoked = append(out.Revoked, RevokedShare{
				ShareID: sh.ID, Sharer: memberRef(names, sh.SharerID, nil),
				RevokedAt: sh.RevokedAt.UTC(), RevokeReason: *sh.RevokeReason,
			})
		}
		return nil
	})
	return out, err
}

// names는 세 목록의 상대 회원 표시 이름을 한 번에 읽는다.
func (s *ShareService) names(ctx context.Context, receiving, giving, revoked []domain.Share) (map[uuid.UUID]MemberName, error) {
	seen := map[uuid.UUID]struct{}{}
	var ids []uuid.UUID
	add := func(id uuid.UUID) {
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	for _, sh := range receiving {
		add(sh.SharerID)
	}
	for _, sh := range giving {
		add(sh.RequesterID)
	}
	for _, sh := range revoked {
		add(sh.SharerID)
	}
	if len(ids) == 0 {
		return map[uuid.UUID]MemberName{}, nil
	}
	names, err := s.d.Members.DisplayNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("share counterpart display names: %w", err)
	}
	return names, nil
}

// loginIDs는 공유 중 관계의 요청자 로그인 식별자를 읽는다. 포트가 없으면 비어 있다.
func (s *ShareService) loginIDs(ctx context.Context, giving []domain.Share) (map[uuid.UUID]string, error) {
	if s.d.LoginIDs == nil || len(giving) == 0 {
		return map[uuid.UUID]string{}, nil
	}
	ids := make([]uuid.UUID, 0, len(giving))
	for _, sh := range giving {
		ids = append(ids, sh.RequesterID)
	}
	out, err := s.d.LoginIDs.LoginIDsOf(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("share requester login ids: %w", err)
	}
	return out, nil
}

// scope는 범위의 카테고리 ID를 이름으로 바꾼다. 소유자별 카테고리를 한 번만 읽고, 목록 순서('기본' 먼저)를 따른다.
func (s *ShareService) scope(ctx context.Context, cache map[uuid.UUID][]Category,
	owner uuid.UUID, scope domain.ShareScope) ([]ScopeCategory, error) {
	list, ok := cache[owner]
	if !ok {
		var err error
		if list, err = s.d.Categories.ListOwned(ctx, owner); err != nil {
			return nil, fmt.Errorf("list scope categories: %w", err)
		}
		cache[owner] = list
	}
	out := make([]ScopeCategory, 0, scope.Len())
	for _, c := range list {
		if scope.Contains(c.ID) {
			out = append(out, ScopeCategory{ID: c.ID, Name: c.Name, Initial: c.Initial})
		}
	}
	return out, nil
}

// memberRef는 상대 회원을 응답용 값으로 바꾼다. 이름을 못 읽은 회원(없는 ID)은 탈퇴한 회원처럼 보인다(BR-07).
func memberRef(names map[uuid.UUID]MemberName, id uuid.UUID, login *string) MemberRef {
	n, ok := names[id]
	if !ok || n.Withdrawn {
		return MemberRef{Withdrawn: true}
	}
	name := n.DisplayName
	return MemberRef{DisplayName: &name, LoginID: login}
}

// Cancel은 공유자가 공유를 취소한다(UC-19, EP-71, BR-44). 요청자 동의 없이 즉시 SHARER_CANCELED로 철회한다.
// 관계 FOR UPDATE → 범위 삭제 → 철회 순서다(데이터 모델 9.2절). 없거나 내가 공유자가 아니면 SHARE_NOT_FOUND,
// 이미 철회됐으면 SHARE_ALREADY_REVOKED다(BR-46).
func (s *ShareService) Cancel(ctx context.Context, me, id uuid.UUID) error {
	return s.revoke(ctx, id, domain.RevokeSharerCanceled, func(ctx context.Context) (domain.Share, error) {
		return s.d.Shares.LockAsSharer(ctx, me, id)
	})
}

// Release는 요청자가 공유를 해제한다(UC-20, EP-72, BR-45). REVOKED 사유는 REQUESTER_RELEASED다.
// 없거나 내가 요청자가 아니면 SHARE_NOT_FOUND다(AC-65, Q-94).
func (s *ShareService) Release(ctx context.Context, me, id uuid.UUID) error {
	return s.revoke(ctx, id, domain.RevokeRequesterReleased, func(ctx context.Context) (domain.Share, error) {
		return s.d.Shares.LockAsRequester(ctx, me, id)
	})
}

func (s *ShareService) revoke(ctx context.Context, id uuid.UUID, reason domain.RevokeReason,
	lock func(context.Context) (domain.Share, error)) error {
	return s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		share, err := lock(ctx)
		if errors.Is(err, ErrNotFound) {
			return ErrShareNotFound
		}
		if err != nil {
			return fmt.Errorf("lock share: %w", err)
		}
		if err := share.Revoke(reason, s.d.Clock.Now()); err != nil {
			return err
		}
		if err := s.d.Shares.Revoke(ctx, share); err != nil {
			if errors.Is(err, ErrNotChanged) {
				return domain.ErrShareAlreadyRevoked
			}
			return fmt.Errorf("revoke share %s: %w", id, err)
		}
		return nil
	})
}
