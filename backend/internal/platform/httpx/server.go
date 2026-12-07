package httpx

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"uuid"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/platform/clock"
)

// APIPrefix는 모든 API의 기본 경로다(API 설계 2.1절).
const APIPrefix = "/api/v1"

// Options는 Server 구성 값이다.
type Options struct {
	Logger *slog.Logger
	Clock  clock.Clock
	// PublicOrigin은 웹 앱의 공개 출처다(예 "https://tcalendar.example"). 스킴과 호스트[와 포트]만, 끝 슬래시 없음.
	PublicOrigin string
	// TrustedProxies는 X-Forwarded-For 등을 믿을 프록시 주소·CIDR이다. nil이면 프록시 헤더를 믿지 않는다.
	TrustedProxies []string
	// Authenticator가 nil이면 인증 그룹은 모두 401이다.
	Authenticator Authenticator
	// MemberLimiter는 인증 그룹의 회원 전체 제한이다. nil이면 제한하지 않는다.
	MemberLimiter *RateLimiter
	// NewRequestID가 nil이면 UUID v7 문자열을 쓴다.
	NewRequestID func() string
}

// Server는 조립된 HTTP 핸들러와 라우트 그룹이다. 기본은 인증 필요이므로 새 라우트는 Protected에 등록한다(PR-06).
type Server struct {
	Handler http.Handler
	// Public은 /api/v1 아래 인증 없는 그룹이다. 추가 미들웨어가 없다. IP 제한은 등록하는 쪽이 RateLimitByIP를 붙인다.
	Public *gin.RouterGroup
	// Protected는 /api/v1 아래 인증 필요 그룹이다(인증 → 회원 제한).
	Protected *gin.RouterGroup
}

// NewServer는 공통 미들웨어와 라우트 그룹을 갖춘 Gin 엔진을 만든다.
//
// 전역 미들웨어 순서: 요청 ID → Cache-Control: no-store → 접근 로그 → panic 복구 → CSRF.
// 등록되지 않은 경로는 인증 뒤 404 NOT_FOUND이고, 토큰이 없거나 무효면 401이다(API 설계 2.10절, PR-06).
func NewServer(opts Options) (*Server, error) {
	if opts.Logger == nil {
		return nil, errors.New("httpx: logger is required")
	}
	if opts.Clock == nil {
		return nil, errors.New("httpx: clock is required")
	}
	if err := validateOrigin(opts.PublicOrigin); err != nil {
		return nil, err
	}
	newID := opts.NewRequestID
	if newID == nil {
		newID = func() string { return uuid.NewV7().String() }
	}

	if gin.Mode() != gin.ReleaseMode {
		gin.SetMode(gin.ReleaseMode)
	}
	engine := gin.New()
	engine.RedirectTrailingSlash = false
	engine.RedirectFixedPath = false
	engine.HandleMethodNotAllowed = false
	// nil이면 gin은 모든 프록시를 믿으므로 빈 목록으로 바꿔 아무도 믿지 않게 한다.
	proxies := opts.TrustedProxies
	if proxies == nil {
		proxies = []string{}
	}
	if err := engine.SetTrustedProxies(proxies); err != nil {
		return nil, fmt.Errorf("httpx: trusted proxies: %w", err)
	}

	engine.Use(
		requestIDMiddleware(newID),
		noStoreMiddleware(),
		accessLogMiddleware(opts.Logger, opts.Clock),
		recoveryMiddleware(),
		csrfMiddleware(opts.PublicOrigin),
	)

	auth := authMiddleware(opts.Authenticator)
	engine.NoRoute(auth, func(c *gin.Context) { WriteError(c, ErrNotFound) })

	api := engine.Group(APIPrefix)
	return &Server{
		Handler:   engine,
		Public:    api.Group(""),
		Protected: api.Group("", auth, RateLimitByMember(opts.MemberLimiter)),
	}, nil
}

// validateOrigin은 PublicOrigin이 스킴+호스트[+포트]만 있는 http(s) 출처인지 본다.
func validateOrigin(origin string) error {
	u, err := url.Parse(origin)
	if err != nil {
		return fmt.Errorf("httpx: invalid public origin: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" ||
		origin != u.Scheme+"://"+u.Host {
		return errors.New("httpx: public origin must be scheme://host[:port] without path or trailing slash")
	}
	return nil
}
