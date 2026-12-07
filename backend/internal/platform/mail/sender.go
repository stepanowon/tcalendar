package mail

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	gomail "github.com/wneessen/go-mail"
)

// TLSMode는 SMTP 연결 암호화 방식이다.
type TLSMode string

const (
	// TLSStartTLS는 587 포트 STARTTLS(필수)다.
	TLSStartTLS TLSMode = "starttls"
	// TLSImplicit은 465 포트 암묵적 TLS다.
	TLSImplicit TLSMode = "tls"
	// TLSNone은 암호화 없음이다. 개발용 Mailpit 전용이다.
	TLSNone TLSMode = "none"
)

// Config는 SMTP 제출 설정이다. Username이 비어 있으면 인증하지 않는다.
type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	TLS      TLSMode
	From     string
}

// Message는 텍스트 메일 한 통이다.
type Message struct {
	To, Subject, TextBody string
}

// Sender는 go-mail로 SMTP 제출을 한다. 동시 사용에 안전하다(전송마다 연결을 새로 만든다).
type Sender struct {
	cfg Config
}

const sendTimeout = 30 * time.Second

// NewSender는 설정 형식을 검증하고 Sender를 만든다.
func NewSender(cfg Config) (*Sender, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, errors.New("mail: host is required")
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return nil, fmt.Errorf("mail: port %d out of range", cfg.Port)
	}
	switch cfg.TLS {
	case TLSStartTLS, TLSImplicit, TLSNone:
	default:
		return nil, fmt.Errorf("mail: unknown tls mode %q", cfg.TLS)
	}
	if _, err := mail.ParseAddress(cfg.From); err != nil {
		return nil, errors.New("mail: invalid from address")
	}
	return &Sender{cfg: cfg}, nil
}

// Send는 메시지를 SMTP로 제출한다. 오류에는 비밀번호와 받는 주소를 넣지 않는다.
func (s *Sender) Send(ctx context.Context, m Message) error {
	if strings.ContainsAny(m.Subject, "\r\n") {
		return errors.New("mail: subject must not contain line breaks")
	}
	msg := gomail.NewMsg()
	if err := msg.From(s.cfg.From); err != nil {
		return errors.New("mail: invalid from address")
	}
	if err := msg.To(m.To); err != nil {
		return errors.New("mail: invalid recipient address")
	}
	msg.Subject(m.Subject)
	msg.SetBodyString(gomail.TypeTextPlain, m.TextBody)
	msg.SetCharset(gomail.CharsetUTF8)

	opts := []gomail.Option{
		gomail.WithPort(s.cfg.Port),
		gomail.WithTimeout(sendTimeout),
	}
	switch s.cfg.TLS {
	case TLSStartTLS:
		opts = append(opts, gomail.WithTLSPolicy(gomail.TLSMandatory))
	case TLSImplicit:
		opts = append(opts, gomail.WithSSL())
	case TLSNone:
		opts = append(opts, gomail.WithTLSPolicy(gomail.NoTLS))
	}
	if s.cfg.Username != "" {
		opts = append(opts,
			gomail.WithSMTPAuth(gomail.SMTPAuthAutoDiscover),
			gomail.WithUsername(s.cfg.Username),
			gomail.WithPassword(s.cfg.Password))
	}
	c, err := gomail.NewClient(s.cfg.Host, opts...)
	if err != nil {
		return fmt.Errorf("mail: new client: %w", sanitize(err, s.cfg, m))
	}
	if err := c.DialAndSendWithContext(ctx, msg); err != nil {
		return fmt.Errorf("mail: send: %w", sanitize(err, s.cfg, m))
	}
	return nil
}

// sanitize는 오류 문자열에서 비밀번호와 받는 주소를 지운 새 오류를 돌려준다.
// context 취소·기한 초과는 errors.Is로 확인할 수 있게 원 오류를 유지한다.
func sanitize(err error, cfg Config, m Message) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	text := err.Error()
	for _, secret := range []string{cfg.Password, m.To} {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, "[redacted]")
		}
	}
	return errors.New(text)
}
