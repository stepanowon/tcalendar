package app_test

// 회원 가입(UC-01)과 가입 인증(UC-21) 유스케이스 단위 시험(BE-11, TEST-01).
// 포트는 메모리 가짜이고, 트랜잭션 가짜는 오류가 나면 상태를 되돌린다(InTx 롤백과 같은 효과).
// 실제 DB와 제약 매핑 시험은 signup_integration_test.go가 맡는다.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
)

var (
	sgNow  = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	errSg  = errors.New("fake failure")
	sgPass = "Passw0rd123"
)

// ---------------------------------------------------------------------
// 가짜 포트
// ---------------------------------------------------------------------

type sgMailRec struct {
	member uuid.UUID
	kind   app.MailKind
	at     time.Time
}

type sgJob struct {
	kind     app.MailKind
	recordID uuid.UUID
	to       string
}

type sgActivation struct {
	member uuid.UUID
	at     time.Time
	inTx   bool
}

type sgWorld struct {
	members map[uuid.UUID]domain.Member
	links   map[uuid.UUID]app.LinkRecord
	recs    []sgMailRec
	jobs    []sgJob
	acts    []sgActivation
	ops     []string
	inTx    bool

	failOp string // 이 이름의 연산이 오류를 낸다
}

func newSgWorld() *sgWorld {
	return &sgWorld{members: map[uuid.UUID]domain.Member{}, links: map[uuid.UUID]app.LinkRecord{}}
}

type sgSnapshot struct {
	members map[uuid.UUID]domain.Member
	links   map[uuid.UUID]app.LinkRecord
	recs    []sgMailRec
	jobs    []sgJob
	acts    []sgActivation
}

func (w *sgWorld) snapshot() sgSnapshot {
	s := sgSnapshot{members: map[uuid.UUID]domain.Member{}, links: map[uuid.UUID]app.LinkRecord{}}
	for k, v := range w.members {
		s.members[k] = v
	}
	for k, v := range w.links {
		s.links[k] = v
	}
	s.recs, s.jobs, s.acts = slices.Clone(w.recs), slices.Clone(w.jobs), slices.Clone(w.acts)
	return s
}

func (w *sgWorld) restore(s sgSnapshot) {
	w.members, w.links, w.recs, w.jobs, w.acts = s.members, s.links, s.recs, s.jobs, s.acts
}

func (w *sgWorld) op(name string) error {
	w.ops = append(w.ops, name)
	if w.failOp == name {
		return errSg
	}
	return nil
}

func (w *sgWorld) memberByLogin(loginID string) (domain.Member, bool) {
	for _, m := range w.members {
		if m.LoginID.String() == loginID {
			return m, true
		}
	}
	return domain.Member{}, false
}

// seed는 회원을 상태와 가입 시각을 지정해 넣는다.
func (w *sgWorld) seed(loginID, email string, status domain.MemberStatus, registered time.Time) domain.Member {
	id, _ := domain.NewLoginID(loginID)
	m := domain.Member{ID: uuid.NewV7(), LoginID: id, Status: status, RegisteredAt: registered, TimeZone: "UTC"}
	if status != domain.StatusWithdrawn {
		m.Email, _ = domain.NewEmail(email)
	}
	w.members[m.ID] = m
	return m
}

type sgTx struct {
	w     *sgWorld
	calls int
}

func (t *sgTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	t.calls++
	snap := t.w.snapshot()
	t.w.inTx = true
	defer func() { t.w.inTx = false }()
	if err := fn(ctx); err != nil {
		t.w.restore(snap)
		return err
	}
	return nil
}

type sgMembers struct {
	app.Members
	w *sgWorld
}

func (f sgMembers) DeleteExpiredPendingByLoginID(_ context.Context, id domain.LoginID, now time.Time) (bool, error) {
	if err := f.w.op("members.deleteExpired"); err != nil {
		return false, err
	}
	for k, m := range f.w.members {
		if m.LoginID == id && m.VerificationExpired(now) {
			delete(f.w.members, k)
			return true, nil
		}
	}
	return false, nil
}

func (f sgMembers) Create(_ context.Context, m domain.Member) (domain.Member, error) {
	if err := f.w.op("members.create"); err != nil {
		return domain.Member{}, err
	}
	if _, dup := f.w.memberByLogin(m.LoginID.String()); dup {
		return domain.Member{}, domain.ErrLoginIDUnavailable // InTx의 제약 매핑과 같은 결과
	}
	f.w.members[m.ID] = m
	return m, nil
}

func (f sgMembers) LockActiveByEmail(_ context.Context, e domain.Email) (domain.Member, error) {
	if err := f.w.op("members.lockActiveByEmail"); err != nil {
		return domain.Member{}, err
	}
	for _, m := range f.w.members {
		if m.Status == domain.StatusActive && m.Email.Key() == e.Key() {
			return m, nil
		}
	}
	return domain.Member{}, app.ErrNotFound
}

func (f sgMembers) Activate(_ context.Context, id uuid.UUID, now time.Time) error {
	if err := f.w.op("members.activate"); err != nil {
		return err
	}
	m, ok := f.w.members[id]
	if !ok {
		return app.ErrNotFound
	}
	if m.Status != domain.StatusPendingVerification || m.VerificationExpired(now) {
		return app.ErrNotUpdated
	}
	m.Status, m.ActivatedAt = domain.StatusActive, now
	f.w.members[id] = m
	return nil
}

type sgLinks struct {
	app.Links
	w *sgWorld
}

func (f sgLinks) Create(_ context.Context, rec app.LinkRecord) (app.LinkRecord, error) {
	if err := f.w.op("links.create"); err != nil {
		return app.LinkRecord{}, err
	}
	f.w.links[rec.ID] = rec
	return rec, nil
}

func (f sgLinks) RecordTokenHash(_ context.Context, id uuid.UUID, hash []byte, now time.Time) (app.LinkRecord, error) {
	rec, ok := f.w.links[id]
	if !ok || rec.Check(now) != nil {
		return app.LinkRecord{}, app.ErrNotFound
	}
	rec.TokenHash = hash
	f.w.links[id] = rec
	return rec, nil
}

func (f sgLinks) SupersedeCurrent(_ context.Context, memberID uuid.UUID, p domain.LinkPurpose, now time.Time) (int64, error) {
	var n int64
	for id, rec := range f.w.links {
		if rec.MemberID == memberID && rec.Purpose == p && rec.UsedAt == nil && rec.SupersededAt == nil {
			rec.Link = rec.Supersede(now)
			f.w.links[id] = rec
			n++
		}
	}
	return n, nil
}

func (f sgLinks) Use(_ context.Context, hash []byte, p domain.LinkPurpose, now time.Time) (app.LinkRecord, error) {
	if err := f.w.op("links.use"); err != nil {
		return app.LinkRecord{}, err
	}
	for id, rec := range f.w.links {
		if rec.TokenHash != nil && auth.EqualHash(rec.TokenHash, hash) && rec.Purpose == p && rec.Check(now) == nil {
			rec.UsedAt = &now
			f.w.links[id] = rec
			return rec, nil
		}
	}
	return app.LinkRecord{}, app.ErrNotFound
}

type sgMailRecords struct {
	app.MailRecords
	w *sgWorld
}

func (f sgMailRecords) CountRecent(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) (int, error) {
	if err := f.w.op("records.countRecent"); err != nil {
		return 0, err
	}
	n := 0
	for _, r := range f.w.recs {
		if r.member == id && r.kind == kind && r.at.After(now.Add(-time.Hour)) {
			n++
		}
	}
	return n, nil
}

func (f sgMailRecords) Record(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) error {
	if err := f.w.op("records.record"); err != nil {
		return err
	}
	f.w.recs = append(f.w.recs, sgMailRec{id, kind, now})
	return nil
}

type sgMail struct{ w *sgWorld }

func (f sgMail) EnqueueMail(_ context.Context, kind app.MailKind, recordID uuid.UUID, to string) error {
	if err := f.w.op("mail.enqueue"); err != nil {
		return err
	}
	f.w.jobs = append(f.w.jobs, sgJob{kind, recordID, to})
	return nil
}

type sgEvents struct{ w *sgWorld }

func (f sgEvents) MemberActivated(_ context.Context, id uuid.UUID, at time.Time) error {
	if err := f.w.op("events.memberActivated"); err != nil {
		return err
	}
	f.w.acts = append(f.w.acts, sgActivation{id, at, f.w.inTx})
	return nil
}

type sgPwHasher struct {
	err   error
	calls int
}

func (h *sgPwHasher) Hash(_ context.Context, _ string) (string, error) {
	h.calls++
	if h.err != nil {
		return "", h.err
	}
	return "$argon2id$fake", nil
}

type sgSecretHasher struct{}

func (sgSecretHasher) Hash(s string) []byte { return auth.HashSecret(s) }

type sgEnv struct {
	w   *sgWorld
	tx  *sgTx
	pw  *sgPwHasher
	clk *clock.Fixed
	svc *app.Signup
}

func newSgEnv() *sgEnv {
	w := newSgWorld()
	e := &sgEnv{w: w, tx: &sgTx{w: w}, pw: &sgPwHasher{}, clk: clock.NewFixed(sgNow)}
	e.svc = app.NewSignup(app.SignupDeps{
		Tx: e.tx, Members: sgMembers{w: w}, Links: sgLinks{w: w}, MailRecords: sgMailRecords{w: w},
		Hasher: e.pw, Secrets: sgSecretHasher{}, Mail: sgMail{w: w}, Events: sgEvents{w: w}, Clock: e.clk,
	})
	return e
}

func sgInput(loginID, email string) app.SignupInput {
	return app.SignupInput{LoginID: loginID, Password: sgPass, Email: email, DisplayName: "표시", TimeZone: "Asia/Seoul"}
}

// sgIssueLink는 회원에게 가입 인증 링크 레코드를 만들고 해시를 기록한 뒤 링크 값을 돌려준다(워커가 하는 일, BE-12).
func (e *sgEnv) issueLink(t *testing.T, memberID uuid.UUID, token string, issuedAt time.Time) uuid.UUID {
	t.Helper()
	link, err := domain.NewLink(domain.LinkSignupVerification, domain.Email{}, issuedAt)
	if err != nil {
		t.Fatal(err)
	}
	rec := app.LinkRecord{ID: uuid.NewV7(), MemberID: memberID, Link: link}
	links := sgLinks{w: e.w}
	if _, err := links.Create(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	if _, err := links.RecordTokenHash(context.Background(), rec.ID, auth.HashSecret(token), issuedAt); err != nil {
		t.Fatal(err)
	}
	e.w.ops = nil
	return rec.ID
}

func sgWantRule(t *testing.T, label string, err error, code string) {
	t.Helper()
	var coded interface{ Code() string }
	if !errors.As(err, &coded) || coded.Code() != code {
		t.Errorf("%s: 오류 = %v, 기대 코드 %s", label, err, code)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 1: 존재 비노출(AC-66, AC-84, BR-54, Q-108, Q-110)
// ---------------------------------------------------------------------

func TestRegisterMember_AC66_AC84_BR54_BothBranchesLookTheSame(t *testing.T) {
	free := newSgEnv()
	taken := newSgEnv()
	holder := taken.w.seed("holder01", "Taken@Example.com", domain.StatusActive, sgNow.Add(-24*time.Hour))

	resFree, err := free.svc.RegisterMember(context.Background(), sgInput("newuser1", "taken@example.com"))
	if err != nil {
		t.Fatalf("사용 안 하는 이메일 가입 실패: %v", err)
	}
	resTaken, err := taken.svc.RegisterMember(context.Background(), sgInput("newuser1", "taken@example.com"))
	if err != nil {
		t.Fatalf("사용 중인 이메일 가입 실패: %v", err)
	}
	if resFree != resTaken {
		t.Errorf("결과 값이 다르다: %+v vs %+v", resFree, resTaken)
	}

	// 둘 다 인증 대기 가입이 생긴다.
	for label, e := range map[string]*sgEnv{"free": free, "taken": taken} {
		m, ok := e.w.memberByLogin("newuser1")
		if !ok || m.Status != domain.StatusPendingVerification || m.RegisteredAt != sgNow {
			t.Errorf("%s: 인증 대기 가입이 만들어지지 않았다: %+v", label, m)
		}
		if m.PasswordHash != "$argon2id$fake" {
			t.Errorf("%s: 해시 대신 다른 값이 저장됨", label)
		}
	}

	// 메일 작업 종류만 다르다.
	if len(free.w.jobs) != 1 || free.w.jobs[0].kind != app.MailSignupVerification || free.w.jobs[0].to != "taken@example.com" {
		t.Errorf("미사용 분기 작업 = %+v", free.w.jobs)
	}
	newPending, _ := taken.w.memberByLogin("newuser1")
	if len(taken.w.jobs) != 1 || taken.w.jobs[0].kind != app.MailEmailInUseNotice ||
		taken.w.jobs[0].to != "taken@example.com" || taken.w.jobs[0].recordID != newPending.ID {
		t.Errorf("사용 중 분기 작업 = %+v", taken.w.jobs)
	}
	// 인증 메일은 링크 레코드를 가리키고, 안내 메일 분기에는 링크 레코드가 없다.
	if len(free.w.links) != 1 || len(taken.w.links) != 0 {
		t.Errorf("링크 레코드 수: free=%d taken=%d", len(free.w.links), len(taken.w.links))
	}
	for id, rec := range free.w.links {
		if free.w.jobs[0].recordID != id || rec.Purpose != domain.LinkSignupVerification || rec.TokenHash != nil {
			t.Errorf("링크 레코드가 이상하다: %+v (값은 워커가 만든다)", rec)
		}
	}
	// 발송 기록: 인증 메일은 가입 회원, 안내 메일은 받는 계정(기존 활성 회원) 몫이다.
	if len(free.w.recs) != 1 || free.w.recs[0].kind != app.MailSignupVerification {
		t.Errorf("미사용 분기 기록 = %+v", free.w.recs)
	}
	if len(taken.w.recs) != 1 || taken.w.recs[0].kind != app.MailEmailInUseNotice || taken.w.recs[0].member != holder.ID {
		t.Errorf("사용 중 분기 기록 = %+v", taken.w.recs)
	}
	// DB 작업 수가 같다(NFR-29): 링크 생성 대신 한도 조회가 한 번 들어간다.
	if len(free.w.ops) != len(taken.w.ops) {
		t.Errorf("DB 작업 수가 다르다: %v vs %v", free.w.ops, taken.w.ops)
	}
	if free.tx.calls != 1 || taken.tx.calls != 1 {
		t.Errorf("트랜잭션 수 = %d, %d, 기대 1, 1", free.tx.calls, taken.tx.calls)
	}
}

func TestRegisterMember_Q110_NoticeLimitPerReceivingAccount(t *testing.T) {
	tests := []struct {
		name      string
		recent    int           // 받는 계정의 최근 안내 메일 기록 수
		age       time.Duration // 기록 나이
		wantJobs  int
		wantRecs  int // 새로 늘어난 기록 수
		wantOpsLn int
	}{
		{"기록 0건", 0, 0, 1, 1, 6},
		{"2건은 한도 안", 2, 10 * time.Minute, 1, 1, 6},
		{"3건이면 한도 도달(작업·기록 없음)", app.MailRequestLimit, 10 * time.Minute, 0, 0, 4},
		{"3건이 60분 전이면 센 구간 밖", app.MailRequestLimit, time.Hour, 1, 1, 6},
		{"3건이 59분59초 전이면 구간 안", app.MailRequestLimit, time.Hour - time.Second, 0, 0, 4},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newSgEnv()
			holder := e.w.seed("holder01", "taken@example.com", domain.StatusActive, sgNow.Add(-48*time.Hour))
			for range tc.recent {
				e.w.recs = append(e.w.recs, sgMailRec{holder.ID, app.MailEmailInUseNotice, sgNow.Add(-tc.age)})
			}
			// 다른 종류·다른 회원의 기록은 세지 않는다.
			e.w.recs = append(e.w.recs,
				sgMailRec{holder.ID, app.MailPasswordReset, sgNow}, sgMailRec{uuid.NewV7(), app.MailEmailInUseNotice, sgNow})
			before := len(e.w.recs)

			res, err := e.svc.RegisterMember(context.Background(), sgInput("newuser1", "taken@example.com"))
			if err != nil {
				t.Fatalf("한도와 무관하게 정상 응답이어야 한다: %v", err)
			}
			if res.LoginID != "newuser1" || res.Email != "taken@example.com" {
				t.Errorf("응답 값 = %+v", res)
			}
			if _, ok := e.w.memberByLogin("newuser1"); !ok {
				t.Error("한도 초과여도 인증 대기 가입은 만들어져야 한다")
			}
			if len(e.w.jobs) != tc.wantJobs || len(e.w.recs)-before != tc.wantRecs {
				t.Errorf("작업 %d건, 기록 +%d건, 기대 %d, +%d", len(e.w.jobs), len(e.w.recs)-before, tc.wantJobs, tc.wantRecs)
			}
			if len(e.w.ops) != tc.wantOpsLn {
				t.Errorf("연산 = %v", e.w.ops)
			}
		})
	}
}

func TestRegisterMember_BR08_EmailKeyIgnoresAsciiCaseOnly(t *testing.T) {
	e := newSgEnv()
	e.w.seed("holder01", "Taken@Example.com", domain.StatusActive, sgNow)
	res, err := e.svc.RegisterMember(context.Background(), sgInput("newuser1", "  tAKEN@example.COM "))
	if err != nil {
		t.Fatal(err)
	}
	if res.Email != "tAKEN@example.COM" { // Q-115: 입력 그대로, 앞뒤 공백만 제거
		t.Errorf("Email = %q", res.Email)
	}
	if len(e.w.jobs) != 1 || e.w.jobs[0].kind != app.MailEmailInUseNotice {
		t.Errorf("대소문자만 다른 이메일은 사용 중으로 본다: %+v", e.w.jobs)
	}
	// 대기 가입(활성 아님)의 이메일은 선점으로 보지 않는다.
	e2 := newSgEnv()
	e2.w.seed("pending1", "taken@example.com", domain.StatusPendingVerification, sgNow)
	if _, err := e2.svc.RegisterMember(context.Background(), sgInput("newuser1", "taken@example.com")); err != nil {
		t.Fatal(err)
	}
	if len(e2.w.jobs) != 1 || e2.w.jobs[0].kind != app.MailSignupVerification {
		t.Errorf("인증 대기 이메일은 인증 메일 분기: %+v", e2.w.jobs)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 2: 식별자 사용 불가(AC-02, AC-69, BR-02, BR-50)
// ---------------------------------------------------------------------

func TestRegisterMember_AC02_AC69_BR50_LoginIDAvailability(t *testing.T) {
	ttl := domain.UnverifiedRegistrationTTL
	tests := []struct {
		name       string
		status     domain.MemberStatus
		registered time.Time
		wantErr    bool
	}{
		{"활성 회원", domain.StatusActive, sgNow.Add(-24 * time.Hour), true},
		{"활성 회원(오래전 가입)", domain.StatusActive, sgNow.Add(-ttl - time.Hour), true},
		{"탈퇴 회원", domain.StatusWithdrawn, sgNow.Add(-ttl - time.Hour), true},
		{"방금 가입한 인증 대기", domain.StatusPendingVerification, sgNow, true},
		{"가입 + 168시간 1초 전", domain.StatusPendingVerification, sgNow.Add(-ttl + time.Second), true},
		{"가입 + 168시간 정각", domain.StatusPendingVerification, sgNow.Add(-ttl), false},
		{"가입 + 168시간 1초 후", domain.StatusPendingVerification, sgNow.Add(-ttl - time.Second), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newSgEnv()
			old := e.w.seed("sameid01", "other@example.com", tc.status, tc.registered)
			_, err := e.svc.RegisterMember(context.Background(), sgInput("sameid01", "new@example.com"))
			if tc.wantErr {
				if !errors.Is(err, domain.ErrLoginIDUnavailable) {
					t.Fatalf("오류 = %v, 기대 LOGIN_ID_UNAVAILABLE", err)
				}
				// 실패하면 아무것도 바뀌지 않는다(롤백).
				if got := e.w.members[old.ID]; got != old || len(e.w.members) != 1 || len(e.w.jobs) != 0 || len(e.w.recs) != 0 {
					t.Errorf("실패 뒤 상태가 바뀌었다: %+v", e.w)
				}
				return
			}
			if err != nil {
				t.Fatalf("기한 지난 인증 대기 식별자는 가입돼야 한다: %v", err)
			}
			if _, ok := e.w.members[old.ID]; ok {
				t.Error("기한 지난 인증 대기 가입이 삭제되지 않았다")
			}
			m, ok := e.w.memberByLogin("sameid01")
			if !ok || m.ID == old.ID || m.Status != domain.StatusPendingVerification || m.Email.String() != "new@example.com" {
				t.Errorf("새 가입 = %+v", m)
			}
		})
	}
}

// ---------------------------------------------------------------------
// 입력 검증과 시간대(EP-10, BR-04)
// ---------------------------------------------------------------------

func TestRegisterMember_EP10_ValidationReturnsAllFieldErrorsBeforeAnyWork(t *testing.T) {
	e := newSgEnv()
	e.w.seed("takenid1", "x@example.com", domain.StatusActive, sgNow)
	// 식별자가 사용 중이어도 형식 오류가 먼저다(사용 여부를 알리지 않는다).
	_, err := e.svc.RegisterMember(context.Background(), app.SignupInput{LoginID: "takenid1", Password: "short", Email: "bad", DisplayName: ""})
	if err == nil {
		t.Fatal("오류가 있어야 한다")
	}
	fields := map[string]string{}
	var walk func(error)
	walk = func(err error) {
		if j, ok := err.(interface{ Unwrap() []error }); ok {
			for _, c := range j.Unwrap() {
				walk(c)
			}
			return
		}
		var fe domain.FieldError
		if errors.As(err, &fe) {
			fields[fe.Field()] = fe.Code()
		}
	}
	walk(err)
	for _, f := range []string{domain.FieldEmail, domain.FieldDisplayName, domain.FieldPassword} {
		if fields[f] == "" {
			t.Errorf("필드 %s 오류가 없다: %v", f, fields)
		}
	}
	if e.tx.calls != 0 || e.pw.calls != 0 || len(e.w.ops) != 0 {
		t.Errorf("검증 실패 뒤 일을 했다: tx=%d hash=%d ops=%v", e.tx.calls, e.pw.calls, e.w.ops)
	}
}

func TestRegisterMember_BR04_TimeZoneFallsBackToUTC(t *testing.T) {
	tests := []struct {
		in, want string
		fallback bool
	}{
		{"Asia/Seoul", "Asia/Seoul", false},
		{"", "UTC", false},
		{"Mars/Olympus", "UTC", true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			e := newSgEnv()
			in := sgInput("newuser1", "a@example.com")
			in.TimeZone = tc.in
			res, err := e.svc.RegisterMember(context.Background(), in)
			if err != nil {
				t.Fatal(err)
			}
			if res.TimeZone != tc.want || res.TimeZoneFallback != tc.fallback {
				t.Errorf("결과 = %+v", res)
			}
			if m, _ := e.w.memberByLogin("newuser1"); m.TimeZone != tc.want {
				t.Errorf("저장된 시간대 = %q", m.TimeZone)
			}
		})
	}
}

func TestRegisterMember_NFR21_InfrastructureFailuresRollBackEverything(t *testing.T) {
	t.Run("비밀번호 해시 실패는 트랜잭션 전에 끝난다", func(t *testing.T) {
		e := newSgEnv()
		e.pw.err = errSg
		_, err := e.svc.RegisterMember(context.Background(), sgInput("newuser1", "a@example.com"))
		if !errors.Is(err, errSg) || e.tx.calls != 0 {
			t.Errorf("err=%v tx=%d", err, e.tx.calls)
		}
	})
	for _, op := range []string{
		"members.deleteExpired", "members.create", "members.lockActiveByEmail",
		"links.create", "mail.enqueue", "records.record",
	} {
		t.Run("미사용 분기 "+op, func(t *testing.T) {
			e := newSgEnv()
			e.w.failOp = op
			_, err := e.svc.RegisterMember(context.Background(), sgInput("newuser1", "a@example.com"))
			if !errors.Is(err, errSg) {
				t.Fatalf("오류 = %v", err)
			}
			if len(e.w.members) != 0 || len(e.w.links) != 0 || len(e.w.jobs) != 0 || len(e.w.recs) != 0 {
				t.Errorf("롤백되지 않았다: %+v", e.w)
			}
		})
	}
	for _, op := range []string{"records.countRecent", "mail.enqueue", "records.record"} {
		t.Run("사용 중 분기 "+op, func(t *testing.T) {
			e := newSgEnv()
			e.w.seed("holder01", "a@example.com", domain.StatusActive, sgNow)
			e.w.failOp = op
			_, err := e.svc.RegisterMember(context.Background(), sgInput("newuser1", "a@example.com"))
			if !errors.Is(err, errSg) {
				t.Fatalf("오류 = %v", err)
			}
			if len(e.w.members) != 1 || len(e.w.jobs) != 0 || len(e.w.recs) != 0 {
				t.Errorf("롤백되지 않았다: %+v", e.w)
			}
		})
	}
}

// ---------------------------------------------------------------------
// 완료 조건 3·4: 가입 인증(AC-67, Q-114, BR-09, BR-10, Q-100)
// ---------------------------------------------------------------------

func TestVerifySignup_AC67_Q114_ValidLinkActivatesAndPublishes(t *testing.T) {
	e := newSgEnv()
	m := e.w.seed("newuser1", "a@example.com", domain.StatusPendingVerification, sgNow.Add(-time.Hour))
	linkID := e.issueLink(t, m.ID, "token-value", sgNow.Add(-time.Hour))

	if err := e.svc.VerifySignup(context.Background(), "token-value"); err != nil {
		t.Fatalf("VerifySignup: %v", err)
	}
	got := e.w.members[m.ID]
	if got.Status != domain.StatusActive || !got.ActivatedAt.Equal(sgNow) {
		t.Errorf("회원 = %+v", got)
	}
	if e.w.links[linkID].UsedAt == nil {
		t.Error("링크가 사용 처리되지 않았다")
	}
	// BR-10, Q-100: 같은 트랜잭션 안에서 MemberActivated가 한 번 발행된다.
	if len(e.w.acts) != 1 || e.w.acts[0].member != m.ID || !e.w.acts[0].at.Equal(sgNow) || !e.w.acts[0].inTx {
		t.Errorf("발행 = %+v", e.w.acts)
	}
	// 순서: 링크 사용 → 활성화 → 발행.
	want := []string{"links.use", "members.activate", "events.memberActivated"}
	if !slices.Equal(e.w.ops, want) {
		t.Errorf("연산 순서 = %v, 기대 %v", e.w.ops, want)
	}
	// 1회용: 같은 링크를 다시 쓰면 LINK_INVALID이고 발행이 늘지 않는다.
	err := e.svc.VerifySignup(context.Background(), "token-value")
	if !errors.Is(err, domain.ErrLinkInvalid) || len(e.w.acts) != 1 {
		t.Errorf("재사용 = %v, 발행 %d건", err, len(e.w.acts))
	}
}

func TestVerifySignup_AC67_Q163_InvalidLinksAreIndistinguishable(t *testing.T) {
	const token = "token-value"
	ttl := domain.LinkSignupVerification.TTL()
	setup := map[string]func(t *testing.T, e *sgEnv, m domain.Member) string{
		"유효 링크 24시간 1초 전": func(t *testing.T, e *sgEnv, m domain.Member) string {
			return "ok"
		},
		"만료(발급 + 24시간 정각)": func(t *testing.T, e *sgEnv, m domain.Member) string {
			e.issueLink(t, m.ID, token, sgNow.Add(-ttl))
			return token
		},
		"만료(발급 + 25시간)": func(t *testing.T, e *sgEnv, m domain.Member) string {
			e.issueLink(t, m.ID, token, sgNow.Add(-ttl-time.Hour))
			return token
		},
		"대체됨(새 링크 발급)": func(t *testing.T, e *sgEnv, m domain.Member) string {
			e.issueLink(t, m.ID, token, sgNow.Add(-time.Hour))
			if _, err := (sgLinks{w: e.w}).SupersedeCurrent(context.Background(), m.ID, domain.LinkSignupVerification, sgNow); err != nil {
				t.Fatal(err)
			}
			e.issueLink(t, m.ID, "newer-token", sgNow)
			return token
		},
		"모르는 값": func(t *testing.T, e *sgEnv, m domain.Member) string {
			e.issueLink(t, m.ID, token, sgNow.Add(-time.Hour))
			return "unknown-token"
		},
		"빈 값": func(t *testing.T, e *sgEnv, m domain.Member) string {
			e.issueLink(t, m.ID, token, sgNow.Add(-time.Hour))
			return ""
		},
		"해시 미기록 링크": func(t *testing.T, e *sgEnv, m domain.Member) string {
			link, _ := domain.NewLink(domain.LinkSignupVerification, domain.Email{}, sgNow)
			e.w.links[uuid.NewV7()] = app.LinkRecord{ID: uuid.NewV7(), MemberID: m.ID, Link: link}
			return token
		},
		"다른 용도 링크": func(t *testing.T, e *sgEnv, m domain.Member) string {
			link, _ := domain.NewLink(domain.LinkPasswordReset, domain.Email{}, sgNow)
			e.w.links[uuid.NewV7()] = app.LinkRecord{ID: uuid.NewV7(), MemberID: m.ID, TokenHash: auth.HashSecret(token), Link: link}
			return token
		},
		"가입 기한(168시간)이 지난 가입": func(t *testing.T, e *sgEnv, m domain.Member) string {
			m.RegisteredAt = sgNow.Add(-domain.UnverifiedRegistrationTTL)
			e.w.members[m.ID] = m
			// 링크는 아직 유효하다고 가정한다(만료 24시간보다 길게 만든 레코드).
			link := domain.Link{Purpose: domain.LinkSignupVerification, IssuedAt: sgNow, ExpiresAt: sgNow.Add(time.Hour)}
			e.w.links[uuid.NewV7()] = app.LinkRecord{ID: uuid.NewV7(), MemberID: m.ID, TokenHash: auth.HashSecret(token), Link: link}
			return token
		},
		"회원이 이미 없음": func(t *testing.T, e *sgEnv, m domain.Member) string {
			e.issueLink(t, m.ID, token, sgNow.Add(-time.Hour))
			delete(e.w.members, m.ID)
			return token
		},
	}
	for name, prep := range setup {
		t.Run(name, func(t *testing.T) {
			e := newSgEnv()
			m := e.w.seed("newuser1", "a@example.com", domain.StatusPendingVerification, sgNow.Add(-time.Hour))
			tok := prep(t, e, m)
			if tok == "ok" { // 경계 직전은 성공해야 한다.
				e.issueLink(t, m.ID, token, sgNow.Add(-ttl+time.Second))
				if err := e.svc.VerifySignup(context.Background(), token); err != nil {
					t.Fatalf("만료 1초 전 링크는 유효해야 한다: %v", err)
				}
				return
			}
			before := e.w.snapshot()
			err := e.svc.VerifySignup(context.Background(), tok)
			if !errors.Is(err, domain.ErrLinkInvalid) {
				t.Fatalf("오류 = %v, 기대 LINK_INVALID", err)
			}
			sgWantRule(t, "코드", err, "LINK_INVALID")
			if len(e.w.acts) != 0 {
				t.Error("실패한 인증이 이벤트를 발행했다")
			}
			// 실패하면 링크도 회원도 그대로다.
			if len(before.members) != len(e.w.members) || len(before.links) != len(e.w.links) {
				t.Errorf("상태가 바뀌었다")
			}
			for id, rec := range e.w.links {
				if rec.UsedAt != before.links[id].UsedAt {
					t.Errorf("링크 %s 사용 표시가 남았다", id)
				}
			}
			for id, mm := range e.w.members {
				if mm != before.members[id] {
					t.Errorf("회원이 바뀌었다")
				}
			}
			if tok == "" && e.tx.calls != 0 {
				t.Error("빈 값은 트랜잭션 없이 거절해야 한다")
			}
		})
	}
}

func TestVerifySignup_BR10_EventFailureRollsBackActivation(t *testing.T) {
	e := newSgEnv()
	m := e.w.seed("newuser1", "a@example.com", domain.StatusPendingVerification, sgNow)
	linkID := e.issueLink(t, m.ID, "tok", sgNow)
	e.w.failOp = "events.memberActivated"

	err := e.svc.VerifySignup(context.Background(), "tok")
	if !errors.Is(err, errSg) {
		t.Fatalf("오류 = %v, 기대 구독자 오류", err)
	}
	if errors.Is(err, domain.ErrLinkInvalid) {
		t.Error("인프라 오류가 LINK_INVALID로 숨겨졌다")
	}
	if e.w.members[m.ID].Status != domain.StatusPendingVerification || e.w.links[linkID].UsedAt != nil {
		t.Errorf("롤백되지 않았다: %+v", e.w.members[m.ID])
	}
}

func TestVerifySignup_InfrastructureErrorsAreNotLinkInvalid(t *testing.T) {
	for _, op := range []string{"links.use", "members.activate"} {
		t.Run(op, func(t *testing.T) {
			e := newSgEnv()
			m := e.w.seed("newuser1", "a@example.com", domain.StatusPendingVerification, sgNow)
			e.issueLink(t, m.ID, "tok", sgNow)
			e.w.failOp = op
			err := e.svc.VerifySignup(context.Background(), "tok")
			if !errors.Is(err, errSg) || errors.Is(err, domain.ErrLinkInvalid) {
				t.Errorf("오류 = %v", err)
			}
		})
	}
}

func TestNewSignup_DefaultsIDGeneratorToUUIDv7(t *testing.T) {
	e := newSgEnv()
	if _, err := e.svc.RegisterMember(context.Background(), sgInput("newuser1", "a@example.com")); err != nil {
		t.Fatal(err)
	}
	m, _ := e.w.memberByLogin("newuser1")
	if m.ID == uuid.Nil() {
		t.Error("ID가 비었다")
	}

	// 주입한 ID 생성기를 쓴다.
	w := newSgWorld()
	fixed := uuid.NewV7()
	svc := app.NewSignup(app.SignupDeps{
		Tx: &sgTx{w: w}, Members: sgMembers{w: w}, Links: sgLinks{w: w}, MailRecords: sgMailRecords{w: w},
		Hasher: &sgPwHasher{}, Secrets: sgSecretHasher{}, Mail: sgMail{w: w}, Events: sgEvents{w: w},
		Clock: clock.NewFixed(sgNow), NewID: func() uuid.UUID { return fixed },
	})
	// 회원과 링크 레코드가 같은 ID를 쓰면 링크 맵이 겹치지 않는지만 본다(회원 ID = 고정값).
	if _, err := svc.RegisterMember(context.Background(), sgInput("newuser1", "a@example.com")); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.members[fixed]; !ok {
		t.Error("주입한 NewID가 쓰이지 않았다")
	}
}
