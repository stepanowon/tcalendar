// 메일 발송 설정 검증·템플릿 렌더링 단위 시험(BE-06, 아키텍처 4.3절·5.5절, OPS-06).
package mail_test

import (
	"context"
	"net"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"tcalendar/backend/internal/platform/mail"
)

func validConfig() mail.Config {
	return mail.Config{Host: "smtp.example.com", Port: 587, Username: "u", Password: "s3cret-pw", TLS: "starttls", From: "TCalendar <noreply@example.com>"}
}

func TestNewSender_Arch43_AcceptsValidConfig(t *testing.T) {
	for _, mode := range []mail.TLSMode{"starttls", "tls", "none"} {
		cfg := validConfig()
		cfg.TLS = mode
		if _, err := mail.NewSender(cfg); err != nil {
			t.Errorf("TLS=%q: %v", mode, err)
		}
	}
	cfg := validConfig()
	cfg.From = "noreply@example.com"
	if _, err := mail.NewSender(cfg); err != nil {
		t.Errorf("주소만 있는 From: %v", err)
	}
}

func TestNewSender_Arch43_RejectsInvalidConfig(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*mail.Config)
	}{
		{"From 형식 오류", func(c *mail.Config) { c.From = "not-an-address" }},
		{"From 비어 있음", func(c *mail.Config) { c.From = "" }},
		{"포트 0", func(c *mail.Config) { c.Port = 0 }},
		{"포트 65536", func(c *mail.Config) { c.Port = 65536 }},
		{"포트 음수", func(c *mail.Config) { c.Port = -1 }},
		{"TLS 값 오류", func(c *mail.Config) { c.TLS = "ssl" }},
		{"TLS 비어 있음", func(c *mail.Config) { c.TLS = "" }},
		{"Host 비어 있음", func(c *mail.Config) { c.Host = "" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.mutate(&cfg)
			s, err := mail.NewSender(cfg)
			if err == nil {
				t.Fatalf("오류가 없다: sender=%v", s)
			}
			if strings.Contains(err.Error(), cfg.Password) {
				t.Fatalf("오류 메시지에 비밀번호가 있다: %v", err)
			}
		})
	}
}

// OPS-06: 발송 실패 오류에 받는 주소와 비밀번호를 담지 않는다.
func TestSend_OPS06_FailureDoesNotLeakRecipientOrPassword(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close() // 닫힌 포트

	cfg := validConfig()
	cfg.Host, cfg.Port, cfg.TLS = "127.0.0.1", port, "none"
	s, err := mail.NewSender(cfg)
	if err != nil {
		t.Fatal(err)
	}
	const to = "secret-recipient@example.com"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = s.Send(ctx, mail.Message{To: to, Subject: "제목", TextBody: "본문"})
	if err == nil {
		t.Fatal("닫힌 포트인데 오류가 없다")
	}
	for _, secret := range []string{to, "secret-recipient", cfg.Password} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("오류 메시지에 %q가 있다: %v", secret, err)
		}
	}
}

func TestSend_Arch43_RejectsInvalidRecipient(t *testing.T) {
	s, err := mail.NewSender(validConfig())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Send(ctx, mail.Message{To: "not-an-address", Subject: "s", TextBody: "b"}); err == nil {
		t.Fatal("잘못된 받는 주소인데 오류가 없다")
	}
}

func TestParseTemplates_Arch55_RendersSubjectAndBodyFromTestdata(t *testing.T) {
	tpl, err := mail.ParseTemplates(os.DirFS("testdata"))
	if err != nil {
		t.Fatalf("ParseTemplates: %v", err)
	}
	subject, body, err := tpl.Render("verify", map[string]any{"Name": "홍길동", "Link": "https://tcalendar.example/verify#t"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if subject != "가입 확인 - 홍길동님" {
		t.Errorf("subject = %q", subject)
	}
	if !strings.HasPrefix(body, "안녕하세요, 홍길동님.") || !strings.Contains(body, "https://tcalendar.example/verify#t") {
		t.Errorf("body = %q", body)
	}
	if strings.Contains(body, "Subject:") {
		t.Errorf("본문에 Subject 줄이 남았다: %q", body)
	}
}

func TestParseTemplates_Arch55_RenderSubstitutesData(t *testing.T) {
	tpl, err := mail.ParseTemplates(fstest.MapFS{
		"hello.txt": {Data: []byte("Subject: 안녕 {{.Name}}\n\n본문 {{.Name}}\n")},
		"README.md": {Data: []byte("템플릿이 아님")},
	})
	if err != nil {
		t.Fatal(err)
	}
	subject, body, err := tpl.Render("hello", map[string]string{"Name": "철수"})
	if err != nil {
		t.Fatal(err)
	}
	if subject != "안녕 철수" || strings.TrimSpace(body) != "본문 철수" {
		t.Fatalf("subject=%q body=%q", subject, body)
	}
}

func TestParseTemplates_Arch55_CRLFFileIsAccepted(t *testing.T) {
	tpl, err := mail.ParseTemplates(fstest.MapFS{"a.txt": {Data: []byte("Subject: 제목\r\n\r\n본문\r\n")}})
	if err != nil {
		t.Fatal(err)
	}
	subject, body, err := tpl.Render("a", nil)
	if err != nil || subject != "제목" || strings.TrimSpace(body) != "본문" {
		t.Fatalf("subject=%q body=%q err=%v", subject, body, err)
	}
}

func TestRender_Arch55_UnknownNameIsError(t *testing.T) {
	tpl, err := mail.ParseTemplates(fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := tpl.Render("missing", nil); err == nil {
		t.Fatal("오류가 없다")
	}
}

func TestParseTemplates_Arch55_InvalidFilesAreErrors(t *testing.T) {
	tests := map[string]string{
		"Subject 줄 없음":   "그냥 본문\n",
		"빈 파일":           "",
		"빈 줄 없음":         "Subject: 제목\n본문\n",
		"Subject 문법 오류":  "Subject: {{.Name\n\n본문\n",
		"본문 문법 오류":       "Subject: 제목\n\n{{.Name\n",
		"Subject 줄 여러 개": "Subject: 제목\nX: y\n\n본문\n",
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := mail.ParseTemplates(fstest.MapFS{"bad.txt": {Data: []byte(content)}}); err == nil {
				t.Fatal("오류가 없다")
			}
		})
	}
}

func TestRender_Arch55_ExecutionErrorsAreErrors(t *testing.T) {
	tests := map[string]struct {
		file string
		data any
	}{
		"본문 필드 없음":    {"Subject: 제목\n\n{{.Missing}}\n", map[string]string{}},
		"제목 필드 없음":    {"Subject: {{.Missing}}\n\n본문\n", map[string]string{}},
		"제목에 줄바꿈이 생김": {"Subject: {{.S}}\n\n본문\n", map[string]string{"S": "a\nBcc: x@example.com"}},
		"본문 실행 오류":    {"Subject: 제목\n\n{{.Name.Missing}}\n", map[string]string{"Name": "x"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tpl, err := mail.ParseTemplates(fstest.MapFS{"t.txt": {Data: []byte(tt.file)}})
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := tpl.Render("t", tt.data); err == nil {
				t.Fatal("오류가 없다")
			}
		})
	}
}

func TestSend_Arch43_RejectsSubjectWithLineBreak(t *testing.T) {
	s, err := mail.NewSender(validConfig())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(context.Background(), mail.Message{To: "a@example.com", Subject: "a\r\nBcc: x@example.com", TextBody: "b"}); err == nil {
		t.Fatal("제목에 줄바꿈이 있는데 오류가 없다")
	}
}
