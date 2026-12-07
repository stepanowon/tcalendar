//go:build integration

package app_test

// 워커용 유스케이스 MailJobs 통합 시험(BE-12, BR-09, BR-50, Q-101, Q-131, Q-134, UC-22, ADR-04, 데이터 모델 6.3·7.7절).
// 실제 PostgreSQL 저장소와 db.TxManager 위에서 링크 값 발급과 주기 정리의 경계를 본다.
// 시험 DB 생성이 느려 최상위 시험마다 DB 하나를 만들고 하위 시험은 서로 다른 회원을 쓴다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/member/app/

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
)

// mjRealGen은 실제 링크 값 생성기(platform/auth.NewSecret)를 포트에 잇는다. 조립 루트의 secretsAdapter와 같다.
type mjRealGen struct{}

func (mjRealGen) New() (string, error) { return auth.NewSecret(nil) }

func (e *itEnv) mailJobs(clk clock.Clock) *app.MailJobs {
	return app.NewMailJobs(app.MailJobsDeps{
		Tx: e.tx, Links: e.repos.Links, Secrets: mjHasher{}, Generator: mjRealGen{}, Clock: clk,
		Members: e.repos.Members, MailRecords: e.repos.MailRecords, LoginFailures: e.repos.LoginFailures,
		RecheckFailures: e.repos.RecheckFailures, Sessions: e.repos.Sessions,
	})
}

// link는 회원에게 값 없는 링크 레코드를 issuedAt에 발급한다.
func (e *itEnv) link(t *testing.T, memberID uuid.UUID, purpose domain.LinkPurpose, target domain.Email, issuedAt time.Time) app.LinkRecord {
	t.Helper()
	l, err := domain.NewLink(purpose, target, issuedAt)
	if err != nil {
		t.Fatal(err)
	}
	var rec app.LinkRecord
	err = e.run(t, func(ctx context.Context) error {
		var err error
		rec, err = e.repos.Links.Create(ctx, app.LinkRecord{ID: uuid.NewV7(), MemberID: memberID, Link: l})
		return err
	})
	if err != nil {
		t.Fatalf("링크 생성: %v", err)
	}
	return rec
}

func (e *itEnv) tokenHash(t *testing.T, linkID uuid.UUID) []byte {
	t.Helper()
	var h []byte
	if err := e.pool.QueryRow(context.Background(), "SELECT token_hash FROM member_links WHERE id = $1", linkID).Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

func (e *itEnv) mailRecord(t *testing.T, memberID uuid.UUID, at time.Time) {
	t.Helper()
	if err := e.run(t, func(ctx context.Context) error {
		return e.repos.MailRecords.Record(ctx, memberID, app.MailSignupVerification, at)
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMailJobs_Integration_IssueLinkValue(t *testing.T) {
	env := newItEnv(t)
	clk := clock.NewFixed(mjNow)
	svc := env.mailJobs(clk)
	ctx := context.Background()
	reg := mjNow

	t.Run("NFR28_Q131_RecordsHashAndEveryRetryOverwritesIt", func(t *testing.T) {
		m := env.seed(t, "issue_ok01", "issue-ok01@example.com", domain.StatusPendingVerification, reg, reg)
		rec := env.link(t, m.ID, domain.LinkSignupVerification, domain.Email{}, reg)
		if env.tokenHash(t, rec.ID) != nil {
			t.Fatal("발송 전에는 해시가 없어야 한다")
		}

		first, err := svc.IssueLinkValue(ctx, rec.ID)
		if err != nil || first.Purpose != domain.LinkSignupVerification || first.TargetEmail != "" {
			t.Fatalf("IssueLinkValue = %+v, %v", first, err)
		}
		if len(first.Value) < 22 { // 128비트 이상을 base64url로 쓰면 22자 이상이다(NFR-28)
			t.Errorf("링크 값 길이 = %d, want 22 이상", len(first.Value))
		}
		if got := env.tokenHash(t, rec.ID); !auth.EqualHash(got, auth.HashSecret(first.Value)) {
			t.Fatalf("DB 해시가 값의 SHA-256과 다르다")
		}

		second, err := svc.IssueLinkValue(ctx, rec.ID)
		if err != nil || second.Value == first.Value {
			t.Fatalf("재시도 = %+v, %v, want 새 값", second, err)
		}
		if got := env.tokenHash(t, rec.ID); !auth.EqualHash(got, auth.HashSecret(second.Value)) {
			t.Fatalf("재시도 뒤 DB 해시가 두 번째 값의 해시가 아니다")
		}
		// 앞선 시도의 값은 더 이상 쓸 수 없다.
		err = env.run(t, func(ctx context.Context) error {
			_, err := env.repos.Links.FindValid(ctx, auth.HashSecret(first.Value), domain.LinkSignupVerification, mjNow)
			return err
		})
		if !errors.Is(err, app.ErrNotFound) {
			t.Errorf("이전 값 FindValid = %v, want ErrNotFound", err)
		}
		err = env.run(t, func(ctx context.Context) error {
			_, err := env.repos.Links.FindValid(ctx, auth.HashSecret(second.Value), domain.LinkSignupVerification, mjNow)
			return err
		})
		if err != nil {
			t.Errorf("새 값 FindValid = %v", err)
		}
	})

	t.Run("BR09_Q101_SupersededLinkIsNotSendable", func(t *testing.T) {
		m := env.seed(t, "issue_sup1", "issue-sup1@example.com", domain.StatusPendingVerification, reg, reg)
		old := env.link(t, m.ID, domain.LinkSignupVerification, domain.Email{}, reg)
		// 다시 보내기: 이전 링크를 대체하고 새 링크를 만든다.
		err := env.run(t, func(ctx context.Context) error {
			n, err := env.repos.Links.SupersedeCurrent(ctx, m.ID, domain.LinkSignupVerification, mjNow)
			if err == nil && n != 1 {
				err = fmt.Errorf("대체 건수 = %d, want 1", n)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		fresh := env.link(t, m.ID, domain.LinkSignupVerification, domain.Email{}, reg)

		if _, err := svc.IssueLinkValue(ctx, old.ID); !errors.Is(err, app.ErrLinkNotSendable) {
			t.Fatalf("대체된 링크 IssueLinkValue = %v, want ErrLinkNotSendable", err)
		}
		if env.tokenHash(t, old.ID) != nil {
			t.Error("대체된 링크에 해시가 기록됐다")
		}
		if _, err := svc.IssueLinkValue(ctx, fresh.ID); err != nil {
			t.Fatalf("새 링크 IssueLinkValue = %v", err)
		}
	})

	t.Run("BR09_UsedLinkIsNotSendableAndKeepsItsHash", func(t *testing.T) {
		m := env.seed(t, "issue_use1", "issue-use1@example.com", domain.StatusPendingVerification, reg, reg)
		rec := env.link(t, m.ID, domain.LinkSignupVerification, domain.Email{}, reg)
		issued, err := svc.IssueLinkValue(ctx, rec.ID)
		if err != nil {
			t.Fatal(err)
		}
		err = env.run(t, func(ctx context.Context) error {
			_, err := env.repos.Links.Use(ctx, auth.HashSecret(issued.Value), domain.LinkSignupVerification, mjNow)
			return err
		})
		if err != nil {
			t.Fatalf("Use: %v", err)
		}
		if _, err := svc.IssueLinkValue(ctx, rec.ID); !errors.Is(err, app.ErrLinkNotSendable) {
			t.Fatalf("사용한 링크 IssueLinkValue = %v, want ErrLinkNotSendable", err)
		}
		if got := env.tokenHash(t, rec.ID); !auth.EqualHash(got, auth.HashSecret(issued.Value)) {
			t.Error("사용한 링크의 해시가 바뀌었다")
		}
	})

	t.Run("Q90_Q131_ExpiryBoundaryIsExclusive", func(t *testing.T) {
		tests := []struct {
			name    string
			purpose domain.LinkPurpose
			ttl     time.Duration
			login   string
		}{
			{"가입 인증 24시간", domain.LinkSignupVerification, 24 * time.Hour, "issue_exp1"},
			{"비밀번호 재설정 30분", domain.LinkPasswordReset, 30 * time.Minute, "issue_exp2"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				m := env.seed(t, tt.login, tt.login+"@example.com", domain.StatusPendingVerification, reg, reg)
				rec := env.link(t, m.ID, tt.purpose, domain.Email{}, reg)
				defer clk.Set(mjNow)

				clk.Set(reg.Add(tt.ttl - time.Second))
				if _, err := svc.IssueLinkValue(ctx, rec.ID); err != nil {
					t.Fatalf("만료 1초 전 IssueLinkValue = %v, want 발급", err)
				}
				clk.Set(reg.Add(tt.ttl))
				if _, err := svc.IssueLinkValue(ctx, rec.ID); !errors.Is(err, app.ErrLinkNotSendable) {
					t.Fatalf("만료 시각 IssueLinkValue = %v, want ErrLinkNotSendable", err)
				}
				clk.Set(reg.Add(tt.ttl + time.Hour))
				if _, err := svc.IssueLinkValue(ctx, rec.ID); !errors.Is(err, app.ErrLinkNotSendable) {
					t.Fatalf("만료 뒤 IssueLinkValue = %v, want ErrLinkNotSendable", err)
				}
			})
		}
	})

	t.Run("BR50_DeletedLinkIsNotSendable", func(t *testing.T) {
		if _, err := svc.IssueLinkValue(ctx, uuid.NewV7()); !errors.Is(err, app.ErrLinkNotSendable) {
			t.Fatalf("없는 레코드 IssueLinkValue = %v, want ErrLinkNotSendable", err)
		}
		m := env.seed(t, "issue_del1", "issue-del1@example.com", domain.StatusPendingVerification, reg, reg)
		rec := env.link(t, m.ID, domain.LinkSignupVerification, domain.Email{}, reg)
		err := env.run(t, func(ctx context.Context) error {
			_, err := env.repos.Links.DeleteByMember(ctx, m.ID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.IssueLinkValue(ctx, rec.ID); !errors.Is(err, app.ErrLinkNotSendable) {
			t.Fatalf("지운 링크 IssueLinkValue = %v, want ErrLinkNotSendable", err)
		}
	})

	t.Run("BR51_EmailChangeLinkReturnsTheNewAddress", func(t *testing.T) {
		m := env.seed(t, "issue_chg1", "issue-chg1@example.com", domain.StatusActive, reg, reg)
		target, err := domain.NewEmail("New.Address@Example.com")
		if err != nil {
			t.Fatal(err)
		}
		rec := env.link(t, m.ID, domain.LinkEmailChange, target, reg)
		got, err := svc.IssueLinkValue(ctx, rec.ID)
		if err != nil || got.Purpose != domain.LinkEmailChange || got.TargetEmail != "New.Address@Example.com" {
			t.Fatalf("IssueLinkValue = %+v, %v", got, err)
		}
	})
}

func TestMailJobs_Integration_PurgeExpiredPending(t *testing.T) {
	env := newItEnv(t)
	clk := clock.NewFixed(mjNow)
	svc := env.mailJobs(clk)
	ctx := context.Background()

	type seeded struct {
		name     string
		m        domain.Member
		wantGone bool
	}
	// 가입 시각 + 168시간 이전이거나 같으면 지운다(Q-134, 데이터 모델 6.3절). 활성·탈퇴 회원은 오래돼도 남는다.
	specs := []struct {
		login    string
		status   domain.MemberStatus
		age      time.Duration
		wantGone bool
	}{
		{"pend_old169", domain.StatusPendingVerification, 169 * time.Hour, true},
		{"pend_old400", domain.StatusPendingVerification, 400 * time.Hour, true},
		{"pend_exact", domain.StatusPendingVerification, 168 * time.Hour, true},
		{"pend_edge", domain.StatusPendingVerification, 168*time.Hour - time.Second, false},
		{"pend_new01", domain.StatusPendingVerification, time.Hour, false},
		{"actv_old01", domain.StatusActive, 400 * time.Hour, false},
		{"wdrw_old01", domain.StatusWithdrawn, 400 * time.Hour, false},
	}
	var all []seeded
	for _, s := range specs {
		reg := mjNow.Add(-s.age)
		m := env.seed(t, s.login, s.login+"@example.com", s.status, reg, mjNow)
		if s.status != domain.StatusWithdrawn {
			env.link(t, m.ID, domain.LinkSignupVerification, domain.Email{}, reg)
			env.mailRecord(t, m.ID, reg)
		}
		all = append(all, seeded{s.login, m, s.wantGone})
	}

	n, err := svc.PurgeExpiredPending(ctx)
	if err != nil || n != 3 {
		t.Fatalf("PurgeExpiredPending = %d, %v, want 3, nil", n, err)
	}
	for _, s := range all {
		members := env.count(t, "SELECT count(*) FROM members WHERE id = $1", s.m.ID)
		links := env.count(t, "SELECT count(*) FROM member_links WHERE member_id = $1", s.m.ID)
		records := env.count(t, "SELECT count(*) FROM mail_send_records WHERE member_id = $1", s.m.ID)
		if s.wantGone {
			if members != 0 || links != 0 || records != 0 {
				t.Errorf("%s: 회원 %d, 링크 %d, 발송 기록 %d, want 모두 0", s.name, members, links, records)
			}
			continue
		}
		// 남는 회원은 링크와 발송 기록도 그대로다. 탈퇴 회원은 처음부터 링크·기록이 없다.
		wantRows := 1
		if s.name == "wdrw_old01" {
			wantRows = 0
		}
		if members != 1 || links != wantRows || records != wantRows {
			t.Errorf("%s: 회원 %d, 링크 %d, 발송 기록 %d, want 1, %d, %d", s.name, members, links, records, wantRows, wantRows)
		}
	}

	again, err := svc.PurgeExpiredPending(ctx)
	if err != nil || again != 0 {
		t.Fatalf("두 번째 PurgeExpiredPending = %d, %v, want 0(멱등)", again, err)
	}
	clk.Advance(time.Second) // 경계를 넘으면 168시간 직전이던 가입도 지워진다
	last, err := svc.PurgeExpiredPending(ctx)
	if err != nil || last != 1 {
		t.Fatalf("1초 뒤 PurgeExpiredPending = %d, %v, want 1", last, err)
	}
}

func TestMailJobs_Integration_PurgeStaleBoundaries(t *testing.T) {
	env := newItEnv(t)
	svc := env.mailJobs(clock.NewFixed(mjNow))
	ctx := context.Background()
	reg := mjNow.Add(-time.Hour)

	a := env.seed(t, "stale_aaa1", "stale-aaa1@example.com", domain.StatusActive, reg, reg)
	b := env.seed(t, "stale_bbb1", "stale-bbb1@example.com", domain.StatusActive, reg, reg)
	c := env.seed(t, "stale_ccc1", "stale-ccc1@example.com", domain.StatusPendingVerification, reg, reg)
	d := env.seed(t, "stale_ddd1", "stale-ddd1@example.com", domain.StatusPendingVerification, reg, reg)

	// 링크: expires_at < now만 지운다. 만료 시각과 같으면 남는다.
	expiredReset := env.link(t, a.ID, domain.LinkPasswordReset, domain.Email{}, mjNow.Add(-30*time.Minute-time.Second))
	edgeReset := env.link(t, b.ID, domain.LinkPasswordReset, domain.Email{}, mjNow.Add(-30*time.Minute))
	expiredSignup := env.link(t, c.ID, domain.LinkSignupVerification, domain.Email{}, mjNow.Add(-24*time.Hour-time.Second))
	edgeSignup := env.link(t, d.ID, domain.LinkSignupVerification, domain.Email{}, mjNow.Add(-24*time.Hour))

	// 발송 기록: recorded_at < now - 60분만 지운다.
	env.mailRecord(t, a.ID, mjNow.Add(-60*time.Minute-time.Second))
	env.mailRecord(t, a.ID, mjNow.Add(-60*time.Minute))
	env.mailRecord(t, a.ID, mjNow.Add(-time.Minute))

	// 로그인 실패·재확인 실패: last_failed_at < now - 15분만 지운다.
	for _, f := range []struct {
		login string
		at    time.Time
	}{
		{"fail_old01", mjNow.Add(-15*time.Minute - time.Second)},
		{"fail_edge1", mjNow.Add(-15 * time.Minute)},
		{"fail_new01", mjNow.Add(-time.Minute)},
	} {
		id, err := domain.NewLoginID(f.login)
		if err != nil {
			t.Fatal(err)
		}
		if err := env.run(t, func(ctx context.Context) error {
			_, err := env.repos.LoginFailures.Record(ctx, id, f.at)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []struct {
		id uuid.UUID
		at time.Time
	}{
		{a.ID, mjNow.Add(-15*time.Minute - time.Second)},
		{b.ID, mjNow.Add(-15 * time.Minute)},
	} {
		if err := env.run(t, func(ctx context.Context) error {
			_, err := env.repos.RecheckFailures.Record(ctx, f.id, f.at)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}

	// 세션·토큰: expires_at(발급 + 336시간) < now인 토큰을 지우고, 토큰이 남지 않은 세션도 지운다.
	session := func(owner uuid.UUID, tokenIssuedAt *time.Time) uuid.UUID {
		sid := uuid.NewV7()
		err := env.run(t, func(ctx context.Context) error {
			if _, err := env.repos.Sessions.Create(ctx, app.Session{ID: sid, MemberID: owner, CreatedAt: reg}); err != nil {
				return err
			}
			if tokenIssuedAt == nil {
				return nil
			}
			_, err := env.repos.Sessions.IssueToken(ctx, sid, auth.HashSecret(sid.String()), *tokenIssuedAt)
			return err
		})
		if err != nil {
			t.Fatalf("세션 생성: %v", err)
		}
		return sid
	}
	expiredAt := mjNow.Add(-336*time.Hour - time.Second)
	edgeAt := mjNow.Add(-336 * time.Hour)
	freshAt := mjNow.Add(-time.Hour)
	sExpired := session(a.ID, &expiredAt)
	sEdge := session(a.ID, &edgeAt)
	sFresh := session(b.ID, &freshAt)
	sNoToken := session(b.ID, nil)

	got, err := svc.PurgeStale(ctx)
	if err != nil {
		t.Fatalf("PurgeStale = %v", err)
	}
	want := app.DailyPurgeResult{Links: 2, Tokens: 1, Sessions: 2, MailRecords: 1, LoginFailures: 1, RecheckFailures: 1}
	if got != want {
		t.Fatalf("PurgeStale = %+v, want %+v", got, want)
	}

	checks := []struct {
		name  string
		query string
		arg   any
		want  bool
	}{
		{"만료된 재설정 링크", "SELECT count(*) FROM member_links WHERE id = $1", expiredReset.ID, false},
		{"만료 시각과 같은 재설정 링크", "SELECT count(*) FROM member_links WHERE id = $1", edgeReset.ID, true},
		{"만료된 가입 링크", "SELECT count(*) FROM member_links WHERE id = $1", expiredSignup.ID, false},
		{"만료 시각과 같은 가입 링크", "SELECT count(*) FROM member_links WHERE id = $1", edgeSignup.ID, true},
		{"만료된 토큰의 세션", "SELECT count(*) FROM auth_sessions WHERE id = $1", sExpired, false},
		{"만료 시각과 같은 토큰의 세션", "SELECT count(*) FROM auth_sessions WHERE id = $1", sEdge, true},
		{"만료 시각과 같은 토큰", "SELECT count(*) FROM refresh_tokens WHERE session_id = $1", sEdge, true},
		{"유효한 토큰의 세션", "SELECT count(*) FROM auth_sessions WHERE id = $1", sFresh, true},
		{"토큰 없는 세션", "SELECT count(*) FROM auth_sessions WHERE id = $1", sNoToken, false},
		{"60분 지난 발송 기록", "SELECT count(*) FROM mail_send_records WHERE recorded_at < $1", mjNow.Add(-60 * time.Minute), false},
		{"로그인 실패 15분 지남", "SELECT count(*) FROM login_failures WHERE login_id = $1", "fail_old01", false},
		{"로그인 실패 정확히 15분", "SELECT count(*) FROM login_failures WHERE login_id = $1", "fail_edge1", true},
		{"로그인 실패 최근", "SELECT count(*) FROM login_failures WHERE login_id = $1", "fail_new01", true},
		{"재확인 실패 15분 지남", "SELECT count(*) FROM password_recheck_failures WHERE member_id = $1", a.ID, false},
		{"재확인 실패 정확히 15분", "SELECT count(*) FROM password_recheck_failures WHERE member_id = $1", b.ID, true},
	}
	for _, ch := range checks {
		if got := env.count(t, ch.query, ch.arg) >= 1; got != ch.want {
			t.Errorf("%s: 남아 있음 = %v, want %v", ch.name, got, ch.want)
		}
	}
	if n := env.count(t, "SELECT count(*) FROM mail_send_records WHERE member_id = $1", a.ID); n != 2 {
		t.Errorf("남은 발송 기록 = %d, want 2(정확히 60분과 1분 전)", n)
	}
	if n := env.count(t, "SELECT count(*) FROM members"); n != 4 {
		t.Errorf("회원 = %d, want 4(주기 정리는 회원을 지우지 않는다)", n)
	}

	again, err := svc.PurgeStale(ctx)
	if err != nil || again != (app.DailyPurgeResult{}) {
		t.Fatalf("두 번째 PurgeStale = %+v, %v, want 모두 0(멱등)", again, err)
	}
}
