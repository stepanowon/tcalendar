// 카테고리 엔드포인트(EP-30~EP-34, BE-19) HTTP 시험. 실제 CategoryService와 상태를 가진 메모리 저장소를 쓰고,
// 인증은 가짜 Authenticator로 회원 ID를 넣는다. 기대 동작은 API 설계 4.4절, BR-10, BR-12~BR-16, Q-92, Q-94, NFR-24, NFR-26,
// PRD AC-12~AC-17에서 옮겼다.
package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
	schedulehttp "tcalendar/backend/internal/schedule/adapter/http"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
)

const publicOrigin = "https://tcalendar.example"

var (
	t0      = time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	aliceID = uuid.NewV7()
	bobID   = uuid.NewV7()
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

type fakeAuth map[string]uuid.UUID

func (a fakeAuth) Authenticate(_ context.Context, authorization string) (uuid.UUID, error) {
	if id, ok := a[authorization]; ok {
		return id, nil
	}
	return uuid.UUID{}, httpx.ErrUnauthenticated
}

// memRepo는 app.Categories 가운데 서비스가 쓰는 메서드를 상태와 함께 구현한다. 이름 중복은 DB 제약처럼
// 영문 대소문자를 무시하고 자기 행은 제외해 판정한다.
type memRepo struct {
	app.Categories
	rows   []domain.Category
	counts map[uuid.UUID]int
	moved  map[uuid.UUID]int
}

func (m *memRepo) idx(owner, id uuid.UUID) int {
	for i, c := range m.rows {
		if c.ID == id && c.OwnerID == owner {
			return i
		}
	}
	return -1
}

func (m *memRepo) dup(owner, self uuid.UUID, n domain.CategoryName) bool {
	for _, c := range m.rows {
		if c.OwnerID == owner && c.ID != self && c.Name.Key() == n.Key() {
			return true
		}
	}
	return false
}

func (m *memRepo) ListByOwner(_ context.Context, owner uuid.UUID) ([]app.CategorySummary, error) {
	var out []app.CategorySummary
	for _, c := range m.rows { // 기본 먼저, 나머지는 입력 순서
		if c.OwnerID == owner && c.IsDefault {
			out = append(out, app.CategorySummary{Category: c, ScheduleCount: m.counts[c.ID]})
		}
	}
	for _, c := range m.rows {
		if c.OwnerID == owner && !c.IsDefault {
			out = append(out, app.CategorySummary{Category: c, ScheduleCount: m.counts[c.ID]})
		}
	}
	return out, nil
}

func (m *memRepo) Create(_ context.Context, c domain.Category) (domain.Category, error) {
	if m.dup(c.OwnerID, c.ID, c.Name) {
		return domain.Category{}, domain.ErrCategoryNameDuplicate
	}
	m.rows = append(m.rows, c)
	return c, nil
}

func (m *memRepo) get(owner, id uuid.UUID) (domain.Category, error) {
	i := m.idx(owner, id)
	if i < 0 {
		return domain.Category{}, app.ErrNotFound
	}
	return m.rows[i], nil
}

func (m *memRepo) LockForUpdate(_ context.Context, owner, id uuid.UUID) (domain.Category, error) {
	return m.get(owner, id)
}

func (m *memRepo) ByID(_ context.Context, owner, id uuid.UUID) (domain.Category, error) {
	return m.get(owner, id)
}

func (m *memRepo) DefaultByOwner(_ context.Context, owner uuid.UUID) (domain.Category, error) {
	for _, c := range m.rows {
		if c.OwnerID == owner && c.IsDefault {
			return c, nil
		}
	}
	return domain.Category{}, app.ErrNotFound
}

func (m *memRepo) CountSchedules(_ context.Context, _, id uuid.UUID) (int, error) {
	return m.counts[id], nil
}

func (m *memRepo) Rename(_ context.Context, c domain.Category) error {
	i := m.idx(c.OwnerID, c.ID)
	if i < 0 {
		return app.ErrNotFound
	}
	if m.dup(c.OwnerID, c.ID, c.Name) {
		return domain.ErrCategoryNameDuplicate
	}
	m.rows[i] = c
	return nil
}

func (m *memRepo) MoveSchedulesToDefault(_ context.Context, owner, id uuid.UUID, _ time.Time) (int64, error) {
	def, err := m.DefaultByOwner(context.Background(), owner)
	if err != nil {
		return 0, err
	}
	n := m.counts[id]
	m.counts[def.ID] += n
	m.counts[id] = 0
	m.moved[id] = n
	return int64(n), nil
}

func (m *memRepo) Delete(_ context.Context, owner, id uuid.UUID) error {
	i := m.idx(owner, id)
	if i < 0 || m.rows[i].IsDefault {
		return app.ErrNotFound
	}
	m.rows = append(m.rows[:i], m.rows[i+1:]...)
	return nil
}

type direct struct{}

func (direct) InTx(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

type countingEvents struct{ n int }

func (e *countingEvents) CategoryDeleted(context.Context, uuid.UUID, uuid.UUID, time.Time) error {
	e.n++
	return nil
}

type shares struct{ res app.ShareImpact }

func (s shares) ForDeletion(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (app.ShareImpact, error) {
	return s.res, nil
}

type fixture struct {
	h      http.Handler
	repo   *memRepo
	events *countingEvents
	def    domain.Category // alice의 기본
	work   domain.Category // alice의 Work (일정 3건)
	theirs domain.Category // bob의 Theirs
}

func cat(t *testing.T, owner uuid.UUID, name string, isDefault bool) domain.Category {
	t.Helper()
	n, err := domain.NewCategoryName(name)
	if err != nil {
		t.Fatal(err)
	}
	return domain.Category{ID: uuid.NewV7(), OwnerID: owner, Name: n, IsDefault: isDefault, CreatedAt: t0, UpdatedAt: t0}
}

func newFixture(t *testing.T, sh app.CategoryShareImpacts) *fixture {
	t.Helper()
	f := &fixture{events: &countingEvents{}}
	f.def = cat(t, aliceID, "기본", true)
	f.work = cat(t, aliceID, "Work", false)
	f.theirs = cat(t, bobID, "Theirs", false)
	bobDef := cat(t, bobID, "기본", true)
	f.repo = &memRepo{
		rows:   []domain.Category{f.work, f.def, f.theirs, bobDef},
		counts: map[uuid.UUID]int{f.work.ID: 3, f.def.ID: 1},
		moved:  map[uuid.UUID]int{},
	}
	svc := app.NewCategories(app.CategoriesDeps{
		Tx: direct{}, Categories: f.repo, Shares: sh, Events: f.events, Clock: clock.NewFixed(t0),
	})
	var n atomic.Int64
	srv, err := httpx.NewServer(httpx.Options{
		Logger:        slog.New(slog.DiscardHandler),
		Clock:         clock.NewFixed(t0),
		PublicOrigin:  publicOrigin,
		Authenticator: fakeAuth{"Bearer alice": aliceID, "Bearer bob": bobID},
		NewRequestID:  func() string { return fmt.Sprintf("rid-%d", n.Add(1)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	schedulehttp.NewCategoryHandler(svc).Register(srv.Protected)
	f.h = srv.Handler
	return f
}

// do는 alice(기본)나 지정한 토큰으로 요청한다. 변경 메서드에는 CSRF 헤더를 붙인다.
func (f *fixture) do(method, path, body string, hdr ...string) *httptest.ResponseRecorder {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("Authorization", "Bearer alice")
	if method != http.MethodGet {
		r.Header.Set("Origin", publicOrigin)
		r.Header.Set("X-TCalendar-CSRF", "1")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i+1] == "" {
			r.Header.Del(hdr[i])
		} else {
			r.Header.Set(hdr[i], hdr[i+1])
		}
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

func nameBody(name string) string {
	b, _ := json.Marshal(map[string]string{"name": name})
	return string(b)
}

type problemBody struct {
	Type      string `json:"type"`
	Status    int    `json:"status"`
	Code      string `json:"code"`
	Instance  string `json:"instance"`
	RequestID string `json:"requestId"`
	Errors    []struct {
		Field  string         `json:"field"`
		Code   string         `json:"code"`
		Params map[string]any `json:"params"`
	} `json:"errors"`
}

func problem(t *testing.T, w *httptest.ResponseRecorder, status int, code string) problemBody {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", w.Code, status, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	var p problemBody
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatalf("본문이 JSON이 아니다: %q", w.Body.String())
	}
	if p.Code != code || p.Status != status || p.Type != "urn:tcalendar:error:"+code {
		t.Errorf("problem = %+v, want code %s status %d", p, code, status)
	}
	return p
}

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("본문이 JSON이 아니다: %q", w.Body.String())
	}
	return m
}

func TestCategoryHTTP_AC12_BR10_DefaultCategoryProtected(t *testing.T) {
	f := newFixture(t, nil)
	base := "/api/v1/categories/" + f.def.ID.String()
	for _, tc := range []struct{ name, method, path, body string }{
		{"PATCH", http.MethodPatch, base, nameBody("새 이름")},
		{"DELETE", http.MethodDelete, base, ""},
		{"deletion-impact", http.MethodGet, base + "/deletion-impact", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := f.do(tc.method, tc.path, tc.body)
			p := problem(t, w, http.StatusUnprocessableEntity, "DEFAULT_CATEGORY_PROTECTED")
			if p.Instance != tc.path {
				t.Errorf("instance = %q", p.Instance)
			}
		})
	}
	if f.events.n != 0 || f.repo.rows[1].Name.String() != "기본" {
		t.Error("기본 카테고리가 바뀌었거나 이벤트가 발행되었다")
	}
}

func TestCategoryHTTP_AC14_BR13_NameValidation(t *testing.T) {
	tests := []struct {
		name, body, wantCode string // wantCode "" = 통과
	}{
		{"20자 통과", nameBody(strings.Repeat("가", 20)), ""},
		{"21자", nameBody(strings.Repeat("가", 21)), "LENGTH_OUT_OF_RANGE"},
		{"공백만", nameBody("  \t "), "REQUIRED"},
		{"빈 문자열", nameBody(""), "REQUIRED"},
		{"name 필드 없음", `{}`, "REQUIRED"},
	}
	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		for _, tc := range tests {
			t.Run(method+" "+tc.name, func(t *testing.T) {
				ff := newFixture(t, nil)
				path := "/api/v1/categories"
				if method == http.MethodPatch {
					path = "/api/v1/categories/" + ff.work.ID.String()
				}
				w := ff.do(method, path, tc.body)
				if tc.wantCode == "" {
					want := http.StatusCreated
					if method == http.MethodPatch {
						want = http.StatusOK
					}
					if w.Code != want {
						t.Fatalf("status = %d, want %d (%s)", w.Code, want, w.Body.String())
					}
					if got := decode(t, w)["name"]; got != strings.Repeat("가", 20) {
						t.Errorf("name = %v", got)
					}
					return
				}
				p := problem(t, w, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
				if len(p.Errors) != 1 || p.Errors[0].Field != "name" || p.Errors[0].Code != tc.wantCode {
					t.Fatalf("errors = %+v", p.Errors)
				}
				if tc.wantCode == "LENGTH_OUT_OF_RANGE" {
					min, max := p.Errors[0].Params["min"], p.Errors[0].Params["max"]
					if min != float64(1) || max != float64(20) {
						t.Errorf("params = %v, want min 1 max 20", p.Errors[0].Params)
					}
				}
			})
		}
	}
}

func TestCategoryHTTP_AC14_BR14_DuplicateAndSelfCaseChange(t *testing.T) {
	f := newFixture(t, nil)
	workPath := "/api/v1/categories/" + f.work.ID.String()

	problem(t, f.do(http.MethodPost, "/api/v1/categories", nameBody("기본")), http.StatusConflict, "CATEGORY_NAME_DUPLICATE")
	problem(t, f.do(http.MethodPost, "/api/v1/categories", nameBody("WORK")), http.StatusConflict, "CATEGORY_NAME_DUPLICATE")
	home := decode(t, f.do(http.MethodPost, "/api/v1/categories", nameBody("Home")))
	homePath := "/api/v1/categories/" + home["id"].(string)
	problem(t, f.do(http.MethodPatch, homePath, nameBody("work")), http.StatusConflict, "CATEGORY_NAME_DUPLICATE")

	w := f.do(http.MethodPatch, workPath, nameBody("WORK"))
	if w.Code != http.StatusOK {
		t.Fatalf("자기 이름의 대소문자 변경 = %d (%s), want 200", w.Code, w.Body.String())
	}
	if got := decode(t, w); got["name"] != "WORK" || got["initial"] != "W" {
		t.Errorf("body = %v", got)
	}
}

func TestCategoryHTTP_NFR26_Q94_ForeignAndMissingAreIdentical404(t *testing.T) {
	f := newFixture(t, nil)
	missing := uuid.NewV7()
	cases := []struct {
		name, method, suffix, body string
	}{
		{"PATCH", http.MethodPatch, "", nameBody("탈취")},
		{"DELETE", http.MethodDelete, "", ""},
		{"deletion-impact", http.MethodGet, "/deletion-impact", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			foreignPath := "/api/v1/categories/" + f.theirs.ID.String() + tc.suffix
			missingPath := "/api/v1/categories/" + missing.String() + tc.suffix
			wf := f.do(tc.method, foreignPath, tc.body)
			wm := f.do(tc.method, missingPath, tc.body)
			pf := problem(t, wf, http.StatusNotFound, "CATEGORY_NOT_FOUND")
			pm := problem(t, wm, http.StatusNotFound, "CATEGORY_NOT_FOUND")
			if pf.Instance != foreignPath || pm.Instance != missingPath {
				t.Errorf("instance = %q / %q", pf.Instance, pm.Instance)
			}
			// requestId(요청마다 다름)와 instance(요청 경로의 ID만 다름)를 빼면 본문이 같아야 한다.
			norm := func(w *httptest.ResponseRecorder) map[string]any {
				m := decode(t, w)
				delete(m, "requestId")
				delete(m, "instance")
				return m
			}
			if !reflect.DeepEqual(norm(wf), norm(wm)) {
				t.Errorf("남의 것과 없는 것의 본문이 다르다:\n%s\n%s", wf.Body.String(), wm.Body.String())
			}
			if pf.RequestID == pm.RequestID {
				t.Error("요청마다 requestId가 달라야 한다")
			}
			if strings.Contains(wf.Body.String(), f.theirs.ID.String()+"\"") && strings.Contains(wf.Body.String(), "Theirs") {
				t.Error("본문에 남의 카테고리 정보가 있다")
			}
		})
	}
	if f.repo.rows[2].Name.String() != "Theirs" || f.events.n != 0 {
		t.Error("남의 카테고리가 바뀌었다")
	}
}

func TestCategoryHTTP_Q94_MalformedCategoryIDIs400(t *testing.T) {
	f := newFixture(t, nil)
	for _, tc := range []struct{ method, suffix, body string }{
		{http.MethodPatch, "", nameBody("x")},
		{http.MethodDelete, "", ""},
		{http.MethodGet, "/deletion-impact", ""},
	} {
		t.Run(tc.method+tc.suffix, func(t *testing.T) {
			problem(t, f.do(tc.method, "/api/v1/categories/not-a-uuid"+tc.suffix, tc.body), http.StatusBadRequest, "MALFORMED_REQUEST")
		})
	}
}

func TestCategoryHTTP_EP31_EP32_MalformedBodyIs400(t *testing.T) {
	f := newFixture(t, nil)
	workPath := "/api/v1/categories/" + f.work.ID.String()
	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		path := "/api/v1/categories"
		if method == http.MethodPatch {
			path = workPath
		}
		t.Run(method+" 깨진 JSON", func(t *testing.T) {
			problem(t, f.do(method, path, `{"name":`), http.StatusBadRequest, "MALFORMED_REQUEST")
		})
		t.Run(method+" 본문 없음", func(t *testing.T) {
			problem(t, f.do(method, path, ""), http.StatusBadRequest, "MALFORMED_REQUEST")
		})
		t.Run(method+" 이름이 문자열이 아님", func(t *testing.T) {
			problem(t, f.do(method, path, `{"name":5}`), http.StatusBadRequest, "MALFORMED_REQUEST")
		})
	}
}

func TestCategoryHTTP_EP30_List_ShapeAndDefaultFirst(t *testing.T) {
	f := newFixture(t, nil) // 저장소에는 Work가 기본보다 앞에 있다
	w := f.do(http.MethodGet, "/api/v1/categories", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q", ct)
	}
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Request-Id") == "" {
		t.Errorf("공통 헤더 누락: %v", w.Header())
	}
	body := decode(t, w)
	if len(body) != 1 {
		t.Errorf("최상위 키 = %v, want items만", body)
	}
	items, ok := body["items"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("items = %v", body["items"])
	}
	first, second := items[0].(map[string]any), items[1].(map[string]any)
	wantKeys := []string{"id", "name", "initial", "isDefault", "scheduleCount"}
	for _, m := range []map[string]any{first, second} {
		if len(m) != len(wantKeys) {
			t.Errorf("항목 키 = %v, want %v", m, wantKeys)
		}
		for _, k := range wantKeys {
			if _, ok := m[k]; !ok {
				t.Errorf("키 %q 없음: %v", k, m)
			}
		}
	}
	if first["id"] != f.def.ID.String() || first["name"] != "기본" || first["initial"] != "기" ||
		first["isDefault"] != true || first["scheduleCount"] != float64(1) {
		t.Errorf("first = %v", first)
	}
	if second["id"] != f.work.ID.String() || second["name"] != "Work" || second["initial"] != "W" ||
		second["isDefault"] != false || second["scheduleCount"] != float64(3) {
		t.Errorf("second = %v", second)
	}
}

func TestCategoryHTTP_EP30_List_EmptyIsArrayNotNull(t *testing.T) {
	f := newFixture(t, nil)
	f.repo.rows = nil
	w := f.do(http.MethodGet, "/api/v1/categories", "")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"items":[]}` {
		t.Errorf("%d %s, want {\"items\":[]}", w.Code, w.Body.String())
	}
}

func TestCategoryHTTP_EP31_Create_201WithLocation(t *testing.T) {
	f := newFixture(t, nil)
	w := f.do(http.MethodPost, "/api/v1/categories", nameBody("  운동 "))
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d (%s)", w.Code, w.Body.String())
	}
	body := decode(t, w)
	id, _ := body["id"].(string)
	if _, err := uuid.Parse(id); err != nil {
		t.Fatalf("id = %v", body["id"])
	}
	if got := w.Header().Get("Location"); got != "/api/v1/categories/"+id {
		t.Errorf("Location = %q", got)
	}
	if body["name"] != "운동" || body["initial"] != "운" || body["isDefault"] != false || body["scheduleCount"] != float64(0) {
		t.Errorf("body = %v", body)
	}
	// 만든 카테고리가 목록에 보인다.
	items := decode(t, f.do(http.MethodGet, "/api/v1/categories", ""))["items"].([]any)
	if len(items) != 3 {
		t.Errorf("목록 = %d건, want 3", len(items))
	}
}

func TestCategoryHTTP_EP32_Rename_200Body(t *testing.T) {
	f := newFixture(t, nil)
	w := f.do(http.MethodPatch, "/api/v1/categories/"+f.work.ID.String(), nameBody("업무"))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", w.Code, w.Body.String())
	}
	got := decode(t, w)
	if got["id"] != f.work.ID.String() || got["name"] != "업무" || got["initial"] != "업" ||
		got["isDefault"] != false || got["scheduleCount"] != float64(3) {
		t.Errorf("body = %v", got)
	}
}

func TestCategoryHTTP_EP34_AC16_Delete_204AndSchedulesMoved(t *testing.T) {
	f := newFixture(t, nil)
	w := f.do(http.MethodDelete, "/api/v1/categories/"+f.work.ID.String(), "")
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Fatalf("status = %d, body %q, want 204 빈 본문", w.Code, w.Body.String())
	}
	if f.events.n != 1 || f.repo.moved[f.work.ID] != 3 || f.repo.counts[f.def.ID] != 4 {
		t.Errorf("이벤트 %d회, 이동 %d건, 기본 일정 %d건", f.events.n, f.repo.moved[f.work.ID], f.repo.counts[f.def.ID])
	}
	// 같은 요청을 다시 보내면 이미 없으므로 404다.
	problem(t, f.do(http.MethodDelete, "/api/v1/categories/"+f.work.ID.String(), ""), http.StatusNotFound, "CATEGORY_NOT_FOUND")
}

func TestCategoryHTTP_EP33_Q92_DeletionImpact_ShapeWithEmptyArrays(t *testing.T) {
	f := newFixture(t, nil)
	w := f.do(http.MethodGet, "/api/v1/categories/"+f.work.ID.String()+"/deletion-impact", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", w.Code, w.Body.String())
	}
	raw := w.Body.String()
	for _, want := range []string{`"shareImpacts":[]`, `"defaultCategorySharedWith":[]`} {
		if !strings.Contains(raw, want) {
			t.Errorf("본문에 %s가 있어야 한다(null 금지): %s", want, raw)
		}
	}
	body := decode(t, w)
	if len(body) != 5 {
		t.Errorf("키 = %v, want categoryId, name, movedScheduleCount, shareImpacts, defaultCategorySharedWith", body)
	}
	if body["categoryId"] != f.work.ID.String() || body["name"] != "Work" || body["movedScheduleCount"] != float64(3) {
		t.Errorf("body = %v", body)
	}
	if f.events.n != 0 || len(f.repo.rows) != 4 {
		t.Error("영향 조회가 상태를 바꿨다")
	}
}

func TestCategoryHTTP_EP33_AC17_DeletionImpact_MapsShareImpacts(t *testing.T) {
	lina, linaID := "리나", "lina01"
	shareID, defID := uuid.NewV7(), uuid.NewV7()
	f := newFixture(t, shares{app.ShareImpact{
		ShareImpacts: []app.CategoryShareImpact{
			{ShareID: shareID, Requester: app.MemberRef{DisplayName: &lina, LoginID: &linaID}, Result: app.ShareImpactScopeReduced,
				RemainingScope: []app.CategoryRef{{ID: defID, Name: "기본", Initial: "기"}}},
			{ShareID: uuid.NewV7(), Requester: app.MemberRef{Withdrawn: true}, Result: app.ShareImpactRevoked}, // 남은 범위 nil
		},
		DefaultCategorySharedWith: []app.MemberRef{{DisplayName: &lina, LoginID: &linaID}},
	}})
	w := f.do(http.MethodGet, "/api/v1/categories/"+f.work.ID.String()+"/deletion-impact", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", w.Code, w.Body.String())
	}
	body := decode(t, w)
	imps := body["shareImpacts"].([]any)
	if len(imps) != 2 {
		t.Fatalf("shareImpacts = %v", imps)
	}
	a := imps[0].(map[string]any)
	req := a["requester"].(map[string]any)
	scope := a["remainingScope"].([]any)[0].(map[string]any)
	if a["shareId"] != shareID.String() || a["result"] != "SCOPE_REDUCED" ||
		req["displayName"] != "리나" || req["loginId"] != "lina01" || req["withdrawn"] != false ||
		scope["id"] != defID.String() || scope["name"] != "기본" || scope["initial"] != "기" {
		t.Errorf("shareImpacts[0] = %v", a)
	}
	b := imps[1].(map[string]any)
	breq := b["requester"].(map[string]any)
	if b["result"] != "REVOKED" || breq["withdrawn"] != true || breq["displayName"] != nil {
		t.Errorf("shareImpacts[1] = %v", b)
	}
	if rs, ok := b["remainingScope"].([]any); !ok || len(rs) != 0 {
		t.Errorf("remainingScope = %v, want []", b["remainingScope"])
	}
	shared := body["defaultCategorySharedWith"].([]any)
	if len(shared) != 1 || shared[0].(map[string]any)["displayName"] != "리나" {
		t.Errorf("defaultCategorySharedWith = %v", shared)
	}
}

func TestCategoryHTTP_NFR24_ChangingRequestsWithoutCSRFHeaderAre403(t *testing.T) {
	f := newFixture(t, nil)
	workPath := "/api/v1/categories/" + f.work.ID.String()
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/v1/categories", nameBody("새")},
		{http.MethodPatch, workPath, nameBody("새")},
		{http.MethodDelete, workPath, ""},
	} {
		t.Run(tc.method+" X-TCalendar-CSRF 없음", func(t *testing.T) {
			problem(t, f.do(tc.method, tc.path, tc.body, "X-TCalendar-CSRF", ""), http.StatusForbidden, "CSRF_REJECTED")
		})
		t.Run(tc.method+" Origin 없음", func(t *testing.T) {
			problem(t, f.do(tc.method, tc.path, tc.body, "Origin", ""), http.StatusForbidden, "CSRF_REJECTED")
		})
	}
	if len(f.repo.rows) != 4 || f.events.n != 0 || f.repo.rows[0].Name.String() != "Work" {
		t.Error("CSRF 거부된 요청이 상태를 바꿨다")
	}
}

func TestCategoryHTTP_PR06_UnauthenticatedIs401(t *testing.T) {
	f := newFixture(t, nil)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/categories"},
		{http.MethodPost, "/api/v1/categories"},
		{http.MethodPatch, "/api/v1/categories/" + f.work.ID.String()},
		{http.MethodGet, "/api/v1/categories/" + f.work.ID.String() + "/deletion-impact"},
		{http.MethodDelete, "/api/v1/categories/" + f.work.ID.String()},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			problem(t, f.do(tc.method, tc.path, "", "Authorization", ""), http.StatusUnauthorized, "UNAUTHENTICATED")
		})
	}
}

// 인증 미들웨어 밖에 잘못 등록되어도 회원 ID가 없으면 401로 닫힌다.
func TestCategoryHTTP_PR06_HandlerWithoutMemberIDFailsClosed(t *testing.T) {
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: clock.NewFixed(t0), PublicOrigin: publicOrigin,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := app.NewCategories(app.CategoriesDeps{Tx: direct{}, Categories: &memRepo{}, Events: &countingEvents{}, Clock: clock.NewFixed(t0)})
	schedulehttp.NewCategoryHandler(svc).Register(srv.Public)
	id := uuid.NewV7().String()
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/categories", ""},
		{http.MethodPost, "/api/v1/categories", nameBody("x")},
		{http.MethodPatch, "/api/v1/categories/" + id, nameBody("x")},
		{http.MethodGet, "/api/v1/categories/" + id + "/deletion-impact", ""},
		{http.MethodDelete, "/api/v1/categories/" + id, ""},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			var r *http.Request
			if tc.body == "" {
				r = httptest.NewRequest(tc.method, tc.path, nil)
			} else {
				r = httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
				r.Header.Set("Content-Type", "application/json")
			}
			if tc.method != http.MethodGet {
				r.Header.Set("Origin", publicOrigin)
				r.Header.Set("X-TCalendar-CSRF", "1")
			}
			w := httptest.NewRecorder()
			srv.Handler.ServeHTTP(w, r)
			problem(t, w, http.StatusUnauthorized, "UNAUTHENTICATED")
		})
	}
}
