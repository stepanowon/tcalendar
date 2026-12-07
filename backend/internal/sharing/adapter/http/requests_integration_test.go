//go:build integration

// 공유 요청 HTTP 통합 시험(BE-35). 실제 PostgreSQL, 저장소, 제약 매핑, memberapi.NewFacade(회원 저장소)를 조립해
// 완료 조건을 HTTP로 증명한다: 대상 찾기 404 묶음(AC-51, AC-72), 재요청 409·맞요청 201(AC-53), 취소 409(AC-56, AC-62),
// EP-60·EP-61 합산 11번째 429(Q-224). 시각은 UTC 순간이고 시간대는 이름(America/New_York)으로 명시한다.
package http_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	memberpg "tcalendar/backend/internal/member/adapter/postgres"
	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/platform/httpx"
	sharinghttp "tcalendar/backend/internal/sharing/adapter/http"
	sharingmember "tcalendar/backend/internal/sharing/adapter/member"
	sharingpg "tcalendar/backend/internal/sharing/adapter/postgres"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/testkit"
)

const pwdHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNo"

type intFixture struct {
	*fixture
	ids map[string]uuid.UUID
}

func newIntFixture(t *testing.T) *intFixture {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 Up 실패: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	mapper := db.NewErrorMapper()
	for name, e := range sharingpg.ConstraintErrors() {
		if err := mapper.Register(name, e); err != nil {
			t.Fatal(err)
		}
	}
	tx := db.NewTxManager(pool, mapper)
	facade := memberapi.NewFacade(memberpg.NewMemberRepository(tx))
	clk := clock.NewFixed(t0)
	svc := app.NewRequests(app.RequestsDeps{
		Tx: tx, Requests: sharingpg.NewRequestRepository(tx), Members: sharingmember.NewMembers(facade, facade),
		Zones: sharingmember.NewTimeZones(facade), Clock: clk, CursorKey: app.DeriveCursorKey("test-secret"),
	})

	ids := map[string]uuid.UUID{}
	for _, m := range []struct{ login, name string }{{"jisu_lee", "이지수"}, {"doyun_han", "한도윤"}, {"kim01", "김민호"}} {
		id := uuid.NewV7()
		ids[m.login] = id
		if _, err := pool.Exec(context.Background(), `
INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone, registered_at, activated_at, updated_at)
VALUES ($1, $2, 'ACTIVE', $2 || '@example.com', $3, $4, 'America/New_York', $5, $5, $5)`, id, m.login, m.name, pwdHash, t0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(context.Background(), `INSERT INTO members (id, login_id, status, withdrawn_at, updated_at) VALUES ($1, 'gone_user', 'WITHDRAWN', $2, $2)`, uuid.NewV7(), t0); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `
INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone, registered_at, updated_at)
VALUES ($1, 'wait_user', 'PENDING_VERIFICATION', 'wait@example.com', '대기', $2, 'Asia/Seoul', $3, $3)`, uuid.NewV7(), pwdHash, t0); err != nil {
		t.Fatal(err)
	}

	var n atomic.Int64
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: clk, PublicOrigin: publicOrigin,
		Authenticator: fakeAuth{"Bearer alice": ids["jisu_lee"], "Bearer bob": ids["doyun_han"]},
		NewRequestID:  func() string { return fmt.Sprintf("rid-%d", n.Add(1)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	limiter := httpx.NewRateLimiter(clk, httpx.ShareTargetLimitCapacity, httpx.ShareTargetLimitRefill)
	sharinghttp.NewRequestHandler(svc, limiter).Register(srv.Protected)
	return &intFixture{fixture: &fixture{h: srv.Handler, clk: clk}, ids: ids}
}

func TestShareTargetsIntegration_AC51_AC72_BR30_BR32(t *testing.T) {
	f := newIntFixture(t)
	for _, login := range []string{"kim", "gone_user", "wait_user", "kim01%40example.com", "ghost_x"} {
		problem(t, f.do(http.MethodGet, "/api/v1/share-targets/"+login, ""), 404, "SHARE_TARGET_NOT_FOUND")
	}
	w := f.do(http.MethodGet, "/api/v1/share-targets/kim01", "")
	if w.Code != 200 || decode(t, w)["displayName"] != "김민호" {
		t.Errorf("kim01: %d %s", w.Code, w.Body.String())
	}
	problem(t, f.do(http.MethodGet, "/api/v1/share-targets/jisu_lee", ""), 422, "SELF_SHARE_REQUEST")
}

func TestShareRequestsIntegration_AC53_AC56_AC62_EndToEnd(t *testing.T) {
	f := newIntFixture(t)
	w := f.do(http.MethodPost, "/api/v1/share-requests", createBody("doyun_han", "디자인 마감 일정을 맞추려고 합니다"))
	if w.Code != 201 {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	created := decode(t, w)
	if created["requestedAt"] != "2027-03-10T09:00:00-05:00" || created["expiresAt"] != "2027-03-17T10:00:00-04:00" {
		t.Errorf("시각 = %v / %v", created["requestedAt"], created["expiresAt"])
	}
	problem(t, f.do(http.MethodPost, "/api/v1/share-requests", createBody("doyun_han", "다시")), 409, "SHARE_REQUEST_ALREADY_PENDING")
	if w := f.do(http.MethodPost, "/api/v1/share-requests", createBody("jisu_lee", "맞요청"), "Authorization", "Bearer bob"); w.Code != 201 {
		t.Errorf("B→A: %d %s", w.Code, w.Body.String())
	}

	list := decode(t, f.do(http.MethodGet, "/api/v1/share-requests/sent", ""))
	items := list["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != created["id"] || list["nextCursor"] != nil {
		t.Errorf("보낸 요청 = %v", list)
	}

	path := "/api/v1/share-requests/" + created["id"].(string) + "/cancellation"
	f.clk.Set(time.Date(2027, 3, 17, 14, 0, 0, 0, time.UTC)) // 요청 + 168시간 정각
	problem(t, f.do(http.MethodPost, path, ""), 409, "SHARE_REQUEST_EXPIRED")
	if got := decode(t, f.do(http.MethodGet, "/api/v1/share-requests/sent", ""))["items"].([]any)[0].(map[string]any)["status"]; got != "EXPIRED" {
		t.Errorf("기한 지난 대기 요청 상태 = %v", got)
	}
	f.clk.Set(t0.Add(time.Hour))
	if w := f.do(http.MethodPost, path, ""); w.Code != 200 || decode(t, w)["status"] != "CANCELED" {
		t.Errorf("취소: %d %s", w.Code, w.Body.String())
	}
	problem(t, f.do(http.MethodPost, path, ""), 409, "SHARE_REQUEST_NOT_PENDING")
	problem(t, f.do(http.MethodPost, path, "", "Authorization", "Bearer bob"), 404, "SHARE_REQUEST_NOT_FOUND")
}

func TestRateLimitIntegration_Q224_EleventhRequestWithinAMinuteIs429(t *testing.T) {
	f := newIntFixture(t)
	for i := 1; i <= 10; i++ {
		var w interface{ Result() *http.Response }
		var code int
		if i%2 == 1 {
			rec := f.do(http.MethodGet, "/api/v1/share-targets/kim", "")
			w, code = rec, rec.Code
		} else {
			rec := f.do(http.MethodPost, "/api/v1/share-requests", createBody("kim", strings.Repeat("가", 5)))
			w, code = rec, rec.Code
		}
		_ = w
		if code != http.StatusNotFound {
			t.Fatalf("%d번째 요청: status = %d", i, code)
		}
	}
	rec := f.do(http.MethodGet, "/api/v1/share-targets/kim01", "")
	problem(t, rec, 429, "RATE_LIMITED")
	if rec.Header().Get("Retry-After") == "" {
		t.Error("Retry-After 헤더가 없다")
	}
}
