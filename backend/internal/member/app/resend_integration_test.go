//go:build integration

package app_test

// 가입 인증 메일 다시 보내기 통합 시험(BE-14, ADR-09, NFR-22, TEST-03, TEST-04).
// 실제 PostgreSQL 저장소와 db.TxManager 위에서 app.Resend를 돌리고, 비밀번호 검증은 실제 argon2id(auth.Hasher)다.
// 로그인 실패 계수 공유는 실제 app.Auth와 같은 login_failures 행으로, 이전 링크 무효화는 실제 app.Signup.VerifySignup으로 본다.
// 메일 작업 큐는 기록기다(signup_integration_test.go의 itMail). 시험 DB 생성이 느려 하나의 최상위 시험이 DB 하나를 공유하고,
// 하위 시험은 서로 다른 식별자·이메일을 쓴다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/member/app/

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"testing"
	"time"
	"uuid"

	memberhttp "tcalendar/backend/internal/member/adapter/http"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/httpx"
)

type rsItEnv struct {
	*itEnv
	clk    *clock.Fixed
	hasher *auth.Hasher
	hash   string
	resend *app.Resend
	signup *app.Signup
	login  *app.Auth
}

func newRsItEnv(t *testing.T) *rsItEnv {
	t.Helper()
	base := newItEnv(t)
	clk := clock.NewFixed(itT0)
	hasher := auth.NewHasher(nil, 4)
	hash, err := hasher.Hash(context.Background(), sgPass)
	if err != nil {
		t.Fatal(err)
	}
	e := &rsItEnv{itEnv: base, clk: clk, hasher: hasher, hash: hash}
	e.resend = app.NewResend(app.ResendDeps{
		Tx: base.tx, Members: base.repos.Members, Links: base.repos.Links, MailRecords: base.repos.MailRecords,
		LoginFailures: base.repos.LoginFailures, Hasher: hasher, Mail: base.mail, Clock: clk,
	})
	e.signup = base.svc(clk, base.dispatcher(clk))
	e.login = app.NewAuth(app.AuthDeps{
		Tx: base.tx, Members: base.repos.Members, LoginFailures: base.repos.LoginFailures,
		Sessions: base.repos.Sessions, Hasher: hasher, Tokens: newAuTokens(t, clk), Secrets: auItSecrets{}, Clock: clk,
	})
	return e
}

// seedReal은 실제 argon2id 해시로 회원을 만든다. 가입은 registered에, 활성·탈퇴는 registered 시각으로 처리한다.
func (e *rsItEnv) seedReal(t *testing.T, loginID, email string, status domain.MemberStatus, registered time.Time) domain.Member {
	t.Helper()
	su, err := domain.ValidateSignUp(loginID, email, "표시", sgPass, "Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	var out domain.Member
	err = e.run(t, func(ctx context.Context) error {
		m, err := e.repos.Members.Create(ctx, domain.NewPendingMember(uuid.NewV7(), su, e.hash, registered))
		if err != nil {
			return err
		}
		if status != domain.StatusPendingVerification {
			if err := e.repos.Members.Activate(ctx, m.ID, registered); err != nil {
				return err
			}
		}
		if status == domain.StatusWithdrawn {
			if err := e.repos.Members.Withdraw(ctx, m.ID, registered); err != nil {
				return err
			}
		}
		out = m
		return nil
	})
	if err != nil {
		t.Fatalf("seed(%s): %v", loginID, err)
	}
	return out
}

// issue는 회원에게 가입 인증 링크 레코드를 만들고 값의 해시를 기록한다(워커가 하는 일, BE-12).
func (e *rsItEnv) issue(t *testing.T, memberID uuid.UUID, token string) uuid.UUID {
	t.Helper()
	link, err := domain.NewLink(domain.LinkSignupVerification, domain.Email{}, e.clk.Now())
	if err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	err = e.run(t, func(ctx context.Context) error {
		rec, err := e.repos.Links.Create(ctx, app.LinkRecord{ID: uuid.NewV7(), MemberID: memberID, Link: link})
		if err != nil {
			return err
		}
		id = rec.ID
		_, err = e.repos.Links.RecordTokenHash(ctx, rec.ID, auth.HashSecret(token), e.clk.Now())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *rsItEnv) do(loginID, pw string) (app.ResendResult, error) {
	return e.resend.ResendSignupVerification(context.Background(), loginID, pw)
}

// mustDo는 성공을 확인하고 그 요청이 등록한 메일 작업을 돌려준다.
func (e *rsItEnv) mustDo(t *testing.T, loginID string) []sgJob {
	t.Helper()
	e.mail.take()
	if _, err := e.do(loginID, sgPass); err != nil {
		t.Fatalf("%s: 다시 보내기 실패: %v", loginID, err)
	}
	return e.mail.take()
}

func (e *rsItEnv) resendCount(t *testing.T, memberID uuid.UUID) int {
	return e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1 AND kind = 'SIGNUP_RESEND'`, memberID)
}

func (e *rsItEnv) failureCount(t *testing.T, loginID string) int {
	return e.count(t, `SELECT coalesce(sum(failure_count), 0) FROM login_failures WHERE login_id = $1`, loginID)
}

func rsItWantCode(t *testing.T, label string, err error, code string) {
	t.Helper()
	var coded interface{ Code() string }
	if !errors.As(err, &coded) || coded.Code() != code {
		t.Errorf("%s: 오류 = %v, 기대 %s", label, err, code)
	}
}

func TestResendSignupVerification_Integration(t *testing.T) {
	e := newRsItEnv(t)
	t.Run("AC68_BR09_PreviousLinkBecomesLinkInvalid", func(t *testing.T) { rsItSupersede(t, e) })
	t.Run("AC68_AC85_Q110_FourthRequestIsLimitedInBothBranches", func(t *testing.T) { rsItLimit(t, e) })
	t.Run("AC85_Q108_FreedAddressGetsVerificationMail", func(t *testing.T) { rsItAddressFreed(t, e) })
	t.Run("Q208_Q209_CredentialsShareLoginFailureRow", func(t *testing.T) { rsItCredentials(t, e) })
	t.Run("Q110_ConcurrentRequestsNeverExceedTheLimit", func(t *testing.T) { rsItConcurrent(t, e) })
	t.Run("EP11_HTTPOverRealDatabase", func(t *testing.T) { rsItHTTP(t, e) })
}

// 완료 조건 1: 다시 보내기 뒤 이전 링크 L1은 LINK_INVALID이고, 새 링크는 인증된다(AC-68, BR-09).
func rsItSupersede(t *testing.T, e *rsItEnv) {
	e.clk.Set(itT0)
	m := e.seedReal(t, "sup_user1", "sup-user1@example.com", domain.StatusPendingVerification, itT0.Add(-time.Hour))
	e.issue(t, m.ID, "tok-l1-0000001")

	jobs := e.mustDo(t, "sup_user1")
	if len(jobs) != 1 || jobs[0].kind != app.MailSignupVerification || jobs[0].to != "sup-user1@example.com" {
		t.Fatalf("작업 = %+v", jobs)
	}
	if n := e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1 AND superseded_at IS NOT NULL`, m.ID); n != 1 {
		t.Errorf("대체된 링크 = %d, 기대 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM member_links WHERE id = $1 AND token_hash IS NULL AND used_at IS NULL AND superseded_at IS NULL`, jobs[0].recordID); n != 1 {
		t.Error("새 링크 레코드가 값 없이 살아 있어야 한다")
	}

	err := e.signup.VerifySignup(context.Background(), "tok-l1-0000001")
	if !errors.Is(err, domain.ErrLinkInvalid) {
		t.Fatalf("L1 인증 = %v, 기대 LINK_INVALID", err)
	}
	if got, _ := e.member(t, "sup_user1"); got.Status != domain.StatusPendingVerification {
		t.Errorf("대체된 링크로 활성화됐다: %s", got.Status)
	}

	// 워커가 새 레코드에 값을 기록하면 그 링크 L2로 인증된다. 두 번째 다시 보내기는 L2도 무효로 한다.
	e.prepareLink(t, jobs[0].recordID, "tok-l2-0000001", itT0)
	second := e.mustDo(t, "sup_user1")
	if len(second) != 1 || second[0].recordID == jobs[0].recordID {
		t.Fatalf("두 번째 작업 = %+v", second)
	}
	if err := e.signup.VerifySignup(context.Background(), "tok-l2-0000001"); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Fatalf("L2 인증 = %v, 기대 LINK_INVALID", err)
	}
	e.prepareLink(t, second[0].recordID, "tok-l3-0000001", itT0)
	if err := e.signup.VerifySignup(context.Background(), "tok-l3-0000001"); err != nil {
		t.Fatalf("최신 링크 인증: %v", err)
	}
	if got, _ := e.member(t, "sup_user1"); got.Status != domain.StatusActive {
		t.Errorf("최신 링크로 활성화되지 않았다: %s", got.Status)
	}
	// 이미 활성이면 같은 요청은 ALREADY_VERIFIED다.
	if _, err := e.do("sup_user1", sgPass); !errors.Is(err, domain.ErrAlreadyVerified) {
		t.Errorf("활성 뒤 다시 보내기 = %v, 기대 ALREADY_VERIFIED", err)
	}
}

// 완료 조건 2: 네 번째 요청은 메일 작업 없이 EMAIL_REQUEST_LIMITED다. 주소 사용 여부와 무관하게 같은 시점이고
// 60분 이동 창 경계가 맞다(AC-68, AC-85, Q-110).
func rsItLimit(t *testing.T, e *rsItEnv) {
	for _, tc := range []struct {
		name, loginID, email string
		taken                bool
	}{
		{"주소 미사용", "lim_free01", "lim-free@example.com", false},
		{"주소 사용 중", "lim_taken1", "lim-taken@example.com", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.clk.Set(itT0)
			m := e.seedReal(t, tc.loginID, tc.email, domain.StatusPendingVerification, itT0.Add(-time.Hour))
			var holder domain.Member
			if tc.taken {
				holder = e.seedReal(t, "holder_"+tc.loginID[4:], tc.email, domain.StatusActive, itT0.Add(-48*time.Hour))
			}
			// T0, T0+10분, T0+20분에 세 번 성공한다.
			for i, at := range []time.Duration{0, 10 * time.Minute, 20 * time.Minute} {
				e.clk.Set(itT0.Add(at))
				if jobs := e.mustDo(t, tc.loginID); len(jobs) != 1 {
					t.Fatalf("%d번째 작업 = %+v", i+1, jobs)
				}
			}
			if e.resendCount(t, m.ID) != 3 {
				t.Fatalf("기록 = %d", e.resendCount(t, m.ID))
			}
			linksBefore := e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1`, m.ID)
			liveBefore := e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1 AND superseded_at IS NULL`, m.ID)

			assertLimited := func(at time.Duration) {
				t.Helper()
				e.clk.Set(itT0.Add(at))
				e.mail.take()
				_, err := e.do(tc.loginID, sgPass)
				rsItWantCode(t, "한도", err, "EMAIL_REQUEST_LIMITED")
				// Retry-After: 가장 오래된 기록(T0)이 창을 벗어나는 T0+60분까지 남은 시간이다.
				var limited app.EmailRequestLimitedError
				if !errors.As(err, &limited) || limited.RetryAfter() != time.Hour-at {
					t.Errorf("+%v: RetryAfter = %v, 기대 %v", at, err, time.Hour-at)
				}
				if jobs := e.mail.take(); len(jobs) != 0 {
					t.Errorf("한도 초과가 메일 작업을 등록했다: %+v", jobs)
				}
				if e.resendCount(t, m.ID) != 3 ||
					e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1`, m.ID) != linksBefore ||
					e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1 AND superseded_at IS NULL`, m.ID) != liveBefore {
					t.Error("한도 초과가 기록·링크를 바꿨다")
				}
			}
			assertLimited(30 * time.Minute)
			assertLimited(time.Hour - time.Second) // 첫 기록(T0)이 아직 창 안이다.
			if tc.taken && e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1 AND kind = 'EMAIL_IN_USE_NOTICE'`, holder.ID) != 3 {
				t.Error("받는 계정 안내 기록이 3건이어야 한다")
			}

			// 정확히 60분이 지나면 첫 기록이 창을 벗어나 다시 보낼 수 있다.
			e.clk.Set(itT0.Add(time.Hour))
			wantKind := app.MailSignupVerification
			if tc.taken {
				wantKind = app.MailEmailInUseNotice
			}
			if jobs := e.mustDo(t, tc.loginID); len(jobs) != 1 || jobs[0].kind != wantKind {
				t.Errorf("60분 뒤 작업 = %+v, 기대 %s", jobs, wantKind)
			}
			// 그 직후(첫 기록이 빠져 20분·10분 기록 + 방금 기록 = 3건)는 다시 한도다.
			assertLimitedAfter := func() {
				_, err := e.do(tc.loginID, sgPass)
				rsItWantCode(t, "다시 한도", err, "EMAIL_REQUEST_LIMITED")
			}
			assertLimitedAfter()
		})
	}
}

// 완료 조건 3: 사용 중이던 주소가 비면(점유 회원 탈퇴, 이메일 변경) 다음 다시 보내기에 인증 메일 작업이 등록된다(AC-85, Q-108).
func rsItAddressFreed(t *testing.T, e *rsItEnv) {
	e.clk.Set(itT0)
	t.Run("점유 회원 탈퇴", func(t *testing.T) {
		m := e.seedReal(t, "free_wd001", "free-wd@example.com", domain.StatusPendingVerification, itT0.Add(-time.Hour))
		holder := e.seedReal(t, "holder_wd01", "free-wd@example.com", domain.StatusActive, itT0.Add(-48*time.Hour))
		e.issue(t, m.ID, "tok-wd-old-0001")

		jobs := e.mustDo(t, "free_wd001")
		if len(jobs) != 1 || jobs[0].kind != app.MailEmailInUseNotice || jobs[0].recordID != m.ID {
			t.Fatalf("사용 중 작업 = %+v", jobs)
		}
		// 안내 메일 분기는 새 링크를 만들지 않고 이전 링크만 대체한다(Q-108, 데이터 모델 7.3절).
		if n := e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1`, m.ID); n != 1 {
			t.Errorf("링크 레코드 = %d, 기대 1(이전 링크만)", n)
		}
		if n := e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1 AND superseded_at IS NOT NULL`, m.ID); n != 1 {
			t.Error("이전 링크가 대체되지 않았다")
		}
		if n := e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1 AND kind = 'EMAIL_IN_USE_NOTICE'`, holder.ID); n != 1 {
			t.Errorf("받는 계정 안내 기록 = %d", n)
		}

		if err := e.run(t, func(ctx context.Context) error { return e.repos.Members.Withdraw(ctx, holder.ID, itT0) }); err != nil {
			t.Fatal(err)
		}
		jobs = e.mustDo(t, "free_wd001")
		if len(jobs) != 1 || jobs[0].kind != app.MailSignupVerification || jobs[0].to != "free-wd@example.com" {
			t.Fatalf("탈퇴 뒤 작업 = %+v", jobs)
		}
		if n := e.count(t, `SELECT count(*) FROM member_links WHERE id = $1 AND member_id = $2 AND purpose = 'SIGNUP_VERIFICATION' AND superseded_at IS NULL`, jobs[0].recordID, m.ID); n != 1 {
			t.Error("인증 메일 작업이 살아 있는 새 링크 레코드를 가리키지 않는다")
		}
	})
	t.Run("점유 회원 이메일 변경", func(t *testing.T) {
		m := e.seedReal(t, "free_ch001", "free-ch@example.com", domain.StatusPendingVerification, itT0.Add(-time.Hour))
		holder := e.seedReal(t, "holder_ch01", "free-ch@example.com", domain.StatusActive, itT0.Add(-48*time.Hour))
		if jobs := e.mustDo(t, "free_ch001"); len(jobs) != 1 || jobs[0].kind != app.MailEmailInUseNotice {
			t.Fatalf("사용 중 작업 = %+v", jobs)
		}
		newEmail, _ := domain.NewEmail("holder-moved@example.com")
		err := e.run(t, func(ctx context.Context) error { return e.repos.Members.ChangeEmail(ctx, holder.ID, newEmail, itT0) })
		if err != nil {
			t.Fatal(err)
		}
		jobs := e.mustDo(t, "free_ch001")
		if len(jobs) != 1 || jobs[0].kind != app.MailSignupVerification || jobs[0].recordID == m.ID {
			t.Errorf("이메일 변경 뒤 작업 = %+v", jobs)
		}
	})
	t.Run("미사용이던 주소를 활성 회원이 얻으면 안내 메일", func(t *testing.T) {
		e.seedReal(t, "free_tk001", "free-tk@example.com", domain.StatusPendingVerification, itT0.Add(-time.Hour))
		if jobs := e.mustDo(t, "free_tk001"); len(jobs) != 1 || jobs[0].kind != app.MailSignupVerification {
			t.Fatalf("미사용 작업 = %+v", jobs)
		}
		e.seedReal(t, "holder_tk01", "free-tk@example.com", domain.StatusActive, itT0.Add(-time.Minute))
		if jobs := e.mustDo(t, "free_tk001"); len(jobs) != 1 || jobs[0].kind != app.MailEmailInUseNotice {
			t.Errorf("점유 뒤 작업 = %+v", jobs)
		}
	})
}

// 완료 조건 4: 자격 증명 실패와 잠금은 로그인과 같은 login_failures 행을 센다(Q-208, Q-209, NFR-22).
func rsItCredentials(t *testing.T, e *rsItEnv) {
	e.clk.Set(itT0)
	ctx := context.Background()
	m := e.seedReal(t, "cred_user1", "cred-user1@example.com", domain.StatusPendingVerification, itT0.Add(-time.Hour))

	// 로그인으로 4회, 다시 보내기로 1회 틀리면 합쳐 5회라 둘 다 잠긴다.
	for i := 1; i <= 4; i++ {
		if _, err := e.login.Login(ctx, "cred_user1", "Wr0ngPassw0rd"); !errors.Is(err, app.ErrInvalidCredentials) {
			t.Fatalf("로그인 실패 %d = %v", i, err)
		}
	}
	if _, err := e.do("cred_user1", "Wr0ngPassw0rd"); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatalf("다시 보내기 실패 = %v", err)
	}
	if n := e.failureCount(t, "cred_user1"); n != 5 || e.count(t, `SELECT count(*) FROM login_failures WHERE login_id = 'cred_user1'`) != 1 {
		t.Fatalf("실패 계수 = %d, 기대 한 행에 5", n)
	}
	var locked app.LoginLockedError
	e.mail.take()
	if _, err := e.do("cred_user1", sgPass); !errors.As(err, &locked) || locked.After != app.LoginLockDuration {
		t.Fatalf("다시 보내기 잠금 = %v", err)
	}
	if _, err := e.login.Login(ctx, "cred_user1", sgPass); !errors.As(err, &locked) {
		t.Fatalf("로그인 잠금 = %v", err)
	}
	if jobs := e.mail.take(); len(jobs) != 0 || e.resendCount(t, m.ID) != 0 {
		t.Error("잠금 중 요청이 메일 작업·기록을 남겼다")
	}
	// 15분 뒤 풀리고, 올바른 비밀번호는 계수 행을 지운다.
	e.clk.Set(itT0.Add(app.LoginLockDuration))
	if jobs := e.mustDo(t, "cred_user1"); len(jobs) != 1 {
		t.Fatalf("잠금 해제 뒤 작업 = %+v", jobs)
	}
	if n := e.failureCount(t, "cred_user1"); n != 0 {
		t.Errorf("올바른 비밀번호 뒤 계수 = %d, 기대 0", n)
	}
	e.clk.Set(itT0)

	// 없는 식별자·형식 틀린 식별자: 없는 것도 같은 계수와 잠금이다.
	for range app.LoginFailureLimit {
		if _, err := e.do("ghost_user1", sgPass); !errors.Is(err, app.ErrInvalidCredentials) {
			t.Fatalf("없는 식별자 = %v", err)
		}
	}
	if _, err := e.do("ghost_user1", sgPass); !errors.As(err, &locked) {
		t.Errorf("없는 식별자 잠금 = %v", err)
	}
	if _, err := e.do("Bad Id!", sgPass); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Errorf("형식 틀린 식별자 = %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM login_failures`); n == 0 {
		t.Error("실패 행이 없다")
	}

	// 활성 회원 + 올바른 비밀번호는 ALREADY_VERIFIED, 기한 지난 가입·탈퇴는 INVALID_CREDENTIALS(실패로 셈).
	e.seedReal(t, "cred_active", "cred-active@example.com", domain.StatusActive, itT0.Add(-24*time.Hour))
	if _, err := e.do("cred_active", sgPass); !errors.Is(err, domain.ErrAlreadyVerified) {
		t.Errorf("활성 = %v", err)
	}
	if _, err := e.do("cred_active", "Wr0ngPassw0rd"); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Errorf("활성 + 틀린 비밀번호 = %v", err)
	}
	e.seedReal(t, "cred_expire", "cred-expire@example.com", domain.StatusPendingVerification, itT0.Add(-domain.UnverifiedRegistrationTTL))
	e.seedReal(t, "cred_wdrawn", "cred-wdrawn@example.com", domain.StatusWithdrawn, itT0.Add(-48*time.Hour))
	for _, id := range []string{"cred_expire", "cred_wdrawn"} {
		if _, err := e.do(id, sgPass); !errors.Is(err, app.ErrInvalidCredentials) {
			t.Errorf("%s = %v, 기대 INVALID_CREDENTIALS", id, err)
		}
		if n := e.failureCount(t, id); n != 1 {
			t.Errorf("%s 실패 계수 = %d, 기대 1", id, n)
		}
	}
	// 기한 안(168시간 1초 전)의 가입은 다시 보낼 수 있다.
	e.seedReal(t, "cred_edge01", "cred-edge@example.com", domain.StatusPendingVerification, itT0.Add(-domain.UnverifiedRegistrationTTL+time.Second))
	if jobs := e.mustDo(t, "cred_edge01"); len(jobs) != 1 {
		t.Errorf("기한 1초 전 작업 = %+v", jobs)
	}
	// 인증 대기 가입의 로그인은 계속 EMAIL_VERIFICATION_REQUIRED다(다시 보내기가 상태를 바꾸지 않는다).
	var need app.EmailVerificationRequiredError
	if _, err := e.login.Login(ctx, "cred_edge01", sgPass); !errors.As(err, &need) {
		t.Errorf("인증 대기 로그인 = %v", err)
	}
}

// 같은 가입에 동시 요청이 몰려도 회원 행 FOR UPDATE 덕에 60분 3회를 넘지 않고, 살아 있는 링크는 하나다(Q-110, 데이터 모델 9장).
func rsItConcurrent(t *testing.T, e *rsItEnv) {
	e.clk.Set(itT0)
	for _, taken := range []bool{false, true} {
		id, email := "conc_free01", "conc-free@example.com"
		if taken {
			id, email = "conc_taken1", "conc-taken@example.com"
		}
		m := e.seedReal(t, id, email, domain.StatusPendingVerification, itT0.Add(-time.Hour))
		var holder domain.Member
		if taken {
			holder = e.seedReal(t, "holder_conc1", email, domain.StatusActive, itT0.Add(-48*time.Hour))
		}
		e.issue(t, m.ID, "tok-conc-"+id)
		e.mail.take()

		const n = 8
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = e.do(id, sgPass)
			}()
		}
		wg.Wait()
		ok, limited := 0, 0
		for _, err := range errs {
			var coded interface{ Code() string }
			switch {
			case err == nil:
				ok++
			case errors.As(err, &coded) && coded.Code() == "EMAIL_REQUEST_LIMITED":
				limited++
			default:
				t.Errorf("예상 밖 오류: %v", err)
			}
		}
		if ok != app.MailRequestLimit || limited != n-app.MailRequestLimit {
			t.Errorf("taken=%v: 성공 %d, 한도 %d, 기대 %d, %d", taken, ok, limited, app.MailRequestLimit, n-app.MailRequestLimit)
		}
		if got := e.resendCount(t, m.ID); got != app.MailRequestLimit {
			t.Errorf("taken=%v: 기록 = %d", taken, got)
		}
		if jobs := e.mail.take(); len(jobs) != app.MailRequestLimit {
			t.Errorf("taken=%v: 작업 = %d건", taken, len(jobs))
		}
		live := e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1 AND superseded_at IS NULL`, m.ID)
		wantLive := 1
		if taken { // 안내 메일 분기는 새 링크를 만들지 않으므로 살아 있는 링크가 없다.
			wantLive = 0
			if got := e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1 AND kind = 'EMAIL_IN_USE_NOTICE'`, holder.ID); got != app.MailRequestLimit {
				t.Errorf("받는 계정 안내 기록 = %d", got)
			}
		}
		if live != wantLive {
			t.Errorf("taken=%v: 살아 있는 링크 = %d, 기대 %d", taken, live, wantLive)
		}
	}
}

// EP-11을 실제 DB 위에서 HTTP로 본다: 202 + 입력한 이메일, 401, 409, 429(Retry-After).
func rsItHTTP(t *testing.T, e *rsItEnv) {
	e.clk.Set(itT0)
	srv, err := httpx.NewServer(httpx.Options{Logger: slog.New(slog.DiscardHandler), Clock: e.clk, PublicOrigin: itOrigin})
	if err != nil {
		t.Fatal(err)
	}
	memberhttp.NewResendHandler(e.resend, nil).Register(srv.Public)
	h := srv.Handler
	post := func(loginID, pw string) itResp {
		return itPost(h, "/signups/verification-emails", map[string]string{"loginId": loginID, "password": pw})
	}
	e.seedReal(t, "http_user01", "Http-User@Example.com", domain.StatusPendingVerification, itT0.Add(-time.Hour))
	e.seedReal(t, "http_active", "http-active@example.com", domain.StatusActive, itT0.Add(-time.Hour))
	e.mail.take()

	r := post("http_user01", sgPass)
	if r.Code != 202 || string(r.Body) != `{"email":"Http-User@Example.com"}` {
		t.Fatalf("202 = %d %s", r.Code, r.Body)
	}
	if r := post("http_user01", "Wr0ngPassw0rd"); r.Code != 401 || r.problemCode(t) != "INVALID_CREDENTIALS" {
		t.Errorf("401 = %d %s", r.Code, r.Body)
	}
	if r := post("http_active", sgPass); r.Code != 409 || r.problemCode(t) != "ALREADY_VERIFIED" {
		t.Errorf("409 = %d %s", r.Code, r.Body)
	}
	if r := post("", ""); r.Code != 422 || r.problemCode(t) != "VALIDATION_FAILED" {
		t.Errorf("422 = %d %s", r.Code, r.Body)
	}
	post("http_user01", sgPass)
	post("http_user01", sgPass)
	r = post("http_user01", sgPass)
	secs, convErr := strconv.Atoi(r.Header.Get("Retry-After"))
	if r.Code != 429 || r.problemCode(t) != "EMAIL_REQUEST_LIMITED" || convErr != nil || secs != 3600 {
		t.Errorf("429 = %d %s %v", r.Code, r.Body, r.Header)
	}
	if jobs := e.mail.take(); len(jobs) != 3 {
		t.Errorf("작업 = %d건, 기대 3", len(jobs))
	}
}
