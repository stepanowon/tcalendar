package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const secretPassword = "S3cr3tPassw0rd"

func lookupFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func stderrRecords(t *testing.T, s string) []map[string]any {
	t.Helper()
	var recs []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		if line == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("stderr line is not JSON: %q: %v", line, err)
		}
		recs = append(recs, rec)
	}
	return recs
}

func missingKeys(t *testing.T, recs []map[string]any) []string {
	t.Helper()
	for _, rec := range recs {
		if rec["msg"] != "config invalid" {
			continue
		}
		raw, ok := rec["missing_keys"].([]any)
		if !ok {
			t.Fatalf("missing_keys is not an array: %v", rec["missing_keys"])
		}
		var keys []string
		for _, k := range raw {
			keys = append(keys, k.(string))
		}
		return keys
	}
	t.Fatalf("no \"config invalid\" record in %v", recs)
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestRun_OPS01_MissingConfigFailsServe(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		env         map[string]string
		wantMissing []string
	}{
		{"설정 전혀 없음 serve", []string{"serve"}, map[string]string{}, []string{"TC_ENV", "TC_DATABASE_URL"}},
		{"설정 전혀 없음 migrate", []string{"migrate"}, map[string]string{}, []string{"TC_ENV", "TC_DATABASE_URL"}},
		{"DATABASE_URL만 없음", []string{"serve"}, map[string]string{"TC_ENV": "development"}, []string{"TC_DATABASE_URL"}},
		{"production에서 LOG_DIR 없음", []string{"serve"}, map[string]string{"TC_ENV": "production", "TC_DATABASE_URL": "postgres://u:" + secretPassword + "@h/db"}, []string{"TC_LOG_DIR"}},
	}
	for _, tt := range tests {
		t.Run("OPS-01 "+tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(context.Background(), tt.args, lookupFrom(tt.env), &stdout, &stderr)
			if code != 1 {
				t.Fatalf("exit code = %d, want 1 (stderr=%s)", code, stderr.String())
			}
			keys := missingKeys(t, stderrRecords(t, stderr.String()))
			for _, k := range tt.wantMissing {
				if !contains(keys, k) {
					t.Errorf("missing_keys %v lacks %s", keys, k)
				}
			}
			if strings.Contains(stderr.String(), secretPassword) || strings.Contains(stdout.String(), secretPassword) {
				t.Error("secret value leaked to output")
			}
		})
	}
}

func TestRun_OPS01_InvalidConfigDoesNotLeakValues(t *testing.T) {
	env := map[string]string{
		"TC_ENV":          "development",
		"TC_DATABASE_URL": "mysql://app:" + secretPassword + "@h/db",
	}
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"serve"}, lookupFrom(env), &stdout, &stderr); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if strings.Contains(stderr.String(), secretPassword) || strings.Contains(stdout.String(), secretPassword) {
		t.Fatalf("secret leaked: stderr=%s stdout=%s", stderr.String(), stdout.String())
	}
	stderrRecords(t, stderr.String()) // JSON 형식 확인
}

func TestRun_PR05_BadModeExitsWithUsageCode(t *testing.T) {
	validEnv := map[string]string{"TC_ENV": "development", "TC_DATABASE_URL": "postgres://u:p@h/db"}
	tests := []struct {
		name string
		args []string
		env  map[string]string
	}{
		{"인수 없음", nil, validEnv},
		{"빈 인수", []string{}, validEnv},
		{"알 수 없는 모드", []string{"bogus"}, validEnv},
		{"대소문자 다른 모드", []string{"Serve"}, validEnv},
	}
	for _, tt := range tests {
		t.Run("PR-05 "+tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(context.Background(), tt.args, lookupFrom(tt.env), &stdout, &stderr); code != 2 {
				t.Fatalf("exit code = %d, want 2 (stderr=%s)", code, stderr.String())
			}
			if stderr.Len() == 0 {
				t.Error("expected a usage message on stderr")
			}
		})
	}
}

func devEnv() map[string]string {
	return map[string]string{"TC_ENV": "development", "TC_DATABASE_URL": "postgres://u@localhost:5432/db"}
}

const (
	serveOrigin    = "https://tcalendar.example"
	serveJWTSecret = "serve-test-jwt-secret-0123456789abcdef"
)

// serveEnvFor는 serve 모드에 필요한 설정(BE-13: 공개 출처, JWT 키)을 모두 갖춘 development 환경이다.
func serveEnvFor(databaseURL string) map[string]string {
	return map[string]string{
		"TC_ENV": "development", "TC_DATABASE_URL": databaseURL,
		"TC_PUBLIC_ORIGIN": serveOrigin, "TC_JWT_KEY_ID": "k1", "TC_JWT_SECRET": serveJWTSecret,
	}
}

// BE-13 수정: 이 시험은 원래 "serve가 DB·서버 설정 없이도 ctx가 끝나면 종료 코드 0으로 멈춘다"를 확인했다.
// BE-13부터 serve는 DB 연결과 TC_PUBLIC_ORIGIN, TC_JWT_KEY_ID·TC_JWT_SECRET이 필요하다(docs/9-plan.md BE-13,
// 아키텍처 7.1절, OPS-01). 그래서 이 시험은 "serve 설정이 없으면 시작 단계에서 종료 코드 1이고 빠진 키만 알린다"로
// 기대값을 바꿨다. "ctx가 끝나면 정상 종료(0)"는 실제 DB가 필요해 serve_integration_test.go의
// TestServe_PR05_Q272_Q132_EP01_Integration의 "PR-05 ctx 취소" 하위 시험으로 옮겼다.
func TestRun_OPS01_ServeWithoutServeConfigFailsBeforeListening(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	if code := run(ctx, []string{"serve"}, lookupFrom(devEnv()), &stdout, &stderr); code != 1 {
		t.Fatalf("code = %d, want 1 (stderr=%s)", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, `"msg":"starting"`) || strings.Contains(out, `"msg":"stopped"`) || strings.Contains(out, `"msg":"listening"`) {
		t.Fatalf("stdout = %s", out)
	}
	for _, key := range []string{"TC_PUBLIC_ORIGIN", "TC_JWT_KEY_ID", "TC_JWT_SECRET"} {
		if !strings.Contains(out, key) {
			t.Errorf("로그에 빠진 키 %s가 없다: %s", key, out)
		}
	}
	if strings.Contains(out, "u@localhost") {
		t.Error("OPS-06 접속 주소가 로그에 있다")
	}
}

// BE-13 추가: serve 설정이 모두 있어도 DB에 닿지 못하면 조립 단계에서 종료 코드 1이고 비밀이 출력에 없다(OPS-06).
func TestRun_OPS06_ServeFailsWhenDatabaseUnreachable(t *testing.T) {
	env := serveEnvFor("postgres://app:" + secretPassword + "@127.0.0.1:1/tcal?sslmode=disable&connect_timeout=2")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	if code := run(ctx, []string{"serve"}, lookupFrom(env), &stdout, &stderr); code != 1 {
		t.Fatalf("code = %d, want 1 (stdout=%s)", code, stdout.String())
	}
	if !strings.Contains(stdout.String(), `"step":"assemble"`) {
		t.Errorf("assemble 단계 실패 로그가 없다: %s", stdout.String())
	}
	for _, secret := range []string{secretPassword, serveJWTSecret} {
		if strings.Contains(stderr.String(), secret) || strings.Contains(stdout.String(), secret) {
			t.Fatalf("OPS-06 비밀 %q이(가) 출력에 있다", secret)
		}
	}
}

func TestRun_OPS08_MigrateFailsWhenDatabaseUnreachable(t *testing.T) {
	env := map[string]string{
		"TC_ENV":          "development",
		"TC_DATABASE_URL": "postgres://app:" + secretPassword + "@127.0.0.1:1/tcal?sslmode=disable&connect_timeout=2",
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	if code := run(ctx, []string{"migrate"}, lookupFrom(env), &stdout, &stderr); code != 1 {
		t.Fatalf("code = %d, want 1 (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stderr.String(), secretPassword) || strings.Contains(stdout.String(), secretPassword) {
		t.Fatal("OPS-06 secret leaked to output")
	}
}

// BE-13 수정: 원래는 serve가 종료 코드 0으로 멈추는 것까지 확인했다. serve가 DB와 서버 설정을 요구하게 되어
// (BE-13, OPS-01) 이 시험은 "production은 stdout 없이 파일에만 쓴다"는 본래 목적을 유지하면서, serve 설정이 없는
// 시작 실패(종료 코드 1)에서도 시작·오류 로그가 파일에 남는지를 본다. 정상 종료(0) 경우는
// serve_integration_test.go의 TestServe_PR05_Q272_Q132_EP01_Integration의 "Q-272 production" 하위 시험으로 옮겼다.
func TestRun_Q272_ProductionLogsToFile(t *testing.T) {
	dir := t.TempDir()
	// BE-12: 운영은 SMTP 호스트·발신 주소가 필수라 채운다(없으면 설정 오류가 로거보다 먼저 나서 로그 파일이 없다).
	env := map[string]string{
		"TC_ENV": "production", "TC_DATABASE_URL": "postgres://u@localhost/db", "TC_LOG_DIR": dir,
		"TC_SMTP_HOST": "smtp.example.com", "TC_SMTP_FROM": "TCalendar <no-reply@tcalendar.example>",
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	if code := run(ctx, []string{"serve"}, lookupFrom(env), &stdout, &stderr); code != 1 {
		t.Fatalf("code = %d, want 1 (serve 설정 없음)", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("production must not log to stdout: %s", stdout.String())
	}
	files, _ := filepath.Glob(filepath.Join(dir, "tcalendar-*.log"))
	if len(files) != 1 {
		t.Fatalf("want 1 log file, got %v", files)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"msg":"starting"`) || !strings.Contains(string(raw), `"msg":"config invalid"`) {
		t.Fatalf("로그 파일에 시작·설정 오류 기록이 없다: %s", raw)
	}
}

func TestRun_Q272_LoggerInitFailure(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"TC_ENV": "production", "TC_DATABASE_URL": "postgres://u@localhost/db", "TC_LOG_DIR": file}
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"serve"}, lookupFrom(env), &stdout, &stderr); code != 1 {
		t.Fatalf("code = %d", code)
	}
}
