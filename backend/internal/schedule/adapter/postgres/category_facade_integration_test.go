//go:build integration

// 카테고리 확인·잠금 파사드 통합 시험(BE-34). 기대 동작은 도메인 BR-37·BR-12, 데이터 모델 9.1절·9.2절(승인: 고른 카테고리
// FOR SHARE id 순, 탈퇴: 자기 카테고리 FOR UPDATE), API 설계 7장 SHARE_CATEGORY_UNAVAILABLE, 아키텍처 5.3·5.4절에서 옮겼다.
// 도우미(newEnv, newCategory, insertActiveMember)는 같은 패키지의 다른 통합 시험이 정의한다.
package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/platform/db"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	scheduleapi "tcalendar/backend/internal/schedule/api"
)

// facadeNowaitFails는 별도 연결에서 sql(NOWAIT)이 잠금 충돌(55P03)로 실패하는지 돌려준다.
func facadeNowaitFails(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) bool {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, sql, args...); err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
		return true
	}
	t.Fatalf("NOWAIT 쿼리 오류가 잠금 충돌이 아니다: %v", err)
	return false
}

func idsOf(infos []scheduleapi.CategoryInfo) []uuid.UUID {
	out := make([]uuid.UUID, len(infos))
	for i, c := range infos {
		out[i] = c.ID
	}
	return out
}

func TestCategoryFacade_BR37_LockSharedOwnedReturnsOnlyOwnedInIDOrderAndHoldsShareLock(t *testing.T) {
	e := newEnv(t)
	owner, other := insertActiveMember(t, e.pool, "bobby01"), insertActiveMember(t, e.pool, "carol01")
	a := e.newCategory(t, owner, "업무", t0)
	b := e.newCategory(t, owner, "운동", t0.Add(time.Minute))
	foreign := e.newCategory(t, other, "남의", t0)
	facade := schedulepg.NewCategoryFacade(e.cats)

	missing := uuid.NewV7()
	err := e.inTx(t, func(ctx context.Context) error {
		got, err := facade.LockSharedOwned(ctx, owner, []uuid.UUID{b.ID, a.ID, foreign.ID, missing, a.ID})
		if err != nil {
			return err
		}
		want := []uuid.UUID{a.ID, b.ID}
		slices.SortFunc(want, func(x, y uuid.UUID) int { return bytes.Compare(x[:], y[:]) })
		if !slices.Equal(idsOf(got), want) {
			t.Errorf("잠근 카테고리 = %v, 기대 내 것만 id 오름차순 %v(남의·없는 것은 빠짐, BR-37)", idsOf(got), want)
		}
		for _, c := range got {
			if c.Name == "" {
				t.Errorf("이름이 비었다: %+v", c)
			}
		}
		// FOR SHARE: 같은 행에 다른 연결의 FOR SHARE는 되고 FOR UPDATE(삭제·수정)는 막힌다(승인 ↔ 삭제 경쟁, AC-60).
		const share = `SELECT 1 FROM categories WHERE id = $1 FOR SHARE NOWAIT`
		const update = `SELECT 1 FROM categories WHERE id = $1 FOR UPDATE NOWAIT`
		if facadeNowaitFails(t, e.pool, share, a.ID) {
			t.Error("FOR SHARE 잠금이 다른 연결의 FOR SHARE를 막았다")
		}
		if !facadeNowaitFails(t, e.pool, update, a.ID) || !facadeNowaitFails(t, e.pool, update, b.ID) {
			t.Error("잠근 카테고리에 다른 연결의 FOR UPDATE가 통과했다")
		}
		if facadeNowaitFails(t, e.pool, update, foreign.ID) {
			t.Error("잠그지 않은 남의 카테고리가 잠겼다")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("트랜잭션 실패: %v", err)
	}
}

func TestCategoryFacade_BR07_LockAllOwnedForUpdateIncludesDefaultAndBlocksOthers(t *testing.T) {
	e := newEnv(t)
	owner, other := insertActiveMember(t, e.pool, "bobby01"), insertActiveMember(t, e.pool, "carol01")
	e.publish(t, memberapi.MemberActivated{MemberID: owner, At: t0})
	a := e.newCategory(t, owner, "업무", t0)
	foreign := e.newCategory(t, other, "남의", t0)
	facade := schedulepg.NewCategoryFacade(e.cats)

	err := e.inTx(t, func(ctx context.Context) error {
		got, err := facade.LockAllOwnedForUpdate(ctx, owner)
		if err != nil {
			return err
		}
		if len(got) != 2 {
			t.Fatalf("잠근 카테고리 = %+v, 기대 기본 + 업무", got)
		}
		defaults := 0
		for _, c := range got {
			if c.IsDefault {
				defaults++
				if c.Name != "기본" || c.Initial != "기" {
					t.Errorf("기본 카테고리 이름·이니셜 = %q, %q", c.Name, c.Initial)
				}
			}
		}
		if defaults != 1 {
			t.Errorf("기본 카테고리 %d개, 기대 1개", defaults)
		}
		const share = `SELECT 1 FROM categories WHERE id = $1 FOR SHARE NOWAIT`
		if !facadeNowaitFails(t, e.pool, share, a.ID) {
			t.Error("FOR UPDATE로 잠근 카테고리에 다른 연결의 FOR SHARE가 통과했다")
		}
		if facadeNowaitFails(t, e.pool, share, foreign.ID) {
			t.Error("남의 카테고리가 잠겼다")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("트랜잭션 실패: %v", err)
	}
}

func TestCategoryFacade_BR10_ListOwnedDefaultFirstWithoutLocking(t *testing.T) {
	e := newEnv(t)
	owner, other := insertActiveMember(t, e.pool, "bobby01"), insertActiveMember(t, e.pool, "carol01")
	e.publish(t, memberapi.MemberActivated{MemberID: owner, At: t0})
	a := e.newCategory(t, owner, "업무", t0.Add(time.Minute))
	b := e.newCategory(t, owner, "운동", t0.Add(2*time.Minute))
	e.newCategory(t, other, "남의", t0)
	facade := schedulepg.NewCategoryFacade(e.cats)

	err := e.inTx(t, func(ctx context.Context) error {
		got, err := facade.ListOwned(ctx, owner)
		if err != nil {
			return err
		}
		if len(got) != 3 || !got[0].IsDefault || got[1].ID != a.ID || got[2].ID != b.ID {
			t.Errorf("ListOwned = %+v, 기대 기본 → 업무 → 운동(만든 순서)", got)
		}
		// 이니셜은 공유자 자신의 범위 표시(EP-70 giving[].scope)에 쓴다(BR-17).
		if len(got) == 3 && (got[0].Initial != "기" || got[1].Initial != "업" || got[2].Initial != "운") {
			t.Errorf("ListOwned 이니셜 = %q %q %q", got[0].Initial, got[1].Initial, got[2].Initial)
		}
		if facadeNowaitFails(t, e.pool, `SELECT 1 FROM categories WHERE id = $1 FOR UPDATE NOWAIT`, a.ID) {
			t.Error("읽기 조회가 카테고리를 잠갔다")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("트랜잭션 실패: %v", err)
	}
}

func TestCategoryFacade_DEP05_RequiresTransaction(t *testing.T) {
	e := newEnv(t)
	facade := schedulepg.NewCategoryFacade(e.cats)
	ctx := context.Background()
	owner := uuid.NewV7()
	if _, err := facade.LockSharedOwned(ctx, owner, []uuid.UUID{uuid.NewV7()}); !errors.Is(err, db.ErrNoTransaction) {
		t.Errorf("LockSharedOwned 오류 = %v, 기대 ErrNoTransaction", err)
	}
	if _, err := facade.LockAllOwnedForUpdate(ctx, owner); !errors.Is(err, db.ErrNoTransaction) {
		t.Errorf("LockAllOwnedForUpdate 오류 = %v, 기대 ErrNoTransaction", err)
	}
	if _, err := facade.ListOwned(ctx, owner); !errors.Is(err, db.ErrNoTransaction) {
		t.Errorf("ListOwned 오류 = %v, 기대 ErrNoTransaction", err)
	}
}
