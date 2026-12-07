//go:build integration

// 회원 저장소 통합 시험(BE-10, ADR-09, CODE-06, Q-239, DEP-05, TEST-03, TEST-04).
// 저장소는 app 포트를 통해서만 쓰고, 트랜잭션은 db.TxManager.InTx가 연다. 제약 위반은 InTx가
// ConstraintErrors 표로 도메인 오류로 바꾼다. 업무 시각은 고정 UTC 값이다(Q-185).
// 쿼리 자체의 시험은 queries_integration_test.go(DB-05)가 맡는다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/member/adapter/postgres/
package postgres_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"tcalendar/backend/internal/member/adapter/postgres"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/testkit"
)

// ---------------------------------------------------------------------
// 도우미
// ---------------------------------------------------------------------

type repoEnv struct {
	pool  *pgxpool.Pool
	tx    *db.TxManager
	repos *postgres.Repositories
}

// newRepoEnv는 마이그레이션을 적용한 빈 시험 DB와, 제약 매핑 표를 등록한 TxManager 위의 저장소를 만든다.
func newRepoEnv(t *testing.T) repoEnv {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 Up 실패: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	mapper := db.NewErrorMapper()
	for name, domainErr := range postgres.ConstraintErrors() {
		if err := mapper.Register(name, domainErr); err != nil {
			t.Fatalf("제약 %s 등록 실패: %v", name, err)
		}
	}
	tx := db.NewTxManager(pool, mapper)
	return repoEnv{pool: pool, tx: tx, repos: postgres.NewRepositories(tx)}
}

// run은 fn을 한 트랜잭션으로 실행하고 오류를 그대로 돌려준다(도메인 오류로 바뀐 뒤).
func (e repoEnv) run(fn func(ctx context.Context) error) error {
	return e.tx.InTx(context.Background(), fn)
}

// must는 fn을 한 트랜잭션으로 실행하고 오류가 있으면 시험을 멈춘다.
func (e repoEnv) must(t *testing.T, fn func(ctx context.Context)) {
	t.Helper()
	if err := e.run(func(ctx context.Context) error { fn(ctx); return nil }); err != nil {
		t.Fatalf("트랜잭션 실패: %v", err)
	}
}

func rpPending(t *testing.T, loginID, email string, now time.Time) domain.Member {
	t.Helper()
	su, err := domain.ValidateSignUp(loginID, email, "표시 "+loginID, "Passw0rd123", "Asia/Seoul")
	if err != nil {
		t.Fatalf("가입 입력 검증 실패: %v", err)
	}
	return domain.NewPendingMember(uuid.NewV7(), su, testPwdHash, now)
}

func rpLoginID(t *testing.T, s string) domain.LoginID {
	t.Helper()
	id, err := domain.NewLoginID(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func rpEmail(t *testing.T, s string) domain.Email {
	t.Helper()
	e, err := domain.NewEmail(s)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// seedMember는 인증 대기 회원을 저장한다. active이면 now에 활성화한다.
func (e repoEnv) seedMember(t *testing.T, loginID, email string, now time.Time, active bool) domain.Member {
	t.Helper()
	var out domain.Member
	e.must(t, func(ctx context.Context) {
		m, err := e.repos.Members.Create(ctx, rpPending(t, loginID, email, now))
		if err != nil {
			t.Fatalf("Create(%s) 실패: %v", loginID, err)
		}
		if active {
			if err := e.repos.Members.Activate(ctx, m.ID, now); err != nil {
				t.Fatalf("Activate(%s) 실패: %v", loginID, err)
			}
			if m, err = e.repos.Members.ByID(ctx, m.ID); err != nil {
				t.Fatal(err)
			}
		}
		out = m
	})
	return out
}

func rpWantUTC(t *testing.T, label string, got time.Time) {
	t.Helper()
	if got.Location() != time.UTC {
		t.Errorf("%s의 위치 = %v, 기대 UTC", label, got.Location())
	}
}

func rpWantTime(t *testing.T, label string, got, want time.Time) {
	t.Helper()
	if !got.Equal(want) {
		t.Errorf("%s = %v, 기대 %v", label, got, want)
	}
	rpWantUTC(t, label, got)
}

func rpWantErr(t *testing.T, label string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: 오류 = %v, 기대 %v", label, err, want)
	}
}

func rpWantCount(t *testing.T, label string, got, want int64) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %d, 기대 %d", label, got, want)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 1: 제약 매핑과 동시 가입(BR-02, NFR-14)
// ---------------------------------------------------------------------

func TestMemberRepository_BR02_NFR14_ConcurrentSameLoginIDOneWins(t *testing.T) {
	t.Parallel()
	for _, n := range []int{2, 8} {
		t.Run(map[int]string{2: "BR-02 두 고루틴", 8: "NFR-14 여덟 고루틴"}[n], func(t *testing.T) {
			e := newRepoEnv(t)
			var wg sync.WaitGroup
			start := make(chan struct{})
			errs := make([]error, n)
			members := make([]domain.Member, n)
			for i := range n {
				members[i] = rpPending(t, "same_login", "user"+string(rune('a'+i))+"@example.com", t0)
			}
			for i := range n {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					errs[i] = e.run(func(ctx context.Context) error {
						_, err := e.repos.Members.Create(ctx, members[i])
						return err
					})
				}()
			}
			close(start)
			wg.Wait()

			var ok, unavailable int
			for _, err := range errs {
				switch {
				case err == nil:
					ok++
				case errors.Is(err, domain.ErrLoginIDUnavailable):
					unavailable++
				default:
					t.Errorf("예상 밖 오류: %v", err)
				}
				if errors.Is(err, db.ErrUnmappedConstraint) {
					t.Errorf("제약 위반이 매핑되지 않았다: %v", err)
				}
			}
			if ok != 1 || unavailable != n-1 {
				t.Errorf("성공 %d, LOGIN_ID_UNAVAILABLE %d, 기대 1과 %d", ok, unavailable, n-1)
			}
			if got := countRows(t, e.pool, "SELECT count(*) FROM members WHERE login_id = 'same_login'"); got != 1 {
				t.Errorf("저장된 회원 = %d, 기대 1", got)
			}
		})
	}
}

func TestMemberRepository_BR02_SequentialDuplicateLoginIDIsUnavailable(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	first := e.seedMember(t, "dup_login", "first@example.com", t0, false)

	err := e.run(func(ctx context.Context) error {
		_, err := e.repos.Members.Create(ctx, rpPending(t, "dup_login", "second@example.com", t0.Add(sec)))
		return err
	})
	rpWantErr(t, "순차 중복", err, domain.ErrLoginIDUnavailable)
	if errors.Is(err, db.ErrUnmappedConstraint) {
		t.Errorf("제약 위반이 매핑되지 않았다: %v", err)
	}
	e.must(t, func(ctx context.Context) {
		m, err := e.repos.Members.ByLoginID(ctx, rpLoginID(t, "dup_login"))
		if err != nil || m.ID != first.ID {
			t.Errorf("먼저 저장된 회원이 남아야 한다: %v, %v", m.ID, err)
		}
	})
}

func TestMemberRepository_BR02_WithdrawnLoginIDStaysUnavailable(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "gone_user", "gone@example.com", t0, true)
	e.must(t, func(ctx context.Context) {
		if err := e.repos.Members.Withdraw(ctx, m.ID, t0.Add(h24)); err != nil {
			t.Fatal(err)
		}
	})
	err := e.run(func(ctx context.Context) error {
		_, err := e.repos.Members.Create(ctx, rpPending(t, "gone_user", "again@example.com", t0.Add(2*h24)))
		return err
	})
	rpWantErr(t, "탈퇴 회원 식별자 재사용", err, domain.ErrLoginIDUnavailable)
}

func TestMemberRepository_BR50_AC69_ExpiredPendingDeletedThenLoginIDReusable(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	old := e.seedMember(t, "late_user", "late@example.com", t0, false)
	loginID := rpLoginID(t, "late_user")

	t.Run("BR-50 기한 직전에는 지우지 않고 식별자는 여전히 쓸 수 없다", func(t *testing.T) {
		now := t0.Add(h168 - sec)
		err := e.run(func(ctx context.Context) error {
			deleted, err := e.repos.Members.DeleteExpiredPendingByLoginID(ctx, loginID, now)
			if err != nil {
				return err
			}
			if deleted {
				t.Error("기한 직전에 삭제됐다")
			}
			_, err = e.repos.Members.Create(ctx, rpPending(t, "late_user", "new@example.com", now))
			return err
		})
		rpWantErr(t, "기한 직전 가입", err, domain.ErrLoginIDUnavailable)
	})

	t.Run("AC-69 기한 정각이면 지우고 같은 식별자 가입이 성공한다", func(t *testing.T) {
		now := t0.Add(h168)
		var created domain.Member
		e.must(t, func(ctx context.Context) {
			deleted, err := e.repos.Members.DeleteExpiredPendingByLoginID(ctx, loginID, now)
			if err != nil || !deleted {
				t.Fatalf("DeleteExpiredPendingByLoginID = %v, %v, 기대 true", deleted, err)
			}
			if created, err = e.repos.Members.Create(ctx, rpPending(t, "late_user", "new@example.com", now)); err != nil {
				t.Fatalf("재가입 실패: %v", err)
			}
		})
		if created.ID == old.ID {
			t.Error("새 회원은 새 ID여야 한다")
		}
	})

	t.Run("BR-50 활성 회원은 기한이 지나도 지우지 않는다", func(t *testing.T) {
		e.seedMember(t, "live_user", "live@example.com", t0, true)
		e.must(t, func(ctx context.Context) {
			deleted, err := e.repos.Members.DeleteExpiredPendingByLoginID(ctx, rpLoginID(t, "live_user"), t0.Add(2*h168))
			if err != nil || deleted {
				t.Errorf("DeleteExpiredPendingByLoginID = %v, %v, 기대 false", deleted, err)
			}
		})
	})
}

func TestMemberRepository_BR08_ActiveEmailKeyConflictMapsToLinkInvalid(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	e.seedMember(t, "owner_one", "Dup@Example.com", t0, true)
	pending := e.seedMember(t, "owner_two", "dup@example.com", t0, false)
	other := e.seedMember(t, "owner_three", "third@example.com", t0, true)

	t.Run("BR-08 같은 이메일 키의 인증 대기 회원 활성화는 LINK_INVALID", func(t *testing.T) {
		err := e.run(func(ctx context.Context) error { return e.repos.Members.Activate(ctx, pending.ID, t0.Add(sec)) })
		rpWantErr(t, "Activate", err, domain.ErrLinkInvalid)
		if errors.Is(err, db.ErrUnmappedConstraint) {
			t.Errorf("제약 위반이 매핑되지 않았다: %v", err)
		}
	})
	t.Run("BR-08 같은 이메일 키로 변경하면 LINK_INVALID", func(t *testing.T) {
		err := e.run(func(ctx context.Context) error {
			return e.repos.Members.ChangeEmail(ctx, other.ID, rpEmail(t, "DUP@example.COM"), t0.Add(sec))
		})
		rpWantErr(t, "ChangeEmail", err, domain.ErrLinkInvalid)
	})
}

func TestMemberRepository_Q239_UnlistedConstraintIsNotMapped(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "link_owner", "link@example.com", t0, false)
	newLink := func(ctx context.Context) error {
		link, err := domain.NewLink(domain.LinkSignupVerification, domain.Email{}, t0)
		if err != nil {
			return err
		}
		_, err = e.repos.Links.Create(ctx, app.LinkRecord{ID: uuid.NewV7(), MemberID: m.ID, Link: link})
		return err
	}
	e.must(t, func(ctx context.Context) {
		if err := newLink(ctx); err != nil {
			t.Fatal(err)
		}
	})
	// 같은 회원·용도의 살아 있는 링크가 둘이면 uq_member_links_current 위반이다. 호출 코드의 결함이라 매핑하지 않는다.
	err := e.run(func(ctx context.Context) error { return newLink(ctx) })
	rpWantErr(t, "두 번째 살아 있는 링크", err, db.ErrUnmappedConstraint)
}

// ---------------------------------------------------------------------
// 트랜잭션 밖 호출(DEP-05)
// ---------------------------------------------------------------------

func TestRepositories_DEP05_CallsOutsideTransactionFail(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	ctx := context.Background()
	r := e.repos
	id := uuid.NewV7()
	login := rpLoginID(t, "no_tx_user")
	mail := rpEmail(t, "no@example.com")
	hash := hash32(9)

	calls := map[string]func() error{
		"Members.Create": func() error {
			_, err := r.Members.Create(ctx, rpPending(t, "no_tx_user", "no@example.com", t0))
			return err
		},
		"Members.ByID":          func() error { _, err := r.Members.ByID(ctx, id); return err },
		"Members.ByLoginID":     func() error { _, err := r.Members.ByLoginID(ctx, login); return err },
		"Members.ActiveByEmail": func() error { _, err := r.Members.ActiveByEmail(ctx, mail); return err },
		"Members.LockActiveByEmail": func() error {
			_, err := r.Members.LockActiveByEmail(ctx, mail)
			return err
		},
		"Members.Lock":       func() error { _, err := r.Members.Lock(ctx, id); return err },
		"Members.LockShared": func() error { _, err := r.Members.LockShared(ctx, id); return err },
		"Members.DeleteExpiredPendingByLoginID": func() error {
			_, err := r.Members.DeleteExpiredPendingByLoginID(ctx, login, t0)
			return err
		},
		"Members.DeleteExpiredPending": func() error { _, err := r.Members.DeleteExpiredPending(ctx, t0); return err },
		"Members.Activate":             func() error { return r.Members.Activate(ctx, id, t0) },
		"Members.ChangeEmail":          func() error { return r.Members.ChangeEmail(ctx, id, mail, t0) },
		"Members.ChangePasswordHash":   func() error { return r.Members.ChangePasswordHash(ctx, id, testPwdHash, t0) },
		"Members.ChangeDisplayName": func() error {
			name, _ := domain.NewDisplayName("이름")
			return r.Members.ChangeDisplayName(ctx, id, name, t0)
		},
		"Members.ChangeTimeZone": func() error { return r.Members.ChangeTimeZone(ctx, id, "UTC", t0) },
		"Members.Withdraw":       func() error { return r.Members.Withdraw(ctx, id, t0) },

		"Links.Create":           func() error { _, err := r.Links.Create(ctx, app.LinkRecord{ID: id, MemberID: id}); return err },
		"Links.SupersedeCurrent": func() error { _, err := r.Links.SupersedeCurrent(ctx, id, domain.LinkPasswordReset, t0); return err },
		"Links.RecordTokenHash":  func() error { _, err := r.Links.RecordTokenHash(ctx, id, hash, t0); return err },
		"Links.FindValid":        func() error { _, err := r.Links.FindValid(ctx, hash, domain.LinkPasswordReset, t0); return err },
		"Links.Use":              func() error { _, err := r.Links.Use(ctx, hash, domain.LinkPasswordReset, t0); return err },
		"Links.DeleteByMember":   func() error { _, err := r.Links.DeleteByMember(ctx, id); return err },
		"Links.DeleteExpired":    func() error { _, err := r.Links.DeleteExpired(ctx, t0); return err },

		"MailRecords.CountRecent": func() error { _, err := r.MailRecords.CountRecent(ctx, id, app.MailPasswordReset, t0); return err },
		"MailRecords.Record":      func() error { return r.MailRecords.Record(ctx, id, app.MailPasswordReset, t0) },
		"MailRecords.OldestRecent": func() error {
			_, err := r.MailRecords.OldestRecent(ctx, id, app.MailPasswordReset, t0)
			return err
		},
		"MailRecords.DeleteByMember": func() error { _, err := r.MailRecords.DeleteByMember(ctx, id); return err },
		"MailRecords.DeleteOld":      func() error { _, err := r.MailRecords.DeleteOld(ctx, t0); return err },

		"LoginFailures.Get":         func() error { _, err := r.LoginFailures.Get(ctx, login); return err },
		"LoginFailures.Record":      func() error { _, err := r.LoginFailures.Record(ctx, login, t0); return err },
		"LoginFailures.Clear":       func() error { return r.LoginFailures.Clear(ctx, login) },
		"LoginFailures.DeleteStale": func() error { _, err := r.LoginFailures.DeleteStale(ctx, t0); return err },

		"RecheckFailures.Get":         func() error { _, err := r.RecheckFailures.Get(ctx, id); return err },
		"RecheckFailures.Record":      func() error { _, err := r.RecheckFailures.Record(ctx, id, t0); return err },
		"RecheckFailures.Clear":       func() error { return r.RecheckFailures.Clear(ctx, id) },
		"RecheckFailures.DeleteStale": func() error { _, err := r.RecheckFailures.DeleteStale(ctx, t0); return err },

		"Sessions.Create": func() error {
			_, err := r.Sessions.Create(ctx, app.Session{ID: id, MemberID: id, CreatedAt: t0})
			return err
		},
		"Sessions.IssueToken":     func() error { _, err := r.Sessions.IssueToken(ctx, id, hash, t0); return err },
		"Sessions.LockToken":      func() error { _, err := r.Sessions.LockToken(ctx, hash); return err },
		"Sessions.RotateToken":    func() error { return r.Sessions.RotateToken(ctx, id, t0) },
		"Sessions.Delete":         func() error { _, err := r.Sessions.Delete(ctx, id, id); return err },
		"Sessions.DeleteOthers":   func() error { _, err := r.Sessions.DeleteOthers(ctx, id, id); return err },
		"Sessions.DeleteByMember": func() error { _, err := r.Sessions.DeleteByMember(ctx, id); return err },
		"Sessions.DeleteExpiredTokens": func() error {
			_, err := r.Sessions.DeleteExpiredTokens(ctx, t0)
			return err
		},
		"Sessions.DeleteSessionsWithoutTokens": func() error {
			_, err := r.Sessions.DeleteSessionsWithoutTokens(ctx)
			return err
		},
	}
	for name, call := range calls {
		t.Run("DEP-05 "+name, func(t *testing.T) {
			rpWantErr(t, name, call(), db.ErrNoTransaction)
		})
	}
}

// ---------------------------------------------------------------------
// Members 포트
// ---------------------------------------------------------------------

func TestMembers_BR01_CreateAndReadPendingMember(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	in := rpPending(t, "pend_user", "Pend@Example.com", t0)
	e.must(t, func(ctx context.Context) {
		got, err := e.repos.Members.Create(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != in.ID || got.LoginID != in.LoginID || got.Email != in.Email || got.DisplayName != in.DisplayName ||
			got.PasswordHash != in.PasswordHash || got.TimeZone != "Asia/Seoul" || got.Status != domain.StatusPendingVerification {
			t.Errorf("저장 결과 = %+v, 입력 %+v", got, in)
		}
		rpWantTime(t, "RegisteredAt", got.RegisteredAt, t0)
		if !got.ActivatedAt.IsZero() || !got.WithdrawnAt.IsZero() {
			t.Errorf("ActivatedAt·WithdrawnAt은 영값이어야 한다: %+v", got)
		}
		if got.Email.String() != "Pend@Example.com" {
			t.Errorf("이메일은 입력 표기 그대로여야 한다: %q", got.Email.String())
		}

		byID, err := e.repos.Members.ByID(ctx, in.ID)
		if err != nil || byID != got {
			t.Errorf("ByID = %+v, %v, 기대 %+v", byID, err, got)
		}
		byLogin, err := e.repos.Members.ByLoginID(ctx, in.LoginID)
		if err != nil || byLogin != got {
			t.Errorf("ByLoginID = %+v, %v, 기대 %+v", byLogin, err, got)
		}
	})
}

func TestMembers_NotFound(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	e.must(t, func(ctx context.Context) {
		m := e.repos.Members
		id := uuid.NewV7()
		mail := rpEmail(t, "nobody@example.com")
		for name, get := range map[string]func() (domain.Member, error){
			"ByID":              func() (domain.Member, error) { return m.ByID(ctx, id) },
			"ByLoginID":         func() (domain.Member, error) { return m.ByLoginID(ctx, rpLoginID(t, "nobody")) },
			"ActiveByEmail":     func() (domain.Member, error) { return m.ActiveByEmail(ctx, mail) },
			"LockActiveByEmail": func() (domain.Member, error) { return m.LockActiveByEmail(ctx, mail) },
			"Lock":              func() (domain.Member, error) { return m.Lock(ctx, id) },
			"LockShared":        func() (domain.Member, error) { return m.LockShared(ctx, id) },
		} {
			got, err := get()
			rpWantErr(t, name, err, app.ErrNotFound)
			if got != (domain.Member{}) {
				t.Errorf("%s: 영값이어야 한다: %+v", name, got)
			}
		}
	})
}

func TestMembers_BR08_ActiveByEmailUsesAsciiCaseFoldedKey(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	pending := e.seedMember(t, "mail_pend", "Case@Example.com", t0, false)
	active := e.seedMember(t, "mail_live", "Ünï@Example.com", t0, true)

	e.must(t, func(ctx context.Context) {
		if _, err := e.repos.Members.ActiveByEmail(ctx, rpEmail(t, "case@example.com")); !errors.Is(err, app.ErrNotFound) {
			t.Errorf("인증 대기 회원은 활성 조회에 나오면 안 된다: %v (%s)", err, pending.ID)
		}
		got, err := e.repos.Members.ActiveByEmail(ctx, rpEmail(t, "ünï@EXAMPLE.COM"))
		if !errors.Is(err, app.ErrNotFound) {
			t.Errorf("비ASCII 문자는 대소문자를 합치지 않는다(Q-181): %v, %v", got.ID, err)
		}
		got, err = e.repos.Members.ActiveByEmail(ctx, rpEmail(t, "Ünï@EXAMPLE.com"))
		if err != nil || got.ID != active.ID {
			t.Errorf("ASCII 대소문자 무시 조회 = %v, %v, 기대 %v", got.ID, err, active.ID)
		}
		got, err = e.repos.Members.LockActiveByEmail(ctx, rpEmail(t, "Ünï@EXAMPLE.com"))
		if err != nil || got.ID != active.ID {
			t.Errorf("LockActiveByEmail = %v, %v, 기대 %v", got.ID, err, active.ID)
		}
		if got.Email.String() != "Ünï@Example.com" {
			t.Errorf("저장 표기가 보존돼야 한다: %q", got.Email.String())
		}
	})
}

func TestMembers_Locks_ReturnCurrentRow(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "lock_user", "lock@example.com", t0, true)
	e.must(t, func(ctx context.Context) {
		locked, err := e.repos.Members.Lock(ctx, m.ID)
		if err != nil || locked.ID != m.ID || locked.Status != domain.StatusActive {
			t.Errorf("Lock = %+v, %v", locked, err)
		}
		shared, err := e.repos.Members.LockShared(ctx, m.ID)
		if err != nil || shared != locked {
			t.Errorf("LockShared = %+v, %v, 기대 %+v", shared, err, locked)
		}
	})
}

func TestMembers_BR09_BR50_ActivateIsConditional(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	fresh := e.seedMember(t, "act_fresh", "fresh@example.com", t0, false)
	stale := e.seedMember(t, "act_stale", "stale@example.com", t0, false)
	activeAt := t0.Add(h24)

	t.Run("BR-09 기한 안의 인증 대기 회원은 ACTIVE가 되고 시각이 UTC로 돌아온다", func(t *testing.T) {
		e.must(t, func(ctx context.Context) {
			if err := e.repos.Members.Activate(ctx, fresh.ID, activeAt); err != nil {
				t.Fatal(err)
			}
			got, err := e.repos.Members.ByID(ctx, fresh.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != domain.StatusActive || !got.CanLogin() {
				t.Errorf("상태 = %s", got.Status)
			}
			rpWantTime(t, "ActivatedAt", got.ActivatedAt, activeAt)
			rpWantTime(t, "RegisteredAt", got.RegisteredAt, t0)
		})
	})
	t.Run("BR-09 이미 활성이면 ErrNotUpdated", func(t *testing.T) {
		err := e.run(func(ctx context.Context) error { return e.repos.Members.Activate(ctx, fresh.ID, activeAt.Add(sec)) })
		rpWantErr(t, "재활성화", err, app.ErrNotUpdated)
	})
	t.Run("BR-50 가입 + 168시간 정각이면 ErrNotUpdated, 1초 전이면 성공", func(t *testing.T) {
		err := e.run(func(ctx context.Context) error { return e.repos.Members.Activate(ctx, stale.ID, t0.Add(h168)) })
		rpWantErr(t, "기한 정각", err, app.ErrNotUpdated)
		err = e.run(func(ctx context.Context) error { return e.repos.Members.Activate(ctx, stale.ID, t0.Add(h168-sec)) })
		if err != nil {
			t.Errorf("기한 1초 전 활성화 실패: %v", err)
		}
	})
	t.Run("없는 회원은 ErrNotUpdated", func(t *testing.T) {
		err := e.run(func(ctx context.Context) error { return e.repos.Members.Activate(ctx, uuid.NewV7(), t0) })
		rpWantErr(t, "없는 회원", err, app.ErrNotUpdated)
	})
}

func TestMembers_BR03_BR04_ChangeFieldsOnActiveOnly(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	active := e.seedMember(t, "chg_active", "chg@example.com", t0, true)
	pending := e.seedMember(t, "chg_pending", "chgp@example.com", t0, false)
	now := t0.Add(h24)
	name, err := domain.NewDisplayName("새 이름")
	if err != nil {
		t.Fatal(err)
	}
	newMail := rpEmail(t, "Changed@Example.com")

	changes := map[string]func(ctx context.Context, id uuid.UUID) error{
		"ChangeEmail": func(ctx context.Context, id uuid.UUID) error {
			return e.repos.Members.ChangeEmail(ctx, id, newMail, now)
		},
		"ChangePasswordHash": func(ctx context.Context, id uuid.UUID) error {
			return e.repos.Members.ChangePasswordHash(ctx, id, rpNewHash, now)
		},
		"ChangeDisplayName": func(ctx context.Context, id uuid.UUID) error {
			return e.repos.Members.ChangeDisplayName(ctx, id, name, now)
		},
		"ChangeTimeZone": func(ctx context.Context, id uuid.UUID) error {
			return e.repos.Members.ChangeTimeZone(ctx, id, "America/New_York", now)
		},
	}
	for label, change := range changes {
		t.Run("BR-03 "+label+" 활성 회원은 바뀌고 인증 대기·없는 회원은 ErrNotUpdated", func(t *testing.T) {
			if err := e.run(func(ctx context.Context) error { return change(ctx, active.ID) }); err != nil {
				t.Errorf("활성 회원: %v", err)
			}
			rpWantErr(t, "인증 대기", e.run(func(ctx context.Context) error { return change(ctx, pending.ID) }), app.ErrNotUpdated)
			rpWantErr(t, "없는 회원", e.run(func(ctx context.Context) error { return change(ctx, uuid.NewV7()) }), app.ErrNotUpdated)
		})
	}
	e.must(t, func(ctx context.Context) {
		got, err := e.repos.Members.ByID(ctx, active.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Email != newMail || got.PasswordHash != rpNewHash || got.DisplayName != name || got.TimeZone != "America/New_York" {
			t.Errorf("변경 결과 = %+v", got)
		}
		unchanged, err := e.repos.Members.ByID(ctx, pending.ID)
		if err != nil || unchanged.PasswordHash != testPwdHash || unchanged.TimeZone != "Asia/Seoul" {
			t.Errorf("인증 대기 회원은 그대로여야 한다: %+v, %v", unchanged, err)
		}
	})
}

func TestMembers_BR07_WithdrawClearsPersonalData(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "bye_user", "bye@example.com", t0, true)
	pending := e.seedMember(t, "bye_pending", "byep@example.com", t0, false)
	at := t0.Add(h24)

	e.must(t, func(ctx context.Context) {
		if err := e.repos.Members.Withdraw(ctx, m.ID, at); err != nil {
			t.Fatal(err)
		}
		got, err := e.repos.Members.ByID(ctx, m.ID)
		if err != nil {
			t.Fatalf("탈퇴 회원도 ByID로 읽혀야 한다: %v", err)
		}
		want := domain.Member{ID: m.ID, LoginID: m.LoginID, Status: domain.StatusWithdrawn, WithdrawnAt: at}
		if got != want {
			t.Errorf("탈퇴 회원 = %+v, 기대 %+v", got, want)
		}
		rpWantUTC(t, "WithdrawnAt", got.WithdrawnAt)
		if !got.RegisteredAt.IsZero() || !got.ActivatedAt.IsZero() || got.CanLogin() {
			t.Errorf("가입·활성 시각은 영값이고 로그인할 수 없어야 한다: %+v", got)
		}
		byLogin, err := e.repos.Members.ByLoginID(ctx, m.LoginID)
		if err != nil || byLogin != got {
			t.Errorf("ByLoginID = %+v, %v", byLogin, err)
		}
		if _, err := e.repos.Members.ActiveByEmail(ctx, rpEmail(t, "bye@example.com")); !errors.Is(err, app.ErrNotFound) {
			t.Errorf("탈퇴 회원의 이메일은 비워졌어야 한다: %v", err)
		}
	})
	t.Run("BR-07 두 번 탈퇴하거나 인증 대기 회원을 탈퇴시키면 ErrNotUpdated", func(t *testing.T) {
		rpWantErr(t, "재탈퇴", e.run(func(ctx context.Context) error { return e.repos.Members.Withdraw(ctx, m.ID, at.Add(sec)) }), app.ErrNotUpdated)
		rpWantErr(t, "인증 대기", e.run(func(ctx context.Context) error { return e.repos.Members.Withdraw(ctx, pending.ID, at) }), app.ErrNotUpdated)
	})
	t.Run("BR-07 탈퇴 회원은 변경되지 않는다", func(t *testing.T) {
		err := e.run(func(ctx context.Context) error { return e.repos.Members.ChangeTimeZone(ctx, m.ID, "UTC", at) })
		rpWantErr(t, "탈퇴 후 시간대 변경", err, app.ErrNotUpdated)
	})
}

func TestMembers_BR50_DeleteExpiredPendingCountsOnlyExpired(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	e.seedMember(t, "exp_old_one", "o1@example.com", t0, false)
	e.seedMember(t, "exp_old_two", "o2@example.com", t0.Add(sec), false)
	e.seedMember(t, "exp_new_one", "n1@example.com", t0.Add(h24), false)
	e.seedMember(t, "exp_active", "a1@example.com", t0, true)

	e.must(t, func(ctx context.Context) {
		n, err := e.repos.Members.DeleteExpiredPending(ctx, t0.Add(h168-sec))
		if err != nil || n != 0 {
			t.Errorf("기한 전 = %d, %v, 기대 0", n, err)
		}
		n, err = e.repos.Members.DeleteExpiredPending(ctx, t0.Add(h168+sec))
		if err != nil {
			t.Fatal(err)
		}
		rpWantCount(t, "삭제 건수", n, 2)
	})
	if got := countRows(t, e.pool, "SELECT count(*) FROM members"); got != 2 {
		t.Errorf("남은 회원 = %d, 기대 2", got)
	}
}

// ---------------------------------------------------------------------
// Links 포트
// ---------------------------------------------------------------------

func (e repoEnv) newLink(t *testing.T, ctx context.Context, memberID uuid.UUID, purpose domain.LinkPurpose, target string, now time.Time) app.LinkRecord {
	t.Helper()
	var email domain.Email
	if target != "" {
		email = rpEmail(t, target)
	}
	link, err := domain.NewLink(purpose, email, now)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := e.repos.Links.Create(ctx, app.LinkRecord{ID: uuid.NewV7(), MemberID: memberID, Link: link})
	if err != nil {
		t.Fatalf("Links.Create(%s) 실패: %v", purpose, err)
	}
	return rec
}

func TestLinks_BR09_BR51_BR53_CreateComputesExpiry(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "link_user", "link@example.com", t0, true)
	cases := []struct {
		purpose domain.LinkPurpose
		target  string
		ttl     time.Duration
	}{
		{domain.LinkSignupVerification, "", h24},
		{domain.LinkEmailChange, "New@Example.com", h24},
		{domain.LinkPasswordReset, "", m30},
	}
	for _, c := range cases {
		t.Run("BR-09 "+string(c.purpose), func(t *testing.T) {
			e.must(t, func(ctx context.Context) {
				rec := e.newLink(t, ctx, m.ID, c.purpose, c.target, t0)
				if rec.MemberID != m.ID || rec.Purpose != c.purpose || rec.TokenHash != nil || rec.UsedAt != nil || rec.SupersededAt != nil {
					t.Errorf("레코드 = %+v", rec)
				}
				rpWantTime(t, "IssuedAt", rec.IssuedAt, t0)
				rpWantTime(t, "ExpiresAt", rec.ExpiresAt, t0.Add(c.ttl))
				if rec.TargetEmail.String() != c.target {
					t.Errorf("대상 이메일 = %q, 기대 %q", rec.TargetEmail.String(), c.target)
				}
			})
		})
	}
}

func TestLinks_Q90_Q131_RecordFindAndUseOnce(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "use_user", "use@example.com", t0, false)
	var rec app.LinkRecord
	hash := hash32(1)
	e.must(t, func(ctx context.Context) {
		rec = e.newLink(t, ctx, m.ID, domain.LinkSignupVerification, "", t0)
		if _, err := e.repos.Links.FindValid(ctx, hash, domain.LinkSignupVerification, t0); !errors.Is(err, app.ErrNotFound) {
			t.Errorf("해시 기록 전 FindValid: %v", err)
		}
		got, err := e.repos.Links.RecordTokenHash(ctx, rec.ID, hash, t0.Add(sec))
		if err != nil || string(got.TokenHash) != string(hash) || got.ID != rec.ID {
			t.Fatalf("RecordTokenHash = %+v, %v", got, err)
		}
		// 재시도마다 덮어쓴다(Q-131).
		hash = hash32(2)
		if _, err = e.repos.Links.RecordTokenHash(ctx, rec.ID, hash, t0.Add(2*sec)); err != nil {
			t.Fatalf("해시 덮어쓰기 실패: %v", err)
		}
	})

	t.Run("Q-90 만료 직전까지 유효하고 만료 정각에는 무효", func(t *testing.T) {
		e.must(t, func(ctx context.Context) {
			got, err := e.repos.Links.FindValid(ctx, hash, domain.LinkSignupVerification, rec.ExpiresAt.Add(-sec))
			if err != nil || got.ID != rec.ID {
				t.Errorf("만료 1초 전 FindValid = %+v, %v", got, err)
			}
			if _, err := e.repos.Links.FindValid(ctx, hash, domain.LinkSignupVerification, rec.ExpiresAt); !errors.Is(err, app.ErrNotFound) {
				t.Errorf("만료 정각 FindValid: %v", err)
			}
			if _, err := e.repos.Links.FindValid(ctx, hash, domain.LinkPasswordReset, t0); !errors.Is(err, app.ErrNotFound) {
				t.Errorf("용도가 다르면 무효: %v", err)
			}
			if _, err := e.repos.Links.RecordTokenHash(ctx, rec.ID, hash, rec.ExpiresAt); !errors.Is(err, app.ErrNotFound) {
				t.Errorf("만료된 레코드에는 해시를 기록하지 않는다: %v", err)
			}
		})
	})
	t.Run("Q-107 만료 정각 사용은 ErrNotFound", func(t *testing.T) {
		err := e.run(func(ctx context.Context) error {
			_, err := e.repos.Links.Use(ctx, hash, domain.LinkSignupVerification, rec.ExpiresAt)
			return err
		})
		rpWantErr(t, "만료 정각 Use", err, app.ErrNotFound)
	})
	t.Run("BR-09 링크는 한 번만 쓸 수 있다", func(t *testing.T) {
		useAt := t0.Add(time.Hour)
		e.must(t, func(ctx context.Context) {
			got, err := e.repos.Links.Use(ctx, hash, domain.LinkSignupVerification, useAt)
			if err != nil {
				t.Fatal(err)
			}
			if got.UsedAt == nil {
				t.Fatal("UsedAt이 비었다")
			}
			rpWantTime(t, "UsedAt", *got.UsedAt, useAt)
			if _, err := e.repos.Links.FindValid(ctx, hash, domain.LinkSignupVerification, useAt); !errors.Is(err, app.ErrNotFound) {
				t.Errorf("사용된 링크는 무효: %v", err)
			}
		})
		err := e.run(func(ctx context.Context) error {
			_, err := e.repos.Links.Use(ctx, hash, domain.LinkSignupVerification, useAt.Add(sec))
			return err
		})
		rpWantErr(t, "두 번째 Use", err, app.ErrNotFound)
		err = e.run(func(ctx context.Context) error {
			_, err := e.repos.Links.Use(ctx, hash32(99), domain.LinkSignupVerification, useAt)
			return err
		})
		rpWantErr(t, "모르는 해시", err, app.ErrNotFound)
	})
}

func TestLinks_Q101_SupersedeCurrentInvalidatesLiveLink(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "sup_user", "sup@example.com", t0, true)
	other := e.seedMember(t, "sup_other", "supo@example.com", t0, true)
	hash := hash32(3)
	e.must(t, func(ctx context.Context) {
		first := e.newLink(t, ctx, m.ID, domain.LinkPasswordReset, "", t0)
		if _, err := e.repos.Links.RecordTokenHash(ctx, first.ID, hash, t0); err != nil {
			t.Fatal(err)
		}
		e.newLink(t, ctx, other.ID, domain.LinkPasswordReset, "", t0)

		n, err := e.repos.Links.SupersedeCurrent(ctx, m.ID, domain.LinkEmailChange, t0.Add(sec))
		if err != nil || n != 0 {
			t.Errorf("다른 용도 SupersedeCurrent = %d, %v, 기대 0", n, err)
		}
		n, err = e.repos.Links.SupersedeCurrent(ctx, m.ID, domain.LinkPasswordReset, t0.Add(sec))
		if err != nil {
			t.Fatal(err)
		}
		rpWantCount(t, "대체 건수", n, 1)
		n, err = e.repos.Links.SupersedeCurrent(ctx, m.ID, domain.LinkPasswordReset, t0.Add(2*sec))
		if err != nil || n != 0 {
			t.Errorf("두 번째 SupersedeCurrent = %d, %v, 기대 0", n, err)
		}
		if _, err := e.repos.Links.FindValid(ctx, hash, domain.LinkPasswordReset, t0.Add(3*sec)); !errors.Is(err, app.ErrNotFound) {
			t.Errorf("대체된 링크는 무효: %v", err)
		}
		if _, err := e.repos.Links.RecordTokenHash(ctx, first.ID, hash32(4), t0.Add(3*sec)); !errors.Is(err, app.ErrNotFound) {
			t.Errorf("대체된 레코드에는 해시를 기록하지 않는다: %v", err)
		}
		// 대체 뒤에는 새 링크를 만들 수 있다.
		e.newLink(t, ctx, m.ID, domain.LinkPasswordReset, "", t0.Add(4*sec))
	})
}

func TestLinks_NFR25_DeleteByMemberAndDeleteExpired(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "del_user", "del@example.com", t0, true)
	o := e.seedMember(t, "del_other", "delo@example.com", t0, true)
	e.must(t, func(ctx context.Context) {
		e.newLink(t, ctx, m.ID, domain.LinkPasswordReset, "", t0)            // 만료 t0+30m
		e.newLink(t, ctx, m.ID, domain.LinkEmailChange, "x@example.com", t0) // 만료 t0+24h
		e.newLink(t, ctx, o.ID, domain.LinkPasswordReset, "", t0)

		n, err := e.repos.Links.DeleteExpired(ctx, t0.Add(m30))
		if err != nil || n != 0 {
			t.Errorf("만료 정각 DeleteExpired = %d, %v, 기대 0", n, err)
		}
		n, err = e.repos.Links.DeleteExpired(ctx, t0.Add(m30+sec))
		if err != nil {
			t.Fatal(err)
		}
		rpWantCount(t, "만료 후 삭제 건수", n, 2)

		n, err = e.repos.Links.DeleteByMember(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		rpWantCount(t, "DeleteByMember", n, 1)
	})
	if got := countRows(t, e.pool, "SELECT count(*) FROM member_links"); got != 0 {
		t.Errorf("남은 링크 = %d, 기대 0", got)
	}
}

// ---------------------------------------------------------------------
// MailRecords 포트
// ---------------------------------------------------------------------

func TestMailRecords_Q133_CountRecentWindowAndCleanup(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "mail_user", "mail@example.com", t0, true)
	o := e.seedMember(t, "mail_other", "mailo@example.com", t0, true)
	hour := time.Hour

	e.must(t, func(ctx context.Context) {
		r := e.repos.MailRecords
		for _, rec := range []struct {
			id   uuid.UUID
			kind app.MailKind
			at   time.Time
		}{
			{m.ID, app.MailPasswordReset, t0},
			{m.ID, app.MailPasswordReset, t0.Add(10 * time.Minute)},
			{m.ID, app.MailEmailChangeRequest, t0},
			{o.ID, app.MailPasswordReset, t0},
		} {
			if err := r.Record(ctx, rec.id, rec.kind, rec.at); err != nil {
				t.Fatal(err)
			}
		}
		count := func(label string, kind app.MailKind, now time.Time, want int) {
			t.Helper()
			got, err := r.CountRecent(ctx, m.ID, kind, now)
			if err != nil || got != want {
				t.Errorf("%s: CountRecent = %d, %v, 기대 %d", label, got, err, want)
			}
		}
		count("기록 직후", app.MailPasswordReset, t0.Add(sec), 2)
		count("60분 창 직전", app.MailPasswordReset, t0.Add(hour-sec), 2)
		count("첫 기록이 정확히 60분 전이면 창 밖", app.MailPasswordReset, t0.Add(hour), 1)
		count("둘 다 창 밖", app.MailPasswordReset, t0.Add(10*time.Minute+hour), 0)
		count("종류가 다르면 따로 센다", app.MailEmailChangeRequest, t0.Add(sec), 1)
		count("기록이 없는 종류", app.MailSignupResend, t0.Add(sec), 0)

		n, err := r.DeleteOld(ctx, t0.Add(hour))
		if err != nil || n != 0 {
			t.Errorf("60분 정각 DeleteOld = %d, %v, 기대 0", n, err)
		}
		n, err = r.DeleteOld(ctx, t0.Add(hour+sec))
		if err != nil {
			t.Fatal(err)
		}
		rpWantCount(t, "DeleteOld", n, 3) // t0 기록 3건(m 둘, o 하나)

		n, err = r.DeleteByMember(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		rpWantCount(t, "DeleteByMember", n, 1)
	})
}

// ---------------------------------------------------------------------
// LoginFailures·RecheckFailures 포트
// ---------------------------------------------------------------------

type failureOps struct {
	get   func(ctx context.Context) (app.FailureCount, error)
	rec   func(ctx context.Context, now time.Time) (app.FailureCount, error)
	clear func(ctx context.Context) error
}

func runFailureSuite(t *testing.T, e repoEnv, ops failureOps, deleteStale func(ctx context.Context, now time.Time) (int64, error), remaining func() int) {
	t.Helper()
	e.must(t, func(ctx context.Context) {
		if _, err := ops.get(ctx); !errors.Is(err, app.ErrNotFound) {
			t.Errorf("행이 없으면 ErrNotFound: %v", err)
		}
		if err := ops.clear(ctx); err != nil {
			t.Errorf("행이 없어도 Clear는 오류가 아니다: %v", err)
		}
		for i := 1; i <= 5; i++ {
			at := t0.Add(time.Duration(i) * time.Minute)
			got, err := ops.rec(ctx, at)
			if err != nil || got.Count != i {
				t.Fatalf("%d번째 Record = %+v, %v", i, got, err)
			}
			rpWantTime(t, "LastFailedAt", got.LastFailedAt, at)
		}
		last := t0.Add(5 * time.Minute)
		got, err := ops.get(ctx)
		if err != nil || got.Count != 5 {
			t.Errorf("Get = %+v, %v, 기대 5", got, err)
		}
		rpWantTime(t, "Get.LastFailedAt", got.LastFailedAt, last)

		// 마지막 실패 15분 직전은 이어서 센다.
		if got, err = ops.rec(ctx, last.Add(15*time.Minute-sec)); err != nil || got.Count != 6 {
			t.Errorf("15분 직전 Record = %+v, %v, 기대 6", got, err)
		}
		// 15분 정각은 1부터다(Q-190).
		again := last.Add(15*time.Minute - sec).Add(15 * time.Minute)
		if got, err = ops.rec(ctx, again); err != nil || got.Count != 1 {
			t.Errorf("15분 정각 Record = %+v, %v, 기대 1", got, err)
		}

		if err := ops.clear(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := ops.get(ctx); !errors.Is(err, app.ErrNotFound) {
			t.Errorf("Clear 뒤 Get: %v", err)
		}

		if _, err := ops.rec(ctx, t0); err != nil {
			t.Fatal(err)
		}
		n, err := deleteStale(ctx, t0.Add(15*time.Minute))
		if err != nil || n != 0 {
			t.Errorf("15분 정각 DeleteStale = %d, %v, 기대 0", n, err)
		}
		n, err = deleteStale(ctx, t0.Add(15*time.Minute+sec))
		if err != nil {
			t.Fatal(err)
		}
		rpWantCount(t, "DeleteStale", n, 1)
	})
	if got := remaining(); got != 0 {
		t.Errorf("남은 행 = %d, 기대 0", got)
	}
}

func TestLoginFailures_NFR22_Q190_CountLockWindowAndCleanup(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	loginID := rpLoginID(t, "fail_user")
	r := e.repos.LoginFailures
	runFailureSuite(t, e, failureOps{
		get:   func(ctx context.Context) (app.FailureCount, error) { return r.Get(ctx, loginID) },
		rec:   func(ctx context.Context, now time.Time) (app.FailureCount, error) { return r.Record(ctx, loginID, now) },
		clear: func(ctx context.Context) error { return r.Clear(ctx, loginID) },
	}, r.DeleteStale, func() int { return countRows(t, e.pool, "SELECT count(*) FROM login_failures") })
}

func TestRecheckFailures_Q192_CountLockWindowAndCleanup(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "recheck_user", "recheck@example.com", t0, true)
	r := e.repos.RecheckFailures
	runFailureSuite(t, e, failureOps{
		get:   func(ctx context.Context) (app.FailureCount, error) { return r.Get(ctx, m.ID) },
		rec:   func(ctx context.Context, now time.Time) (app.FailureCount, error) { return r.Record(ctx, m.ID, now) },
		clear: func(ctx context.Context) error { return r.Clear(ctx, m.ID) },
	}, r.DeleteStale, func() int { return countRows(t, e.pool, "SELECT count(*) FROM password_recheck_failures") })
}

func TestLoginFailures_NFR22_ConcurrentRecordsAreAtomic(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	loginID := rpLoginID(t, "race_user")
	const n = 10
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = e.run(func(ctx context.Context) error {
				_, err := e.repos.LoginFailures.Record(ctx, loginID, t0)
				return err
			})
		}()
	}
	close(start)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Errorf("동시 Record 오류: %v", err)
		}
	}
	e.must(t, func(ctx context.Context) {
		got, err := e.repos.LoginFailures.Get(ctx, loginID)
		if err != nil || got.Count != n {
			t.Errorf("동시 %d회 Record 뒤 Count = %+v, %v", n, got, err)
		}
	})
}

// ---------------------------------------------------------------------
// Sessions 포트
// ---------------------------------------------------------------------

func (e repoEnv) newSession(t *testing.T, ctx context.Context, memberID uuid.UUID, now time.Time) app.Session {
	t.Helper()
	s, err := e.repos.Sessions.Create(ctx, app.Session{ID: uuid.NewV7(), MemberID: memberID, CreatedAt: now})
	if err != nil {
		t.Fatalf("Sessions.Create 실패: %v", err)
	}
	return s
}

func TestSessions_NFR23_IssueLockAndRotateToken(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "sess_user", "sess@example.com", t0, true)
	var sess app.Session
	var tok app.RefreshToken
	hash1, hash2 := hash32(11), hash32(12)

	e.must(t, func(ctx context.Context) {
		in := app.Session{ID: uuid.NewV7(), MemberID: m.ID, CreatedAt: t0}
		var err error
		if sess, err = e.repos.Sessions.Create(ctx, in); err != nil {
			t.Fatal(err)
		}
		if sess.ID != in.ID || sess.MemberID != m.ID {
			t.Errorf("세션 = %+v", sess)
		}
		rpWantTime(t, "CreatedAt", sess.CreatedAt, t0)

		if tok, err = e.repos.Sessions.IssueToken(ctx, sess.ID, hash1, t0); err != nil {
			t.Fatal(err)
		}
		if tok.SessionID != sess.ID || string(tok.TokenHash) != string(hash1) || tok.RotatedAt != nil {
			t.Errorf("토큰 = %+v", tok)
		}
		rpWantTime(t, "IssuedAt", tok.IssuedAt, t0)
		rpWantTime(t, "ExpiresAt", tok.ExpiresAt, t0.Add(h336))

		locked, err := e.repos.Sessions.LockToken(ctx, hash1)
		if err != nil {
			t.Fatal(err)
		}
		if locked.ID != tok.ID || locked.MemberID != m.ID || locked.SessionID != sess.ID || locked.RotatedAt != nil {
			t.Errorf("LockToken = %+v", locked)
		}
		rpWantTime(t, "Locked.ExpiresAt", locked.ExpiresAt, t0.Add(h336))
		if _, err := e.repos.Sessions.LockToken(ctx, hash32(99)); !errors.Is(err, app.ErrNotFound) {
			t.Errorf("모르는 해시 LockToken: %v", err)
		}
	})

	t.Run("NFR-23 회전 전에 같은 세션의 두 번째 현재 토큰은 매핑되지 않은 제약 오류", func(t *testing.T) {
		err := e.run(func(ctx context.Context) error {
			_, err := e.repos.Sessions.IssueToken(ctx, sess.ID, hash2, t0.Add(sec))
			return err
		})
		rpWantErr(t, "IssueToken", err, db.ErrUnmappedConstraint)
	})

	rotateAt := t0.Add(time.Hour)
	t.Run("Q-78 회전은 한 번만 성공하고 새 토큰을 발급할 수 있다", func(t *testing.T) {
		e.must(t, func(ctx context.Context) {
			if err := e.repos.Sessions.RotateToken(ctx, tok.ID, rotateAt); err != nil {
				t.Fatal(err)
			}
		})
		err := e.run(func(ctx context.Context) error { return e.repos.Sessions.RotateToken(ctx, tok.ID, rotateAt.Add(sec)) })
		rpWantErr(t, "두 번째 RotateToken", err, app.ErrNotUpdated)

		e.must(t, func(ctx context.Context) {
			next, err := e.repos.Sessions.IssueToken(ctx, sess.ID, hash2, rotateAt)
			if err != nil || next.ID == tok.ID {
				t.Fatalf("새 토큰 = %+v, %v", next, err)
			}
			old, err := e.repos.Sessions.LockToken(ctx, hash1)
			if err != nil || old.RotatedAt == nil {
				t.Fatalf("회전된 토큰 = %+v, %v", old, err)
			}
			rpWantTime(t, "RotatedAt", *old.RotatedAt, rotateAt)
		})
	})
	t.Run("NFR-23 없는 토큰 회전은 ErrNotUpdated", func(t *testing.T) {
		err := e.run(func(ctx context.Context) error { return e.repos.Sessions.RotateToken(ctx, uuid.NewV7(), t0) })
		rpWantErr(t, "없는 토큰", err, app.ErrNotUpdated)
	})
}

func TestSessions_NFR23_RotateAtExpiryBoundary(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "bound_user", "bound@example.com", t0, true)
	var tok app.RefreshToken
	e.must(t, func(ctx context.Context) {
		s := e.newSession(t, ctx, m.ID, t0)
		var err error
		if tok, err = e.repos.Sessions.IssueToken(ctx, s.ID, hash32(21), t0); err != nil {
			t.Fatal(err)
		}
	})
	err := e.run(func(ctx context.Context) error { return e.repos.Sessions.RotateToken(ctx, tok.ID, tok.ExpiresAt) })
	rpWantErr(t, "만료 정각 회전", err, app.ErrNotUpdated)
	err = e.run(func(ctx context.Context) error {
		return e.repos.Sessions.RotateToken(ctx, tok.ID, tok.ExpiresAt.Add(-sec))
	})
	if err != nil {
		t.Errorf("만료 1초 전 회전 실패: %v", err)
	}
}

func TestSessions_Q79_NFR25_DeleteVariants(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "del_sess", "dsess@example.com", t0, true)
	o := e.seedMember(t, "del_sess_o", "dsesso@example.com", t0, true)
	e.must(t, func(ctx context.Context) {
		r := e.repos.Sessions
		a, b, c := e.newSession(t, ctx, m.ID, t0), e.newSession(t, ctx, m.ID, t0), e.newSession(t, ctx, m.ID, t0)
		other := e.newSession(t, ctx, o.ID, t0)
		if _, err := r.IssueToken(ctx, a.ID, hash32(31), t0); err != nil {
			t.Fatal(err)
		}

		ok, err := r.Delete(ctx, a.ID, o.ID)
		if err != nil || ok {
			t.Errorf("남의 세션 Delete = %v, %v, 기대 false", ok, err)
		}
		ok, err = r.Delete(ctx, a.ID, m.ID)
		if err != nil || !ok {
			t.Errorf("Delete = %v, %v, 기대 true", ok, err)
		}
		if _, err := r.LockToken(ctx, hash32(31)); !errors.Is(err, app.ErrNotFound) {
			t.Errorf("세션을 지우면 토큰도 지워진다: %v", err)
		}
		ok, err = r.Delete(ctx, a.ID, m.ID)
		if err != nil || ok {
			t.Errorf("이미 지운 세션 Delete = %v, %v, 기대 false", ok, err)
		}

		n, err := r.DeleteOthers(ctx, m.ID, b.ID)
		if err != nil {
			t.Fatal(err)
		}
		rpWantCount(t, "DeleteOthers", n, 1) // c만 지워진다. other는 남의 세션
		_ = c

		n, err = r.DeleteByMember(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		rpWantCount(t, "DeleteByMember", n, 1) // b
		n, err = r.DeleteByMember(ctx, m.ID)
		if err != nil || n != 0 {
			t.Errorf("다시 DeleteByMember = %d, %v, 기대 0", n, err)
		}
		_ = other
	})
	if got := countRows(t, e.pool, "SELECT count(*) FROM auth_sessions"); got != 1 {
		t.Errorf("남은 세션 = %d, 기대 1(다른 회원)", got)
	}
}

func TestSessions_ADR04_CleanupExpiredTokensThenSessionsWithoutTokens(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "clean_sess", "clean@example.com", t0, true)
	later := t0.Add(h336 / 2)
	e.must(t, func(ctx context.Context) {
		r := e.repos.Sessions
		old := e.newSession(t, ctx, m.ID, t0)
		if _, err := r.IssueToken(ctx, old.ID, hash32(41), t0); err != nil {
			t.Fatal(err)
		}
		live := e.newSession(t, ctx, m.ID, later)
		if _, err := r.IssueToken(ctx, live.ID, hash32(42), later); err != nil {
			t.Fatal(err)
		}

		n, err := r.DeleteExpiredTokens(ctx, t0.Add(h336))
		if err != nil || n != 0 {
			t.Errorf("만료 정각 DeleteExpiredTokens = %d, %v, 기대 0", n, err)
		}
		n, err = r.DeleteSessionsWithoutTokens(ctx)
		if err != nil || n != 0 {
			t.Errorf("토큰이 모두 남은 상태 DeleteSessionsWithoutTokens = %d, %v, 기대 0", n, err)
		}
		n, err = r.DeleteExpiredTokens(ctx, t0.Add(h336+sec))
		if err != nil {
			t.Fatal(err)
		}
		rpWantCount(t, "DeleteExpiredTokens", n, 1)
		n, err = r.DeleteSessionsWithoutTokens(ctx)
		if err != nil {
			t.Fatal(err)
		}
		rpWantCount(t, "DeleteSessionsWithoutTokens", n, 1)
	})
	if got := countRows(t, e.pool, "SELECT count(*) FROM auth_sessions"); got != 1 {
		t.Errorf("남은 세션 = %d, 기대 1", got)
	}
}

// rpNewHash는 ck_members_password_hash_format을 통과하는 다른 argon2id 해시 자리값이다.
const rpNewHash = "$argon2id$v=19$m=19456,t=2,p=1$b3RoZXJzYWx0$b3RoZXJoYXNob3RoZXI"
