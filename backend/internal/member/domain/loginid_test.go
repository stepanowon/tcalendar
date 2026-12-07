package domain_test

import (
	"testing"

	"tcalendar/backend/internal/member/domain"
)

func TestLoginID_Q82_Boundary(t *testing.T) {
	tests := []struct {
		name, in, code string
	}{
		{"4자 통과", "kim1", ""},
		{"3자 실패", "kim", domain.CodeFormatInvalid},
		{"20자 통과", rep("a", 20), ""},
		{"21자 실패", rep("a", 21), domain.CodeFormatInvalid},
		{"밑줄 통과", "doyun_h", ""},
		{"밑줄만 4자 통과", "____", ""},
		{"숫자만 통과", "12345", ""},
		{"대문자 실패", "Kim01", domain.CodeFormatInvalid},
		{"하이픈 실패", "kim-01", domain.CodeFormatInvalid},
		{"점 실패", "kim.01", domain.CodeFormatInvalid},
		{"@ 실패(이메일과 구별)", "kim@example", domain.CodeFormatInvalid},
		{"공백 포함 실패", "kim 01", domain.CodeFormatInvalid},
		{"앞 공백은 다듬지 않아 실패", " kim01", domain.CodeFormatInvalid},
		{"한글 실패", "김민수김민수", domain.CodeFormatInvalid},
		{"전각 영문 실패", "ｋｉｍ０１", domain.CodeFormatInvalid},
		{"빈 값은 필수", "", domain.CodeRequired},
		{"공백만은 필수", "   ", domain.CodeRequired},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.NewLoginID(tc.in)
			wantFieldError(t, err, domain.FieldLoginID, tc.code)
			if tc.code == "" && got.String() != tc.in {
				t.Fatalf("String()=%q", got.String())
			}
		})
	}
}
