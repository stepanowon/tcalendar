package domain_test

import (
	"testing"

	"tcalendar/backend/internal/member/domain"
)

func TestEmailKey_BR08_Q104_Q181_CaseInsensitive(t *testing.T) {
	a := mustEmail(t, "Kim@Example.com")
	b := mustEmail(t, "kim@example.com")
	if a.Key() != b.Key() || a.Key() != "kim@example.com" {
		t.Fatalf("Key 불일치: %q vs %q", a.Key(), b.Key())
	}
	if a.String() != "Kim@Example.com" {
		t.Fatalf("입력 표기를 그대로 보관해야 한다: %q", a.String())
	}
}

func TestEmailKey_BR08_Q181_NonASCIINotFolded(t *testing.T) {
	tests := []struct{ in, key string }{
		{"KIM@EXAMPLE.COM", "kim@example.com"},
		{"É@example.com", "É@example.com"},
		{"é@example.com", "é@example.com"},
		{"İ@example.com", "İ@example.com"},
		{"ı@example.com", "ı@example.com"},
		{"김@Example.com", "김@example.com"},
		{"Ｋim@example.com", "Ｋim@example.com"}, // 전각 K
		{"ｋim@example.com", "ｋim@example.com"},
		{"a@EXAMPLE.한국", "a@example.한국"},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			if got := mustEmail(t, tc.in).Key(); got != tc.key {
				t.Fatalf("Key()=%q, 기대 %q", got, tc.key)
			}
		})
	}
	// 대소문자만 다른 비ASCII는 서로 다른 키다.
	if mustEmail(t, "É@example.com").Key() == mustEmail(t, "é@example.com").Key() {
		t.Fatal("비ASCII 대소문자는 같은 키가 되면 안 된다")
	}
}

func TestEmail_Q104_Format(t *testing.T) {
	max254 := rep("a", 249) + "@b.co" // 254자
	tests := []struct {
		name, in, code string
	}{
		{"기본 형식 통과", "lee@example.com", ""},
		{"앞뒤 공백 제거 후 통과", "  lee@example.com \n", ""},
		{"하위 도메인 통과", "a.b+tag@mail.example.co.kr", ""},
		{"254자 통과", max254, ""},
		{"255자 실패", "a" + max254, domain.CodeLengthOutOfRange},
		{"3자 'a@b'는 도메인에 점이 없어 형식 실패", "a@b", domain.CodeFormatInvalid},
		{"2자 실패", "a@", domain.CodeLengthOutOfRange},
		{"빈 값은 필수", "", domain.CodeRequired},
		{"공백만은 필수", "   ", domain.CodeRequired},
		{"@ 없음", "kim.example.com", domain.CodeFormatInvalid},
		{"@ 둘", "a@b@example.com", domain.CodeFormatInvalid},
		{"로컬부분 없음", "@example.com", domain.CodeFormatInvalid},
		{"도메인 없음", "kim@", domain.CodeFormatInvalid},
		{"도메인에 점 없음", "kim@example", domain.CodeFormatInvalid},
		{"도메인 점으로 시작", "kim@.example.com", domain.CodeFormatInvalid},
		{"도메인 점으로 끝", "kim@example.com.", domain.CodeFormatInvalid},
		{"도메인 연속 점", "kim@example..com", domain.CodeFormatInvalid},
		{"내부 공백", "k im@example.com", domain.CodeFormatInvalid},
		{"내부 탭", "kim@exam\tple.com", domain.CodeFormatInvalid},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := domain.NewEmail(tc.in)
			wantFieldError(t, err, domain.FieldEmail, tc.code)
		})
	}
}

func TestEmail_Q104_LengthCountsCodePoints(t *testing.T) {
	// 한글 로컬부분 249자(코드 포인트) + "@b.co" = 254자, 바이트로는 254를 훨씬 넘는다.
	if _, err := domain.NewEmail(rep("김", 249) + "@b.co"); err != nil {
		t.Fatalf("254 코드 포인트는 통과해야 한다: %v", err)
	}
	_, err := domain.NewEmail(rep("김", 250) + "@b.co")
	wantFieldError(t, err, domain.FieldEmail, domain.CodeLengthOutOfRange)
}
