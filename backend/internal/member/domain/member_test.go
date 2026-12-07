package domain_test

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/domain"
)

func newSignUp(t *testing.T) domain.SignUp {
	t.Helper()
	s, err := domain.ValidateSignUp("kim01", "Kim@Example.com", "김민수", "abcdefg1", "Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func memberIn(t *testing.T, st domain.MemberStatus) domain.Member {
	t.Helper()
	m := domain.NewPendingMember(uuid.NewV7(), newSignUp(t), "hash", fixedNow)
	if st == domain.StatusPendingVerification {
		return m
	}
	if err := m.Activate(fixedNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if st == domain.StatusWithdrawn {
		if err := m.Withdraw(fixedNow.Add(2 * time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func TestMemberStatus_Q270_Values(t *testing.T) {
	if domain.StatusPendingVerification != "PENDING_VERIFICATION" || domain.StatusActive != "ACTIVE" || domain.StatusWithdrawn != "WITHDRAWN" {
		t.Fatal("4.4절 열거 값과 다르다")
	}
}

func TestMember_BR09_NewPendingCannotLogin(t *testing.T) {
	m := memberIn(t, domain.StatusPendingVerification)
	if m.Status != domain.StatusPendingVerification || m.CanLogin() {
		t.Fatalf("status=%s", m.Status)
	}
	if m.RegisteredAt != fixedNow || m.PasswordHash != "hash" || m.TimeZone != "Asia/Seoul" || m.Email.String() != "Kim@Example.com" {
		t.Fatalf("member=%+v", m)
	}
}

func TestMember_BR01_BR09_BR07_Transitions(t *testing.T) {
	type op struct {
		name string
		do   func(*domain.Member) error
	}
	activate := op{"인증", func(m *domain.Member) error { return m.Activate(fixedNow.Add(time.Hour)) }}
	withdraw := op{"탈퇴", func(m *domain.Member) error { return m.Withdraw(fixedNow.Add(time.Hour)) }}

	tests := []struct {
		name string
		from domain.MemberStatus
		op   op
		to   domain.MemberStatus
		err  error
	}{
		{"인증 대기 → 활성", domain.StatusPendingVerification, activate, domain.StatusActive, nil},
		{"활성 → 탈퇴", domain.StatusActive, withdraw, domain.StatusWithdrawn, nil},
		{"활성 재인증은 ALREADY_VERIFIED", domain.StatusActive, activate, domain.StatusActive, domain.ErrAlreadyVerified},
		{"인증 대기 → 탈퇴 금지", domain.StatusPendingVerification, withdraw, domain.StatusPendingVerification, domain.ErrInvalidTransition},
		{"탈퇴 → 인증 금지", domain.StatusWithdrawn, activate, domain.StatusWithdrawn, domain.ErrInvalidTransition},
		{"탈퇴 → 탈퇴 금지", domain.StatusWithdrawn, withdraw, domain.StatusWithdrawn, domain.ErrInvalidTransition},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := memberIn(t, tc.from)
			err := tc.op.do(&m)
			if !errors.Is(err, tc.err) {
				t.Fatalf("err=%v 기대 %v", err, tc.err)
			}
			if m.Status != tc.to {
				t.Fatalf("status=%s 기대 %s", m.Status, tc.to)
			}
			if m.CanLogin() != (tc.to == domain.StatusActive) {
				t.Fatal("CanLogin은 활성일 때만 true")
			}
		})
	}
}

func TestMember_BR07_WithdrawKeepsOnlyLoginID(t *testing.T) {
	m := memberIn(t, domain.StatusActive)
	id, login := m.ID, m.LoginID
	if err := m.Withdraw(fixedNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	want := domain.Member{ID: id, LoginID: login, Status: domain.StatusWithdrawn, WithdrawnAt: fixedNow.Add(time.Hour)}
	if m != want {
		t.Fatalf("탈퇴 후 로그인 식별자 외 정보가 남음: %+v", m)
	}
}

func TestMember_BR09_ActivateRecordsTime(t *testing.T) {
	m := memberIn(t, domain.StatusPendingVerification)
	if err := m.Activate(fixedNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !m.ActivatedAt.Equal(fixedNow.Add(time.Hour)) {
		t.Fatalf("ActivatedAt=%v", m.ActivatedAt)
	}
}

func TestMember_BR50_Q90_VerificationExpiryBoundary(t *testing.T) {
	ttl := 7 * 24 * time.Hour
	if domain.UnverifiedRegistrationTTL != ttl {
		t.Fatalf("TTL=%v", domain.UnverifiedRegistrationTTL)
	}
	pending := memberIn(t, domain.StatusPendingVerification)
	active := memberIn(t, domain.StatusActive)
	tests := []struct {
		name string
		m    domain.Member
		at   time.Time
		want bool
	}{
		{"직전", pending, fixedNow.Add(ttl - time.Nanosecond), false},
		{"정각", pending, fixedNow.Add(ttl), true},
		{"직후", pending, fixedNow.Add(ttl + time.Nanosecond), true},
		{"가입 직후", pending, fixedNow, false},
		{"활성 회원은 대상 아님", active, fixedNow.Add(ttl * 2), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.m.VerificationExpired(tc.at); got != tc.want {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestMember_BR03_BR06_BR51_BR53_ActiveOnlyChanges(t *testing.T) {
	newName, _ := domain.NewDisplayName("새이름")
	newEmail := mustEmail(t, "new@example.com")
	changes := []struct {
		name string
		do   func(*domain.Member) error
		ok   func(domain.Member) bool
	}{
		{"표시 이름", func(m *domain.Member) error { return m.ChangeDisplayName(newName) }, func(m domain.Member) bool { return m.DisplayName == newName }},
		{"시간대", func(m *domain.Member) error { _, err := m.ChangeTimeZone("America/New_York"); return err }, func(m domain.Member) bool { return m.TimeZone == "America/New_York" }},
		{"비밀번호 해시", func(m *domain.Member) error { return m.ChangePasswordHash("h2") }, func(m domain.Member) bool { return m.PasswordHash == "h2" }},
		{"이메일", func(m *domain.Member) error { return m.ChangeEmail(newEmail) }, func(m domain.Member) bool { return m.Email == newEmail }},
	}
	for _, c := range changes {
		for _, st := range []domain.MemberStatus{domain.StatusActive, domain.StatusPendingVerification, domain.StatusWithdrawn} {
			t.Run(c.name+" "+string(st), func(t *testing.T) {
				m := memberIn(t, st)
				before := m
				err := c.do(&m)
				if st == domain.StatusActive {
					if err != nil || !c.ok(m) {
						t.Fatalf("활성 회원은 변경 가능: err=%v", err)
					}
					return
				}
				if !errors.Is(err, domain.ErrInvalidTransition) || m != before {
					t.Fatalf("%s 상태 변경 금지: err=%v", st, err)
				}
			})
		}
	}
}

func TestMember_BR06_ChangeTimeZone(t *testing.T) {
	m := memberIn(t, domain.StatusActive)
	old, err := m.ChangeTimeZone("America/New_York")
	if err != nil || old != "Asia/Seoul" || m.TimeZone != "America/New_York" {
		t.Fatalf("old=%q err=%v tz=%q", old, err, m.TimeZone)
	}
	before := m
	_, err = m.ChangeTimeZone("Mars/Olympus")
	wantFieldError(t, err, domain.FieldTimeZone, domain.CodeTimeZoneUnsupported)
	if m != before {
		t.Fatal("실패하면 시간대가 바뀌지 않아야 한다")
	}
}

func TestErrors_BR02_BR09_Q90_RuleErrorContracts(t *testing.T) {
	tests := []struct {
		err  error
		code string
		kind string
	}{
		{domain.ErrLoginIDUnavailable, "LOGIN_ID_UNAVAILABLE", domain.KindConflict},
		{domain.ErrAlreadyVerified, "ALREADY_VERIFIED", domain.KindConflict},
		{domain.ErrLinkInvalid, "LINK_INVALID", domain.KindMalformed},
	}
	for _, tc := range tests {
		t.Run(tc.code, func(t *testing.T) {
			var re domain.RuleError
			if !errors.As(tc.err, &re) || re.Code() != tc.code || re.Kind() != tc.kind || re.Error() == "" {
				t.Fatalf("err=%v", tc.err)
			}
		})
	}
	if domain.KindValidation != "validation" || domain.KindRule != "rule" {
		t.Fatal("Kind 문자열은 httpx와 같아야 한다")
	}
	var c interface{ Code() string }
	if errors.As(domain.ErrInvalidTransition, &c) {
		t.Fatal("ErrInvalidTransition은 Code()를 가지면 안 된다")
	}
}
