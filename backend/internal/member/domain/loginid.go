package domain

import "strings"

// 로그인 식별자 길이(Q-82).
const (
	LoginIDMinLen = 4
	LoginIDMaxLen = 20
)

// LoginID는 시스템 전체에서 유일하고 바뀌지 않는 로그인 식별자다(BR-02).
type LoginID struct{ v string }

// NewLoginID는 4~20자의 영문 소문자·숫자·밑줄만 허용한다(Q-82). 공백은 다듬지 않는다.
func NewLoginID(s string) (LoginID, error) {
	if strings.TrimSpace(s) == "" {
		return LoginID{}, newFieldError(FieldLoginID, CodeRequired, nil)
	}
	if len(s) < LoginIDMinLen || len(s) > LoginIDMaxLen {
		return LoginID{}, newFieldError(FieldLoginID, CodeFormatInvalid, nil)
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return LoginID{}, newFieldError(FieldLoginID, CodeFormatInvalid, nil)
		}
	}
	return LoginID{v: s}, nil
}

// String은 로그인 식별자 문자열이다.
func (l LoginID) String() string { return l.v }
