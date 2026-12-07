//go:build integration

// 메일 발송 통합 시험(BE-06 완료 조건 3, 아키텍처 4.3절). Mailpit(dev 프로필)이 떠 있어야 한다.
//
// 실행: TC_TEST_SMTP_ADDR=127.0.0.1:1025 TC_TEST_MAILPIT_URL=http://127.0.0.1:8025 \
//
//	go test -count=1 -tags integration ./internal/platform/mail/...
//
// 두 환경 변수가 없으면 시험은 실패한다(건너뛰지 않는다).
package mail_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"tcalendar/backend/internal/platform/mail"
)

const (
	envSMTPAddr   = "TC_TEST_SMTP_ADDR"
	envMailpitURL = "TC_TEST_MAILPIT_URL"
)

func mustEnv(t *testing.T, key string) string {
	t.Helper()
	v := os.Getenv(key)
	if v == "" {
		t.Fatalf("%s가 없다: 메일 통합 시험은 Mailpit 주소가 필수다(예: 127.0.0.1:1025, http://127.0.0.1:8025)", key)
	}
	return v
}

type mailpitSummary struct {
	ID      string
	Subject string
	To      []struct{ Address string }
}

type mailpitMessage struct {
	Subject string
	Text    string
	To      []struct{ Address string }
}

func mailpitDo(t *testing.T, method, url string, out any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Mailpit %s %s: %v", method, url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Mailpit %s %s = %d", method, url, resp.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("Mailpit 응답 해석: %v", err)
		}
	}
}

func TestSend_Arch43_DeliversToMailpit(t *testing.T) {
	smtpAddr := mustEnv(t, envSMTPAddr)
	apiURL := strings.TrimRight(mustEnv(t, envMailpitURL), "/")

	host, portStr, err := net.SplitHostPort(smtpAddr)
	if err != nil {
		t.Fatalf("%s 형식 오류: %v", envSMTPAddr, err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	mailpitDo(t, http.MethodDelete, apiURL+"/api/v1/messages", nil)

	s, err := mail.NewSender(mail.Config{Host: host, Port: port, TLS: "none", From: "TCalendar <noreply@tcalendar.test>"})
	if err != nil {
		t.Fatalf("NewSender: %v", err)
	}

	subject := fmt.Sprintf("가입 확인 %s", randHex(t))
	to := "receiver@example.com"
	body := "안녕하세요. 한글 본문입니다.\n링크: https://tcalendar.test/verify#abc"

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := s.Send(ctx, mail.Message{To: to, Subject: subject, TextBody: body}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	var found *mailpitSummary
	deadline := time.After(10 * time.Second)
	for found == nil {
		var list struct{ Messages []mailpitSummary }
		mailpitDo(t, http.MethodGet, apiURL+"/api/v1/messages", &list)
		for i := range list.Messages {
			if list.Messages[i].Subject == subject {
				found = &list.Messages[i]
			}
		}
		if found != nil {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("Mailpit에 제목 %q 메일이 도착하지 않았다", subject)
		case <-time.After(200 * time.Millisecond):
		}
	}

	if len(found.To) != 1 || found.To[0].Address != to {
		t.Errorf("받는 주소 = %+v, want %s", found.To, to)
	}
	var msg mailpitMessage
	mailpitDo(t, http.MethodGet, apiURL+"/api/v1/message/"+found.ID, &msg)
	if !strings.Contains(msg.Text, "안녕하세요. 한글 본문입니다.") || !strings.Contains(msg.Text, "https://tcalendar.test/verify#abc") {
		t.Errorf("본문 = %q", msg.Text)
	}
}

func TestSend_Arch43_RenderedTemplateDelivered(t *testing.T) {
	smtpAddr := mustEnv(t, envSMTPAddr)
	apiURL := strings.TrimRight(mustEnv(t, envMailpitURL), "/")
	host, portStr, _ := net.SplitHostPort(smtpAddr)
	port, _ := strconv.Atoi(portStr)

	tpl, err := mail.ParseTemplates(os.DirFS("testdata"))
	if err != nil {
		t.Fatal(err)
	}
	marker := randHex(t)
	subject, text, err := tpl.Render("verify", map[string]any{"Name": marker, "Link": "https://tcalendar.test/x"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := mail.NewSender(mail.Config{Host: host, Port: port, TLS: "none", From: "noreply@tcalendar.test"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := s.Send(ctx, mail.Message{To: "r2@example.com", Subject: subject, TextBody: text}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	deadline := time.After(10 * time.Second)
	for {
		var list struct{ Messages []mailpitSummary }
		mailpitDo(t, http.MethodGet, apiURL+"/api/v1/messages", &list)
		for _, m := range list.Messages {
			if m.Subject == subject {
				return
			}
		}
		select {
		case <-deadline:
			t.Fatalf("제목 %q 메일이 도착하지 않았다", subject)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func randHex(t *testing.T) string {
	t.Helper()
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
