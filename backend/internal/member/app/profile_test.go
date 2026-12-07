package app_test

// 내 정보 조회·수정·시간대 목록·비밀번호 변경 유스케이스 단위 시험(BE-16, UC-03, FR-04, FR-05, FR-28, TEST-01).
// 포트는 로그인 시험(auth_test.go)의 메모리 가짜를 재사용한다. 트랜잭션 가짜는 오류가 나면 상태를 되돌린다.
// 실제 DB·Dispatcher·Auth 위의 같은 시나리오(AC-09, Q-79, BR-06)는 profile_integration_test.go가 맡는다.

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
)

// ---------------------------------------------------------------------
// 가짜 포트(프로필 전용)
// ---------------------------------------------------------------------

// pfMembers는 로그인 시험의 회원 가짜에 프로필이 쓰는 연산을 더한다.
type pfMembers struct {
	auMembers
}

func (f pfMembers) Lock(_ context.Context, id uuid.UUID) (domain.Member, error) {
	if err := f.w.op("Members.Lock"); err != nil {
		return domain.Member{}, err
	}
	m, ok := f.w.members[id]
	if !ok {
		return domain.Member{}, app.ErrNotFound
	}
	return m, nil
}

func (f pfMembers) ChangeDisplayName(_ context.Context, id uuid.UUID, name domain.DisplayName, _ time.Time) error {
	if err := f.w.op("Members.ChangeDisplayName"); err != nil {
		return err
	}
	m, ok := f.w.members[id]
	if !ok || m.Status != domain.StatusActive {
		return app.ErrNotUpdated
	}
	m.DisplayName = name
	f.w.members[id] = m
	return nil
}

func (f pfMembers) ChangeTimeZone(_ context.Context, id uuid.UUID, tz string, _ time.Time) error {
	if err := f.w.op("Members.ChangeTimeZone"); err != nil {
		return err
	}
	m, ok := f.w.members[id]
	if !ok || m.Status != domain.StatusActive {
		return app.ErrNotUpdated
	}
	m.TimeZone = tz
	f.w.members[id] = m
	return nil
}

// pfSessions는 로그인 시험의 세션 가짜에 DeleteOthers를 더한다.
type pfSessions struct {
	auSessions
}

func (f pfSessions) DeleteOthers(_ context.Context, memberID, currentSessionID uuid.UUID) (int64, error) {
	if err := f.w.op("Sessions.DeleteOthers"); err != nil {
		return 0, err
	}
	var n int64
	for id, s := range f.w.sessions {
		if s.MemberID != memberID || id == currentSessionID {
			continue
		}
		delete(f.w.sessions, id)
		for tid, t := range f.w.tokens {
			if t.SessionID == id {
				delete(f.w.tokens, tid)
			}
		}
		n++
	}
	return n, nil
}

// pfRotator는 postgres.SessionRepository.RotateCurrent와 같은 조건(세션·회원 일치, 현재 토큰)으로 회전한다.
type pfRotator struct{ w *auWorld }

func (f pfRotator) RotateCurrent(_ context.Context, sessionID, memberID uuid.UUID, now time.Time) (bool, error) {
	if err := f.w.op("Sessions.RotateCurrent"); err != nil {
		return false, err
	}
	s, ok := f.w.sessions[sessionID]
	if !ok || s.MemberID != memberID {
		return false, nil
	}
	for id, t := range f.w.tokens {
		if t.SessionID == sessionID && t.RotatedAt == nil {
			t.RotatedAt = &now
			f.w.tokens[id] = t
			return true, nil
		}
	}
	return false, nil
}

// pfRecheckFailures는 재확인 실패 계수 가짜다. 월드의 계수 맵에 "recheck:<회원 ID>" 키로 둔다(트랜잭션 되돌림 대상).
type pfRecheckFailures struct{ w *auWorld }

func pfKey(id uuid.UUID) string { return "recheck:" + id.String() }

func (f pfRecheckFailures) Get(_ context.Context, id uuid.UUID) (app.FailureCount, error) {
	if err := f.w.op("Recheck.Get"); err != nil {
		return app.FailureCount{}, err
	}
	fc, ok := f.w.failures[pfKey(id)]
	if !ok {
		return app.FailureCount{}, app.ErrNotFound
	}
	return fc, nil
}

func (f pfRecheckFailures) Record(_ context.Context, id uuid.UUID, now time.Time) (app.FailureCount, error) {
	if err := f.w.op("Recheck.Record"); err != nil {
		return app.FailureCount{}, err
	}
	fc := f.w.failures[pfKey(id)]
	if fc.Count == 0 || !fc.LastFailedAt.Add(app.RecheckLockDuration).After(now) {
		fc.Count = 0
	}
	fc.Count++
	fc.LastFailedAt = now
	f.w.failures[pfKey(id)] = fc
	return fc, nil
}

func (f pfRecheckFailures) Clear(_ context.Context, id uuid.UUID) error {
	if err := f.w.op("Recheck.Clear"); err != nil {
		return err
	}
	delete(f.w.failures, pfKey(id))
	return nil
}

func (f pfRecheckFailures) DeleteStale(context.Context, time.Time) (int64, error) { return 0, nil }

type pfEvent struct {
	MemberID uuid.UUID
	Old, New string
	At       time.Time
	InTx     bool
}

// pfEvents는 시간대 변경 이벤트 발행을 기록한다. 트랜잭션 안에서 불렸는지도 기록한다.
type pfEvents struct {
	w    *auWorld
	sent []pfEvent
}

func (f *pfEvents) MemberTimeZoneChanged(_ context.Context, id uuid.UUID, oldTZ, newTZ string, at time.Time) error {
	if err := f.w.fail["Events.TimeZoneChanged"]; err != nil {
		return err
	}
	f.sent = append(f.sent, pfEvent{MemberID: id, Old: oldTZ, New: newTZ, At: at, InTx: f.w.inTx})
	return nil
}

// pfPastIssuer는 이미 지난 만료 시각을 돌려주는 토큰 발급기다(ExpiresIn 하한 확인용).
type pfPastIssuer struct{ now time.Time }

func (i pfPastIssuer) IssueForSession(uuid.UUID, uuid.UUID) (string, time.Time, error) {
	return "expired-access-token", i.now.Add(-time.Hour), nil
}

// ---------------------------------------------------------------------
// 환경
// ---------------------------------------------------------------------

type pfEnv struct {
	w      *auWorld
	clk    *clock.Fixed
	tokens *auth.Tokens
	auth   *app.Auth
	svc    *app.Profile
	events *pfEvents
	seed   *auEnv
}

func pfDeps(w *auWorld, clk *clock.Fixed, tk *auth.Tokens, ev *pfEvents) app.ProfileDeps {
	hasher := auHasher{w: w}
	return app.ProfileDeps{
		Tx: &auTx{w: w}, Members: pfMembers{auMembers{w: w}}, Sessions: pfSessions{auSessions{w: w}}, Rotator: pfRotator{w: w},
		Recheck: app.NewRecheck(app.RecheckDeps{Failures: pfRecheckFailures{w: w}, Verifier: hasher, Clock: clk}),
		Hasher:  hasher, Tokens: auTokenIssuer{t: tk, w: w}, Secrets: auSecrets{w: w}, Events: ev, Clock: clk,
	}
}

func newPfEnv(t *testing.T) *pfEnv {
	t.Helper()
	w := newAuWorld()
	clk := clock.NewFixed(auNow)
	tk := newAuTokens(t, clk)
	ev := &pfEvents{w: w}
	return &pfEnv{
		w: w, clk: clk, tokens: tk, events: ev,
		auth: app.NewAuth(auDeps(w, clk, tk, auHasher{w: w})),
		svc:  app.NewProfile(pfDeps(w, clk, tk, ev)),
		seed: &auEnv{w: w, clk: clk, tokens: tk},
	}
}

func (e *pfEnv) active(t *testing.T, loginID string) domain.Member {
	t.Helper()
	return e.seed.active(t, loginID)
}

func (e *pfEnv) login(t *testing.T, loginID string) app.LoginResult {
	t.Helper()
	res, err := e.auth.Login(context.Background(), loginID, auPass)
	if err != nil {
		t.Fatalf("로그인 실패: %v", err)
	}
	return res
}

// sid는 Access Token의 세션 ID다.
func (e *pfEnv) sid(t *testing.T, res app.LoginResult) uuid.UUID {
	t.Helper()
	_, sid, err := e.tokens.VerifySession(res.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	return sid
}

func (e *pfEnv) change(m domain.Member, sid uuid.UUID, current, next string) (app.LoginResult, error) {
	return e.svc.ChangePassword(context.Background(), m.ID, sid, current, next)
}

func (e *pfEnv) recheckCount(m domain.Member) int { return e.w.failures[pfKey(m.ID)].Count }

func (e *pfEnv) sessionsOf(m domain.Member) []uuid.UUID {
	var out []uuid.UUID
	for id, s := range e.w.sessions {
		if s.MemberID == m.ID {
			out = append(out, id)
		}
	}
	return out
}

// fieldProblem은 오류 트리의 필드 오류 잎이다.
type fieldProblem struct {
	Field, Code string
	Params      map[string]any
}

type pfFielded interface {
	error
	Code() string
	Field() string
	Params() map[string]any
}

func pfFieldProblems(err error) []fieldProblem {
	var out []fieldProblem
	var walk func(error)
	walk = func(e error) {
		if e == nil {
			return
		}
		if multi, ok := e.(interface{ Unwrap() []error }); ok { //nolint:errorlint // 여러 오류 묶음은 직접 펼친다.
			for _, inner := range multi.Unwrap() {
				walk(inner)
			}
			return
		}
		var f pfFielded
		if errors.As(e, &f) {
			out = append(out, fieldProblem{Field: f.Field(), Code: f.Code(), Params: f.Params()})
			return
		}
		walk(errors.Unwrap(e))
	}
	walk(err)
	sort.Slice(out, func(i, j int) bool { return out[i].Field < out[j].Field })
	return out
}

func pfRequireFields(t *testing.T, err error, want ...fieldProblem) {
	t.Helper()
	got := pfFieldProblems(err)
	if len(got) != len(want) {
		t.Fatalf("필드 오류 = %+v (err=%v), want %+v", got, err, want)
	}
	for i := range want {
		if got[i].Field != want[i].Field || got[i].Code != want[i].Code {
			t.Fatalf("필드 오류[%d] = %s/%s, want %s/%s", i, got[i].Field, got[i].Code, want[i].Field, want[i].Code)
		}
	}
}

func ptr(s string) *string { return &s }

// ---------------------------------------------------------------------
// 내 정보 조회(EP-20)
// ---------------------------------------------------------------------

func TestNewProfile_PR07_DefaultsToUUIDv7IDs(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")
	deps := pfDeps(e.w, e.clk, e.tokens, e.events)
	deps.NewID = nil
	res, err := app.NewProfile(deps).ChangePassword(context.Background(), m.ID, uuid.Nil(), auPass, "NewPassw0rd1")
	if err != nil {
		t.Fatal(err)
	}
	if sid := e.sid(t, res); sid == uuid.Nil() || sid.String()[14] != '7' {
		t.Fatalf("sid = %v, want UUID v7", sid)
	}
}

func TestMe_AC07_ReturnsOnlyTheOwnMemberFieldsOfTheSpec(t *testing.T) {
	e := newPfEnv(t)
	me := e.active(t, "kimtest")
	other := e.active(t, "othertest")

	got, err := e.svc.Me(context.Background(), me.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := app.MeView{ID: me.ID, LoginID: "kimtest", Email: "kimtest@example.com", DisplayName: "표시", TimeZone: "Asia/Seoul"}
	if got != want {
		t.Fatalf("Me = %+v, want %+v", got, want)
	}
	if got.ID == other.ID {
		t.Fatal("다른 회원의 정보를 돌려줬다")
	}

	// 변경 대기 정보를 담을 자리가 응답 모델에 없다(BR-54, Q-108).
	var names []string
	for f := range reflect.TypeFor[app.MeView]().Fields() {
		names = append(names, f.Name)
	}
	slices.Sort(names)
	if wantNames := []string{"DisplayName", "Email", "ID", "LoginID", "TimeZone"}; !slices.Equal(names, wantNames) {
		t.Fatalf("MeView 필드 = %v, want %v", names, wantNames)
	}
}

func TestMe_AC07_Failures(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")

	if _, err := e.svc.Me(context.Background(), uuid.NewV7()); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("없는 회원: err = %v, want ErrNotFound", err)
	}
	e.w.fail["Members.ByID"] = errAu
	if got, err := e.svc.Me(context.Background(), m.ID); !errors.Is(err, errAu) || got != (app.MeView{}) {
		t.Fatalf("저장소 오류: got=%+v err=%v", got, err)
	}
}

// ---------------------------------------------------------------------
// 표시 이름·시간대 수정(EP-21)
// ---------------------------------------------------------------------

func TestUpdate_AC08_BR03_ChangesOnlyTheFieldsSent(t *testing.T) {
	tests := []struct {
		name       string
		in         app.ProfileUpdate
		wantName   string
		wantTZ     string
		wantEvents int
	}{
		{"표시 이름만", app.ProfileUpdate{DisplayName: ptr("새 이름")}, "새 이름", "Asia/Seoul", 0},
		{"시간대만", app.ProfileUpdate{TimeZone: ptr("America/New_York")}, "표시", "America/New_York", 1},
		{"둘 다", app.ProfileUpdate{DisplayName: ptr("새 이름"), TimeZone: ptr("Europe/London")}, "새 이름", "Europe/London", 1},
		{"아무것도 안 보냄", app.ProfileUpdate{}, "표시", "Asia/Seoul", 0},
		{"앞뒤 공백은 잘라 저장", app.ProfileUpdate{DisplayName: ptr("  공백 이름  ")}, "공백 이름", "Asia/Seoul", 0},
		{"30자 표시 이름", app.ProfileUpdate{DisplayName: ptr(strings.Repeat("가", 30))}, strings.Repeat("가", 30), "Asia/Seoul", 0},
		{"별칭은 받은 이름 그대로 저장(Q-136)", app.ProfileUpdate{TimeZone: ptr("Asia/Calcutta")}, "표시", "Asia/Calcutta", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newPfEnv(t)
			m := e.active(t, "kimtest")
			got, err := e.svc.Update(context.Background(), m.ID, tc.in)
			if err != nil {
				t.Fatalf("Update: %v", err)
			}
			if got.DisplayName != tc.wantName || got.TimeZone != tc.wantTZ || got.Email != m.Email.String() || got.LoginID != "kimtest" {
				t.Fatalf("응답 = %+v", got)
			}
			stored := e.w.members[m.ID]
			if stored.DisplayName.String() != tc.wantName || stored.TimeZone != tc.wantTZ {
				t.Fatalf("저장 = %q %q", stored.DisplayName, stored.TimeZone)
			}
			if len(e.events.sent) != tc.wantEvents {
				t.Fatalf("이벤트 %d건, want %d", len(e.events.sent), tc.wantEvents)
			}
		})
	}
}

func TestUpdate_BR06_Q136_PublishesTimeZoneChangedOnceInTheSameTransaction(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")
	if _, err := e.svc.Update(context.Background(), m.ID, app.ProfileUpdate{TimeZone: ptr("America/New_York")}); err != nil {
		t.Fatal(err)
	}
	want := pfEvent{MemberID: m.ID, Old: "Asia/Seoul", New: "America/New_York", At: auNow, InTx: true}
	if len(e.events.sent) != 1 || e.events.sent[0] != want {
		t.Fatalf("events = %+v, want [%+v]", e.events.sent, want)
	}
}

func TestUpdate_BR06_SameValueIsNotAChange(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")
	e.w.fail["Members.ChangeTimeZone"] = errAu // 저장소를 건드리면 오류가 난다
	e.w.fail["Members.ChangeDisplayName"] = errAu
	got, err := e.svc.Update(context.Background(), m.ID, app.ProfileUpdate{TimeZone: ptr("Asia/Seoul"), DisplayName: ptr(" 표시 ")})
	if err != nil {
		t.Fatalf("같은 값은 저장소를 건드리지 않아야 한다: %v", err)
	}
	if got.TimeZone != "Asia/Seoul" || got.DisplayName != "표시" || len(e.events.sent) != 0 {
		t.Fatalf("got=%+v events=%+v", got, e.events.sent)
	}
}

func TestUpdate_BR06_Q136_UnsupportedTimeZoneIsAFieldError(t *testing.T) {
	long := strings.Repeat("a", 65)
	tests := []struct{ name, tz string }{
		{"없는 이름", "Mars/Olympus"},
		{"빈 값", ""},
		{"Local", "Local"},
		{"65자", long},
		{"경로 탈출", "../Asia/Seoul"},
		{"공백 포함", " Asia/Seoul"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newPfEnv(t)
			m := e.active(t, "kimtest")
			before := e.w.snapshot()
			_, err := e.svc.Update(context.Background(), m.ID, app.ProfileUpdate{TimeZone: ptr(tc.tz)})
			pfRequireFields(t, err, fieldProblem{Field: domain.FieldTimeZone, Code: domain.CodeTimeZoneUnsupported})
			if e.w.members[m.ID] != before.members[m.ID] || len(e.events.sent) != 0 {
				t.Fatal("거부했는데 저장하거나 이벤트를 냈다")
			}
			if c := auAsCoded(t, err); c.Kind() != "validation" {
				t.Fatalf("Kind = %s, want validation", c.Kind())
			}
		})
	}
}

func TestUpdate_AC08_DisplayNameValidation(t *testing.T) {
	tests := []struct {
		name, in, code string
	}{
		{"빈 값", "", domain.CodeRequired},
		{"공백만", "   ", domain.CodeRequired},
		{"31자", strings.Repeat("a", 31), domain.CodeLengthOutOfRange},
		{"한글 31자", strings.Repeat("가", 31), domain.CodeLengthOutOfRange},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newPfEnv(t)
			m := e.active(t, "kimtest")
			_, err := e.svc.Update(context.Background(), m.ID, app.ProfileUpdate{DisplayName: ptr(tc.in)})
			pfRequireFields(t, err, fieldProblem{Field: domain.FieldDisplayName, Code: tc.code})
			if e.w.members[m.ID].DisplayName.String() != "표시" {
				t.Fatal("거부했는데 저장했다")
			}
		})
	}
}

func TestUpdate_AC08_BothInvalidReportsBothFields(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")
	_, err := e.svc.Update(context.Background(), m.ID, app.ProfileUpdate{DisplayName: ptr(""), TimeZone: ptr("Mars/Olympus")})
	pfRequireFields(t, err,
		fieldProblem{Field: domain.FieldDisplayName, Code: domain.CodeRequired},
		fieldProblem{Field: domain.FieldTimeZone, Code: domain.CodeTimeZoneUnsupported})
	if e.w.inTx || e.w.verifyCalls != 0 {
		t.Fatal("검증 실패는 트랜잭션을 열지 않아야 한다")
	}
}

func TestUpdate_BR06_ValidNameWithInvalidTimeZoneStoresNothing(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")
	_, err := e.svc.Update(context.Background(), m.ID, app.ProfileUpdate{DisplayName: ptr("새 이름"), TimeZone: ptr("Mars/Olympus")})
	pfRequireFields(t, err, fieldProblem{Field: domain.FieldTimeZone, Code: domain.CodeTimeZoneUnsupported})
	if e.w.members[m.ID].DisplayName.String() != "표시" {
		t.Fatal("한 필드가 틀렸는데 다른 필드를 저장했다")
	}
}

func TestUpdate_ADR08_FailuresRollBackEverything(t *testing.T) {
	both := app.ProfileUpdate{DisplayName: ptr("새 이름"), TimeZone: ptr("America/New_York")}
	tests := []struct{ op string }{
		{"Members.Lock"}, {"Members.ChangeDisplayName"}, {"Members.ChangeTimeZone"}, {"Events.TimeZoneChanged"},
	}
	for _, tc := range tests {
		t.Run(tc.op, func(t *testing.T) {
			e := newPfEnv(t)
			m := e.active(t, "kimtest")
			e.w.fail[tc.op] = errAu
			got, err := e.svc.Update(context.Background(), m.ID, both)
			if !errors.Is(err, errAu) || got != (app.MeView{}) {
				t.Fatalf("got=%+v err=%v, want errAu", got, err)
			}
			stored := e.w.members[m.ID]
			if stored.DisplayName.String() != "표시" || stored.TimeZone != "Asia/Seoul" {
				t.Fatalf("되돌려지지 않았다: %q %q", stored.DisplayName, stored.TimeZone)
			}
			if len(e.events.sent) != 0 {
				t.Fatalf("이벤트가 남았다: %+v", e.events.sent)
			}
		})
	}
}

func TestUpdate_BR09_NotFoundAndInactiveMembersAreRejected(t *testing.T) {
	e := newPfEnv(t)
	if _, err := e.svc.Update(context.Background(), uuid.NewV7(), app.ProfileUpdate{DisplayName: ptr("x")}); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("없는 회원: err = %v", err)
	}
	pending := e.seed.seed(t, "pendingone", "pending@example.com", domain.StatusPendingVerification, auNow)
	for _, in := range []app.ProfileUpdate{{DisplayName: ptr("새 이름")}, {TimeZone: ptr("Europe/London")}} {
		if _, err := e.svc.Update(context.Background(), pending.ID, in); !errors.Is(err, domain.ErrInvalidTransition) {
			t.Fatalf("활성이 아닌 회원 %+v: err = %v, want ErrInvalidTransition", in, err)
		}
	}
	if len(e.events.sent) != 0 {
		t.Fatal("거부했는데 이벤트를 냈다")
	}
}

// ---------------------------------------------------------------------
// 시간대 목록(EP-25)
// ---------------------------------------------------------------------

func TestTimeZones_EP25_SortedRepresentativeNames(t *testing.T) {
	e := newPfEnv(t)
	opts := e.svc.TimeZones()
	names := make([]string, len(opts))
	for i, o := range opts {
		names[i] = string(o)
	}
	if !slices.Equal(names, domain.SupportedTimeZones()) {
		t.Fatal("도메인 목록과 다르다")
	}
	if !sort.StringsAreSorted(names) {
		t.Fatal("이름순이 아니다")
	}
	for _, want := range []string{"UTC", "Asia/Seoul", "America/New_York"} {
		if !slices.Contains(names, want) {
			t.Errorf("%s가 없다", want)
		}
	}
	if slices.Contains(names, "Asia/Calcutta") {
		t.Error("별칭이 목록에 있다")
	}
	opts[0] = "mutated"
	if e.svc.TimeZones()[0] == "mutated" {
		t.Fatal("호출 사이에 목록이 공유된다")
	}
}

// ---------------------------------------------------------------------
// 비밀번호 변경(EP-22)
// ---------------------------------------------------------------------

const pfNewPass = "NewPassw0rd1"

func TestChangePassword_AC09_Q79_OtherSessionsEndAndTheCurrentOneContinues(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")
	a, b := e.login(t, "kimtest"), e.login(t, "kimtest")
	aSID := e.sid(t, a)

	got, err := e.change(m, aSID, auPass, pfNewPass)
	if err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}

	// 응답: 새 토큰 쌍, 같은 세션, 회원 정보.
	gotMember, gotSID, err := e.tokens.VerifySession(got.AccessToken)
	if err != nil || gotMember != m.ID || gotSID != aSID {
		t.Fatalf("새 Access Token = (%v, %v, %v), want 회원 %v 세션 %v", gotMember, gotSID, err, m.ID, aSID)
	}
	if got.RefreshToken == "" || got.RefreshToken == a.RefreshToken || got.ExpiresIn != int(auth.AccessTokenTTL/time.Second) {
		t.Fatalf("토큰 = %+v", got)
	}
	if got.Member.ID != m.ID || got.Member.LoginID != "kimtest" || got.Member.Email != m.Email.String() {
		t.Fatalf("Member = %+v", got.Member)
	}
	// 저장: 새 해시, 평문 아님.
	if h := e.w.members[m.ID].PasswordHash; h != auHash(pfNewPass) {
		t.Fatalf("PasswordHash = %q", h)
	}
	// 세션: A만 남고 토큰 행은 옛것 회전 + 새것 현재 하나다.
	if ids := e.sessionsOf(m); len(ids) != 1 || ids[0] != aSID {
		t.Fatalf("세션 = %v, want [%v]", ids, aSID)
	}
	var current, rotated int
	for _, tok := range e.w.tokens {
		if tok.SessionID != aSID {
			t.Fatalf("다른 세션의 토큰이 남았다: %+v", tok)
		}
		if tok.RotatedAt == nil {
			current++
			if !auth.EqualHash(tok.TokenHash, auth.HashSecret(got.RefreshToken)) {
				t.Fatal("현재 토큰이 응답의 Refresh Token과 다르다")
			}
		} else {
			rotated++
		}
	}
	if current != 1 || rotated != 1 {
		t.Fatalf("토큰 행: 현재 %d, 회전됨 %d, want 1과 1", current, rotated)
	}

	// B의 갱신은 실패한다.
	if _, err := e.auth.Refresh(context.Background(), b.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
		t.Fatalf("B Refresh: err = %v, want ErrRefreshTokenInvalid", err)
	}
	// A는 새 Refresh Token으로 계속 쓴다.
	next, err := e.auth.Refresh(context.Background(), got.RefreshToken)
	if err != nil {
		t.Fatalf("A 새 Refresh: %v", err)
	}
	if _, nextSID, _ := e.tokens.VerifySession(next.AccessToken); nextSID != aSID {
		t.Fatalf("갱신된 세션 = %v", nextSID)
	}
	// 옛 A Refresh는 재사용이다.
	if _, err := e.auth.Refresh(context.Background(), a.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
		t.Fatalf("옛 A Refresh: err = %v, want ErrRefreshTokenInvalid", err)
	}
	// 새 비밀번호로만 로그인된다.
	if _, err := e.auth.Login(context.Background(), "kimtest", pfNewPass); err != nil {
		t.Fatalf("새 비밀번호 로그인: %v", err)
	}
	if _, err := e.auth.Login(context.Background(), "kimtest", auPass); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatalf("옛 비밀번호 로그인: err = %v, want ErrInvalidCredentials", err)
	}
}

func TestChangePassword_AC09_Q79_OtherMembersAreUntouched(t *testing.T) {
	e := newPfEnv(t)
	me := e.active(t, "kimtest")
	other := e.active(t, "othertest")
	mine, theirs := e.login(t, "kimtest"), e.login(t, "othertest")

	if _, err := e.change(me, e.sid(t, mine), auPass, pfNewPass); err != nil {
		t.Fatal(err)
	}
	if e.w.members[other.ID].PasswordHash != auHash(auPass) {
		t.Fatal("다른 회원의 비밀번호가 바뀌었다")
	}
	if _, err := e.auth.Refresh(context.Background(), theirs.RefreshToken); err != nil {
		t.Fatalf("다른 회원의 세션이 끊겼다: %v", err)
	}
}

func TestChangePassword_Q79_MissingOrUnknownSessionCreatesANewOne(t *testing.T) {
	tests := []struct {
		name string
		sid  func(t *testing.T, e *pfEnv, other app.LoginResult) uuid.UUID
	}{
		{"sid 없음(Nil)", func(*testing.T, *pfEnv, app.LoginResult) uuid.UUID { return uuid.Nil() }},
		{"이미 사라진 세션", func(*testing.T, *pfEnv, app.LoginResult) uuid.UUID { return uuid.NewV7() }},
		{"다른 회원의 세션", func(t *testing.T, e *pfEnv, other app.LoginResult) uuid.UUID { return e.sid(t, other) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newPfEnv(t)
			m := e.active(t, "kimtest")
			stranger := e.active(t, "othertest")
			e.login(t, "kimtest")
			e.login(t, "kimtest")
			strangerLogin := e.login(t, "othertest")
			strangerSID := e.sid(t, strangerLogin)

			sid := tc.sid(t, e, strangerLogin)
			got, err := e.change(m, sid, auPass, pfNewPass)
			if err != nil {
				t.Fatalf("ChangePassword: %v", err)
			}
			ids := e.sessionsOf(m)
			if len(ids) != 1 {
				t.Fatalf("세션 = %v, 새 세션 하나만 남아야 한다", ids)
			}
			_, gotSID, _ := e.tokens.VerifySession(got.AccessToken)
			if gotSID != ids[0] || gotSID == uuid.Nil() || gotSID == sid {
				t.Fatalf("새 토큰 sid = %v (요청 sid %v, 세션 %v)", gotSID, sid, ids)
			}
			// 남의 세션은 건드리지 않는다(회전도 삭제도 없음).
			if len(e.sessionsOf(stranger)) != 1 {
				t.Fatal("다른 회원의 세션이 지워졌다")
			}
			for _, tok := range e.w.tokens {
				if tok.SessionID == strangerSID && tok.RotatedAt != nil {
					t.Fatal("다른 회원의 현재 토큰이 회전됐다")
				}
			}
			if _, err := e.auth.Refresh(context.Background(), got.RefreshToken); err != nil {
				t.Fatalf("새 세션 갱신: %v", err)
			}
		})
	}
}

func TestChangePassword_EP22_RequiredFieldsComeFirst(t *testing.T) {
	tests := []struct {
		name          string
		current, next string
		want          []fieldProblem
	}{
		{"둘 다 빈 값", "", "", []fieldProblem{
			{Field: "currentPassword", Code: domain.CodeRequired}, {Field: "newPassword", Code: domain.CodeRequired}}},
		{"현재 비밀번호만 빈 값", "", pfNewPass, []fieldProblem{{Field: "currentPassword", Code: domain.CodeRequired}}},
		{"새 비밀번호만 빈 값", auPass, "", []fieldProblem{{Field: "newPassword", Code: domain.CodeRequired}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newPfEnv(t)
			m := e.active(t, "kimtest")
			_, err := e.change(m, uuid.NewV7(), tc.current, tc.next)
			pfRequireFields(t, err, tc.want...)
			if e.w.verifyCalls != 0 || e.recheckCount(m) != 0 {
				t.Fatal("빈 값은 비밀번호 확인 전에 거부해야 한다")
			}
		})
	}

	t.Run("잠금 중이어도 빈 값은 422다", func(t *testing.T) {
		e := newPfEnv(t)
		m := e.active(t, "kimtest")
		for range app.RecheckFailureLimit {
			_, _ = e.change(m, uuid.Nil(), auOther, pfNewPass)
		}
		_, err := e.change(m, uuid.Nil(), "", pfNewPass)
		pfRequireFields(t, err, fieldProblem{Field: "currentPassword", Code: domain.CodeRequired})
	})
}

func TestChangePassword_Q223_WrongCurrentPasswordIs403AndChangesNothing(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")
	a, b := e.login(t, "kimtest"), e.login(t, "kimtest")

	_, err := e.change(m, e.sid(t, a), auOther, pfNewPass)
	if !errors.Is(err, app.ErrCurrentPasswordIncorrect) {
		t.Fatalf("err = %v, want ErrCurrentPasswordIncorrect", err)
	}
	if e.recheckCount(m) != 1 {
		t.Fatalf("재확인 실패 수 = %d, want 1(오류여도 기록은 커밋)", e.recheckCount(m))
	}
	if e.w.members[m.ID].PasswordHash != auHash(auPass) || len(e.sessionsOf(m)) != 2 {
		t.Fatal("거부했는데 비밀번호나 세션이 바뀌었다")
	}
	if e.w.hashCalls != 0 {
		t.Fatal("거부했는데 새 비밀번호를 해시했다")
	}
	// 로그인 실패 계수와 별개다.
	if len(e.w.failures) != 1 {
		t.Fatalf("계수 맵 = %+v, 재확인 계수 하나뿐이어야 한다", e.w.failures)
	}
	if _, err := e.auth.Refresh(context.Background(), b.RefreshToken); err != nil {
		t.Fatalf("다른 기기 갱신: %v", err)
	}
}

func TestChangePassword_Q223_FiveWrongThenLockedAndTheLoginSessionSurvives(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")
	login := e.login(t, "kimtest")
	sid := e.sid(t, login)

	for i := 1; i <= app.RecheckFailureLimit; i++ {
		if _, err := e.change(m, sid, auOther, pfNewPass); !errors.Is(err, app.ErrCurrentPasswordIncorrect) {
			t.Fatalf("%d번째: err = %v, want 403", i, err)
		}
	}
	_, err := e.change(m, sid, auOther, pfNewPass)
	var le app.CurrentPasswordLockedError
	if !errors.As(err, &le) || le.After != app.RecheckLockDuration {
		t.Fatalf("6번째: err = %v, want CurrentPasswordLockedError{15m}", err)
	}
	// 올바른 비밀번호도 거부한다.
	if _, err := e.change(m, sid, auPass, pfNewPass); !errors.As(err, &le) {
		t.Fatalf("잠금 중 올바른 비밀번호: err = %v, want locked", err)
	}
	// 잠금 중에도 로그인 세션은 유지되고 로그인 실패 계수와 별개다(Q-223).
	if e.w.members[m.ID].PasswordHash != auHash(auPass) {
		t.Fatal("잠금 중에 비밀번호가 바뀌었다")
	}
	if _, err := e.auth.Refresh(context.Background(), login.RefreshToken); err != nil {
		t.Fatalf("잠금 중 갱신: %v", err)
	}
	if _, err := e.auth.Login(context.Background(), "kimtest", auPass); err != nil {
		t.Fatalf("잠금 중 로그인: %v", err)
	}
	if _, ok := e.w.failures["kimtest"]; ok {
		t.Fatal("재확인 실패가 로그인 실패 계수에 섞였다")
	}

	// 잠금 판정은 새 비밀번호 검사보다 먼저다(정책 위반 값을 보내도 429).
	if _, err := e.change(m, sid, auPass, "short"); !errors.As(err, &le) {
		t.Fatalf("잠금 중 정책 위반 값: err = %v, want locked", err)
	}

	// 15분 정각에 풀린다.
	e.clk.Advance(app.RecheckLockDuration - time.Nanosecond)
	if _, err := e.change(m, sid, auPass, pfNewPass); !errors.As(err, &le) || le.After != time.Nanosecond {
		t.Fatalf("정각 직전: err = %v, want locked with 1ns", err)
	}
	e.clk.Advance(time.Nanosecond)
	if _, err := e.change(m, sid, auPass, pfNewPass); err != nil {
		t.Fatalf("15분 정각: %v", err)
	}
	if e.recheckCount(m) != 0 {
		t.Fatalf("성공 뒤 계수 = %d", e.recheckCount(m))
	}
}

func TestChangePassword_Q223_SuccessResetsTheCount(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")
	for range app.RecheckFailureLimit - 1 {
		_, _ = e.change(m, uuid.Nil(), auOther, pfNewPass)
	}
	if _, err := e.change(m, uuid.Nil(), auPass, pfNewPass); err != nil {
		t.Fatal(err)
	}
	if e.recheckCount(m) != 0 {
		t.Fatalf("계수 = %d, want 0", e.recheckCount(m))
	}
}

func TestChangePassword_Q80_NewPasswordPolicyIs422AndDoesNotCountAsAFailure(t *testing.T) {
	tests := []struct {
		name, next, code string
	}{
		{"8자 미만", "Ab1", domain.CodePasswordPolicyViolation},
		{"숫자 없음", "OnlyLettersHere", domain.CodePasswordPolicyViolation},
		{"영문자 없음", "1234567890", domain.CodePasswordPolicyViolation},
		{"65자", strings.Repeat("a1", 33), domain.CodePasswordPolicyViolation},
		{"로그인 식별자와 같음", "kimtest99", domain.CodePasswordSameAsLoginID},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newPfEnv(t)
			m := e.active(t, "kimtest99")
			login := e.login(t, "kimtest99")
			// 앞선 실패 3회는 현재 비밀번호가 맞으면 0이 된다("현재 비밀번호는 맞았으므로 실패 수는 0").
			for range 3 {
				_, _ = e.change(m, e.sid(t, login), auOther, pfNewPass)
			}
			_, err := e.change(m, e.sid(t, login), auPass, tc.next)
			pfRequireFields(t, err, fieldProblem{Field: "newPassword", Code: tc.code})
			if c := auAsCoded(t, err); c.Kind() != "validation" {
				t.Fatalf("Kind = %s", c.Kind())
			}
			if e.recheckCount(m) != 0 {
				t.Fatalf("정책 위반 뒤 실패 수 = %d, want 0(커밋돼야 한다)", e.recheckCount(m))
			}
			if e.w.members[m.ID].PasswordHash != auHash(auPass) || len(e.sessionsOf(m)) != 1 {
				t.Fatal("거부했는데 비밀번호나 세션이 바뀌었다")
			}
		})
	}
}

func TestChangePassword_Q80_PolicyViolationParamsAreForwarded(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")
	_, err := e.change(m, uuid.Nil(), auPass, "Ab1")
	got := pfFieldProblems(err)
	if len(got) != 1 || got[0].Params["minLength"] != domain.PasswordMinLen || got[0].Params["maxLength"] != domain.PasswordMaxLen {
		t.Fatalf("params = %+v", got)
	}
	var fe domain.FieldError
	if !errors.As(err, &fe) {
		t.Fatalf("errors.As(domain.FieldError) 실패: %v", err)
	}
	if fe.Field() != domain.FieldPassword {
		t.Fatalf("원본 필드 오류의 필드 = %q", fe.Field())
	}
}

func TestChangePassword_BR09_InactiveAndUnknownMembers(t *testing.T) {
	e := newPfEnv(t)
	if _, err := e.change(domain.Member{ID: uuid.NewV7()}, uuid.Nil(), auPass, pfNewPass); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("없는 회원: err = %v", err)
	}
	pending := e.seed.seed(t, "pendingone", "pending@example.com", domain.StatusPendingVerification, auNow)
	if _, err := e.change(pending, uuid.Nil(), auPass, pfNewPass); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("활성이 아닌 회원: err = %v, want ErrInvalidTransition", err)
	}
}

func TestChangePassword_NFR21_InfrastructureFailuresRollBackEverything(t *testing.T) {
	ops := []string{
		"Members.Lock", "Recheck.Get", "Hasher.Verify", "Recheck.Clear", "Hasher.Hash", "Members.ChangePasswordHash",
		"Sessions.DeleteOthers", "Sessions.RotateCurrent", "Secrets.New", "Sessions.IssueToken", "Tokens.Issue",
	}
	for _, op := range ops {
		t.Run(op, func(t *testing.T) {
			e := newPfEnv(t)
			m := e.active(t, "kimtest")
			a, _ := e.login(t, "kimtest"), e.login(t, "kimtest")
			before := e.w.snapshot()
			e.w.fail[op] = errAu
			got, err := e.change(m, e.sid(t, a), auPass, pfNewPass)
			if !errors.Is(err, errAu) || got.AccessToken != "" {
				t.Fatalf("got=%+v err=%v, want errAu", got, err)
			}
			if !reflect.DeepEqual(e.w.members, before.members) || !reflect.DeepEqual(e.w.sessions, before.sessions) ||
				!reflect.DeepEqual(e.w.tokens, before.tokens) || !reflect.DeepEqual(e.w.failures, before.failures) {
				t.Fatal("실패했는데 상태가 되돌려지지 않았다")
			}
		})
	}

	t.Run("Recheck.Record(틀린 비밀번호)", func(t *testing.T) {
		e := newPfEnv(t)
		m := e.active(t, "kimtest")
		e.w.fail["Recheck.Record"] = errAu
		if _, err := e.change(m, uuid.Nil(), auOther, pfNewPass); !errors.Is(err, errAu) {
			t.Fatalf("err = %v, want errAu", err)
		}
	})
	t.Run("Sessions.Create(sid 없음)", func(t *testing.T) {
		e := newPfEnv(t)
		m := e.active(t, "kimtest")
		e.login(t, "kimtest")
		before := e.w.snapshot()
		e.w.fail["Sessions.Create"] = errAu
		if _, err := e.change(m, uuid.Nil(), auPass, pfNewPass); !errors.Is(err, errAu) {
			t.Fatalf("err = %v, want errAu", err)
		}
		if !reflect.DeepEqual(e.w.sessions, before.sessions) || e.w.members[m.ID].PasswordHash != auHash(auPass) {
			t.Fatal("되돌려지지 않았다")
		}
	})
}

func TestChangePassword_NFR23_ExpiresInNeverNegative(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")
	deps := pfDeps(e.w, e.clk, e.tokens, e.events)
	deps.Tokens = pfPastIssuer{now: auNow}
	deps.NewID = uuid.NewV7
	got, err := app.NewProfile(deps).ChangePassword(context.Background(), m.ID, uuid.Nil(), auPass, pfNewPass)
	if err != nil {
		t.Fatal(err)
	}
	if got.ExpiresIn != 0 {
		t.Fatalf("ExpiresIn = %d, want 0", got.ExpiresIn)
	}
}

func TestChangePassword_EP22_FieldErrorMessagesNameTheRequestField(t *testing.T) {
	e := newPfEnv(t)
	m := e.active(t, "kimtest")
	_, err := e.change(m, uuid.Nil(), "", pfNewPass)
	if err == nil || !strings.Contains(err.Error(), "currentPassword") || strings.Contains(err.Error(), pfNewPass) {
		t.Fatalf("Error() = %v", err)
	}
	var fe domain.FieldError
	if !errors.As(err, &fe) {
		t.Fatalf("원본 도메인 필드 오류로 풀리지 않는다: %v", err)
	}
}
