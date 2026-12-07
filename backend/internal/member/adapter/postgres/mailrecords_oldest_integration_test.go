//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tcalendar/backend/internal/member/app"
)

// 최근 60분 창 안 가장 오래된 발송 기록(EP-11 Retry-After 계산, Q-110).
func TestMailRecords_Q110_OldestRecentWithinWindow(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "old_user1", "old1@example.com", t0, true)
	o := e.seedMember(t, "old_other", "old2@example.com", t0, true)

	e.must(t, func(ctx context.Context) {
		r := e.repos.MailRecords
		for _, rec := range []struct {
			kind app.MailKind
			at   time.Time
			own  bool
		}{
			{app.MailSignupResend, t0.Add(20 * time.Minute), true},
			{app.MailSignupResend, t0, true},
			{app.MailSignupResend, t0.Add(10 * time.Minute), true},
			{app.MailPasswordReset, t0.Add(-time.Minute), true}, // 다른 종류
			{app.MailSignupResend, t0.Add(-time.Minute), false}, // 다른 회원
		} {
			id := m.ID
			if !rec.own {
				id = o.ID
			}
			if err := r.Record(ctx, id, rec.kind, rec.at); err != nil {
				t.Fatal(err)
			}
		}
		oldest := func(now time.Time) (time.Time, error) {
			return r.OldestRecent(ctx, m.ID, app.MailSignupResend, now)
		}
		if got, err := oldest(t0.Add(30 * time.Minute)); err != nil || !got.Equal(t0) {
			t.Errorf("창 안 가장 오래된 기록 = %v, %v, 기대 %v", got, err, t0)
		}
		// 첫 기록이 정확히 60분 전이면 창 밖이다(CountRecent와 같은 경계).
		if got, err := oldest(t0.Add(time.Hour)); err != nil || !got.Equal(t0.Add(10*time.Minute)) {
			t.Errorf("정각 60분 = %v, %v, 기대 %v", got, err, t0.Add(10*time.Minute))
		}
		if _, err := oldest(t0.Add(time.Hour + 20*time.Minute)); !errors.Is(err, app.ErrNotFound) {
			t.Errorf("기록이 모두 창 밖 = %v, 기대 ErrNotFound", err)
		}
	})
}
