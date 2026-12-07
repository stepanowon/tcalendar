package domain_test

import (
	"testing"

	"tcalendar/backend/internal/member/domain"
)

func TestPassword_AC03_Q80_Policy(t *testing.T) {
	tests := []struct {
		name  string
		input string
		code  string
	}{
		{"8자 영문+숫자 통과", "abcdefg1", ""},
		{"7자 실패", "abcdef1", domain.CodePasswordPolicyViolation},
		{"영문만 실패", "abcdefghij", domain.CodePasswordPolicyViolation},
		{"숫자만 실패", "1234567890", domain.CodePasswordPolicyViolation},
		{"한글+숫자는 영문자가 없어 실패", "가나다라마바사1", domain.CodePasswordPolicyViolation},
		{"코드 포인트 7자(바이트 13)는 실패", "가나다라ab1", domain.CodePasswordPolicyViolation},
		{"코드 포인트 8자(한글 섞임)는 통과", "가나다라abc1", ""},
		{"대문자 영문+숫자 통과", "ABCDEFG1", ""},
		{"특수문자 포함 통과", "abc!@#$1", ""},
		{"64자 통과", rep("a", 63) + "1", ""},
		{"65자 실패", rep("a", 64) + "1", domain.CodePasswordPolicyViolation},
		{"앞뒤 공백을 제거하지 않아 공백 포함 8자 통과", " abcde1 ", ""},
		{"빈 값은 필수", "", domain.CodeRequired},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			wantFieldError(t, domain.ValidatePassword(tc.input), domain.FieldPassword, tc.code)
		})
	}
}

func TestPassword_Q80_PolicyParams(t *testing.T) {
	err := domain.ValidatePassword("abc1")
	var fe domain.FieldError
	if !asFieldError(err, &fe) {
		t.Fatalf("FieldError 기대: %v", err)
	}
	if p := fe.Params(); p["minLength"] != 8 || p["maxLength"] != 64 {
		t.Fatalf("params=%v", p)
	}
}

func TestPassword_Q80_SameAsLoginID(t *testing.T) {
	id, err := domain.NewLoginID("kim12345")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, pw, code string
	}{
		{"로그인 식별자와 같으면 실패", "kim12345", domain.CodePasswordSameAsLoginID},
		{"대소문자가 다르면 같지 않음", "Kim12345", ""},
		{"다른 값 통과", "design2027", ""},
		{"정책 위반이 먼저", "kim1", domain.CodePasswordPolicyViolation},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			wantFieldError(t, domain.ValidatePasswordFor(tc.pw, id), domain.FieldPassword, tc.code)
		})
	}
}
