package domain

import (
	"strings"
	"unicode/utf8"
)

// 표시 이름 길이(BR-03, Q-85).
const (
	DisplayNameMinLen = 1
	DisplayNameMaxLen = 30
)

// DisplayName은 앞뒤 공백을 제거한 1~30 코드 포인트 표시 이름이다.
type DisplayName struct{ v string }

// NewDisplayName은 앞뒤 공백을 제거한 뒤 길이를 검사한다. 공백만 있으면 REQUIRED다(Q-85).
func NewDisplayName(s string) (DisplayName, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return DisplayName{}, newFieldError(FieldDisplayName, CodeRequired, nil)
	}
	if utf8.RuneCountInString(s) > DisplayNameMaxLen {
		return DisplayName{}, newFieldError(FieldDisplayName, CodeLengthOutOfRange,
			map[string]any{"min": DisplayNameMinLen, "max": DisplayNameMaxLen})
	}
	return DisplayName{v: s}, nil
}

// String은 표시 이름 문자열이다.
func (d DisplayName) String() string { return d.v }
