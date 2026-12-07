//go:build integration

package postgres_test

// 세션의 현재 Refresh Token 회전 표시(RotateCurrent) 통합 시험(BE-16, Q-79, ADR-10, NFR-23, TEST-03).
// 비밀번호 변경(EP-22)은 쿠키가 닿지 않아 토큰 해시 없이 세션과 회원으로 현재 토큰을 찾는다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/member/adapter/postgres/

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/db"
)

// tokenRows는 세션 토큰 행의 (현재 여부, rotated_at) 목록이다. 현재 토큰은 rotated_at이 NULL이다.
func (e repoEnv) tokenRows(t *testing.T, sessionID uuid.UUID) (current int, rotated []time.Time) {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT rotated_at FROM refresh_tokens WHERE session_id = $1`, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var at *time.Time
		if err := rows.Scan(&at); err != nil {
			t.Fatal(err)
		}
		if at == nil {
			current++
		} else {
			rotated = append(rotated, at.UTC())
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return current, rotated
}

func TestSessionsRotateCurrent_Q79_RotatesTheCurrentTokenOnly(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "rot_user", "rot@example.com", t0, true)
	other := e.seedMember(t, "rot_other", "rotother@example.com", t0, true)

	var mine, mine2, theirs app.Session
	e.must(t, func(ctx context.Context) {
		mine = e.newSession(t, ctx, m.ID, t0)
		mine2 = e.newSession(t, ctx, m.ID, t0)
		theirs = e.newSession(t, ctx, other.ID, t0)
		for i, s := range []app.Session{mine, mine2, theirs} {
			if _, err := e.repos.Sessions.IssueToken(ctx, s.ID, hash32(byte(i+1)), t0); err != nil {
				t.Fatalf("IssueToken: %v", err)
			}
		}
	})

	rotateAt := t0.Add(5 * time.Minute)
	var got bool
	e.must(t, func(ctx context.Context) {
		var err error
		if got, err = e.repos.Sessions.RotateCurrent(ctx, mine.ID, m.ID, rotateAt); err != nil {
			t.Fatalf("RotateCurrent: %v", err)
		}
	})
	if !got {
		t.Fatal("현재 토큰이 있는데 false")
	}
	if cur, rot := e.tokenRows(t, mine.ID); cur != 0 || len(rot) != 1 || !rot[0].Equal(rotateAt) {
		t.Fatalf("회전 뒤 현재 %d, 회전됨 %v, want 0과 [%v]", cur, rot, rotateAt)
	}
	// 같은 회원의 다른 세션과 다른 회원의 세션은 그대로다.
	for name, s := range map[string]app.Session{"같은 회원의 다른 세션": mine2, "다른 회원": theirs} {
		if cur, rot := e.tokenRows(t, s.ID); cur != 1 || len(rot) != 0 {
			t.Errorf("%s: 현재 %d, 회전됨 %v, 건드리면 안 된다", name, cur, rot)
		}
	}

	// 회전 뒤에는 새 현재 토큰을 발급할 수 있고(uq_refresh_tokens_current), 다시 부르면 그 새 토큰이 회전된다.
	e.must(t, func(ctx context.Context) {
		if _, err := e.repos.Sessions.IssueToken(ctx, mine.ID, hash32(9), rotateAt); err != nil {
			t.Fatalf("회전 뒤 IssueToken: %v", err)
		}
	})
	if cur, rot := e.tokenRows(t, mine.ID); cur != 1 || len(rot) != 1 {
		t.Fatalf("새 발급 뒤 현재 %d, 회전됨 %d, want 1과 1", cur, len(rot))
	}
}

func TestSessionsRotateCurrent_Q79_ReturnsFalseWithoutACurrentTokenOrOwner(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "rot_user", "rot@example.com", t0, true)
	other := e.seedMember(t, "rot_other", "rotother@example.com", t0, true)

	var sess, empty app.Session
	e.must(t, func(ctx context.Context) {
		sess = e.newSession(t, ctx, m.ID, t0)
		empty = e.newSession(t, ctx, m.ID, t0) // 토큰이 없는 세션
		if _, err := e.repos.Sessions.IssueToken(ctx, sess.ID, hash32(1), t0); err != nil {
			t.Fatal(err)
		}
	})

	tests := []struct {
		name              string
		sessionID, member uuid.UUID
	}{
		{"다른 회원의 세션 ID", sess.ID, other.ID},
		{"없는 세션", uuid.NewV7(), m.ID},
		{"Nil 세션", uuid.Nil(), m.ID},
		{"토큰이 없는 세션", empty.ID, m.ID},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got bool
			e.must(t, func(ctx context.Context) {
				var err error
				if got, err = e.repos.Sessions.RotateCurrent(ctx, tc.sessionID, tc.member, t0.Add(time.Minute)); err != nil {
					t.Fatalf("RotateCurrent: %v", err)
				}
			})
			if got {
				t.Fatal("true를 돌려줬다")
			}
		})
	}
	if cur, rot := e.tokenRows(t, sess.ID); cur != 1 || len(rot) != 0 {
		t.Fatalf("거부된 호출이 토큰을 바꿨다: 현재 %d, 회전됨 %v", cur, rot)
	}

	t.Run("이미 회전된 토큰만 있으면 false", func(t *testing.T) {
		e.must(t, func(ctx context.Context) {
			if ok, err := e.repos.Sessions.RotateCurrent(ctx, sess.ID, m.ID, t0.Add(time.Minute)); err != nil || !ok {
				t.Fatalf("첫 회전 = (%v, %v)", ok, err)
			}
			if ok, err := e.repos.Sessions.RotateCurrent(ctx, sess.ID, m.ID, t0.Add(2*time.Minute)); err != nil || ok {
				t.Fatalf("두 번째 회전 = (%v, %v), want (false, nil)", ok, err)
			}
		})
		if _, rot := e.tokenRows(t, sess.ID); len(rot) != 1 || !rot[0].Equal(t0.Add(time.Minute)) {
			t.Fatalf("회전 시각이 덮어써졌다: %v", rot)
		}
	})
}

func TestSessionsRotateCurrent_DEP05_NeedsATransaction(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	ok, err := e.repos.Sessions.RotateCurrent(context.Background(), uuid.NewV7(), uuid.NewV7(), t0)
	if ok || !errors.Is(err, db.ErrNoTransaction) {
		t.Fatalf("트랜잭션 밖 = (%v, %v), want (false, ErrNoTransaction)", ok, err)
	}
}

func TestSessionsRotateCurrent_NFR21_DatabaseErrorsAreWrapped(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	// 회전 시각이 발급 시각보다 앞서면 ck_refresh_tokens_rotated_order 위반이다. 오류는 감싸서 올라가고 되돌려진다.
	m := e.seedMember(t, "rot_user", "rot@example.com", t0, true)
	var sess app.Session
	e.must(t, func(ctx context.Context) {
		sess = e.newSession(t, ctx, m.ID, t0)
		if _, err := e.repos.Sessions.IssueToken(ctx, sess.ID, hash32(1), t0); err != nil {
			t.Fatal(err)
		}
	})
	err := e.run(func(ctx context.Context) error {
		_, err := e.repos.Sessions.RotateCurrent(ctx, sess.ID, m.ID, t0.Add(-time.Hour))
		return err
	})
	if err == nil {
		t.Fatalf("err = %v, want a wrapped constraint error", err)
	}
	if cur, rot := e.tokenRows(t, sess.ID); cur != 1 || len(rot) != 0 {
		t.Fatalf("실패했는데 토큰이 바뀌었다: %d %v", cur, rot)
	}
}
