package domain

import "unicode/utf8"

// 비밀번호 길이(Q-80, 코드 포인트 기준).
const (
	PasswordMinLen = 8
	PasswordMaxLen = 64
)

// ValidatePassword는 비밀번호 정책(8~64자, 영문자와 숫자 각 1자 이상)을 검사한다(Q-80).
// 앞뒤 공백을 제거하지 않는다. 로그인 식별자와의 비교는 ValidatePasswordFor가 한다.
func ValidatePassword(pw string) error {
	if pw == "" {
		return newFieldError(FieldPassword, CodeRequired, nil)
	}
	n := utf8.RuneCountInString(pw)
	letter, digit := false, false
	for _, r := range pw {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			letter = true
		case r >= '0' && r <= '9':
			digit = true
		}
	}
	if n < PasswordMinLen || n > PasswordMaxLen || !letter || !digit {
		return newFieldError(FieldPassword, CodePasswordPolicyViolation,
			map[string]any{"minLength": PasswordMinLen, "maxLength": PasswordMaxLen})
	}
	return nil
}

// ValidatePasswordFor는 ValidatePassword에 더해 로그인 식별자와 같은 비밀번호를 거부한다(Q-80).
func ValidatePasswordFor(pw string, loginID LoginID) error {
	if err := ValidatePassword(pw); err != nil {
		return err
	}
	if pw == loginID.String() {
		return newFieldError(FieldPassword, CodePasswordSameAsLoginID, nil)
	}
	return nil
}
