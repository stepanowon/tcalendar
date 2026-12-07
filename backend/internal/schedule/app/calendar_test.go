// 캘린더 회차 조회와 필터 선택지(EP-50, EP-51, BE-31) 단위 시험. 가짜 포트로 회차 펼침, 회차별 진행 상태, 상태 필터, 기간 검증,
// 공유 범위 해석을 본다. 기대 동작은 UC-13, FR-27, FR-31, FR-32, FR-35, FR-40~FR-43, BR-17, BR-18, BR-24, BR-25, BR-27, BR-29,
// BR-48, BR-49, Q-71, Q-216, Q-220, API 설계 EP-50, EP-51, PRD AC-40, AC-41, AC-45~AC-49, AC-81에서 옮겼다.
// 시간대는 time.Local이 아니라 이름(America/New_York, Asia/Seoul)으로 읽는다.
package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/api"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// calRepo는 캘린더가 쓰는 저장소 메서드를 더한 가짜다.
type calRepo struct {
	lsRepo
	cands     []domain.Schedule
	candErr   error
	candCalls []app.CalendarQuery
}

func (r *calRepo) CalendarCandidates(_ context.Context, q app.CalendarQuery) ([]domain.Schedule, error) {
	r.candCalls = append(r.candCalls, q)
	return r.cands, r.candErr
}

// calComps는 완료 기록 포트의 가짜다. ListForCalendar만 구현한다.
type calComps struct {
	app.Completions
	rows  []app.Completion
	err   error
	calls []app.CalendarCompletionQuery
}

func (c *calComps) ListForCalendar(_ context.Context, q app.CalendarCompletionQuery) ([]app.Completion, error) {
	c.calls = append(c.calls, q)
	return c.rows, c.err
}

type calEnv struct {
	*lsEnv
	cal   *calRepo
	comps *calComps
}

func newCalEnv(t *testing.T, zone string) *calEnv {
	t.Helper()
	e := newLsEnv(t, zone, regNow)
	ce := &calEnv{lsEnv: e, cal: &calRepo{lsRepo: *e.repo}, comps: &calComps{}}
	ce.build(lsScopes{scopes: []api.SharedScope{
		{SharerID: e.b, SharerName: "김민호", CategoryIDs: []uuid.UUID{e.bWork}},
		{SharerID: e.c, SharerName: "이수진", CategoryIDs: []uuid.UUID{e.cWrk}},
	}})
	return ce
}

func (e *calEnv) build(scopes app.ShareScopeProvider) {
	e.svc = app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: e.cal, Completions: e.comps, Owners: e.owners, Clock: e.clock,
		ShareScopes: scopes, CursorKey: app.DeriveCursorKey(lsSecret),
	})
}

// calSchedule은 zone 회원이 등록한 일정이다(저장소가 후보로 돌려준다).
func calSchedule(t *testing.T, owner, cat uuid.UUID, title, zone string, in domain.PeriodInput, rec *domain.RecurrenceInput) domain.Schedule {
	t.Helper()
	loc := lsLoc(t, zone)
	v, err := domain.ValidateScheduleInput(domain.ScheduleInput{Title: title, CategoryID: cat, Period: in, Recurrence: rec}, loc, domain.ValidateOptions{})
	if err != nil {
		t.Fatalf("일정 검증 실패: %v", err)
	}
	s := domain.NewSchedule(uuid.NewV7(), owner, v, regNow)
	s.Derived = domain.ComputeDerived(s.Period, s.Recurrence, loc, nil)
	return s
}

func calPeriod(from, to string) app.CalendarRequest {
	return app.CalendarRequest{From: lsStr(from), To: lsStr(to)}
}

func (e *calEnv) calendar(t *testing.T, req app.CalendarRequest) app.CalendarPage {
	t.Helper()
	page, err := e.svc.ListCalendarOccurrences(context.Background(), e.me, req)
	if err != nil {
		t.Fatalf("캘린더 조회 실패 %+v: %v", req, err)
	}
	return page
}

// calKeys는 항목을 "회차 시작 일자 상태"로 줄인 것이다(단일 일정은 일자가 -).
func calKeys(p app.CalendarPage) []string {
	out := make([]string, len(p.Items))
	for i, it := range p.Items {
		d := "-"
		if it.OccurrenceStartDate != nil {
			d = *it.OccurrenceStartDate
		}
		out[i] = d + " " + it.ProgressStatus
	}
	return out
}

func TestListCalendarOccurrences_Q220_PeriodIsRequiredAndAtMost42Days(t *testing.T) {
	cases := []struct {
		name string
		req  app.CalendarRequest
		want map[string][]string
	}{
		{"둘 다 없음", app.CalendarRequest{}, map[string][]string{"from": {"REQUIRED"}, "to": {"REQUIRED"}}},
		{"from 없음", app.CalendarRequest{To: lsStr("2027-03-07")}, map[string][]string{"from": {"REQUIRED"}}},
		{"to 없음", app.CalendarRequest{From: lsStr("2027-03-07")}, map[string][]string{"to": {"REQUIRED"}}},
		{"형식 오류", calPeriod("2027-02-30", "x"), map[string][]string{"from": {"FORMAT_INVALID"}, "to": {"FORMAT_INVALID"}}},
		{"from > to", calPeriod("2027-03-08", "2027-03-07"), map[string][]string{"to": {"QUERY_PERIOD_INVALID"}}},
		{"43일", calPeriod("2027-02-28", "2027-04-11"), map[string][]string{"to": {"QUERY_PERIOD_TOO_LONG"}}},
		{"값 형식과 기간 오류를 함께", app.CalendarRequest{Statuses: []string{"DONE"}, Sharers: []string{"x"}, Categories: []string{"y"}, From: lsStr("2027-02-28"), To: lsStr("2027-04-11")},
			map[string][]string{"status": {"FORMAT_INVALID"}, "sharer": {"FORMAT_INVALID"}, "category": {"FORMAT_INVALID"}, "to": {"QUERY_PERIOD_TOO_LONG"}}},
		{"값 형식 오류와 기간 없음", app.CalendarRequest{Statuses: []string{"DONE"}}, map[string][]string{"status": {"FORMAT_INVALID"}, "from": {"REQUIRED"}, "to": {"REQUIRED"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newCalEnv(t, zoneSeoul)
			_, err := e.svc.ListCalendarOccurrences(context.Background(), e.me, c.req)
			got := regFieldCodes(t, err)
			if len(got) != len(c.want) {
				t.Fatalf("오류 = %v, want %v", got, c.want)
			}
			for field, codes := range c.want {
				if !slices.Equal(got[field], codes) {
					t.Errorf("%s = %v, want %v", field, got[field], codes)
				}
			}
			if e.tx.n != 0 || len(e.cal.candCalls) != 0 {
				t.Errorf("검증 실패가 트랜잭션(%d) 또는 저장소(%d)를 불렀다", e.tx.n, len(e.cal.candCalls))
			}
		})
	}

	t.Run("42일은 통과한다(월뷰 6주 격자)", func(t *testing.T) {
		e := newCalEnv(t, zoneSeoul)
		page := e.calendar(t, calPeriod("2026-12-27", "2027-02-06"))
		if page.From != "2026-12-27" || page.To != "2027-02-06" {
			t.Errorf("기간 = %s ~ %s", page.From, page.To)
		}
	})
	t.Run("하루 기간도 통과한다", func(t *testing.T) {
		e := newCalEnv(t, zoneSeoul)
		e.calendar(t, calPeriod("2027-03-01", "2027-03-01"))
	})
}

func TestListCalendarOccurrences_AC47_BR25_BR27_EveryWednesdayWithPerOccurrenceStatus(t *testing.T) {
	e := newCalEnv(t, zoneSeoul)
	// 현재 2027-03-17 10:30 서울. 03-03 완료, 03-10 지났음, 03-17 진행 중, 03-24·03-31 시작 전.
	e.clock.t = utc(2027, 3, 17, 1, 30)
	weekly := calSchedule(t, e.me, e.work, "주간 회의", zoneSeoul, lsTimed("2027-03-03", "10:00", "2027-03-03", "11:00"),
		&domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"WED"}, EndType: "NONE"})
	e.cal.cands = []domain.Schedule{weekly}
	d := calDate(2027, 3, 3)
	e.comps.rows = []app.Completion{{ScheduleID: weekly.ID, OccurrenceDate: d, CompletedAt: utc(2027, 3, 3, 2, 0)}}

	page := e.calendar(t, calPeriod("2027-03-01", "2027-03-31"))
	want := []string{"2027-03-03 COMPLETED", "2027-03-10 OVERDUE", "2027-03-17 IN_PROGRESS", "2027-03-24 NOT_STARTED", "2027-03-31 NOT_STARTED"}
	if got := calKeys(page); !slices.Equal(got, want) {
		t.Fatalf("회차 = %v, want %v", got, want)
	}
	first := page.Items[0]
	if !first.Completed || page.Items[1].Completed || !first.Recurring || first.ScheduleID != weekly.ID || first.Title != "주간 회의" ||
		first.Access != "OWNER" || first.Owner != nil || sv(first.Period.Start) != "2027-03-03T10:00:00+09:00" || sv(first.Period.End) != "2027-03-03T11:00:00+09:00" {
		t.Errorf("첫 회차 = %+v", first)
	}
	if first.Category.ID != e.work || first.Category.Name != "업무" || first.Category.Initial != "업" {
		t.Errorf("카테고리 = %+v (내 일정은 첫 글자가 있다, BR-17)", first.Category)
	}
	if page.TimeZone != zoneSeoul || page.AsOf != "2027-03-17T10:30:00+09:00" {
		t.Errorf("meta = %s %s", page.TimeZone, page.AsOf)
	}

	// 저장소에는 보는 회원 시간대의 반열린 구간과 권한 범위(내 카테고리 + 공유받은 범위)가 간다.
	q := e.cal.candCalls[0]
	if got, want := q.Period.Start, utc(2027, 2, 28, 15, 0); !got.Equal(want) {
		t.Errorf("조회 시작 = %v, want %v", got, want)
	}
	if got, want := q.Period.End, utc(2027, 3, 31, 15, 0); !got.Equal(want) {
		t.Errorf("조회 끝 = %v, want %v", got, want)
	}
	if q.Period.StartDate.String() != "2027-03-01" || q.Period.EndDate.String() != "2027-03-31" {
		t.Errorf("조회 날짜 = %v ~ %v", q.Period.StartDate, q.Period.EndDate)
	}
	if !slices.Equal(lsIDs(q.CategoryIDs...), lsIDs(e.def, e.work, e.bWork, e.cWrk)) {
		t.Errorf("권한 범위 = %v", q.CategoryIDs)
	}
	if len(e.comps.calls) != 1 || !slices.Equal(e.comps.calls[0].ScheduleIDs, []uuid.UUID{weekly.ID}) ||
		!slices.Equal(lsIDs(e.comps.calls[0].CategoryIDs...), lsIDs(q.CategoryIDs...)) {
		t.Errorf("완료 기록 조회 = %+v", e.comps.calls)
	}
	if e.tx.n != 1 {
		t.Errorf("트랜잭션 %d개, want 1(DEP-05)", e.tx.n)
	}
}

func TestListCalendarOccurrences_AC81_Q71_StatusFilterIsPerOccurrence(t *testing.T) {
	e := newCalEnv(t, zoneSeoul)
	// 매일 09:00~10:00 반복에서 03-01 회차만 완료, 현재는 2027-03-03 12:00(서울).
	e.clock.t = utc(2027, 3, 3, 3, 0)
	daily := calSchedule(t, e.me, e.work, "비타민 먹기", zoneSeoul, lsTimed("2027-03-01", "09:00", "2027-03-01", "10:00"),
		&domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"})
	e.cal.cands = []domain.Schedule{daily}
	e.comps.rows = []app.Completion{{ScheduleID: daily.ID, OccurrenceDate: calDate(2027, 3, 1), CompletedAt: utc(2027, 3, 1, 1, 0)}}
	week := func(statuses ...string) app.CalendarRequest {
		r := calPeriod("2027-02-28", "2027-03-06")
		r.Statuses = statuses
		return r
	}

	cases := []struct {
		name string
		req  app.CalendarRequest
		want []string
	}{
		{"기한 초과만", week("OVERDUE"), []string{"2027-03-02 OVERDUE", "2027-03-03 OVERDUE"}},
		{"완료만", week("COMPLETED"), []string{"2027-03-01 COMPLETED"}},
		{"진행 중만(12시는 10시 이후라 없음)", week("IN_PROGRESS"), nil},
		{"시작 전만", week("NOT_STARTED"), []string{"2027-03-04 NOT_STARTED", "2027-03-05 NOT_STARTED", "2027-03-06 NOT_STARTED"}},
		{"같은 종류 안은 OR", week("COMPLETED", "OVERDUE"), []string{"2027-03-01 COMPLETED", "2027-03-02 OVERDUE", "2027-03-03 OVERDUE"}},
		{"중복 값", week("OVERDUE", "OVERDUE"), []string{"2027-03-02 OVERDUE", "2027-03-03 OVERDUE"}},
		{"고르지 않으면 전체", week(), []string{
			"2027-03-01 COMPLETED", "2027-03-02 OVERDUE", "2027-03-03 OVERDUE", "2027-03-04 NOT_STARTED", "2027-03-05 NOT_STARTED", "2027-03-06 NOT_STARTED",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := calKeys(e.calendar(t, c.req))
			if (len(got) != 0 || len(c.want) != 0) && !slices.Equal(got, c.want) {
				t.Errorf("회차 = %v, want %v", got, c.want)
			}
		})
	}
}

func TestListCalendarOccurrences_BR25_BR27_SingleSchedulesAreOneItemWithoutOccurrenceDate(t *testing.T) {
	e := newCalEnv(t, zoneSeoul)
	e.clock.t = utc(2027, 3, 3, 3, 0) // 서울 12:00
	done := calSchedule(t, e.me, e.def, "끝낸 일", zoneSeoul, lsTimed("2027-03-03", "09:00", "2027-03-03", "10:00"), nil)
	at := utc(2027, 3, 3, 1, 30)
	done.CompletedAt = &at
	late := calSchedule(t, e.me, e.def, "놓친 일", zoneSeoul, lsTimed("2027-03-02", "09:00", "2027-03-02", "10:00"), nil)
	allDay := calSchedule(t, e.me, e.def, "종일 일정", zoneSeoul, domain.PeriodInput{StartDate: "2027-03-03", EndDate: "2027-03-04"}, nil)
	e.cal.cands = []domain.Schedule{done, allDay, late}

	page := e.calendar(t, calPeriod("2027-03-01", "2027-03-07"))
	if len(e.comps.calls) != 0 {
		t.Error("반복 일정이 없는데 완료 기록을 읽었다")
	}
	if got := calKeys(page); !slices.Equal(got, []string{"- OVERDUE", "- IN_PROGRESS", "- COMPLETED"}) {
		t.Fatalf("회차 = %v", got)
	}
	// 시작 오름차순: 놓친 일(03-02 09:00), 종일(03-03 00:00), 끝낸 일(03-03 09:00).
	titles := []string{page.Items[0].Title, page.Items[1].Title, page.Items[2].Title}
	if !slices.Equal(titles, []string{"놓친 일", "종일 일정", "끝낸 일"}) {
		t.Fatalf("순서 = %v", titles)
	}
	ad := page.Items[1]
	if ad.Recurring || ad.OccurrenceStartDate != nil || !ad.Period.AllDay || sv(ad.Period.StartDate) != "2027-03-03" || sv(ad.Period.EndDate) != "2027-03-04" ||
		ad.Period.Start != nil {
		t.Errorf("종일 항목 = %+v", ad)
	}
	if !page.Items[2].Completed || page.Items[0].Completed {
		t.Error("단일 일정 완료 여부가 다르다")
	}
}

func TestListCalendarOccurrences_BR29_PeriodIsHalfOpenInViewerZone(t *testing.T) {
	e := newCalEnv(t, zoneSeoul)
	e.clock.t = utc(2027, 3, 1, 0, 0)
	mk := func(title, sd, st, ed, et string) domain.Schedule {
		return calSchedule(t, e.me, e.def, title, zoneSeoul, lsTimed(sd, st, ed, et), nil)
	}
	e.cal.cands = []domain.Schedule{
		mk("P 앞에 맞닿음", "2027-02-28", "23:00", "2027-03-01", "00:00"),
		mk("Q 걸침", "2027-03-07", "23:00", "2027-03-08", "01:00"),
		mk("R 뒤에 맞닿음", "2027-03-08", "00:00", "2027-03-08", "01:00"),
		mk("U 길이 0 포함", "2027-03-01", "00:00", "2027-03-01", "00:00"),
		mk("T 길이 0 제외", "2027-03-08", "00:00", "2027-03-08", "00:00"),
	}
	page := e.calendar(t, calPeriod("2027-03-01", "2027-03-07"))
	titles := make([]string, len(page.Items))
	for i, it := range page.Items {
		titles[i] = it.Title
	}
	if !slices.Equal(titles, []string{"U 길이 0 포함", "Q 걸침"}) {
		t.Errorf("제목 = %v", titles)
	}
}

func TestListCalendarOccurrences_BR27_DstWeekExpandsInViewerOffset(t *testing.T) {
	// 뉴욕 회원의 매일 09:00~10:00 반복을 서울 회원이 본다. 03-14에 뉴욕이 서머타임으로 바뀌어 서울 시각이 한 시간 앞선다.
	t.Run("서울 보는 회원, 뉴욕 소유자", func(t *testing.T) {
		e := newCalEnv(t, zoneSeoul)
		e.clock.t = utc(2027, 3, 11, 0, 0)
		daily := calSchedule(t, e.b, e.bWork, "뉴욕 일일 회의", zoneNY, lsTimed("2027-03-01", "09:00", "2027-03-01", "10:00"),
			&domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"})
		e.cal.cands = []domain.Schedule{daily}
		page := e.calendar(t, calPeriod("2027-03-12", "2027-03-16"))
		var starts, dates []string
		for _, it := range page.Items {
			starts = append(starts, sv(it.Period.Start))
			dates = append(dates, sv(it.OccurrenceStartDate))
		}
		if want := []string{
			"2027-03-12T23:00:00+09:00", "2027-03-13T23:00:00+09:00", "2027-03-14T22:00:00+09:00", "2027-03-15T22:00:00+09:00", "2027-03-16T22:00:00+09:00",
		}; !slices.Equal(starts, want) {
			t.Errorf("시작 = %v, want %v", starts, want)
		}
		// 회차 시작 일자는 소유자(뉴욕) 현지 일자다(BR-24).
		if want := []string{"2027-03-12", "2027-03-13", "2027-03-14", "2027-03-15", "2027-03-16"}; !slices.Equal(dates, want) {
			t.Errorf("회차 일자 = %v, want %v", dates, want)
		}
	})

	t.Run("뉴욕 보는 회원, 없는 현지 시각은 뒤로 밀린다", func(t *testing.T) {
		e := newCalEnv(t, zoneNY)
		e.clock.t = utc(2027, 3, 13, 0, 0)
		daily := calSchedule(t, e.me, e.def, "새벽 작업", zoneNY, lsTimed("2027-03-13", "02:30", "2027-03-13", "04:00"),
			&domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"})
		e.cal.cands = []domain.Schedule{daily}
		page := e.calendar(t, calPeriod("2027-03-13", "2027-03-15"))
		if len(page.Items) != 3 {
			t.Fatalf("회차 %d개 %v", len(page.Items), calKeys(page))
		}
		type se struct{ s, e string }
		var got []se
		for _, it := range page.Items {
			got = append(got, se{sv(it.Period.Start), sv(it.Period.End)})
		}
		want := []se{
			{"2027-03-13T02:30:00-05:00", "2027-03-13T04:00:00-05:00"},
			{"2027-03-14T03:30:00-04:00", "2027-03-14T05:00:00-04:00"}, // 종료도 시작과 같은 폭만큼 밀린다(Q-111),
			{"2027-03-15T02:30:00-04:00", "2027-03-15T04:00:00-04:00"},
		}
		if !slices.Equal(got, want) {
			t.Errorf("기간 = %v, want %v", got, want)
		}
		if page.AsOf != "2027-03-12T19:00:00-05:00" {
			t.Errorf("asOf = %s", page.AsOf)
		}
	})

	t.Run("조회 기간이 서머타임 전환일을 낀 하루(23시간)", func(t *testing.T) {
		e := newCalEnv(t, zoneNY)
		e.clock.t = utc(2027, 3, 1, 0, 0)
		e.calendar(t, calPeriod("2027-03-14", "2027-03-14"))
		q := e.cal.candCalls[0]
		if !q.Period.Start.Equal(utc(2027, 3, 14, 5, 0)) || !q.Period.End.Equal(utc(2027, 3, 15, 4, 0)) {
			t.Errorf("구간 = %v ~ %v", q.Period.Start, q.Period.End)
		}
	})
}

func TestListCalendarOccurrences_BR17_BR48_BR40_SharedItemsAreReadOnlyWithOwnerAndNoInitial(t *testing.T) {
	e := newCalEnv(t, zoneNY)
	e.clock.t = utc(2027, 1, 11, 13, 0)
	mine := calSchedule(t, e.me, e.work, "내 회의", zoneNY, lsTimed("2027-01-13", "09:00", "2027-01-13", "10:00"), nil)
	seoul := calSchedule(t, e.b, e.bWork, "서울 회의", zoneSeoul, lsTimed("2027-01-13", "15:00", "2027-01-13", "16:00"), nil)
	trip := calSchedule(t, e.b, e.bWork, "부산 출장", zoneSeoul, domain.PeriodInput{StartDate: "2027-01-12", EndDate: "2027-01-14"}, nil)
	e.cal.cands = []domain.Schedule{mine, seoul, trip}

	page := e.calendar(t, calPeriod("2027-01-10", "2027-01-16"))
	if len(page.Items) != 3 {
		t.Fatalf("%d건", len(page.Items))
	}
	byTitle := map[string]app.CalendarItem{}
	for _, it := range page.Items {
		byTitle[it.Title] = it
	}
	s := byTitle["서울 회의"]
	// 서울 01-13 15:00(06:00Z)은 뉴욕 01-13 01:00이다. 응답 일시는 보는 회원 오프셋이다.
	if s.Access != "SHARED_READ_ONLY" || s.Owner == nil || s.Owner.DisplayName != "김민호" || s.Owner.Initial != "김" ||
		s.Category.Name != "업무" || s.Category.Initial != "" || s.Recurring || sv(s.Period.Start) != "2027-01-13T01:00:00-05:00" {
		t.Errorf("공유받은 시각 일정 = %+v / %+v", s, s.Owner)
	}
	tr := byTitle["부산 출장"]
	if tr.Access != "SHARED_READ_ONLY" || !tr.Period.AllDay || sv(tr.Period.StartDate) != "2027-01-12" {
		t.Errorf("공유받은 종일 일정 = %+v", tr)
	}
	m := byTitle["내 회의"]
	if m.Access != "OWNER" || m.Owner != nil || m.Category.Initial != "업" {
		t.Errorf("내 일정 = %+v", m)
	}
}

func TestListCalendarOccurrences_AC45_AC49_BR29_Q216_FiltersAndIgnored(t *testing.T) {
	e := newCalEnv(t, zoneSeoul)
	e.clock.t = utc(2027, 3, 1, 0, 0)
	e.cal.cands = []domain.Schedule{}
	stranger := uuid.NewV7()
	cases := []struct {
		name        string
		req         app.CalendarRequest
		wantIDs     []uuid.UUID
		ignoredShr  []string
		ignoredCats []string
	}{
		{"조건 없음은 전체", calPeriod("2027-03-01", "2027-03-07"), lsIDs(e.def, e.work, e.bWork, e.cWrk), nil, nil},
		{"AC-40 '나'만", func() app.CalendarRequest {
			r := calPeriod("2027-03-01", "2027-03-07")
			r.Sharers = []string{"me"}
			return r
		}(), lsIDs(e.def, e.work), nil, nil},
		{"AC-40 B만", func() app.CalendarRequest {
			r := calPeriod("2027-03-01", "2027-03-07")
			r.Sharers = []string{e.b.String()}
			return r
		}(), lsIDs(e.bWork), nil, nil},
		{"AC-41 공유받은 카테고리만", func() app.CalendarRequest {
			r := calPeriod("2027-03-01", "2027-03-07")
			r.Categories = []string{e.bWork.String()}
			return r
		}(), lsIDs(e.bWork), nil, nil},
		{"AC-45 공유자 {나, B} AND 카테고리 {업무}", func() app.CalendarRequest {
			r := calPeriod("2027-03-01", "2027-03-07")
			r.Sharers, r.Categories = []string{"me", e.b.String()}, []string{e.work.String()}
			return r
		}(), lsIDs(e.work), nil, nil},
		{"AC-49 공유자 B AND 카테고리 B의 것", func() app.CalendarRequest {
			r := calPeriod("2027-03-01", "2027-03-07")
			r.Sharers, r.Categories = []string{e.b.String()}, []string{e.bWork.String()}
			return r
		}(), lsIDs(e.bWork), nil, nil},
		{"선택지에 없는 공유자는 무시", func() app.CalendarRequest {
			r := calPeriod("2027-03-01", "2027-03-07")
			r.Sharers = []string{stranger.String()}
			return r
		}(), lsIDs(e.def, e.work, e.bWork, e.cWrk), []string{stranger.String()}, nil},
		{"선택지에 없는 카테고리는 무시", func() app.CalendarRequest {
			r := calPeriod("2027-03-01", "2027-03-07")
			r.Categories = []string{stranger.String()}
			return r
		}(), lsIDs(e.def, e.work, e.bWork, e.cWrk), nil, []string{stranger.String()}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e.cal.candCalls = nil
			page := e.calendar(t, c.req)
			if len(e.cal.candCalls) != 1 || !slices.Equal(lsIDs(e.cal.candCalls[0].CategoryIDs...), c.wantIDs) {
				t.Errorf("조회 범위 = %+v, want %v", e.cal.candCalls, c.wantIDs)
			}
			if !slices.Equal(page.IgnoredSharers, calNonNil(c.ignoredShr)) || !slices.Equal(page.IgnoredCategories, calNonNil(c.ignoredCats)) {
				t.Errorf("ignored = %v / %v", page.IgnoredSharers, page.IgnoredCategories)
			}
			if page.Items == nil {
				t.Error("항목은 nil이 아니라 빈 목록이다")
			}
		})
	}

	t.Run("공유자 B에 카테고리 {내 것}은 AND라 빈 결과이고 저장소를 부르지 않는다", func(t *testing.T) {
		e.cal.candCalls = nil
		r := calPeriod("2027-03-01", "2027-03-07")
		r.Sharers, r.Categories = []string{e.b.String()}, []string{e.work.String()}
		page := e.calendar(t, r)
		if len(page.Items) != 0 || len(e.cal.candCalls) != 0 || page.TimeZone != zoneSeoul || page.From != "2027-03-01" {
			t.Errorf("항목 %d건, 저장소 호출 %d회, meta = %+v", len(page.Items), len(e.cal.candCalls), page)
		}
	})
}

func TestListCalendarOccurrences_BR29_SameStartIsOrderedByEndThenScheduleID(t *testing.T) {
	e := newCalEnv(t, zoneSeoul)
	e.clock.t = utc(2027, 3, 1, 0, 0)
	short := calSchedule(t, e.me, e.def, "짧음", zoneSeoul, lsTimed("2027-03-02", "09:00", "2027-03-02", "10:00"), nil)
	long := calSchedule(t, e.me, e.def, "김", zoneSeoul, lsTimed("2027-03-02", "09:00", "2027-03-02", "12:00"), nil)
	twinA := calSchedule(t, e.me, e.def, "쌍둥이", zoneSeoul, lsTimed("2027-03-02", "08:00", "2027-03-02", "08:30"), nil)
	twinB := calSchedule(t, e.me, e.def, "쌍둥이", zoneSeoul, lsTimed("2027-03-02", "08:00", "2027-03-02", "08:30"), nil)
	e.cal.cands = []domain.Schedule{long, twinB, short, twinA}
	page := e.calendar(t, calPeriod("2027-03-02", "2027-03-02"))
	var ids []uuid.UUID
	for _, it := range page.Items {
		ids = append(ids, it.ScheduleID)
	}
	first, second := twinA.ID, twinB.ID
	if second.String() < first.String() {
		first, second = second, first
	}
	if want := []uuid.UUID{first, second, short.ID, long.ID}; !slices.Equal(ids, want) {
		t.Errorf("순서 = %v, want %v", ids, want)
	}
}

func TestListCalendarOccurrences_Ports_ErrorsAreWrappedAndReturned(t *testing.T) {
	boom := errors.New("boom")
	rec := func(e *calEnv) {
		e.cal.cands = []domain.Schedule{calSchedule(t, e.me, e.def, "반복", zoneSeoul, lsTimed("2027-03-01", "09:00", "2027-03-01", "10:00"),
			&domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"})}
	}
	cases := []struct {
		name string
		mut  func(*calEnv)
	}{
		{"시간대 이름", func(e *calEnv) { e.owners.tzErr = boom }},
		{"시간대 로케이션", func(e *calEnv) { e.owners.locErr = boom }},
		{"내 카테고리", func(e *calEnv) { e.cal.ownErr = boom }},
		{"공유받은 카테고리", func(e *calEnv) { e.cal.sharedErr = boom }},
		{"공유 범위", func(e *calEnv) { e.build(lsScopes{err: boom}) }},
		{"후보 조회", func(e *calEnv) { e.cal.candErr = boom }},
		{"완료 기록", func(e *calEnv) { rec(e); e.comps.err = boom }},
		{"트랜잭션", func(e *calEnv) { e.tx.err = boom }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newCalEnv(t, zoneSeoul)
			c.mut(e)
			if _, err := e.svc.ListCalendarOccurrences(context.Background(), e.me, calPeriod("2027-03-01", "2027-03-07")); !errors.Is(err, boom) {
				t.Errorf("err = %v, want boom", err)
			}
		})
	}
}

func TestGetScheduleFilters_BR49_BR18_Q42_SharersAndCategories(t *testing.T) {
	e := newCalEnv(t, zoneSeoul)
	got, err := e.svc.GetScheduleFilters(context.Background(), e.me)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sharers) != 3 || got.Sharers[0].Value != "me" || got.Sharers[0].DisplayName != nil ||
		got.Sharers[1].Value != e.b.String() || sv(got.Sharers[1].DisplayName) != "김민호" ||
		got.Sharers[2].Value != e.c.String() || sv(got.Sharers[2].DisplayName) != "이수진" {
		t.Errorf("공유자 = %+v", got.Sharers)
	}
	type cat struct {
		id    uuid.UUID
		name  string
		owner string
	}
	var cats []cat
	for _, c := range got.Categories {
		o := ""
		if c.OwnerDisplayName != nil {
			o = *c.OwnerDisplayName
		}
		cats = append(cats, cat{c.ID, c.Name, o})
	}
	// 내 카테고리('기본' 먼저) 다음에 공유받은 카테고리(소유자 표시 이름).
	want := []cat{{e.def, "기본", ""}, {e.work, "업무", ""}, {e.bWork, "업무", "김민호"}, {e.cWrk, "출장", "이수진"}}
	if !slices.Equal(cats, want) {
		t.Errorf("카테고리 = %+v, want %+v", cats, want)
	}
	if e.tx.n != 1 {
		t.Errorf("트랜잭션 %d개", e.tx.n)
	}

	t.Run("AC-40 철회된 공유자는 선택지에 없다", func(t *testing.T) {
		e.build(lsScopes{scopes: []api.SharedScope{{SharerID: e.b, SharerName: "김민호", CategoryIDs: []uuid.UUID{e.bWork}}}})
		got, err := e.svc.GetScheduleFilters(context.Background(), e.me)
		if err != nil || len(got.Sharers) != 2 || len(got.Categories) != 3 {
			t.Errorf("%+v, err = %v", got, err)
		}
	})
	t.Run("M3 시점에는 공유 범위가 없어 '나'만 있다", func(t *testing.T) {
		e.build(app.NoShareScope{})
		got, err := e.svc.GetScheduleFilters(context.Background(), e.me)
		if err != nil || len(got.Sharers) != 1 || got.Sharers[0].Value != "me" || len(got.Categories) != 2 {
			t.Errorf("%+v, err = %v", got, err)
		}
	})
	t.Run("범위에 낀 남의 카테고리는 선택지가 아니다", func(t *testing.T) {
		// B의 범위에 C의 카테고리를 끼워 넣어도 소유자가 다르므로 빠진다.
		e.build(lsScopes{scopes: []api.SharedScope{{SharerID: e.b, SharerName: "김민호", CategoryIDs: []uuid.UUID{e.bWork, e.cWrk}}}})
		got, err := e.svc.GetScheduleFilters(context.Background(), e.me)
		if err != nil || len(got.Categories) != 3 {
			t.Errorf("%+v, err = %v", got.Categories, err)
		}
	})
}

func TestGetScheduleFilters_Ports_ErrorsAreWrappedAndReturned(t *testing.T) {
	boom := errors.New("boom")
	e := newCalEnv(t, zoneSeoul)
	e.cal.ownErr = boom
	if _, err := e.svc.GetScheduleFilters(context.Background(), e.me); !errors.Is(err, boom) {
		t.Errorf("err = %v, want boom", err)
	}
}

func calNonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func calDate(y int, m time.Month, d int) localtime.Date {
	v, err := localtime.NewDate(y, m, d)
	if err != nil {
		panic(err)
	}
	return v
}
