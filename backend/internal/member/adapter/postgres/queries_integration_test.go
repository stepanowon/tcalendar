//go:build integration

// 회원 sqlc 쿼리 통합 시험(DB-05, TEST-03, TEST-04).
// 기대 동작은 데이터 모델(docs/6-erd.md) 6.2~6.4절·7장·9.2절과 PRD Q-90(현재 ≥ 기준 + 유효 기간이면 만료)에서 옮겼다.
// 모든 업무 시각은 고정 UTC 리터럴을 $now로 넘긴다(Q-185). 기한 경계는 직전·정각·직후로 본다(TEST-03).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/member/...
package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tcalendar/backend/internal/member/adapter/postgres/sqlc"
	"tcalendar/backend/internal/testkit"
)

// t0은 시험의 기준 시각이다(AC-67, AC-69의 2027-03-01 09:00:00, UTC).
var t0 = time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)

const (
	h168        = 168 * time.Hour // BR-50 미인증 가입 기한
	h24         = 24 * time.Hour  // BR-09 인증 링크 유효 시간
	m30         = 30 * time.Minute
	h336        = 336 * time.Hour // NFR-23 Refresh Token 수명
	sec         = time.Second
	testPwdHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNo"
)

// ---------------------------------------------------------------------
// 도우미
// ---------------------------------------------------------------------

// setup은 빈 시험 DB에 goose 마이그레이션을 모두 적용하고 풀과 Queries를 돌려준다(TEST-04).
func setup(t *testing.T) (*pgxpool.Pool, *sqlc.Queries) {
	t.Helper()
	dbURL := testkit.TempDatabase(t)
	if _, err := testkit.Migrator(t, dbURL).Up(context.Background()); err != nil {
		t.Fatalf("마이그레이션 Up 실패: %v", err)
	}
	pool := testkit.Pool(t, dbURL)
	return pool, sqlc.New(pool)
}

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }

// hash32는 길이 32바이트 해시 자리값이다(ck_member_links_token_hash_length, ck_refresh_tokens_token_hash_length).
func hash32(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }

func createPending(t *testing.T, q *sqlc.Queries, loginID, email string, now time.Time) sqlc.Member {
	t.Helper()
	m, err := q.CreateMember(context.Background(), sqlc.CreateMemberParams{
		ID:           uuid.NewV7(),
		LoginID:      loginID,
		Email:        email,
		DisplayName:  "시험 " + loginID,
		PasswordHash: testPwdHash,
		TimeZone:     "Asia/Seoul",
		Now:          now,
	})
	if err != nil {
		t.Fatalf("CreateMember(%s) 실패: %v", loginID, err)
	}
	return m
}

func createActive(t *testing.T, q *sqlc.Queries, loginID, email string, now time.Time) sqlc.Member {
	t.Helper()
	m := createPending(t, q, loginID, email, now)
	n, err := q.ActivateMember(context.Background(), sqlc.ActivateMemberParams{Now: now, ID: m.ID})
	if err != nil || n != 1 {
		t.Fatalf("ActivateMember(%s) = %d, %v", loginID, n, err)
	}
	return m
}

func execRows(t *testing.T, label string, want int64, n int64, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s 오류: %v", label, err)
	}
	if n != want {
		t.Errorf("%s 바뀐 행 = %d, 기대 %d", label, n, want)
	}
}

func requireNoRows(t *testing.T, label string, err error) {
	t.Helper()
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("%s: 기대 pgx.ErrNoRows, 실제 %v", label, err)
	}
}

func requirePgError(t *testing.T, err error, code, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("기대 PgError %s(%s), 실제 %v", code, constraint, err)
	}
	if pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Errorf("PgError = %s(%s), 기대 %s(%s)", pgErr.Code, pgErr.ConstraintName, code, constraint)
	}
}

func sameTime(t *testing.T, label string, got, want time.Time) {
	t.Helper()
	if !got.Equal(want) {
		t.Errorf("%s = %v, 기대 %v", label, got.UTC(), want)
	}
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("행 수 조회 실패(%s): %v", sql, err)
	}
	return n
}

// inTx는 fn을 트랜잭션에서 실행하고 되돌린다(잠금 쿼리 확인용).
func inTx(t *testing.T, pool *pgxpool.Pool, fn func(q *sqlc.Queries)) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin 실패: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	fn(sqlc.New(tx))
}

// ---------------------------------------------------------------------
// members: 삽입·조회·잠금
// ---------------------------------------------------------------------

func TestMemberQueries_CreateAndGetMember(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()

	m := createPending(t, q, "kim01", "Kim@Example.COM", t0)

	t.Run("UC-01 가입은 인증 대기 상태로 저장되고 업무 시각은 $now", func(t *testing.T) {
		if m.Status != "PENDING_VERIFICATION" {
			t.Errorf("status = %s", m.Status)
		}
		sameTime(t, "registered_at", m.RegisteredAt.Time, t0)
		sameTime(t, "updated_at", m.UpdatedAt, t0)
		if m.ActivatedAt.Valid || m.WithdrawnAt.Valid {
			t.Errorf("activated_at/withdrawn_at이 NULL이 아니다: %+v", m)
		}
		if m.EmailKey.String != "kim@example.com" {
			t.Errorf("Q-181 email_key = %q", m.EmailKey.String)
		}
	})

	t.Run("BR-02 식별자·ID로 조회, 없으면 ErrNoRows", func(t *testing.T) {
		got, err := q.GetMemberByID(ctx, m.ID)
		if err != nil || got.LoginID != "kim01" {
			t.Errorf("GetMemberByID = %+v, %v", got, err)
		}
		got, err = q.GetMemberByLoginID(ctx, "kim01")
		if err != nil || got.ID != m.ID {
			t.Errorf("GetMemberByLoginID = %+v, %v", got, err)
		}
		_, err = q.GetMemberByLoginID(ctx, "nobody")
		requireNoRows(t, "없는 식별자", err)
		_, err = q.GetMemberByID(ctx, uuid.NewV7())
		requireNoRows(t, "없는 ID", err)
	})

	t.Run("BR-02 같은 로그인 식별자 가입은 uq_members_login_id 위반", func(t *testing.T) {
		_, err := q.CreateMember(ctx, sqlc.CreateMemberParams{
			ID: uuid.NewV7(), LoginID: "kim01", Email: "other@example.com",
			DisplayName: "다른", PasswordHash: testPwdHash, TimeZone: "UTC", Now: t0,
		})
		requirePgError(t, err, "23505", "uq_members_login_id")
	})

	t.Run("BR-08 이메일 키 조회는 ACTIVE만, ASCII 대소문자만 무시(Q-181)", func(t *testing.T) {
		_, err := q.FindActiveMemberByEmailKey(ctx, "kim@example.com")
		requireNoRows(t, "인증 대기 회원은 찾지 않음", err)

		n, err := q.ActivateMember(ctx, sqlc.ActivateMemberParams{Now: t0.Add(time.Hour), ID: m.ID})
		execRows(t, "ActivateMember", 1, n, err)

		for _, in := range []string{"kim@example.com", "KIM@EXAMPLE.COM", "kIm@eXample.Com"} {
			got, err := q.FindActiveMemberByEmailKey(ctx, in)
			if err != nil || got.ID != m.ID {
				t.Errorf("FindActiveMemberByEmailKey(%q) = %v, %v", in, got.ID, err)
			}
		}
		_, err = q.FindActiveMemberByEmailKey(ctx, "kim2@example.com")
		requireNoRows(t, "다른 주소", err)

		u := createActive(t, q, "umlaut1", "Äbc@example.com", t0)
		got, err := q.FindActiveMemberByEmailKey(ctx, "ÄBC@EXAMPLE.COM")
		if err != nil || got.ID != u.ID {
			t.Errorf("ASCII만 접기: ÄBC@EXAMPLE.COM = %v, %v", got.ID, err)
		}
		_, err = q.FindActiveMemberByEmailKey(ctx, "äbc@example.com")
		requireNoRows(t, "Q-181 비ASCII 문자는 접지 않음", err)
	})

	t.Run("Q-186 잠금 조회(FOR UPDATE, FOR SHARE, 이메일 키 FOR UPDATE)", func(t *testing.T) {
		inTx(t, pool, func(tq *sqlc.Queries) {
			if got, err := tq.LockMemberForUpdate(ctx, m.ID); err != nil || got.ID != m.ID {
				t.Errorf("LockMemberForUpdate = %v, %v", got.ID, err)
			}
			if got, err := tq.LockMemberForShare(ctx, m.ID); err != nil || got.ID != m.ID {
				t.Errorf("LockMemberForShare = %v, %v", got.ID, err)
			}
			if got, err := tq.LockActiveMemberByEmailKeyForUpdate(ctx, "KIM@example.com"); err != nil || got.ID != m.ID {
				t.Errorf("LockActiveMemberByEmailKeyForUpdate = %v, %v", got.ID, err)
			}
			_, err := tq.LockMemberForUpdate(ctx, uuid.NewV7())
			requireNoRows(t, "없는 회원 잠금", err)
		})
		p := createPending(t, q, "pend01", "pend@example.com", t0)
		inTx(t, pool, func(tq *sqlc.Queries) {
			_, err := tq.LockActiveMemberByEmailKeyForUpdate(ctx, "pend@example.com")
			requireNoRows(t, "인증 대기 회원은 이메일 키 잠금 대상 아님", err)
			if got, err := tq.LockMemberForShare(ctx, p.ID); err != nil || got.Status != "PENDING_VERIFICATION" {
				t.Errorf("LockMemberForShare(인증 대기) = %+v, %v", got, err)
			}
		})
	})
}

// ---------------------------------------------------------------------
// members: 조건부 활성화(데이터 모델 6.2절), 미인증 가입 삭제(6.3절)
// ---------------------------------------------------------------------

func TestMemberQueries_ActivateMember(t *testing.T) {
	_, q := setup(t)
	ctx := context.Background()

	t.Run("AC-69 가입 후 168시간 직전에는 활성화, 두 번째 호출은 0행(AC-60)", func(t *testing.T) {
		m := createPending(t, q, "park01", "park01@example.com", t0)
		now := t0.Add(h168 - sec)
		n, err := q.ActivateMember(ctx, sqlc.ActivateMemberParams{Now: now, ID: m.ID})
		execRows(t, "1차 활성화", 1, n, err)
		got, _ := q.GetMemberByID(ctx, m.ID)
		if got.Status != "ACTIVE" {
			t.Errorf("status = %s", got.Status)
		}
		sameTime(t, "activated_at", got.ActivatedAt.Time, now)
		sameTime(t, "updated_at", got.UpdatedAt, now)

		n, err = q.ActivateMember(ctx, sqlc.ActivateMemberParams{Now: now.Add(sec), ID: m.ID})
		execRows(t, "2차 활성화(이미 ACTIVE)", 0, n, err)
	})

	t.Run("AC-69 가입 후 정확히 168시간이면 기한 지남이라 0행(Q-90)", func(t *testing.T) {
		m := createPending(t, q, "park02", "park02@example.com", t0)
		for _, now := range []time.Time{t0.Add(h168), t0.Add(h168 + sec)} {
			n, err := q.ActivateMember(ctx, sqlc.ActivateMemberParams{Now: now, ID: m.ID})
			execRows(t, "기한 정각·직후 활성화", 0, n, err)
		}
		got, _ := q.GetMemberByID(ctx, m.ID)
		if got.Status != "PENDING_VERIFICATION" {
			t.Errorf("status = %s", got.Status)
		}
	})

	t.Run("BR-08 같은 이메일(대소문자 다름) 두 번째 활성화는 uq_members_active_email_key 위반", func(t *testing.T) {
		a := createPending(t, q, "dup_a", "Dup@Example.com", t0)
		b := createPending(t, q, "dup_b", "dup@example.COM", t0)
		n, err := q.ActivateMember(ctx, sqlc.ActivateMemberParams{Now: t0.Add(time.Hour), ID: a.ID})
		execRows(t, "a 활성화", 1, n, err)
		_, err = q.ActivateMember(ctx, sqlc.ActivateMemberParams{Now: t0.Add(time.Hour), ID: b.ID})
		requirePgError(t, err, "23505", "uq_members_active_email_key")
	})
}

func TestMemberQueries_DeleteExpiredPendingMembers(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()

	t.Run("AC-69 같은 식별자의 기한 지난 인증 대기 가입 삭제(직전 0행, 정각 1행) 후 재가입", func(t *testing.T) {
		m := createPending(t, q, "park03", "park@example.com", t0)
		if _, err := q.CreateMemberLink(ctx, sqlc.CreateMemberLinkParams{
			ID: uuid.NewV7(), MemberID: m.ID, Purpose: "SIGNUP_VERIFICATION", Now: t0,
		}); err != nil {
			t.Fatalf("CreateMemberLink: %v", err)
		}
		if err := q.CreateMailSendRecord(ctx, sqlc.CreateMailSendRecordParams{
			MemberID: m.ID, Kind: "SIGNUP_VERIFICATION", Now: t0,
		}); err != nil {
			t.Fatalf("CreateMailSendRecord: %v", err)
		}

		n, err := q.DeleteExpiredPendingMemberByLoginID(ctx, sqlc.DeleteExpiredPendingMemberByLoginIDParams{
			LoginID: "park03", Now: t0.Add(h168 - sec),
		})
		execRows(t, "08:59:59 삭제", 0, n, err)
		n, err = q.DeleteExpiredPendingMemberByLoginID(ctx, sqlc.DeleteExpiredPendingMemberByLoginIDParams{
			LoginID: "park03", Now: t0.Add(h168),
		})
		execRows(t, "09:00:00 삭제", 1, n, err)

		if c := countRows(t, pool, "SELECT count(*) FROM member_links WHERE member_id = $1", m.ID); c != 0 {
			t.Errorf("BR-50 링크 CASCADE 삭제 안 됨: %d", c)
		}
		if c := countRows(t, pool, "SELECT count(*) FROM mail_send_records WHERE member_id = $1", m.ID); c != 0 {
			t.Errorf("BR-50 발송 기록 CASCADE 삭제 안 됨: %d", c)
		}
		again := createPending(t, q, "park03", "park@example.com", t0.Add(h168))
		if again.ID == m.ID {
			t.Error("재가입이 원래 행을 돌려줬다")
		}
	})

	t.Run("BR-50 같은 식별자 삭제는 ACTIVE 회원을 지우지 않음", func(t *testing.T) {
		createActive(t, q, "act01", "act01@example.com", t0)
		n, err := q.DeleteExpiredPendingMemberByLoginID(ctx, sqlc.DeleteExpiredPendingMemberByLoginIDParams{
			LoginID: "act01", Now: t0.Add(10 * h168),
		})
		execRows(t, "ACTIVE 삭제 시도", 0, n, err)
	})

	t.Run("UC-22 주기 삭제는 168시간 정각부터, 인증 대기만", func(t *testing.T) {
		base := t0.Add(100 * time.Hour)
		createPending(t, q, "pend_a", "pend_a@example.com", base)
		createPending(t, q, "pend_b", "pend_b@example.com", base.Add(sec))
		createActive(t, q, "act_c", "act_c@example.com", base)

		n, err := q.DeleteExpiredPendingMembers(ctx, base.Add(h168-sec))
		execRows(t, "직전", 0, n, err)
		n, err = q.DeleteExpiredPendingMembers(ctx, base.Add(h168))
		execRows(t, "정각(pend_a)", 1, n, err)
		n, err = q.DeleteExpiredPendingMembers(ctx, base.Add(h168+sec))
		execRows(t, "직후(pend_b)", 1, n, err)
		if _, err := q.GetMemberByLoginID(ctx, "act_c"); err != nil {
			t.Errorf("ACTIVE 회원이 지워졌다: %v", err)
		}
	})
}

// ---------------------------------------------------------------------
// member_links(데이터 모델 3.2절·7.3절)
// ---------------------------------------------------------------------

func TestMemberQueries_MemberLinks(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()

	newLink := func(t *testing.T, member uuid.UUID, purpose string, target pgtype.Text, now time.Time) sqlc.MemberLink {
		t.Helper()
		l, err := q.CreateMemberLink(ctx, sqlc.CreateMemberLinkParams{
			ID: uuid.NewV7(), MemberID: member, Purpose: purpose, TargetEmail: target, Now: now,
		})
		if err != nil {
			t.Fatalf("CreateMemberLink(%s): %v", purpose, err)
		}
		return l
	}
	record := func(t *testing.T, l sqlc.MemberLink, h []byte, now time.Time) {
		t.Helper()
		if _, err := q.RecordMemberLinkTokenHash(ctx, sqlc.RecordMemberLinkTokenHashParams{TokenHash: h, ID: l.ID, Now: now}); err != nil {
			t.Fatalf("RecordMemberLinkTokenHash: %v", err)
		}
	}
	use := func(h []byte, purpose string, now time.Time) (sqlc.MemberLink, error) {
		return q.UseMemberLink(ctx, sqlc.UseMemberLinkParams{Now: now, TokenHash: h, Purpose: purpose})
	}

	t.Run("BR-09 BR-53 생성 시 만료 = 발급 + 24시간(재설정 30분), 해시는 아직 없음", func(t *testing.T) {
		m := createPending(t, q, "link01", "link01@example.com", t0)
		l := newLink(t, m.ID, "SIGNUP_VERIFICATION", pgtype.Text{}, t0)
		sameTime(t, "issued_at", l.IssuedAt, t0)
		sameTime(t, "expires_at", l.ExpiresAt, t0.Add(h24))
		if l.TokenHash != nil || l.UsedAt.Valid || l.SupersededAt.Valid {
			t.Errorf("새 링크 상태 = %+v", l)
		}
		a := createActive(t, q, "link02", "link02@example.com", t0)
		r := newLink(t, a.ID, "PASSWORD_RESET", pgtype.Text{}, t0)
		sameTime(t, "재설정 expires_at", r.ExpiresAt, t0.Add(m30))
		e := newLink(t, a.ID, "EMAIL_CHANGE", text("new@example.com"), t0)
		sameTime(t, "이메일 변경 expires_at", e.ExpiresAt, t0.Add(h24))
		if e.TargetEmail.String != "new@example.com" {
			t.Errorf("target_email = %v", e.TargetEmail)
		}
	})

	t.Run("AC-67 사용은 만료 1초 전 성공, 두 번째 사용은 0행(AC-68)", func(t *testing.T) {
		m := createPending(t, q, "link03", "link03@example.com", t0)
		l := newLink(t, m.ID, "SIGNUP_VERIFICATION", pgtype.Text{}, t0)
		h := hash32(3)
		record(t, l, h, t0.Add(sec))

		now := t0.Add(h24 - sec)
		if v, err := q.GetValidMemberLinkByTokenHash(ctx, sqlc.GetValidMemberLinkByTokenHashParams{TokenHash: h, Purpose: "SIGNUP_VERIFICATION", Now: now}); err != nil || v.ID != l.ID {
			t.Errorf("GetValidMemberLinkByTokenHash(직전) = %v, %v", v.ID, err)
		}
		_, err := use(h, "PASSWORD_RESET", now)
		requireNoRows(t, "용도가 다르면 사용 불가", err)
		got, err := use(h, "SIGNUP_VERIFICATION", now)
		if err != nil || got.ID != l.ID {
			t.Fatalf("UseMemberLink(직전) = %v, %v", got.ID, err)
		}
		sameTime(t, "used_at", got.UsedAt.Time, now)

		_, err = use(h, "SIGNUP_VERIFICATION", now.Add(sec/2))
		requireNoRows(t, "AC-68 이미 사용한 링크", err)
		_, err = q.GetValidMemberLinkByTokenHash(ctx, sqlc.GetValidMemberLinkByTokenHashParams{TokenHash: h, Purpose: "SIGNUP_VERIFICATION", Now: now})
		requireNoRows(t, "사용한 링크 유효 판정", err)
	})

	t.Run("AC-67 Q-90 발급 + 24시간 정각부터 만료(사용·유효 판정·해시 기록 0행)", func(t *testing.T) {
		m := createPending(t, q, "link04", "link04@example.com", t0)
		l := newLink(t, m.ID, "SIGNUP_VERIFICATION", pgtype.Text{}, t0)
		h := hash32(4)
		record(t, l, h, t0)

		for _, now := range []time.Time{t0.Add(h24), t0.Add(h24 + sec)} {
			_, err := q.GetValidMemberLinkByTokenHash(ctx, sqlc.GetValidMemberLinkByTokenHashParams{TokenHash: h, Purpose: "SIGNUP_VERIFICATION", Now: now})
			requireNoRows(t, "만료 링크 유효 판정", err)
			_, err = use(h, "SIGNUP_VERIFICATION", now)
			requireNoRows(t, "만료 링크 사용", err)
			_, err = q.RecordMemberLinkTokenHash(ctx, sqlc.RecordMemberLinkTokenHashParams{TokenHash: hash32(40), ID: l.ID, Now: now})
			requireNoRows(t, "Q-131 만료 링크에 해시 기록", err)
		}
	})

	t.Run("BR-53 재설정 링크는 30분 정각부터 만료", func(t *testing.T) {
		a := createActive(t, q, "link05", "link05@example.com", t0)
		l := newLink(t, a.ID, "PASSWORD_RESET", pgtype.Text{}, t0)
		h := hash32(5)
		record(t, l, h, t0)
		_, err := use(h, "PASSWORD_RESET", t0.Add(m30))
		requireNoRows(t, "30분 정각", err)
		if _, err := use(h, "PASSWORD_RESET", t0.Add(m30-sec)); err != nil {
			t.Errorf("30분 1초 전 사용 실패: %v", err)
		}
	})

	t.Run("Q-101 대체: 이전 링크 무효, 새 링크 사용 가능, 살아 있는 링크는 1개", func(t *testing.T) {
		m := createPending(t, q, "link06", "link06@example.com", t0)
		l1 := newLink(t, m.ID, "SIGNUP_VERIFICATION", pgtype.Text{}, t0)
		h1 := hash32(61)
		record(t, l1, h1, t0)

		_, err := q.CreateMemberLink(ctx, sqlc.CreateMemberLinkParams{
			ID: uuid.NewV7(), MemberID: m.ID, Purpose: "SIGNUP_VERIFICATION", Now: t0.Add(time.Minute),
		})
		requirePgError(t, err, "23505", "uq_member_links_current")

		now := t0.Add(10 * time.Minute)
		n, err := q.SupersedeCurrentMemberLink(ctx, sqlc.SupersedeCurrentMemberLinkParams{Now: now, MemberID: m.ID, Purpose: "SIGNUP_VERIFICATION"})
		execRows(t, "대체", 1, n, err)
		n, err = q.SupersedeCurrentMemberLink(ctx, sqlc.SupersedeCurrentMemberLinkParams{Now: now, MemberID: m.ID, Purpose: "SIGNUP_VERIFICATION"})
		execRows(t, "살아 있는 링크 없음", 0, n, err)

		l2 := newLink(t, m.ID, "SIGNUP_VERIFICATION", pgtype.Text{}, now)
		h2 := hash32(62)
		record(t, l2, h2, now)

		_, err = use(h1, "SIGNUP_VERIFICATION", now.Add(time.Minute))
		requireNoRows(t, "AC-68 대체된 L1 사용", err)
		_, err = q.RecordMemberLinkTokenHash(ctx, sqlc.RecordMemberLinkTokenHashParams{TokenHash: hash32(63), ID: l1.ID, Now: now})
		requireNoRows(t, "Q-131 대체된 링크에 해시 기록", err)
		if got, err := use(h2, "SIGNUP_VERIFICATION", now.Add(time.Minute)); err != nil || got.ID != l2.ID {
			t.Errorf("L2 사용 = %v, %v", got.ID, err)
		}
		var supersededAt pgtype.Timestamptz
		if err := pool.QueryRow(ctx, "SELECT superseded_at FROM member_links WHERE id = $1", l1.ID).Scan(&supersededAt); err != nil {
			t.Fatal(err)
		}
		sameTime(t, "L1 superseded_at", supersededAt.Time, now)
	})

	t.Run("Q-131 해시는 재시도마다 덮어쓰여 앞선 값은 쓸 수 없음", func(t *testing.T) {
		m := createPending(t, q, "link07", "link07@example.com", t0)
		l := newLink(t, m.ID, "SIGNUP_VERIFICATION", pgtype.Text{}, t0)
		record(t, l, hash32(71), t0)
		record(t, l, hash32(72), t0.Add(time.Minute))
		_, err := use(hash32(71), "SIGNUP_VERIFICATION", t0.Add(2*time.Minute))
		requireNoRows(t, "앞선 해시", err)
		if _, err := use(hash32(72), "SIGNUP_VERIFICATION", t0.Add(2*time.Minute)); err != nil {
			t.Errorf("마지막 해시 사용 실패: %v", err)
		}
	})

	t.Run("7.7절 만료 링크 정리는 expires_at < $now(정각은 남김)", func(t *testing.T) {
		base := t0.Add(1000 * time.Hour)
		m := createPending(t, q, "link08", "link08@example.com", base)
		l := newLink(t, m.ID, "SIGNUP_VERIFICATION", pgtype.Text{}, base)
		before := countRows(t, pool, "SELECT count(*) FROM member_links")
		n, err := q.DeleteExpiredMemberLinks(ctx, l.ExpiresAt)
		if err != nil {
			t.Fatal(err)
		}
		// 앞 하위 시험의 링크(t0 기준, 이미 만료)는 지워지고 이 링크는 남는다.
		if c := countRows(t, pool, "SELECT count(*) FROM member_links WHERE id = $1", l.ID); c != 1 {
			t.Errorf("정각에 지워졌다")
		}
		if int(n) != before-1 {
			t.Errorf("정각 정리 행 수 = %d, 기대 %d", n, before-1)
		}
		n, err = q.DeleteExpiredMemberLinks(ctx, l.ExpiresAt.Add(sec))
		execRows(t, "직후 정리", 1, n, err)
	})
}

// ---------------------------------------------------------------------
// mail_send_records(데이터 모델 7.4절, 7.7절)
// ---------------------------------------------------------------------

func TestMemberQueries_MailSendRecords(t *testing.T) {
	_, q := setup(t)
	ctx := context.Background()

	m := createPending(t, q, "mail01", "mail01@example.com", t0)
	other := createPending(t, q, "mail02", "mail02@example.com", t0)
	add := func(member uuid.UUID, kind string, at time.Time) {
		t.Helper()
		if err := q.CreateMailSendRecord(ctx, sqlc.CreateMailSendRecordParams{MemberID: member, Kind: kind, Now: at}); err != nil {
			t.Fatalf("CreateMailSendRecord: %v", err)
		}
	}
	add(m.ID, "SIGNUP_RESEND", t0)
	add(m.ID, "SIGNUP_RESEND", t0.Add(20*time.Minute))
	add(m.ID, "SIGNUP_RESEND", t0.Add(40*time.Minute))
	add(m.ID, "SIGNUP_VERIFICATION", t0)
	add(other.ID, "SIGNUP_RESEND", t0)

	count := func(now time.Time) int64 {
		t.Helper()
		n, err := q.CountRecentMailSendRecords(ctx, sqlc.CountRecentMailSendRecordsParams{MemberID: m.ID, Kind: "SIGNUP_RESEND", Now: now})
		if err != nil {
			t.Fatalf("CountRecentMailSendRecords: %v", err)
		}
		return n
	}

	t.Run("AC-68 Q-106 최근 60분 개수는 회원·종류별, recorded_at > $now - 60분", func(t *testing.T) {
		if n := count(t0.Add(60*time.Minute - sec)); n != 3 {
			t.Errorf("60분 1초 전 = %d, 기대 3", n)
		}
		if n := count(t0.Add(60 * time.Minute)); n != 2 {
			t.Errorf("정확히 60분(t0 기록 제외) = %d, 기대 2", n)
		}
		if n := count(t0.Add(100 * time.Minute)); n != 0 {
			t.Errorf("100분 = %d, 기대 0", n)
		}
	})

	t.Run("7.7절 정리는 recorded_at < $now - 60분(정각은 남김)", func(t *testing.T) {
		n, err := q.DeleteOldMailSendRecords(ctx, t0.Add(60*time.Minute))
		execRows(t, "정각 정리", 0, n, err)
		n, err = q.DeleteOldMailSendRecords(ctx, t0.Add(60*time.Minute+sec))
		execRows(t, "직후 정리(t0 기록 3건)", 3, n, err)
		n, err = q.DeleteMailSendRecordsByMember(ctx, m.ID)
		execRows(t, "6.4절 회원 기록 삭제", 2, n, err)
	})
}

// ---------------------------------------------------------------------
// login_failures(7.5절), password_recheck_failures(7.8절)
// ---------------------------------------------------------------------

func TestMemberQueries_LoginFailures(t *testing.T) {
	_, q := setup(t)
	ctx := context.Background()

	fail := func(loginID string, now time.Time) sqlc.LoginFailure {
		t.Helper()
		f, err := q.UpsertLoginFailure(ctx, sqlc.UpsertLoginFailureParams{LoginID: loginID, Now: now})
		if err != nil {
			t.Fatalf("UpsertLoginFailure: %v", err)
		}
		return f
	}

	t.Run("AC-04 연속 실패는 누적, 15분 1초 전 실패는 계속 센다", func(t *testing.T) {
		var f sqlc.LoginFailure
		for i := range 5 {
			f = fail("kim01", t0.Add(time.Duration(i)*time.Minute))
		}
		if f.FailureCount != 5 {
			t.Errorf("5회 뒤 failure_count = %d", f.FailureCount)
		}
		sameTime(t, "last_failed_at", f.LastFailedAt, t0.Add(4*time.Minute))
		f = fail("kim01", f.LastFailedAt.Add(15*time.Minute-sec))
		if f.FailureCount != 6 {
			t.Errorf("15분 전 실패 failure_count = %d, 기대 6", f.FailureCount)
		}
		got, err := q.GetLoginFailure(ctx, "kim01")
		if err != nil || got.FailureCount != 6 {
			t.Errorf("GetLoginFailure = %+v, %v", got, err)
		}
	})

	t.Run("Q-81 마지막 실패 후 정확히 15분 뒤 실패는 1부터 다시", func(t *testing.T) {
		_ = fail("lee02", t0)
		f := fail("lee02", t0.Add(time.Minute))
		f = fail("lee02", f.LastFailedAt.Add(15*time.Minute))
		if f.FailureCount != 1 {
			t.Errorf("failure_count = %d, 기대 1", f.FailureCount)
		}
	})

	t.Run("Q-190 존재하지 않는 형식 맞는 식별자도 기록, 형식 틀리면 ck 위반", func(t *testing.T) {
		if f := fail("ghost_99", t0); f.FailureCount != 1 {
			t.Errorf("failure_count = %d", f.FailureCount)
		}
		_, err := q.UpsertLoginFailure(ctx, sqlc.UpsertLoginFailureParams{LoginID: "No!", Now: t0})
		requirePgError(t, err, "23514", "ck_login_failures_login_id_format")
	})

	t.Run("Q-81 성공 시 삭제, 7.7절 15분 지난 행 정리(정각은 남김)", func(t *testing.T) {
		n, err := q.DeleteLoginFailure(ctx, "ghost_99")
		execRows(t, "DeleteLoginFailure", 1, n, err)
		_, err = q.GetLoginFailure(ctx, "ghost_99")
		requireNoRows(t, "삭제 뒤 조회", err)

		base := t0.Add(1000 * time.Hour)
		fail("stale01", base)
		// 남은 행: kim01(t0+4m+15m-1s), lee02(t0+16m), stale01(base)
		n, err = q.DeleteStaleLoginFailures(ctx, base.Add(15*time.Minute))
		execRows(t, "정각 정리(앞 행 2건만)", 2, n, err)
		n, err = q.DeleteStaleLoginFailures(ctx, base.Add(15*time.Minute+sec))
		execRows(t, "직후 정리", 1, n, err)
	})
}

func TestMemberQueries_PasswordRecheckFailures(t *testing.T) {
	_, q := setup(t)
	ctx := context.Background()
	m := createActive(t, q, "recheck1", "recheck1@example.com", t0)

	fail := func(now time.Time) sqlc.PasswordRecheckFailure {
		t.Helper()
		f, err := q.UpsertPasswordRecheckFailure(ctx, sqlc.UpsertPasswordRecheckFailureParams{MemberID: m.ID, Now: now})
		if err != nil {
			t.Fatalf("UpsertPasswordRecheckFailure: %v", err)
		}
		return f
	}

	t.Run("Q-192 재확인 실패 누적과 15분 정각 뒤 1부터", func(t *testing.T) {
		_, err := q.GetPasswordRecheckFailure(ctx, m.ID)
		requireNoRows(t, "기록 없음 = 0회", err)
		var f sqlc.PasswordRecheckFailure
		for i := range 5 {
			f = fail(t0.Add(time.Duration(i) * time.Minute))
		}
		if f.FailureCount != 5 {
			t.Errorf("failure_count = %d", f.FailureCount)
		}
		f = fail(f.LastFailedAt.Add(15 * time.Minute))
		if f.FailureCount != 1 {
			t.Errorf("15분 뒤 failure_count = %d, 기대 1", f.FailureCount)
		}
		got, err := q.GetPasswordRecheckFailure(ctx, m.ID)
		if err != nil || got.FailureCount != 1 {
			t.Errorf("GetPasswordRecheckFailure = %+v, %v", got, err)
		}
	})

	t.Run("Q-192 정리는 last_failed_at < $now - 15분, 맞으면 삭제", func(t *testing.T) {
		got, _ := q.GetPasswordRecheckFailure(ctx, m.ID)
		n, err := q.DeleteStalePasswordRecheckFailures(ctx, got.LastFailedAt.Add(15*time.Minute))
		execRows(t, "정각 정리", 0, n, err)
		n, err = q.DeletePasswordRecheckFailure(ctx, m.ID)
		execRows(t, "DeletePasswordRecheckFailure", 1, n, err)
		fail(t0)
		n, err = q.DeleteStalePasswordRecheckFailures(ctx, t0.Add(15*time.Minute+sec))
		execRows(t, "직후 정리", 1, n, err)
	})
}

// ---------------------------------------------------------------------
// auth_sessions, refresh_tokens(데이터 모델 7.2절, Q-184)
// ---------------------------------------------------------------------

func TestMemberQueries_SessionsAndRefreshTokens(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	m := createActive(t, q, "sess01", "sess01@example.com", t0)

	login := func(t *testing.T, h []byte, now time.Time) (sqlc.AuthSession, sqlc.RefreshToken) {
		t.Helper()
		s, err := q.CreateAuthSession(ctx, sqlc.CreateAuthSessionParams{ID: uuid.NewV7(), MemberID: m.ID, Now: now})
		if err != nil {
			t.Fatalf("CreateAuthSession: %v", err)
		}
		rt, err := q.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{SessionID: s.ID, TokenHash: h, Now: now})
		if err != nil {
			t.Fatalf("CreateRefreshToken: %v", err)
		}
		return s, rt
	}
	rotate := func(id uuid.UUID, now time.Time) (int64, error) {
		return q.RotateRefreshToken(ctx, sqlc.RotateRefreshTokenParams{Now: now, ID: id})
	}

	t.Run("NFR-23 로그인: 세션 1행 + 토큰 1행, 만료 = 발급 + 336시간", func(t *testing.T) {
		s, rt := login(t, hash32(1), t0)
		sameTime(t, "session created_at", s.CreatedAt, t0)
		sameTime(t, "token expires_at", rt.ExpiresAt, t0.Add(h336))
		if rt.RotatedAt.Valid {
			t.Error("새 토큰의 rotated_at이 NULL이 아니다")
		}
		inTx(t, pool, func(tq *sqlc.Queries) {
			row, err := tq.LockRefreshTokenByHashForUpdate(ctx, hash32(1))
			if err != nil || row.ID != rt.ID || row.MemberID != m.ID || row.SessionID != s.ID {
				t.Errorf("LockRefreshTokenByHashForUpdate = %+v, %v", row, err)
			}
			_, err = tq.LockRefreshTokenByHashForUpdate(ctx, hash32(99))
			requireNoRows(t, "알 수 없는 토큰", err)
		})
	})

	t.Run("AC-05 회전: 이전 토큰 rotated_at, 새 토큰 삽입, 회전된 토큰 재회전은 0행", func(t *testing.T) {
		s, old := login(t, hash32(2), t0)
		now := t0.Add(time.Hour)
		n, err := rotate(old.ID, now)
		execRows(t, "회전", 1, n, err)
		nt, err := q.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{SessionID: s.ID, TokenHash: hash32(3), Now: now})
		if err != nil {
			t.Fatalf("새 토큰 삽입: %v", err)
		}
		row, err := q.LockRefreshTokenByHashForUpdate(ctx, hash32(2))
		if err != nil || !row.RotatedAt.Valid {
			t.Fatalf("이전 토큰 = %+v, %v", row, err)
		}
		sameTime(t, "이전 토큰 rotated_at", row.RotatedAt.Time, now)

		n, err = rotate(old.ID, now.Add(time.Minute))
		execRows(t, "Q-78 회전된 토큰 재회전", 0, n, err)

		_, err = q.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{SessionID: s.ID, TokenHash: hash32(4), Now: now})
		requirePgError(t, err, "23505", "uq_refresh_tokens_current")

		n, err = rotate(nt.ID, nt.ExpiresAt)
		execRows(t, "Q-90 만료 정각 회전", 0, n, err)
		n, err = rotate(nt.ID, nt.ExpiresAt.Add(-sec))
		execRows(t, "만료 1초 전 회전", 1, n, err)
	})

	t.Run("Q-78 Q-79 세션 삭제는 그 회원 것만, 토큰은 CASCADE", func(t *testing.T) {
		s, _ := login(t, hash32(5), t0)
		n, err := q.DeleteAuthSession(ctx, sqlc.DeleteAuthSessionParams{ID: s.ID, MemberID: uuid.NewV7()})
		execRows(t, "다른 회원 ID로 삭제", 0, n, err)
		n, err = q.DeleteAuthSession(ctx, sqlc.DeleteAuthSessionParams{ID: s.ID, MemberID: m.ID})
		execRows(t, "세션 삭제", 1, n, err)
		_, err = q.LockRefreshTokenByHashForUpdate(ctx, hash32(5))
		requireNoRows(t, "NFR-25 폐기된 세션의 토큰", err)
	})

	t.Run("Q-79 비밀번호 변경은 다른 세션만, 재설정·탈퇴는 모두 삭제", func(t *testing.T) {
		n, err := q.DeleteAuthSessionsByMember(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		_ = n
		cur, _ := login(t, hash32(6), t0)
		login(t, hash32(7), t0)
		login(t, hash32(8), t0)
		n, err = q.DeleteOtherAuthSessions(ctx, sqlc.DeleteOtherAuthSessionsParams{MemberID: m.ID, CurrentSessionID: cur.ID})
		execRows(t, "다른 세션 삭제", 2, n, err)
		if _, err := q.LockRefreshTokenByHashForUpdate(ctx, hash32(6)); err != nil {
			t.Errorf("현재 세션 토큰이 지워졌다: %v", err)
		}
		n, err = q.DeleteAuthSessionsByMember(ctx, m.ID)
		execRows(t, "모든 세션 삭제", 1, n, err)
		if c := countRows(t, pool, "SELECT count(*) FROM refresh_tokens"); c != 0 {
			t.Errorf("남은 토큰 %d", c)
		}
	})

	t.Run("7.7절 만료 토큰 정리(expires_at < $now) 뒤 토큰 없는 세션 삭제", func(t *testing.T) {
		s1, rt1 := login(t, hash32(10), t0)
		s2, _ := login(t, hash32(11), t0.Add(time.Hour))
		n, err := q.DeleteExpiredRefreshTokens(ctx, rt1.ExpiresAt)
		execRows(t, "정각 정리", 0, n, err)
		n, err = q.DeleteExpiredRefreshTokens(ctx, rt1.ExpiresAt.Add(sec))
		execRows(t, "직후 정리", 1, n, err)
		n, err = q.DeleteAuthSessionsWithoutTokens(ctx)
		execRows(t, "토큰 없는 세션 삭제", 1, n, err)
		if c := countRows(t, pool, "SELECT count(*) FROM auth_sessions WHERE id = $1", s1.ID); c != 0 {
			t.Error("s1이 남았다")
		}
		if c := countRows(t, pool, "SELECT count(*) FROM auth_sessions WHERE id = $1", s2.ID); c != 1 {
			t.Error("s2가 지워졌다")
		}
	})
}

// ---------------------------------------------------------------------
// 회원 정보 갱신과 탈퇴 정리(데이터 모델 6.2절·6.4절·7장, Q-183)
// ---------------------------------------------------------------------

func TestMemberQueries_UpdateMember(t *testing.T) {
	_, q := setup(t)
	ctx := context.Background()
	a := createActive(t, q, "upd01", "upd01@example.com", t0)
	b := createActive(t, q, "upd02", "upd02@example.com", t0)
	p := createPending(t, q, "upd03", "upd03@example.com", t0)
	now := t0.Add(time.Hour)

	t.Run("UC-23 이메일 변경은 ACTIVE만, 활성 중복은 uq_members_active_email_key", func(t *testing.T) {
		n, err := q.UpdateMemberEmail(ctx, sqlc.UpdateMemberEmailParams{Email: "New@Example.com", Now: now, ID: a.ID})
		execRows(t, "변경", 1, n, err)
		got, _ := q.GetMemberByID(ctx, a.ID)
		if got.EmailKey.String != "new@example.com" {
			t.Errorf("email_key = %q", got.EmailKey.String)
		}
		sameTime(t, "updated_at", got.UpdatedAt, now)
		_, err = q.UpdateMemberEmail(ctx, sqlc.UpdateMemberEmailParams{Email: "NEW@example.com", Now: now, ID: b.ID})
		requirePgError(t, err, "23505", "uq_members_active_email_key")
		n, err = q.UpdateMemberEmail(ctx, sqlc.UpdateMemberEmailParams{Email: "x@example.com", Now: now, ID: p.ID})
		execRows(t, "인증 대기 회원", 0, n, err)
	})

	t.Run("BR-03 BR-04 NFR-21 표시 이름·시간대·비밀번호 해시 갱신은 ACTIVE만", func(t *testing.T) {
		n, err := q.UpdateMemberDisplayName(ctx, sqlc.UpdateMemberDisplayNameParams{DisplayName: "새 이름", Now: now, ID: a.ID})
		execRows(t, "표시 이름", 1, n, err)
		n, err = q.UpdateMemberTimeZone(ctx, sqlc.UpdateMemberTimeZoneParams{TimeZone: "America/New_York", Now: now, ID: a.ID})
		execRows(t, "시간대", 1, n, err)
		n, err = q.UpdateMemberPasswordHash(ctx, sqlc.UpdateMemberPasswordHashParams{PasswordHash: testPwdHash + "x", Now: now, ID: a.ID})
		execRows(t, "비밀번호 해시", 1, n, err)
		got, _ := q.GetMemberByID(ctx, a.ID)
		if got.DisplayName.String != "새 이름" || got.TimeZone.String != "America/New_York" || got.PasswordHash.String != testPwdHash+"x" {
			t.Errorf("갱신 결과 = %+v", got)
		}
		_, err = q.UpdateMemberPasswordHash(ctx, sqlc.UpdateMemberPasswordHashParams{PasswordHash: "plain", Now: now, ID: a.ID})
		requirePgError(t, err, "23514", "ck_members_password_hash_format")
		n, err = q.UpdateMemberDisplayName(ctx, sqlc.UpdateMemberDisplayNameParams{DisplayName: "x", Now: now, ID: p.ID})
		execRows(t, "인증 대기 표시 이름", 0, n, err)
	})
}

func TestMemberQueries_WithdrawMember(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()

	m := createActive(t, q, "bye01", "bye@example.com", t0)
	// 탈퇴 전 인증 데이터(6.4절 표): 링크, 발송 기록, 세션·토큰, 로그인 실패, 재확인 실패
	if _, err := q.CreateMemberLink(ctx, sqlc.CreateMemberLinkParams{ID: uuid.NewV7(), MemberID: m.ID, Purpose: "PASSWORD_RESET", Now: t0}); err != nil {
		t.Fatal(err)
	}
	if err := q.CreateMailSendRecord(ctx, sqlc.CreateMailSendRecordParams{MemberID: m.ID, Kind: "PASSWORD_RESET", Now: t0}); err != nil {
		t.Fatal(err)
	}
	s, err := q.CreateAuthSession(ctx, sqlc.CreateAuthSessionParams{ID: uuid.NewV7(), MemberID: m.ID, Now: t0})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{SessionID: s.ID, TokenHash: hash32(1), Now: t0}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.UpsertLoginFailure(ctx, sqlc.UpsertLoginFailureParams{LoginID: "bye01", Now: t0}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.UpsertPasswordRecheckFailure(ctx, sqlc.UpsertPasswordRecheckFailureParams{MemberID: m.ID, Now: t0}); err != nil {
		t.Fatal(err)
	}

	now := t0.Add(48 * time.Hour)
	t.Run("UC-04 9.2절 순서로 인증 데이터 삭제 후 회원 행 정리", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		tq := q.WithTx(tx)
		if _, err := tq.LockMemberForUpdate(ctx, m.ID); err != nil {
			t.Fatal(err)
		}
		n, err := tq.DeleteMemberLinksByMember(ctx, m.ID)
		execRows(t, "링크", 1, n, err)
		n, err = tq.DeleteMailSendRecordsByMember(ctx, m.ID)
		execRows(t, "발송 기록", 1, n, err)
		n, err = tq.DeleteAuthSessionsByMember(ctx, m.ID)
		execRows(t, "세션", 1, n, err)
		n, err = tq.DeleteLoginFailure(ctx, m.LoginID)
		execRows(t, "로그인 실패", 1, n, err)
		n, err = tq.DeletePasswordRecheckFailure(ctx, m.ID)
		execRows(t, "재확인 실패", 1, n, err)
		n, err = tq.WithdrawMember(ctx, sqlc.WithdrawMemberParams{Now: now, ID: m.ID})
		execRows(t, "WithdrawMember", 1, n, err)
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("Commit: %v", err)
		}
	})

	t.Run("Q-183 남는 값은 id·login_id·status·withdrawn_at·updated_at, 개인정보는 NULL", func(t *testing.T) {
		got, err := q.GetMemberByID(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != "WITHDRAWN" || got.LoginID != "bye01" {
			t.Errorf("status/login_id = %s/%s", got.Status, got.LoginID)
		}
		if got.Email.Valid || got.EmailKey.Valid || got.DisplayName.Valid || got.PasswordHash.Valid ||
			got.TimeZone.Valid || got.RegisteredAt.Valid || got.ActivatedAt.Valid {
			t.Errorf("NFR-27 개인정보가 남았다: %+v", got)
		}
		sameTime(t, "withdrawn_at", got.WithdrawnAt.Time, now)
		sameTime(t, "updated_at", got.UpdatedAt, now)
	})

	t.Run("NFR-25 NFR-27 인증 데이터가 남지 않음", func(t *testing.T) {
		for _, c := range []struct{ label, sql string }{
			{"member_links", "SELECT count(*) FROM member_links WHERE member_id = $1"},
			{"mail_send_records", "SELECT count(*) FROM mail_send_records WHERE member_id = $1"},
			{"auth_sessions", "SELECT count(*) FROM auth_sessions WHERE member_id = $1"},
			{"password_recheck_failures", "SELECT count(*) FROM password_recheck_failures WHERE member_id = $1"},
		} {
			if n := countRows(t, pool, c.sql, m.ID); n != 0 {
				t.Errorf("%s %d행 남음", c.label, n)
			}
		}
		if n := countRows(t, pool, "SELECT count(*) FROM refresh_tokens"); n != 0 {
			t.Errorf("refresh_tokens %d행 남음", n)
		}
		if n := countRows(t, pool, "SELECT count(*) FROM login_failures WHERE login_id = 'bye01'"); n != 0 {
			t.Errorf("login_failures %d행 남음", n)
		}
	})

	t.Run("BR-07 탈퇴는 ACTIVE에서만, 두 번째 호출 0행", func(t *testing.T) {
		n, err := q.WithdrawMember(ctx, sqlc.WithdrawMemberParams{Now: now.Add(sec), ID: m.ID})
		execRows(t, "재탈퇴", 0, n, err)
		p := createPending(t, q, "bye02", "bye02@example.com", t0)
		n, err = q.WithdrawMember(ctx, sqlc.WithdrawMemberParams{Now: now, ID: p.ID})
		execRows(t, "인증 대기 탈퇴", 0, n, err)
		_, err = q.FindActiveMemberByEmailKey(ctx, "bye@example.com")
		requireNoRows(t, "탈퇴 회원은 이메일 키 조회 대상 아님", err)
	})

	t.Run("BR-02 탈퇴 회원 식별자는 재사용 불가, 이메일은 재사용 가능(BR-08)", func(t *testing.T) {
		_, err := q.CreateMember(ctx, sqlc.CreateMemberParams{
			ID: uuid.NewV7(), LoginID: "bye01", Email: "x@example.com", DisplayName: "x",
			PasswordHash: testPwdHash, TimeZone: "UTC", Now: now,
		})
		requirePgError(t, err, "23505", "uq_members_login_id")
		n, err := q.DeleteExpiredPendingMemberByLoginID(ctx, sqlc.DeleteExpiredPendingMemberByLoginIDParams{LoginID: "bye01", Now: now.Add(10 * h168)})
		execRows(t, "탈퇴 회원은 미인증 삭제 대상 아님", 0, n, err)
		createActive(t, q, "hello03", "BYE@example.com", now)
	})
}
