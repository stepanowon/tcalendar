package config_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"tcalendar/backend/internal/platform/config"
)

const secretURL = "postgres://app:S3cr3tPassw0rd@db.example.com:5432/tcalendar"

func lookupFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func envMap(overrides map[string]string, drop ...string) map[string]string {
	m := map[string]string{
		"TC_ENV":          "production",
		"TC_DATABASE_URL": secretURL,
		"TC_LOG_DIR":      "/var/log/tcalendar",
		// BE-12: 운영은 TC_SMTP_HOST, TC_SMTP_FROM이 필수가 되어 기본 환경에 채운다(OPS-01). SMTP 검증은 config_smtp_test.go.
		"TC_SMTP_HOST": "smtp.example.com",
		"TC_SMTP_FROM": "TCalendar <no-reply@tcalendar.example>",
	}
	for k, v := range overrides {
		m[k] = v
	}
	for _, k := range drop {
		delete(m, k)
	}
	return m
}

// BE-13: TC_HTTP_ADDR가 기본값(:8080)을 갖게 되어 기대 설정에 HTTPAddr를 더했다(아래 want).
func TestLoad_OPS01_Valid(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want config.Config
	}{
		{
			name: "production 모든 키",
			env:  envMap(map[string]string{"TC_LOG_RETENTION_DAYS": "7"}),
			want: config.Config{HTTPAddr: config.DefaultHTTPAddr, Env: config.EnvProduction, DatabaseURL: secretURL, LogDir: "/var/log/tcalendar", LogRetentionDays: 7},
		},
		{
			name: "development는 LOG_DIR 없이도 된다",
			env:  envMap(map[string]string{"TC_ENV": "development"}, "TC_LOG_DIR"),
			want: config.Config{HTTPAddr: config.DefaultHTTPAddr, Env: config.EnvDevelopment, DatabaseURL: secretURL, LogRetentionDays: 30},
		},
		{
			name: "development에 LOG_DIR가 있어도 된다",
			env:  envMap(map[string]string{"TC_ENV": "development"}),
			want: config.Config{HTTPAddr: config.DefaultHTTPAddr, Env: config.EnvDevelopment, DatabaseURL: secretURL, LogDir: "/var/log/tcalendar", LogRetentionDays: 30},
		},
		{
			name: "postgresql 스킴",
			env:  envMap(map[string]string{"TC_DATABASE_URL": "postgresql://u:p@h/db"}),
			want: config.Config{HTTPAddr: config.DefaultHTTPAddr, Env: config.EnvProduction, DatabaseURL: "postgresql://u:p@h/db", LogDir: "/var/log/tcalendar", LogRetentionDays: 30},
		},
		{
			name: "RETENTION 기본값 30",
			env:  envMap(nil),
			want: config.Config{HTTPAddr: config.DefaultHTTPAddr, Env: config.EnvProduction, DatabaseURL: secretURL, LogDir: "/var/log/tcalendar", LogRetentionDays: 30},
		},
		{
			name: "RETENTION 빈 문자열은 기본값",
			env:  envMap(map[string]string{"TC_LOG_RETENTION_DAYS": ""}),
			want: config.Config{HTTPAddr: config.DefaultHTTPAddr, Env: config.EnvProduction, DatabaseURL: secretURL, LogDir: "/var/log/tcalendar", LogRetentionDays: 30},
		},
		{
			name: "RETENTION 1",
			env:  envMap(map[string]string{"TC_LOG_RETENTION_DAYS": "1"}),
			want: config.Config{HTTPAddr: config.DefaultHTTPAddr, Env: config.EnvProduction, DatabaseURL: secretURL, LogDir: "/var/log/tcalendar", LogRetentionDays: 1},
		},
	}
	for _, tt := range tests {
		t.Run("OPS-01 "+tt.name, func(t *testing.T) {
			got, err := config.Load(lookupFrom(tt.env))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			// BE-12: SMTP 필드는 config_smtp_test.go가 검증한다. 여기서는 기존 필드만 비교한다.
			got.SMTPHost, got.SMTPTLS, got.SMTPFrom, got.SMTPPort = "", "", "", 0
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoad_OPS01_MissingKeys(t *testing.T) {
	tests := []struct {
		name        string
		env         map[string]string
		wantMissing []string
		wantInvalid []string
	}{
		{"TC_ENV 없음", envMap(nil, "TC_ENV"), []string{"TC_ENV"}, nil},
		{"TC_DATABASE_URL 없음", envMap(nil, "TC_DATABASE_URL"), []string{"TC_DATABASE_URL"}, nil},
		{"production에서 TC_LOG_DIR 없음", envMap(nil, "TC_LOG_DIR"), []string{"TC_LOG_DIR"}, nil},
		{"빈 문자열은 빠진 것", envMap(map[string]string{"TC_DATABASE_URL": "", "TC_ENV": ""}), []string{"TC_DATABASE_URL", "TC_ENV"}, nil},
		{"production LOG_DIR 빈 문자열", envMap(map[string]string{"TC_LOG_DIR": ""}), []string{"TC_LOG_DIR"}, nil},
		{"전부 없음 - 정렬", map[string]string{}, []string{"TC_DATABASE_URL", "TC_ENV"}, nil},
		{
			"ENV가 없으면 LOG_DIR는 production이 아니므로 요구하지 않음",
			envMap(nil, "TC_ENV", "TC_LOG_DIR"),
			[]string{"TC_ENV"}, nil,
		},
		{
			"빠짐과 잘못됨 동시",
			envMap(map[string]string{"TC_LOG_RETENTION_DAYS": "abc"}, "TC_DATABASE_URL"),
			[]string{"TC_DATABASE_URL"}, []string{"TC_LOG_RETENTION_DAYS"},
		},
	}
	for _, tt := range tests {
		t.Run("OPS-01 "+tt.name, func(t *testing.T) {
			_, err := config.Load(lookupFrom(tt.env))
			var ce *config.ConfigError
			if !errors.As(err, &ce) {
				t.Fatalf("want *ConfigError, got %T %v", err, err)
			}
			if !reflect.DeepEqual(nilIfEmpty(ce.Missing), tt.wantMissing) {
				t.Errorf("Missing = %v, want %v", ce.Missing, tt.wantMissing)
			}
			if !reflect.DeepEqual(nilIfEmpty(ce.Invalid), tt.wantInvalid) {
				t.Errorf("Invalid = %v, want %v", ce.Invalid, tt.wantInvalid)
			}
		})
	}
}

func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

func TestLoad_OPS01_InvalidKeys(t *testing.T) {
	tests := []struct {
		name        string
		env         map[string]string
		wantInvalid []string
	}{
		{"TC_ENV 알 수 없는 값", envMap(map[string]string{"TC_ENV": "staging"}), []string{"TC_ENV"}},
		{"TC_ENV 대소문자 다름", envMap(map[string]string{"TC_ENV": "Production"}), []string{"TC_ENV"}},
		{"URL http 스킴", envMap(map[string]string{"TC_DATABASE_URL": "http://db.example.com/x"}), []string{"TC_DATABASE_URL"}},
		{"URL 스킴 없음", envMap(map[string]string{"TC_DATABASE_URL": "db.example.com:5432/x"}), []string{"TC_DATABASE_URL"}},
		{"URL mysql 스킴", envMap(map[string]string{"TC_DATABASE_URL": "mysql://u:p@h/db"}), []string{"TC_DATABASE_URL"}},
		{"RETENTION 0", envMap(map[string]string{"TC_LOG_RETENTION_DAYS": "0"}), []string{"TC_LOG_RETENTION_DAYS"}},
		{"RETENTION 음수", envMap(map[string]string{"TC_LOG_RETENTION_DAYS": "-5"}), []string{"TC_LOG_RETENTION_DAYS"}},
		{"RETENTION 숫자 아님", envMap(map[string]string{"TC_LOG_RETENTION_DAYS": "thirty"}), []string{"TC_LOG_RETENTION_DAYS"}},
		{"RETENTION 소수", envMap(map[string]string{"TC_LOG_RETENTION_DAYS": "1.5"}), []string{"TC_LOG_RETENTION_DAYS"}},
		{
			"여러 키 동시 - 정렬",
			envMap(map[string]string{"TC_ENV": "x", "TC_DATABASE_URL": "ftp://h", "TC_LOG_RETENTION_DAYS": "0"}),
			[]string{"TC_DATABASE_URL", "TC_ENV", "TC_LOG_RETENTION_DAYS"},
		},
	}
	for _, tt := range tests {
		t.Run("OPS-01 "+tt.name, func(t *testing.T) {
			_, err := config.Load(lookupFrom(tt.env))
			var ce *config.ConfigError
			if !errors.As(err, &ce) {
				t.Fatalf("want *ConfigError, got %T %v", err, err)
			}
			if !reflect.DeepEqual(ce.Invalid, tt.wantInvalid) {
				t.Errorf("Invalid = %v, want %v", ce.Invalid, tt.wantInvalid)
			}
			if len(ce.Missing) != 0 {
				t.Errorf("Missing = %v, want empty", ce.Missing)
			}
		})
	}
}

func TestLoad_OPS01_ErrorOmitsValues(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		leak []string
	}{
		{
			"스킴이 틀린 URL의 비밀번호",
			envMap(map[string]string{"TC_DATABASE_URL": "mysql://app:S3cr3tPassw0rd@db/x", "TC_ENV": "bogus-env-value"}),
			[]string{"S3cr3tPassw0rd", "mysql://", "bogus-env-value"},
		},
		{
			"RETENTION 값",
			envMap(map[string]string{"TC_LOG_RETENTION_DAYS": "leaky-days"}),
			[]string{"leaky-days", "S3cr3tPassw0rd"},
		},
		{
			"빠진 키가 있어도 다른 값은 노출 안 됨",
			envMap(nil, "TC_ENV"),
			[]string{"S3cr3tPassw0rd", "/var/log/tcalendar"},
		},
	}
	for _, tt := range tests {
		t.Run("OPS-01 "+tt.name, func(t *testing.T) {
			_, err := config.Load(lookupFrom(tt.env))
			if err == nil {
				t.Fatal("want error")
			}
			msg := err.Error()
			for _, s := range tt.leak {
				if strings.Contains(msg, s) {
					t.Errorf("error message leaks %q: %s", s, msg)
				}
			}
			var ce *config.ConfigError
			if errors.As(err, &ce) {
				for _, k := range append(append([]string{}, ce.Missing...), ce.Invalid...) {
					if !strings.HasPrefix(k, "TC_") {
						t.Errorf("non-key entry %q", k)
					}
				}
			}
		})
	}
}
