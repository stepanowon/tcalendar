//go:build integration

// 받은 요청 HTTP 통합 시험(BE-36). 실제 PostgreSQL과 저장소·파사드를 조립해 EP-63~EP-66을 HTTP로 증명한다:
// 목록(요청자 이름·식별자·메시지·만료 시각, 보는 회원 시간대 오프셋)·건수, 승인 CREATED·SCOPE_REPLACED(AC-57, AC-58),
// 빈 범위 422(AC-57), 삭제된 카테고리 409와 ID(AC-60), 거절 204 뒤 요청자 목록 REJECTED(AC-61), 남의 요청 404(Q-94).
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
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	sharinghttp "tcalendar/backend/internal/sharing/adapter/http"
	sharingmember "tcalendar/backend/internal/sharing/adapter/member"
	sharingpg "tcalendar/backend/internal/sharing/adapter/postgres"
	sharingschedule "tcalendar/backend/internal/sharing/adapter/schedule"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/testkit"
)

func TestReceivedIntegration_AC57_AC58_AC60_AC61_EndToEnd(t *testing.T) {
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 Up 실패: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	mapper := db.NewErrorMapper()
	for _, table := range []map[string]error{sharingpg.ConstraintErrors(), schedulepg.ConstraintErrors()} {
		for name, e := range table {
			if err := mapper.Register(name, e); err != nil {
				t.Fatal(err)
			}
		}
	}
	tx := db.NewTxManager(pool, mapper)
	facade := memberapi.NewFacade(memberpg.NewMemberRepository(tx))
	clk := clock.NewFixed(t0)
	members := sharingmember.NewMembers(facade, facade)
	reqRepo := sharingpg.NewRequestRepository(tx)
	received := app.NewReceived(app.ReceivedDeps{
		Tx: tx, Requests: reqRepo, Shares: sharingpg.NewShareRepository(tx), Members: members,
		Categories: sharingschedule.NewCategories(schedulepg.NewCategoryFacade(schedulepg.NewCategoryRepository(tx))),
		Zones:      sharingmember.NewTimeZones(facade), LoginIDs: sharingmember.NewLoginIDs(facade), Clock: clk, CursorKey: app.DeriveCursorKey("test-secret"),
	})
	sent := app.NewRequests(app.RequestsDeps{Tx: tx, Requests: reqRepo, Members: members, Zones: sharingmember.NewTimeZones(facade), Clock: clk, CursorKey: app.DeriveCursorKey("test-secret")})

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatalf("SQL 실패: %v", err)
		}
	}
	ids := map[string]uuid.UUID{}
	for _, m := range []struct{ login, name, zone string }{
		{"jisu_lee", "지수", "America/New_York"}, {"minho_kim", "김민호", "Asia/Seoul"}, {"sujin_park", "박수진", "Asia/Seoul"},
	} {
		id := uuid.NewV7()
		ids[m.login] = id
		exec(`
INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone, registered_at, activated_at, updated_at)
VALUES ($1, $2, 'ACTIVE', $2 || '@example.com', $3, $4, $5, $6, $6, $6)`, id, m.login, m.name, pwdHash, m.zone, t0)
	}
	jisu, minho, sujin := ids["jisu_lee"], ids["minho_kim"], ids["sujin_park"]
	work, trip, gone := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	for id, name := range map[uuid.UUID]string{work: "업무", trip: "출장", gone: "지움"} {
		exec(`INSERT INTO categories (id, owner_id, name, is_default, created_at, updated_at) VALUES ($1, $2, $3, false, $4, $4)`, id, jisu, name, t0)
	}
	exec(`DELETE FROM categories WHERE id = $1`, gone)

	var n atomic.Int64
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: clk, PublicOrigin: publicOrigin,
		Authenticator: fakeAuth{"Bearer jisu": jisu, "Bearer minho": minho, "Bearer sujin": sujin},
		NewRequestID:  func() string { return fmt.Sprintf("rid-%d", n.Add(1)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	sharinghttp.NewReceivedHandler(received).Register(srv.Protected)
	f := &fixture{h: srv.Handler, clk: clk}
	as := func(who string) []string { return []string{"Authorization", "Bearer " + who} }
	send := func(from uuid.UUID, msg string) string {
		t.Helper()
		one, err := sent.Send(context.Background(), from, "jisu_lee", msg)
		if err != nil {
			t.Fatal(err)
		}
		return one.Item.ID.String()
	}
	body := func(ids ...uuid.UUID) string {
		parts := make([]string, 0, len(ids))
		for _, id := range ids {
			parts = append(parts, `"`+id.String()+`"`)
		}
		return `{"categoryIds":[` + strings.Join(parts, ",") + `]}`
	}
	base := "/api/v1/share-requests/"

	// 목록·건수: 지수(뉴욕, 3월 10일 14:00Z = 09:00-05:00)가 보는 받은 요청 2건.
	r1 := send(minho, "민호의 부탁")
	clk.Advance(time.Hour)
	r2 := send(sujin, "수진의 부탁")
	w := f.do(http.MethodGet, base+"received/count", "", as("jisu")...)
	if w.Code != 200 || decode(t, w)["pendingCount"] != float64(2) {
		t.Fatalf("건수: %d %s", w.Code, w.Body.String())
	}
	list := decode(t, f.do(http.MethodGet, base+"received", "", as("jisu")...))
	items := list["items"].([]any)
	if len(items) != 2 || list["nextCursor"] != nil || list["meta"].(map[string]any)["timeZone"] != "America/New_York" {
		t.Fatalf("목록 = %v", list)
	}
	first := items[0].(map[string]any)
	req := first["requester"].(map[string]any)
	if first["id"] != r1 || req["displayName"] != "김민호" || req["loginId"] != "minho_kim" || first["message"] != "민호의 부탁" ||
		first["requestedAt"] != "2027-03-10T09:00:00-05:00" || first["expiresAt"] != "2027-03-17T10:00:00-04:00" ||
		first["expiresSoon"] != false || len(first["currentScope"].([]any)) != 0 {
		t.Errorf("첫 항목 = %v", first)
	}
	problem(t, f.do(http.MethodGet, base+"received?cursor=%40%40", "", as("jisu")...), 400, "INVALID_CURSOR")

	// 빈 범위 422, 삭제된 카테고리 409와 ID(AC-60), 처리 전 상태는 그대로.
	p := problem(t, f.do(http.MethodPost, base+r1+"/approval", body(), as("jisu")...), 422, "VALIDATION_FAILED")
	if len(p.Errors) != 1 || p.Errors[0].Field != "categoryIds" || p.Errors[0].Code != "SHARE_SCOPE_EMPTY" {
		t.Errorf("빈 범위 오류 = %+v", p.Errors)
	}
	w = f.do(http.MethodPost, base+r1+"/approval", body(work, gone), as("jisu")...)
	problem(t, w, 409, "SHARE_CATEGORY_UNAVAILABLE")
	if got := decode(t, w)["unavailableCategoryIds"]; fmt.Sprint(got) != fmt.Sprintf("[%s]", gone) {
		t.Errorf("unavailableCategoryIds = %v, 기대 [%s]", got, gone)
	}

	// 승인 CREATED → 같은 요청자의 새 요청 승인 SCOPE_REPLACED(AC-57, AC-58).
	w = f.do(http.MethodPost, base+r1+"/approval", body(work), as("jisu")...)
	ok := decode(t, w)
	if w.Code != 200 || ok["outcome"] != "CREATED" || len(ok["scope"].([]any)) != 1 || ok["scope"].([]any)[0].(map[string]any)["name"] != "업무" {
		t.Fatalf("승인: %d %s", w.Code, w.Body.String())
	}
	problem(t, f.do(http.MethodPost, base+r1+"/approval", body(work), as("jisu")...), 409, "SHARE_REQUEST_NOT_PENDING")
	r3 := send(minho, "범위를 바꾸고 싶어요")
	list = decode(t, f.do(http.MethodGet, base+"received", "", as("jisu")...))
	var cur []any
	for _, it := range list["items"].([]any) {
		if it.(map[string]any)["id"] == r3 {
			cur = it.(map[string]any)["currentScope"].([]any)
		}
	}
	if len(cur) != 1 || cur[0].(map[string]any)["name"] != "업무" {
		t.Errorf("현재 범위 = %v, 기대 {업무}", cur)
	}
	w = f.do(http.MethodPost, base+r3+"/approval", body(trip), as("jisu")...)
	if w.Code != 200 || decode(t, w)["outcome"] != "SCOPE_REPLACED" || decode(t, w)["shareId"] != ok["shareId"] {
		t.Errorf("교체: %d %s", w.Code, w.Body.String())
	}

	// 거절 204(본문 없음) → 요청자 목록 REJECTED(AC-61), 남의 요청은 404.
	problem(t, f.do(http.MethodPost, base+r2+"/rejection", "", as("minho")...), 404, "SHARE_REQUEST_NOT_FOUND")
	if w := f.do(http.MethodPost, base+r2+"/rejection", "", as("jisu")...); w.Code != 204 || w.Body.Len() != 0 {
		t.Fatalf("거절: %d %q", w.Code, w.Body.String())
	}
	problem(t, f.do(http.MethodPost, base+r2+"/rejection", "", as("jisu")...), 409, "SHARE_REQUEST_NOT_PENDING")
	page, err := sent.ListSent(context.Background(), sujin, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].Status != "REJECTED" {
		t.Errorf("요청자 보낸 목록 = %+v, %v, 기대 REJECTED", page.Items, err)
	}
	if w := f.do(http.MethodGet, base+"received/count", "", as("jisu")...); decode(t, w)["pendingCount"] != float64(0) {
		t.Errorf("처리 뒤 건수 = %s", w.Body.String())
	}
}
