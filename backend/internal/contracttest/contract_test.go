// Package contracttest는 contract/openapi/openapi.yaml(OpenAPI 3.1)이 API 설계 문서·도메인 정의서와
// 어긋나지 않는지 검증하는 계약 시험만 둔다(TEST-05, Q-237). kin-openapi는 시험 전용 의존성이다(Q-244).
package contracttest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// repoRoot는 이 시험 파일(backend/internal/contracttest) 기준 저장소 루트를 돌려준다.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("시험 파일 위치를 알 수 없다")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("%s 읽기 실패: %v", rel, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	path := filepath.Join(repoRoot(t), "contract", "openapi", "openapi.yaml")
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true
	doc, err := loader.LoadFromFile(path)
	if err != nil {
		t.Fatalf("명세 로드 실패: %v", err)
	}
	return doc
}

// section은 헤딩 접두(예 "### 7.1 ")로 시작하는 절의 본문을 다음 같은 또는 상위 수준 헤딩 전까지 돌려준다.
func section(t *testing.T, md, headingPrefix string) string {
	t.Helper()
	level := len(headingPrefix) - len(strings.TrimLeft(headingPrefix, "#"))
	lines := strings.Split(md, "\n")
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(l, headingPrefix) {
			start = i + 1
			break
		}
	}
	if start < 0 {
		t.Fatalf("절 %q를 찾지 못했다", headingPrefix)
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		l := lines[i]
		if !strings.HasPrefix(l, "#") {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, "#"))
		if n <= level && strings.HasPrefix(l[n:], " ") {
			end = i
			break
		}
	}
	return strings.Join(lines[start:end], "\n")
}

// tableRows는 마크다운 표의 데이터 행을 셀 슬라이스로 돌려준다(머리·구분선 제외).
func tableRows(body string) [][]string {
	var rows [][]string
	for _, l := range strings.Split(body, "\n") {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(l, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if len(cells) > 0 && strings.HasPrefix(cells[0], "---") {
			continue
		}
		rows = append(rows, cells)
	}
	return rows
}

var upperSnake = regexp.MustCompile(`^[A-Z][A-Z0-9]*(_[A-Z0-9]+)*$`)

func firstColumnCodes(t *testing.T, body string) map[string]bool {
	t.Helper()
	set := map[string]bool{}
	for _, r := range tableRows(body) {
		if upperSnake.MatchString(r[0]) {
			set[r[0]] = true
		}
	}
	if len(set) == 0 {
		t.Fatal("표에서 코드를 하나도 읽지 못했다")
	}
	return set
}

// enumOf는 components.schemas[name]의 enum 값을 돌려준다. 스키마가 없으면 ok=false.
func enumOf(doc *openapi3.T, name string) (set map[string]bool, ok bool) {
	if doc.Components == nil {
		return nil, false
	}
	ref, found := doc.Components.Schemas[name]
	if !found || ref.Value == nil {
		return nil, false
	}
	set = map[string]bool{}
	var collect func(s *openapi3.Schema)
	collect = func(s *openapi3.Schema) {
		for _, v := range s.Enum {
			if str, isStr := v.(string); isStr {
				set[str] = true
			}
		}
		if s.Const != nil {
			if str, isStr := s.Const.(string); isStr {
				set[str] = true
			}
		}
		for _, sub := range s.OneOf {
			if sub.Value != nil {
				collect(sub.Value)
			}
		}
		for _, sub := range s.AnyOf {
			if sub.Value != nil {
				collect(sub.Value)
			}
		}
	}
	collect(ref.Value)
	return set, true
}

func diff(want, got map[string]bool) (missing, extra []string) {
	for k := range want {
		if !got[k] {
			missing = append(missing, k)
		}
	}
	for k := range got {
		if !want[k] {
			extra = append(extra, k)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	return
}

func compareSets(t *testing.T, label string, want, got map[string]bool) {
	t.Helper()
	missing, extra := diff(want, got)
	if len(missing) > 0 {
		t.Errorf("%s: 문서에는 있으나 명세에 없음 (%d): %v", label, len(missing), missing)
	}
	if len(extra) > 0 {
		t.Errorf("%s: 명세에는 있으나 문서에 없음 (%d): %v", label, len(extra), extra)
	}
}

// Q-237: 명세는 OpenAPI 3.1이고 검증 오류가 0건이다.
func TestOpenAPI_Q237_ValidatesWithoutErrors(t *testing.T) {
	doc := loadSpec(t)
	if !strings.HasPrefix(doc.OpenAPI, "3.1.") {
		t.Errorf("openapi 필드는 3.1.x여야 한다: %q", doc.OpenAPI)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Errorf("OpenAPI 검증 오류:\n%v", err)
	}
}

// CODE-03: 오류 코드 열거는 API 설계 7.1절(최상위 code)·7.2절(errors[].code) 표와 같은 집합이다.
func TestOpenAPI_CODE03_ErrorCodesMatchDesignDoc(t *testing.T) {
	doc := loadSpec(t)
	md := readRepoFile(t, "docs/7-api-design.md")

	top := firstColumnCodes(t, section(t, md, "### 7.1 "))
	field := firstColumnCodes(t, section(t, md, "### 7.2 "))

	// 스키마 이름은 명세 작성 쪽과 맞춘다(components.schemas).
	const topSchema, fieldSchema = "ErrorCode", "FieldErrorCode"

	gotTop, ok := enumOf(doc, topSchema)
	if !ok || len(gotTop) == 0 {
		t.Fatalf("components.schemas.%s(enum)가 없다", topSchema)
	}
	gotField, ok := enumOf(doc, fieldSchema)
	if !ok || len(gotField) == 0 {
		t.Fatalf("components.schemas.%s(enum)가 없다", fieldSchema)
	}
	compareSets(t, "7.1절 최상위 오류 코드 ("+topSchema+")", top, gotTop)
	compareSets(t, "7.2절 필드 오류 코드 ("+fieldSchema+")", field, gotField)
}

// CODE-04: 열거 값은 도메인 정의서 4.4절 표와 같다. 명세에 있는 열거형만 대상으로 한다.
func TestOpenAPI_CODE04_EnumsMatchDomain(t *testing.T) {
	doc := loadSpec(t)
	md := readRepoFile(t, "docs/1-domain-definition.md")

	// 도메인 정의서 4.4절 열거형 이름 -> 명세 components.schemas 이름.
	specName := map[string]string{
		"MemberStatus":        "MemberStatus",
		"VerificationPurpose": "VerificationPurpose",
		"RecurrenceFrequency": "RecurrenceFrequency",
		"RecurrenceEnd":       "RecurrenceEndType",
		"Weekday":             "Weekday",
		"ProgressStatus":      "ProgressStatus",
		"ShareRequestStatus":  "ShareRequestStatus",
		"ShareStatus":         "ShareStatus",
		"RevokeReason":        "RevokeReason",
	}

	valueToken := regexp.MustCompile(`([A-Z][A-Z0-9_]*) \(`)
	domain := map[string]map[string]bool{}
	for _, r := range tableRows(section(t, md, "### 4.4 ")) {
		if len(r) < 2 {
			continue
		}
		name := strings.Trim(r[0], "` ")
		if _, known := specName[name]; !known {
			continue
		}
		vals := map[string]bool{}
		for _, m := range valueToken.FindAllStringSubmatch(r[1], -1) {
			vals[m[1]] = true
		}
		domain[name] = vals
	}
	if len(domain) != len(specName) {
		t.Fatalf("도메인 정의서 4.4절에서 읽은 열거형 %d개, 기대 %d개", len(domain), len(specName))
	}

	compared := 0
	for name, schema := range specName {
		got, ok := enumOf(doc, schema)
		if !ok || len(got) == 0 {
			t.Logf("건너뜀: 명세에 enum 스키마 %q 없음(도메인 열거형 %s)", schema, name)
			continue
		}
		compared++
		compareSets(t, fmt.Sprintf("열거형 %s (스키마 %s)", name, schema), domain[name], got)
	}
	if compared == 0 {
		t.Error("명세에서 비교할 열거 스키마를 하나도 찾지 못했다")
	}
}

// 이 Task(BE-08) 대상 EP 번호: EP-01~03, EP-10~16, EP-20~25, EP-30~34 (21개; 계획서의 22개는 오타, 3.2절 표가 21개).
func inScope(n int) bool {
	switch {
	case n >= 1 && n <= 3, n >= 10 && n <= 16, n >= 20 && n <= 25, n >= 30 && n <= 34:
		return true
	}
	return false
}

var pathParam = regexp.MustCompile(`\{[^}]*\}`)

func normalizePath(p string) string { return pathParam.ReplaceAllString(p, "{}") }

// BE-08 완료 조건 4: API 설계 3.2절 엔드포인트 21개가 명세 paths에 메서드와 함께 있다.
func TestOpenAPI_BE08_EndpointsPresent(t *testing.T) {
	doc := loadSpec(t)
	md := readRepoFile(t, "docs/7-api-design.md")

	type ep struct{ id, method, path string }
	var want []ep
	epID := regexp.MustCompile(`^EP-(\d+)$`)
	for _, r := range tableRows(section(t, md, "### 3.2 ")) {
		if len(r) < 3 {
			continue
		}
		m := epID.FindStringSubmatch(r[0])
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		if !inScope(n) {
			continue
		}
		want = append(want, ep{r[0], strings.ToUpper(r[1]), strings.Trim(r[2], "` ")})
	}
	if len(want) != 21 {
		t.Fatalf("3.2절에서 읽은 대상 엔드포인트 %d개, 기대 21개", len(want))
	}

	// 명세 쪽 경로를 파라미터 이름 무시로 정규화.
	byPath := map[string]*openapi3.PathItem{}
	if doc.Paths != nil {
		for p, item := range doc.Paths.Map() {
			byPath[normalizePath(p)] = item
		}
	}
	for _, e := range want {
		item, ok := byPath[normalizePath(e.path)]
		if !ok {
			t.Errorf("%s %s %s: 명세 paths에 경로 없음", e.id, e.method, e.path)
			continue
		}
		if item.GetOperation(e.method) == nil {
			t.Errorf("%s %s %s: 경로는 있으나 메서드 없음", e.id, e.method, e.path)
		}
	}
}
