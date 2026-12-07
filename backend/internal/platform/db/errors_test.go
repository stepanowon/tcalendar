package db_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"tcalendar/backend/internal/platform/db"
)

// codeKind는 httpx가 보는 오류 인터페이스다(CODE-06 (1)).
type codeKind interface {
	Code() string
	Kind() string
}

// codeOnly는 Code()만 가진 오류 인터페이스다.
type codeOnly interface{ Code() string }

var (
	errDuplicateLoginID = errors.New("duplicate login id")
	errMemberMissing    = errors.New("member missing")
	errBadFormat        = errors.New("bad format")
)

func pgErr(code, constraint string) *pgconn.PgError {
	return &pgconn.PgError{Code: code, ConstraintName: constraint, Message: "원본 메시지"}
}

func TestErrorMapper_Q239_RegisterRejectsInvalidEntries(t *testing.T) {
	tests := []struct {
		name       string
		constraint string
		domainErr  error
		preload    bool // 같은 이름을 먼저 등록한다
		wantErr    bool
	}{
		{"정상 등록", "uq_members_login_id", errDuplicateLoginID, false, false},
		{"빈 제약 이름", "", errDuplicateLoginID, false, true},
		{"nil 도메인 오류", "uq_members_login_id", nil, false, true},
		{"같은 이름 중복 등록", "uq_members_login_id", errDuplicateLoginID, true, true},
		{"같은 이름 다른 오류로 중복 등록", "uq_members_login_id", errMemberMissing, true, true},
	}
	for _, tt := range tests {
		t.Run("Q-239 "+tt.name, func(t *testing.T) {
			m := db.NewErrorMapper()
			if tt.preload {
				if err := m.Register(tt.constraint, errDuplicateLoginID); err != nil {
					t.Fatalf("선등록 실패: %v", err)
				}
			}
			err := m.Register(tt.constraint, tt.domainErr)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Register 오류 = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestErrorMapper_Q239_RejectedRegistrationDoesNotChangeMapping(t *testing.T) {
	m := db.NewErrorMapper()
	if err := m.Register("uq_a", errDuplicateLoginID); err != nil {
		t.Fatal(err)
	}
	if err := m.Register("uq_a", errMemberMissing); err == nil {
		t.Fatal("중복 등록이 거부되어야 한다")
	}
	out := m.Translate(pgErr("23505", "uq_a"))
	if !errors.Is(out, errDuplicateLoginID) || errors.Is(out, errMemberMissing) {
		t.Fatalf("첫 등록이 유지되어야 한다: %v", out)
	}
}

func TestErrorMapper_Q239_TranslateMapsRegisteredConstraints(t *testing.T) {
	m := db.NewErrorMapper()
	for c, e := range map[string]error{
		"uq_members_login_id":  errDuplicateLoginID,
		"fk_mail_member":       errMemberMissing,
		"ck_members_login_fmt": errBadFormat,
	} {
		if err := m.Register(c, e); err != nil {
			t.Fatalf("Register(%s): %v", c, err)
		}
	}
	tests := []struct {
		name string
		in   error
		want error
	}{
		{"23505 유일 제약", pgErr("23505", "uq_members_login_id"), errDuplicateLoginID},
		{"23503 외래 키", pgErr("23503", "fk_mail_member"), errMemberMissing},
		{"23514 CHECK", pgErr("23514", "ck_members_login_fmt"), errBadFormat},
		{"%w로 감싼 23505", fmt.Errorf("회원 저장: %w", pgErr("23505", "uq_members_login_id")), errDuplicateLoginID},
		{"두 겹으로 감싼 23503", fmt.Errorf("a: %w", fmt.Errorf("b: %w", pgErr("23503", "fk_mail_member"))), errMemberMissing},
	}
	for _, tt := range tests {
		t.Run("Q-239 "+tt.name, func(t *testing.T) {
			out := m.Translate(tt.in)
			if !errors.Is(out, tt.want) {
				t.Fatalf("Translate = %v, 기대 %v", out, tt.want)
			}
			if errors.Is(out, db.ErrUnmappedConstraint) {
				t.Error("등록된 제약이 미등록으로 분류되었다")
			}
		})
	}
}

func TestErrorMapper_Q239_UnmappedConstraintIsInternalError(t *testing.T) {
	m := db.NewErrorMapper()
	if err := m.Register("uq_registered", errDuplicateLoginID); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		in   error
	}{
		{"미등록 23505", pgErr("23505", "uq_other")},
		{"미등록 23503", pgErr("23503", "fk_other")},
		{"미등록 23514", pgErr("23514", "ck_other")},
		{"제약 이름 없음", pgErr("23505", "")},
		{"감싼 미등록 23505", fmt.Errorf("저장: %w", pgErr("23505", "uq_other"))},
		{"다른 이름의 미등록 23505", pgErr("23505", "uq_unknown")},
	}
	for _, tt := range tests {
		t.Run("CODE-06 "+tt.name, func(t *testing.T) {
			out := m.Translate(tt.in)
			if !errors.Is(out, db.ErrUnmappedConstraint) {
				t.Fatalf("Translate = %v, ErrUnmappedConstraint 기대", out)
			}
			if errors.Is(out, errDuplicateLoginID) {
				t.Error("등록되지 않은 제약이 도메인 오류로 바뀌었다")
			}
			// 내부 오류여야 한다. httpx가 4xx로 바꿀 Code()를 가지면 안 된다.
			var co codeOnly
			if errors.As(out, &co) {
				t.Errorf("미등록 제약 오류가 Code()를 가졌다: %v", out)
			}
		})
	}
}

func TestErrorMapper_ADR09_RetryableErrorsBecomeConcurrentModification(t *testing.T) {
	m := db.NewErrorMapper()
	tests := []struct {
		name string
		in   error
	}{
		{"40001 직렬화 실패", pgErr("40001", "")},
		{"40P01 교착", pgErr("40P01", "")},
		{"감싼 40001", fmt.Errorf("커밋: %w", pgErr("40001", ""))},
		{"감싼 40P01", fmt.Errorf("갱신: %w", pgErr("40P01", ""))},
	}
	for _, tt := range tests {
		t.Run("ADR-09 "+tt.name, func(t *testing.T) {
			if out := m.Translate(tt.in); !errors.Is(out, db.ErrConcurrentModification) {
				t.Fatalf("Translate = %v, ErrConcurrentModification 기대", out)
			}
		})
	}
}

func TestErrorMapper_CODE06_OtherErrorsPassThrough(t *testing.T) {
	m := db.NewErrorMapper()
	plain := errors.New("연결 끊김")
	tests := []struct {
		name string
		in   error
	}{
		{"일반 오류", plain},
		{"context 취소", context.Canceled},
		{"NOT NULL 위반 23502", pgErr("23502", "")},
		{"문법 오류 42601", pgErr("42601", "")},
		{"감싼 일반 오류", fmt.Errorf("래핑: %w", plain)},
	}
	for _, tt := range tests {
		t.Run("CODE-06 "+tt.name, func(t *testing.T) {
			out := m.Translate(tt.in)
			if !errors.Is(out, tt.in) {
				t.Fatalf("원래 오류가 보존되어야 한다: %v", out)
			}
			if errors.Is(out, db.ErrConcurrentModification) || errors.Is(out, db.ErrUnmappedConstraint) {
				t.Errorf("다른 분류로 바뀌었다: %v", out)
			}
		})
	}
}

func TestErrorMapper_CODE06_NilStaysNil(t *testing.T) {
	if err := db.NewErrorMapper().Translate(nil); err != nil {
		t.Fatalf("Translate(nil) = %v", err)
	}
}

func TestErrConcurrentModification_CODE06_CodeAndKind(t *testing.T) {
	var ck codeKind
	if !errors.As(db.ErrConcurrentModification, &ck) {
		t.Fatal("ErrConcurrentModification이 Code()·Kind()를 구현해야 한다")
	}
	if got := ck.Code(); got != "CONCURRENT_MODIFICATION" {
		t.Errorf("Code() = %q", got)
	}
	if got := ck.Kind(); got != "conflict" {
		t.Errorf("Kind() = %q", got)
	}
	if db.ErrConcurrentModification.Error() == "" {
		t.Error("Error() 메시지가 비어 있다")
	}
}

func TestErrorMapper_CODE06_SentinelsAreDistinct(t *testing.T) {
	if errors.Is(db.ErrUnmappedConstraint, db.ErrConcurrentModification) ||
		errors.Is(db.ErrNoTransaction, db.ErrUnmappedConstraint) ||
		errors.Is(db.ErrNoTransaction, db.ErrConcurrentModification) {
		t.Fatal("센티널 오류는 서로 달라야 한다")
	}
}
