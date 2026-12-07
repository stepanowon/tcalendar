//go:build integration

package app_test

// 비밀번호 재설정 통합 시험(BE-15, UC-24, FR-09, EP-14~EP-16, AC-74~AC-77, ADR-09, TEST-03, TEST-04).
// 실제 PostgreSQL 저장소와 db.TxManager 위에서 app.PasswordReset을 돌리고, 비밀번호는 실제 argon2id(auth.Hasher),
// 로그인·갱신은 실제 app.Auth, 링크 값 발급은 실제 app.MailJobs(워커가 하는 일)다. 메일 작업 큐는 기록기다.
// 시험 DB 생성이 느려 하나의 최상위 시험이 DB 하나를 공유하고, 하위 시험은 서로 다른 식별자·이메일을 쓴다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/member/app/

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
)

const (
	rziOld = "Oldpass123"
	rziNew = "newSeoul2027"
)

type rziEnv struct {
	*itEnv
	clk    *clock.Fixed
	hasher *auth.Hasher
	hash   string
	reset  *app.PasswordReset
	login  *app.Auth
	jobs   *app.MailJobs
}

func newRziEnv(t *testing.T) *rziEnv {
	t.Helper()
	base := newItEnv(t)
	clk := clock.NewFixed(itT0)
	hasher := auth.NewHasher(nil, 4)
	hash, err := hasher.Hash(context.Background(), rziOld)
	if err != nil {
		t.Fatal(err)
	}
	e := &rziEnv{itEnv: base, clk: clk, hasher: hasher, hash: hash}
	e.reset = app.NewPasswordReset(app.ResetDeps{
		Tx: base.tx, Members: base.repos.Members, Links: base.repos.Links, MailRecords: base.repos.MailRecords,
		Sessions: base.repos.Sessions, LoginFailures: base.repos.LoginFailures, RecheckFailures: base.repos.RecheckFailures,
		Hasher: hasher, Secrets: auItSecrets{}, Mail: base.mail, Clock: clk,
	})
	e.login = app.NewAuth(app.AuthDeps{
		Tx: base.tx, Members: base.repos.Members, LoginFailures: base.repos.LoginFailures,
		Sessions: base.repos.Sessions, Hasher: hasher, Tokens: newAuTokens(t, clk), Secrets: auItSecrets{}, Clock: clk,
	})
	e.jobs = app.NewMailJobs(app.MailJobsDeps{
		Tx: base.tx, Links: base.repos.Links, Secrets: auItSecrets{}, Generator: auItSecrets{}, Clock: clk,
	})
	return e
}

// seedReal은 실제 argon2id 해시(Oldpass123)로 회원을 만든다. 활성·탈퇴는 가입과 같은 시각에 처리한다.
func (e *rziEnv) seedReal(t *testing.T, loginID, email string, status domain.MemberStatus) domain.Member {
	t.Helper()
	su, err := domain.ValidateSignUp(loginID, email, "표시", rziOld, "Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	reg := e.clk.Now().Add(-72 * time.Hour)
	var out domain.Member
	err = e.run(t, func(ctx context.Context) error {
		m, err := e.repos.Members.Create(ctx, domain.NewPendingMember(uuid.NewV7(), su, e.hash, reg))
		if err != nil {
			return err
		}
		if status != domain.StatusPendingVerification {
			if err := e.repos.Members.Activate(ctx, m.ID, reg); err != nil {
				return err
			}
		}
		if status == domain.StatusWithdrawn {
			if err := e.repos.Members.Withdraw(ctx, m.ID, reg); err != nil {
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

// issue는 재설정 링크를 직접 만든다(요청 + 워커의 값 발급과 같은 상태). 값은 token이다.
func (e *rziEnv) issue(t *testing.T, memberID uuid.UUID, token string, issuedAt time.Time) uuid.UUID {
	t.Helper()
	link, err := domain.NewLink(domain.LinkPasswordReset, domain.Email{}, issuedAt)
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
		_, err = e.repos.Links.RecordTokenHash(ctx, rec.ID, auth.HashSecret(token), issuedAt)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *rziEnv) request(t *testing.T, v string) []sgJob {
	t.Helper()
	e.mail.take()
	if err := e.reset.RequestReset(context.Background(), v); err != nil {
		t.Fatalf("%q 요청 실패: %v", v, err)
	}
	return e.mail.take()
}

// tokenFor는 메일 작업의 링크 레코드에 워커처럼 값을 만들어 돌려준다.
func (e *rziEnv) tokenFor(t *testing.T, j sgJob) string {
	t.Helper()
	issue, err := e.jobs.IssueLinkValue(context.Background(), j.recordID)
	if err != nil {
		t.Fatalf("링크 값 발급: %v", err)
	}
	if issue.Purpose != domain.LinkPasswordReset {
		t.Fatalf("용도 = %s", issue.Purpose)
	}
	return issue.Value
}

func (e *rziEnv) complete(token, pw string) error {
	return e.reset.CompleteReset(context.Background(), token, pw)
}

func (e *rziEnv) canLogin(loginID, pw string) error {
	_, err := e.login.Login(context.Background(), loginID, pw)
	return err
}

func (e *rziEnv) recordsOf(t *testing.T, memberID uuid.UUID) int {
	return e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1 AND kind = 'PASSWORD_RESET'`, memberID)
}

func (e *rziEnv) sessionCount(t *testing.T, memberID uuid.UUID) int {
	return e.count(t, "SELECT count(*) FROM auth_sessions WHERE member_id = $1", memberID)
}

func (e *rziEnv) liveLinks(t *testing.T, memberID uuid.UUID) int {
	return e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1 AND purpose = 'PASSWORD_RESET'
		AND used_at IS NULL AND superseded_at IS NULL`, memberID)
}

func (e *rziEnv) usedLinks(t *testing.T, memberID uuid.UUID) int {
	return e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1 AND purpose = 'PASSWORD_RESET' AND used_at IS NOT NULL`, memberID)
}

func TestPasswordReset_BE15_Integration(t *testing.T) {
	e := newRziEnv(t)
	t.Run("AC-74 BR-52 활성·없음·인증 대기·탈퇴 요청은 모두 성공하고 메일 작업은 활성 회원에만 생긴다", func(t *testing.T) { rziAC74(t, e) })
	t.Run("AC-76 Q-106 식별자와 이메일 요청을 합산해 60분 안 네 번째는 작업이 없다", func(t *testing.T) { rziAC76(t, e) })
	t.Run("AC-75 BR-53 만료·사용·대체된 링크는 LINK_INVALID이고 비밀번호가 바뀌지 않는다", func(t *testing.T) { rziAC75(t, e) })
	t.Run("AC-77 Q-79 Q-97 완료 뒤 모든 기기의 갱신이 실패하고 잠금이 풀려 새 비밀번호로 로그인된다", func(t *testing.T) { rziAC77(t, e) })
	t.Run("Q-207 링크 확인은 소모하지 않는다", func(t *testing.T) { rziCheck(t, e) })
	t.Run("BR-07 링크가 살아 있어도 탈퇴한 회원은 LINK_INVALID", func(t *testing.T) { rziWithdrawn(t, e) })
	t.Run("9장 같은 링크 동시 완료는 하나만 성공한다", func(t *testing.T) { rziConcurrentComplete(t, e) })
	t.Run("9장 같은 회원의 동시 요청이 한도를 넘지 않는다", func(t *testing.T) { rziConcurrentRequest(t, e) })
	t.Run("9장 요청과 완료가 동시에 와도 교착 없이 끝난다", func(t *testing.T) { rziRequestVsComplete(t, e) })
	t.Run("NFR-21 완료 중 실패하면 링크·비밀번호·세션·잠금이 모두 그대로다", func(t *testing.T) { rziRollback(t, e) })
}

func rziAC74(t *testing.T, e *rziEnv) {
	e.clk.Set(itT0)
	kim := e.seedReal(t, "kim01", "Kim@Example.com", domain.StatusActive)
	e.seedReal(t, "choi04", "choi@example.com", domain.StatusPendingVerification)
	e.seedReal(t, "lee02", "lee@example.com", domain.StatusWithdrawn)
	e.seedReal(t, "park03", "park@example.com", domain.StatusActive)

	for _, c := range []struct {
		name, in string
		wantJob  bool
	}{
		{"식별자", "kim01", true},
		{"이메일 소문자", "kim@example.com", true},
		{"이메일 대문자 섞임", "KIM@EXAMPLE.COM", true},
		{"없는 식별자", "nobody", false},
		{"인증 대기 식별자", "choi04", false},
		{"인증 대기 이메일", "choi@example.com", false},
		{"탈퇴 식별자", "lee02", false},
		{"탈퇴 이메일", "lee@example.com", false},
	} {
		jobs := e.request(t, c.in)
		switch {
		case c.wantJob && (len(jobs) != 1 || jobs[0].kind != app.MailPasswordReset || jobs[0].to != "Kim@Example.com"):
			t.Errorf("%s: 작업 = %+v, 기대 PASSWORD_RESET -> Kim@Example.com 1건", c.name, jobs)
		case !c.wantJob && len(jobs) != 0:
			t.Errorf("%s: 작업이 생겼다: %+v", c.name, jobs)
		}
	}
	// 활성 회원 요청만 링크·기록을 만든다. 나머지 회원에게는 아무 행도 없다.
	if n := e.count(t, `SELECT count(*) FROM member_links WHERE purpose = 'PASSWORD_RESET'`); n != 3 {
		t.Errorf("재설정 링크 행 %d개, 기대 3개(kim01 요청 3회)", n)
	}
	if e.liveLinks(t, kim.ID) != 1 || e.recordsOf(t, kim.ID) != 3 {
		t.Errorf("살아 있는 링크 %d개, 기록 %d건, 기대 1개와 3건", e.liveLinks(t, kim.ID), e.recordsOf(t, kim.ID))
	}
	if n := e.count(t, `SELECT count(*) FROM mail_send_records WHERE kind = 'PASSWORD_RESET'`); n != 3 {
		t.Errorf("전체 PASSWORD_RESET 기록 %d건, 기대 3건", n)
	}
	// 빈 값은 필드 오류다.
	if err := e.reset.RequestReset(context.Background(), "  "); err == nil {
		t.Error("빈 값이 성공했다")
	}
}

func rziAC76(t *testing.T, e *rziEnv) {
	m := e.seedReal(t, "han_ac76", "Han.AC76@Example.com", domain.StatusActive)
	steps := []struct {
		at      time.Duration
		in      string
		wantJob bool
	}{
		{0, "han_ac76", true},
		{10 * time.Minute, "han.ac76@example.com", true},
		{20 * time.Minute, "han_ac76", true},
		{30 * time.Minute, "han_ac76", false},
		{59*time.Minute + 59*time.Second, "han.ac76@example.com", false},
		{time.Hour, "han_ac76", true}, // 10:00 기록이 창을 벗어나 최근 60분에 두 건
	}
	for _, s := range steps {
		e.clk.Set(itT0.Add(s.at))
		jobs := e.request(t, s.in)
		if (len(jobs) == 1) != s.wantJob || len(jobs) > 1 {
			t.Errorf("+%v %s: 작업 %d건, 기대 작업 있음=%v", s.at, s.in, len(jobs), s.wantJob)
		}
	}
	if n := e.recordsOf(t, m.ID); n != 4 {
		t.Errorf("기록 %d건, 기대 4건", n)
	}
	// 한도에 걸린 요청은 이전 링크를 무효로 만들지 않는다(메일이 없으므로).
	if n := e.liveLinks(t, m.ID); n != 1 {
		t.Errorf("살아 있는 링크 %d개, 기대 1개(마지막 메일의 링크)", n)
	}
	e.clk.Set(itT0)
}

func rziAC75(t *testing.T, e *rziEnv) {
	cases := []struct {
		name  string
		at    time.Duration
		setup func(t *testing.T, e *rziEnv, m domain.Member) string
		valid bool
	}{
		{"10:29:59", 30*time.Minute - time.Second, nil, true},
		{"10:30:00", 30 * time.Minute, nil, false},
		{"사용한 링크", 5 * time.Minute, func(t *testing.T, e *rziEnv, m domain.Member) string {
			r1 := "R1-token-" + m.LoginID.String()
			if err := e.complete(r1, "firstUse2027"); err != nil {
				t.Fatal(err)
			}
			return r1
		}, false},
		{"R2로 대체된 R1", 20 * time.Minute, func(t *testing.T, e *rziEnv, m domain.Member) string {
			e.clk.Set(itT0.Add(10 * time.Minute))
			jobs := e.request(t, m.LoginID.String())
			if len(jobs) != 1 {
				t.Fatalf("R2 작업 %d건", len(jobs))
			}
			if err := e.complete(e.tokenFor(t, jobs[0]), "viaSecond2027"); err != nil {
				t.Fatalf("R2로 완료: %v", err) // R2는 정상이다. R1만 시험한다.
			}
			return "R1-token-" + m.LoginID.String()
		}, false},
		{"모르는 값", time.Minute, func(t *testing.T, e *rziEnv, m domain.Member) string { return "never-issued" }, false},
	}
	for i, c := range cases {
		e.clk.Set(itT0)
		loginID := fmt.Sprintf("an_ac75_%d", i)
		m := e.seedReal(t, loginID, fmt.Sprintf("ac75_%d@example.com", i), domain.StatusActive)
		r1 := "R1-token-" + loginID // 링크 값 해시는 전체에서 유일하다
		e.issue(t, m.ID, r1, itT0)
		token := r1
		if c.setup != nil {
			token = c.setup(t, e, m)
		}
		changedBefore := e.passwordHash(t, m.ID)
		e.clk.Set(itT0.Add(c.at))
		err := e.complete(token, rziNew)
		if c.valid {
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			if e.passwordHash(t, m.ID) == changedBefore {
				t.Errorf("%s: 비밀번호가 바뀌지 않았다", c.name)
			}
			continue
		}
		if !errors.Is(err, domain.ErrLinkInvalid) {
			t.Errorf("%s: err = %v, 기대 LINK_INVALID", c.name, err)
		}
		if got := e.passwordHash(t, m.ID); got != changedBefore {
			t.Errorf("%s: 비밀번호가 바뀌었다", c.name)
		}
		// 새 비밀번호로는 로그인되지 않는다(R2로 바꾼 경우는 그 비밀번호 viaSecond2027만).
		if err := e.canLogin(loginID, rziNew); !errors.Is(err, app.ErrInvalidCredentials) {
			t.Errorf("%s: 무효 링크의 비밀번호로 로그인됐다: %v", c.name, err)
		}
	}
	e.clk.Set(itT0)
}

func (e *rziEnv) passwordHash(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var h string
	if err := e.pool.QueryRow(context.Background(), `SELECT password_hash FROM members WHERE id = $1`, id).Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

func rziAC77(t *testing.T, e *rziEnv) {
	e.clk.Set(itT0)
	ctx := context.Background()
	kim := e.seedReal(t, "kim_ac77", "kim77@example.com", domain.StatusActive)
	other := e.seedReal(t, "oth_ac77", "oth77@example.com", domain.StatusActive)

	// 기기 X, Y(kim), 다른 회원의 기기.
	x, err := e.login.Login(ctx, "kim_ac77", rziOld)
	if err != nil {
		t.Fatal(err)
	}
	y, err := e.login.Login(ctx, "kim_ac77", rziOld)
	if err != nil {
		t.Fatal(err)
	}
	o, err := e.login.Login(ctx, "oth_ac77", rziOld)
	if err != nil {
		t.Fatal(err)
	}
	// 다른 곳에서 틀린 비밀번호 5회로 잠그고, 재확인 실패 행도 만든다.
	for range app.LoginFailureLimit {
		if err := e.canLogin("kim_ac77", "Wr0ngPassw0rd"); !errors.Is(err, app.ErrInvalidCredentials) {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := e.run(t, func(ctx context.Context) error {
			_, err := e.repos.RecheckFailures.Record(ctx, kim.ID, itT0)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	_ = e.canLogin("oth_ac77", "Wr0ngPassw0rd") // 다른 회원의 실패 행은 남아야 한다
	var locked app.LoginLockedError
	if err := e.canLogin("kim_ac77", rziOld); !errors.As(err, &locked) {
		t.Fatalf("잠금 전제가 아니다: %v", err)
	}

	// 요청 → 워커가 링크 값을 만든다 → 확인(소모 없음).
	jobs := e.request(t, "kim_ac77")
	if len(jobs) != 1 {
		t.Fatalf("작업 %d건", len(jobs))
	}
	token := e.tokenFor(t, jobs[0])
	if err := e.reset.CheckResetLink(ctx, token); err != nil {
		t.Fatalf("확인: %v", err)
	}

	// 정책 위반은 거부되고 링크는 계속 쓸 수 있다. 아무것도 바뀌지 않는다.
	hashBefore := e.passwordHash(t, kim.ID)
	for _, pw := range []string{"", "short1", "alllettersnodigit", "kim_ac77"} {
		err := e.complete(token, pw)
		var fe interface{ Field() string }
		if !errors.As(err, &fe) || fe.Field() != "newPassword" {
			t.Fatalf("%q: err = %v, 기대 newPassword 필드 오류", pw, err)
		}
	}
	if e.usedLinks(t, kim.ID) != 0 || e.passwordHash(t, kim.ID) != hashBefore {
		t.Fatal("정책 위반이 링크를 소모하거나 비밀번호를 바꿨다")
	}
	if n := e.sessionCount(t, kim.ID); n != 2 {
		t.Fatalf("정책 위반 뒤 세션 %d개, 기대 2개", n)
	}
	if n := e.count(t, `SELECT failure_count FROM login_failures WHERE login_id = 'kim_ac77'`); n != 5 {
		t.Fatalf("정책 위반 뒤 로그인 실패 계수 %d, 기대 5", n)
	}
	if err := e.reset.CheckResetLink(ctx, token); err != nil {
		t.Fatalf("정책 위반 뒤 확인: %v", err)
	}

	// 29분 뒤에도 같은 링크로 완료한다.
	e.clk.Set(itT0.Add(29 * time.Minute))
	if err := e.complete(token, rziNew); err != nil {
		t.Fatalf("완료: %v", err)
	}

	// X, Y의 Refresh Token은 갱신에 실패한다. 다른 회원의 것은 계속 된다.
	for name, tok := range map[string]string{"X": x.RefreshToken, "Y": y.RefreshToken} {
		if _, err := e.login.Refresh(ctx, tok); !errors.Is(err, app.ErrRefreshTokenInvalid) {
			t.Errorf("기기 %s: 갱신 err = %v, 기대 REFRESH_TOKEN_INVALID", name, err)
		}
	}
	if _, err := e.login.Refresh(ctx, o.RefreshToken); err != nil {
		t.Errorf("다른 회원의 갱신이 실패했다: %v", err)
	}
	if n := e.sessionCount(t, kim.ID); n != 0 {
		t.Errorf("세션 %d개 남음", n)
	}
	if n := e.sessionCount(t, other.ID); n != 1 {
		t.Errorf("다른 회원의 세션 %d개, 기대 1개", n)
	}

	// 잠금이 풀려 새 비밀번호로 바로 로그인된다. 이전 비밀번호는 안 된다.
	if n := e.count(t, `SELECT count(*) FROM login_failures WHERE login_id = 'kim_ac77'`); n != 0 {
		t.Errorf("로그인 실패 행 %d개 남음", n)
	}
	if n := e.count(t, `SELECT count(*) FROM password_recheck_failures WHERE member_id = $1`, kim.ID); n != 0 {
		t.Errorf("재확인 실패 행 %d개 남음", n)
	}
	if n := e.count(t, `SELECT count(*) FROM login_failures WHERE login_id = 'oth_ac77'`); n != 1 {
		t.Errorf("다른 회원의 실패 행 %d개, 기대 1개", n)
	}
	if err := e.canLogin("kim_ac77", rziOld); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Errorf("이전 비밀번호 로그인: %v, 기대 INVALID_CREDENTIALS(잠금이 아님)", err)
	}
	if err := e.canLogin("kim_ac77", rziNew); err != nil {
		t.Errorf("새 비밀번호 로그인: %v", err)
	}
	// 링크는 한 번뿐이다.
	if err := e.complete(token, "another2027X"); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("재사용: %v", err)
	}
	e.clk.Set(itT0)
}

func rziCheck(t *testing.T, e *rziEnv) {
	e.clk.Set(itT0)
	m := e.seedReal(t, "chk_q207", "chk207@example.com", domain.StatusActive)
	e.issue(t, m.ID, "R-check", itT0)
	for range 3 {
		if err := e.reset.CheckResetLink(context.Background(), "R-check"); err != nil {
			t.Fatal(err)
		}
	}
	if e.usedLinks(t, m.ID) != 0 || e.liveLinks(t, m.ID) != 1 {
		t.Error("확인이 링크를 소모했다")
	}
	e.clk.Set(itT0.Add(30 * time.Minute))
	if err := e.reset.CheckResetLink(context.Background(), "R-check"); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("만료 확인: %v", err)
	}
	e.clk.Set(itT0)
}

func rziWithdrawn(t *testing.T, e *rziEnv) {
	e.clk.Set(itT0)
	m := e.seedReal(t, "gone_br07", "gone07@example.com", domain.StatusActive)
	e.issue(t, m.ID, "R-gone", itT0)
	if err := e.run(t, func(ctx context.Context) error { return e.repos.Members.Withdraw(ctx, m.ID, itT0) }); err != nil {
		t.Fatal(err)
	}
	if err := e.reset.CheckResetLink(context.Background(), "R-gone"); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("탈퇴 회원 확인: %v", err)
	}
	if err := e.complete("R-gone", rziNew); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("탈퇴 회원 완료: %v", err)
	}
	if e.usedLinks(t, m.ID) != 0 {
		t.Error("실패한 완료가 링크를 소모했다")
	}
	if jobs := e.request(t, "gone_br07"); len(jobs) != 0 {
		t.Errorf("탈퇴 회원 요청에 작업이 생겼다: %+v", jobs)
	}
}

func rziConcurrentComplete(t *testing.T, e *rziEnv) {
	e.clk.Set(itT0)
	m := e.seedReal(t, "race_cmp1", "racec1@example.com", domain.StatusActive)
	e.issue(t, m.ID, "R-race", itT0)
	const n = 6
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = e.complete("R-race", fmt.Sprintf("racePass%d2027", i))
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, domain.ErrLinkInvalid):
			t.Errorf("예상 밖 오류: %v", err)
		}
	}
	if ok != 1 || e.usedLinks(t, m.ID) != 1 {
		t.Errorf("성공 %d건, 사용된 링크 %d개, 기대 1건과 1개", ok, e.usedLinks(t, m.ID))
	}
}

func rziConcurrentRequest(t *testing.T, e *rziEnv) {
	e.clk.Set(itT0)
	m := e.seedReal(t, "race_req1", "racer1@example.com", domain.StatusActive)
	const n = 8
	errs := make([]error, n)
	e.mail.take()
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			in := "race_req1"
			if i%2 == 1 {
				in = "racer1@example.com"
			}
			errs[i] = e.reset.RequestReset(context.Background(), in)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("요청 %d: %v", i, err)
		}
	}
	if jobs := e.mail.take(); len(jobs) != app.MailRequestLimit {
		t.Errorf("작업 %d건, 기대 %d건(회원 행 잠금으로 한도 직렬화)", len(jobs), app.MailRequestLimit)
	}
	if e.recordsOf(t, m.ID) != app.MailRequestLimit || e.liveLinks(t, m.ID) != 1 {
		t.Errorf("기록 %d건, 살아 있는 링크 %d개, 기대 3건과 1개", e.recordsOf(t, m.ID), e.liveLinks(t, m.ID))
	}
}

// 요청(회원 행 -> 링크 대체)과 완료(링크 사용 -> 회원 행)는 문서 9.2절의 순서대로 서로 반대 순서로 잠근다.
// 이 시험은 두 작업을 겹쳐 돌려도 끝나고(교착 없음), 결과가 일관되는지 본다. 교착이 DB에서 감지되면 오류로 보인다.
func rziRequestVsComplete(t *testing.T, e *rziEnv) {
	e.clk.Set(itT0)
	m := e.seedReal(t, "race_mix1", "racem1@example.com", domain.StatusActive)
	for round := range 20 {
		e.clk.Set(itT0.Add(time.Duration(round) * 2 * time.Hour))
		token := fmt.Sprintf("R-mix-%d", round)
		// 이전 라운드의 살아 있는 링크를 치워 둔다(회원·용도당 현재 링크는 하나, uq_member_links_current).
		if err := e.run(t, func(ctx context.Context) error {
			_, err := e.repos.Links.SupersedeCurrent(ctx, m.ID, domain.LinkPasswordReset, e.clk.Now())
			return err
		}); err != nil {
			t.Fatal(err)
		}
		e.issue(t, m.ID, token, e.clk.Now())
		var wg sync.WaitGroup
		var reqErr, cmpErr error
		wg.Add(2)
		go func() { defer wg.Done(); reqErr = e.reset.RequestReset(context.Background(), "race_mix1") }()
		go func() { defer wg.Done(); cmpErr = e.complete(token, fmt.Sprintf("mixPass%d2027", round)) }()
		wg.Wait()
		if reqErr != nil {
			t.Errorf("round %d 요청: %v", round, reqErr)
		}
		if cmpErr != nil && !errors.Is(cmpErr, domain.ErrLinkInvalid) {
			t.Errorf("round %d 완료: %v", round, cmpErr)
		}
	}
	e.mail.take()
	e.clk.Set(itT0)
}

func rziRollback(t *testing.T, e *rziEnv) {
	e.clk.Set(itT0)
	ctx := context.Background()
	m := e.seedReal(t, "roll_n21", "roll21@example.com", domain.StatusActive)
	e.issue(t, m.ID, "R-roll", itT0)
	if _, err := e.login.Login(ctx, "roll_n21", rziOld); err != nil {
		t.Fatal(err)
	}
	_ = e.canLogin("roll_n21", "Wr0ngPassw0rd")
	hashBefore := e.passwordHash(t, m.ID)

	// 다른 용도의 링크와 같은 값을 쓰지 않으므로, 완료 도중 오류는 세션 삭제 단계를 막아 흉내 낸다:
	// 요청 컨텍스트가 이미 취소되면 첫 쿼리부터 실패해 아무것도 반영되지 않는다.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if err := e.reset.CompleteReset(cctx, "R-roll", rziNew); err == nil || errors.Is(err, domain.ErrLinkInvalid) {
		t.Fatalf("취소된 컨텍스트: err = %v, 기대 인프라 오류", err)
	}
	if e.usedLinks(t, m.ID) != 0 || e.passwordHash(t, m.ID) != hashBefore || e.sessionCount(t, m.ID) != 1 ||
		e.count(t, `SELECT failure_count FROM login_failures WHERE login_id = 'roll_n21'`) != 1 {
		t.Error("실패한 완료가 일부를 반영했다")
	}
	if err := e.complete("R-roll", rziNew); err != nil {
		t.Errorf("되돌려진 뒤 다시 완료: %v", err)
	}
}
