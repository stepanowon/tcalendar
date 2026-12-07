// 공유 관계 조회·공유 취소·공유 해제 HTTP 시험(EP-70~EP-72, BE-37). 실제 ShareService와 메모리 저장소를 쓰고 인증은 가짜다.
// 기대 동작은 API 설계 EP-70~EP-72(Q-89, Q-94, Q-174, Q-213), contract/openapi/openapi.yaml, 도메인 BR-44~BR-46,
// PRD AC-63~AC-65에서 옮겼다. 시각은 UTC 순간이고 시간대는 이름(America/New_York)으로 명시한다.
package http_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
	sharinghttp "tcalendar/backend/internal/sharing/adapter/http"
	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

type shareRepo struct {
	app.Shares
	rows []domain.Share
}

func (r *shareRepo) pick(pred func(domain.Share) bool) []domain.Share {
	var out []domain.Share
	for _, s := range r.rows {
		if pred(s) {
			out = append(out, s)
		}
	}
	return out
}

func (r *shareRepo) ActiveByRequester(_ context.Context, me uuid.UUID) ([]domain.Share, error) {
	return r.pick(func(s domain.Share) bool { return s.RequesterID == me && s.Status == domain.ShareActive }), nil
}

func (r *shareRepo) ActiveBySharer(_ context.Context, me uuid.UUID) ([]domain.Share, error) {
	return r.pick(func(s domain.Share) bool { return s.SharerID == me && s.Status == domain.ShareActive }), nil
}

func (r *shareRepo) RevokedByRequester(_ context.Context, me uuid.UUID) ([]domain.Share, error) {
	out := r.pick(func(s domain.Share) bool { return s.RequesterID == me && s.Status == domain.ShareRevoked })
	slices.SortFunc(out, func(a, b domain.Share) int { return b.RevokedAt.Compare(*a.RevokedAt) })
	return out, nil
}

func (r *shareRepo) lock(pred func(domain.Share) bool) (domain.Share, error) {
	if s := r.pick(pred); len(s) > 0 {
		return s[0], nil
	}
	return domain.Share{}, app.ErrNotFound
}

func (r *shareRepo) LockAsSharer(_ context.Context, me, id uuid.UUID) (domain.Share, error) {
	return r.lock(func(s domain.Share) bool { return s.ID == id && s.SharerID == me })
}

func (r *shareRepo) LockAsRequester(_ context.Context, me, id uuid.UUID) (domain.Share, error) {
	return r.lock(func(s domain.Share) bool { return s.ID == id && s.RequesterID == me })
}

func (r *shareRepo) Revoke(_ context.Context, s domain.Share) error {
	i := slices.IndexFunc(r.rows, func(x domain.Share) bool { return x.ID == s.ID })
	r.rows[i] = s
	return nil
}

type shareCats struct {
	app.SharerCategories
	byOwner map[uuid.UUID][]app.Category
}

func (c shareCats) ListOwned(_ context.Context, owner uuid.UUID) ([]app.Category, error) {
	return c.byOwner[owner], nil
}

type shareLogins map[uuid.UUID]string

func (l shareLogins) LoginIDsOf(context.Context, []uuid.UUID) (map[uuid.UUID]string, error) {
	return l, nil
}

type shareFixture struct {
	*fixture
	repo                  *shareRepo
	catKim, catKim2       uuid.UUID
	recv, giving, c, d, e domain.Share
	cID, dID, eID         uuid.UUID
}

func newShareFixture(t *testing.T) *shareFixture {
	t.Helper()
	clk := clock.NewFixed(t0)
	f := &shareFixture{repo: &shareRepo{}, catKim: uuid.NewV7(), catKim2: uuid.NewV7(), cID: uuid.NewV7(), dID: uuid.NewV7(), eID: uuid.NewV7()}

	mk := func(requester, sharer uuid.UUID, at time.Time, scope ...uuid.UUID) domain.Share {
		sc, err := domain.NewShareScope(scope)
		if err != nil {
			t.Fatal(err)
		}
		s, err := domain.NewShare(uuid.NewV7(), requester, sharer, sc, at)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	revoke := func(s domain.Share, at time.Time, reason domain.RevokeReason) domain.Share {
		if err := s.Revoke(reason, at); err != nil {
			t.Fatal(err)
		}
		return s
	}
	// 앨리스(뉴욕)는 김민호에게서 공유받는 중이고, 철회 기록 3건(C 공유자 취소, D 범위 소진, E 탈퇴)이 있다. 밥에게는 공유 중이다.
	f.recv = mk(aliceID, kim01ID, t0.Add(-24*time.Hour), f.catKim, f.catKim2)
	f.c = revoke(mk(aliceID, f.cID, t0.Add(-96*time.Hour), uuid.NewV7()), time.Date(2027, 3, 2, 1, 0, 0, 0, time.UTC), domain.RevokeSharerCanceled)
	f.d = revoke(mk(aliceID, f.dID, t0.Add(-120*time.Hour), uuid.NewV7()), time.Date(2027, 2, 12, 14, 30, 0, 0, time.UTC), domain.RevokeScopeEmptied)
	f.e = revoke(mk(aliceID, f.eID, t0.Add(-144*time.Hour), uuid.NewV7()), time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC), domain.RevokeMemberWithdrawn)
	aliceCat := uuid.NewV7()
	f.giving = mk(bobID, aliceID, t0.Add(-48*time.Hour), aliceCat)
	f.repo.rows = []domain.Share{f.recv, f.c, f.d, f.e, f.giving}

	members := fakeMembers{names: map[uuid.UUID]app.MemberName{
		aliceID: {DisplayName: "지수"}, bobID: {DisplayName: "밥"}, kim01ID: {DisplayName: "김민호"},
		f.cID: {DisplayName: "박수진"}, f.dID: {DisplayName: "한도윤"}, f.eID: {Withdrawn: true},
	}}
	cats := shareCats{byOwner: map[uuid.UUID][]app.Category{
		kim01ID: {{ID: uuid.NewV7(), Name: "기본", IsDefault: true}, {ID: f.catKim, Name: "출장", Initial: "출"}, {ID: f.catKim2, Name: "교육"}},
		aliceID: {{ID: aliceCat, Name: "개인", Initial: "개"}},
	}}
	svc := app.NewShares(app.SharesDeps{
		Tx: direct{}, Shares: f.repo, Members: members, Categories: cats, Zones: fakeZones{}, Clock: clk,
		LoginIDs: shareLogins{bobID: "bob_b"},
	})
	var n atomic.Int64
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: clk, PublicOrigin: publicOrigin,
		Authenticator: fakeAuth{"Bearer alice": aliceID, "Bearer bob": bobID, "Bearer kim": kim01ID},
		NewRequestID:  func() string { return fmt.Sprintf("rid-%d", n.Add(1)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	sharinghttp.NewShareHandler(svc).Register(srv.Protected)
	f.fixture = &fixture{h: srv.Handler, clk: clk}
	return f
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%v는 객체가 아니다", v)
	}
	return m
}

func TestListSharesHTTP_AC63_BR46_Q213(t *testing.T) {
	f := newShareFixture(t)
	w := f.do(http.MethodGet, "/api/v1/shares", "")
	if w.Code != 200 {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	body := decode(t, w)

	recv := body["receiving"].([]any)
	if len(recv) != 1 {
		t.Fatalf("receiving = %v", recv)
	}
	r := asMap(t, recv[0])
	sharer := asMap(t, r["sharer"])
	if r["shareId"] != f.recv.ID.String() || sharer["displayName"] != "김민호" || sharer["loginId"] != nil || sharer["withdrawn"] != false {
		t.Errorf("receiving[0] = %v", r)
	}
	scope := r["scope"].([]any)
	if len(scope) != 2 || asMap(t, scope[0])["name"] != "출장" || asMap(t, scope[0])["initial"] != nil || asMap(t, scope[1])["name"] != "교육" {
		t.Errorf("scope = %v", scope)
	}

	revoked := body["revoked"].([]any)
	if len(revoked) != 3 {
		t.Fatalf("revoked = %v", revoked)
	}
	c, d, e := asMap(t, revoked[0]), asMap(t, revoked[1]), asMap(t, revoked[2])
	// 서울이 아니라 보는 회원(뉴욕) 오프셋이다. 2027-03-02 01:00Z = 03-01 20:00-05:00, 2027-02-12 14:30Z = 09:30-05:00.
	if c["shareId"] != f.c.ID.String() || c["revokedAt"] != "2027-03-01T20:00:00-05:00" || c["revokeReason"] != "SHARER_CANCELED" ||
		asMap(t, c["sharer"])["displayName"] != "박수진" {
		t.Errorf("C = %v", c)
	}
	if d["revokedAt"] != "2027-02-12T09:30:00-05:00" || d["revokeReason"] != "SCOPE_EMPTIED" {
		t.Errorf("D = %v", d)
	}
	es := asMap(t, e["sharer"])
	if e["revokeReason"] != "MEMBER_WITHDRAWN" || es["displayName"] != nil || es["withdrawn"] != true {
		t.Errorf("E = %v", e)
	}

	giving := body["giving"].([]any)
	if len(giving) != 1 {
		t.Fatalf("giving = %v", giving)
	}
	if req := asMap(t, asMap(t, giving[0])["requester"]); req["displayName"] != "밥" || req["loginId"] != "bob_b" {
		t.Errorf("requester = %v", req)
	}
	// 내 카테고리(giving)는 이니셜을 싣고, 공유받는 범위는 이니셜이 null이다(BR-17, EP-70).
	if gs := asMap(t, asMap(t, giving[0])["scope"].([]any)[0]); gs["name"] != "개인" || gs["initial"] != "개" {
		t.Errorf("giving scope = %v", gs)
	}
}

func TestListSharesHTTP_Q213_SharerHasEmptyRevokedAndEmptyArrays(t *testing.T) {
	f := newShareFixture(t)
	// 밥은 요청자 쪽이 아닌 관계가 없고, 김민호는 공유자로만 있다. 철회 기록 C·D·E는 요청자(앨리스)만 본다.
	for _, who := range []string{"Bearer kim", "Bearer bob"} {
		w := f.do(http.MethodGet, "/api/v1/shares", "", "Authorization", who)
		body := decode(t, w)
		for _, k := range []string{"receiving", "giving", "revoked"} {
			if _, ok := body[k].([]any); !ok {
				t.Errorf("%s %s = %v, 빈 배열이어야 한다", who, k, body[k])
			}
		}
		if n := len(body["revoked"].([]any)); n != 0 {
			t.Errorf("%s revoked %d건", who, n)
		}
	}
	problem(t, f.do(http.MethodGet, "/api/v1/shares", "", "Authorization", "Bearer nobody"), 401, "UNAUTHENTICATED")
}

func TestCancelShareHTTP_AC64_BR44_Q94(t *testing.T) {
	f := newShareFixture(t)
	path := "/api/v1/shares/" + f.recv.ID.String() + "/cancellation"

	// 요청자(앨리스)와 남(밥)은 취소할 수 없고 공유가 있는지도 알 수 없다.
	problem(t, f.do(http.MethodPost, path, ""), 404, "SHARE_NOT_FOUND")
	problem(t, f.do(http.MethodPost, path, "", "Authorization", "Bearer bob"), 404, "SHARE_NOT_FOUND")
	problem(t, f.do(http.MethodPost, "/api/v1/shares/"+uuid.NewV7().String()+"/cancellation", "", "Authorization", "Bearer kim"), 404, "SHARE_NOT_FOUND")
	problem(t, f.do(http.MethodPost, "/api/v1/shares/not-a-uuid/cancellation", "", "Authorization", "Bearer kim"), 400, "MALFORMED_REQUEST")
	problem(t, f.do(http.MethodPost, path, "", "Authorization", "Bearer kim", "X-TCalendar-CSRF", ""), 403, "CSRF_REJECTED")
	if f.repo.rows[0].Status != domain.ShareActive {
		t.Fatal("권한 없는 요청이 철회했다")
	}

	w := f.do(http.MethodPost, path, "", "Authorization", "Bearer kim")
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Fatalf("status = %d body = %q", w.Code, w.Body.String())
	}
	if s := f.repo.rows[0]; s.Status != domain.ShareRevoked || *s.RevokeReason != domain.RevokeSharerCanceled || !s.Scope.IsEmpty() {
		t.Errorf("share = %+v", s)
	}
	problem(t, f.do(http.MethodPost, path, "", "Authorization", "Bearer kim"), 409, "SHARE_ALREADY_REVOKED")

	// 취소된 관계는 요청자 목록에 철회 기록으로 나온다(BR-46).
	revoked := decode(t, f.do(http.MethodGet, "/api/v1/shares", ""))["revoked"].([]any)
	if len(revoked) != 4 || asMap(t, revoked[0])["shareId"] != f.recv.ID.String() {
		t.Errorf("revoked = %v", revoked)
	}
}

func TestReleaseShareHTTP_AC65_BR45_Q94(t *testing.T) {
	f := newShareFixture(t)
	path := "/api/v1/shares/" + f.recv.ID.String() + "/release"

	// 공유자(김민호)와 남(밥)의 해제는 404다(AC-65).
	problem(t, f.do(http.MethodPost, path, "", "Authorization", "Bearer kim"), 404, "SHARE_NOT_FOUND")
	problem(t, f.do(http.MethodPost, path, "", "Authorization", "Bearer bob"), 404, "SHARE_NOT_FOUND")
	if f.repo.rows[0].Status != domain.ShareActive {
		t.Fatal("요청자가 아닌 회원이 해제했다")
	}

	if w := f.do(http.MethodPost, path, ""); w.Code != http.StatusNoContent {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	if s := f.repo.rows[0]; *s.RevokeReason != domain.RevokeRequesterReleased {
		t.Errorf("reason = %v", *s.RevokeReason)
	}
	problem(t, f.do(http.MethodPost, path, ""), 409, "SHARE_ALREADY_REVOKED")
	problem(t, f.do(http.MethodPost, "/api/v1/shares/x/release", ""), 400, "MALFORMED_REQUEST")
}

func TestShareRoutesHTTP_RequireAuthentication(t *testing.T) {
	f := newShareFixture(t)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/shares"},
		{http.MethodPost, "/api/v1/shares/" + uuid.NewV7().String() + "/cancellation"},
		{http.MethodPost, "/api/v1/shares/" + uuid.NewV7().String() + "/release"},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.Header.Set("Origin", publicOrigin)
		r.Header.Set("X-TCalendar-CSRF", "1")
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, r)
		problem(t, w, 401, "UNAUTHENTICATED")
	}
}
