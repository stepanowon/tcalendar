// 명령 tableowner는 backend/db/queries/*.sql이 소유 테이블만 참조하는지 점검한다(DEP-04, Q-249).
// 저장소 루트에서 `go run ./scripts/tableowner`로 실행한다. 위반이 있으면 종료 코드 1이다.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"tcalendar/scripts/internal/tableowner"
)

// owners는 데이터 모델 2.1절의 컨텍스트별 소유 테이블이다. consistency.sql은 SELECT 전용으로 따로 검사한다(Q-254).
var owners = map[string][]string{
	"member.sql": {
		"members", "member_links", "mail_send_records", "login_failures",
		"auth_sessions", "refresh_tokens", "password_recheck_failures",
	},
	"schedule.sql": {"categories", "schedules", "schedule_completions"},
	"sharing.sql":  {"share_requests", "shares", "share_scope_categories"},
}

const queriesDir = "backend/db/queries"

func main() {
	os.Exit(run(os.Stdout, os.Stderr))
}

func run(stdout, stderr io.Writer) int {
	violations, err := tableowner.Check(filepath.FromSlash(queriesDir), owners)
	if err != nil {
		fmt.Fprintln(stderr, "tableowner:", err)
		return 2
	}
	for _, v := range violations {
		fmt.Fprintln(stdout, v)
	}
	if len(violations) > 0 {
		fmt.Fprintf(stderr, "tableowner: %d violation(s)\n", len(violations))
		return 1
	}
	return 0
}
