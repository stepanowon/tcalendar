//go:build integration

// 공유 컨텍스트 마이그레이션(00003_sharing.sql) 통합 시험(DB-04, TEST-04, OPS-08).
// 기대값은 데이터 모델 문서(docs/6-erd.md) 1.4절·3.10~3.12절·4장·6.2절·8.5절·부록 A와
// 도메인 정의서 4.4절(ShareRequestStatus, ShareStatus, RevokeReason)에서 옮겼다.
// 도우미(runInTx, requirePgError, checkColumns, checkForeignKey, runViolations 등)는
// migrate_integration_test.go, schedule_migrate_integration_test.go에 있다.
package db_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"tcalendar/backend/internal/testkit"
)

// ---------------------------------------------------------------------
// 기대 스키마 표(데이터 모델 3.10~3.12절, 4.1~4.3절, 8.5절, 부록 A)
// ---------------------------------------------------------------------

// sharingTables는 00003_sharing.sql의 3개 테이블이다.
var sharingTables = []tableSpec{
	{
		Name: "share_requests", // 3.10절
		Columns: []columnSpec{
			{Name: "id", Type: "uuid", Nullable: notNull, Default: "uuidv7()"},
			{Name: "requester_id", Type: "uuid", Nullable: notNull},
			{Name: "requester_status", Type: "text", Nullable: notNull, Default: "'ACTIVE'::text"},
			{Name: "sharer_id", Type: "uuid", Nullable: notNull},
			{Name: "message", Type: "text", Nullable: nullable},
			{Name: "status", Type: "text", Nullable: notNull},
			{Name: "requested_at", Type: "timestamptz", Nullable: notNull},
			{Name: "expires_at", Type: "timestamptz", Nullable: notNull},
			{Name: "processed_at", Type: "timestamptz", Nullable: nullable},
		},
		Constraints: []string{
			"pk_share_requests", "fk_share_requests_requester", "fk_share_requests_sharer",
			"ck_share_requests_not_self", "ck_share_requests_message_length",
			"ck_share_requests_requester_status", "ck_share_requests_withdrawn_message_erased",
			"ck_share_requests_pending_message", "ck_share_requests_pending_requester_active",
			"ck_share_requests_status", "ck_share_requests_expires_at",
			"ck_share_requests_processed_presence", "ck_share_requests_processed_before_expiry",
			"ck_share_requests_expired_at_deadline",
		},
		Indexes: []indexSpec{
			{Name: "pk_share_requests", Columns: "id", Unique: true},
			{Name: "uq_share_requests_pending_pair", Columns: "requester_id, sharer_id", Unique: true, Partial: true},
			{Name: "ix_share_requests_sharer_status", Columns: "sharer_id, status, expires_at"},
			{Name: "ix_share_requests_requester_requested", Columns: "requester_id, requested_at DESC, id DESC"},
			{Name: "ix_share_requests_pending_expires", Columns: "expires_at", Partial: true},
		},
	},
	{
		Name: "shares", // 3.11절
		Columns: []columnSpec{
			{Name: "id", Type: "uuid", Nullable: notNull, Default: "uuidv7()"},
			{Name: "requester_id", Type: "uuid", Nullable: notNull},
			{Name: "sharer_id", Type: "uuid", Nullable: notNull},
			{Name: "status", Type: "text", Nullable: notNull},
			{Name: "started_at", Type: "timestamptz", Nullable: notNull},
			{Name: "revoked_at", Type: "timestamptz", Nullable: nullable},
			{Name: "revoke_reason", Type: "text", Nullable: nullable},
			{Name: "updated_at", Type: "timestamptz", Nullable: notNull, Default: "now()"},
		},
		Constraints: []string{
			"pk_shares", "uq_shares_id_sharer_status", "fk_shares_requester", "fk_shares_sharer",
			"ck_shares_not_self", "ck_shares_status", "ck_shares_revoke_reason",
			"ck_shares_revocation_fields", "ck_shares_revoked_after_start",
		},
		Indexes: []indexSpec{
			{Name: "pk_shares", Columns: "id", Unique: true},
			{Name: "uq_shares_id_sharer_status", Columns: "id, sharer_id, status", Unique: true},
			{Name: "uq_shares_active_pair", Columns: "requester_id, sharer_id", Unique: true, Partial: true},
			{Name: "ix_shares_requester_status", Columns: "requester_id, status, revoked_at DESC"},
			{Name: "ix_shares_sharer_status", Columns: "sharer_id, status"},
		},
	},
	{
		Name: "share_scope_categories", // 3.12절
		Columns: []columnSpec{
			{Name: "share_id", Type: "uuid", Nullable: notNull},
			{Name: "sharer_id", Type: "uuid", Nullable: notNull},
			{Name: "share_status", Type: "text", Nullable: notNull, Default: "'ACTIVE'::text"},
			{Name: "category_id", Type: "uuid", Nullable: notNull},
		},
		Constraints: []string{
			"pk_share_scope_categories", "fk_share_scope_categories_share",
			"fk_share_scope_categories_category", "ck_share_scope_categories_active",
		},
		Indexes: []indexSpec{
			{Name: "pk_share_scope_categories", Columns: "share_id, category_id", Unique: true},
			{Name: "ix_share_scope_categories_category", Columns: "category_id, sharer_id"},
		},
	},
}

// sharingForeignKeys는 4.3절 공유 컨텍스트 외래 키다. OnUpdate c는 ON UPDATE CASCADE(Q-188).
var sharingForeignKeys = []fkSpec{
	{Name: "fk_share_requests_requester", Table: "share_requests", Columns: "requester_id, requester_status", RefTable: "members", RefColumns: "id, status", OnDelete: "a", OnUpdate: "c"},
	{Name: "fk_share_requests_sharer", Table: "share_requests", Columns: "sharer_id", RefTable: "members", RefColumns: "id", OnDelete: "a", OnUpdate: "a"},
	{Name: "fk_shares_requester", Table: "shares", Columns: "requester_id", RefTable: "members", RefColumns: "id", OnDelete: "a", OnUpdate: "a"},
	{Name: "fk_shares_sharer", Table: "shares", Columns: "sharer_id", RefTable: "members", RefColumns: "id", OnDelete: "a", OnUpdate: "a"},
	{Name: "fk_share_scope_categories_share", Table: "share_scope_categories", Columns: "share_id, sharer_id, share_status", RefTable: "shares", RefColumns: "id, sharer_id, status", OnDelete: "c", OnUpdate: "a"},
	{Name: "fk_share_scope_categories_category", Table: "share_scope_categories", Columns: "category_id, sharer_id", RefTable: "categories", RefColumns: "id, owner_id", OnDelete: "a", OnUpdate: "a"},
}

// sharingEnumChecks는 도메인 4.4절 열거형 값(Q-270, Q-271)과 그 부분 집합을 저장하는 CHECK다.
var sharingEnumChecks = []enumCheckSpec{
	// ShareRequestStatus(도메인 4.4절)
	{Constraint: "ck_share_requests_status", Values: []string{"PENDING", "APPROVED", "REJECTED", "CANCELED", "EXPIRED"}},
	// 요청자 상태 사본: MemberStatus 중 ACTIVE·WITHDRAWN(데이터 모델 3.10절, Q-188)
	{Constraint: "ck_share_requests_requester_status", Values: []string{"ACTIVE", "WITHDRAWN"}},
	// ShareStatus(도메인 4.4절)
	{Constraint: "ck_shares_status", Values: []string{"ACTIVE", "REVOKED"}},
	// RevokeReason(도메인 4.4절, Q-270)
	{Constraint: "ck_shares_revoke_reason", Values: []string{"SHARER_CANCELED", "REQUESTER_RELEASED", "SCOPE_EMPTIED", "MEMBER_WITHDRAWN"}},
	// 범위 행은 ACTIVE 관계에만(Q-183)
	{Constraint: "ck_share_scope_categories_active", Values: []string{"ACTIVE"}},
}

// ---------------------------------------------------------------------
// 시험 데이터(고정 ID·고정 시각, PR-07)
// t0 = 2027-01-11T00:00Z(요청 시각), 기한 = t0 + 168시간 = 2027-01-18T00:00Z.
// ---------------------------------------------------------------------

const (
	shareT2      = "2027-01-12T00:00:00Z"
	reqExpires   = "2027-01-18T00:00:00Z"
	reqMessage   = "일정 공유 부탁합니다"
	catBHome     = "01960000-0000-7000-8000-0000000000cd"
	shareReq1    = "01960000-0000-7000-8000-000000000101"
	shareReq2    = "01960000-0000-7000-8000-000000000102"
	share1       = "01960000-0000-7000-8000-000000000201"
	share2       = "01960000-0000-7000-8000-000000000202"
	missingCatID = "01960000-0000-7000-8000-0000000000fe"
)

// insertInto는 row를 table에 넣는 INSERT 문이다(컬럼 이름순).
func (r row) insertInto(table string) string {
	cols := slices.Sorted(maps.Keys(r))
	vals := make([]string, len(cols))
	for i, c := range cols {
		vals[i] = r[c]
	}
	return "INSERT INTO " + table + " (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(vals, ", ") + ")"
}

// pendingReq: A → B 대기 요청(requester_status는 기본값 ACTIVE).
var pendingReq = row{
	"id": lit(shareReq1), "requester_id": lit(memberA), "sharer_id": lit(memberB),
	"message": lit(reqMessage), "status": lit("PENDING"),
	"requested_at": lit(t0), "expires_at": lit(reqExpires),
}

// processedReq는 pendingReq를 기한 전(t1)에 status로 처리한 행이다. EXPIRED는 처리 시각 = 기한.
func processedReq(status string) row {
	if status == "EXPIRED" {
		return pendingReq.with("status", lit(status), "processed_at", lit(reqExpires))
	}
	return pendingReq.with("status", lit(status), "processed_at", lit(t1))
}

func reqSQL(r row) string { return r.insertInto("share_requests") }

// activeShare: A(요청자) → B(공유자) ACTIVE 관계.
var activeShare = row{
	"id": lit(share1), "requester_id": lit(memberA), "sharer_id": lit(memberB),
	"status": lit("ACTIVE"), "started_at": lit(t1), "updated_at": lit(t1),
}

// revokedShare: activeShare를 공유자가 취소한 기록.
var revokedShare = activeShare.with(
	"status", lit("REVOKED"), "revoked_at", lit(shareT2), "revoke_reason", lit("SHARER_CANCELED"), "updated_at", lit(shareT2),
)

func shareSQL(r row) string { return r.insertInto("shares") }

func scopeSQL(shareID, sharerID, categoryID string) string {
	return fmt.Sprintf(`INSERT INTO share_scope_categories (share_id, sharer_id, category_id)
		VALUES ('%s', '%s', '%s')`, shareID, sharerID, categoryID)
}

// withdrawSQL은 회원을 탈퇴로 바꾼다(데이터 모델 6.4절: ck_members_status_fields가 요구하는 값을 함께 지움).
func withdrawSQL(memberID string) string {
	return `UPDATE members SET status = 'WITHDRAWN', email = NULL, display_name = NULL, password_hash = NULL,
		time_zone = NULL, registered_at = NULL, activated_at = NULL, withdrawn_at = '` + shareT2 + `', updated_at = '` + shareT2 + `'
		WHERE id = '` + memberID + `' AND status = 'ACTIVE'`
}

// shareMembers: 활성 회원 A·B·C.
var shareMembers = []string{
	activeMemberSQL(memberA, "kim01", "kim@example.com"),
	activeMemberSQL(memberB, "lee02", "lee@example.com"),
	activeMemberSQL(memberC, "park03", "park@example.com"),
}

// sharingBase: 회원 A·B·C와 카테고리(A: Work, B: Work·Home).
var sharingBase = slices.Concat(shareMembers, []string{
	categorySQL(catA, memberA, "Work", false),
	categorySQL(catB, memberB, "Work", false),
	categorySQL(catBHome, memberB, "Home", false),
})

func membersWith(extra ...string) []string { return slices.Concat(shareMembers, extra) }
func sharingWith(extra ...string) []string { return slices.Concat(sharingBase, extra) }

// requirePgErrorOneOf는 err가 SQLSTATE code이고 제약 이름이 constraints 중 하나인지 확인한다.
// 한 행이 CHECK 여러 개를 동시에 어길 때 어느 것이 먼저 보고되는지는 계약이 아니다.
func requirePgErrorOneOf(t *testing.T, err error, code string, constraints ...string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("PgError(%s %v)를 기대했으나 %v", code, constraints, err)
	}
	if pgErr.Code != code || !slices.Contains(constraints, pgErr.ConstraintName) {
		t.Fatalf("기대 %s %v, 실제 %s %s (%s)", code, constraints, pgErr.Code, pgErr.ConstraintName, pgErr.Message)
	}
}

// ---------------------------------------------------------------------
// 구조 시험
// ---------------------------------------------------------------------

// 데이터 모델 1.4절: 3개 테이블의 컬럼·제약·인덱스 이름이 3.10~3.12절, 4장, 8.5절과 같다.
func TestSharing_ERD14_TablesConstraintsIndexes(t *testing.T) {
	pool := migratedPool(t)

	for _, spec := range sharingTables {
		t.Run("ERD-3 "+spec.Name, func(t *testing.T) {
			checkColumns(t, pool, spec)
			checkConstraints(t, pool, spec)
			checkIndexes(t, pool, spec)
		})
	}

	t.Run("ERD-4.3 외래 키 대상과 삭제·갱신 동작", func(t *testing.T) {
		for _, fk := range sharingForeignKeys {
			checkForeignKey(t, pool, fk)
		}
	})

	// 8.5절: 외래 키의 참조 쪽 첫 컬럼으로 시작하는 전체(부분 아님) 인덱스가 있다
	// (회원 삭제·카테고리 삭제 때 외래 키 검사가 전체 스캔을 하지 않음).
	t.Run("ERD-8.5 외래 키 참조 컬럼 인덱스", func(t *testing.T) {
		for _, fk := range sharingForeignKeys {
			first := strings.Split(fk.Columns, ", ")[0]
			n := queryInt(t, pool, `SELECT count(*)::int FROM pg_index x
				JOIN pg_attribute a ON a.attrelid = x.indrelid AND a.attnum = x.indkey[0]
				WHERE x.indrelid = $1::regclass AND x.indpred IS NULL AND a.attname = $2`, "public."+fk.Table, first)
			if n == 0 {
				t.Errorf("%s: %s.%s로 시작하는 전체 인덱스가 없다", fk.Name, fk.Table, first)
			}
		}
	})
}

// OPS-08, 데이터 모델 10.1절: 00003만 되돌리면 공유 테이블만 사라지고, 다시 올리면 전체가 생긴다.
func TestSharing_OPS08_DownToScheduleOnly(t *testing.T) {
	url := testkit.TempDatabase(t)
	pool := testkit.Pool(t, url)
	p := testkit.Migrator(t, url)
	ctx := context.Background()

	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("Up 실패: %v", err)
	}
	if _, err := p.DownTo(ctx, 2); err != nil {
		t.Fatalf("DownTo(2) 실패: %v", err)
	}
	requireSameSet(t, "DownTo(2) 뒤 public 테이블", slices.Concat(tableNames(memberTables), tableNames(scheduleTables)),
		queryStrings(t, pool, publicTablesSQL, gooseVersionTable))
	if v, err := p.GetDBVersion(ctx); err != nil || v != 2 {
		t.Fatalf("DownTo(2) 뒤 버전 %d(%v), 기대 2", v, err)
	}
	if left := queryStrings(t, pool, `SELECT indexname FROM pg_indexes WHERE schemaname = 'public'
		AND indexname LIKE '%share%'`); len(left) != 0 {
		t.Fatalf("DownTo(2) 뒤 남은 공유 인덱스: %v", left)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("다시 Up 실패: %v", err)
	}
	requireSameSet(t, "다시 Up 뒤 public 테이블", tableNames(expectedTables), queryStrings(t, pool, publicTablesSQL, gooseVersionTable))
}

// ---------------------------------------------------------------------
// 열거형 값(Q-270, Q-271, CODE-04)
// ---------------------------------------------------------------------

// Q-270: shares.revoke_reason CHECK 값이 도메인 4.4절 RevokeReason과 정확히 같고,
// 요청·관계 상태 CHECK 값도 ShareRequestStatus, ShareStatus와 같다.
func TestSharing_Q270_RevokeReasonValues(t *testing.T) {
	pool := migratedPool(t)

	for _, ec := range sharingEnumChecks {
		t.Run("Q-270 "+ec.Constraint+" 값", func(t *testing.T) {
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

	revokedWith := func(reason string) string { return shareSQL(revokedShare.with("revoke_reason", lit(reason))) }
	runViolations(t, pool, []violationCase{
		// API 설계 v0.2 안(Q-270에서 채택하지 않음)
		{name: "Q-270 CANCELED_BY_SHARER 거부", code: "23514", constraint: "ck_shares_revoke_reason",
			setup: shareMembers, stmt: revokedWith("CANCELED_BY_SHARER")},
		{name: "Q-270 RELEASED_BY_REQUESTER 거부", code: "23514", constraint: "ck_shares_revoke_reason",
			setup: shareMembers, stmt: revokedWith("RELEASED_BY_REQUESTER")},
		{name: "Q-270 소문자 sharer_canceled 거부", code: "23514", constraint: "ck_shares_revoke_reason",
			setup: shareMembers, stmt: revokedWith("sharer_canceled")},
		{name: "Q-271 shares.status 목록 밖 ENDED 거부", code: "23514", constraint: "ck_shares_status",
			setup: shareMembers, stmt: shareSQL(activeShare.with("status", lit("ENDED")))},
		{name: "Q-271 share_requests.status 목록 밖 ACCEPTED 거부", code: "23514", constraint: "ck_share_requests_status",
			setup: shareMembers, stmt: reqSQL(processedReq("APPROVED").with("status", lit("ACCEPTED")))},
		{name: "Q-271 share_requests.status 소문자 pending 거부", code: "23514", constraint: "ck_share_requests_status",
			setup: shareMembers, stmt: reqSQL(pendingReq.with("status", lit("pending"), "processed_at", lit(t1)))},
		{name: "Q-188 requester_status PENDING_VERIFICATION 거부", code: "23514", constraint: "ck_share_requests_requester_status",
			setup: shareMembers, stmt: reqSQL(processedReq("REJECTED").with("requester_status", lit("PENDING_VERIFICATION")))},
	})

	reasons := []string{"SHARER_CANCELED", "REQUESTER_RELEASED", "SCOPE_EMPTIED", "MEMBER_WITHDRAWN"}
	allowed := []allowedCase{}
	for i, r := range reasons {
		id := fmt.Sprintf("01960000-0000-7000-8000-0000000002%02d", 10+i)
		allowed = append(allowed, allowedCase{name: "Q-270 " + r + " 허용", setup: shareMembers,
			stmt: shareSQL(revokedShare.with("id", lit(id), "revoke_reason", lit(r)))})
	}
	for _, s := range []string{"APPROVED", "REJECTED", "CANCELED", "EXPIRED"} {
		allowed = append(allowed, allowedCase{name: "Q-271 요청 상태 " + s + " 허용", setup: shareMembers, stmt: reqSQL(processedReq(s))})
	}
	allowed = append(allowed, allowedCase{name: "Q-271 요청 상태 PENDING 허용", setup: shareMembers, stmt: reqSQL(pendingReq)})
	runAllowed(t, pool, allowed)
}

// ---------------------------------------------------------------------
// 유일성(BR-33, BR-42, NFR-14)
// ---------------------------------------------------------------------

// BR-33, BR-38, Q-44, NFR-14: 방향 있는 쌍(요청자 → 공유자)마다 대기 요청은 1건이다.
func TestSharing_BR33_NFR14_SinglePendingRequestPerPair(t *testing.T) {
	pool := migratedPool(t)
	second := pendingReq.with("id", lit(shareReq2), "requested_at", lit(t1),
		"expires_at", lit("2027-01-18T00:05:00Z"))

	runViolations(t, pool, []violationCase{
		{name: "BR-33 같은 쌍 두 번째 PENDING", code: "23505", constraint: "uq_share_requests_pending_pair",
			setup: membersWith(reqSQL(pendingReq)), stmt: reqSQL(second)},
		{name: "BR-33 처리된 요청을 PENDING으로 되돌려 대기 2건", code: "23505", constraint: "uq_share_requests_pending_pair",
			setup: membersWith(reqSQL(processedReq("REJECTED")), reqSQL(second)),
			stmt:  `UPDATE share_requests SET status = 'PENDING', processed_at = NULL WHERE id = '` + shareReq1 + `'`},
	})

	allowed := []allowedCase{}
	for _, s := range []string{"APPROVED", "REJECTED", "CANCELED", "EXPIRED"} {
		allowed = append(allowed, allowedCase{name: "BR-38 " + s + " 뒤 같은 쌍 새 PENDING",
			setup: membersWith(reqSQL(processedReq(s))), stmt: reqSQL(second)})
	}
	allowed = append(allowed,
		allowedCase{name: "BR-33 반대 방향(B → A) PENDING은 별도 쌍",
			setup: membersWith(reqSQL(pendingReq)),
			stmt:  reqSQL(second.with("requester_id", lit(memberB), "sharer_id", lit(memberA)))},
		allowedCase{name: "BR-33 같은 요청자의 다른 공유자(A → C) PENDING",
			setup: membersWith(reqSQL(pendingReq)),
			stmt:  reqSQL(second.with("sharer_id", lit(memberC)))},
		allowedCase{name: "BR-33 다른 요청자의 같은 공유자(C → B) PENDING",
			setup: membersWith(reqSQL(pendingReq)),
			stmt:  reqSQL(second.with("requester_id", lit(memberC)))},
		allowedCase{name: "BR-38 같은 쌍 처리된 요청 여러 건",
			setup: membersWith(reqSQL(processedReq("REJECTED"))),
			stmt:  reqSQL(second.with("status", lit("CANCELED"), "processed_at", lit(shareT2)))},
	)
	runAllowed(t, pool, allowed)
}

// BR-42, Q-34, NFR-14: 방향 있는 쌍마다 ACTIVE 관계는 1개, REVOKED 기록은 여러 개.
func TestSharing_BR42_NFR14_SingleActiveSharePerPair(t *testing.T) {
	pool := migratedPool(t)
	second := activeShare.with("id", lit(share2), "started_at", lit(shareT2), "updated_at", lit(shareT2))

	runViolations(t, pool, []violationCase{
		{name: "BR-42 같은 쌍 두 번째 ACTIVE", code: "23505", constraint: "uq_shares_active_pair",
			setup: membersWith(shareSQL(activeShare)), stmt: shareSQL(second)},
	})

	runAllowed(t, pool, []allowedCase{
		{name: "BR-42 철회된 관계 뒤 같은 쌍 새 ACTIVE",
			setup: membersWith(shareSQL(revokedShare)), stmt: shareSQL(second)},
		{name: "BR-42 같은 쌍 REVOKED 기록 여러 개",
			setup: membersWith(shareSQL(revokedShare)),
			stmt: shareSQL(second.with("status", lit("REVOKED"), "revoked_at", lit(reqExpires),
				"revoke_reason", lit("REQUESTER_RELEASED")))},
		{name: "BR-42 반대 방향(B → A) ACTIVE는 별도 쌍",
			setup: membersWith(shareSQL(activeShare)),
			stmt:  shareSQL(second.with("requester_id", lit(memberB), "sharer_id", lit(memberA)))},
	})
}

// ---------------------------------------------------------------------
// 탈퇴와 요청 메시지(BR-07, Q-188)
// ---------------------------------------------------------------------

// BR-07, Q-188, Q-226: 요청자 회원 상태를 WITHDRAWN으로 바꿀 때 메시지가 남은 요청이 있으면
// ON UPDATE CASCADE로 바뀐 requester_status가 ck_share_requests_*에 걸려 23514로 실패한다.
func TestSharing_BR07_Q188_WithdrawWithMessageRejected(t *testing.T) {
	pool := migratedPool(t)
	rejectedToC := reqSQL(processedReq("REJECTED").with("id", lit(shareReq2), "sharer_id", lit(memberC)))
	eraseMessages := `UPDATE share_requests SET message = NULL WHERE requester_id = '` + memberA + `'`
	cancelPending := `UPDATE share_requests SET status = 'CANCELED', processed_at = '` + shareT2 + `'
		WHERE requester_id = '` + memberA + `' AND status = 'PENDING'`

	runViolations(t, pool, []violationCase{
		{name: "Q-188 처리된 요청 메시지가 남은 요청자 탈퇴", code: "23514", constraint: "ck_share_requests_withdrawn_message_erased",
			setup: membersWith(reqSQL(processedReq("REJECTED"))), stmt: withdrawSQL(memberA)},
		{name: "Q-188 처리된 요청 2건 중 1건만 메시지를 지운 요청자 탈퇴", code: "23514", constraint: "ck_share_requests_withdrawn_message_erased",
			setup: membersWith(reqSQL(processedReq("APPROVED")), rejectedToC,
				`UPDATE share_requests SET message = NULL WHERE id = '`+shareReq1+`'`),
			stmt: withdrawSQL(memberA)},
		{name: "Q-188 대기 요청을 취소하기 전에 메시지 삭제", code: "23514", constraint: "ck_share_requests_pending_message",
			setup: membersWith(reqSQL(pendingReq)), stmt: eraseMessages},
		{name: "Q-188 요청자 상태 사본만 WITHDRAWN으로 직접 바꾸기(회원 행 없음)", code: "23503", constraint: "fk_share_requests_requester",
			setup: membersWith(reqSQL(processedReq("REJECTED").with("message", "NULL"))),
			stmt:  `UPDATE share_requests SET requester_status = 'WITHDRAWN' WHERE id = '` + shareReq1 + `'`},
		{name: "BR-30 탈퇴한 회원이 요청자인 새 요청(기본 requester_status ACTIVE)", code: "23503", constraint: "fk_share_requests_requester",
			setup: []string{withdrawnMemberSQL(memberA, "kim01"), activeMemberSQL(memberB, "lee02", "lee@example.com")},
			stmt:  reqSQL(pendingReq)},
		{name: "BR-30 인증 대기 회원이 요청자인 새 요청", code: "23503", constraint: "fk_share_requests_requester",
			setup: []string{pendingMemberSQL(memberA, "kim01", "kim@example.com"), activeMemberSQL(memberB, "lee02", "lee@example.com")},
			stmt:  reqSQL(pendingReq)},
	})

	t.Run("Q-188 대기 요청이 남은 요청자 탈퇴", func(t *testing.T) {
		err := runInTx(t, pool, membersWith(reqSQL(pendingReq)), withdrawSQL(memberA))
		requirePgErrorOneOf(t, err, "23514",
			"ck_share_requests_pending_requester_active", "ck_share_requests_withdrawn_message_erased")
	})

	runAllowed(t, pool, []allowedCase{
		{name: "Q-188 메시지를 NULL로 지운 뒤 요청자 탈퇴",
			setup: membersWith(reqSQL(processedReq("REJECTED")), eraseMessages), stmt: withdrawSQL(memberA)},
		{name: "6.4 대기 요청 취소 → 메시지 삭제 → 요청자 탈퇴(처리 순서)",
			setup: membersWith(reqSQL(pendingReq), rejectedToC, cancelPending, eraseMessages), stmt: withdrawSQL(memberA)},
		{name: "6.4 받은 요청의 메시지는 남긴 채 공유자 탈퇴",
			setup: membersWith(reqSQL(processedReq("APPROVED"))), stmt: withdrawSQL(memberB)},
		{name: "Q-188 요청이 없는 회원 탈퇴",
			setup: membersWith(reqSQL(processedReq("APPROVED"))), stmt: withdrawSQL(memberC)},
	})

	t.Run("Q-188 탈퇴 뒤 requester_status가 연쇄 갱신되고 행·상태는 남음", func(t *testing.T) {
		ctx := context.Background()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, s := range membersWith(reqSQL(pendingReq), rejectedToC, cancelPending, eraseMessages, withdrawSQL(memberA)) {
			if _, err := tx.Exec(ctx, s); err != nil {
				t.Fatalf("준비 실패: %v\n%s", err, s)
			}
		}
		rows, err := tx.Query(ctx, `SELECT id::text, requester_status, status, message IS NULL FROM share_requests ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		want := map[string]string{shareReq1: "WITHDRAWN CANCELED true", shareReq2: "WITHDRAWN REJECTED true"}
		got := map[string]string{}
		for rows.Next() {
			var id, rs, st string
			var erased bool
			if err := rows.Scan(&id, &rs, &st, &erased); err != nil {
				t.Fatal(err)
			}
			got[id] = fmt.Sprintf("%s %s %t", rs, st, erased)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(want, got) {
			t.Errorf("탈퇴 뒤 요청 행\n 기대: %v\n 실제: %v", want, got)
		}
	})
}

// ---------------------------------------------------------------------
// 요청 CHECK(BR-31, BR-32, BR-35, BR-36, Q-185)
// ---------------------------------------------------------------------

// BR-35, BR-36, AC-62, Q-185: 기한은 정확히 168시간, 처리 시각은 PENDING이 아닐 때만,
// 승인·거절·취소는 기한 전, 만료 처리 시각 = 기한.
func TestSharing_BR35_BR36_Q185_RequestChecks(t *testing.T) {
	pool := migratedPool(t)
	// 2027-03-14에 미국 동부 DST가 시작한다. 2027-03-10T12:00Z + '7 days'(뉴욕) = 167시간.
	const dstRequested = "2027-03-10T12:00:00Z"
	newYork := "SET LOCAL TimeZone = 'America/New_York'"
	dstReq := func(expires string) string {
		return reqSQL(pendingReq.with("requested_at", lit(dstRequested), "expires_at", expires))
	}

	runViolations(t, pool, []violationCase{
		// 기한(ck_share_requests_expires_at)
		{name: "BR-35 기한 167시간", code: "23514", constraint: "ck_share_requests_expires_at",
			setup: shareMembers, stmt: reqSQL(pendingReq.with("expires_at", lit("2027-01-17T23:00:00Z")))},
		{name: "BR-35 기한 168시간 + 1초", code: "23514", constraint: "ck_share_requests_expires_at",
			setup: shareMembers, stmt: reqSQL(pendingReq.with("expires_at", lit("2027-01-18T00:00:01Z")))},
		{name: "Q-185 DST 구간 '7 days'(167시간) 기한 거부", code: "23514", constraint: "ck_share_requests_expires_at",
			setup: membersWith(newYork), stmt: dstReq(`timestamptz '` + dstRequested + `' + interval '7 days'`)},
		// 처리 시각 유무(ck_share_requests_processed_presence)
		{name: "BR-36 PENDING에 처리 시각", code: "23514", constraint: "ck_share_requests_processed_presence",
			setup: shareMembers, stmt: reqSQL(pendingReq.with("processed_at", lit(t1)))},
		{name: "BR-36 APPROVED에 처리 시각 없음", code: "23514", constraint: "ck_share_requests_processed_presence",
			setup: shareMembers, stmt: reqSQL(pendingReq.with("status", lit("APPROVED")))},
		{name: "BR-36 EXPIRED에 처리 시각 없음", code: "23514", constraint: "ck_share_requests_processed_presence",
			setup: shareMembers, stmt: reqSQL(pendingReq.with("status", lit("EXPIRED")))},
		// 기한 전 처리(ck_share_requests_processed_before_expiry)
		{name: "AC-62 승인 처리 시각 = 기한", code: "23514", constraint: "ck_share_requests_processed_before_expiry",
			setup: shareMembers, stmt: reqSQL(processedReq("APPROVED").with("processed_at", lit(reqExpires)))},
		{name: "AC-62 거절 처리 시각 > 기한", code: "23514", constraint: "ck_share_requests_processed_before_expiry",
			setup: shareMembers, stmt: reqSQL(processedReq("REJECTED").with("processed_at", lit("2027-01-18T00:05:00Z")))},
		{name: "AC-62 취소 처리 시각 = 기한", code: "23514", constraint: "ck_share_requests_processed_before_expiry",
			setup: shareMembers, stmt: reqSQL(processedReq("CANCELED").with("processed_at", lit(reqExpires)))},
		{name: "AC-60 기한 지난 대기 요청을 승인으로 갱신", code: "23514", constraint: "ck_share_requests_processed_before_expiry",
			setup: membersWith(reqSQL(pendingReq)),
			stmt:  `UPDATE share_requests SET status = 'APPROVED', processed_at = '2027-01-18T01:00:00Z' WHERE id = '` + shareReq1 + `'`},
		// 만료 처리 시각(ck_share_requests_expired_at_deadline)
		{name: "Q-134 만료 처리 시각 < 기한", code: "23514", constraint: "ck_share_requests_expired_at_deadline",
			setup: shareMembers, stmt: reqSQL(processedReq("EXPIRED").with("processed_at", lit("2027-01-17T23:59:59Z")))},
		{name: "Q-134 만료 처리 시각 = 작업 실행 시각(기한 + 5분)", code: "23514", constraint: "ck_share_requests_expired_at_deadline",
			setup: shareMembers, stmt: reqSQL(processedReq("EXPIRED").with("processed_at", lit("2027-01-18T00:05:00Z")))},
		// 자기 자신, 메시지
		{name: "BR-32 자기 자신에게 요청", code: "23514", constraint: "ck_share_requests_not_self",
			setup: shareMembers, stmt: reqSQL(pendingReq.with("sharer_id", lit(memberA)))},
		{name: "BR-31 메시지 201자", code: "23514", constraint: "ck_share_requests_message_length",
			setup: shareMembers, stmt: reqSQL(pendingReq.with("message", lit(strings.Repeat("가", 201))))},
		{name: "BR-31 빈 메시지", code: "23514", constraint: "ck_share_requests_message_length",
			setup: shareMembers, stmt: reqSQL(pendingReq.with("message", lit("")))},
		{name: "BR-31 메시지 없는 대기 요청", code: "23514", constraint: "ck_share_requests_pending_message",
			setup: shareMembers, stmt: reqSQL(pendingReq.with("message", "NULL"))},
		// 외래 키
		{name: "BR-30 없는 공유자에게 요청", code: "23503", constraint: "fk_share_requests_sharer",
			setup: shareMembers, stmt: reqSQL(pendingReq.with("sharer_id", lit("01960000-0000-7000-8000-0000000000ef")))},
		{name: "Q-186 받은 요청이 있는 회원 행 삭제 거부", code: "23503", constraint: "fk_share_requests_sharer",
			setup: membersWith(reqSQL(processedReq("REJECTED"))), stmt: `DELETE FROM members WHERE id = '` + memberB + `'`},
		{name: "Q-186 보낸 요청이 있는 회원 행 삭제 거부", code: "23503", constraint: "fk_share_requests_requester",
			setup: membersWith(reqSQL(processedReq("REJECTED"))), stmt: `DELETE FROM members WHERE id = '` + memberA + `'`},
	})

	// 대기 요청은 메시지가 있어야 하고 WITHDRAWN 사본은 메시지가 없어야 하므로,
	// "대기 + WITHDRAWN" 행은 항상 CHECK 둘 이상을 어긴다(보고되는 이름은 그중 하나).
	t.Run("BR-07 대기 요청의 요청자 상태 사본 WITHDRAWN", func(t *testing.T) {
		err := runInTx(t, pool, shareMembers, reqSQL(pendingReq.with("requester_status", lit("WITHDRAWN"))))
		requirePgErrorOneOf(t, err, "23514",
			"ck_share_requests_pending_requester_active", "ck_share_requests_withdrawn_message_erased")
	})

	runAllowed(t, pool, []allowedCase{
		{name: "BR-35 기한 정확히 168시간", setup: shareMembers, stmt: reqSQL(pendingReq)},
		{name: "Q-185 DST 구간 '168 hours' 기한 허용", setup: membersWith(newYork),
			stmt: dstReq(`timestamptz '` + dstRequested + `' + interval '168 hours'`)},
		{name: "AC-62 승인 처리 시각 = 기한 - 1마이크로초", setup: shareMembers,
			stmt: reqSQL(processedReq("APPROVED").with("processed_at", `timestamptz '`+reqExpires+`' - interval '1 microsecond'`))},
		{name: "BR-36 거절 처리 시각 = 요청 시각", setup: shareMembers,
			stmt: reqSQL(processedReq("REJECTED").with("processed_at", lit(t0)))},
		{name: "Q-134 만료 처리 시각 = 기한", setup: shareMembers, stmt: reqSQL(processedReq("EXPIRED"))},
		{name: "6.2 기한 전 대기 요청 승인 갱신", setup: membersWith(reqSQL(pendingReq)),
			stmt: `UPDATE share_requests SET status = 'APPROVED', processed_at = '` + t1 + `' WHERE id = '` + shareReq1 + `'`},
		{name: "6.2 기한 지난 대기 요청 만료 갱신(processed_at = expires_at)", setup: membersWith(reqSQL(pendingReq)),
			stmt: `UPDATE share_requests SET status = 'EXPIRED', processed_at = expires_at WHERE id = '` + shareReq1 + `'`},
		{name: "BR-31 메시지 200자(코드 포인트)", setup: shareMembers,
			stmt: reqSQL(pendingReq.with("message", lit(strings.Repeat("가", 200))))},
		{name: "BR-31 메시지 1자", setup: shareMembers, stmt: reqSQL(pendingReq.with("message", lit("a")))},
		{name: "Q-188 처리된 요청의 메시지 NULL(요청자 ACTIVE, 4.6절 C5로 점검)", setup: shareMembers,
			stmt: reqSQL(processedReq("CANCELED").with("message", "NULL"))},
	})
}

// ---------------------------------------------------------------------
// 관계 CHECK(BR-42, BR-46, Q-45)
// ---------------------------------------------------------------------

// BR-46, Q-45, Q-174: 철회 시각·사유는 REVOKED일 때만, 둘 다 있고, 철회 시각 ≥ 시작 시각.
func TestSharing_BR46_Q45_ShareChecks(t *testing.T) {
	pool := migratedPool(t)

	runViolations(t, pool, []violationCase{
		{name: "BR-46 ACTIVE에 철회 시각", code: "23514", constraint: "ck_shares_revocation_fields",
			setup: shareMembers, stmt: shareSQL(activeShare.with("revoked_at", lit(shareT2)))},
		{name: "BR-46 ACTIVE에 철회 사유", code: "23514", constraint: "ck_shares_revocation_fields",
			setup: shareMembers, stmt: shareSQL(activeShare.with("revoke_reason", lit("SHARER_CANCELED")))},
		{name: "BR-46 REVOKED에 철회 사유 없음", code: "23514", constraint: "ck_shares_revocation_fields",
			setup: shareMembers, stmt: shareSQL(revokedShare.with("revoke_reason", "NULL"))},
		{name: "BR-46 REVOKED에 철회 시각 없음", code: "23514", constraint: "ck_shares_revocation_fields",
			setup: shareMembers, stmt: shareSQL(revokedShare.with("revoked_at", "NULL"))},
		{name: "BR-46 철회 시각 < 시작 시각", code: "23514", constraint: "ck_shares_revoked_after_start",
			setup: shareMembers, stmt: shareSQL(revokedShare.with("revoked_at", lit(t0)))},
		{name: "BR-32 자기 자신과의 관계", code: "23514", constraint: "ck_shares_not_self",
			setup: shareMembers, stmt: shareSQL(activeShare.with("sharer_id", lit(memberA)))},
		{name: "BR-46 철회 사유 없이 REVOKED로 갱신", code: "23514", constraint: "ck_shares_revocation_fields",
			setup: membersWith(shareSQL(activeShare)),
			stmt:  `UPDATE shares SET status = 'REVOKED', revoked_at = '` + shareT2 + `' WHERE id = '` + share1 + `'`},
		{name: "BR-42 REVOKED를 ACTIVE로 되돌림(철회 필드 남음)", code: "23514", constraint: "ck_shares_revocation_fields",
			setup: membersWith(shareSQL(revokedShare)),
			stmt:  `UPDATE shares SET status = 'ACTIVE' WHERE id = '` + share1 + `'`},
		{name: "BR-42 없는 회원과의 관계", code: "23503", constraint: "fk_shares_requester",
			setup: shareMembers, stmt: shareSQL(activeShare.with("requester_id", lit("01960000-0000-7000-8000-0000000000ef")))},
		{name: "Q-186 관계 요청자 회원 행 삭제 거부", code: "23503", constraint: "fk_shares_requester",
			setup: membersWith(shareSQL(revokedShare)), stmt: `DELETE FROM members WHERE id = '` + memberA + `'`},
		{name: "Q-186 관계 공유자 회원 행 삭제 거부", code: "23503", constraint: "fk_shares_sharer",
			setup: membersWith(shareSQL(revokedShare)), stmt: `DELETE FROM members WHERE id = '` + memberB + `'`},
	})

	runAllowed(t, pool, []allowedCase{
		{name: "BR-46 철회 시각 = 시작 시각", setup: shareMembers,
			stmt: shareSQL(revokedShare.with("revoked_at", lit(t1)))},
		{name: "6.2 범위 없는 ACTIVE 관계 철회 갱신", setup: membersWith(shareSQL(activeShare)),
			stmt: `UPDATE shares SET status = 'REVOKED', revoked_at = '` + shareT2 + `', revoke_reason = 'REQUESTER_RELEASED',
				updated_at = '` + shareT2 + `' WHERE id = '` + share1 + `' AND status = 'ACTIVE'`},
	})
}

// ---------------------------------------------------------------------
// 공유 범위(BR-16, BR-37, BR-43, Q-183)
// ---------------------------------------------------------------------

// BR-37, BR-16, Q-183, AC-60: 범위 행은 ACTIVE 관계의 공유자 자신의 카테고리만 가리키고,
// 관계 삭제 시 함께 삭제되며, 범위에 든 카테고리와 범위가 남은 관계의 철회는 막힌다.
func TestSharing_BR37_Q183_ScopeForeignKeys(t *testing.T) {
	pool := migratedPool(t)
	withActive := sharingWith(shareSQL(activeShare))
	withScope := sharingWith(shareSQL(activeShare), scopeSQL(share1, memberB, catB))
	revokeSQL := `UPDATE shares SET status = 'REVOKED', revoked_at = '` + shareT2 + `', revoke_reason = 'SHARER_CANCELED'
		WHERE id = '` + share1 + `' AND status = 'ACTIVE'`

	runViolations(t, pool, []violationCase{
		{name: "Q-183 범위 행 share_status REVOKED", code: "23514", constraint: "ck_share_scope_categories_active",
			setup: sharingWith(shareSQL(revokedShare)),
			stmt: `INSERT INTO share_scope_categories (share_id, sharer_id, share_status, category_id)
				VALUES ('` + share1 + `', '` + memberB + `', 'REVOKED', '` + catB + `')`},
		{name: "Q-183 REVOKED 관계에 범위 행", code: "23503", constraint: "fk_share_scope_categories_share",
			setup: sharingWith(shareSQL(revokedShare)), stmt: scopeSQL(share1, memberB, catB)},
		{name: "BR-37 범위 행의 공유자가 관계의 공유자와 다름(A의 카테고리)", code: "23503", constraint: "fk_share_scope_categories_share",
			setup: withActive, stmt: scopeSQL(share1, memberA, catA)},
		{name: "BR-37 공유자가 아닌 회원의 카테고리", code: "23503", constraint: "fk_share_scope_categories_category",
			setup: withActive, stmt: scopeSQL(share1, memberB, catA)},
		{name: "AC-60 없는(삭제된) 카테고리로 범위", code: "23503", constraint: "fk_share_scope_categories_category",
			setup: withActive, stmt: scopeSQL(share1, memberB, missingCatID)},
		{name: "BR-43 없는 관계에 범위 행", code: "23503", constraint: "fk_share_scope_categories_share",
			setup: sharingBase, stmt: scopeSQL(share1, memberB, catB)},
		{name: "BR-43 같은 관계에 같은 카테고리 두 번", code: "23505", constraint: "pk_share_scope_categories",
			setup: withScope, stmt: scopeSQL(share1, memberB, catB)},
		{name: "BR-16 범위에 든 카테고리 삭제 거부", code: "23503", constraint: "fk_share_scope_categories_category",
			setup: withScope, stmt: `DELETE FROM categories WHERE id = '` + catB + `'`},
		{name: "Q-183 범위 행이 남은 관계 철회 거부(ON UPDATE NO ACTION)", code: "23503", constraint: "fk_share_scope_categories_share",
			setup: withScope, stmt: revokeSQL},
		{name: "Q-183 범위 행의 공유자 변경 거부", code: "23503", constraint: "fk_share_scope_categories_share",
			setup: withScope, stmt: `UPDATE share_scope_categories SET sharer_id = '` + memberA + `', category_id = '` + catA + `'`},
	})

	runAllowed(t, pool, []allowedCase{
		{name: "BR-37 공유자 자신의 카테고리 2개를 범위로", setup: sharingWith(shareSQL(activeShare), scopeSQL(share1, memberB, catB)),
			stmt: scopeSQL(share1, memberB, catBHome)},
		{name: "BR-16 범위 행을 뺀 뒤 카테고리 삭제", setup: sharingWith(shareSQL(activeShare), scopeSQL(share1, memberB, catB),
			scopeSQL(share1, memberB, catBHome), `DELETE FROM share_scope_categories WHERE category_id = '`+catB+`'`),
			stmt: `DELETE FROM categories WHERE id = '` + catB + `'`},
		{name: "6.2 범위 행 삭제 후 철회", setup: sharingWith(shareSQL(activeShare), scopeSQL(share1, memberB, catB),
			`DELETE FROM share_scope_categories WHERE share_id = '`+share1+`'`),
			stmt: revokeSQL},
		{name: "BR-43 범위 교체(전체 삭제 후 새 집합)", setup: sharingWith(shareSQL(activeShare), scopeSQL(share1, memberB, catB),
			`DELETE FROM share_scope_categories WHERE share_id = '`+share1+`'`),
			stmt: scopeSQL(share1, memberB, catBHome)},
	})

	t.Run("ERD-4.3 관계 삭제 시 범위 행이 함께 삭제", func(t *testing.T) {
		ctx := context.Background()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, s := range sharingWith(
			shareSQL(activeShare),
			shareSQL(activeShare.with("id", lit(share2), "requester_id", lit(memberC))),
			scopeSQL(share1, memberB, catB),
			scopeSQL(share1, memberB, catBHome),
			scopeSQL(share2, memberB, catB),
		) {
			if _, err := tx.Exec(ctx, s); err != nil {
				t.Fatalf("준비 실패: %v\n%s", err, s)
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM shares WHERE id = $1`, share1); err != nil {
			t.Fatalf("관계 삭제 실패: %v", err)
		}
		var n1, n2 int
		if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE share_id = $1)::int, count(*) FILTER (WHERE share_id = $2)::int
			FROM share_scope_categories`, share1, share2).Scan(&n1, &n2); err != nil {
			t.Fatal(err)
		}
		if n1 != 0 || n2 != 1 {
			t.Errorf("관계 삭제 뒤 범위 행 %s %d개·%s %d개, 기대 0개·1개", share1, n1, share2, n2)
		}
	})
}
