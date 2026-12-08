package config_test

// serve 모드 설정 시험(BE-13, OPS-01, OPS-06, Q-203, 아키텍처 7.1절·7.10절).
// TC_HTTP_ADDR, TC_PUBLIC_ORIGIN, TC_TRUSTED_PROXIES, TC_JWT_KEY_ID·SECRET, TC_JWT_PREVIOUS_KEY_ID·SECRET.

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"tcalendar/backend/internal/platform/config"
)

const (
	cfgSecret1 = "0123456789abcdef0123456789abcdef"  // 32바이트
	cfgSecret2 = "fedcba9876543210fedcba9876543210x" // 33바이트
)

func serveEnv(overrides map[string]string, drop ...string) map[string]string {
	m := envMap(map[string]string{
		"TC_PUBLIC_ORIGIN": "https://tcalendar.example",
		"TC_JWT_KEY_ID":    "k1",
		"TC_JWT_SECRET":    cfgSecret1,
	})
	for k, v := range overrides {
		m[k] = v
	}
	for _, k := range drop {
		delete(m, k)
	}
	return m
}

func TestLoad_OPS01_ServeKeysAreParsed(t *testing.T) {
	tests := []struct {
		name  string
		env   map[string]string
		check func(t *testing.T, c config.Config)
	}{
		{"기본값: HTTP 주소 127.0.0.1:8080(루프백만), 선택 키 없음", serveEnv(nil), func(t *testing.T, c config.Config) {
			if c.HTTPAddr != "127.0.0.1:8080" {
				t.Errorf("HTTPAddr = %q", c.HTTPAddr)
			}
			if c.PublicOrigin != "https://tcalendar.example" || c.JWTKeyID != "k1" || c.JWTSecret != cfgSecret1 {
				t.Errorf("config = %+v", c)
			}
			if c.TrustedProxies != "" || c.JWTPreviousKeyID != "" || c.JWTPreviousSecret != "" || c.SplitTrustedProxies() != nil {
				t.Errorf("선택 키가 비어 있어야 한다: %+v", c)
			}
		}},
		{"HTTP 주소 지정", serveEnv(map[string]string{"TC_HTTP_ADDR": "127.0.0.1:9090"}), func(t *testing.T, c config.Config) {
			if c.HTTPAddr != "127.0.0.1:9090" {
				t.Errorf("HTTPAddr = %q", c.HTTPAddr)
			}
		}},
		{"HTTP 주소 빈 문자열은 기본값", serveEnv(map[string]string{"TC_HTTP_ADDR": ""}), func(t *testing.T, c config.Config) {
			if c.HTTPAddr != config.DefaultHTTPAddr {
				t.Errorf("HTTPAddr = %q", c.HTTPAddr)
			}
		}},
		{"HTTP 주소 포트 1과 65535", serveEnv(map[string]string{"TC_HTTP_ADDR": ":65535"}), func(t *testing.T, c config.Config) {
			if c.HTTPAddr != ":65535" {
				t.Errorf("HTTPAddr = %q", c.HTTPAddr)
			}
		}},
		{"출처에 포트가 있어도 된다", serveEnv(map[string]string{"TC_PUBLIC_ORIGIN": "http://localhost:3000"}), func(t *testing.T, c config.Config) {
			if c.PublicOrigin != "http://localhost:3000" {
				t.Errorf("PublicOrigin = %q", c.PublicOrigin)
			}
		}},
		{"프록시 목록은 쉼표로 나누고 공백을 다듬는다", serveEnv(map[string]string{"TC_TRUSTED_PROXIES": " 10.0.0.0/8 , 192.0.2.1,, "}), func(t *testing.T, c config.Config) {
			want := []string{"10.0.0.0/8", "192.0.2.1"}
			if got := c.SplitTrustedProxies(); !reflect.DeepEqual(got, want) {
				t.Errorf("SplitTrustedProxies = %v, want %v", got, want)
			}
		}},
		{"이전 키 쌍", serveEnv(map[string]string{"TC_JWT_PREVIOUS_KEY_ID": "k0", "TC_JWT_PREVIOUS_SECRET": cfgSecret2}), func(t *testing.T, c config.Config) {
			if c.JWTPreviousKeyID != "k0" || c.JWTPreviousSecret != cfgSecret2 {
				t.Errorf("이전 키 = %q/%q", c.JWTPreviousKeyID, c.JWTPreviousSecret)
			}
		}},
		{"JWT 비밀 값이 정확히 32바이트", serveEnv(nil), func(t *testing.T, c config.Config) {
			if len(c.JWTSecret) != 32 {
				t.Errorf("len = %d", len(c.JWTSecret))
			}
		}},
	}
	for _, tt := range tests {
		t.Run("OPS-01 "+tt.name, func(t *testing.T) {
			c, err := config.Load(lookupFrom(tt.env))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tt.check(t, c)
		})
	}
}

func TestLoad_OPS01_ServeKeysAreOptionalForMigrate(t *testing.T) {
	// serve 전용 키가 없어도 Load는 통과한다(migrate 모드, ValidateServe가 따로 검사한다).
	c, err := config.Load(lookupFrom(envMap(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if c.PublicOrigin != "" || c.JWTKeyID != "" || c.JWTSecret != "" {
		t.Fatalf("config = %+v", c)
	}
}

func TestLoad_OPS01_InvalidServeKeys(t *testing.T) {
	prev := func(id, secret string) map[string]string {
		m := map[string]string{}
		if id != "" {
			m["TC_JWT_PREVIOUS_KEY_ID"] = id
		}
		if secret != "" {
			m["TC_JWT_PREVIOUS_SECRET"] = secret
		}
		return m
	}
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"HTTP 주소에 포트 없음", serveEnv(map[string]string{"TC_HTTP_ADDR": "localhost"}), []string{"TC_HTTP_ADDR"}},
		{"HTTP 주소 포트 0", serveEnv(map[string]string{"TC_HTTP_ADDR": ":0"}), []string{"TC_HTTP_ADDR"}},
		{"HTTP 주소 포트 65536", serveEnv(map[string]string{"TC_HTTP_ADDR": ":65536"}), []string{"TC_HTTP_ADDR"}},
		{"HTTP 주소 포트가 숫자 아님", serveEnv(map[string]string{"TC_HTTP_ADDR": ":http"}), []string{"TC_HTTP_ADDR"}},
		{"출처 경로 있음", serveEnv(map[string]string{"TC_PUBLIC_ORIGIN": "https://tcalendar.example/app"}), []string{"TC_PUBLIC_ORIGIN"}},
		{"출처 끝 슬래시", serveEnv(map[string]string{"TC_PUBLIC_ORIGIN": "https://tcalendar.example/"}), []string{"TC_PUBLIC_ORIGIN"}},
		{"출처 스킴 아님", serveEnv(map[string]string{"TC_PUBLIC_ORIGIN": "ftp://tcalendar.example"}), []string{"TC_PUBLIC_ORIGIN"}},
		{"출처 호스트 없음", serveEnv(map[string]string{"TC_PUBLIC_ORIGIN": "https://"}), []string{"TC_PUBLIC_ORIGIN"}},
		{"출처에 사용자 정보", serveEnv(map[string]string{"TC_PUBLIC_ORIGIN": "https://u:p@tcalendar.example"}), []string{"TC_PUBLIC_ORIGIN"}},
		{"출처에 쿼리", serveEnv(map[string]string{"TC_PUBLIC_ORIGIN": "https://tcalendar.example?x=1"}), []string{"TC_PUBLIC_ORIGIN"}},
		{"출처에 프래그먼트", serveEnv(map[string]string{"TC_PUBLIC_ORIGIN": "https://tcalendar.example#x"}), []string{"TC_PUBLIC_ORIGIN"}},
		{"출처가 URL 아님", serveEnv(map[string]string{"TC_PUBLIC_ORIGIN": "http://[::1"}), []string{"TC_PUBLIC_ORIGIN"}},
		{"JWT 비밀 값 31바이트", serveEnv(map[string]string{"TC_JWT_SECRET": cfgSecret1[:31]}), []string{"TC_JWT_SECRET"}},
		{"이전 키 ID만 있음", serveEnv(prev("k0", "")), []string{"TC_JWT_PREVIOUS_KEY_ID", "TC_JWT_PREVIOUS_SECRET"}},
		{"이전 비밀 값만 있음", serveEnv(prev("", cfgSecret2)), []string{"TC_JWT_PREVIOUS_KEY_ID", "TC_JWT_PREVIOUS_SECRET"}},
		{"이전 비밀 값이 짧음", serveEnv(prev("k0", cfgSecret1[:10])), []string{"TC_JWT_PREVIOUS_KEY_ID", "TC_JWT_PREVIOUS_SECRET"}},
		{"이전 키 ID가 현재와 같음", serveEnv(prev("k1", cfgSecret2)), []string{"TC_JWT_PREVIOUS_KEY_ID", "TC_JWT_PREVIOUS_SECRET"}},
	}
	for _, tt := range tests {
		t.Run("OPS-01 "+tt.name, func(t *testing.T) {
			_, err := config.Load(lookupFrom(tt.env))
			var ce *config.ConfigError
			if !errors.As(err, &ce) {
				t.Fatalf("want *ConfigError, got %T %v", err, err)
			}
			if !reflect.DeepEqual(ce.Invalid, tt.want) || len(ce.Missing) != 0 {
				t.Fatalf("Invalid = %v Missing = %v, want invalid %v", ce.Invalid, ce.Missing, tt.want)
			}
			for _, leak := range []string{cfgSecret1, cfgSecret2, "u:p@", "tcalendar.example"} {
				if strings.Contains(ce.Error(), leak) {
					t.Fatalf("오류가 값 %q를 담았다: %s", leak, ce.Error())
				}
			}
		})
	}
}

func TestLoad_OPS01_InvalidJWTSecretIsNotLeakedByValidateServe(t *testing.T) {
	// 짧은 비밀 값은 Load에서 거부되므로 Config에 남지 않는다.
	_, err := config.Load(lookupFrom(serveEnv(map[string]string{"TC_JWT_SECRET": "short-secret-value"})))
	if err == nil || strings.Contains(err.Error(), "short-secret-value") {
		t.Fatalf("err = %v", err)
	}
}

func TestValidateServe_OPS01_ReportsMissingServeKeysSorted(t *testing.T) {
	base := config.Config{
		Env: config.EnvDevelopment, DatabaseURL: secretURL,
		PublicOrigin: "https://tcalendar.example", JWTKeyID: "k1", JWTSecret: cfgSecret1,
		// BE-12: ValidateServe가 SMTP 호스트와 발신 주소를 요구한다.
		SMTPHost: "127.0.0.1", SMTPFrom: "TCalendar <no-reply@x.test>",
	}
	tests := []struct {
		name    string
		mutate  func(c *config.Config)
		missing []string
	}{
		{"모두 있음", func(*config.Config) {}, nil},
		{"출처 없음", func(c *config.Config) { c.PublicOrigin = "" }, []string{"TC_PUBLIC_ORIGIN"}},
		{"키 ID 없음", func(c *config.Config) { c.JWTKeyID = "" }, []string{"TC_JWT_KEY_ID"}},
		{"비밀 값 없음", func(c *config.Config) { c.JWTSecret = "" }, []string{"TC_JWT_SECRET"}},
		{"전부 없음(정렬)", func(c *config.Config) { c.PublicOrigin, c.JWTKeyID, c.JWTSecret = "", "", "" },
			[]string{"TC_JWT_KEY_ID", "TC_JWT_SECRET", "TC_PUBLIC_ORIGIN"}},
	}
	for _, tt := range tests {
		t.Run("OPS-01 "+tt.name, func(t *testing.T) {
			c := base
			tt.mutate(&c)
			err := c.ValidateServe()
			if tt.missing == nil {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			var ce *config.ConfigError
			if !errors.As(err, &ce) || !reflect.DeepEqual(ce.Missing, tt.missing) || len(ce.Invalid) != 0 {
				t.Fatalf("err = %v, want missing %v", err, tt.missing)
			}
			if strings.Contains(err.Error(), cfgSecret1) || strings.Contains(err.Error(), secretURL) {
				t.Fatalf("오류가 값을 담았다: %v", err)
			}
		})
	}
}

func TestConfigError_OPS01_ErrorListsKeysOnly(t *testing.T) {
	tests := []struct {
		name string
		err  *config.ConfigError
		want string
	}{
		{"빠짐만", &config.ConfigError{Missing: []string{"TC_A", "TC_B"}}, "config error: missing: TC_A, TC_B"},
		{"잘못됨만", &config.ConfigError{Invalid: []string{"TC_C"}}, "config error: invalid: TC_C"},
		{"둘 다", &config.ConfigError{Missing: []string{"TC_A"}, Invalid: []string{"TC_C"}}, "config error: missing: TC_A; invalid: TC_C"},
	}
	for _, tt := range tests {
		t.Run("OPS-06 "+tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.want {
				t.Fatalf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}
