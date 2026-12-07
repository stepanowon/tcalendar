//go:build integration

package app_test

// 회원 탈퇴 통합 시험(BE-20, UC-04, FR-06, EP-24, AC-10, AC-73, BR-02, BR-07, BR-08, NFR-25, NFR-27, Q-72, Q-79, Q-183,
// Q-188, Q-223, ADR-08, TEST-03, TEST-04).
// 실제 PostgreSQL 저장소, 실제 events.Dispatcher에 등록한 일정 구독자(CategorySubscribers.OnMemberWithdrawn),
// River 테이블의 대기 메일 작업, 실제 argon2id와 auth.Tokens, 실제 httpx 서버(인증 미들웨어) 위에서 app.Withdrawal을 돌린다.
// 시각은 고정 시계(UTC)이고 시간대는 이름으로만 쓴다(호스트 TZ와 무관). 시험 DB 생성이 느려 최상위 시험마다 DB 하나를
// 공유하고 하위 시험은 서로 다른 로그인 식별자를 쓴다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/member/app/

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/gin-gonic/gin"

	memberhttp "tcalendar/backend/internal/member/adapter/http"
	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/platform/events"
	"tcalendar/backend/internal/platform/httpx"
	"tcalendar/backend/internal/platform/jobs"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	scheduleapp "tcalendar/backend/internal/schedule/app"
)

const wdItOrigin = "https://tcalendar.example"

// wdItEvents는 조립 루트의 memberEventsAdapter와 같은 일을 한다(app 포트 → member/api 이벤트 발행).
type wdItEvents struct{ d *events.Dispatcher }

func (a wdItEvents) MemberActivated(ctx context.Context, id uuid.UUID, at time.Time) error {
	return a.d.Publish(ctx, memberapi.MemberActivated{MemberID: id, At: at})
}

func (a wdItEvents) MemberWithdrawn(ctx context.Context, id uuid.UUID, at time.Time) error {
	return a.d.Publish(ctx, memberapi.MemberWithdrawn{MemberID: id, At: at})
}

// wdItProbe는 MemberWithdrawn 구독자가 본 상태다.
type wdItProbe struct {
	inTx       bool
	status     string
	categories int
	schedules  int
}

type wdItEnv struct {
	*auItEnv
	svc     *app.Withdrawal
	signup  *app.Signup
	jobs    *jobs.Client
	mail    *itMail
	handler nethttp.Handler

	failBefore error // 일정 구독자보다 앞에서 실패
	failAfter  error // 일정 구독자보다 뒤에서 실패
	cancelFail error
	before     []wdItProbe
	after      []wdItProbe
}

type wdItCancelRepo struct {
	real interface {
		CancelPending(ctx context.Context, ids []uuid.UUID, now time.Time) (int64, error)
	}
	env *wdItEnv
}

func (c wdItCancelRepo) CancelPending(ctx context.Context, ids []uuid.UUID, now time.Time) (int64, error) {
	if c.env.cancelFail != nil {
		// 실제 취소는 하고 나서 실패해 롤백 범위를 가장 넓게 만든다.
		if _, err := c.real.CancelPending(ctx, ids, now); err != nil {
			return 0, err
		}
		return 0, c.env.cancelFail
	}
	return c.real.CancelPending(ctx, ids, now)
}

func newWdItEnv(t *testing.T) *wdItEnv {
	t.Helper()
	base := newAuItEnv(t)
	ctx := context.Background()
	logger := slog.New(slog.DiscardHandler)
	if err := jobs.MigrateRiver(ctx, base.pool, logger); err != nil {
		t.Fatalf("MigrateRiver: %v", err)
	}
	jc, err := jobs.NewClient(base.pool, nil, nil, logger)
	if err != nil {
		t.Fatal(err)
	}
	e := &wdItEnv{auItEnv: base, jobs: jc, mail: &itMail{}}

	probe := func(ctx context.Context, id uuid.UUID, into *[]wdItProbe) error {
		tx, ok := db.TxFromContext(ctx)
		p := wdItProbe{inTx: ok}
		if ok {
			if err := tx.QueryRow(ctx, `SELECT status FROM members WHERE id = $1`, id).Scan(&p.status); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM categories WHERE owner_id = $1`, id).Scan(&p.categories); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM schedules WHERE owner_id = $1`, id).Scan(&p.schedules); err != nil {
				return err
			}
		}
		*into = append(*into, p)
		return nil
	}
	cats := schedulepg.NewCategoryRepository(base.tx)
	scs := schedulepg.NewOwnerScheduleRepository(base.tx)
	subs := scheduleapp.NewCategorySubscribers(cats, scs, base.clk)
	d := events.NewDispatcher()
	events.Subscribe(d, "schedule.category.on_member_activated", subs.OnMemberActivated)
	// 등록 순서가 실행 순서다(wire.go registerSubscribers와 같은 자리: 공유 자리 → 일정 → 회원 정리는 유스케이스 본체).
	events.Subscribe(d, "test.before", func(ctx context.Context, ev memberapi.MemberWithdrawn) error {
		if err := probe(ctx, ev.MemberID, &e.before); err != nil {
			return err
		}
		return e.failBefore
	})
	events.Subscribe(d, "schedule.category.on_member_withdrawn", subs.OnMemberWithdrawn)
	events.Subscribe(d, "test.after", func(ctx context.Context, ev memberapi.MemberWithdrawn) error {
		if err := probe(ctx, ev.MemberID, &e.after); err != nil {
			return err
		}
		return e.failAfter
	})

	recheck := app.NewRecheck(app.RecheckDeps{Failures: base.repos.RecheckFailures, Verifier: base.hasher, Clock: base.clk})
	e.svc = app.NewWithdrawal(app.WithdrawalDeps{
		Tx: base.tx, Members: base.repos.Members, Sessions: base.repos.Sessions, Links: base.repos.Links,
		LinkIDs: base.repos.Links, MailRecords: base.repos.MailRecords, LoginFailures: base.repos.LoginFailures,
		RecheckFailures: base.repos.RecheckFailures, MailJobs: wdItCancelRepo{real: base.repos.MailJobs, env: e},
		Recheck: recheck, Events: wdItEvents{d: d}, Clock: base.clk,
	})
	e.signup = app.NewSignup(app.SignupDeps{
		Tx: base.tx, Members: base.repos.Members, Links: base.repos.Links, MailRecords: base.repos.MailRecords,
		Hasher: base.hasher, Secrets: auItSecrets{}, Mail: e.mail, Events: wdItEvents{d: d}, Clock: base.clk,
	})

	srv, err := httpx.NewServer(httpx.Options{
		Logger: logger, Clock: base.clk, PublicOrigin: wdItOrigin,
		Authenticator: auth.NewAuthenticator(base.tokens, auth.MemberActiveFunc(memberapi.NewMemberActive(base.tx, base.repos.Members))),
	})
	if err != nil {
		t.Fatal(err)
	}
	memberhttp.NewAuthHandler(base.svc, nil).Register(srv.Public)
	memberhttp.NewWithdrawHandler(e.svc).Register(srv.Protected)
	srv.Protected.GET("/probe", func(c *gin.Context) { c.Status(nethttp.StatusNoContent) })
	e.handler = srv.Handler
	return e
}

type wdItResp struct {
	Code   int
	Header nethttp.Header
	Body   []byte
}

func (e *wdItEnv) do(method, path string, body any, access, refresh string) wdItResp {
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, rd)
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Origin", wdItOrigin)
	req.Header.Set("X-TCalendar-CSRF", "1")
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	if refresh != "" {
		req.Header.Set("Cookie", auth.RefreshCookieName+"="+refresh)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return wdItResp{Code: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

func (r wdItResp) problemCode() string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(r.Body, &p)
	return p.Code
}

// wdItMember는 시험이 만든 회원의 데이터 묶음이다.
type wdItMember struct {
	m          domain.Member
	categories []uuid.UUID
	linkID     uuid.UUID
	jobRecords []uuid.UUID // 대기 메일 작업이 가리키는 레코드 ID
}

// populate는 활성 회원에게 카테고리 2개, 일정 2건, 링크, 발송 기록, 대기 메일 작업을 만든다.
func (e *wdItEnv) populate(t *testing.T, loginID string) wdItMember {
	t.Helper()
	ctx := context.Background()
	out := wdItMember{m: e.active(t, loginID)}
	now := e.clk.Now()

	catID := uuid.NewV7()
	defID := uuid.NewV7()
	for _, c := range []struct {
		id      uuid.UUID
		name    string
		deflt   bool
		titleOf string
	}{{defID, "기본", true, "기본 일정"}, {catID, "업무", false, "업무 일정"}} {
		if _, err := e.pool.Exec(ctx, `INSERT INTO categories (id, owner_id, name, is_default) VALUES ($1, $2, $3, $4)`,
			c.id, out.m.ID, c.name, c.deflt); err != nil {
			t.Fatalf("카테고리 시드: %v", err)
		}
		if _, err := e.pool.Exec(ctx, `INSERT INTO schedules (id, owner_id, category_id, title, is_all_day, start_date, end_date, is_recurring)
			VALUES ($1, $2, $3, $4, true, '2026-12-10', '2026-12-11', false)`,
			uuid.NewV7(), out.m.ID, c.id, c.titleOf); err != nil {
			t.Fatalf("일정 시드: %v", err)
		}
		out.categories = append(out.categories, c.id)
	}

	email, err := domain.NewEmail("new-" + loginID + "@example.com")
	if err != nil {
		t.Fatal(err)
	}
	link, err := domain.NewLink(domain.LinkEmailChange, email, now)
	if err != nil {
		t.Fatal(err)
	}
	err = e.run(func(ctx context.Context) error {
		rec, err := e.repos.Links.Create(ctx, app.LinkRecord{ID: uuid.NewV7(), MemberID: out.m.ID, Link: link})
		if err != nil {
			return err
		}
		out.linkID = rec.ID
		if err := e.repos.MailRecords.Record(ctx, out.m.ID, app.MailEmailChangeRequest, now); err != nil {
			return err
		}
		return e.jobs.EnqueueTx(ctx, jobs.MailArgs{MailType: "verify_email_change", RecordID: rec.ID, To: email.String()})
	})
	if err != nil {
		t.Fatalf("링크·발송 기록·메일 작업 시드: %v", err)
	}
	out.jobRecords = []uuid.UUID{out.linkID}
	return out
}

func (e *wdItEnv) jobState(t *testing.T, recordID uuid.UUID) string {
	t.Helper()
	return e.dbString(t, `SELECT state::text FROM river_job WHERE kind = 'mail' AND args->>'record_id' = $1`, recordID.String())
}

func (e *wdItEnv) dbString(t *testing.T, query string, args ...any) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), query, args...).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// owned는 회원 소유 데이터 수다.
type wdItCounts struct{ categories, schedules, sessions, tokens, links, records, loginFailures, recheckFailures int }

func (e *wdItEnv) counts(t *testing.T, m domain.Member) wdItCounts {
	t.Helper()
	return wdItCounts{
		categories:      e.count(t, `SELECT count(*) FROM categories WHERE owner_id = $1`, m.ID),
		schedules:       e.count(t, `SELECT count(*) FROM schedules WHERE owner_id = $1`, m.ID),
		sessions:        e.count(t, `SELECT count(*) FROM auth_sessions WHERE member_id = $1`, m.ID),
		tokens:          e.count(t, `SELECT count(*) FROM refresh_tokens t JOIN auth_sessions s ON s.id = t.session_id WHERE s.member_id = $1`, m.ID),
		links:           e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1`, m.ID),
		records:         e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1`, m.ID),
		loginFailures:   e.count(t, `SELECT count(*) FROM login_failures WHERE login_id = $1`, m.LoginID.String()),
		recheckFailures: e.count(t, `SELECT count(*) FROM password_recheck_failures WHERE member_id = $1`, m.ID),
	}
}

func (e *wdItEnv) withdraw(m domain.Member, password string) error {
	return e.svc.WithdrawMember(context.Background(), m.ID, password)
}

func TestWithdrawIT_AC10_BR07_NFR27_Q183_KeepsOnlyTheIdentifierAndDeletesTheRest(t *testing.T) {
	e := newWdItEnv(t)
	ctx := context.Background()
	mine := e.populate(t, "wd_mine")
	other := e.populate(t, "wd_other")

	// 세션 2개, 로그인 실패 1건, 재확인 실패 1건.
	e.loginOK2(t, "wd_mine")
	e.loginOK2(t, "wd_mine")
	if _, err := e.login("wd_mine", auOther); err == nil {
		t.Fatal("틀린 비밀번호 로그인이 성공했다")
	}
	if err := e.withdraw(mine.m, auOther); !errors.Is(err, app.ErrCurrentPasswordIncorrect) {
		t.Fatalf("틀린 비밀번호 탈퇴 = %v", err)
	}
	before := e.counts(t, mine.m)
	if (before != wdItCounts{categories: 2, schedules: 2, sessions: 2, tokens: 2, links: 1, records: 1, loginFailures: 1, recheckFailures: 1}) {
		t.Fatalf("탈퇴 전 데이터 = %+v", before)
	}
	otherBefore := e.counts(t, other.m)
	if e.jobState(t, mine.linkID) != "available" {
		t.Fatalf("탈퇴 전 메일 작업 상태 = %s", e.jobState(t, mine.linkID))
	}

	if err := e.withdraw(mine.m, auPass); err != nil {
		t.Fatalf("탈퇴: %v", err)
	}

	// 회원 행: ID·로그인 식별자·상태·탈퇴 시각만 남는다(Q-183).
	var (
		status                                         string
		emailNull, keyNull, nameNull, hashNull, tzNull bool
		registeredNull, activatedNull                  bool
		loginID                                        string
		withdrawnAt                                    time.Time
	)
	if err := e.pool.QueryRow(ctx, `SELECT status, login_id, email IS NULL, email_key IS NULL, display_name IS NULL,
		password_hash IS NULL, time_zone IS NULL, registered_at IS NULL, activated_at IS NULL, withdrawn_at
		FROM members WHERE id = $1`, mine.m.ID).Scan(&status, &loginID, &emailNull, &keyNull, &nameNull, &hashNull, &tzNull,
		&registeredNull, &activatedNull, &withdrawnAt); err != nil {
		t.Fatal(err)
	}
	if status != "WITHDRAWN" || loginID != "wd_mine" || !withdrawnAt.Equal(e.clk.Now()) {
		t.Fatalf("회원 행 status=%s login_id=%s withdrawn_at=%v", status, loginID, withdrawnAt)
	}
	for name, isNull := range map[string]bool{
		"email": emailNull, "email_key": keyNull, "display_name": nameNull, "password_hash": hashNull,
		"time_zone": tzNull, "registered_at": registeredNull, "activated_at": activatedNull,
	} {
		if !isNull {
			t.Errorf("%s가 지워지지 않았다(NFR-27)", name)
		}
	}
	if got := e.counts(t, mine.m); (got != wdItCounts{}) {
		t.Fatalf("탈퇴 뒤 남은 데이터 = %+v", got)
	}

	// 대기 메일 작업 취소(Q-79). 다른 회원의 작업과 데이터는 그대로다.
	if s := e.jobState(t, mine.linkID); s != "cancelled" {
		t.Fatalf("탈퇴 회원의 메일 작업 상태 = %s", s)
	}
	if s := e.jobState(t, other.linkID); s != "available" {
		t.Fatalf("다른 회원의 메일 작업 상태 = %s", s)
	}
	if got := e.counts(t, other.m); got != otherBefore {
		t.Fatalf("다른 회원 데이터가 바뀌었다: %+v → %+v", otherBefore, got)
	}
}

// loginOK2는 로그인해 세션 하나를 만든다.
func (e *wdItEnv) loginOK2(t *testing.T, id string) app.LoginResult {
	t.Helper()
	res, err := e.login(id, auPass)
	if err != nil {
		t.Fatalf("로그인 %s: %v", id, err)
	}
	return res
}

func TestWithdrawIT_Q188_ADR08_SubscribersRunBeforeTheMemberRowIsCleared(t *testing.T) {
	e := newWdItEnv(t)
	m := e.populate(t, "wd_order")
	if err := e.withdraw(m.m, auPass); err != nil {
		t.Fatal(err)
	}
	if len(e.before) != 1 || len(e.after) != 1 {
		t.Fatalf("구독자 호출 수 before=%d after=%d", len(e.before), len(e.after))
	}
	// 일정 구독자 앞: 같은 트랜잭션, 회원은 ACTIVE, 일정·카테고리가 그대로(공유 구독자 자리).
	if p := e.before[0]; !p.inTx || p.status != "ACTIVE" || p.categories != 2 || p.schedules != 2 {
		t.Fatalf("일정 구독자 앞 = %+v", p)
	}
	// 일정 구독자 뒤: 일정·카테고리는 지워졌고 회원은 아직 ACTIVE다(회원 정리가 맨 뒤).
	if p := e.after[0]; !p.inTx || p.status != "ACTIVE" || p.categories != 0 || p.schedules != 0 {
		t.Fatalf("일정 구독자 뒤 = %+v", p)
	}
}

func TestWithdrawIT_ADR08_AnyFailureRollsBackEverything(t *testing.T) {
	cases := []struct {
		name  string
		setup func(e *wdItEnv)
	}{
		{"일정 구독자 앞 구독자 실패", func(e *wdItEnv) { e.failBefore = errors.New("boom") }},
		{"일정 구독자 뒤 구독자 실패(일정은 이미 삭제됨)", func(e *wdItEnv) { e.failAfter = errors.New("boom") }},
		{"마지막 단계(메일 작업 취소) 실패(회원 행은 이미 WITHDRAWN)", func(e *wdItEnv) { e.cancelFail = errors.New("boom") }},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newWdItEnv(t)
			id := "wd_rb" + string(rune('a'+i))
			m := e.populate(t, id)
			e.loginOK2(t, id)
			before := e.counts(t, m.m)
			tc.setup(e)

			if err := e.withdraw(m.m, auPass); err == nil || !strings.Contains(err.Error(), "boom") {
				t.Fatalf("err = %v", err)
			}
			if got := e.counts(t, m.m); got != before {
				t.Fatalf("롤백 뒤 데이터 %+v, want %+v", got, before)
			}
			if s := e.dbString(t, `SELECT status FROM members WHERE id = $1`, m.m.ID); s != "ACTIVE" {
				t.Fatalf("회원 상태 = %s", s)
			}
			if e.dbString(t, `SELECT email FROM members WHERE id = $1`, m.m.ID) != id+"@example.com" {
				t.Fatal("이메일이 지워진 채 롤백됐다")
			}
			if s := e.jobState(t, m.linkID); s != "available" {
				t.Fatalf("메일 작업 상태 = %s", s)
			}
			// 구독자 실패를 풀면 같은 회원이 탈퇴한다(상태가 깨끗하다).
			e.failBefore, e.failAfter, e.cancelFail = nil, nil, nil
			if err := e.withdraw(m.m, auPass); err != nil {
				t.Fatalf("재시도: %v", err)
			}
		})
	}
}

func TestWithdrawIT_Q223_RecheckFailureLeavesTheMemberAndCommitsTheCount(t *testing.T) {
	e := newWdItEnv(t)
	m := e.populate(t, "wd_recheck")
	for i := 1; i <= app.RecheckFailureLimit; i++ {
		if err := e.withdraw(m.m, auOther); !errors.Is(err, app.ErrCurrentPasswordIncorrect) {
			t.Fatalf("%d번째 = %v", i, err)
		}
		if n := e.count(t, `SELECT failure_count FROM password_recheck_failures WHERE member_id = $1`, m.m.ID); n != i {
			t.Fatalf("저장된 실패 수 = %d, want %d(오류여도 커밋)", n, i)
		}
	}
	// 잠금: 올바른 비밀번호도 429이고 탈퇴하지 않는다.
	err := e.withdraw(m.m, auPass)
	var locked app.CurrentPasswordLockedError
	if !errors.As(err, &locked) || locked.After != app.RecheckLockDuration {
		t.Fatalf("잠금 중 = %v", err)
	}
	got := e.counts(t, m.m)
	if got.categories != 2 || got.schedules != 2 || e.dbString(t, `SELECT status FROM members WHERE id = $1`, m.m.ID) != "ACTIVE" {
		t.Fatalf("실패 탈퇴가 데이터를 바꿨다: %+v", got)
	}
	if len(e.before) != 0 {
		t.Fatal("재확인 실패인데 MemberWithdrawn이 발행됐다")
	}

	// 잠금이 풀리면 탈퇴하고 재확인 실패 행은 지워진다.
	e.clk.Advance(app.RecheckLockDuration)
	if err := e.withdraw(m.m, auPass); err != nil {
		t.Fatalf("잠금 해제 뒤 탈퇴: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM password_recheck_failures WHERE member_id = $1`, m.m.ID); n != 0 {
		t.Fatalf("재확인 실패 행 %d개 남음", n)
	}
}

func TestWithdrawIT_NFR25_EP24_WithdrawnMemberTokensAreRejected(t *testing.T) {
	e := newWdItEnv(t)
	m := e.populate(t, "wd_tokens")
	first := e.loginOK2(t, "wd_tokens")
	second := e.loginOK2(t, "wd_tokens") // 다른 기기

	if r := e.do(nethttp.MethodGet, "/probe", nil, first.AccessToken, ""); r.Code != nethttp.StatusNoContent {
		t.Fatalf("탈퇴 전 요청 = %d", r.Code)
	}
	r := e.do(nethttp.MethodPost, "/me/withdrawal", map[string]string{"password": auPass}, first.AccessToken, first.RefreshToken)
	if r.Code != nethttp.StatusNoContent || len(r.Body) != 0 {
		t.Fatalf("EP-24 = %d %q", r.Code, r.Body)
	}
	cookies := r.Header.Values("Set-Cookie")
	if len(cookies) != 1 || !strings.HasPrefix(cookies[0], auth.RefreshCookieName+"=;") || !strings.Contains(cookies[0], "Max-Age=0") {
		t.Fatalf("Set-Cookie = %v", cookies)
	}

	// 같은 Access Token과 다른 기기의 Access Token 모두 401이다.
	for name, tok := range map[string]string{"탈퇴한 기기": first.AccessToken, "다른 기기": second.AccessToken} {
		if r := e.do(nethttp.MethodGet, "/probe", nil, tok, ""); r.Code != nethttp.StatusUnauthorized || r.problemCode() != "UNAUTHENTICATED" {
			t.Fatalf("%s Access Token = %d %s", name, r.Code, r.Body)
		}
	}
	// Refresh Token 갱신은 실패하고 새 토큰·쿠키가 없다.
	for name, tok := range map[string]string{"탈퇴한 기기": first.RefreshToken, "다른 기기": second.RefreshToken} {
		if _, err := e.refresh(tok); !errors.Is(err, app.ErrRefreshTokenInvalid) {
			t.Fatalf("%s Refresh = %v", name, err)
		}
	}
	// 로그인도 되지 않는다.
	if _, err := e.login("wd_tokens", auPass); err == nil {
		t.Fatal("탈퇴한 회원이 로그인했다")
	}
	if n := e.sessionCount(t, m.m.ID); n != 0 {
		t.Fatalf("세션 %d개", n)
	}
}

func TestWithdrawIT_AC73_BR02_BR08_IdentifierStaysReservedButEmailIsReusable(t *testing.T) {
	e := newWdItEnv(t)
	ctx := context.Background()
	m := e.populate(t, "wd_reuse")
	if err := e.withdraw(m.m, auPass); err != nil {
		t.Fatal(err)
	}

	register := func(loginID, email string) error {
		_, err := e.signup.RegisterMember(ctx, app.SignupInput{
			LoginID: loginID, Password: auPass, Email: email, DisplayName: "새 회원", TimeZone: "Asia/Seoul",
		})
		return err
	}
	// 탈퇴한 회원의 로그인 식별자는 새 이메일로도 가입할 수 없다(BR-02).
	if err := register("wd_reuse", "fresh@example.com"); !errors.Is(err, domain.ErrLoginIDUnavailable) {
		t.Fatalf("식별자 가입 = %v, want LOGIN_ID_UNAVAILABLE", err)
	}
	if n := e.count(t, `SELECT count(*) FROM members WHERE login_id = 'wd_reuse'`); n != 1 {
		t.Fatalf("식별자 행 = %d", n)
	}

	// 탈퇴한 회원의 이메일은 새 식별자로 가입하고 활성화할 수 있다(BR-08).
	if err := register("wd_reuse2", "wd_reuse@example.com"); err != nil {
		t.Fatalf("같은 이메일 가입 = %v", err)
	}
	queued := e.mail.take()
	if len(queued) != 1 || queued[0].kind != app.MailSignupVerification {
		t.Fatalf("가입 인증 메일 작업 = %+v", queued)
	}
	err := e.run(func(ctx context.Context) error {
		id, err := domain.NewLoginID("wd_reuse2")
		if err != nil {
			return err
		}
		pending, err := e.repos.Members.ByLoginID(ctx, id)
		if err != nil {
			return err
		}
		return e.repos.Members.Activate(ctx, pending.ID, e.clk.Now())
	})
	if err != nil {
		t.Fatalf("같은 이메일 회원 활성화 = %v", err)
	}
}
