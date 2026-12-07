package http_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"testing"
	"uuid"

	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
	sharinghttp "tcalendar/backend/internal/sharing/adapter/http"
	"tcalendar/backend/internal/sharing/app"
)

// 받은 요청 핸들러의 서비스 호출 전 실패 경로 시험(BE-36). 인증·경로 ID 검증은 서비스에 닿기 전에 끝난다(DEP-02).
// 서비스 동작은 app 시험과 received_integration_test.go가 증명한다.
func newReceivedFixture(t *testing.T) *fixture {
	t.Helper()
	return newReceivedFixtureWith(t, app.ReceivedDeps{})
}

// failingTx는 트랜잭션 시작 자체가 실패하는 대역이다(DB 장애).
type failingTx struct{}

func (failingTx) InTx(context.Context, func(context.Context) error) error {
	return errors.New("db down")
}

func newReceivedFixtureWith(t *testing.T, deps app.ReceivedDeps) *fixture {
	t.Helper()
	clk := clock.NewFixed(t0)
	var n atomic.Int64
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: clk, PublicOrigin: publicOrigin,
		Authenticator: fakeAuth{"Bearer alice": aliceID},
		NewRequestID:  func() string { return fmt.Sprintf("rid-%d", n.Add(1)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	sharinghttp.NewReceivedHandler(app.NewReceived(deps)).Register(srv.Protected)
	return &fixture{h: srv.Handler, clk: clk}
}

func TestReceivedHTTP_RequireAuthentication(t *testing.T) {
	f := newReceivedFixture(t)
	id := uuid.NewV7().String()
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/share-requests/received"},
		{http.MethodGet, "/api/v1/share-requests/received/count"},
		{http.MethodPost, "/api/v1/share-requests/" + id + "/approval"},
		{http.MethodPost, "/api/v1/share-requests/" + id + "/rejection"},
	} {
		body := ""
		if tc.method == http.MethodPost {
			body = `{"categoryIds":[]}`
		}
		problem(t, f.do(tc.method, tc.path, body, "Authorization", ""), 401, "UNAUTHENTICATED")
	}
}

func TestReceivedHTTP_MalformedRequestIDIs400(t *testing.T) {
	f := newReceivedFixture(t)
	problem(t, f.do(http.MethodPost, "/api/v1/share-requests/not-a-uuid/approval", `{"categoryIds":[]}`), 400, "MALFORMED_REQUEST")
	problem(t, f.do(http.MethodPost, "/api/v1/share-requests/not-a-uuid/rejection", ""), 400, "MALFORMED_REQUEST")
	id := uuid.NewV7().String()
	problem(t, f.do(http.MethodPost, "/api/v1/share-requests/"+id+"/approval", `{"categoryIds":["x"]}`), 400, "MALFORMED_REQUEST")
}

// 서비스가 내부 오류를 돌려주면 목록·건수 모두 500 INTERNAL_ERROR이고 원인을 드러내지 않는다(CODE-07).
func TestReceivedHTTP_ServiceErrorIs500(t *testing.T) {
	f := newReceivedFixtureWith(t, app.ReceivedDeps{Tx: failingTx{}})
	problem(t, f.do(http.MethodGet, "/api/v1/share-requests/received", ""), 500, "INTERNAL_ERROR")
	problem(t, f.do(http.MethodGet, "/api/v1/share-requests/received/count", ""), 500, "INTERNAL_ERROR")
}
