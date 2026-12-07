// 명령 forbiddenfiles는 frontend/src에 금지 파일(route.ts, 미들웨어·프록시, 동적 라우트 세그먼트)이 없는지 점검한다(DEP-10, Q-249).
// 저장소 루트에서 `go run ./scripts/forbiddenfiles`로 실행한다. 위반이 있으면 종료 코드 1, 입출력 오류는 2다.
package main

import (
	"fmt"
	"io"
	"os"

	"tcalendar/scripts/internal/forbiddenfiles"
)

const srcDir = "frontend/src"

func main() {
	os.Exit(run(os.Stdout, os.Stderr))
}

func run(stdout, stderr io.Writer) int {
	violations, err := forbiddenfiles.Check(os.DirFS(srcDir))
	if err != nil {
		fmt.Fprintln(stderr, "forbiddenfiles:", err)
		return 2
	}
	for _, v := range violations {
		fmt.Fprintf(stdout, "%s/%s\n", srcDir, v)
	}
	if len(violations) > 0 {
		fmt.Fprintf(stderr, "forbiddenfiles: %d violation(s)\n", len(violations))
		return 1
	}
	return 0
}
