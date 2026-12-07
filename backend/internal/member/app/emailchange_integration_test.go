//go:build integration

package app_test

// 이메일 변경 요청·인증 통합 시험(BE-17, UC-23, AC-71, AC-83, BR-08, BR-51, BR-54, Q-109, Q-110, Q-223, ADR-09, TEST-03, TEST-04).
// 실제 PostgreSQL 저장소와 db.TxManager(회원 제약 매핑 등록) 위에서 app.EmailChange를 돌리고, 비밀번호 검증은 실제
// argon2id(auth.Hasher), HTTP 시나리오는 실제 인증 미들웨어다. 메일 작업 큐는 기록기다(itMail).
// 시험 DB 생성이 느려 하나의 최상위 시험이 DB 하나를 공유하고, 하위 시험은 서로 다른 식별자·이메일을 쓴다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/member/app/

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
	"uuid"

	memberhttp "tcalendar/backend/internal/member/adapter/http"
	"tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/httpx"
)

type ecItEnv struct {
	*auItEnv
	mail   *itMail
	change *app.EmailChange
}

func newEcItEnv(t *testing.T) *ecItEnv {
	t.Helper()
	base := newAuItEnv(t)
	e := &ecItEnv{auItEnv: base, mail: &itMail{}}
	e.change = app.NewEmailChange(app.EmailChangeDeps{
		Tx: base.tx, Members: base.repos.Members, Links: base.repos.Links, MailRecords: base.repos.MailRecords,
		Secrets: auItSecrets{}, Mail: e.mail, Clock: base.clk,
		Recheck: app.NewRecheck(app.RecheckDeps{Failures: base.repos.RecheckFailures, Verifier: base.hasher, Clock: base.clk}),
	})
	return e
}

func (e *ecItEnv) request(m domain.Member, newEmail, pw string) error {
	return e.change.RequestEmailChange(context.Background(), m.ID, newEmail, pw)
}

// mustRequest는 성공을 확인하고 그 요청이 등록한 메일 작업을 돌려준다.
func (e *ecItEnv) mustRequest(t *testing.T, m domain.Member, newEmail string) []sgJob {
	t.Helper()
	e.mail.take()
	if err := e.request(m, newEmail, auPass); err != nil {
		t.Fatalf("%s: 이메일 변경 요청 실패: %v", m.LoginID, err)
	}
	return e.mail.take()
}

// open은 워커가 링크 레코드에 값의 해시를 기록한 뒤 회원이 링크를 여는 일이다.
func (e *ecItEnv) open(t *testing.T, recordID uuid.UUID, token string) error {
	t.Helper()
	e.prepare(t, recordID, token)
	return e.change.VerifyEmailChange(context.Background(), token)
}

func (e *ecItEnv) prepare(t *testing.T, recordID uuid.UUID, token string) {
	t.Helper()
	err := e.run(func(ctx context.Context) error {
		_, err := e.repos.Links.RecordTokenHash(ctx, recordID, auth.HashSecret(token), e.clk.Now())
		return err
	})
	if err != nil {
		t.Fatalf("RecordTokenHash: %v", err)
	}
}

func (e *ecItEnv) emailOf(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), `SELECT email FROM members WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (e *ecItEnv) liveLinks(t *testing.T, id uuid.UUID) int {
	return e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1 AND purpose = 'EMAIL_CHANGE'
		AND used_at IS NULL AND superseded_at IS NULL AND expires_at > $2`, id, e.clk.Now())
}

func ecItWantCode(t *testing.T, label string, err error, code string) {
	t.Helper()
	var coded interface{ Code() string }
	if !errors.As(err, &coded) || coded.Code() != code {
		t.Errorf("%s: 오류 = %v, 기대 %s", label, err, code)
	}
}

func TestEmailChange_Integration(t *testing.T) {
	e := newEcItEnv(t)
	t.Run("AC71_AC83_BR54_Q109_FreeAndTakenSupersedeAndOnlyFreeCreatesPending", func(t *testing.T) { ecItBranches(t, e) })
	t.Run("AC71_BR51_EmailChangesOnlyAfterTheLinkIsOpened", func(t *testing.T) { ecItOpenLink(t, e) })
	t.Run("AC71_BR08_AddressTakenMeanwhileIsLinkInvalid", func(t *testing.T) { ecItTakenMeanwhile(t, e) })
	t.Run("BR08_ConcurrentVerificationsOfTheSameAddressLeaveExactlyOne", func(t *testing.T) { ecItConcurrentVerify(t, e) })
	t.Run("Q106_Q110_FourthRequestIsLimitedInBothBranches", func(t *testing.T) { ecItLimit(t, e) })
	t.Run("Q107_Q223_RecheckFailuresCommitAndLock", func(t *testing.T) { ecItRecheck(t, e) })
	t.Run("Q186_RequestWaitsOnTheMemberRowLockFirst", func(t *testing.T) { ecItLockOrder(t, e) })
	t.Run("Q186_ConcurrentRequestAndVerifyNeverDeadlock", func(t *testing.T) { ecItNoDeadlock(t, e) })
	t.Run("EP23_EP13_HTTPOverRealDatabase", func(t *testing.T) { ecItHTTP(t, e) })
}

// 완료 조건 1: 다른 활성 회원 주소와 미사용 주소 요청이 같은 성공이고, 앞의 경우 변경 대기가 없으며
// 이전 변경 링크는 둘 다 무효가 된다(AC-71, AC-83, BR-54, Q-109).
func ecItBranches(t *testing.T, e *ecItEnv) {
	for _, taken := range []bool{false, true} {
		name := map[bool]string{false: "free", true: "taken"}[taken]
		m := e.active(t, "br_"+name)
		target := "br-" + name + "-new@example.com"
		if taken {
			e.seed(t, "br_holder", target, domain.StatusActive, auNow.Add(-time.Hour), "")
		}

		// 이전 변경 요청 L1(미사용 주소로 한 것)을 하나 만들고 값을 기록한다.
		first := e.mustRequest(t, m, "br-"+name+"-first@example.com")
		if len(first) != 1 || first[0].kind != app.MailEmailChangeRequest || first[0].to != "br-"+name+"-first@example.com" {
			t.Fatalf("%s: 첫 요청 작업 = %+v", name, first)
		}
		e.prepare(t, first[0].recordID, "tok-l1-"+name)
		if e.liveLinks(t, m.ID) != 1 {
			t.Fatalf("%s: L1이 살아 있지 않다", name)
		}

		// 두 번째 요청: 어느 분기든 응답은 같고 L1은 무효다.
		jobs := e.mustRequest(t, m, target)
		if len(jobs) != 1 || jobs[0].to != target {
			t.Fatalf("%s: 작업 = %+v", name, jobs)
		}
		if err := e.change.VerifyEmailChange(context.Background(), "tok-l1-"+name); !errors.Is(err, domain.ErrLinkInvalid) {
			t.Errorf("%s: L1 인증 = %v, 기대 LINK_INVALID", name, err)
		}
		if got := e.emailOf(t, m.ID); got != m.Email.String() {
			t.Errorf("%s: 이메일 = %q, 기존 주소여야 한다", name, got)
		}
		if n := e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1 AND kind = 'EMAIL_CHANGE_REQUEST'`, m.ID); n != 2 {
			t.Errorf("%s: 요청 기록 = %d, 기대 2", name, n)
		}

		if taken {
			if jobs[0].kind != app.MailEmailInUseNotice || jobs[0].recordID != m.ID {
				t.Errorf("taken: 작업 = %+v, 기대 안내 메일", jobs[0])
			}
			if e.liveLinks(t, m.ID) != 0 || e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1 AND purpose = 'EMAIL_CHANGE'`, m.ID) != 1 {
				t.Error("taken: 변경 대기 링크가 생겼다")
			}
			if n := e.count(t, `SELECT count(*) FROM mail_send_records WHERE kind = 'EMAIL_IN_USE_NOTICE' AND member_id =
				(SELECT id FROM members WHERE email = $1)`, target); n != 1 {
				t.Errorf("taken: 받는 계정 안내 기록 = %d, 기대 1", n)
			}
		} else {
			if jobs[0].kind != app.MailEmailChangeRequest {
				t.Errorf("free: 작업 = %+v", jobs[0])
			}
			if e.count(t, `SELECT count(*) FROM member_links WHERE id = $1 AND member_id = $2 AND purpose = 'EMAIL_CHANGE'
				AND target_email = $3 AND token_hash IS NULL AND used_at IS NULL AND superseded_at IS NULL`, jobs[0].recordID, m.ID, target) != 1 {
				t.Error("free: 변경 링크 레코드가 대상 주소와 함께 살아 있지 않다")
			}
		}
	}
}

// 완료 조건 2: 링크를 열기 전에는 기존 주소, 연 뒤 새 주소(AC-71, BR-51).
func ecItOpenLink(t *testing.T, e *ecItEnv) {
	m := e.active(t, "open_user")
	jobs := e.mustRequest(t, m, "Open-New@Example.com")
	if got := e.emailOf(t, m.ID); got != "open_user@example.com" {
		t.Fatalf("링크 열기 전 이메일 = %q", got)
	}
	if err := e.open(t, jobs[0].recordID, "tok-open-1"); err != nil {
		t.Fatalf("링크 인증: %v", err)
	}
	if got := e.emailOf(t, m.ID); got != "Open-New@Example.com" {
		t.Errorf("링크 연 뒤 이메일 = %q", got)
	}
	if err := e.change.VerifyEmailChange(context.Background(), "tok-open-1"); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("1회용 재사용 = %v, 기대 LINK_INVALID", err)
	}
	// 바뀐 주소는 다른 회원의 가입이 이미 쓰는 주소다(BR-08): 새 주소로 다시 요청하면 안내 분기다.
	other := e.active(t, "open_other")
	if jobs := e.mustRequest(t, other, "open-new@example.com"); len(jobs) != 1 || jobs[0].kind != app.MailEmailInUseNotice {
		t.Errorf("바뀐 주소 요청 작업 = %+v", jobs)
	}
	// 만료(24시간)는 LINK_INVALID다.
	late := e.active(t, "open_late")
	lj := e.mustRequest(t, late, "open-late-new@example.com")
	e.prepare(t, lj[0].recordID, "tok-open-late")
	e.clk.Advance(domain.VerificationLinkTTL)
	defer e.clk.Set(auNow)
	if err := e.change.VerifyEmailChange(context.Background(), "tok-open-late"); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("만료 = %v, 기대 LINK_INVALID", err)
	}
	if got := e.emailOf(t, late.ID); got != "open_late@example.com" {
		t.Errorf("만료 뒤 이메일 = %q", got)
	}
}

// 완료 조건 2의 뒤쪽: 그사이 다른 회원이 그 주소로 인증을 마쳤으면 LINK_INVALID(AC-71, BR-08).
func ecItTakenMeanwhile(t *testing.T, e *ecItEnv) {
	m := e.active(t, "meanwhile1")
	jobs := e.mustRequest(t, m, "meanwhile-new@example.com")
	e.prepare(t, jobs[0].recordID, "tok-meanwhile")
	// 다른 회원이 같은 주소로 가입 인증을 마친다(요청 시점에는 미사용이었다).
	holder := e.seed(t, "meanwhile2", "Meanwhile-New@example.com", domain.StatusPendingVerification, auNow.Add(-time.Hour), "")
	if err := e.run(func(ctx context.Context) error { return e.repos.Members.Activate(ctx, holder.ID, auNow) }); err != nil {
		t.Fatal(err)
	}

	err := e.change.VerifyEmailChange(context.Background(), "tok-meanwhile")
	if !errors.Is(err, domain.ErrLinkInvalid) {
		t.Fatalf("인증 = %v, 기대 LINK_INVALID(제약 매핑)", err)
	}
	if got := e.emailOf(t, m.ID); got != "meanwhile1@example.com" {
		t.Errorf("이메일 = %q, 기존 주소로 남아야 한다", got)
	}
	// 롤백돼 링크는 쓰지 않은 채다. 그 주소가 비면(탈퇴) 같은 링크로 인증된다.
	if e.count(t, `SELECT count(*) FROM member_links WHERE id = $1 AND used_at IS NULL`, jobs[0].recordID) != 1 {
		t.Error("실패한 인증이 링크를 소모했다")
	}
	if err := e.run(func(ctx context.Context) error { return e.repos.Members.Withdraw(ctx, holder.ID, auNow) }); err != nil {
		t.Fatal(err)
	}
	if err := e.change.VerifyEmailChange(context.Background(), "tok-meanwhile"); err != nil {
		t.Errorf("주소가 비운 뒤 인증 = %v", err)
	}
}

// 같은 새 주소로 동시에 인증하는 두 회원은 uq_members_active_email_key로 하나만 성공한다(BR-08, 데이터 모델 9.2절).
func ecItConcurrentVerify(t *testing.T, e *ecItEnv) {
	const n = 4
	target := "race-new@example.com"
	members := make([]domain.Member, n)
	tokens := make([]string, n)
	for i := range n {
		members[i] = e.active(t, "race_user"+string(rune('a'+i)))
		jobs := e.mustRequest(t, members[i], target) // 요청 시점에는 미사용이라 모두 변경 링크가 생긴다
		if len(jobs) != 1 || jobs[0].kind != app.MailEmailChangeRequest {
			t.Fatalf("요청 %d 작업 = %+v", i, jobs)
		}
		tokens[i] = "tok-race-" + string(rune('a'+i))
		e.prepare(t, jobs[0].recordID, tokens[i])
	}

	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = e.change.VerifyEmailChange(context.Background(), tokens[i])
		}()
	}
	close(start)
	wg.Wait()

	ok := 0
	for i, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, domain.ErrLinkInvalid):
			t.Errorf("회원 %d: 오류 = %v, 기대 성공 또는 LINK_INVALID", i, err)
		}
	}
	if ok != 1 {
		t.Errorf("성공 %d건, 기대 1건", ok)
	}
	if c := e.count(t, `SELECT count(*) FROM members WHERE status = 'ACTIVE' AND lower(email) = $1`, target); c != 1 {
		t.Errorf("그 주소를 쓰는 활성 회원 %d명, 기대 1명", c)
	}
}

// 요청 한도: 회원당 최근 60분 3회, 사용 중 주소 요청도 1회로 센다(Q-106, Q-110).
func ecItLimit(t *testing.T, e *ecItEnv) {
	e.clk.Set(auNow)
	defer e.clk.Set(auNow)
	for _, taken := range []bool{false, true} {
		name := map[bool]string{false: "lf", true: "lt"}[taken]
		m := e.active(t, "lim_"+name)
		target := "lim-" + name + "-new@example.com"
		if taken {
			e.seed(t, "lim_holder", target, domain.StatusActive, auNow.Add(-time.Hour), "")
		}
		e.mustRequest(t, m, target)
		e.clk.Advance(5 * time.Minute)
		e.mustRequest(t, m, target)
		e.clk.Advance(5 * time.Minute)
		e.mustRequest(t, m, target)

		e.mail.take()
		err := e.request(m, target, auPass)
		ecItWantCode(t, name+" 네 번째", err, "EMAIL_REQUEST_LIMITED")
		var lim app.EmailRequestLimitedError
		if !errors.As(err, &lim) || lim.RetryAfter() != 50*time.Minute {
			t.Errorf("%s: RetryAfter = %v, 기대 50분(첫 요청 + 60분 - 지금)", name, lim.RetryAfter())
		}
		if jobs := e.mail.take(); len(jobs) != 0 {
			t.Errorf("%s: 한도에 걸렸는데 작업 %+v", name, jobs)
		}
		if n := e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1 AND kind = 'EMAIL_CHANGE_REQUEST'`, m.ID); n != 3 {
			t.Errorf("%s: 기록 %d건, 기대 3건", name, n)
		}
		// 가장 오래된 기록이 창을 벗어나면 다시 보낼 수 있다.
		e.clk.Advance(50 * time.Minute)
		if err := e.request(m, target, auPass); err != nil {
			t.Errorf("%s: 창이 지난 뒤 요청 = %v", name, err)
		}
		e.clk.Set(auNow)
	}
}

// 재확인 실패는 오류여도 커밋되고, 5회 연속이면 올바른 비밀번호도 잠근다(Q-107, Q-223). 요청 한도에는 세지 않는다.
func ecItRecheck(t *testing.T, e *ecItEnv) {
	e.clk.Set(auNow)
	defer e.clk.Set(auNow)
	m := e.active(t, "recheck_u1")
	e.mail.take()
	for i := 1; i <= app.RecheckFailureLimit; i++ {
		ecItWantCode(t, "틀린 비밀번호", e.request(m, "recheck-new@example.com", "Wr0ngPassw0rd"), "CURRENT_PASSWORD_INCORRECT")
		if n := e.count(t, `SELECT coalesce(sum(failure_count), 0) FROM password_recheck_failures WHERE member_id = $1`, m.ID); n != i {
			t.Fatalf("재확인 실패 수 = %d, 기대 %d(오류여도 커밋)", n, i)
		}
	}
	err := e.request(m, "recheck-new@example.com", auPass)
	ecItWantCode(t, "잠금", err, "CURRENT_PASSWORD_LOCKED")
	var locked app.CurrentPasswordLockedError
	if !errors.As(err, &locked) || locked.RetryAfter() != app.RecheckLockDuration {
		t.Errorf("RetryAfter = %v", locked.RetryAfter())
	}
	if jobs := e.mail.take(); len(jobs) != 0 || e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1`, m.ID) != 0 {
		t.Error("재확인 실패·잠금 중에 메일 작업이나 기록이 생겼다")
	}
	// 같은 Recheck 인스턴스를 쓰는 비밀번호 변경·탈퇴와 계수를 공유한다: 로그인 세션은 유지된다(Q-223).
	e.clk.Set(auNow.Add(app.RecheckLockDuration))
	if err := e.request(m, "recheck-new@example.com", auPass); err != nil {
		t.Fatalf("잠금 해제 뒤 요청: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM password_recheck_failures WHERE member_id = $1`, m.ID); n != 0 {
		t.Errorf("올바른 비밀번호 뒤 실패 행 %d개", n)
	}
}

// 요청은 회원 행 FOR UPDATE를 가장 먼저 잡는다(데이터 모델 9.1절 잠금 순서, Q-186): 다른 트랜잭션이 그 행을 쥐고 있으면
// 재확인·한도 확인에 앞서 기다린다.
func ecItLockOrder(t *testing.T, e *ecItEnv) {
	m := e.active(t, "lockord_u1")
	released := make(chan struct{})
	holding := make(chan struct{})
	done := make(chan error, 1)

	holder := make(chan error, 1)
	go func() {
		holder <- e.run(func(ctx context.Context) error {
			if _, err := e.repos.Members.Lock(ctx, m.ID); err != nil {
				return err
			}
			close(holding)
			<-released
			return nil
		})
	}()
	<-holding
	go func() { done <- e.request(m, "lockord-new@example.com", auPass) }()

	select {
	case err := <-done:
		t.Fatalf("회원 행이 잠겨 있는데 요청이 끝났다: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	close(released)
	if err := <-holder; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("잠금 해제 뒤 요청: %v", err)
	}
}

// 같은 회원의 요청과 인증을 동시에 많이 돌려도 교착하지 않는다. 요청(회원 → 링크)과 인증(링크 조회 → 회원 → 링크 사용)이
// 같은 순서로 회원 행을 먼저 잠그기 때문이다(BE-15와 같은 교훈).
func ecItNoDeadlock(t *testing.T, e *ecItEnv) {
	e.clk.Set(auNow)
	m := e.active(t, "nodead_u1")
	jobs := e.mustRequest(t, m, "nodead-new@example.com")
	e.prepare(t, jobs[0].recordID, "tok-nodead")

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers*2)
	for i := range workers {
		wg.Add(2)
		go func() {
			defer wg.Done()
			errs <- e.request(m, "nodead-new"+string(rune('a'+i))+"@example.com", auPass)
		}()
		go func() {
			defer wg.Done()
			errs <- e.change.VerifyEmailChange(context.Background(), "tok-nodead")
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		var coded interface{ Code() string }
		switch {
		case err == nil:
		case errors.As(err, &coded) && (coded.Code() == "LINK_INVALID" || coded.Code() == "EMAIL_REQUEST_LIMITED"):
		default:
			t.Errorf("예상 밖 오류: %v", err)
		}
	}
}

// HTTP(EP-23, EP-13)를 실제 DB와 인증 미들웨어 위에서 돌린다(AC-83, AC-71).
func ecItHTTP(t *testing.T, e *ecItEnv) {
	e.clk.Set(auNow)
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: e.clk, PublicOrigin: itOrigin,
		Authenticator: auth.NewAuthenticator(e.tokens, auth.MemberActiveFunc(api.NewMemberActive(e.tx, e.repos.Members))),
	})
	if err != nil {
		t.Fatal(err)
	}
	h := memberhttp.NewEmailChangeHandler(e.change, nil)
	h.RegisterPublic(srv.Public)
	h.RegisterProtected(srv.Protected)

	m := e.active(t, "http_user1")
	e.seed(t, "http_holder", "http-taken@example.com", domain.StatusActive, auNow.Add(-time.Hour), "")
	access, _, err := e.tokens.IssueForSession(m.ID, uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}
	post := func(path string, body any, token string) (int, []byte, nethttp.Header) {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(nethttp.MethodPost, "/api/v1"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", itOrigin)
		req.Header.Set("X-TCalendar-CSRF", "1")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes(), rec.Header()
	}
	req := func(newEmail string) (int, []byte, nethttp.Header) {
		return post("/me/email-changes", map[string]string{"newEmail": newEmail, "currentPassword": auPass}, access)
	}

	e.mail.take()
	cFree, bFree, hFree := req("http-free-new@example.com")
	freeJobs := e.mail.take()
	if len(freeJobs) != 1 || freeJobs[0].kind != app.MailEmailChangeRequest {
		t.Fatalf("미사용 작업 = %+v", freeJobs)
	}
	e.prepare(t, freeJobs[0].recordID, "tok-http-1") // 워커가 L1 값을 기록한다
	cTaken, bTaken, hTaken := req("http-taken@example.com")
	if cFree != 202 || cTaken != 202 || len(bFree) != 0 || len(bTaken) != 0 ||
		hFree.Get("Cache-Control") != hTaken.Get("Cache-Control") || hFree.Get("Content-Type") != hTaken.Get("Content-Type") {
		t.Fatalf("미사용 %d %q %v / 사용 중 %d %q %v", cFree, bFree, hFree, cTaken, bTaken, hTaken)
	}
	// 사용 중 주소 요청이 앞의 변경 링크를 무효로 했다.
	if c, b, _ := post("/email-changes/verifications", map[string]string{"token": "tok-http-1"}, ""); c != 400 {
		t.Fatalf("무효가 된 링크 = %d %s", c, b)
	}
	// 새 요청 → 링크 열기(로그인 없이) → 204.
	jobs := e.mustRequest(t, m, "http-final-new@example.com")
	e.prepare(t, jobs[0].recordID, "tok-http-2")
	if c, b, hd := post("/email-changes/verifications", map[string]string{"token": "tok-http-2"}, ""); c != 204 || len(b) != 0 || len(hd.Values("Set-Cookie")) != 0 {
		t.Fatalf("인증 = %d %q %v", c, b, hd)
	}
	if got := e.emailOf(t, m.ID); got != "http-final-new@example.com" {
		t.Errorf("이메일 = %q", got)
	}
}
