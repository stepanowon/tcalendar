package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

// 승인 잠금 시험(BE-34 완료 조건 2). 기대 동작은 데이터 모델 9.1절·9.2절(잠금 순서 Q-186), 도메인 BR-35~BR-37·BR-42·BR-43,
// PRD AC-60·AC-62, API 설계 7장(SHARE_CATEGORY_UNAVAILABLE)에서 옮겼다.

var (
	apT0       = time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	apDeadline = apT0.Add(domain.RequestLifetime)
)

// rec는 포트 호출을 순서대로 기록한다.
type rec struct{ calls []string }

func (r *rec) add(s string) { r.calls = append(r.calls, s) }

// locks는 기록에서 잠금 호출만 뽑아 잠금 대상 이름 순서로 돌려준다.
func (r *rec) locks() []string {
	lockCalls := map[string]string{
		"members.LockActiveShared":       "members",
		"requests.LockReceivedForUpdate": "share_requests",
		"categories.LockSharedOwned":     "categories",
		"shares.LockActiveOfPair":        "shares",
	}
	var out []string
	for _, c := range r.calls {
		if name, ok := lockCalls[c]; ok {
			out = append(out, name)
		}
	}
	return out
}

type fakeMembers struct {
	app.Members
	rec *rec
	err error
}

func (f *fakeMembers) LockActiveShared(_ context.Context, _ uuid.UUID) error {
	f.rec.add("members.LockActiveShared")
	return f.err
}

type fakeRequests struct {
	app.ShareRequests
	rec     *rec
	req     domain.ShareRequest
	peekErr error
	lockErr error
}

func (f *fakeRequests) ReceivedByID(_ context.Context, _, _ uuid.UUID) (domain.ShareRequest, error) {
	f.rec.add("requests.ReceivedByID")
	return f.req, f.peekErr
}

func (f *fakeRequests) LockReceivedForUpdate(_ context.Context, _, _ uuid.UUID) (domain.ShareRequest, error) {
	f.rec.add("requests.LockReceivedForUpdate")
	return f.req, f.lockErr
}

type fakeCategories struct {
	app.SharerCategories
	rec       *rec
	have      map[uuid.UUID]bool
	asked     []uuid.UUID
	lockedErr error
}

func (f *fakeCategories) LockSharedOwned(_ context.Context, _ uuid.UUID, ids []uuid.UUID) ([]app.Category, error) {
	f.rec.add("categories.LockSharedOwned")
	f.asked = slices.Clone(ids)
	var out []app.Category
	for _, id := range ids {
		if f.have[id] {
			out = append(out, app.Category{ID: id, Name: "c"})
		}
	}
	return out, f.lockedErr
}

type fakeShares struct {
	app.Shares
	rec      *rec
	existing *domain.Share
	err      error
}

func (f *fakeShares) LockActiveOfPair(_ context.Context, _, _ uuid.UUID) (domain.Share, error) {
	f.rec.add("shares.LockActiveOfPair")
	if f.err != nil {
		return domain.Share{}, f.err
	}
	if f.existing == nil {
		return domain.Share{}, app.ErrNotFound
	}
	return *f.existing, nil
}

type approvalFixture struct {
	rec        *rec
	members    *fakeMembers
	requests   *fakeRequests
	categories *fakeCategories
	shares     *fakeShares
	in         app.ApprovalLockInput
	sharer     uuid.UUID
	requester  uuid.UUID
	cats       []uuid.UUID
}

func newApprovalFixture(t *testing.T) *approvalFixture {
	t.Helper()
	r := &rec{}
	f := &approvalFixture{rec: r, sharer: uuid.NewV7(), requester: uuid.NewV7(), cats: []uuid.UUID{uuid.NewV7(), uuid.NewV7()}}
	msg, err := domain.NewRequestMessage("공유 부탁합니다")
	if err != nil {
		t.Fatal(err)
	}
	req, err := domain.NewShareRequest(uuid.NewV7(), f.requester, f.sharer, msg, apT0)
	if err != nil {
		t.Fatal(err)
	}
	have := map[uuid.UUID]bool{}
	for _, id := range f.cats {
		have[id] = true
	}
	f.members = &fakeMembers{rec: r}
	f.requests = &fakeRequests{rec: r, req: req}
	f.categories = &fakeCategories{rec: r, have: have}
	f.shares = &fakeShares{rec: r}
	f.in = app.ApprovalLockInput{SharerID: f.sharer, RequestID: req.ID, CategoryIDs: f.cats, Now: apT0.Add(time.Hour)}
	return f
}

func (f *approvalFixture) run() (app.ApprovalLocked, error) {
	return app.LockForApproval(context.Background(), app.ApprovalPorts{
		Members: f.members, Requests: f.requests, Categories: f.categories, Shares: f.shares,
	}, f.in)
}

func TestLockForApproval_Q186_LocksMembersRequestsCategoriesSharesInOrder(t *testing.T) {
	f := newApprovalFixture(t)
	got, err := f.run()
	if err != nil {
		t.Fatalf("LockForApproval 오류: %v", err)
	}
	if !slices.Equal(f.rec.locks(), app.ApprovalLockOrder) {
		t.Errorf("잠금 순서 = %v, 기대 %v", f.rec.locks(), app.ApprovalLockOrder)
	}
	want := []string{
		"requests.ReceivedByID", // 요청자 ID를 알기 위한 잠금 없는 읽기가 먼저
		"members.LockActiveShared",
		"requests.LockReceivedForUpdate",
		"categories.LockSharedOwned",
		"shares.LockActiveOfPair",
	}
	if !slices.Equal(f.rec.calls, want) {
		t.Errorf("호출 순서 = %v, 기대 %v", f.rec.calls, want)
	}
	if got.Existing != nil || got.Scope.Len() != 2 || len(got.Categories) != 2 || got.Request.Status != domain.ShareRequestPending {
		t.Errorf("결과 = %+v", got)
	}
}

func TestApprovalLockOrder_Q186_MatchesDataModelDocument(t *testing.T) {
	want := []string{"members", "share_requests", "categories", "shares"}
	if !slices.Equal(app.ApprovalLockOrder, want) {
		t.Errorf("ApprovalLockOrder = %v, 기대 %v(데이터 모델 9.1절)", app.ApprovalLockOrder, want)
	}
}

func TestLockForApproval_BR43_ExistingActiveShareMeansScopeReplaced(t *testing.T) {
	f := newApprovalFixture(t)
	existing := domain.Share{ID: uuid.NewV7(), RequesterID: f.requester, SharerID: f.sharer, Status: domain.ShareActive}
	f.shares.existing = &existing
	got, err := f.run()
	if err != nil {
		t.Fatal(err)
	}
	if got.Existing == nil || got.Existing.ID != existing.ID {
		t.Errorf("Existing = %+v, 기대 %v", got.Existing, existing.ID)
	}
}

func TestLockForApproval_BR37_DuplicateIDsAreLockedOnceAndEmptyScopeFailsBeforeAnyLock(t *testing.T) {
	t.Run("중복 ID는 한 번만 잠근다", func(t *testing.T) {
		f := newApprovalFixture(t)
		f.in.CategoryIDs = []uuid.UUID{f.cats[0], f.cats[0], f.cats[1]}
		if _, err := f.run(); err != nil {
			t.Fatal(err)
		}
		if len(f.categories.asked) != 2 {
			t.Errorf("잠근 ID = %v, 기대 고유 2개", f.categories.asked)
		}
	})
	t.Run("빈 범위는 SHARE_SCOPE_EMPTY이고 아무것도 읽지 않는다", func(t *testing.T) {
		f := newApprovalFixture(t)
		f.in.CategoryIDs = nil
		_, err := f.run()
		var fe domain.FieldError
		if !errors.As(err, &fe) || fe.Code() != domain.CodeShareScopeEmpty || fe.Field() != domain.FieldCategoryIDs {
			t.Fatalf("오류 = %v, 기대 categoryIds SHARE_SCOPE_EMPTY", err)
		}
		if len(f.rec.calls) != 0 {
			t.Errorf("검증 실패인데 포트를 불렀다: %v", f.rec.calls)
		}
	})
}

func TestLockForApproval_AC60_AC62_StopsAtFirstFailedCheck(t *testing.T) {
	cases := []struct {
		name      string
		setup     func(f *approvalFixture)
		wantErr   error
		wantLocks []string
	}{
		{"요청 없음·내 것이 아님은 ErrNotFound이고 잠금 전", func(f *approvalFixture) { f.requests.peekErr = app.ErrNotFound },
			app.ErrNotFound, nil},
		{"요청자가 활성이 아니면 이미 처리된 요청이다", func(f *approvalFixture) { f.members.err = app.ErrMemberNotFound },
			domain.ErrShareRequestNotPending, []string{"members"}},
		{"승인된 요청", func(f *approvalFixture) { f.requests.req.Status = domain.ShareRequestApproved },
			domain.ErrShareRequestNotPending, []string{"members", "share_requests"}},
		{"기한 정각은 만료(AC-62)", func(f *approvalFixture) { f.in.Now = apDeadline },
			domain.ErrShareRequestExpired, []string{"members", "share_requests"}},
		{"요청 잠금 실패", func(f *approvalFixture) { f.requests.lockErr = app.ErrNotFound },
			app.ErrNotFound, []string{"members", "share_requests"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newApprovalFixture(t)
			c.setup(f)
			_, err := f.run()
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("오류 = %v, 기대 %v", err, c.wantErr)
			}
			if !slices.Equal(f.rec.locks(), c.wantLocks) {
				t.Errorf("잠금 = %v, 기대 %v(실패 뒤 더 잠그지 않는다)", f.rec.locks(), c.wantLocks)
			}
		})
	}

	t.Run("기한 1나노초 전은 승인할 수 있다(AC-62)", func(t *testing.T) {
		f := newApprovalFixture(t)
		f.in.Now = apDeadline.Add(-time.Nanosecond)
		if _, err := f.run(); err != nil {
			t.Errorf("기한 직전 승인 실패: %v", err)
		}
	})
}

func TestLockForApproval_Q89_AC60_UnavailableCategoriesAreReportedAndSharesNotLocked(t *testing.T) {
	f := newApprovalFixture(t)
	gone := uuid.NewV7()
	f.in.CategoryIDs = append(f.in.CategoryIDs, gone)
	_, err := f.run()
	var cu app.CategoryUnavailableError
	if !errors.As(err, &cu) {
		t.Fatalf("오류 = %v, 기대 CategoryUnavailableError", err)
	}
	if got := cu.UnavailableCategoryIDs(); !slices.Equal(got, []uuid.UUID{gone}) {
		t.Errorf("unavailableCategoryIds = %v, 기대 [%v]", got, gone)
	}
	if !slices.Equal(f.rec.locks(), []string{"members", "share_requests", "categories"}) {
		t.Errorf("잠금 = %v, 관계는 잠그지 않아야 한다", f.rec.locks())
	}
}

func TestLockForApproval_PortErrorsAreWrapped(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name  string
		setup func(f *approvalFixture)
	}{
		{"요청 읽기", func(f *approvalFixture) { f.requests.peekErr = boom }},
		{"회원 잠금", func(f *approvalFixture) { f.members.err = boom }},
		{"요청 잠금", func(f *approvalFixture) { f.requests.lockErr = boom }},
		{"카테고리 잠금", func(f *approvalFixture) { f.categories.lockedErr = boom }},
		{"관계 잠금", func(f *approvalFixture) { f.shares.err = boom }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newApprovalFixture(t)
			c.setup(f)
			if _, err := f.run(); !errors.Is(err, boom) {
				t.Errorf("오류 = %v, 기대 boom을 감싼 오류", err)
			}
		})
	}
}
