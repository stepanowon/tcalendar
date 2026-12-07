package app_test

// 비밀번호 재설정(BE-15) 단위 시험: UC-24, FR-09, EP-14~EP-16, BR-52, BR-53, Q-79, Q-97, Q-102, Q-106, Q-107, Q-207, NFR-29.
// 기대는 docs/9-plan.md BE-15 완료 조건 4개와 AC-74~AC-77에서 끌어냈다. 저장소·큐는 메모리 가짜 포트이고,
// 트랜잭션은 오류가 나면 상태를 되돌린다. 실제 DB 시험은 reset_integration_test.go가 맡는다.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
)

var rzNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

const (
	rzOldPass = "Oldpass123"
	rzNewPass = "newSeoul2027"
)

type rzJob struct {
	kind     app.MailKind
	recordID uuid.UUID
	to       string
}

type rzRec struct {
	member uuid.UUID
	kind   app.MailKind
	at     time.Time
}

type rzSession struct{ id, member uuid.UUID }

type rzWorld struct {
	members  map[uuid.UUID]domain.Member
	links    map[uuid.UUID]app.LinkRecord
	recs     []rzRec
	jobs     []rzJob
	sessions []rzSession
	login    map[string]int // 로그인 식별자 -> 실패 수
	recheck  map[uuid.UUID]int

	inTx   bool
	ops    []string
	counts map[string]int
	fail   map[string]error
	// onLock은 회원 행 잠금 직전에 부른다(동시 변경 흉내).
	onLock func(w *rzWorld, id uuid.UUID)
}

func newRzWorld() *rzWorld {
	return &rzWorld{
		members: map[uuid.UUID]domain.Member{}, links: map[uuid.UUID]app.LinkRecord{},
		login: map[string]int{}, recheck: map[uuid.UUID]int{},
		counts: map[string]int{}, fail: map[string]error{},
	}
}

type rzSnapshot struct {
	members  map[uuid.UUID]domain.Member
	links    map[uuid.UUID]app.LinkRecord
	recs     []rzRec
	jobs     []rzJob
	sessions []rzSession
	login    map[string]int
	recheck  map[uuid.UUID]int
}

func (w *rzWorld) snapshot() rzSnapshot {
	return rzSnapshot{
		maps.Clone(w.members), maps.Clone(w.links), slices.Clone(w.recs), slices.Clone(w.jobs),
		slices.Clone(w.sessions), maps.Clone(w.login), maps.Clone(w.recheck),
	}
}

func (w *rzWorld) restore(s rzSnapshot) {
	w.members, w.links, w.recs, w.jobs, w.sessions, w.login, w.recheck =
		s.members, s.links, s.recs, s.jobs, s.sessions, s.login, s.recheck
}

// op는 포트 연산 진입점이다. 트랜잭션 밖 호출(DEP-05)을 막고 순서를 기록하며 주입된 오류를 돌려준다.
// "이름#N"은 N번째 호출만 실패시킨다.
func (w *rzWorld) op(name string) error {
	w.ops = append(w.ops, name)
	if !w.inTx {
		return fmt.Errorf("%s called outside a transaction", name)
	}
	w.counts[name]++
	if err := w.fail[fmt.Sprintf("%s#%d", name, w.counts[name])]; err != nil {
		return err
	}
	return w.fail[name]
}

type rzTx struct {
	w     *rzWorld
	calls int
}

func (t *rzTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	t.calls++
	if t.w.inTx {
		return errors.New("nested transaction")
	}
	snap := t.w.snapshot()
	t.w.inTx = true
	err := fn(ctx)
	t.w.inTx = false
	if err != nil {
		t.w.restore(snap)
	}
	return err
}

type rzMembers struct {
	app.Members
	w *rzWorld
}

func (f rzMembers) ByID(_ context.Context, id uuid.UUID) (domain.Member, error) {
	if err := f.w.op("members.byID"); err != nil {
		return domain.Member{}, err
	}
	if m, ok := f.w.members[id]; ok {
		return m, nil
	}
	return domain.Member{}, app.ErrNotFound
}

func (f rzMembers) ByLoginID(_ context.Context, id domain.LoginID) (domain.Member, error) {
	if err := f.w.op("members.byLoginID"); err != nil {
		return domain.Member{}, err
	}
	for _, m := range f.w.members {
		if m.LoginID == id {
			return m, nil
		}
	}
	return domain.Member{}, app.ErrNotFound
}

func (f rzMembers) ActiveByEmail(_ context.Context, e domain.Email) (domain.Member, error) {
	if err := f.w.op("members.activeByEmail"); err != nil {
		return domain.Member{}, err
	}
	for _, m := range f.w.members {
		if m.Status == domain.StatusActive && m.Email.Key() == e.Key() {
			return m, nil
		}
	}
	return domain.Member{}, app.ErrNotFound
}

func (f rzMembers) Lock(_ context.Context, id uuid.UUID) (domain.Member, error) {
	if err := f.w.op("members.lock"); err != nil {
		return domain.Member{}, err
	}
	if f.w.onLock != nil {
		f.w.onLock(f.w, id)
	}
	if m, ok := f.w.members[id]; ok {
		return m, nil
	}
	return domain.Member{}, app.ErrNotFound
}

func (f rzMembers) ChangePasswordHash(_ context.Context, id uuid.UUID, hash string, _ time.Time) error {
	if err := f.w.op("members.changePasswordHash"); err != nil {
		return err
	}
	m, ok := f.w.members[id]
	if !ok || m.Status != domain.StatusActive {
		return app.ErrNotUpdated
	}
	m.PasswordHash = hash
	f.w.members[id] = m
	return nil
}

type rzLinks struct {
	app.Links
	w *rzWorld
}

func (f rzLinks) Create(_ context.Context, rec app.LinkRecord) (app.LinkRecord, error) {
	if err := f.w.op("links.create"); err != nil {
		return app.LinkRecord{}, err
	}
	f.w.links[rec.ID] = rec
	return rec, nil
}

func (f rzLinks) SupersedeCurrent(_ context.Context, id uuid.UUID, p domain.LinkPurpose, now time.Time) (int64, error) {
	if err := f.w.op("links.supersedeCurrent"); err != nil {
		return 0, err
	}
	var n int64
	for k, rec := range f.w.links {
		if rec.MemberID == id && rec.Purpose == p && rec.UsedAt == nil && rec.SupersededAt == nil {
			rec.Link = rec.Supersede(now)
			f.w.links[k] = rec
			n++
		}
	}
	return n, nil
}

func (f rzLinks) find(hash []byte, p domain.LinkPurpose, now time.Time) (uuid.UUID, app.LinkRecord, bool) {
	for k, rec := range f.w.links {
		if rec.Purpose == p && slices.Equal(rec.TokenHash, hash) && rec.Check(now) == nil {
			return k, rec, true
		}
	}
	return uuid.UUID{}, app.LinkRecord{}, false
}

func (f rzLinks) FindValid(_ context.Context, hash []byte, p domain.LinkPurpose, now time.Time) (app.LinkRecord, error) {
	if err := f.w.op("links.findValid"); err != nil {
		return app.LinkRecord{}, err
	}
	if _, rec, ok := f.find(hash, p, now); ok {
		return rec, nil
	}
	return app.LinkRecord{}, app.ErrNotFound
}

func (f rzLinks) Use(_ context.Context, hash []byte, p domain.LinkPurpose, now time.Time) (app.LinkRecord, error) {
	if err := f.w.op("links.use"); err != nil {
		return app.LinkRecord{}, err
	}
	k, rec, ok := f.find(hash, p, now)
	if !ok {
		return app.LinkRecord{}, app.ErrNotFound
	}
	rec.UsedAt = &now
	f.w.links[k] = rec
	return rec, nil
}

type rzMailRecords struct {
	app.MailRecords
	w *rzWorld
}

func (f rzMailRecords) CountRecent(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) (int, error) {
	if err := f.w.op("mailRecords.countRecent"); err != nil {
		return 0, err
	}
	n := 0
	for _, r := range f.w.recs {
		if r.member == id && r.kind == kind && r.at.After(now.Add(-app.MailRequestWindow)) {
			n++
		}
	}
	return n, nil
}

func (f rzMailRecords) Record(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) error {
	if err := f.w.op("mailRecords.record"); err != nil {
		return err
	}
	f.w.recs = append(f.w.recs, rzRec{id, kind, now})
	return nil
}

type rzSessions struct {
	app.Sessions
	w *rzWorld
}

func (f rzSessions) DeleteByMember(_ context.Context, id uuid.UUID) (int64, error) {
	if err := f.w.op("sessions.deleteByMember"); err != nil {
		return 0, err
	}
	var n int64
	f.w.sessions = slices.DeleteFunc(f.w.sessions, func(s rzSession) bool {
		if s.member == id {
			n++
			return true
		}
		return false
	})
	return n, nil
}

type rzLoginFailures struct {
	app.LoginFailures
	w *rzWorld
}

func (f rzLoginFailures) Clear(_ context.Context, id domain.LoginID) error {
	if err := f.w.op("loginFailures.clear"); err != nil {
		return err
	}
	delete(f.w.login, id.String())
	return nil
}

type rzRecheckFailures struct {
	app.RecheckFailures
	w *rzWorld
}

func (f rzRecheckFailures) Clear(_ context.Context, id uuid.UUID) error {
	if err := f.w.op("recheckFailures.clear"); err != nil {
		return err
	}
	delete(f.w.recheck, id)
	return nil
}

type rzMail struct{ w *rzWorld }

func (f rzMail) EnqueueMail(_ context.Context, kind app.MailKind, recordID uuid.UUID, to string) error {
	if err := f.w.op("mail.enqueue"); err != nil {
		return err
	}
	f.w.jobs = append(f.w.jobs, rzJob{kind, recordID, to})
	return nil
}

type rzHasher struct{ w *rzWorld }

func rzHash(pw string) string { return "h(" + pw + ")" }

func (h rzHasher) Hash(_ context.Context, pw string) (string, error) {
	if err := h.w.fail["hasher.hash"]; err != nil {
		return "", err
	}
	return rzHash(pw), nil
}

type rzSecrets struct{}

func (rzSecrets) Hash(s string) []byte { return auth.HashSecret(s) }

type rzEnv struct {
	w   *rzWorld
	tx  *rzTx
	clk *clock.Fixed
	svc *app.PasswordReset
}

func newRzEnv() *rzEnv {
	w := newRzWorld()
	e := &rzEnv{w: w, tx: &rzTx{w: w}, clk: clock.NewFixed(rzNow)}
	e.svc = app.NewPasswordReset(app.ResetDeps{
		Tx: e.tx, Members: rzMembers{w: w}, Links: rzLinks{w: w}, MailRecords: rzMailRecords{w: w},
		Sessions: rzSessions{w: w}, LoginFailures: rzLoginFailures{w: w}, RecheckFailures: rzRecheckFailures{w: w},
		Hasher: rzHasher{w: w}, Secrets: rzSecrets{}, Mail: rzMail{w: w}, Clock: e.clk,
	})
	return e
}

// seed는 회원을 넣는다. 탈퇴 회원은 이메일·해시가 없다(BR-07).
func (e *rzEnv) seed(loginID, email string, status domain.MemberStatus) domain.Member {
	id, err := domain.NewLoginID(loginID)
	if err != nil {
		panic(err)
	}
	m := domain.Member{ID: uuid.NewV7(), LoginID: id, Status: status, RegisteredAt: rzNow.Add(-72 * time.Hour), TimeZone: "UTC"}
	if status != domain.StatusWithdrawn {
		m.Email, _ = domain.NewEmail(email)
		m.PasswordHash = rzHash(rzOldPass)
	}
	e.w.members[m.ID] = m
	return m
}

// issue는 링크 레코드를 만들고 값의 해시를 기록한다(워커가 하는 일, BE-12).
func (e *rzEnv) issue(memberID uuid.UUID, purpose domain.LinkPurpose, token string, issuedAt time.Time) uuid.UUID {
	link, err := domain.NewLink(purpose, domain.Email{}, issuedAt)
	if err != nil {
		panic(err)
	}
	rec := app.LinkRecord{ID: uuid.NewV7(), MemberID: memberID, TokenHash: auth.HashSecret(token), Link: link}
	e.w.links[rec.ID] = rec
	return rec.ID
}

func (e *rzEnv) addRecs(memberID uuid.UUID, n int, age time.Duration) {
	for range n {
		e.w.recs = append(e.w.recs, rzRec{memberID, app.MailPasswordReset, rzNow.Add(-age)})
	}
}

func (e *rzEnv) countRecs(memberID uuid.UUID) int {
	n := 0
	for _, r := range e.w.recs {
		if r.member == memberID && r.kind == app.MailPasswordReset {
			n++
		}
	}
	return n
}

func (e *rzEnv) request(v string) error {
	return e.svc.RequestReset(context.Background(), v)
}

func (e *rzEnv) complete(token, pw string) error {
	return e.svc.CompleteReset(context.Background(), token, pw)
}

func (e *rzEnv) check(token string) error {
	return e.svc.CheckResetLink(context.Background(), token)
}

func (e *rzEnv) hashOf(id uuid.UUID) string { return e.w.members[id].PasswordHash }

func (e *rzEnv) liveResetLinks(memberID uuid.UUID) int {
	n := 0
	for _, l := range e.w.links {
		if l.MemberID == memberID && l.Purpose == domain.LinkPasswordReset && l.UsedAt == nil && l.SupersededAt == nil {
			n++
		}
	}
	return n
}

// rzWantField는 err가 필드 오류(코드, 필드)인지 확인한다.
func rzWantField(t *testing.T, label string, err error, field, code string) {
	t.Helper()
	var fe interface {
		Field() string
		Code() string
		Kind() string
	}
	if !errors.As(err, &fe) {
		t.Fatalf("%s: 필드 오류가 아니다: %v", label, err)
	}
	if fe.Field() != field || fe.Code() != code || fe.Kind() != domain.KindValidation {
		t.Errorf("%s: %s/%s/%s, 기대 %s/%s/validation", label, fe.Field(), fe.Code(), fe.Kind(), field, code)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 1: 활성·없는 식별자·인증 대기·탈퇴 요청이 같은 결과이고 메일 작업은 활성 회원에만 생긴다(AC-74, BR-52)
// ---------------------------------------------------------------------

func TestRequestReset_AC74_BR52_Q102_OnlyActiveMembersGetAJobAndEveryBranchSucceeds(t *testing.T) {
	cases := []struct {
		name  string
		input string
		// lookup은 기대하는 조회 연산이다(식별자 ByLoginID, 이메일 ActiveByEmail).
		lookup  string
		wantJob bool
	}{
		{"활성 회원 로그인 식별자", "kim01", "members.byLoginID", true},
		{"활성 회원 이메일(대소문자 무시)", "kim@example.com", "members.activeByEmail", true},
		{"활성 회원 이메일(저장된 표기 그대로)", "Kim@Example.com", "members.activeByEmail", true},
		{"앞뒤 공백은 무시한다", "  kim01  ", "members.byLoginID", true},
		{"없는 식별자", "nobody", "members.byLoginID", false},
		{"없는 이메일", "nobody@example.com", "members.activeByEmail", false},
		{"인증 대기 가입 식별자", "choi04", "members.byLoginID", false},
		{"인증 대기 가입 이메일", "choi@example.com", "members.activeByEmail", false},
		{"탈퇴 회원 식별자", "lee02", "members.byLoginID", false},
		{"탈퇴 회원 이메일(탈퇴 때 지워져 없는 주소)", "lee@example.com", "members.activeByEmail", false},
		{"형식이 틀린 식별자", "A!", "", false},
		{"형식이 틀린 이메일", "a@@b", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newRzEnv()
			kim := e.seed("kim01", "Kim@Example.com", domain.StatusActive)
			e.seed("choi04", "choi@example.com", domain.StatusPendingVerification)
			e.seed("lee02", "lee@example.com", domain.StatusWithdrawn)

			if err := e.request(tc.input); err != nil {
				t.Fatalf("응답이 성공이 아니다: %v", err)
			}
			if e.tx.calls != 1 {
				t.Errorf("트랜잭션 %d개, 기대 1개(DEP-05)", e.tx.calls)
			}
			if tc.lookup != "" && (len(e.w.ops) == 0 || e.w.ops[0] != tc.lookup) {
				t.Errorf("첫 연산 = %v, 기대 %s(모든 분기가 같은 조회 단계)", e.w.ops, tc.lookup)
			}
			if tc.wantJob {
				if len(e.w.jobs) != 1 || e.w.jobs[0].kind != app.MailPasswordReset || e.w.jobs[0].to != "Kim@Example.com" {
					t.Fatalf("작업 = %+v, 기대 PASSWORD_RESET -> Kim@Example.com 1건", e.w.jobs)
				}
				rec, ok := e.w.links[e.w.jobs[0].recordID]
				if !ok || rec.MemberID != kim.ID || rec.Purpose != domain.LinkPasswordReset ||
					!rec.IssuedAt.Equal(rzNow) || !rec.ExpiresAt.Equal(rzNow.Add(30*time.Minute)) || rec.TokenHash != nil {
					t.Errorf("링크 레코드 = %+v, 기대 재설정 용도·30분·값 없음(NFR-28)", rec)
				}
				if e.countRecs(kim.ID) != 1 {
					t.Errorf("발송 기록 %d건, 기대 1건", e.countRecs(kim.ID))
				}
				return
			}
			if len(e.w.jobs) != 0 || len(e.w.links) != 0 || len(e.w.recs) != 0 {
				t.Errorf("메일 작업·링크·기록이 생겼다: %+v %d %d", e.w.jobs, len(e.w.links), len(e.w.recs))
			}
		})
	}
}

func TestRequestReset_EP14_BlankInputIsARequiredFieldErrorBeforeAnyWork(t *testing.T) {
	for _, in := range []string{"", "   ", "\t\n"} {
		e := newRzEnv()
		e.seed("kim01", "kim@example.com", domain.StatusActive)
		err := e.request(in)
		rzWantField(t, fmt.Sprintf("%q", in), err, "loginIdOrEmail", domain.CodeRequired)
		if e.tx.calls != 0 || len(e.w.ops) != 0 {
			t.Errorf("%q: 오류인데 일을 했다: tx %d, ops %v", in, e.tx.calls, e.w.ops)
		}
	}
}

func TestRequestReset_Q82_AtSignDecidesEmailOrLoginID(t *testing.T) {
	e := newRzEnv()
	// 이메일 주소와 같은 글자의 로그인 식별자는 없다(식별자에는 @가 올 수 없다). '@'가 있으면 이메일로만 찾는다.
	e.seed("kim01", "kim01@example.com", domain.StatusActive)
	if err := e.request("kim01@example.com"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.w.ops[:1], []string{"members.activeByEmail"}) || slices.Contains(e.w.ops, "members.byLoginID") {
		t.Errorf("ops = %v, 이메일로만 조회해야 한다", e.w.ops)
	}
	if len(e.w.jobs) != 1 {
		t.Errorf("작업 %d건", len(e.w.jobs))
	}
}

// ---------------------------------------------------------------------
// 완료 조건 2: 식별자·이메일 합산, 60분 안 네 번째는 응답은 같고 작업이 없다(AC-76, Q-106)
// ---------------------------------------------------------------------

func TestRequestReset_AC76_Q106_IdAndEmailRequestsAreCountedTogetherInASlidingHour(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim01", "Kim@Example.com", domain.StatusActive)

	steps := []struct {
		at      time.Duration
		input   string
		wantJob bool
	}{
		{0, "kim01", true},
		{10 * time.Minute, "kim@example.com", true},
		{20 * time.Minute, "kim01", true},
		{30 * time.Minute, "kim01", false},           // 60분 안 네 번째
		{40 * time.Minute, "kim@example.com", false}, // 이메일로도 같은 계정 한도
		{59*time.Minute + 59*time.Second, "kim01", false},
		{time.Hour, "kim01", true}, // 11:00:00 - 10:00 기록이 창을 벗어나 두 건만 남는다
	}
	for _, s := range steps {
		e.clk.Set(rzNow.Add(s.at))
		before := len(e.w.jobs)
		recsBefore := e.countRecs(kim.ID)
		if err := e.request(s.input); err != nil {
			t.Fatalf("+%v %s: 응답이 성공이 아니다: %v", s.at, s.input, err)
		}
		got := len(e.w.jobs) - before
		if (got == 1) != s.wantJob || got > 1 {
			t.Errorf("+%v %s: 새 작업 %d건, 기대 작업 있음=%v", s.at, s.input, got, s.wantJob)
		}
		if e.countRecs(kim.ID)-recsBefore != got {
			t.Errorf("+%v %s: 발송 기록은 작업과 같은 수만 늘어야 한다", s.at, s.input)
		}
	}
	if len(e.w.jobs) != 4 {
		t.Errorf("전체 작업 %d건, 기대 4건", len(e.w.jobs))
	}
}

func TestRequestReset_AC76_LimitedRequestKeepsTheCurrentLinkAndWritesNothing(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	e.addRecs(kim.ID, 3, 5*time.Minute)
	r1 := e.issue(kim.ID, domain.LinkPasswordReset, "R1-token", rzNow.Add(-5*time.Minute))

	if err := e.request("kim01"); err != nil {
		t.Fatal(err)
	}
	if len(e.w.jobs) != 0 || len(e.w.links) != 1 || e.countRecs(kim.ID) != 3 {
		t.Errorf("한도 초과 요청이 썼다: 작업 %d, 링크 %d, 기록 %d", len(e.w.jobs), len(e.w.links), e.countRecs(kim.ID))
	}
	if e.w.links[r1].SupersededAt != nil {
		t.Error("메일이 없는 요청이 이전 링크를 무효로 만들었다(받은 링크는 계속 쓸 수 있어야 한다)")
	}
}

func TestRequestReset_Q106_OtherKindsAndOtherMembersDoNotCount(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	other := e.seed("park03", "park@example.com", domain.StatusActive)
	for _, k := range []app.MailKind{app.MailSignupResend, app.MailEmailChangeRequest, app.MailEmailInUseNotice} {
		for range 3 {
			e.w.recs = append(e.w.recs, rzRec{kim.ID, k, rzNow.Add(-time.Minute)})
		}
	}
	e.addRecs(other.ID, 3, time.Minute)
	if err := e.request("kim01"); err != nil {
		t.Fatal(err)
	}
	if len(e.w.jobs) != 1 {
		t.Errorf("다른 종류·다른 계정 기록이 세졌다: 작업 %d건", len(e.w.jobs))
	}
}

// ---------------------------------------------------------------------
// 새 요청은 이전 링크를 무효로 한다(BR-53), 회원 행을 잠근 뒤 센다(데이터 모델 9.2절)
// ---------------------------------------------------------------------

func TestRequestReset_BR53_NewRequestSupersedesThePreviousLinkOnlyOfThatMember(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	other := e.seed("park03", "park@example.com", domain.StatusActive)
	r1 := e.issue(kim.ID, domain.LinkPasswordReset, "R1", rzNow.Add(-10*time.Minute))
	signup := e.issue(kim.ID, domain.LinkSignupVerification, "S1", rzNow.Add(-10*time.Minute))
	otherLink := e.issue(other.ID, domain.LinkPasswordReset, "O1", rzNow.Add(-10*time.Minute))

	if err := e.request("kim01"); err != nil {
		t.Fatal(err)
	}
	if e.w.links[r1].SupersededAt == nil || !e.w.links[r1].SupersededAt.Equal(rzNow) {
		t.Errorf("R1 대체 시각 = %v", e.w.links[r1].SupersededAt)
	}
	if e.w.links[signup].SupersededAt != nil || e.w.links[otherLink].SupersededAt != nil {
		t.Error("다른 용도·다른 회원의 링크가 무효가 됐다")
	}
	if e.liveResetLinks(kim.ID) != 1 {
		t.Errorf("살아 있는 재설정 링크 %d개, 기대 1개", e.liveResetLinks(kim.ID))
	}
}

func TestRequestReset_Sec9_2_LocksMemberThenCountsThenSupersedesThenCreatesThenEnqueuesThenRecords(t *testing.T) {
	e := newRzEnv()
	e.seed("kim01", "kim@example.com", domain.StatusActive)
	if err := e.request("kim01"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"members.byLoginID", "members.lock", "mailRecords.countRecent", "links.supersedeCurrent",
		"links.create", "mail.enqueue", "mailRecords.record",
	}
	if !slices.Equal(e.w.ops, want) {
		t.Errorf("연산 순서 = %v\n기대        %v", e.w.ops, want)
	}
}

func TestRequestReset_BR07_MemberChangedAfterLookupIsTreatedAsNoMatch(t *testing.T) {
	t.Run("잠그기 전에 탈퇴", func(t *testing.T) {
		e := newRzEnv()
		kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
		e.w.onLock = func(w *rzWorld, id uuid.UUID) {
			m := w.members[id]
			m.Status = domain.StatusWithdrawn
			w.members[id] = m
		}
		if err := e.request("kim01"); err != nil {
			t.Fatal(err)
		}
		if len(e.w.jobs) != 0 || len(e.w.links) != 0 || e.countRecs(kim.ID) != 0 {
			t.Error("탈퇴 회원에게 작업이 생겼다")
		}
	})
	t.Run("잠그기 전에 행이 사라짐", func(t *testing.T) {
		e := newRzEnv()
		e.seed("kim01", "kim@example.com", domain.StatusActive)
		e.w.onLock = func(w *rzWorld, id uuid.UUID) { delete(w.members, id) }
		if err := e.request("kim01"); err != nil {
			t.Fatal(err)
		}
		if len(e.w.jobs) != 0 {
			t.Error("작업이 생겼다")
		}
	})
}

func TestRequestReset_NFR21_InfrastructureFailuresRollBackEverything(t *testing.T) {
	for _, op := range []string{
		"members.byLoginID", "members.lock", "mailRecords.countRecent", "links.supersedeCurrent",
		"links.create", "mail.enqueue", "mailRecords.record",
	} {
		t.Run(op, func(t *testing.T) {
			e := newRzEnv()
			kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
			r1 := e.issue(kim.ID, domain.LinkPasswordReset, "R1", rzNow.Add(-time.Minute))
			boom := errors.New("boom")
			e.w.fail[op] = boom
			err := e.request("kim01")
			if !errors.Is(err, boom) {
				t.Fatalf("err = %v, 기대 주입한 오류를 감싼 오류", err)
			}
			if len(e.w.jobs) != 0 || len(e.w.links) != 1 || len(e.w.recs) != 0 || e.w.links[r1].SupersededAt != nil {
				t.Errorf("되돌려지지 않았다: 작업 %d 링크 %d 기록 %d", len(e.w.jobs), len(e.w.links), len(e.w.recs))
			}
		})
	}
	t.Run("이메일 조회 실패", func(t *testing.T) {
		e := newRzEnv()
		boom := errors.New("boom")
		e.w.fail["members.activeByEmail"] = boom
		if err := e.request("kim@example.com"); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestNewPasswordReset_PR07_InjectedIDIsUsedAndDefaultIsV7(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	fixed := uuid.NewV7()
	e.svc = app.NewPasswordReset(app.ResetDeps{
		Tx: e.tx, Members: rzMembers{w: e.w}, Links: rzLinks{w: e.w}, MailRecords: rzMailRecords{w: e.w},
		Mail: rzMail{w: e.w}, Clock: e.clk, NewID: func() uuid.UUID { return fixed },
	})
	if err := e.request("kim01"); err != nil {
		t.Fatal(err)
	}
	if rec, ok := e.w.links[fixed]; !ok || rec.MemberID != kim.ID || e.w.jobs[0].recordID != fixed {
		t.Errorf("주입한 ID를 쓰지 않았다: %+v %+v", e.w.links, e.w.jobs)
	}

	e2 := newRzEnv()
	e2.seed("kim01", "kim@example.com", domain.StatusActive)
	if err := e2.request("kim01"); err != nil {
		t.Fatal(err)
	}
	if id := e2.w.jobs[0].recordID; id == uuid.Nil() || id.String()[14] != '7' {
		t.Errorf("기본 ID = %v, 기대 UUIDv7", id)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 3: 30분 지난·쓴·대체된 링크는 LINK_INVALID이고 비밀번호가 바뀌지 않는다(AC-75, BR-53, Q-207)
// ---------------------------------------------------------------------

func TestCompleteReset_AC75_BR53_LinkLifecycle(t *testing.T) {
	type tc struct {
		name  string
		setup func(e *rzEnv, m domain.Member)
		at    time.Duration // R1을 10:00:00에 받은 뒤 쓰는 시각
		valid bool
	}
	cases := []tc{
		{"10:29:59에는 바뀐다", nil, 30*time.Minute - time.Second, true},
		{"10:30:00에는 만료", nil, 30 * time.Minute, false},
		{"10:30:01 이후도 만료", nil, 31 * time.Minute, false},
		{"한 번 쓴 링크를 다시 쓴다", func(e *rzEnv, m domain.Member) {
			if err := e.complete("R1-value", "firstPass1"); err != nil {
				panic(err)
			}
		}, 5 * time.Minute, false},
		{"10:10에 다시 요청해 R2를 받은 뒤 R1", func(e *rzEnv, m domain.Member) {
			e.clk.Set(rzNow.Add(10 * time.Minute))
			if err := e.request("kim01"); err != nil {
				panic(err)
			}
			e.w.jobs = nil
		}, 20 * time.Minute, false},
		{"모르는 값", func(e *rzEnv, m domain.Member) {
			e.w.links = map[uuid.UUID]app.LinkRecord{}
		}, time.Minute, false},
		{"다른 용도의 링크", func(e *rzEnv, m domain.Member) {
			e.w.links = map[uuid.UUID]app.LinkRecord{}
			e.issue(m.ID, domain.LinkSignupVerification, "R1-value", rzNow)
		}, time.Minute, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newRzEnv()
			kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
			e.issue(kim.ID, domain.LinkPasswordReset, "R1-value", rzNow)
			if c.setup != nil {
				c.setup(e, kim)
			}
			before := e.hashOf(kim.ID)
			e.clk.Set(rzNow.Add(c.at))

			err := e.complete("R1-value", rzNewPass)
			if c.valid {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				if got := e.hashOf(kim.ID); got != rzHash(rzNewPass) {
					t.Errorf("해시 = %q, 기대 새 비밀번호", got)
				}
				return
			}
			if !errors.Is(err, domain.ErrLinkInvalid) {
				t.Fatalf("err = %v, 기대 LINK_INVALID", err)
			}
			if got := e.hashOf(kim.ID); got != before {
				t.Errorf("링크가 무효인데 비밀번호가 바뀌었다: %q -> %q", before, got)
			}
		})
	}
}

func TestCompleteReset_Q207_EmptyTokenAndWithdrawnMemberAreLinkInvalid(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	e.issue(kim.ID, domain.LinkPasswordReset, "R1-value", rzNow)
	for _, tok := range []string{"", "nope"} {
		if err := e.complete(tok, rzNewPass); !errors.Is(err, domain.ErrLinkInvalid) {
			t.Errorf("token %q: %v", tok, err)
		}
		if err := e.check(tok); !errors.Is(err, domain.ErrLinkInvalid) {
			t.Errorf("확인 token %q: %v", tok, err)
		}
	}

	// 링크가 살아 있어도 회원이 탈퇴했으면 쓸 수 없다. 변경은 되돌려져 링크도 그대로다.
	m := e.w.members[kim.ID]
	m.Status = domain.StatusWithdrawn
	e.w.members[kim.ID] = m
	before := e.hashOf(kim.ID)
	if err := e.complete("R1-value", rzNewPass); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("탈퇴 회원 완료: %v", err)
	}
	if err := e.check("R1-value"); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("탈퇴 회원 확인: %v", err)
	}
	if e.hashOf(kim.ID) != before {
		t.Error("탈퇴 회원의 해시가 바뀌었다")
	}
	for _, l := range e.w.links {
		if l.UsedAt != nil {
			t.Error("실패한 완료가 링크를 소모했다")
		}
	}
}

func TestCompleteReset_Q207_NotUpdatedAfterUseIsLinkInvalidAndRollsBack(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	id := e.issue(kim.ID, domain.LinkPasswordReset, "R1-value", rzNow)
	e.w.fail["members.changePasswordHash"] = app.ErrNotUpdated
	if err := e.complete("R1-value", rzNewPass); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Fatalf("err = %v", err)
	}
	if e.w.links[id].UsedAt != nil {
		t.Error("되돌려지지 않아 링크가 소모됐다")
	}
}

func TestCheckResetLink_Q207_DoesNotConsumeTheLink(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	id := e.issue(kim.ID, domain.LinkPasswordReset, "R1-value", rzNow)

	for i := range 3 {
		if err := e.check("R1-value"); err != nil {
			t.Fatalf("%d번째 확인: %v", i+1, err)
		}
	}
	if e.w.links[id].UsedAt != nil || e.hashOf(kim.ID) != rzHash(rzOldPass) {
		t.Error("확인이 링크나 비밀번호를 바꿨다")
	}
	if slices.Contains(e.w.ops, "links.use") || slices.Contains(e.w.ops, "members.changePasswordHash") {
		t.Errorf("확인이 쓰기 연산을 불렀다: %v", e.w.ops)
	}
	// 확인 뒤에도 완료할 수 있다.
	if err := e.complete("R1-value", rzNewPass); err != nil {
		t.Fatalf("확인 뒤 완료: %v", err)
	}
	// 쓴 뒤에는 확인도 실패한다(AC-75).
	if err := e.check("R1-value"); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("쓴 링크 확인: %v", err)
	}
}

func TestCheckResetLink_AC75_ExpiredUsedSupersededAndOtherPurposeAreLinkInvalid(t *testing.T) {
	cases := []struct {
		name  string
		at    time.Duration
		setup func(e *rzEnv, m domain.Member)
		valid bool
	}{
		{"10:29:59", 30*time.Minute - time.Second, nil, true},
		{"10:30:00", 30 * time.Minute, nil, false},
		{"새 요청으로 대체", 11 * time.Minute, func(e *rzEnv, m domain.Member) {
			e.clk.Set(rzNow.Add(10 * time.Minute))
			if err := e.request("kim01"); err != nil {
				panic(err)
			}
		}, false},
		{"다른 용도", time.Minute, func(e *rzEnv, m domain.Member) {
			e.w.links = map[uuid.UUID]app.LinkRecord{}
			e.issue(m.ID, domain.LinkEmailChange, "R1-value", rzNow)
		}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newRzEnv()
			kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
			e.issue(kim.ID, domain.LinkPasswordReset, "R1-value", rzNow)
			if c.setup != nil {
				c.setup(e, kim)
			}
			e.clk.Set(rzNow.Add(c.at))
			err := e.check("R1-value")
			if c.valid != (err == nil) || (!c.valid && !errors.Is(err, domain.ErrLinkInvalid)) {
				t.Errorf("err = %v, 기대 유효=%v", err, c.valid)
			}
		})
	}
}

func TestCheckResetLink_NFR21_InfrastructureFailureIsNotLinkInvalid(t *testing.T) {
	for _, op := range []string{"links.findValid", "members.byID"} {
		e := newRzEnv()
		kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
		e.issue(kim.ID, domain.LinkPasswordReset, "R1-value", rzNow)
		boom := errors.New("boom")
		e.w.fail[op] = boom
		err := e.check("R1-value")
		if !errors.Is(err, boom) || errors.Is(err, domain.ErrLinkInvalid) {
			t.Errorf("%s: err = %v", op, err)
		}
	}
}

// ---------------------------------------------------------------------
// 정책 위반(422)은 링크를 소모하지 않는다(AC-77, Q-80, Q-107). 링크 판정이 먼저다(EP-16 판정 순서)
// ---------------------------------------------------------------------

func TestCompleteReset_AC77_Q80_Q107_PolicyViolationKeepsTheLinkUsableAndTouchesNothing(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	id := e.issue(kim.ID, domain.LinkPasswordReset, "R1-value", rzNow)
	e.w.sessions = []rzSession{{uuid.NewV7(), kim.ID}, {uuid.NewV7(), kim.ID}}
	e.w.login["kim01"] = 5
	e.w.recheck[kim.ID] = 5

	cases := []struct {
		name, pw, code string
	}{
		{"빈 값", "", domain.CodeRequired},
		{"7자", "abc1234", domain.CodePasswordPolicyViolation},
		{"65자", "a1" + strings.Repeat("x", 63), domain.CodePasswordPolicyViolation},
		{"숫자 없음", "onlyletters", domain.CodePasswordPolicyViolation},
		{"영문자 없음", "12345678", domain.CodePasswordPolicyViolation},
	}

	for _, c := range cases {
		err := e.complete("R1-value", c.pw)
		rzWantField(t, c.name, err, "newPassword", c.code)
		if errors.Is(err, domain.ErrLinkInvalid) {
			t.Errorf("%s: 링크 오류가 아니다", c.name)
		}
		if e.w.links[id].UsedAt != nil {
			t.Fatalf("%s: 링크가 소모됐다", c.name)
		}
		if e.hashOf(kim.ID) != rzHash(rzOldPass) || len(e.w.sessions) != 2 || e.w.login["kim01"] != 5 || e.w.recheck[kim.ID] != 5 {
			t.Fatalf("%s: 해시·세션·잠금이 바뀌었다", c.name)
		}
	}

	// 30분 안에서 다시 제출하면 성공한다.
	e.clk.Set(rzNow.Add(29 * time.Minute))
	if err := e.complete("R1-value", rzNewPass); err != nil {
		t.Fatalf("다시 제출: %v", err)
	}
}

func TestCompleteReset_Q80_PasswordEqualToTheMembersLoginIDIsRejectedWithoutConsumingTheLink(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim12345", "kim@example.com", domain.StatusActive)
	id := e.issue(kim.ID, domain.LinkPasswordReset, "R1-value", rzNow)
	rzWantField(t, "식별자와 같음", e.complete("R1-value", "kim12345"), "newPassword", domain.CodePasswordSameAsLoginID)
	if e.w.links[id].UsedAt != nil || e.hashOf(kim.ID) != rzHash(rzOldPass) {
		t.Error("식별자와 같은 비밀번호가 링크를 소모했다")
	}
	// 다른 회원의 식별자와 같은 값은 막지 않는다(그 회원의 식별자와 비교한다).
	e.seed("park0303", "park@example.com", domain.StatusActive)
	if err := e.complete("R1-value", "park0303"); err != nil {
		t.Errorf("다른 회원의 식별자와 같은 값: %v", err)
	}
}

func TestCompleteReset_EP16_LinkVerdictComesBeforePolicyVerdict(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	e.issue(kim.ID, domain.LinkPasswordReset, "R1-value", rzNow)
	e.clk.Set(rzNow.Add(31 * time.Minute))
	err := e.complete("R1-value", "weak")
	if !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("err = %v, 기대 LINK_INVALID(400이 422보다 먼저)", err)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 4: 완료 뒤 모든 기기의 갱신이 실패하고 로그인 잠금이 풀린다(AC-77, Q-79, Q-97)
// ---------------------------------------------------------------------

func TestCompleteReset_AC77_Q79_Q97_ChangesHashDeletesAllSessionsAndClearsBothFailureCounters(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	park := e.seed("park03", "park@example.com", domain.StatusActive)
	e.issue(kim.ID, domain.LinkPasswordReset, "R1-value", rzNow)
	e.w.sessions = []rzSession{{uuid.NewV7(), kim.ID}, {uuid.NewV7(), kim.ID}, {uuid.NewV7(), park.ID}}
	e.w.login["kim01"], e.w.login["park03"] = 5, 2
	e.w.recheck[kim.ID], e.w.recheck[park.ID] = 4, 3

	if err := e.complete("R1-value", rzNewPass); err != nil {
		t.Fatal(err)
	}
	if e.tx.calls != 1 {
		t.Errorf("트랜잭션 %d개, 기대 1개", e.tx.calls)
	}
	if got := e.hashOf(kim.ID); got != rzHash(rzNewPass) {
		t.Errorf("해시 = %q", got)
	}
	if e.hashOf(park.ID) != rzHash(rzOldPass) {
		t.Error("다른 회원의 비밀번호가 바뀌었다")
	}
	for _, s := range e.w.sessions {
		if s.member == kim.ID {
			t.Error("회원의 세션이 남았다(모든 기기의 갱신이 실패해야 한다)")
		}
	}
	if len(e.w.sessions) != 1 || e.w.sessions[0].member != park.ID {
		t.Errorf("다른 회원의 세션이 지워졌다: %+v", e.w.sessions)
	}
	if _, ok := e.w.login["kim01"]; ok || e.w.login["park03"] != 2 {
		t.Errorf("로그인 실패 행 = %v, 기대 kim01만 삭제", e.w.login)
	}
	if _, ok := e.w.recheck[kim.ID]; ok || e.w.recheck[park.ID] != 3 {
		t.Errorf("재확인 실패 행 = %v, 기대 kim만 삭제", e.w.recheck)
	}
}

func TestCompleteReset_Sec9_OrderIsLockMemberThenUseLinkThenPolicyThenHashThenSessionsThenFailureRows(t *testing.T) {
	e := newRzEnv()
	kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
	e.issue(kim.ID, domain.LinkPasswordReset, "R1-value", rzNow)
	if err := e.complete("R1-value", rzNewPass); err != nil {
		t.Fatal(err)
	}
	var seq []string
	for _, op := range e.w.ops {
		switch op {
		case "members.lock", "links.use", "members.changePasswordHash", "sessions.deleteByMember", "loginFailures.clear", "recheckFailures.clear":
			seq = append(seq, op)
		}
	}
	// 요청과 같은 순서(회원 행 -> 링크)로 잠가 교착을 피한다. 링크 사용 -> 해시 갱신 -> 세션 -> 실패 행은 문서 순서 그대로다.
	want := []string{"members.lock", "links.use", "members.changePasswordHash", "sessions.deleteByMember", "loginFailures.clear", "recheckFailures.clear"}
	if !slices.Equal(seq, want) {
		t.Errorf("순서 = %v\n기대   %v", seq, want)
	}
}

func TestCompleteReset_NFR21_AnyFailureRollsBackLinkHashSessionsAndCounters(t *testing.T) {
	for _, op := range []string{
		"links.findValid", "members.lock", "links.use", "members.changePasswordHash", "sessions.deleteByMember",
		"loginFailures.clear", "recheckFailures.clear", "hasher.hash",
	} {
		t.Run(op, func(t *testing.T) {
			e := newRzEnv()
			kim := e.seed("kim01", "kim@example.com", domain.StatusActive)
			id := e.issue(kim.ID, domain.LinkPasswordReset, "R1-value", rzNow)
			e.w.sessions = []rzSession{{uuid.NewV7(), kim.ID}}
			e.w.login["kim01"] = 5
			e.w.recheck[kim.ID] = 5
			boom := errors.New("boom")
			e.w.fail[op] = boom

			err := e.complete("R1-value", rzNewPass)
			if !errors.Is(err, boom) || errors.Is(err, domain.ErrLinkInvalid) {
				t.Fatalf("err = %v, 기대 주입한 오류", err)
			}
			if e.w.links[id].UsedAt != nil || e.hashOf(kim.ID) != rzHash(rzOldPass) || len(e.w.sessions) != 1 ||
				e.w.login["kim01"] != 5 || e.w.recheck[kim.ID] != 5 {
				t.Error("일부만 반영됐다")
			}
		})
	}
}
