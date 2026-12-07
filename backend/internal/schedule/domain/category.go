package domain

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"
)

// 카테고리 이름 길이(BR-13, Q-85).
const (
	CategoryNameMinLen = 1
	CategoryNameMaxLen = 20
)

// DefaultCategoryName은 회원마다 1개 자동 생성되는 기본 카테고리의 이름이다(BR-10).
const DefaultCategoryName = "기본"

// CategoryName은 앞뒤 공백을 제거한 1~20 코드 포인트 카테고리 이름이다.
type CategoryName struct{ v string }

// NewCategoryName은 앞뒤 공백을 제거한 뒤 길이를 검사한다. 공백만 있으면 REQUIRED다(BR-13, Q-85).
// 유일성(BR-14)은 저장소의 제약이 보장한다.
func NewCategoryName(s string) (CategoryName, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return CategoryName{}, NewFieldError(FieldName, CodeRequired, nil)
	}
	if utf8.RuneCountInString(s) > CategoryNameMaxLen {
		return CategoryName{}, NewFieldError(FieldName, CodeLengthOutOfRange,
			map[string]any{"min": CategoryNameMinLen, "max": CategoryNameMaxLen})
	}
	return CategoryName{v: s}, nil
}

// String은 입력한 대소문자 그대로의 이름이다.
func (n CategoryName) String() string { return n.v }

// Key는 유일성 비교 키다. ASCII A-Z만 소문자로 바꾼다(BR-14, Q-181). DB의 name_key 생성식과 같다.
func (n CategoryName) Key() string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, n.v)
}

// Category는 회원이 소유한 일정 분류다(BR-10~BR-17).
type Category struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	Name      CategoryName
	IsDefault bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Rename은 이름을 바꾸고 수정 시각을 갱신한다. 기본 카테고리는 바꿀 수 없다(BR-10).
// 자기 자신과 이름만 같은(대소문자만 바꾸는) 변경은 허용한다(Q-85).
func (c *Category) Rename(name CategoryName, now time.Time) error {
	if c.IsDefault {
		return ErrDefaultCategoryProtected
	}
	c.Name = name
	c.UpdatedAt = now
	return nil
}

// CanDelete는 삭제할 수 있는지 본다. 기본 카테고리는 삭제할 수 없다(BR-10, 탈퇴 삭제는 별도 경로).
func (c Category) CanDelete() error {
	if c.IsDefault {
		return ErrDefaultCategoryProtected
	}
	return nil
}

// CategoryInitial은 카테고리 이름의 첫 사용자 인지 문자(BR-17, Q-85)다.
// 표준 라이브러리만으로 근사한 자소 클러스터 규칙: 기반 문자에 결합 문자(Mn, Mc, Me)·변이 선택자·
// 이모지 피부색 수정자·태그 문자가 붙고, ZWJ 뒤 문자는 같은 문자로 묶으며, 국기(지역 표시 기호 2개)와
// 한글 conjoining 자모(초성+중성+종성) 열을 하나로 본다. 이름이 비면 빈 문자열이다.
func CategoryInitial(name CategoryName) string {
	s := name.v
	if s == "" {
		return ""
	}
	rs := []rune(s)
	i := 1
	// 국기: 지역 표시 기호 한 쌍.
	if isRegionalIndicator(rs[0]) && len(rs) > 1 && isRegionalIndicator(rs[1]) {
		i = 2
	}
	// 한글 conjoining 자모 열.
	if isJamoL(rs[0]) {
		for i < len(rs) && isJamoV(rs[i]) {
			i++
		}
		for i < len(rs) && isJamoT(rs[i]) {
			i++
		}
	}
	for i < len(rs) {
		r := rs[i]
		switch {
		case isExtend(r):
			i++
		case r == zwj:
			i++
			if i < len(rs) {
				i++ // ZWJ 뒤 문자도 같은 문자
			}
		default:
			return string(rs[:i])
		}
	}
	return string(rs[:i])
}

const zwj = '‍' // 폭 없는 접합자(ZWJ)

func isExtend(r rune) bool {
	return unicode.In(r, unicode.Mn, unicode.Mc, unicode.Me) ||
		(r >= 0x1F3FB && r <= 0x1F3FF) || // 이모지 피부색 수정자
		(r >= 0xE0020 && r <= 0xE007F) // 태그 문자
}

func isRegionalIndicator(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }
func isJamoL(r rune) bool             { return r >= 0x1100 && r <= 0x115F }
func isJamoV(r rune) bool             { return r >= 0x1160 && r <= 0x11A7 }
func isJamoT(r rune) bool             { return r >= 0x11A8 && r <= 0x11FF }
