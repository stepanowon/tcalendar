package domain_test

import (
	"strings"
	"testing"

	"tcalendar/backend/internal/member/domain"
)

func TestDisplayName_AC03_BR03_Q85_Boundary(t *testing.T) {
	tests := []struct {
		name  string
		input string
		code  string
	}{
		{"ASCII 30자 통과", rep("a", 30), ""},
		{"ASCII 31자 실패", rep("a", 31), domain.CodeLengthOutOfRange},
		{"한글 30자 통과(코드 포인트 기준, 90바이트)", rep("가", 30), ""},
		{"한글 31자 실패", rep("가", 31), domain.CodeLengthOutOfRange},
		{"이모지 30자 통과(4바이트)", rep("😀", 30), ""},
		{"이모지 31자 실패", rep("😀", 31), domain.CodeLengthOutOfRange},
		{"1자 통과", "김", ""},
		{"앞뒤 공백은 제거 후 30자 통과", "  " + rep("가", 30) + "\t", ""},
		{"앞뒤 공백 제거 후 31자 실패", " " + rep("가", 31) + " ", domain.CodeLengthOutOfRange},
		{"0자 실패", "", domain.CodeRequired},
		{"공백만 실패", "   ", domain.CodeRequired},
		{"전각 공백과 탭만 실패", "　\t\n", domain.CodeRequired},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.NewDisplayName(tc.input)
			wantFieldError(t, err, domain.FieldDisplayName, tc.code)
			if tc.code == "" && got.String() != strings.TrimSpace(tc.input) {
				t.Fatalf("String()=%q, 기대 %q", got.String(), strings.TrimSpace(tc.input))
			}
		})
	}
}

func TestDisplayName_AC03_LengthParams(t *testing.T) {
	_, err := domain.NewDisplayName(rep("a", 31))
	var fe domain.FieldError
	if !asFieldError(err, &fe) {
		t.Fatalf("FieldError 기대: %v", err)
	}
	p := fe.Params()
	if p["min"] != 1 || p["max"] != 30 {
		t.Fatalf("params=%v, 기대 min=1 max=30", p)
	}
	p["max"] = 99 // 복사본이라 원본에 영향이 없어야 한다
	if fe.Params()["max"] != 30 {
		t.Fatal("Params()는 복사본이어야 한다")
	}
}

func TestFieldError_Q85_NoParamsIsNil(t *testing.T) {
	_, err := domain.NewDisplayName("")
	var fe domain.FieldError
	if !asFieldError(err, &fe) || fe.Params() != nil {
		t.Fatalf("params 없는 오류의 Params()는 nil이어야 한다: %v", err)
	}
	if !strings.Contains(fe.Error(), "displayName") {
		t.Fatalf("Error()에 필드 이름이 있어야 한다: %q", fe.Error())
	}
}
