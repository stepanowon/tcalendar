package domain_test

import (
	"errors"
	"sort"
	"testing"

	"tcalendar/backend/internal/member/domain"
)

func joined(err error) []error {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		return j.Unwrap()
	}
	return []error{err}
}

func TestSignUp_AC02_AC66_ValidInput(t *testing.T) {
	s, err := domain.ValidateSignUp("doyun_h", " Doyun@Example.com ", " 한도윤 ", "design2027", "Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	if s.LoginID.String() != "doyun_h" || s.Email.String() != "Doyun@Example.com" ||
		s.DisplayName.String() != "한도윤" || s.Password != "design2027" ||
		s.TimeZone != "Asia/Seoul" || s.TimeZoneFallback {
		t.Fatalf("SignUp=%+v", s)
	}
}

func TestSignUp_Q83_Q136_TimeZoneFallbackIsNotAnError(t *testing.T) {
	tests := []struct {
		name, tz, want string
		fallback       bool
	}{
		{"없음은 UTC, 안내 없음", "", "UTC", false},
		{"지원하지 않으면 UTC와 안내", "Mars/Olympus", "UTC", true},
		{"지원하면 그대로", "America/New_York", "America/New_York", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, err := domain.ValidateSignUp("kim01", "kim@example.com", "김", "abcdefg1", tc.tz)
			if err != nil {
				t.Fatal(err)
			}
			if s.TimeZone != tc.want || s.TimeZoneFallback != tc.fallback {
				t.Fatalf("tz=%q fallback=%v", s.TimeZone, s.TimeZoneFallback)
			}
		})
	}
}

func TestSignUp_AC02_AC03_AC66_AllFieldErrorsAtOnce(t *testing.T) {
	_, err := domain.ValidateSignUp("KIM", "kim.example.com", rep("가", 31), "abc", "Mars/Olympus")
	if err == nil {
		t.Fatal("오류를 기대")
	}
	got := map[string]string{}
	for _, e := range joined(err) {
		var fe domain.FieldError
		if !errors.As(e, &fe) {
			t.Fatalf("FieldError 아님: %v", e)
		}
		if fe.Kind() != domain.KindValidation {
			t.Fatalf("kind=%s", fe.Kind())
		}
		got[fe.Field()] = fe.Code()
	}
	want := map[string]string{
		domain.FieldLoginID:     domain.CodeFormatInvalid,
		domain.FieldEmail:       domain.CodeFormatInvalid,
		domain.FieldDisplayName: domain.CodeLengthOutOfRange,
		domain.FieldPassword:    domain.CodePasswordPolicyViolation,
	}
	if len(got) != len(want) {
		t.Fatalf("got=%v want=%v", got, want)
	}
	for f, c := range want {
		if got[f] != c {
			t.Fatalf("%s: got %q want %q (all=%v)", f, got[f], c, got)
		}
	}
	var fe domain.FieldError
	if !errors.As(err, &fe) {
		t.Fatal("errors.As로 FieldError를 찾아야 한다")
	}
}

func TestSignUp_AC66_EmailMissingAndMalformed(t *testing.T) {
	tests := []struct{ name, email, code string }{
		{"이메일 없이", "", domain.CodeRequired},
		{"kim.example.com", "kim.example.com", domain.CodeFormatInvalid},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := domain.ValidateSignUp("kim01", tc.email, "김", "abcdefg1", "")
			wantFieldError(t, err, domain.FieldEmail, tc.code)
		})
	}
}

func TestSignUp_Q80_PasswordSameAsLoginID(t *testing.T) {
	_, err := domain.ValidateSignUp("kim12345", "kim@example.com", "김", "kim12345", "")
	wantFieldError(t, err, domain.FieldPassword, domain.CodePasswordSameAsLoginID)
}

func TestSignUp_Q80_InvalidLoginIDStillValidatesPassword(t *testing.T) {
	_, err := domain.ValidateSignUp("", "kim@example.com", "김", "short", "")
	fields := []string{}
	for _, e := range joined(err) {
		var fe domain.FieldError
		if errors.As(e, &fe) {
			fields = append(fields, fe.Field())
		}
	}
	sort.Strings(fields)
	if len(fields) != 2 || fields[0] != domain.FieldLoginID || fields[1] != domain.FieldPassword {
		t.Fatalf("fields=%v", fields)
	}
}
