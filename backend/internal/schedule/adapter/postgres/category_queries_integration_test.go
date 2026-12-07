//go:build integration

// 카테고리 sqlc 쿼리 통합 시험(DB-06, TEST-03, TEST-04).
// 기대 동작은 데이터 모델(docs/6-erd.md) 3.7~3.9절·4.5절·6.4절·9.1~9.2절, 도메인 BR-10·BR-12~BR-15,
// API 설계 EP-30(목록: '기본'이 맨 앞, 나머지는 만든 순서)에서 옮겼다.
// 회원 행은 다른 컨텍스트 패키지를 들이지 않고(DEP-04) pool.Exec로 직접 넣는다.
// 모든 업무 시각은 고정 UTC 리터럴을 $now로 넘긴다(Q-185).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/schedule/...
package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tcalendar/backend/internal/schedule/adapter/postgres/sqlc"
	"tcalendar/backend/internal/testkit"
)

// t0은 시험의 기준 시각이다(2027-03-01 09:00:00 UTC).
var t0 = time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)

const testPwdHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNo"

// ---------------------------------------------------------------------
// 도우미
// ---------------------------------------------------------------------

// setup은 빈 시험 DB에 goose 마이그레이션을 모두 적용하고 풀과 Queries를 돌려준다(TEST-04).
func setup(t *testing.T) (*pgxpool.Pool, *sqlc.Queries) {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 Up 실패: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	return pool, sqlc.New(pool)
}

// insertActiveMember는 활성 회원 행을 SQL로 직접 넣는다(회원 컨텍스트 패키지를 쓰지 않음, DEP-04).
func insertActiveMember(t *testing.T, pool *pgxpool.Pool, loginID string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	_, err := pool.Exec(context.Background(), `
INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone,
                     registered_at, activated_at, updated_at)
VALUES ($1, $2, 'ACTIVE', $3, $4, $5, 'Asia/Seoul', $6, $6, $6)`,
		id, loginID, loginID+"@example.com", "시험 "+loginID, testPwdHash, t0)
	if err != nil {
		t.Fatalf("회원 %s 삽입 실패: %v", loginID, err)
	}
	return id
}

// insertSingleSchedule은 단일 시각 일정 1건을 넣는다(데이터 모델 3.8절 CHECK를 만족하는 최소 값).
func insertSingleSchedule(t *testing.T, pool *pgxpool.Pool, owner, category uuid.UUID, title string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	_, err := pool.Exec(context.Background(), `
INSERT INTO schedules (id, owner_id, category_id, title, is_all_day, start_at, end_at, is_recurring,
                       created_at, updated_at)
VALUES ($1, $2, $3, $4, false, $5, $6, false, $5, $5)`,
		id, owner, category, title, t0, t0.Add(time.Hour))
	if err != nil {
		t.Fatalf("일정 %s 삽입 실패: %v", title, err)
	}
	return id
}

// insertRecurringScheduleWithCompletions는 무기한 매일 반복 종일 일정과 완료 기록 n건을 넣는다(3.8절, 3.9절).
func insertRecurringScheduleWithCompletions(t *testing.T, pool *pgxpool.Pool, owner, category uuid.UUID, title string, n int) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id := uuid.NewV7()
	start := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	_, err := pool.Exec(ctx, `
INSERT INTO schedules (id, owner_id, category_id, title, is_all_day, start_date, end_date,
                       recurrence_frequency, is_recurring, matched_completion_count, created_at, updated_at)
VALUES ($1, $2, $3, $4, true, $5::date, $5::date, 'DAILY', true, $6, $7, $7)`,
		id, owner, category, title, start, n, t0)
	if err != nil {
		t.Fatalf("반복 일정 %s 삽입 실패: %v", title, err)
	}
	for i := range n {
		_, err := pool.Exec(ctx, `
INSERT INTO schedule_completions (schedule_id, occurrence_date, completed_at) VALUES ($1, $2::date, $3)`,
			id, start.AddDate(0, 0, i), t0)
		if err != nil {
			t.Fatalf("완료 기록 삽입 실패: %v", err)
		}
	}
	return id
}

func createDefault(t *testing.T, q *sqlc.Queries, owner uuid.UUID, now time.Time) sqlc.Category {
	t.Helper()
	c, err := q.CreateDefaultCategory(context.Background(), sqlc.CreateDefaultCategoryParams{
		ID: uuid.NewV7(), OwnerID: owner, Now: now,
	})
	if err != nil {
		t.Fatalf("CreateDefaultCategory 실패: %v", err)
	}
	return c
}

func createCategory(t *testing.T, q *sqlc.Queries, id, owner uuid.UUID, name string, now time.Time) sqlc.Category {
	t.Helper()
	c, err := q.CreateCategory(context.Background(), sqlc.CreateCategoryParams{
		ID: id, OwnerID: owner, Name: name, Now: now,
	})
	if err != nil {
		t.Fatalf("CreateCategory(%s) 실패: %v", name, err)
	}
	return c
}

// sortedIDs는 n개의 UUIDv7을 바이트 오름차순(PostgreSQL uuid 비교 순서)으로 돌려준다.
func sortedIDs(n int) []uuid.UUID {
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = uuid.NewV7()
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return ids
}

func execRows(t *testing.T, label string, want int64, n int64, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s 오류: %v", label, err)
	}
	if n != want {
		t.Errorf("%s 바뀐 행 = %d, 기대 %d", label, n, want)
	}
}

func requireNoRows(t *testing.T, label string, err error) {
	t.Helper()
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("%s: 기대 pgx.ErrNoRows, 실제 %v", label, err)
	}
}

// requirePgError는 err가 code이고 제약 이름이 constraints 중 하나인지 본다.
func requirePgError(t *testing.T, err error, code string, constraints ...string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("기대 PgError %s%v, 실제 %v", code, constraints, err)
	}
	if pgErr.Code != code || !slices.Contains(constraints, pgErr.ConstraintName) {
		t.Errorf("PgError = %s(%s), 기대 %s%v", pgErr.Code, pgErr.ConstraintName, code, constraints)
	}
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("행 수 조회 실패(%s): %v", sql, err)
	}
	return n
}

// inTx는 fn을 트랜잭션에서 실행하고 되돌린다(잠금 쿼리 확인용).
func inTx(t *testing.T, pool *pgxpool.Pool, fn func(q *sqlc.Queries)) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin 실패: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	fn(sqlc.New(tx))
}

func categoryIDs(cs []sqlc.Category) []uuid.UUID {
	ids := make([]uuid.UUID, len(cs))
	for i, c := range cs {
		ids[i] = c.ID
	}
	return ids
}

// ---------------------------------------------------------------------
// 생성
// ---------------------------------------------------------------------

func TestCategoryQueries_CreateDefaultAndCategory(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	lee := insertActiveMember(t, pool, "lee01")

	def := createDefault(t, q, kim, t0)

	t.Run("BR-10 기본 카테고리는 이름 '기본', is_default, 업무 시각은 $now", func(t *testing.T) {
		if def.Name != "기본" || !def.IsDefault || def.OwnerID != kim {
			t.Errorf("기본 카테고리 = %+v", def)
		}
		if !def.CreatedAt.Equal(t0) || !def.UpdatedAt.Equal(t0) {
			t.Errorf("created_at/updated_at = %v/%v, 기대 %v", def.CreatedAt, def.UpdatedAt, t0)
		}
		got, err := q.GetDefaultCategory(ctx, kim)
		if err != nil || got.ID != def.ID {
			t.Errorf("GetDefaultCategory = %+v, %v", got, err)
		}
		_, err = q.GetDefaultCategory(ctx, lee)
		requireNoRows(t, "기본 카테고리 없는 회원", err)
	})

	t.Run("BR-10 같은 소유자의 두 번째 기본 카테고리는 23505", func(t *testing.T) {
		_, err := q.CreateDefaultCategory(ctx, sqlc.CreateDefaultCategoryParams{
			ID: uuid.NewV7(), OwnerID: kim, Now: t0,
		})
		// 이름도 '기본'으로 같아 uq_categories_owner_name_key가 먼저 걸릴 수 있다. 어느 쪽이든 1개만 남는다.
		requirePgError(t, err, "23505", "uq_categories_owner_default", "uq_categories_owner_name_key")
		if n := countRows(t, pool, `SELECT count(*) FROM categories WHERE owner_id = $1 AND is_default`, kim); n != 1 {
			t.Errorf("기본 카테고리 수 = %d, 기대 1", n)
		}
		// 다른 회원은 자기 기본 카테고리를 가질 수 있다.
		createDefault(t, q, lee, t0)
	})

	t.Run("BR-13 BR-14 추가: 입력 대소문자 그대로 저장, name_key는 ASCII 소문자", func(t *testing.T) {
		c := createCategory(t, q, uuid.NewV7(), kim, "Work Ä", t0)
		if c.Name != "Work Ä" || c.NameKey != "work Ä" || c.IsDefault {
			t.Errorf("CreateCategory = %+v", c)
		}
		got, err := q.GetCategory(ctx, sqlc.GetCategoryParams{ID: c.ID, OwnerID: kim})
		if err != nil || got.Name != "Work Ä" {
			t.Errorf("GetCategory = %+v, %v", got, err)
		}
		_, err = q.GetCategory(ctx, sqlc.GetCategoryParams{ID: c.ID, OwnerID: lee})
		requireNoRows(t, "BR-12 남의 카테고리 단건 조회", err)
	})

	t.Run("BR-14 대소문자만 다른 이름과 '기본'은 uq_categories_owner_name_key 위반", func(t *testing.T) {
		for _, name := range []string{"WORK Ä", "work Ä", "기본"} {
			_, err := q.CreateCategory(ctx, sqlc.CreateCategoryParams{ID: uuid.NewV7(), OwnerID: kim, Name: name, Now: t0})
			requirePgError(t, err, "23505", "uq_categories_owner_name_key")
		}
		// 다른 회원은 같은 이름을 쓸 수 있다.
		createCategory(t, q, uuid.NewV7(), lee, "work Ä", t0)
	})

	t.Run("BR-13 이름 길이 1~20자는 ck_categories_name_length", func(t *testing.T) {
		createCategory(t, q, uuid.NewV7(), kim, "가나다라마바사아자차카타파하가나다라마바", t0) // 20자
		for _, name := range []string{"", "가나다라마바사아자차카타파하가나다라마바사"} {
			_, err := q.CreateCategory(ctx, sqlc.CreateCategoryParams{ID: uuid.NewV7(), OwnerID: kim, Name: name, Now: t0})
			requirePgError(t, err, "23514", "ck_categories_name_length")
		}
	})

	t.Run("BR-12 없는 회원의 카테고리는 fk_categories_owner 위반", func(t *testing.T) {
		_, err := q.CreateCategory(ctx, sqlc.CreateCategoryParams{ID: uuid.NewV7(), OwnerID: uuid.NewV7(), Name: "고아", Now: t0})
		requirePgError(t, err, "23503", "fk_categories_owner")
	})
}

// ---------------------------------------------------------------------
// 목록
// ---------------------------------------------------------------------

func TestCategoryQueries_ListCategoriesByOwner(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	lee := insertActiveMember(t, pool, "lee01")

	// 기본 카테고리를 가장 늦게 만들어도 맨 앞이다. B와 C는 같은 시각이며 C의 id가 더 작다.
	ids := sortedIDs(2)
	a := createCategory(t, q, uuid.NewV7(), kim, "A", t0)
	b := createCategory(t, q, ids[1], kim, "B", t0.Add(time.Hour))
	c := createCategory(t, q, ids[0], kim, "C", t0.Add(time.Hour))
	def := createDefault(t, q, kim, t0.Add(2*time.Hour))

	leeDef := createDefault(t, q, lee, t0)
	leeX := createCategory(t, q, uuid.NewV7(), lee, "X", t0)

	insertSingleSchedule(t, pool, kim, a.ID, "a1")
	insertSingleSchedule(t, pool, kim, a.ID, "a2")
	insertRecurringScheduleWithCompletions(t, pool, kim, c.ID, "c1", 2)
	insertSingleSchedule(t, pool, kim, def.ID, "d1")
	insertSingleSchedule(t, pool, lee, leeX.ID, "x1")

	rows, err := q.ListCategoriesByOwner(ctx, kim)
	if err != nil {
		t.Fatalf("ListCategoriesByOwner 실패: %v", err)
	}

	t.Run("EP-30 '기본'이 맨 앞, 나머지는 created_at, 같으면 id 순", func(t *testing.T) {
		var got []uuid.UUID
		for _, r := range rows {
			got = append(got, r.ID)
		}
		want := []uuid.UUID{def.ID, a.ID, c.ID, b.ID}
		if !slices.Equal(got, want) {
			names := make([]string, len(rows))
			for i, r := range rows {
				names[i] = r.Name
			}
			t.Errorf("목록 순서 = %v, 기대 [기본 A C B]", names)
		}
	})

	t.Run("BR-12 다른 소유자의 카테고리는 안 보임", func(t *testing.T) {
		for _, r := range rows {
			if r.OwnerID != kim || r.ID == leeDef.ID || r.ID == leeX.ID {
				t.Errorf("다른 소유자 카테고리가 목록에 있다: %+v", r)
			}
		}
	})

	t.Run("소속 일정 수(반복 일정은 1건, 다른 소유자 일정 제외)", func(t *testing.T) {
		want := map[uuid.UUID]int64{def.ID: 1, a.ID: 2, b.ID: 0, c.ID: 1}
		for _, r := range rows {
			if r.ScheduleCount != want[r.ID] {
				t.Errorf("%s schedule_count = %d, 기대 %d", r.Name, r.ScheduleCount, want[r.ID])
			}
		}
	})

	t.Run("카테고리 없는 회원은 빈 목록", func(t *testing.T) {
		nobody := insertActiveMember(t, pool, "park01")
		got, err := q.ListCategoriesByOwner(ctx, nobody)
		if err != nil || got == nil || len(got) != 0 {
			t.Errorf("ListCategoriesByOwner(빈) = %v, %v (emit_empty_slices로 nil 아님 기대)", got, err)
		}
	})
}

// ---------------------------------------------------------------------
// 이름 변경
// ---------------------------------------------------------------------

func TestCategoryQueries_RenameCategory(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	lee := insertActiveMember(t, pool, "lee01")
	def := createDefault(t, q, kim, t0)
	work := createCategory(t, q, uuid.NewV7(), kim, "Work", t0)
	createCategory(t, q, uuid.NewV7(), kim, "Home", t0)
	t1 := t0.Add(time.Hour)

	t.Run("UC-06 일반 카테고리는 1행, 이름·name_key·updated_at 갱신", func(t *testing.T) {
		n, err := q.RenameCategory(ctx, sqlc.RenameCategoryParams{Name: "Office", Now: t1, ID: work.ID, OwnerID: kim})
		execRows(t, "RenameCategory", 1, n, err)
		got, err := q.GetCategory(ctx, sqlc.GetCategoryParams{ID: work.ID, OwnerID: kim})
		if err != nil || got.Name != "Office" || got.NameKey != "office" || !got.UpdatedAt.Equal(t1) || !got.CreatedAt.Equal(t0) {
			t.Errorf("이름 변경 뒤 = %+v, %v", got, err)
		}
	})

	t.Run("Q-85 자기 자신과 대소문자만 다른 이름으로 변경은 허용", func(t *testing.T) {
		n, err := q.RenameCategory(ctx, sqlc.RenameCategoryParams{Name: "OFFICE", Now: t1, ID: work.ID, OwnerID: kim})
		execRows(t, "RenameCategory(대소문자만)", 1, n, err)
	})

	t.Run("BR-10 기본 카테고리는 0행이고 그대로", func(t *testing.T) {
		n, err := q.RenameCategory(ctx, sqlc.RenameCategoryParams{Name: "메인", Now: t1, ID: def.ID, OwnerID: kim})
		execRows(t, "RenameCategory(기본)", 0, n, err)
		got, _ := q.GetCategory(ctx, sqlc.GetCategoryParams{ID: def.ID, OwnerID: kim})
		if got.Name != "기본" || !got.UpdatedAt.Equal(t0) {
			t.Errorf("기본 카테고리가 바뀌었다: %+v", got)
		}
	})

	t.Run("BR-12 다른 소유자 ID로는 0행", func(t *testing.T) {
		n, err := q.RenameCategory(ctx, sqlc.RenameCategoryParams{Name: "남의것", Now: t1, ID: work.ID, OwnerID: lee})
		execRows(t, "RenameCategory(남의 것)", 0, n, err)
	})

	t.Run("BR-14 대소문자만 다른 다른 카테고리 이름·'기본'은 23505", func(t *testing.T) {
		for _, name := range []string{"home", "HOME", "기본"} {
			_, err := q.RenameCategory(ctx, sqlc.RenameCategoryParams{Name: name, Now: t1, ID: work.ID, OwnerID: kim})
			requirePgError(t, err, "23505", "uq_categories_owner_name_key")
		}
	})

	t.Run("BR-13 21자 이름은 ck_categories_name_length", func(t *testing.T) {
		_, err := q.RenameCategory(ctx, sqlc.RenameCategoryParams{Name: "가나다라마바사아자차카타파하가나다라마바사", Now: t1, ID: work.ID, OwnerID: kim})
		requirePgError(t, err, "23514", "ck_categories_name_length")
	})
}

// ---------------------------------------------------------------------
// 잠금(Q-186)
// ---------------------------------------------------------------------

func TestCategoryQueries_LockOrderedByID(t *testing.T) {
	pool, q := setup(t)
	kim := insertActiveMember(t, pool, "kim01")
	lee := insertActiveMember(t, pool, "lee01")

	ids := sortedIDs(3)
	// 만든 순서를 id 순서와 다르게 한다.
	c3 := createCategory(t, q, ids[2], kim, "C3", t0)
	c1 := createCategory(t, q, ids[0], kim, "C1", t0)
	c2 := createCategory(t, q, ids[1], kim, "C2", t0)
	def := createDefault(t, q, kim, t0)
	leeX := createCategory(t, q, uuid.NewV7(), lee, "X", t0)

	request := []uuid.UUID{c3.ID, leeX.ID, c1.ID, c2.ID, uuid.NewV7()}
	want := []uuid.UUID{c1.ID, c2.ID, c3.ID}

	t.Run("UC-16 LockCategoriesForShare: id 오름차순, 남의 것·없는 것 제외", func(t *testing.T) {
		inTx(t, pool, func(tq *sqlc.Queries) {
			got, err := tq.LockCategoriesForShare(context.Background(), sqlc.LockCategoriesForShareParams{OwnerID: kim, Ids: request})
			if err != nil {
				t.Fatalf("LockCategoriesForShare 실패: %v", err)
			}
			if !slices.Equal(categoryIDs(got), want) {
				t.Errorf("잠금 순서 = %v, 기대 %v", categoryIDs(got), want)
			}
		})
	})

	t.Run("LockCategoriesForUpdate: id 오름차순, 남의 것·없는 것 제외", func(t *testing.T) {
		inTx(t, pool, func(tq *sqlc.Queries) {
			got, err := tq.LockCategoriesForUpdate(context.Background(), sqlc.LockCategoriesForUpdateParams{OwnerID: kim, Ids: request})
			if err != nil {
				t.Fatalf("LockCategoriesForUpdate 실패: %v", err)
			}
			if !slices.Equal(categoryIDs(got), want) {
				t.Errorf("잠금 순서 = %v, 기대 %v", categoryIDs(got), want)
			}
		})
	})

	t.Run("UC-04 LockOwnerCategoriesForUpdate: 기본 포함 전체, id 오름차순", func(t *testing.T) {
		inTx(t, pool, func(tq *sqlc.Queries) {
			got, err := tq.LockOwnerCategoriesForUpdate(context.Background(), kim)
			if err != nil {
				t.Fatalf("LockOwnerCategoriesForUpdate 실패: %v", err)
			}
			all := []uuid.UUID{c1.ID, c2.ID, c3.ID, def.ID}
			slices.SortFunc(all, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
			if !slices.Equal(categoryIDs(got), all) {
				t.Errorf("잠금 순서 = %v, 기대 %v", categoryIDs(got), all)
			}
		})
	})

	t.Run("UC-07 LockCategoryForUpdate: 자기 것은 is_default와 함께, 남의 것은 0행", func(t *testing.T) {
		inTx(t, pool, func(tq *sqlc.Queries) {
			got, err := tq.LockCategoryForUpdate(context.Background(), sqlc.LockCategoryForUpdateParams{ID: def.ID, OwnerID: kim})
			if err != nil || !got.IsDefault {
				t.Errorf("LockCategoryForUpdate(기본) = %+v, %v", got, err)
			}
			_, err = tq.LockCategoryForUpdate(context.Background(), sqlc.LockCategoryForUpdateParams{ID: leeX.ID, OwnerID: kim})
			requireNoRows(t, "남의 카테고리 잠금", err)
		})
	})

	t.Run("Q-186 FOR UPDATE 잠금이 실제로 걸려 다른 트랜잭션의 NOWAIT 잠금이 실패", func(t *testing.T) {
		ctx := context.Background()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatalf("Begin 실패: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := sqlc.New(tx).LockCategoriesForUpdate(ctx, sqlc.LockCategoriesForUpdateParams{OwnerID: kim, Ids: want}); err != nil {
			t.Fatalf("LockCategoriesForUpdate 실패: %v", err)
		}
		_, err = pool.Exec(ctx, `SELECT 1 FROM categories WHERE id = $1 FOR UPDATE NOWAIT`, c2.ID)
		requirePgError(t, err, "55P03", "")
	})
}

// ---------------------------------------------------------------------
// 소속 일정 수·이동·삭제(UC-07, BR-15)
// ---------------------------------------------------------------------

func TestCategoryQueries_CountMoveDelete(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	lee := insertActiveMember(t, pool, "lee01")
	def := createDefault(t, q, kim, t0)
	work := createCategory(t, q, uuid.NewV7(), kim, "Work", t0)
	empty := createCategory(t, q, uuid.NewV7(), kim, "Empty", t0)
	leeDef := createDefault(t, q, lee, t0)
	leeX := createCategory(t, q, uuid.NewV7(), lee, "X", t0)

	s1 := insertSingleSchedule(t, pool, kim, work.ID, "w1")
	r1 := insertRecurringScheduleWithCompletions(t, pool, kim, work.ID, "w2", 2)
	insertSingleSchedule(t, pool, kim, def.ID, "d1")
	insertSingleSchedule(t, pool, lee, leeX.ID, "x1")

	count := func(owner, category uuid.UUID) int64 {
		t.Helper()
		n, err := q.CountSchedulesInCategory(ctx, sqlc.CountSchedulesInCategoryParams{OwnerID: owner, CategoryID: category})
		if err != nil {
			t.Fatalf("CountSchedulesInCategory 실패: %v", err)
		}
		return n
	}

	t.Run("EP-33 소속 일정 수 집계, 다른 소유자 조건이면 0", func(t *testing.T) {
		if n := count(kim, work.ID); n != 2 {
			t.Errorf("work 일정 수 = %d, 기대 2", n)
		}
		if n := count(kim, def.ID); n != 1 {
			t.Errorf("기본 일정 수 = %d, 기대 1", n)
		}
		if n := count(lee, work.ID); n != 0 {
			t.Errorf("남의 카테고리 일정 수 = %d, 기대 0", n)
		}
	})

	t.Run("BR-15 일정이 남은 카테고리 삭제는 fk_schedules_category_owner 위반(23503)", func(t *testing.T) {
		_, err := q.DeleteNonDefaultCategory(ctx, sqlc.DeleteNonDefaultCategoryParams{ID: work.ID, OwnerID: kim})
		requirePgError(t, err, "23503", "fk_schedules_category_owner")
	})

	t.Run("BR-12 다른 소유자 조건의 이동은 0행", func(t *testing.T) {
		n, err := q.MoveSchedulesToDefaultCategory(ctx, sqlc.MoveSchedulesToDefaultCategoryParams{OwnerID: lee, Now: t0, CategoryID: work.ID})
		execRows(t, "MoveSchedulesToDefaultCategory(남의 것)", 0, n, err)
	})

	t.Run("BR-15 소속 일정을 기본 카테고리로 이동", func(t *testing.T) {
		t1 := t0.Add(time.Hour)
		n, err := q.MoveSchedulesToDefaultCategory(ctx, sqlc.MoveSchedulesToDefaultCategoryParams{OwnerID: kim, Now: t1, CategoryID: work.ID})
		execRows(t, "MoveSchedulesToDefaultCategory", 2, n, err)
		if c := count(kim, work.ID); c != 0 {
			t.Errorf("이동 뒤 work 일정 수 = %d", c)
		}
		if c := count(kim, def.ID); c != 3 {
			t.Errorf("이동 뒤 기본 일정 수 = %d, 기대 3", c)
		}
		// 다른 회원의 기본 카테고리로 가지 않는다.
		if c := count(lee, leeDef.ID); c != 0 {
			t.Errorf("다른 회원 기본 카테고리 일정 수 = %d", c)
		}
		var updated time.Time
		if err := pool.QueryRow(ctx, `SELECT updated_at FROM schedules WHERE id = $1`, s1).Scan(&updated); err != nil || !updated.Equal(t1) {
			t.Errorf("이동한 일정 updated_at = %v, %v, 기대 %v", updated, err, t1)
		}
		if n := countRows(t, pool, `SELECT count(*) FROM schedule_completions WHERE schedule_id = $1`, r1); n != 2 {
			t.Errorf("이동한 반복 일정의 완료 기록 = %d, 기대 2(유지)", n)
		}
	})

	t.Run("BR-10 기본 카테고리 삭제는 0행", func(t *testing.T) {
		n, err := q.DeleteNonDefaultCategory(ctx, sqlc.DeleteNonDefaultCategoryParams{ID: def.ID, OwnerID: kim})
		execRows(t, "DeleteNonDefaultCategory(기본)", 0, n, err)
	})

	t.Run("BR-12 다른 소유자 조건의 삭제는 0행", func(t *testing.T) {
		n, err := q.DeleteNonDefaultCategory(ctx, sqlc.DeleteNonDefaultCategoryParams{ID: leeX.ID, OwnerID: kim})
		execRows(t, "DeleteNonDefaultCategory(남의 것)", 0, n, err)
	})

	t.Run("UC-07 이동 뒤 일반 카테고리 삭제는 1행", func(t *testing.T) {
		n, err := q.DeleteNonDefaultCategory(ctx, sqlc.DeleteNonDefaultCategoryParams{ID: work.ID, OwnerID: kim})
		execRows(t, "DeleteNonDefaultCategory(work)", 1, n, err)
		n, err = q.DeleteNonDefaultCategory(ctx, sqlc.DeleteNonDefaultCategoryParams{ID: empty.ID, OwnerID: kim})
		execRows(t, "DeleteNonDefaultCategory(빈 카테고리)", 1, n, err)
		_, err = q.GetCategory(ctx, sqlc.GetCategoryParams{ID: work.ID, OwnerID: kim})
		requireNoRows(t, "삭제된 카테고리", err)
		if n := countRows(t, pool, `SELECT count(*) FROM categories WHERE owner_id = $1`, lee); n != 2 {
			t.Errorf("다른 회원 카테고리 수 = %d, 기대 2", n)
		}
	})
}

// ---------------------------------------------------------------------
// 탈퇴 정리(UC-04, BR-07, 데이터 모델 6.4절·9.2절)
// ---------------------------------------------------------------------

func TestCategoryQueries_WithdrawalCleanup(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	lee := insertActiveMember(t, pool, "lee01")

	kimDef := createDefault(t, q, kim, t0)
	kimWork := createCategory(t, q, uuid.NewV7(), kim, "Work", t0)
	insertSingleSchedule(t, pool, kim, kimDef.ID, "k1")
	insertSingleSchedule(t, pool, kim, kimWork.ID, "k2")
	kimR := insertRecurringScheduleWithCompletions(t, pool, kim, kimWork.ID, "k3", 3)

	leeDef := createDefault(t, q, lee, t0)
	insertSingleSchedule(t, pool, lee, leeDef.ID, "l1")
	leeR := insertRecurringScheduleWithCompletions(t, pool, lee, leeDef.ID, "l2", 2)

	t.Run("9.2절 순서: 일정보다 카테고리를 먼저 지우면 23503", func(t *testing.T) {
		_, err := q.DeleteOwnerCategories(ctx, kim)
		requirePgError(t, err, "23503", "fk_schedules_category_owner")
	})

	t.Run("BR-07 소유자 일정 전체 삭제, 완료 기록은 CASCADE", func(t *testing.T) {
		n, err := q.DeleteOwnerSchedules(ctx, kim)
		execRows(t, "DeleteOwnerSchedules", 3, n, err)
		if n := countRows(t, pool, `SELECT count(*) FROM schedules WHERE owner_id = $1`, kim); n != 0 {
			t.Errorf("탈퇴 회원 일정 = %d", n)
		}
		if n := countRows(t, pool, `SELECT count(*) FROM schedule_completions WHERE schedule_id = $1`, kimR); n != 0 {
			t.Errorf("탈퇴 회원 완료 기록 = %d", n)
		}
	})

	t.Run("BR-07 BR-10 소유자 카테고리 전체(기본 포함) 삭제", func(t *testing.T) {
		n, err := q.DeleteOwnerCategories(ctx, kim)
		execRows(t, "DeleteOwnerCategories", 2, n, err)
		if n := countRows(t, pool, `SELECT count(*) FROM categories WHERE owner_id = $1`, kim); n != 0 {
			t.Errorf("탈퇴 회원 카테고리 = %d", n)
		}
	})

	t.Run("다른 회원의 일정·완료 기록·카테고리는 유지", func(t *testing.T) {
		if n := countRows(t, pool, `SELECT count(*) FROM schedules WHERE owner_id = $1`, lee); n != 2 {
			t.Errorf("다른 회원 일정 = %d, 기대 2", n)
		}
		if n := countRows(t, pool, `SELECT count(*) FROM schedule_completions WHERE schedule_id = $1`, leeR); n != 2 {
			t.Errorf("다른 회원 완료 기록 = %d, 기대 2", n)
		}
		if n := countRows(t, pool, `SELECT count(*) FROM categories WHERE owner_id = $1`, lee); n != 1 {
			t.Errorf("다른 회원 카테고리 = %d, 기대 1", n)
		}
	})

	t.Run("두 번째 실행은 0행", func(t *testing.T) {
		n, err := q.DeleteOwnerSchedules(ctx, kim)
		execRows(t, "DeleteOwnerSchedules(재실행)", 0, n, err)
		n, err = q.DeleteOwnerCategories(ctx, kim)
		execRows(t, "DeleteOwnerCategories(재실행)", 0, n, err)
	})
}
