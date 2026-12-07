package contracttest

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// BE-21 대상 EP 번호: EP-40~EP-51(일정 EP-40~EP-49, 캘린더·필터 EP-50~EP-51, 12개).
func inScheduleScope(n int) bool { return n >= 40 && n <= 51 }

type scheduleEP struct{ id, method, path string }

// scheduleEndpoints는 API 설계 3.2절 표에서 EP-40~EP-51을 읽는다.
func scheduleEndpoints(t *testing.T, md string) []scheduleEP {
	t.Helper()
	epID := regexp.MustCompile(`^EP-(\d+)$`)
	var eps []scheduleEP
	for _, r := range tableRows(section(t, md, "### 3.2 ")) {
		if len(r) < 3 {
			continue
		}
		m := epID.FindStringSubmatch(r[0])
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		if inScheduleScope(n) {
			eps = append(eps, scheduleEP{r[0], strings.ToUpper(r[1]), strings.Trim(r[2], "` ")})
		}
	}
	return eps
}

// findOperation은 정규화한 경로와 메서드로 명세의 작업을 찾는다.
func findOperation(doc *openapi3.T, method, path string) *openapi3.Operation {
	if doc.Paths == nil {
		return nil
	}
	want := normalizePath(path)
	for p, item := range doc.Paths.Map() {
		if normalizePath(p) == want {
			return item.GetOperation(method)
		}
	}
	return nil
}

// BE-21 완료 조건 1: API 설계 3.2절 EP-40~EP-51의 12개 엔드포인트가 경로·메서드와 함께 명세에 있다(Q-237).
func TestOpenAPI_BE21_ScheduleEndpointsPresent(t *testing.T) {
	doc := loadSpec(t)
	eps := scheduleEndpoints(t, readRepoFile(t, "docs/7-api-design.md"))
	if len(eps) != 12 {
		t.Fatalf("3.2절에서 읽은 EP-40~EP-51 %d개, 기대 12개", len(eps))
	}
	for _, e := range eps {
		op := findOperation(doc, e.method, e.path)
		if op == nil {
			t.Errorf("%s %s %s: 명세에 경로·메서드 없음", e.id, e.method, e.path)
			continue
		}
		if got, _ := op.Extensions["x-ep"].(string); got != e.id {
			t.Errorf("%s: x-ep = %q", e.id, got)
		}
		prefix := "ep" + strings.TrimPrefix(e.id, "EP-")
		if !strings.HasPrefix(op.OperationID, prefix) {
			t.Errorf("%s: operationId %q는 %q로 시작해야 한다", e.id, op.OperationID, prefix)
		}
		if len(op.Responses.Map()) == 0 {
			t.Errorf("%s: 응답이 없다", e.id)
		}
	}
}

// filterParam은 API 설계 2.6절 표의 한 행이다.
type filterParam struct {
	repeated bool   // 반복 열이 "여러 번"
	list     string // 목록 열 원문
	calendar string // 캘린더 열 원문
}

// parseFilterTable은 2.6절 첫 번째 표(파라미터 | 값 | 반복 | 목록 | 캘린더 | 규칙)를 읽는다.
// 첫 칸의 `a`, `b` 같은 묶음은 이름마다 같은 행 값으로 푼다.
func parseFilterTable(t *testing.T, md string) map[string]filterParam {
	t.Helper()
	name := regexp.MustCompile("`([a-zA-Z]+)`")
	params := map[string]filterParam{}
	for _, r := range tableRows(section(t, md, "### 2.6 ")) {
		// 정렬 표(5칸)는 제외하고 파라미터 표(6칸)만 읽는다.
		if len(r) != 6 || !strings.HasPrefix(r[0], "`") {
			continue
		}
		for _, m := range name.FindAllStringSubmatch(r[0], -1) {
			params[m[1]] = filterParam{
				repeated: strings.HasPrefix(r[2], "여러 번"),
				list:     r[3],
				calendar: r[4],
			}
		}
	}
	return params
}

func queryParams(op *openapi3.Operation) map[string]*openapi3.Parameter {
	out := map[string]*openapi3.Parameter{}
	for _, p := range op.Parameters {
		if p.Value != nil && p.Value.In == openapi3.ParameterInQuery {
			out[p.Value.Name] = p.Value
		}
	}
	return out
}

func keysOf(m map[string]bool) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// BE-21 완료 조건 2: 목록(EP-40)·캘린더(EP-50)의 쿼리 파라미터 이름과 반복 규칙이 API 설계 2.6절 표와 같다(BR-29).
func TestOpenAPI_BR29_ListAndCalendarQueryParams(t *testing.T) {
	doc := loadSpec(t)
	table := parseFilterTable(t, readRepoFile(t, "docs/7-api-design.md"))

	// 2.6절 표에 있어야 하는 파라미터(표 파싱이 깨졌을 때 빈 집합끼리 통과하는 것을 막는다).
	for _, n := range []string{"sharer", "category", "status", "from", "to", "sort", "cursor"} {
		if _, ok := table[n]; !ok {
			t.Fatalf("2.6절 표에서 파라미터 %q를 읽지 못했다", n)
		}
	}

	cases := []struct {
		ep, method, path string
		column           func(filterParam) string
		wantOptionalFT   bool // from·to가 선택(목록)인지 필수(캘린더)인지
	}{
		{"EP-40", "GET", "/schedules", func(p filterParam) string { return p.list }, true},
		{"EP-50", "GET", "/calendar/occurrences", func(p filterParam) string { return p.calendar }, false},
	}
	for _, c := range cases {
		t.Run(c.ep, func(t *testing.T) {
			op := findOperation(doc, c.method, c.path)
			if op == nil {
				t.Fatalf("%s %s 없음", c.method, c.path)
			}
			got := queryParams(op)

			want := map[string]bool{}
			for name, p := range table {
				if strings.TrimSpace(c.column(p)) != "-" {
					want[name] = true
				}
			}
			gotNames := map[string]bool{}
			for n := range got {
				gotNames[n] = true
			}
			compareSets(t, c.ep+" 쿼리 파라미터 이름", want, gotNames)
			if t.Failed() {
				t.Logf("기대 %v, 명세 %v", keysOf(want), keysOf(gotNames))
			}

			for name, p := range got {
				row, ok := table[name]
				if !ok {
					continue
				}
				isArray := p.Schema != nil && p.Schema.Value != nil && p.Schema.Value.Type.Is("array")
				if row.repeated != isArray {
					t.Errorf("%s %s: 반복 파라미터=%v인데 명세 배열 스키마=%v", c.ep, name, row.repeated, isArray)
				}
				if row.repeated {
					// 같은 이름을 여러 번 보내는 형태(?sharer=a&sharer=b)여야 한다.
					if p.Explode == nil || !*p.Explode || (p.Style != "" && p.Style != "form") {
						t.Errorf("%s %s: 반복 규칙은 style=form, explode=true여야 한다", c.ep, name)
					}
				}
			}

			// from·to: 목록은 선택, 캘린더는 필수.
			for _, n := range []string{"from", "to"} {
				p := got[n]
				if p == nil {
					continue
				}
				if p.Required == c.wantOptionalFT {
					t.Errorf("%s %s: required=%v, 기대 %v", c.ep, n, p.Required, !c.wantOptionalFT)
				}
			}
		})
	}

	// sort 값 집합은 2.6절 정렬 표와 같다.
	sortValues := map[string]bool{}
	for _, r := range tableRows(section(t, readRepoFile(t, "docs/7-api-design.md"), "### 2.6 ")) {
		if len(r) == 5 && strings.HasPrefix(r[0], "`") && r[0] != "`sort`" { // 머리 행 제외
			sortValues[strings.Trim(r[0], "` ")] = true
		}
	}
	gotSort, ok := enumOf(doc, "ScheduleSort")
	if !ok {
		t.Fatal("components.schemas.ScheduleSort(enum)가 없다")
	}
	compareSets(t, "sort 값(ScheduleSort)", sortValues, gotSort)
}
