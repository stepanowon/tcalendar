package app

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
)

// CategorySubscribers는 회원 이벤트를 받는 카테고리 구독자 묶음이다(ADR-08).
// 구독자는 발행자의 트랜잭션 안에서 실행되므로 트랜잭션을 시작하지 않는다(DEP-05).
type CategorySubscribers struct {
	categories Categories
	schedules  OwnerSchedules
	clock      Clock
	newID      func() uuid.UUID
}

// CategorySubscribersOption은 CategorySubscribers 선택 설정이다.
type CategorySubscribersOption func(*CategorySubscribers)

// WithIDGenerator는 카테고리 ID 생성 함수를 바꾼다. 기본은 UUIDv7이다.
func WithIDGenerator(newID func() uuid.UUID) CategorySubscribersOption {
	return func(s *CategorySubscribers) { s.newID = newID }
}

// NewCategorySubscribers는 구독자 묶음을 만든다.
func NewCategorySubscribers(categories Categories, schedules OwnerSchedules, clock Clock,
	opts ...CategorySubscribersOption) *CategorySubscribers {
	s := &CategorySubscribers{categories: categories, schedules: schedules, clock: clock, newID: uuid.NewV7}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// OnMemberActivated는 활성화된 회원의 '기본' 카테고리를 만든다(UC-21, BR-10, Q-100).
// 이미 있으면 아무것도 하지 않는다(BR-10: 회원마다 1개, 재전달에도 같은 결과).
func (s *CategorySubscribers) OnMemberActivated(ctx context.Context, e memberapi.MemberActivated) error {
	_, err := s.categories.DefaultByOwner(ctx, e.MemberID)
	switch {
	case err == nil:
		return nil
	case !errors.Is(err, ErrNotFound):
		return fmt.Errorf("find default category: %w", err)
	}
	if _, err := s.categories.CreateDefault(ctx, s.newID(), e.MemberID, s.clock.Now()); err != nil {
		return fmt.Errorf("create default category: %w", err)
	}
	return nil
}

// OnMemberWithdrawn은 탈퇴 회원의 일정과 카테고리(기본 포함)를 지운다(UC-04, BR-07).
// 카테고리 → 일정 순으로 잠그고(Q-186), 일정 → 카테고리 순으로 지운다(데이터 모델 6.4절).
// 카테고리 삭제됨 이벤트는 발행하지 않는다. 공유 정리는 공유 구독자가 이 구독자보다 먼저 한다(아키텍처 5.5절).
func (s *CategorySubscribers) OnMemberWithdrawn(ctx context.Context, e memberapi.MemberWithdrawn) error {
	if _, err := s.categories.LockAllForUpdate(ctx, e.MemberID); err != nil {
		return fmt.Errorf("lock member categories: %w", err)
	}
	if _, err := s.schedules.DeleteByOwner(ctx, e.MemberID); err != nil {
		return fmt.Errorf("delete member schedules: %w", err)
	}
	if _, err := s.categories.DeleteByOwner(ctx, e.MemberID); err != nil {
		return fmt.Errorf("delete member categories: %w", err)
	}
	return nil
}
