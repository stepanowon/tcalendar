//go:build integration

package main

// serve 조립 통합 시험(BE-13, 아키텍처 7.1절, OPS-01, OPS-06, Q-132, Q-272, TEST-04).
// 실제 PostgreSQL과 설정으로 newServer·run을 띄워 EP-01~EP-03을 호출한다.
// 시험 DB 생성이 느려 하나의 최상위 시험이 DB 하나를 공유하고, 하위 시험은 서로 다른 식별자를 쓴다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./cmd/tcalendar/...

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	memberpg "tcalendar/backend/internal/member/adapter/postgres"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/config"
	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/testkit"
)

const (
	svPass = "Passw0rd123"
	svBad  = "Wr0ngPassw0rd"
)

var svNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

type svEnv struct {
	dbURL string
	repos *memberpg.Repositories
	tx    *db.TxManager
	hash  string
}

// newSvEnv는 새 시험 DB를 만들고 migrate 모드로 goose·River 마이그레이션을 적용한다.
func newSvEnv(t *testing.T) *svEnv {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	env := map[string]string{"TC_ENV": "development", "TC_DATABASE_URL": dbURL}
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"migrate"}, lookupFrom(env), &stdout, &stderr); code != 0 {
		t.Fatalf("migrate code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	mapper, err := newErrorMapper()
	if err != nil {
		t.Fatal(err)
	}
	tx := db.NewTxManager(testkit.Pool(t, dbURL), mapper)
	hash, err := auth.NewHasher(nil, 2).Hash(context.Background(), svPass)
	if err != nil {
		t.Fatal(err)
	}
	return &svEnv{dbURL: dbURL, repos: memberpg.NewRepositories(tx), tx: tx, hash: hash}
}

func (e *svEnv) seed(t *testing.T, loginID string, status domain.MemberStatus) domain.Member {
	t.Helper()
	su, err := domain.ValidateSignUp(loginID, loginID+"@example.com", "표시", svPass, "Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	var out domain.Member
	err = e.tx.InTx(context.Background(), func(ctx context.Context) error {
		m, err := e.repos.Members.Create(ctx, domain.NewPendingMember(uuid.NewV7(), su, e.hash, svNow.Add(-time.Hour)))
		if err != nil {
			return err
		}
		if status != domain.StatusPendingVerification {
			if err := e.repos.Members.Activate(ctx, m.ID, svNow.Add(-time.Hour)); err != nil {
				return err
			}
		}
		if status == domain.StatusWithdrawn {
			if err := e.repos.Members.Withdraw(ctx, m.ID, svNow.Add(-time.Minute)); err != nil {
				return err
			}
		}
		out = m
		return nil
	})
	if err != nil {
		t.Fatalf("seed %s: %v", loginID, err)
	}
	return out
}

func (e *svEnv) withdraw(t *testing.T, id uuid.UUID) {
	t.Helper()
	err := e.tx.InTx(context.Background(), func(ctx context.Context) error { return e.repos.Members.Withdraw(ctx, id, svNow) })
	if err != nil {
		t.Fatal(err)
	}
}

func (e *svEnv) config() config.Config {
	return config.Config{
		Env: config.EnvDevelopment, DatabaseURL: e.dbURL, HTTPAddr: config.DefaultHTTPAddr,
		PublicOrigin: serveOrigin, JWTKeyID: "k1", JWTSecret: serveJWTSecret,
		// BE-12: ValidateServe가 SMTP 호스트와 발신 주소를 요구한다. 실제 발송은 시험하지 않으므로 아무 값이나 쓴다.
		SMTPHost: "127.0.0.1", SMTPPort: 1025, SMTPTLS: "none", SMTPFrom: "TCalendar <no-reply@x.test>",
	}
}

func (e *svEnv) logger() (*slog.Logger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	return slog.New(slog.NewJSONHandler(buf, nil)), buf
}

// handler는 newServer가 조립한 핸들러다. 정리는 시험 종료 때 한다.
func (e *svEnv) handler(t *testing.T, cfg config.Config, clk clock.Clock) nethttp.Handler {
	t.Helper()
	logger, _ := e.logger()
	s, err := newServer(context.Background(), newApp(cfg, clk, logger))
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	t.Cleanup(s.close)
	return s.http.Handler
}

type svResp struct {
	Code   int
	Header nethttp.Header
	Body   []byte
}

func (r svResp) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.Body, &m); err != nil {
		t.Fatalf("JSON이 아니다: %q", r.Body)
	}
	return m
}

func (r svResp) problem(t *testing.T) string {
	t.Helper()
	c, _ := r.json(t)["code"].(string)
	return c
}

func (r svResp) refreshCookie(t *testing.T) string {
	t.Helper()
	for _, c := range r.Header.Values("Set-Cookie") {
		if v, ok := strings.CutPrefix(c, auth.RefreshCookieName+"="); ok {
			value, _, _ := strings.Cut(v, ";")
			return value
		}
	}
	t.Fatalf("Refresh Token 쿠키가 없다: %v", r.Header.Values("Set-Cookie"))
	return ""
}

func svDo(h nethttp.Handler, method, path string, body any, mod func(*nethttp.Request)) svResp {
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, rd)
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Origin", serveOrigin)
	req.Header.Set("X-TCalendar-CSRF", "1")
	if mod != nil {
		mod(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return svResp{Code: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

func svLogin(h nethttp.Handler, loginID, pw string) svResp {
	return svDo(h, nethttp.MethodPost, "/auth/sessions", map[string]string{"loginId": loginID, "password": pw}, nil)
}

func svCookie(v string) func(*nethttp.Request) {
	return func(r *nethttp.Request) { r.Header.Set("Cookie", auth.RefreshCookieName+"="+v) }
}

func svBearer(token string) func(*nethttp.Request) {
	return func(r *nethttp.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}

// freeAddr는 지금 비어 있는 127.0.0.1 포트 주소를 돌려준다.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// runServeAndCall은 run으로 serve를 띄우고, 응답이 올 때까지 기다린 뒤 EP-01을 호출한다. 그 뒤 ctx를 취소해 종료 코드를 받는다.
func runServeAndCall(t *testing.T, env map[string]string, loginID string) (code int, loginStatus int, stdout, stderr string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	serveCtx, stop := context.WithCancel(ctx)
	defer stop()
	var outBuf, errBuf bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- run(serveCtx, []string{"serve"}, lookupFrom(env), &outBuf, &errBuf) }()

	url := "http://" + env["TC_HTTP_ADDR"] + "/api/v1/auth/sessions"
	payload, _ := json.Marshal(map[string]string{"loginId": loginID, "password": svPass})
	client := &nethttp.Client{Timeout: 10 * time.Second}
	loginStatus = 0
	for loginStatus == 0 {
		req, _ := nethttp.NewRequestWithContext(ctx, nethttp.MethodPost, url, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", serveOrigin)
		req.Header.Set("X-TCalendar-CSRF", "1")
		resp, err := client.Do(req)
		if err == nil {
			loginStatus = resp.StatusCode
			_ = resp.Body.Close()
			break
		}
		select {
		case c := <-done:
			t.Fatalf("serve가 먼저 끝났다: code=%d stdout=%s stderr=%s", c, outBuf.String(), errBuf.String())
		case <-ctx.Done():
			t.Fatalf("서버가 뜨지 않았다: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
	}
	stop() // 정상 종료 요청
	select {
	case code = <-done:
	case <-ctx.Done():
		t.Fatal("serve가 ctx 취소 뒤 종료하지 않았다")
	}
	// 종료 뒤에는 더 받지 않는다.
	if resp, err := client.Get("http://" + env["TC_HTTP_ADDR"] + "/api/v1/x"); err == nil {
		_ = resp.Body.Close()
		t.Error("종료 뒤에도 연결이 받아졌다")
	}
	return code, loginStatus, outBuf.String(), errBuf.String()
}

func TestServe_PR05_Q272_Q132_EP01_Integration(t *testing.T) {
	e := newSvEnv(t)
	clk := clock.NewFixed(svNow)

	t.Run("EP-01~EP-03 newServer 조립 위의 전체 흐름", func(t *testing.T) {
		m := e.seed(t, "flow_user", domain.StatusActive)
		h := e.handler(t, e.config(), clk)

		// 인증 그룹: 토큰 없음 401, 미등록 경로는 인증 뒤 404.
		if r := svDo(h, nethttp.MethodGet, "/unknown", nil, nil); r.Code != 401 || r.problem(t) != "UNAUTHENTICATED" {
			t.Fatalf("토큰 없음 = %d %s", r.Code, r.Body)
		}

		login := svLogin(h, "flow_user", svPass)
		if login.Code != nethttp.StatusOK {
			t.Fatalf("로그인 = %d %s", login.Code, login.Body)
		}
		body := login.json(t)
		access, _ := body["accessToken"].(string)
		if body["tokenType"] != "Bearer" || body["expiresIn"] != float64(900) || body["member"].(map[string]any)["id"] != m.ID.String() {
			t.Fatalf("본문 = %v", body)
		}
		c1 := login.refreshCookie(t)
		if len(c1) != 43 { // 256비트 base64url(무패딩)
			t.Fatalf("쿠키 값 길이 = %d", len(c1))
		}
		wantCookie := auth.RefreshCookieName + "=" + c1 + "; HttpOnly; Secure; SameSite=Strict; Path=/api/v1/auth/sessions; Max-Age=1209600"
		if got := login.Header.Get("Set-Cookie"); got != wantCookie {
			t.Fatalf("Set-Cookie = %q", got)
		}

		// NewMemberActive가 인증 미들웨어에 주입됐다: 활성 회원은 통과(404), 탈퇴하면 401.
		if r := svDo(h, nethttp.MethodGet, "/unknown", nil, svBearer(access)); r.Code != 404 || r.problem(t) != "NOT_FOUND" {
			t.Fatalf("활성 회원 = %d %s", r.Code, r.Body)
		}
		tampered := svDo(h, nethttp.MethodGet, "/unknown", nil, svBearer(access+"x"))
		if tampered.Code != 401 {
			t.Fatalf("변조된 토큰 = %d", tampered.Code)
		}

		ref := svDo(h, nethttp.MethodPost, "/auth/sessions/current/refresh", nil, svCookie(c1))
		if ref.Code != 200 {
			t.Fatalf("갱신 = %d %s", ref.Code, ref.Body)
		}
		c2 := ref.refreshCookie(t)
		if reuse := svDo(h, nethttp.MethodPost, "/auth/sessions/current/refresh", nil, svCookie(c1)); reuse.Code != 401 || reuse.problem(t) != "REFRESH_TOKEN_INVALID" {
			t.Fatalf("재사용 = %d %s", reuse.Code, reuse.Body)
		}
		if latest := svDo(h, nethttp.MethodPost, "/auth/sessions/current/refresh", nil, svCookie(c2)); latest.Code != 401 {
			t.Fatalf("재사용 뒤 최신 토큰 = %d", latest.Code)
		}

		// 로그아웃: X·Y 두 기기.
		x := svLogin(h, "flow_user", svPass).refreshCookie(t)
		y := svLogin(h, "flow_user", svPass).refreshCookie(t)
		out := svDo(h, nethttp.MethodDelete, "/auth/sessions/current", nil, svCookie(x))
		if out.Code != 204 || !strings.Contains(out.Header.Get("Set-Cookie"), "Max-Age=0") {
			t.Fatalf("로그아웃 = %d %v", out.Code, out.Header)
		}
		if r := svDo(h, nethttp.MethodPost, "/auth/sessions/current/refresh", nil, svCookie(x)); r.Code != 401 {
			t.Fatalf("X 갱신 = %d", r.Code)
		}
		if r := svDo(h, nethttp.MethodPost, "/auth/sessions/current/refresh", nil, svCookie(y)); r.Code != 200 {
			t.Fatalf("Y 갱신 = %d", r.Code)
		}

		// 탈퇴하면 이미 발급된 Access Token도 다음 요청에서 401이다(NFR-25).
		e.withdraw(t, m.ID)
		if r := svDo(h, nethttp.MethodGet, "/unknown", nil, svBearer(access)); r.Code != 401 {
			t.Fatalf("탈퇴 뒤 = %d", r.Code)
		}
	})

	t.Run("AC-04 실제 DB 위에서 5회 뒤 429 LOGIN_LOCKED, AC-70 인증 대기 403", func(t *testing.T) {
		e.seed(t, "lock_user", domain.StatusActive)
		e.seed(t, "pend_user", domain.StatusPendingVerification)
		h := e.handler(t, e.config(), clock.NewFixed(svNow))
		for i := 0; i < 5; i++ {
			if r := svLogin(h, "lock_user", svBad); r.Code != 401 || r.problem(t) != "INVALID_CREDENTIALS" {
				t.Fatalf("%d회 = %d %s", i+1, r.Code, r.Body)
			}
		}
		r := svLogin(h, "lock_user", svPass)
		if r.Code != 429 || r.problem(t) != "LOGIN_LOCKED" || r.Header.Get("Retry-After") != "900" {
			t.Fatalf("잠금 = %d %s retry=%q", r.Code, r.Body, r.Header.Get("Retry-After"))
		}
		p := svLogin(h, "pend_user", svPass)
		if p.Code != 403 || p.problem(t) != "EMAIL_VERIFICATION_REQUIRED" || p.json(t)["email"] != "pend_user@example.com" ||
			p.Header.Get("Set-Cookie") != "" {
			t.Fatalf("인증 대기 = %d %s", p.Code, p.Body)
		}
	})

	t.Run("EP-10 가입 요청이 같은 조립에서 메일 작업을 등록한다(작업 큐·비밀 어댑터)", func(t *testing.T) {
		h := e.handler(t, e.config(), clock.NewFixed(svNow))
		r := svDo(h, nethttp.MethodPost, "/signups", map[string]string{
			"loginId": "new_user", "email": "new@example.com", "password": svPass, "displayName": "신규", "timeZone": "Asia/Seoul",
		}, nil)
		if r.Code != 202 {
			t.Fatalf("가입 = %d %s", r.Code, r.Body)
		}
		var jobs int
		if err := testkit.Pool(t, e.dbURL).QueryRow(context.Background(), "SELECT count(*) FROM river_job WHERE kind = 'mail'").Scan(&jobs); err != nil || jobs < 1 {
			t.Fatalf("메일 작업 = %d, err=%v", jobs, err)
		}
		// 방금 가입한 인증 대기 회원이 올바른 비밀번호로 로그인하면 403이다(AC-70).
		if lr := svLogin(h, "new_user", svPass); lr.Code != 403 || lr.json(t)["email"] != "new@example.com" {
			t.Fatalf("가입 직후 로그인 = %d %s", lr.Code, lr.Body)
		}
	})

	t.Run("Q-132 신뢰 프록시가 없으면 X-Forwarded-For를 무시하고 IP당 20회 뒤 429, 신뢰하면 헤더의 IP로 센다", func(t *testing.T) {
		untrusted := e.handler(t, e.config(), clock.NewFixed(svNow))
		var limited int
		for i := 0; i < 21; i++ {
			r := svDo(untrusted, nethttp.MethodPost, "/auth/sessions", map[string]string{"loginId": fmt.Sprintf("ghost_%02d", i), "password": svPass},
				func(r *nethttp.Request) { r.Header.Set("X-Forwarded-For", fmt.Sprintf("203.0.113.%d", i+1)) })
			if r.Code == 429 && r.problem(t) == "RATE_LIMITED" {
				limited++
			}
		}
		if limited != 1 {
			t.Fatalf("신뢰하지 않는 프록시: 제한된 요청 %d개, 1개여야 한다(21번째)", limited)
		}

		cfg := e.config()
		cfg.TrustedProxies = "192.0.2.1"
		trusted := e.handler(t, cfg, clock.NewFixed(svNow))
		for i := 0; i < 21; i++ {
			r := svDo(trusted, nethttp.MethodPost, "/auth/sessions", map[string]string{"loginId": fmt.Sprintf("spec_%02d", i), "password": svPass},
				func(r *nethttp.Request) { r.Header.Set("X-Forwarded-For", fmt.Sprintf("203.0.113.%d", i+1)) })
			if r.Code != 401 {
				t.Fatalf("신뢰하는 프록시 %d번째 = %d %s", i+1, r.Code, r.Body)
			}
		}
	})

	t.Run("아키텍처 7.10 이전 서명 키로 발급한 Access Token도 통과한다", func(t *testing.T) {
		e.seed(t, "rot_user", domain.StatusActive)
		m, err := func() (domain.Member, error) {
			var out domain.Member
			err := e.tx.InTx(context.Background(), func(ctx context.Context) error {
				id, _ := domain.NewLoginID("rot_user")
				var err error
				out, err = e.repos.Members.ByLoginID(ctx, id)
				return err
			})
			return out, err
		}()
		if err != nil {
			t.Fatal(err)
		}
		oldKey := auth.Key{ID: "k0", Secret: []byte(strings.Repeat("o", 32))}
		oldTokens, err := auth.NewTokens(clock.NewFixed(svNow), oldKey, nil)
		if err != nil {
			t.Fatal(err)
		}
		oldAccess, _, err := oldTokens.Issue(m.ID)
		if err != nil {
			t.Fatal(err)
		}

		without := e.handler(t, e.config(), clock.NewFixed(svNow))
		if r := svDo(without, nethttp.MethodGet, "/unknown", nil, svBearer(oldAccess)); r.Code != 401 {
			t.Fatalf("이전 키 없이 = %d", r.Code)
		}
		cfg := e.config()
		cfg.JWTKeyID, cfg.JWTSecret = "k2", strings.Repeat("n", 32)
		cfg.JWTPreviousKeyID, cfg.JWTPreviousSecret = oldKey.ID, string(oldKey.Secret)
		with := e.handler(t, cfg, clock.NewFixed(svNow))
		if r := svDo(with, nethttp.MethodGet, "/unknown", nil, svBearer(oldAccess)); r.Code != 404 {
			t.Fatalf("이전 키 있음 = %d %s", r.Code, r.Body)
		}
		// 새 로그인은 새 키로 서명된다: 이전 키만으로는 검증할 수 없다.
		newAccess, _ := svLogin(with, "rot_user", svPass).json(t)["accessToken"].(string)
		if r := svDo(without, nethttp.MethodGet, "/unknown", nil, svBearer(newAccess)); r.Code != 401 {
			t.Fatalf("다른 현재 키의 서버 = %d", r.Code)
		}
	})

	t.Run("OPS-01 조립 실패는 오류를 돌려주고 비밀을 담지 않는다", func(t *testing.T) {
		logger, _ := e.logger()
		tests := []struct {
			name   string
			mutate func(c *config.Config)
			want   string
		}{
			{"서버 설정 없음", func(c *config.Config) { c.PublicOrigin, c.JWTKeyID, c.JWTSecret = "", "", "" }, "config error"},
			{"DB에 닿지 못함", func(c *config.Config) {
				c.DatabaseURL = "postgres://app:" + secretPassword + "@127.0.0.1:1/x?sslmode=disable&connect_timeout=2"
			}, "open database"},
			{"JWT 비밀 값이 짧음", func(c *config.Config) { c.JWTSecret = "short" }, "tokens"},
			{"이전 키 ID가 현재와 같음", func(c *config.Config) {
				c.JWTPreviousKeyID, c.JWTPreviousSecret = c.JWTKeyID, strings.Repeat("p", 32)
			}, "tokens"},
			{"출처에 경로가 있음", func(c *config.Config) { c.PublicOrigin = serveOrigin + "/app" }, "http server"},
			{"신뢰 프록시 형식 오류", func(c *config.Config) { c.TrustedProxies = "not-an-ip" }, "http server"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				cfg := e.config()
				tt.mutate(&cfg)
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				s, err := newServer(ctx, newApp(cfg, clock.NewFixed(svNow), logger))
				if err == nil {
					s.close()
					t.Fatal("오류가 있어야 한다")
				}
				if !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("err = %v, want %q 포함", err, tt.want)
				}
				for _, secret := range []string{secretPassword, serveJWTSecret, strings.Repeat("p", 32)} {
					if strings.Contains(err.Error(), secret) {
						t.Fatalf("오류가 비밀을 담았다: %v", err)
					}
				}
				var ce *config.ConfigError
				if tt.want == "config error" && !errors.As(err, &ce) {
					t.Fatalf("*ConfigError가 아니다: %T", err)
				}
			})
		}
	})

	t.Run("PR-05 ctx 취소로 정상 종료한다(development: stdout)", func(t *testing.T) {
		e.seed(t, "serve_dev", domain.StatusActive)
		addr := freeAddr(t)
		env := serveEnvFor(e.dbURL)
		env["TC_HTTP_ADDR"] = addr
		code, status, stdout, stderr := runServeAndCall(t, env, "serve_dev")
		if code != 0 || status != nethttp.StatusOK {
			t.Fatalf("code=%d login=%d stdout=%s stderr=%s", code, status, stdout, stderr)
		}
		for _, msg := range []string{`"msg":"starting"`, `"msg":"listening"`, `"msg":"stopped"`} {
			if !strings.Contains(stdout, msg) {
				t.Errorf("stdout에 %s가 없다: %s", msg, stdout)
			}
		}
		for _, secret := range []string{serveJWTSecret, svPass, "serve_dev", e.dbURL} {
			if strings.Contains(stdout, secret) || strings.Contains(stderr, secret) {
				t.Fatalf("OPS-06 비밀 %q이(가) 출력에 있다", secret)
			}
		}
	})

	t.Run("Q-272 production은 stdout 없이 로그 파일에만 남기고 정상 종료한다", func(t *testing.T) {
		e.seed(t, "serve_prod", domain.StatusActive)
		dir := t.TempDir()
		env := serveEnvFor(e.dbURL)
		env["TC_ENV"] = "production"
		// BE-12: 운영은 SMTP 호스트와 발신 주소가 필수다(OPS-01). 실제 발송은 시험하지 않는다.
		env["TC_SMTP_HOST"], env["TC_SMTP_FROM"] = "127.0.0.1", "TCalendar <no-reply@x.test>"
		env["TC_LOG_DIR"] = dir
		env["TC_HTTP_ADDR"] = freeAddr(t)
		code, status, stdout, _ := runServeAndCall(t, env, "serve_prod")
		if code != 0 || status != nethttp.StatusOK {
			t.Fatalf("code=%d login=%d", code, status)
		}
		if stdout != "" {
			t.Fatalf("production이 stdout에 썼다: %s", stdout)
		}
		files, _ := filepath.Glob(filepath.Join(dir, "tcalendar-*.log"))
		if len(files) != 1 {
			t.Fatalf("로그 파일 = %v", files)
		}
		raw, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `"msg":"stopped"`) || !strings.Contains(string(raw), `"msg":"http request"`) {
			t.Fatalf("로그 파일에 종료·접근 기록이 없다: %s", raw)
		}
		for _, secret := range []string{serveJWTSecret, svPass, "serve_prod", e.dbURL} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("OPS-06 로그 파일에 %q가 있다", secret)
			}
		}
	})

	t.Run("OPS-06 포트가 이미 쓰이면 run 단계 실패로 종료 코드 1", func(t *testing.T) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		env := serveEnvFor(e.dbURL)
		env["TC_HTTP_ADDR"] = l.Addr().String()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var stdout, stderr bytes.Buffer
		if code := run(ctx, []string{"serve"}, lookupFrom(env), &stdout, &stderr); code != 1 {
			t.Fatalf("code = %d, stdout=%s", code, stdout.String())
		}
		if !strings.Contains(stdout.String(), `"step":"run"`) {
			t.Fatalf("run 단계 실패 로그가 없다: %s", stdout.String())
		}
	})
}
