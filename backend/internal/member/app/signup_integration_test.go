//go:build integration

package app_test

// 회원 가입과 가입 인증 통합 시험(BE-11, ADR-09, ADR-08, TEST-03, TEST-04).
// 실제 PostgreSQL 저장소와 db.TxManager(회원·일정 제약 매핑 등록) 위에서 app.Signup을 돌리고,
// 메일 작업 큐는 기록기로 바꾼다. 이벤트는 실제 events.Dispatcher와 일정 컨텍스트의 CategorySubscribers다.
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
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	memberhttp "tcalendar/backend/internal/member/adapter/http"
	memberpg "tcalendar/backend/internal/member/adapter/postgres"
	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/platform/events"
	"tcalendar/backend/internal/platform/httpx"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	scheduleapp "tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/testkit"
)

const itOrigin = "https://tcalendar.example"

var itT0 = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

// itMail은 메일 작업 큐 기록기다. 실제 큐처럼 트랜잭션에 묶이지는 않는다.
type itMail struct {
	mu   sync.Mutex
	jobs []sgJob
}

func (m *itMail) EnqueueMail(_ context.Context, kind app.MailKind, recordID uuid.UUID, to string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.jobs = append(m.jobs, sgJob{kind, recordID, to})
	return nil
}

func (m *itMail) take() []sgJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.jobs
	m.jobs = nil
	return out
}

// itEvents는 app.Events를 api 이벤트 발행으로 바꾸는 조립 루트 어댑터와 같은 일을 한다.
type itEvents struct{ d *events.Dispatcher }

func (e itEvents) MemberActivated(ctx context.Context, id uuid.UUID, at time.Time) error {
	return e.d.Publish(ctx, memberapi.MemberActivated{MemberID: id, At: at})
}

type itEnv struct {
	pool  *pgxpool.Pool
	tx    *db.TxManager
	repos *memberpg.Repositories
	mail  *itMail
	// categories는 기본 카테고리 구독자용 일정 저장소다.
	cats *schedulepg.CategoryRepository
	scs  *schedulepg.OwnerScheduleRepository
}

func newItEnv(t *testing.T) *itEnv {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 실패: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	mapper := db.NewErrorMapper()
	for _, table := range []map[string]error{memberpg.ConstraintErrors(), schedulepg.ConstraintErrors()} {
		for name, e := range table {
			if err := mapper.Register(name, e); err != nil {
				t.Fatalf("제약 %s 등록 실패: %v", name, err)
			}
		}
	}
	tx := db.NewTxManager(pool, mapper)
	return &itEnv{
		pool: pool, tx: tx, repos: memberpg.NewRepositories(tx), mail: &itMail{},
		cats: schedulepg.NewCategoryRepository(tx), scs: schedulepg.NewOwnerScheduleRepository(tx),
	}
}

// dispatcher는 기본 카테고리 구독자를 등록한 디스패처다. extra는 그 뒤에 등록할 구독자(오류 주입용)다.
func (e *itEnv) dispatcher(clk clock.Clock, extra ...func(ctx context.Context, ev memberapi.MemberActivated) error) *events.Dispatcher {
	subs := scheduleapp.NewCategorySubscribers(e.cats, e.scs, clk)
	d := events.NewDispatcher()
	events.Subscribe(d, "schedule.category.on_member_activated", subs.OnMemberActivated)
	for i, fn := range extra {
		events.Subscribe(d, "test.extra."+string(rune('a'+i)), fn)
	}
	return d
}

func (e *itEnv) svc(clk clock.Clock, d *events.Dispatcher) *app.Signup {
	return app.NewSignup(app.SignupDeps{
		Tx: e.tx, Members: e.repos.Members, Links: e.repos.Links, MailRecords: e.repos.MailRecords,
		Hasher: &sgPwHasher{}, Secrets: sgSecretHasher{}, Mail: e.mail, Events: itEvents{d: d}, Clock: clk,
	})
}

func (e *itEnv) run(t *testing.T, fn func(ctx context.Context) error) error {
	t.Helper()
	return e.tx.InTx(context.Background(), fn)
}

// seed는 회원을 직접 저장소로 만든다. registered 시각에 가입하고, 활성·탈퇴는 at에 처리한다.
func (e *itEnv) seed(t *testing.T, loginID, email string, status domain.MemberStatus, registered, at time.Time) domain.Member {
	t.Helper()
	su, err := domain.ValidateSignUp(loginID, email, "표시", sgPass, "Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	var out domain.Member
	err = e.run(t, func(ctx context.Context) error {
		m, err := e.repos.Members.Create(ctx, domain.NewPendingMember(uuid.NewV7(), su, "$argon2id$fake", registered))
		if err != nil {
			return err
		}
		switch status {
		case domain.StatusActive, domain.StatusWithdrawn:
			if err := e.repos.Members.Activate(ctx, m.ID, registered); err != nil {
				return err
			}
			if status == domain.StatusWithdrawn {
				if err := e.repos.Members.Withdraw(ctx, m.ID, at); err != nil {
					return err
				}
			}
		}
		out = m
		return nil
	})
	if err != nil {
		t.Fatalf("seed(%s, %s): %v", loginID, status, err)
	}
	return out
}

func (e *itEnv) member(t *testing.T, loginID string) (domain.Member, bool) {
	t.Helper()
	id, err := domain.NewLoginID(loginID)
	if err != nil {
		t.Fatal(err)
	}
	var m domain.Member
	err = e.run(t, func(ctx context.Context) error {
		var err error
		m, err = e.repos.Members.ByLoginID(ctx, id)
		return err
	})
	if errors.Is(err, app.ErrNotFound) {
		return domain.Member{}, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return m, true
}

func (e *itEnv) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// prepareLink는 가입 메일 작업의 링크 레코드에 값의 해시를 기록한다(워커가 하는 일, BE-12).
func (e *itEnv) prepareLink(t *testing.T, recordID uuid.UUID, token string, now time.Time) {
	t.Helper()
	err := e.run(t, func(ctx context.Context) error {
		_, err := e.repos.Links.RecordTokenHash(ctx, recordID, auth.HashSecret(token), now)
		return err
	})
	if err != nil {
		t.Fatalf("RecordTokenHash: %v", err)
	}
}

// ---------------------------------------------------------------------
// HTTP 도우미
// ---------------------------------------------------------------------

type itResp struct {
	Code   int
	Header nethttp.Header
	Body   []byte
}

func (r itResp) problemCode(t *testing.T) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(r.Body, &p); err != nil {
		t.Fatalf("Problem JSON이 아니다: %s", r.Body)
	}
	return p.Code
}

func itServer(t *testing.T, svc *app.Signup, clk clock.Clock, limiter *httpx.RateLimiter) nethttp.Handler {
	t.Helper()
	srv, err := httpx.NewServer(httpx.Options{
		Logger: slog.New(slog.DiscardHandler), Clock: clk, PublicOrigin: itOrigin,
	})
	if err != nil {
		t.Fatal(err)
	}
	memberhttp.NewSignupHandler(svc, limiter).Register(srv.Public)
	return srv.Handler
}

func itPost(h nethttp.Handler, path string, body any) itResp {
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(nethttp.MethodPost, "/api/v1"+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", itOrigin)
	req.Header.Set("X-TCalendar-CSRF", "1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return itResp{Code: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

func itSignupBody(loginID, email string) map[string]string {
	return map[string]string{
		"loginId": loginID, "email": email, "password": sgPass, "displayName": "표시", "timeZone": "Asia/Seoul",
	}
}

// itComparable은 요청마다 달라지는 요청 ID 헤더를 뺀 헤더 사본이다.
func itComparable(h nethttp.Header) nethttp.Header {
	out := h.Clone()
	out.Del("X-Request-Id")
	return out
}

// ---------------------------------------------------------------------
// 시험
// ---------------------------------------------------------------------

func TestSignup_Integration(t *testing.T) {
	env := newItEnv(t)
	t.Run("AC66_AC84_BR54_Q108_Q110_ExistenceIsNotDisclosed", func(t *testing.T) { itExistence(t, env) })
	t.Run("AC02_AC69_BR50_LoginIDAvailability", func(t *testing.T) { itLoginID(t, env) })
	t.Run("BR02_ConcurrentSameLoginIDOnlyOneWins", func(t *testing.T) { itConcurrentLoginID(t, env) })
	t.Run("AC67_Q114_VerifyLink", func(t *testing.T) { itVerify(t, env) })
	t.Run("BR08_EmailTakenByAnotherActivationFailsAsLinkInvalid", func(t *testing.T) { itEmailRace(t, env) })
	t.Run("BR10_Q100_ActivationCreatesDefaultCategory", func(t *testing.T) { itActivationEvent(t, env) })
	t.Run("BR10_SubscriberFailureRollsBackActivation", func(t *testing.T) { itActivationRollback(t, env) })
}

// 완료 조건 1: 두 분기가 HTTP에서 같고, 가입은 둘 다 생기며, 메일 작업 종류만 다르다.
func itExistence(t *testing.T, e *itEnv) {
	clk := clock.NewFixed(itT0)
	svc := e.svc(clk, e.dispatcher(clk))
	h := itServer(t, svc, clk, nil)

	holder := e.seed(t, "holder_ex", "Holder@Example.com", domain.StatusActive, itT0.Add(-48*time.Hour), itT0)
	e.mail.take()

	free := itPost(h, "/signups", itSignupBody("free_ex01", "free-ex@example.com"))
	taken := itPost(h, "/signups", itSignupBody("taken_ex1", "holder@example.COM"))

	if free.Code != 202 || taken.Code != 202 {
		t.Fatalf("상태 코드 = %d, %d, 기대 202, 202 (%s / %s)", free.Code, taken.Code, free.Body, taken.Body)
	}
	keys := func(b []byte) []string {
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		var ks []string
		for k := range m {
			ks = append(ks, k)
		}
		slices.Sort(ks)
		return ks
	}
	if !slices.Equal(keys(free.Body), keys(taken.Body)) {
		t.Errorf("본문 키가 다르다: %v vs %v", keys(free.Body), keys(taken.Body))
	}
	var freeBody, takenBody map[string]string
	_ = json.Unmarshal(free.Body, &freeBody)
	_ = json.Unmarshal(taken.Body, &takenBody)
	if freeBody["loginId"] != "free_ex01" || freeBody["email"] != "free-ex@example.com" || freeBody["timeZone"] != "Asia/Seoul" {
		t.Errorf("미사용 분기 본문 = %v", freeBody)
	}
	if takenBody["loginId"] != "taken_ex1" || takenBody["email"] != "holder@example.COM" || takenBody["timeZone"] != "Asia/Seoul" {
		t.Errorf("사용 중 분기 본문(입력 그대로여야 한다) = %v", takenBody)
	}
	if !slices.Equal(
		[]string{free.Header.Get("Content-Type"), free.Header.Get("Cache-Control")},
		[]string{taken.Header.Get("Content-Type"), taken.Header.Get("Cache-Control")}) ||
		!headersEqual(itComparable(free.Header), itComparable(taken.Header)) {
		t.Errorf("헤더가 다르다: %v vs %v", free.Header, taken.Header)
	}

	// 둘 다 인증 대기 가입이 생긴다.
	for _, id := range []string{"free_ex01", "taken_ex1"} {
		m, ok := e.member(t, id)
		if !ok || m.Status != domain.StatusPendingVerification {
			t.Errorf("%s: 인증 대기 가입이 없다: %+v", id, m)
		}
	}
	// 메일 작업 종류만 다르다.
	jobs := e.mail.take()
	if len(jobs) != 2 || jobs[0].kind != app.MailSignupVerification || jobs[1].kind != app.MailEmailInUseNotice {
		t.Fatalf("작업 = %+v", jobs)
	}
	takenMember, _ := e.member(t, "taken_ex1")
	if jobs[1].recordID != takenMember.ID || jobs[1].to != "holder@example.COM" {
		t.Errorf("안내 메일 작업 = %+v", jobs[1])
	}
	// DB 쓰기: 인증 메일 분기만 링크 레코드를 만든다. 발송 기록은 인증 메일은 가입 회원, 안내 메일은 받는 계정 몫이다.
	freeMember, _ := e.member(t, "free_ex01")
	if n := e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1`, freeMember.ID); n != 1 {
		t.Errorf("미사용 분기 링크 레코드 = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM member_links WHERE member_id = $1`, takenMember.ID); n != 0 {
		t.Errorf("사용 중 분기 링크 레코드 = %d, 기대 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1 AND kind = 'SIGNUP_VERIFICATION'`, freeMember.ID); n != 1 {
		t.Errorf("인증 메일 발송 기록 = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1 AND kind = 'EMAIL_IN_USE_NOTICE'`, holder.ID); n != 1 {
		t.Errorf("안내 메일 발송 기록(받는 계정) = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1`, takenMember.ID); n != 0 {
		t.Errorf("가입 회원의 안내 메일 기록 = %d, 기대 0", n)
	}

	// Q-110: 받는 계정의 한도는 최근 60분 3회다. 초과해도 응답은 같고 가입은 만들어지지만 작업은 없다.
	for i, id := range []string{"taken_ex2", "taken_ex3", "taken_ex4"} {
		r := itPost(h, "/signups", itSignupBody(id, "holder@example.com"))
		if r.Code != 202 {
			t.Fatalf("%s: 상태 = %d (%s)", id, r.Code, r.Body)
		}
		wantJobs := 1
		if i == 2 { // 네 번째 안내 요청
			wantJobs = 0
		}
		got := e.mail.take()
		if len(got) != wantJobs {
			t.Errorf("%s: 작업 %d건, 기대 %d (%+v)", id, len(got), wantJobs, got)
		}
		if m, ok := e.member(t, id); !ok || m.Status != domain.StatusPendingVerification {
			t.Errorf("%s: 한도와 무관하게 가입은 생겨야 한다", id)
		}
		if wantJobs == 0 {
			var body map[string]string
			_ = json.Unmarshal(r.Body, &body)
			if len(body) != len(freeBody) {
				t.Errorf("한도 초과 본문 키 수 = %d", len(body))
			}
		}
	}
	if n := e.count(t, `SELECT count(*) FROM mail_send_records WHERE member_id = $1 AND kind = 'EMAIL_IN_USE_NOTICE'`, holder.ID); n != app.MailRequestLimit {
		t.Errorf("받는 계정 안내 기록 = %d, 기대 %d", n, app.MailRequestLimit)
	}
	// 60분이 지나면 다시 보낸다.
	clk.Set(itT0.Add(time.Hour))
	if r := itPost(h, "/signups", itSignupBody("taken_ex5", "holder@example.com")); r.Code != 202 {
		t.Fatalf("상태 = %d", r.Code)
	}
	if got := e.mail.take(); len(got) != 1 || got[0].kind != app.MailEmailInUseNotice {
		t.Errorf("60분 뒤 작업 = %+v", got)
	}
}

func headersEqual(a, b nethttp.Header) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !slices.Equal(v, b[k]) {
			return false
		}
	}
	return true
}

// 완료 조건 2: 식별자는 활성·인증 대기·탈퇴 회원 모두 409이고, 기한(가입 + 168시간)이 지난 인증 대기만 풀린다.
func itLoginID(t *testing.T, e *itEnv) {
	clk := clock.NewFixed(itT0)
	svc := e.svc(clk, e.dispatcher(clk))
	h := itServer(t, svc, clk, nil)
	ttl := domain.UnverifiedRegistrationTTL

	e.seed(t, "id_active", "a1@example.com", domain.StatusActive, itT0.Add(-ttl-time.Hour), itT0.Add(-ttl-time.Hour))
	e.seed(t, "id_pending", "a2@example.com", domain.StatusPendingVerification, itT0.Add(-time.Hour), itT0)
	e.seed(t, "id_withdrw", "a3@example.com", domain.StatusWithdrawn, itT0.Add(-ttl-time.Hour), itT0.Add(-time.Hour))
	e.seed(t, "id_before", "a4@example.com", domain.StatusPendingVerification, itT0.Add(-ttl+time.Second), itT0)
	expiredAtBoundary := e.seed(t, "id_exact", "a5@example.com", domain.StatusPendingVerification, itT0.Add(-ttl), itT0)
	pastBoundary := e.seed(t, "id_after", "a6@example.com", domain.StatusPendingVerification, itT0.Add(-ttl-time.Second), itT0)
	e.mail.take()

	for _, id := range []string{"id_active", "id_pending", "id_withdrw", "id_before"} {
		before, _ := e.member(t, id)
		r := itPost(h, "/signups", itSignupBody(id, "new-"+id+"@example.com"))
		if r.Code != 409 || r.problemCode(t) != "LOGIN_ID_UNAVAILABLE" {
			t.Errorf("%s: %d %s, 기대 409 LOGIN_ID_UNAVAILABLE", id, r.Code, r.Body)
		}
		if after, ok := e.member(t, id); !ok || after != before {
			t.Errorf("%s: 거절된 요청이 기존 회원을 바꿨다", id)
		}
	}
	if got := e.mail.take(); len(got) != 0 {
		t.Errorf("거절된 가입이 메일 작업을 등록했다: %+v", got)
	}

	for _, tc := range []struct {
		id  string
		old domain.Member
	}{{"id_exact", expiredAtBoundary}, {"id_after", pastBoundary}} {
		r := itPost(h, "/signups", itSignupBody(tc.id, "new-"+tc.id+"@example.com"))
		if r.Code != 202 {
			t.Errorf("%s: %d %s, 기대 202", tc.id, r.Code, r.Body)
			continue
		}
		m, ok := e.member(t, tc.id)
		if !ok || m.ID == tc.old.ID || m.Status != domain.StatusPendingVerification ||
			m.Email.String() != "new-"+tc.id+"@example.com" || !m.RegisteredAt.Equal(itT0) {
			t.Errorf("%s: 새 가입 = %+v", tc.id, m)
		}
		if n := e.count(t, `SELECT count(*) FROM members WHERE id = $1`, tc.old.ID); n != 0 {
			t.Errorf("%s: 기한 지난 가입이 남았다", tc.id)
		}
	}
}

// 동시에 같은 식별자로 가입하면 하나만 성공하고 나머지는 제약 위반이 409 도메인 오류로 바뀐다(BR-02, ADR-09).
func itConcurrentLoginID(t *testing.T, e *itEnv) {
	clk := clock.NewFixed(itT0)
	svc := e.svc(clk, e.dispatcher(clk))
	const n = 6
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = svc.RegisterMember(context.Background(), sgInput("race_id01", "race"+string(rune('a'+i))+"@example.com"))
		}()
	}
	wg.Wait()
	ok, unavailable := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, domain.ErrLoginIDUnavailable):
			unavailable++
		default:
			t.Errorf("예상 밖 오류: %v", err)
		}
	}
	if ok != 1 || unavailable != n-1 {
		t.Errorf("성공 %d, 사용 불가 %d, 기대 1, %d", ok, unavailable, n-1)
	}
	e.mail.take()
}

// 완료 조건 3: 유효 링크는 204(토큰·쿠키 없음), 만료·사용·대체·모르는·빈 값은 400 LINK_INVALID.
func itVerify(t *testing.T, e *itEnv) {
	clk := clock.NewFixed(itT0)
	svc := e.svc(clk, e.dispatcher(clk))
	h := itServer(t, svc, clk, nil)
	e.mail.take()

	// register는 가입하고 링크 레코드에 해시를 기록한 뒤 링크 ID를 돌려준다.
	register := func(loginID, token string) (domain.Member, uuid.UUID) {
		t.Helper()
		if r := itPost(h, "/signups", itSignupBody(loginID, loginID+"@example.com")); r.Code != 202 {
			t.Fatalf("가입 실패: %d %s", r.Code, r.Body)
		}
		jobs := e.mail.take()
		if len(jobs) != 1 || jobs[0].kind != app.MailSignupVerification {
			t.Fatalf("작업 = %+v", jobs)
		}
		e.prepareLink(t, jobs[0].recordID, token, clk.Now())
		m, _ := e.member(t, loginID)
		return m, jobs[0].recordID
	}
	wantInvalid := func(label string, r itResp) {
		t.Helper()
		if r.Code != 400 || r.problemCode(t) != "LINK_INVALID" {
			t.Errorf("%s: %d %s, 기대 400 LINK_INVALID", label, r.Code, r.Body)
		}
		if r.Header.Get("Set-Cookie") != "" {
			t.Errorf("%s: 쿠키가 있다", label)
		}
	}

	t.Run("유효 링크", func(t *testing.T) {
		m, linkID := register("verify_ok1", "tok-valid-0001")
		r := itPost(h, "/signups/verifications", map[string]string{"token": "tok-valid-0001"})
		if r.Code != 204 || len(r.Body) != 0 || r.Header.Get("Set-Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatalf("응답 = %d %q %v", r.Code, r.Body, r.Header)
		}
		got, _ := e.member(t, "verify_ok1")
		if got.ID != m.ID || got.Status != domain.StatusActive || !got.ActivatedAt.Equal(itT0) {
			t.Errorf("회원 = %+v", got)
		}
		if n := e.count(t, `SELECT count(*) FROM member_links WHERE id = $1 AND used_at IS NOT NULL`, linkID); n != 1 {
			t.Error("링크가 사용 처리되지 않았다")
		}
		// 1회용이다.
		wantInvalid("사용된 링크", itPost(h, "/signups/verifications", map[string]string{"token": "tok-valid-0001"}))
	})

	t.Run("만료 경계", func(t *testing.T) {
		m, _ := register("verify_exp1", "tok-expire-001")
		clk.Set(itT0.Add(domain.VerificationLinkTTL))
		defer clk.Set(itT0)
		wantInvalid("발급 + 24시간 정각", itPost(h, "/signups/verifications", map[string]string{"token": "tok-expire-001"}))
		if got, _ := e.member(t, "verify_exp1"); got.Status != domain.StatusPendingVerification || got.ID != m.ID {
			t.Errorf("실패한 인증이 회원을 바꿨다: %+v", got)
		}
		clk.Set(itT0.Add(domain.VerificationLinkTTL - time.Second))
		if r := itPost(h, "/signups/verifications", map[string]string{"token": "tok-expire-001"}); r.Code != 204 {
			t.Errorf("만료 1초 전 = %d %s, 기대 204", r.Code, r.Body)
		}
	})

	t.Run("대체된 링크", func(t *testing.T) {
		m, _ := register("verify_sup1", "tok-old-000001")
		// 새 링크 발급(다시 보내기): 현재 링크를 대체하고 새 레코드를 만든다(Q-101).
		var newID uuid.UUID
		err := e.run(t, func(ctx context.Context) error {
			if n, err := e.repos.Links.SupersedeCurrent(ctx, m.ID, domain.LinkSignupVerification, itT0); err != nil || n != 1 {
				t.Errorf("SupersedeCurrent = %d, %v", n, err)
			}
			link, _ := domain.NewLink(domain.LinkSignupVerification, domain.Email{}, itT0)
			rec, err := e.repos.Links.Create(ctx, app.LinkRecord{ID: uuid.NewV7(), MemberID: m.ID, Link: link})
			newID = rec.ID
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		e.prepareLink(t, newID, "tok-new-000001", itT0)
		wantInvalid("대체된 링크", itPost(h, "/signups/verifications", map[string]string{"token": "tok-old-000001"}))
		if got, _ := e.member(t, "verify_sup1"); got.Status != domain.StatusPendingVerification {
			t.Error("대체된 링크로 활성화됐다")
		}
		if r := itPost(h, "/signups/verifications", map[string]string{"token": "tok-new-000001"}); r.Code != 204 {
			t.Errorf("새 링크 = %d %s", r.Code, r.Body)
		}
	})

	t.Run("모르는 값과 빈 값", func(t *testing.T) {
		register("verify_unk1", "tok-known-0001")
		wantInvalid("모르는 값", itPost(h, "/signups/verifications", map[string]string{"token": "tok-unknown-01"}))
		wantInvalid("빈 값", itPost(h, "/signups/verifications", map[string]string{"token": ""}))
		wantInvalid("필드 없음", itPost(h, "/signups/verifications", map[string]string{}))
		if got, _ := e.member(t, "verify_unk1"); got.Status != domain.StatusPendingVerification {
			t.Error("잘못된 값으로 활성화됐다")
		}
	})

	t.Run("링크가 있어도 가입 기한이 지난 회원", func(t *testing.T) {
		register("verify_old1", "tok-oldreg-001")
		// 링크는 유효하지만 가입 기한(168시간)이 지난 시각에는 활성화되지 않는다. 링크 TTL 24시간이 먼저 걸려 같은 응답이다.
		clk.Set(itT0.Add(domain.UnverifiedRegistrationTTL))
		defer clk.Set(itT0)
		wantInvalid("가입 + 168시간", itPost(h, "/signups/verifications", map[string]string{"token": "tok-oldreg-001"}))
	})
}

// BR-08: 같은 이메일의 인증 대기 가입 둘 중 먼저 인증한 쪽이 이메일을 얻고, 나중은 사유 없이 LINK_INVALID다.
func itEmailRace(t *testing.T, e *itEnv) {
	clk := clock.NewFixed(itT0)
	svc := e.svc(clk, e.dispatcher(clk))
	e.mail.take()
	register := func(loginID, token string) uuid.UUID {
		t.Helper()
		if _, err := svc.RegisterMember(context.Background(), sgInput(loginID, "shared-race@example.com")); err != nil {
			t.Fatal(err)
		}
		jobs := e.mail.take()
		if len(jobs) != 1 || jobs[0].kind != app.MailSignupVerification {
			t.Fatalf("작업 = %+v", jobs)
		}
		e.prepareLink(t, jobs[0].recordID, token, itT0)
		return jobs[0].recordID
	}
	register("race_mail1", "tok-race-000001")
	linkB := register("race_mail2", "tok-race-000002")

	if err := svc.VerifySignup(context.Background(), "tok-race-000001"); err != nil {
		t.Fatalf("먼저 인증: %v", err)
	}
	err := svc.VerifySignup(context.Background(), "tok-race-000002")
	if !errors.Is(err, domain.ErrLinkInvalid) {
		t.Fatalf("나중 인증 = %v, 기대 LINK_INVALID", err)
	}
	b, _ := e.member(t, "race_mail2")
	if b.Status != domain.StatusPendingVerification {
		t.Errorf("나중 가입 상태 = %s", b.Status)
	}
	if n := e.count(t, `SELECT count(*) FROM member_links WHERE id = $1 AND used_at IS NULL`, linkB); n != 1 {
		t.Error("실패한 인증이 링크를 사용 처리했다(롤백 안 됨)")
	}
	if n := e.count(t, `SELECT count(*) FROM categories WHERE owner_id = $1`, b.ID); n != 0 {
		t.Error("실패한 인증이 카테고리를 만들었다")
	}
}

// 완료 조건 4(BR-10, Q-100): 활성화 트랜잭션에서 MemberActivated가 발행돼 '기본' 카테고리가 같이 생긴다.
func itActivationEvent(t *testing.T, e *itEnv) {
	clk := clock.NewFixed(itT0)
	svc := e.svc(clk, e.dispatcher(clk))
	e.mail.take()
	if _, err := svc.RegisterMember(context.Background(), sgInput("event_ok01", "event-ok@example.com")); err != nil {
		t.Fatal(err)
	}
	jobs := e.mail.take()
	e.prepareLink(t, jobs[0].recordID, "tok-event-0001", itT0)
	m, _ := e.member(t, "event_ok01")
	if n := e.count(t, `SELECT count(*) FROM categories WHERE owner_id = $1`, m.ID); n != 0 {
		t.Fatalf("인증 전 카테고리 = %d", n)
	}
	if err := svc.VerifySignup(context.Background(), "tok-event-0001"); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM categories WHERE owner_id = $1 AND is_default AND name = '기본'`, m.ID); n != 1 {
		t.Errorf("기본 카테고리 = %d, 기대 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM categories WHERE owner_id = $1`, m.ID); n != 1 {
		t.Errorf("카테고리 수 = %d, 기대 1", n)
	}
}

// 구독자가 실패하면 활성화와 링크 사용이 함께 되돌아가고, 구독자를 고친 뒤 같은 링크로 다시 인증된다.
func itActivationRollback(t *testing.T, e *itEnv) {
	clk := clock.NewFixed(itT0)
	errSub := errors.New("subscriber failure")
	var inTx bool
	failing := e.dispatcher(clk, func(ctx context.Context, _ memberapi.MemberActivated) error {
		_, inTx = db.TxFromContext(ctx)
		return errSub
	})
	bad := e.svc(clk, failing)
	good := e.svc(clk, e.dispatcher(clk))
	e.mail.take()

	if _, err := bad.RegisterMember(context.Background(), sgInput("event_bad1", "event-bad@example.com")); err != nil {
		t.Fatal(err)
	}
	jobs := e.mail.take()
	e.prepareLink(t, jobs[0].recordID, "tok-event-bad1", itT0)
	m, _ := e.member(t, "event_bad1")

	err := bad.VerifySignup(context.Background(), "tok-event-bad1")
	if !errors.Is(err, errSub) || errors.Is(err, domain.ErrLinkInvalid) {
		t.Fatalf("오류 = %v, 기대 구독자 오류", err)
	}
	if !inTx {
		t.Error("구독자가 활성화 트랜잭션 밖에서 실행됐다")
	}
	if got, _ := e.member(t, "event_bad1"); got.Status != domain.StatusPendingVerification {
		t.Errorf("회원 상태 = %s, 기대 PENDING_VERIFICATION", got.Status)
	}
	if n := e.count(t, `SELECT count(*) FROM member_links WHERE id = $1 AND used_at IS NULL`, jobs[0].recordID); n != 1 {
		t.Error("링크가 사용 처리된 채 남았다")
	}
	if n := e.count(t, `SELECT count(*) FROM categories WHERE owner_id = $1`, m.ID); n != 0 {
		t.Error("기본 카테고리가 남았다(앞선 구독자 쓰기가 되돌아가지 않음)")
	}
	if err := good.VerifySignup(context.Background(), "tok-event-bad1"); err != nil {
		t.Fatalf("구독자 복구 뒤 재시도: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM categories WHERE owner_id = $1 AND is_default`, m.ID); n != 1 {
		t.Errorf("재시도 뒤 기본 카테고리 = %d", n)
	}
}
