// Package config는 TC_ 환경 변수를 시작 시 한 번 읽어 검증한다(OPS-01, Q-248).
// 환경 변수는 주입된 lookup으로만 읽는다.
package config

import (
	"net/mail"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// Env는 실행 환경이다(OPS-02).
type Env string

// 허용되는 실행 환경.
const (
	EnvDevelopment Env = "development"
	EnvProduction  Env = "production"
)

const (
	keyEnv           = "TC_ENV"
	keyDatabaseURL   = "TC_DATABASE_URL"
	keyLogDir        = "TC_LOG_DIR"
	keyLogRetention  = "TC_LOG_RETENTION_DAYS"
	defaultRetention = 30

	keyHTTPAddr          = "TC_HTTP_ADDR"
	keyPublicOrigin      = "TC_PUBLIC_ORIGIN"
	keyTrustedProxies    = "TC_TRUSTED_PROXIES"
	keyJWTKeyID          = "TC_JWT_KEY_ID"
	keyJWTSecret         = "TC_JWT_SECRET"
	keyJWTPrevKeyID      = "TC_JWT_PREVIOUS_KEY_ID"
	keyJWTPreviousSecret = "TC_JWT_PREVIOUS_SECRET"

	keySMTPHost     = "TC_SMTP_HOST"
	keySMTPPort     = "TC_SMTP_PORT"
	keySMTPTLS      = "TC_SMTP_TLS"
	keySMTPUsername = "TC_SMTP_USERNAME"
	keySMTPPassword = "TC_SMTP_PASSWORD"
	keySMTPFrom     = "TC_SMTP_FROM"

	// 개발 환경의 SMTP 기본값은 로컬 Mailpit이다(TLS 없음, 아키텍처 4.3절).
	devSMTPHost = "127.0.0.1"
	devSMTPPort = 1025
	devSMTPFrom = "TCalendar <no-reply@tcalendar.localhost>"

	// DefaultHTTPAddr는 TC_HTTP_ADDR의 기본값이다. 같은 호스트의 Caddy만 /api로 전달하므로 루프백에만 연다
	// (Caddy를 거치지 않은 직접 접근은 보안 헤더·CSP가 빠진다). 운영 인스턴스는 systemd 유닛이 포트를 정한다(Q-307).
	DefaultHTTPAddr = "127.0.0.1:8080"
	minJWTSecretLen = 32
)

// Config는 검증을 마친 설정이다.
type Config struct {
	Env              Env
	DatabaseURL      string
	LogDir           string
	LogRetentionDays int

	// HTTPAddr는 serve의 수신 주소다(TC_HTTP_ADDR, 기본 ":8080").
	HTTPAddr string
	// PublicOrigin은 웹 앱의 공개 출처다(TC_PUBLIC_ORIGIN, serve 필수). CSRF Origin 검사에 쓴다.
	PublicOrigin string
	// TrustedProxies는 프록시 헤더를 믿을 주소·CIDR의 쉼표 구분 목록이다(TC_TRUSTED_PROXIES, 선택). SplitTrustedProxies로 나눈다.
	TrustedProxies string
	// JWTKeyID·JWTSecret은 현재 서명 키다(serve 필수). JWTPrevious*는 무중단 교체용 이전 키다(선택, 둘 다 있어야 한다).
	JWTKeyID, JWTSecret                 string
	JWTPreviousKeyID, JWTPreviousSecret string

	// SMTP는 메일 제출 설정이다(OPS-01). 개발 환경은 값이 없으면 로컬 Mailpit(127.0.0.1:1025, TLS 없음)을 쓴다.
	// 운영은 TC_SMTP_HOST, TC_SMTP_FROM이 필수이고 TLS 없음(none)을 쓸 수 없다. TLS는 "starttls"(587, 기본), "tls"(465), "none".
	SMTPHost, SMTPTLS, SMTPFrom string
	SMTPPort                    int
	// SMTPUsername·SMTPPassword는 둘 다 있거나 둘 다 없어야 한다. 없으면 인증하지 않는다.
	SMTPUsername, SMTPPassword string
}

// ValidateServe는 serve 모드에 필요한 값이 모두 있는지 본다. 값은 오류에 담지 않는다(OPS-06).
func (c Config) ValidateServe() error {
	var missing []string
	if c.PublicOrigin == "" {
		missing = append(missing, keyPublicOrigin)
	}
	if c.JWTKeyID == "" {
		missing = append(missing, keyJWTKeyID)
	}
	if c.JWTSecret == "" {
		missing = append(missing, keyJWTSecret)
	}
	if c.SMTPHost == "" {
		missing = append(missing, keySMTPHost)
	}
	if c.SMTPFrom == "" {
		missing = append(missing, keySMTPFrom)
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return &ConfigError{Missing: missing}
	}
	return nil
}

// ConfigError는 빠지거나 형식이 틀린 키 이름을 담는다. 값은 담지 않는다(OPS-06).
type ConfigError struct {
	Missing []string
	Invalid []string
}

// Error는 키 이름만 나열한다.
func (e *ConfigError) Error() string {
	var parts []string
	if len(e.Missing) > 0 {
		parts = append(parts, "missing: "+strings.Join(e.Missing, ", "))
	}
	if len(e.Invalid) > 0 {
		parts = append(parts, "invalid: "+strings.Join(e.Invalid, ", "))
	}
	return "config error: " + strings.Join(parts, "; ")
}

// Load는 lookup으로 설정을 읽어 검증한다. 모든 키를 검사해 한 번에 보고한다.
// 빈 문자열은 빠진 것으로 본다.
func Load(lookup func(string) (string, bool)) (Config, error) {
	var cfg Config
	var missing, invalid []string

	get := func(key string) (string, bool) {
		v, ok := lookup(key)
		if !ok || v == "" {
			return "", false
		}
		return v, true
	}

	if v, ok := get(keyEnv); !ok {
		missing = append(missing, keyEnv)
	} else if e := Env(v); e == EnvDevelopment || e == EnvProduction {
		cfg.Env = e
	} else {
		invalid = append(invalid, keyEnv)
	}

	if v, ok := get(keyDatabaseURL); !ok {
		missing = append(missing, keyDatabaseURL)
	} else if validPostgresURL(v) {
		cfg.DatabaseURL = v
	} else {
		invalid = append(invalid, keyDatabaseURL)
	}

	if v, ok := get(keyLogDir); ok {
		cfg.LogDir = v
	} else if cfg.Env == EnvProduction {
		missing = append(missing, keyLogDir)
	}

	cfg.LogRetentionDays = defaultRetention
	if v, ok := get(keyLogRetention); ok {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			cfg.LogRetentionDays = n
		} else {
			invalid = append(invalid, keyLogRetention)
		}
	}

	cfg.HTTPAddr = DefaultHTTPAddr
	if v, ok := get(keyHTTPAddr); ok {
		if validListenAddr(v) {
			cfg.HTTPAddr = v
		} else {
			invalid = append(invalid, keyHTTPAddr)
		}
	}
	if v, ok := get(keyPublicOrigin); ok {
		if validOrigin(v) {
			cfg.PublicOrigin = v
		} else {
			invalid = append(invalid, keyPublicOrigin)
		}
	}
	if v, ok := get(keyTrustedProxies); ok {
		cfg.TrustedProxies = v
	}
	if v, ok := get(keyJWTKeyID); ok {
		cfg.JWTKeyID = v
	}
	if v, ok := get(keyJWTSecret); ok {
		if len(v) >= minJWTSecretLen {
			cfg.JWTSecret = v
		} else {
			invalid = append(invalid, keyJWTSecret)
		}
	}
	prevID, hasPrevID := get(keyJWTPrevKeyID)
	prevSecret, hasPrevSecret := get(keyJWTPreviousSecret)
	switch {
	case hasPrevID && hasPrevSecret && len(prevSecret) >= minJWTSecretLen && prevID != cfg.JWTKeyID:
		cfg.JWTPreviousKeyID, cfg.JWTPreviousSecret = prevID, prevSecret
	case hasPrevID || hasPrevSecret:
		invalid = append(invalid, keyJWTPrevKeyID, keyJWTPreviousSecret)
	}

	loadSMTP(&cfg, get, &missing, &invalid)

	if len(missing) > 0 || len(invalid) > 0 {
		sort.Strings(missing)
		sort.Strings(invalid)
		return Config{}, &ConfigError{Missing: missing, Invalid: invalid}
	}
	return cfg, nil
}

// loadSMTP는 SMTP 설정을 읽는다. 개발 환경은 빠진 값을 Mailpit 기본값으로 채우고, 운영의 호스트·발신 주소 필수 검사는 serve만 하도록 ValidateServe에 둔다(JWT 키와 같다; migrate는 SMTP가 필요 없다).
func loadSMTP(cfg *Config, get func(string) (string, bool), missing, invalid *[]string) {
	dev := cfg.Env == EnvDevelopment
	cfg.SMTPTLS = "starttls"
	if dev {
		cfg.SMTPTLS = "none"
	}
	if v, ok := get(keySMTPTLS); ok {
		switch v {
		case "starttls", "tls":
			cfg.SMTPTLS = v
		case "none":
			if dev {
				cfg.SMTPTLS = v
			} else {
				*invalid = append(*invalid, keySMTPTLS)
			}
		default:
			*invalid = append(*invalid, keySMTPTLS)
		}
	}

	if v, ok := get(keySMTPHost); ok {
		cfg.SMTPHost = v
	} else if dev {
		cfg.SMTPHost = devSMTPHost
	}

	switch cfg.SMTPTLS {
	case "tls":
		cfg.SMTPPort = 465
	case "starttls":
		cfg.SMTPPort = 587
	default:
		cfg.SMTPPort = devSMTPPort
	}
	if v, ok := get(keySMTPPort); ok {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 65535 {
			cfg.SMTPPort = n
		} else {
			*invalid = append(*invalid, keySMTPPort)
		}
	}

	if v, ok := get(keySMTPFrom); ok {
		if _, err := mail.ParseAddress(v); err == nil {
			cfg.SMTPFrom = v
		} else {
			*invalid = append(*invalid, keySMTPFrom)
		}
	} else if dev {
		cfg.SMTPFrom = devSMTPFrom
	}

	user, hasUser := get(keySMTPUsername)
	pass, hasPass := get(keySMTPPassword)
	switch {
	case hasUser && hasPass:
		cfg.SMTPUsername, cfg.SMTPPassword = user, pass
	case hasUser || hasPass:
		*invalid = append(*invalid, keySMTPUsername, keySMTPPassword)
	}
}

// validListenAddr는 host:port 형식(host는 비어도 됨)이고 포트가 1~65535인지 본다.
func validListenAddr(s string) bool {
	i := strings.LastIndex(s, ":")
	if i < 0 {
		return false
	}
	n, err := strconv.Atoi(s[i+1:])
	return err == nil && n >= 1 && n <= 65535
}

// validOrigin은 스킴(http, https)과 호스트[:포트]만 있는 출처인지 본다.
func validOrigin(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil &&
		u.Path == "" && u.RawQuery == "" && u.Fragment == "" && s == u.Scheme+"://"+u.Host
}

func validPostgresURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return u.Scheme == "postgres" || u.Scheme == "postgresql"
}

// SplitTrustedProxies는 TrustedProxies를 목록으로 나눈다. 비었으면 nil이다(프록시를 믿지 않음).
func (c Config) SplitTrustedProxies() []string {
	var out []string
	for _, p := range strings.Split(c.TrustedProxies, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
