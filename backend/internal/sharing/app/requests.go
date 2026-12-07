package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"tcalendar/backend/internal/sharing/domain"
)

// 오류 종류 문자열은 platform/httpx와 같다(CODE-06). domain은 not_found·malformed 종류를 정의하지 않아 여기서 쓴다.
const (
	kindNotFound  = "not_found"
	kindMalformed = "malformed"
)

var (
	// ErrShareTargetNotFound는 공유 대상이 없거나 활성 회원이 아니다(404). 없음·탈퇴·인증 대기·부분 입력·이메일 입력을 구분하지 않는다(BR-30, Q-89, AC-51, AC-72).
	ErrShareTargetNotFound error = domain.NewRuleError("SHARE_TARGET_NOT_FOUND", kindNotFound, "share target not found")
	// ErrShareRequestNotFound는 공유 요청이 없거나 내가 요청자가 아니다(404). 구분하지 않는다(Q-94).
	ErrShareRequestNotFound error = domain.NewRuleError("SHARE_REQUEST_NOT_FOUND", kindNotFound, "share request not found")
	// ErrInvalidCursor는 커서가 손상됐거나 조회 조건과 다르다(400, Q-205).
	ErrInvalidCursor error = domain.NewRuleError("INVALID_CURSOR", kindMalformed, "invalid cursor")
)

// RequestTxRunner는 유스케이스 1개를 트랜잭션 1개로 묶는 실행기다(DEP-05). 구현은 platform/db.TxManager다.
type RequestTxRunner interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// Clock은 업무 시각의 출처다(PR-07).
type Clock interface {
	Now() time.Time
}

// Zone은 보는 회원의 시간대다. 응답의 시각을 이 시간대의 오프셋으로 표기한다(API 설계 2.4절).
type Zone struct {
	Name     string
	Location *time.Location
}

// TimeZones는 회원의 시간대를 읽는 포트다. 구현은 adapter/member가 member/api로 한다(DEP-03).
type TimeZones interface {
	// ZoneOf는 회원의 시간대를 돌려준다. 활성 회원이 아니면 ErrMemberNotFound다.
	ZoneOf(ctx context.Context, memberID uuid.UUID) (Zone, error)
}

// RequestsDeps는 RequestService의 의존이다. NewID가 nil이면 uuid.NewV7이다.
type RequestsDeps struct {
	Tx       RequestTxRunner
	Requests ShareRequests
	Members  Members
	Zones    TimeZones
	Clock    Clock
	NewID    func() uuid.UUID
	// CursorKey는 보낸 요청 목록 커서의 서명 키다(Q-205, Q-304). DeriveCursorKey(비밀 값)으로 만든다. 비어 있으면 다음 쪽 커서를 만들 수 없어 오류다.
	CursorKey []byte
}

// RequestService는 공유 대상 찾기·공유 요청·보낸 요청 목록·요청 취소 유스케이스(UC-14, UC-15)다.
type RequestService struct{ d RequestsDeps }

// cursors는 목록 커서 코덱이다.
func (s *RequestService) cursors() requestCursorCodec { return requestCursorCodec{key: s.d.CursorKey} }

// NewRequests는 서비스를 만든다.
func NewRequests(deps RequestsDeps) *RequestService {
	if deps.NewID == nil {
		deps.NewID = uuid.NewV7
	}
	return &RequestService{d: deps}
}

// Target은 공유 대상 찾기 결과다. 표시 이름만 준다(Q-89).
type Target struct{ DisplayName string }

// PersonRef는 보낸 요청의 공유자 표시용 값이다. 탈퇴한 회원이면 DisplayName이 nil이다(BR-07). 로그인 식별자는 주지 않는다(Q-89).
type PersonRef struct {
	DisplayName *string
	Withdrawn   bool
}

// SentView는 보낸 요청 한 건이다. Status는 기한 지난 대기 요청을 EXPIRED로 보인 상태다(Q-90). 시각은 UTC다.
type SentView struct {
	ID          uuid.UUID
	Sharer      PersonRef
	Message     string
	Status      domain.ShareRequestStatus
	RequestedAt time.Time
	ExpiresAt   time.Time
}

// SentOne은 보낸 요청 한 건과 보는 회원의 시간대다.
type SentOne struct {
	Item SentView
	Zone Zone
}

// SentPage는 보낸 요청 한 쪽이다. NextCursor가 빈 문자열이면 끝이다.
type SentPage struct {
	Items      []SentView
	NextCursor string
	Zone       Zone
	AsOf       time.Time
}

// FindTarget은 로그인 식별자 정확 일치로 활성 회원을 찾아 표시 이름을 돌려준다(UC-14, BR-30).
// 자기 식별자는 SELF_SHARE_REQUEST다(BR-32). 그 밖의 모든 실패는 ErrShareTargetNotFound다.
func (s *RequestService) FindTarget(ctx context.Context, me uuid.UUID, loginID string) (Target, error) {
	var out Target
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := s.resolve(ctx, me, loginID)
		if err != nil {
			return err
		}
		out = Target{DisplayName: m.DisplayName}
		return nil
	})
	return out, err
}

// resolve는 대상을 찾고 자기 자신이면 거절한다.
func (s *RequestService) resolve(ctx context.Context, me uuid.UUID, loginID string) (ActiveMember, error) {
	m, err := s.d.Members.FindActiveByLoginID(ctx, strings.TrimSpace(loginID))
	if errors.Is(err, ErrMemberNotFound) {
		return ActiveMember{}, ErrShareTargetNotFound
	}
	if err != nil {
		return ActiveMember{}, fmt.Errorf("find share target: %w", err)
	}
	if m.ID == me {
		return ActiveMember{}, domain.ErrSelfShareRequest
	}
	return m, nil
}

// Send는 공유 요청을 만든다(UC-14, EP-61). 메시지 검증 → 대상 찾기 → 상대 회원 FOR SHARE →
// 같은 쌍의 기한 지난 대기 요청 만료 → 삽입 순서다(데이터 모델 9.2절, BR-33).
// 같은 쌍의 대기 요청이 있으면 삽입이 SHARE_REQUEST_ALREADY_PENDING으로 실패한다(제약 매핑).
func (s *RequestService) Send(ctx context.Context, me uuid.UUID, sharerLoginID, message string) (SentOne, error) {
	msg, err := domain.NewRequestMessage(message)
	if err != nil {
		return SentOne{}, err
	}
	var out SentOne
	err = s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		target, err := s.resolve(ctx, me, sharerLoginID)
		if err != nil {
			return err
		}
		if err := s.d.Members.LockActiveShared(ctx, target.ID); err != nil {
			if errors.Is(err, ErrMemberNotFound) {
				return ErrShareTargetNotFound
			}
			return fmt.Errorf("lock share target: %w", err)
		}
		now := s.d.Clock.Now()
		if _, err := s.d.Requests.ExpireOverdueOfPair(ctx, me, target.ID, now); err != nil {
			return fmt.Errorf("expire overdue pair requests: %w", err)
		}
		req, err := domain.NewShareRequest(s.d.NewID(), me, target.ID, msg, now)
		if err != nil {
			return err
		}
		saved, err := s.d.Requests.Create(ctx, req)
		if err != nil {
			return fmt.Errorf("create share request: %w", err)
		}
		zone, err := s.d.Zones.ZoneOf(ctx, me)
		if err != nil {
			return fmt.Errorf("member zone: %w", err)
		}
		name := target.DisplayName
		out = SentOne{
			Item: SentView{
				ID: saved.ID, Sharer: PersonRef{DisplayName: &name}, Message: saved.Message.String(),
				Status: saved.EffectiveStatus(now), RequestedAt: saved.RequestedAt.UTC(), ExpiresAt: saved.ExpiresAt.UTC(),
			},
			Zone: zone,
		}
		return nil
	})
	return out, err
}

// ListSent는 내가 보낸 요청을 요청 시각 최신순으로 한 쪽(ListLimit건) 돌려준다(UC-15, EP-62).
// 기한 지난 PENDING은 EXPIRED로 보인다(Q-90). 커서에 첫 쪽의 판정 시각을 담아 모든 쪽을 같은 시각으로 판정한다(2.5절).
// cursor가 빈 문자열이면 첫 쪽이다.
func (s *RequestService) ListSent(ctx context.Context, me uuid.UUID, cursor string) (SentPage, error) {
	var (
		key  *SentCursor
		asOf time.Time
	)
	if cursor != "" {
		at, id, asOfAt, err := s.cursors().decode(cursorKindSent, me, cursor)
		if err != nil {
			return SentPage{}, err
		}
		key, asOf = &SentCursor{RequestedAt: at, ID: id}, asOfAt
	} else {
		asOf = s.d.Clock.Now().UTC()
	}
	var out SentPage
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		rows, err := s.d.Requests.ListSent(ctx, me, key, asOf)
		if err != nil {
			return fmt.Errorf("list sent share requests: %w", err)
		}
		next := ""
		if len(rows) > ListLimit {
			rows = rows[:ListLimit]
			last := rows[len(rows)-1]
			if next, err = s.cursors().encode(cursorKindSent, me, last.RequestedAt, last.ID, asOf); err != nil {
				return err
			}
		}
		names, err := s.names(ctx, rows)
		if err != nil {
			return err
		}
		zone, err := s.d.Zones.ZoneOf(ctx, me)
		if err != nil {
			return fmt.Errorf("member zone: %w", err)
		}
		items := make([]SentView, 0, len(rows))
		for _, r := range rows {
			items = append(items, sentView(r.ShareRequest, r.DisplayStatus, names))
		}
		out = SentPage{Items: items, NextCursor: next, Zone: zone, AsOf: asOf}
		return nil
	})
	return out, err
}

// names는 목록 공유자들의 표시 이름을 한 번에 읽는다.
func (s *RequestService) names(ctx context.Context, rows []SentRequest) (map[uuid.UUID]MemberName, error) {
	seen := make(map[uuid.UUID]struct{}, len(rows))
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		if _, dup := seen[r.SharerID]; !dup {
			seen[r.SharerID] = struct{}{}
			ids = append(ids, r.SharerID)
		}
	}
	names, err := s.d.Members.DisplayNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("sharer display names: %w", err)
	}
	return names, nil
}

// sentView는 요청을 응답용 값으로 바꾼다. 이름을 못 읽은 공유자(없는 ID)는 탈퇴한 회원처럼 보인다(BR-07).
func sentView(r domain.ShareRequest, status domain.ShareRequestStatus, names map[uuid.UUID]MemberName) SentView {
	ref := PersonRef{Withdrawn: true}
	if n, ok := names[r.SharerID]; ok && !n.Withdrawn {
		name := n.DisplayName
		ref = PersonRef{DisplayName: &name}
	}
	return SentView{
		ID: r.ID, Sharer: ref, Message: r.Message.String(), Status: status,
		RequestedAt: r.RequestedAt.UTC(), ExpiresAt: r.ExpiresAt.UTC(),
	}
}

// Cancel은 내가 보낸 대기 요청을 취소한다(UC-15, EP-67, BR-34). 조건부 갱신(요청자·PENDING·기한 전)이 한 행도 못 바꾸면
// 요청을 읽어 사유를 가른다. 없거나 남의 것이면 SHARE_REQUEST_NOT_FOUND, 기한이 지났으면 SHARE_REQUEST_EXPIRED,
// 이미 처리됐으면 SHARE_REQUEST_NOT_PENDING이다(BR-36, AC-56, AC-62).
func (s *RequestService) Cancel(ctx context.Context, me, id uuid.UUID) (SentOne, error) {
	var out SentOne
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		now := s.d.Clock.Now()
		req, err := s.d.Requests.Cancel(ctx, me, id, now)
		if errors.Is(err, ErrNotChanged) {
			return s.whyNotCancelable(ctx, me, id, now)
		}
		if err != nil {
			return fmt.Errorf("cancel share request: %w", err)
		}
		names, err := s.d.Members.DisplayNames(ctx, []uuid.UUID{req.SharerID})
		if err != nil {
			return fmt.Errorf("sharer display names: %w", err)
		}
		zone, err := s.d.Zones.ZoneOf(ctx, me)
		if err != nil {
			return fmt.Errorf("member zone: %w", err)
		}
		out = SentOne{Item: sentView(req, req.EffectiveStatus(now), names), Zone: zone}
		return nil
	})
	return out, err
}

func (s *RequestService) whyNotCancelable(ctx context.Context, me, id uuid.UUID, now time.Time) error {
	req, err := s.d.Requests.SentByID(ctx, me, id)
	if errors.Is(err, ErrNotFound) {
		return ErrShareRequestNotFound
	}
	if err != nil {
		return fmt.Errorf("get sent share request: %w", err)
	}
	if req.EffectiveStatus(now) == domain.ShareRequestExpired {
		return domain.ErrShareRequestExpired
	}
	return domain.ErrShareRequestNotPending
}
