package app_test

// 이메일 변경 요청(EP-23)과 변경 인증(EP-13) 유스케이스 단위 시험(BE-17, UC-23, TEST-01).
// 포트는 메모리 가짜이고, 트랜잭션 가짜는 오류가 나면 상태를 되돌린다(InTx 롤백과 같은 효과).
// 실제 DB 위의 같은 시나리오와 동시성은 emailchange_integration_test.go가 맡는다.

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
	ecNow   = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	errEc   = errors.New("fake failure")
	ecPass  = "Passw0rd123"
	ecWrong = "Wr0ngPassw0rd"
)

// ---------------------------------------------------------------------
// 가짜 포트
// ---------------------------------------------------------------------

type ecRec struct {
	member uuid.UUID
	kind   app.MailKind
	at     time.Time
}

type ecJob struct {
	kind     app.MailKind
	recordID uuid.UUID
	to       string
}

type ecWorld struct {
	members  map[uuid.UUID]domain.Member
	links    map[uuid.UUID]app.LinkRecord
	recheck  map[uuid.UUID]app.FailureCount
	recs     []ecRec
	jobs     []ecJob
	ops      []string
	inTx     bool
	fail     map[string]error
	counts   map[string]int
	verifies int
}

func newEcWorld() *ecWorld {
	return &ecWorld{
		members: map[uuid.UUID]domain.Member{}, links: map[uuid.UUID]app.LinkRecord{},
		recheck: map[uuid.UUID]app.FailureCount{}, fail: map[string]error{}, counts: map[string]int{},
	}
}

type ecSnapshot struct {
	members map[uuid.UUID]domain.Member
	links   map[uuid.UUID]app.LinkRecord
	recheck map[uuid.UUID]app.FailureCount
	recs    []ecRec
	jobs    []ecJob
}

func (w *ecWorld) snapshot() ecSnapshot {
	return ecSnapshot{cloneMap(w.members), cloneMap(w.links), cloneMap(w.recheck), slices.Clone(w.recs), slices.Clone(w.jobs)}
}

func (w *ecWorld) restore(s ecSnapshot) {
	w.members, w.links, w.recheck, w.recs, w.jobs = s.members, s.links, s.recheck, s.recs, s.jobs
}

// op는 포트 연산 진입점이다. 트랜잭션 밖 호출(DEP-05)과 주입된 오류를 알리고 호출 순서를 기록한다.
// "이름#N"은 N번째 호출만 실패시킨다.
func (w *ecWorld) op(name string) error {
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

type ecTx struct {
	w     *ecWorld
	calls int
}

func (t *ecTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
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

type ecMembers struct {
	app.Members
	w *ecWorld
}

func (f ecMembers) Lock(_ context.Context, id uuid.UUID) (domain.Member, error) {
	if err := f.w.op("members.lock"); err != nil {
		return domain.Member{}, err
	}
	m, ok := f.w.members[id]
	if !ok {
		return domain.Member{}, app.ErrNotFound
	}
	return m, nil
}

func (f ecMembers) LockActiveByEmail(_ context.Context, e domain.Email) (domain.Member, error) {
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

// ChangeEmail은 저장소와 같이 활성이 아니면 ErrNotUpdated, 다른 활성 회원과 겹치면 LINK_INVALID(제약 매핑)다.
func (f ecMembers) ChangeEmail(_ context.Context, id uuid.UUID, e domain.Email, _ time.Time) error {
	if err := f.w.op("members.changeEmail"); err != nil {
		return err
	}
	m, ok := f.w.members[id]
	if !ok || m.Status != domain.StatusActive {
		return app.ErrNotUpdated
	}
	for _, o := range f.w.members {
		if o.ID != id && o.Status == domain.StatusActive && o.Email.Key() == e.Key() {
			return domain.ErrLinkInvalid
		}
	}
	m.Email = e
	f.w.members[id] = m
	return nil
}

type ecLinks struct {
	app.Links
	w *ecWorld
}

func (f ecLinks) Create(_ context.Context, rec app.LinkRecord) (app.LinkRecord, error) {
	if err := f.w.op("links.create"); err != nil {
		return app.LinkRecord{}, err
	}
	f.w.links[rec.ID] = rec
	return rec, nil
}

func (f ecLinks) SupersedeCurrent(_ context.Context, memberID uuid.UUID, p domain.LinkPurpose, now time.Time) (int64, error) {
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

func (f ecLinks) find(hash []byte, p domain.LinkPurpose, now time.Time) (uuid.UUID, app.LinkRecord, bool) {
	for id, rec := range f.w.links {
		if rec.Purpose == p && auth.EqualHash(rec.TokenHash, hash) && rec.Check(now) == nil {
			return id, rec, true
		}
	}
	return uuid.UUID{}, app.LinkRecord{}, false
}

func (f ecLinks) FindValid(_ context.Context, hash []byte, p domain.LinkPurpose, now time.Time) (app.LinkRecord, error) {
	if err := f.w.op("links.findValid"); err != nil {
		return app.LinkRecord{}, err
	}
	if _, rec, ok := f.find(hash, p, now); ok {
		return rec, nil
	}
	return app.LinkRecord{}, app.ErrNotFound
}

func (f ecLinks) Use(_ context.Context, hash []byte, p domain.LinkPurpose, now time.Time) (app.LinkRecord, error) {
	if err := f.w.op("links.use"); err != nil {
		return app.LinkRecord{}, err
	}
	id, rec, ok := f.find(hash, p, now)
	if !ok {
		return app.LinkRecord{}, app.ErrNotFound
	}
	rec.UsedAt = &now
	f.w.links[id] = rec
	return rec, nil
}

type ecRecords struct {
	app.MailRecords
	w *ecWorld
}

func (f ecRecords) CountRecent(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) (int, error) {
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

func (f ecRecords) OldestRecent(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) (time.Time, error) {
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

func (f ecRecords) Record(_ context.Context, id uuid.UUID, kind app.MailKind, now time.Time) error {
	if err := f.w.op("records.record"); err != nil {
		return err
	}
	f.w.recs = append(f.w.recs, ecRec{id, kind, now})
	return nil
}

type ecRecheckFailures struct {
	app.RecheckFailures
	w *ecWorld
}

func (f ecRecheckFailures) Get(_ context.Context, id uuid.UUID) (app.FailureCount, error) {
	if err := f.w.op("recheck.get"); err != nil {
		return app.FailureCount{}, err
	}
	fc, ok := f.w.recheck[id]
	if !ok {
		return app.FailureCount{}, app.ErrNotFound
	}
	return fc, nil
}

func (f ecRecheckFailures) Record(_ context.Context, id uuid.UUID, now time.Time) (app.FailureCount, error) {
	if err := f.w.op("recheck.record"); err != nil {
		return app.FailureCount{}, err
	}
	fc := f.w.recheck[id]
	if fc.Count == 0 || !fc.LastFailedAt.Add(app.RecheckLockDuration).After(now) {
		fc.Count = 0
	}
	fc.Count++
	fc.LastFailedAt = now
	f.w.recheck[id] = fc
	return fc, nil
}

func (f ecRecheckFailures) Clear(_ context.Context, id uuid.UUID) error {
	if err := f.w.op("recheck.clear"); err != nil {
		return err
	}
	delete(f.w.recheck, id)
	return nil
}

type ecVerifier struct{ w *ecWorld }

func (v ecVerifier) Verify(_ context.Context, password, encoded string) (ok, needsRehash bool, err error) {
	v.w.verifies++
	if err := v.w.fail["verifier.verify"]; err != nil {
		return false, false, err
	}
	return encoded == "h("+password+")", false, nil
}

type ecMail struct{ w *ecWorld }

func (f ecMail) EnqueueMail(_ context.Context, kind app.MailKind, recordID uuid.UUID, to string) error {
	if err := f.w.op("mail.enqueue"); err != nil {
		return err
	}
	f.w.jobs = append(f.w.jobs, ecJob{kind, recordID, to})
	return nil
}

type ecSecrets struct{}

func (ecSecrets) Hash(s string) []byte { return auth.HashSecret(s) }

type ecEnv struct {
	w   *ecWorld
	tx  *ecTx
	clk *clock.Fixed
	svc *app.EmailChange
}

func newEcEnv() *ecEnv {
	w := newEcWorld()
	e := &ecEnv{w: w, tx: &ecTx{w: w}, clk: clock.NewFixed(ecNow)}
	e.svc = app.NewEmailChange(app.EmailChangeDeps{
		Tx: e.tx, Members: ecMembers{w: w}, Links: ecLinks{w: w}, MailRecords: ecRecords{w: w},
		Secrets: ecSecrets{}, Mail: ecMail{w: w}, Clock: e.clk,
		Recheck: app.NewRecheck(app.RecheckDeps{Failures: ecRecheckFailures{w: w}, Verifier: ecVerifier{w: w}, Clock: e.clk}),
	})
	return e
}

func (e *ecEnv) seed(loginID, email string, status domain.MemberStatus) domain.Member {
	id, err := domain.NewLoginID(loginID)
	if err != nil {
		panic(err)
	}
	m := domain.Member{ID: uuid.NewV7(), LoginID: id, Status: status, RegisteredAt: ecNow.Add(-time.Hour), TimeZone: "UTC"}
	if status != domain.StatusWithdrawn {
		m.Email, _ = domain.NewEmail(email)
		m.PasswordHash = "h(" + ecPass + ")"
	}
	e.w.members[m.ID] = m
	return m
}

func (e *ecEnv) active(loginID, email string) domain.Member {
	return e.seed(loginID, email, domain.StatusActive)
}

// changeLink는 회원의 이메일 변경 링크를 만들고 값의 해시를 기록한다(워커가 하는 일, BE-12).
func (e *ecEnv) changeLink(memberID uuid.UUID, target, token string, issuedAt time.Time) uuid.UUID {
	em, err := domain.NewEmail(target)
	if err != nil {
		panic(err)
	}
	link, err := domain.NewLink(domain.LinkEmailChange, em, issuedAt)
	if err != nil {
		panic(err)
	}
	rec := app.LinkRecord{ID: uuid.NewV7(), MemberID: memberID, TokenHash: auth.HashSecret(token), Link: link}
	e.w.links[rec.ID] = rec
	return rec.ID
}

func (e *ecEnv) request(m domain.Member, newEmail, pw string) error {
	return e.svc.RequestEmailChange(context.Background(), m.ID, newEmail, pw)
}

func (e *ecEnv) verify(token string) error {
	return e.svc.VerifyEmailChange(context.Background(), token)
}

func (e *ecEnv) addRecs(memberID uuid.UUID, kind app.MailKind, n int, age time.Duration) {
	for range n {
		e.w.recs = append(e.w.recs, ecRec{memberID, kind, ecNow.Add(-age)})
	}
}

func (e *ecEnv) countRecs(memberID uuid.UUID, kind app.MailKind) int {
	n := 0
	for _, r := range e.w.recs {
		if r.member == memberID && r.kind == kind {
			n++
		}
	}
	return n
}

func (e *ecEnv) liveLinks(memberID uuid.UUID) int {
	n := 0
	for _, l := range e.w.links {
		if l.MemberID == memberID && l.Purpose == domain.LinkEmailChange && l.Check(e.clk.Now()) == nil {
			n++
		}
	}
	return n
}

func ecWantCode(t *testing.T, label string, err error, code, kind string) {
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
// 완료 조건 1: 사용 중/미사용 주소 요청이 같고 이전 링크는 둘 다 무효(AC-71, AC-83, BR-54, Q-109)
// ---------------------------------------------------------------------

func TestRequestEmailChange_AC71_AC83_BR54_Q109_BothBranchesSupersedeAndOnlyUnusedCreatesPending(t *testing.T) {
	for _, tc := range []struct {
		name  string
		taken bool
	}{{"새 주소 미사용", false}, {"다른 활성 회원이 사용 중", true}} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEcEnv()
			m := e.active("change01", "old@example.com")
			var holder domain.Member
			if tc.taken {
				holder = e.active("holder01", "New@Example.com") // 대소문자 달라도 같은 주소(BR-08)
			}
			oldID := e.changeLink(m.ID, "first@example.com", "l1-token", ecNow.Add(-30*time.Minute))
			otherID := uuid.NewV7()
			pwLink, _ := domain.NewLink(domain.LinkPasswordReset, domain.Email{}, ecNow)
			e.w.links[otherID] = app.LinkRecord{ID: otherID, MemberID: m.ID, Link: pwLink}
			e.w.ops = nil

			if err := e.request(m, "  new@example.com ", ecPass); err != nil {
				t.Fatalf("RequestEmailChange: %v", err)
			}

			// 이전 변경 링크는 어느 분기든 무효이고 다른 용도 링크는 그대로다(Q-109).
			if got := e.w.links[oldID]; got.SupersededAt == nil || got.Check(ecNow) == nil {
				t.Errorf("이전 링크가 대체되지 않았다: %+v", got)
			}
			if e.w.links[otherID].SupersededAt != nil {
				t.Error("다른 용도 링크까지 대체했다")
			}
			// 인증 전까지 이메일은 기존 주소다(BR-51).
			if got := e.w.members[m.ID].Email.String(); got != "old@example.com" {
				t.Errorf("이메일 = %q, 기존 주소여야 한다", got)
			}
			if e.countRecs(m.ID, app.MailEmailChangeRequest) != 1 {
				t.Errorf("요청 기록 = %+v, 기대 EMAIL_CHANGE_REQUEST 1건", e.w.recs)
			}
			if len(e.w.jobs) != 1 || e.w.jobs[0].to != "new@example.com" {
				t.Fatalf("작업 = %+v, 새 주소(공백 제거)로 1건", e.w.jobs)
			}

			var wantOps []string
			if tc.taken {
				// 변경 대기 링크 없음, 안내 메일만, 받는 계정이 한도를 센다(BR-54).
				if e.liveLinks(m.ID) != 0 {
					t.Errorf("사용 중 주소인데 변경 대기 링크 %d개가 생겼다", e.liveLinks(m.ID))
				}
				if j := e.w.jobs[0]; j.kind != app.MailEmailInUseNotice || j.recordID != m.ID {
					t.Errorf("작업 = %+v, 기대 안내 메일", j)
				}
				if e.countRecs(holder.ID, app.MailEmailInUseNotice) != 1 {
					t.Errorf("안내 기록 = %+v, 받는 계정에 1건", e.w.recs)
				}
				wantOps = []string{
					"members.lock", "recheck.get", "recheck.clear", "records.count", "links.supersede", "records.record",
					"members.lockActiveByEmail", "records.count", "mail.enqueue", "records.record",
				}
			} else {
				if e.liveLinks(m.ID) != 1 {
					t.Fatalf("변경 대기 링크 %d개, 기대 1개", e.liveLinks(m.ID))
				}
				j := e.w.jobs[0]
				rec, ok := e.w.links[j.recordID]
				if j.kind != app.MailEmailChangeRequest || !ok || rec.MemberID != m.ID || rec.Purpose != domain.LinkEmailChange ||
					rec.TargetEmail.String() != "new@example.com" || rec.TokenHash != nil ||
					!rec.ExpiresAt.Equal(ecNow.Add(domain.VerificationLinkTTL)) {
					t.Errorf("작업 %+v, 링크 %+v", j, rec)
				}
				wantOps = []string{
					"members.lock", "recheck.get", "recheck.clear", "records.count", "links.supersede", "records.record",
					"members.lockActiveByEmail", "links.create", "mail.enqueue",
				}
			}
			// 잠금 순서(데이터 모델 9장): 자기 회원 행이 가장 먼저, 받는 계정은 그 뒤.
			if !slices.Equal(e.w.ops, wantOps) {
				t.Errorf("연산 순서 = %v\n기대 %v", e.w.ops, wantOps)
			}
			if e.tx.calls != 1 {
				t.Errorf("트랜잭션 수 = %d, 기대 1", e.tx.calls)
			}
		})
	}
}

// 받는 계정 안내 한도(60분 3회)에 닿으면 응답은 그대로이고 메일 작업·기록만 없다(Q-110 (1)).
func TestRequestEmailChange_BR54_Q110_NoticeLimitSkipsMailButStillSucceeds(t *testing.T) {
	e := newEcEnv()
	m := e.active("change01", "old@example.com")
	holder := e.active("holder01", "new@example.com")
	e.addRecs(holder.ID, app.MailEmailInUseNotice, app.MailRequestLimit, 10*time.Minute)

	if err := e.request(m, "new@example.com", ecPass); err != nil {
		t.Fatalf("RequestEmailChange: %v", err)
	}
	if len(e.w.jobs) != 0 || e.countRecs(holder.ID, app.MailEmailInUseNotice) != app.MailRequestLimit {
		t.Errorf("한도에서 작업 %+v, 기록 %+v", e.w.jobs, e.w.recs)
	}
	if e.countRecs(m.ID, app.MailEmailChangeRequest) != 1 {
		t.Error("요청 자체는 회원 한도에 세야 한다")
	}
}

// 자기 현재 주소를 새 주소로 보내면 사용 중 분기(안내 메일)로 처리되고 변경 대기가 없다. 보수적 해석이다.
func TestRequestEmailChange_BR54_SameAsCurrentAddressIsTreatedAsTaken(t *testing.T) {
	e := newEcEnv()
	m := e.active("change01", "old@example.com")
	if err := e.request(m, "OLD@example.com", ecPass); err != nil {
		t.Fatalf("RequestEmailChange: %v", err)
	}
	if e.liveLinks(m.ID) != 0 || len(e.w.jobs) != 1 || e.w.jobs[0].kind != app.MailEmailInUseNotice {
		t.Errorf("링크 %d, 작업 %+v", e.liveLinks(m.ID), e.w.jobs)
	}
}

// ---------------------------------------------------------------------
// 60분 3회 제한(Q-106, Q-110 (2))
// ---------------------------------------------------------------------

func TestRequestEmailChange_Q106_Q110_FourthRequestIsLimitedInBothBranches(t *testing.T) {
	for _, tc := range []struct {
		name  string
		taken bool
	}{{"새 주소 미사용", false}, {"다른 활성 회원이 사용 중", true}} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEcEnv()
			m := e.active("change01", "old@example.com")
			if tc.taken {
				e.active("holder01", "new@example.com")
			}
			link := e.changeLink(m.ID, "first@example.com", "l1-token", ecNow.Add(-time.Minute))
			// 가장 오래된 기록이 20분 전이면 40분 뒤에 풀린다.
			e.addRecs(m.ID, app.MailEmailChangeRequest, 1, 20*time.Minute)
			e.addRecs(m.ID, app.MailEmailChangeRequest, 2, 5*time.Minute)

			err := e.request(m, "new@example.com", ecPass)
			ecWantCode(t, "네 번째 요청", err, "EMAIL_REQUEST_LIMITED", "rate_limited")
			var lim app.EmailRequestLimitedError
			if !errors.As(err, &lim) || lim.RetryAfter() != 40*time.Minute {
				t.Errorf("RetryAfter = %v, 기대 40분", lim.RetryAfter())
			}
			// 메일 작업 없음, 기록 그대로, 이전 링크는 한도에 걸린 요청이 건드리지 않는다.
			if len(e.w.jobs) != 0 || e.countRecs(m.ID, app.MailEmailChangeRequest) != 3 {
				t.Errorf("작업 %+v, 기록 %+v", e.w.jobs, e.w.recs)
			}
			if e.w.links[link].SupersededAt != nil {
				t.Error("한도에 걸린 요청이 이전 링크를 대체했다")
			}
		})
	}
}

func TestRequestEmailChange_Q110_RecordsOlderThanSixtyMinutesDoNotCount(t *testing.T) {
	e := newEcEnv()
	m := e.active("change01", "old@example.com")
	e.addRecs(m.ID, app.MailEmailChangeRequest, 3, time.Hour+time.Second)
	if err := e.request(m, "new@example.com", ecPass); err != nil {
		t.Fatalf("창 밖 기록은 세지 않는다: %v", err)
	}
	// 같은 회원의 다른 종류 기록도 세지 않는다.
	e2 := newEcEnv()
	m2 := e2.active("change01", "old@example.com")
	e2.addRecs(m2.ID, app.MailSignupResend, 3, time.Minute)
	e2.addRecs(m2.ID, app.MailPasswordReset, 3, time.Minute)
	if err := e2.request(m2, "new@example.com", ecPass); err != nil {
		t.Fatalf("다른 종류 기록은 세지 않는다: %v", err)
	}
}

// ---------------------------------------------------------------------
// 재확인(Q-107, Q-223)
// ---------------------------------------------------------------------

func TestRequestEmailChange_Q107_Q223_WrongPasswordCountsRecheckNotRequestLimit(t *testing.T) {
	e := newEcEnv()
	m := e.active("change01", "old@example.com")
	link := e.changeLink(m.ID, "first@example.com", "l1-token", ecNow.Add(-time.Minute))

	err := e.request(m, "new@example.com", ecWrong)
	ecWantCode(t, "틀린 비밀번호", err, "CURRENT_PASSWORD_INCORRECT", "forbidden")
	if e.w.recheck[m.ID].Count != 1 { // 판정 실패여도 실패 기록은 커밋된다
		t.Errorf("재확인 실패 수 = %d, 기대 1", e.w.recheck[m.ID].Count)
	}
	if e.countRecs(m.ID, app.MailEmailChangeRequest) != 0 || len(e.w.jobs) != 0 {
		t.Errorf("요청 한도에 셌거나 메일이 등록됐다: %+v %+v", e.w.recs, e.w.jobs)
	}
	if e.w.links[link].SupersededAt != nil {
		t.Error("재확인에 실패했는데 이전 링크가 대체됐다")
	}
	// 올바른 비밀번호는 재확인 실패 행을 지운다.
	if err := e.request(m, "new@example.com", ecPass); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.w.recheck[m.ID]; ok {
		t.Error("올바른 비밀번호 뒤 재확인 실패 행이 남았다")
	}
}

func TestRequestEmailChange_Q223_FiveFailuresLockEvenTheCorrectPassword(t *testing.T) {
	e := newEcEnv()
	m := e.active("change01", "old@example.com")
	for i := range app.RecheckFailureLimit {
		ecWantCode(t, fmt.Sprintf("실패 %d", i+1), e.request(m, "new@example.com", ecWrong), "CURRENT_PASSWORD_INCORRECT", "forbidden")
		e.clk.Advance(time.Minute)
	}
	verifiesBefore := e.w.verifies

	err := e.request(m, "new@example.com", ecPass)
	ecWantCode(t, "잠금", err, "CURRENT_PASSWORD_LOCKED", "rate_limited")
	var locked app.CurrentPasswordLockedError
	if !errors.As(err, &locked) || locked.RetryAfter() != app.RecheckLockDuration-time.Minute {
		t.Errorf("RetryAfter = %v", locked.RetryAfter())
	}
	if e.w.verifies != verifiesBefore {
		t.Error("잠금 중에는 비밀번호를 확인하기 전에 판정해야 한다")
	}
	if len(e.w.jobs) != 0 || e.countRecs(m.ID, app.MailEmailChangeRequest) != 0 {
		t.Error("잠금 중에 요청이 처리됐다")
	}
	// 15분이 지나면 풀린다.
	e.clk.Advance(app.RecheckLockDuration)
	if err := e.request(m, "new@example.com", ecPass); err != nil {
		t.Fatalf("잠금 해제 뒤 요청: %v", err)
	}
}

// ---------------------------------------------------------------------
// 입력 검증과 오류
// ---------------------------------------------------------------------

func TestRequestEmailChange_Q104_FieldErrorsComeBeforeAnyWork(t *testing.T) {
	for _, tc := range []struct {
		name, email, pw string
		want            map[string]string
	}{
		{"새 주소 비어 있음", "  ", ecPass, map[string]string{"newEmail": "REQUIRED"}},
		{"형식 틀림", "not-an-email", ecPass, map[string]string{"newEmail": "FORMAT_INVALID"}},
		{"길이 초과", string(make([]byte, 300)) + "@a.com", ecPass, map[string]string{"newEmail": "LENGTH_OUT_OF_RANGE"}},
		{"현재 비밀번호 비어 있음", "new@example.com", "", map[string]string{"currentPassword": "REQUIRED"}},
		{"둘 다", "", "", map[string]string{"newEmail": "REQUIRED", "currentPassword": "REQUIRED"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEcEnv()
			m := e.active("change01", "old@example.com")
			err := e.request(m, tc.email, tc.pw)
			got := map[string]string{}
			for _, one := range flattenErrs(err) {
				var fe interface {
					Field() string
					Code() string
					Kind() string
				}
				if !errors.As(one, &fe) || fe.Kind() != "validation" {
					t.Fatalf("필드 오류가 아니다: %v", one)
				}
				got[fe.Field()] = fe.Code()
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("필드 오류 = %v, 기대 %v", got, tc.want)
			}
			if e.tx.calls != 0 || len(e.w.ops) != 0 {
				t.Errorf("검증 실패인데 저장소를 건드렸다: tx %d, ops %v", e.tx.calls, e.w.ops)
			}
		})
	}
}

func flattenErrs(err error) []error {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		return j.Unwrap()
	}
	return []error{err}
}

func TestRequestEmailChange_InfrastructureFailuresRollBackAndSurface(t *testing.T) {
	steps := []struct {
		fail  string
		taken bool
	}{
		{"members.lock", false}, {"recheck.get", false}, {"verifier.verify", false}, {"recheck.clear", false},
		{"records.count#1", false}, {"links.supersede", false}, {"records.record", false},
		{"members.lockActiveByEmail", false}, {"links.create", false}, {"mail.enqueue", false},
		{"records.count#2", true}, {"mail.enqueue", true}, {"records.record#2", true},
	}
	for _, s := range steps {
		t.Run(fmt.Sprintf("%s/taken=%v", s.fail, s.taken), func(t *testing.T) {
			e := newEcEnv()
			m := e.active("change01", "old@example.com")
			if s.taken {
				e.active("holder01", "new@example.com")
			}
			link := e.changeLink(m.ID, "first@example.com", "l1-token", ecNow.Add(-time.Minute))
			e.w.fail[s.fail] = errEc

			err := e.request(m, "new@example.com", ecPass)
			if !errors.Is(err, errEc) {
				t.Fatalf("오류 = %v, 기대 주입한 오류", err)
			}
			if len(e.w.jobs) != 0 || len(e.w.recs) != 0 || e.w.links[link].SupersededAt != nil || len(e.w.links) != 1 {
				t.Errorf("롤백되지 않았다: 작업 %+v 기록 %+v 링크 %d", e.w.jobs, e.w.recs, len(e.w.links))
			}
		})
	}
}

func TestRequestEmailChange_InfrastructureFailuresInOutcomePaths(t *testing.T) {
	e := newEcEnv()
	m := e.active("change01", "old@example.com")
	e.addRecs(m.ID, app.MailEmailChangeRequest, app.MailRequestLimit, time.Minute)
	e.w.fail["records.oldest"] = errEc
	if err := e.request(m, "new@example.com", ecPass); !errors.Is(err, errEc) {
		t.Errorf("records.oldest 실패 = %v", err)
	}

	e = newEcEnv()
	m = e.active("change01", "old@example.com")
	e.w.fail["recheck.record"] = errEc
	if err := e.request(m, "new@example.com", ecWrong); !errors.Is(err, errEc) {
		t.Errorf("recheck.record 실패 = %v", err)
	}
}

func TestRequestEmailChange_NonActiveOrMissingMemberIsAnError(t *testing.T) {
	e := newEcEnv()
	w := e.seed("gone0001", "", domain.StatusWithdrawn)
	if err := e.request(w, "new@example.com", ecPass); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Errorf("탈퇴 회원 = %v", err)
	}
	missing := domain.Member{ID: uuid.NewV7()}
	if err := e.request(missing, "new@example.com", ecPass); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("없는 회원 = %v", err)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 2: 변경 인증(AC-71, BR-08, BR-51)
// ---------------------------------------------------------------------

func TestVerifyEmailChange_AC71_BR51_EmailChangesOnlyAfterTheLinkIsOpened(t *testing.T) {
	e := newEcEnv()
	m := e.active("change01", "old@example.com")
	if err := e.request(m, "New@Example.com", ecPass); err != nil {
		t.Fatal(err)
	}
	// 링크를 열기 전에는 기존 주소다. 워커가 값을 기록하면 그 링크로 인증한다.
	if got := e.w.members[m.ID].Email.String(); got != "old@example.com" {
		t.Fatalf("링크 열기 전 이메일 = %q", got)
	}
	recordID := e.w.jobs[0].recordID
	rec := e.w.links[recordID]
	rec.TokenHash = auth.HashSecret("tok-change")
	e.w.links[recordID] = rec
	e.w.ops = nil

	if err := e.verify("tok-change"); err != nil {
		t.Fatalf("VerifyEmailChange: %v", err)
	}
	if got := e.w.members[m.ID].Email.String(); got != "New@Example.com" { // 입력 표기 그대로(Q-115)
		t.Errorf("링크 연 뒤 이메일 = %q", got)
	}
	if e.w.links[recordID].UsedAt == nil {
		t.Error("링크가 사용 처리되지 않았다")
	}
	// 잠금 순서(9.2절·BE-15 교훈): 링크 조회 → 회원 행 잠금 → 링크 사용 → 이메일 갱신.
	want := []string{"links.findValid", "members.lock", "links.use", "members.changeEmail"}
	if !slices.Equal(e.w.ops, want) {
		t.Errorf("연산 순서 = %v, 기대 %v", e.w.ops, want)
	}
	// 1회용이다.
	if err := e.verify("tok-change"); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("재사용 = %v, 기대 LINK_INVALID", err)
	}
}

func TestVerifyEmailChange_AC71_BR08_AddressTakenMeanwhileIsLinkInvalid(t *testing.T) {
	e := newEcEnv()
	m := e.active("change01", "old@example.com")
	id := e.changeLink(m.ID, "new@example.com", "tok-change", ecNow.Add(-time.Minute))
	// 그사이 다른 회원이 그 주소로 인증을 마쳤다.
	e.active("holder01", "NEW@example.com")

	err := e.verify("tok-change")
	ecWantCode(t, "선점", err, "LINK_INVALID", "malformed")
	if got := e.w.members[m.ID].Email.String(); got != "old@example.com" {
		t.Errorf("이메일 = %q, 기존 주소로 남아야 한다", got)
	}
	if e.w.links[id].UsedAt != nil { // 롤백돼 링크는 쓰지 않은 채다
		t.Error("실패한 인증이 링크를 소모했다")
	}
}

func TestVerifyEmailChange_BR51_InvalidLinksAreAllLinkInvalid(t *testing.T) {
	cases := map[string]func(e *ecEnv, m domain.Member) string{
		"빈 값": func(*ecEnv, domain.Member) string { return "" },
		"모르는 값": func(e *ecEnv, m domain.Member) string {
			e.changeLink(m.ID, "new@example.com", "tok-other", ecNow)
			return "tok-unknown"
		},
		"만료(24시간)": func(e *ecEnv, m domain.Member) string {
			e.changeLink(m.ID, "new@example.com", "tok", ecNow.Add(-domain.VerificationLinkTTL))
			return "tok"
		},
		"새 요청으로 대체됨": func(e *ecEnv, m domain.Member) string {
			id := e.changeLink(m.ID, "new@example.com", "tok", ecNow.Add(-time.Hour))
			rec := e.w.links[id]
			rec.Link = rec.Supersede(ecNow.Add(-time.Minute))
			e.w.links[id] = rec
			return "tok"
		},
		"이미 사용됨": func(e *ecEnv, m domain.Member) string {
			id := e.changeLink(m.ID, "new@example.com", "tok", ecNow.Add(-time.Hour))
			rec := e.w.links[id]
			used := ecNow.Add(-time.Minute)
			rec.UsedAt = &used
			e.w.links[id] = rec
			return "tok"
		},
		"다른 용도": func(e *ecEnv, m domain.Member) string {
			link, _ := domain.NewLink(domain.LinkSignupVerification, domain.Email{}, ecNow)
			e.w.links[uuid.NewV7()] = app.LinkRecord{ID: uuid.NewV7(), MemberID: m.ID, TokenHash: auth.HashSecret("tok"), Link: link}
			return "tok"
		},
		"대상 주소 없음": func(e *ecEnv, m domain.Member) string {
			link, _ := domain.NewLink(domain.LinkEmailChange, domain.Email{}, ecNow)
			e.w.links[uuid.NewV7()] = app.LinkRecord{ID: uuid.NewV7(), MemberID: m.ID, TokenHash: auth.HashSecret("tok"), Link: link}
			return "tok"
		},
		"탈퇴한 회원": func(e *ecEnv, m domain.Member) string {
			e.changeLink(m.ID, "new@example.com", "tok", ecNow)
			w := e.w.members[m.ID]
			w.Status = domain.StatusWithdrawn
			e.w.members[m.ID] = w
			return "tok"
		},
		"회원 행 없음": func(e *ecEnv, m domain.Member) string {
			e.changeLink(m.ID, "new@example.com", "tok", ecNow)
			delete(e.w.members, m.ID)
			return "tok"
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEcEnv()
			m := e.active("change01", "old@example.com")
			token := setup(e, m)
			err := e.verify(token)
			ecWantCode(t, name, err, "LINK_INVALID", "malformed")
			if got, ok := e.w.members[m.ID]; ok && got.Email.String() != "old@example.com" {
				t.Errorf("이메일 = %q, 기존 주소로 남아야 한다", got.Email.String())
			}
		})
	}
}

func TestVerifyEmailChange_NewRequestInvalidatesPreviousLinkEvenWhenTaken(t *testing.T) {
	// AC-71, Q-109: 먼저 받은 링크 L1은 사용 중 주소로 한 다음 요청 뒤에도 무효다(주소 사용 여부가 새지 않는다).
	e := newEcEnv()
	m := e.active("change01", "old@example.com")
	e.active("holder01", "taken@example.com")
	e.changeLink(m.ID, "new@example.com", "tok-l1", ecNow.Add(-time.Minute))
	if err := e.request(m, "taken@example.com", ecPass); err != nil {
		t.Fatal(err)
	}
	if err := e.verify("tok-l1"); !errors.Is(err, domain.ErrLinkInvalid) {
		t.Errorf("L1 = %v, 기대 LINK_INVALID", err)
	}
}

func TestVerifyEmailChange_InfrastructureFailuresSurfaceAndRollBack(t *testing.T) {
	for _, fail := range []string{"links.findValid", "members.lock", "links.use", "members.changeEmail"} {
		t.Run(fail, func(t *testing.T) {
			e := newEcEnv()
			m := e.active("change01", "old@example.com")
			id := e.changeLink(m.ID, "new@example.com", "tok", ecNow)
			e.w.fail[fail] = errEc
			err := e.verify("tok")
			if !errors.Is(err, errEc) || errors.Is(err, domain.ErrLinkInvalid) {
				t.Fatalf("오류 = %v, 기대 인프라 오류", err)
			}
			if e.w.links[id].UsedAt != nil || e.w.members[m.ID].Email.String() != "old@example.com" {
				t.Error("롤백되지 않았다")
			}
		})
	}
}
