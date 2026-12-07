//go:build integration

// 마이그레이션 통합 시험(TEST-04, OPS-08, 데이터 모델 1.4절·3장·4장·8.5절·10.1절).
// 기대값은 데이터 모델 문서(docs/6-erd.md)에서 옮긴 표다. DB-03, DB-04는 expectedTables에
// 테이블 명세를, expectedForeignKeys에 외래 키를 덧붙이고 같은 파일에 규칙 시험을 추가한다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -tags integration ./db/...
package db_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tcalendar/backend/internal/testkit"
)

// ---------------------------------------------------------------------
// 기대 스키마 표(데이터 모델 3장·4장·8.5절, 부록 A)
// ---------------------------------------------------------------------

// gooseVersionTable은 goose가 만드는 버전 표다. 사용자 테이블 비교에서 뺀다.
const gooseVersionTable = "goose_db_version"

// columnSpec은 3장 표의 한 행이다. Type은 문서 표기(timestamptz 등)를 쓴다.
type columnSpec struct {
	Name      string
	Type      string
	Nullable  bool
	Default   string // 문서 "기본값" 열(uuidv7(), now()). 비어 있으면 기본값 없음
	Generated bool   // STORED 생성 컬럼
}

// indexSpec은 pg_indexes의 한 인덱스다(PK·UNIQUE 제약이 만든 인덱스 포함).
type indexSpec struct {
	Name    string
	Columns string // pg_get_indexdef의 "USING btree (...)" 안쪽
	Unique  bool
	Partial bool // WHERE 조건이 있는 부분 인덱스
}

// tableSpec은 테이블 하나의 기대 구조다. Constraints는 contype p·u·c·f 제약 이름이다
// (PostgreSQL 18이 pg_constraint에 올리는 NOT NULL 제약 'n'은 컬럼 NULL 여부로 확인한다).
type tableSpec struct {
	Name        string
	Columns     []columnSpec
	Constraints []string
	Indexes     []indexSpec
}

const (
	nullable = true
	notNull  = false
)

// memberTables는 00001_member.sql의 7개 테이블이다(데이터 모델 3.1~3.6절, 3.14절, 10.1절).
var memberTables = []tableSpec{
	{
		Name: "members", // 3.1절
		Columns: []columnSpec{
			{Name: "id", Type: "uuid", Nullable: notNull, Default: "uuidv7()"},
			{Name: "login_id", Type: "text", Nullable: notNull},
			{Name: "status", Type: "text", Nullable: notNull},
			{Name: "email", Type: "text", Nullable: nullable},
			{Name: "email_key", Type: "text", Nullable: nullable, Generated: true},
			{Name: "display_name", Type: "text", Nullable: nullable},
			{Name: "password_hash", Type: "text", Nullable: nullable},
			{Name: "time_zone", Type: "text", Nullable: nullable},
			{Name: "registered_at", Type: "timestamptz", Nullable: nullable},
			{Name: "activated_at", Type: "timestamptz", Nullable: nullable},
			{Name: "withdrawn_at", Type: "timestamptz", Nullable: nullable},
			{Name: "updated_at", Type: "timestamptz", Nullable: notNull, Default: "now()"},
		},
		Constraints: []string{
			"pk_members", "uq_members_login_id", "uq_members_id_status",
			"ck_members_login_id_format", "ck_members_status", "ck_members_status_fields",
			"ck_members_email_length", "ck_members_display_name_length",
			"ck_members_time_zone_length", "ck_members_password_hash_format",
		},
		Indexes: []indexSpec{
			{Name: "pk_members", Columns: "id", Unique: true},
			{Name: "uq_members_login_id", Columns: "login_id", Unique: true},
			{Name: "uq_members_id_status", Columns: "id, status", Unique: true},
			{Name: "uq_members_active_email_key", Columns: "email_key", Unique: true, Partial: true},
			{Name: "ix_members_pending_registered_at", Columns: "registered_at", Partial: true},
		},
	},
	{
		Name: "member_links", // 3.2절
		Columns: []columnSpec{
			{Name: "id", Type: "uuid", Nullable: notNull, Default: "uuidv7()"},
			{Name: "member_id", Type: "uuid", Nullable: notNull},
			{Name: "purpose", Type: "text", Nullable: notNull},
			{Name: "target_email", Type: "text", Nullable: nullable},
			{Name: "token_hash", Type: "bytea", Nullable: nullable},
			{Name: "issued_at", Type: "timestamptz", Nullable: notNull},
			{Name: "expires_at", Type: "timestamptz", Nullable: notNull},
			{Name: "used_at", Type: "timestamptz", Nullable: nullable},
			{Name: "superseded_at", Type: "timestamptz", Nullable: nullable},
		},
		Constraints: []string{
			"pk_member_links", "fk_member_links_member", "uq_member_links_token_hash",
			"ck_member_links_purpose", "ck_member_links_target_email",
			"ck_member_links_target_email_length", "ck_member_links_token_hash_length",
			"ck_member_links_lifetime", "ck_member_links_single_end",
		},
		Indexes: []indexSpec{
			{Name: "pk_member_links", Columns: "id", Unique: true},
			{Name: "uq_member_links_token_hash", Columns: "token_hash", Unique: true},
			{Name: "uq_member_links_current", Columns: "member_id, purpose", Unique: true, Partial: true},
			{Name: "ix_member_links_member", Columns: "member_id"},
		},
	},
	{
		Name: "mail_send_records", // 3.3절
		Columns: []columnSpec{
			{Name: "id", Type: "uuid", Nullable: notNull, Default: "uuidv7()"},
			{Name: "member_id", Type: "uuid", Nullable: notNull},
			{Name: "kind", Type: "text", Nullable: notNull},
			{Name: "recorded_at", Type: "timestamptz", Nullable: notNull},
		},
		Constraints: []string{"pk_mail_send_records", "fk_mail_send_records_member", "ck_mail_send_records_kind"},
		Indexes: []indexSpec{
			{Name: "pk_mail_send_records", Columns: "id", Unique: true},
			{Name: "ix_mail_send_records_member_kind_time", Columns: "member_id, kind, recorded_at"},
		},
	},
	{
		Name: "login_failures", // 3.4절
		Columns: []columnSpec{
			{Name: "login_id", Type: "text", Nullable: notNull},
			{Name: "failure_count", Type: "integer", Nullable: notNull},
			{Name: "last_failed_at", Type: "timestamptz", Nullable: notNull},
		},
		Constraints: []string{"pk_login_failures", "ck_login_failures_login_id_format", "ck_login_failures_count"},
		Indexes: []indexSpec{
			{Name: "pk_login_failures", Columns: "login_id", Unique: true},
		},
	},
	{
		Name: "auth_sessions", // 3.5절
		Columns: []columnSpec{
			{Name: "id", Type: "uuid", Nullable: notNull, Default: "uuidv7()"},
			{Name: "member_id", Type: "uuid", Nullable: notNull},
			{Name: "created_at", Type: "timestamptz", Nullable: notNull, Default: "now()"},
		},
		Constraints: []string{"pk_auth_sessions", "fk_auth_sessions_member"},
		Indexes: []indexSpec{
			{Name: "pk_auth_sessions", Columns: "id", Unique: true},
			{Name: "ix_auth_sessions_member", Columns: "member_id"},
		},
	},
	{
		Name: "refresh_tokens", // 3.6절
		Columns: []columnSpec{
			{Name: "id", Type: "uuid", Nullable: notNull, Default: "uuidv7()"},
			{Name: "session_id", Type: "uuid", Nullable: notNull},
			{Name: "token_hash", Type: "bytea", Nullable: notNull},
			{Name: "issued_at", Type: "timestamptz", Nullable: notNull},
			{Name: "expires_at", Type: "timestamptz", Nullable: notNull},
			{Name: "rotated_at", Type: "timestamptz", Nullable: nullable},
		},
		Constraints: []string{
			"pk_refresh_tokens", "fk_refresh_tokens_session", "uq_refresh_tokens_token_hash",
			"ck_refresh_tokens_token_hash_length", "ck_refresh_tokens_lifetime", "ck_refresh_tokens_rotated_order",
		},
		Indexes: []indexSpec{
			{Name: "pk_refresh_tokens", Columns: "id", Unique: true},
			{Name: "uq_refresh_tokens_token_hash", Columns: "token_hash", Unique: true},
			{Name: "uq_refresh_tokens_current", Columns: "session_id", Unique: true, Partial: true},
			{Name: "ix_refresh_tokens_session", Columns: "session_id"},
			{Name: "ix_refresh_tokens_expires_at", Columns: "expires_at"},
		},
	},
	{
		Name: "password_recheck_failures", // 3.14절
		Columns: []columnSpec{
			{Name: "member_id", Type: "uuid", Nullable: notNull},
			{Name: "failure_count", Type: "integer", Nullable: notNull},
			{Name: "last_failed_at", Type: "timestamptz", Nullable: notNull},
		},
		Constraints: []string{
			"pk_password_recheck_failures", "fk_password_recheck_failures_member", "ck_password_recheck_failures_count",
		},
		Indexes: []indexSpec{
			{Name: "pk_password_recheck_failures", Columns: "member_id", Unique: true},
		},
	},
}

// expectedTables는 전체 마이그레이션 적용 뒤 public 스키마에 있어야 하는 테이블이다.
// DB-03(00002), DB-04(00003)에서 scheduleTables, sharingTables를 덧붙인다.
var expectedTables = slices.Concat(memberTables, scheduleTables, sharingTables)

// fkSpec은 4.3절 외래 키 표의 한 행이다. OnDelete는 pg_constraint.confdeltype
// (a NO ACTION, r RESTRICT, c CASCADE, n SET NULL, d SET DEFAULT)이다.
type fkSpec struct {
	Name       string
	Table      string
	Columns    string
	RefTable   string
	RefColumns string
	OnDelete   string
	OnUpdate   string
}

// memberForeignKeys는 회원 컨텍스트의 외래 키다(4.3절: 회원 → CASCADE, 세션 → CASCADE).
var memberForeignKeys = []fkSpec{
	{Name: "fk_member_links_member", Table: "member_links", Columns: "member_id", RefTable: "members", RefColumns: "id", OnDelete: "c", OnUpdate: "a"},
	{Name: "fk_mail_send_records_member", Table: "mail_send_records", Columns: "member_id", RefTable: "members", RefColumns: "id", OnDelete: "c", OnUpdate: "a"},
	{Name: "fk_auth_sessions_member", Table: "auth_sessions", Columns: "member_id", RefTable: "members", RefColumns: "id", OnDelete: "c", OnUpdate: "a"},
	{Name: "fk_password_recheck_failures_member", Table: "password_recheck_failures", Columns: "member_id", RefTable: "members", RefColumns: "id", OnDelete: "c", OnUpdate: "a"},
	{Name: "fk_refresh_tokens_session", Table: "refresh_tokens", Columns: "session_id", RefTable: "auth_sessions", RefColumns: "id", OnDelete: "c", OnUpdate: "a"},
}

// expectedForeignKeys는 전체 마이그레이션 적용 뒤 public 스키마에 있어야 하는 외래 키다.
var expectedForeignKeys = slices.Concat(memberForeignKeys, scheduleForeignKeys, sharingForeignKeys)

// enumCheckSpec은 도메인 정의서 4.4절 열거형 값을 저장하는 CHECK다(Q-271, CODE-04).
type enumCheckSpec struct {
	Constraint string
	Values     []string
}

var memberEnumChecks = []enumCheckSpec{
	// MemberStatus(도메인 4.4절)
	{Constraint: "ck_members_status", Values: []string{"PENDING_VERIFICATION", "ACTIVE", "WITHDRAWN"}},
	// VerificationPurpose + PasswordReset 구별 값 PASSWORD_RESET(도메인 4.4절, Q-271)
	{Constraint: "ck_member_links_purpose", Values: []string{"SIGNUP_VERIFICATION", "EMAIL_CHANGE", "PASSWORD_RESET"}},
}

// ---------------------------------------------------------------------
// 시험 데이터(고정 ID·고정 시각, PR-07)
// ---------------------------------------------------------------------

const (
	// t0는 시험 데이터의 기준 시각이다. now()에 기대지 않는다.
	t0 = "2027-01-11T00:00:00Z"
	t1 = "2027-01-11T00:05:00Z"

	validHash = "$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA"

	memberA = "01960000-0000-7000-8000-00000000000a"
	memberB = "01960000-0000-7000-8000-00000000000b"
	memberC = "01960000-0000-7000-8000-00000000000c"
	session = "01960000-0000-7000-8000-0000000000e1"
)

// hash32는 32바이트 bytea 리터럴이다(SHA-256 길이, NFR-28). b로 값을 구별한다.
func hash32(b byte) string {
	return fmt.Sprintf(`'\x%s'::bytea`, strings.Repeat(fmt.Sprintf("%02x", b), 32))
}

func activeMemberSQL(id, loginID, email string) string {
	return fmt.Sprintf(`INSERT INTO members
		(id, login_id, status, email, display_name, password_hash, time_zone, registered_at, activated_at, updated_at)
		VALUES ('%s', '%s', 'ACTIVE', '%s', '홍길동', '%s', 'Asia/Seoul', '%s', '%s', '%s')`,
		id, loginID, email, validHash, t0, t1, t1)
}

func pendingMemberSQL(id, loginID, email string) string {
	return fmt.Sprintf(`INSERT INTO members
		(id, login_id, status, email, display_name, password_hash, time_zone, registered_at, updated_at)
		VALUES ('%s', '%s', 'PENDING_VERIFICATION', '%s', '홍길동', '%s', 'Asia/Seoul', '%s', '%s')`,
		id, loginID, email, validHash, t0, t0)
}

func withdrawnMemberSQL(id, loginID string) string {
	return fmt.Sprintf(`INSERT INTO members (id, login_id, status, withdrawn_at, updated_at)
		VALUES ('%s', '%s', 'WITHDRAWN', '%s', '%s')`, id, loginID, t1, t1)
}

// linkSQL은 member_links 행이다. expires는 issued_at(t0) 기준 간격이다.
func linkSQL(memberID, purpose, targetEmail, expires string) string {
	target := "NULL"
	if targetEmail != "" {
		target = "'" + targetEmail + "'"
	}
	return fmt.Sprintf(`INSERT INTO member_links (member_id, purpose, target_email, issued_at, expires_at)
		VALUES ('%s', '%s', %s, '%s', timestamptz '%s' + interval '%s')`,
		memberID, purpose, target, t0, t0, expires)
}

const sessionSQL = `INSERT INTO auth_sessions (id, member_id, created_at)
	VALUES ('` + session + `', '` + memberA + `', '` + t1 + `')`

func refreshTokenSQL(hashByte byte, lifetime, rotatedAt string) string {
	rotated := "NULL"
	if rotatedAt != "" {
		rotated = "'" + rotatedAt + "'"
	}
	return fmt.Sprintf(`INSERT INTO refresh_tokens (session_id, token_hash, issued_at, expires_at, rotated_at)
		VALUES ('%s', %s, '%s', timestamptz '%s' + interval '%s', %s)`,
		session, hash32(hashByte), t1, t1, lifetime, rotated)
}

// ---------------------------------------------------------------------
// 도우미
// ---------------------------------------------------------------------

// migratedPool은 빈 시험 DB에 전체 마이그레이션을 적용하고 풀을 돌려준다.
func migratedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, url).Up(context.Background()); err != nil {
		t.Fatalf("goose Up 실패: %v", err)
	}
	return testkit.Pool(t, url)
}

// runInTx는 setup 문장들을 실행한 뒤 stmt의 결과 오류를 돌려주고 트랜잭션을 되돌린다.
// setup이 실패하면 시험을 멈춘다. 각 경우가 서로 영향을 주지 않는다(TEST-04).
func runInTx(t *testing.T, pool *pgxpool.Pool, setup []string, stmt string) error {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin 실패: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for i, s := range setup {
		if _, err := tx.Exec(ctx, s); err != nil {
			t.Fatalf("준비 문장 %d 실패: %v\n%s", i, err, s)
		}
	}
	_, err = tx.Exec(ctx, stmt)
	return err
}

// requirePgError는 err가 SQLSTATE code, 제약 이름 constraint의 PostgreSQL 오류인지 확인한다.
func requirePgError(t *testing.T, err error, code, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("PgError(%s %s)를 기대했으나 %v", code, constraint, err)
	}
	if pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Fatalf("기대 %s %s, 실제 %s %s (%s)", code, constraint, pgErr.Code, pgErr.ConstraintName, pgErr.Message)
	}
}

func queryStrings(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), sql, args...)
	if err != nil {
		t.Fatalf("조회 실패: %v", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("조회 결과 읽기 실패: %v", err)
	}
	return out
}

func queryInt(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("조회 실패: %v\n%s", err, sql)
	}
	return n
}

func sorted(s []string) []string {
	c := slices.Clone(s)
	sort.Strings(c)
	return c
}

func requireSameSet(t *testing.T, what string, want, got []string) {
	t.Helper()
	w, g := sorted(want), sorted(got)
	if !slices.Equal(w, g) {
		t.Errorf("%s 불일치\n 기대: %v\n 실제: %v", what, w, g)
	}
}

const publicTablesSQL = `SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
	WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') AND c.relname <> $1`

func tableNames(specs []tableSpec) []string {
	names := make([]string, 0, len(specs))
	for _, s := range specs {
		names = append(names, s.Name)
	}
	return names
}

// normalizeType은 format_type 결과를 문서 표기로 바꾼다.
func normalizeType(t string) string {
	switch t {
	case "timestamp with time zone":
		return "timestamptz"
	case "timestamp without time zone":
		return "timestamp"
	}
	return t
}

// ---------------------------------------------------------------------
// 시험
// ---------------------------------------------------------------------

// OPS-08, TEST-04, 데이터 모델 10.1절: 빈 DB에 Up → 전체 Down → 다시 Up.
func TestMigrations_OPS08_UpDownUp(t *testing.T) {
	url := testkit.TempDatabase(t)
	pool := testkit.Pool(t, url)
	p := testkit.Migrator(t, url)
	ctx := context.Background()
	want := tableNames(expectedTables)

	up := func(round string) {
		t.Helper()
		if _, err := p.Up(ctx); err != nil {
			t.Fatalf("OPS-08 %s Up 실패: %v", round, err)
		}
		requireSameSet(t, "OPS-08 "+round+" Up 뒤 public 테이블", want, queryStrings(t, pool, publicTablesSQL, gooseVersionTable))
		cur, err := p.GetDBVersion(ctx)
		if err != nil {
			t.Fatalf("GetDBVersion 실패: %v", err)
		}
		srcs := p.ListSources()
		if len(srcs) == 0 || cur != srcs[len(srcs)-1].Version {
			t.Fatalf("OPS-08 %s Up 뒤 버전 %d, 마지막 마이그레이션과 다름", round, cur)
		}
	}

	up("1차")
	if _, err := p.DownTo(ctx, 0); err != nil {
		t.Fatalf("OPS-08 DownTo(0) 실패: %v", err)
	}
	if got := queryStrings(t, pool, publicTablesSQL, gooseVersionTable); len(got) != 0 {
		t.Fatalf("OPS-08 전체 Down 뒤 남은 사용자 테이블: %v", got)
	}
	// 인덱스·생성 컬럼 등 테이블 밖 객체(시퀀스, 타입, 함수)도 남지 않아야 한다.
	leftovers := queryStrings(t, pool, `SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relname NOT LIKE $1 || '%'`, gooseVersionTable)
	if len(leftovers) != 0 {
		t.Fatalf("OPS-08 전체 Down 뒤 남은 객체: %v", leftovers)
	}
	up("2차")
}

// 데이터 모델 1.4절: 컬럼·제약·인덱스 이름이 3장·4장·8.5절과 같다.
func TestMember_ERD14_TablesConstraintsIndexes(t *testing.T) {
	pool := migratedPool(t)

	requireSameSet(t, "ERD-10.1 public 테이블", tableNames(expectedTables),
		queryStrings(t, pool, publicTablesSQL, gooseVersionTable))

	// 문서에 없는 외래 키가 없어야 한다(세 컨텍스트 전체, 4.3절).
	fkNames := make([]string, 0, len(expectedForeignKeys))
	for _, fk := range expectedForeignKeys {
		fkNames = append(fkNames, fk.Name)
	}
	requireSameSet(t, "ERD-4.3 public 외래 키", fkNames, queryStrings(t, pool,
		`SELECT c.conname FROM pg_constraint c JOIN pg_namespace n ON n.oid = c.connamespace
		  WHERE n.nspname = 'public' AND c.contype = 'f'`))

	for _, spec := range memberTables {
		t.Run("ERD-3 "+spec.Name, func(t *testing.T) {
			checkColumns(t, pool, spec)
			checkConstraints(t, pool, spec)
			checkIndexes(t, pool, spec)
		})
	}

	t.Run("ERD-4.3 외래 키 대상과 삭제 동작", func(t *testing.T) {
		for _, fk := range memberForeignKeys {
			var table, ref, cols, refCols string
			var onDelete, onUpdate string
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
				continue
			}
			got := fkSpec{Name: fk.Name, Table: table, Columns: cols, RefTable: ref, RefColumns: refCols, OnDelete: onDelete, OnUpdate: onUpdate}
			if got != fk {
				t.Errorf("%s\n 기대: %+v\n 실제: %+v", fk.Name, fk, got)
			}
		}
	})
}

func checkColumns(t *testing.T, pool *pgxpool.Pool, spec tableSpec) {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT a.attname, format_type(a.atttypid, a.atttypmod), NOT a.attnotnull,
		       CASE WHEN a.attgenerated = '' THEN coalesce(pg_get_expr(d.adbin, d.adrelid), '') ELSE '' END,
		       a.attgenerated = 's'
		FROM pg_attribute a
		LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		WHERE a.attrelid = $1::regclass AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY a.attnum`, "public."+spec.Name)
	if err != nil {
		t.Fatalf("컬럼 조회 실패: %v", err)
	}
	got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (columnSpec, error) {
		var c columnSpec
		err := r.Scan(&c.Name, &c.Type, &c.Nullable, &c.Default, &c.Generated)
		c.Type = normalizeType(c.Type)
		return c, err
	})
	if err != nil {
		t.Fatalf("컬럼 읽기 실패: %v", err)
	}
	if !slices.Equal(spec.Columns, got) {
		t.Errorf("%s 컬럼(이름·타입·NULL·기본값·생성, 순서 포함) 불일치\n 기대: %+v\n 실제: %+v", spec.Name, spec.Columns, got)
	}
	// NOT NULL은 information_schema로도 확인한다.
	for _, c := range spec.Columns {
		var isNullable string
		if err := pool.QueryRow(context.Background(), `SELECT is_nullable FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = $1 AND column_name = $2`, spec.Name, c.Name).Scan(&isNullable); err != nil {
			t.Errorf("%s.%s information_schema 조회 실패: %v", spec.Name, c.Name, err)
			continue
		}
		if (isNullable == "YES") != c.Nullable {
			t.Errorf("%s.%s is_nullable=%s, 기대 NULL 허용=%v", spec.Name, c.Name, isNullable, c.Nullable)
		}
	}
}

func checkConstraints(t *testing.T, pool *pgxpool.Pool, spec tableSpec) {
	t.Helper()
	got := queryStrings(t, pool, `SELECT conname FROM pg_constraint
		WHERE conrelid = $1::regclass AND contype IN ('p', 'u', 'c', 'f')`, "public."+spec.Name)
	requireSameSet(t, spec.Name+" 제약(p·u·c·f)", spec.Constraints, got)
}

var indexColumnsRe = regexp.MustCompile(`USING btree \((.*?)\)(?: WHERE |$)`)

func checkIndexes(t *testing.T, pool *pgxpool.Pool, spec tableSpec) {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT i.indexname, i.indexdef, x.indisunique, x.indpred IS NOT NULL
		FROM pg_indexes i JOIN pg_index x ON x.indexrelid = (quote_ident(i.schemaname) || '.' || quote_ident(i.indexname))::regclass
		WHERE i.schemaname = 'public' AND i.tablename = $1`, spec.Name)
	if err != nil {
		t.Fatalf("인덱스 조회 실패: %v", err)
	}
	got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (indexSpec, error) {
		var s indexSpec
		var def string
		err := r.Scan(&s.Name, &def, &s.Unique, &s.Partial)
		if m := indexColumnsRe.FindStringSubmatch(def); m != nil {
			s.Columns = m[1]
		} else {
			s.Columns = def
		}
		return s, err
	})
	if err != nil {
		t.Fatalf("인덱스 읽기 실패: %v", err)
	}
	byName := func(a, b indexSpec) int { return strings.Compare(a.Name, b.Name) }
	want := slices.Clone(spec.Indexes)
	slices.SortFunc(want, byName)
	slices.SortFunc(got, byName)
	if !slices.Equal(want, got) {
		t.Errorf("%s 인덱스(이름·컬럼·유일·부분) 불일치\n 기대: %+v\n 실제: %+v", spec.Name, want, got)
	}
}

var quotedLiteralRe = regexp.MustCompile(`'([^']*)'`)

// Q-271, CODE-04: 열거형 CHECK 값이 도메인 정의서 4.4절 영문 값과 정확히 같다.
func TestMember_Q271_EnumCheckValues(t *testing.T) {
	pool := migratedPool(t)

	for _, ec := range memberEnumChecks {
		t.Run("Q-271 "+ec.Constraint+" 값", func(t *testing.T) {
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
		})
	}

	cases := []struct {
		name, constraint string
		setup            []string
		stmt             string
	}{
		{
			name: "Q-271 members.status 소문자 active 거부", constraint: "ck_members_status",
			stmt: strings.Replace(pendingMemberSQL(memberA, "kim01", "kim@example.com"), "'PENDING_VERIFICATION'", "'active'", 1),
		},
		{
			name: "Q-271 members.status 목록 밖 DELETED 거부", constraint: "ck_members_status",
			stmt: strings.Replace(pendingMemberSQL(memberA, "kim01", "kim@example.com"), "'PENDING_VERIFICATION'", "'DELETED'", 1),
		},
		{
			name: "Q-271 member_links.purpose 목록 밖 EMAIL_VERIFICATION 거부", constraint: "ck_member_links_purpose",
			setup: []string{activeMemberSQL(memberA, "kim01", "kim@example.com")},
			stmt:  linkSQL(memberA, "EMAIL_VERIFICATION", "", "24 hours"),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			requirePgError(t, runInTx(t, pool, c.setup, c.stmt), "23514", c.constraint)
		})
	}

	t.Run("Q-271 member_links.purpose 3종 모두 허용", func(t *testing.T) {
		err := runInTx(t, pool, []string{
			activeMemberSQL(memberA, "kim01", "kim@example.com"),
			linkSQL(memberA, "SIGNUP_VERIFICATION", "", "24 hours"),
			linkSQL(memberA, "EMAIL_CHANGE", "new@example.com", "24 hours"),
		}, linkSQL(memberA, "PASSWORD_RESET", "", "30 minutes"))
		if err != nil {
			t.Fatalf("허용 값 삽입 실패: %v", err)
		}
	})
}

// AC-02, BR-02, Q-93, NFR-14: 로그인 식별자는 인증 대기·탈퇴 포함 전체에서 유일하다.
func TestMember_AC02_BR02_DuplicateLoginIdRejected(t *testing.T) {
	pool := migratedPool(t)

	cases := []struct {
		name  string
		setup []string
		stmt  string
	}{
		{
			name:  "AC-02 활성 회원의 kim01로 가입 거부",
			setup: []string{activeMemberSQL(memberA, "kim01", "kim@example.com")},
			stmt:  pendingMemberSQL(memberB, "kim01", "other@example.com"),
		},
		{
			name:  "AC-02 인증 대기 가입의 kim01로 가입 거부",
			setup: []string{pendingMemberSQL(memberA, "kim01", "kim@example.com")},
			stmt:  pendingMemberSQL(memberB, "kim01", "kim@example.com"),
		},
		{
			name:  "AC-73 탈퇴 회원의 lee02로 가입 거부",
			setup: []string{withdrawnMemberSQL(memberA, "lee02")},
			stmt:  pendingMemberSQL(memberB, "lee02", "lee@example.com"),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			requirePgError(t, runInTx(t, pool, c.setup, c.stmt), "23505", "uq_members_login_id")
		})
	}

	t.Run("AC-73 탈퇴 회원의 이메일은 다른 식별자로 다시 쓸 수 있다", func(t *testing.T) {
		err := runInTx(t, pool, []string{withdrawnMemberSQL(memberA, "lee02")},
			activeMemberSQL(memberB, "lee03", "lee@example.com"))
		if err != nil {
			t.Fatalf("재사용 거부됨: %v", err)
		}
	})

	t.Run("NFR-14 같은 login_id 동시 삽입 100건 중 1건만 성공", func(t *testing.T) {
		const n = 100
		ctx := context.Background()
		var wg sync.WaitGroup
		errs := make([]error, n)
		for i := range n {
			wg.Go(func() {
				_, errs[i] = pool.Exec(ctx, pendingMemberSQL(
					fmt.Sprintf("01960000-0000-7000-9000-%012d", i), "race01", "race@example.com"))
			})
		}
		wg.Wait()
		ok := 0
		for _, err := range errs {
			if err == nil {
				ok++
				continue
			}
			requirePgError(t, err, "23505", "uq_members_login_id")
		}
		if ok != 1 {
			t.Fatalf("성공 %d건, 기대 1건", ok)
		}
		if got := queryInt(t, pool, `SELECT count(*) FROM members WHERE login_id = 'race01'`); got != 1 {
			t.Fatalf("race01 행 %d개, 기대 1개", got)
		}
	})
}

// BR-08, NFR-14, Q-104, Q-181: 활성 회원 사이 이메일 유일(ASCII 영문 대소문자만 무시).
func TestMember_BR08_NFR14_ActiveEmailCaseInsensitiveUnique(t *testing.T) {
	pool := migratedPool(t)

	t.Run("BR-08 ACTIVE 두 행의 대소문자만 다른 이메일 거부", func(t *testing.T) {
		err := runInTx(t, pool, []string{activeMemberSQL(memberA, "kim01", "Kim@Example.com")},
			activeMemberSQL(memberB, "kim02", "kIM@example.COM"))
		requirePgError(t, err, "23505", "uq_members_active_email_key")
	})

	t.Run("BR-08 인증 대기 행을 ACTIVE로 바꿀 때 중복이면 거부", func(t *testing.T) {
		err := runInTx(t, pool, []string{
			activeMemberSQL(memberA, "kim01", "kim@example.com"),
			pendingMemberSQL(memberB, "kim02", "KIM@example.com"),
		}, `UPDATE members SET status = 'ACTIVE', activated_at = '`+t1+`' WHERE id = '`+memberB+`'`)
		requirePgError(t, err, "23505", "uq_members_active_email_key")
	})

	allowed := []struct {
		name  string
		setup []string
		stmt  string
	}{
		{
			name:  "BR-08 인증 대기 가입은 활성 회원의 주소를 선점하지 않는다",
			setup: []string{activeMemberSQL(memberA, "kim01", "kim@example.com")},
			stmt:  pendingMemberSQL(memberB, "kim02", "KIM@example.com"),
		},
		{
			name:  "BR-08 인증 대기 가입끼리 같은 주소 허용",
			setup: []string{pendingMemberSQL(memberA, "kim01", "kim@example.com")},
			stmt:  pendingMemberSQL(memberB, "kim02", "kim@example.com"),
		},
		{
			name:  "Q-181 ASCII 밖 문자는 접지 않는다(É와 é는 다른 키)",
			setup: []string{activeMemberSQL(memberA, "kim01", "É@example.com")},
			stmt:  activeMemberSQL(memberB, "kim02", "é@example.com"),
		},
		{
			name: "BR-08 탈퇴 회원 둘(이메일 NULL)과 같은 주소의 활성 회원 공존",
			setup: []string{
				withdrawnMemberSQL(memberA, "kim01"),
				withdrawnMemberSQL(memberB, "kim02"),
			},
			stmt: activeMemberSQL(memberC, "kim03", "kim@example.com"),
		},
	}
	for _, c := range allowed {
		t.Run(c.name, func(t *testing.T) {
			if err := runInTx(t, pool, c.setup, c.stmt); err != nil {
				t.Fatalf("허용되어야 하나 거부됨: %v", err)
			}
		})
	}

	t.Run("Q-181 email_key는 ASCII A~Z만 소문자로 바꾼 STORED 값", func(t *testing.T) {
		ctx := context.Background()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		inputs := map[string]string{
			memberA: "Kim.ABC@Example.COM",
			memberB: "Élan.ÄÖ@Example.com",
		}
		want := map[string]string{
			memberA: "kim.abc@example.com",
			memberB: "Élan.ÄÖ@example.com",
		}
		i := 0
		for id, email := range inputs {
			i++
			if _, err := tx.Exec(ctx, activeMemberSQL(id, fmt.Sprintf("key0%d", i), email)); err != nil {
				t.Fatalf("삽입 실패: %v", err)
			}
		}
		for id, w := range want {
			var email, key string
			if err := tx.QueryRow(ctx, `SELECT email, email_key FROM members WHERE id = $1`, id).Scan(&email, &key); err != nil {
				t.Fatal(err)
			}
			if email != inputs[id] || key != w {
				t.Errorf("email %q → email_key %q, 기대 원문 %q·키 %q", email, key, inputs[id], w)
			}
		}
		var withdrawnKey *string
		if _, err := tx.Exec(ctx, withdrawnMemberSQL(memberC, "key03")); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRow(ctx, `SELECT email_key FROM members WHERE id = $1`, memberC).Scan(&withdrawnKey); err != nil {
			t.Fatal(err)
		}
		if withdrawnKey != nil {
			t.Errorf("탈퇴 회원 email_key %q, 기대 NULL", *withdrawnKey)
		}
	})

	t.Run("Q-181 email_key에 직접 값을 넣을 수 없다", func(t *testing.T) {
		err := runInTx(t, pool, nil, `INSERT INTO members (login_id, status, email_key, withdrawn_at)
			VALUES ('key09', 'WITHDRAWN', 'x', '`+t1+`')`)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "428C9" {
			t.Fatalf("428C9(generated_always)를 기대했으나 %v", err)
		}
	})
}

// 데이터 모델 4.1절·4.2절: 주요 CHECK와 부분 유일 인덱스 위반이 제약 이름으로 거부된다.
func TestMember_ERD42_CheckAndUniqueViolations(t *testing.T) {
	pool := migratedPool(t)
	withA := []string{activeMemberSQL(memberA, "kim01", "kim@example.com")}
	withSession := append(slices.Clone(withA), sessionSQL)

	cases := []struct {
		name, code, constraint string
		setup                  []string
		stmt                   string
	}{
		// members(3.1절, 4.2절)
		{name: "Q-82 login_id 형식(대문자·하이픈)", code: "23514", constraint: "ck_members_login_id_format",
			stmt: pendingMemberSQL(memberA, "Bad-Id", "kim@example.com")},
		{name: "Q-82 login_id 3자", code: "23514", constraint: "ck_members_login_id_format",
			stmt: pendingMemberSQL(memberA, "abc", "kim@example.com")},
		{name: "Q-104 email 2자", code: "23514", constraint: "ck_members_email_length",
			stmt: pendingMemberSQL(memberA, "kim01", "a@")},
		{name: "BR-03 display_name 31자", code: "23514", constraint: "ck_members_display_name_length",
			stmt: strings.Replace(pendingMemberSQL(memberA, "kim01", "kim@example.com"), "'홍길동'", "'"+strings.Repeat("가", 31)+"'", 1)},
		{name: "NFR-21 password_hash 평문", code: "23514", constraint: "ck_members_password_hash_format",
			stmt: strings.Replace(pendingMemberSQL(memberA, "kim01", "kim@example.com"), validHash, "plaintext", 1)},
		{name: "Q-85 time_zone 65자", code: "23514", constraint: "ck_members_time_zone_length",
			stmt: strings.Replace(pendingMemberSQL(memberA, "kim01", "kim@example.com"), "'Asia/Seoul'", "'"+strings.Repeat("A", 65)+"'", 1)},
		{name: "BR-09 ACTIVE인데 activated_at 없음", code: "23514", constraint: "ck_members_status_fields",
			stmt: strings.Replace(pendingMemberSQL(memberA, "kim01", "kim@example.com"), "'PENDING_VERIFICATION'", "'ACTIVE'", 1)},
		{name: "BR-09 인증 대기인데 activated_at 있음", code: "23514", constraint: "ck_members_status_fields",
			stmt: strings.Replace(activeMemberSQL(memberA, "kim01", "kim@example.com"), "'ACTIVE'", "'PENDING_VERIFICATION'", 1)},
		{name: "Q-183 탈퇴인데 email 남음", code: "23514", constraint: "ck_members_status_fields",
			stmt: `INSERT INTO members (id, login_id, status, email, withdrawn_at, updated_at)
				VALUES ('` + memberA + `', 'kim01', 'WITHDRAWN', 'kim@example.com', '` + t1 + `', '` + t1 + `')`},
		{name: "Q-183 탈퇴인데 withdrawn_at 없음", code: "23514", constraint: "ck_members_status_fields",
			stmt: `INSERT INTO members (id, login_id, status, updated_at) VALUES ('` + memberA + `', 'kim01', 'WITHDRAWN', '` + t1 + `')`},
		{name: "BR-07 활성인데 withdrawn_at 있음", code: "23514", constraint: "ck_members_status_fields",
			setup: withA, stmt: `UPDATE members SET withdrawn_at = '` + t1 + `' WHERE id = '` + memberA + `'`},

		// member_links(3.2절)
		{name: "BR-51 EMAIL_CHANGE인데 target_email 없음", code: "23514", constraint: "ck_member_links_target_email",
			setup: withA, stmt: linkSQL(memberA, "EMAIL_CHANGE", "", "24 hours")},
		{name: "BR-51 SIGNUP_VERIFICATION인데 target_email 있음", code: "23514", constraint: "ck_member_links_target_email",
			setup: withA, stmt: linkSQL(memberA, "SIGNUP_VERIFICATION", "new@example.com", "24 hours")},
		{name: "Q-104 target_email 2자", code: "23514", constraint: "ck_member_links_target_email_length",
			setup: withA, stmt: linkSQL(memberA, "EMAIL_CHANGE", "a@", "24 hours")},
		{name: "NFR-28 링크 token_hash 31바이트", code: "23514", constraint: "ck_member_links_token_hash_length",
			setup: append(slices.Clone(withA), linkSQL(memberA, "SIGNUP_VERIFICATION", "", "24 hours")),
			stmt:  `UPDATE member_links SET token_hash = '\x` + strings.Repeat("ab", 31) + `'::bytea`},
		{name: "BR-53 PASSWORD_RESET 수명 24시간", code: "23514", constraint: "ck_member_links_lifetime",
			setup: withA, stmt: linkSQL(memberA, "PASSWORD_RESET", "", "24 hours")},
		{name: "BR-09 SIGNUP_VERIFICATION 수명 30분", code: "23514", constraint: "ck_member_links_lifetime",
			setup: withA, stmt: linkSQL(memberA, "SIGNUP_VERIFICATION", "", "30 minutes")},
		{name: "BR-09 SIGNUP_VERIFICATION 수명 1일 1초", code: "23514", constraint: "ck_member_links_lifetime",
			setup: withA, stmt: linkSQL(memberA, "SIGNUP_VERIFICATION", "", "24 hours 1 second")},
		{name: "Q-107 사용과 대체를 함께 기록", code: "23514", constraint: "ck_member_links_single_end",
			setup: append(slices.Clone(withA), linkSQL(memberA, "SIGNUP_VERIFICATION", "", "24 hours")),
			stmt:  `UPDATE member_links SET used_at = '` + t1 + `', superseded_at = '` + t1 + `'`},
		{name: "BR-09 회원·용도별 살아 있는 링크 2개", code: "23505", constraint: "uq_member_links_current",
			setup: append(slices.Clone(withA), linkSQL(memberA, "SIGNUP_VERIFICATION", "", "24 hours")),
			stmt:  linkSQL(memberA, "SIGNUP_VERIFICATION", "", "24 hours")},
		{name: "NFR-28 링크 token_hash 중복", code: "23505", constraint: "uq_member_links_token_hash",
			setup: append(slices.Clone(withA),
				linkSQL(memberA, "SIGNUP_VERIFICATION", "", "24 hours"),
				linkSQL(memberA, "PASSWORD_RESET", "", "30 minutes"),
				`UPDATE member_links SET token_hash = `+hash32(1)+` WHERE purpose = 'SIGNUP_VERIFICATION'`),
			stmt: `UPDATE member_links SET token_hash = ` + hash32(1) + ` WHERE purpose = 'PASSWORD_RESET'`},

		// mail_send_records(3.3절), login_failures(3.4절)
		{name: "Q-184 mail_send_records.kind 목록 밖", code: "23514", constraint: "ck_mail_send_records_kind",
			setup: withA, stmt: `INSERT INTO mail_send_records (member_id, kind, recorded_at) VALUES ('` + memberA + `', 'UNKNOWN', '` + t1 + `')`},
		{name: "Q-81 login_failures 실패 수 0", code: "23514", constraint: "ck_login_failures_count",
			stmt: `INSERT INTO login_failures (login_id, failure_count, last_failed_at) VALUES ('kim01', 0, '` + t1 + `')`},
		{name: "Q-190 login_failures 식별자 형식", code: "23514", constraint: "ck_login_failures_login_id_format",
			stmt: `INSERT INTO login_failures (login_id, failure_count, last_failed_at) VALUES ('KIM01', 1, '` + t1 + `')`},

		// refresh_tokens(3.6절)
		{name: "NFR-23 Refresh Token 수명 335시간", code: "23514", constraint: "ck_refresh_tokens_lifetime",
			setup: withSession, stmt: refreshTokenSQL(1, "335 hours", "")},
		{name: "NFR-23 Refresh Token 수명 14일 1초", code: "23514", constraint: "ck_refresh_tokens_lifetime",
			setup: withSession, stmt: refreshTokenSQL(1, "336 hours 1 second", "")},
		{name: "ADR-10 Refresh token_hash 31바이트", code: "23514", constraint: "ck_refresh_tokens_token_hash_length",
			setup: withSession, stmt: strings.Replace(refreshTokenSQL(1, "336 hours", ""), hash32(1), `'\x`+strings.Repeat("01", 31)+`'::bytea`, 1)},
		{name: "Q-78 회전 시각이 발급 전", code: "23514", constraint: "ck_refresh_tokens_rotated_order",
			setup: withSession, stmt: refreshTokenSQL(1, "336 hours", t0)},
		{name: "NFR-23 세션당 현재 토큰 2개", code: "23505", constraint: "uq_refresh_tokens_current",
			setup: append(slices.Clone(withSession), refreshTokenSQL(1, "336 hours", "")),
			stmt:  refreshTokenSQL(2, "336 hours", "")},
		{name: "ADR-10 Refresh token_hash 중복", code: "23505", constraint: "uq_refresh_tokens_token_hash",
			setup: append(slices.Clone(withSession), refreshTokenSQL(1, "336 hours", "2027-01-11T00:20:00Z")),
			stmt:  refreshTokenSQL(1, "336 hours", "")},

		// password_recheck_failures(3.14절)
		{name: "Q-192 재확인 실패 수 0", code: "23514", constraint: "ck_password_recheck_failures_count",
			setup: withA, stmt: `INSERT INTO password_recheck_failures (member_id, failure_count, last_failed_at) VALUES ('` + memberA + `', 0, '` + t1 + `')`},

		// 외래 키 삽입(4.3절)
		{name: "ERD-4.3 없는 회원의 링크", code: "23503", constraint: "fk_member_links_member",
			stmt: linkSQL(memberA, "SIGNUP_VERIFICATION", "", "24 hours")},
		{name: "ERD-4.3 없는 회원의 메일 기록", code: "23503", constraint: "fk_mail_send_records_member",
			stmt: `INSERT INTO mail_send_records (member_id, kind, recorded_at) VALUES ('` + memberA + `', 'SIGNUP_VERIFICATION', '` + t1 + `')`},
		{name: "ERD-4.3 없는 회원의 세션", code: "23503", constraint: "fk_auth_sessions_member", stmt: sessionSQL},
		{name: "ERD-4.3 없는 세션의 Refresh Token", code: "23503", constraint: "fk_refresh_tokens_session",
			stmt: refreshTokenSQL(1, "336 hours", "")},
		{name: "ERD-4.3 없는 회원의 재확인 실패", code: "23503", constraint: "fk_password_recheck_failures_member",
			stmt: `INSERT INTO password_recheck_failures (member_id, failure_count, last_failed_at) VALUES ('` + memberA + `', 1, '` + t1 + `')`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			requirePgError(t, runInTx(t, pool, c.setup, c.stmt), c.code, c.constraint)
		})
	}

	allowed := []struct {
		name  string
		setup []string
		stmt  string
	}{
		{name: "BR-53 PASSWORD_RESET 수명 정확히 30분", setup: withA, stmt: linkSQL(memberA, "PASSWORD_RESET", "", "30 minutes")},
		{name: "Q-82 login_id 4자·20자 경계", setup: []string{pendingMemberSQL(memberA, "ab_1", "a@example.com")},
			stmt: pendingMemberSQL(memberB, strings.Repeat("z", 20), "b@example.com")},
		{name: "BR-03 display_name 30자(코드 포인트)", stmt: strings.Replace(pendingMemberSQL(memberA, "kim01", "kim@example.com"), "'홍길동'", "'"+strings.Repeat("가", 30)+"'", 1)},
		{name: "BR-09 대체된 링크 뒤 새 링크 허용", setup: append(slices.Clone(withA),
			linkSQL(memberA, "SIGNUP_VERIFICATION", "", "24 hours"),
			`UPDATE member_links SET superseded_at = '`+t1+`'`),
			stmt: linkSQL(memberA, "SIGNUP_VERIFICATION", "", "24 hours")},
		{name: "NFR-28 token_hash NULL 링크 여러 개 허용", setup: append(slices.Clone(withA),
			linkSQL(memberA, "SIGNUP_VERIFICATION", "", "24 hours")),
			stmt: linkSQL(memberA, "PASSWORD_RESET", "", "30 minutes")},
		{name: "Q-78 회전된 토큰 뒤 현재 토큰 허용", setup: append(slices.Clone(withSession),
			refreshTokenSQL(1, "336 hours", "2027-01-11T00:20:00Z")),
			stmt: refreshTokenSQL(2, "336 hours", "")},
		{name: "Q-190 login_failures는 회원과 무관한 식별자도 허용",
			stmt: `INSERT INTO login_failures (login_id, failure_count, last_failed_at) VALUES ('nobody_99', 5, '` + t1 + `')`},
	}
	for _, c := range allowed {
		t.Run(c.name, func(t *testing.T) {
			if err := runInTx(t, pool, c.setup, c.stmt); err != nil {
				t.Fatalf("허용되어야 하나 거부됨: %v", err)
			}
		})
	}
}

// 데이터 모델 4.3절, BR-50, Q-184: 회원 삭제는 인증 데이터를, 세션 삭제는 Refresh Token을 함께 지운다.
func TestMember_BR50_Q184_ForeignKeyCascade(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()

	seed := []string{
		pendingMemberSQL(memberA, "park03", "park@example.com"),
		activeMemberSQL(memberB, "kim01", "kim@example.com"),
		linkSQL(memberA, "SIGNUP_VERIFICATION", "", "24 hours"),
		linkSQL(memberB, "PASSWORD_RESET", "", "30 minutes"),
		`INSERT INTO mail_send_records (member_id, kind, recorded_at) VALUES ('` + memberA + `', 'SIGNUP_VERIFICATION', '` + t0 + `')`,
		`INSERT INTO mail_send_records (member_id, kind, recorded_at) VALUES ('` + memberB + `', 'PASSWORD_RESET', '` + t0 + `')`,
		sessionSQL,
		refreshTokenSQL(1, "336 hours", "2027-01-11T00:20:00Z"),
		refreshTokenSQL(2, "336 hours", ""),
		`INSERT INTO auth_sessions (member_id, created_at) VALUES ('` + memberB + `', '` + t1 + `')`,
		`INSERT INTO password_recheck_failures (member_id, failure_count, last_failed_at) VALUES ('` + memberA + `', 2, '` + t1 + `')`,
		`INSERT INTO password_recheck_failures (member_id, failure_count, last_failed_at) VALUES ('` + memberB + `', 1, '` + t1 + `')`,
		`INSERT INTO login_failures (login_id, failure_count, last_failed_at) VALUES ('park03', 3, '` + t1 + `')`,
	}

	count := func(t *testing.T, tx pgx.Tx, table, col, id string) int {
		t.Helper()
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE `+col+` = $1`, id).Scan(&n); err != nil {
			t.Fatalf("%s 조회 실패: %v", table, err)
		}
		return n
	}

	t.Run("BR-50 미인증 가입 삭제 시 링크·메일 기록·세션·토큰·재확인 실패가 함께 삭제", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, s := range seed {
			if _, err := tx.Exec(ctx, s); err != nil {
				t.Fatalf("준비 실패: %v\n%s", err, s)
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM members WHERE id = $1`, memberA); err != nil {
			t.Fatalf("회원 삭제 실패: %v", err)
		}
		for _, c := range []struct{ table, col string }{
			{"member_links", "member_id"}, {"mail_send_records", "member_id"},
			{"auth_sessions", "member_id"}, {"password_recheck_failures", "member_id"},
		} {
			if n := count(t, tx, c.table, c.col, memberA); n != 0 {
				t.Errorf("%s에 삭제된 회원 행 %d개 남음", c.table, n)
			}
			if n := count(t, tx, c.table, c.col, memberB); n != 1 {
				t.Errorf("%s의 다른 회원 행 %d개, 기대 1개", c.table, n)
			}
		}
		if n := count(t, tx, "refresh_tokens", "session_id", session); n != 0 {
			t.Errorf("삭제된 세션의 refresh_tokens %d개 남음", n)
		}
		// Q-190: login_failures는 외래 키가 없어 회원 삭제와 무관하다.
		var lf int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM login_failures WHERE login_id = 'park03'`).Scan(&lf); err != nil {
			t.Fatal(err)
		}
		if lf != 1 {
			t.Errorf("login_failures 행 %d개, 기대 1개(외래 키 없음)", lf)
		}
	})

	t.Run("Q-184 세션 삭제 시 Refresh Token이 함께 삭제", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, s := range seed {
			if _, err := tx.Exec(ctx, s); err != nil {
				t.Fatalf("준비 실패: %v\n%s", err, s)
			}
		}
		if n := count(t, tx, "refresh_tokens", "session_id", session); n != 2 {
			t.Fatalf("준비된 refresh_tokens %d개, 기대 2개", n)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM auth_sessions WHERE id = $1`, session); err != nil {
			t.Fatalf("세션 삭제 실패: %v", err)
		}
		if n := count(t, tx, "refresh_tokens", "session_id", session); n != 0 {
			t.Errorf("refresh_tokens %d개 남음", n)
		}
		if n := count(t, tx, "members", "id", memberA); n != 1 {
			t.Errorf("세션 삭제가 회원 행에 영향: %d", n)
		}
	})
}
