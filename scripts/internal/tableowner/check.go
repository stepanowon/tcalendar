// Package tableowner는 db/queries/X.sql이 소유 테이블만 참조하는지 점검한다(DEP-04, Q-249, Q-257).
// consistency.sql은 여러 컨텍스트의 테이블을 읽을 수 있는 유일한 예외이며 SELECT만 허용한다(Q-254).
package tableowner

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// ConsistencyFile은 읽기 전용 정합성 점검 쿼리 파일 이름이다(Q-254).
const ConsistencyFile = "consistency.sql"

// 위반 사유.
const (
	ReasonNotOwned        = "not owned"
	ReasonUnknownFile     = "unknown query file"
	ReasonConsistencyRead = "consistency must be SELECT only"
)

// Violation은 점검 위반 한 건이다.
type Violation struct {
	File   string // 쿼리 파일 경로(queriesDir 기준으로 이어붙인 경로)
	Query  string // `-- name: X :kind`의 X. 이름 헤더 앞의 SQL이면 빈 문자열
	Table  string // 소유하지 않은 테이블. 테이블과 무관한 위반이면 빈 문자열
	Reason string
}

// String은 "파일:쿼리이름: 테이블 (사유)" 형식이다. 테이블이 없으면 "파일:쿼리이름: 사유"다.
func (v Violation) String() string {
	if v.Table == "" {
		return fmt.Sprintf("%s:%s: %s", v.File, v.Query, v.Reason)
	}
	return fmt.Sprintf("%s:%s: %s (%s)", v.File, v.Query, v.Table, v.Reason)
}

var (
	nameHeaderRE = regexp.MustCompile(`(?m)^[ \t]*--[ \t]*name:[ \t]*(\w+)`)
	// 쓰기·잠금·DDL 키워드. DO UPDATE와 FOR UPDATE도 이 목록의 UPDATE로 잡힌다.
	writeRE = regexp.MustCompile(`(?i)\b(?:insert|update|delete|merge|truncate|create|alter|drop|grant|revoke|copy)\b|\bfor\s+(?:no\s+key\s+update|key\s+share|update|share)\b`)
)

// query는 파일 안의 쿼리 하나다.
type query struct {
	Name string
	Body string
}

// Check는 queriesDir의 *.sql 파일을 점검한다. owners는 파일 이름(예 "member.sql") → 소유 테이블이다.
// owners에 없는 파일은 위반이다. consistency.sql은 owners와 무관하게 SELECT만 허용하며,
// 파일이 없으면 건너뛴다. 결과는 파일 이름 순, 파일 안에서는 쿼리 순이다.
func Check(queriesDir string, owners map[string][]string) ([]Violation, error) {
	entries, err := os.ReadDir(queriesDir)
	if err != nil {
		return nil, fmt.Errorf("read queries dir: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	var out []Violation
	for _, name := range names {
		path := filepath.Join(queriesDir, name)
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		queries := splitQueries(string(raw))

		switch own, known := owners[name]; {
		case name == ConsistencyFile:
			for _, q := range queries {
				if writeRE.MatchString(stripNoise(q.Body)) {
					out = append(out, Violation{File: path, Query: q.Name, Reason: ReasonConsistencyRead})
				}
			}
		case !known:
			out = append(out, Violation{File: path, Reason: ReasonUnknownFile})
		default:
			for _, q := range queries {
				for _, table := range ReferencedTables(q.Body) {
					if !slices.Contains(own, table) {
						out = append(out, Violation{File: path, Query: q.Name, Table: table, Reason: ReasonNotOwned})
					}
				}
			}
		}
	}
	return out, nil
}

// splitQueries는 `-- name:` 헤더 기준으로 쿼리를 나눈다. 첫 헤더 앞에 SQL이 있으면 이름 없는 쿼리로 둔다.
func splitQueries(src string) []query {
	locs := nameHeaderRE.FindAllStringSubmatchIndex(src, -1)
	var out []query
	if len(locs) == 0 {
		return []query{{Body: src}}
	}
	if head := src[:locs[0][0]]; strings.TrimSpace(stripNoise(head)) != "" {
		out = append(out, query{Body: head})
	}
	for i, loc := range locs {
		end := len(src)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		out = append(out, query{Name: src[loc[2]:loc[3]], Body: src[loc[0]:end]})
	}
	return out
}
