package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"tcalendar/backend/internal/member/domain"
)

func TestLink_BR09_BR51_BR53_Q90_ExpiryBoundary(t *testing.T) {
	tests := []struct {
		name    string
		purpose domain.LinkPurpose
		ttl     time.Duration
	}{
		{"가입 인증 24시간", domain.LinkSignupVerification, 24 * time.Hour},
		{"이메일 변경 24시간", domain.LinkEmailChange, 24 * time.Hour},
		{"비밀번호 재설정 30분", domain.LinkPasswordReset, 30 * time.Minute},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, err := domain.NewLink(tc.purpose, mustEmail(t, "kim@example.com"), fixedNow)
			if err != nil {
				t.Fatal(err)
			}
			if !l.ExpiresAt.Equal(fixedNow.Add(tc.ttl)) || tc.purpose.TTL() != tc.ttl {
				t.Fatalf("ExpiresAt=%v TTL=%v", l.ExpiresAt, tc.purpose.TTL())
			}
			cases := []struct {
				at      time.Time
				invalid bool
			}{
				{fixedNow, false},
				{fixedNow.Add(tc.ttl - time.Nanosecond), false}, // 직전
				{fixedNow.Add(tc.ttl), true},                    // 정각: 현재 ≥ 발급+유효 시간이면 만료(Q-90)
				{fixedNow.Add(tc.ttl + time.Nanosecond), true},  // 직후
			}
			for _, c := range cases {
				err := l.Check(c.at)
				if c.invalid != (err != nil) {
					t.Fatalf("at=%v err=%v 기대 invalid=%v", c.at, err, c.invalid)
				}
				if c.invalid && !errors.Is(err, domain.ErrLinkInvalid) {
					t.Fatalf("err=%v", err)
				}
			}
		})
	}
}

func TestLink_BR09_ExpiryIsAbsoluteDurationAcrossDST(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	issued := time.Date(2027, 3, 13, 12, 0, 0, 0, ny) // 다음 날 DST 시작: 24시간은 벽시계가 아니라 절대 시간
	l, err := domain.NewLink(domain.LinkSignupVerification, domain.Email{}, issued)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Check(issued.Add(24*time.Hour - time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := l.Check(issued.Add(24 * time.Hour).UTC()); err == nil {
		t.Fatal("정확히 24시간 뒤는 만료")
	}
}

func TestLink_Q90_UsedSupersededExpiredAreIndistinguishable(t *testing.T) {
	base, err := domain.NewLink(domain.LinkPasswordReset, domain.Email{}, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	used, err := base.Use(fixedNow.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	superseded := base.Supersede(fixedNow.Add(time.Minute))
	now := fixedNow.Add(2 * time.Minute)

	errs := map[string]error{
		"만료":  base.Check(fixedNow.Add(31 * time.Minute)),
		"사용됨": used.Check(now),
		"대체됨": superseded.Check(now),
	}
	for name, err := range errs {
		if !errors.Is(err, domain.ErrLinkInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
		var re domain.RuleError
		if !errors.As(err, &re) || re.Code() != "LINK_INVALID" || re.Kind() != domain.KindMalformed {
			t.Fatalf("%s: code/kind 불일치 %v", name, err)
		}
		if !errors.Is(err, errs["만료"]) || !errors.Is(errs["만료"], err) {
			t.Fatalf("%s: 사유별로 다른 오류 값", name)
		}
		for _, leak := range []string{"expired", "used", "superseded"} {
			if strings.Contains(strings.ToLower(err.Error()), leak) {
				t.Fatalf("%s: 오류 메시지가 사유(%s)를 드러냄: %q", name, leak, err.Error())
			}
		}
	}
}

func TestLink_BR09_BR53_SingleUse(t *testing.T) {
	l, _ := domain.NewLink(domain.LinkSignupVerification, mustEmail(t, "kim@example.com"), fixedNow)
	used, err := l.Use(fixedNow.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if used.UsedAt == nil || !used.UsedAt.Equal(fixedNow.Add(time.Hour)) {
		t.Fatalf("UsedAt=%v", used.UsedAt)
	}
	if l.UsedAt != nil {
		t.Fatal("원본은 바뀌지 않아야 한다(값 복사)")
	}
	if _, err := used.Use(fixedNow.Add(2 * time.Hour)); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Fatalf("두 번째 사용은 LINK_INVALID여야 한다: %v", err)
	}
	if _, err := l.Use(fixedNow.Add(24 * time.Hour)); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Fatalf("만료 링크 사용: %v", err)
	}
}

func TestLink_Q101_Supersede(t *testing.T) {
	l, _ := domain.NewLink(domain.LinkEmailChange, mustEmail(t, "new@example.com"), fixedNow)
	s := l.Supersede(fixedNow.Add(time.Minute))
	if s.SupersededAt == nil || l.SupersededAt != nil {
		t.Fatal("대체 표시는 사본에만 있어야 한다")
	}
	if _, err := s.Use(fixedNow.Add(2 * time.Minute)); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Fatalf("대체된 링크 사용: %v", err)
	}
	again := s.Supersede(fixedNow.Add(time.Hour))
	if !again.SupersededAt.Equal(fixedNow.Add(time.Minute)) {
		t.Fatal("대체 시각은 처음 값을 유지")
	}
	used, _ := l.Use(fixedNow.Add(time.Minute))
	if used.Supersede(fixedNow.Add(time.Hour)).SupersededAt != nil {
		t.Fatal("사용된 링크는 대체 표시하지 않는다")
	}
}

func TestLink_Q271_PurposeValues(t *testing.T) {
	tests := []struct {
		p     domain.LinkPurpose
		s     string
		valid bool
	}{
		{domain.LinkSignupVerification, "SIGNUP_VERIFICATION", true},
		{domain.LinkEmailChange, "EMAIL_CHANGE", true},
		{domain.LinkPasswordReset, "PASSWORD_RESET", true},
		{domain.LinkPurpose("OTHER"), "OTHER", false},
		{domain.LinkPurpose(""), "", false},
	}
	for _, tc := range tests {
		t.Run("값 "+tc.s, func(t *testing.T) {
			if string(tc.p) != tc.s || tc.p.Valid() != tc.valid {
				t.Fatalf("purpose=%q valid=%v", tc.p, tc.p.Valid())
			}
			if !tc.valid && tc.p.TTL() != 0 {
				t.Fatal("모르는 용도의 TTL은 0")
			}
		})
	}
	if _, err := domain.NewLink(domain.LinkPurpose("OTHER"), domain.Email{}, fixedNow); err == nil {
		t.Fatal("모르는 용도는 오류")
	}
}
