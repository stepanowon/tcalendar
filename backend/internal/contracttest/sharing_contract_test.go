package contracttest

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// sharingEP는 API 설계 3.2절 표의 엔드포인트 한 행이다.
type sharingEP struct{ id, method, path string }

// allEndpoints는 API 설계 3.2절 표의 모든 엔드포인트 행을 읽는다.
func allEndpoints(t *testing.T, md string) []sharingEP {
	t.Helper()
	epID := regexp.MustCompile(`^EP-(\d+)$`)
	var eps []sharingEP
	for _, r := range tableRows(section(t, md, "### 3.2 ")) {
		if len(r) < 3 || !epID.MatchString(r[0]) {
			continue
		}
		eps = append(eps, sharingEP{r[0], strings.ToUpper(r[1]), strings.Trim(r[2], "` ")})
	}
	return eps
}

// BE-32 완료 조건 1: API 설계 3.2절 표의 엔드포인트 전부가 경로·메서드와 함께 명세에 있다(Q-237).
// 공유 EP-60~EP-67, EP-70~EP-72는 x-ep, operationId 접두, 응답 존재까지 확인한다.
func TestOpenAPI_BE32_AllEndpointsPresent(t *testing.T) {
	doc := loadSpec(t)
	eps := allEndpoints(t, readRepoFile(t, "docs/7-api-design.md"))
	if len(eps) != 44 {
		t.Fatalf("3.2절에서 읽은 엔드포인트 %d개, 기대 44개", len(eps))
	}

	shareCount := 0
	for _, e := range eps {
		op := findOperation(doc, e.method, e.path)
		if op == nil {
			t.Errorf("%s %s %s: 명세에 경로·메서드 없음", e.id, e.method, e.path)
			continue
		}
		n, _ := strconv.Atoi(strings.TrimPrefix(e.id, "EP-"))
		if n < 60 {
			continue
		}
		shareCount++
		if got, _ := op.Extensions["x-ep"].(string); got != e.id {
			t.Errorf("%s: x-ep = %q", e.id, got)
		}
		if prefix := "ep" + strings.TrimPrefix(e.id, "EP-"); !strings.HasPrefix(op.OperationID, prefix) {
			t.Errorf("%s: operationId %q는 %q로 시작해야 한다", e.id, op.OperationID, prefix)
		}
		if op.Responses == nil || len(op.Responses.Map()) == 0 {
			t.Errorf("%s: 응답이 없다", e.id)
		}
		if e.method != "GET" && !hasParam(op, "X-TCalendar-CSRF") {
			t.Errorf("%s: 변경 메서드인데 CSRF 헤더 파라미터가 없다", e.id)
		}
	}
	if shareCount != 11 {
		t.Errorf("공유 엔드포인트(EP-60 이상) %d개, 기대 11개", shareCount)
	}
}

// hasParam은 작업에 이름이 같은 파라미터가 있는지 본다(경로 항목의 공통 파라미터는 제외).
func hasParam(op *openapi3.Operation, name string) bool {
	for _, p := range op.Parameters {
		if p.Value != nil && p.Value.Name == name {
			return true
		}
	}
	return false
}

// Q-270: RevokeReason 열거는 도메인 정의서 4.4절 값과 같고, 철회 기록(EP-70)이 그 스키마를 쓴다.
// CODE-04 시험도 RevokeReason을 비교하지만 스키마가 없으면 건너뛰므로 여기서 존재를 요구한다.
func TestOpenAPI_Q270_RevokeReasonMatchesDomain(t *testing.T) {
	doc := loadSpec(t)
	md := readRepoFile(t, "docs/1-domain-definition.md")

	valueToken := regexp.MustCompile(`([A-Z][A-Z0-9_]*) \(`)
	var want map[string]bool
	for _, r := range tableRows(section(t, md, "### 4.4 ")) {
		if len(r) >= 2 && strings.Trim(r[0], "` ") == "RevokeReason" {
			want = map[string]bool{}
			for _, m := range valueToken.FindAllStringSubmatch(r[1], -1) {
				want[m[1]] = true
			}
		}
	}
	if len(want) != 4 {
		t.Fatalf("도메인 정의서 4.4절 RevokeReason 값 %d개, 기대 4개: %v", len(want), keysOf(want))
	}

	got, ok := enumOf(doc, "RevokeReason")
	if !ok || len(got) == 0 {
		t.Fatal("components.schemas.RevokeReason(enum)가 없다")
	}
	compareSets(t, "RevokeReason", want, got)

	// 철회 기록 항목이 이 열거를 그대로 참조한다.
	revoked := doc.Components.Schemas["RevokedShare"]
	if revoked == nil || revoked.Value == nil {
		t.Fatal("components.schemas.RevokedShare가 없다")
	}
	prop := revoked.Value.Properties["revokeReason"]
	if prop == nil || prop.Ref != "#/components/schemas/RevokeReason" {
		t.Errorf("RevokedShare.revokeReason는 RevokeReason를 참조해야 한다: %+v", prop)
	}
	for _, f := range []string{"shareId", "sharer", "revokedAt", "revokeReason"} {
		if revoked.Value.Properties[f] == nil {
			t.Errorf("RevokedShare.%s 없음", f)
		}
	}
}

// Q-213, Q-212, EP-65: 승인 결과(outcome), 사용 불가 카테고리(unavailableCategoryIds), 대기 건수가 명세에 있다.
func TestOpenAPI_BE32_ApprovalAndOverviewFields(t *testing.T) {
	doc := loadSpec(t)

	outcome, ok := enumOf(doc, "ShareApprovalOutcome")
	if !ok {
		t.Fatal("components.schemas.ShareApprovalOutcome(enum)가 없다")
	}
	compareSets(t, "outcome", map[string]bool{"CREATED": true, "SCOPE_REPLACED": true}, outcome)

	props := func(name string) openapi3.Schemas {
		s := doc.Components.Schemas[name]
		if s == nil || s.Value == nil {
			t.Fatalf("components.schemas.%s가 없다", name)
		}
		return s.Value.Properties
	}
	for name, fields := range map[string][]string{
		"ShareApproval":            {"shareId", "outcome", "scope"},
		"ShareOverview":            {"receiving", "giving", "revoked"},
		"Problem":                  {"unavailableCategoryIds"},
		"PendingShareRequestCount": {"pendingCount"},
		"ReceivedShareRequest":     {"requester", "expiresSoon", "currentScope"},
	} {
		p := props(name)
		for _, f := range fields {
			if p[f] == nil {
				t.Errorf("%s.%s 없음", name, f)
			}
		}
	}

	// EP-65의 409는 SHARE_CATEGORY_UNAVAILABLE을 선언한다.
	op := findOperation(doc, "POST", "/share-requests/{shareRequestId}/approval")
	if op == nil {
		t.Fatal("EP-65 없음")
	}
	resp := op.Responses.Value("409")
	if resp == nil || resp.Value == nil {
		t.Fatal("EP-65에 409 응답 없음")
	}
	codes, _ := resp.Value.Extensions["x-error-codes"].([]any)
	found := false
	for _, c := range codes {
		if c == "SHARE_CATEGORY_UNAVAILABLE" {
			found = true
		}
	}
	if !found {
		t.Errorf("EP-65 409의 x-error-codes에 SHARE_CATEGORY_UNAVAILABLE 없음: %v", codes)
	}
}
