package domain

import (
	"strings"
	"time"
	"unicode/utf8"
	"uuid"
)

// 요청 메시지 길이(BR-31, Q-85)와 요청 유효 기간(BR-35, Q-46).
const (
	RequestMessageMinLen = 1
	RequestMessageMaxLen = 200
	// RequestLifetime은 요청 시각부터 만료까지의 시간이다. 일(day) 단위가 아니라 168시간이다(Q-185).
	RequestLifetime = 168 * time.Hour
)

// ShareRequestStatus는 공유 요청 상태다(도메인 정의서 4.4절, 6.1절).
type ShareRequestStatus string

// 공유 요청 상태 값.
const (
	ShareRequestPending  ShareRequestStatus = "PENDING"
	ShareRequestApproved ShareRequestStatus = "APPROVED"
	ShareRequestRejected ShareRequestStatus = "REJECTED"
	ShareRequestCanceled ShareRequestStatus = "CANCELED"
	ShareRequestExpired  ShareRequestStatus = "EXPIRED"
)

// RequestMessage는 앞뒤 공백을 제거한 1~200 코드 포인트 요청 메시지다.
type RequestMessage struct{ v string }

// NewRequestMessage는 앞뒤 공백을 제거한 뒤 길이를 검사한다. 비었거나 공백만 있으면 REQUIRED,
// 200 코드 포인트를 넘으면 LENGTH_OUT_OF_RANGE다(BR-31, Q-85, EP-61).
func NewRequestMessage(s string) (RequestMessage, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return RequestMessage{}, NewFieldError(FieldMessage, CodeRequired, nil)
	}
	if utf8.RuneCountInString(s) > RequestMessageMaxLen {
		return RequestMessage{}, NewFieldError(FieldMessage, CodeLengthOutOfRange,
			map[string]any{"min": RequestMessageMinLen, "max": RequestMessageMaxLen})
	}
	return RequestMessage{v: s}, nil
}

// String은 공백을 제거한 메시지다.
func (m RequestMessage) String() string { return m.v }

// ShareRequest는 공유 요청 애그리거트다. 전이는 PENDING에서만 일어난다(BR-36).
type ShareRequest struct {
	ID          uuid.UUID
	RequesterID uuid.UUID
	SharerID    uuid.UUID
	Message     RequestMessage
	Status      ShareRequestStatus
	RequestedAt time.Time
	ExpiresAt   time.Time
	// ProcessedAt은 PENDING을 벗어난 시각이다. EXPIRED는 ExpiresAt과 같다(Q-185).
	ProcessedAt *time.Time
}

// NewShareRequest는 대기 중 요청을 만든다. 자기 자신에게는 요청할 수 없다(BR-32).
// 쌍당 대기 요청 1건(BR-33)은 저장소 제약이 보장한다.
func NewShareRequest(id, requester, sharer uuid.UUID, msg RequestMessage, now time.Time) (ShareRequest, error) {
	if requester == sharer {
		return ShareRequest{}, ErrSelfShareRequest
	}
	return ShareRequest{
		ID:          id,
		RequesterID: requester,
		SharerID:    sharer,
		Message:     msg,
		Status:      ShareRequestPending,
		RequestedAt: now,
		ExpiresAt:   now.Add(RequestLifetime),
	}, nil
}

// IsExpired는 요청 시각 + 168시간 정각부터 true다(BR-35, AC-62).
func (r ShareRequest) IsExpired(now time.Time) bool { return !now.Before(r.ExpiresAt) }

// EffectiveStatus는 저장 상태가 PENDING이어도 기한이 지났으면 EXPIRED로 보이는 상태다.
func (r ShareRequest) EffectiveStatus(now time.Time) ShareRequestStatus {
	if r.Status == ShareRequestPending && r.IsExpired(now) {
		return ShareRequestExpired
	}
	return r.Status
}

// Approve는 대기 요청을 승인됨으로 바꾼다. 공유 관계 생성·범위 교체는 호출자의 몫이다(BR-42, BR-43).
func (r *ShareRequest) Approve(now time.Time) error { return r.process(ShareRequestApproved, now) }

// Reject는 대기 요청을 거절됨으로 바꾼다(BR-36).
func (r *ShareRequest) Reject(now time.Time) error { return r.process(ShareRequestRejected, now) }

// Cancel은 대기 요청을 취소됨으로 바꾼다(BR-34).
func (r *ShareRequest) Cancel(now time.Time) error { return r.process(ShareRequestCanceled, now) }

// Expire는 대기 요청을 만료됨으로 바꾼다. 처리 시각은 실행 시각이 아니라 ExpiresAt이다(Q-134, Q-185).
// 기한이 지났는지는 호출자가 IsExpired로 확인한다.
func (r *ShareRequest) Expire() error {
	if r.Status != ShareRequestPending {
		return ErrShareRequestNotPending
	}
	at := r.ExpiresAt
	r.Status = ShareRequestExpired
	r.ProcessedAt = &at
	return nil
}

func (r *ShareRequest) process(to ShareRequestStatus, now time.Time) error {
	if r.Status != ShareRequestPending {
		return ErrShareRequestNotPending
	}
	if r.IsExpired(now) {
		return ErrShareRequestExpired
	}
	at := now
	r.Status = to
	r.ProcessedAt = &at
	return nil
}
