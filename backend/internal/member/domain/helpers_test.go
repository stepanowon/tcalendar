package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"tcalendar/backend/internal/member/domain"
)

// fixedNow는 시험 전체가 쓰는 고정 시각이다(CODE-09, TEST-03).
var fixedNow = time.Date(2027, 1, 12, 9, 0, 0, 0, time.UTC)

// wantFieldError는 err가 기대한 필드 오류인지 확인한다. code가 ""이면 오류가 없어야 한다.
func wantFieldError(t *testing.T, err error, field, code string) {
	t.Helper()
	if code == "" {
		if err != nil {
			t.Fatalf("오류 없음을 기대했으나 %v", err)
		}
		return
	}
	var fe domain.FieldError
	if !errors.As(err, &fe) {
		t.Fatalf("FieldError를 기대했으나 %v", err)
	}
	if fe.Field() != field || fe.Code() != code || fe.Kind() != domain.KindValidation {
		t.Fatalf("field=%q code=%q kind=%q, 기대 field=%q code=%q kind=validation", fe.Field(), fe.Code(), fe.Kind(), field, code)
	}
}

func rep(s string, n int) string { return strings.Repeat(s, n) }

func asFieldError(err error, target *domain.FieldError) bool { return errors.As(err, target) }

func mustEmail(t *testing.T, s string) domain.Email {
	t.Helper()
	e, err := domain.NewEmail(s)
	if err != nil {
		t.Fatal(err)
	}
	return e
}
