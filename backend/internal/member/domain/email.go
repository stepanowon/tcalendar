package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// 이메일 길이(Q-104, 데이터 모델 3.1절).
const (
	EmailMinLen = 3
	EmailMaxLen = 254
)

// Email은 입력한 표기 그대로(앞뒤 공백 제거) 보관하는 이메일이다(BR-08, Q-104).
type Email struct{ v string }

// NewEmail은 앞뒤 공백을 제거하고 길이(코드 포인트)와 '로컬부분@도메인'(도메인에 점 1개 이상) 형식을 검사한다.
func NewEmail(s string) (Email, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Email{}, newFieldError(FieldEmail, CodeRequired, nil)
	}
	if n := utf8.RuneCountInString(s); n < EmailMinLen || n > EmailMaxLen {
		return Email{}, newFieldError(FieldEmail, CodeLengthOutOfRange,
			map[string]any{"min": EmailMinLen, "max": EmailMaxLen})
	}
	if !validEmailShape(s) {
		return Email{}, newFieldError(FieldEmail, CodeFormatInvalid, nil)
	}
	return Email{v: s}, nil
}

func validEmailShape(s string) bool {
	if strings.IndexFunc(s, unicode.IsSpace) >= 0 || strings.Count(s, "@") != 1 {
		return false
	}
	local, domain, _ := strings.Cut(s, "@")
	if local == "" || !strings.Contains(domain, ".") {
		return false
	}
	for _, label := range strings.Split(domain, ".") {
		if label == "" {
			return false
		}
	}
	return true
}

// String은 입력한 표기 그대로의 이메일이다.
func (e Email) String() string { return e.v }

// Key는 ASCII 영문 A-Z만 소문자로 바꾼 비교 키다. 비ASCII 문자는 바꾸지 않는다(BR-08, Q-181).
func (e Email) Key() string {
	b := []byte(e.v)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}
