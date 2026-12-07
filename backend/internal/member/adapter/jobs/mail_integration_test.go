//go:build integration

package jobs_test

// 메일 워커·주기 정리 통합 시험(BE-12 완료 조건 1~3, NFR-28, Q-105, OPS-03, OPS-06, BR-09, Q-101, UC-22, BR-50, Q-134).
// 실제 PostgreSQL, River 클라이언트, Mailpit(SMTP 제출과 HTTP API)을 쓴다.
// 환경 변수 TC_TEST_SMTP_ADDR(예: 127.0.0.1:1025)와 TC_TEST_MAILPIT_URL(예: http://127.0.0.1:8025)이 없으면 건너뛴다.
// 받는 주소는 시험마다 고유해 Mailpit의 다른 메일과 섞이지 않는다(받은 편지함을 비우지 않는다).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	TC_TEST_SMTP_ADDR=127.0.0.1:1025 TC_TEST_MAILPIT_URL=http://127.0.0.1:8025 \
//	go test -count=1 -tags integration ./internal/member/adapter/jobs/

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	nethttp "net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	memberjobs "tcalendar/backend/internal/member/adapter/jobs"
	memberpg "tcalendar/backend/internal/member/adapter/postgres"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/db"
	platformjobs "tcalendar/backend/internal/platform/jobs"
	"tcalendar/backend/internal/platform/mail"
	"tcalendar/backend/internal/testkit"
)

const (
	itOrigin  = "https://tcalendar.example"
	itPass    = "Passw0rd123"
	itWait    = 30 * time.Second
	itPollGap = 150 * time.Millisecond
)

// itLog는 동시 쓰기에 안전한 로그 버퍼다.
type itLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *itLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *itLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// ---------------------------------------------------------------------
// Mailpit
// ---------------------------------------------------------------------

type itMailpit struct {
	smtpHost string
	smtpPort int
	apiURL   string
}

func itMailpitEnv(t *testing.T) itMailpit {
	t.Helper()
	addr, api := os.Getenv("TC_TEST_SMTP_ADDR"), os.Getenv("TC_TEST_MAILPIT_URL")
	if addr == "" || api == "" {
		t.Skip("TC_TEST_SMTP_ADDR, TC_TEST_MAILPIT_URL가 없어 Mailpit 통합 시험을 건너뛴다")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("TC_TEST_SMTP_ADDR 형식 오류: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	return itMailpit{smtpHost: host, smtpPort: port, apiURL: strings.TrimRight(api, "/")}
}

func (m itMailpit) sender(t *testing.T) *mail.Sender {
	t.Helper()
	s, err := mail.NewSender(mail.Config{Host: m.smtpHost, Port: m.smtpPort, TLS: mail.TLSNone, From: "TCalendar <no-reply@tcalendar.example>"})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type itMessage struct {
	ID      string
	Subject string
	Text    string
	To      []struct{ Address string }
}

func (m itMailpit) get(t *testing.T, path string, out any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodGet, m.apiURL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := nethttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Mailpit GET %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != nethttp.StatusOK {
		t.Fatalf("Mailpit GET %s = %d", path, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatalf("Mailpit 응답 해석: %v", err)
	}
}

// messagesTo는 받는 주소로 검색한 메일을 본문과 함께 돌려준다(목록 API → 메시지 API).
func (m itMailpit) messagesTo(t *testing.T, to string) []itMessage {
	t.Helper()
	var list struct{ Messages []struct{ ID string } }
	m.get(t, "/api/v1/search?query="+url.QueryEscape("to:"+to), &list)
	var out []itMessage
	for _, s := range list.Messages {
		var msg itMessage
		m.get(t, "/api/v1/message/"+s.ID, &msg)
		out = append(out, msg)
	}
	return out
}

// waitMessage는 받는 주소로 메일이 want통 도착할 때까지 기다린다.
func (m itMailpit) waitMessages(t *testing.T, to string, want int) []itMessage {
	t.Helper()
	timeout := time.After(itWait)
	for {
		msgs := m.messagesTo(t, to)
		if len(msgs) >= want {
			return msgs
		}
		select {
		case <-timeout:
			t.Fatalf("Mailpit에 %s로 간 메일이 %d통 도착하지 않았다(현재 %d통)", to, want, len(msgs))
		case <-time.After(itPollGap):
		}
	}
}

func itUnique(t *testing.T, prefix string) string {
	t.Helper()
	b := make([]byte, 5)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return prefix + hex.EncodeToString(b)
}

// ---------------------------------------------------------------------
// DB·유스케이스 조립
// ---------------------------------------------------------------------

type itNoopEvents struct{}

func (itNoopEvents) MemberActivated(context.Context, uuid.UUID, time.Time) error { return nil }

type itPwHasher struct{}

func (itPwHasher) Hash(context.Context, string) (string, error) { return "$argon2id$fake", nil }

type itSecrets struct{}

func (itSecrets) New() (string, error) { return auth.NewSecret(nil) }
func (itSecrets) Hash(s string) []byte { return auth.HashSecret(s) }

func itCtx() context.Context { return context.Background() }

// itRealNow는 실제 시계의 현재 시각이다. River와 같은 시계로 시험 데이터를 만든다.
func itRealNow() time.Time { return clock.Real{}.Now() }

func itLogger(l *itLog) *slog.Logger { return slog.New(slog.NewJSONHandler(l, nil)) }

// itQueue는 가입 유스케이스의 메일 작업 등록 포트를 실제 River 클라이언트로 잇는다. 조립 루트의 mailQueueAdapter와 같다.
type itQueue struct{ client *platformjobs.Client }

func (q itQueue) EnqueueMail(ctx context.Context, kind app.MailKind, recordID uuid.UUID, to string) error {
	mailType, err := memberjobs.MailTypeFor(kind)
	if err != nil {
		return err
	}
	return q.client.EnqueueTx(ctx, platformjobs.MailArgs{MailType: mailType, RecordID: recordID, To: to})
}

type itEnv struct {
	pool    *pgxpool.Pool
	tx      *db.TxManager
	repos   *memberpg.Repositories
	log     *itLog
	logger  *slog.Logger
	jobs    *app.MailJobs
	signup  *app.Signup
	client  *platformjobs.Client
	workers *river.Workers
}

// newItEnv는 마이그레이션한 DB에 실제 워커를 등록한 River 클라이언트를 시작한다.
// sender가 nil이면 mp의 SMTP로 보내는 실제 Sender를 쓴다.
func newItEnv(t *testing.T, sender memberjobs.MessageSender, periodic []platformjobs.PeriodicJob) *itEnv {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	ctx := itCtx()
	if _, err := testkit.Migrator(t, dbURL).Up(ctx); err != nil {
		t.Fatalf("마이그레이션: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	log := &itLog{}
	logger := itLogger(log)
	if err := platformjobs.MigrateRiver(ctx, pool, logger); err != nil {
		t.Fatalf("MigrateRiver: %v", err)
	}
	mapper := db.NewErrorMapper()
	for name, e := range memberpg.ConstraintErrors() {
		if err := mapper.Register(name, e); err != nil {
			t.Fatal(err)
		}
	}
	tx := db.NewTxManager(pool, mapper)
	repos := memberpg.NewRepositories(tx)
	clk := clock.Real{}

	mailJobs := app.NewMailJobs(app.MailJobsDeps{
		Tx: tx, Links: repos.Links, Secrets: itSecrets{}, Generator: itSecrets{}, Clock: clk,
		Members: repos.Members, MailRecords: repos.MailRecords, LoginFailures: repos.LoginFailures,
		RecheckFailures: repos.RecheckFailures, Sessions: repos.Sessions,
	})
	templates, err := memberjobs.ParseTemplates()
	if err != nil {
		t.Fatal(err)
	}
	workers := river.NewWorkers()
	err = memberjobs.Register(workers, memberjobs.Deps{
		Mail: memberjobs.MailWorkerDeps{
			Links: mailJobs, Sender: sender, Templates: templates, Origin: itOrigin, Clock: clk, Logger: logger,
		},
		Purger: mailJobs,
	})
	if err != nil {
		t.Fatal(err)
	}
	client, err := platformjobs.NewClient(pool, workers, periodic, logger)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatalf("River 시작: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := client.Stop(stopCtx); err != nil {
			t.Errorf("River 종료: %v", err)
		}
	})
	e := &itEnv{pool: pool, tx: tx, repos: repos, log: log, logger: logger, jobs: mailJobs, client: client, workers: workers}
	e.signup = app.NewSignup(app.SignupDeps{
		Tx: tx, Members: repos.Members, Links: repos.Links, MailRecords: repos.MailRecords,
		Hasher: itPwHasher{}, Secrets: itSecrets{}, Mail: itQueue{client: client}, Events: itNoopEvents{}, Clock: clk,
	})
	return e
}

func (e *itEnv) run(t *testing.T, fn func(ctx context.Context) error) {
	t.Helper()
	if err := e.tx.InTx(itCtx(), fn); err != nil {
		t.Fatal(err)
	}
}

func (e *itEnv) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(itCtx(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// seed는 registered에 가입한 회원을 저장소로 직접 만든다. active면 바로 활성화한다.
func (e *itEnv) seed(t *testing.T, loginID, email string, active bool, registered time.Time) domain.Member {
	t.Helper()
	su, err := domain.ValidateSignUp(loginID, email, "표시", itPass, "Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	var out domain.Member
	e.run(t, func(ctx context.Context) error {
		m, err := e.repos.Members.Create(ctx, domain.NewPendingMember(uuid.NewV7(), su, "$argon2id$fake", registered))
		if err != nil {
			return err
		}
		if active {
			if err := e.repos.Members.Activate(ctx, m.ID, registered); err != nil {
				return err
			}
		}
		out = m
		return nil
	})
	return out
}

// link는 회원에게 값 없는 링크 레코드를 만든다.
func (e *itEnv) link(t *testing.T, memberID uuid.UUID, purpose domain.LinkPurpose, issuedAt time.Time) app.LinkRecord {
	t.Helper()
	l, err := domain.NewLink(purpose, domain.Email{}, issuedAt)
	if err != nil {
		t.Fatal(err)
	}
	var rec app.LinkRecord
	e.run(t, func(ctx context.Context) error {
		var err error
		rec, err = e.repos.Links.Create(ctx, app.LinkRecord{ID: uuid.NewV7(), MemberID: memberID, Link: l})
		return err
	})
	return rec
}

func (e *itEnv) tokenHash(t *testing.T, linkID uuid.UUID) []byte {
	t.Helper()
	var h []byte
	if err := e.pool.QueryRow(itCtx(), "SELECT token_hash FROM member_links WHERE id = $1", linkID).Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

// assertNoPlaintext는 DB의 모든 업무·River 테이블 행 어디에도 평문이 없는지 본다.
func (e *itEnv) assertNoPlaintext(t *testing.T, secrets ...string) {
	t.Helper()
	rows, err := e.pool.Query(itCtx(), "SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE'")
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	scanned := map[string]int{}
	for _, table := range tables {
		trows, err := e.pool.Query(itCtx(), "SELECT t::text FROM "+pgx.Identifier{table}.Sanitize()+" t")
		if err != nil {
			t.Fatalf("%s 읽기: %v", table, err)
		}
		texts, err := pgx.CollectRows(trows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		scanned[table] = len(texts)
		for _, text := range texts {
			for _, s := range secrets {
				if strings.Contains(text, s) {
					t.Errorf("테이블 %s의 행에 평문 %q가 있다: %s", table, s, text)
				}
			}
		}
	}
	// 시험이 실제로 핵심 테이블을 읽었는지 확인한다.
	for _, must := range []string{"member_links", "mail_send_records", "river_job"} {
		if scanned[must] == 0 {
			t.Errorf("테이블 %s에 읽을 행이 없다(시험이 아무것도 검사하지 않았다)", must)
		}
	}
}

func itWaitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	timeout := time.After(itWait)
	for !cond() {
		select {
		case <-timeout:
			t.Fatalf("시한 안에 이뤄지지 않았다: %s", what)
		case <-time.After(itPollGap):
		}
	}
}

// ---------------------------------------------------------------------
// 완료 조건 1: Mailpit 도착, 링크 형식, 평문 없음
// ---------------------------------------------------------------------

var verifyLinkRe = regexp.MustCompile(`https://tcalendar\.example/verify-email#([A-Za-z0-9_-]+)`)

func TestMailWorker_NFR28_Q105_OPS03_VerificationMailThroughRiverToMailpit(t *testing.T) {
	mp := itMailpitEnv(t)
	e := newItEnv(t, mp.sender(t), nil)

	to := itUnique(t, "be12-verify-") + "@example.test"
	loginID := itUnique(t, "u_")[:12]
	if _, err := e.signup.RegisterMember(itCtx(), app.SignupInput{
		LoginID: loginID, Password: itPass, Email: to, DisplayName: "표시", TimeZone: "Asia/Seoul",
	}); err != nil {
		t.Fatalf("RegisterMember: %v", err)
	}

	msgs := mp.waitMessages(t, to, 1)
	if len(msgs) != 1 {
		t.Fatalf("도착한 메일 = %d통, want 1", len(msgs))
	}
	msg := msgs[0]
	if msg.Subject != "[TCalendar] 이메일 인증을 완료해 주세요" {
		t.Errorf("제목 = %q", msg.Subject)
	}
	for _, p := range []string{"TCalendar 가입이 요청되었습니다.", "24시간 안에", "이메일 인증하기: https://"} {
		if !strings.Contains(msg.Text, p) {
			t.Errorf("본문에 %q가 없다:\n%s", p, msg.Text)
		}
	}
	match := verifyLinkRe.FindAllStringSubmatch(msg.Text, -1)
	if len(match) != 1 {
		t.Fatalf("본문에 https://<도메인>/verify-email#<값> 링크가 정확히 1개 있어야 한다:\n%s", msg.Text)
	}
	value := match[0][1]
	if len(value) < 22 {
		t.Errorf("링크 값 길이 = %d, want 128비트 이상(22자 이상)", len(value))
	}
	if strings.Contains(msg.Text, "?") && strings.Contains(msg.Text, "verify-email?") {
		t.Errorf("링크 값을 질의 문자열에 실으면 안 된다(Q-207):\n%s", msg.Text)
	}

	// 값의 SHA-256이 링크 레코드의 해시와 같다.
	var hash []byte
	if err := e.pool.QueryRow(itCtx(),
		"SELECT l.token_hash FROM member_links l JOIN members m ON m.id = l.member_id WHERE m.login_id = $1", loginID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if !auth.EqualHash(hash, auth.HashSecret(value)) {
		t.Fatal("DB 해시가 메일 링크 값의 SHA-256과 다르다")
	}

	// 작업 인자·링크·발송 기록 등 DB 전체와 로그에 평문 값이 없다. 받는 주소는 작업 인자에 있어도 되지만 로그에는 없다.
	e.assertNoPlaintext(t, value)
	if logs := e.log.String(); strings.Contains(logs, value) || strings.Contains(logs, to) {
		t.Errorf("로그에 링크 값 또는 받는 주소가 있다:\n%s", logs)
	}
	var args string
	if err := e.pool.QueryRow(itCtx(), "SELECT args::text FROM river_job WHERE kind = 'mail' ORDER BY id LIMIT 1").Scan(&args); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(args, `"kind": "verify_email"`) || !strings.Contains(args, `"record_id"`) {
		t.Errorf("작업 인자 = %s, want 종류와 레코드 ID", args)
	}

	// 그 값으로 가입 인증이 성공한다.
	if err := e.signup.VerifySignup(itCtx(), value); err != nil {
		t.Fatalf("VerifySignup(메일 링크 값) = %v", err)
	}
	var status string
	if err := e.pool.QueryRow(itCtx(), "SELECT status FROM members WHERE login_id = $1", loginID).Scan(&status); err != nil || status != string(domain.StatusActive) {
		t.Fatalf("회원 상태 = %q, %v, want ACTIVE", status, err)
	}
	// 1회용이다.
	if err := e.signup.VerifySignup(itCtx(), value); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("두 번째 VerifySignup = %v, want ErrLinkInvalid", err)
	}
}

func TestMailWorker_Q108_NoticeMailThroughRiverHasNoLinkValue(t *testing.T) {
	mp := itMailpitEnv(t)
	e := newItEnv(t, mp.sender(t), nil)

	holderEmail := itUnique(t, "be12-holder-") + "@example.test"
	e.seed(t, itUnique(t, "h_")[:12], holderEmail, true, itRealNow().Add(-48*time.Hour))
	if _, err := e.signup.RegisterMember(itCtx(), app.SignupInput{
		LoginID: itUnique(t, "n_")[:12], Password: itPass, Email: holderEmail, DisplayName: "표시", TimeZone: "Asia/Seoul",
	}); err != nil {
		t.Fatal(err)
	}

	msgs := mp.waitMessages(t, holderEmail, 1)
	msg := msgs[0]
	if msg.Subject != "[TCalendar] 이미 가입된 이메일입니다" {
		t.Errorf("제목 = %q", msg.Subject)
	}
	if !strings.Contains(msg.Text, "비밀번호 재설정: https://tcalendar.example/forgot-password") {
		t.Errorf("안내 메일 링크가 없다:\n%s", msg.Text)
	}
	if strings.Contains(msg.Text, "#") || e.count(t, "SELECT count(*) FROM member_links") != 0 {
		t.Errorf("안내 메일에는 링크 값도 링크 레코드도 없어야 한다:\n%s", msg.Text)
	}
	if strings.Contains(e.log.String(), holderEmail) {
		t.Errorf("로그에 받는 주소가 있다")
	}
}

// ---------------------------------------------------------------------
// 완료 조건 2: 발송 전에 대체·사용·만료·삭제된 링크는 보내지 않는다
// ---------------------------------------------------------------------

// itCountingSender는 호출 수를 세고 실제 Sender로 넘긴다. failFirst만큼은 본문을 기록하고 실패시킨다.
type itCountingSender struct {
	mu        sync.Mutex
	inner     memberjobs.MessageSender
	calls     int
	failFirst int
	bodies    []string
}

func (s *itCountingSender) Send(ctx context.Context, m mail.Message) error {
	s.mu.Lock()
	s.calls++
	s.bodies = append(s.bodies, m.TextBody)
	fail := s.calls <= s.failFirst
	s.mu.Unlock()
	if fail {
		return errors.New("smtp 451 temporary failure")
	}
	return s.inner.Send(ctx, m)
}

func (s *itCountingSender) snapshot() (int, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls, append([]string(nil), s.bodies...)
}

func itWorker(e *itEnv, sender memberjobs.MessageSender, clk app.Clock) *memberjobs.MailWorker {
	templates, err := memberjobs.ParseTemplates()
	if err != nil {
		panic(err)
	}
	return memberjobs.NewMailWorker(memberjobs.MailWorkerDeps{
		Links: e.jobs, Sender: sender, Templates: templates, Origin: itOrigin, Clock: clk, Logger: e.logger,
	})
}

func itJob(mailType string, recordID uuid.UUID, to string, attempt int) *river.Job[platformjobs.MailArgs] {
	return &river.Job[platformjobs.MailArgs]{
		JobRow: &rivertype.JobRow{ID: 77, Attempt: attempt, CreatedAt: itRealNow()},
		Args:   platformjobs.MailArgs{MailType: mailType, RecordID: recordID, To: to},
	}
}

func TestMailWorker_BR09_Q101_LinkNoLongerCurrentSendsNothing(t *testing.T) {
	mp := itMailpitEnv(t)
	e := newItEnv(t, mp.sender(t), nil)
	counter := &itCountingSender{inner: mp.sender(t)}
	worker := itWorker(e, counter, clock.Real{})
	now := itRealNow()

	member := func(prefix string) (domain.Member, string) {
		to := itUnique(t, "be12-"+prefix+"-") + "@example.test"
		return e.seed(t, itUnique(t, prefix+"_")[:12], to, false, now), to
	}

	t.Run("대체된 링크(다시 보내기)", func(t *testing.T) {
		m, to := member("sup")
		old := e.link(t, m.ID, domain.LinkSignupVerification, now)
		e.run(t, func(ctx context.Context) error {
			_, err := e.repos.Links.SupersedeCurrent(ctx, m.ID, domain.LinkSignupVerification, now)
			return err
		})
		fresh := e.link(t, m.ID, domain.LinkSignupVerification, now)

		if err := worker.Work(itCtx(), itJob(memberjobs.MailVerifyEmail, old.ID, to, 1)); err != nil {
			t.Fatalf("대체된 링크 Work = %v, want nil", err)
		}
		if n, _ := counter.snapshot(); n != 0 {
			t.Fatalf("Sender 호출 = %d, want 0", n)
		}
		if got := mp.messagesTo(t, to); len(got) != 0 {
			t.Fatalf("Mailpit에 메일 %d통이 있다, want 0", len(got))
		}
		if e.tokenHash(t, old.ID) != nil {
			t.Error("대체된 링크에 해시가 기록됐다")
		}

		// 새 링크 작업은 보낸다.
		if err := worker.Work(itCtx(), itJob(memberjobs.MailVerifyEmail, fresh.ID, to, 1)); err != nil {
			t.Fatalf("새 링크 Work = %v", err)
		}
		msgs := mp.waitMessages(t, to, 1)
		value := verifyLinkRe.FindStringSubmatch(msgs[0].Text)
		if value == nil || !auth.EqualHash(e.tokenHash(t, fresh.ID), auth.HashSecret(value[1])) {
			t.Fatalf("새 링크 메일이 새 레코드의 값을 담아야 한다:\n%s", msgs[0].Text)
		}
	})

	t.Run("이미 사용한 링크", func(t *testing.T) {
		m, to := member("use")
		rec := e.link(t, m.ID, domain.LinkSignupVerification, now)
		issued, err := e.jobs.IssueLinkValue(itCtx(), rec.ID)
		if err != nil {
			t.Fatal(err)
		}
		e.run(t, func(ctx context.Context) error {
			_, err := e.repos.Links.Use(ctx, auth.HashSecret(issued.Value), domain.LinkSignupVerification, itRealNow())
			return err
		})
		before, _ := counter.snapshot()
		if err := worker.Work(itCtx(), itJob(memberjobs.MailVerifyEmail, rec.ID, to, 2)); err != nil {
			t.Fatalf("Work = %v, want nil", err)
		}
		if after, _ := counter.snapshot(); after != before {
			t.Fatalf("Sender 호출이 %d → %d로 늘었다", before, after)
		}
		if got := mp.messagesTo(t, to); len(got) != 0 {
			t.Fatalf("Mailpit에 메일 %d통이 있다, want 0", len(got))
		}
	})

	t.Run("만료된 링크", func(t *testing.T) {
		m, to := member("exp")
		rec := e.link(t, m.ID, domain.LinkPasswordReset, now)
		late := clock.NewFixed(now.Add(30 * time.Minute)) // 재설정 링크는 정확히 30분에 만료된다
		before, _ := counter.snapshot()
		// 링크 발급 유스케이스의 시계도 늦춘 시각이어야 만료를 본다(워커의 시계는 안내 메일 기한에만 쓴다).
		lateJobs := app.NewMailJobs(app.MailJobsDeps{Tx: e.tx, Links: e.repos.Links, Secrets: itSecrets{}, Generator: itSecrets{}, Clock: late})
		templates, terr := memberjobs.ParseTemplates()
		if terr != nil {
			t.Fatal(terr)
		}
		lateWorker := memberjobs.NewMailWorker(memberjobs.MailWorkerDeps{
			Links: lateJobs, Sender: counter, Templates: templates, Origin: itOrigin, Clock: late, Logger: e.logger,
		})
		if err := lateWorker.Work(itCtx(), itJob(memberjobs.MailResetPassword, rec.ID, to, 3)); err != nil {
			t.Fatalf("Work = %v, want nil", err)
		}
		if after, _ := counter.snapshot(); after != before {
			t.Fatalf("Sender 호출이 %d → %d로 늘었다", before, after)
		}
	})

	t.Run("지워진 링크(미인증 가입 삭제)", func(t *testing.T) {
		m, to := member("del")
		rec := e.link(t, m.ID, domain.LinkSignupVerification, now)
		e.run(t, func(ctx context.Context) error {
			_, err := e.repos.Links.DeleteByMember(ctx, m.ID)
			return err
		})
		before, _ := counter.snapshot()
		if err := worker.Work(itCtx(), itJob(memberjobs.MailVerifyEmail, rec.ID, to, 1)); err != nil {
			t.Fatalf("Work = %v, want nil", err)
		}
		if after, _ := counter.snapshot(); after != before {
			t.Fatalf("Sender 호출이 %d → %d로 늘었다", before, after)
		}
	})
}

// ---------------------------------------------------------------------
// 재시도: 시도마다 새 값과 새 해시
// ---------------------------------------------------------------------

func TestMailWorker_Q131_RetryAfterSMTPFailureUsesNewValueAndOverwritesHash(t *testing.T) {
	mp := itMailpitEnv(t)
	e := newItEnv(t, mp.sender(t), nil)
	counter := &itCountingSender{inner: mp.sender(t), failFirst: 1}
	worker := itWorker(e, counter, clock.Real{})

	to := itUnique(t, "be12-retry-") + "@example.test"
	m := e.seed(t, itUnique(t, "r_")[:12], to, false, itRealNow())
	rec := e.link(t, m.ID, domain.LinkSignupVerification, itRealNow())

	err := worker.Work(itCtx(), itJob(memberjobs.MailVerifyEmail, rec.ID, to, 1))
	if err == nil {
		t.Fatal("SMTP 실패는 재시도하도록 오류를 돌려줘야 한다")
	}
	var cancel *rivertype.JobCancelError
	if errors.As(err, &cancel) {
		t.Fatalf("SMTP 실패는 취소가 아니다: %v", err)
	}
	firstHash := e.tokenHash(t, rec.ID)
	if len(firstHash) != 32 {
		t.Fatalf("1회차 뒤 해시 길이 = %d, want 32", len(firstHash))
	}

	if err := worker.Work(itCtx(), itJob(memberjobs.MailVerifyEmail, rec.ID, to, 2)); err != nil {
		t.Fatalf("2회차 Work = %v", err)
	}
	calls, bodies := counter.snapshot()
	if calls != 2 {
		t.Fatalf("Sender 호출 = %d, want 2", calls)
	}
	v1, v2 := verifyLinkRe.FindStringSubmatch(bodies[0]), verifyLinkRe.FindStringSubmatch(bodies[1])
	if v1 == nil || v2 == nil || v1[1] == v2[1] {
		t.Fatalf("시도마다 새 값이어야 한다: %v vs %v", v1, v2)
	}
	secondHash := e.tokenHash(t, rec.ID)
	if auth.EqualHash(firstHash, secondHash) || !auth.EqualHash(secondHash, auth.HashSecret(v2[1])) {
		t.Fatal("2회차 뒤 DB 해시는 두 번째 값의 해시여야 한다")
	}
	// 도착한 메일은 두 번째 값을 담고, 첫 값으로는 인증할 수 없다.
	msgs := mp.waitMessages(t, to, 1)
	if got := verifyLinkRe.FindStringSubmatch(msgs[0].Text); got == nil || got[1] != v2[1] {
		t.Fatalf("도착한 메일의 값이 두 번째 시도의 값이 아니다:\n%s", msgs[0].Text)
	}
	if err := e.signup.VerifySignup(itCtx(), v1[1]); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("첫 시도의 값으로 VerifySignup = %v, want ErrLinkInvalid", err)
	}
	if err := e.signup.VerifySignup(itCtx(), v2[1]); err != nil {
		t.Errorf("두 번째 값으로 VerifySignup = %v", err)
	}
	if logs := e.log.String(); strings.Contains(logs, v1[1]) || strings.Contains(logs, v2[1]) || strings.Contains(logs, to) {
		t.Errorf("로그에 링크 값 또는 받는 주소가 있다:\n%s", logs)
	}
	if !strings.Contains(e.log.String(), `"job_id":77`) || !strings.Contains(e.log.String(), `"attempt":1`) {
		t.Errorf("SMTP 실패 로그에 job_id, attempt가 있어야 한다:\n%s", e.log.String())
	}
}

// ---------------------------------------------------------------------
// 완료 조건 3: 주기 작업(River 시작 즉시 실행)이 만료 가입과 오래된 행을 지운다
// ---------------------------------------------------------------------

func TestPeriodicCleanup_UC22_BR50_Q134_DeletesExpiredPendingSignupsWithLinksAndRecords(t *testing.T) {
	mp := itMailpitEnv(t)
	e := newItEnv(t, mp.sender(t), nil)
	now := itRealNow()

	type fixture struct {
		login string
		m     domain.Member
		gone  bool
	}
	var fx []fixture
	add := func(login string, active bool, age time.Duration, gone bool) {
		reg := now.Add(-age)
		m := e.seed(t, login, login+"@example.test", active, reg)
		e.link(t, m.ID, domain.LinkSignupVerification, reg)
		e.run(t, func(ctx context.Context) error {
			return e.repos.MailRecords.Record(ctx, m.ID, app.MailSignupVerification, now) // 최근 기록(매일 정리 대상 아님)
		})
		fx = append(fx, fixture{login, m, gone})
	}
	add("per_old_pend", false, 169*time.Hour, true)
	add("per_edge_pend", false, 168*time.Hour-time.Hour, false) // 167시간
	add("per_new_pend", false, time.Hour, false)
	add("per_old_actv", true, 400*time.Hour, false)

	// 주기 등록 없이 시작한 클라이언트에 정리 작업을 직접 등록한다(주기 구성은 아래 RunOnStart 시험이 본다).
	e.run(t, func(ctx context.Context) error { return e.client.EnqueueTx(ctx, memberjobs.PendingCleanupArgs{}) })

	itWaitFor(t, "만료된 인증 대기 가입이 지워진다", func() bool {
		return e.count(t, "SELECT count(*) FROM members WHERE id = $1", fx[0].m.ID) == 0
	})
	for _, f := range fx {
		members := e.count(t, "SELECT count(*) FROM members WHERE id = $1", f.m.ID)
		links := e.count(t, "SELECT count(*) FROM member_links WHERE member_id = $1", f.m.ID)
		records := e.count(t, "SELECT count(*) FROM mail_send_records WHERE member_id = $1", f.m.ID)
		if f.gone {
			if members != 0 || links != 0 || records != 0 {
				t.Errorf("%s: 회원 %d, 링크 %d, 발송 기록 %d, want 모두 0", f.login, members, links, records)
			}
		} else if members != 1 || links != 1 || records != 1 {
			t.Errorf("%s: 회원 %d, 링크 %d, 발송 기록 %d, want 모두 1", f.login, members, links, records)
		}
	}
}

func TestPeriodicCleanup_ADR04_RunsBothJobsAtStartAndDailyDeletesOldRows(t *testing.T) {
	mp := itMailpitEnv(t)
	e := newItEnv(t, mp.sender(t), nil) // 주기 등록 없이 시작하고 작업을 직접 등록해 결과를 본다
	now := itRealNow()

	holder := e.seed(t, "dly_holder1", "dly-holder1@example.test", true, now.Add(-time.Hour*100))
	e.run(t, func(ctx context.Context) error {
		if err := e.repos.MailRecords.Record(ctx, holder.ID, app.MailSignupVerification, now.Add(-2*time.Hour)); err != nil { // 60분 지남
			return err
		}
		return e.repos.MailRecords.Record(ctx, holder.ID, app.MailSignupVerification, now.Add(-time.Minute)) // 최근
	})
	expired := e.link(t, holder.ID, domain.LinkPasswordReset, now.Add(-time.Hour)) // 30분 만료, 지남
	other := e.seed(t, "dly_other01", "dly-other01@example.test", false, now)
	live := e.link(t, other.ID, domain.LinkSignupVerification, now)

	e.run(t, func(ctx context.Context) error { return e.client.EnqueueTx(ctx, memberjobs.DailyCleanupArgs{}) })
	itWaitFor(t, "만료 링크가 지워진다", func() bool {
		return e.count(t, "SELECT count(*) FROM member_links WHERE id = $1", expired.ID) == 0
	})
	if n := e.count(t, "SELECT count(*) FROM member_links WHERE id = $1", live.ID); n != 1 {
		t.Errorf("유효한 링크가 지워졌다: %d", n)
	}
	if n := e.count(t, "SELECT count(*) FROM mail_send_records WHERE member_id = $1", holder.ID); n != 1 {
		t.Errorf("발송 기록 = %d, want 1(60분 지난 기록만 지운다)", n)
	}
	itWaitFor(t, "매일 정리 작업이 완료로 기록된다", func() bool {
		return e.count(t, "SELECT count(*) FROM river_job WHERE kind = 'member_daily_cleanup' AND state = 'completed'") == 1
	})
	if !strings.Contains(e.log.String(), "stale member rows purged") {
		t.Errorf("정리 결과 로그가 없다:\n%s", e.log.String())
	}
}

func TestPeriodicCleanup_UC22_PeriodicJobsRunOnStart(t *testing.T) {
	mp := itMailpitEnv(t)
	e := newItEnv(t, mp.sender(t), memberjobs.PeriodicJobs())
	// RunOnStart: 시작하면 두 작업이 바로 등록되어 실행된다. 리더 선출 직후라 시간이 걸릴 수 있다.
	for _, kind := range []string{"member_pending_cleanup", "member_daily_cleanup"} {
		itWaitFor(t, kind+" 시작 즉시 실행", func() bool {
			return e.count(t, "SELECT count(*) FROM river_job WHERE kind = $1 AND state = 'completed'", kind) >= 1
		})
	}
	if e.count(t, "SELECT count(*) FROM river_job WHERE kind IN ('member_pending_cleanup', 'member_daily_cleanup') AND state IN ('retryable', 'discarded')") != 0 {
		t.Error("주기 작업이 실패했다")
	}
}
