package httpx_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/httpx"
)

type bindDst struct {
	Name string `json:"name"`
	N    int    `json:"n"`
}

func bind(t *testing.T, body, contentType string) (bindDst, error) {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	r := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	c.Request = r
	var dst bindDst
	err := httpx.BindJSON(c, &dst)
	return dst, err
}

func TestBindJSON_Q202_Success(t *testing.T) {
	for _, ct := range []string{"application/json", "application/json; charset=utf-8"} {
		dst, err := bind(t, `{"name":"회의","n":3}`, ct)
		if err != nil {
			t.Fatalf("%s: %v", ct, err)
		}
		if dst.Name != "회의" || dst.N != 3 {
			t.Errorf("dst = %+v", dst)
		}
	}
}

func TestBindJSON_Q202_UnknownFieldsAreIgnored(t *testing.T) {
	dst, err := bind(t, `{"name":"a","extra":{"x":1},"n":2}`, "application/json")
	if err != nil {
		t.Fatal(err)
	}
	if dst.Name != "a" || dst.N != 2 {
		t.Errorf("dst = %+v", dst)
	}
}

func TestBindJSON_Q202_MalformedBranches(t *testing.T) {
	huge := `{"name":"` + strings.Repeat("a", 1<<20) + `"}`
	cases := []struct {
		name, body, contentType string
	}{
		{"1 MiB 초과", huge, "application/json"},
		{"깨진 JSON", `{"name":`, "application/json"},
		{"JSON이 아님", `name=a`, "application/json"},
		{"타입 불일치", `{"n":"three"}`, "application/json"},
		{"빈 본문", ``, "application/json"},
		{"공백 본문", `   `, "application/json"},
		{"Content-Type 없음", `{"name":"a"}`, ""},
		{"Content-Type text/plain", `{"name":"a"}`, "text/plain"},
		{"Content-Type form", `name=a`, "application/x-www-form-urlencoded"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := bind(t, tc.body, tc.contentType)
			if !errors.Is(err, httpx.ErrMalformedRequest) {
				t.Fatalf("err = %v, want ErrMalformedRequest", err)
			}
		})
	}
}

func TestBindJSON_Q202_NoBodyRequest(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/x", http.NoBody)
	c.Request.Header.Set("Content-Type", "application/json")
	var dst bindDst
	if err := httpx.BindJSON(c, &dst); !errors.Is(err, httpx.ErrMalformedRequest) {
		t.Fatalf("err = %v", err)
	}
}

func TestBindJSON_Q202_ErrorBecomes400ProblemThroughWriteError(t *testing.T) {
	e := newEnv(t, nil)
	e.srv.Public.POST("/bind", func(c *gin.Context) {
		var dst bindDst
		if err := httpx.BindJSON(c, &dst); err != nil {
			httpx.WriteError(c, err)
			return
		}
		c.JSON(http.StatusOK, dst)
	})
	r := req(http.MethodPost, "/api/v1/bind", join(csrfOK, []string{"Content-Type", "application/json"})...)
	r.Body = http.NoBody
	w := e.serve(r)
	assertProblem(t, w, http.StatusBadRequest, "MALFORMED_REQUEST", "/api/v1/bind")

	r = httptest.NewRequest(http.MethodPost, "/api/v1/bind", strings.NewReader(`{"name":"ok"}`))
	for i := 0; i+1 < len(csrfOK); i += 2 {
		r.Header.Set(csrfOK[i], csrfOK[i+1])
	}
	r.Header.Set("Content-Type", "application/json")
	w = e.serve(r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ok"`) {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
}
