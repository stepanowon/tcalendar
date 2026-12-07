//go:build integration

package app_test

// 로그인·토큰 갱신·로그아웃 통합 시험(BE-13, ADR-10, NFR-22, NFR-23, TEST-03, TEST-04).
// 실제 PostgreSQL 저장소와 db.TxManager(회원·일정 제약 매핑 등록) 위에서 app.Auth를 돌리고,
// 비밀번호 검증은 실제 argon2id(auth.Hasher), 토큰은 실제 auth.Tokens다. 시각은 고정 시계다.
// 시험 DB 생성이 느려 하나의 최상위 시험이 DB 하나를 공유하고, 하위 시험은 서로 다른 식별자를 쓴다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/member/app/

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"

	memberpg "tcalendar/backend/internal/member/adapter/postgres"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/db"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	"tcalendar/backend/internal/testkit"
)

type auItEnv struct {
	pool   *pgxpool.Pool
	tx     *db.TxManager
	repos  *memberpg.Repositories
	clk    *clock.Fixed
	tokens *auth.Tokens
	hasher *auth.Hasher
	svc    *app.Auth
}

func newAuItEnv(t *testing.T) *auItEnv {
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
	repos := memberpg.NewRepositories(tx)
	clk := clock.NewFixed(auNow)
	tokens := newAuTokens(t, clk)
	hasher := auth.NewHasher(nil, 4)
	svc := app.NewAuth(app.AuthDeps{
		Tx: tx, Members: repos.Members, LoginFailures: repos.LoginFailures, Sessions: repos.Sessions,
		Hasher: hasher, Tokens: tokens, Secrets: auItSecrets{}, Clock: clk,
	})
	return &auItEnv{pool: pool, tx: tx, repos: repos, clk: clk, tokens: tokens, hasher: hasher, svc: svc}
}

// auItSecrets는 조립 루트의 secretsAdapter와 같은 일을 한다.
type auItSecrets struct{}

func (auItSecrets) New() (string, error) { return auth.NewSecret(nil) }
func (auItSecrets) Hash(s string) []byte { return auth.HashSecret(s) }
func (e *auItEnv) run(fn func(ctx context.Context) error) error {
	return e.tx.InTx(context.Background(), fn)
}

// lowParamHash는 현재보다 낮은 argon2id 파라미터(m=1024,t=1,p=1)의 PHC 해시다(재해시 필요).
func lowParamHash(password string) string {
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte(password), salt, 1, 1024, 1, 32)
	b64 := base64.RawStdEncoding
	return "$argon2id$v=19$m=1024,t=1,p=1$" + b64.EncodeToString(salt) + "$" + b64.EncodeToString(key)
}

// seed는 회원을 저장소로 만든다. 가입은 registered에, 활성·탈퇴는 registered 시각으로 처리한다.
func (e *auItEnv) seed(t *testing.T, loginID, email string, status domain.MemberStatus, registered time.Time, hash string) domain.Member {
	t.Helper()
	su, err := domain.ValidateSignUp(loginID, email, "표시", auPass, "Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "" {
		if hash, err = e.hasher.Hash(context.Background(), auPass); err != nil {
			t.Fatal(err)
		}
	}
	var out domain.Member
	err = e.run(func(ctx context.Context) error {
		m, err := e.repos.Members.Create(ctx, domain.NewPendingMember(uuid.NewV7(), su, hash, registered))
		if err != nil {
			return err
		}
		if status != domain.StatusPendingVerification {
			if err := e.repos.Members.Activate(ctx, m.ID, registered); err != nil {
				return err
			}
		}
		if status == domain.StatusWithdrawn {
			if err := e.repos.Members.Withdraw(ctx, m.ID, registered); err != nil {
				return err
			}
		}
		out = m
		return nil
	})
	if err != nil {
		t.Fatalf("seed(%s): %v", loginID, err)
	}
	return out
}

func (e *auItEnv) active(t *testing.T, loginID string) domain.Member {
	t.Helper()
	return e.seed(t, loginID, loginID+"@example.com", domain.StatusActive, auNow.Add(-time.Hour), "")
}

func (e *auItEnv) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *auItEnv) login(id, pw string) (app.LoginResult, error) {
	return e.svc.Login(context.Background(), id, pw)
}

func (e *auItEnv) refresh(tok string) (app.LoginResult, error) {
	return e.svc.Refresh(context.Background(), tok)
}

func (e *auItEnv) sessionCount(t *testing.T, memberID uuid.UUID) int {
	return e.count(t, "SELECT count(*) FROM auth_sessions WHERE member_id = $1", memberID)
}

func TestAuth_AC04_AC05_AC06_AC70_Integration(t *testing.T) {
	e := newAuItEnv(t)
	ctx := context.Background()

	t.Run("AC-04 틀린 비밀번호 5회 뒤 15분 동안 잠기고 정각에 풀린다", func(t *testing.T) {
		e.clk.Set(auNow)
		lockM := e.active(t, "lock_user")
		for i := 1; i <= app.LoginFailureLimit; i++ {
			_, err := e.login("lock_user", auOther)
			auRequireInvalid(t, "실패", err)
		}
		if n := e.count(t, "SELECT failure_count FROM login_failures WHERE login_id = 'lock_user'"); n != 5 {
			t.Fatalf("저장된 실패 계수 = %d (오류를 돌려줘도 커밋돼야 한다)", n)
		}
		_, err := e.login("lock_user", auPass)
		auRequireLocked(t, "6회째", err, app.LoginLockDuration)

		e.clk.Advance(app.LoginLockDuration - time.Nanosecond)
		_, err = e.login("lock_user", auPass)
		auRequireLocked(t, "15분 직전", err, time.Nanosecond)
		if e.sessionCount(t, lockM.ID) != 0 {
			t.Fatal("잠금 중에 세션이 생겼다")
		}

		e.clk.Advance(time.Nanosecond)
		res, err := e.login("lock_user", auPass)
		if err != nil || res.AccessToken == "" {
			t.Fatalf("15분 정각 로그인: %v", err)
		}
		if n := e.count(t, "SELECT count(*) FROM login_failures WHERE login_id = 'lock_user'"); n != 0 {
			t.Fatalf("성공 뒤 실패 행 %d개", n)
		}
	})

	t.Run("Q-190 잠금 창이 지난 뒤 실패는 1부터 센다", func(t *testing.T) {
		e.clk.Set(auNow)
		e.active(t, "window_user")
		for i := 0; i < app.LoginFailureLimit; i++ {
			_, _ = e.login("window_user", auOther)
		}
		e.clk.Advance(app.LoginLockDuration) // 마지막 실패 + 15분 정각
		_, err := e.login("window_user", auOther)
		auRequireInvalid(t, "풀린 뒤 실패", err)
		if n := e.count(t, "SELECT failure_count FROM login_failures WHERE login_id = 'window_user'"); n != 1 {
			t.Fatalf("실패 계수 = %d, want 1", n)
		}
	})

	t.Run("Q-209 없는 식별자도 같은 401이고 같은 횟수로 잠긴다, 형식 오류는 기록이 없다", func(t *testing.T) {
		e.clk.Set(auNow)
		e.active(t, "exist_user")
		for _, id := range []string{"exist_user", "ghost_user"} {
			for i := 0; i < app.LoginFailureLimit; i++ {
				_, err := e.login(id, auOther)
				if !errors.Is(err, app.ErrInvalidCredentials) {
					t.Fatalf("%s %d회: %v", id, i+1, err)
				}
			}
			_, err := e.login(id, auPass)
			auRequireLocked(t, id, err, app.LoginLockDuration)
		}
		before := e.count(t, "SELECT count(*) FROM login_failures")
		for _, bad := range []string{"Bad-Id", "ab", "UPPER_CASE", "has space"} {
			if _, err := e.login(bad, auPass); !errors.Is(err, app.ErrInvalidCredentials) {
				t.Fatalf("%q: %v", bad, err)
			}
		}
		if after := e.count(t, "SELECT count(*) FROM login_failures"); after != before {
			t.Fatalf("형식이 틀린 식별자가 실패 행을 만들었다: %d → %d", before, after)
		}
	})

	t.Run("AC-70 인증 대기 가입은 토큰 없이 403 오류 값, 기한 지난 가입·탈퇴 회원은 401", func(t *testing.T) {
		e.clk.Set(auNow)
		p := e.seed(t, "pend_user", "Pend.User@Example.COM", domain.StatusPendingVerification, auNow.Add(-24*time.Hour), "")
		_, err := e.login("pend_user", auPass)
		var ve app.EmailVerificationRequiredError
		if !errors.As(err, &ve) || ve.LoginID != "pend_user" || ve.Email != "Pend.User@Example.COM" {
			t.Fatalf("err = %v / %+v", err, ve)
		}
		if e.sessionCount(t, p.ID) != 0 {
			t.Fatal("인증 대기 가입에 세션이 생겼다")
		}

		e.seed(t, "stale_user", "stale@example.com", domain.StatusPendingVerification, auNow.Add(-domain.UnverifiedRegistrationTTL), "")
		if _, err := e.login("stale_user", auPass); !errors.Is(err, app.ErrInvalidCredentials) {
			t.Fatalf("기한 지난 가입: %v", err)
		}
		e.seed(t, "gone_user", "gone@example.com", domain.StatusWithdrawn, auNow.Add(-48*time.Hour), "")
		if _, err := e.login("gone_user", auPass); !errors.Is(err, app.ErrInvalidCredentials) {
			t.Fatalf("탈퇴 회원: %v", err)
		}
	})

	t.Run("데이터 모델 7.1 낮은 파라미터 해시는 로그인 때 현재 파라미터로 다시 저장된다", func(t *testing.T) {
		e.clk.Set(auNow)
		m := e.seed(t, "rehash_user", "rehash@example.com", domain.StatusActive, auNow.Add(-time.Hour), lowParamHash(auPass))
		if _, err := e.login("rehash_user", auOther); !errors.Is(err, app.ErrInvalidCredentials) {
			t.Fatal("틀린 비밀번호가 통과했다")
		}
		var hash string
		read := func() string {
			if err := e.pool.QueryRow(ctx, "SELECT password_hash FROM members WHERE id = $1", m.ID).Scan(&hash); err != nil {
				t.Fatal(err)
			}
			return hash
		}
		if read() != lowParamHash(auPass) {
			t.Fatal("틀린 비밀번호가 해시를 바꿨다")
		}
		if _, err := e.login("rehash_user", auPass); err != nil {
			t.Fatal(err)
		}
		if got := read(); !strings.HasPrefix(got, "$argon2id$v=19$m=19456,t=2,p=1$") {
			t.Fatalf("재해시되지 않았다: %s", got)
		}
		if _, err := e.login("rehash_user", auPass); err != nil {
			t.Fatalf("재해시 뒤 로그인: %v", err)
		}
		if _, err := e.login("rehash_user", auOther); !errors.Is(err, app.ErrInvalidCredentials) {
			t.Fatal("재해시 뒤 틀린 비밀번호가 통과했다")
		}
	})

	t.Run("AC-05 갱신은 토큰 행을 회전하고 이전 토큰 재사용은 세션 전체를 지운다", func(t *testing.T) {
		e.clk.Set(auNow)
		m := e.active(t, "rot_user")
		r1, err := e.login("rot_user", auPass)
		if err != nil {
			t.Fatal(err)
		}
		// 원문이 아니라 해시만 저장된다(NFR-23).
		if n := e.count(t, "SELECT count(*) FROM refresh_tokens WHERE token_hash = $1 AND octet_length(token_hash) = 32", auth.HashSecret(r1.RefreshToken)); n != 1 {
			t.Fatalf("해시 행 = %d", n)
		}
		if n := e.count(t, "SELECT count(*) FROM refresh_tokens WHERE token_hash = $1", []byte(r1.RefreshToken)); n != 0 {
			t.Fatal("원문이 저장됐다")
		}

		e.clk.Advance(time.Minute)
		r2, err := e.refresh(r1.RefreshToken)
		if err != nil {
			t.Fatal(err)
		}
		if n := e.count(t, `SELECT count(*) FROM refresh_tokens t JOIN auth_sessions s ON s.id = t.session_id
			WHERE s.member_id = $1 AND t.rotated_at IS NOT NULL`, m.ID); n != 1 {
			t.Fatalf("회전된 행 = %d", n)
		}
		if n := e.count(t, `SELECT count(*) FROM refresh_tokens t JOIN auth_sessions s ON s.id = t.session_id
			WHERE s.member_id = $1 AND t.rotated_at IS NULL`, m.ID); n != 1 {
			t.Fatalf("현재 행 = %d", n)
		}
		if id, err := e.tokens.Verify(r2.AccessToken); err != nil || id != m.ID {
			t.Fatalf("새 Access Token: %v", err)
		}

		_, err = e.refresh(r1.RefreshToken) // 회전된 토큰 재사용
		if !errors.Is(err, app.ErrRefreshTokenInvalid) {
			t.Fatalf("재사용 err = %v", err)
		}
		if e.sessionCount(t, m.ID) != 0 {
			t.Fatal("재사용 감지가 세션을 지우지 않았다(오류와 함께 커밋돼야 한다)")
		}
		if n := e.count(t, "SELECT count(*) FROM refresh_tokens WHERE token_hash = $1", auth.HashSecret(r2.RefreshToken)); n != 0 {
			t.Fatal("세션 삭제가 토큰을 함께 지우지 않았다")
		}
		if _, err := e.refresh(r2.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
			t.Fatalf("최신 토큰 err = %v", err)
		}
	})

	t.Run("NFR-23 Refresh Token은 336시간 정각에 만료된다", func(t *testing.T) {
		e.clk.Set(auNow)
		e.active(t, "exp_user")
		r1, err := e.login("exp_user", auPass)
		if err != nil {
			t.Fatal(err)
		}
		if n := e.count(t, "SELECT count(*) FROM refresh_tokens WHERE token_hash = $1 AND expires_at = issued_at + interval '336 hours' AND issued_at = $2",
			auth.HashSecret(r1.RefreshToken), auNow); n != 1 {
			t.Fatalf("만료 시각 행 = %d", n)
		}
		e.clk.Set(auNow.Add(336*time.Hour - time.Nanosecond))
		r2, err := e.refresh(r1.RefreshToken)
		if err != nil {
			t.Fatalf("만료 직전 갱신: %v", err)
		}
		e.clk.Set(auNow.Add(336*time.Hour - time.Nanosecond + 336*time.Hour)) // 새 토큰도 정각에 만료
		if _, err := e.refresh(r2.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
			t.Fatalf("만료 뒤 err = %v", err)
		}
	})

	t.Run("NFR-25 갱신 시 회원 상태를 다시 본다(탈퇴 회원은 거부)", func(t *testing.T) {
		e.clk.Set(auNow)
		m := e.active(t, "left_user")
		r1, err := e.login("left_user", auPass)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.run(func(ctx context.Context) error { return e.repos.Members.Withdraw(ctx, m.ID, auNow) }); err != nil {
			t.Fatal(err)
		}
		if _, err := e.refresh(r1.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("AC-05 같은 토큰의 동시 갱신은 하나만 성공한다", func(t *testing.T) {
		e.clk.Set(auNow)
		e.active(t, "race_user")
		r1, err := e.login("race_user", auPass)
		if err != nil {
			t.Fatal(err)
		}
		const n = 8
		var (
			wg      sync.WaitGroup
			mu      sync.Mutex
			success int
			invalid int
			others  []error
		)
		start := make(chan struct{})
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, err := e.refresh(r1.RefreshToken)
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err == nil:
					success++
				case errors.Is(err, app.ErrRefreshTokenInvalid):
					invalid++
				default:
					others = append(others, err)
				}
			}()
		}
		close(start)
		wg.Wait()
		if success != 1 || invalid != n-1 || len(others) != 0 {
			t.Fatalf("성공 %d, 거부 %d, 그 밖의 오류 %v", success, invalid, others)
		}
	})

	t.Run("AC-06 기기 X 로그아웃은 X의 세션만 끝낸다", func(t *testing.T) {
		e.clk.Set(auNow)
		m := e.active(t, "dev_user")
		x, err := e.login("dev_user", auPass)
		if err != nil {
			t.Fatal(err)
		}
		y, err := e.login("dev_user", auPass)
		if err != nil {
			t.Fatal(err)
		}
		if e.sessionCount(t, m.ID) != 2 {
			t.Fatal("세션이 둘이어야 한다")
		}
		if err := e.svc.Logout(ctx, x.RefreshToken); err != nil {
			t.Fatal(err)
		}
		if e.sessionCount(t, m.ID) != 1 {
			t.Fatalf("로그아웃 뒤 세션 %d", e.sessionCount(t, m.ID))
		}
		if _, err := e.refresh(x.RefreshToken); !errors.Is(err, app.ErrRefreshTokenInvalid) {
			t.Fatalf("X 갱신 err = %v", err)
		}
		if _, err := e.refresh(y.RefreshToken); err != nil {
			t.Fatalf("Y 갱신: %v", err)
		}
		// 모르는 토큰·두 번째 로그아웃도 성공이다.
		for _, tok := range []string{"", "unknown", x.RefreshToken} {
			if err := e.svc.Logout(ctx, tok); err != nil {
				t.Fatalf("로그아웃(%q): %v", tok, err)
			}
		}
		if e.sessionCount(t, m.ID) != 1 {
			t.Fatal("무효 토큰 로그아웃이 Y의 세션을 지웠다")
		}
	})
}
