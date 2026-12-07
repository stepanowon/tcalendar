//go:build integration

// 일정 목록·캘린더 조회 sqlc 쿼리 통합 시험(DB-08, TEST-03, TEST-04).
// 기대 동작은 데이터 모델(docs/6-erd.md) 5.1절·8.1~8.3절·8.5~8.6절, API 설계(docs/7-api-design.md) 2.5절·2.6절
// (정렬 3종 표, 동점, 무기한 반복 위치), BR-26·BR-27·BR-29, Q-173·Q-187, PRD AC-42·AC-43·AC-78·AC-91~AC-93,
// 사용자 시나리오 SC-40·SC-41에서 옮겼다. 쿼리 결과가 문서와 다르면 쿼리를 맞추지 말고 실패로 남긴다.
// 도우미 setup·insertActiveMember·createDefault·createCategory·sortedIDs는 category_queries_integration_test.go,
// tstz·tsLocal·pdate·txt·i4·i2·createSchedule은 schedule_queries_integration_test.go에 있다.
// 모든 업무 시각·기간은 고정 UTC 리터럴로 넘긴다(Q-185). 보는 회원 시간대는 time_zone 매개변수로만 들어간다.
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/schedule/...
package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // 시험 기대값 계산용 IANA 시간대(실행 환경 tzdata에 기대지 않음)
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tcalendar/backend/internal/schedule/adapter/postgres/sqlc"
)

// ---------------------------------------------------------------------
// 일정 매개변수 도우미(데이터 모델 3.8절 CHECK를 만족하는 값)
// ---------------------------------------------------------------------

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation(%s) 실패: %v", name, err)
	}
	return loc
}

// timedP는 단일 시각 일정 [start, end]다.
func timedP(id, owner, cat uuid.UUID, title string, start, end time.Time) sqlc.CreateScheduleParams {
	return sqlc.CreateScheduleParams{
		ID: id, OwnerID: owner, CategoryID: cat, Title: title,
		StartAt: tstz(start), EndAt: tstz(end), Now: t0,
	}
}

// allDayP는 단일 종일 일정 [d1, d2]다.
func allDayP(id, owner, cat uuid.UUID, title string, d1, d2 pgtype.Date) sqlc.CreateScheduleParams {
	return sqlc.CreateScheduleParams{
		ID: id, OwnerID: owner, CategoryID: cat, Title: title, IsAllDay: true,
		StartDate: d1, EndDate: d2, Now: t0,
	}
}

// timedRecurP는 시각 반복 일정이다. 첫 회차 [start, end], 입력 현지 일시는 start/end의 tz 현지 값.
// until이 Valid이면 lastEnd(마지막 회차 종료)와 occ(총 회차 수)를 파생 값으로 넣고, 아니면 무기한이다(5.4절).
func timedRecurP(t *testing.T, id, owner, cat uuid.UUID, title string, start, end time.Time, tz, freq string,
	weekdays int16, until pgtype.Date, lastEnd time.Time, occ, matched int32) sqlc.CreateScheduleParams {
	t.Helper()
	loc := mustLoc(t, tz)
	ls, le := start.In(loc), end.In(loc)
	p := sqlc.CreateScheduleParams{
		ID: id, OwnerID: owner, CategoryID: cat, Title: title,
		StartAt: tstz(start), EndAt: tstz(end),
		RecurrenceFrequency: txt(freq), IsRecurring: true,
		InputLocalStart: tsLocal(time.Date(ls.Year(), ls.Month(), ls.Day(), ls.Hour(), ls.Minute(), 0, 0, time.UTC)),
		InputLocalEnd:   tsLocal(time.Date(le.Year(), le.Month(), le.Day(), le.Hour(), le.Minute(), 0, 0, time.UTC)),
		InputTimeZone:   txt(tz), BaseTimeZone: txt(tz),
		MatchedCompletionCount: i4(matched), Now: t0,
	}
	if freq == "WEEKLY" {
		p.RecurrenceWeekdays = i2(weekdays)
	}
	if until.Valid {
		p.RecurrenceUntil = until
		p.SeriesLastEndAt = tstz(lastEnd)
		p.OccurrenceCount = i4(occ)
	}
	return p
}

// allDayRecurP는 종일 매일 반복 일정이다. 첫 회차 [d, d], until이 Valid이면 마지막 회차 종료일 = until.
func allDayRecurP(id, owner, cat uuid.UUID, title string, d, until pgtype.Date, occ, matched int32) sqlc.CreateScheduleParams {
	p := sqlc.CreateScheduleParams{
		ID: id, OwnerID: owner, CategoryID: cat, Title: title, IsAllDay: true,
		StartDate: d, EndDate: d, RecurrenceFrequency: txt("DAILY"), IsRecurring: true,
		MatchedCompletionCount: i4(matched), Now: t0,
	}
	if until.Valid {
		p.RecurrenceUntil = until
		p.SeriesLastEndDate = until
		p.OccurrenceCount = i4(occ)
	}
	return p
}

var noDate = pgtype.Date{}

func utc(y int, m time.Month, d, h, mi int) time.Time {
	return time.Date(y, m, d, h, mi, 0, 0, time.UTC)
}

// ---------------------------------------------------------------------
// 목록 호출 도우미: 정렬 3종 쿼리를 같은 모양으로 부른다
// ---------------------------------------------------------------------

type listSort string

const (
	sortStartAsc  listSort = "startAsc"
	sortStartDesc listSort = "startDesc"
	sortEndAsc    listSort = "endAsc"
)

var allSorts = []listSort{sortStartAsc, sortStartDesc, sortEndAsc}

// listPeriod는 조회 기간의 백엔드 해석 결과다(데이터 모델 8.1절 $qs, $qe, $d1, $d2).
type listPeriod struct {
	qs, qe time.Time
	d1, d2 pgtype.Date
}

// periodIn은 보는 회원 시간대 loc에서 [from 00:00, to 다음 날 00:00)과 날짜 [from, to]를 만든다(Q-86).
func periodIn(loc *time.Location, from, to pgtype.Date) *listPeriod {
	f, e := from.Time, to.Time
	return &listPeriod{
		qs: time.Date(f.Year(), f.Month(), f.Day(), 0, 0, 0, 0, loc).UTC(),
		qe: time.Date(e.Year(), e.Month(), e.Day()+1, 0, 0, 0, 0, loc).UTC(),
		d1: from, d2: to,
	}
}

type listInput struct {
	categories []uuid.UUID
	tz         string
	now        time.Time
	today      pgtype.Date
	statuses   []string
	period     *listPeriod
}

type listCursor struct {
	start pgtype.Timestamptz
	end   pgtype.Timestamptz
	id    pgtype.UUID
}

// listRow는 세 Row 타입의 공통 부분이다.
type listRow struct {
	ID        uuid.UUID
	Title     string
	IsAllDay  bool
	Status    string
	SortStart time.Time
	SortEnd   pgtype.Timestamptz
}

func (r listRow) cursor() listCursor {
	return listCursor{start: tstz(r.SortStart), end: r.SortEnd, id: pgtype.UUID{Bytes: r.ID, Valid: true}}
}

func defaultInput(cats []uuid.UUID, tz string) listInput {
	return listInput{categories: cats, tz: tz, now: t0, today: pdate(2027, 3, 1)}
}

// listPage는 정렬 s의 목록 쿼리 한 페이지(최대 101행)를 부른다. cur가 nil이면 첫 페이지다.
func listPage(t *testing.T, q *sqlc.Queries, s listSort, in listInput, cur *listCursor) []listRow {
	t.Helper()
	rows, err := callList(q, s, in, cur)
	if err != nil {
		t.Fatalf("목록 쿼리 %s 실패: %v", s, err)
	}
	return rows
}

func callList(q *sqlc.Queries, s listSort, in listInput, cur *listCursor) ([]listRow, error) {
	ctx := context.Background()
	var c listCursor
	if cur != nil {
		c = *cur
	}
	var ps, pe pgtype.Timestamptz
	var d1, d2 pgtype.Date
	if in.period != nil {
		ps, pe, d1, d2 = tstz(in.period.qs), tstz(in.period.qe), in.period.d1, in.period.d2
	}
	var out []listRow
	switch s {
	case sortStartAsc:
		rs, err := q.ListSchedulesStartAsc(ctx, sqlc.ListSchedulesStartAscParams{
			Statuses: in.statuses, CursorID: c.id, CursorStart: c.start, CursorEnd: c.end,
			TimeZone: in.tz, Today: in.today, Now: in.now, CategoryIds: in.categories,
			PeriodStart: ps, PeriodEnd: pe, PeriodStartDate: d1, PeriodEndDate: d2,
		})
		if err != nil {
			return nil, err
		}
		for _, r := range rs {
			out = append(out, listRow{r.ID, r.Title, r.IsAllDay, r.ProgressStatus, r.SortStart, r.SortEnd})
		}
	case sortStartDesc:
		rs, err := q.ListSchedulesStartDesc(ctx, sqlc.ListSchedulesStartDescParams{
			Statuses: in.statuses, CursorID: c.id, CursorStart: c.start, CursorEnd: c.end,
			TimeZone: in.tz, Today: in.today, Now: in.now, CategoryIds: in.categories,
			PeriodStart: ps, PeriodEnd: pe, PeriodStartDate: d1, PeriodEndDate: d2,
		})
		if err != nil {
			return nil, err
		}
		for _, r := range rs {
			out = append(out, listRow{r.ID, r.Title, r.IsAllDay, r.ProgressStatus, r.SortStart, r.SortEnd})
		}
	case sortEndAsc:
		rs, err := q.ListSchedulesEndAsc(ctx, sqlc.ListSchedulesEndAscParams{
			Statuses: in.statuses, CursorID: c.id, CursorStart: c.start, CursorEnd: c.end,
			TimeZone: in.tz, Today: in.today, Now: in.now, CategoryIds: in.categories,
			PeriodStart: ps, PeriodEnd: pe, PeriodStartDate: d1, PeriodEndDate: d2,
		})
		if err != nil {
			return nil, err
		}
		for _, r := range rs {
			out = append(out, listRow{r.ID, r.Title, r.IsAllDay, r.ProgressStatus, r.SortStart, r.SortEnd})
		}
	default:
		return nil, fmt.Errorf("모르는 정렬 %q", s)
	}
	return out, nil
}

// listAll은 커서로 끝까지 이어 읽는다. 각 페이지는 101행이면 100행만 쓰고 100번째 행으로 다음 커서를 만든다
// (API 설계 2.5절: 100건 + 다음 존재 표시 1건).
func listAll(t *testing.T, q *sqlc.Queries, s listSort, in listInput) (all []listRow, pages []int) {
	t.Helper()
	var cur *listCursor
	for range 100 {
		rows := listPage(t, q, s, in, cur)
		if len(rows) > 101 {
			t.Fatalf("%s 페이지가 %d행이다(최대 101)", s, len(rows))
		}
		if len(rows) <= 100 {
			pages = append(pages, len(rows))
			return append(all, rows...), pages
		}
		page := rows[:100]
		pages = append(pages, len(page))
		all = append(all, page...)
		c := page[99].cursor()
		cur = &c
	}
	t.Fatalf("%s 페이지가 끝나지 않는다", s)
	return nil, nil
}

func titles(rows []listRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Title
	}
	return out
}

func rowIDs(rows []listRow) []uuid.UUID {
	out := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}

func eqTitles(t *testing.T, label string, got []listRow, want ...string) {
	t.Helper()
	if g := titles(got); !slices.Equal(g, want) {
		t.Errorf("%s 순서 = %v, 기대 %v", label, g, want)
	}
}

func setTitles(rows []listRow) []string {
	out := titles(rows)
	slices.Sort(out)
	return out
}

func eqTitleSet(t *testing.T, label string, got []listRow, want ...string) {
	t.Helper()
	w := slices.Clone(want)
	slices.Sort(w)
	if g := setTitles(got); !slices.Equal(g, w) {
		t.Errorf("%s 결과 = %v, 기대 %v", label, g, w)
	}
}

// ---------------------------------------------------------------------
// 정렬(Q-173, API 설계 2.6절 표)
// ---------------------------------------------------------------------

// TestListQueries_AC91_AC92_SortOrders는 PRD AC-91·AC-92의 예시 값을 그대로 넣고 정렬 3종의 순서를 본다.
// 서울 회원: A(단일 01-05 09:00~10:00), B(단일 01-03 09:00~12:00),
// R(매일 반복, 첫 회차 01-04 08:00~09:00, 마지막 회차 02-02 08:00~09:00, 30회), W(무기한 매주 토, 첫 회차 01-02 07:00~08:00).
func TestListQueries_AC91_AC92_SortOrders(t *testing.T) {
	pool, q := setup(t)
	_ = pool
	kim := insertActiveMember(t, pool, "kim01")
	cat := createDefault(t, q, kim, t0).ID
	ids := sortedIDs(4)
	kst := func(m time.Month, d, h int) time.Time {
		return time.Date(2027, m, d, h, 0, 0, 0, mustLoc(t, tzSeoul)).UTC()
	}

	createSchedule(t, q, timedP(ids[0], kim, cat, "A", kst(1, 5, 9), kst(1, 5, 10)))
	createSchedule(t, q, timedP(ids[1], kim, cat, "B", kst(1, 3, 9), kst(1, 3, 12)))
	createSchedule(t, q, timedRecurP(t, ids[2], kim, cat, "R", kst(1, 4, 8), kst(1, 4, 9), tzSeoul, "DAILY", 0,
		pdate(2027, 2, 2), kst(2, 2, 9), 30, 0))
	createSchedule(t, q, timedRecurP(t, ids[3], kim, cat, "W", kst(1, 2, 7), kst(1, 2, 8), tzSeoul, "WEEKLY", 64,
		noDate, time.Time{}, 0, 0))

	in := defaultInput([]uuid.UUID{cat}, tzSeoul)
	t.Run("AC-91 정렬 3종", func(t *testing.T) {
		eqTitles(t, "startAsc(기본)", listPage(t, q, sortStartAsc, in, nil), "W", "B", "R", "A")
		eqTitles(t, "startDesc", listPage(t, q, sortStartDesc, in, nil), "A", "R", "B", "W")
		eqTitles(t, "endAsc(무기한 W 맨 뒤)", listPage(t, q, sortEndAsc, in, nil), "B", "A", "R", "W")
	})

	t.Run("AC-92 기간 02-01~02-07에서도 첫 회차 시작 기준", func(t *testing.T) {
		p := in
		p.period = periodIn(mustLoc(t, tzSeoul), pdate(2027, 2, 1), pdate(2027, 2, 7))
		eqTitles(t, "startAsc", listPage(t, q, sortStartAsc, p, nil), "W", "R")
		eqTitles(t, "startDesc", listPage(t, q, sortStartDesc, p, nil), "R", "W")
	})

	t.Run("정렬 키 값: 반복은 첫 회차 시작·마지막 회차 종료, 무기한 종료는 NULL", func(t *testing.T) {
		for _, r := range listPage(t, q, sortStartAsc, in, nil) {
			switch r.Title {
			case "R":
				if !r.SortStart.Equal(kst(1, 4, 8)) || !r.SortEnd.Valid || !r.SortEnd.Time.Equal(kst(2, 2, 9)) {
					t.Errorf("R 정렬 키 = %v ~ %v(valid %v)", r.SortStart, r.SortEnd.Time, r.SortEnd.Valid)
				}
			case "W":
				if !r.SortStart.Equal(kst(1, 2, 7)) || r.SortEnd.Valid {
					t.Errorf("W 정렬 키 = %v ~ %v(valid %v), 기대 종료 NULL", r.SortStart, r.SortEnd.Time, r.SortEnd.Valid)
				}
			}
		}
	})
}

// TestListQueries_Q173_TieBreakersAndOpenEnded는 API 설계 2.6절 표의 1·2·3차 키와 무기한 반복 위치를 본다.
// 같은 시작(S1, S3, S2, O), 같은 종료(S4, S1, S3), 종일·시각 동점(T0, D), 무기한 둘(O2, O)을 섞는다.
// ID는 S1 < S3가 되게 미리 정렬해 준다(3차 키 = ID 오름차순).
func TestListQueries_Q173_TieBreakersAndOpenEnded(t *testing.T) {
	pool, q := setup(t)
	kim := insertActiveMember(t, pool, "kim01")
	cat := createDefault(t, q, kim, t0).ID
	ids := sortedIDs(10)
	x := utc(2027, 3, 10, 1, 0) // 2027-03-10 10:00 KST

	ps := []sqlc.CreateScheduleParams{
		timedRecurP(t, ids[0], kim, cat, "O2", x.Add(-48*time.Hour), x.Add(-47*time.Hour), tzSeoul, "WEEKLY", 64, noDate, time.Time{}, 0, 0),
		timedP(ids[1], kim, cat, "E", x.Add(-24*time.Hour), x.Add(-23*time.Hour)),
		timedP(ids[2], kim, cat, "T0", utc(2027, 3, 9, 15, 0), utc(2027, 3, 9, 16, 0)), // 03-10 00:00~01:00 KST
		allDayP(ids[3], kim, cat, "D", pdate(2027, 3, 10), pdate(2027, 3, 10)),         // 서울: 03-09 15:00Z ~ 03-10 15:00Z
		timedP(ids[4], kim, cat, "S4", x.Add(-30*time.Minute), x.Add(time.Hour)),
		timedP(ids[5], kim, cat, "S1", x, x.Add(time.Hour)),
		timedP(ids[6], kim, cat, "S3", x, x.Add(time.Hour)),
		timedP(ids[7], kim, cat, "S2", x, x.Add(2*time.Hour)),
		timedRecurP(t, ids[8], kim, cat, "O", x, x.Add(time.Hour), tzSeoul, "WEEKLY", 8, noDate, time.Time{}, 0, 0),
		timedP(ids[9], kim, cat, "L", x.Add(24*time.Hour), x.Add(25*time.Hour)),
	}
	// 등록 순서를 ID 순서와 다르게 섞어도 결과는 정렬 키로만 정해진다.
	for _, i := range []int{9, 3, 6, 0, 5, 2, 8, 1, 7, 4} {
		createSchedule(t, q, ps[i])
	}
	in := defaultInput([]uuid.UUID{cat}, tzSeoul)

	eqTitles(t, "startAsc: 시작↑, 종료↑(무기한 맨 뒤), ID↑", listPage(t, q, sortStartAsc, in, nil),
		"O2", "E", "T0", "D", "S4", "S1", "S3", "S2", "O", "L")
	eqTitles(t, "startDesc: 시작↓, 종료↑(무기한 맨 뒤), ID↑", listPage(t, q, sortStartDesc, in, nil),
		"L", "S1", "S3", "S2", "O", "S4", "T0", "D", "E", "O2")
	eqTitles(t, "endAsc: 종료↑(무기한 맨 뒤), 시작↑, ID↑", listPage(t, q, sortEndAsc, in, nil),
		"E", "T0", "S4", "S1", "S3", "S2", "D", "L", "O2", "O")
}

// TestListQueries_Q187_AllDaySortKeyUsesViewerTimeZone은 종일 일정 정렬 키가 보는 회원 시간대 매개변수로
// 계산되는지 본다(Q-173, Q-187, 데이터 모델 8.2절). 같은 데이터에 time_zone만 바꾸면 순서가 바뀐다.
// P: 2027-03-08 03:00Z ~ 04:00Z(서울 12:00, 뉴욕 03-07 22:00 EST), Q: 2027-03-08 종일.
// 서울 기준 Q 시작 = 03-07 15:00Z(P보다 앞), 뉴욕 기준 Q 시작 = 03-08 05:00Z(P보다 뒤).
func TestListQueries_Q187_AllDaySortKeyUsesViewerTimeZone(t *testing.T) {
	pool, q := setup(t)
	kim := insertActiveMember(t, pool, "kim01")
	cat := createDefault(t, q, kim, t0).ID
	ids := sortedIDs(2)
	createSchedule(t, q, timedP(ids[0], kim, cat, "P", utc(2027, 3, 8, 3, 0), utc(2027, 3, 8, 4, 0)))
	createSchedule(t, q, allDayP(ids[1], kim, cat, "Q", pdate(2027, 3, 8), pdate(2027, 3, 8)))

	seoul := defaultInput([]uuid.UUID{cat}, tzSeoul)
	ny := defaultInput([]uuid.UUID{cat}, tzNewYork)
	eqTitles(t, "서울 startAsc", listPage(t, q, sortStartAsc, seoul, nil), "Q", "P")
	eqTitles(t, "뉴욕 startAsc", listPage(t, q, sortStartAsc, ny, nil), "P", "Q")
	eqTitles(t, "서울 startDesc", listPage(t, q, sortStartDesc, seoul, nil), "P", "Q")
	eqTitles(t, "뉴욕 startDesc", listPage(t, q, sortStartDesc, ny, nil), "Q", "P")

	// 종일 정렬 키 값: 시작일 00:00 ~ 종료일 다음 날 00:00(보는 회원 시간대).
	for _, c := range []struct {
		in         listInput
		start, end time.Time
	}{
		{seoul, utc(2027, 3, 7, 15, 0), utc(2027, 3, 8, 15, 0)},
		{ny, utc(2027, 3, 8, 5, 0), utc(2027, 3, 9, 5, 0)},
	} {
		for _, r := range listPage(t, q, sortEndAsc, c.in, nil) {
			if r.Title == "Q" && (!r.SortStart.Equal(c.start) || !r.SortEnd.Valid || !r.SortEnd.Time.Equal(c.end)) {
				t.Errorf("%s 종일 Q 정렬 키 = %v ~ %v, 기대 %v ~ %v", c.in.tz, r.SortStart, r.SortEnd.Time, c.start, c.end)
			}
		}
	}
}

// TestListQueries_SC40_NewYorkEndAscAndPeriod는 사용자 시나리오 SC-40(뉴욕 회원 지수)의 일정으로
// 1a(종료 일시 오름차순)와 2(기간 03-01~03-07, 반열린 구간·길이 0·종일 날짜) 결과를 본다.
// 민호의 일정은 남의 카테고리지만 공유 범위로 category_ids에 넣으면 나온다.
func TestListQueries_SC40_NewYorkEndAscAndPeriod(t *testing.T) {
	pool, q := setup(t)
	jisu := insertActiveMember(t, pool, "jisu01")
	minho := insertActiveMember(t, pool, "minho01")
	ids := sortedIDs(7)
	jisuTrip := createCategory(t, q, ids[0], jisu, "출장", t0).ID
	jisuDef := createDefault(t, q, jisu, t0).ID
	minhoTrip := createCategory(t, q, ids[1], minho, "출장", t0).ID
	ny := mustLoc(t, tzNewYork)
	nyt := func(m time.Month, d, h, mi int) time.Time { return time.Date(2027, m, d, h, mi, 0, 0, ny).UTC() }

	createSchedule(t, q, timedP(ids[2], jisu, jisuTrip, "뉴욕 출장 준비", nyt(2, 28, 23, 0), nyt(3, 1, 0, 0)))
	createSchedule(t, q, timedP(ids[3], jisu, jisuDef, "Q1 마감 알림", nyt(3, 8, 0, 0), nyt(3, 8, 0, 0)))
	createSchedule(t, q, timedRecurP(t, ids[4], jisu, jisuDef, "주간 1:1", nyt(3, 3, 10, 0), nyt(3, 3, 10, 30),
		tzNewYork, "WEEKLY", 8, noDate, time.Time{}, 0, 0))
	createSchedule(t, q, timedP(ids[5], minho, minhoTrip, "서울 고객 미팅", nyt(3, 7, 23, 0), nyt(3, 8, 0, 0)))
	createSchedule(t, q, allDayP(ids[6], minho, minhoTrip, "부산 출장", pdate(2027, 3, 8), pdate(2027, 3, 8)))

	in := defaultInput([]uuid.UUID{jisuTrip, jisuDef, minhoTrip}, tzNewYork)
	eqTitles(t, "SC-40 1a endAsc", listPage(t, q, sortEndAsc, in, nil),
		"뉴욕 출장 준비", "서울 고객 미팅", "Q1 마감 알림", "부산 출장", "주간 1:1")

	in.period = periodIn(ny, pdate(2027, 3, 1), pdate(2027, 3, 7))
	for _, s := range allSorts {
		eqTitleSet(t, "SC-40 2 기간 03-01~03-07 "+string(s), listPage(t, q, s, in, nil), "서울 고객 미팅", "주간 1:1")
	}
}

// ---------------------------------------------------------------------
// 키셋 커서(API 설계 2.5절, AC-93)
// ---------------------------------------------------------------------

// TestListQueries_AC93_KeysetCursorPaging은 시작이 같은 일정 250건(AC-93)과 종일·무기한·종료 동점을 섞은
// 일정을 정렬 3종마다 100건씩 이어 읽어, 중복·누락 없이 한 번에 전부 정렬한 순서와 같은지 본다.
// 첫 페이지는 101행(100건 + 다음 존재 표시)이다.
func TestListQueries_AC93_KeysetCursorPaging(t *testing.T) {
	pool, q := setup(t)
	kim := insertActiveMember(t, pool, "kim01")
	cat := createDefault(t, q, kim, t0).ID
	ctx := context.Background()

	const same = 250
	x := utc(2027, 3, 10, 1, 0)
	var n int
	// 시작이 같은 250건: 종료는 3가지(동점 묶음 안에서 2차 키, 그 안에서 ID).
	for i := range same {
		end := x.Add(time.Duration(1+i%3) * time.Hour)
		createSchedule(t, q, timedP(uuid.NewV7(), kim, cat, fmt.Sprintf("same-%03d", i), x, end))
		n++
	}
	// 시작이 다른 시각 일정, 종일 일정, 무기한 반복, 종료 동점.
	for i := range 40 {
		s := x.Add(time.Duration(i-20) * 7 * time.Hour)
		end := x.Add(2 * time.Hour) // 앞쪽 절반은 종료 동점(x+2h)
		if !s.Before(end) {
			end = s.Add(time.Hour)
		}
		createSchedule(t, q, timedP(uuid.NewV7(), kim, cat, fmt.Sprintf("t-%02d", i), s, end))
		n++
	}
	for i := range 20 {
		d := pdate(2027, 3, 1+i%15)
		createSchedule(t, q, allDayP(uuid.NewV7(), kim, cat, fmt.Sprintf("d-%02d", i), d, d))
		n++
	}
	for i := range 15 {
		s := x.Add(time.Duration(i%5-2) * 24 * time.Hour)
		createSchedule(t, q, timedRecurP(t, uuid.NewV7(), kim, cat, fmt.Sprintf("o-%02d", i), s, s.Add(time.Hour),
			tzSeoul, "DAILY", 0, noDate, time.Time{}, 0, 0))
		n++
	}

	// 기준 순서: 커서 없이 같은 키로 전체 정렬(LIMIT 없는 SQL). 키는 쿼리가 돌려준 sort_start/sort_end를 쓴다.
	orderBy := map[listSort]string{
		sortStartAsc:  "sort_start ASC, sort_end ASC NULLS LAST, id ASC",
		sortStartDesc: "sort_start DESC, sort_end ASC NULLS LAST, id ASC",
		sortEndAsc:    "sort_end ASC NULLS LAST, sort_start ASC, id ASC",
	}
	for _, s := range allSorts {
		t.Run(string(s), func(t *testing.T) {
			in := defaultInput([]uuid.UUID{cat}, tzSeoul)
			first := listPage(t, q, s, in, nil)
			if len(first) != 101 {
				t.Fatalf("첫 페이지 행 수 = %d, 기대 101(100건 + 다음 존재 표시)", len(first))
			}
			all, pages := listAll(t, q, s, in)
			if len(all) != n {
				t.Errorf("이어 붙인 행 수 = %d, 기대 %d(페이지 %v)", len(all), n, pages)
			}
			seen := map[uuid.UUID]bool{}
			for _, r := range all {
				if seen[r.ID] {
					t.Errorf("중복 행 %s(%s)", r.Title, r.ID)
				}
				seen[r.ID] = true
			}
			want := referenceOrder(t, pool, s, orderBy[s], tzSeoul, cat)
			if got := rowIDs(all); !slices.Equal(got, want) {
				t.Errorf("커서로 이어 읽은 순서가 전체 정렬과 다르다(첫 차이 %d번째)", firstDiff(got, want))
			}
			// 같은 조건으로 다시 열어도 같은 순서(AC-93).
			again, _ := listAll(t, q, s, in)
			if !slices.Equal(rowIDs(again), rowIDs(all)) {
				t.Error("같은 조건으로 다시 읽은 순서가 다르다")
			}
		})
	}
	_ = ctx
}

// referenceOrder는 정렬 키를 문서(8.2절) 식 그대로 계산해 LIMIT 없이 정렬한 ID 순서다.
func referenceOrder(t *testing.T, pool *pgxpool.Pool, s listSort, orderBy, tz string, cat uuid.UUID) []uuid.UUID {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
SELECT id FROM (
    SELECT s.id,
           CASE WHEN s.is_all_day THEN s.start_date::timestamp AT TIME ZONE $1 ELSE s.start_at END AS sort_start,
           CASE WHEN s.is_all_day THEN (s.range_end_date + 1)::timestamp AT TIME ZONE $1 ELSE s.range_end_at END AS sort_end
    FROM schedules s WHERE s.category_id = $2
) k ORDER BY `+orderBy, tz, cat)
	if err != nil {
		t.Fatalf("기준 순서(%s) 조회 실패: %v", s, err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		t.Fatalf("기준 순서(%s) 읽기 실패: %v", s, err)
	}
	return ids
}

func firstDiff(a, b []uuid.UUID) int {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

// ---------------------------------------------------------------------
// 범위·기간·진행 상태 필터(BR-26, BR-29, 데이터 모델 8.2절)
// ---------------------------------------------------------------------

// TestListQueries_CategoryArrayFilter는 category_ids가 권한 범위이자 카테고리 필터인지 본다(BR-18, BR-41, AC-41, AC-45).
// 배열에 없는 카테고리의 일정은 빠지고, 남의 카테고리라도 배열에 있으면 나온다(공유 범위는 백엔드가 넘긴다).
func TestListQueries_CategoryArrayFilter(t *testing.T) {
	pool, q := setup(t)
	kim := insertActiveMember(t, pool, "kim01")
	lee := insertActiveMember(t, pool, "lee01")
	ids := sortedIDs(8)
	kimDef := createDefault(t, q, kim, t0).ID
	kimWork := createCategory(t, q, ids[0], kim, "업무", t0).ID
	leeWork := createCategory(t, q, ids[1], lee, "업무", t0).ID
	leeHome := createCategory(t, q, ids[2], lee, "가정", t0).ID
	createSchedule(t, q, timedP(ids[3], kim, kimDef, "kim-기본", t0, t0.Add(time.Hour)))
	createSchedule(t, q, timedP(ids[4], kim, kimWork, "kim-업무", t0, t0.Add(time.Hour)))
	createSchedule(t, q, timedP(ids[5], lee, leeWork, "lee-업무", t0, t0.Add(time.Hour)))
	createSchedule(t, q, allDayP(ids[6], lee, leeHome, "lee-가정", pdate(2027, 3, 1), pdate(2027, 3, 1)))

	cases := []struct {
		name string
		cats []uuid.UUID
		want []string
	}{
		{"내 것 전부 + 공유 범위 lee-업무", []uuid.UUID{kimDef, kimWork, leeWork}, []string{"kim-기본", "kim-업무", "lee-업무"}},
		{"AC-41 공유받은 업무만", []uuid.UUID{leeWork}, []string{"lee-업무"}},
		{"AC-45 내 업무만", []uuid.UUID{kimWork}, []string{"kim-업무"}},
		{"빈 배열은 0건", []uuid.UUID{}, nil},
		{"없는 카테고리 ID는 0건", []uuid.UUID{uuid.NewV7()}, nil},
	}
	for _, c := range cases {
		for _, s := range allSorts {
			got := listPage(t, q, s, defaultInput(c.cats, tzSeoul), nil)
			eqTitleSet(t, c.name+" "+string(s), got, c.want...)
		}
	}
	// 캘린더 후보도 같은 범위다.
	got, err := q.ListCalendarScheduleCandidates(context.Background(), sqlc.ListCalendarScheduleCandidatesParams{
		CategoryIds: []uuid.UUID{kimWork, leeHome},
		PeriodStart: utc(2027, 2, 28, 15, 0), PeriodEnd: utc(2027, 3, 1, 15, 0),
		PeriodStartDate: pdate(2027, 3, 1), PeriodEndDate: pdate(2027, 3, 1),
	})
	if err != nil {
		t.Fatalf("ListCalendarScheduleCandidates 실패: %v", err)
	}
	eqScheduleTitles(t, "캘린더 후보 범위", got, "kim-업무", "lee-가정")
}

func eqScheduleTitles(t *testing.T, label string, got []sqlc.Schedule, want ...string) {
	t.Helper()
	g := make([]string, len(got))
	for i, s := range got {
		g[i] = s.Title
	}
	slices.Sort(g)
	w := slices.Clone(want)
	slices.Sort(w)
	if !slices.Equal(g, w) {
		t.Errorf("%s = %v, 기대 %v", label, g, w)
	}
}

// TestListQueries_BR29_PeriodOverlap은 기간 겹침 조건을 본다(BR-29, Q-40, Q-66, Q-86, 데이터 모델 8.2절).
// AC-43·AC-78 예시 값(서울 회원, 기간 2027-03-01~03-07 = [02-28 15:00Z, 03-07 15:00Z))과
// 반복 일정의 판정 구간(range_end) 경계를 넣는다.
func TestListQueries_BR29_PeriodOverlap(t *testing.T) {
	pool, q := setup(t)
	kim := insertActiveMember(t, pool, "kim01")
	cat := createDefault(t, q, kim, t0).ID
	seoul := mustLoc(t, tzSeoul)
	kst := func(m time.Month, d, h int) time.Time { return time.Date(2027, m, d, h, 0, 0, 0, seoul).UTC() }
	per := periodIn(seoul, pdate(2027, 3, 1), pdate(2027, 3, 7))
	if !per.qs.Equal(utc(2027, 2, 28, 15, 0)) || !per.qe.Equal(utc(2027, 3, 7, 15, 0)) {
		t.Fatalf("기간 해석 = [%v, %v)", per.qs, per.qe)
	}

	mk := []sqlc.CreateScheduleParams{
		// AC-43
		timedP(uuid.NewV7(), kim, cat, "P", kst(2, 28, 23), kst(3, 1, 0)), // 끝 = 조회 시작 → 제외
		timedP(uuid.NewV7(), kim, cat, "Q", kst(3, 7, 23), kst(3, 8, 1)),  // 포함
		timedP(uuid.NewV7(), kim, cat, "R", kst(3, 8, 0), kst(3, 8, 1)),   // 시작 = 조회 끝 → 제외
		allDayP(uuid.NewV7(), kim, cat, "S", pdate(2027, 3, 7), pdate(2027, 3, 7)),
		// AC-78 길이 0
		timedP(uuid.NewV7(), kim, cat, "U", kst(3, 1, 0), kst(3, 1, 0)), // 시각 = 조회 시작 → 포함
		timedP(uuid.NewV7(), kim, cat, "T", kst(3, 8, 0), kst(3, 8, 0)), // 시각 = 조회 끝 → 제외
		// 종일 경계
		allDayP(uuid.NewV7(), kim, cat, "S-before", pdate(2027, 2, 27), pdate(2027, 2, 28)), // 끝 날짜 < d1 → 제외
		allDayP(uuid.NewV7(), kim, cat, "S-span", pdate(2027, 2, 27), pdate(2027, 3, 1)),    // d1에 걸침 → 포함
		allDayP(uuid.NewV7(), kim, cat, "S-after", pdate(2027, 3, 8), pdate(2027, 3, 9)),    // 시작 > d2 → 제외
		// 반복: 판정 구간(range_end_at) 기준으로 넓게 거른다(range_end_at >= qs)
		timedRecurP(t, uuid.NewV7(), kim, cat, "RR-ends-before", kst(2, 20, 9), kst(2, 20, 10), tzSeoul, "DAILY", 0,
			pdate(2027, 2, 28), kst(2, 28, 10), 9, 0),
		timedRecurP(t, uuid.NewV7(), kim, cat, "RR-ends-at-qs", kst(2, 20, 23), kst(2, 21, 0), tzSeoul, "DAILY", 0,
			pdate(2027, 2, 28), kst(3, 1, 0), 9, 0),
		timedRecurP(t, uuid.NewV7(), kim, cat, "RR-first-ended", kst(2, 20, 9), kst(2, 20, 10), tzSeoul, "DAILY", 0,
			pdate(2027, 3, 3), kst(3, 3, 10), 12, 0), // 첫 회차는 기간 전이지만 판정 구간이 겹침 → 후보
		timedRecurP(t, uuid.NewV7(), kim, cat, "RR-open", kst(1, 4, 9), kst(1, 4, 10), tzSeoul, "WEEKLY", 2,
			noDate, time.Time{}, 0, 0), // 무기한 → 후보
		timedRecurP(t, uuid.NewV7(), kim, cat, "RR-starts-at-qe", kst(3, 8, 0), kst(3, 8, 1), tzSeoul, "WEEKLY", 2,
			noDate, time.Time{}, 0, 0), // 시작 = 조회 끝 → 제외
		allDayRecurP(uuid.NewV7(), kim, cat, "AR-ends-before", pdate(2027, 2, 20), pdate(2027, 2, 28), 9, 0),
		allDayRecurP(uuid.NewV7(), kim, cat, "AR-ends-d1", pdate(2027, 2, 20), pdate(2027, 3, 1), 10, 0),
		allDayRecurP(uuid.NewV7(), kim, cat, "AR-open", pdate(2027, 1, 1), noDate, 0, 0),
	}
	for _, p := range mk {
		createSchedule(t, q, p)
	}
	want := []string{"Q", "S", "U", "S-span", "RR-ends-at-qs", "RR-first-ended", "RR-open", "AR-ends-d1", "AR-open"}

	in := defaultInput([]uuid.UUID{cat}, tzSeoul)
	in.period = per
	for _, s := range allSorts {
		eqTitleSet(t, "목록 기간 "+string(s), listPage(t, q, s, in, nil), want...)
	}
	all := defaultInput([]uuid.UUID{cat}, tzSeoul)
	if n := len(listPage(t, q, sortStartAsc, all, nil)); n != len(mk) {
		t.Errorf("기간 없음(period_start NULL) 행 수 = %d, 기대 %d(전체)", n, len(mk))
	}

	t.Run("캘린더 후보: 같은 기간 조건", func(t *testing.T) {
		got, err := q.ListCalendarScheduleCandidates(context.Background(), sqlc.ListCalendarScheduleCandidatesParams{
			CategoryIds: []uuid.UUID{cat}, PeriodStart: per.qs, PeriodEnd: per.qe,
			PeriodStartDate: per.d1, PeriodEndDate: per.d2,
		})
		if err != nil {
			t.Fatalf("ListCalendarScheduleCandidates 실패: %v", err)
		}
		eqScheduleTitles(t, "캘린더 03-01~03-07", got, want...)
	})

	t.Run("AC-78 캘린더 일뷰 03-08에는 T(길이 0, 03-08 00:00)가 보임", func(t *testing.T) {
		day := periodIn(seoul, pdate(2027, 3, 8), pdate(2027, 3, 8))
		got, err := q.ListCalendarScheduleCandidates(context.Background(), sqlc.ListCalendarScheduleCandidatesParams{
			CategoryIds: []uuid.UUID{cat}, PeriodStart: day.qs, PeriodEnd: day.qe,
			PeriodStartDate: day.d1, PeriodEndDate: day.d2,
		})
		if err != nil {
			t.Fatalf("ListCalendarScheduleCandidates 실패: %v", err)
		}
		eqScheduleTitles(t, "캘린더 03-08", got,
			"Q", "R", "T", "S-after", "RR-open", "RR-starts-at-qe", "AR-open") // RR-first-ended는 03-03에 끝나 제외
	})
}

// TestListQueries_BR26_StatusFilter는 진행 상태 판정(BR-25, 반복 전체 BR-26)과 statuses 필터를 본다
// (AC-42, SC-41: 서울 회원, 현재 2027-03-03 12:00 KST = 03:00Z, 오늘 03-03). statuses NULL은 전체다.
func TestListQueries_BR26_StatusFilter(t *testing.T) {
	pool, q := setup(t)
	kim := insertActiveMember(t, pool, "kim01")
	cat := createDefault(t, q, kim, t0).ID
	seoul := mustLoc(t, tzSeoul)
	kst := func(m time.Month, d, h, mi int) time.Time { return time.Date(2027, m, d, h, mi, 0, 0, seoul).UTC() }

	ps := []sqlc.CreateScheduleParams{
		// SC-41 비타민 먹기: 03-01~03-03 매일 09:00~09:10, 1회차만 완료 → 기한 초과
		timedRecurP(t, uuid.NewV7(), kim, cat, "X-비타민", kst(3, 1, 9, 0), kst(3, 1, 9, 10), tzSeoul, "DAILY", 0,
			pdate(2027, 3, 3), kst(3, 3, 9, 10), 3, 1),
		// 오리엔테이션 과제: 02-22~02-26 매일, 모두 완료 → 완료
		timedRecurP(t, uuid.NewV7(), kim, cat, "Y-오리엔테이션", kst(2, 22, 9, 0), kst(2, 22, 10, 0), tzSeoul, "DAILY", 0,
			pdate(2027, 2, 26), kst(2, 26, 10, 0), 5, 5),
		// 헬스 PT: 무기한 월·수·금 → 진행 중
		timedRecurP(t, uuid.NewV7(), kim, cat, "Z-헬스", kst(3, 1, 7, 0), kst(3, 1, 8, 0), tzSeoul, "WEEKLY", 2|8|32,
			noDate, time.Time{}, 0, 2),
		// 단일
		timedP(uuid.NewV7(), kim, cat, "single-future", kst(3, 4, 9, 0), kst(3, 4, 10, 0)),
		timedP(uuid.NewV7(), kim, cat, "single-now", kst(3, 3, 11, 0), kst(3, 3, 13, 0)),
		timedP(uuid.NewV7(), kim, cat, "single-past", kst(3, 2, 9, 0), kst(3, 2, 10, 0)),
		allDayP(uuid.NewV7(), kim, cat, "allday-today", pdate(2027, 3, 3), pdate(2027, 3, 3)),
		allDayP(uuid.NewV7(), kim, cat, "allday-yesterday", pdate(2027, 3, 2), pdate(2027, 3, 2)),
		allDayP(uuid.NewV7(), kim, cat, "allday-tomorrow", pdate(2027, 3, 4), pdate(2027, 3, 4)),
		// 반복 종료일이 지나지 않았으면 모두 완료여도 진행 중(BR-26: 판정 구간이 끝난 뒤에만 완료)
		timedRecurP(t, uuid.NewV7(), kim, cat, "R-not-ended-all-done", kst(3, 1, 8, 0), kst(3, 1, 8, 30), tzSeoul, "DAILY", 0,
			pdate(2027, 3, 5), kst(3, 5, 8, 30), 5, 5),
	}
	done := timedP(uuid.NewV7(), kim, cat, "single-past-done", kst(3, 2, 9, 0), kst(3, 2, 10, 0))
	done.CompletedAt = tstz(kst(3, 2, 10, 0))
	ps = append(ps, done)
	for _, p := range ps {
		createSchedule(t, q, p)
	}

	in := defaultInput([]uuid.UUID{cat}, tzSeoul)
	in.now, in.today = kst(3, 3, 12, 0), pdate(2027, 3, 3)

	wantStatus := map[string]string{
		"X-비타민": "OVERDUE", "Y-오리엔테이션": "COMPLETED", "Z-헬스": "IN_PROGRESS",
		"single-future": "NOT_STARTED", "single-now": "IN_PROGRESS", "single-past": "OVERDUE",
		"allday-today": "IN_PROGRESS", "allday-yesterday": "OVERDUE", "allday-tomorrow": "NOT_STARTED",
		"R-not-ended-all-done": "IN_PROGRESS", "single-past-done": "COMPLETED",
	}
	all := listPage(t, q, sortStartAsc, in, nil)
	if len(all) != len(wantStatus) {
		t.Errorf("statuses NULL 행 수 = %d, 기대 %d", len(all), len(wantStatus))
	}
	for _, r := range all {
		if w := wantStatus[r.Title]; r.Status != w {
			t.Errorf("%s 진행 상태 = %s, 기대 %s", r.Title, r.Status, w)
		}
	}

	filter := func(sts ...string) []string {
		var out []string
		for title, st := range wantStatus {
			if slices.Contains(sts, st) {
				out = append(out, title)
			}
		}
		return out
	}
	for _, sts := range [][]string{{"OVERDUE"}, {"COMPLETED"}, {"IN_PROGRESS"}, {"NOT_STARTED"}, {"OVERDUE", "COMPLETED"}} {
		f := in
		f.statuses = sts
		for _, s := range allSorts {
			eqTitleSet(t, fmt.Sprintf("statuses %v %s", sts, s), listPage(t, q, s, f, nil), filter(sts...)...)
		}
	}
	// 판정 기준 시각은 매개변수다: 같은 데이터를 03-06 기준으로 보면 R-not-ended-all-done은 완료가 된다.
	later := in
	later.now, later.today, later.statuses = kst(3, 6, 12, 0), pdate(2027, 3, 6), []string{"COMPLETED"}
	eqTitleSet(t, "now=03-06 COMPLETED", listPage(t, q, sortStartAsc, later, nil),
		"Y-오리엔테이션", "R-not-ended-all-done", "single-past-done")
}

// ---------------------------------------------------------------------
// 캘린더 완료 기록·필터 선택지(데이터 모델 8.3절·8.4절)
// ---------------------------------------------------------------------

// TestCalendarQueries_CompletionsRange는 후보 반복 일정의 완료 기록을 [d1 - 1, d2 + 1] 범위로 읽고,
// category_ids 범위 밖 일정의 기록은 섞지 않는지 본다(데이터 모델 8.3절, BR-20).
func TestCalendarQueries_CompletionsRange(t *testing.T) {
	pool, q := setup(t)
	kim := insertActiveMember(t, pool, "kim01")
	lee := insertActiveMember(t, pool, "lee01")
	kimCat := createDefault(t, q, kim, t0).ID
	leeCat := createDefault(t, q, lee, t0).ID
	r := createSchedule(t, q, allDayRecurP(uuid.NewV7(), kim, kimCat, "R", pdate(2027, 3, 1), noDate, 0, 0))
	o := createSchedule(t, q, allDayRecurP(uuid.NewV7(), lee, leeCat, "O", pdate(2027, 3, 1), noDate, 0, 0))
	for _, d := range []int{1, 2, 3, 9, 10, 11} {
		completeOccurrence(t, q, r.ID, kim, pdate(2027, 3, d), t0)
		completeOccurrence(t, q, o.ID, lee, pdate(2027, 3, d), t0)
	}

	got, err := q.ListCalendarScheduleCompletions(context.Background(), sqlc.ListCalendarScheduleCompletionsParams{
		ScheduleIds: []uuid.UUID{r.ID, o.ID}, PeriodStartDate: pdate(2027, 3, 3), PeriodEndDate: pdate(2027, 3, 9),
		CategoryIds: []uuid.UUID{kimCat},
	})
	if err != nil {
		t.Fatalf("ListCalendarScheduleCompletions 실패: %v", err)
	}
	var gotDays []int
	for _, c := range got {
		if c.ScheduleID != r.ID {
			t.Errorf("범위 밖 일정 %s의 기록이 섞였다", c.ScheduleID)
			continue
		}
		gotDays = append(gotDays, c.OccurrenceDate.Time.Day())
	}
	// [03-03 - 1, 03-09 + 1] = [03-02, 03-10]
	if want := []int{2, 3, 9, 10}; !slices.Equal(gotDays, want) {
		t.Errorf("완료 기록 일자 = %v, 기대 %v", gotDays, want)
	}

	// 공유 범위로 lee의 카테고리를 넘기면 lee 일정의 기록도 읽는다.
	got, err = q.ListCalendarScheduleCompletions(context.Background(), sqlc.ListCalendarScheduleCompletionsParams{
		ScheduleIds: []uuid.UUID{o.ID}, PeriodStartDate: pdate(2027, 3, 3), PeriodEndDate: pdate(2027, 3, 9),
		CategoryIds: []uuid.UUID{kimCat, leeCat},
	})
	if err != nil {
		t.Fatalf("ListCalendarScheduleCompletions(공유) 실패: %v", err)
	}
	if len(got) != 4 {
		t.Errorf("공유 범위 일정의 기록 수 = %d, 기대 4", len(got))
	}
}

// TestFilterOptionQueries_OwnAndScopeCategories는 카테고리 필터 선택지(EP-51, BR-18, 데이터 모델 8.4절)를 본다:
// 내 카테고리('기본' 먼저, 만든 순서)와 백엔드가 넘긴 범위 카테고리 ID(없는 ID는 빠짐).
func TestFilterOptionQueries_OwnAndScopeCategories(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	kim := insertActiveMember(t, pool, "kim01")
	lee := insertActiveMember(t, pool, "lee01")
	ids := sortedIDs(4)
	kimWork := createCategory(t, q, ids[0], kim, "업무", t0).ID
	kimDef := createDefault(t, q, kim, t0.Add(time.Minute)).ID
	kimHome := createCategory(t, q, ids[1], kim, "가정", t0.Add(2*time.Minute)).ID
	leeWork := createCategory(t, q, ids[2], lee, "업무", t0).ID
	leeDef := createDefault(t, q, lee, t0).ID

	own, err := q.ListOwnerCategoryOptions(ctx, kim)
	if err != nil {
		t.Fatalf("ListOwnerCategoryOptions 실패: %v", err)
	}
	var ownIDs []uuid.UUID
	for _, c := range own {
		ownIDs = append(ownIDs, c.ID)
		if c.OwnerID != kim {
			t.Errorf("내 선택지에 남의 카테고리 %s", c.ID)
		}
	}
	if want := []uuid.UUID{kimDef, kimWork, kimHome}; !slices.Equal(ownIDs, want) {
		t.Errorf("내 카테고리 선택지 순서 = %v, 기대 %v('기본' 먼저, 만든 순서)", ownIDs, want)
	}

	scope, err := q.ListCategoryOptionsByIDs(ctx, []uuid.UUID{leeWork, ids[3]})
	if err != nil {
		t.Fatalf("ListCategoryOptionsByIDs 실패: %v", err)
	}
	if len(scope) != 1 || scope[0].ID != leeWork || scope[0].OwnerID != lee || scope[0].Name != "업무" {
		t.Errorf("범위 카테고리 선택지 = %+v, 기대 lee의 업무 1건(없는 ID는 빠짐)", scope)
	}
	for _, c := range scope {
		if c.ID == leeDef {
			t.Error("넘기지 않은 카테고리가 선택지에 있다")
		}
	}
}

// ---------------------------------------------------------------------
// 실행 계획(데이터 모델 8.5절·8.6절, DB-08 완료 조건)
// ---------------------------------------------------------------------

// captureDB는 sqlc가 보내는 SQL과 인자를 가로채고 실행하지 않는다(생성 코드의 비공개 SQL 상수를 그대로 쓰기 위함).
type captureDB struct {
	sql  string
	args []any
}

var errCaptured = errors.New("captured")

func (c *captureDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errCaptured
}

func (c *captureDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	c.sql, c.args = sql, args
	return nil, errCaptured
}

func (c *captureDB) QueryRow(context.Context, string, ...any) pgx.Row { return nil }

func captureList(t *testing.T, s listSort, in listInput) (string, []any) {
	t.Helper()
	c := &captureDB{}
	if _, err := callList(sqlc.New(c), s, in, nil); !errors.Is(err, errCaptured) {
		t.Fatalf("SQL 가로채기 실패: %v", err)
	}
	return c.sql, c.args
}

// TestListQuery_ERD85_UsesCategoryStartIndex는 데이터 모델 8.6절 기준 데이터량(회원당 일정 5,000건, 카테고리 50개)을
// 회원 10명분 넣고 ANALYZE한 뒤, 목록 쿼리(생성 코드의 SQL, 매개변수 바인딩)의 실행 계획에
// ix_schedules_category_start가 있는지 본다(DB-08 완료 조건, 8.5절). enable_seqscan 등 계획 설정은 바꾸지 않는다.
// 보는 회원의 내 카테고리 50개 + 공유 범위 10개를 넘긴다.
func TestListQuery_ERD85_UsesCategoryStartIndex(t *testing.T) {
	pool, q := setup(t)
	ctx := context.Background()
	const members, catsPer, perCat = 10, 50, 100 // 회원당 5,000건, 전체 50,000건
	var owners []uuid.UUID
	for i := range members {
		owners = append(owners, insertActiveMember(t, pool, fmt.Sprintf("bulk%02d", i)))
	}
	_ = q
	_, err := pool.Exec(ctx, `
INSERT INTO categories (id, owner_id, name, is_default, created_at, updated_at)
SELECT uuidv7(), o, 'c' || g, false, $2, $2
FROM unnest($1::uuid[]) AS o, generate_series(1, $3) AS g`, owners, t0, catsPer)
	if err != nil {
		t.Fatalf("카테고리 대량 삽입 실패: %v", err)
	}
	// 시각 일정(단일) 80%, 종일 10%, 무기한 매일 반복(시각) 10%. 시작은 2026-01-01부터 몇 시간 간격.
	_, err = pool.Exec(ctx, `
INSERT INTO schedules (id, owner_id, category_id, title, is_all_day, start_at, end_at, start_date, end_date,
                       recurrence_frequency, is_recurring, input_local_start, input_local_end, input_time_zone, base_time_zone,
                       matched_completion_count, created_at, updated_at)
SELECT uuidv7(), c.owner_id, c.id, 's' || g,
       g % 10 = 0,
       CASE WHEN g % 10 <> 0 THEN $1::timestamptz + (g * interval '7 hours') END,
       CASE WHEN g % 10 <> 0 THEN $1::timestamptz + (g * interval '7 hours') + interval '1 hour' END,
       CASE WHEN g % 10 = 0 THEN date '2026-01-01' + g END,
       CASE WHEN g % 10 = 0 THEN date '2026-01-01' + g END,
       CASE WHEN g % 10 = 5 THEN 'DAILY' END,
       g % 10 = 5,
       CASE WHEN g % 10 = 5 THEN timestamp '2026-01-01 09:00' END,
       CASE WHEN g % 10 = 5 THEN timestamp '2026-01-01 10:00' END,
       CASE WHEN g % 10 = 5 THEN 'Asia/Seoul' END,
       CASE WHEN g % 10 = 5 THEN 'Asia/Seoul' END,
       CASE WHEN g % 10 = 5 THEN 0 END,
       $2, $2
FROM categories c, generate_series(1, $3) AS g`, utc(2026, 1, 1, 0, 0), t0, perCat)
	if err != nil {
		t.Fatalf("일정 대량 삽입 실패: %v", err)
	}
	if _, err := pool.Exec(ctx, `ANALYZE categories; ANALYZE schedules`); err != nil {
		t.Fatalf("ANALYZE 실패: %v", err)
	}

	rows, err := pool.Query(ctx, `
(SELECT id FROM categories WHERE owner_id = $1 ORDER BY id)
UNION ALL
(SELECT id FROM categories WHERE owner_id = $2 ORDER BY id LIMIT 10)`, owners[0], owners[1])
	if err != nil {
		t.Fatalf("카테고리 조회 실패: %v", err)
	}
	cats, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(cats) != catsPer+10 {
		t.Fatalf("카테고리 %d개(%v), 기대 %d", len(cats), err, catsPer+10)
	}

	seoul := mustLoc(t, tzSeoul)
	inputs := map[string]listInput{"기간 없음": defaultInput(cats, tzSeoul)}
	withPeriod := defaultInput(cats, tzSeoul)
	withPeriod.period = periodIn(seoul, pdate(2026, 3, 1), pdate(2026, 3, 31))
	inputs["기간 2026-03"] = withPeriod

	for name, in := range inputs {
		for _, s := range allSorts {
			t.Run(name+" "+string(s), func(t *testing.T) {
				sql, args := captureList(t, s, in)
				plan := explain(t, pool, sql, args)
				if !strings.Contains(plan, "ix_schedules_category_start") {
					t.Errorf("실행 계획에 ix_schedules_category_start가 없다(데이터 모델 8.5절):\n%s", plan)
				}
				// 실제 실행도 101행 이하로 끝난다.
				if n := len(listPage(t, sqlc.New(pool), s, in, nil)); n != 101 {
					t.Errorf("행 수 = %d, 기대 101", n)
				}
			})
		}
	}

	t.Run("캘린더 후보", func(t *testing.T) {
		c := &captureDB{}
		p := periodIn(seoul, pdate(2026, 3, 1), pdate(2026, 3, 31))
		_, err := sqlc.New(c).ListCalendarScheduleCandidates(ctx, sqlc.ListCalendarScheduleCandidatesParams{
			CategoryIds: cats, PeriodStart: p.qs, PeriodEnd: p.qe, PeriodStartDate: p.d1, PeriodEndDate: p.d2,
		})
		if !errors.Is(err, errCaptured) {
			t.Fatalf("SQL 가로채기 실패: %v", err)
		}
		if plan := explain(t, pool, c.sql, c.args); !strings.Contains(plan, "ix_schedules_category_start") {
			t.Errorf("캘린더 후보 실행 계획에 ix_schedules_category_start가 없다:\n%s", plan)
		}
	})
}

func explain(t *testing.T, pool *pgxpool.Pool, sql string, args []any) string {
	t.Helper()
	rows, err := pool.Query(context.Background(), "EXPLAIN "+sql, args...)
	if err != nil {
		t.Fatalf("EXPLAIN 실패: %v", err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("EXPLAIN 읽기 실패: %v", err)
	}
	return strings.Join(lines, "\n")
}
