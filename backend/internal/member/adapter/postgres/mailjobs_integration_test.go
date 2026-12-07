//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"testing"
	"uuid"

	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/jobs"
)

// 대기 메일 작업 취소와 링크 레코드 ID 조회(UC-04, Q-79, 데이터 모델 6.4절, ADR-07).
func TestMailJobs_Q79_CancelPendingOnlyTouchesNotYetRunningJobsOfTheGivenRecords(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	ctx := context.Background()
	logger := slog.New(slog.DiscardHandler)
	if err := jobs.MigrateRiver(ctx, e.pool, logger); err != nil {
		t.Fatal(err)
	}
	client, err := jobs.NewClient(e.pool, nil, nil, logger)
	if err != nil {
		t.Fatal(err)
	}

	ids := map[string]uuid.UUID{}
	for _, name := range []string{"available", "scheduled", "retryable", "running", "completed", "other"} {
		ids[name] = uuid.NewV7()
		args := jobs.MailArgs{MailType: "verify_email", RecordID: ids[name], To: "a@example.com"}
		e.must(t, func(ctx context.Context) {
			if err := client.EnqueueTx(ctx, args); err != nil {
				t.Fatal(err)
			}
		})
	}
	set := func(name, sql string) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, `UPDATE river_job SET `+sql+` WHERE args->>'record_id' = $1`, ids[name].String()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	set("scheduled", `state = 'scheduled', scheduled_at = now() + interval '1 hour'`)
	set("retryable", `state = 'retryable', attempt = 1, errors = ARRAY['{}'::jsonb], attempted_at = now(), attempted_by = ARRAY['w']`)
	set("running", `state = 'running', attempt = 1, attempted_at = now(), attempted_by = ARRAY['w']`)
	set("completed", `state = 'completed', attempt = 1, attempted_at = now(), attempted_by = ARRAY['w'], finalized_at = now()`)
	state := func(name string) string {
		t.Helper()
		var s string
		if err := e.pool.QueryRow(ctx, `SELECT state::text FROM river_job WHERE args->>'record_id' = $1`, ids[name].String()).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	var n int64
	e.must(t, func(ctx context.Context) {
		var err error
		n, err = e.repos.MailJobs.CancelPending(ctx, []uuid.UUID{
			ids["available"], ids["scheduled"], ids["retryable"], ids["running"], ids["completed"],
		}, t0)
		if err != nil {
			t.Fatal(err)
		}
	})
	if n != 3 {
		t.Fatalf("취소 건수 = %d, want 3", n)
	}
	for name, want := range map[string]string{
		"available": "cancelled", "scheduled": "cancelled", "retryable": "cancelled",
		"running": "running", "completed": "completed", "other": "available",
	} {
		if got := state(name); got != want {
			t.Errorf("%s 작업 상태 = %s, want %s", name, got, want)
		}
	}
	var finalized, attempted bool
	if err := e.pool.QueryRow(ctx, `SELECT finalized_at = $2, metadata ? 'cancel_attempted_at' FROM river_job WHERE args->>'record_id' = $1`,
		ids["available"].String(), t0).Scan(&finalized, &attempted); err != nil || !finalized || !attempted {
		t.Fatalf("finalized_at=%v cancel_attempted_at=%v err=%v", finalized, attempted, err)
	}

	// 대상이 없으면 DB를 부르지 않고 0이다. 트랜잭션 밖이면 오류다.
	e.must(t, func(ctx context.Context) {
		if got, err := e.repos.MailJobs.CancelPending(ctx, nil, t0); got != 0 || err != nil {
			t.Errorf("빈 대상 = %d, %v", got, err)
		}
	})
	if _, err := e.repos.MailJobs.CancelPending(ctx, []uuid.UUID{ids["other"]}, t0); err == nil {
		t.Error("트랜잭션 밖 취소가 성공했다")
	}
	if got := state("other"); got != "available" {
		t.Errorf("다른 작업 상태 = %s", got)
	}
}

func TestLinks_UC04_IDsByMemberListsOnlyTheMembersLinks(t *testing.T) {
	t.Parallel()
	e := newRepoEnv(t)
	m := e.seedMember(t, "ids_user1", "ids1@example.com", t0, true)
	o := e.seedMember(t, "ids_other", "ids2@example.com", t0, true)
	email, err := domain.NewEmail("new@example.com")
	if err != nil {
		t.Fatal(err)
	}
	want := []uuid.UUID{}
	e.must(t, func(ctx context.Context) {
		for _, c := range []struct {
			owner   uuid.UUID
			purpose domain.LinkPurpose
			target  domain.Email
		}{{m.ID, domain.LinkEmailChange, email}, {m.ID, domain.LinkPasswordReset, domain.Email{}}, {o.ID, domain.LinkEmailChange, email}} {
			owner := c.owner
			link, err := domain.NewLink(c.purpose, c.target, t0)
			if err != nil {
				t.Fatal(err)
			}
			rec, err := e.repos.Links.Create(ctx, app.LinkRecord{ID: uuid.NewV7(), MemberID: owner, Link: link})
			if err != nil {
				t.Fatal(err)
			}
			if owner == m.ID {
				want = append(want, rec.ID)
			}
		}
		got, err := e.repos.Links.IDsByMember(ctx, m.ID)
		slices.SortFunc(want, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("IDsByMember = %v, %v, want %v", got, err, want)
		}
		if none, err := e.repos.Links.IDsByMember(ctx, uuid.NewV7()); err != nil || len(none) != 0 {
			t.Errorf("없는 회원 = %v, %v", none, err)
		}
	})
	if _, err := e.repos.Links.IDsByMember(context.Background(), m.ID); err == nil {
		t.Error("트랜잭션 밖 조회가 성공했다")
	}
}
