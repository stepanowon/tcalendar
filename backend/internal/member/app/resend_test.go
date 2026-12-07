package app_test

// 가입 인증 메일 다시 보내기(UC-21, EP-11) 유스케이스 단위 시험(BE-14, TEST-01).
// 포트는 메모리 가짜이고, 트랜잭션 가짜는 오류가 나면 상태를 되돌린다(InTx 롤백과 같은 효과).
// 실제 DB와 로그인 계수 공유·동시성은 resend_integration_test.go가 맡는다.

import (
	"context"
	"errors"
	"fmt"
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
	rsNow   = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	errRs   = errors.New("fake failure")
	rsPass  = "Passw0rd123"
	rsOther = "Wr0ngPassw0rd"
)

// ---------------------------------------------------------------------
// 가짜 포트
// ---------------------------------------------------------------------

type rsRec struct {
	member uuid.UUID
	kind   app.MailKind
	at     time.Time
}

type rsJob struct {
	kind     app.MailKind
	recordID uuid.UUID
	to       string
}

type rsWorld struct {
	members  map[uuid.UUID]domain.Member
	links    map[uuid.UUID]app.LinkRecord
	failures map[string]app.FailureCount
	recs     []rsRec
	jobs     []rsJob
	ops      []string
	inTx     bool
	fail     map[string]error // 연산 이름 → 주입할 오류
	counts   map[string]int

	// onLock은 Members.Lock이 행을 읽기 직전에 실행한다(동시 변경 흉내).
	onLock      func(w *rsWorld, id uuid.UUID)
	dummyCalls  int
	verifyCalls int
}

func newRsWorld() *rsWorld {
	return &rsWorld{
		members: map[uuid.UUID]domain.Member{}, links: map[uuid.UUID]app.LinkRecord{},
		failures: map[string]app.FailureCount{}, fail: map[string]error{}, counts: map[string]int{},
	}
}

type rsSnapshot struct {
	members  map[uuid.UUID]domain.Member
	links    map[uuid.UUID]app.LinkRecord
	failures map[string]app.FailureCount
	recs     []rsRec
	jobs     []rsJob
}

func (w *rsWorld) snapshot() rsSnapshot {
	return rsSnapshot{cloneMap(w.members), cloneMap(w.links), cloneMap(w.failures), slices.Clone(w.recs), slices.Clone(w.jobs)}
}

func (w *rsWorld) restore(s rsSnapshot) {
	w.members, w.links, w.failures, w.recs, w.jobs = s.members, s.links, s.failures, s.recs, s.jobs
}

// op는 포트 연산 진입점이다. 트랜잭션 밖 호출(DEP-05)과 주입된 오류를 알리고 호출 순서를 기록한다.
func (w *rsWorld) op(name string) error {
	w.ops = append(w.ops, name)
	if !w.inTx {
		return fmt.Errorf("%s called outside a transaction", name)
	}
	w.counts[name]++
	// "이름#N"은 N번째 호출만 실패시킨다.
	if err := w.fail[fmt.Sprintf("%s#%d", name, w.counts[name])]; err != nil {
		return err
	}
	return w.fail[name]
}

type rsTx struct {
	w     *rsWorld
	calls int
}

func (t *rsTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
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

type rsMembers struct {
	app.Members
	w *rsWorld
}

func (f rsMembers) ByLoginID(_ context.Context, id domain.LoginID) (domain.Member, error) {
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

func (f rsMembers) Lock(_ context.Context, id uuid.UUID) (domain.Member, error) {
	if err := f.w.op("members.lock"); err != nil {
		return domain.Member{}, err
	}
	if f.w.onLock != nil {
		f.w.onLock(f.w, id)
	}
	m, ok := f.w.members[id]
	if !ok {
		return domain.Member{}, app.ErrNotFound
	}
	return m, nil
}

func (f rsMembers) LockActiveByEmail(_ context.Context, e domain.Email) (domain.Member, error) {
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

type rsLinks struct {
	app.Links
	w *rsWorld
}

func (f rsLinks) Create(_ context.Context, rec app.LinkRecord) (app.LinkRecord, error) {
	if err := f.w.op("links.create"); err != nil {
		return app.LinkRecord{}, err
	}
	f.w.links[rec.ID] = rec
	return rec, nil
}

func (f rsLinks) SupersedeCurrent(_ context.Context, memberID uuid.UUID, p domain.LinkPurpose, now time.Time) (int64, error) {
	if err := f.w.op("links.supersede"); err != nil {
		return 0, err
	}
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

type rsMailRecords struct {
	app.MailRecords
	w *rsWorld
}

func (f rsMailRecords) CountRecent(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) (int, error) {
	if err := f.w.op("records.count"); err != nil {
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

func (f rsMailRecords) OldestRecent(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) (time.Time, error) {
	if err := f.w.op("records.oldest"); err != nil {
		return time.Time{}, err
	}
	var oldest time.Time
	for _, r := range f.w.recs {
		if r.member == id && r.kind == kind && r.at.After(now.Add(-time.Hour)) && (oldest.IsZero() || r.at.Before(oldest)) {
			oldest = r.at
		}
	}
	if oldest.IsZero() {
		return time.Time{}, app.ErrNotFound
	}
	return oldest, nil
}

func (f rsMailRecords) Record(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) error {
	if err := f.w.op("records.record"); err != nil {
		return err
	}
	f.w.recs = append(f.w.recs, rsRec{id, kind, now})
	return nil
}

type rsFailures struct {
	app.LoginFailures
	w *rsWorld
}

func (f rsFailures) Get(_ context.Context, id domain.LoginID) (app.FailureCount, error) {
	if err := f.w.op("failures.get"); err != nil {
		return app.FailureCount{}, err
	}
	fc, ok := f.w.failures[id.String()]
	if !ok {
		return app.FailureCount{}, app.ErrNotFound
	}
	return fc, nil
}

func (f rsFailures) Record(_ context.Context, id domain.LoginID, now time.Time) (app.FailureCount, error) {
	if err := f.w.op("failures.record"); err != nil {
		return app.FailureCount{}, err
	}
	fc := f.w.failures[id.String()]
	if fc.Count == 0 || !fc.LastFailedAt.Add(app.LoginLockDuration).After(now) {
		fc.Count = 0
	}
	fc.Count++
	fc.LastFailedAt = now
	f.w.failures[id.String()] = fc
	return fc, nil
}

func (f rsFailures) Clear(_ context.Context, id domain.LoginID) error {
	if err := f.w.op("failures.clear"); err != nil {
		return err
	}
	delete(f.w.failures, id.String())
	return nil
}

type rsMail struct{ w *rsWorld }

func (f rsMail) EnqueueMail(_ context.Context, kind app.MailKind, recordID uuid.UUID, to string) error {
	if err := f.w.op("mail.enqueue"); err != nil {
		return err
	}
	f.w.jobs = append(f.w.jobs, rsJob{kind, recordID, to})
	return nil
}

// rsHasher는 해시를 "h(비밀번호)"로 표기한다.
type rsHasher struct{ w *rsWorld }

func rsHash(pw string) string { return "h(" + pw + ")" }

func (h rsHasher) Verify(_ context.Context, password, encoded string) (ok, needsRehash bool, err error) {
	h.w.verifyCalls++
	if err := h.w.fail["hasher.verify"]; err != nil {
		return false, false, err
	}
	return encoded == rsHash(password), false, nil
}

func (h rsHasher) VerifyDummy(context.Context, string) { h.w.dummyCalls++ }

type rsEnv struct {
	w   *rsWorld
	tx  *rsTx
	clk *clock.Fixed
	svc *app.Resend
}

func newRsEnv() *rsEnv {
	w := newRsWorld()
	e := &rsEnv{w: w, tx: &rsTx{w: w}, clk: clock.NewFixed(rsNow)}
	e.svc = app.NewResend(app.ResendDeps{
		Tx: e.tx, Members: rsMembers{w: w}, Links: rsLinks{w: w}, MailRecords: rsMailRecords{w: w},
		LoginFailures: rsFailures{w: w}, Hasher: rsHasher{w: w}, Mail: rsMail{w: w}, Clock: e.clk,
	})
	return e
}

// seed는 회원을 상태와 가입 시각을 지정해 넣는다. 탈퇴 회원은 해시·이메일이 없다(BR-07).
func (e *rsEnv) seed(loginID, email string, status domain.MemberStatus, registered time.Time) domain.Member {
	id, err := domain.NewLoginID(loginID)
	if err != nil {
		panic(err)
	}
	m := domain.Member{ID: uuid.NewV7(), LoginID: id, Status: status, RegisteredAt: registered, TimeZone: "UTC"}
	if status != domain.StatusWithdrawn {
		m.Email, _ = domain.NewEmail(email)
		m.PasswordHash = rsHash(rsPass)
	}
	e.w.members[m.ID] = m
	return m
}

// pending은 방금 가입한 인증 대기 회원이다.
func (e *rsEnv) pending(loginID, email string) domain.Member {
	return e.seed(loginID, email, domain.StatusPendingVerification, rsNow.Add(-time.Hour))
}

// issueLink는 가입 인증 링크 레코드를 만들고 값의 해시를 기록한다(워커가 하는 일, BE-12).
func (e *rsEnv) issueLink(memberID uuid.UUID, token string, issuedAt time.Time) uuid.UUID {
	link, err := domain.NewLink(domain.LinkSignupVerification, domain.Email{}, issuedAt)
	if err != nil {
		panic(err)
	}
	rec := app.LinkRecord{ID: uuid.NewV7(), MemberID: memberID, TokenHash: auth.HashSecret(token), Link: link}
	e.w.links[rec.ID] = rec
	return rec.ID
}

func (e *rsEnv) resend(loginID, pw string) (app.ResendResult, error) {
	return e.svc.ResendSignupVerification(context.Background(), loginID, pw)
}

// addRecs는 회원의 발송 기록을 now - age 시각으로 n건 넣는다.
func (e *rsEnv) addRecs(memberID uuid.UUID, kind app.MailKind, n int, age time.Duration) {
	for range n {
		e.w.recs = append(e.w.recs, rsRec{memberID, kind, rsNow.Add(-age)})
	}
}

func (e *rsEnv) countRecs(memberID uuid.UUID, kind app.MailKind) int {
	n := 0
	for _, r := range e.w.recs {
		if r.member == memberID && r.kind == kind {
			n++
		}
	}
	return n
}

func (e *rsEnv) linksOf(memberID uuid.UUID) []app.LinkRecord {
	var out []app.LinkRecord
	for _, l := range e.w.links {
		if l.MemberID == memberID {
			out = append(out, l)
		}
	}
	return out
}

func rsWantCode(t *testing.T, label string, err error, code, kind string) {
	t.Helper()
	var coded interface {
		Code() string
		Kind() string
	}
	if !errors.As(err, &coded) || coded.Code() != code || coded.Kind() != kind {
		t.Errorf("%s: 오류 = %v, 기대 %s(%s)", label, err, code, kind)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 1: 이전 링크 대체(AC-68, BR-09, Q-101)
// ---------------------------------------------------------------------

func TestResendSignupVerification_AC68_BR09_SupersedesPreviousLinkAndIssuesNewRecord(t *testing.T) {
	e := newRsEnv()
	m := e.pending("resend01", "Doyun@Example.com")
	oldID := e.issueLink(m.ID, "l1-token", rsNow.Add(-30*time.Minute))
	otherPurpose, _ := domain.NewLink(domain.LinkPasswordReset, domain.Email{}, rsNow)
	otherID := uuid.NewV7()
	e.w.links[otherID] = app.LinkRecord{ID: otherID, MemberID: m.ID, Link: otherPurpose}
	e.w.ops = nil

	res, err := e.resend("resend01", rsPass)
	if err != nil {
		t.Fatalf("ResendSignupVerification: %v", err)
	}
	if res.Email != "Doyun@Example.com" { // Q-115: 입력한 표기 그대로
		t.Errorf("Email = %q", res.Email)
	}
	// L1은 대체돼 더 쓸 수 없다. 다른 용도 링크는 그대로다.
	if got := e.w.links[oldID]; got.SupersededAt == nil || !got.SupersededAt.Equal(rsNow) || got.Check(rsNow) == nil {
		t.Errorf("이전 링크가 대체되지 않았다: %+v", got)
	}
	if e.w.links[otherID].SupersededAt != nil {
		t.Error("다른 용도 링크까지 대체했다")
	}
	// 새 링크 레코드는 값(해시) 없이 만들어지고 인증 메일 작업이 그것을 가리킨다.
	if len(e.w.jobs) != 1 || e.w.jobs[0].kind != app.MailSignupVerification || e.w.jobs[0].to != "Doyun@Example.com" {
		t.Fatalf("작업 = %+v", e.w.jobs)
	}
	fresh, ok := e.w.links[e.w.jobs[0].recordID]
	if !ok || fresh.MemberID != m.ID || fresh.Purpose != domain.LinkSignupVerification || fresh.TokenHash != nil ||
		fresh.Check(rsNow) != nil || !fresh.ExpiresAt.Equal(rsNow.Add(domain.VerificationLinkTTL)) {
		t.Errorf("새 링크 레코드 = %+v", fresh)
	}
	if e.countRecs(m.ID, app.MailSignupResend) != 1 || len(e.w.recs) != 1 {
		t.Errorf("기록 = %+v, 기대 SIGNUP_RESEND 1건", e.w.recs)
	}
	// 잠금 순서(데이터 모델 9장): 자기 행 → 기록 개수 → 링크 대체 → 기록 → 받는 계정 → 새 링크 → 작업.
	want := []string{
		"failures.get", "members.byLoginID", "failures.clear", "members.lock", "records.count",
		"links.supersede", "records.record", "members.lockActiveByEmail", "links.create", "mail.enqueue",
	}
	if !slices.Equal(e.w.ops, want) {
		t.Errorf("연산 순서 = %v\n기대 %v", e.w.ops, want)
	}
	if e.tx.calls != 1 {
		t.Errorf("트랜잭션 수 = %d, 기대 1", e.tx.calls)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 2: 가입당 60분 3회 한도(AC-68, AC-85, Q-110)
// ---------------------------------------------------------------------

func TestResendSignupVerification_AC68_AC85_Q110_FourthRequestIsLimitedWithoutMailJob(t *testing.T) {
	for _, tc := range []struct {
		name  string
		taken bool // 주소를 쓰는 활성 회원이 있다
	}{{"주소 미사용", false}, {"주소 사용 중", true}} {
		t.Run(tc.name, func(t *testing.T) {
			e := newRsEnv()
			m := e.pending("resend01", "doyun@example.com")
			var holder domain.Member
			if tc.taken {
				holder = e.seed("holder01", "Doyun@example.com", domain.StatusActive, rsNow.Add(-48*time.Hour))
			}
			for i := 1; i <= 3; i++ {
				if _, err := e.resend("resend01", rsPass); err != nil {
					t.Fatalf("%d번째 요청: %v", i, err)
				}
			}
			if len(e.w.jobs) != 3 || e.countRecs(m.ID, app.MailSignupResend) != 3 {
				t.Fatalf("세 번째까지 작업 %d건, 기록 %d건", len(e.w.jobs), e.countRecs(m.ID, app.MailSignupResend))
			}
			jobsBefore, recsBefore := slices.Clone(e.w.jobs), slices.Clone(e.w.recs)
			linksBefore := cloneMap(e.w.links)
			e.w.ops = nil

			res, err := e.resend("resend01", rsPass)
			if err == nil {
				t.Fatalf("네 번째 요청이 성공했다: %+v", res)
			}
			rsWantCode(t, "네 번째", err, "EMAIL_REQUEST_LIMITED", "rate_limited")
			var limited app.EmailRequestLimitedError
			if !errors.As(err, &limited) || limited.RetryAfter() != app.MailRequestWindow {
				t.Errorf("RetryAfter = %v", err)
			}
			if !slices.Equal(jobsBefore, e.w.jobs) || !slices.Equal(recsBefore, e.w.recs) {
				t.Error("한도 초과가 작업·기록을 남겼다")
			}
			if len(linksBefore) != len(e.w.links) {
				t.Error("한도 초과가 링크 레코드를 만들었다")
			}
			for id, l := range linksBefore {
				if e.w.links[id].SupersededAt != l.SupersededAt {
					t.Error("한도 초과가 마지막 링크를 대체했다(받은 링크가 죽는다)")
				}
			}
			// 같은 시점에 걸린다: 한도 판정은 주소 사용 여부를 보기 전이다.
			if slices.Contains(e.w.ops, "members.lockActiveByEmail") || slices.Contains(e.w.ops, "links.supersede") {
				t.Errorf("한도 초과 뒤 일을 했다: %v", e.w.ops)
			}
			if tc.taken && e.countRecs(holder.ID, app.MailEmailInUseNotice) != 3 {
				t.Errorf("받는 계정 안내 기록 = %d, 기대 3", e.countRecs(holder.ID, app.MailEmailInUseNotice))
			}
		})
	}
}

func TestResendSignupVerification_Q110_WindowBoundaryAndScope(t *testing.T) {
	tests := []struct {
		name    string
		kind    app.MailKind
		n       int
		age     time.Duration
		limited bool
	}{
		{"SIGNUP_RESEND 2건은 한도 안", app.MailSignupResend, 2, 10 * time.Minute, false},
		{"SIGNUP_RESEND 3건은 한도", app.MailSignupResend, 3, 10 * time.Minute, true},
		{"3건이 59분 59초 전이면 구간 안", app.MailSignupResend, 3, time.Hour - time.Second, true},
		{"3건이 정확히 60분 전이면 구간 밖", app.MailSignupResend, 3, time.Hour, false},
		{"가입 시 SIGNUP_VERIFICATION 기록은 세지 않는다", app.MailSignupVerification, 3, time.Minute, false},
		{"EMAIL_IN_USE_NOTICE 기록은 세지 않는다", app.MailEmailInUseNotice, 3, time.Minute, false},
		{"PASSWORD_RESET 기록은 세지 않는다", app.MailPasswordReset, 3, time.Minute, false},
	}
	for _, free := range []bool{true, false} {
		for _, tc := range tests {
			t.Run(fmt.Sprintf("미사용=%v/%s", free, tc.name), func(t *testing.T) {
				e := newRsEnv()
				m := e.pending("resend01", "doyun@example.com")
				if !free {
					e.seed("holder01", "doyun@example.com", domain.StatusActive, rsNow.Add(-48*time.Hour))
				}
				e.addRecs(m.ID, tc.kind, tc.n, tc.age)
				// 다른 가입의 기록은 세지 않는다.
				e.addRecs(uuid.NewV7(), app.MailSignupResend, 5, time.Minute)

				_, err := e.resend("resend01", rsPass)
				if tc.limited {
					rsWantCode(t, "한도", err, "EMAIL_REQUEST_LIMITED", "rate_limited")
					return
				}
				if err != nil {
					t.Fatalf("한도 밖인데 실패: %v", err)
				}
				if len(e.w.jobs) != 1 {
					t.Errorf("작업 = %+v", e.w.jobs)
				}
			})
		}
	}
}

// ---------------------------------------------------------------------
// 완료 조건 3: 그 시점의 주소 사용 여부(AC-85, BR-54, Q-108)
// ---------------------------------------------------------------------

func TestResendSignupVerification_AC85_Q108_AddressInUseSendsNoticeWithoutNewLink(t *testing.T) {
	e := newRsEnv()
	m := e.pending("resend01", "doyun@example.com")
	holder := e.seed("holder01", "Doyun@Example.com", domain.StatusActive, rsNow.Add(-48*time.Hour))
	oldID := e.issueLink(m.ID, "l1-token", rsNow.Add(-time.Hour))
	e.w.ops = nil

	res, err := e.resend("resend01", rsPass)
	if err != nil {
		t.Fatal(err)
	}
	if res.Email != "doyun@example.com" {
		t.Errorf("응답은 사용 여부와 무관하게 그 가입에 입력한 이메일이다: %q", res.Email)
	}
	// 안내 메일 작업은 가입 회원 ID를 가리키고 새 링크 레코드는 없다. 이전 링크는 대체된다(Q-108).
	if len(e.w.jobs) != 1 || e.w.jobs[0].kind != app.MailEmailInUseNotice ||
		e.w.jobs[0].recordID != m.ID || e.w.jobs[0].to != "doyun@example.com" {
		t.Fatalf("작업 = %+v", e.w.jobs)
	}
	if ls := e.linksOf(m.ID); len(ls) != 1 || ls[0].ID != oldID || ls[0].SupersededAt == nil {
		t.Errorf("링크 = %+v, 기대 이전 링크 하나가 대체됨", ls)
	}
	// 기록: 가입의 SIGNUP_RESEND 1건, 받는 계정의 EMAIL_IN_USE_NOTICE 1건.
	if e.countRecs(m.ID, app.MailSignupResend) != 1 || e.countRecs(holder.ID, app.MailEmailInUseNotice) != 1 || len(e.w.recs) != 2 {
		t.Errorf("기록 = %+v", e.w.recs)
	}
}

func TestResendSignupVerification_Q110_NoticeLimitPerReceivingAccountKeepsResponse(t *testing.T) {
	e := newRsEnv()
	m := e.pending("resend01", "doyun@example.com")
	holder := e.seed("holder01", "doyun@example.com", domain.StatusActive, rsNow.Add(-48*time.Hour))
	e.addRecs(holder.ID, app.MailEmailInUseNotice, app.MailRequestLimit, 5*time.Minute)

	res, err := e.resend("resend01", rsPass)
	if err != nil {
		t.Fatalf("받는 계정 한도는 응답을 바꾸지 않는다: %v", err)
	}
	if res.Email != "doyun@example.com" || len(e.w.jobs) != 0 {
		t.Errorf("응답 %+v, 작업 %+v", res, e.w.jobs)
	}
	// 가입당 한도에는 센다(안내 메일 미발송도 1회, 데이터 모델 7.4절).
	if e.countRecs(m.ID, app.MailSignupResend) != 1 || e.countRecs(holder.ID, app.MailEmailInUseNotice) != app.MailRequestLimit {
		t.Errorf("기록 = %+v", e.w.recs)
	}
}

func TestResendSignupVerification_AC85_Q108_FreedAddressGetsVerificationMailOnNextResend(t *testing.T) {
	tests := []struct {
		name  string
		free  func(e *rsEnv, holder domain.Member)
		email string
	}{
		{"점유 회원 탈퇴", func(e *rsEnv, holder domain.Member) {
			e.w.members[holder.ID] = domain.Member{
				ID: holder.ID, LoginID: holder.LoginID, Status: domain.StatusWithdrawn, WithdrawnAt: rsNow,
			}
		}, "doyun@example.com"},
		{"점유 회원 이메일 변경", func(e *rsEnv, holder domain.Member) {
			holder.Email, _ = domain.NewEmail("changed@example.com")
			e.w.members[holder.ID] = holder
		}, "doyun@example.com"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newRsEnv()
			m := e.pending("resend01", tc.email)
			holder := e.seed("holder01", tc.email, domain.StatusActive, rsNow.Add(-48*time.Hour))

			// 사용 중일 때는 안내 메일이다.
			if _, err := e.resend("resend01", rsPass); err != nil {
				t.Fatal(err)
			}
			if len(e.w.jobs) != 1 || e.w.jobs[0].kind != app.MailEmailInUseNotice {
				t.Fatalf("첫 요청 작업 = %+v", e.w.jobs)
			}
			// 주소가 비면 다음 다시 보내기는 인증 메일 작업이다.
			tc.free(e, holder)
			e.w.jobs = nil
			if _, err := e.resend("resend01", rsPass); err != nil {
				t.Fatal(err)
			}
			if len(e.w.jobs) != 1 || e.w.jobs[0].kind != app.MailSignupVerification || e.w.jobs[0].to != tc.email {
				t.Fatalf("둘째 요청 작업 = %+v", e.w.jobs)
			}
			rec, ok := e.w.links[e.w.jobs[0].recordID]
			if !ok || rec.MemberID != m.ID || rec.Check(rsNow) != nil {
				t.Errorf("인증 메일 작업의 링크 레코드 = %+v", rec)
			}
		})
	}
}

func TestResendSignupVerification_BR08_EmailKeyIgnoresAsciiCaseOnly(t *testing.T) {
	e := newRsEnv()
	e.pending("resend01", "  tAKEN@example.COM ")
	e.seed("holder01", "Taken@Example.com", domain.StatusActive, rsNow.Add(-48*time.Hour))
	res, err := e.resend("resend01", rsPass)
	if err != nil {
		t.Fatal(err)
	}
	if res.Email != "tAKEN@example.COM" {
		t.Errorf("Email = %q", res.Email)
	}
	if len(e.w.jobs) != 1 || e.w.jobs[0].kind != app.MailEmailInUseNotice {
		t.Errorf("대소문자만 다른 주소는 사용 중이다: %+v", e.w.jobs)
	}
	// 다른 인증 대기 가입이 같은 이메일을 가져도 선점이 아니다.
	e2 := newRsEnv()
	e2.pending("resend01", "same@example.com")
	e2.pending("resend02", "same@example.com")
	if _, err := e2.resend("resend01", rsPass); err != nil {
		t.Fatal(err)
	}
	if len(e2.w.jobs) != 1 || e2.w.jobs[0].kind != app.MailSignupVerification {
		t.Errorf("인증 대기 이메일은 인증 메일 분기: %+v", e2.w.jobs)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 4: 자격 증명·잠금·상태(Q-208, Q-209, NFR-22)
// ---------------------------------------------------------------------

func TestResendSignupVerification_Q208_AllCredentialFailuresAreOneErrorAndCountAsLoginFailures(t *testing.T) {
	ttl := domain.UnverifiedRegistrationTTL
	tests := []struct {
		name    string
		setup   func(e *rsEnv)
		loginID string
		pw      string
		dummy   bool // 더미 해시 검증으로 시간을 맞추는 경로
	}{
		{"비밀번호 틀림", func(e *rsEnv) { e.pending("resend01", "a@example.com") }, "resend01", rsOther, false},
		{"없는 식별자", func(e *rsEnv) {}, "nobody01", rsPass, true},
		{"탈퇴 회원", func(e *rsEnv) {
			e.seed("resend01", "", domain.StatusWithdrawn, rsNow.Add(-ttl-time.Hour))
		}, "resend01", rsPass, true},
		{"가입 기한(168시간) 정각", func(e *rsEnv) {
			e.seed("resend01", "a@example.com", domain.StatusPendingVerification, rsNow.Add(-ttl))
		}, "resend01", rsPass, true},
		{"가입 기한 1초 후", func(e *rsEnv) {
			e.seed("resend01", "a@example.com", domain.StatusPendingVerification, rsNow.Add(-ttl-time.Second))
		}, "resend01", rsPass, true},
		{"형식이 틀린 식별자(계수 없음)", func(e *rsEnv) {}, "bad id!", rsPass, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newRsEnv()
			tc.setup(e)
			before := e.w.snapshot()
			_, err := e.resend(tc.loginID, tc.pw)
			if !errors.Is(err, app.ErrInvalidCredentials) {
				t.Fatalf("오류 = %v, 기대 INVALID_CREDENTIALS", err)
			}
			rsWantCode(t, "코드", err, "INVALID_CREDENTIALS", "unauthenticated")
			if tc.dummy != (e.w.dummyCalls == 1) {
				t.Errorf("더미 검증 %d회, 기대 %v", e.w.dummyCalls, tc.dummy)
			}
			// 메일 작업·기록·링크는 없고, 실패는 로그인과 같은 계수로 센다(형식이 틀린 식별자는 세지 않는다).
			if len(e.w.jobs) != 0 || len(e.w.recs) != 0 || len(e.w.links) != len(before.links) {
				t.Errorf("실패한 요청이 일을 했다: jobs=%+v recs=%+v", e.w.jobs, e.w.recs)
			}
			wantCount := 1
			if tc.loginID == "bad id!" {
				wantCount = 0
			}
			if got := e.w.failures[tc.loginID].Count; got != wantCount {
				t.Errorf("실패 계수 = %d, 기대 %d", got, wantCount)
			}
		})
	}
}

func TestResendSignupVerification_Q209_NFR22_LockSharedWithLoginAndCheckedBeforePassword(t *testing.T) {
	e := newRsEnv()
	e.pending("resend01", "a@example.com")
	// 로그인에서 쌓인 실패 5회와 같은 행이다(키는 입력한 식별자 문자열).
	e.w.failures["resend01"] = app.FailureCount{Count: app.LoginFailureLimit, LastFailedAt: rsNow.Add(-5 * time.Minute)}

	// 올바른 비밀번호여도 잠금이면 429 LOGIN_LOCKED다. 비밀번호는 확인하지 않는다.
	_, err := e.resend("resend01", rsPass)
	rsWantCode(t, "잠금", err, "LOGIN_LOCKED", "rate_limited")
	var locked app.LoginLockedError
	if !errors.As(err, &locked) || locked.After != 10*time.Minute {
		t.Errorf("남은 시간 = %+v, 기대 10분", err)
	}
	if e.w.verifyCalls != 0 || e.w.dummyCalls != 0 || len(e.w.jobs) != 0 || e.w.failures["resend01"].Count != app.LoginFailureLimit {
		t.Errorf("잠금 중 요청이 계수·메일을 건드렸다: verify=%d jobs=%d", e.w.verifyCalls, len(e.w.jobs))
	}
	// 없는 식별자도 같은 잠금이다.
	e.w.failures["ghost001"] = app.FailureCount{Count: 7, LastFailedAt: rsNow.Add(-time.Minute)}
	_, err = e.resend("ghost001", rsPass)
	rsWantCode(t, "없는 식별자 잠금", err, "LOGIN_LOCKED", "rate_limited")

	// 마지막 실패 15분 뒤에는 풀린다.
	e.clk.Set(rsNow.Add(10 * time.Minute))
	if _, err := e.resend("resend01", rsPass); err != nil {
		t.Fatalf("잠금 해제 뒤: %v", err)
	}
	if _, left := e.w.failures["resend01"]; left {
		t.Error("올바른 비밀번호가 실패 계수를 지우지 않았다")
	}
}

func TestResendSignupVerification_Q208_FifthWrongPasswordLocksLoginToo(t *testing.T) {
	e := newRsEnv()
	e.pending("resend01", "a@example.com")
	for i := 1; i <= app.LoginFailureLimit; i++ {
		if _, err := e.resend("resend01", rsOther); !errors.Is(err, app.ErrInvalidCredentials) {
			t.Fatalf("%d번째 = %v", i, err)
		}
	}
	_, err := e.resend("resend01", rsPass)
	rsWantCode(t, "여섯 번째", err, "LOGIN_LOCKED", "rate_limited")
	if len(e.w.jobs) != 0 {
		t.Error("잠금 중 메일 작업이 등록됐다")
	}
}

func TestResendSignupVerification_Q162_Q208_ActiveMemberWithCorrectPasswordIsAlreadyVerified(t *testing.T) {
	e := newRsEnv()
	e.seed("active01", "a@example.com", domain.StatusActive, rsNow.Add(-24*time.Hour))
	e.w.failures["active01"] = app.FailureCount{Count: 2, LastFailedAt: rsNow.Add(-time.Minute)}

	_, err := e.resend("active01", rsPass)
	if !errors.Is(err, domain.ErrAlreadyVerified) {
		t.Fatalf("오류 = %v, 기대 ALREADY_VERIFIED", err)
	}
	rsWantCode(t, "활성", err, "ALREADY_VERIFIED", "conflict")
	if len(e.w.jobs) != 0 || len(e.w.recs) != 0 || len(e.w.links) != 0 {
		t.Errorf("활성 회원 요청이 일을 했다: %+v %+v", e.w.jobs, e.w.recs)
	}
	// 올바른 비밀번호는 실패 계수를 지운다(로그인과 같다). 틀린 비밀번호는 활성이어도 INVALID_CREDENTIALS다(상태를 알리지 않는다).
	if _, left := e.w.failures["active01"]; left {
		t.Error("올바른 비밀번호가 계수를 지우지 않았다")
	}
	if _, err := e.resend("active01", rsOther); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Errorf("활성 회원 + 틀린 비밀번호 = %v, 기대 INVALID_CREDENTIALS", err)
	}
}

func TestResendSignupVerification_EP11_RequiredFieldsBeforeAnyWork(t *testing.T) {
	tests := []struct {
		name     string
		id, pw   string
		wantErrs []string
	}{
		{"둘 다 빈 값", "", "", []string{domain.FieldLoginID, domain.FieldPassword}},
		{"공백뿐인 식별자", "   ", rsPass, []string{domain.FieldLoginID}},
		{"빈 비밀번호", "resend01", "", []string{domain.FieldPassword}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newRsEnv()
			e.pending("resend01", "a@example.com")
			_, err := e.resend(tc.id, tc.pw)
			var got []string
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
					if fe.Code() != domain.CodeRequired {
						t.Errorf("필드 %s 코드 = %s", fe.Field(), fe.Code())
					}
					got = append(got, fe.Field())
				}
			}
			walk(err)
			slices.Sort(got)
			want := slices.Clone(tc.wantErrs)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("필드 오류 = %v, 기대 %v (%v)", got, want, err)
			}
			if e.tx.calls != 0 || len(e.w.ops) != 0 {
				t.Errorf("검증 실패 뒤 일을 했다: tx=%d ops=%v", e.tx.calls, e.w.ops)
			}
		})
	}
}

func TestResendSignupVerification_EP11_LoginIDIsTrimmedButPasswordIsNot(t *testing.T) {
	e := newRsEnv()
	e.pending("resend01", "a@example.com")
	if _, err := e.resend("  resend01 ", rsPass); err != nil {
		t.Errorf("식별자 앞뒤 공백은 제거한다: %v", err)
	}
	if _, err := e.resend("resend01", rsPass+" "); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Errorf("비밀번호는 그대로 비교한다: %v", err)
	}
}

// ---------------------------------------------------------------------
// 동시 변경과 인프라 오류(NFR-21)
// ---------------------------------------------------------------------

func TestResendSignupVerification_ConcurrentChangesAfterTheRowLock(t *testing.T) {
	t.Run("잠금 사이에 인증을 마쳤다", func(t *testing.T) {
		e := newRsEnv()
		m := e.pending("resend01", "a@example.com")
		e.w.onLock = func(w *rsWorld, id uuid.UUID) {
			x := w.members[id]
			x.Status, x.ActivatedAt = domain.StatusActive, rsNow
			w.members[id] = x
		}
		_, err := e.resend("resend01", rsPass)
		if !errors.Is(err, domain.ErrAlreadyVerified) {
			t.Fatalf("오류 = %v", err)
		}
		if len(e.w.jobs) != 0 || e.countRecs(m.ID, app.MailSignupResend) != 0 {
			t.Error("활성이 된 가입에 메일 작업을 등록했다")
		}
	})
	t.Run("잠금 사이에 정리 작업이 가입을 지웠다", func(t *testing.T) {
		e := newRsEnv()
		e.pending("resend01", "a@example.com")
		e.w.onLock = func(w *rsWorld, id uuid.UUID) { delete(w.members, id) }
		_, err := e.resend("resend01", rsPass)
		if !errors.Is(err, app.ErrInvalidCredentials) || len(e.w.jobs) != 0 {
			t.Errorf("오류 = %v, 작업 %d건", err, len(e.w.jobs))
		}
	})
	t.Run("잠금 사이에 가입 기한이 지났다", func(t *testing.T) {
		e := newRsEnv()
		e.pending("resend01", "a@example.com")
		e.w.onLock = func(w *rsWorld, id uuid.UUID) {
			x := w.members[id]
			x.RegisteredAt = rsNow.Add(-domain.UnverifiedRegistrationTTL)
			w.members[id] = x
		}
		_, err := e.resend("resend01", rsPass)
		if !errors.Is(err, app.ErrInvalidCredentials) || len(e.w.jobs) != 0 {
			t.Errorf("오류 = %v, 작업 %d건", err, len(e.w.jobs))
		}
	})
}

func TestResendSignupVerification_NFR21_InfrastructureFailuresRollBackEverything(t *testing.T) {
	ops := []string{
		"failures.get", "members.byLoginID", "hasher.verify", "failures.clear", "members.lock", "records.count",
		"links.supersede", "records.record", "members.lockActiveByEmail", "links.create", "mail.enqueue",
	}
	for _, op := range ops {
		t.Run("미사용 분기 "+op, func(t *testing.T) {
			e := newRsEnv()
			m := e.pending("resend01", "a@example.com")
			e.issueLink(m.ID, "l1", rsNow.Add(-time.Hour))
			e.w.fail[op] = errRs
			before := e.w.snapshot()
			_, err := e.resend("resend01", rsPass)
			if !errors.Is(err, errRs) || errors.Is(err, app.ErrInvalidCredentials) {
				t.Fatalf("오류 = %v", err)
			}
			if len(e.w.jobs) != 0 || len(e.w.recs) != 0 || len(e.w.links) != len(before.links) {
				t.Errorf("롤백되지 않았다: %+v %+v", e.w.jobs, e.w.recs)
			}
			for _, l := range e.w.links {
				if l.SupersededAt != nil {
					t.Error("링크 대체가 되돌아가지 않았다")
				}
			}
		})
	}
	// 두 번째 호출은 받는 계정 한도 조회·안내 기록이다.
	for _, op := range []string{"records.count#2", "mail.enqueue", "records.record#2"} {
		t.Run("사용 중 분기 "+op, func(t *testing.T) {
			e := newRsEnv()
			e.pending("resend01", "a@example.com")
			e.seed("holder01", "a@example.com", domain.StatusActive, rsNow.Add(-48*time.Hour))
			e.w.fail[op] = errRs
			_, err := e.resend("resend01", rsPass)
			if !errors.Is(err, errRs) {
				t.Fatalf("오류 = %v", err)
			}
			if len(e.w.jobs) != 0 || len(e.w.recs) != 0 {
				t.Errorf("롤백되지 않았다: %+v %+v", e.w.jobs, e.w.recs)
			}
		})
	}
}

func TestResendSignupVerification_NFR21_FailureCountsCommitEvenWhenTheRequestFails(t *testing.T) {
	// 실패 계수는 오류를 돌려줘도 커밋돼야 한다(롤백 가짜에서 계수가 남는지 본다).
	e := newRsEnv()
	e.pending("resend01", "a@example.com")
	if _, err := e.resend("resend01", rsOther); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatal(err)
	}
	if e.w.failures["resend01"].Count != 1 {
		t.Errorf("실패 계수 = %+v", e.w.failures["resend01"])
	}
	// 한도 초과 요청에서도 계수 삭제(올바른 비밀번호)는 커밋된다.
	e.addRecs(e.pendingID("resend01"), app.MailSignupResend, 3, time.Minute)
	if _, err := e.resend("resend01", rsPass); err == nil {
		t.Fatal("한도 초과여야 한다")
	}
	if _, left := e.w.failures["resend01"]; left {
		t.Error("한도 초과 요청이 계수 삭제를 되돌렸다")
	}
}

func (e *rsEnv) pendingID(loginID string) uuid.UUID {
	for _, m := range e.w.members {
		if m.LoginID.String() == loginID {
			return m.ID
		}
	}
	panic("no member " + loginID)
}

func TestNewResend_PR07_DefaultsAndInjectsIDGenerator(t *testing.T) {
	e := newRsEnv()
	e.pending("resend01", "a@example.com")
	if _, err := e.resend("resend01", rsPass); err != nil {
		t.Fatal(err)
	}
	if id := e.w.jobs[0].recordID; id == uuid.Nil() {
		t.Error("기본 ID 생성기가 빈 ID를 만들었다")
	}

	w := newRsWorld()
	fixed := uuid.NewV7()
	svc := app.NewResend(app.ResendDeps{
		Tx: &rsTx{w: w}, Members: rsMembers{w: w}, Links: rsLinks{w: w}, MailRecords: rsMailRecords{w: w},
		LoginFailures: rsFailures{w: w}, Hasher: rsHasher{w: w}, Mail: rsMail{w: w},
		Clock: clock.NewFixed(rsNow), NewID: func() uuid.UUID { return fixed },
	})
	id, _ := domain.NewLoginID("resend01")
	em, _ := domain.NewEmail("a@example.com")
	mid := uuid.NewV7()
	w.members[mid] = domain.Member{
		ID: mid, LoginID: id, Email: em, PasswordHash: rsHash(rsPass),
		Status: domain.StatusPendingVerification, RegisteredAt: rsNow,
	}
	if _, err := svc.ResendSignupVerification(context.Background(), "resend01", rsPass); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.links[fixed]; !ok {
		t.Error("주입한 NewID가 쓰이지 않았다")
	}
}

// Retry-After 계산(API 설계 2.9절): 창 안 가장 오래된 기록 + 60분 - 지금. 주소 사용 여부와 무관하다.
func TestResendSignupVerification_Q110_RetryAfterIsTimeUntilOldestRecordLeavesTheWindow(t *testing.T) {
	tests := []struct {
		name string
		ages []time.Duration // 기록 나이
		want time.Duration
	}{
		{"모두 방금", []time.Duration{0, 0, 0}, time.Hour},
		{"가장 오래된 기록이 10분 전", []time.Duration{10 * time.Minute, 5 * time.Minute, time.Minute}, 50 * time.Minute},
		{"가장 오래된 기록이 59분 59초 전", []time.Duration{time.Hour - time.Second, time.Minute, 0}, time.Second},
		{"창 밖 기록은 무시한다", []time.Duration{2 * time.Hour, 20 * time.Minute, 10 * time.Minute, 0}, 40 * time.Minute},
	}
	for _, taken := range []bool{false, true} {
		for _, tc := range tests {
			t.Run(fmt.Sprintf("사용중=%v/%s", taken, tc.name), func(t *testing.T) {
				e := newRsEnv()
				m := e.pending("resend01", "a@example.com")
				if taken {
					e.seed("holder01", "a@example.com", domain.StatusActive, rsNow.Add(-48*time.Hour))
				}
				for _, age := range tc.ages {
					e.addRecs(m.ID, app.MailSignupResend, 1, age)
				}
				_, err := e.resend("resend01", rsPass)
				var limited app.EmailRequestLimitedError
				if !errors.As(err, &limited) || limited.RetryAfter() != tc.want {
					t.Errorf("오류 = %v, RetryAfter 기대 %v", err, tc.want)
				}
			})
		}
	}
}

func TestResendSignupVerification_NFR21_OldestRecordLookupFailureIsInternalError(t *testing.T) {
	e := newRsEnv()
	m := e.pending("resend01", "a@example.com")
	e.addRecs(m.ID, app.MailSignupResend, 3, time.Minute)
	e.w.fail["records.oldest"] = errRs
	if _, err := e.resend("resend01", rsPass); !errors.Is(err, errRs) {
		t.Errorf("오류 = %v", err)
	}
}
