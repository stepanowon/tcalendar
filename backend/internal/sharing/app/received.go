package app

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"tcalendar/backend/internal/sharing/domain"
)

// ExpiresSoonWithin은 받은 요청 목록에서 "곧 만료"로 표시하는 남은 시간의 한계다. 이보다 적게 남으면 곧 만료다(Q-151).
const ExpiresSoonWithin = 24 * time.Hour

// 승인 결과 값(EP-65 outcome, API 전용 값).
const (
	// OutcomeCreated는 ACTIVE 관계를 새로 만들었다(BR-42).
	OutcomeCreated = "CREATED"
	// OutcomeScopeReplaced는 기존 ACTIVE 관계의 범위를 새 집합으로 바꿨다(BR-43).
	OutcomeScopeReplaced = "SCOPE_REPLACED"
)

// ReceivedDeps는 ReceivedService의 의존이다. LoginIDs는 nil이어도 된다(그러면 loginId가 null이다). NewID가 nil이면 uuid.NewV7이다.
type ReceivedDeps struct {
	Tx         RequestTxRunner
	Requests   ShareRequests
	Shares     Shares
	Members    Members
	Categories SharerCategories
	Zones      TimeZones
	LoginIDs   LoginIDs
	Clock      Clock
	NewID      func() uuid.UUID
	// CursorKey는 받은 요청 목록 커서의 서명 키다(Q-205, Q-304). DeriveCursorKey(비밀 값)으로 만든다.
	CursorKey []byte
}

// ReceivedService는 받은 요청 목록·건수·승인·거절 유스케이스(UC-16, UC-17)다.
type ReceivedService struct{ d ReceivedDeps }

// cursors는 목록 커서 코덱이다.
func (s *ReceivedService) cursors() requestCursorCodec { return requestCursorCodec{key: s.d.CursorKey} }

// NewReceived는 서비스를 만든다.
func NewReceived(deps ReceivedDeps) *ReceivedService {
	if deps.NewID == nil {
		deps.NewID = uuid.NewV7
	}
	return &ReceivedService{d: deps}
}

// ReceivedView는 받은 대기 요청 한 건이다. 시각은 UTC다. CurrentScope는 이 요청자와의 ACTIVE 공유 범위이고 없으면 비어 있다(FR-54).
type ReceivedView struct {
	ID           uuid.UUID
	Requester    MemberRef
	Message      string
	RequestedAt  time.Time
	ExpiresAt    time.Time
	ExpiresSoon  bool
	CurrentScope []ScopeCategory
}

// ReceivedPage는 받은 대기 요청 한 쪽이다. NextCursor가 빈 문자열이면 끝이다.
type ReceivedPage struct {
	Items      []ReceivedView
	NextCursor string
	Zone       Zone
	AsOf       time.Time
}

// ApprovalResult는 승인 결과다. Scope는 승인한 범위의 카테고리다(내 카테고리라 이니셜을 담는다).
type ApprovalResult struct {
	ShareID uuid.UUID
	Outcome string
	Scope   []ScopeCategory
}

// ListReceived는 받은 기한 전 대기 요청을 만료가 가까운 순으로 한 쪽(ListLimit건) 돌려준다(UC-16, EP-63, Q-218).
// 커서에 첫 쪽의 판정 시각을 담아 모든 쪽을 같은 시각으로 판정한다. cursor가 빈 문자열이면 첫 쪽이다.
func (s *ReceivedService) ListReceived(ctx context.Context, me uuid.UUID, cursor string) (ReceivedPage, error) {
	var (
		key  *ReceivedCursor
		asOf time.Time
	)
	if cursor != "" {
		at, id, asOfAt, err := s.cursors().decode(cursorKindReceived, me, cursor)
		if err != nil {
			return ReceivedPage{}, err
		}
		key, asOf = &ReceivedCursor{ExpiresAt: at, ID: id}, asOfAt
	} else {
		asOf = s.d.Clock.Now().UTC()
	}
	var out ReceivedPage
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		rows, err := s.d.Requests.ListReceivedPending(ctx, me, key, asOf)
		if err != nil {
			return fmt.Errorf("list received share requests: %w", err)
		}
		next := ""
		if len(rows) > ListLimit {
			rows = rows[:ListLimit]
			last := rows[len(rows)-1]
			if next, err = s.cursors().encode(cursorKindReceived, me, last.ExpiresAt, last.ID, asOf); err != nil {
				return err
			}
		}
		items, err := s.views(ctx, me, rows, asOf)
		if err != nil {
			return err
		}
		zone, err := s.d.Zones.ZoneOf(ctx, me)
		if err != nil {
			return fmt.Errorf("member zone: %w", err)
		}
		out = ReceivedPage{Items: items, NextCursor: next, Zone: zone, AsOf: asOf}
		return nil
	})
	return out, err
}

// views는 요청자 이름·식별자와 현재 공유 범위를 한 번에 읽어 목록 항목으로 만든다.
func (s *ReceivedService) views(ctx context.Context, me uuid.UUID, rows []domain.ShareRequest, asOf time.Time) ([]ReceivedView, error) {
	items := make([]ReceivedView, 0, len(rows))
	if len(rows) == 0 {
		return items, nil
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows { // 대기 요청은 쌍당 1건이라 요청자가 겹치지 않는다(BR-33).
		ids = append(ids, r.RequesterID)
	}
	names, err := s.d.Members.DisplayNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("requester display names: %w", err)
	}
	logins := map[uuid.UUID]string{}
	if s.d.LoginIDs != nil {
		if logins, err = s.d.LoginIDs.LoginIDsOf(ctx, ids); err != nil {
			return nil, fmt.Errorf("requester login ids: %w", err)
		}
	}
	current, err := s.currentScopes(ctx, me)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		var login *string
		if l, ok := logins[r.RequesterID]; ok {
			login = &l
		}
		scope := current[r.RequesterID]
		if scope == nil {
			scope = []ScopeCategory{}
		}
		items = append(items, ReceivedView{
			ID: r.ID, Requester: memberRef(names, r.RequesterID, login), Message: r.Message.String(),
			RequestedAt: r.RequestedAt.UTC(), ExpiresAt: r.ExpiresAt.UTC(),
			ExpiresSoon: r.ExpiresAt.Sub(asOf) < ExpiresSoonWithin, CurrentScope: scope,
		})
	}
	return items, nil
}

// currentScopes는 내가 공유 중인 ACTIVE 관계의 범위를 요청자별로 돌려준다(FR-54).
func (s *ReceivedService) currentScopes(ctx context.Context, me uuid.UUID) (map[uuid.UUID][]ScopeCategory, error) {
	giving, err := s.d.Shares.ActiveBySharer(ctx, me)
	if err != nil {
		return nil, fmt.Errorf("list giving shares: %w", err)
	}
	out := make(map[uuid.UUID][]ScopeCategory, len(giving))
	if len(giving) == 0 {
		return out, nil
	}
	cats, err := s.d.Categories.ListOwned(ctx, me)
	if err != nil {
		return nil, fmt.Errorf("list scope categories: %w", err)
	}
	for _, sh := range giving {
		scope := make([]ScopeCategory, 0, sh.Scope.Len())
		for _, c := range cats {
			if sh.Scope.Contains(c.ID) {
				scope = append(scope, ScopeCategory{ID: c.ID, Name: c.Name, Initial: c.Initial})
			}
		}
		out[sh.RequesterID] = scope
	}
	return out, nil
}

// CountPending은 받은 기한 전 대기 요청 수다(UC-16, EP-64, Q-212).
func (s *ReceivedService) CountPending(ctx context.Context, me uuid.UUID) (int, error) {
	var n int
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if n, err = s.d.Requests.CountReceivedPending(ctx, me, s.d.Clock.Now()); err != nil {
			return fmt.Errorf("count received share requests: %w", err)
		}
		return nil
	})
	return n, err
}

// Approve는 받은 대기 요청을 승인한다(UC-16, EP-65). LockForApproval이 요청자 FOR SHARE → 요청 FOR UPDATE →
// 카테고리 FOR SHARE → ACTIVE 관계 FOR UPDATE 순으로 잠그고 확인한 뒤(Q-186), 관계를 만들거나 범위를 교체하고
// 요청을 조건부로 갱신한다(데이터 모델 9.2절). 없거나 내 요청이 아니면 SHARE_REQUEST_NOT_FOUND다(Q-94).
func (s *ReceivedService) Approve(ctx context.Context, me, id uuid.UUID, categoryIDs []uuid.UUID) (ApprovalResult, error) {
	var out ApprovalResult
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		now := s.d.Clock.Now()
		locked, err := LockForApproval(ctx, ApprovalPorts{
			Members: s.d.Members, Requests: s.d.Requests, Categories: s.d.Categories, Shares: s.d.Shares,
		}, ApprovalLockInput{SharerID: me, RequestID: id, CategoryIDs: categoryIDs, Now: now})
		if errors.Is(err, ErrNotFound) {
			return ErrShareRequestNotFound
		}
		if err != nil {
			return err
		}
		shareID, outcome, err := s.apply(ctx, me, locked, now)
		if err != nil {
			return err
		}
		if err := s.d.Requests.MarkApproved(ctx, me, id, now); err != nil {
			if errors.Is(err, ErrNotChanged) { // 잠금 안에서는 일어나지 않지만 조건부 갱신이 마지막 방어선이다(AC-60).
				return domain.ErrShareRequestNotPending
			}
			return fmt.Errorf("mark share request approved: %w", err)
		}
		scope := make([]ScopeCategory, 0, len(locked.Categories))
		for _, c := range locked.Categories {
			scope = append(scope, ScopeCategory{ID: c.ID, Name: c.Name, Initial: c.Initial})
		}
		out = ApprovalResult{ShareID: shareID, Outcome: outcome, Scope: scope}
		return nil
	})
	return out, err
}

// apply는 새 ACTIVE 관계를 만들거나(BR-42) 기존 관계의 범위를 새 집합으로 교체한다(BR-43).
func (s *ReceivedService) apply(ctx context.Context, me uuid.UUID, l ApprovalLocked, now time.Time) (uuid.UUID, string, error) {
	if l.Existing == nil {
		share, err := domain.NewShare(s.d.NewID(), l.Request.RequesterID, me, l.Scope, now)
		if err != nil {
			return uuid.UUID{}, "", err
		}
		if err := s.d.Shares.Create(ctx, share); err != nil {
			return uuid.UUID{}, "", fmt.Errorf("create share: %w", err)
		}
		return share.ID, OutcomeCreated, nil
	}
	share := *l.Existing
	if err := share.ReplaceScope(l.Scope, now); err != nil {
		return uuid.UUID{}, "", err
	}
	if err := s.d.Shares.ReplaceScope(ctx, share); err != nil {
		if errors.Is(err, ErrNotChanged) { // 잠근 관계가 그 사이 철회될 수 없지만 방어한다.
			return uuid.UUID{}, "", domain.ErrShareRequestNotPending
		}
		return uuid.UUID{}, "", fmt.Errorf("replace share scope: %w", err)
	}
	return share.ID, OutcomeScopeReplaced, nil
}

// Reject는 받은 대기 요청을 거절한다(UC-17, EP-66, BR-36). 사유는 없다. 조건부 갱신이 한 행도 못 바꾸면 요청을 읽어
// 사유를 가른다: 없거나 내 요청이 아니면 SHARE_REQUEST_NOT_FOUND, 기한이 지났으면 SHARE_REQUEST_EXPIRED, 이미 처리됐으면 SHARE_REQUEST_NOT_PENDING이다.
func (s *ReceivedService) Reject(ctx context.Context, me, id uuid.UUID) error {
	return s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		now := s.d.Clock.Now()
		err := s.d.Requests.MarkRejected(ctx, me, id, now)
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrNotChanged) {
			return fmt.Errorf("reject share request: %w", err)
		}
		req, err := s.d.Requests.ReceivedByID(ctx, me, id)
		if errors.Is(err, ErrNotFound) {
			return ErrShareRequestNotFound
		}
		if err != nil {
			return fmt.Errorf("get received share request: %w", err)
		}
		if req.EffectiveStatus(now) == domain.ShareRequestExpired {
			return domain.ErrShareRequestExpired
		}
		return domain.ErrShareRequestNotPending
	})
}
