package config_test

// SMTP 설정 시험(BE-12, OPS-01, OPS-06, 아키텍처 4.3절). TC_SMTP_HOST, PORT, TLS, USERNAME, PASSWORD, FROM.

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"tcalendar/backend/internal/platform/config"
)

const smtpFrom = "TCalendar <no-reply@tcalendar.example>"

func devEnv(overrides map[string]string, drop ...string) map[string]string {
	m := envMap(map[string]string{"TC_ENV": "development"}, "TC_SMTP_HOST", "TC_SMTP_FROM")
	for k, v := range overrides {
		m[k] = v
	}
	for _, k := range drop {
		delete(m, k)
	}
	return m
}

func TestLoad_OPS01_SMTPDefaultsAndValues(t *testing.T) {
	type want struct {
		host, tls, from, user, pass string
		port                        int
	}
	tests := []struct {
		name string
		env  map[string]string
		want want
	}{
		{"개발 기본값은 로컬 Mailpit", devEnv(nil),
			want{"127.0.0.1", "none", "TCalendar <no-reply@tcalendar.localhost>", "", "", 1025}},
		{"개발에서 호스트와 발신 주소 지정", devEnv(map[string]string{"TC_SMTP_HOST": "mailpit", "TC_SMTP_FROM": smtpFrom}),
			want{"mailpit", "none", smtpFrom, "", "", 1025}},
		{"개발에서 starttls를 고르면 포트 587", devEnv(map[string]string{"TC_SMTP_TLS": "starttls"}),
			want{"127.0.0.1", "starttls", "TCalendar <no-reply@tcalendar.localhost>", "", "", 587}},
		{"개발에서 tls를 고르면 포트 465", devEnv(map[string]string{"TC_SMTP_TLS": "tls"}),
			want{"127.0.0.1", "tls", "TCalendar <no-reply@tcalendar.localhost>", "", "", 465}},
		{"포트를 지정하면 기본 포트보다 우선", devEnv(map[string]string{"TC_SMTP_TLS": "tls", "TC_SMTP_PORT": "2465"}),
			want{"127.0.0.1", "tls", "TCalendar <no-reply@tcalendar.localhost>", "", "", 2465}},
		{"포트 경계 1과 65535", devEnv(map[string]string{"TC_SMTP_PORT": "65535"}),
			want{"127.0.0.1", "none", "TCalendar <no-reply@tcalendar.localhost>", "", "", 65535}},
		{"운영 기본은 starttls 587", envMap(nil),
			want{"smtp.example.com", "starttls", smtpFrom, "", "", 587}},
		{"운영 tls는 465", envMap(map[string]string{"TC_SMTP_TLS": "tls"}),
			want{"smtp.example.com", "tls", smtpFrom, "", "", 465}},
		{"운영에서 인증 정보 한 쌍", envMap(map[string]string{"TC_SMTP_USERNAME": "mailer", "TC_SMTP_PASSWORD": "s3cr3t-smtp-pw"}),
			want{"smtp.example.com", "starttls", smtpFrom, "mailer", "s3cr3t-smtp-pw", 587}},
		{"주소만 있는 발신 주소도 된다", envMap(map[string]string{"TC_SMTP_FROM": "no-reply@tcalendar.example"}),
			want{"smtp.example.com", "starttls", "no-reply@tcalendar.example", "", "", 587}},
		{"빈 문자열은 빠진 것으로 보아 개발 기본값", devEnv(map[string]string{"TC_SMTP_HOST": "", "TC_SMTP_TLS": "", "TC_SMTP_PORT": ""}),
			want{"127.0.0.1", "none", "TCalendar <no-reply@tcalendar.localhost>", "", "", 1025}},
	}
	for _, tt := range tests {
		t.Run("OPS-01 "+tt.name, func(t *testing.T) {
			c, err := config.Load(lookupFrom(tt.env))
			if err != nil {
				t.Fatalf("Load = %v", err)
			}
			got := want{c.SMTPHost, c.SMTPTLS, c.SMTPFrom, c.SMTPUsername, c.SMTPPassword, c.SMTPPort}
			if got != tt.want {
				t.Fatalf("SMTP = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// 운영의 SMTP 호스트·발신 주소는 serve에만 필요하다. Load(migrate 포함)는 통과하고 ValidateServe가 빠진 키를 알린다(OPS-01, JWT 키와 같은 방식).
func TestLoad_OPS01_SMTPRequiredOnlyForServe(t *testing.T) {
	tests := []struct {
		name        string
		env         map[string]string
		wantMissing []string
	}{
		{"운영에서 호스트 없음", envMap(nil, "TC_SMTP_HOST"), []string{"TC_SMTP_HOST"}},
		{"운영에서 발신 주소 없음", envMap(nil, "TC_SMTP_FROM"), []string{"TC_SMTP_FROM"}},
		{"운영에서 둘 다 없음(정렬)", envMap(nil, "TC_SMTP_HOST", "TC_SMTP_FROM"), []string{"TC_SMTP_FROM", "TC_SMTP_HOST"}},
		{"운영에서 빈 문자열은 없음", envMap(map[string]string{"TC_SMTP_HOST": "", "TC_SMTP_FROM": ""}), []string{"TC_SMTP_FROM", "TC_SMTP_HOST"}},
	}
	for _, tt := range tests {
		t.Run("OPS-01 "+tt.name, func(t *testing.T) {
			cfg, err := config.Load(lookupFrom(tt.env))
			if err != nil {
				t.Fatalf("Load = %v, want nil (migrate는 SMTP가 필요 없다)", err)
			}
			var ce *config.ConfigError
			if err := cfg.ValidateServe(); !errors.As(err, &ce) {
				t.Fatalf("ValidateServe = %v, want ConfigError", err)
			}
			for _, k := range tt.wantMissing {
				found := false
				for _, m := range ce.Missing {
					found = found || m == k
				}
				if !found {
					t.Fatalf("ValidateServe missing = %v, want to include %s", ce.Missing, k)
				}
			}
		})
	}
}

func TestLoad_OPS01_SMTPInvalidValues(t *testing.T) {
	tests := []struct {
		name        string
		env         map[string]string
		wantInvalid []string
	}{
		{"운영에서 TLS 없음(none) 거부", envMap(map[string]string{"TC_SMTP_TLS": "none"}), []string{"TC_SMTP_TLS"}},
		{"모르는 TLS 방식", envMap(map[string]string{"TC_SMTP_TLS": "ssl"}), []string{"TC_SMTP_TLS"}},
		{"개발에서도 모르는 TLS 방식", devEnv(map[string]string{"TC_SMTP_TLS": "STARTTLS"}), []string{"TC_SMTP_TLS"}},
		{"포트 0", envMap(map[string]string{"TC_SMTP_PORT": "0"}), []string{"TC_SMTP_PORT"}},
		{"포트 65536", envMap(map[string]string{"TC_SMTP_PORT": "65536"}), []string{"TC_SMTP_PORT"}},
		{"포트 숫자 아님", envMap(map[string]string{"TC_SMTP_PORT": "smtp"}), []string{"TC_SMTP_PORT"}},
		{"발신 주소 형식 오류", envMap(map[string]string{"TC_SMTP_FROM": "not an address"}), []string{"TC_SMTP_FROM"}},
		{"개발에서도 발신 주소 형식 오류", devEnv(map[string]string{"TC_SMTP_FROM": "@@"}), []string{"TC_SMTP_FROM"}},
		{"사용자 이름만 있음", envMap(map[string]string{"TC_SMTP_USERNAME": "mailer"}), []string{"TC_SMTP_PASSWORD", "TC_SMTP_USERNAME"}},
		{"비밀번호만 있음", envMap(map[string]string{"TC_SMTP_PASSWORD": "pw-only-value"}), []string{"TC_SMTP_PASSWORD", "TC_SMTP_USERNAME"}},
	}
	for _, tt := range tests {
		t.Run("OPS-01 "+tt.name, func(t *testing.T) {
			_, err := config.Load(lookupFrom(tt.env))
			var ce *config.ConfigError
			if !errors.As(err, &ce) || !reflect.DeepEqual(ce.Invalid, tt.wantInvalid) || len(ce.Missing) != 0 {
				t.Fatalf("Load = %v, want invalid %v", err, tt.wantInvalid)
			}
			for _, secret := range []string{"pw-only-value", "not an address"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("OPS-06 오류에 값 %q가 있다: %v", secret, err)
				}
			}
		})
	}
}

func TestValidateServe_OPS01_RequiresSMTPHostAndFrom(t *testing.T) {
	base := config.Config{
		Env: config.EnvDevelopment, DatabaseURL: secretURL, PublicOrigin: "https://tcalendar.example",
		JWTKeyID: "k1", JWTSecret: cfgSecret1, SMTPHost: "127.0.0.1", SMTPFrom: smtpFrom,
	}
	tests := []struct {
		name    string
		mutate  func(c *config.Config)
		missing []string
	}{
		{"모두 있음", func(*config.Config) {}, nil},
		{"호스트 없음", func(c *config.Config) { c.SMTPHost = "" }, []string{"TC_SMTP_HOST"}},
		{"발신 주소 없음", func(c *config.Config) { c.SMTPFrom = "" }, []string{"TC_SMTP_FROM"}},
		{"전부 없음(정렬)", func(c *config.Config) { c.SMTPHost, c.SMTPFrom, c.JWTKeyID = "", "", "" },
			[]string{"TC_JWT_KEY_ID", "TC_SMTP_FROM", "TC_SMTP_HOST"}},
	}
	for _, tt := range tests {
		t.Run("OPS-01 "+tt.name, func(t *testing.T) {
			c := base
			tt.mutate(&c)
			err := c.ValidateServe()
			if tt.missing == nil {
				if err != nil {
					t.Fatalf("ValidateServe = %v", err)
				}
				return
			}
			var ce *config.ConfigError
			if !errors.As(err, &ce) || !reflect.DeepEqual(ce.Missing, tt.missing) {
				t.Fatalf("ValidateServe = %v, want missing %v", err, tt.missing)
			}
		})
	}
}
