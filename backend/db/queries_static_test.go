// sqlc 쿼리 파일 정적 점검(DB-05 완료 조건, DEP-04, Q-185, CODE-03, ADR-09).
// DB 없이 db/queries/*.sql과 sqlc.yaml, 생성 코드 위치를 읽어 검사한다.
// DB-06(schedule.sql), DB-09(sharing.sql)은 queryFiles에 행을 덧붙이면 같은 시험을 쓴다.
// DB-06 완료 조건(BR-10, Q-186)과 생성 모델의 컨텍스트 경계(DEP-04)는 아래 Schedule·Sqlc 시험이 본다.
package db_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// contextTables는 데이터 모델 2.1절(애그리거트 → 테이블 매핑)의 컨텍스트별 소유 테이블이다.
// 작업 큐(River) 테이블은 라이브러리 소유라 쿼리 파일에서 참조하지 않는다(3.13절).
var contextTables = map[string][]string{
	"member": {
		"members", "member_links", "mail_send_records", "login_failures",
		"auth_sessions", "refresh_tokens", "password_recheck_failures",
	},
	"schedule": {"categories", "schedules", "schedule_completions"},
	"sharing":  {"share_requests", "shares", "share_scope_categories"},
}

// queryFileSpec은 쿼리 파일 하나와 그 sqlc 출력 위치다(DEP-04, ADR-09, 프로젝트 구조 7.2절).
type queryFileSpec struct {
	Context string // contextTables 키
	File    string // 이 패키지(backend/db) 기준 경로
	OutDir  string // backend 기준 sqlc 출력 디렉터리
	// GeneratedFiles는 OutDir에 있어야 하는 sqlc 생성 파일이다.
	GeneratedFiles []string
	// PendingTables는 아직 쿼리가 없어도 되는 소유 테이블이다(뒤 Task에서 쿼리를 추가). 그 Task가
	// 쿼리를 더하면 이 목록에서 지운다(지우지 않으면 시험이 알린다).
	PendingTables []string
}

// queryFiles는 점검 대상이다. DB-06은 schedule, DB-09는 sharing 행을 추가한다.
var queryFiles = []queryFileSpec{
	{
		Context:        "member",
		File:           "queries/member.sql",
		OutDir:         "internal/member/adapter/postgres/sqlc",
		GeneratedFiles: []string{"db.go", "models.go", "member.sql.go"},
	},
	{
		Context:        "schedule",
		File:           "queries/schedule.sql",
		OutDir:         "internal/schedule/adapter/postgres/sqlc",
		GeneratedFiles: []string{"db.go", "models.go", "schedule.sql.go"},
		// 완료 기록 쿼리는 DB-07(회차 완료 삽입·삭제·목록)이 더해 더 이상 대기 테이블이 없다.
	},
	{
		// DB-09 공유 쿼리(데이터 모델 6.2절·8.4절·9.2절). 소유 테이블 3개를 모두 다룬다.
		Context:        "sharing",
		File:           "queries/sharing.sql",
		OutDir:         "internal/sharing/adapter/postgres/sqlc",
		GeneratedFiles: []string{"db.go", "models.go", "sharing.sql.go"},
	},
}

// allowedQueryVerbs는 sqlc 쿼리 이름의 첫 단어로 허용하는 동사다(CODE-03).
// 명사(Member, Link 등)로 시작하는 이름은 거부한다. 새 동사가 필요하면 여기에 더한다.
var allowedQueryVerbs = []string{
	"Activate", "Cancel", "Clear", "Complete", "Count", "Create", "Delete", "Erase",
	"Exists", "Expire", "Find", "Get", "Increment", "Insert", "List", "Lock", "Mark",
	"Move", "Purge", "Record", "Rename", "Replace", "Reset", "Revoke", "Rotate", "Set",
	"Supersede", "Touch", "Update", "Upsert", "Use", "Withdraw",
}

// sqlcQueryKinds는 sqlc(pgx/v5)가 받는 쿼리 종류다.
var sqlcQueryKinds = []string{
	"one", "many", "exec", "execrows", "execresult", "execlastid",
	"copyfrom", "batchexec", "batchmany", "batchone",
}

// ---------------------------------------------------------------------
// 시험
// ---------------------------------------------------------------------

// TestMemberQueries_DEP04_OnlyOwnTables는 쿼리 파일이 자기 컨텍스트 소유 테이블만 참조하는지 본다
// (DEP-04, 데이터 모델 2.1절). 이름은 DB-05 완료 조건에 맞췄고 모든 queryFiles 행을 검사한다.
func TestMemberQueries_DEP04_OnlyOwnTables(t *testing.T) {
	for _, spec := range queryFiles {
		t.Run(spec.File, func(t *testing.T) {
			sql := stripSQLComments(readQueryFile(t, spec.File))
			own := contextTables[spec.Context]
			if len(own) == 0 {
				t.Fatalf("컨텍스트 %q의 소유 테이블이 contextTables에 없다", spec.Context)
			}

			t.Run("DEP-04 FROM/JOIN/INTO/UPDATE/DELETE FROM 대상이 소유 테이블", func(t *testing.T) {
				refs := referencedTables(sql)
				if len(refs) == 0 {
					t.Fatal("참조 테이블을 하나도 찾지 못했다(파서 또는 파일 확인)")
				}
				var bad []string
				for _, r := range refs {
					if !slices.Contains(own, r) {
						bad = append(bad, r)
					}
				}
				if len(bad) > 0 {
					t.Errorf("소유하지 않은 테이블 참조: %v (허용: %v)", uniqSorted(bad), own)
				}
				// 소유 테이블마다 쿼리가 하나 이상 있다(DB-05 수행 작업 목록이 7개 테이블을 모두 다룬다).
				for _, o := range own {
					pending := slices.Contains(spec.PendingTables, o)
					switch has := slices.Contains(refs, o); {
					case !has && !pending:
						t.Errorf("소유 테이블 %s를 참조하는 쿼리가 없다", o)
					case has && pending:
						t.Errorf("소유 테이블 %s를 참조하는 쿼리가 생겼다. queryFiles의 PendingTables에서 지울 것", o)
					}
				}
			})

			t.Run("DEP-04 다른 컨텍스트 테이블 이름이 없음", func(t *testing.T) {
				body := stripSQLStrings(sql)
				for ctx, tables := range contextTables {
					if ctx == spec.Context {
						continue
					}
					for _, name := range tables {
						if regexp.MustCompile(`(?i)\b` + name + `\b`).MatchString(body) {
							t.Errorf("다른 컨텍스트(%s) 테이블 %s가 등장한다", ctx, name)
						}
					}
				}
			})
		})
	}
}

// TestMemberQueries_Q185_NoNowFunction은 업무 시각이 DB 시계가 아니라 $now 매개변수로만
// 들어오는지 본다(Q-185, DB-05 완료 조건). 주석은 빼고 대소문자를 무시한다.
func TestMemberQueries_Q185_NoNowFunction(t *testing.T) {
	forbidden := []struct{ label, pattern string }{
		{"now()", `\bnow\s*\(`},
		{"current_timestamp", `\bcurrent_timestamp\b`},
		{"current_date", `\bcurrent_date\b`},
		{"current_time", `\bcurrent_time\b`},
		{"localtimestamp", `\blocaltimestamp\b`},
		{"localtime", `\blocaltime\b`},
		{"clock_timestamp()", `\bclock_timestamp\b`},
		{"transaction_timestamp()", `\btransaction_timestamp\b`},
		{"statement_timestamp()", `\bstatement_timestamp\b`},
	}
	for _, spec := range queryFiles {
		t.Run(spec.File, func(t *testing.T) {
			queries := splitQueries(readQueryFile(t, spec.File))
			for _, f := range forbidden {
				re := regexp.MustCompile(`(?i)` + f.pattern)
				for _, q := range queries {
					if re.MatchString(stripSQLStrings(q.Body)) {
						t.Errorf("Q-185 쿼리 %s가 %s를 쓴다. 애플리케이션 시계 값($now)을 매개변수로 넘겨야 한다", q.Name, f.label)
					}
				}
			}
		})
	}
}

// TestMemberQueries_CODE03_QueryNamesPascalCaseVerb는 `-- name: X :kind` 헤더의 X가
// PascalCase이고 허용 동사로 시작하는지 본다(CODE-03 이름 규칙 표, 예 LockShareRequestForUpdate).
func TestMemberQueries_CODE03_QueryNamesPascalCaseVerb(t *testing.T) {
	pascal := regexp.MustCompile(`^[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]*)*$`)
	firstWord := regexp.MustCompile(`^[A-Z][a-z0-9]*`)
	for _, spec := range queryFiles {
		t.Run(spec.File, func(t *testing.T) {
			headers := queryHeaders(readQueryFile(t, spec.File))
			if len(headers) == 0 {
				t.Fatal("`-- name: X :kind` 헤더가 하나도 없다")
			}
			seen := map[string]bool{}
			for _, h := range headers {
				if seen[h.Name] {
					t.Errorf("쿼리 이름 %s가 중복된다", h.Name)
				}
				seen[h.Name] = true
				if !pascal.MatchString(h.Name) {
					t.Errorf("CODE-03 쿼리 이름 %s가 PascalCase가 아니다", h.Name)
					continue
				}
				if verb := firstWord.FindString(h.Name); !slices.Contains(allowedQueryVerbs, verb) {
					t.Errorf("CODE-03 쿼리 이름 %s가 동사로 시작하지 않는다(첫 단어 %q, 허용 %v)", h.Name, verb, allowedQueryVerbs)
				}
				if !slices.Contains(sqlcQueryKinds, h.Kind) {
					t.Errorf("쿼리 %s의 종류 :%s를 sqlc가 모른다", h.Name, h.Kind)
				}
			}
		})
	}
}

// TestSqlcGenerated_DEP04_OutputLocation은 sqlc 설정의 출력 위치와 실제 생성 파일 위치가
// 컨텍스트별 adapter/postgres/sqlc인지 본다(DEP-04, ADR-09, DB-05 완료 조건).
func TestSqlcGenerated_DEP04_OutputLocation(t *testing.T) {
	root := ".." // backend/
	cfg, err := os.ReadFile(filepath.Join(root, "sqlc.yaml"))
	if err != nil {
		t.Fatalf("backend/sqlc.yaml 읽기 실패: %v", err)
	}
	blocks := sqlcBlocks(string(cfg))

	t.Run("ADR-09 sqlc.yaml 블록의 out이 컨텍스트 sqlc 디렉터리", func(t *testing.T) {
		for _, spec := range queryFiles {
			want := filepath.ToSlash(filepath.Join("db", spec.File))
			out, ok := blocks[want]
			if !ok {
				t.Errorf("sqlc.yaml에 queries %s 블록이 없다(블록: %v)", want, blocks)
				continue
			}
			if out != spec.OutDir {
				t.Errorf("queries %s의 out = %q, 기대 %q", want, out, spec.OutDir)
			}
		}
		allowedOut := make([]string, 0, len(queryFiles))
		for _, spec := range queryFiles {
			allowedOut = append(allowedOut, spec.OutDir)
		}
		for q, out := range blocks {
			if !slices.Contains(allowedOut, out) {
				t.Errorf("queries %s의 out %q는 queryFiles에 없는 위치다(표에 행을 추가할 것)", q, out)
			}
		}
	})

	t.Run("DEP-04 생성 파일이 out 디렉터리에만 있음", func(t *testing.T) {
		for _, spec := range queryFiles {
			for _, f := range spec.GeneratedFiles {
				p := filepath.Join(root, filepath.FromSlash(spec.OutDir), f)
				if _, err := os.Stat(p); err != nil {
					t.Errorf("생성 파일 %s/%s가 없다: %v", spec.OutDir, f, err)
				}
			}
		}
		generated := findSqlcGeneratedFiles(t, root)
		if len(generated) == 0 {
			t.Fatal("sqlc 생성 파일을 하나도 찾지 못했다")
		}
		for _, g := range generated {
			dir := filepath.ToSlash(filepath.Dir(g.Path))
			spec, ok := specForOutDir(dir)
			if !ok {
				t.Errorf("sqlc 생성 파일 %s가 컨텍스트 out 디렉터리 밖에 있다", g.Path)
				continue
			}
			// 쿼리 파일별 생성 파일(// source: X.sql)은 그 쿼리 파일의 out에만 있어야 한다.
			if g.Source != "" && g.Source != filepath.Base(spec.File) {
				t.Errorf("%s(source %s)가 %s의 out 디렉터리에 있다", g.Path, g.Source, spec.File)
			}
		}
	})
}

// TestScheduleQueries_BR10_RenameDeleteExcludeDefault는 카테고리 이름 변경·삭제 쿼리의 WHERE에
// is_default = false 조건이 있어 기본 카테고리를 바꾸거나 지우지 못하는지 본다(DB-06 완료 조건, BR-10,
// 데이터 모델 4.5절). 대상은 모양으로 고른다: `UPDATE categories … SET … name =`(이름 변경)와
// id 조건을 가진 `DELETE FROM categories`(단건 삭제). 소유자 전체를 지우는 탈퇴 정리(id 조건 없음)는
// 기본 카테고리도 지워야 하므로 제외한다(BR-07, 데이터 모델 6.4절·9.2절).
func TestScheduleQueries_BR10_RenameDeleteExcludeDefault(t *testing.T) {
	spec := specForContext(t, "schedule")
	var renames, deletes int
	for _, q := range splitQueries(readQueryFile(t, spec.File)) {
		body := stripSQLStrings(q.Body)
		var where string
		switch {
		case reRenameCategory.MatchString(body) || reRenameName.MatchString(q.Name):
			renames++
			where = whereAfter(body, reUpdateCategories)
		case reDeleteCategories.MatchString(body):
			where = whereAfter(body, reDeleteCategories)
			if !reIDCondition.MatchString(where) {
				continue // 탈퇴 정리(소유자 전체 삭제)
			}
			deletes++
		default:
			continue
		}
		if !reIsDefaultFalse.MatchString(where) {
			t.Errorf("BR-10 쿼리 %s의 WHERE에 is_default = false 조건이 없다(WHERE: %q)", q.Name, strings.TrimSpace(where))
		}
	}
	if renames == 0 {
		t.Error("카테고리 이름 변경 쿼리(UPDATE categories SET name)를 찾지 못했다")
	}
	if deletes == 0 {
		t.Error("카테고리 단건 삭제 쿼리(DELETE FROM categories … id 조건)를 찾지 못했다")
	}
}

// TestScheduleQueries_Q186_MultiLockOrderedByID는 FOR UPDATE·FOR SHARE로 여러 행을 잠그는(:many)
// 쿼리가 ORDER BY id 오름차순을 가지는지 본다(Q-186, 데이터 모델 9.1절, DB-06 완료 조건).
// 모든 queryFiles 행을 검사하고, schedule.sql에는 여러 카테고리 잠금 쿼리가 있어야 한다.
func TestScheduleQueries_Q186_MultiLockOrderedByID(t *testing.T) {
	for _, spec := range queryFiles {
		t.Run(spec.File, func(t *testing.T) {
			src := readQueryFile(t, spec.File)
			kinds := map[string]string{}
			for _, h := range queryHeaders(src) {
				kinds[h.Name] = h.Kind
			}
			var categoryMultiLocks int
			for _, q := range splitQueries(src) {
				body := stripSQLStrings(q.Body)
				if !reRowLock.MatchString(body) {
					continue
				}
				if k := kinds[q.Name]; k != "many" && k != "batchmany" {
					continue
				}
				if referencesTable(body, "categories") {
					categoryMultiLocks++
				}
				if !reOrderByIDAsc.MatchString(body) {
					t.Errorf("Q-186 여러 행 잠금 쿼리 %s에 ORDER BY id(오름차순)가 없다", q.Name)
				}
			}
			if spec.Context == "schedule" && categoryMultiLocks == 0 {
				t.Error("여러 카테고리를 잠그는 :many 쿼리(FOR UPDATE/FOR SHARE)를 찾지 못했다(DB-06 수행 작업)")
			}
		})
	}
}

// TestScheduleQueries_BR20_SingleRowQueriesHaveOwnerCondition은 일정 단건 조회·변경 쿼리가 모두 소유자
// 조건을 가져 남의 일정은 0행이 되는지 본다(DB-07 완료 조건, BR-20, NFR-26, Q-94, 데이터 모델 4.5절).
//   - schedules가 최상위 대상(SELECT … FROM, UPDATE, DELETE FROM)인 :one·:exec·:execrows 쿼리 중
//     최상위 WHERE에 id 조건이 있는 것(단건)은 같은 WHERE에 owner_id 조건도 있어야 한다.
//   - schedule_completions를 참조하는 쿼리는 owner_id가 없으므로 schedules 조인·EXISTS·INSERT … SELECT로
//     schedules를 함께 참조하고 owner_id 조건을 가져야 한다.
func TestScheduleQueries_BR20_SingleRowQueriesHaveOwnerCondition(t *testing.T) {
	spec := specForContext(t, "schedule")
	src := readQueryFile(t, spec.File)
	kinds := map[string]string{}
	for _, h := range queryHeaders(src) {
		kinds[h.Name] = h.Kind
	}
	var singles, completions int
	for _, q := range splitQueries(src) {
		body := stripSQLStrings(q.Body)
		top := collapseParens(body)

		if referencesTable(body, "schedule_completions") {
			completions++
			readMany := kinds[q.Name] == "many" || kinds[q.Name] == "batchmany"
			switch {
			case !referencesTable(body, "schedules"):
				t.Errorf("BR-20 완료 기록 쿼리 %s가 schedules를 조인·EXISTS로 참조하지 않아 소유자를 확인하지 못한다", q.Name)
			case reOwnerCondition.MatchString(body):
			case readMany && reCategoryScope.MatchString(body):
				// 공유받은 일정까지 읽는 :many 조회(캘린더 완료 기록)는 소유자 하나로 거를 수 없어
				// 백엔드가 넘긴 권한 범위 category_id = ANY(...)로 확인한다(데이터 모델 8.3절, DEP-04).
			case readMany:
				t.Errorf("BR-20 완료 기록 읽기 쿼리 %s에 schedules.owner_id 조건도 category_id = ANY(...) 범위 조건도 없다", q.Name)
			default:
				t.Errorf("BR-20 완료 기록 변경·단건 쿼리 %s에 schedules.owner_id 조건이 없다", q.Name)
			}
		}

		switch kinds[q.Name] {
		case "one", "exec", "execrows":
		default:
			continue
		}
		if topLevelTarget(top) != "schedules" {
			continue
		}
		where := topLevelWhere(top)
		if !reIDCondition.MatchString(where) {
			continue // 소유자 전체 대상(탈퇴 정리, 카테고리 이동 등)
		}
		singles++
		// 잠금 없는 단건 읽기는 보는 회원의 ACTIVE 공유 범위 category_id = ANY(...)로 확인해도 된다
		// (공유받은 일정 상세 EP-43, 데이터 모델 4장 "소유자 ID 또는 보는 회원의 ACTIVE 범위", BR-40, BR-41).
		// 변경·잠금 쿼리는 언제나 owner_id 조건이다(BR-20).
		if kinds[q.Name] == "one" && reSelectStmt.MatchString(top) && !reRowLock.MatchString(top) && reCategoryScope.MatchString(where) {
			continue
		}
		if !reOwnerCondition.MatchString(where) {
			t.Errorf("BR-20 일정 단건 쿼리 %s의 WHERE에 owner_id 조건이 없다(WHERE: %q)", q.Name, strings.TrimSpace(where))
		}
	}
	if singles < 3 {
		t.Errorf("일정 단건 조회·갱신·삭제 쿼리(id 조건)를 %d개만 찾았다(DB-07 수행 작업: 단건 조회·FOR UPDATE·갱신·삭제·완료·드래그)", singles)
	}
	if completions == 0 {
		t.Error("schedule_completions를 참조하는 쿼리를 찾지 못했다(DB-07 수행 작업: 회차 완료 삽입·삭제·목록)")
	}
}

// TestScheduleQueries_Q189_TimeZoneRecalcKeepsInputAndPeriod는 시간대 변경용 갱신 쿼리가 입력 기준 일시·
// 입력 시간대·첫 회차 기간을 바꾸지 않는지 본다(DB-07 완료 조건, Q-189, BR-06, 데이터 모델 5.3절·5.6절).
// 대상은 모양으로 고른다: `UPDATE schedules … SET`에 base_time_zone이 있고 title이 없는 쿼리
// (제목까지 쓰는 것은 기간·반복 규칙 저장인 전체 갱신이라 입력값을 덮어쓴다, 5.3절).
func TestScheduleQueries_Q189_TimeZoneRecalcKeepsInputAndPeriod(t *testing.T) {
	spec := specForContext(t, "schedule")
	forbidden := []string{"input_local_start", "input_local_end", "input_time_zone", "start_at", "end_at"}
	var found int
	for _, q := range splitQueries(readQueryFile(t, spec.File)) {
		top := collapseParens(stripSQLStrings(q.Body))
		if topLevelTarget(top) != "schedules" || !reUpdateSchedules.MatchString(top) {
			continue
		}
		cols := setColumns(top)
		if !slices.Contains(cols, "base_time_zone") || slices.Contains(cols, "title") {
			continue
		}
		found++
		for _, f := range forbidden {
			if slices.Contains(cols, f) {
				t.Errorf("Q-189 시간대 변경 쿼리 %s가 %s를 SET한다(SET 컬럼: %v)", q.Name, f, cols)
			}
		}
	}
	if found == 0 {
		t.Error("시간대 변경용 갱신 쿼리(UPDATE schedules SET base_time_zone, title 없음)를 찾지 못했다(DB-07 수행 작업)")
	}
}

// TestScheduleOwnerStaticHelpers는 BR-20·Q-189 점검이 쓰는 도우미가 오탐·누락 없이 동작하는지 본다.
func TestScheduleOwnerStaticHelpers(t *testing.T) {
	upd := "UPDATE schedules SET category_id = (SELECT d.id FROM categories d WHERE d.id = $1), updated_at = @now WHERE owner_id = @owner_id AND category_id = $2"
	top := collapseParens(upd)
	if strings.Contains(top, "categories") || topLevelTarget(top) != "schedules" {
		t.Errorf("collapseParens/topLevelTarget = %q, %q", top, topLevelTarget(top))
	}
	if w := topLevelWhere(top); reIDCondition.MatchString(w) || !reOwnerCondition.MatchString(w) {
		t.Errorf("topLevelWhere(카테고리 이동) = %q", w)
	}
	if got := setColumns(top); !slices.Equal(got, []string{"category_id", "updated_at"}) {
		t.Errorf("setColumns = %v", got)
	}
	sel := "SELECT s.* FROM schedules s WHERE s.id = sqlc.arg(id) AND s.owner_id = sqlc.arg(owner_id) FOR UPDATE"
	if w := topLevelWhere(collapseParens(sel)); !reIDCondition.MatchString(w) || !reOwnerCondition.MatchString(w) || strings.Contains(w, "FOR") {
		t.Errorf("topLevelWhere(sel) = %q", w)
	}
	ins := "INSERT INTO schedule_completions (schedule_id, occurrence_date) SELECT s.id, $2 FROM schedules s WHERE s.id = $1 ON CONFLICT DO NOTHING"
	if got := topLevelTarget(collapseParens(ins)); got != "schedule_completions" {
		t.Errorf("topLevelTarget(ins) = %q", got)
	}
	del := "DELETE FROM schedule_completions c WHERE c.schedule_id = $1 AND EXISTS (SELECT 1 FROM schedules s WHERE s.id = c.schedule_id AND s.owner_id = $2)"
	if got := topLevelTarget(collapseParens(del)); got != "schedule_completions" {
		t.Errorf("topLevelTarget(del) = %q", got)
	}
	for _, ok := range []string{"s.category_id = ANY(sqlc.arg(category_ids)::uuid[])", "category_id = any ($1)"} {
		if !reCategoryScope.MatchString(ok) {
			t.Errorf("reCategoryScope가 %q를 못 찾았다", ok)
		}
	}
	for _, bad := range []string{"category_id = $1", "x.parent_category_id = ANY($1)", "cat.id = ANY($1)"} {
		if reCategoryScope.MatchString(bad) {
			t.Errorf("reCategoryScope가 %q를 잡았다", bad)
		}
	}
	for _, bad := range []string{"category_owner_id = $1", "x.owner_idx = 1", "owner_id IS NULL"} {
		if reOwnerCondition.MatchString(bad) {
			t.Errorf("reOwnerCondition이 %q를 잡았다", bad)
		}
	}
	tz := "UPDATE schedules SET base_time_zone = @tz, series_last_end_at = CASE WHEN a = b THEN c END, updated_at = @now WHERE id = @id AND owner_id = @owner_id RETURNING id"
	if got := setColumns(collapseParens(tz)); !slices.Equal(got, []string{"base_time_zone", "series_last_end_at", "updated_at"}) {
		t.Errorf("setColumns(tz) = %v", got)
	}
}

// contextModels는 contextTables의 테이블에 대해 sqlc가 만드는 모델 타입 이름이다(테이블명 단수 PascalCase).
var contextModels = map[string][]string{
	"member": {
		"Member", "MemberLink", "MailSendRecord", "LoginFailure",
		"AuthSession", "RefreshToken", "PasswordRecheckFailure",
	},
	"schedule": {"Category", "Schedule", "ScheduleCompletion"},
	"sharing":  {"ShareRequest", "Share", "ShareScopeCategory"},
}

// TestSqlcGenerated_DEP04_ModelsOnlyOwnContext는 컨텍스트별 생성 models.go에 다른 컨텍스트 테이블의
// 모델 타입(Member, Category, Share 등)이 없는지 본다(DEP-04, sqlc.yaml의 블록별 schema 한정).
func TestSqlcGenerated_DEP04_ModelsOnlyOwnContext(t *testing.T) {
	reType := regexp.MustCompile(`(?m)^type\s+(\w+)\s+struct\b`)
	for _, spec := range queryFiles {
		t.Run(spec.Context, func(t *testing.T) {
			if len(contextModels[spec.Context]) != len(contextTables[spec.Context]) {
				t.Fatalf("contextModels[%s]와 contextTables[%s]의 개수가 다르다", spec.Context, spec.Context)
			}
			p := filepath.Join("..", filepath.FromSlash(spec.OutDir), "models.go")
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatalf("%s 읽기 실패: %v", p, err)
			}
			var types []string
			for _, m := range reType.FindAllStringSubmatch(string(b), -1) {
				types = append(types, m[1])
			}
			for ctx, models := range contextModels {
				if ctx == spec.Context {
					continue
				}
				for _, m := range models {
					if slices.Contains(types, m) {
						t.Errorf("DEP-04 %s/models.go에 다른 컨텍스트(%s) 모델 %s가 있다", spec.OutDir, ctx, m)
					}
				}
			}
			own := 0
			for _, m := range contextModels[spec.Context] {
				if slices.Contains(types, m) {
					own++
				}
			}
			if own == 0 {
				t.Errorf("%s/models.go에 자기 컨텍스트 모델이 하나도 없다(타입: %v)", spec.OutDir, types)
			}
		})
	}
}

// TestQueryStaticHelpers는 위 점검이 쓰는 SQL 분해 도우미가 오탐·누락 없이 동작하는지 본다.
func TestQueryStaticHelpers(t *testing.T) {
	src := `-- name: LockMemberForUpdate :one
-- FROM categories 주석은 무시한다
SELECT * FROM members WHERE id = $1 FOR UPDATE;

/* JOIN shares */
-- name: UpsertLoginFailure :exec
INSERT INTO login_failures (login_id, failure_count, last_failed_at)
VALUES ($1, 1, @now::timestamptz)
ON CONFLICT (login_id) DO UPDATE SET failure_count = login_failures.failure_count + 1;

-- name: DeleteExpiredThings :execrows
WITH gone AS (SELECT id FROM refresh_tokens r JOIN auth_sessions s ON s.id = r.session_id)
DELETE FROM member_links l USING gone WHERE l.id IS DISTINCT FROM gone.id AND l.purpose = 'FROM schedules';

-- name: UpdateMember :exec
UPDATE ONLY members SET email = $2 WHERE id = $1 FOR NO KEY UPDATE;
`
	sql := stripSQLComments(src)
	got := uniqSorted(referencedTables(sql))
	want := []string{"auth_sessions", "login_failures", "member_links", "members", "refresh_tokens"}
	if !slices.Equal(got, want) {
		t.Errorf("referencedTables = %v, 기대 %v", got, want)
	}
	if strings.Contains(sql, "categories") || strings.Contains(sql, "shares") {
		t.Error("stripSQLComments가 주석을 지우지 않았다")
	}
	if strings.Contains(stripSQLStrings(sql), "schedules") {
		t.Error("stripSQLStrings가 문자열 리터럴을 지우지 않았다")
	}
	hs := queryHeaders(src)
	if len(hs) != 4 || hs[0].Name != "LockMemberForUpdate" || hs[1].Kind != "exec" || hs[2].Kind != "execrows" {
		t.Errorf("queryHeaders = %+v", hs)
	}
	qs := splitQueries(src)
	if len(qs) != 4 || qs[3].Name != "UpdateMember" || !strings.Contains(qs[3].Body, "UPDATE ONLY members") {
		t.Errorf("splitQueries = %+v", qs)
	}

	yaml := `version: "2"
sql:
  - engine: "postgresql"
    queries: "db/queries/member.sql"
    schema: "db/migrations"
    gen:
      go:
        package: "sqlc"
        out: "internal/member/adapter/postgres/sqlc"
  - schema: db/migrations
    queries: db/queries/schedule.sql
    engine: postgresql
    gen:
      go:
        out: internal/schedule/adapter/postgres/sqlc # 주석
`
	blocks := sqlcBlocks(yaml)
	if blocks["db/queries/member.sql"] != "internal/member/adapter/postgres/sqlc" ||
		blocks["db/queries/schedule.sql"] != "internal/schedule/adapter/postgres/sqlc" || len(blocks) != 2 {
		t.Errorf("sqlcBlocks = %v", blocks)
	}
}

// TestScheduleStaticHelpers는 BR-10·Q-186 점검이 쓰는 정규식·WHERE 추출이 오탐·누락 없이 동작하는지 본다.
func TestScheduleStaticHelpers(t *testing.T) {
	rename := "UPDATE categories SET name = @name, updated_at = @now WHERE id = @id AND owner_id = @owner_id AND is_default = false RETURNING *"
	if !reRenameCategory.MatchString(rename) {
		t.Error("reRenameCategory가 이름 변경 UPDATE를 못 찾았다")
	}
	if reRenameCategory.MatchString("UPDATE categories SET updated_at = @now WHERE owner_id = @o") {
		t.Error("reRenameCategory가 name 없는 UPDATE를 잡았다")
	}
	if w := whereAfter(rename, reUpdateCategories); !reIsDefaultFalse.MatchString(w) || strings.Contains(w, "RETURNING") {
		t.Errorf("whereAfter(rename) = %q", w)
	}
	for _, ok := range []string{"is_default = false", "c.is_default=FALSE", "is_default IS FALSE", "NOT c.is_default"} {
		if !reIsDefaultFalse.MatchString(ok) {
			t.Errorf("reIsDefaultFalse가 %q를 못 찾았다", ok)
		}
	}
	for _, bad := range []string{"is_default = true", "is_default", "not_is_default = false"} {
		if reIsDefaultFalse.MatchString(bad) {
			t.Errorf("reIsDefaultFalse가 %q를 잡았다", bad)
		}
	}
	del := "DELETE FROM categories WHERE id = $1 AND owner_id = $2 AND is_default = false"
	if w := whereAfter(del, reDeleteCategories); !reIDCondition.MatchString(w) || !reIsDefaultFalse.MatchString(w) {
		t.Errorf("whereAfter(del) = %q", w)
	}
	if reIDCondition.MatchString(" owner_id = $1") {
		t.Error("reIDCondition이 owner_id를 id로 보았다")
	}
	for _, ok := range []string{"SELECT * FROM categories WHERE id = ANY($1) ORDER BY id FOR SHARE",
		"SELECT c.id FROM categories c ORDER BY c.id ASC FOR UPDATE;", "SELECT 1 ORDER BY id\n"} {
		if !reOrderByIDAsc.MatchString(ok) {
			t.Errorf("reOrderByIDAsc가 %q를 못 찾았다", ok)
		}
	}
	for _, bad := range []string{"SELECT 1 ORDER BY id DESC FOR UPDATE", "SELECT 1 ORDER BY name, id FOR UPDATE",
		"SELECT 1 ORDER BY id_key FOR SHARE", "SELECT 1 FOR UPDATE"} {
		if reOrderByIDAsc.MatchString(bad) {
			t.Errorf("reOrderByIDAsc가 %q를 잡았다", bad)
		}
	}
	for _, ok := range []string{"FOR UPDATE", "for share", "FOR NO KEY UPDATE", "FOR KEY SHARE"} {
		if !reRowLock.MatchString(ok) {
			t.Errorf("reRowLock이 %q를 못 찾았다", ok)
		}
	}
	if reRowLock.MatchString("ON CONFLICT DO UPDATE SET x = 1") {
		t.Error("reRowLock이 DO UPDATE를 잠금으로 보았다")
	}
	if !reRenameName.MatchString("RenameCategory") || !reRenameName.MatchString("UpdateCategoryName") || reRenameName.MatchString("UpdateSchedule") {
		t.Error("reRenameName 판정 오류")
	}
}

// ---------------------------------------------------------------------
// 도우미
// ---------------------------------------------------------------------

func readQueryFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatalf("쿼리 파일 %s 읽기 실패: %v", path, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

var (
	reLineComment  = regexp.MustCompile(`--[^\n]*`)
	reBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reStringLit    = regexp.MustCompile(`'(?:[^']|'')*'`)
	reHeader       = regexp.MustCompile(`(?m)^--\s*name:\s*(\S+)\s+:(\w+)`)
	// SQL 토큰: 식별자(점 포함), 문자열 리터럴, 그 밖의 한 글자.
	reToken = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_.$]*|'(?:[^']|'')*'|\S`)
)

// stripSQLComments는 -- 줄 주석과 /* */ 블록 주석을 지운다. 문자열 안의 --는 쿼리 파일에 없다고 본다.
func stripSQLComments(s string) string {
	s = reBlockComment.ReplaceAllString(s, " ")
	return reLineComment.ReplaceAllString(s, "")
}

// stripSQLStrings는 문자열 리터럴을 ”로 바꾼다('EMAIL_CHANGE' 같은 값이 이름 검사에 걸리지 않게).
func stripSQLStrings(s string) string {
	return reStringLit.ReplaceAllString(s, "''")
}

type queryHeader struct{ Name, Kind string }

func queryHeaders(src string) []queryHeader {
	var hs []queryHeader
	for _, m := range reHeader.FindAllStringSubmatch(src, -1) {
		hs = append(hs, queryHeader{Name: m[1], Kind: m[2]})
	}
	return hs
}

type namedQuery struct{ Name, Body string }

// splitQueries는 원본 SQL을 `-- name:` 헤더 기준으로 나누고, 각 본문에서 주석을 지운다.
// sqlc는 헤더 하나에 문장 하나를 둔다. 첫 헤더 앞의 내용은 이름 없이 하나로 둔다.
func splitQueries(src string) []namedQuery {
	var qs []namedQuery
	locs := reHeader.FindAllStringSubmatchIndex(src, -1)
	if len(locs) == 0 || locs[0][0] > 0 {
		end := len(src)
		if len(locs) > 0 {
			end = locs[0][0]
		}
		if body := stripSQLComments(src[:end]); strings.TrimSpace(body) != "" {
			qs = append(qs, namedQuery{Name: "(헤더 앞)", Body: body})
		}
	}
	for i, l := range locs {
		end := len(src)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		qs = append(qs, namedQuery{Name: src[l[2]:l[3]], Body: stripSQLComments(src[l[1]:end])})
	}
	return qs
}

// referencedTables는 FROM, JOIN, INTO, UPDATE(DELETE FROM 포함) 뒤의 테이블 이름을 모은다.
// 제외: FOR [NO KEY] UPDATE·DO UPDATE 같은 절, IS DISTINCT FROM, 함수 호출(이름 뒤 '('), WITH의 CTE 이름.
func referencedTables(stripped string) []string {
	toks := reToken.FindAllString(stripped, -1)
	upper := make([]string, len(toks))
	for i, tk := range toks {
		upper[i] = strings.ToUpper(tk)
	}
	ctes := map[string]bool{}
	for i := 0; i+2 < len(toks); i++ {
		if isIdent(toks[i]) && upper[i+1] == "AS" && toks[i+2] == "(" {
			ctes[strings.ToLower(toks[i])] = true
		}
	}
	var refs []string
	for i := 0; i+1 < len(toks); i++ {
		switch upper[i] {
		case "FROM", "JOIN", "INTO":
			if upper[i] == "FROM" && i > 0 && upper[i-1] == "DISTINCT" {
				continue
			}
		case "UPDATE":
			if i > 0 && (upper[i-1] == "FOR" || upper[i-1] == "DO" || upper[i-1] == "KEY") {
				continue
			}
		default:
			continue
		}
		j := i + 1
		if upper[j] == "ONLY" && j+1 < len(toks) {
			j++
		}
		name := toks[j]
		if !isIdent(name) {
			continue
		}
		// FROM/JOIN 뒤 이름( 는 함수(unnest 등)다. INTO 뒤 ( 는 컬럼 목록이다.
		if upper[i] != "INTO" && j+1 < len(toks) && toks[j+1] == "(" {
			continue
		}
		name = strings.ToLower(name)
		if k := strings.LastIndex(name, "."); k >= 0 { // 스키마 한정 이름(public.members)
			name = name[k+1:]
		}
		if ctes[name] {
			continue
		}
		refs = append(refs, name)
	}
	return refs
}

func isIdent(tok string) bool {
	return tok != "" && (tok[0] == '_' || (tok[0] >= 'A' && tok[0] <= 'Z') || (tok[0] >= 'a' && tok[0] <= 'z'))
}

func uniqSorted(xs []string) []string {
	out := slices.Clone(xs)
	sort.Strings(out)
	return slices.Compact(out)
}

// sqlcBlocks는 sqlc.yaml(version 2)의 sql 블록마다 queries → gen.go.out을 돌려준다.
// YAML 라이브러리를 새 의존성으로 들이지 않으려고(DEP-11) 블록 단위 줄 해석만 한다:
// `sql:` 아래 `- `로 시작하는 항목이 블록 하나이고, 그 안의 queries:와 out: 값을 짝짓는다.
func sqlcBlocks(yaml string) map[string]string {
	reItem := regexp.MustCompile(`^\s*-\s+`)
	reKV := regexp.MustCompile(`^\s*(?:-\s+)?(queries|out)\s*:\s*["']?([^"'#\s]+)`)
	blocks := map[string]string{}
	var queries, out string
	flush := func() {
		if queries != "" {
			blocks[queries] = out
		}
		queries, out = "", ""
	}
	inSQL := false
	for _, line := range strings.Split(strings.ReplaceAll(yaml, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "sql:") {
			inSQL = true
			continue
		}
		if !inSQL {
			continue
		}
		if line != "" && line[0] != ' ' && line[0] != '-' && line[0] != '#' { // 다음 최상위 키
			break
		}
		if reItem.MatchString(line) && len(line)-len(strings.TrimLeft(line, " ")) <= 2 {
			flush()
		}
		if m := reKV.FindStringSubmatch(line); m != nil {
			v := strings.TrimPrefix(m[2], "./")
			if m[1] == "queries" {
				queries = v
			} else {
				out = v
			}
		}
	}
	flush()
	return blocks
}

type generatedFile struct {
	Path   string // backend 기준 슬래시 경로
	Source string // "// source: X.sql" 값(쿼리 파일별 생성 파일만)
}

// findSqlcGeneratedFiles는 backend 아래에서 sqlc 생성 머리말을 가진 .go 파일을 찾는다.
func findSqlcGeneratedFiles(t *testing.T, root string) []generatedFile {
	t.Helper()
	reSource := regexp.MustCompile(`(?m)^// source: (\S+)`)
	var files []generatedFile
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "vendor", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		head := string(b[:min(len(b), 512)])
		if !strings.Contains(head, "Code generated by sqlc. DO NOT EDIT.") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		g := generatedFile{Path: filepath.ToSlash(rel)}
		if m := reSource.FindStringSubmatch(head); m != nil {
			g.Source = filepath.Base(m[1])
		}
		files = append(files, g)
		return nil
	})
	if err != nil {
		t.Fatalf("생성 파일 탐색 실패: %v", err)
	}
	return files
}

func specForContext(t *testing.T, ctx string) queryFileSpec {
	t.Helper()
	for _, s := range queryFiles {
		if s.Context == ctx {
			return s
		}
	}
	t.Fatalf("queryFiles에 컨텍스트 %q 행이 없다", ctx)
	return queryFileSpec{}
}

var (
	reUpdateCategories = regexp.MustCompile(`(?is)\bUPDATE\s+(?:ONLY\s+)?categories\b`)
	reRenameCategory   = regexp.MustCompile(`(?is)\bUPDATE\s+(?:ONLY\s+)?categories\b.*?\bSET\b.*?(?:^|[^\w.])name\s*=`)
	reRenameName       = regexp.MustCompile(`^(?:Rename\w*Categor|Update\w*Categor\w*Name)`)
	reDeleteCategories = regexp.MustCompile(`(?is)\bDELETE\s+FROM\s+(?:ONLY\s+)?categories\b`)
	// reIDCondition은 id(별칭 포함) 등호·IN·ANY 조건이다. owner_id 같은 다른 컬럼은 걸리지 않는다.
	reIDCondition    = regexp.MustCompile(`(?i)(?:^|[^\w.])(?:\w+\.)?id\s*(?:=|\bIN\b)`)
	reIsDefaultFalse = regexp.MustCompile(`(?i)(?:(?:^|[^\w.])(?:\w+\.)?is_default\s*(?:=\s*false|IS\s+FALSE)\b|\bNOT\s+(?:\w+\.)?is_default\b)`)
	reRowLock        = regexp.MustCompile(`(?i)\bFOR\s+(?:NO\s+KEY\s+)?UPDATE\b|\bFOR\s+(?:KEY\s+)?SHARE\b`)
	// reOrderByIDAsc는 ORDER BY의 유일한 키가 id(별칭 포함) 오름차순인 경우다.
	reOrderByIDAsc = regexp.MustCompile(`(?is)\bORDER\s+BY\s+(?:\w+\.)?id(?:\s+ASC)?\s*(?:$|;|\bFOR\b|\bLIMIT\b|\bOFFSET\b|\))`)
	reWhereEnd     = regexp.MustCompile(`(?i)\b(?:RETURNING|ORDER\s+BY|GROUP\s+BY|LIMIT|FOR\s+(?:NO\s+KEY\s+)?UPDATE|FOR\s+(?:KEY\s+)?SHARE)\b|;`)
	reWhere        = regexp.MustCompile(`(?i)\bWHERE\b`)
)

// whereAfter는 stmt가 처음 맞는 위치 뒤의 첫 WHERE부터 RETURNING·ORDER BY·잠금 절·; 전까지를 돌려준다.
func whereAfter(body string, stmt *regexp.Regexp) string {
	loc := stmt.FindStringIndex(body)
	if loc == nil {
		return ""
	}
	rest := body[loc[1]:]
	w := reWhere.FindStringIndex(rest)
	if w == nil {
		return ""
	}
	rest = rest[w[1]:]
	if e := reWhereEnd.FindStringIndex(rest); e != nil {
		rest = rest[:e[0]]
	}
	return rest
}

func referencesTable(body, table string) bool {
	return slices.Contains(referencedTables(body), table)
}

func specForOutDir(dir string) (queryFileSpec, bool) {
	for _, s := range queryFiles {
		if s.OutDir == dir {
			return s, true
		}
	}
	return queryFileSpec{}, false
}

var (
	// reOwnerCondition은 owner_id(별칭 포함) 등호 조건이다. category_owner_id 같은 다른 컬럼은 걸리지 않는다.
	reOwnerCondition = regexp.MustCompile(`(?i)(?:^|[^\w.])(?:\w+\.)?owner_id\s*=`)
	// reCategoryScope는 category_id(별칭 포함) = ANY(...) 권한 범위 조건이다(공유 포함 읽기, 데이터 모델 8.2~8.3절).
	reCategoryScope = regexp.MustCompile(`(?i)(?:^|[^\w.])(?:\w+\.)?category_id\s*=\s*ANY\s*\(`)
	// reSelectStmt는 SELECT 문이다(잠금 없는 읽기 판별용, 행 잠금은 reRowLock).
	reSelectStmt      = regexp.MustCompile(`(?i)^\s*SELECT\b`)
	reUpdateSchedules = regexp.MustCompile(`(?i)^\s*UPDATE\s+(?:ONLY\s+)?schedules\b`)
	reTopTarget       = regexp.MustCompile(`(?i)^\s*(?:INSERT\s+INTO|UPDATE|DELETE\s+FROM)\s+(?:ONLY\s+)?(\w+)|\bFROM\s+(?:ONLY\s+)?(\w+)`)
	reSetClause       = regexp.MustCompile(`(?is)\bSET\b(.*?)(?:\bWHERE\b|\bRETURNING\b|\bFROM\b|;|$)`)
	reSetColumn       = regexp.MustCompile(`^\s*(?:\w+\.)?(\w+)\s*=`)
)

// collapseParens는 괄호 안(하위 쿼리, 함수 인자)을 "(…)"로 접어 최상위 문장만 남긴다.
// 문자열 리터럴은 stripSQLStrings로 먼저 비운다고 본다.
func collapseParens(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch {
		case r == '(':
			if depth == 0 {
				b.WriteString("(…")
			}
			depth++
		case r == ')':
			if depth > 0 {
				depth--
				if depth == 0 {
					b.WriteByte(')')
				}
			}
		case depth == 0:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// topLevelTarget은 최상위 문장의 대상 테이블이다: INSERT INTO·UPDATE·DELETE FROM 뒤 이름, 아니면 첫 FROM 뒤 이름.
func topLevelTarget(top string) string {
	m := reTopTarget.FindStringSubmatch(top)
	switch {
	case m == nil:
		return ""
	case m[1] != "":
		return strings.ToLower(m[1])
	default:
		return strings.ToLower(m[2])
	}
}

// topLevelWhere는 최상위 문장의 WHERE 절이다(RETURNING·ORDER BY·잠금 절·; 전까지).
func topLevelWhere(top string) string {
	w := reWhere.FindStringIndex(top)
	if w == nil {
		return ""
	}
	rest := top[w[1]:]
	if e := reWhereEnd.FindStringIndex(rest); e != nil {
		rest = rest[:e[0]]
	}
	return rest
}

// setColumns는 최상위 UPDATE의 SET 절에서 값을 쓰는 컬럼 이름을 돌려준다(최상위 쉼표로 나눈 항목의 = 앞 이름).
func setColumns(top string) []string {
	m := reSetClause.FindStringSubmatch(top)
	if m == nil {
		return nil
	}
	var cols []string
	for _, item := range strings.Split(m[1], ",") {
		if c := reSetColumn.FindStringSubmatch(item); c != nil {
			cols = append(cols, strings.ToLower(c[1]))
		}
	}
	return cols
}

// ---------------------------------------------------------------------
// DB-08 일정 목록 쿼리(Q-187, PR-03, API 설계 2.5절)
// ---------------------------------------------------------------------

// scheduleListQueryPrefix는 일정 목록 쿼리(EP-40, 데이터 모델 8.2절) 이름의 접두사다. 정렬 3종마다
// 쿼리를 하나씩 두므로(ListSchedulesStartAsc 등) 접두사로 고른다.
const scheduleListQueryPrefix = "ListSchedules"

var reAtTimeZone = regexp.MustCompile(`(?i)\bAT\s+TIME\s+ZONE\b`)

// TestScheduleQueries_Q187_AtTimeZoneOnlyInListQueries는 PostgreSQL 시간대 변환(AT TIME ZONE)이
// schedule.sql의 이름 있는 목록 쿼리(이름이 ListSchedules로 시작)에만 있는지 본다(DB-08 완료 조건,
// Q-187, PR-03, 데이터 모델 5.1절·8.2절). queryFiles에 없는 파일도 놓치지 않게 queries/*.sql 전체를 읽고,
// 주석·문자열 리터럴은 빼고 대소문자를 무시한다. 목록 쿼리가 하나 이상 AT TIME ZONE을 써야 한다
// (종일 일정 정렬 키 변환, 8.2절).
func TestScheduleQueries_Q187_AtTimeZoneOnlyInListQueries(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("queries", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("queries/*.sql을 찾지 못했다: %v", err)
	}
	var inList int
	for _, f := range files {
		file := filepath.ToSlash(f)
		for _, q := range splitQueries(readQueryFile(t, file)) {
			if !reAtTimeZone.MatchString(stripSQLStrings(q.Body)) {
				continue
			}
			if file != "queries/schedule.sql" || !strings.HasPrefix(q.Name, scheduleListQueryPrefix) {
				t.Errorf("Q-187/PR-03 %s의 쿼리 %s가 AT TIME ZONE을 쓴다(허용: schedule.sql의 %s* 목록 쿼리만)",
					file, q.Name, scheduleListQueryPrefix)
				continue
			}
			inList++
		}
	}
	if inList == 0 {
		t.Errorf("AT TIME ZONE을 쓰는 %s* 목록 쿼리를 찾지 못했다(종일 일정 정렬 키 변환, 데이터 모델 8.2절)", scheduleListQueryPrefix)
	}
}

var (
	reLimit101    = regexp.MustCompile(`(?i)\bLIMIT\s+101\b`)
	reLimitAny    = regexp.MustCompile(`(?i)\bLIMIT\b`)
	reOrderByWord = regexp.MustCompile(`(?i)\bORDER\s+BY\b`)
)

// TestScheduleQueries_ListLimit101은 일정 목록 쿼리(ListSchedules*)마다 최상위 ORDER BY와 LIMIT 101이
// 있는지 본다(API 설계 2.5절: 한 번에 100건, 페이지 크기는 바꿀 수 없음. 데이터 모델 8.2절: 101번째 행은
// 다음 페이지가 있다는 표시). 페이지 크기를 매개변수로 받지 않으므로 LIMIT은 리터럴 101이어야 한다.
func TestScheduleQueries_ListLimit101(t *testing.T) {
	spec := specForContext(t, "schedule")
	var lists int
	for _, q := range splitQueries(readQueryFile(t, spec.File)) {
		if !strings.HasPrefix(q.Name, scheduleListQueryPrefix) {
			continue
		}
		lists++
		top := collapseParens(stripSQLStrings(q.Body))
		if !reOrderByWord.MatchString(top) {
			t.Errorf("목록 쿼리 %s에 최상위 ORDER BY가 없다(Q-173)", q.Name)
		}
		if !reLimit101.MatchString(top) {
			t.Errorf("목록 쿼리 %s의 최상위 LIMIT이 101이 아니다(API 설계 2.5절 100건 + 다음 표시 1건). 최상위: %q",
				q.Name, strings.TrimSpace(top[max(0, len(top)-200):]))
		}
		if n := len(reLimitAny.FindAllString(top, -1)); n != 1 {
			t.Errorf("목록 쿼리 %s의 최상위 LIMIT이 %d개다(1개 기대)", q.Name, n)
		}
	}
	if lists == 0 {
		t.Errorf("%s* 목록 쿼리를 찾지 못했다(DB-08 수행 작업)", scheduleListQueryPrefix)
	}
}

// TestScheduleListStaticHelpers는 DB-08 점검 정규식이 오탐·누락 없이 동작하는지 본다.
func TestScheduleListStaticHelpers(t *testing.T) {
	for _, ok := range []string{"x AT TIME ZONE @tz", "x at  time\nzone $1"} {
		if !reAtTimeZone.MatchString(ok) {
			t.Errorf("reAtTimeZone이 %q를 못 찾았다", ok)
		}
	}
	src := "-- name: GetX :one\n-- AT TIME ZONE 주석\nSELECT 'AT TIME ZONE' FROM schedules;\n"
	for _, q := range splitQueries(src) {
		if reAtTimeZone.MatchString(stripSQLStrings(q.Body)) {
			t.Errorf("주석·문자열 안의 AT TIME ZONE을 잡았다: %q", q.Body)
		}
	}
	top := collapseParens("WITH c AS (SELECT 1 LIMIT 5) SELECT * FROM c ORDER BY a LIMIT 101")
	if !reLimit101.MatchString(top) || len(reLimitAny.FindAllString(top, -1)) != 1 {
		t.Errorf("collapseParens 뒤 최상위 LIMIT 판정 오류: %q", top)
	}
	if reLimit101.MatchString("LIMIT 1010") || reLimit101.MatchString("LIMIT sqlc.arg(n)") {
		t.Error("reLimit101 오탐")
	}
}

// ---------------------------------------------------------------------
// DB-09 공유 쿼리(BR-35, BR-36, AC-62, 데이터 모델 6.2절)
// ---------------------------------------------------------------------

var (
	reUpdateShareRequests = regexp.MustCompile(`(?i)^\s*UPDATE\s+(?:ONLY\s+)?share_requests\b`)
	// reSetStatusValue는 SET 절의 status(요청자 상태 사본 requester_status 제외) 값이다:
	// 문자열 리터럴, CASE 식, 매개변수(@x, sqlc.arg(x), $n) 중 하나.
	reSetStatusValue = regexp.MustCompile(`(?is)(?:^|[^\w.])(?:\w+\.)?status\s*=\s*(?:'(\w+)'|(CASE)\b|(@\w+|sqlc\.n?arg\s*\(\s*\w+\s*\)|\$\d+))`)
	// rePendingCondition은 WHERE의 status = 'PENDING'(별칭 포함)이다. requester_status는 걸리지 않는다.
	rePendingCondition = regexp.MustCompile(`(?i)(?:^|[^\w.])(?:\w+\.)?status\s*=\s*'PENDING'`)
	// reBeforeDeadline은 WHERE의 expires_at > 매개변수($now, 데이터 모델 6.2절, Q-185)다. >=는 받지 않는다(AC-62).
	reBeforeDeadline = regexp.MustCompile(`(?i)(?:^|[^\w.])(?:\w+\.)?expires_at\s*>\s*(?:@\w+|sqlc\.arg\s*\(\s*\w+\s*\)|\$\d+)(?:\s*::\s*timestamptz)?`)
	// reWhereEndKeepParens는 RETURNING·잠금 절·; 에서 WHERE를 끊는다(sqlc.arg(now)의 괄호를 남긴다).
	reWhereEndKeepParens = regexp.MustCompile(`(?i)\bRETURNING\b|\bFOR\s+(?:NO\s+KEY\s+)?UPDATE\b|;`)
)

// shareRequestProcessStates는 회원 행위로 대기 요청을 처리하는 결과 상태다(승인·거절·취소, BR-34, BR-36).
var shareRequestProcessStates = []string{"APPROVED", "REJECTED", "CANCELED"}

// TestSharingQueries_BR35_BR36_ConditionalUpdatesRequirePendingAndUnexpired는 공유 요청을 APPROVED·
// REJECTED·CANCELED로 바꾸는 UPDATE의 WHERE에 status = 'PENDING'과 expires_at > $now가 모두 있는지 본다
// (DB-09 완료 조건, BR-35, BR-36, AC-62, 데이터 모델 6.2절 "요청 승인·거절·취소"). 대상은 모양으로 고른다:
// 최상위 `UPDATE share_requests … SET status = <리터럴 또는 매개변수>`. CASE로 상태를 정하는 탈퇴용 일괄
// 취소(기한 전 CANCELED, 지났으면 EXPIRED, 6.2절 "탈퇴에 따른 요청 취소")와 EXPIRED 전환은 제외한다.
// 상태를 매개변수로 받는 쿼리는 세 상태를 모두 다룰 수 있다고 본다.
func TestSharingQueries_BR35_BR36_ConditionalUpdatesRequirePendingAndUnexpired(t *testing.T) {
	spec := specForContext(t, "sharing")
	covered := map[string]bool{}
	for _, q := range splitQueries(readQueryFile(t, spec.File)) {
		body := q.Body // 상태 리터럴을 봐야 하므로 문자열을 지우지 않는다
		if !reUpdateShareRequests.MatchString(collapseParens(stripSQLStrings(body))) {
			continue
		}
		set := reSetClause.FindStringSubmatch(body)
		if set == nil {
			continue
		}
		m := reSetStatusValue.FindStringSubmatch(set[1])
		if m == nil || m[2] != "" { // 상태를 바꾸지 않음(메시지 삭제) 또는 CASE(탈퇴용)
			continue
		}
		var states []string
		switch {
		case m[1] != "":
			if !slices.Contains(shareRequestProcessStates, m[1]) {
				continue // EXPIRED 등
			}
			states = []string{m[1]}
		default:
			states = shareRequestProcessStates
		}
		for _, s := range states {
			covered[s] = true
		}
		where := sharingWhere(body)
		if !rePendingCondition.MatchString(where) {
			t.Errorf("BR-36 쿼리 %s(→ %v)의 WHERE에 status = 'PENDING'이 없다(WHERE: %q)", q.Name, states, strings.TrimSpace(where))
		}
		if !reBeforeDeadline.MatchString(where) {
			t.Errorf("BR-35/AC-62 쿼리 %s(→ %v)의 WHERE에 expires_at > $now가 없다(WHERE: %q)", q.Name, states, strings.TrimSpace(where))
		}
	}
	for _, s := range shareRequestProcessStates {
		if !covered[s] {
			t.Errorf("공유 요청을 %s로 바꾸는 조건부 갱신(UPDATE share_requests SET status)을 찾지 못했다(DB-09 수행 작업)", s)
		}
	}
}

// sharingWhere는 최상위 UPDATE의 WHERE 절이다(RETURNING·잠금 절·; 전까지, 괄호는 그대로 둔다).
func sharingWhere(body string) string {
	w := reWhere.FindStringIndex(body)
	if w == nil {
		return ""
	}
	rest := body[w[1]:]
	if e := reWhereEndKeepParens.FindStringIndex(rest); e != nil {
		rest = rest[:e[0]]
	}
	return rest
}

// TestSharingStaticHelpers는 BR-35·BR-36 점검 정규식이 오탐·누락 없이 동작하는지 본다.
func TestSharingStaticHelpers(t *testing.T) {
	ok := "UPDATE share_requests SET status = 'APPROVED', processed_at = sqlc.arg(now) WHERE id = sqlc.arg(id) AND sharer_id = @sharer AND status = 'PENDING' AND expires_at > sqlc.arg(now) RETURNING *"
	m := reSetStatusValue.FindStringSubmatch(reSetClause.FindStringSubmatch(ok)[1])
	if m == nil || m[1] != "APPROVED" {
		t.Errorf("reSetStatusValue(ok) = %v", m)
	}
	w := sharingWhere(ok)
	if !rePendingCondition.MatchString(w) || !reBeforeDeadline.MatchString(w) || strings.Contains(w, "RETURNING") {
		t.Errorf("sharingWhere(ok) = %q", w)
	}
	for _, good := range []string{"expires_at > @now", "r.expires_at > $3", "expires_at>sqlc.arg(now)::timestamptz"} {
		if !reBeforeDeadline.MatchString(good) {
			t.Errorf("reBeforeDeadline이 %q를 못 찾았다", good)
		}
	}
	for _, bad := range []string{"expires_at >= @now", "expires_at <= @now", "x_expires_at > @now", "expires_at > requested_at"} {
		if reBeforeDeadline.MatchString(bad) {
			t.Errorf("reBeforeDeadline이 %q를 잡았다", bad)
		}
	}
	if rePendingCondition.MatchString("requester_status = 'PENDING'") || !rePendingCondition.MatchString("r.status='PENDING'") {
		t.Error("rePendingCondition 판정 오류")
	}
	cases := map[string][]string{
		" status = CASE WHEN expires_at > @now THEN 'CANCELED' ELSE 'EXPIRED' END": {"", "CASE", ""},
		" status = @status, processed_at = @now":                                   {"", "", "@status"},
		" message = NULL":                                                          nil,
		" requester_status = 'WITHDRAWN'":                                          nil,
	}
	for in, want := range cases {
		m := reSetStatusValue.FindStringSubmatch(in)
		switch {
		case want == nil && m != nil:
			t.Errorf("reSetStatusValue(%q) = %v, 기대 없음", in, m)
		case want != nil && (m == nil || !slices.Equal(m[1:], want)):
			t.Errorf("reSetStatusValue(%q) = %v, 기대 %v", in, m, want)
		}
	}
}
