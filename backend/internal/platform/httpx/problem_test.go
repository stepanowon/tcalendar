package httpx_test

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/httpx"
)

// 시험용 오류 타입. 인터페이스 메서드를 필요한 만큼만 구현해 "메서드가 있는지"로 분기하는지 확인한다.
type codedErr struct{ code, kind string }

func (e codedErr) Error() string { return "internal detail of " + e.code }
func (e codedErr) Code() string  { return e.code }
func (e codedErr) Kind() string  { return e.kind }

type fieldErr struct {
	code, field string
	params      map[string]any
}

func (e fieldErr) Error() string          { return "internal field detail " + e.field }
func (e fieldErr) Code() string           { return e.code }
func (e fieldErr) Kind() string           { return "validation" }
func (e fieldErr) Field() string          { return e.field }
func (e fieldErr) Params() map[string]any { return e.params }

type extErr struct {
	codedErr
	ext map[string]any
}

func (e extErr) ProblemExtensions() map[string]any { return e.ext }

type retryErr struct {
	codedErr
	after time.Duration
}

func (e retryErr) RetryAfter() time.Duration { return e.after }

// errorEnv는 이름 붙인 오류를 WriteError로 쓰는 라우트 /api/v1/e/<index>를 등록한다.
type errorCase struct {
	name string
	err  error
}

func errorEnv(t *testing.T, cases []errorCase) *env {
	t.Helper()
	e := newEnv(t, nil)
	for i, tc := range cases {
		e.srv.Public.GET("/e/"+strconv.Itoa(i), func(c *gin.Context) { httpx.WriteError(c, tc.err) })
	}
	return e
}

func TestProblem_Q202_KindMapsToStatus(t *testing.T) {
	kinds := []struct {
		kind   string
		status int
	}{
		{"validation", 422}, {"malformed", 400}, {"unauthenticated", 401}, {"forbidden", 403},
		{"not_found", 404}, {"conflict", 409}, {"rule", 422}, {"rate_limited", 429},
	}
	var cases []errorCase
	for _, k := range kinds {
		cases = append(cases, errorCase{k.kind, codedErr{code: "SOME_CODE", kind: k.kind}})
	}
	cases = append(cases, errorCase{"unknown", codedErr{code: "SOME_CODE", kind: "brand_new_kind"}})
	e := errorEnv(t, cases)

	for i, k := range kinds {
		t.Run(k.kind, func(t *testing.T) {
			path := "/api/v1/e/" + strconv.Itoa(i)
			w := e.get(path)
			assertProblem(t, w, k.status, "SOME_CODE", path)
			if strings.Contains(w.Body.String(), "internal detail") {
				t.Error("body leaks Error() text")
			}
		})
	}
	t.Run("모르는 Kind는 500", func(t *testing.T) {
		path := "/api/v1/e/" + strconv.Itoa(len(kinds))
		w := e.get(path)
		assertProblem(t, w, http.StatusInternalServerError, "", path)
		if strings.Contains(w.Body.String(), "internal detail") {
			t.Error("body leaks Error() text")
		}
	})
}

func TestProblem_Q202_CommonErrors(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"malformed", httpx.ErrMalformedRequest, 400, "MALFORMED_REQUEST"},
		{"unauthenticated", httpx.ErrUnauthenticated, 401, "UNAUTHENTICATED"},
		{"csrf", httpx.ErrCSRFRejected, 403, "CSRF_REJECTED"},
		{"not found", httpx.ErrNotFound, 404, "NOT_FOUND"},
		{"감싼 오류", fmt.Errorf("load schedule: %w", httpx.ErrNotFound), 404, "NOT_FOUND"},
		{"CONCURRENT_MODIFICATION", codedErr{code: "CONCURRENT_MODIFICATION", kind: "conflict"}, 409, "CONCURRENT_MODIFICATION"},
		{"rule", codedErr{code: "DEFAULT_CATEGORY_PROTECTED", kind: "rule"}, 422, "DEFAULT_CATEGORY_PROTECTED"},
	}
	var ec []errorCase
	for _, tc := range cases {
		ec = append(ec, errorCase{tc.name, tc.err})
	}
	e := errorEnv(t, ec)
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := "/api/v1/e/" + strconv.Itoa(i)
			p := assertProblem(t, e.get(path), tc.status, tc.code, path)
			if p.Errors != nil {
				t.Errorf("errors[] must be absent, got %v", p.Errors)
			}
		})
	}
}

func TestProblem_Q202_UnexpectedErrorIs500WithoutInternals(t *testing.T) {
	e := errorEnv(t, []errorCase{
		{"plain", errors.New("pq: password=hunter2 relation \"members\" does not exist")},
		{"wrapped", fmt.Errorf("repo: %w", errors.New("dial tcp 10.1.2.3:5432: refused"))},
	})
	for i, secret := range []string{"hunter2", "10.1.2.3"} {
		path := "/api/v1/e/" + strconv.Itoa(i)
		w := e.get(path)
		p := assertProblem(t, w, http.StatusInternalServerError, "INTERNAL_ERROR", path)
		if strings.Contains(w.Body.String(), secret) || strings.Contains(w.Body.String(), "members") {
			t.Errorf("body leaks internals: %s", w.Body.String())
		}
		if _, has := p.raw["detail"]; has {
			t.Errorf("detail must be absent: %v", p.raw["detail"])
		}
		if p.Errors != nil {
			t.Errorf("errors[] must be absent")
		}
	}
}

func TestProblem_NFR51_FieldErrors(t *testing.T) {
	title := fieldErr{code: "LENGTH_OUT_OF_RANGE", field: "title", params: map[string]any{"min": 1, "max": 100}}
	period := fieldErr{code: "START_AFTER_END", field: "period"}
	until := fieldErr{code: "RECURRENCE_UNTIL_BEFORE_START", field: "recurrence.end.untilDate"}

	e := errorEnv(t, []errorCase{
		{"단일", title},
		{"묶음", errors.Join(title, period, until)},
		{"감싼 묶음", fmt.Errorf("validate: %w", errors.Join(period, title))},
		{"중첩 묶음", errors.Join(errors.Join(until, period), title)},
	})

	t.Run("단일 필드 오류", func(t *testing.T) {
		path := "/api/v1/e/0"
		p := assertProblem(t, e.get(path), http.StatusUnprocessableEntity, "VALIDATION_FAILED", path)
		if len(p.Errors) != 1 {
			t.Fatalf("errors = %+v", p.Errors)
		}
		got := p.Errors[0]
		if got.Field != "title" || got.Code != "LENGTH_OUT_OF_RANGE" {
			t.Errorf("error = %+v", got)
		}
		if got.Params["min"] != float64(1) || got.Params["max"] != float64(100) {
			t.Errorf("params = %v", got.Params)
		}
	})

	check := func(t *testing.T, path string, wantFields []string) {
		t.Helper()
		w := e.get(path)
		p := assertProblem(t, w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", path)
		if len(p.Errors) != len(wantFields) {
			t.Fatalf("errors = %+v, want fields %v", p.Errors, wantFields)
		}
		for i, f := range wantFields {
			if p.Errors[i].Field != f {
				t.Errorf("errors[%d].field = %q, want %q", i, p.Errors[i].Field, f)
			}
		}
		if strings.Contains(w.Body.String(), "internal field detail") {
			t.Error("body leaks Error() text")
		}
		// params가 없는 오류는 params 키가 없다.
		raw, _ := p.raw["errors"].([]any)
		for i, f := range p.Errors {
			m, _ := raw[i].(map[string]any)
			_, has := m["params"]
			if has != (f.Field == "title") {
				t.Errorf("errors[%d] (%s) params presence = %v", i, f.Field, has)
			}
		}
	}
	t.Run("묶음은 순서를 유지한다", func(t *testing.T) {
		check(t, "/api/v1/e/1", []string{"title", "period", "recurrence.end.untilDate"})
	})
	t.Run("감싼 묶음", func(t *testing.T) {
		check(t, "/api/v1/e/2", []string{"period", "title"})
	})
	t.Run("중첩 묶음", func(t *testing.T) {
		check(t, "/api/v1/e/3", []string{"recurrence.end.untilDate", "period", "title"})
	})
}

func TestProblem_Q202_ExtensionsMergeButNeverOverrideStandardFields(t *testing.T) {
	ids := []any{"c1", "c2"}
	e := errorEnv(t, []errorCase{
		{"확장", extErr{
			codedErr: codedErr{code: "SHARE_CATEGORY_UNAVAILABLE", kind: "conflict"},
			ext: map[string]any{
				"unavailableCategoryIds": ids,
				"status":                 200,
				"code":                   "HACKED",
				"type":                   "urn:hacked",
				"title":                  "hacked",
				"instance":               "/hacked",
				"requestId":              "hacked",
			},
		}},
	})
	path := "/api/v1/e/0"
	w := e.get(path)
	p := assertProblem(t, w, http.StatusConflict, "SHARE_CATEGORY_UNAVAILABLE", path)
	got, _ := p.raw["unavailableCategoryIds"].([]any)
	if len(got) != 2 || got[0] != "c1" || got[1] != "c2" {
		t.Errorf("unavailableCategoryIds = %v", p.raw["unavailableCategoryIds"])
	}
	if p.Title == "hacked" || p.Type == "urn:hacked" || p.Instance == "/hacked" || p.RequestID == "hacked" {
		t.Errorf("standard fields overridden: %+v", p)
	}
}

func TestProblem_Q202_RetryAfterFromErrorMethod(t *testing.T) {
	e := errorEnv(t, []errorCase{
		{"LOGIN_LOCKED", retryErr{codedErr{code: "LOGIN_LOCKED", kind: "rate_limited"}, 15 * time.Minute}},
	})
	path := "/api/v1/e/0"
	w := e.get(path)
	p := assertProblem(t, w, http.StatusTooManyRequests, "LOGIN_LOCKED", path)
	if got := w.Header().Get("Retry-After"); got != "900" {
		t.Errorf("Retry-After = %q, want 900", got)
	}
	if p.RetryAfterSeconds == nil || *p.RetryAfterSeconds != 900 {
		t.Errorf("retryAfterSeconds = %v", p.RetryAfterSeconds)
	}
}

func TestProblem_Q202_InstanceExcludesQueryAndRequestIDMatchesHeader(t *testing.T) {
	e := errorEnv(t, []errorCase{{"nf", httpx.ErrNotFound}})
	w := e.get("/api/v1/e/0?email=a%40b.com&token=SECRET")
	p := assertProblem(t, w, http.StatusNotFound, "NOT_FOUND", "/api/v1/e/0")
	if strings.Contains(w.Body.String(), "SECRET") || strings.Contains(w.Body.String(), "a%40b.com") {
		t.Errorf("body contains query: %s", w.Body.String())
	}
	if p.RequestID != "rid-1" {
		t.Errorf("requestId = %q, want rid-1", p.RequestID)
	}
}
