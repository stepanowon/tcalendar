// 작업 인자 규칙 단위 시험(BE-06, OPS-06).
package jobs_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/riverqueue/river"
	"uuid"

	"tcalendar/backend/internal/platform/jobs"
)

var _ river.JobArgs = jobs.MailArgs{}

func TestMailArgs_ADR07_KindIsMail(t *testing.T) {
	if got := (jobs.MailArgs{}).Kind(); got != "mail" {
		t.Fatalf("Kind() = %q, want mail", got)
	}
}

// OPS-06: 작업 인자에는 레코드 ID와 받는 주소(와 메일 종류)만 둔다.
func TestMailArgs_OPS06_JSONHasOnlyAllowedFields(t *testing.T) {
	b, err := json.Marshal(jobs.MailArgs{MailType: "k", RecordID: uuid.Nil(), To: "a@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if len(m) != 3 {
		t.Fatalf("필드 수 = %d (%s), want 3", len(m), b)
	}
}

// OPS-06: 로그에 인자를 그대로 넘겨도 받는 주소가 남지 않는다.
func TestMailArgs_OPS06_LogValueOmitsAddress(t *testing.T) {
	a := jobs.MailArgs{MailType: "verify_email", RecordID: uuid.NewV7(), To: "secret@example.com"}
	var buf bytes.Buffer
	l := slog.New(slog.NewTextHandler(&buf, nil))
	l.Info("작업", "args", a)
	if strings.Contains(buf.String(), "secret@example.com") {
		t.Fatalf("로그에 받는 주소가 있다: %s", buf.String())
	}
	if !strings.Contains(buf.String(), a.RecordID.String()) {
		t.Fatalf("로그에 레코드 ID가 없다: %s", buf.String())
	}
}

func TestNewClient_ADR07_NilPoolIsError(t *testing.T) {
	if _, err := jobs.NewClient(nil, river.NewWorkers(), nil, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("pool이 nil인데 오류가 없다")
	}
}
