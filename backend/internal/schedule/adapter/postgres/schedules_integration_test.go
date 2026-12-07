//go:build integration

// 일정·완료 기록 저장소와 제약 매핑 통합 시험(BE-25).
// 기대 동작은 도메인 BR-04, BR-06, BR-12, BR-15, BR-20, BR-24, BR-60, Q-94, Q-139, Q-182, Q-186, Q-189,
// 데이터 모델 3.8절·3.9절·4.4절·5장·8장·9장, API 설계 EP-40·EP-50·EP-51에서 옮겼다.
// 도우미(newEnv, insertActiveMember, sortedIDs, mustLoc 등)는 같은 패키지의 기존 시험 파일이 정의하고,
// 이 파일의 새 도우미는 sr 접두사를 쓴다. 회원 행은 SQL로 직접 넣는다(DEP-04).
//
// 실행: TC_TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
//
//	go test -count=1 -tags integration ./internal/schedule/adapter/...
package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/platform/db"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// ---------------------------------------------------------------------
// 도우미
// ---------------------------------------------------------------------

type srFx struct {
	*env
	schedules   *schedulepg.ScheduleRepository
	completions *schedulepg.CompletionRepository
}

func newSrFx(t *testing.T) *srFx {
	t.Helper()
	e := newEnv(t)
	return &srFx{
		env:         e,
		schedules:   schedulepg.NewScheduleRepository(e.tx),
		completions: schedulepg.NewCompletionRepository(e.tx),
	}
}

// must는 fn을 한 트랜잭션에서 실행하고 실패하면 시험을 멈춘다.
func (f *srFx) must(t *testing.T, label string, fn func(ctx context.Context) error) {
	t.Helper()
	if err := f.inTx(t, fn); err != nil {
		t.Fatalf("%s 실패: %v", label, err)
	}
}

// create는 일정을 저장한다.
func (f *srFx) create(t *testing.T, s domain.Schedule) domain.Schedule {
	t.Helper()
	var out domain.Schedule
	f.must(t, "Create("+s.Title.String()+")", func(ctx context.Context) error {
		got, err := f.schedules.Create(ctx, s)
		out = got
		return err
	})
	return out
}

// byID는 일정을 읽는다.
func (f *srFx) byID(t *testing.T, owner, id uuid.UUID) domain.Schedule {
	t.Helper()
	var out domain.Schedule
	f.must(t, "ByID", func(ctx context.Context) error {
		got, err := f.schedules.ByID(ctx, owner, id)
		out = got
		return err
	})
	return out
}

func srPeriod(startDate, startTime, endDate, endTime string) domain.PeriodInput {
	return domain.PeriodInput{StartDate: startDate, StartTime: startTime, EndDate: endDate, EndTime: endTime}
}

func srInput(cat uuid.UUID, title string, p domain.PeriodInput, r *domain.RecurrenceInput) domain.ScheduleInput {
	return domain.ScheduleInput{Title: title, CategoryID: cat, Period: p, Recurrence: r}
}

// srNew는 ValidateScheduleInput → NewSchedule → ComputeDerived 경로로 도메인 일정을 만든다.
func srNew(t *testing.T, id, owner uuid.UUID, in domain.ScheduleInput, loc, base *time.Location, now time.Time) domain.Schedule {
	t.Helper()
	v, err := domain.ValidateScheduleInput(in, loc, domain.ValidateOptions{})
	if err != nil {
		t.Fatalf("ValidateScheduleInput(%s) 실패: %v", in.Title, err)
	}
	s := domain.NewSchedule(id, owner, v, now)
	s.Derived = domain.ComputeDerived(s.Period, s.Recurrence, base, nil)
	return s
}

func srDate(y int, m time.Month, d int) localtime.Date {
	return localtime.Date{Year: y, Month: m, Day: d}
}

func srIsUTC(tm time.Time) bool { return tm.IsZero() || tm.Location() == time.UTC }

// srSame은 저장소를 거친 일정이 기대 도메인 값과 같은지 본다. Shift·EndShift는 저장하지 않는 값이라 비교하지 않는다.
func srSame(t *testing.T, label string, got, want domain.Schedule) {
	t.Helper()
	if got.ID != want.ID || got.OwnerID != want.OwnerID || got.CategoryID != want.CategoryID {
		t.Errorf("%s: ID/소유자/카테고리 = %v/%v/%v, 기대 %v/%v/%v", label,
			got.ID, got.OwnerID, got.CategoryID, want.ID, want.OwnerID, want.CategoryID)
	}
	if got.Title != want.Title || got.Memo != want.Memo {
		t.Errorf("%s: 제목/메모 = %q/%q, 기대 %q/%q", label, got.Title.String(), got.Memo.String(), want.Title.String(), want.Memo.String())
	}
	gp, wp := got.Period, want.Period
	if gp.AllDay != wp.AllDay || gp.StartDate != wp.StartDate || gp.EndDate != wp.EndDate ||
		!gp.StartAt.Equal(wp.StartAt) || !gp.EndAt.Equal(wp.EndAt) ||
		gp.InputStart != wp.InputStart || gp.InputEnd != wp.InputEnd || gp.InputTimeZone != wp.InputTimeZone {
		t.Errorf("%s: 기간 = %+v, 기대 %+v", label, gp, wp)
	}
	switch {
	case (got.Recurrence == nil) != (want.Recurrence == nil):
		t.Errorf("%s: 반복 규칙 = %+v, 기대 %+v", label, got.Recurrence, want.Recurrence)
	case want.Recurrence != nil && *got.Recurrence != *want.Recurrence:
		t.Errorf("%s: 반복 규칙 = %+v, 기대 %+v", label, *got.Recurrence, *want.Recurrence)
	}
	switch {
	case (got.CompletedAt == nil) != (want.CompletedAt == nil):
		t.Errorf("%s: 완료 시각 = %v, 기대 %v", label, got.CompletedAt, want.CompletedAt)
	case want.CompletedAt != nil && !got.CompletedAt.Equal(*want.CompletedAt):
		t.Errorf("%s: 완료 시각 = %v, 기대 %v", label, *got.CompletedAt, *want.CompletedAt)
	}
	gd, wd := got.Derived, want.Derived
	if gd.BaseTimeZone != wd.BaseTimeZone || !gd.LastEndAt.Equal(wd.LastEndAt) || gd.LastEndDate != wd.LastEndDate ||
		gd.OccurrenceCount != wd.OccurrenceCount || gd.MatchedCompletionCount != wd.MatchedCompletionCount {
		t.Errorf("%s: 파생 값 = %+v, 기대 %+v", label, gd, wd)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) || !got.UpdatedAt.Equal(want.UpdatedAt) {
		t.Errorf("%s: 생성/수정 시각 = %v/%v, 기대 %v/%v", label, got.CreatedAt, got.UpdatedAt, want.CreatedAt, want.UpdatedAt)
	}
	for name, tm := range map[string]time.Time{
		"StartAt": got.Period.StartAt, "EndAt": got.Period.EndAt, "LastEndAt": got.Derived.LastEndAt,
		"CreatedAt": got.CreatedAt, "UpdatedAt": got.UpdatedAt,
	} {
		if !srIsUTC(tm) {
			t.Errorf("%s: %s의 위치 = %v, 기대 UTC", label, name, tm.Location())
		}
	}
	if got.CompletedAt != nil && !srIsUTC(*got.CompletedAt) {
		t.Errorf("%s: CompletedAt의 위치 = %v, 기대 UTC", label, got.CompletedAt.Location())
	}
}

func srTitles(items []app.ScheduleListItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Schedule.Title.String()
	}
	return out
}

func srScheduleTitles(ss []domain.Schedule) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = s.Title.String()
	}
	return out
}

func srSorted(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return out
}

func srWantStrings(t *testing.T, label string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, 기대 %v", label, got, want)
	}
}

func srWantNotFound(t *testing.T, label string, err error) {
	t.Helper()
	if !errors.Is(err, app.ErrNotFound) {
		t.Errorf("%s: 기대 app.ErrNotFound, 실제 %v", label, err)
	}
}

// ---------------------------------------------------------------------
// 완료 조건 1: 제약 매핑(BR-12, Q-94)
// ---------------------------------------------------------------------

func TestScheduleRepository_BR12_Q94_UnknownCategoryIsFieldError(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	bob := insertActiveMember(t, f.pool, "bob01")
	aliceCat := f.newCategory(t, alice, "Work", t0)
	bobCat := f.newCategory(t, bob, "Work", t0)
	seoul := mustLoc(t, "Asia/Seoul")
	mk := func(cat uuid.UUID) domain.Schedule {
		return srNew(t, uuid.NewV7(), alice, srInput(cat, "회의", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil), seoul, seoul, t0)
	}

	wantUnknownCategory := func(t *testing.T, err error) {
		t.Helper()
		var fe domain.FieldError
		if !errors.As(err, &fe) {
			t.Fatalf("기대 domain.FieldError, 실제 %T %v", err, err)
		}
		if fe.Field() != "categoryId" || fe.Code() != "UNKNOWN_CATEGORY" || fe.Kind() != domain.KindValidation {
			t.Errorf("필드 오류 = %s/%s/%s, 기대 categoryId/UNKNOWN_CATEGORY/validation", fe.Field(), fe.Code(), fe.Kind())
		}
		if errors.Is(err, db.ErrUnmappedConstraint) {
			t.Errorf("db.ErrUnmappedConstraint이면 안 된다: %v", err)
		}
		if errors.Is(err, app.ErrNotFound) {
			t.Errorf("존재 여부를 구분하는 ErrNotFound이면 안 된다: %v", err)
		}
	}

	t.Run("BR-12 Create: 남의 카테고리", func(t *testing.T) {
		err := f.inTx(t, func(ctx context.Context) error {
			_, err := f.schedules.Create(ctx, mk(bobCat.ID))
			return err
		})
		wantUnknownCategory(t, err)
	})

	t.Run("Q-94 Create: 없는 카테고리도 같은 오류(존재 비노출)", func(t *testing.T) {
		err := f.inTx(t, func(ctx context.Context) error {
			_, err := f.schedules.Create(ctx, mk(uuid.NewV7()))
			return err
		})
		wantUnknownCategory(t, err)
	})

	t.Run("BR-12 Update: 남의 카테고리로 옮기면 같은 오류이고 저장값은 그대로", func(t *testing.T) {
		s := f.create(t, mk(aliceCat.ID))
		upd := s
		upd.CategoryID = bobCat.ID
		upd.UpdatedAt = t0.Add(time.Hour)
		err := f.inTx(t, func(ctx context.Context) error {
			_, err := f.schedules.Update(ctx, upd)
			return err
		})
		wantUnknownCategory(t, err)
		if got := f.byID(t, alice, s.ID); got.CategoryID != aliceCat.ID {
			t.Errorf("저장된 카테고리 = %v, 기대 %v", got.CategoryID, aliceCat.ID)
		}
	})

	t.Run("대조: 매핑을 등록하지 않은 경계는 db.ErrUnmappedConstraint", func(t *testing.T) {
		bare := db.NewTxManager(f.pool, db.NewErrorMapper())
		repo := schedulepg.NewScheduleRepository(bare)
		err := bare.InTx(context.Background(), func(ctx context.Context) error {
			_, err := repo.Create(ctx, mk(bobCat.ID))
			return err
		})
		if !errors.Is(err, db.ErrUnmappedConstraint) {
			t.Errorf("기대 db.ErrUnmappedConstraint, 실제 %v", err)
		}
		var fe domain.FieldError
		if errors.As(err, &fe) {
			t.Errorf("매핑 없이 필드 오류가 나오면 안 된다: %v", fe)
		}
	})
}

// ---------------------------------------------------------------------
// 저장소 왕복
// ---------------------------------------------------------------------

func TestScheduleRepository_BR22_BR28_Q182_Q189_RoundTrip(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	cat := f.newCategory(t, alice, "Work", t0).ID
	seoul := mustLoc(t, "Asia/Seoul")
	ny := mustLoc(t, "America/New_York")

	cases := []struct {
		name  string
		in    domain.ScheduleInput
		loc   *time.Location
		base  *time.Location
		after func(s *domain.Schedule)
		check func(t *testing.T, got domain.Schedule)
	}{
		{
			name: "단일 시각(서울, 메모 있음)",
			in: domain.ScheduleInput{Title: "  회의  ", Memo: "안건 정리", CategoryID: cat,
				Period: srPeriod("2027-03-10", "09:00", "2027-03-10", "10:30")},
			loc: seoul, base: seoul,
			check: func(t *testing.T, got domain.Schedule) {
				if !got.Period.StartAt.Equal(utc(2027, 3, 10, 0, 0)) || !got.Period.EndAt.Equal(utc(2027, 3, 10, 1, 30)) {
					t.Errorf("UTC 시각 = %v ~ %v, 기대 2027-03-10 00:00 ~ 01:30 UTC", got.Period.StartAt, got.Period.EndAt)
				}
				if got.Title.String() != "회의" || got.Recurrence != nil || got.Derived != (domain.SeriesDerived{}) {
					t.Errorf("단일 일정 = %+v", got)
				}
			},
		},
		{
			name: "단일 종일(메모 없음은 NULL)",
			in:   srInput(cat, "휴가", srPeriod("2027-03-10", "", "2027-03-12", ""), nil),
			loc:  seoul, base: seoul,
			check: func(t *testing.T, got domain.Schedule) {
				if !got.Period.AllDay || got.Period.StartDate != srDate(2027, time.March, 10) || got.Period.EndDate != srDate(2027, time.March, 12) {
					t.Errorf("종일 기간 = %+v", got.Period)
				}
				if !got.Period.StartAt.IsZero() || !got.Memo.IsEmpty() {
					t.Errorf("종일 일정의 시각/메모 = %v/%q", got.Period.StartAt, got.Memo.String())
				}
				if n := countRows(t, f.pool, `SELECT count(*) FROM schedules WHERE id = $1 AND memo IS NULL AND start_at IS NULL AND end_at IS NULL`, got.ID); n != 1 {
					t.Errorf("메모·시각 열이 NULL이 아니다")
				}
			},
		},
		{
			name: "시각 반복 UNTIL_DATE(입력 시간대 뉴욕, 계산 시간대 서울)",
			in: srInput(cat, "야간 점검", srPeriod("2027-03-13", "22:00", "2027-03-14", "01:00"),
				&domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: "2027-03-20"}),
			loc: ny, base: seoul,
			check: func(t *testing.T, got domain.Schedule) {
				p, d := got.Period, got.Derived
				if p.InputTimeZone != "America/New_York" || d.BaseTimeZone != "Asia/Seoul" {
					t.Errorf("입력/계산 시간대 = %q/%q", p.InputTimeZone, d.BaseTimeZone)
				}
				if p.InputStart != (localtime.LocalDateTime{Date: srDate(2027, time.March, 13), Hour: 22}) ||
					p.InputEnd != (localtime.LocalDateTime{Date: srDate(2027, time.March, 14), Hour: 1}) {
					t.Errorf("입력 현지 일시 = %v ~ %v", p.InputStart, p.InputEnd)
				}
				if d.OccurrenceCount < 1 || d.LastEndAt.IsZero() || !d.LastEndDate.IsZero() {
					t.Errorf("종료일 있는 시각 반복의 파생 값 = %+v", d)
				}
				if got.Recurrence == nil || got.Recurrence.End.Type != domain.EndUntilDate || got.Recurrence.End.UntilDate != srDate(2027, time.March, 20) {
					t.Errorf("반복 종료 = %+v", got.Recurrence)
				}
			},
		},
		{
			name: "시각 반복 매주 일·수·금 NONE(요일 비트 41)",
			in: srInput(cat, "스터디", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"),
				&domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"SUN", "WED", "FRI"}, EndType: "NONE"}),
			loc: seoul, base: seoul,
			check: func(t *testing.T, got domain.Schedule) {
				if got.Recurrence == nil || got.Recurrence.Weekdays.Bits() != 1+8+32 {
					t.Errorf("요일 집합 = %+v", got.Recurrence)
				}
				if n := countRows(t, f.pool, `SELECT count(*) FROM schedules WHERE id = $1 AND recurrence_weekdays = 41 AND recurrence_until IS NULL`, got.ID); n != 1 {
					t.Errorf("recurrence_weekdays 열이 41이 아니다")
				}
				if got.Derived.BaseTimeZone != "Asia/Seoul" || got.Derived.OccurrenceCount != 0 || !got.Derived.LastEndAt.IsZero() {
					t.Errorf("무기한 반복의 파생 값 = %+v", got.Derived)
				}
			},
		},
		{
			name: "종일 반복 매월 UNTIL_DATE",
			in: srInput(cat, "월간 보고", srPeriod("2027-03-10", "", "2027-03-11", ""),
				&domain.RecurrenceInput{Frequency: "MONTHLY", EndType: "UNTIL_DATE", UntilDate: "2027-08-10"}),
			loc: seoul, base: seoul,
			check: func(t *testing.T, got domain.Schedule) {
				d := got.Derived
				if d.OccurrenceCount != 6 || d.LastEndDate != srDate(2027, time.August, 11) || !d.LastEndAt.IsZero() || d.BaseTimeZone != "" {
					t.Errorf("종일 반복의 파생 값 = %+v", d)
				}
				if got.Period.InputTimeZone != "" {
					t.Errorf("종일 일정에 입력 시간대가 저장됐다: %q", got.Period.InputTimeZone)
				}
			},
		},
		{
			name: "종일 반복 매일 NONE",
			in: srInput(cat, "물 마시기", srPeriod("2027-03-10", "", "2027-03-10", ""),
				&domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}),
			loc: seoul, base: seoul,
			check: func(t *testing.T, got domain.Schedule) {
				if got.Derived != (domain.SeriesDerived{}) {
					t.Errorf("무기한 종일 반복의 파생 값 = %+v", got.Derived)
				}
				if got.Recurrence == nil || got.Recurrence.End.Type != domain.EndNone || !got.Recurrence.End.UntilDate.IsZero() {
					t.Errorf("반복 종료 = %+v", got.Recurrence)
				}
			},
		},
		{
			name: "종일 반복 매주 수·토 UNTIL_DATE",
			in: srInput(cat, "주말 장보기", srPeriod("2027-03-10", "", "2027-03-10", ""),
				&domain.RecurrenceInput{Frequency: "WEEKLY", Weekdays: []string{"WED", "SAT"}, EndType: "UNTIL_DATE", UntilDate: "2027-04-07"}),
			loc: seoul, base: seoul,
			check: func(t *testing.T, got domain.Schedule) {
				if got.Recurrence == nil || got.Recurrence.Weekdays.Bits() != 8+64 {
					t.Errorf("요일 집합 = %+v", got.Recurrence)
				}
				if got.Derived.OccurrenceCount < 2 || got.Derived.LastEndDate.IsZero() {
					t.Errorf("파생 값 = %+v", got.Derived)
				}
			},
		},
		{
			name: "완료 표시된 단일 일정",
			in:   srInput(cat, "끝낸 일", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil),
			loc:  seoul, base: seoul,
			after: func(s *domain.Schedule) {
				c := utc(2027, 3, 10, 2, 0)
				s.CompletedAt = &c
			},
			check: func(t *testing.T, got domain.Schedule) {
				if got.CompletedAt == nil || !got.CompletedAt.Equal(utc(2027, 3, 10, 2, 0)) {
					t.Errorf("완료 시각 = %v", got.CompletedAt)
				}
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			want := srNew(t, uuid.NewV7(), alice, c.in, c.loc, c.base, t0)
			if c.after != nil {
				c.after(&want)
			}
			created := f.create(t, want)
			srSame(t, "Create 반환값", created, want)
			got := f.byID(t, alice, want.ID)
			srSame(t, "ByID", got, want)
			c.check(t, got)
		})
	}
}

// ---------------------------------------------------------------------
// ByID·LockForUpdate의 존재 비노출(BR-20, Q-94)
// ---------------------------------------------------------------------

func TestScheduleRepository_BR20_Q94_ByIDAndLockScopedToOwner(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	bob := insertActiveMember(t, f.pool, "bob01")
	cat := f.newCategory(t, alice, "Work", t0).ID
	seoul := mustLoc(t, "Asia/Seoul")
	s := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "비공개", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil), seoul, seoul, t0))

	err := f.inTx(t, func(ctx context.Context) error {
		_, e1 := f.schedules.ByID(ctx, bob, s.ID)
		srWantNotFound(t, "ByID(남의 일정)", e1)
		_, e2 := f.schedules.ByID(ctx, alice, uuid.NewV7())
		srWantNotFound(t, "ByID(없는 일정)", e2)
		_, e3 := f.schedules.LockForUpdate(ctx, bob, s.ID)
		srWantNotFound(t, "LockForUpdate(남의 일정)", e3)
		_, e4 := f.schedules.LockForUpdate(ctx, alice, uuid.NewV7())
		srWantNotFound(t, "LockForUpdate(없는 일정)", e4)
		got, e5 := f.schedules.LockForUpdate(ctx, alice, s.ID)
		if e5 != nil || got.ID != s.ID {
			t.Errorf("LockForUpdate(내 일정) = %v, %v", got.ID, e5)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("트랜잭션 실패: %v", err)
	}
}

func TestScheduleRepository_Q186_LockForUpdateHoldsRowLock(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	cat := f.newCategory(t, alice, "Work", t0).ID
	seoul := mustLoc(t, "Asia/Seoul")
	s := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "잠금", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil), seoul, seoul, t0))

	f.must(t, "LockForUpdate", func(ctx context.Context) error {
		if _, err := f.schedules.LockForUpdate(ctx, alice, s.ID); err != nil {
			return err
		}
		_, err := f.pool.Exec(context.Background(), `SELECT 1 FROM schedules WHERE id = $1 FOR UPDATE NOWAIT`, s.ID)
		requirePgError(t, err, "55P03", "")
		return nil
	})
}

// ---------------------------------------------------------------------
// Update·Delete(UC-09, UC-12, BR-60)
// ---------------------------------------------------------------------

func TestScheduleRepository_UC09_BR60_Update(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	bob := insertActiveMember(t, f.pool, "bob01")
	work := f.newCategory(t, alice, "Work", t0).ID
	home := f.newCategory(t, alice, "Home", t0).ID
	seoul := mustLoc(t, "Asia/Seoul")
	later := t0.Add(2 * time.Hour)

	t.Run("제목·메모·카테고리·기간을 바꾸고 생성 시각은 그대로, 수정 시각은 갱신", func(t *testing.T) {
		s := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(work, "원래", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil), seoul, seoul, t0))
		want := srNew(t, s.ID, alice, domain.ScheduleInput{Title: "바뀜", Memo: "메모 추가", CategoryID: home,
			Period: srPeriod("2027-03-11", "", "2027-03-12", "")}, seoul, seoul, later)
		want.CreatedAt = t0
		var got domain.Schedule
		f.must(t, "Update", func(ctx context.Context) error {
			u, err := f.schedules.Update(ctx, want)
			got = u
			return err
		})
		srSame(t, "Update 반환값", got, want)
		srSame(t, "ByID", f.byID(t, alice, s.ID), want)
	})

	t.Run("단일 → 반복 전환", func(t *testing.T) {
		s := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(work, "단일", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil), seoul, seoul, t0))
		want := srNew(t, s.ID, alice, srInput(work, "단일", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"),
			&domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: "2027-03-15"}), seoul, seoul, later)
		want.CreatedAt = t0
		f.must(t, "Update", func(ctx context.Context) error {
			_, err := f.schedules.Update(ctx, want)
			return err
		})
		srSame(t, "ByID", f.byID(t, alice, s.ID), want)
	})

	t.Run("BR-60 반복 → 단일 전환은 완료 기록을 먼저 지워야 한다", func(t *testing.T) {
		rec := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(work, "반복", srPeriod("2027-03-10", "", "2027-03-10", ""),
			&domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}), seoul, seoul, t0))
		f.must(t, "Set", func(ctx context.Context) error {
			ok, err := f.completions.Set(ctx, alice, rec.ID, srDate(2027, time.March, 10), t0)
			if err == nil && !ok {
				return errors.New("완료 기록이 만들어지지 않았다")
			}
			return err
		})
		single := srNew(t, rec.ID, alice, srInput(work, "반복", srPeriod("2027-03-10", "", "2027-03-10", ""), nil), seoul, seoul, later)
		single.CreatedAt = t0

		err := f.inTx(t, func(ctx context.Context) error {
			_, err := f.schedules.Update(ctx, single)
			return err
		})
		if err == nil {
			t.Fatalf("완료 기록이 있는데 반복 → 단일 전환이 성공했다")
		}
		if got := f.byID(t, alice, rec.ID); got.Recurrence == nil {
			t.Errorf("실패한 전환이 반영됐다")
		}

		f.must(t, "DeleteAll 뒤 Update", func(ctx context.Context) error {
			if _, err := f.completions.DeleteAll(ctx, alice, rec.ID); err != nil {
				return err
			}
			_, err := f.schedules.Update(ctx, single)
			return err
		})
		srSame(t, "전환 뒤", f.byID(t, alice, rec.ID), single)
	})

	t.Run("BR-20 남의 일정·없는 일정은 ErrNotFound이고 남의 일정은 그대로", func(t *testing.T) {
		s := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(work, "내 일정", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil), seoul, seoul, t0))
		hijack := s
		hijack.OwnerID = bob
		hijack.UpdatedAt = later
		ghost := s
		ghost.ID = uuid.NewV7()
		ghost.UpdatedAt = later
		f.must(t, "Update(남의 것)", func(ctx context.Context) error {
			_, e1 := f.schedules.Update(ctx, hijack)
			srWantNotFound(t, "Update(남의 일정)", e1)
			_, e2 := f.schedules.Update(ctx, ghost)
			srWantNotFound(t, "Update(없는 일정)", e2)
			return nil
		})
		srSame(t, "변하지 않음", f.byID(t, alice, s.ID), s)
	})
}

func TestScheduleRepository_UC12_BR20_Delete(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	bob := insertActiveMember(t, f.pool, "bob01")
	cat := f.newCategory(t, alice, "Work", t0).ID
	seoul := mustLoc(t, "Asia/Seoul")
	single := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "단일", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil), seoul, seoul, t0))
	rec := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "반복", srPeriod("2027-03-10", "", "2027-03-10", ""),
		&domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}), seoul, seoul, t0))
	f.must(t, "완료 기록", func(ctx context.Context) error {
		for _, d := range []int{10, 11} {
			if _, err := f.completions.Set(ctx, alice, rec.ID, srDate(2027, time.March, d), t0); err != nil {
				return err
			}
		}
		return nil
	})

	f.must(t, "남의 일정·없는 일정 삭제", func(ctx context.Context) error {
		srWantNotFound(t, "Delete(남의 일정)", f.schedules.Delete(ctx, bob, single.ID))
		srWantNotFound(t, "Delete(없는 일정)", f.schedules.Delete(ctx, alice, uuid.NewV7()))
		return nil
	})
	if n := countRows(t, f.pool, `SELECT count(*) FROM schedules WHERE id = $1`, single.ID); n != 1 {
		t.Errorf("남이 지우려 한 일정이 사라졌다")
	}

	f.must(t, "삭제", func(ctx context.Context) error {
		if err := f.schedules.Delete(ctx, alice, single.ID); err != nil {
			return err
		}
		return f.schedules.Delete(ctx, alice, rec.ID)
	})
	if n := countRows(t, f.pool, `SELECT count(*) FROM schedules WHERE owner_id = $1`, alice); n != 0 {
		t.Errorf("삭제 뒤 일정 수 = %d", n)
	}
	if n := countRows(t, f.pool, `SELECT count(*) FROM schedule_completions WHERE schedule_id = $1`, rec.ID); n != 0 {
		t.Errorf("UC-12 완료 기록이 연쇄 삭제되지 않았다: %d", n)
	}
	f.must(t, "재삭제", func(ctx context.Context) error {
		srWantNotFound(t, "Delete(이미 지움)", f.schedules.Delete(ctx, alice, single.ID))
		_, err := f.schedules.ByID(ctx, alice, single.ID)
		srWantNotFound(t, "ByID(지운 일정)", err)
		return nil
	})
}

// ---------------------------------------------------------------------
// 부분 변경(UC-10, UC-11, UC-03)
// ---------------------------------------------------------------------

func TestScheduleRepository_UC10_BR23_MovePeriod(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	bob := insertActiveMember(t, f.pool, "bob01")
	cat := f.newCategory(t, alice, "Work", t0).ID
	seoul := mustLoc(t, "Asia/Seoul")
	later := t0.Add(time.Hour)

	timed := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "시각", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:30"), nil), seoul, seoul, t0))
	allDay := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "종일", srPeriod("2027-03-10", "", "2027-03-11", ""), nil), seoul, seoul, t0))
	rec := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "반복", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"),
		&domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}), seoul, seoul, t0))

	period := func(in domain.PeriodInput) domain.SchedulePeriod {
		p, err := domain.NewSchedulePeriod(in, seoul, false)
		if err != nil {
			t.Fatalf("NewSchedulePeriod 실패: %v", err)
		}
		return p
	}
	newTimed := period(srPeriod("2027-03-11", "14:00", "2027-03-11", "15:00"))
	newAllDay := period(srPeriod("2027-03-15", "", "2027-03-16", ""))

	t.Run("시각 일정의 기간만 바뀌고 수정 시각이 갱신된다", func(t *testing.T) {
		f.must(t, "MovePeriod", func(ctx context.Context) error {
			return f.schedules.MovePeriod(ctx, alice, timed.ID, newTimed, later)
		})
		got := f.byID(t, alice, timed.ID)
		if !got.Period.StartAt.Equal(utc(2027, 3, 11, 5, 0)) || !got.Period.EndAt.Equal(utc(2027, 3, 11, 6, 0)) {
			t.Errorf("이동 뒤 기간 = %v ~ %v", got.Period.StartAt, got.Period.EndAt)
		}
		if !got.UpdatedAt.Equal(later) || !got.CreatedAt.Equal(t0) || got.Title != timed.Title {
			t.Errorf("이동 뒤 시각/제목 = %v/%v/%q", got.CreatedAt, got.UpdatedAt, got.Title.String())
		}
	})

	t.Run("종일 일정은 날짜만 바뀐다", func(t *testing.T) {
		f.must(t, "MovePeriod", func(ctx context.Context) error {
			return f.schedules.MovePeriod(ctx, alice, allDay.ID, newAllDay, later)
		})
		got := f.byID(t, alice, allDay.ID)
		if got.Period.StartDate != srDate(2027, time.March, 15) || got.Period.EndDate != srDate(2027, time.March, 16) || !got.Period.AllDay {
			t.Errorf("이동 뒤 기간 = %+v", got.Period)
		}
	})

	t.Run("종류 불일치·반복 일정·남의 일정·없는 일정은 ErrNotFound", func(t *testing.T) {
		f.must(t, "MovePeriod(거부)", func(ctx context.Context) error {
			srWantNotFound(t, "시각 일정에 종일 기간", f.schedules.MovePeriod(ctx, alice, timed.ID, newAllDay, later))
			srWantNotFound(t, "종일 일정에 시각 기간", f.schedules.MovePeriod(ctx, alice, allDay.ID, newTimed, later))
			srWantNotFound(t, "반복 일정", f.schedules.MovePeriod(ctx, alice, rec.ID, newTimed, later))
			srWantNotFound(t, "남의 일정", f.schedules.MovePeriod(ctx, bob, timed.ID, newTimed, later))
			srWantNotFound(t, "없는 일정", f.schedules.MovePeriod(ctx, alice, uuid.NewV7(), newTimed, later))
			return nil
		})
		if got := f.byID(t, alice, rec.ID); !got.Period.StartAt.Equal(rec.Period.StartAt) || !got.UpdatedAt.Equal(t0) {
			t.Errorf("반복 일정이 바뀌었다: %+v", got.Period)
		}
	})
}

func TestScheduleRepository_UC11_BR24_SetCompletedAt(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	bob := insertActiveMember(t, f.pool, "bob01")
	cat := f.newCategory(t, alice, "Work", t0).ID
	seoul := mustLoc(t, "Asia/Seoul")
	single := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "단일", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil), seoul, seoul, t0))
	rec := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "반복", srPeriod("2027-03-10", "", "2027-03-10", ""),
		&domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}), seoul, seoul, t0))
	done := t0.Add(time.Hour)

	f.must(t, "완료 표시", func(ctx context.Context) error {
		return f.schedules.SetCompletedAt(ctx, alice, single.ID, &done, done)
	})
	if got := f.byID(t, alice, single.ID); got.CompletedAt == nil || !got.CompletedAt.Equal(done) || !got.UpdatedAt.Equal(done) || !srIsUTC(*got.CompletedAt) {
		t.Errorf("완료 표시 뒤 = %v / %v", got.CompletedAt, got.UpdatedAt)
	}

	cleared := done.Add(time.Hour)
	f.must(t, "완료 해제", func(ctx context.Context) error {
		return f.schedules.SetCompletedAt(ctx, alice, single.ID, nil, cleared)
	})
	if got := f.byID(t, alice, single.ID); got.CompletedAt != nil || !got.UpdatedAt.Equal(cleared) {
		t.Errorf("완료 해제 뒤 = %v / %v", got.CompletedAt, got.UpdatedAt)
	}

	f.must(t, "거부", func(ctx context.Context) error {
		srWantNotFound(t, "반복 일정", f.schedules.SetCompletedAt(ctx, alice, rec.ID, &done, done))
		srWantNotFound(t, "남의 일정", f.schedules.SetCompletedAt(ctx, bob, single.ID, &done, done))
		srWantNotFound(t, "없는 일정", f.schedules.SetCompletedAt(ctx, alice, uuid.NewV7(), &done, done))
		return nil
	})
	if got := f.byID(t, alice, rec.ID); got.CompletedAt != nil {
		t.Errorf("반복 일정에 완료 시각이 저장됐다: %v", got.CompletedAt)
	}
}

func TestScheduleRepository_UC11_BR26_SetMatchedCompletionCount(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	bob := insertActiveMember(t, f.pool, "bob01")
	cat := f.newCategory(t, alice, "Work", t0).ID
	seoul := mustLoc(t, "Asia/Seoul")
	single := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "단일", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil), seoul, seoul, t0))
	rec := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "월간", srPeriod("2027-03-10", "", "2027-03-10", ""),
		&domain.RecurrenceInput{Frequency: "MONTHLY", EndType: "UNTIL_DATE", UntilDate: "2027-08-10"}), seoul, seoul, t0))
	later := t0.Add(time.Hour)

	f.must(t, "SetMatchedCompletionCount", func(ctx context.Context) error {
		return f.schedules.SetMatchedCompletionCount(ctx, alice, rec.ID, 3, later)
	})
	got := f.byID(t, alice, rec.ID)
	if got.Derived.MatchedCompletionCount != 3 || !got.UpdatedAt.Equal(later) || got.Derived.OccurrenceCount != rec.Derived.OccurrenceCount {
		t.Errorf("일치 완료 수 갱신 뒤 = %+v / %v", got.Derived, got.UpdatedAt)
	}

	f.must(t, "거부", func(ctx context.Context) error {
		srWantNotFound(t, "단일 일정", f.schedules.SetMatchedCompletionCount(ctx, alice, single.ID, 1, later))
		srWantNotFound(t, "남의 일정", f.schedules.SetMatchedCompletionCount(ctx, bob, rec.ID, 1, later))
		srWantNotFound(t, "없는 일정", f.schedules.SetMatchedCompletionCount(ctx, alice, uuid.NewV7(), 1, later))
		return nil
	})

	t.Run("회차 수를 넘는 값은 제약 위반", func(t *testing.T) {
		err := f.inTx(t, func(ctx context.Context) error {
			return f.schedules.SetMatchedCompletionCount(ctx, alice, rec.ID, rec.Derived.OccurrenceCount+1, later)
		})
		if !errors.Is(err, db.ErrUnmappedConstraint) {
			t.Errorf("기대 db.ErrUnmappedConstraint(ck_schedules_matched_completion_count), 실제 %v", err)
		}
	})
}

func TestScheduleRepository_UC03_BR06_Q189_UpdateBaseTimeZone(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	bob := insertActiveMember(t, f.pool, "bob01")
	cat := f.newCategory(t, alice, "Work", t0).ID
	seoul := mustLoc(t, "Asia/Seoul")
	ny := mustLoc(t, "America/New_York")
	later := t0.Add(time.Hour)

	series := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "야간", srPeriod("2027-03-13", "22:00", "2027-03-14", "01:00"),
		&domain.RecurrenceInput{Frequency: "DAILY", EndType: "UNTIL_DATE", UntilDate: "2027-03-20"}), ny, ny, t0))
	open := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "무기한", srPeriod("2027-03-13", "22:00", "2027-03-14", "01:00"),
		&domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}), ny, ny, t0))
	single := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "단일", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil), ny, ny, t0))
	allDay := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(cat, "종일", srPeriod("2027-03-10", "", "2027-03-10", ""),
		&domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}), ny, ny, t0))
	if series.Derived.BaseTimeZone != "America/New_York" {
		t.Fatalf("준비: 계산 시간대 = %q", series.Derived.BaseTimeZone)
	}

	t.Run("종료일 있는 반복: 계산 시간대·파생 값만 바뀌고 입력값은 그대로", func(t *testing.T) {
		d := domain.ComputeDerived(series.Period, series.Recurrence, seoul, nil)
		d.MatchedCompletionCount = 2
		f.must(t, "UpdateBaseTimeZone", func(ctx context.Context) error {
			return f.schedules.UpdateBaseTimeZone(ctx, alice, series.ID, d, later)
		})
		got := f.byID(t, alice, series.ID)
		if got.Derived.BaseTimeZone != "Asia/Seoul" || got.Derived.OccurrenceCount != d.OccurrenceCount ||
			!got.Derived.LastEndAt.Equal(d.LastEndAt) || got.Derived.MatchedCompletionCount != 2 || !got.UpdatedAt.Equal(later) {
			t.Errorf("바뀐 파생 값 = %+v / %v, 기대 %+v", got.Derived, got.UpdatedAt, d)
		}
		gp, sp := got.Period, series.Period
		if gp.InputTimeZone != sp.InputTimeZone || gp.InputStart != sp.InputStart || gp.InputEnd != sp.InputEnd ||
			!gp.StartAt.Equal(sp.StartAt) || !gp.EndAt.Equal(sp.EndAt) || *got.Recurrence != *series.Recurrence {
			t.Errorf("입력값·규칙이 바뀌었다: %+v", got.Period)
		}
	})

	t.Run("무기한 반복: 파생 값이 NULL로 저장된다", func(t *testing.T) {
		d := domain.ComputeDerived(open.Period, open.Recurrence, seoul, nil)
		f.must(t, "UpdateBaseTimeZone", func(ctx context.Context) error {
			return f.schedules.UpdateBaseTimeZone(ctx, alice, open.ID, d, later)
		})
		got := f.byID(t, alice, open.ID)
		if got.Derived.BaseTimeZone != "Asia/Seoul" || got.Derived.OccurrenceCount != 0 || !got.Derived.LastEndAt.IsZero() {
			t.Errorf("무기한 반복의 파생 값 = %+v", got.Derived)
		}
		if n := countRows(t, f.pool, `SELECT count(*) FROM schedules WHERE id = $1 AND occurrence_count IS NULL AND series_last_end_at IS NULL`, open.ID); n != 1 {
			t.Errorf("파생 열이 NULL이 아니다")
		}
	})

	t.Run("단일·종일·남의 일정·없는 일정은 ErrNotFound", func(t *testing.T) {
		d := domain.SeriesDerived{BaseTimeZone: "Asia/Seoul"}
		f.must(t, "UpdateBaseTimeZone(거부)", func(ctx context.Context) error {
			srWantNotFound(t, "단일 일정", f.schedules.UpdateBaseTimeZone(ctx, alice, single.ID, d, later))
			srWantNotFound(t, "종일 반복", f.schedules.UpdateBaseTimeZone(ctx, alice, allDay.ID, d, later))
			srWantNotFound(t, "남의 일정", f.schedules.UpdateBaseTimeZone(ctx, bob, series.ID, d, later))
			srWantNotFound(t, "없는 일정", f.schedules.UpdateBaseTimeZone(ctx, alice, uuid.NewV7(), d, later))
			return nil
		})
	})
}

func TestScheduleRepository_UC03_Q186_LockOwnerTimedRecurring(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	bob := insertActiveMember(t, f.pool, "bob01")
	aliceCat := f.newCategory(t, alice, "Work", t0).ID
	bobCat := f.newCategory(t, bob, "Work", t0).ID
	seoul := mustLoc(t, "Asia/Seoul")
	daily := &domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}
	timed := srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00")
	allDay := srPeriod("2027-03-10", "", "2027-03-10", "")

	ids := sortedIDs(2)
	// id가 큰 쪽을 먼저 만든다. 반환 순서는 만든 순서가 아니라 id 오름차순이다.
	f.create(t, srNew(t, ids[1], alice, srInput(aliceCat, "시각 반복 B", timed, daily), seoul, seoul, t0))
	f.create(t, srNew(t, ids[0], alice, srInput(aliceCat, "시각 반복 A", timed, daily), seoul, seoul, t0.Add(time.Hour)))
	f.create(t, srNew(t, uuid.NewV7(), alice, srInput(aliceCat, "종일 반복", allDay, daily), seoul, seoul, t0))
	f.create(t, srNew(t, uuid.NewV7(), alice, srInput(aliceCat, "단일", timed, nil), seoul, seoul, t0))
	bobRec := f.create(t, srNew(t, uuid.NewV7(), bob, srInput(bobCat, "남의 반복", timed, daily), seoul, seoul, t0))

	f.must(t, "LockOwnerTimedRecurring", func(ctx context.Context) error {
		got, err := f.schedules.LockOwnerTimedRecurring(ctx, alice)
		if err != nil {
			return err
		}
		if len(got) != 2 || got[0].ID != ids[0] || got[1].ID != ids[1] {
			t.Errorf("잠근 일정 = %v, 기대 id 오름차순 [%v %v]", srScheduleTitles(got), ids[0], ids[1])
		}
		for _, s := range got {
			if s.OwnerID != alice || s.Recurrence == nil || s.Period.AllDay || s.Derived.BaseTimeZone != "Asia/Seoul" {
				t.Errorf("시각 반복이 아닌 일정이 섞였다: %+v", s)
			}
		}
		// 잠금이 실제로 걸렸다. 남의 일정은 잠기지 않았다.
		_, lockErr := f.pool.Exec(context.Background(), `SELECT 1 FROM schedules WHERE id = $1 FOR UPDATE NOWAIT`, ids[0])
		requirePgError(t, lockErr, "55P03", "")
		if _, err := f.pool.Exec(context.Background(), `SELECT 1 FROM schedules WHERE id = $1 FOR UPDATE NOWAIT`, bobRec.ID); err != nil {
			t.Errorf("남의 일정이 잠겼다: %v", err)
		}
		return nil
	})

	f.must(t, "일정이 없는 소유자", func(ctx context.Context) error {
		got, err := f.schedules.LockOwnerTimedRecurring(ctx, uuid.NewV7())
		if err != nil || len(got) != 0 {
			t.Errorf("없는 소유자의 결과 = %v, %v", got, err)
		}
		return nil
	})
}

// ---------------------------------------------------------------------
// 목록(EP-40, Q-173, Q-187)
// ---------------------------------------------------------------------

type srListFx struct {
	*srFx
	owner, catA, catB, catC uuid.UUID
	byTitle                 map[string]domain.Schedule
}

var (
	srNow   = utc(2027, 3, 10, 9, 45)
	srToday = srDate(2027, time.March, 10)
)

// newSrListFx는 정렬·필터 시험이 함께 쓰는 일정 7건을 만든다. id는 a < b < c < d < e < f < g 순이다.
//
//	a A 03-10 09:00~10:00 (완료)        b A 03-10 09:00~09:30
//	g A 03-10 09:00~09:30 (b와 같은 키)  c B 03-09 12:00 ~ 03-12 12:00
//	d A 매일 무기한 03-11 08:00~09:00    e B 종일 03-10
//	f C 03-01 09:00~10:00
func newSrListFx(t *testing.T) *srListFx {
	t.Helper()
	f := newSrFx(t)
	owner := insertActiveMember(t, f.pool, "alice01")
	x := &srListFx{
		srFx: f, owner: owner, byTitle: map[string]domain.Schedule{},
		catA: f.newCategory(t, owner, "A", t0).ID,
		catB: f.newCategory(t, owner, "B", t0).ID,
		catC: f.newCategory(t, owner, "C", t0).ID,
	}
	utcLoc := mustLoc(t, "UTC")
	ids := sortedIDs(7)
	mk := func(i int, title string, cat uuid.UUID, p domain.PeriodInput, r *domain.RecurrenceInput) domain.Schedule {
		s := srNew(t, ids[i], owner, srInput(cat, title, p, r), utcLoc, utcLoc, t0)
		x.byTitle[title] = s
		return s
	}
	a := mk(0, "a", x.catA, srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil)
	completed := utc(2027, 3, 10, 9, 30)
	a.CompletedAt = &completed
	x.byTitle["a"] = a
	all := []domain.Schedule{
		a,
		mk(1, "b", x.catA, srPeriod("2027-03-10", "09:00", "2027-03-10", "09:30"), nil),
		mk(2, "c", x.catB, srPeriod("2027-03-09", "12:00", "2027-03-12", "12:00"), nil),
		mk(3, "d", x.catA, srPeriod("2027-03-11", "08:00", "2027-03-11", "09:00"), &domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}),
		mk(4, "e", x.catB, srPeriod("2027-03-10", "", "2027-03-10", ""), nil),
		mk(5, "f", x.catC, srPeriod("2027-03-01", "09:00", "2027-03-01", "10:00"), nil),
		mk(6, "g", x.catA, srPeriod("2027-03-10", "09:00", "2027-03-10", "09:30"), nil),
	}
	f.must(t, "일정 준비", func(ctx context.Context) error {
		for _, s := range all {
			if _, err := f.schedules.Create(ctx, s); err != nil {
				return err
			}
		}
		return nil
	})
	return x
}

func (x *srListFx) query(sort app.ScheduleSort, cats ...uuid.UUID) app.ScheduleListQuery {
	return app.ScheduleListQuery{CategoryIDs: cats, Sort: sort, TimeZone: "UTC", Now: srNow, Today: srToday}
}

func (x *srListFx) list(t *testing.T, q app.ScheduleListQuery) []app.ScheduleListItem {
	t.Helper()
	var out []app.ScheduleListItem
	x.must(t, "List", func(ctx context.Context) error {
		got, err := x.schedules.List(ctx, q)
		out = got
		return err
	})
	return out
}

func TestScheduleRepository_EP40_Q173_ListSortAndItems(t *testing.T) {
	x := newSrListFx(t)
	cats := []uuid.UUID{x.catA, x.catB}

	cases := []struct {
		name string
		sort app.ScheduleSort
		want []string
	}{
		{"startAsc: 시작 오름차순, 종료 오름차순, id", app.SortStartAsc, []string{"c", "e", "b", "g", "a", "d"}},
		{"정렬 값이 비면 startAsc", "", []string{"c", "e", "b", "g", "a", "d"}},
		{"startDesc: 시작 내림차순, 종료 오름차순, id", app.SortStartDesc, []string{"d", "b", "g", "a", "e", "c"}},
		{"endAsc: 종료 오름차순(종료 없음 맨 뒤), 시작, id", app.SortEndAsc, []string{"b", "g", "a", "e", "c", "d"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srWantStrings(t, "순서", srTitles(x.list(t, x.query(c.sort, cats...))), c.want...)
		})
	}

	t.Run("항목의 정렬 키·진행 상태·일정 값", func(t *testing.T) {
		items := x.list(t, x.query(app.SortStartAsc, cats...))
		byTitle := map[string]app.ScheduleListItem{}
		for _, it := range items {
			byTitle[it.Schedule.Title.String()] = it
		}
		wantStatus := map[string]string{"a": "COMPLETED", "b": "OVERDUE", "g": "OVERDUE", "c": "IN_PROGRESS", "d": "NOT_STARTED", "e": "IN_PROGRESS"}
		for title, want := range wantStatus {
			if got := byTitle[title].ProgressStatus; got != want {
				t.Errorf("%s 진행 상태 = %q, 기대 %q", title, got, want)
			}
		}
		for title, it := range byTitle {
			srSame(t, title, it.Schedule, x.byTitle[title])
		}
		if a := byTitle["a"]; !a.SortStart.Equal(utc(2027, 3, 10, 9, 0)) || a.SortEnd == nil || !a.SortEnd.Equal(utc(2027, 3, 10, 10, 0)) ||
			a.SortStart.Location() != time.UTC || a.SortEnd.Location() != time.UTC {
			t.Errorf("a 정렬 키 = %v ~ %v", a.SortStart, a.SortEnd)
		}
		if d := byTitle["d"]; d.SortEnd != nil {
			t.Errorf("무기한 반복의 SortEnd = %v, 기대 nil", d.SortEnd)
		}
	})

	t.Run("Q-187 종일 일정의 정렬 키는 보는 회원 시간대의 0시", func(t *testing.T) {
		q := x.query(app.SortStartAsc, x.catB)
		q.TimeZone = "Asia/Seoul"
		var e app.ScheduleListItem
		for _, it := range x.list(t, q) {
			if it.Schedule.Title.String() == "e" {
				e = it
			}
		}
		if !e.SortStart.Equal(utc(2027, 3, 9, 15, 0)) || e.SortEnd == nil || !e.SortEnd.Equal(utc(2027, 3, 10, 15, 0)) {
			t.Errorf("서울 기준 e의 정렬 키 = %v ~ %v, 기대 03-09 15:00 ~ 03-10 15:00 UTC", e.SortStart, e.SortEnd)
		}
	})

	t.Run("알 수 없는 정렬은 오류", func(t *testing.T) {
		err := x.inTx(t, func(ctx context.Context) error {
			_, err := x.schedules.List(ctx, x.query("bogus", cats...))
			return err
		})
		if err == nil {
			t.Errorf("알 수 없는 정렬이 받아들여졌다")
		}
	})
}

func TestScheduleRepository_EP40_Q173_ListCursorKeepsNilEnd(t *testing.T) {
	x := newSrListFx(t)
	q := x.query(app.SortStartAsc, x.catA, x.catB)
	items := x.list(t, q)
	idx := func(title string) int {
		for i, it := range items {
			if it.Schedule.Title.String() == title {
				return i
			}
		}
		t.Fatalf("목록에 %s가 없다", title)
		return -1
	}
	cursorOf := func(it app.ScheduleListItem) *app.ScheduleCursor {
		return &app.ScheduleCursor{Start: it.SortStart, End: it.SortEnd, ID: it.Schedule.ID}
	}

	q.Cursor = cursorOf(items[idx("a")])
	srWantStrings(t, "a 다음", srTitles(x.list(t, q)), "d")
	q.Cursor = cursorOf(items[idx("d")])
	srWantStrings(t, "종료 없음 d 다음", srTitles(x.list(t, q)))
	q.Cursor = cursorOf(items[idx("b")])
	srWantStrings(t, "b 다음(같은 키의 g는 id가 커서 뒤)", srTitles(x.list(t, q)), "g", "a", "d")
}

func TestScheduleRepository_EP40_ListFilters(t *testing.T) {
	x := newSrListFx(t)
	all := []uuid.UUID{x.catA, x.catB}

	t.Run("BR-20 카테고리 집합이 권한 범위", func(t *testing.T) {
		srWantStrings(t, "A", srTitles(x.list(t, x.query(app.SortStartAsc, x.catA))), "b", "g", "a", "d")
		srWantStrings(t, "B", srTitles(x.list(t, x.query(app.SortStartAsc, x.catB))), "c", "e")
		srWantStrings(t, "C", srTitles(x.list(t, x.query(app.SortStartAsc, x.catC))), "f")
		srWantStrings(t, "빈 집합", srTitles(x.list(t, x.query(app.SortStartAsc))))
		srWantStrings(t, "남의 카테고리", srTitles(x.list(t, x.query(app.SortStartAsc, uuid.NewV7()))))
	})

	t.Run("BR-25 진행 상태 필터", func(t *testing.T) {
		for _, c := range []struct {
			statuses []string
			want     []string
		}{
			{[]string{"COMPLETED"}, []string{"a"}},
			{[]string{"OVERDUE"}, []string{"b", "g"}},
			{[]string{"IN_PROGRESS", "NOT_STARTED"}, []string{"c", "e", "d"}},
			{[]string{"IN_PROGRESS", "COMPLETED", "OVERDUE", "NOT_STARTED"}, []string{"c", "e", "b", "g", "a", "d"}},
		} {
			q := x.query(app.SortStartAsc, all...)
			q.Statuses = c.statuses
			srWantStrings(t, fmt.Sprint(c.statuses), srTitles(x.list(t, q)), c.want...)
		}
	})

	t.Run("BR-29 기간 필터는 겹치는 일정(종일은 날짜 비교, 반복은 넓게 거른 후보)", func(t *testing.T) {
		q := x.query(app.SortStartAsc, all...)
		q.Period = &app.Period{Start: utc(2027, 3, 10, 0, 0), End: utc(2027, 3, 11, 0, 0), StartDate: srToday, EndDate: srToday}
		srWantStrings(t, "03-10", srTitles(x.list(t, q)), "c", "e", "b", "g", "a")

		q.Period = &app.Period{Start: utc(2027, 3, 12, 0, 0), End: utc(2027, 3, 13, 0, 0),
			StartDate: srDate(2027, time.March, 12), EndDate: srDate(2027, time.March, 12)}
		srWantStrings(t, "03-12", srTitles(x.list(t, q)), "c", "d")

		q.Period = &app.Period{Start: utc(2027, 3, 20, 0, 0), End: utc(2027, 3, 21, 0, 0),
			StartDate: srDate(2027, time.March, 20), EndDate: srDate(2027, time.March, 20)}
		srWantStrings(t, "03-20(무기한 반복만)", srTitles(x.list(t, q)), "d")
	})

	t.Run("기간과 진행 상태·카테고리를 함께 건다", func(t *testing.T) {
		q := x.query(app.SortEndAsc, x.catA)
		q.Statuses = []string{"OVERDUE"}
		q.Period = &app.Period{Start: utc(2027, 3, 10, 0, 0), End: utc(2027, 3, 11, 0, 0), StartDate: srToday, EndDate: srToday}
		srWantStrings(t, "조합", srTitles(x.list(t, q)), "b", "g")
	})
}

func TestScheduleRepository_EP40_Q173_ListCursorPagingReads101(t *testing.T) {
	f := newSrFx(t)
	owner := insertActiveMember(t, f.pool, "alice01")
	cat := f.newCategory(t, owner, "Bulk", t0).ID
	utcLoc := mustLoc(t, "UTC")

	const total = 105
	ids := sortedIDs(total)
	f.must(t, "일정 105건 준비", func(ctx context.Context) error {
		for i := range total {
			// 세 건씩 같은 시작·종료를 가져 id 순서 비교가 쓰이게 한다.
			m := i / 3
			p := srPeriod("2027-04-01", fmt.Sprintf("00:%02d", m), "2027-04-01", fmt.Sprintf("01:%02d", m))
			s := srNew(t, ids[i], owner, srInput(cat, fmt.Sprintf("p%03d", i), p, nil), utcLoc, utcLoc, t0)
			if _, err := f.schedules.Create(ctx, s); err != nil {
				return err
			}
		}
		return nil
	})

	ascending := slices.Clone(ids)
	descending := slices.Clone(ids)
	index := map[uuid.UUID]int{}
	for i, id := range ids {
		index[id] = i
	}
	slices.SortStableFunc(descending, func(a, b uuid.UUID) int { return index[b]/3 - index[a]/3 })

	for _, c := range []struct {
		sort app.ScheduleSort
		want []uuid.UUID
	}{
		{app.SortStartAsc, ascending},
		{app.SortStartDesc, descending},
		{app.SortEndAsc, ascending},
	} {
		t.Run(string(c.sort), func(t *testing.T) {
			var got []uuid.UUID
			var cursor *app.ScheduleCursor
			for page := range 4 {
				var items []app.ScheduleListItem
				f.must(t, "List", func(ctx context.Context) error {
					out, err := f.schedules.List(ctx, app.ScheduleListQuery{
						CategoryIDs: []uuid.UUID{cat}, Sort: c.sort, Cursor: cursor,
						TimeZone: "UTC", Now: srNow, Today: srToday,
					})
					items = out
					return err
				})
				if page == 0 && len(items) != app.ScheduleListLimit+1 {
					t.Fatalf("첫 쪽 건수 = %d, 기대 %d(100건 + 다음 쪽 표시 1건)", len(items), app.ScheduleListLimit+1)
				}
				take := min(len(items), app.ScheduleListLimit)
				for _, it := range items[:take] {
					got = append(got, it.Schedule.ID)
				}
				if len(items) <= app.ScheduleListLimit {
					if page != 1 || len(items) != total-app.ScheduleListLimit {
						t.Errorf("마지막 쪽 = %d쪽 %d건, 기대 1쪽(0부터) %d건", page, len(items), total-app.ScheduleListLimit)
					}
					break
				}
				last := items[take-1]
				cursor = &app.ScheduleCursor{Start: last.SortStart, End: last.SortEnd, ID: last.Schedule.ID}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("쪽을 이은 순서가 기대와 다르다(%d건 중 처음 다른 위치 %d)", len(got), srFirstDiff(got, c.want))
			}
		})
	}
}

func srFirstDiff(a, b []uuid.UUID) int {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

// ---------------------------------------------------------------------
// 캘린더 후보·필터 선택지(EP-50, EP-51)
// ---------------------------------------------------------------------

func TestScheduleRepository_EP50_BR29_CalendarCandidates(t *testing.T) {
	x := newSrListFx(t)
	all := []uuid.UUID{x.catA, x.catB}
	candidates := func(t *testing.T, p app.Period, cats ...uuid.UUID) []domain.Schedule {
		t.Helper()
		var out []domain.Schedule
		x.must(t, "CalendarCandidates", func(ctx context.Context) error {
			got, err := x.schedules.CalendarCandidates(ctx, app.CalendarQuery{CategoryIDs: cats, Period: p})
			out = got
			return err
		})
		return out
	}
	day := app.Period{Start: utc(2027, 3, 10, 0, 0), End: utc(2027, 3, 11, 0, 0), StartDate: srToday, EndDate: srToday}

	t.Run("03-10: 겹치는 일정만(반복 d는 03-11 시작이라 빠짐)", func(t *testing.T) {
		got := candidates(t, day, all...)
		srWantStrings(t, "후보", srSorted(srScheduleTitles(got)), "a", "b", "c", "e", "g")
		for _, s := range got {
			srSame(t, s.Title.String(), s, x.byTitle[s.Title.String()])
		}
	})

	t.Run("카테고리 집합으로 권한 범위를 좁힌다", func(t *testing.T) {
		srWantStrings(t, "A", srSorted(srScheduleTitles(candidates(t, day, x.catA))), "a", "b", "g")
		srWantStrings(t, "빈 집합", srScheduleTitles(candidates(t, day)))
	})

	t.Run("03-12: 반복 후보 d와 걸친 일정 c", func(t *testing.T) {
		p := app.Period{Start: utc(2027, 3, 12, 0, 0), End: utc(2027, 3, 13, 0, 0),
			StartDate: srDate(2027, time.March, 12), EndDate: srDate(2027, time.March, 12)}
		got := candidates(t, p, all...)
		srWantStrings(t, "후보", srSorted(srScheduleTitles(got)), "c", "d")
		for _, s := range got {
			if s.Title.String() == "d" && (s.Recurrence == nil || s.Recurrence.Frequency != domain.FrequencyDaily) {
				t.Errorf("반복 후보의 반복 규칙 = %+v", s.Recurrence)
			}
		}
	})

	t.Run("조회 시작 직전에 끝난 일정은 후보가 아니다", func(t *testing.T) {
		p := app.Period{Start: utc(2027, 3, 14, 0, 0), End: utc(2027, 3, 15, 0, 0),
			StartDate: srDate(2027, time.March, 14), EndDate: srDate(2027, time.March, 14)}
		srWantStrings(t, "후보", srScheduleTitles(candidates(t, p, all...)), "d")
	})
}

func TestScheduleRepository_EP51_BR18_CategoryOptions(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	bob := insertActiveMember(t, f.pool, "bob01")
	aliceWork := f.newCategory(t, alice, "Work", t0)
	aliceHome := f.newCategory(t, alice, "Home", t0.Add(time.Hour))
	bobWork := f.newCategory(t, bob, "Work", t0)
	var aliceDef, bobDef domain.Category
	f.must(t, "기본 카테고리", func(ctx context.Context) error {
		var err error
		if aliceDef, err = f.cats.CreateDefault(ctx, uuid.NewV7(), alice, t0.Add(2*time.Hour)); err != nil {
			return err
		}
		bobDef, err = f.cats.CreateDefault(ctx, uuid.NewV7(), bob, t0.Add(2*time.Hour))
		return err
	})

	idsOf := func(opts []app.CategoryOption) []uuid.UUID {
		out := make([]uuid.UUID, len(opts))
		for i, o := range opts {
			out[i] = o.ID
		}
		return out
	}

	t.Run("OwnerCategoryOptions: 기본 먼저, 만든 순서, 남의 것 제외", func(t *testing.T) {
		var got []app.CategoryOption
		f.must(t, "OwnerCategoryOptions", func(ctx context.Context) error {
			out, err := f.schedules.OwnerCategoryOptions(ctx, alice)
			got = out
			return err
		})
		want := []uuid.UUID{aliceDef.ID, aliceWork.ID, aliceHome.ID}
		if !slices.Equal(idsOf(got), want) {
			t.Fatalf("순서 = %v, 기대 %v", idsOf(got), want)
		}
		if got[0].Name != "기본" || !got[0].IsDefault || got[1].IsDefault || got[1].Name != "Work" || got[0].OwnerID != alice {
			t.Errorf("선택지 값 = %+v", got)
		}
		f.must(t, "없는 회원", func(ctx context.Context) error {
			out, err := f.schedules.OwnerCategoryOptions(ctx, uuid.NewV7())
			if err != nil || len(out) != 0 {
				t.Errorf("카테고리 없는 회원 = %v, %v", out, err)
			}
			return nil
		})
	})

	t.Run("CategoryOptionsByIDs: 소유자·기본·만든 순서, 없는 ID는 빠짐", func(t *testing.T) {
		var got []app.CategoryOption
		f.must(t, "CategoryOptionsByIDs", func(ctx context.Context) error {
			out, err := f.schedules.CategoryOptionsByIDs(ctx, []uuid.UUID{bobWork.ID, aliceHome.ID, uuid.NewV7(), bobDef.ID, aliceDef.ID})
			got = out
			return err
		})
		aliceList := []uuid.UUID{aliceDef.ID, aliceHome.ID}
		bobList := []uuid.UUID{bobDef.ID, bobWork.ID}
		want := append(slices.Clone(aliceList), bobList...)
		if bytes.Compare(bob[:], alice[:]) < 0 {
			want = append(slices.Clone(bobList), aliceList...)
		}
		if !slices.Equal(idsOf(got), want) {
			t.Errorf("순서 = %v, 기대 %v", idsOf(got), want)
		}
		for _, o := range got {
			if o.ID == bobWork.ID && (o.OwnerID != bob || o.Name != "Work" || o.IsDefault) {
				t.Errorf("bob Work 선택지 = %+v", o)
			}
		}
	})

	t.Run("빈 ID 목록은 빈 결과", func(t *testing.T) {
		f.must(t, "CategoryOptionsByIDs(빈)", func(ctx context.Context) error {
			out, err := f.schedules.CategoryOptionsByIDs(ctx, nil)
			if err != nil || len(out) != 0 {
				t.Errorf("빈 ID 결과 = %v, %v", out, err)
			}
			return nil
		})
	})
}

// ---------------------------------------------------------------------
// 완료 기록(UC-11, BR-24, BR-60, Q-32, Q-139)
// ---------------------------------------------------------------------

type srCompletionFx struct {
	*srFx
	alice, bob                    uuid.UUID
	catA, catB                    uuid.UUID
	rec, single, timedRec, bobRec uuid.UUID
}

func newSrCompletionFx(t *testing.T) *srCompletionFx {
	t.Helper()
	f := newSrFx(t)
	x := &srCompletionFx{srFx: f}
	x.alice = insertActiveMember(t, f.pool, "alice01")
	x.bob = insertActiveMember(t, f.pool, "bob01")
	x.catA = f.newCategory(t, x.alice, "Work", t0).ID
	x.catB = f.newCategory(t, x.bob, "Work", t0).ID
	seoul := mustLoc(t, "Asia/Seoul")
	daily := &domain.RecurrenceInput{Frequency: "DAILY", EndType: "NONE"}
	timed := srPeriod("2027-03-01", "09:00", "2027-03-01", "10:00")
	allDay := srPeriod("2027-03-01", "", "2027-03-01", "")
	x.rec = f.create(t, srNew(t, uuid.NewV7(), x.alice, srInput(x.catA, "종일 반복", allDay, daily), seoul, seoul, t0)).ID
	x.single = f.create(t, srNew(t, uuid.NewV7(), x.alice, srInput(x.catA, "단일", timed, nil), seoul, seoul, t0)).ID
	x.timedRec = f.create(t, srNew(t, uuid.NewV7(), x.alice, srInput(x.catA, "시각 반복", timed, daily), seoul, seoul, t0)).ID
	x.bobRec = f.create(t, srNew(t, uuid.NewV7(), x.bob, srInput(x.catB, "남의 반복", allDay, daily), seoul, seoul, t0)).ID
	return x
}

func srMar(d int) localtime.Date { return srDate(2027, time.March, d) }

func (x *srCompletionFx) set(t *testing.T, owner, id uuid.UUID, d int, now time.Time) bool {
	t.Helper()
	var created bool
	x.must(t, "Set", func(ctx context.Context) error {
		ok, err := x.completions.Set(ctx, owner, id, srMar(d), now)
		created = ok
		return err
	})
	return created
}

func (x *srCompletionFx) list(t *testing.T, owner, id uuid.UUID) []app.Completion {
	t.Helper()
	var out []app.Completion
	x.must(t, "ListBySchedule", func(ctx context.Context) error {
		got, err := x.completions.ListBySchedule(ctx, owner, id)
		out = got
		return err
	})
	return out
}

func srDays(cs []app.Completion) []int {
	out := make([]int, len(cs))
	for i, c := range cs {
		out[i] = c.OccurrenceDate.Day
	}
	return out
}

func srWantInts(t *testing.T, label string, got []int, want ...int) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, 기대 %v", label, got, want)
	}
}

func TestCompletionRepository_BR24_Q32_SetClearAndDeletes(t *testing.T) {
	x := newSrCompletionFx(t)

	t.Run("Set은 새로 만들면 true, 이미 있으면 false이고 완료 시각은 그대로", func(t *testing.T) {
		if !x.set(t, x.alice, x.rec, 3, t0) {
			t.Errorf("처음 표시가 false")
		}
		if x.set(t, x.alice, x.rec, 3, t0.Add(5*time.Hour)) {
			t.Errorf("이미 완료인 회차가 true")
		}
		if !x.set(t, x.alice, x.rec, 1, t0.Add(time.Hour)) || !x.set(t, x.alice, x.rec, 2, t0.Add(2*time.Hour)) {
			t.Errorf("새 회차 표시가 false")
		}
		got := x.list(t, x.alice, x.rec)
		srWantInts(t, "회차 시작 일자 순", srDays(got), 1, 2, 3)
		for _, c := range got {
			if c.ScheduleID != x.rec || c.OccurrenceDate.Year != 2027 || c.OccurrenceDate.Month != time.March || !srIsUTC(c.CompletedAt) {
				t.Errorf("완료 기록 = %+v", c)
			}
		}
		if !got[2].CompletedAt.Equal(t0) || !got[0].CompletedAt.Equal(t0.Add(time.Hour)) {
			t.Errorf("완료 시각 = %v / %v, 기대 %v / %v", got[2].CompletedAt, got[0].CompletedAt, t0, t0.Add(time.Hour))
		}
	})

	t.Run("단일 일정·남의 일정·없는 일정은 false이고 기록이 생기지 않는다", func(t *testing.T) {
		if x.set(t, x.alice, x.single, 1, t0) {
			t.Errorf("단일 일정 Set이 true")
		}
		if x.set(t, x.bob, x.rec, 9, t0) {
			t.Errorf("남의 일정 Set이 true")
		}
		if x.set(t, x.alice, uuid.NewV7(), 1, t0) {
			t.Errorf("없는 일정 Set이 true")
		}
		if n := countRows(t, x.pool, `SELECT count(*) FROM schedule_completions WHERE schedule_id = $1`, x.single); n != 0 {
			t.Errorf("단일 일정에 완료 기록 %d건", n)
		}
		srWantInts(t, "rec의 기록", srDays(x.list(t, x.alice, x.rec)), 1, 2, 3)
	})

	t.Run("ListBySchedule은 남의 일정이면 빈 결과", func(t *testing.T) {
		if got := x.list(t, x.bob, x.rec); len(got) != 0 {
			t.Errorf("남의 일정 기록 = %v", got)
		}
		if got := x.list(t, x.alice, x.single); len(got) != 0 {
			t.Errorf("단일 일정 기록 = %v", got)
		}
	})

	t.Run("Clear는 지웠으면 true, 이미 해제·남의 일정이면 false", func(t *testing.T) {
		x.must(t, "Clear", func(ctx context.Context) error {
			if ok, err := x.completions.Clear(ctx, x.bob, x.rec, srMar(2)); err != nil || ok {
				t.Errorf("남의 일정 Clear = %v, %v", ok, err)
			}
			if ok, err := x.completions.Clear(ctx, x.alice, x.rec, srMar(2)); err != nil || !ok {
				t.Errorf("Clear = %v, %v, 기대 true", ok, err)
			}
			if ok, err := x.completions.Clear(ctx, x.alice, x.rec, srMar(2)); err != nil || ok {
				t.Errorf("이미 해제된 Clear = %v, %v, 기대 false", ok, err)
			}
			if ok, err := x.completions.Clear(ctx, x.alice, x.rec, srMar(20)); err != nil || ok {
				t.Errorf("없는 회차 Clear = %v, %v, 기대 false", ok, err)
			}
			return nil
		})
		srWantInts(t, "Clear 뒤", srDays(x.list(t, x.alice, x.rec)), 1, 3)
	})

	t.Run("Q-139 DeleteDates는 지운 건수를 돌려준다", func(t *testing.T) {
		x.set(t, x.alice, x.rec, 4, t0)
		x.set(t, x.alice, x.rec, 5, t0)
		x.must(t, "DeleteDates", func(ctx context.Context) error {
			if n, err := x.completions.DeleteDates(ctx, x.alice, x.rec, nil); err != nil || n != 0 {
				t.Errorf("빈 목록 DeleteDates = %d, %v", n, err)
			}
			if n, err := x.completions.DeleteDates(ctx, x.bob, x.rec, []localtime.Date{srMar(1), srMar(3)}); err != nil || n != 0 {
				t.Errorf("남의 일정 DeleteDates = %d, %v", n, err)
			}
			if n, err := x.completions.DeleteDates(ctx, x.alice, x.rec, []localtime.Date{srMar(1), srMar(4), srMar(25)}); err != nil || n != 2 {
				t.Errorf("DeleteDates = %d, %v, 기대 2(없는 회차는 세지 않음)", n, err)
			}
			return nil
		})
		srWantInts(t, "DeleteDates 뒤", srDays(x.list(t, x.alice, x.rec)), 3, 5)
	})

	t.Run("BR-60 DeleteAll은 일정의 기록 전체만 지운다", func(t *testing.T) {
		x.set(t, x.bob, x.bobRec, 1, t0)
		x.must(t, "DeleteAll", func(ctx context.Context) error {
			if n, err := x.completions.DeleteAll(ctx, x.bob, x.rec); err != nil || n != 0 {
				t.Errorf("남의 일정 DeleteAll = %d, %v", n, err)
			}
			if n, err := x.completions.DeleteAll(ctx, x.alice, x.rec); err != nil || n != 2 {
				t.Errorf("DeleteAll = %d, %v, 기대 2", n, err)
			}
			if n, err := x.completions.DeleteAll(ctx, x.alice, x.rec); err != nil || n != 0 {
				t.Errorf("재실행 DeleteAll = %d, %v, 기대 0", n, err)
			}
			return nil
		})
		if got := x.list(t, x.alice, x.rec); len(got) != 0 {
			t.Errorf("DeleteAll 뒤 기록 = %v", got)
		}
		srWantInts(t, "다른 일정의 기록은 유지", srDays(x.list(t, x.bob, x.bobRec)), 1)
	})
}

func TestCompletionRepository_EP50_ListForCalendarAndOwnerTimedRecurring(t *testing.T) {
	x := newSrCompletionFx(t)
	for _, d := range []int{8, 9, 12, 13, 14} {
		x.set(t, x.alice, x.rec, d, t0)
	}
	x.set(t, x.bob, x.bobRec, 10, t0)
	x.set(t, x.alice, x.timedRec, 6, t0.Add(time.Hour))
	x.set(t, x.alice, x.timedRec, 5, t0)

	type key struct {
		id  uuid.UUID
		day int
	}
	keys := func(cs []app.Completion) []key {
		out := make([]key, len(cs))
		for i, c := range cs {
			out[i] = key{c.ScheduleID, c.OccurrenceDate.Day}
		}
		return out
	}
	window := app.Period{StartDate: srMar(10), EndDate: srMar(12)}
	calendar := func(t *testing.T, q app.CalendarCompletionQuery) []app.Completion {
		t.Helper()
		var out []app.Completion
		x.must(t, "ListForCalendar", func(ctx context.Context) error {
			got, err := x.completions.ListForCalendar(ctx, q)
			out = got
			return err
		})
		return out
	}

	t.Run("조회 기간 앞뒤 하루를 읽고 권한 범위 카테고리로 거른다", func(t *testing.T) {
		got := calendar(t, app.CalendarCompletionQuery{
			ScheduleIDs: []uuid.UUID{x.rec, x.bobRec, x.single}, CategoryIDs: []uuid.UUID{x.catA}, Period: window,
		})
		want := []key{{x.rec, 9}, {x.rec, 12}, {x.rec, 13}}
		if !slices.Equal(keys(got), want) {
			t.Errorf("완료 기록 = %v, 기대 %v(03-09 ~ 03-13)", keys(got), want)
		}
		for _, c := range got {
			if !srIsUTC(c.CompletedAt) || !c.CompletedAt.Equal(t0) {
				t.Errorf("완료 시각 = %v", c.CompletedAt)
			}
		}
	})

	t.Run("여러 카테고리는 일정 id, 일자 순", func(t *testing.T) {
		got := calendar(t, app.CalendarCompletionQuery{
			ScheduleIDs: []uuid.UUID{x.rec, x.bobRec}, CategoryIDs: []uuid.UUID{x.catA, x.catB}, Period: window,
		})
		want := []key{{x.rec, 9}, {x.rec, 12}, {x.rec, 13}, {x.bobRec, 10}}
		slices.SortFunc(want, func(a, b key) int {
			if c := bytes.Compare(a.id[:], b.id[:]); c != 0 {
				return c
			}
			return a.day - b.day
		})
		if !slices.Equal(keys(got), want) {
			t.Errorf("완료 기록 = %v, 기대 %v", keys(got), want)
		}
	})

	t.Run("일정 목록이나 카테고리 집합이 비면 빈 결과", func(t *testing.T) {
		if got := calendar(t, app.CalendarCompletionQuery{CategoryIDs: []uuid.UUID{x.catA}, Period: window}); len(got) != 0 {
			t.Errorf("일정 없음 = %v", got)
		}
		if got := calendar(t, app.CalendarCompletionQuery{ScheduleIDs: []uuid.UUID{x.rec}, Period: window}); len(got) != 0 {
			t.Errorf("카테고리 없음 = %v", got)
		}
	})

	t.Run("ListByOwnerTimedRecurring은 소유자의 시각 반복 일정 기록만(일정·일자 순)", func(t *testing.T) {
		var got []app.Completion
		x.must(t, "ListByOwnerTimedRecurring", func(ctx context.Context) error {
			out, err := x.completions.ListByOwnerTimedRecurring(ctx, x.alice)
			got = out
			return err
		})
		want := []key{{x.timedRec, 5}, {x.timedRec, 6}}
		if !slices.Equal(keys(got), want) {
			t.Errorf("완료 기록 = %v, 기대 %v(종일 반복·남의 일정 제외)", keys(got), want)
		}
		x.must(t, "남의 시각 반복 없음", func(ctx context.Context) error {
			out, err := x.completions.ListByOwnerTimedRecurring(ctx, x.bob)
			if err != nil || len(out) != 0 {
				t.Errorf("시각 반복이 없는 회원 = %v, %v", out, err)
			}
			return nil
		})
	})
}

// ---------------------------------------------------------------------
// 트랜잭션 밖 호출(DEP-05)
// ---------------------------------------------------------------------

// srCalls는 저장소의 모든 메서드를 한 번씩 부르는 표를 만든다. 호출은 ctx의 트랜잭션에서 실행된다.
func srCalls(t *testing.T, schedules *schedulepg.ScheduleRepository, completions *schedulepg.CompletionRepository) func(ctx context.Context) []srCall {
	t.Helper()
	owner, id, cat := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	seoul := mustLoc(t, "Asia/Seoul")
	s := srNew(t, id, owner, srInput(cat, "x", srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00"), nil), seoul, seoul, t0)
	period := s.Period
	date := srMar(1)

	return func(ctx context.Context) []srCall {
		return []srCall{
			{"Schedules.Create", func() error { _, err := schedules.Create(ctx, s); return err }},
			{"Schedules.ByID", func() error { _, err := schedules.ByID(ctx, owner, id); return err }},
			{"Schedules.LockForUpdate", func() error { _, err := schedules.LockForUpdate(ctx, owner, id); return err }},
			{"Schedules.Update", func() error { _, err := schedules.Update(ctx, s); return err }},
			{"Schedules.Delete", func() error { return schedules.Delete(ctx, owner, id) }},
			{"Schedules.MovePeriod", func() error { return schedules.MovePeriod(ctx, owner, id, period, t0) }},
			{"Schedules.SetCompletedAt", func() error { return schedules.SetCompletedAt(ctx, owner, id, nil, t0) }},
			{"Schedules.SetMatchedCompletionCount", func() error { return schedules.SetMatchedCompletionCount(ctx, owner, id, 1, t0) }},
			{"Schedules.LockOwnerTimedRecurring", func() error { _, err := schedules.LockOwnerTimedRecurring(ctx, owner); return err }},
			{"Schedules.UpdateBaseTimeZone", func() error {
				return schedules.UpdateBaseTimeZone(ctx, owner, id, domain.SeriesDerived{BaseTimeZone: "UTC"}, t0)
			}},
			{"Schedules.List", func() error {
				_, err := schedules.List(ctx, app.ScheduleListQuery{CategoryIDs: []uuid.UUID{cat}, Sort: app.SortStartAsc})
				return err
			}},
			{"Schedules.CalendarCandidates", func() error {
				_, err := schedules.CalendarCandidates(ctx, app.CalendarQuery{CategoryIDs: []uuid.UUID{cat}})
				return err
			}},
			{"Schedules.OwnerCategoryOptions", func() error { _, err := schedules.OwnerCategoryOptions(ctx, owner); return err }},
			{"Schedules.CategoryOptionsByIDs", func() error { _, err := schedules.CategoryOptionsByIDs(ctx, []uuid.UUID{cat}); return err }},
			{"Completions.ListBySchedule", func() error { _, err := completions.ListBySchedule(ctx, owner, id); return err }},
			{"Completions.ListByOwnerTimedRecurring", func() error { _, err := completions.ListByOwnerTimedRecurring(ctx, owner); return err }},
			{"Completions.ListForCalendar", func() error {
				_, err := completions.ListForCalendar(ctx, app.CalendarCompletionQuery{ScheduleIDs: []uuid.UUID{id}, CategoryIDs: []uuid.UUID{cat}})
				return err
			}},
			{"Completions.Set", func() error { _, err := completions.Set(ctx, owner, id, date, t0); return err }},
			{"Completions.Clear", func() error { _, err := completions.Clear(ctx, owner, id, date); return err }},
			{"Completions.DeleteDates", func() error { _, err := completions.DeleteDates(ctx, owner, id, []localtime.Date{date}); return err }},
			{"Completions.DeleteAll", func() error { _, err := completions.DeleteAll(ctx, owner, id); return err }},
		}
	}
}

// srCall은 저장소 메서드 호출 하나다.
type srCall struct {
	name string
	call func() error
}

func TestRepositories_DEP05_OutsideTransactionIsErrNoTransaction(t *testing.T) {
	tx := db.NewTxManager(nil, db.NewErrorMapper()) // 트랜잭션을 시작하지 않으므로 풀이 필요 없다.
	mk := srCalls(t, schedulepg.NewScheduleRepository(tx), schedulepg.NewCompletionRepository(tx))
	for _, c := range mk(context.Background()) {
		t.Run(c.name, func(t *testing.T) {
			if err := c.call(); !errors.Is(err, db.ErrNoTransaction) {
				t.Errorf("기대 db.ErrNoTransaction, 실제 %v", err)
			}
		})
	}
}

// 쿼리 실행이 실패하면 오류가 ErrNotFound로 오인되지 않고 원인을 잃지 않은 채 올라간다(CODE-06).
func TestRepositories_CODE06_QueryFailureKeepsCause(t *testing.T) {
	f := newSrFx(t)
	mk := srCalls(t, f.schedules, f.completions)
	for _, c := range mk(context.Background()) {
		t.Run(c.name, func(t *testing.T) {
			sentinel := errors.New("rollback")
			var got error
			err := f.inTx(t, func(ctx context.Context) error {
				canceled, cancel := context.WithCancel(ctx)
				cancel()
				for _, c2 := range mk(canceled) {
					if c2.name == c.name {
						got = c2.call()
					}
				}
				return sentinel
			})
			if !errors.Is(err, sentinel) {
				t.Fatalf("트랜잭션 오류 = %v", err)
			}
			if !errors.Is(got, context.Canceled) || errors.Is(got, app.ErrNotFound) || errors.Is(got, db.ErrNoTransaction) {
				t.Errorf("기대 context.Canceled를 감싼 오류, 실제 %v", got)
			}
		})
	}
}

func TestScheduleRepository_BR40_BR41_Q94_SharedByIDOnlyInsideScope(t *testing.T) {
	f := newSrFx(t)
	alice := insertActiveMember(t, f.pool, "alice01")
	shared := f.newCategory(t, alice, "공유", t0).ID
	hidden := f.newCategory(t, alice, "비공개", t0).ID
	seoul := mustLoc(t, "Asia/Seoul")
	in := srPeriod("2027-03-10", "09:00", "2027-03-10", "10:00")
	s := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(shared, "공유 일정", in, nil), seoul, seoul, t0))
	h := f.create(t, srNew(t, uuid.NewV7(), alice, srInput(hidden, "비공개 일정", in, nil), seoul, seoul, t0))

	err := f.inTx(t, func(ctx context.Context) error {
		got, e1 := f.schedules.SharedByID(ctx, []uuid.UUID{shared}, s.ID)
		if e1 != nil || got.ID != s.ID || got.OwnerID != alice {
			t.Errorf("SharedByID(범위 안) = %v, %v", got.ID, e1)
		}
		_, e2 := f.schedules.SharedByID(ctx, []uuid.UUID{shared}, h.ID)
		srWantNotFound(t, "SharedByID(범위 밖 카테고리)", e2)
		_, e3 := f.schedules.SharedByID(ctx, nil, s.ID)
		srWantNotFound(t, "SharedByID(빈 범위)", e3)
		_, e4 := f.schedules.SharedByID(ctx, []uuid.UUID{shared}, uuid.NewV7())
		srWantNotFound(t, "SharedByID(없는 일정)", e4)
		return nil
	})
	if err != nil {
		t.Fatalf("트랜잭션 실패: %v", err)
	}
}
