package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
)

type fieldErr interface {
	error
	Code() string
	Kind() string
	Field() string
	Params() map[string]any
}

func TestNewCategoryName_AC13_BR13_TrimAndLength(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		want     string
		wantCode string
	}{
		{"AC-13 앞뒤 공백 제거", "  Study  ", "Study", ""},
		{"탭과 줄바꿈도 공백", "\t\nStudy \r\n", "Study", ""},
		{"안쪽 공백은 유지", " my  work ", "my  work", ""},
		{"1자 통과", "a", "a", ""},
		{"영문 20자 통과", strings.Repeat("a", 20), strings.Repeat("a", 20), ""},
		{"영문 21자 실패", strings.Repeat("a", 21), "", domain.CodeLengthOutOfRange},
		{"한글 20자 통과(바이트 60)", strings.Repeat("가", 20), strings.Repeat("가", 20), ""},
		{"한글 21자 실패", strings.Repeat("가", 21), "", domain.CodeLengthOutOfRange},
		{"이모지 20개 통과", strings.Repeat("😀", 20), strings.Repeat("😀", 20), ""},
		{"이모지 21개 실패", strings.Repeat("😀", 21), "", domain.CodeLengthOutOfRange},
		{"공백 포함 21자지만 트림 후 20자 통과", " " + strings.Repeat("a", 20) + " ", strings.Repeat("a", 20), ""},
		{"빈 값 REQUIRED", "", "", domain.CodeRequired},
		{"공백만 REQUIRED", " \t \n ", "", domain.CodeRequired},
		{"전각 공백만 REQUIRED", "　　", "", domain.CodeRequired},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := domain.NewCategoryName(c.in)
			if c.wantCode == "" {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				if got.String() != c.want {
					t.Errorf("String = %q, want %q", got.String(), c.want)
				}
				return
			}
			var fe fieldErr
			if !errors.As(err, &fe) {
				t.Fatalf("err = %v, want field error", err)
			}
			if fe.Code() != c.wantCode || fe.Kind() != domain.KindValidation || fe.Field() != domain.FieldName {
				t.Errorf("code=%s kind=%s field=%s", fe.Code(), fe.Kind(), fe.Field())
			}
			if c.wantCode == domain.CodeLengthOutOfRange {
				p := fe.Params()
				if p["min"] != 1 || p["max"] != 20 {
					t.Errorf("params = %v, want min 1 max 20", p)
				}
			} else if fe.Params() != nil {
				t.Errorf("params = %v, want nil", fe.Params())
			}
			if got.String() != "" {
				t.Errorf("실패 시 값은 비어야 한다: %q", got.String())
			}
		})
	}
}

func TestCategoryName_BR14_Q181_Key(t *testing.T) {
	cases := []struct{ in, want string }{
		{"ABC", "abc"},
		{"Work", "work"},
		{"work", "work"},
		{"기본", "기본"},
		{"ÀÉ", "ÀÉ"},       // 비ASCII 대문자는 그대로
		{"Ǆ", "Ǆ"},         // 로마자 확장도 그대로
		{"A1 가Z", "a1 가z"}, // 섞인 경우
		{"😀Ab", "😀ab"},
	}
	for _, c := range cases {
		n, err := domain.NewCategoryName(c.in)
		if err != nil {
			t.Fatal(err)
		}
		if got := n.Key(); got != c.want {
			t.Errorf("Key(%q) = %q, want %q", c.in, got, c.want)
		}
		if n.String() != c.in {
			t.Errorf("String은 입력 대소문자를 보존해야 한다: %q", n.String())
		}
	}
}

func TestCategoryInitial_AC15_BR17_Q85(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"한글", "업무", "업"},
		{"영문 소문자", "study", "s"},
		{"영문 대문자", "Study", "S"},
		{"숫자", "2027계획", "2"},
		{"한 글자", "가", "가"},
		{"결합 문자(e + 결합 acute)", "école", "é"},
		{"결합 문자 여러 개", "á̂b", "á̂"},
		{"한글 conjoining 자모 초중종", "한x", "한"},
		{"한글 conjoining 자모 초중", "하x", "하"},
		{"한글 conjoining 초성만", "ᄒx", "ᄒ"},
		{"ZWJ 가족 이모지", "👨‍👩‍👧‍👦 가족", "👨‍👩‍👧‍👦"},
		{"ZWJ가 끝에 붙은 경우", "a\u200D", "a\u200D"},
		{"국기", "🇰🇷한국", "🇰🇷"},
		{"국기 하나만", "🇰x", "🇰"},
		{"피부색 수정자", "👍🏽좋음", "👍🏽"},
		{"변이 선택자", "❤️사랑", "❤️"},
		{"태그 시퀀스(스코틀랜드 깃발)", "🏴\U000E0067\U000E0062\U000E0073\U000E0063\U000E0074\U000E007Fx", "🏴\U000E0067\U000E0062\U000E0073\U000E0063\U000E0074\U000E007F"},
		{"단일 이모지", "😀웃음", "😀"},
		{"국기 둘 연속은 첫 국기만", "🇰🇷🇯🇵", "🇰🇷"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n, err := domain.NewCategoryName(c.in)
			if err != nil {
				t.Fatal(err)
			}
			if got := domain.CategoryInitial(n); got != c.want {
				t.Errorf("CategoryInitial(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
	t.Run("값 없는 이름은 빈 문자열", func(t *testing.T) {
		if got := domain.CategoryInitial(domain.CategoryName{}); got != "" {
			t.Errorf("got %q", got)
		}
	})
}

func mustName(t *testing.T, s string) domain.CategoryName {
	t.Helper()
	n, err := domain.NewCategoryName(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCategory_BR10_RenameAndCanDelete(t *testing.T) {
	now := time.Date(2027, 3, 2, 0, 0, 0, 0, time.UTC)
	created := now.Add(-time.Hour)

	t.Run("기본 카테고리 이름 변경 거부", func(t *testing.T) {
		c := domain.Category{ID: uuid.NewV7(), Name: mustName(t, domain.DefaultCategoryName), IsDefault: true, UpdatedAt: created}
		err := c.Rename(mustName(t, "새"), now)
		if !errors.Is(err, domain.ErrDefaultCategoryProtected) {
			t.Fatalf("err = %v", err)
		}
		if c.Name.String() != domain.DefaultCategoryName || !c.UpdatedAt.Equal(created) {
			t.Errorf("거부 시 값이 바뀌면 안 된다: %v %v", c.Name, c.UpdatedAt)
		}
	})
	t.Run("기본 카테고리 삭제 거부", func(t *testing.T) {
		c := domain.Category{IsDefault: true}
		if err := c.CanDelete(); !errors.Is(err, domain.ErrDefaultCategoryProtected) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("일반 카테고리 이름 변경은 이름과 수정 시각 갱신", func(t *testing.T) {
		c := domain.Category{Name: mustName(t, "Work"), UpdatedAt: created, CreatedAt: created}
		if err := c.Rename(mustName(t, "WORK"), now); err != nil {
			t.Fatal(err)
		}
		if c.Name.String() != "WORK" || !c.UpdatedAt.Equal(now) || !c.CreatedAt.Equal(created) {
			t.Errorf("c = %+v", c)
		}
	})
	t.Run("일반 카테고리 삭제 가능", func(t *testing.T) {
		if err := (domain.Category{}).CanDelete(); err != nil {
			t.Errorf("err = %v", err)
		}
	})
}

func TestErrors_CodeKind(t *testing.T) {
	cases := []struct {
		err        coded
		code, kind string
	}{
		{asCoded(t, domain.ErrCategoryNameDuplicate), "CATEGORY_NAME_DUPLICATE", "conflict"},
		{asCoded(t, domain.ErrDefaultCategoryProtected), "DEFAULT_CATEGORY_PROTECTED", "rule"},
		{asCoded(t, domain.ErrCategoryNotFound), "CATEGORY_NOT_FOUND", "not_found"},
	}
	for _, c := range cases {
		t.Run(c.code, func(t *testing.T) {
			if c.err.Code() != c.code || c.err.Kind() != c.kind {
				t.Errorf("code=%s kind=%s", c.err.Code(), c.err.Kind())
			}
			if c.err.Error() == "" {
				t.Error("메시지가 비었다")
			}
			wrapped := errors.Join(errors.New("x"), c.err)
			if !errors.Is(wrapped, c.err) {
				t.Error("errors.Is 실패")
			}
		})
	}
	if errors.Is(domain.ErrCategoryNameDuplicate, domain.ErrCategoryNotFound) {
		t.Error("서로 다른 오류여야 한다")
	}
}

func TestFieldError_ParamsCopyAndMessage(t *testing.T) {
	fe := domain.NewFieldError("f", domain.CodeRequired, map[string]any{"min": 1})
	p := fe.Params()
	p["min"] = 99
	if fe.Params()["min"] != 1 {
		t.Error("Params는 복사본이어야 한다")
	}
	if fe.Error() != "invalid f: REQUIRED" {
		t.Errorf("Error = %q", fe.Error())
	}
	if domain.NewFieldError("f", "X", nil).Params() != nil {
		t.Error("params 없으면 nil")
	}
}

type coded interface {
	error
	Code() string
	Kind() string
}

func asCoded(t *testing.T, err error) coded {
	t.Helper()
	var c coded
	if !errors.As(err, &c) {
		t.Fatalf("%v는 Code/Kind를 가져야 한다", err)
	}
	return c
}
