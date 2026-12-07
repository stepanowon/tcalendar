package jobs

import (
	"log/slog"

	"uuid"
)

// MailArgs는 메일 발송 작업의 공용 인자다.
// 작업 인자 규칙(데이터 모델 7.6절, NFR-28): 작업 종류, 대상 레코드 ID, (레코드에서 다시 읽을 수 없을 때만) 받는 주소만 넣는다.
// 링크 값 같은 비밀은 넣지 않는다. 받는 주소는 로그에 남기지 않는다(OPS-06).
type MailArgs struct {
	// MailType은 메일 종류(예: "verify_email")다. JSON 키는 "kind"다.
	// River의 JobArgs.Kind() 메서드와 이름이 겹치므로 필드 이름은 MailType이다.
	MailType string `json:"kind"`
	// RecordID는 대상 레코드(링크 레코드 ID 또는 회원 ID)다.
	RecordID uuid.UUID `json:"record_id"`
	// To는 레코드에서 다시 읽을 수 없을 때만 채우는 받는 주소다.
	To string `json:"to,omitempty"`
}

// Kind는 River 작업 종류다.
func (MailArgs) Kind() string { return "mail" }

// LogValue는 slog에 인자를 넘겨도 받는 주소가 남지 않게 한다(OPS-06).
func (a MailArgs) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("mail_type", a.MailType),
		slog.String("record_id", a.RecordID.String()),
	)
}
