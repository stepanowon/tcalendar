// 카테고리 유스케이스(BE-19) 단위 시험. 가짜 포트로 도메인 규칙과 호출 순서를 확인한다.
// 기대 동작은 BR-10, BR-12~BR-16, Q-85, Q-92, Q-94, UC-05~UC-07, PRD AC-12~AC-17에서 옮겼다.
package app_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/app"
	"tcalendar/backend/internal/schedule/domain"
)

var catT0 = time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)

// fieldErr는 필드 오류가 만족하는 모양이다(httpx가 읽는 것과 같다).
type fieldErr interface {
	error
	Field() string
	Code() string
	Params() map[string]any
}

type coded interface {
	error
	Code() string
}

// callLog는 여러 가짜가 공유하는 호출 기록이다.
type callLog struct{ calls []string }

func (l *callLog) add(s string) { l.calls = append(l.calls, s) }

// stubTx는 fn을 그대로 실행하고 호출 수를 센다.
type stubTx struct {
	log *callLog
	n   int
	err error
}

func (s *stubTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	s.n++
	if s.err != nil {
		return s.err
	}
	return fn(ctx)
}

// memCats는 카테고리 서비스가 쓰는 메서드만 구현한 메모리 저장소다. 나머지는 내장 인터페이스라 호출되면 패닉한다.
type memCats struct {
	app.Categories
	log *callLog

	rows      []app.CategorySummary
	countOf   int
	moved     int64
	listErr   error
	createErr error
	renameErr error
	moveErr   error
	deleteErr error
	countErr  error
	defaultE  error

	created domain.Category
	renamed domain.Category
}

func (m *memCats) find(owner, id uuid.UUID) (domain.Category, bool) {
	for _, r := range m.rows {
		if r.ID == id && r.OwnerID == owner {
			return r.Category, true
		}
	}
	return domain.Category{}, false
}

func (m *memCats) ListByOwner(_ context.Context, owner uuid.UUID) ([]app.CategorySummary, error) {
	m.log.add("ListByOwner")
	if m.listErr != nil {
		return nil, m.listErr
	}
	var out []app.CategorySummary
	for _, r := range m.rows {
		if r.OwnerID == owner {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memCats) Create(_ context.Context, c domain.Category) (domain.Category, error) {
	m.log.add("Create")
	m.created = c
	if m.createErr != nil {
		return domain.Category{}, m.createErr
	}
	return c, nil
}

func (m *memCats) LockForUpdate(_ context.Context, owner, id uuid.UUID) (domain.Category, error) {
	m.log.add("LockForUpdate")
	c, ok := m.find(owner, id)
	if !ok {
		return domain.Category{}, app.ErrNotFound
	}
	return c, nil
}

func (m *memCats) ByID(_ context.Context, owner, id uuid.UUID) (domain.Category, error) {
	m.log.add("ByID")
	c, ok := m.find(owner, id)
	if !ok {
		return domain.Category{}, app.ErrNotFound
	}
	return c, nil
}

func (m *memCats) DefaultByOwner(_ context.Context, owner uuid.UUID) (domain.Category, error) {
	m.log.add("DefaultByOwner")
	if m.defaultE != nil {
		return domain.Category{}, m.defaultE
	}
	for _, r := range m.rows {
		if r.OwnerID == owner && r.IsDefault {
			return r.Category, nil
		}
	}
	return domain.Category{}, app.ErrNotFound
}

func (m *memCats) CountSchedules(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	m.log.add("CountSchedules")
	return m.countOf, m.countErr
}

func (m *memCats) Rename(_ context.Context, c domain.Category) error {
	m.log.add("Rename")
	m.renamed = c
	return m.renameErr
}

func (m *memCats) MoveSchedulesToDefault(context.Context, uuid.UUID, uuid.UUID, time.Time) (int64, error) {
	m.log.add("MoveSchedulesToDefault")
	return m.moved, m.moveErr
}

func (m *memCats) Delete(context.Context, uuid.UUID, uuid.UUID) error {
	m.log.add("Delete")
	return m.deleteErr
}

type recEvents struct {
	log  *callLog
	err  error
	cid  uuid.UUID
	own  uuid.UUID
	at   time.Time
	call int
}

func (r *recEvents) CategoryDeleted(_ context.Context, cid, owner uuid.UUID, at time.Time) error {
	r.log.add("CategoryDeleted")
	r.call++
	r.cid, r.own, r.at = cid, owner, at
	return r.err
}

type stubShares struct {
	log                *callLog
	res                app.ShareImpact
	err                error
	owner, cid, defCID uuid.UUID
}

func (s *stubShares) ForDeletion(_ context.Context, owner, cid, def uuid.UUID) (app.ShareImpact, error) {
	s.log.add("ForDeletion")
	s.owner, s.cid, s.defCID = owner, cid, def
	return s.res, s.err
}

type catEnv struct {
	svc    *app.CategoryService
	log    *callLog
	tx     *stubTx
	cats   *memCats
	events *recEvents
	shares *stubShares
	owner  uuid.UUID
	other  uuid.UUID
	def    domain.Category
	work   domain.Category
	theirs domain.Category
}

func mkCat(t *testing.T, owner uuid.UUID, name string, isDefault bool) domain.Category {
	t.Helper()
	n, err := domain.NewCategoryName(name)
	if err != nil {
		t.Fatal(err)
	}
	return domain.Category{ID: uuid.NewV7(), OwnerID: owner, Name: n, IsDefault: isDefault, CreatedAt: catT0, UpdatedAt: catT0}
}

func newCatEnv(t *testing.T) *catEnv {
	t.Helper()
	log := &callLog{}
	e := &catEnv{log: log, owner: uuid.NewV7(), other: uuid.NewV7()}
	e.def = mkCat(t, e.owner, "기본", true)
	e.work = mkCat(t, e.owner, "Work", false)
	e.theirs = mkCat(t, e.other, "Theirs", false)
	e.tx = &stubTx{log: log}
	e.cats = &memCats{log: log, countOf: 3, rows: []app.CategorySummary{
		{Category: e.def, ScheduleCount: 1}, {Category: e.work, ScheduleCount: 3}, {Category: e.theirs},
	}}
	e.events = &recEvents{log: log}
	e.shares = &stubShares{log: log}
	e.svc = app.NewCategories(app.CategoriesDeps{
		Tx: e.tx, Categories: e.cats, Shares: e.shares, Events: e.events,
		Clock: fixedClock{catT0.Add(time.Hour)}, NewID: func() uuid.UUID { return uuid.NewV7() },
	})
	return e
}

func requireCode(t *testing.T, err error, want string) {
	t.Helper()
	var ce coded
	if !errors.As(err, &ce) || ce.Code() != want {
		t.Fatalf("err = %v, want code %s", err, want)
	}
}

func requireFieldErr(t *testing.T, err error, field, code string) fieldErr {
	t.Helper()
	var fe fieldErr
	if !errors.As(err, &fe) {
		t.Fatalf("err = %v, want 필드 오류", err)
	}
	if fe.Field() != field || fe.Code() != code {
		t.Fatalf("필드 오류 = %s/%s, want %s/%s", fe.Field(), fe.Code(), field, code)
	}
	return fe
}

func TestCategoryService_UC05_List_DefaultFirstAndViews(t *testing.T) {
	e := newCatEnv(t)
	got, err := e.svc.List(context.Background(), e.owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2 (남의 카테고리 제외)", len(got))
	}
	if !got[0].IsDefault || got[0].Name != "기본" || got[0].Initial != "기" || got[0].ScheduleCount != 1 {
		t.Errorf("got[0] = %+v", got[0])
	}
	if got[1].Name != "Work" || got[1].Initial != "W" || got[1].IsDefault || got[1].ScheduleCount != 3 || got[1].ID != e.work.ID {
		t.Errorf("got[1] = %+v", got[1])
	}
	if e.tx.n != 1 {
		t.Errorf("InTx 호출 = %d, want 1 (DEP-05)", e.tx.n)
	}
}

func TestCategoryService_UC05_List_EmptyIsNonNilAndErrorsPropagate(t *testing.T) {
	e := newCatEnv(t)
	got, err := e.svc.List(context.Background(), uuid.NewV7())
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("List(빈) = %v, %v; 빈 슬라이스(nil 아님) 기대", got, err)
	}
	boom := errors.New("boom")
	e.cats.listErr = boom
	if _, err := e.svc.List(context.Background(), e.owner); !errors.Is(err, boom) {
		t.Errorf("저장소 오류가 감싸여 전달되어야 한다: %v", err)
	}
	e.cats.listErr = nil
	e.tx.err = boom
	if _, err := e.svc.List(context.Background(), e.owner); !errors.Is(err, boom) {
		t.Errorf("트랜잭션 오류가 전달되어야 한다: %v", err)
	}
}

func TestCategoryService_AC14_BR13_NameValidation(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantCode  string // "" = 통과
		wantStore string
	}{
		{"20자 통과", strings.Repeat("가", 20), "", strings.Repeat("가", 20)},
		{"1자 통과", "a", "", "a"},
		{"앞뒤 공백은 잘라 20자가 되면 통과", "  " + strings.Repeat("a", 20) + "\t", "", strings.Repeat("a", 20)},
		{"21자는 길이 오류", strings.Repeat("가", 21), domain.CodeLengthOutOfRange, ""},
		{"공백만이면 필수", "   \t ", domain.CodeRequired, ""},
		{"빈 문자열은 필수", "", domain.CodeRequired, ""},
	}
	for _, tc := range tests {
		t.Run("Create "+tc.name, func(t *testing.T) {
			e := newCatEnv(t)
			v, err := e.svc.Create(context.Background(), e.owner, tc.input)
			if tc.wantCode == "" {
				if err != nil {
					t.Fatal(err)
				}
				if v.Name != tc.wantStore || e.cats.created.Name.String() != tc.wantStore {
					t.Errorf("저장 이름 = %q/%q, want %q", v.Name, e.cats.created.Name.String(), tc.wantStore)
				}
				return
			}
			fe := requireFieldErr(t, err, "name", tc.wantCode)
			if slices.Contains(e.log.calls, "Create") {
				t.Error("검증 실패 시 저장소를 부르지 않아야 한다")
			}
			if tc.wantCode == domain.CodeLengthOutOfRange {
				want := map[string]any{"min": 1, "max": 20}
				if !reflect.DeepEqual(fe.Params(), want) {
					t.Errorf("params = %v, want %v", fe.Params(), want)
				}
			}
		})
		t.Run("Rename "+tc.name, func(t *testing.T) {
			e := newCatEnv(t)
			v, err := e.svc.Rename(context.Background(), e.owner, e.work.ID, tc.input)
			if tc.wantCode == "" {
				if err != nil {
					t.Fatal(err)
				}
				if v.Name != tc.wantStore || e.cats.renamed.Name.String() != tc.wantStore {
					t.Errorf("저장 이름 = %q/%q, want %q", v.Name, e.cats.renamed.Name.String(), tc.wantStore)
				}
				return
			}
			_ = requireFieldErr(t, err, "name", tc.wantCode)
			if slices.Contains(e.log.calls, "Rename") {
				t.Error("검증 실패 시 저장하지 않아야 한다")
			}
		})
	}
}

func TestCategoryService_UC05_Create_StoresNonDefaultWithClockAndID(t *testing.T) {
	e := newCatEnv(t)
	id := uuid.NewV7()
	svc := app.NewCategories(app.CategoriesDeps{
		Tx: e.tx, Categories: e.cats, Events: e.events, Clock: fixedClock{catT0}, NewID: func() uuid.UUID { return id },
	})
	v, err := svc.Create(context.Background(), e.owner, " 운동 ")
	if err != nil {
		t.Fatal(err)
	}
	c := e.cats.created
	if c.ID != id || c.OwnerID != e.owner || c.IsDefault || !c.CreatedAt.Equal(catT0) || !c.UpdatedAt.Equal(catT0) {
		t.Errorf("created = %+v", c)
	}
	if v.ID != id || v.Name != "운동" || v.Initial != "운" || v.IsDefault || v.ScheduleCount != 0 {
		t.Errorf("view = %+v", v)
	}
	boom := errors.New("boom")
	e.cats.createErr = boom
	if _, err := svc.Create(context.Background(), e.owner, "x"); !errors.Is(err, boom) {
		t.Errorf("저장소 오류 전달: %v", err)
	}
}

func TestCategoryService_UC05_NewCategories_DefaultsNewIDAndShares(t *testing.T) {
	e := newCatEnv(t)
	svc := app.NewCategories(app.CategoriesDeps{Tx: e.tx, Categories: e.cats, Events: e.events, Clock: fixedClock{catT0}})
	v, err := svc.Create(context.Background(), e.owner, "A")
	if err != nil || v.ID == (uuid.UUID{}) {
		t.Fatalf("NewID 기본값: %v, %v", v, err)
	}
	imp, err := svc.DeletionImpact(context.Background(), e.owner, e.work.ID)
	if err != nil {
		t.Fatal(err)
	}
	if imp.ShareImpacts == nil || imp.DefaultCategorySharedWith == nil || len(imp.ShareImpacts) != 0 || len(imp.DefaultCategorySharedWith) != 0 {
		t.Errorf("NoShareImpact 기본값은 빈 슬라이스여야 한다: %+v", imp)
	}
}

func TestCategoryService_UC06_Q85_Rename_CaseOnlyChangeOfSelfAllowed(t *testing.T) {
	e := newCatEnv(t) // 대상 이름 "Work"
	v, err := e.svc.Rename(context.Background(), e.owner, e.work.ID, "WORK")
	if err != nil {
		t.Fatal(err)
	}
	if v.Name != "WORK" || v.ID != e.work.ID || v.ScheduleCount != 3 || v.IsDefault {
		t.Errorf("view = %+v", v)
	}
	r := e.cats.renamed
	if r.ID != e.work.ID || r.Name.String() != "WORK" || !r.UpdatedAt.Equal(catT0.Add(time.Hour)) {
		t.Errorf("renamed = %+v", r)
	}
}

func TestCategoryService_UC06_Rename_RepositoryErrors(t *testing.T) {
	t.Run("중복 오류는 그대로 전달된다(BR-14)", func(t *testing.T) {
		e := newCatEnv(t)
		e.cats.renameErr = domain.ErrCategoryNameDuplicate
		_, err := e.svc.Rename(context.Background(), e.owner, e.work.ID, "Other")
		requireCode(t, err, "CATEGORY_NAME_DUPLICATE")
	})
	t.Run("저장 중 사라진 행은 CATEGORY_NOT_FOUND", func(t *testing.T) {
		e := newCatEnv(t)
		e.cats.renameErr = app.ErrNotFound
		_, err := e.svc.Rename(context.Background(), e.owner, e.work.ID, "Other")
		requireCode(t, err, "CATEGORY_NOT_FOUND")
	})
	t.Run("일정 수 조회 실패", func(t *testing.T) {
		e := newCatEnv(t)
		boom := errors.New("boom")
		e.cats.countErr = boom
		if _, err := e.svc.Rename(context.Background(), e.owner, e.work.ID, "Other"); !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestCategoryService_AC12_BR10_DefaultCategoryProtected(t *testing.T) {
	e := newCatEnv(t)
	ctx := context.Background()
	t.Run("Rename", func(t *testing.T) {
		_, err := e.svc.Rename(ctx, e.owner, e.def.ID, "새 이름")
		requireCode(t, err, "DEFAULT_CATEGORY_PROTECTED")
		if slices.Contains(e.log.calls, "Rename") {
			t.Error("저장하지 않아야 한다")
		}
	})
	t.Run("Rename은 잘못된 이름이어도 기본 보호가 먼저다", func(t *testing.T) {
		_, err := e.svc.Rename(ctx, e.owner, e.def.ID, "")
		requireCode(t, err, "DEFAULT_CATEGORY_PROTECTED")
	})
	t.Run("DeletionImpact", func(t *testing.T) {
		_, err := e.svc.DeletionImpact(ctx, e.owner, e.def.ID)
		requireCode(t, err, "DEFAULT_CATEGORY_PROTECTED")
		if slices.Contains(e.log.calls, "ForDeletion") {
			t.Error("공유 영향을 계산하지 않아야 한다")
		}
	})
	t.Run("Delete는 일정 이동·이벤트·삭제를 하지 않는다", func(t *testing.T) {
		err := e.svc.Delete(ctx, e.owner, e.def.ID)
		requireCode(t, err, "DEFAULT_CATEGORY_PROTECTED")
		for _, c := range []string{"MoveSchedulesToDefault", "CategoryDeleted", "Delete"} {
			if slices.Contains(e.log.calls, c) {
				t.Errorf("%s가 호출되었다", c)
			}
		}
	})
}

func TestCategoryService_NFR26_Q94_NotFoundForForeignAndMissing(t *testing.T) {
	e := newCatEnv(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		id   uuid.UUID
	}{{"남의 카테고리", e.theirs.ID}, {"없는 카테고리", uuid.NewV7()}} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := e.svc.Rename(ctx, e.owner, tc.id, "x")
			requireCode(t, err, "CATEGORY_NOT_FOUND")
			_, err = e.svc.DeletionImpact(ctx, e.owner, tc.id)
			requireCode(t, err, "CATEGORY_NOT_FOUND")
			err = e.svc.Delete(ctx, e.owner, tc.id)
			requireCode(t, err, "CATEGORY_NOT_FOUND")
			if e.events.call != 0 {
				t.Error("이벤트가 발행되었다")
			}
		})
	}
}

func TestCategoryService_AC16_BR15_Delete_OrderMoveThenEventThenDelete(t *testing.T) {
	e := newCatEnv(t)
	e.cats.moved = 3
	if err := e.svc.Delete(context.Background(), e.owner, e.work.ID); err != nil {
		t.Fatal(err)
	}
	want := []string{"LockForUpdate", "MoveSchedulesToDefault", "CategoryDeleted", "Delete"}
	if !slices.Equal(e.log.calls, want) {
		t.Errorf("호출 순서 = %v, want %v (Q-186)", e.log.calls, want)
	}
	if e.events.call != 1 || e.events.cid != e.work.ID || e.events.own != e.owner || !e.events.at.Equal(catT0.Add(time.Hour)) {
		t.Errorf("이벤트 = %+v", e.events)
	}
	if e.tx.n != 1 {
		t.Errorf("InTx 호출 = %d, want 1", e.tx.n)
	}
}

func TestCategoryService_AC16_Delete_FailuresStopTheSequence(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name      string
		mod       func(e *catEnv)
		wantCalls []string
		wantCode  string
	}{
		{"이동 실패면 이벤트·삭제 없음", func(e *catEnv) { e.cats.moveErr = boom },
			[]string{"LockForUpdate", "MoveSchedulesToDefault"}, ""},
		{"이벤트 실패면 삭제 없음", func(e *catEnv) { e.events.err = boom },
			[]string{"LockForUpdate", "MoveSchedulesToDefault", "CategoryDeleted"}, ""},
		{"삭제 중 사라지면 CATEGORY_NOT_FOUND", func(e *catEnv) { e.cats.deleteErr = app.ErrNotFound },
			[]string{"LockForUpdate", "MoveSchedulesToDefault", "CategoryDeleted", "Delete"}, "CATEGORY_NOT_FOUND"},
		{"삭제 실패 전달", func(e *catEnv) { e.cats.deleteErr = boom },
			[]string{"LockForUpdate", "MoveSchedulesToDefault", "CategoryDeleted", "Delete"}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newCatEnv(t)
			tc.mod(e)
			err := e.svc.Delete(context.Background(), e.owner, e.work.ID)
			if err == nil {
				t.Fatal("오류가 있어야 한다")
			}
			if tc.wantCode != "" {
				requireCode(t, err, tc.wantCode)
			} else if !errors.Is(err, boom) {
				t.Errorf("원 오류가 감싸여 전달되어야 한다: %v", err)
			}
			if !slices.Equal(e.log.calls, tc.wantCalls) {
				t.Errorf("호출 = %v, want %v", e.log.calls, tc.wantCalls)
			}
		})
	}
}

func TestCategoryService_Q92_DeletionImpact_CountsAndNormalizesSlices(t *testing.T) {
	e := newCatEnv(t) // 일정 수 3, nil 슬라이스를 돌려주는 공유 포트
	imp, err := e.svc.DeletionImpact(context.Background(), e.owner, e.work.ID)
	if err != nil {
		t.Fatal(err)
	}
	if imp.CategoryID != e.work.ID || imp.Name != "Work" || imp.ScheduleCount != 3 {
		t.Errorf("impact = %+v", imp)
	}
	if imp.ShareImpacts == nil || imp.DefaultCategorySharedWith == nil {
		t.Errorf("nil 슬라이스가 빈 슬라이스로 바뀌어야 한다: %+v", imp)
	}
	if e.shares.owner != e.owner || e.shares.cid != e.work.ID || e.shares.defCID != e.def.ID {
		t.Errorf("공유 포트 인자 = %v/%v/%v", e.shares.owner, e.shares.cid, e.shares.defCID)
	}
}

func TestCategoryService_Q92_DeletionImpact_PassesShareImpactThrough(t *testing.T) {
	e := newCatEnv(t)
	name := "리나"
	e.shares.res = app.ShareImpact{
		ShareImpacts: []app.CategoryShareImpact{{
			ShareID: uuid.NewV7(), Requester: app.MemberRef{DisplayName: &name}, Result: app.ShareImpactScopeReduced,
			RemainingScope: []app.CategoryRef{{ID: e.def.ID, Name: "기본", Initial: "기"}},
		}},
		DefaultCategorySharedWith: []app.MemberRef{{DisplayName: &name}},
	}
	imp, err := e.svc.DeletionImpact(context.Background(), e.owner, e.work.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(imp.ShareImpacts, e.shares.res.ShareImpacts) || !reflect.DeepEqual(imp.DefaultCategorySharedWith, e.shares.res.DefaultCategorySharedWith) {
		t.Errorf("공유 영향이 그대로 전달되어야 한다: %+v", imp)
	}
}

func TestCategoryService_Q92_DeletionImpact_ErrorPaths(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name string
		mod  func(e *catEnv)
	}{
		{"기본 카테고리 조회 실패", func(e *catEnv) { e.cats.defaultE = boom }},
		{"일정 수 조회 실패", func(e *catEnv) { e.cats.countErr = boom }},
		{"공유 영향 계산 실패", func(e *catEnv) { e.shares.err = boom }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newCatEnv(t)
			tc.mod(e)
			if _, err := e.svc.DeletionImpact(context.Background(), e.owner, e.work.ID); !errors.Is(err, boom) {
				t.Errorf("err = %v, want boom 감쌈", err)
			}
		})
	}
}
