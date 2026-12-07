package httpx_test

// 세션 ID(sid) 컨텍스트 시험(BE-16, 아키텍처 7.1절, Q-79).
// authMiddleware가 SessionAuthenticator의 sid를 컨텍스트에 싣고 httpx.SessionID가 읽는 동작을 본다.

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"uuid"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/httpx"
)

// sidAuth는 헤더 값 전체를 키로 (회원, sid)를 찾는 httpx.SessionAuthenticator다.
type sidAuth map[string][2]uuid.UUID

func (a sidAuth) AuthenticateSession(_ context.Context, authorization string) (uuid.UUID, uuid.UUID, error) {
	if v, ok := a[authorization]; ok {
		return v[0], v[1], nil
	}
	return uuid.Nil(), uuid.Nil(), httpx.ErrUnauthenticated
}

func (a sidAuth) Authenticate(ctx context.Context, authorization string) (uuid.UUID, error) {
	id, _, err := a.AuthenticateSession(ctx, authorization)
	return id, err
}

// sidProbe는 보호 그룹에서 MemberID와 SessionID를 그대로 알려 준다.
func sidProbe(c *gin.Context) {
	id, idOK := httpx.MemberID(c)
	sid, sidOK := httpx.SessionID(c)
	c.JSON(http.StatusOK, gin.H{"memberId": id.String(), "memberOk": idOK, "sid": sid.String(), "sidOk": sidOK})
}

func TestSessionID_Q79_ContextValue(t *testing.T) {
	member, session := uuid.NewV7(), uuid.NewV7()

	tests := []struct {
		name    string
		auth    httpx.Authenticator
		header  string
		wantSID string
		wantOK  bool
	}{
		{"SessionAuthenticator가 sid를 주면 읽힌다", sidAuth{"Bearer a": {member, session}}, "Bearer a", session.String(), true},
		{"sid가 Nil이면 없는 것으로 본다", sidAuth{"Bearer a": {member, uuid.Nil()}}, "Bearer a", uuid.Nil().String(), false},
		{"SessionAuthenticator가 아닌 인증기는 sid가 없다", fakeAuth{"Bearer a": member}, "Bearer a", uuid.Nil().String(), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, func(o *httpx.Options) { o.Authenticator = tc.auth })
			e.srv.Protected.GET("/sid-probe", sidProbe)

			w := e.get("/api/v1/sid-probe", "Authorization", tc.header)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", w.Code, w.Body.String())
			}
			var body struct {
				MemberID string `json:"memberId"`
				MemberOK bool   `json:"memberOk"`
				SID      string `json:"sid"`
				SIDOK    bool   `json:"sidOk"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.MemberID != member.String() || !body.MemberOK {
				t.Errorf("member = %q ok=%v, want %q", body.MemberID, body.MemberOK, member)
			}
			if body.SIDOK != tc.wantOK || body.SID != tc.wantSID {
				t.Errorf("sid = %q ok=%v, want %q ok=%v", body.SID, body.SIDOK, tc.wantSID, tc.wantOK)
			}
		})
	}

	t.Run("인증 실패는 401이고 핸들러에 닿지 않는다", func(t *testing.T) {
		e := newEnv(t, func(o *httpx.Options) { o.Authenticator = sidAuth{"Bearer a": {member, session}} })
		reached := false
		e.srv.Protected.GET("/sid-probe", func(c *gin.Context) { reached = true; sidProbe(c) })
		for _, header := range []string{"", "Bearer wrong"} {
			var kv []string
			if header != "" {
				kv = []string{"Authorization", header}
			}
			w := e.get("/api/v1/sid-probe", kv...)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("header %q: status = %d", header, w.Code)
			}
		}
		if reached {
			t.Fatal("인증 실패 요청이 핸들러에 닿았다")
		}
	})

	t.Run("보호 그룹 밖(컨텍스트에 값 없음)에서는 false다", func(t *testing.T) {
		e := newEnv(t, nil)
		e.srv.Public.GET("/public-sid", func(c *gin.Context) {
			sid, ok := httpx.SessionID(c)
			c.JSON(http.StatusOK, gin.H{"sid": sid.String(), "ok": ok})
		})
		w := e.get("/api/v1/public-sid")
		var body struct {
			SID string `json:"sid"`
			OK  bool   `json:"ok"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.OK || body.SID != uuid.Nil().String() {
			t.Fatalf("body = %+v", body)
		}
	})
}
