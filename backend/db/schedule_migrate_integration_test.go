//go:build integration

// 일정 컨텍스트 마이그레이션(00002_schedule.sql) 통합 시험(DB-03, TEST-04, OPS-08).
// 기대값은 데이터 모델 문서(docs/6-erd.md) 1.4절·3.7~3.9절·4장·5장·8.5절·부록 A에서 옮겼다.
// 도우미(runInTx, requirePgError, checkColumns 등)는 migrate_integration_test.go에 있다.
package db_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tcalendar/backend/db"
	"tcalendar/backend/internal/testkit"
)

// ---------------------------------------------------------------------
// 기대 스키마 표(데이터 모델 3.7~3.9절, 4.1~4.3절, 8.5절, 부록 A)
// ---------------------------------------------------------------------

// scheduleTables는 00002_schedule.sql의 3개 테이블이다.
var scheduleTables = []tableSpec{
	{
		Name: "categories", // 3.7절
		Columns: []columnSpec{
			{Name: "id", Type: "uuid", Nullable: notNull, Default: "uuidv7()"},
			{Name: "owner_id", Type: "uuid", Nullable: notNull},
			{Name: "name", Type: "text", Nullable: notNull},
			// 3.7절 표: NULL N, 생성 컬럼(ASCII A~Z만 소문자, Q-181)
			{Name: "name_key", Type: "text", Nullable: notNull, Generated: true},
			{Name: "is_default", Type: "boolean", Nullable: notNull, Default: "false"},
			{Name: "created_at", Type: "timestamptz", Nullable: notNull, Default: "now()"},
			{Name: "updated_at", Type: "timestamptz", Nullable: notNull, Default: "now()"},
		},
		Constraints: []string{
			"pk_categories", "uq_categories_id_owner", "uq_categories_owner_name_key", "fk_categories_owner",
			"ck_categories_name_length", "ck_categories_default_name",
		},
		Indexes: []indexSpec{
			{Name: "pk_categories", Columns: "id", Unique: true},
			{Name: "uq_categories_id_owner", Columns: "id, owner_id", Unique: true},
			{Name: "uq_categories_owner_name_key", Columns: "owner_id, name_key", Unique: true},
			{Name: "uq_categories_owner_default", Columns: "owner_id", Unique: true, Partial: true},
		},
	},
	{
		Name: "schedules", // 3.8절
		Columns: []columnSpec{
			{Name: "id", Type: "uuid", Nullable: notNull, Default: "uuidv7()"},
			{Name: "owner_id", Type: "uuid", Nullable: notNull},
			{Name: "category_id", Type: "uuid", Nullable: notNull},
			{Name: "title", Type: "text", Nullable: notNull},
			{Name: "memo", Type: "text", Nullable: nullable},
			{Name: "is_all_day", Type: "boolean", Nullable: notNull},
			{Name: "start_at", Type: "timestamptz", Nullable: nullable},
			{Name: "end_at", Type: "timestamptz", Nullable: nullable},
			{Name: "start_date", Type: "date", Nullable: nullable},
			{Name: "end_date", Type: "date", Nullable: nullable},
			{Name: "recurrence_frequency", Type: "text", Nullable: nullable},
			{Name: "recurrence_weekdays", Type: "smallint", Nullable: nullable},
			{Name: "recurrence_until", Type: "date", Nullable: nullable},
			{Name: "is_recurring", Type: "boolean", Nullable: notNull},
			{Name: "input_local_start", Type: "timestamp", Nullable: nullable},
			{Name: "input_local_end", Type: "timestamp", Nullable: nullable},
			{Name: "input_time_zone", Type: "text", Nullable: nullable},
			{Name: "base_time_zone", Type: "text", Nullable: nullable},
			{Name: "series_last_end_at", Type: "timestamptz", Nullable: nullable},
			{Name: "series_last_end_date", Type: "date", Nullable: nullable},
			{Name: "occurrence_count", Type: "integer", Nullable: nullable},
			{Name: "matched_completion_count", Type: "integer", Nullable: nullable},
			{Name: "range_end_at", Type: "timestamptz", Nullable: nullable, Generated: true},
			{Name: "range_end_date", Type: "date", Nullable: nullable, Generated: true},
			{Name: "completed_at", Type: "timestamptz", Nullable: nullable},
			{Name: "created_at", Type: "timestamptz", Nullable: notNull, Default: "now()"},
			{Name: "updated_at", Type: "timestamptz", Nullable: notNull, Default: "now()"},
		},
		Constraints: []string{
			"pk_schedules", "uq_schedules_id_recurring", "fk_schedules_category_owner",
			"ck_schedules_title_length", "ck_schedules_memo_length",
			"ck_schedules_period_shape", "ck_schedules_period_order_at", "ck_schedules_period_order_date",
			"ck_schedules_is_recurring", "ck_schedules_frequency",
			"ck_schedules_weekdays_presence", "ck_schedules_weekdays_range", "ck_schedules_weekly_includes_start_all_day",
			"ck_schedules_until_requires_recurrence", "ck_schedules_until_after_start_all_day",
			"ck_schedules_input_local_all_or_none", "ck_schedules_input_local_presence", "ck_schedules_input_local_order",
			"ck_schedules_input_time_zone_length", "ck_schedules_base_time_zone_length",
			"ck_schedules_series_last_end_at", "ck_schedules_series_last_end_date",
			"ck_schedules_series_order_at", "ck_schedules_series_order_date",
			"ck_schedules_occurrence_count", "ck_schedules_matched_completion_count",
			"ck_schedules_completed_single",
		},
		Indexes: []indexSpec{
			{Name: "pk_schedules", Columns: "id", Unique: true},
			{Name: "uq_schedules_id_recurring", Columns: "id, is_recurring", Unique: true},
			{Name: "ix_schedules_category_start", Columns: "category_id, start_at"},
			{Name: "ix_schedules_owner", Columns: "owner_id"},
		},
	},
	{
		Name: "schedule_completions", // 3.9절
		Columns: []columnSpec{
			{Name: "schedule_id", Type: "uuid", Nullable: notNull},
			{Name: "occurrence_date", Type: "date", Nullable: notNull},
			{Name: "is_recurring", Type: "boolean", Nullable: notNull, Default: "true"},
			{Name: "completed_at", Type: "timestamptz", Nullable: notNull, Default: "now()"},
		},
		Constraints: []string{"pk_schedule_completions", "fk_schedule_completions_schedule", "ck_schedule_completions_recurring"},
		Indexes: []indexSpec{
			{Name: "pk_schedule_completions", Columns: "schedule_id, occurrence_date", Unique: true},
		},
	},
}

// scheduleForeignKeys는 4.3절 일정 컨텍스트 외래 키다(Q-186: 업무 데이터는 연쇄 삭제하지 않음).
var scheduleForeignKeys = []fkSpec{
	{Name: "fk_categories_owner", Table: "categories", Columns: "owner_id", RefTable: "members", RefColumns: "id", OnDelete: "a", OnUpdate: "a"},
	{Name: "fk_schedules_category_owner", Table: "schedules", Columns: "category_id, owner_id", RefTable: "categories", RefColumns: "id, owner_id", OnDelete: "a", OnUpdate: "a"},
	{Name: "fk_schedule_completions_schedule", Table: "schedule_completions", Columns: "schedule_id, is_recurring", RefTable: "schedules", RefColumns: "id, is_recurring", OnDelete: "c", OnUpdate: "a"},
}

var scheduleEnumChecks = []enumCheckSpec{
	// RecurrenceFrequency(도메인 4.4절)
	{Constraint: "ck_schedules_frequency", Values: []string{"YEARLY", "MONTHLY", "WEEKLY", "DAILY"}},
}

// ---------------------------------------------------------------------
// 시험 데이터(고정 ID·고정 시각, PR-07)
// 2027-01-10은 일요일, 2027-01-11은 월요일이다.
// ---------------------------------------------------------------------

const (
	catADefault = "01960000-0000-7000-8000-0000000000c0"
	catA        = "01960000-0000-7000-8000-0000000000ca"
	catA2       = "01960000-0000-7000-8000-0000000000cb"
	catB        = "01960000-0000-7000-8000-0000000000cc"
	schedule1   = "01960000-0000-7000-8000-0000000000d1"
	schedule2   = "01960000-0000-7000-8000-0000000000d2"
)

func lit(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func categorySQL(id, owner, name string, isDefault bool) string {
	return fmt.Sprintf(`INSERT INTO categories (id, owner_id, name, is_default, created_at, updated_at)
		VALUES ('%s', '%s', %s, %t, '%s', '%s')`, id, owner, lit(name), isDefault, t1, t1)
}

// row는 schedules 한 행의 컬럼 → SQL 리터럴이다. with로 바꾼 사본을 만든다.
type row map[string]string

func (r row) with(kv ...string) row {
	c := maps.Clone(r)
	for i := 0; i+1 < len(kv); i += 2 {
		c[kv[i]] = kv[i+1]
	}
	return c
}

func (r row) sql() string {
	cols := slices.Sorted(maps.Keys(r))
	vals := make([]string, len(cols))
	for i, c := range cols {
		vals[i] = r[c]
	}
	return "INSERT INTO schedules (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(vals, ", ") + ")"
}

// timedSingle: 시각 단일 일정(회원 A, 카테고리 catA).
var timedSingle = row{
	"id": lit(schedule1), "owner_id": lit(memberA), "category_id": lit(catA),
	"title": lit("회의"), "is_all_day": "false", "is_recurring": "false",
	"start_at": lit("2027-01-11T01:00:00Z"), "end_at": lit("2027-01-11T02:00:00Z"),
	"created_at": lit(t1), "updated_at": lit(t1),
}

// allDaySingle: 종일 단일 일정.
var allDaySingle = row{
	"id": lit(schedule1), "owner_id": lit(memberA), "category_id": lit(catA),
	"title": lit("휴가"), "is_all_day": "true", "is_recurring": "false",
	"start_date": lit("2027-01-11"), "end_date": lit("2027-01-12"),
	"created_at": lit(t1), "updated_at": lit(t1),
}

// timedWeekly: 시각 매주(월) 반복, 종료일 있음(5.3절·5.4절의 입력·파생 값 모두 채움).
var timedWeekly = timedSingle.with(
	"is_recurring", "true", "recurrence_frequency", lit("WEEKLY"), "recurrence_weekdays", "2",
	"recurrence_until", lit("2027-01-25"),
	"input_local_start", lit("2027-01-11 10:00"), "input_local_end", lit("2027-01-11 11:00"),
	"input_time_zone", lit("Asia/Seoul"), "base_time_zone", lit("Asia/Seoul"),
	"series_last_end_at", lit("2027-01-25T02:00:00Z"), "occurrence_count", "3", "matched_completion_count", "0",
)

// timedDailyOpen: 시각 매일 반복, 무기한(series_*·occurrence_count NULL).
var timedDailyOpen = timedSingle.with(
	"is_recurring", "true", "recurrence_frequency", lit("DAILY"),
	"input_local_start", lit("2027-01-11 10:00"), "input_local_end", lit("2027-01-11 11:00"),
	"input_time_zone", lit("Asia/Seoul"), "base_time_zone", lit("Asia/Seoul"),
	"matched_completion_count", "0",
)

// allDayWeekly: 종일 매주(월) 반복, 시작 2027-01-11(월), 종료일 있음.
var allDayWeekly = allDaySingle.with(
	"end_date", lit("2027-01-11"),
	"is_recurring", "true", "recurrence_frequency", lit("WEEKLY"), "recurrence_weekdays", "2",
	"recurrence_until", lit("2027-01-25"), "series_last_end_date", lit("2027-01-25"),
	"occurrence_count", "3", "matched_completion_count", "0",
)

// allDayDailyOpen: 종일 매일 반복, 무기한.
var allDayDailyOpen = allDaySingle.with(
	"end_date", lit("2027-01-11"),
	"is_recurring", "true", "recurrence_frequency", lit("DAILY"), "matched_completion_count", "0",
)

// scheduleBase: 회원 A·B와 각자의 기본·일반 카테고리.
var scheduleBase = []string{
	activeMemberSQL(memberA, "kim01", "kim@example.com"),
	activeMemberSQL(memberB, "lee02", "lee@example.com"),
	categorySQL(catADefault, memberA, "기본", true),
	categorySQL(catA, memberA, "Work", false),
	categorySQL(catA2, memberA, "Home", false),
	categorySQL(catB, memberB, "Work", false),
}

func withBase(extra ...string) []string { return slices.Concat(scheduleBase, extra) }

func completionSQL(scheduleID, date string) string {
	return fmt.Sprintf(`INSERT INTO schedule_completions (schedule_id, occurrence_date, completed_at)
		VALUES ('%s', '%s', '%s')`, scheduleID, date, t1)
}

type violationCase struct {
	name, code, constraint string
	setup                  []string
	stmt                   string
}

type allowedCase struct {
	name  string
	setup []string
	stmt  string
}

func runViolations(t *testing.T, pool *pgxpool.Pool, cases []violationCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			requirePgError(t, runInTx(t, pool, c.setup, c.stmt), c.code, c.constraint)
		})
	}
}

func runAllowed(t *testing.T, pool *pgxpool.Pool, cases []allowedCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := runInTx(t, pool, c.setup, c.stmt); err != nil {
				t.Fatalf("허용되어야 하나 거부됨: %v\n%s", err, c.stmt)
			}
		})
	}
}

// ---------------------------------------------------------------------
// 구조 시험
// ---------------------------------------------------------------------

// 데이터 모델 1.4절: 3개 테이블의 컬럼·제약·인덱스 이름이 3.7~3.9절, 4장, 8.5절과 같다.
func TestSchedule_ERD14_TablesConstraintsIndexes(t *testing.T) {
	pool := migratedPool(t)

	for _, spec := range scheduleTables {
		t.Run("ERD-3 "+spec.Name, func(t *testing.T) {
			checkColumns(t, pool, spec)
			checkConstraints(t, pool, spec)
			checkIndexes(t, pool, spec)
		})
	}

	t.Run("ERD-4.3 외래 키 대상과 삭제·갱신 동작", func(t *testing.T) {
		for _, fk := range scheduleForeignKeys {
			checkForeignKey(t, pool, fk)
		}
	})

	t.Run("Q-271 열거형 CHECK 값", func(t *testing.T) {
		for _, ec := range scheduleEnumChecks {
			var def string
			if err := pool.QueryRow(context.Background(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint
				WHERE contype = 'c' AND conname = $1`, ec.Constraint).Scan(&def); err != nil {
				t.Fatalf("%s 조회 실패: %v", ec.Constraint, err)
			}
			var got []string
			for _, m := range quotedLiteralRe.FindAllStringSubmatch(def, -1) {
				got = append(got, m[1])
			}
			requireSameSet(t, ec.Constraint+" 값("+def+")", ec.Values, got)
		}
	})
}

func checkForeignKey(t *testing.T, pool *pgxpool.Pool, fk fkSpec) {
	t.Helper()
	var table, ref, cols, refCols, onDelete, onUpdate string
	err := pool.QueryRow(context.Background(), `
		SELECT c.conrelid::regclass::text, c.confrelid::regclass::text,
		       (SELECT string_agg(a.attname, ', ' ORDER BY k.ord) FROM unnest(c.conkey) WITH ORDINALITY k(n, ord)
		          JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.n),
		       (SELECT string_agg(a.attname, ', ' ORDER BY k.ord) FROM unnest(c.confkey) WITH ORDINALITY k(n, ord)
		          JOIN pg_attribute a ON a.attrelid = c.confrelid AND a.attnum = k.n),
		       c.confdeltype::text, c.confupdtype::text
		FROM pg_constraint c WHERE c.contype = 'f' AND c.conname = $1`, fk.Name).
		Scan(&table, &ref, &cols, &refCols, &onDelete, &onUpdate)
	if err != nil {
		t.Errorf("%s 조회 실패: %v", fk.Name, err)
		return
	}
	got := fkSpec{Name: fk.Name, Table: table, Columns: cols, RefTable: ref, RefColumns: refCols, OnDelete: onDelete, OnUpdate: onUpdate}
	if got != fk {
		t.Errorf("%s\n 기대: %+v\n 실제: %+v", fk.Name, fk, got)
	}
}

// OPS-08, 데이터 모델 10.1절: 00002만 되돌리면 회원 테이블만 남고, 다시 올리면 전체가 생긴다.
func TestSchedule_OPS08_DownToMemberOnly(t *testing.T) {
	url := testkit.TempDatabase(t)
	pool := testkit.Pool(t, url)
	p := testkit.Migrator(t, url)
	ctx := context.Background()

	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("Up 실패: %v", err)
	}
	if _, err := p.DownTo(ctx, 1); err != nil {
		t.Fatalf("DownTo(1) 실패: %v", err)
	}
	requireSameSet(t, "DownTo(1) 뒤 public 테이블", tableNames(memberTables), queryStrings(t, pool, publicTablesSQL, gooseVersionTable))
	if v, err := p.GetDBVersion(ctx); err != nil || v != 1 {
		t.Fatalf("DownTo(1) 뒤 버전 %d(%v), 기대 1", v, err)
	}
	// 일정 컨텍스트의 인덱스가 남지 않아야 한다.
	if left := queryStrings(t, pool, `SELECT indexname FROM pg_indexes WHERE schemaname = 'public'
		AND (indexname LIKE '%categor%' OR indexname LIKE '%schedule%')`); len(left) != 0 {
		t.Fatalf("DownTo(1) 뒤 남은 일정 인덱스: %v", left)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("다시 Up 실패: %v", err)
	}
	requireSameSet(t, "다시 Up 뒤 public 테이블", tableNames(expectedTables), queryStrings(t, pool, publicTablesSQL, gooseVersionTable))
}

// Q-271, 데이터 모델 5.3절: 마이그레이션 파일 주석에 요일 비트가 Weekday SUN~SAT 순서(일 1 … 토 64)로 적혀 있다.
func TestSchedule_Q271_WeekdayBitsComment(t *testing.T) {
	src, err := fs.ReadFile(db.Migrations, "migrations/00002_schedule.sql")
	if err != nil {
		t.Fatalf("00002_schedule.sql 읽기 실패: %v", err)
	}
	var comments []string
	for line := range strings.Lines(string(src)) {
		if i := strings.Index(line, "--"); i >= 0 {
			comments = append(comments, line[i:])
		}
	}
	text := strings.Join(comments, "\n")
	pos := -1
	for _, day := range []string{"SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"} {
		i := strings.Index(text[pos+1:], day)
		if i < 0 {
			t.Fatalf("주석에 %s가 없거나 SUN~SAT 순서가 아니다\n%s", day, text)
		}
		pos += 1 + i
	}
	for _, bit := range []string{"1", "64", "127"} {
		if !strings.Contains(text, bit) {
			t.Errorf("요일 비트 주석에 %s가 없다", bit)
		}
	}
}

// ---------------------------------------------------------------------
// 카테고리 규칙
// ---------------------------------------------------------------------

// BR-14, Q-39, Q-181, NFR-14: 카테고리명은 회원 안에서 영문 대소문자만 무시하고 유일하다.
func TestSchedule_BR14_CategoryNameCaseInsensitiveUnique(t *testing.T) {
	pool := migratedPool(t)
	members := []string{
		activeMemberSQL(memberA, "kim01", "kim@example.com"),
		activeMemberSQL(memberB, "lee02", "lee@example.com"),
	}
	withWork := append(slices.Clone(members), categorySQL(catA, memberA, "Work", false))

	runViolations(t, pool, []violationCase{
		{name: "BR-14 같은 소유자 Work 다음 work 거부", code: "23505", constraint: "uq_categories_owner_name_key",
			setup: withWork, stmt: categorySQL(catA2, memberA, "work", false)},
		{name: "BR-14 같은 소유자 Work 다음 WORK 거부", code: "23505", constraint: "uq_categories_owner_name_key",
			setup: withWork, stmt: categorySQL(catA2, memberA, "WORK", false)},
		{name: "BR-14 이름 변경으로 중복 거부", code: "23505", constraint: "uq_categories_owner_name_key",
			setup: append(slices.Clone(withWork), categorySQL(catA2, memberA, "Home", false)),
			stmt:  `UPDATE categories SET name = 'wOrK' WHERE id = '` + catA2 + `'`},
		{name: "BR-13 이름 21자", code: "23514", constraint: "ck_categories_name_length",
			setup: members, stmt: categorySQL(catA, memberA, strings.Repeat("가", 21), false)},
		{name: "BR-13 빈 이름", code: "23514", constraint: "ck_categories_name_length",
			setup: members, stmt: categorySQL(catA, memberA, "", false)},
		{name: "BR-12 없는 회원의 카테고리", code: "23503", constraint: "fk_categories_owner",
			stmt: categorySQL(catA, memberA, "Work", false)},
	})

	runAllowed(t, pool, []allowedCase{
		{name: "BR-14 다른 소유자의 같은 이름 허용", setup: withWork, stmt: categorySQL(catB, memberB, "work", false)},
		{name: "Q-181 ASCII 밖 문자는 접지 않는다(É와 é는 다른 이름)",
			setup: append(slices.Clone(members), categorySQL(catA, memberA, "Été", false)),
			stmt:  categorySQL(catA2, memberA, "été", false)},
		{name: "BR-13 이름 20자(코드 포인트)", setup: members, stmt: categorySQL(catA, memberA, strings.Repeat("가", 20), false)},
	})

	t.Run("Q-181 name_key는 ASCII A~Z만 소문자로 바꾼 STORED 값", func(t *testing.T) {
		ctx := context.Background()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, s := range members {
			if _, err := tx.Exec(ctx, s); err != nil {
				t.Fatal(err)
			}
		}
		want := map[string][2]string{ // id → (name, name_key)
			catA:  {"Work Plan", "work plan"},
			catA2: {"ÉLAN Äb", "Élan Äb"},
		}
		for id, v := range want {
			if _, err := tx.Exec(ctx, categorySQL(id, memberA, v[0], false)); err != nil {
				t.Fatalf("삽입 실패: %v", err)
			}
		}
		for id, v := range want {
			var name, key string
			if err := tx.QueryRow(ctx, `SELECT name, name_key FROM categories WHERE id = $1`, id).Scan(&name, &key); err != nil {
				t.Fatal(err)
			}
			if name != v[0] || key != v[1] {
				t.Errorf("name %q → name_key %q, 기대 원문 %q·키 %q", name, key, v[0], v[1])
			}
		}
	})

	t.Run("Q-181 name_key에 직접 값을 넣을 수 없다", func(t *testing.T) {
		err := runInTx(t, pool, members, `INSERT INTO categories (owner_id, name, name_key) VALUES ('`+memberA+`', 'Work', 'work')`)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "428C9" {
			t.Fatalf("428C9(generated_always)를 기대했으나 %v", err)
		}
	})
}

// BR-10, Q-100: 기본 카테고리는 회원당 1개이고 이름은 '기본'으로 고정된다.
func TestSchedule_BR10_SingleDefaultCategory(t *testing.T) {
	pool := migratedPool(t)
	members := []string{
		activeMemberSQL(memberA, "kim01", "kim@example.com"),
		activeMemberSQL(memberB, "lee02", "lee@example.com"),
	}
	withDefault := append(slices.Clone(members), categorySQL(catADefault, memberA, "기본", true))

	t.Run("BR-10 같은 소유자 두 번째 기본 카테고리 23505", func(t *testing.T) {
		// 두 번째 기본 카테고리도 이름이 '기본'이어야 하므로(ck_categories_default_name)
		// 이름 유일 인덱스와 기본 유일 인덱스가 함께 위반된다. 어느 쪽이 먼저 보고돼도 23505다.
		err := runInTx(t, pool, withDefault, categorySQL(catA, memberA, "기본", true))
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" ||
			(pgErr.ConstraintName != "uq_categories_owner_default" && pgErr.ConstraintName != "uq_categories_owner_name_key") {
			t.Fatalf("23505 uq_categories_owner_default/uq_categories_owner_name_key를 기대했으나 %v", err)
		}
		t.Logf("두 번째 기본 카테고리: 23505 %s가 보고됨", pgErr.ConstraintName)
	})

	t.Run("BR-10 uq_categories_owner_default는 (owner_id) WHERE is_default 부분 유일 인덱스", func(t *testing.T) {
		var def string
		if err := pool.QueryRow(context.Background(), `SELECT indexdef FROM pg_indexes
			WHERE schemaname = 'public' AND indexname = 'uq_categories_owner_default'`).Scan(&def); err != nil {
			t.Fatalf("uq_categories_owner_default 조회 실패: %v", err)
		}
		if !strings.HasPrefix(def, "CREATE UNIQUE INDEX") || !strings.Contains(def, "categories USING btree (owner_id) WHERE is_default") {
			t.Fatalf("인덱스 정의 불일치: %s", def)
		}
	})

	t.Run("BR-10 uq_categories_owner_default 단독 검증(이름 유일 제약을 거래 안에서만 뗌)", func(t *testing.T) {
		setup := append(slices.Clone(withDefault), `ALTER TABLE categories DROP CONSTRAINT uq_categories_owner_name_key`)
		requirePgError(t, runInTx(t, pool, setup, categorySQL(catA, memberA, "기본", true)), "23505", "uq_categories_owner_default")
	})

	runViolations(t, pool, []violationCase{
		{name: "BR-10 기본 카테고리 이름이 기본이 아님", code: "23514", constraint: "ck_categories_default_name",
			setup: members, stmt: categorySQL(catADefault, memberA, "Default", true)},
		{name: "BR-10 기본 카테고리 이름 변경 거부", code: "23514", constraint: "ck_categories_default_name",
			setup: withDefault, stmt: `UPDATE categories SET name = '일반' WHERE id = '` + catADefault + `'`},
		{name: "BR-10 일반 카테고리를 기본으로 바꾸면 이름 규칙 위반", code: "23514", constraint: "ck_categories_default_name",
			setup: append(slices.Clone(members), categorySQL(catA, memberA, "Work", false)),
			stmt:  `UPDATE categories SET is_default = true WHERE id = '` + catA + `'`},
	})

	runAllowed(t, pool, []allowedCase{
		{name: "BR-10 다른 소유자의 기본 카테고리 허용", setup: withDefault, stmt: categorySQL(catB, memberB, "기본", true)},
		{name: "BR-10 기본 카테고리 옆 일반 카테고리 허용", setup: withDefault, stmt: categorySQL(catA, memberA, "Work", false)},
		{name: "BR-10 is_default 기본값 false", setup: withDefault,
			stmt: `INSERT INTO categories (owner_id, name) VALUES ('` + memberA + `', 'Work')`},
	})
}

// ---------------------------------------------------------------------
// 일정 규칙
// ---------------------------------------------------------------------

// BR-22, Q-11, Q-111: 기간 형식과 시작 ≤ 종료(길이 0 허용, 데이터 모델 5.1절).
func TestSchedule_BR22_AllDayPeriodOrder(t *testing.T) {
	pool := migratedPool(t)
	base := withBase()

	runViolations(t, pool, []violationCase{
		{name: "BR-22 종일 시작일 > 종료일", code: "23514", constraint: "ck_schedules_period_order_date",
			setup: base, stmt: allDaySingle.with("start_date", lit("2027-01-12"), "end_date", lit("2027-01-11")).sql()},
		{name: "BR-22 시각 시작 > 종료", code: "23514", constraint: "ck_schedules_period_order_at",
			setup: base, stmt: timedSingle.with("start_at", lit("2027-01-11T02:00:01Z"), "end_at", lit("2027-01-11T02:00:00Z")).sql()},
		{name: "BR-22 종일 일정에 일시가 있음", code: "23514", constraint: "ck_schedules_period_shape",
			setup: base, stmt: allDaySingle.with("start_at", lit("2027-01-11T01:00:00Z"), "end_at", lit("2027-01-11T02:00:00Z")).sql()},
		{name: "BR-22 시각 일정에 날짜가 있음", code: "23514", constraint: "ck_schedules_period_shape",
			setup: base, stmt: timedSingle.with("start_date", lit("2027-01-11"), "end_date", lit("2027-01-11")).sql()},
		{name: "BR-22 시각 일정 종료 없음", code: "23514", constraint: "ck_schedules_period_shape",
			setup: base, stmt: timedSingle.with("end_at", "NULL").sql()},
		{name: "BR-22 종일 일정 기간 없음", code: "23514", constraint: "ck_schedules_period_shape",
			setup: base, stmt: allDaySingle.with("start_date", "NULL", "end_date", "NULL").sql()},
		{name: "BR-21 제목 빈 값", code: "23514", constraint: "ck_schedules_title_length",
			setup: base, stmt: timedSingle.with("title", lit("")).sql()},
		{name: "BR-21 제목 101자", code: "23514", constraint: "ck_schedules_title_length",
			setup: base, stmt: timedSingle.with("title", lit(strings.Repeat("가", 101))).sql()},
		{name: "BR-21 메모 빈 값", code: "23514", constraint: "ck_schedules_memo_length",
			setup: base, stmt: timedSingle.with("memo", lit("")).sql()},
		{name: "BR-21 메모 1,001자", code: "23514", constraint: "ck_schedules_memo_length",
			setup: base, stmt: timedSingle.with("memo", lit(strings.Repeat("가", 1001))).sql()},
	})

	runAllowed(t, pool, []allowedCase{
		{name: "BR-22 시각 일정 길이 0(start_at = end_at)", setup: base,
			stmt: timedSingle.with("start_at", lit("2027-01-11T01:00:00Z"), "end_at", lit("2027-01-11T01:00:00Z")).sql()},
		{name: "BR-22 종일 일정 하루(시작일 = 종료일)", setup: base,
			stmt: allDaySingle.with("end_date", lit("2027-01-11")).sql()},
		{name: "BR-21 제목 100자·메모 1,000자", setup: base,
			stmt: timedSingle.with("title", lit(strings.Repeat("가", 100)), "memo", lit(strings.Repeat("가", 1000))).sql()},
		{name: "BR-21 메모 NULL", setup: base, stmt: timedSingle.sql()},
	})
}

// Q-271, BR-28, 데이터 모델 5.3절: 요일 비트는 일 1 … 토 64(SUN~SAT), 1~127, 매주 반복에만.
func TestSchedule_Q271_WeekdayBits(t *testing.T) {
	pool := migratedPool(t)
	base := withBase()
	sunday := allDayWeekly.with("start_date", lit("2027-01-10"), "end_date", lit("2027-01-10"),
		"recurrence_until", lit("2027-01-24"), "series_last_end_date", lit("2027-01-24"))

	runViolations(t, pool, []violationCase{
		{name: "Q-271 요일 비트 0 거부", code: "23514", constraint: "ck_schedules_weekdays_range",
			setup: base, stmt: timedWeekly.with("recurrence_weekdays", "0").sql()},
		{name: "Q-271 요일 비트 128 거부", code: "23514", constraint: "ck_schedules_weekdays_range",
			setup: base, stmt: timedWeekly.with("recurrence_weekdays", "128").sql()},
		{name: "BR-28 매일 반복에 요일 값", code: "23514", constraint: "ck_schedules_weekdays_presence",
			setup: base, stmt: timedDailyOpen.with("recurrence_weekdays", "2").sql()},
		{name: "BR-28 단일 일정에 요일 값", code: "23514", constraint: "ck_schedules_weekdays_presence",
			setup: base, stmt: timedSingle.with("recurrence_weekdays", "2").sql()},
		{name: "BR-28 매주 반복에 요일 없음", code: "23514", constraint: "ck_schedules_weekdays_presence",
			setup: base, stmt: timedWeekly.with("recurrence_weekdays", "NULL").sql()},
		{name: "Q-28 종일 매주 반복(월 시작)이 화요일(4)만", code: "23514", constraint: "ck_schedules_weekly_includes_start_all_day",
			setup: base, stmt: allDayWeekly.with("recurrence_weekdays", "4").sql()},
		{name: "Q-271 일요일 시작인데 토요일 비트(64)만", code: "23514", constraint: "ck_schedules_weekly_includes_start_all_day",
			setup: base, stmt: sunday.with("recurrence_weekdays", "64").sql()},
		{name: "Q-271 일요일 시작인데 월요일 비트(2)만(비트 0부터 SUN)", code: "23514", constraint: "ck_schedules_weekly_includes_start_all_day",
			setup: base, stmt: sunday.with("recurrence_weekdays", "2").sql()},
	})

	runAllowed(t, pool, []allowedCase{
		{name: "Q-271 요일 비트 1(일) 허용", setup: base, stmt: timedWeekly.with("recurrence_weekdays", "1").sql()},
		{name: "Q-271 요일 비트 127(전 요일) 허용", setup: base, stmt: timedWeekly.with("recurrence_weekdays", "127").sql()},
		{name: "Q-271 일요일 시작 종일 매주 반복 SUN=1", setup: base, stmt: sunday.with("recurrence_weekdays", "1").sql()},
		{name: "Q-271 월요일 시작 종일 매주 반복 MON=2", setup: base, stmt: allDayWeekly.sql()},
		{name: "Q-271 토요일 시작 종일 매주 반복 SAT=64", setup: base,
			stmt: allDayWeekly.with("start_date", lit("2027-01-16"), "end_date", lit("2027-01-16"), "recurrence_weekdays", "64",
				"recurrence_until", lit("2027-01-30"), "series_last_end_date", lit("2027-01-30")).sql()},
		{name: "Q-141 시각 매주 반복은 시작일 요일을 DB에서 검사하지 않음", setup: base,
			stmt: timedWeekly.with("recurrence_weekdays", "4").sql()},
	})
}

// BR-28, Q-27, Q-70, Q-182, Q-189, BR-24, BR-60: 반복 주기·종료일·입력 현지 일시·파생 값·완료 CHECK.
func TestSchedule_BR28_RecurrenceChecks(t *testing.T) {
	pool := migratedPool(t)
	base := withBase()

	runViolations(t, pool, []violationCase{
		// ck_schedules_frequency, ck_schedules_is_recurring
		{name: "BR-28 주기 목록 밖 HOURLY", code: "23514", constraint: "ck_schedules_frequency",
			setup: base, stmt: timedDailyOpen.with("recurrence_frequency", lit("HOURLY")).sql()},
		{name: "Q-271 주기 소문자 daily", code: "23514", constraint: "ck_schedules_frequency",
			setup: base, stmt: timedDailyOpen.with("recurrence_frequency", lit("daily")).sql()},
		{name: "Q-182 is_recurring이 주기와 다름", code: "23514", constraint: "ck_schedules_is_recurring",
			setup: base, stmt: timedSingle.with("is_recurring", "true").sql()},

		// ck_schedules_until_*
		{name: "BR-28 단일 일정에 종료일", code: "23514", constraint: "ck_schedules_until_requires_recurrence",
			setup: base, stmt: allDaySingle.with("recurrence_until", lit("2027-01-20"),
				"series_last_end_date", lit("2027-01-12"), "occurrence_count", "1").sql()},
		{name: "Q-70 종일 반복 종료일 < 시작일", code: "23514", constraint: "ck_schedules_until_after_start_all_day",
			setup: base, stmt: allDayDailyOpen.with("recurrence_until", lit("2027-01-10"),
				"series_last_end_date", lit("2027-01-11"), "occurrence_count", "1").sql()},

		// ck_schedules_input_local_*, 시간대 길이
		{name: "Q-189 입력 값 4개 중 3개만(base_time_zone 없음)", code: "23514", constraint: "ck_schedules_input_local_all_or_none",
			setup: base, stmt: timedWeekly.with("base_time_zone", "NULL").sql()},
		{name: "Q-182 시각 반복인데 입력 현지 일시 없음", code: "23514", constraint: "ck_schedules_input_local_presence",
			setup: base, stmt: timedDailyOpen.with("input_local_start", "NULL", "input_local_end", "NULL",
				"input_time_zone", "NULL", "base_time_zone", "NULL").sql()},
		{name: "Q-182 시각 단일 일정에 입력 현지 일시", code: "23514", constraint: "ck_schedules_input_local_presence",
			setup: base, stmt: timedSingle.with("input_local_start", lit("2027-01-11 10:00"), "input_local_end", lit("2027-01-11 11:00"),
				"input_time_zone", lit("Asia/Seoul"), "base_time_zone", lit("Asia/Seoul")).sql()},
		{name: "Q-182 종일 반복에 입력 현지 일시", code: "23514", constraint: "ck_schedules_input_local_presence",
			setup: base, stmt: allDayDailyOpen.with("input_local_start", lit("2027-01-11 00:00"), "input_local_end", lit("2027-01-11 00:00"),
				"input_time_zone", lit("Asia/Seoul"), "base_time_zone", lit("Asia/Seoul")).sql()},
		{name: "Q-189 입력 현지 시작 > 종료", code: "23514", constraint: "ck_schedules_input_local_order",
			setup: base, stmt: timedWeekly.with("input_local_start", lit("2027-01-11 11:00:01"), "input_local_end", lit("2027-01-11 11:00")).sql()},
		{name: "Q-85 입력 시간대 65자", code: "23514", constraint: "ck_schedules_input_time_zone_length",
			setup: base, stmt: timedWeekly.with("input_time_zone", lit(strings.Repeat("A", 65))).sql()},
		{name: "Q-85 계산 시간대 65자", code: "23514", constraint: "ck_schedules_base_time_zone_length",
			setup: base, stmt: timedWeekly.with("base_time_zone", lit(strings.Repeat("A", 65))).sql()},

		// ck_schedules_series_*, occurrence_count, matched_completion_count
		{name: "BR-26 시각 반복 종료일 있는데 마지막 회차 종료 없음", code: "23514", constraint: "ck_schedules_series_last_end_at",
			setup: base, stmt: timedWeekly.with("series_last_end_at", "NULL").sql()},
		{name: "BR-26 시각 무기한 반복에 마지막 회차 종료", code: "23514", constraint: "ck_schedules_series_last_end_at",
			setup: base, stmt: timedDailyOpen.with("series_last_end_at", lit("2027-01-25T02:00:00Z")).sql()},
		{name: "BR-26 종일 반복 종료일 있는데 마지막 회차 종료일 없음", code: "23514", constraint: "ck_schedules_series_last_end_date",
			setup: base, stmt: allDayWeekly.with("series_last_end_date", "NULL").sql()},
		{name: "BR-26 마지막 회차 종료 < 첫 회차 종료(시각)", code: "23514", constraint: "ck_schedules_series_order_at",
			setup: base, stmt: timedWeekly.with("series_last_end_at", lit("2027-01-11T01:59:59Z")).sql()},
		{name: "BR-26 마지막 회차 종료일 < 첫 회차 종료일(종일)", code: "23514", constraint: "ck_schedules_series_order_date",
			setup: base, stmt: allDayWeekly.with("series_last_end_date", lit("2027-01-10")).sql()},
		{name: "BR-26 총 회차 수 0", code: "23514", constraint: "ck_schedules_occurrence_count",
			setup: base, stmt: timedWeekly.with("occurrence_count", "0", "matched_completion_count", "0").sql()},
		{name: "BR-26 종료일 있는데 총 회차 수 없음", code: "23514", constraint: "ck_schedules_occurrence_count",
			setup: base, stmt: timedWeekly.with("occurrence_count", "NULL").sql()},
		{name: "Q-138 일치 완료 수 > 총 회차 수", code: "23514", constraint: "ck_schedules_matched_completion_count",
			setup: base, stmt: timedWeekly.with("matched_completion_count", "4").sql()},
		{name: "Q-138 일치 완료 수 음수", code: "23514", constraint: "ck_schedules_matched_completion_count",
			setup: base, stmt: timedDailyOpen.with("matched_completion_count", "-1").sql()},
		{name: "Q-182 반복 일정인데 일치 완료 수 없음", code: "23514", constraint: "ck_schedules_matched_completion_count",
			setup: base, stmt: timedDailyOpen.with("matched_completion_count", "NULL").sql()},

		// ck_schedules_completed_single, 완료 기록
		{name: "BR-24 반복 일정에 단일 완료 시각", code: "23514", constraint: "ck_schedules_completed_single",
			setup: base, stmt: timedWeekly.with("completed_at", lit(t1)).sql()},
		{name: "BR-60 단일 → 반복 전환에 완료 시각을 남김", code: "23514", constraint: "ck_schedules_completed_single",
			setup: withBase(timedSingle.with("completed_at", lit(t1)).sql()),
			stmt: `UPDATE schedules SET recurrence_frequency = 'DAILY', is_recurring = true, matched_completion_count = 0,
				input_local_start = '2027-01-11 10:00', input_local_end = '2027-01-11 11:00',
				input_time_zone = 'Asia/Seoul', base_time_zone = 'Asia/Seoul' WHERE id = '` + schedule1 + `'`},
		{name: "BR-60 완료 기록 is_recurring false", code: "23514", constraint: "ck_schedule_completions_recurring",
			setup: withBase(timedWeekly.sql()),
			stmt:  `INSERT INTO schedule_completions (schedule_id, occurrence_date, is_recurring) VALUES ('` + schedule1 + `', '2027-01-11', false)`},
		{name: "Q-32 같은 회차 완료 기록 두 번", code: "23505", constraint: "pk_schedule_completions",
			setup: withBase(timedWeekly.sql(), completionSQL(schedule1, "2027-01-11")),
			stmt:  completionSQL(schedule1, "2027-01-11")},
	})

	runAllowed(t, pool, []allowedCase{
		{name: "BR-28 주기 4종 YEARLY", setup: base, stmt: timedDailyOpen.with("recurrence_frequency", lit("YEARLY")).sql()},
		{name: "BR-28 주기 4종 MONTHLY", setup: base, stmt: timedDailyOpen.with("recurrence_frequency", lit("MONTHLY")).sql()},
		{name: "BR-28 주기 4종 WEEKLY", setup: base, stmt: timedWeekly.sql()},
		{name: "BR-28 주기 4종 DAILY", setup: base, stmt: timedDailyOpen.sql()},
		{name: "Q-27 종일 무기한 반복", setup: base, stmt: allDayDailyOpen.sql()},
		{name: "Q-70 종일 반복 종료일 = 시작일(회차 1개)", setup: base,
			stmt: allDayDailyOpen.with("recurrence_until", lit("2027-01-11"), "series_last_end_date", lit("2027-01-11"), "occurrence_count", "1").sql()},
		{name: "Q-141 시각 반복 종료일 < 시작일은 DB에서 검사하지 않음(4.2절)", setup: base,
			stmt: timedWeekly.with("recurrence_until", lit("2027-01-10")).sql()},
		{name: "Q-189 입력 현지 시작 = 종료(길이 0)", setup: base,
			stmt: timedWeekly.with("input_local_end", lit("2027-01-11 10:00")).sql()},
		{name: "Q-189 입력 시간대와 계산 시간대가 다름", setup: base,
			stmt: timedWeekly.with("base_time_zone", lit("America/New_York")).sql()},
		{name: "Q-85 시간대 64자", setup: base,
			stmt: timedWeekly.with("input_time_zone", lit(strings.Repeat("A", 64)), "base_time_zone", lit(strings.Repeat("A", 64))).sql()},
		{name: "BR-26 마지막 회차 종료 = 첫 회차 종료", setup: base,
			stmt: timedWeekly.with("recurrence_until", lit("2027-01-11"), "series_last_end_at", lit("2027-01-11T02:00:00Z"), "occurrence_count", "1").sql()},
		{name: "Q-138 일치 완료 수 = 총 회차 수", setup: base, stmt: timedWeekly.with("matched_completion_count", "3").sql()},
		{name: "BR-24 단일 일정 완료 시각", setup: base, stmt: timedSingle.with("completed_at", lit(t1)).sql()},
		{name: "BR-24 반복 일정의 회차 완료 기록", setup: withBase(timedWeekly.sql()), stmt: completionSQL(schedule1, "2027-01-11")},
	})

	t.Run("BR-26 range_end_at·range_end_date 생성 값", func(t *testing.T) {
		ctx := context.Background()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, s := range withBase(
			timedWeekly.sql(),
			timedDailyOpen.with("id", lit(schedule2)).sql(),
		) {
			if _, err := tx.Exec(ctx, s); err != nil {
				t.Fatalf("준비 실패: %v\n%s", err, s)
			}
		}
		var weekly, open *string
		if err := tx.QueryRow(ctx, `SELECT to_char(range_end_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS') FROM schedules WHERE id = $1`, schedule1).Scan(&weekly); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRow(ctx, `SELECT range_end_at::text FROM schedules WHERE id = $1`, schedule2).Scan(&open); err != nil {
			t.Fatal(err)
		}
		if weekly == nil || *weekly != "2027-01-25T02:00:00" {
			t.Errorf("종료일 있는 반복의 range_end_at = %v, 기대 series_last_end_at 2027-01-25T02:00:00", weekly)
		}
		if open != nil {
			t.Errorf("무기한 반복의 range_end_at = %q, 기대 NULL", *open)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM schedules`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, allDaySingle.sql()); err != nil {
			t.Fatal(err)
		}
		var single string
		if err := tx.QueryRow(ctx, `SELECT range_end_date::text FROM schedules WHERE id = $1`, schedule1).Scan(&single); err != nil {
			t.Fatal(err)
		}
		if single != "2027-01-12" {
			t.Errorf("종일 단일의 range_end_date = %q, 기대 end_date 2027-01-12", single)
		}
		err = func() error {
			_, err := tx.Exec(ctx, `SAVEPOINT sp`)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE schedules SET range_end_date = '2027-02-01'`)
			_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp`)
			return err
		}()
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "428C9" {
			t.Errorf("생성 컬럼 직접 갱신은 428C9를 기대했으나 %v", err)
		}
	})
}

// BR-12, BR-15, BR-20, BR-60, Q-186, 데이터 모델 4.3절: 복합 외래 키와 삭제·갱신 동작.
func TestSchedule_BR12_Q186_CompositeForeignKeys(t *testing.T) {
	pool := migratedPool(t)
	base := withBase()

	runViolations(t, pool, []violationCase{
		{name: "BR-12 다른 소유자의 카테고리로 일정 삽입", code: "23503", constraint: "fk_schedules_category_owner",
			setup: base, stmt: timedSingle.with("owner_id", lit(memberB)).sql()},
		{name: "BR-12 남의 카테고리로 일정 이동", code: "23503", constraint: "fk_schedules_category_owner",
			setup: withBase(timedSingle.sql()), stmt: `UPDATE schedules SET category_id = '` + catB + `' WHERE id = '` + schedule1 + `'`},
		{name: "BR-12 없는 카테고리로 일정 삽입", code: "23503", constraint: "fk_schedules_category_owner",
			setup: base, stmt: timedSingle.with("category_id", lit("01960000-0000-7000-8000-0000000000ff")).sql()},
		{name: "BR-24 단일 일정에 회차 완료 기록", code: "23503", constraint: "fk_schedule_completions_schedule",
			setup: withBase(timedSingle.sql()), stmt: completionSQL(schedule1, "2027-01-11")},
		{name: "BR-24 없는 일정에 회차 완료 기록", code: "23503", constraint: "fk_schedule_completions_schedule",
			setup: base, stmt: completionSQL(schedule1, "2027-01-11")},
		{name: "Q-186 카테고리가 있는 회원 행 삭제 거부(연쇄 삭제 안 함)", code: "23503", constraint: "fk_categories_owner",
			setup: base, stmt: `DELETE FROM members WHERE id = '` + memberB + `'`},
		{name: "BR-15 일정이 있는 카테고리 삭제 거부", code: "23503", constraint: "fk_schedules_category_owner",
			setup: withBase(timedSingle.sql()), stmt: `DELETE FROM categories WHERE id = '` + catA + `'`},
		{name: "BR-60 완료 기록이 남은 반복 일정을 단일로 전환 거부", code: "23503", constraint: "fk_schedule_completions_schedule",
			setup: withBase(timedWeekly.sql(), completionSQL(schedule1, "2027-01-11")),
			stmt:  toSingleSQL},
	})

	runAllowed(t, pool, []allowedCase{
		{name: "BR-15 일정을 다른 카테고리로 옮긴 뒤 카테고리 삭제",
			setup: withBase(timedSingle.sql(), `UPDATE schedules SET category_id = '`+catADefault+`' WHERE id = '`+schedule1+`'`),
			stmt:  `DELETE FROM categories WHERE id = '` + catA + `'`},
		{name: "BR-60 완료 기록을 지운 뒤 반복 → 단일 전환",
			setup: withBase(timedWeekly.sql(), completionSQL(schedule1, "2027-01-11"), `DELETE FROM schedule_completions`),
			stmt:  toSingleSQL},
		{name: "BR-07 카테고리를 모두 지운 회원 행 삭제",
			setup: withBase(`DELETE FROM categories WHERE owner_id = '` + memberB + `'`),
			stmt:  `DELETE FROM members WHERE id = '` + memberB + `'`},
	})

	t.Run("ERD-4.3 일정 삭제 시 완료 기록이 함께 삭제", func(t *testing.T) {
		ctx := context.Background()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, s := range withBase(
			timedWeekly.sql(),
			timedWeekly.with("id", lit(schedule2)).sql(),
			completionSQL(schedule1, "2027-01-11"),
			completionSQL(schedule1, "2027-01-18"),
			completionSQL(schedule2, "2027-01-11"),
		) {
			if _, err := tx.Exec(ctx, s); err != nil {
				t.Fatalf("준비 실패: %v\n%s", err, s)
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM schedules WHERE id = $1`, schedule1); err != nil {
			t.Fatalf("일정 삭제 실패: %v", err)
		}
		counts := map[string]int{}
		rows, err := tx.Query(ctx, `SELECT schedule_id::text, count(*)::int FROM schedule_completions GROUP BY schedule_id`)
		if err != nil {
			t.Fatal(err)
		}
		type kv struct {
			ID string
			N  int
		}
		got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[kv])
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range got {
			counts[g.ID] = g.N
		}
		if counts[schedule1] != 0 || counts[schedule2] != 1 {
			t.Errorf("삭제 뒤 완료 기록 %v, 기대 %s 0개·%s 1개", counts, schedule1, schedule2)
		}
	})
}

// toSingleSQL은 schedule1을 반복 → 단일로 바꾼다(반복·입력·파생 값을 모두 NULL로, 5.3절·5.5절).
const toSingleSQL = `UPDATE schedules SET recurrence_frequency = NULL, recurrence_weekdays = NULL, recurrence_until = NULL,
	is_recurring = false, input_local_start = NULL, input_local_end = NULL, input_time_zone = NULL, base_time_zone = NULL,
	series_last_end_at = NULL, occurrence_count = NULL, matched_completion_count = NULL
	WHERE id = '` + schedule1 + `'`
