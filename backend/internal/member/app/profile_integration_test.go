//go:build integration

package app_test

// 내 정보·시간대·비밀번호 변경 통합 시험(BE-16, UC-03, AC-07~AC-09, BR-06, Q-79, Q-136, Q-223, ADR-08, TEST-03, TEST-04).
// 실제 PostgreSQL 저장소, 실제 events.Dispatcher(구독자가 db.TxFromContext로 같은 트랜잭션을 본다), 실제 argon2id
// (auth.Hasher), 실제 auth.Tokens 위에서 app.Profile과 app.Auth를 함께 돌린다. 시각은 고정 시계(UTC)이고
// 시간대는 이름으로만 쓴다(호스트 TZ와 무관). 시험 DB 생성이 느려 최상위 시험마다 DB 하나를 공유하고
// 하위 시험은 서로 다른 로그인 식별자를 쓴다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/member/app/

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	memberapi "tcalendar/backend/internal/member/api"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/platform/events"
)

// pfItEvents는 조립 루트의 memberEventsAdapter와 같은 일을 한다(app 포트 → member/api 이벤트 발행).
type pfItEvents struct{ d *events.Dispatcher }

func (a pfItEvents) MemberTimeZoneChanged(ctx context.Context, id uuid.UUID, oldTZ, newTZ string, at time.Time) error {
	return a.d.Publish(ctx, memberapi.MemberTimeZoneChanged{MemberID: id, Old: oldTZ, New: newTZ, At: at})
}

// pfItEnv는 app.Auth 환경(auItEnv) 위에 Profile과 Dispatcher 구독자를 얹는다.
type pfItEnv struct {
	*auItEnv
	profile *app.Profile

	mu       sync.Mutex
	received []memberapi.MemberTimeZoneChanged
	sawTx    []bool
	failSub  error // 두 번째 구독자가 돌려줄 오류
}

func newPfItEnv(t *testing.T) *pfItEnv {
	t.Helper()
	base := newAuItEnv(t)
	e := &pfItEnv{auItEnv: base}
	if _, err := base.pool.Exec(context.Background(), `CREATE TABLE event_probe (member_id uuid NOT NULL, new_tz text NOT NULL)`); err != nil {
		t.Fatal(err)
	}

	d := events.NewDispatcher()
	events.Subscribe(d, "probe", func(ctx context.Context, ev memberapi.MemberTimeZoneChanged) error {
		tx, ok := db.TxFromContext(ctx)
		e.mu.Lock()
		e.received = append(e.received, ev)
		e.sawTx = append(e.sawTx, ok)
		e.mu.Unlock()
		if !ok {
			return db.ErrNoTransaction
		}
		_, err := tx.Exec(ctx, `INSERT INTO event_probe (member_id, new_tz) VALUES ($1, $2)`, ev.MemberID, ev.New)
		return err
	})
	events.Subscribe(d, "failing", func(context.Context, memberapi.MemberTimeZoneChanged) error {
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.failSub
	})

	recheck := app.NewRecheck(app.RecheckDeps{Failures: base.repos.RecheckFailures, Verifier: base.hasher, Clock: base.clk})
	e.profile = app.NewProfile(app.ProfileDeps{
		Tx: base.tx, Members: base.repos.Members, Sessions: base.repos.Sessions, Rotator: base.repos.Sessions,
		Recheck: recheck, Hasher: base.hasher, Tokens: base.tokens, Secrets: auItSecrets{},
		Events: pfItEvents{d: d}, Clock: base.clk,
	})
	return e
}

func (e *pfItEnv) probeRows(t *testing.T) int {
	t.Helper()
	return e.count(t, "SELECT count(*) FROM event_probe")
}

func (e *pfItEnv) dbString(t *testing.T, query string, args ...any) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), query, args...).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (e *pfItEnv) timeZoneOf(t *testing.T, id uuid.UUID) string {
	return e.dbString(t, "SELECT time_zone FROM members WHERE id = $1", id)
}

func (e *pfItEnv) change(m domain.Member, sid uuid.UUID, current, next string) (app.LoginResult, error) {
	return e.profile.ChangePassword(context.Background(), m.ID, sid, current, next)
}

func (e *pfItEnv) sidOf(t *testing.T, res app.LoginResult) uuid.UUID {
	t.Helper()
	_, sid, err := e.tokens.VerifySession(res.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	return sid
}

func (e *pfItEnv) loginOK(t *testing.T, id, pw string) app.LoginResult {
	t.Helper()
	res, err := e.login(id, pw)
	if err != nil {
		t.Fatalf("로그인 %s 실패: %v", id, err)
	}
	return res
}

func (e *pfItEnv) recheckCount(t *testing.T, id uuid.UUID) int {
	return e.count(t, "SELECT coalesce(sum(failure_count), 0) FROM password_recheck_failures WHERE member_id = $1", id)
}

func ptrStr(s string) *string { return &s }

// ---------------------------------------------------------------------
// 완료 조건 1: EP-20 (AC-07, BR-54, Q-108)
// ---------------------------------------------------------------------

func TestProfileIT_AC07_BR54_Q108_MeShowsOnlyTheAuthenticatedEmail(t *testing.T) {
	e := newPfItEnv(t)
	ctx := context.Background()
	m := e.active(t, "me_user")
	other := e.active(t, "me_other")

	// 이메일 변경 대기(EMAIL_CHANGE 링크, 새 주소)를 만든다.
	target, err := domain.NewEmail("Pending.New@Example.com")
	if err != nil {
		t.Fatal(err)
	}
	link, err := domain.NewLink(domain.LinkEmailChange, target, auNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.run(func(ctx context.Context) error {
		_, err := e.repos.Links.Create(ctx, app.LinkRecord{ID: uuid.NewV7(), MemberID: m.ID, Link: link})
		return err
	}); err != nil {
		t.Fatalf("변경 대기 링크 생성: %v", err)
	}
	if n := e.count(t, "SELECT count(*) FROM member_links WHERE member_id = $1 AND purpose = 'EMAIL_CHANGE'", m.ID); n != 1 {
		t.Fatalf("변경 대기 링크 %d개", n)
	}

	got, err := e.profile.Me(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := app.MeView{ID: m.ID, LoginID: "me_user", Email: "me_user@example.com", DisplayName: "표시", TimeZone: "Asia/Seoul"}
	if got != want {
		t.Fatalf("Me = %+v, want %+v", got, want)
	}
	if got.ID == other.ID {
		t.Fatal("다른 회원의 정보")
	}
	if _, err := e.profile.Me(ctx, uuid.NewV7()); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("없는 회원: %v", err)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 2: EP-21 (BR-06, Q-136, ADR-08)
// ---------------------------------------------------------------------

func TestProfileIT_BR06_Q136_TimeZoneChangePublishesInTheSameTransaction(t *testing.T) {
	e := newPfItEnv(t)
	ctx := context.Background()

	t.Run("지원하는 값은 저장되고 이벤트가 같은 트랜잭션에서 1회 발행된다", func(t *testing.T) {
		m := e.active(t, "tz_user")
		got, err := e.profile.Update(ctx, m.ID, app.ProfileUpdate{TimeZone: ptrStr("America/New_York")})
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
		if got.TimeZone != "America/New_York" || e.timeZoneOf(t, m.ID) != "America/New_York" {
			t.Fatalf("저장 = %+v / %s", got, e.timeZoneOf(t, m.ID))
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		last := len(e.received) - 1
		if last < 0 || e.received[last].MemberID != m.ID || e.received[last].Old != "Asia/Seoul" ||
			e.received[last].New != "America/New_York" || !e.received[last].At.Equal(auNow) {
			t.Fatalf("이벤트 = %+v", e.received)
		}
		if !e.sawTx[last] {
			t.Fatal("구독자가 db.TxFromContext로 트랜잭션을 보지 못했다")
		}
		if n := e.count(t, "SELECT count(*) FROM event_probe WHERE member_id = $1 AND new_tz = 'America/New_York'", m.ID); n != 1 {
			t.Fatalf("구독자가 쓴 행 %d개, want 1(커밋됨)", n)
		}
	})

	t.Run("구독자가 실패하면 시간대와 표시 이름 변경이 모두 롤백된다", func(t *testing.T) {
		m := e.active(t, "tz_fail")
		boom := errors.New("구독자 실패")
		e.mu.Lock()
		e.failSub = boom
		e.mu.Unlock()
		t.Cleanup(func() { e.mu.Lock(); e.failSub = nil; e.mu.Unlock() })
		before := e.probeRows(t)

		_, err := e.profile.Update(ctx, m.ID, app.ProfileUpdate{DisplayName: ptrStr("바뀌면 안 됨"), TimeZone: ptrStr("Europe/London")})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want boom", err)
		}
		if e.timeZoneOf(t, m.ID) != "Asia/Seoul" || e.dbString(t, "SELECT display_name FROM members WHERE id = $1", m.ID) != "표시" {
			t.Fatal("롤백되지 않았다")
		}
		if e.probeRows(t) != before {
			t.Fatal("첫 구독자의 행이 롤백되지 않았다")
		}
	})

	t.Run("같은 값이거나 이름만 바꾸면 이벤트가 없다", func(t *testing.T) {
		m := e.active(t, "tz_same")
		e.mu.Lock()
		before := len(e.received)
		e.mu.Unlock()
		for _, in := range []app.ProfileUpdate{
			{TimeZone: ptrStr("Asia/Seoul")},
			{DisplayName: ptrStr("새 이름")},
			{},
		} {
			if _, err := e.profile.Update(ctx, m.ID, in); err != nil {
				t.Fatalf("Update %+v: %v", in, err)
			}
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		if len(e.received) != before {
			t.Fatalf("이벤트 %d건이 더 발행됐다", len(e.received)-before)
		}
		if e.dbString(t, "SELECT display_name FROM members WHERE id = $1", m.ID) != "새 이름" {
			t.Fatal("이름이 저장되지 않았다")
		}
	})

	t.Run("지원하지 않는 시간대는 필드 오류이고 저장·이벤트가 없다", func(t *testing.T) {
		m := e.active(t, "tz_bad")
		e.mu.Lock()
		before := len(e.received)
		e.mu.Unlock()
		for _, tz := range []string{"Mars/Olympus", "", "Local", "../Asia/Seoul"} {
			_, err := e.profile.Update(ctx, m.ID, app.ProfileUpdate{TimeZone: ptrStr(tz)})
			var fe domain.FieldError
			if !errors.As(err, &fe) || fe.Field() != domain.FieldTimeZone || fe.Code() != domain.CodeTimeZoneUnsupported {
				t.Fatalf("tz=%q: err = %v, want TIME_ZONE_UNSUPPORTED", tz, err)
			}
		}
		if e.timeZoneOf(t, m.ID) != "Asia/Seoul" {
			t.Fatal("거부했는데 저장됐다")
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		if len(e.received) != before {
			t.Fatal("거부했는데 이벤트가 발행됐다")
		}
	})

	t.Run("별칭은 받은 이름 그대로 저장한다(Q-136)", func(t *testing.T) {
		m := e.active(t, "tz_alias")
		if _, err := e.profile.Update(ctx, m.ID, app.ProfileUpdate{TimeZone: ptrStr("Asia/Calcutta")}); err != nil {
			t.Fatal(err)
		}
		if e.timeZoneOf(t, m.ID) != "Asia/Calcutta" {
			t.Fatalf("저장 = %s", e.timeZoneOf(t, m.ID))
		}
	})

	t.Run("표시 이름 검증은 DB에 닿기 전에 거부한다", func(t *testing.T) {
		m := e.active(t, "name_bad")
		for _, name := range []string{"", "   ", "가나다라마바사아자차카타파하가나다라마바사아자차카타파하가나다라마"} {
			_, err := e.profile.Update(ctx, m.ID, app.ProfileUpdate{DisplayName: ptrStr(name)})
			var fe domain.FieldError
			if !errors.As(err, &fe) || fe.Field() != domain.FieldDisplayName {
				t.Fatalf("name=%q: err = %v", name, err)
			}
		}
		if e.dbString(t, "SELECT display_name FROM members WHERE id = $1", m.ID) != "표시" {
			t.Fatal("거부했는데 저장됐다")
		}
	})
}

// ---------------------------------------------------------------------
// 완료 조건 3: 재확인 잠금 (Q-223)
// ---------------------------------------------------------------------

func TestProfileIT_Q223_RecheckLockKeepsTheSessionAndIsSeparateFromLoginFailures(t *testing.T) {
	e := newPfItEnv(t)
	e.clk.Set(auNow)
	m := e.active(t, "lock_user")
	login := e.loginOK(t, "lock_user", auPass)
	sid := e.sidOf(t, login)

	for i := 1; i <= app.RecheckFailureLimit; i++ {
		_, err := e.change(m, sid, auOther, "NewPassw0rd1")
		if !errors.Is(err, app.ErrCurrentPasswordIncorrect) {
			t.Fatalf("%d번째: err = %v, want 403", i, err)
		}
	}
	if n := e.recheckCount(t, m.ID); n != 5 {
		t.Fatalf("저장된 재확인 실패 수 = %d (오류여도 커밋돼야 한다)", n)
	}
	if n := e.count(t, "SELECT count(*) FROM login_failures"); n != 0 {
		t.Fatalf("재확인 실패가 로그인 실패 계수에 섞였다: %d", n)
	}

	_, err := e.change(m, sid, auOther, "NewPassw0rd1")
	var le app.CurrentPasswordLockedError
	if !errors.As(err, &le) || le.After != app.RecheckLockDuration {
		t.Fatalf("6번째: err = %v, want locked 15m", err)
	}
	if _, err := e.change(m, sid, auPass, "NewPassw0rd1"); !errors.As(err, &le) {
		t.Fatalf("잠금 중 올바른 비밀번호: err = %v, want locked", err)
	}
	if n := e.recheckCount(t, m.ID); n != 5 {
		t.Fatalf("잠금 중 시도가 계수를 바꿨다: %d", n)
	}

	// 로그인 세션은 유지된다: 갱신과 로그인이 된다.
	next, err := e.refresh(login.RefreshToken)
	if err != nil {
		t.Fatalf("잠금 중 Refresh: %v", err)
	}
	e.loginOK(t, "lock_user", auPass)
	if e.sessionCount(t, m.ID) != 2 {
		t.Fatalf("세션 %d개, want 2", e.sessionCount(t, m.ID))
	}
	if hash := e.dbString(t, "SELECT password_hash FROM members WHERE id = $1", m.ID); hash == "" {
		t.Fatal("해시가 비었다")
	}
	_, _ = next, sid

	// 정각 직전에는 잠겨 있고 15분 정각에 풀린다.
	e.clk.Advance(app.RecheckLockDuration - time.Nanosecond)
	if _, err := e.change(m, sid, auPass, "NewPassw0rd1"); !errors.As(err, &le) || le.After != time.Nanosecond {
		t.Fatalf("정각 직전: err = %v, want locked 1ns", err)
	}
	e.clk.Advance(time.Nanosecond)
	if _, err := e.change(m, sid, auPass, "NewPassw0rd1"); err != nil {
		t.Fatalf("15분 정각: %v", err)
	}
	if n := e.count(t, "SELECT count(*) FROM password_recheck_failures WHERE member_id = $1", m.ID); n != 0 {
		t.Fatalf("성공 뒤 계수 행 %d개", n)
	}
}

func TestProfileIT_Q223_WindowRestartAndSuccessReset(t *testing.T) {
	e := newPfItEnv(t)
	e.clk.Set(auNow)
	m := e.active(t, "win_user")
	for range app.RecheckFailureLimit {
		_, _ = e.change(m, uuid.Nil(), auOther, "NewPassw0rd1")
	}
	e.clk.Advance(app.RecheckLockDuration) // 마지막 실패 + 15분 정각
	if _, err := e.change(m, uuid.Nil(), auOther, "NewPassw0rd1"); !errors.Is(err, app.ErrCurrentPasswordIncorrect) {
		t.Fatalf("풀린 뒤 실패: %v", err)
	}
	if n := e.recheckCount(t, m.ID); n != 1 {
		t.Fatalf("창이 지난 뒤 실패 수 = %d, want 1", n)
	}

	m2 := e.active(t, "reset_user")
	for range app.RecheckFailureLimit - 1 {
		_, _ = e.change(m2, uuid.Nil(), auOther, "NewPassw0rd1")
	}
	if _, err := e.change(m2, uuid.Nil(), auPass, "NewPassw0rd1"); err != nil {
		t.Fatal(err)
	}
	if n := e.recheckCount(t, m2.ID); n != 0 {
		t.Fatalf("성공 뒤 실패 수 = %d", n)
	}
}

func TestProfileIT_Q223_ConcurrentWrongAttemptsNeverExceedTheLimit(t *testing.T) {
	e := newPfItEnv(t)
	e.clk.Set(auNow)
	m := e.active(t, "race_user")

	const attempts = 12
	var wg sync.WaitGroup
	results := make(chan error, attempts)
	for range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.change(m, uuid.Nil(), auOther, "NewPassw0rd1")
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	var incorrect, locked int
	for err := range results {
		var le app.CurrentPasswordLockedError
		switch {
		case errors.Is(err, app.ErrCurrentPasswordIncorrect):
			incorrect++
		case errors.As(err, &le):
			locked++
		default:
			t.Fatalf("예상 밖 결과: %v", err)
		}
	}
	if incorrect != app.RecheckFailureLimit || locked != attempts-app.RecheckFailureLimit {
		t.Fatalf("403 %d건, 429 %d건, want %d와 %d(회원 행 잠금으로 직렬화)", incorrect, locked, app.RecheckFailureLimit, attempts-app.RecheckFailureLimit)
	}
	if n := e.recheckCount(t, m.ID); n != app.RecheckFailureLimit {
		t.Fatalf("저장된 실패 수 = %d", n)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 4: 비밀번호 변경과 기기 (AC-09, Q-79)
// ---------------------------------------------------------------------

func TestProfileIT_AC09_Q79_ChangeOnDeviceAEndsDeviceBAndKeepsA(t *testing.T) {
	e := newPfItEnv(t)
	e.clk.Set(auNow)
	m := e.active(t, "dev_user")
	a := e.loginOK(t, "dev_user", auPass)
	b := e.loginOK(t, "dev_user", auPass)
	aSID, bSID := e.sidOf(t, a), e.sidOf(t, b)
	if aSID == bSID {
		t.Fatal("기기마다 세션이 달라야 한다")
	}

	const newPass = "NewPassw0rd1"
	res, err := e.change(m, aSID, auPass, newPass)
	if err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if gotID, gotSID, err := e.tokens.VerifySession(res.AccessToken); err != nil || gotID != m.ID || gotSID != aSID {
		t.Fatalf("새 Access Token = (%v, %v, %v)", gotID, gotSID, err)
	}
	if res.RefreshToken == "" || res.RefreshToken == a.RefreshToken {
		t.Fatal("새 Refresh Token이 없거나 옛 값이다")
	}
	if n := e.count(t, "SELECT count(*) FROM refresh_tokens WHERE session_id = $1 AND rotated_at IS NULL", aSID); n != 1 {
		t.Fatalf("A의 현재 토큰 %d개, want 1", n)
	}
	if n := e.count(t, "SELECT count(*) FROM refresh_tokens WHERE session_id = $1 AND rotated_at IS NOT NULL", aSID); n != 1 {
		t.Fatalf("A의 회전된 토큰 %d개, want 1", n)
	}
	if e.sessionCount(t, m.ID) != 1 {
		t.Fatalf("세션 %d개, want 1(B 삭제)", e.sessionCount(t, m.ID))
	}

	// B의 갱신은 실패한다.
	if _, err := e.refresh(b.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
		t.Fatalf("B Refresh: %v, want ErrRefreshTokenInvalid", err)
	}
	// A는 응답의 새 토큰으로 계속 쓴다.
	next, err := e.refresh(res.RefreshToken)
	if err != nil {
		t.Fatalf("A 새 Refresh: %v", err)
	}
	if _, nextSID, _ := e.tokens.VerifySession(next.AccessToken); nextSID != aSID {
		t.Fatalf("갱신된 세션 = %v", nextSID)
	}
	// 옛 A Refresh Token은 재사용으로 감지돼 세션이 폐기된다.
	if _, err := e.refresh(a.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
		t.Fatalf("옛 A Refresh: %v, want 재사용 감지", err)
	}
	if e.sessionCount(t, m.ID) != 0 {
		t.Fatal("재사용 감지 뒤 세션이 남았다")
	}

	// 새 비밀번호로 로그인되고 옛 비밀번호로는 안 된다.
	e.loginOK(t, "dev_user", newPass)
	if _, err := e.login("dev_user", auPass); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatalf("옛 비밀번호 로그인: %v", err)
	}
	// 해시는 평문이 아니고 argon2id다.
	if h := e.dbString(t, "SELECT password_hash FROM members WHERE id = $1", m.ID); len(h) < 20 || h == newPass || h[:10] != "$argon2id$" {
		t.Fatalf("password_hash = %q", h)
	}
}

func TestProfileIT_Q79_MissingSessionCases(t *testing.T) {
	e := newPfItEnv(t)
	e.clk.Set(auNow)

	t.Run("sid가 없으면(Nil) 다른 세션을 모두 지우고 새 세션을 만든다", func(t *testing.T) {
		m := e.active(t, "nosid_user")
		old1 := e.loginOK(t, "nosid_user", auPass)
		e.loginOK(t, "nosid_user", auPass)
		res, err := e.change(m, uuid.Nil(), auPass, "NewPassw0rd1")
		if err != nil {
			t.Fatal(err)
		}
		sid := e.sidOf(t, res)
		if e.sessionCount(t, m.ID) != 1 || sid == uuid.Nil() {
			t.Fatalf("세션 %d개, sid=%v", e.sessionCount(t, m.ID), sid)
		}
		if _, err := e.refresh(old1.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
			t.Fatalf("옛 세션 Refresh: %v", err)
		}
		if _, err := e.refresh(res.RefreshToken); err != nil {
			t.Fatalf("새 세션 Refresh: %v", err)
		}
	})

	t.Run("세션이 이미 사라졌어도 새 세션으로 이어진다", func(t *testing.T) {
		m := e.active(t, "gone_user")
		a := e.loginOK(t, "gone_user", auPass)
		aSID := e.sidOf(t, a)
		if err := e.run(func(ctx context.Context) error {
			_, err := e.repos.Sessions.Delete(ctx, aSID, m.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		res, err := e.change(m, aSID, auPass, "NewPassw0rd1")
		if err != nil {
			t.Fatal(err)
		}
		if sid := e.sidOf(t, res); sid == aSID || e.sessionCount(t, m.ID) != 1 {
			t.Fatalf("새 sid=%v 세션 %d개", sid, e.sessionCount(t, m.ID))
		}
	})

	t.Run("다른 회원의 sid로는 그 회원의 세션을 건드리지 않는다", func(t *testing.T) {
		m := e.active(t, "mine_user")
		other := e.active(t, "theirs_user")
		theirs := e.loginOK(t, "theirs_user", auPass)
		e.loginOK(t, "mine_user", auPass)
		res, err := e.change(m, e.sidOf(t, theirs), auPass, "NewPassw0rd1")
		if err != nil {
			t.Fatal(err)
		}
		if e.sidOf(t, res) == e.sidOf(t, theirs) {
			t.Fatal("남의 세션을 그대로 썼다")
		}
		if e.sessionCount(t, other.ID) != 1 {
			t.Fatal("다른 회원의 세션이 지워졌다")
		}
		if _, err := e.refresh(theirs.RefreshToken); err != nil {
			t.Fatalf("다른 회원의 Refresh가 깨졌다: %v", err)
		}
	})
}

func TestProfileIT_Q80_EP22_ValidationAndFailuresChangeNothing(t *testing.T) {
	e := newPfItEnv(t)
	e.clk.Set(auNow)
	m := e.active(t, "valid_user1")
	a := e.loginOK(t, "valid_user1", auPass)
	e.loginOK(t, "valid_user1", auPass)
	sid := e.sidOf(t, a)

	fieldOf := func(err error) (string, string) {
		var fe interface {
			Field() string
			Code() string
		}
		if !errors.As(err, &fe) {
			t.Fatalf("필드 오류가 아니다: %v", err)
		}
		return fe.Field(), fe.Code()
	}

	tests := []struct {
		name          string
		current, next string
		field, code   string
	}{
		{"현재 비밀번호 빈 값", "", "NewPassw0rd1", "currentPassword", domain.CodeRequired},
		{"새 비밀번호 빈 값", auPass, "", "newPassword", domain.CodeRequired},
		{"정책 위반", auPass, "short1", "newPassword", domain.CodePasswordPolicyViolation},
		{"로그인 식별자와 같음", auPass, "valid_user1", "newPassword", domain.CodePasswordSameAsLoginID},
	}
	for _, tc := range tests {
		_, err := e.change(m, sid, tc.current, tc.next)
		if f, c := fieldOf(err); f != tc.field || c != tc.code {
			t.Fatalf("%s: %s/%s, want %s/%s", tc.name, f, c, tc.field, tc.code)
		}
		if e.sessionCount(t, m.ID) != 2 {
			t.Fatalf("%s: 세션이 바뀌었다", tc.name)
		}
		if n := e.recheckCount(t, m.ID); n != 0 {
			t.Fatalf("%s: 재확인 실패 수 %d, want 0", tc.name, n)
		}
	}
	e.loginOK(t, "valid_user1", auPass) // 비밀번호가 그대로다.

	// 정책 위반 직전의 실패는 올바른 현재 비밀번호로 0이 된다(커밋 확인).
	_, _ = e.change(m, sid, auOther, "NewPassw0rd1")
	_, _ = e.change(m, sid, auOther, "NewPassw0rd1")
	if n := e.recheckCount(t, m.ID); n != 2 {
		t.Fatalf("실패 수 = %d, want 2", n)
	}
	if _, err := e.change(m, sid, auPass, "short1"); err == nil {
		t.Fatal("정책 위반이어야 한다")
	}
	if n := e.recheckCount(t, m.ID); n != 0 {
		t.Fatalf("정책 위반 뒤 실패 수 = %d, want 0", n)
	}
}

func TestProfileIT_BR09_InactiveMembersCannotChangeAnything(t *testing.T) {
	e := newPfItEnv(t)
	ctx := context.Background()
	pending := e.seed(t, "pend_user", "pend@example.com", domain.StatusPendingVerification, auNow, "")
	withdrawn := e.seed(t, "gone_member", "gone@example.com", domain.StatusWithdrawn, auNow, "")
	for _, m := range []domain.Member{pending, withdrawn} {
		if _, err := e.change(m, uuid.Nil(), auPass, "NewPassw0rd1"); !errors.Is(err, domain.ErrInvalidTransition) {
			t.Errorf("%s ChangePassword: %v, want ErrInvalidTransition", m.LoginID, err)
		}
		if _, err := e.profile.Update(ctx, m.ID, app.ProfileUpdate{DisplayName: ptrStr("새 이름")}); !errors.Is(err, domain.ErrInvalidTransition) {
			t.Errorf("%s Update: %v, want ErrInvalidTransition", m.LoginID, err)
		}
	}
	if n := e.count(t, "SELECT count(*) FROM auth_sessions"); n != 0 {
		t.Fatalf("세션 %d개가 생겼다", n)
	}
}
