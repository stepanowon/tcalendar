package api_test

// 인증 미들웨어용 회원 상태 확인 함수 시험(BE-13, NFR-25, FR-07, 아키텍처 7.1절).

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
)

var errAct = errors.New("fake failure")

// actTx는 InTx 호출 수를 세고 오류를 주입할 수 있는 트랜잭션 가짜다.
type actTx struct {
	calls int
	err   error
}

func (t *actTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	t.calls++
	if t.err != nil {
		return t.err
	}
	return fn(ctx)
}

type actMembers struct {
	byID map[uuid.UUID]domain.Member
	err  error
	ids  []uuid.UUID
}

func (m *actMembers) ByID(_ context.Context, id uuid.UUID) (domain.Member, error) {
	m.ids = append(m.ids, id)
	if m.err != nil {
		return domain.Member{}, m.err
	}
	mem, ok := m.byID[id]
	if !ok {
		return domain.Member{}, app.ErrNotFound
	}
	return mem, nil
}

func TestNewMemberActive_NFR25_FR07_OnlyActiveMembersPass(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	mk := func(status domain.MemberStatus) domain.Member {
		return domain.Member{ID: uuid.NewV7(), Status: status, RegisteredAt: now}
	}
	active, pending, withdrawn := mk(domain.StatusActive), mk(domain.StatusPendingVerification), mk(domain.StatusWithdrawn)
	members := &actMembers{byID: map[uuid.UUID]domain.Member{active.ID: active, pending.ID: pending, withdrawn.ID: withdrawn}}
	tx := &actTx{}
	isActive := api.NewMemberActive(tx, members)

	tests := []struct {
		name string
		id   uuid.UUID
		want bool
	}{
		{"활성 회원", active.ID, true},
		{"인증 대기 회원", pending.ID, false},
		{"탈퇴 회원", withdrawn.ID, false},
		{"없는 회원", uuid.NewV7(), false},
	}
	for i, tt := range tests {
		t.Run("NFR-25 "+tt.name, func(t *testing.T) {
			got, err := isActive(context.Background(), tt.id)
			if err != nil {
				t.Fatalf("오류 없이 (false, nil)이어야 한다: %v", err)
			}
			if got != tt.want {
				t.Fatalf("active = %v, want %v", got, tt.want)
			}
			// 요청마다 짧은 트랜잭션 1개, 기본 키로 1회 조회한다(캐시 없음).
			if tx.calls != i+1 || len(members.ids) != i+1 || members.ids[i] != tt.id {
				t.Fatalf("InTx %d회, ByID %v", tx.calls, members.ids)
			}
		})
	}

	t.Run("NFR-25 회원 상태는 매번 다시 읽는다(탈퇴 직후 거부)", func(t *testing.T) {
		m := mk(domain.StatusActive)
		members.byID[m.ID] = m
		if ok, err := isActive(context.Background(), m.ID); err != nil || !ok {
			t.Fatalf("탈퇴 전 ok=%v err=%v", ok, err)
		}
		m.Status = domain.StatusWithdrawn
		members.byID[m.ID] = m
		if ok, err := isActive(context.Background(), m.ID); err != nil || ok {
			t.Fatalf("탈퇴 뒤 ok=%v err=%v", ok, err)
		}
	})
}

func TestNewMemberActive_NFR25_InfrastructureErrorsAreNotInactive(t *testing.T) {
	id := uuid.NewV7()
	t.Run("조회 오류는 감싸서 올린다", func(t *testing.T) {
		isActive := api.NewMemberActive(&actTx{}, &actMembers{err: errAct})
		ok, err := isActive(context.Background(), id)
		if ok || !errors.Is(err, errAct) {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
		if errors.Is(err, app.ErrNotFound) {
			t.Fatal("인프라 오류가 NotFound로 바뀌었다")
		}
	})
	t.Run("트랜잭션 오류는 그대로 올린다", func(t *testing.T) {
		isActive := api.NewMemberActive(&actTx{err: errAct}, &actMembers{})
		ok, err := isActive(context.Background(), id)
		if ok || !errors.Is(err, errAct) {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
	})
	t.Run("ctx를 트랜잭션과 조회에 넘긴다", func(t *testing.T) {
		type key struct{}
		ctx := context.WithValue(context.Background(), key{}, "v")
		var seen context.Context
		tx := ctxTx{fn: func(c context.Context) { seen = c }}
		isActive := api.NewMemberActive(tx, &actMembers{})
		_, _ = isActive(ctx, id)
		if seen == nil || seen.Value(key{}) != "v" {
			t.Fatal("ctx가 전달되지 않았다")
		}
	})
}

type ctxTx struct{ fn func(context.Context) }

func (t ctxTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	t.fn(ctx)
	return fn(ctx)
}
