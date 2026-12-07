package tableowner_test

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"tcalendar/scripts/internal/tableowner"
)

// owners는 데이터 모델 2.1절의 컨텍스트별 소유 테이블이다(DEP-04, Q-249).
var owners = map[string][]string{
	"member.sql": {
		"members", "member_links", "mail_send_records", "login_failures",
		"auth_sessions", "refresh_tokens", "password_recheck_failures",
	},
	"schedule.sql": {"categories", "schedules", "schedule_completions"},
	"sharing.sql":  {"share_requests", "shares", "share_scope_categories"},
}

func TestReferencedTables_DEP04_Parsing(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want []string
	}{
		{"기본 SELECT", "SELECT * FROM members WHERE id = $1", []string{"members"}},
		{"JOIN", "SELECT 1 FROM schedules s JOIN categories c ON c.id = s.category_id LEFT JOIN members m ON m.id = c.owner_id",
			[]string{"schedules", "categories", "members"}},
		{"INSERT INTO", "INSERT INTO categories (id, name) VALUES ($1, $2)", []string{"categories"}},
		{"UPDATE", "UPDATE schedules SET title = $2 WHERE id = $1", []string{"schedules"}},
		{"DELETE FROM", "DELETE FROM shares WHERE id = $1", []string{"shares"}},
		{"서브쿼리와 EXISTS", "SELECT 1 FROM schedules s WHERE EXISTS (SELECT 1 FROM schedule_completions c WHERE c.schedule_id = s.id) AND s.id IN (SELECT id FROM categories)",
			[]string{"schedules", "schedule_completions", "categories"}},
		{"CTE 이름 제외", "WITH recent AS (SELECT * FROM schedules) SELECT * FROM recent JOIN categories ON true",
			[]string{"schedules", "categories"}},
		{"FOR UPDATE OF 제외", "SELECT * FROM schedules s FOR UPDATE OF s", []string{"schedules"}},
		{"FOR NO KEY UPDATE 제외", "SELECT * FROM schedules FOR NO KEY UPDATE", []string{"schedules"}},
		{"FOR SHARE 제외", "SELECT * FROM categories FOR SHARE", []string{"categories"}},
		{"ON CONFLICT DO UPDATE 제외", "INSERT INTO schedule_completions (a) VALUES ($1) ON CONFLICT (a) DO UPDATE SET a = EXCLUDED.a",
			[]string{"schedule_completions"}},
		{"IS DISTINCT FROM 제외", "SELECT * FROM schedules WHERE a IS DISTINCT FROM $1", []string{"schedules"}},
		{"IS NOT DISTINCT FROM 제외", "SELECT * FROM schedules WHERE a IS NOT DISTINCT FROM $1", []string{"schedules"}},
		{"extract FROM 제외", "SELECT extract(dow FROM start_at) FROM schedules", []string{"schedules"}},
		{"substring FROM 제외", "SELECT substring(title FROM 1 FOR 3) FROM categories", []string{"categories"}},
		{"줄 주석 제외", "-- FROM members\nSELECT 1 FROM categories", []string{"categories"}},
		{"블록 주석 제외", "/* FROM members\n JOIN shares */ SELECT 1 FROM categories", []string{"categories"}},
		{"문자열 리터럴 제외", "SELECT 'FROM categories' AS x FROM schedules", []string{"schedules"}},
		{"문자열 안 작은따옴표 이스케이프", "SELECT 'it''s FROM members' FROM schedules", []string{"schedules"}},
		{"대소문자", "select * From MEMBERS m Join Member_Links l on true", []string{"members", "member_links"}},
		{"스키마 접두사", "SELECT * FROM public.members", []string{"members"}},
		{"중복 제거와 등장 순서", "SELECT * FROM shares a JOIN categories c ON true JOIN shares b ON true", []string{"shares", "categories"}},
		{"쉼표로 이은 FROM 목록과 별칭", "SELECT 1 FROM schedules AS s, categories c, shares WHERE true", []string{"schedules", "categories", "shares"}},
		{"쉼표 목록 뒤 절 키워드", "SELECT 1 FROM schedules WHERE a = 1", []string{"schedules"}},
		{"FROM 함수 호출은 테이블 아님", "SELECT * FROM unnest($1::uuid[]) AS u JOIN shares ON true", []string{"shares"}},
		{"INSERT INTO 컬럼 목록", "INSERT INTO shares(id, status) VALUES ($1, $2)", []string{"shares"}},
		{"UPDATE ONLY와 DELETE FROM ONLY", "UPDATE ONLY schedules SET a = 1; DELETE FROM ONLY shares", []string{"schedules", "shares"}},
		{"LATERAL 하위 쿼리", "SELECT 1 FROM members m, LATERAL (SELECT 1 FROM shares) x", []string{"members", "shares"}},
		{"USING 절", "DELETE FROM shares s USING categories c WHERE c.id = s.id", []string{"shares", "categories"}},
		{"하위 쿼리 FROM", "SELECT * FROM (SELECT 1 FROM members) x", []string{"members"}},
		{"따옴표 식별자", `SELECT 1 FROM "Members" m`, []string{"members"}},
		{"CTE 열 이름 목록", "WITH r(a, b) AS (SELECT 1, 2) SELECT * FROM r JOIN shares ON true", []string{"shares"}},
		{"CTE MATERIALIZED", "WITH r AS MATERIALIZED (SELECT 1) , q AS NOT MATERIALIZED (SELECT 2) SELECT * FROM r, q JOIN shares ON true", []string{"shares"}},
		{"ON UPDATE 제외", "SELECT 1 FROM shares /* x */ WHERE true; -- ON UPDATE CASCADE\nSELECT 1 ON UPDATE x", []string{"shares"}},
		{"닫는 괄호가 더 많은 입력", "SELECT 1) FROM shares", []string{"shares"}},
		{"끝난 FROM", "SELECT 1 FROM", nil},
		{"FROM 뒤 하위 쿼리만", "SELECT 1 FROM (", nil},
		{"FROM 뒤 숫자", "SELECT 1 FROM 5", nil},
		{"닫히지 않은 블록 주석", "SELECT 1 FROM shares /* FROM members", []string{"shares"}},
		{"닫히지 않은 문자열", "SELECT 1 FROM shares WHERE a = 'FROM members", []string{"shares"}},
		{"달러 따옴표 문자열 제외", "SELECT $$FROM members$$, $tag$ JOIN x $tag$ FROM shares", []string{"shares"}},
		{"닫히지 않은 달러 따옴표", "SELECT 1 FROM shares WHERE $$ FROM members", []string{"shares"}},
		{"기호 토큰", "SELECT a::int, $1 FROM shares WHERE a <> 1", []string{"shares"}},
		{"trim FROM 제외", "SELECT trim(both 'x' FROM title) FROM categories", []string{"categories"}},
		{"테이블 없음", "SELECT 1", nil},
		{"빈 입력", "", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tableowner.ReferencedTables(tc.sql)
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ReferencedTables(%q) = %v, want %v", tc.sql, got, tc.want)
			}
		})
	}
}

func TestViolation_DEP04_String(t *testing.T) {
	with := tableowner.Violation{File: "a.sql", Query: "Q", Table: "members", Reason: "not owned"}.String()
	if with != "a.sql:Q: members (not owned)" {
		t.Errorf("got %q", with)
	}
	without := tableowner.Violation{File: "a.sql", Query: "Q", Reason: "unknown query file"}.String()
	if without != "a.sql:Q: unknown query file" {
		t.Errorf("got %q", without)
	}
}

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const (
	okMember   = "-- name: GetMember :one\nSELECT * FROM members WHERE id = $1;\n\n-- name: CreateLink :exec\nINSERT INTO member_links (id) VALUES ($1);\n"
	okSharing  = "-- name: ListShares :many\nSELECT * FROM shares;\n"
	badSched   = "-- name: GetSchedule :one\nSELECT * FROM schedules WHERE id = $1;\n\n-- name: ListWithOwner :many\nSELECT s.id FROM schedules s JOIN members m ON m.id = s.owner_id;\n"
	okSchedule = "-- name: GetSchedule :one\nSELECT * FROM schedules WHERE id = $1;\n"
)

func TestCheck_DEP04_Table(t *testing.T) {
	t.Run("정상 파일은 위반 0건", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{"member.sql": okMember, "sharing.sql": okSharing, "schedule.sql": okSchedule})
		vs, err := tableowner.Check(dir, owners)
		if err != nil || len(vs) != 0 {
			t.Fatalf("got %v, %v; want none", vs, err)
		}
	})

	t.Run("남의 테이블 참조는 위반", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{"member.sql": okMember, "schedule.sql": badSched, "sharing.sql": okSharing})
		vs, err := tableowner.Check(dir, owners)
		if err != nil {
			t.Fatal(err)
		}
		if len(vs) != 1 {
			t.Fatalf("violations = %+v, want 1", vs)
		}
		v := vs[0]
		if v.Table != "members" || v.Reason != "not owned" || v.Query != "ListWithOwner" || filepath.Base(v.File) != "schedule.sql" {
			t.Errorf("violation = %+v", v)
		}
	})

	t.Run("결과 순서는 파일 이름, 쿼리 순", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{
			"sharing.sql": "-- name: B :one\nSELECT 1 FROM members;\n-- name: A :one\nSELECT 1 FROM categories;\n",
			"member.sql":  "-- name: C :one\nSELECT 1 FROM shares;\n",
		})
		vs, err := tableowner.Check(dir, owners)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range vs {
			got = append(got, filepath.Base(v.File)+"/"+v.Query+"/"+v.Table)
		}
		want := []string{"member.sql/C/shares", "sharing.sql/B/members", "sharing.sql/A/categories"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("주석과 문자열 안 이름은 위반 아님", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{
			"member.sql": "-- name: Q :one\n-- FROM schedules\nSELECT 'FROM shares' FROM members;\n",
		})
		vs, err := tableowner.Check(dir, owners)
		if err != nil || len(vs) != 0 {
			t.Fatalf("got %v, %v", vs, err)
		}
	})

	t.Run("owners에 없는 파일", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{"unknown.sql": "-- name: Q :one\nSELECT 1 FROM members;\n"})
		vs, err := tableowner.Check(dir, owners)
		if err != nil {
			t.Fatal(err)
		}
		if len(vs) == 0 || vs[0].Reason != "unknown query file" || filepath.Base(vs[0].File) != "unknown.sql" {
			t.Errorf("violations = %+v", vs)
		}
	})

	t.Run("쿼리 이름 없는 파일은 패닉 없이 처리", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{"member.sql": "SELECT * FROM members;\n"})
		if _, err := tableowner.Check(dir, owners); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("쿼리 이름 없는 파일의 남의 테이블도 놓치지 않음", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{"member.sql": "SELECT * FROM schedules;\n"})
		vs, err := tableowner.Check(dir, owners)
		if err == nil && len(vs) == 0 {
			t.Error("쿼리 이름 없는 SQL의 위반이 보고되지 않았다")
		}
	})

	t.Run("sql이 아닌 파일과 하위 디렉터리 무시", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{"README.md": "FROM members", "member.sql": okMember})
		if err := os.Mkdir(filepath.Join(dir, "sub.sql"), 0o700); err != nil {
			t.Fatal(err)
		}
		vs, err := tableowner.Check(dir, owners)
		if err != nil || len(vs) != 0 {
			t.Fatalf("got %v, %v", vs, err)
		}
	})

	t.Run("빈 디렉터리", func(t *testing.T) {
		vs, err := tableowner.Check(t.TempDir(), owners)
		if err != nil || len(vs) != 0 {
			t.Fatalf("got %v, %v", vs, err)
		}
	})

	t.Run("없는 디렉터리는 오류", func(t *testing.T) {
		if _, err := tableowner.Check(filepath.Join(t.TempDir(), "nope"), owners); err == nil {
			t.Fatal("error expected")
		}
	})
}

func TestCheck_Q254_ConsistencySelectOnly(t *testing.T) {
	t.Run("여러 컨텍스트 SELECT는 통과", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{"consistency.sql": "-- name: C2 :many\nSELECT m.id FROM members m LEFT JOIN categories c ON c.owner_id = m.id;\n-- name: C3 :many\nSELECT 1 FROM schedules s JOIN members m ON true;\n"})
		vs, err := tableowner.Check(dir, owners)
		if err != nil || len(vs) != 0 {
			t.Fatalf("got %v, %v", vs, err)
		}
	})

	t.Run("쓰기와 잠금은 위반", func(t *testing.T) {
		cases := map[string]string{
			"UPDATE":       "UPDATE members SET status = 'X'",
			"INSERT":       "INSERT INTO members (id) VALUES ($1)",
			"DELETE":       "DELETE FROM members",
			"MERGE":        "MERGE INTO members m USING categories c ON true WHEN MATCHED THEN DELETE",
			"FOR UPDATE":   "SELECT * FROM members FOR UPDATE",
			"FOR SHARE":    "SELECT * FROM members FOR SHARE",
			"CTE 안 UPDATE": "WITH u AS (UPDATE members SET status = 'X' RETURNING id) SELECT id FROM u",
		}
		for name, body := range cases {
			t.Run(name, func(t *testing.T) {
				dir := writeFiles(t, map[string]string{"consistency.sql": "-- name: Bad :many\n" + body + ";\n"})
				vs, err := tableowner.Check(dir, owners)
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, v := range vs {
					if v.Reason == "consistency must be SELECT only" && v.Query == "Bad" {
						found = true
					}
				}
				if !found {
					t.Errorf("violations = %+v", vs)
				}
			})
		}
	})

	t.Run("주석·문자열 안 UPDATE는 위반 아님", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{"consistency.sql": "-- name: Ok :one\n-- UPDATE members\nSELECT 'DELETE FROM x' FROM members;\n"})
		vs, err := tableowner.Check(dir, owners)
		if err != nil || len(vs) != 0 {
			t.Fatalf("got %v, %v", vs, err)
		}
	})
}

// 실제 저장소의 쿼리 파일은 위반이 없어야 한다(DEP-04, BE-02 완료 조건).
func TestCheck_DEP04_RealRepository(t *testing.T) {
	_, self, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	// scripts/internal/tableowner/ -> 저장소 루트
	root := filepath.Join(filepath.Dir(self), "..", "..", "..")
	dir := filepath.Join(root, "backend", "db", "queries")
	vs, err := tableowner.Check(dir, owners)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Errorf("violation: %+v", v)
	}
}
