//go:build integration

// 공유받은 일정 조회 연결 통합 시험(BE-39). 실제 PostgreSQL, 공유 저장소(sharing), 일정 저장소·유스케이스(schedule),
// 회원 파사드를 조립하고 공유 관계는 sharing 저장소로 실제로 만든다. 완료 조건을 증명한다: AC-35·BR-05 뉴욕 회원이 서울 일정을
// 환산해 받음, AC-27·AC-37·BR-40 공유받은 일정의 수정·삭제·이동·완료는 404, AC-26·AC-38·BR-41·Q-90 범위 변경과 철회가 다음
// 조회에 반영, AC-40·AC-41·BR-18·BR-49 필터 선택지. 시각은 UTC 순간이고 시간대는 이름으로 명시한다.
package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"uuid"

	memberpg "tcalendar/backend/internal/member/adapter/postgres"
	memberapi "tcalendar/backend/internal/member/api"
	schedulemember "tcalendar/backend/internal/schedule/adapter/member"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	scheduleapp "tcalendar/backend/internal/schedule/app"
	scheduledomain "tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
	sharingmember "tcalendar/backend/internal/sharing/adapter/member"
	sharingschedule "tcalendar/backend/internal/sharing/adapter/schedule"
)

const (
	ssNY    = "America/New_York"
	ssSeoul = "Asia/Seoul"
)

// ssEnv는 뉴욕 회원 A, 서울 공유자 B, 서울 회원 C와 B의 카테고리 운동(공유)·업무(비공유)를 가진 환경이다.
type ssEnv struct {
	*shIntEnv
	sched          *scheduleapp.ScheduleService
	a, b, c        uuid.UUID
	gym, work, cat uuid.UUID
	shareID        uuid.UUID
}

func newSsEnv(t *testing.T) *ssEnv {
	t.Helper()
	base := newShIntEnv(t)
	facade := memberapi.NewFacade(memberpg.NewMemberRepository(base.tx))
	e := &ssEnv{shIntEnv: base}
	e.a = e.member(t, "jisu_lee", "지수", ssNY)
	e.b = e.member(t, "minho_kim", "김민호", ssSeoul)
	e.c = e.member(t, "sujin_park", "박수진", ssSeoul)
	e.gym = e.category(t, e.b, "운동", false)
	e.work = e.category(t, e.b, "업무", false)
	e.cat = e.category(t, e.c, "개인", false)
	e.category(t, e.a, "기본", true)
	e.shareID = e.share(t, e.a, e.b, shT0, e.gym).ID

	provider := sharingschedule.NewShareScopes(base.shares, sharingmember.NewMembers(facade, facade))
	e.sched = scheduleapp.NewSchedules(scheduleapp.SchedulesDeps{
		Tx: base.tx, Schedules: schedulepg.NewScheduleRepository(base.tx), Completions: schedulepg.NewCompletionRepository(base.tx),
		Categories: schedulepg.NewCategoryRepository(base.tx), Owners: schedulemember.NewOwnerProfiles(facade),
		Clock: base.clk, ShareScopes: provider, CursorKey: scheduleapp.DeriveCursorKey("shared-test-secret"),
	})
	return e
}

func ssPeriod(sd, st, ed, et string) scheduleapp.ScheduleInput {
	return scheduleapp.ScheduleInput{Title: "", Period: scheduledomain.PeriodInput{StartDate: sd, StartTime: st, EndDate: ed, EndTime: et}}
}

func (e *ssEnv) register(t *testing.T, owner, cat uuid.UUID, title string, in scheduleapp.ScheduleInput) scheduleapp.ScheduleView {
	t.Helper()
	in.Title, in.CategoryID = title, &cat
	v, err := e.sched.RegisterSchedule(context.Background(), owner, in)
	if err != nil {
		t.Fatalf("등록 실패 %q: %v", title, err)
	}
	return v
}

func (e *ssEnv) listTitles(t *testing.T, viewer uuid.UUID, req scheduleapp.ScheduleListRequest) []string {
	t.Helper()
	page, err := e.sched.ListSchedules(context.Background(), viewer, req)
	if err != nil {
		t.Fatalf("목록 실패: %v", err)
	}
	out := make([]string, len(page.Items))
	for i, it := range page.Items {
		out[i] = it.Title
	}
	slices.Sort(out)
	return out
}

func ssMarch() scheduleapp.ScheduleListRequest {
	from, to := "2027-03-01", "2027-03-31"
	return scheduleapp.ScheduleListRequest{From: &from, To: &to}
}

func TestSharedSchedulesIntegration_AC35_BR05_SeoulScheduleSeenFromNewYork(t *testing.T) {
	e := newSsEnv(t)
	timed := e.register(t, e.b, e.gym, "운동 모임", ssPeriod("2027-03-02", "15:00", "2027-03-02", "16:00"))
	allDay := e.register(t, e.b, e.gym, "운동 캠프", ssPeriod("2027-03-05", "", "2027-03-06", ""))
	e.register(t, e.b, e.work, "비공유 업무", ssPeriod("2027-03-02", "09:00", "2027-03-02", "10:00"))
	e.register(t, e.c, e.cat, "남의 일정", ssPeriod("2027-03-02", "09:00", "2027-03-02", "10:00"))

	page, err := e.sched.ListSchedules(context.Background(), e.a, ssMarch())
	if err != nil {
		t.Fatal(err)
	}
	if page.TimeZone != ssNY || len(page.Items) != 2 {
		t.Fatalf("목록 = %d건 tz %s, want 범위 일정 2건", len(page.Items), page.TimeZone)
	}
	byID := map[uuid.UUID]scheduleapp.ScheduleView{}
	for _, it := range page.Items {
		byID[it.ID] = it
	}
	tv, av := byID[timed.ID], byID[allDay.ID]
	if *tv.Period.Start != "2027-03-02T01:00:00-05:00" || *tv.Period.End != "2027-03-02T02:00:00-05:00" {
		t.Errorf("목록 시각 = %s ~ %s, want 01:00 ~ 02:00(뉴욕)", *tv.Period.Start, *tv.Period.End)
	}
	if !av.Period.AllDay || *av.Period.StartDate != "2027-03-05" || *av.Period.EndDate != "2027-03-06" {
		t.Errorf("종일 = %+v, want 같은 날짜", av.Period)
	}
	for _, v := range []scheduleapp.ScheduleView{tv, av} {
		if v.Access != scheduleapp.ScheduleAccessSharedReadOnly || v.Owner == nil || v.Owner.DisplayName != "김민호" ||
			v.Category.Name != "운동" || v.Category.Initial != "" {
			t.Errorf("공유받은 표현 = %+v owner %+v", v, v.Owner)
		}
	}

	// EP-43 상세: 같은 환산과 읽기 전용 표현.
	d, err := e.sched.GetSchedule(context.Background(), e.a, timed.ID, nil)
	if err != nil || d.Access != scheduleapp.ScheduleAccessSharedReadOnly || *d.Period.Start != "2027-03-02T01:00:00-05:00" ||
		d.Owner == nil || d.Owner.DisplayName != "김민호" || d.Category.Initial != "" {
		t.Fatalf("상세 = %+v, %v", d, err)
	}

	// EP-50 캘린더: 03-02 하루에 01:00 일정 1건.
	day := "2027-03-02"
	cal, err := e.sched.ListCalendarOccurrences(context.Background(), e.a, scheduleapp.CalendarRequest{From: &day, To: &day})
	if err != nil || len(cal.Items) != 1 || cal.Items[0].ScheduleID != timed.ID || *cal.Items[0].Period.Start != "2027-03-02T01:00:00-05:00" ||
		cal.Items[0].Access != scheduleapp.ScheduleAccessSharedReadOnly || cal.Items[0].Owner == nil {
		t.Fatalf("캘린더 = %+v, %v", cal.Items, err)
	}
	// 서울 소유자 본인의 같은 일정은 15:00이다(소유자 시간대는 그대로).
	own, err := e.sched.GetSchedule(context.Background(), e.b, timed.ID, nil)
	if err != nil || *own.Period.Start != "2027-03-02T15:00:00+09:00" || own.Access != scheduleapp.ScheduleAccessOwner {
		t.Fatalf("소유자 상세 = %+v, %v", own.Period, err)
	}
}

func TestSharedSchedulesIntegration_AC27_AC37_BR40_MutationsOfSharedScheduleAre404(t *testing.T) {
	e := newSsEnv(t)
	ctx := context.Background()
	single := e.register(t, e.b, e.gym, "단일", ssPeriod("2027-03-02", "15:00", "2027-03-02", "16:00"))
	rec := e.register(t, e.b, e.gym, "반복", func() scheduleapp.ScheduleInput {
		in := ssPeriod("2027-03-03", "15:00", "2027-03-03", "16:00")
		in.Recurrence = &scheduleddomainRecurrence
		return in
	}())

	upd := ssPeriod("2027-03-09", "10:00", "2027-03-09", "11:00")
	upd.Title, upd.CategoryID = "탈취", &e.gym
	_, errUpdate := e.sched.UpdateSchedule(ctx, e.a, single.ID, upd, nil)
	_, errMove := e.sched.MoveSchedule(ctx, e.a, single.ID, scheduledomain.MoveInput{StartDate: "2027-03-09", StartTime: "10:00"})
	_, errComplete := e.sched.SetScheduleCompletion(ctx, e.a, single.ID, true)
	_, errOcc := e.sched.SetOccurrenceCompletion(ctx, e.a, rec.ID, localtime.Date{Year: 2027, Month: 3, Day: 3}, true)
	errDelete := e.sched.DeleteSchedule(ctx, e.a, single.ID)
	errDeleteRec := e.sched.DeleteSchedule(ctx, e.a, rec.ID)
	for name, err := range map[string]error{
		"수정": errUpdate, "이동": errMove, "완료": errComplete, "회차 완료": errOcc, "삭제": errDelete, "반복 삭제": errDeleteRec,
	} {
		if !errors.Is(err, scheduledomain.ErrScheduleNotFound) {
			t.Errorf("%s: err = %v, want SCHEDULE_NOT_FOUND", name, err)
		}
	}

	// 아무것도 바뀌지 않았다: 소유자가 보는 일정은 그대로이고 완료 기록도 없다.
	got, err := e.sched.GetSchedule(ctx, e.b, single.ID, nil)
	if err != nil || got.Title != "단일" || *got.Period.Start != "2027-03-02T15:00:00+09:00" || got.Completed {
		t.Fatalf("소유자 일정 = %+v, %v", got, err)
	}
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM schedules`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("일정 행 = %d, %v, want 2", n, err)
	}
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM schedule_completions`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("완료 기록 = %d, %v, want 0", n, err)
	}
}

var scheduleddomainRecurrence = scheduledomain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: "2027-03-10"}

func TestSharedSchedulesIntegration_AC26_AC38_BR41_Q90_ScopeChangesShowOnNextRead(t *testing.T) {
	e := newSsEnv(t)
	ctx := context.Background()
	moving := e.register(t, e.b, e.gym, "옮길 일정", ssPeriod("2027-03-02", "15:00", "2027-03-02", "16:00"))
	e.register(t, e.b, e.gym, "그대로", ssPeriod("2027-03-03", "15:00", "2027-03-03", "16:00"))
	if got := e.listTitles(t, e.a, ssMarch()); !slices.Equal(got, []string{"그대로", "옮길 일정"}) {
		t.Fatalf("처음 = %v", got)
	}

	// B가 일정을 범위 밖 카테고리로 옮기면 A의 다음 조회에서 빠진다(목록·상세·캘린더).
	in := ssPeriod("2027-03-02", "15:00", "2027-03-02", "16:00")
	in.Title, in.CategoryID = "옮길 일정", &e.work
	if _, err := e.sched.UpdateSchedule(ctx, e.b, moving.ID, in, nil); err != nil {
		t.Fatal(err)
	}
	if got := e.listTitles(t, e.a, ssMarch()); !slices.Equal(got, []string{"그대로"}) {
		t.Errorf("옮긴 뒤 = %v, want [그대로]", got)
	}
	if _, err := e.sched.GetSchedule(ctx, e.a, moving.ID, nil); !errors.Is(err, scheduledomain.ErrScheduleNotFound) {
		t.Errorf("옮긴 일정 상세 err = %v, want SCHEDULE_NOT_FOUND", err)
	}
	day := "2027-03-02"
	if cal, err := e.sched.ListCalendarOccurrences(ctx, e.a, scheduleapp.CalendarRequest{From: &day, To: &day}); err != nil || len(cal.Items) != 0 {
		t.Errorf("캘린더 = %+v, %v, want 비어 있음", cal.Items, err)
	}

	// 범위 카테고리에 새 일정을 넣으면 A의 다음 조회에 나타난다.
	fresh := e.register(t, e.b, e.gym, "새 일정", ssPeriod("2027-03-04", "15:00", "2027-03-04", "16:00"))
	if got := e.listTitles(t, e.a, ssMarch()); !slices.Equal(got, []string{"그대로", "새 일정"}) {
		t.Errorf("새 일정 뒤 = %v", got)
	}
	if v, err := e.sched.GetSchedule(ctx, e.a, fresh.ID, nil); err != nil || v.Access != scheduleapp.ScheduleAccessSharedReadOnly {
		t.Errorf("새 일정 상세 = %+v, %v", v, err)
	}

	// 철회 직후 조회에서 사라진다(Q-90: 캐시 없음).
	if err := e.cancelByB(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.listTitles(t, e.a, ssMarch()); len(got) != 0 {
		t.Errorf("철회 뒤 = %v, want 없음", got)
	}
	if _, err := e.sched.GetSchedule(ctx, e.a, fresh.ID, nil); !errors.Is(err, scheduledomain.ErrScheduleNotFound) {
		t.Errorf("철회 뒤 상세 err = %v, want SCHEDULE_NOT_FOUND", err)
	}
}

// cancelByB은 공유자 B가 공유를 취소한다(SHARER_CANCELED).
func (e *ssEnv) cancelByB(ctx context.Context) error {
	return e.svc.Cancel(ctx, e.b, e.shareID)
}

func TestSharedSchedulesIntegration_AC40_AC41_BR18_BR49_FilterOptionsAndSharerFilter(t *testing.T) {
	e := newSsEnv(t)
	ctx := context.Background()
	// 두 번째 공유자 C와 다른 관계(철회됨): 선택지에 없어야 한다.
	e.share(t, e.a, e.c, shT0, e.cat)
	mine := e.category(t, e.a, "내 운동", false)
	_ = e.register(t, e.a, mine, "내 일정", ssPeriod("2027-03-02", "09:00", "2027-03-02", "10:00"))
	_ = e.register(t, e.b, e.gym, "공유받는 일정", ssPeriod("2027-03-02", "15:00", "2027-03-02", "16:00"))
	e.register(t, e.c, e.cat, "C 일정", ssPeriod("2027-03-02", "15:00", "2027-03-02", "16:00"))

	opts, err := e.sched.GetScheduleFilters(ctx, e.a)
	if err != nil {
		t.Fatal(err)
	}
	if len(opts.Sharers) != 3 || opts.Sharers[0].Value != "me" || opts.Sharers[0].DisplayName != nil ||
		opts.Sharers[1].Value != e.b.String() || *opts.Sharers[1].DisplayName != "김민호" ||
		opts.Sharers[2].Value != e.c.String() || *opts.Sharers[2].DisplayName != "박수진" {
		t.Fatalf("공유자 선택지 = %+v", opts.Sharers)
	}
	var labels []string
	for _, c := range opts.Categories {
		if c.OwnerDisplayName != nil {
			labels = append(labels, *c.OwnerDisplayName+" / "+c.Name)
		} else {
			labels = append(labels, c.Name)
		}
	}
	if !slices.Contains(labels, "김민호 / 운동") || !slices.Contains(labels, "박수진 / 개인") || !slices.Contains(labels, "내 운동") || !slices.Contains(labels, "기본") {
		t.Fatalf("카테고리 선택지 = %v", labels)
	}
	if slices.Contains(labels, "김민호 / 업무") {
		t.Errorf("범위 밖 카테고리가 선택지에 있다: %v", labels)
	}

	// 공유자 필터: B만, me만, 여러 값은 OR.
	if got := e.listTitles(t, e.a, withSharers(ssMarch(), e.b.String())); !slices.Equal(got, []string{"공유받는 일정"}) {
		t.Errorf("B 필터 = %v", got)
	}
	if got := e.listTitles(t, e.a, withSharers(ssMarch(), "me")); !slices.Equal(got, []string{"내 일정"}) {
		t.Errorf("me 필터 = %v", got)
	}
	if got := e.listTitles(t, e.a, withSharers(ssMarch(), "me", e.b.String())); !slices.Equal(got, []string{"공유받는 일정", "내 일정"}) {
		t.Errorf("me+B 필터 = %v", got)
	}

	// C가 공유를 취소(철회)하면 다음 선택지에서 빠지고, 철회된 공유자 필터는 무시 목록에 담긴다(Q-216).
	var cShare uuid.UUID
	if err := e.pool.QueryRow(ctx, `SELECT id FROM shares WHERE requester_id=$1 AND sharer_id=$2`, e.a, e.c).Scan(&cShare); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Cancel(ctx, e.c, cShare); err != nil {
		t.Fatal(err)
	}
	opts, err = e.sched.GetScheduleFilters(ctx, e.a)
	if err != nil || len(opts.Sharers) != 2 {
		t.Fatalf("철회 뒤 공유자 선택지 = %+v, %v", opts.Sharers, err)
	}
	for _, c := range opts.Categories {
		if c.OwnerDisplayName != nil && *c.OwnerDisplayName == "박수진" {
			t.Errorf("철회된 공유자의 카테고리가 남았다: %+v", c)
		}
	}
	page, err := e.sched.ListSchedules(ctx, e.a, withSharers(ssMarch(), e.c.String()))
	if err != nil || !slices.Equal(page.IgnoredSharers, []string{e.c.String()}) {
		t.Fatalf("무시된 공유자 = %v, %v", page.IgnoredSharers, err)
	}
}

func withSharers(r scheduleapp.ScheduleListRequest, sharers ...string) scheduleapp.ScheduleListRequest {
	r.Sharers = sharers
	return r
}

func TestSharedSchedulesIntegration_FR22_RecurringSharedDetailByOccurrence(t *testing.T) {
	e := newSsEnv(t)
	ctx := context.Background()
	in := ssPeriod("2027-03-02", "15:00", "2027-03-02", "16:00")
	in.Recurrence = &scheduledomain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: "2027-03-05"}
	rec := e.register(t, e.b, e.gym, "스탠드업", in)
	// 소유자 B가 03-03 회차를 완료한다. 공유받은 상세에는 완료로 보인다.
	if _, err := e.sched.SetOccurrenceCompletion(ctx, e.b, rec.ID, localtime.Date{Year: 2027, Month: 3, Day: 3}, true); err != nil {
		t.Fatal(err)
	}

	d := localtime.Date{Year: 2027, Month: 3, Day: 3}
	v, err := e.sched.GetSchedule(ctx, e.a, rec.ID, &d)
	if err != nil {
		t.Fatal(err)
	}
	o := v.Occurrence
	if o == nil || o.OccurrenceStartDate != "2027-03-03" || *o.Period.Start != "2027-03-03T01:00:00-05:00" ||
		*o.PreviousOccurrenceStartDate != "2027-03-02" || *o.NextOccurrenceStartDate != "2027-03-04" ||
		!v.Completed || v.ProgressStatus != "COMPLETED" || v.Access != scheduleapp.ScheduleAccessSharedReadOnly {
		t.Fatalf("회차 상세 = %+v occ %+v", v, o)
	}
	other := localtime.Date{Year: 2027, Month: 3, Day: 20}
	if _, err := e.sched.GetSchedule(ctx, e.a, rec.ID, &other); err == nil || errors.Is(err, scheduledomain.ErrScheduleNotFound) {
		t.Errorf("회차가 아닌 날짜 err = %v, want NOT_AN_OCCURRENCE 필드 오류", err)
	}
	// 캘린더에서 03-03 회차의 완료 표시도 소유자의 기록을 따른다.
	day := "2027-03-03"
	cal, err := e.sched.ListCalendarOccurrences(ctx, e.a, scheduleapp.CalendarRequest{From: &day, To: &day})
	if err != nil || len(cal.Items) != 1 || !cal.Items[0].Completed || *cal.Items[0].OccurrenceStartDate != "2027-03-03" {
		t.Fatalf("캘린더 = %+v, %v", cal.Items, err)
	}
}
