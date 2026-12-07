//go:build integration

// 공유 관계 HTTP 통합 시험(BE-37). 실제 PostgreSQL과 저장소·파사드를 조립해 EP-70~EP-72를 HTTP로 증명한다:
// 조회(AC-63), 취소 204 → 두 번째 409(AC-64), 요청자가 아닌 회원의 해제 404(AC-65). 시각은 UTC 순간이고 시간대는 이름으로 명시한다.
package http_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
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
	"tcalendar/backend/internal/sharing/domain"
	"tcalendar/backend/internal/testkit"
)

func TestSharesIntegration_AC63_AC64_AC65_EndToEnd(t *testing.T) {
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
	shares := sharingpg.NewShareRepository(tx)
	svc := app.NewShares(app.SharesDeps{
		Tx: tx, Shares: shares, Members: sharingmember.NewMembers(facade, facade),
		Categories: sharingschedule.NewCategories(schedulepg.NewCategoryFacade(schedulepg.NewCategoryRepository(tx))),
		Zones:      sharingmember.NewTimeZones(facade), Clock: clk,
	})

	ids := map[string]uuid.UUID{}
	for _, m := range []struct{ login, name, zone string }{
		{"jisu_lee", "지수", "America/New_York"}, {"minho_kim", "김민호", "Asia/Seoul"}, {"sujin_park", "박수진", "Asia/Seoul"},
	} {
		id := uuid.NewV7()
		ids[m.login] = id
		if _, err := pool.Exec(context.Background(), `
INSERT INTO members (id, login_id, status, email, display_name, password_hash, time_zone, registered_at, activated_at, updated_at)
VALUES ($1, $2, 'ACTIVE', $2 || '@example.com', $3, $4, $5, $6, $6, $6)`, id, m.login, m.name, pwdHash, m.zone, t0); err != nil {
			t.Fatal(err)
		}
	}
	a, b, c := ids["jisu_lee"], ids["minho_kim"], ids["sujin_park"]
	mkShare := func(sharer uuid.UUID, name string) domain.Share {
		cat := uuid.NewV7()
		if _, err := pool.Exec(context.Background(), `INSERT INTO categories (id, owner_id, name, is_default, created_at, updated_at) VALUES ($1, $2, $3, false, $4, $4)`,
			cat, sharer, name, t0.Add(-100*24*time.Hour)); err != nil {
			t.Fatal(err)
		}
		scope, err := domain.NewShareScope([]uuid.UUID{cat})
		if err != nil {
			t.Fatal(err)
		}
		s, err := domain.NewShare(uuid.NewV7(), a, sharer, scope, t0.Add(-72*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.InTx(context.Background(), func(ctx context.Context) error { return shares.Create(ctx, s) }); err != nil {
			t.Fatal(err)
		}
		return s
	}
	shB, shC := mkShare(b, "출장"), mkShare(c, "업무")

	var n atomic.Int64
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: clk, PublicOrigin: publicOrigin,
		Authenticator: fakeAuth{"Bearer alice": a, "Bearer kim": b, "Bearer park": c},
		NewRequestID:  func() string { return fmt.Sprintf("rid-%d", n.Add(1)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	sharinghttp.NewShareHandler(svc).Register(srv.Protected)
	f := &fixture{h: srv.Handler, clk: clk}

	// 공유자 C가 취소하면(AC-64) 앨리스의 조회에는 B가 공유 중, C가 철회됨으로 나온다(AC-63).
	cancel := "/api/v1/shares/" + shC.ID.String() + "/cancellation"
	problem(t, f.do(http.MethodPost, cancel, "", "Authorization", "Bearer alice"), 404, "SHARE_NOT_FOUND")
	if w := f.do(http.MethodPost, cancel, "", "Authorization", "Bearer park"); w.Code != 204 {
		t.Fatalf("취소: %d %s", w.Code, w.Body.String())
	}
	problem(t, f.do(http.MethodPost, cancel, "", "Authorization", "Bearer park"), 409, "SHARE_ALREADY_REVOKED")

	body := decode(t, f.do(http.MethodGet, "/api/v1/shares", ""))
	recv, revoked := body["receiving"].([]any), body["revoked"].([]any)
	if len(recv) != 1 || asMap(t, recv[0])["shareId"] != shB.ID.String() || len(asMap(t, recv[0])["scope"].([]any)) != 1 {
		t.Errorf("receiving = %v", recv)
	}
	if len(revoked) != 1 {
		t.Fatalf("revoked = %v", revoked)
	}
	rv := asMap(t, revoked[0])
	if rv["shareId"] != shC.ID.String() || rv["revokeReason"] != "SHARER_CANCELED" || rv["revokedAt"] != "2027-03-10T09:00:00-05:00" ||
		asMap(t, rv["sharer"])["displayName"] != "박수진" {
		t.Errorf("revoked[0] = %v", rv)
	}

	clk.Advance(time.Hour) // 해제가 취소보다 최신이다
	// 요청자가 아닌 회원의 해제는 404, 요청자의 해제는 204다(AC-65).
	release := "/api/v1/shares/" + shB.ID.String() + "/release"
	problem(t, f.do(http.MethodPost, release, "", "Authorization", "Bearer kim"), 404, "SHARE_NOT_FOUND")
	if w := f.do(http.MethodPost, release, "", "Authorization", "Bearer alice"); w.Code != 204 {
		t.Fatalf("해제: %d %s", w.Code, w.Body.String())
	}
	body = decode(t, f.do(http.MethodGet, "/api/v1/shares", ""))
	if len(body["receiving"].([]any)) != 0 || len(body["revoked"].([]any)) != 2 {
		t.Errorf("해제 뒤 = %v", body)
	}
	if got := asMap(t, body["revoked"].([]any)[0])["revokeReason"]; got != "REQUESTER_RELEASED" {
		t.Errorf("최신 철회 사유 = %v", got)
	}
}
