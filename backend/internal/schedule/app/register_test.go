// 일정 등록과 등록 검증 전용(BE-26) 단위 시험. 가짜 포트로 도메인 규칙과 호출 순서를 확인한다.
// 기대 동작은 UC-08, FR-20, FR-21, BR-11, BR-12, BR-21, BR-22, BR-27, BR-28, BR-61, Q-70, Q-111, Q-112, Q-206, Q-217,
// API 설계 EP-41·EP-42, PRD AC-18, AC-19, AC-21~AC-23, AC-87, AC-88에서 옮겼다.
// 시간대는 time.Local이 아니라 이름(America/New_York, Asia/Seoul)으로 읽는다.
package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

const (
	zoneNY    = "America/New_York"
	zoneSeoul = "Asia/Seoul"
)

var regNow = time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)

// regTx는 fn을 그대로 실행하고 호출 수를 센다.
type regTx struct {
	n   int
	err error
}

func (r *regTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	r.n++
	if r.err != nil {
		return r.err
	}
	return fn(ctx)
}

// regOwners는 회원 시간대 포트의 가짜다. nilLoc이면 (nil, nil)을 돌려준다(프로그래밍 오류 경로).
type regOwners struct {
	loc    *time.Location
	err    error
	nilLoc bool
}

func (o regOwners) TimeZone(context.Context, uuid.UUID) (string, error) { return o.loc.String(), o.err }

func (o regOwners) Location(context.Context, uuid.UUID) (*time.Location, error) {
	if o.nilLoc {
		return nil, nil
	}
	return o.loc, o.err
}

func (regOwners) DisplayNames(context.Context, []uuid.UUID) (map[uuid.UUID]app.MemberName, error) {
	return nil, nil
}

// regCats는 등록이 쓰는 카테고리 메서드만 구현한다. 나머지는 내장 인터페이스라 호출되면 패닉한다.
type regCats struct {
	app.Categories
	rows      []domain.Category
	defaultE  error
	lockE     error
	byIDE     error
	lockCalls int
	byIDCalls int
}

func (c *regCats) DefaultByOwner(_ context.Context, owner uuid.UUID) (domain.Category, error) {
	if c.defaultE != nil {
		return domain.Category{}, c.defaultE
	}
	for _, r := range c.rows {
		if r.OwnerID == owner && r.IsDefault {
			return r, nil
		}
	}
	return domain.Category{}, app.ErrNotFound
}

func (c *regCats) ByID(_ context.Context, owner, id uuid.UUID) (domain.Category, error) {
	c.byIDCalls++
	if c.byIDE != nil {
		return domain.Category{}, c.byIDE
	}
	for _, r := range c.rows {
		if r.OwnerID == owner && r.ID == id {
			return r, nil
		}
	}
	return domain.Category{}, app.ErrNotFound
}

func (c *regCats) LockShared(_ context.Context, owner uuid.UUID, ids []uuid.UUID) ([]domain.Category, error) {
	c.lockCalls++
	if c.lockE != nil {
		return nil, c.lockE
	}
	var out []domain.Category
	for _, r := range c.rows {
		if r.OwnerID == owner && len(ids) == 1 && r.ID == ids[0] {
			out = append(out, r)
		}
	}
	return out, nil
}

// regSchedules는 Create만 구현한다. 저장하려던 일정을 기록하고 그대로 돌려준다.
type regSchedules struct {
	app.Schedules
	created []domain.Schedule
	err     error
}

func (s *regSchedules) Create(_ context.Context, sc domain.Schedule) (domain.Schedule, error) {
	if s.err != nil {
		return domain.Schedule{}, s.err
	}
	s.created = append(s.created, sc)
	return sc, nil
}

type regEnv struct {
	svc    *app.ScheduleService
	tx     *regTx
	owners *regOwners
	cats   *regCats
	sch    *regSchedules
	owner  uuid.UUID
	def    domain.Category
	work   domain.Category
	theirs domain.Category
}

func regCat(t *testing.T, owner uuid.UUID, name string, isDefault bool) domain.Category {
	t.Helper()
	n, err := domain.NewCategoryName(name)
	if err != nil {
		t.Fatal(err)
	}
	return domain.Category{ID: uuid.NewV7(), OwnerID: owner, Name: n, IsDefault: isDefault, CreatedAt: regNow, UpdatedAt: regNow}
}

func newRegEnv(t *testing.T, zone string, now time.Time) *regEnv {
	t.Helper()
	loc, err := localtime.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	e := &regEnv{owner: uuid.NewV7(), tx: &regTx{}, sch: &regSchedules{}, owners: &regOwners{loc: loc}}
	other := uuid.NewV7()
	e.def = regCat(t, e.owner, "기본", true)
	e.work = regCat(t, e.owner, "Work", false)
	e.theirs = regCat(t, other, "Theirs", false)
	e.cats = &regCats{rows: []domain.Category{e.def, e.work, e.theirs, regCat(t, other, "기본", true)}}
	e.svc = app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: e.sch, Categories: e.cats, Owners: e.owners, Clock: fixedClock{now},
	})
	return e
}

func single(title, sd, st, ed, et string) app.ScheduleInput {
	return app.ScheduleInput{Title: title, Period: domain.PeriodInput{StartDate: sd, StartTime: st, EndDate: ed, EndTime: et}}
}

func recurring(in app.ScheduleInput, freq string, weekdays []string, until string) app.ScheduleInput {
	end := domain.RecurrenceInput{Frequency: freq, Weekdays: weekdays, EndType: "NONE"}
	if until != "" {
		end.EndType, end.UntilDate = "UNTIL_DATE", until
	}
	in.Recurrence = &end
	return in
}

// regFieldCodes는 errors.Join으로 묶인 필드 오류를 field → code 목록으로 푼다.
func regFieldCodes(t *testing.T, err error) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	var walk func(error)
	walk = func(e error) {
		if j, ok := e.(interface{ Unwrap() []error }); ok {
			for _, x := range j.Unwrap() {
				walk(x)
			}
			return
		}
		var fe fieldErr
		if !errors.As(e, &fe) {
			t.Fatalf("필드 오류가 아니다: %v", e)
		}
		out[fe.Field()] = append(out[fe.Field()], fe.Code())
	}
	if err == nil {
		t.Fatal("오류가 있어야 한다")
	}
	walk(err)
	return out
}

func requireOnlyField(t *testing.T, err error, field, code string) {
	t.Helper()
	got := regFieldCodes(t, err)
	if len(got) != 1 || len(got[field]) != 1 || got[field][0] != code {
		t.Fatalf("필드 오류 = %v, want %s/%s 하나", got, field, code)
	}
}

func sv(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func utc(y int, m time.Month, d, h, mi int) time.Time {
	return time.Date(y, m, d, h, mi, 0, 0, time.UTC)
}

func TestRegisterSchedule_AC18_BR11_BR21_DefaultCategoryAndLengths(t *testing.T) {
	ctx := context.Background()
	t.Run("제목 100자, 메모 1000자는 카테고리 없이 기본에 저장된다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		in := single(strings.Repeat("가", 100), "2027-03-01", "10:00", "2027-03-01", "11:00")
		in.Memo = strings.Repeat("나", 1000)
		v, err := e.svc.RegisterSchedule(ctx, e.owner, in)
		if err != nil {
			t.Fatal(err)
		}
		if len(e.sch.created) != 1 || e.sch.created[0].CategoryID != e.def.ID || e.sch.created[0].OwnerID != e.owner {
			t.Fatalf("저장 = %+v, want 기본 카테고리 %s", e.sch.created, e.def.ID)
		}
		if v.Category.ID != e.def.ID || v.Category.Name != "기본" || v.Category.Initial != "기" || v.Access != "OWNER" || v.Owner != nil {
			t.Errorf("view = %+v", v)
		}
		if len([]rune(v.Title)) != 100 || v.Memo == nil || len([]rune(*v.Memo)) != 1000 {
			t.Errorf("제목·메모 길이가 보존되지 않았다")
		}
		if e.cats.lockCalls != 0 {
			t.Error("카테고리 미지정이면 잠금을 걸지 않는다")
		}
	})
	for _, tc := range []struct {
		name  string
		title string
		memo  string
		field string
		code  string
	}{
		{"제목 101자", strings.Repeat("가", 101), "", "title", "LENGTH_OUT_OF_RANGE"},
		{"메모 1001자", "제목", strings.Repeat("나", 1001), "memo", "LENGTH_OUT_OF_RANGE"},
		{"제목 공백만", "   \t ", "", "title", "REQUIRED"},
		{"제목 빈 문자열", "", "", "title", "REQUIRED"},
	} {
		t.Run(tc.name+"은 필드 오류이고 저장하지 않는다", func(t *testing.T) {
			e := newRegEnv(t, zoneSeoul, regNow)
			in := single(tc.title, "2027-03-01", "10:00", "2027-03-01", "11:00")
			in.Memo = tc.memo
			_, err := e.svc.RegisterSchedule(ctx, e.owner, in)
			requireOnlyField(t, err, tc.field, tc.code)
			if len(e.sch.created) != 0 {
				t.Error("검증 실패인데 저장했다")
			}
		})
	}
	t.Run("제목 앞뒤 공백은 제거되어 저장된다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		v, err := e.svc.RegisterSchedule(ctx, e.owner, single("  회의  ", "2027-03-01", "10:00", "2027-03-01", "11:00"))
		if err != nil || v.Title != "회의" || v.Memo != nil {
			t.Fatalf("v = %+v, err = %v", v, err)
		}
	})
	t.Run("여러 필드 오류를 한 번에 돌려준다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		in := single(" ", "2027-03-02", "10:00", "2027-03-01", "10:00")
		in.Memo = strings.Repeat("나", 1001)
		_, err := e.svc.RegisterSchedule(ctx, e.owner, in)
		got := regFieldCodes(t, err)
		if got["title"][0] != "REQUIRED" || got["memo"][0] != "LENGTH_OUT_OF_RANGE" || got["period"][0] != "START_AFTER_END" {
			t.Errorf("오류 = %v", got)
		}
	})
}

func TestRegisterSchedule_BR12_Q94_ForeignOrMissingCategoryIsUnknownCategory(t *testing.T) {
	ctx := context.Background()
	in := single("회의", "2027-03-01", "10:00", "2027-03-01", "11:00")
	t.Run("내 카테고리는 그 카테고리에 저장되고 FOR SHARE로 잠근다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		in.CategoryID = &e.work.ID
		v, err := e.svc.RegisterSchedule(ctx, e.owner, in)
		if err != nil {
			t.Fatal(err)
		}
		if e.sch.created[0].CategoryID != e.work.ID || v.Category.Name != "Work" || v.Category.Initial != "W" || e.cats.lockCalls != 1 {
			t.Errorf("category = %+v, lock = %d", v.Category, e.cats.lockCalls)
		}
	})
	for name, id := range map[string]func(e *regEnv) uuid.UUID{
		"남의 카테고리": func(e *regEnv) uuid.UUID { return e.theirs.ID },
		"없는 카테고리": func(*regEnv) uuid.UUID { return uuid.NewV7() },
	} {
		t.Run(name+"는 같은 UNKNOWN_CATEGORY 필드 오류다", func(t *testing.T) {
			e := newRegEnv(t, zoneSeoul, regNow)
			cid := id(e)
			in.CategoryID = &cid
			_, err := e.svc.RegisterSchedule(ctx, e.owner, in)
			requireOnlyField(t, err, "categoryId", "UNKNOWN_CATEGORY")
			if len(e.sch.created) != 0 {
				t.Error("저장하면 안 된다")
			}
		})
	}
	t.Run("다른 필드 오류와 함께 모두 돌려준다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		cid := e.theirs.ID
		bad := single(" ", "2027-03-01", "10:00", "2027-03-01", "11:00")
		bad.CategoryID = &cid
		_, err := e.svc.RegisterSchedule(ctx, e.owner, bad)
		got := regFieldCodes(t, err)
		if got["title"][0] != "REQUIRED" || got["categoryId"][0] != "UNKNOWN_CATEGORY" {
			t.Errorf("오류 = %v", got)
		}
	})
}

func TestRegisterSchedule_AC87_BR61_Q111_NonexistentStartIsShiftedAndStoredInUTC(t *testing.T) {
	ctx := context.Background()
	t.Run("02:30~04:00은 03:30~04:00으로 저장된다", func(t *testing.T) {
		e := newRegEnv(t, zoneNY, regNow)
		v, err := e.svc.RegisterSchedule(ctx, e.owner, single("점검", "2027-03-14", "02:30", "2027-03-14", "04:00"))
		if err != nil {
			t.Fatal(err)
		}
		s := e.sch.created[0]
		if !s.Period.StartAt.Equal(utc(2027, 3, 14, 7, 30)) || !s.Period.EndAt.Equal(utc(2027, 3, 14, 8, 0)) {
			t.Errorf("저장 UTC = %v ~ %v", s.Period.StartAt, s.Period.EndAt)
		}
		if sv(v.Period.Start) != "2027-03-14T03:30:00-04:00" || sv(v.Period.End) != "2027-03-14T04:00:00-04:00" {
			t.Errorf("응답 기간 = %s ~ %s", sv(v.Period.Start), sv(v.Period.End))
		}
	})
	t.Run("02:30~03:30은 길이 0(03:30~03:30)으로 저장된다", func(t *testing.T) {
		e := newRegEnv(t, zoneNY, regNow)
		v, err := e.svc.RegisterSchedule(ctx, e.owner, single("점검", "2027-03-14", "02:30", "2027-03-14", "03:30"))
		if err != nil {
			t.Fatal(err)
		}
		if sv(v.Period.Start) != "2027-03-14T03:30:00-04:00" || sv(v.Period.End) != "2027-03-14T03:30:00-04:00" {
			t.Errorf("응답 기간 = %s ~ %s", sv(v.Period.Start), sv(v.Period.End))
		}
	})
	t.Run("02:30~03:15는 정한 시작이 종료보다 늦어 거부된다", func(t *testing.T) {
		e := newRegEnv(t, zoneNY, regNow)
		_, err := e.svc.RegisterSchedule(ctx, e.owner, single("점검", "2027-03-14", "02:30", "2027-03-14", "03:15"))
		fe := requireFieldErr(t, err, "period", "START_AFTER_END")
		if fe.Params()["resolvedStart"] != "2027-03-14T03:30:00-04:00" || fe.Params()["resolvedEnd"] != "2027-03-14T03:15:00-04:00" {
			t.Errorf("params = %v", fe.Params())
		}
		if len(e.sch.created) != 0 {
			t.Error("거부된 일정을 저장했다")
		}
	})
}

func TestValidateRegistration_AC87_Q112_Q206_NoSaveAndShowsResolvedStart(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name       string
		endTime    string
		wantValid  bool
		wantEnd    string
		wantErrors int
	}{
		{"02:30~04:00", "04:00", true, "2027-03-14T04:00:00-04:00", 0},
		{"02:30~03:30은 길이 0", "03:30", true, "2027-03-14T03:30:00-04:00", 0},
		{"02:30~03:15는 거부", "03:15", false, "2027-03-14T03:15:00-04:00", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newRegEnv(t, zoneNY, regNow)
			res, err := e.svc.ValidateRegistration(ctx, e.owner, single("점검", "2027-03-14", "02:30", "2027-03-14", tc.endTime))
			if err != nil {
				t.Fatal(err)
			}
			if res.Valid != tc.wantValid || len(res.Errors) != tc.wantErrors || res.ClearedCompletionCount != 0 {
				t.Errorf("res = %+v", res)
			}
			if res.ResolvedPeriod == nil || res.ResolvedPeriod.AllDay ||
				sv(res.ResolvedPeriod.Start) != "2027-03-14T03:30:00-04:00" || sv(res.ResolvedPeriod.End) != tc.wantEnd ||
				res.ResolvedPeriod.StartDate != nil || res.ResolvedPeriod.EndDate != nil {
				t.Errorf("resolvedPeriod = %+v", res.ResolvedPeriod)
			}
			if len(res.DstAdjustments) != 1 || res.DstAdjustments[0] != (app.DstAdjustment{
				Field: "period.startTime", LocalDateTime: "2027-03-14T02:30", Resolved: "2027-03-14T03:30:00-04:00",
				Reason: "NONEXISTENT_LOCAL_TIME",
			}) {
				t.Errorf("dstAdjustments = %+v", res.DstAdjustments)
			}
			if len(e.sch.created) != 0 {
				t.Error("검증 전용은 저장하지 않는다")
			}
			if e.tx.n != 1 {
				t.Errorf("InTx = %d, want 1", e.tx.n)
			}
		})
	}
	t.Run("START_AFTER_END 오류가 params를 가진다", func(t *testing.T) {
		e := newRegEnv(t, zoneNY, regNow)
		res, _ := e.svc.ValidateRegistration(ctx, e.owner, single("점검", "2027-03-14", "02:30", "2027-03-14", "03:15"))
		er := res.Errors[0]
		if er.Field != "period" || er.Code != "START_AFTER_END" ||
			er.Params["resolvedStart"] != "2027-03-14T03:30:00-04:00" || er.Params["resolvedEnd"] != "2027-03-14T03:15:00-04:00" {
			t.Errorf("errors[0] = %+v", er)
		}
	})
	t.Run("안내 없는 입력은 빈 목록이다(nil 아님)", func(t *testing.T) {
		e := newRegEnv(t, zoneNY, regNow)
		res, err := e.svc.ValidateRegistration(ctx, e.owner, single("점검", "2027-03-15", "02:30", "2027-03-15", "03:30"))
		if err != nil || !res.Valid || res.DstAdjustments == nil || len(res.DstAdjustments) != 0 || res.Errors == nil || len(res.Errors) != 0 {
			t.Errorf("res = %+v, err = %v", res, err)
		}
	})
	t.Run("종료가 없는 시각이면 종료 안내도 낸다", func(t *testing.T) {
		e := newRegEnv(t, zoneNY, regNow)
		res, _ := e.svc.ValidateRegistration(ctx, e.owner, single("점검", "2027-03-13", "23:00", "2027-03-14", "02:30"))
		if len(res.DstAdjustments) != 1 || res.DstAdjustments[0].Field != "period.endTime" ||
			res.DstAdjustments[0].Reason != "NONEXISTENT_LOCAL_TIME" || res.DstAdjustments[0].LocalDateTime != "2027-03-14T02:30" ||
			res.DstAdjustments[0].Resolved != "2027-03-14T03:30:00-04:00" {
			t.Errorf("dstAdjustments = %+v", res.DstAdjustments)
		}
	})
}

func TestRegisterSchedule_AC88_Q111_Q112_RecurringFirstOccurrenceShiftedAndInputBaseStored(t *testing.T) {
	ctx := context.Background()
	in := recurring(single("매일 점검", "2027-03-14", "02:30", "2027-03-14", "03:15"), "DAILY", nil, "")
	t.Run("등록: 첫 회차 03:30~04:15, 입력 기준 일시 저장, 1건만 저장(BR-27)", func(t *testing.T) {
		e := newRegEnv(t, zoneNY, regNow)
		v, err := e.svc.RegisterSchedule(ctx, e.owner, in)
		if err != nil {
			t.Fatal(err)
		}
		if len(e.sch.created) != 1 {
			t.Fatalf("저장 건수 = %d, want 1", len(e.sch.created))
		}
		s := e.sch.created[0]
		if s.Period.InputStart.String() != "2027-03-14T02:30" || s.Period.InputEnd.String() != "2027-03-14T03:15" ||
			s.Period.InputTimeZone != zoneNY || s.Derived.BaseTimeZone != zoneNY {
			t.Errorf("입력 기준 일시 = %v ~ %v (%s), 계산 시간대 %s", s.Period.InputStart, s.Period.InputEnd, s.Period.InputTimeZone, s.Derived.BaseTimeZone)
		}
		if !s.Period.StartAt.Equal(utc(2027, 3, 14, 7, 30)) || !s.Period.EndAt.Equal(utc(2027, 3, 14, 8, 15)) {
			t.Errorf("첫 회차 UTC = %v ~ %v", s.Period.StartAt, s.Period.EndAt)
		}
		if sv(v.Period.Start) != "2027-03-14T03:30:00-04:00" || sv(v.Period.End) != "2027-03-14T04:15:00-04:00" {
			t.Errorf("period = %s ~ %s", sv(v.Period.Start), sv(v.Period.End))
		}
		o := v.Occurrence
		if o == nil || o.OccurrenceStartDate != "2027-03-14" || sv(o.Period.Start) != "2027-03-14T03:30:00-04:00" ||
			sv(o.Period.End) != "2027-03-14T04:15:00-04:00" || o.PreviousOccurrenceStartDate != nil || sv(o.NextOccurrenceStartDate) != "2027-03-15" {
			t.Errorf("occurrence = %+v", o)
		}
		if v.Recurrence == nil || v.Recurrence.Frequency != "DAILY" || v.Recurrence.Weekdays == nil || len(v.Recurrence.Weekdays) != 0 ||
			v.Recurrence.End.Type != "NONE" || v.Recurrence.End.UntilDate != nil {
			t.Errorf("recurrence = %+v", v.Recurrence)
		}
		if v.ProgressStatus != "NOT_STARTED" || v.Completed {
			t.Errorf("progress = %s, completed = %v", v.ProgressStatus, v.Completed)
		}
	})
	t.Run("검증 전용: 시작과 종료(SHIFTED_WITH_START) 안내 2건, valid", func(t *testing.T) {
		e := newRegEnv(t, zoneNY, regNow)
		res, err := e.svc.ValidateRegistration(ctx, e.owner, in)
		if err != nil {
			t.Fatal(err)
		}
		want := []app.DstAdjustment{
			{Field: "period.startTime", LocalDateTime: "2027-03-14T02:30", Resolved: "2027-03-14T03:30:00-04:00", Reason: "NONEXISTENT_LOCAL_TIME"},
			{Field: "period.endTime", LocalDateTime: "2027-03-14T03:15", Resolved: "2027-03-14T04:15:00-04:00", Reason: "SHIFTED_WITH_START"},
		}
		if !res.Valid || len(res.DstAdjustments) != 2 || res.DstAdjustments[0] != want[0] || res.DstAdjustments[1] != want[1] {
			t.Errorf("res = %+v", res)
		}
		if sv(res.ResolvedPeriod.Start) != "2027-03-14T03:30:00-04:00" || sv(res.ResolvedPeriod.End) != "2027-03-14T04:15:00-04:00" {
			t.Errorf("resolvedPeriod = %+v", res.ResolvedPeriod)
		}
		if len(e.sch.created) != 0 {
			t.Error("저장하면 안 된다")
		}
	})
	t.Run("03-15부터 회차는 02:30~03:15이다", func(t *testing.T) {
		e := newRegEnv(t, zoneNY, utc(2027, 3, 15, 12, 0)) // 03-15 08:00 EDT, 오늘은 03-15
		v, err := e.svc.RegisterSchedule(ctx, e.owner, in)
		if err != nil {
			t.Fatal(err)
		}
		o := v.Occurrence
		if o == nil || o.OccurrenceStartDate != "2027-03-15" || sv(o.Period.Start) != "2027-03-15T02:30:00-04:00" ||
			sv(o.Period.End) != "2027-03-15T03:15:00-04:00" || sv(o.PreviousOccurrenceStartDate) != "2027-03-14" || sv(o.NextOccurrenceStartDate) != "2027-03-16" {
			t.Errorf("occurrence = %+v", o)
		}
		if sv(v.Period.Start) != "2027-03-14T03:30:00-04:00" { // 일정 자체의 기간은 첫 회차다.
			t.Errorf("period.start = %s", sv(v.Period.Start))
		}
	})
	t.Run("전환 전날 시작 02:30~다음 날 02:30은 안내 없이 valid(겹침은 현지 시각 판정)", func(t *testing.T) {
		e := newRegEnv(t, zoneNY, regNow)
		long := recurring(single("긴 회차", "2027-03-08", "02:30", "2027-03-09", "02:30"), "DAILY", nil, "")
		res, err := e.svc.ValidateRegistration(ctx, e.owner, long)
		if err != nil || !res.Valid || len(res.DstAdjustments) != 0 {
			t.Errorf("res = %+v, err = %v", res, err)
		}
		if _, err := e.svc.RegisterSchedule(ctx, e.owner, long); err != nil {
			t.Errorf("저장 거부: %v", err)
		}
	})
}

func TestRegisterSchedule_AC19_BR22_PeriodBoundaries(t *testing.T) {
	ctx := context.Background()
	t.Run("시작 시간만 입력하면 TIME_PAIR_INCOMPLETE", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		_, err := e.svc.RegisterSchedule(ctx, e.owner, single("a", "2027-03-01", "10:00", "2027-03-01", ""))
		requireOnlyField(t, err, "period", "TIME_PAIR_INCOMPLETE")
		res, _ := e.svc.ValidateRegistration(ctx, e.owner, single("a", "2027-03-01", "10:00", "2027-03-01", ""))
		if res.Valid || res.ResolvedPeriod != nil || res.Errors[0].Code != "TIME_PAIR_INCOMPLETE" {
			t.Errorf("res = %+v", res)
		}
	})
	t.Run("시작일 > 종료일은 START_AFTER_END", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		_, err := e.svc.RegisterSchedule(ctx, e.owner, single("a", "2027-03-02", "10:00", "2027-03-01", "10:00"))
		requireOnlyField(t, err, "period", "START_AFTER_END")
		_, err = e.svc.RegisterSchedule(ctx, e.owner, single("a", "2027-03-02", "", "2027-03-01", ""))
		requireOnlyField(t, err, "period", "START_AFTER_END")
		res, _ := e.svc.ValidateRegistration(ctx, e.owner, single("a", "2027-03-02", "", "2027-03-01", ""))
		if res.Valid || res.ResolvedPeriod == nil || !res.ResolvedPeriod.AllDay || sv(res.ResolvedPeriod.StartDate) != "2027-03-02" {
			t.Errorf("res = %+v", res)
		}
	})
	t.Run("시작 = 종료인 시각 일정은 허용된다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		v, err := e.svc.RegisterSchedule(ctx, e.owner, single("a", "2027-03-01", "10:00", "2027-03-01", "10:00"))
		if err != nil || sv(v.Period.Start) != "2027-03-01T10:00:00+09:00" || sv(v.Period.End) != "2027-03-01T10:00:00+09:00" {
			t.Fatalf("v = %+v, err = %v", v.Period, err)
		}
	})
	t.Run("시간 없이 같은 날은 종일 일정으로 저장된다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		v, err := e.svc.RegisterSchedule(ctx, e.owner, single("a", "2027-03-01", "", "2027-03-01", ""))
		if err != nil {
			t.Fatal(err)
		}
		s := e.sch.created[0]
		if !s.Period.AllDay || s.Period.StartDate.String() != "2027-03-01" || s.Period.EndDate.String() != "2027-03-01" {
			t.Errorf("저장 기간 = %+v", s.Period)
		}
		if !v.Period.AllDay || sv(v.Period.StartDate) != "2027-03-01" || sv(v.Period.EndDate) != "2027-03-01" || v.Period.Start != nil || v.Period.End != nil {
			t.Errorf("period = %+v", v.Period)
		}
	})
	t.Run("날짜 필수·형식 오류는 검증 전용에서 resolvedPeriod가 null이다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		for _, in := range []app.ScheduleInput{
			single("a", "", "", "2027-03-01", ""),
			single("a", "2027-03-01", "25:00", "2027-03-01", "26:00"),
			single("a", "2027-02-30", "", "2027-03-01", ""),
			single("a", "2027-03-01", "10:00", "2027-03-01", "1100"),
		} {
			res, err := e.svc.ValidateRegistration(ctx, e.owner, in)
			if err != nil || res.Valid || res.ResolvedPeriod != nil || len(res.Errors) == 0 || len(res.DstAdjustments) != 0 {
				t.Errorf("입력 %+v → res = %+v, err = %v", in.Period, res, err)
			}
		}
	})
}

func TestRegisterSchedule_AC21_AC22_AC23_BR27_BR28_RecurrenceRules(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name      string
		in        app.ScheduleInput
		wantField string // "" = 통과
		wantCode  string
	}{
		{"AC-21 시작일이 수요일인 매주에 월·금만 고르면 시작일 요일 누락",
			recurring(single("a", "2027-01-06", "09:00", "2027-01-06", "10:00"), "WEEKLY", []string{"MON", "FRI"}, ""),
			"recurrence.weekdays", "RECURRENCE_WEEKDAYS_INVALID"},
		{"AC-21 수요일 포함 + 다른 요일은 통과",
			recurring(single("a", "2027-01-06", "09:00", "2027-01-06", "10:00"), "WEEKLY", []string{"WED", "FRI"}, ""), "", ""},
		{"매주인데 요일이 비면 거부",
			recurring(single("a", "2027-01-06", "09:00", "2027-01-06", "10:00"), "WEEKLY", nil, ""),
			"recurrence.weekdays", "RECURRENCE_WEEKDAYS_INVALID"},
		{"매일인데 요일 값이 있으면 거부",
			recurring(single("a", "2027-01-06", "09:00", "2027-01-06", "10:00"), "DAILY", []string{"WED"}, ""),
			"recurrence.weekdays", "RECURRENCE_WEEKDAYS_INVALID"},
		{"AC-22 매일 03-01~03-02 종일은 회차가 겹쳐 거부",
			recurring(single("a", "2027-03-01", "", "2027-03-02", ""), "DAILY", nil, ""),
			"recurrence", "RECURRENCE_OCCURRENCES_OVERLAP"},
		{"AC-22 매일 03-01 10:00~03-02 10:00은 맞닿기만 해 통과",
			recurring(single("a", "2027-03-01", "10:00", "2027-03-02", "10:00"), "DAILY", nil, ""), "", ""},
		{"AC-22 매주 월·화 월 09:00~화 12:00은 겹쳐 거부",
			recurring(single("a", "2027-03-01", "09:00", "2027-03-02", "12:00"), "WEEKLY", []string{"MON", "TUE"}, ""),
			"recurrence", "RECURRENCE_OCCURRENCES_OVERLAP"},
		{"AC-23 시작일 2027-12-31, 종료일 12-30은 거부(Q-70)",
			recurring(single("a", "2027-12-31", "22:00", "2028-01-01", "02:00"), "DAILY", nil, "2027-12-30"),
			"recurrence.end.untilDate", "RECURRENCE_UNTIL_BEFORE_START"},
		{"종료일 = 시작일은 통과",
			recurring(single("a", "2027-12-31", "22:00", "2028-01-01", "02:00"), "DAILY", nil, "2027-12-31"), "", ""},
		{"종료 조건 UNTIL_DATE의 날짜 형식이 틀리면 FORMAT_INVALID",
			recurring(single("a", "2027-12-31", "22:00", "2028-01-01", "02:00"), "DAILY", nil, "x"),
			"recurrence.end.untilDate", "FORMAT_INVALID"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newRegEnv(t, zoneSeoul, regNow)
			_, err := e.svc.RegisterSchedule(ctx, e.owner, tc.in)
			res, verr := e.svc.ValidateRegistration(ctx, e.owner, tc.in)
			if verr != nil {
				t.Fatal(verr)
			}
			if tc.wantField == "" {
				if err != nil || !res.Valid || len(e.sch.created) != 1 {
					t.Fatalf("err = %v, valid = %v, 저장 %d", err, res.Valid, len(e.sch.created))
				}
				return
			}
			requireOnlyField(t, err, tc.wantField, tc.wantCode)
			if res.Valid || len(res.Errors) != 1 || res.Errors[0].Field != tc.wantField || res.Errors[0].Code != tc.wantCode {
				t.Errorf("검증 전용 errors = %+v", res.Errors)
			}
			if len(e.sch.created) != 0 {
				t.Error("거부된 일정을 저장했다")
			}
		})
	}
}

func TestRegisterSchedule_AC23_Q48_Q217_DerivedValuesAndDefaultOccurrence(t *testing.T) {
	ctx := context.Background()
	daily := recurring(single("야간", "2027-12-01", "22:00", "2027-12-02", "02:00"), "DAILY", nil, "2027-12-31")
	t.Run("파생 값: 총 회차 수와 마지막 회차 종료(종료일에 시작하는 회차 포함)", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		if _, err := e.svc.RegisterSchedule(ctx, e.owner, daily); err != nil {
			t.Fatal(err)
		}
		d := e.sch.created[0].Derived
		if d.OccurrenceCount != 31 || !d.LastEndAt.Equal(time.Date(2028, 1, 1, 2, 0, 0, 0, time.FixedZone("KST", 9*3600))) ||
			d.BaseTimeZone != zoneSeoul || d.MatchedCompletionCount != 0 {
			t.Errorf("derived = %+v", d)
		}
	})
	t.Run("종료일이 지났으면 마지막 회차를 보인다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, utc(2028, 6, 1, 0, 0))
		v, err := e.svc.RegisterSchedule(ctx, e.owner, daily)
		if err != nil {
			t.Fatal(err)
		}
		o := v.Occurrence
		if o == nil || o.OccurrenceStartDate != "2027-12-31" || sv(o.Period.Start) != "2027-12-31T22:00:00+09:00" ||
			sv(o.Period.End) != "2028-01-01T02:00:00+09:00" || sv(o.PreviousOccurrenceStartDate) != "2027-12-30" || o.NextOccurrenceStartDate != nil {
			t.Errorf("occurrence = %+v", o)
		}
		if v.ProgressStatus != "OVERDUE" {
			t.Errorf("progress = %s, want OVERDUE (완료 기록 없음)", v.ProgressStatus)
		}
	})
	t.Run("오늘 이후 첫 회차를 보인다(오늘 진행 중인 회차 포함)", func(t *testing.T) {
		// 서울 2027-12-10 23:00(KST) → 오늘 12-10 00:00 이후 시작하는 첫 회차는 12-10 22:00 회차이고 진행 중이다.
		e := newRegEnv(t, zoneSeoul, utc(2027, 12, 10, 14, 0))
		v, err := e.svc.RegisterSchedule(ctx, e.owner, daily)
		if err != nil {
			t.Fatal(err)
		}
		o := v.Occurrence
		if o == nil || o.OccurrenceStartDate != "2027-12-10" || sv(o.PreviousOccurrenceStartDate) != "2027-12-09" || sv(o.NextOccurrenceStartDate) != "2027-12-11" {
			t.Errorf("occurrence = %+v", o)
		}
		if v.ProgressStatus != "IN_PROGRESS" {
			t.Errorf("progress = %s", v.ProgressStatus)
		}
	})
	t.Run("종일 반복의 기본 회차와 이웃", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, utc(2027, 3, 9, 3, 0))
		in := recurring(single("주간 보고", "2027-03-01", "", "2027-03-01", ""), "WEEKLY", []string{"MON"}, "")
		v, err := e.svc.RegisterSchedule(ctx, e.owner, in)
		if err != nil {
			t.Fatal(err)
		}
		o := v.Occurrence
		if o == nil || !o.Period.AllDay || o.OccurrenceStartDate != "2027-03-15" || sv(o.Period.StartDate) != "2027-03-15" ||
			sv(o.PreviousOccurrenceStartDate) != "2027-03-08" || sv(o.NextOccurrenceStartDate) != "2027-03-22" {
			t.Errorf("occurrence = %+v", o)
		}
		if v.Recurrence == nil || len(v.Recurrence.Weekdays) != 1 || v.Recurrence.Weekdays[0] != "MON" {
			t.Errorf("recurrence = %+v", v.Recurrence)
		}
		if e.sch.created[0].Derived.BaseTimeZone != "" {
			t.Error("종일 반복은 계산 시간대를 저장하지 않는다")
		}
	})
	t.Run("종일 반복이 끝났으면 마지막 회차", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, utc(2027, 6, 1, 0, 0))
		in := recurring(single("주간 보고", "2027-03-01", "", "2027-03-01", ""), "WEEKLY", []string{"MON"}, "2027-03-20")
		v, err := e.svc.RegisterSchedule(ctx, e.owner, in)
		if err != nil {
			t.Fatal(err)
		}
		if o := v.Occurrence; o == nil || o.OccurrenceStartDate != "2027-03-15" || o.NextOccurrenceStartDate != nil {
			t.Errorf("occurrence = %+v", o)
		}
	})
	t.Run("단일 일정은 회차가 없고 시작 전이다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		v, err := e.svc.RegisterSchedule(ctx, e.owner, single("a", "2027-03-02", "10:00", "2027-03-02", "11:00"))
		if err != nil || v.Occurrence != nil || v.Recurrence != nil || v.ProgressStatus != "NOT_STARTED" {
			t.Errorf("v = %+v, err = %v", v, err)
		}
	})
}

func TestRegisterSchedule_BR04_UsesOwnerCurrentTimeZone(t *testing.T) {
	ctx := context.Background()
	in := single("a", "2027-03-01", "10:00", "2027-03-01", "11:00")
	for zone, wantUTC := range map[string]time.Time{zoneSeoul: utc(2027, 3, 1, 1, 0), zoneNY: utc(2027, 3, 1, 15, 0), "UTC": utc(2027, 3, 1, 10, 0)} {
		e := newRegEnv(t, zone, regNow)
		if _, err := e.svc.RegisterSchedule(ctx, e.owner, in); err != nil {
			t.Fatal(err)
		}
		if got := e.sch.created[0].Period.StartAt; !got.Equal(wantUTC) {
			t.Errorf("%s: 저장 UTC = %v, want %v", zone, got, wantUTC)
		}
	}
}

func TestRegisterSchedule_DEP05_Failures(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")
	in := single("a", "2027-03-01", "10:00", "2027-03-01", "11:00")
	t.Run("유스케이스 1개 = 트랜잭션 1개", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		if _, err := e.svc.RegisterSchedule(ctx, e.owner, in); err != nil || e.tx.n != 1 {
			t.Errorf("err = %v, InTx = %d", err, e.tx.n)
		}
	})
	t.Run("트랜잭션 오류는 그대로 전달한다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		e.tx.err = boom
		if _, err := e.svc.RegisterSchedule(ctx, e.owner, in); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
		if _, err := e.svc.ValidateRegistration(ctx, e.owner, in); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("소유자 시간대를 읽지 못하면 오류다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		e.owners.err = app.ErrMemberNotFound
		if _, err := e.svc.RegisterSchedule(ctx, e.owner, in); !errors.Is(err, app.ErrMemberNotFound) {
			t.Errorf("err = %v", err)
		}
		if _, err := e.svc.ValidateRegistration(ctx, e.owner, in); !errors.Is(err, app.ErrMemberNotFound) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("기본 카테고리를 읽지 못하면 오류다(필드 오류 아님)", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		e.cats.defaultE = boom
		_, err := e.svc.RegisterSchedule(ctx, e.owner, in)
		var fe fieldErr
		if !errors.Is(err, boom) || errors.As(err, &fe) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("카테고리 잠금·조회 실패는 오류다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		cid := e.work.ID
		bad := in
		bad.CategoryID = &cid
		e.cats.lockE = boom
		if _, err := e.svc.RegisterSchedule(ctx, e.owner, bad); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
		e.cats.byIDE = boom
		if _, err := e.svc.ValidateRegistration(ctx, e.owner, bad); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("저장 실패는 감싸 전달한다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		e.sch.err = boom
		if _, err := e.svc.RegisterSchedule(ctx, e.owner, in); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("검증 전용: 필드 오류가 아닌 검증 오류는 숨기지 않는다", func(t *testing.T) {
		e := newRegEnv(t, zoneSeoul, regNow)
		e.owners.nilLoc = true // 시간대가 없으면 도메인이 ErrNilLocation을 돌려준다.
		if _, err := e.svc.ValidateRegistration(ctx, e.owner, in); !errors.Is(err, domain.ErrNilLocation) {
			t.Errorf("err = %v, want ErrNilLocation", err)
		}
	})
}

func TestValidateRegistration_BR12_Q94_UnknownCategoryIsErrorInResult(t *testing.T) {
	ctx := context.Background()
	e := newRegEnv(t, zoneSeoul, regNow)
	in := single("a", "2027-03-01", "10:00", "2027-03-01", "11:00")
	for name, id := range map[string]uuid.UUID{"남의 카테고리": e.theirs.ID, "없는 카테고리": uuid.NewV7()} {
		in.CategoryID = &id
		res, err := e.svc.ValidateRegistration(ctx, e.owner, in)
		if err != nil || res.Valid || len(res.Errors) != 1 || res.Errors[0].Field != "categoryId" || res.Errors[0].Code != "UNKNOWN_CATEGORY" {
			t.Errorf("%s: res = %+v, err = %v", name, res, err)
		}
		if res.ResolvedPeriod == nil {
			t.Errorf("%s: 기간은 계산할 수 있다", name)
		}
	}
	in.CategoryID = &e.work.ID
	if res, err := e.svc.ValidateRegistration(ctx, e.owner, in); err != nil || !res.Valid {
		t.Errorf("내 카테고리: res = %+v, err = %v", res, err)
	}
	if e.cats.lockCalls != 0 {
		t.Error("검증 전용은 카테고리를 잠그지 않는다")
	}
}

func TestNewSchedules_DefaultsNewIDToUUIDv7(t *testing.T) {
	e := newRegEnv(t, zoneSeoul, regNow)
	svc := app.NewSchedules(app.SchedulesDeps{
		Tx: e.tx, Schedules: e.sch, Categories: e.cats, Owners: e.owners, Clock: fixedClock{regNow},
	})
	v, err := svc.RegisterSchedule(context.Background(), e.owner, single("a", "2027-03-01", "10:00", "2027-03-01", "11:00"))
	if err != nil || v.ID == (uuid.UUID{}) || e.sch.created[0].ID != v.ID {
		t.Errorf("v.ID = %v, err = %v", v.ID, err)
	}
	if !e.sch.created[0].CreatedAt.Equal(regNow) || !e.sch.created[0].UpdatedAt.Equal(regNow) {
		t.Error("등록·수정 시각은 시계 값이어야 한다")
	}
}
