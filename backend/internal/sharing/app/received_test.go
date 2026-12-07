// 받은 요청·건수·승인·거절 단위 시험(BE-36). 포트는 메모리 가짜다. 기대 동작은 도메인 BR-35~BR-37·BR-42·BR-43, PRD AC-55·AC-57~AC-62,
// API 설계 EP-63~EP-66, 데이터 모델 9.2절에서 옮겼다. 실제 DB 시험은 received_integration_test.go가 한다.
package app_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

var (
	rcT0   = time.Date(2027, 3, 10, 14, 0, 0, 0, time.UTC)
	errRc  = errors.New("port failure")
	rcMe   = uuid.NewV7()
	rcCat  = uuid.NewV7()
	rcCat2 = uuid.NewV7()
)

// rcRepo는 ShareRequests의 일부만 구현한다. 나머지는 nil 인터페이스라 부르면 패닉이다.
type rcRepo struct {
	app.ShareRequests
	rows       []domain.ShareRequest
	byID       map[uuid.UUID]domain.ShareRequest
	listErr    error
	countErr   error
	approveErr error
	rejectErr  error
	lastCursor *app.ReceivedCursor
	lastNow    time.Time
	getErr     error
	count      int
}

func (r *rcRepo) ListReceivedPending(_ context.Context, _ uuid.UUID, c *app.ReceivedCursor, now time.Time) ([]domain.ShareRequest, error) {
	r.lastCursor, r.lastNow = c, now
	if r.listErr != nil {
		return nil, r.listErr
	}
	out := r.rows
	if c != nil {
		for i, row := range out {
			if row.ID == c.ID {
				out = out[i+1:]
				break
			}
		}
	}
	if len(out) > app.ListLimit+1 {
		out = out[:app.ListLimit+1]
	}
	return out, nil
}

func (r *rcRepo) CountReceivedPending(context.Context, uuid.UUID, time.Time) (int, error) {
	return r.count, r.countErr
}

func (r *rcRepo) MarkApproved(context.Context, uuid.UUID, uuid.UUID, time.Time) error {
	return r.approveErr
}

func (r *rcRepo) MarkRejected(context.Context, uuid.UUID, uuid.UUID, time.Time) error {
	return r.rejectErr
}

func (r *rcRepo) ReceivedByID(_ context.Context, _, id uuid.UUID) (domain.ShareRequest, error) {
	if r.getErr != nil {
		return domain.ShareRequest{}, r.getErr
	}
	q, ok := r.byID[id]
	if !ok {
		return domain.ShareRequest{}, app.ErrNotFound
	}
	return q, nil
}

func (r *rcRepo) LockReceivedForUpdate(ctx context.Context, sharer, id uuid.UUID) (domain.ShareRequest, error) {
	return r.ReceivedByID(ctx, sharer, id)
}

type rcMembers struct {
	app.Members
	namesErr error
	lockErr  error
}

func (m rcMembers) DisplayNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]app.MemberName, error) {
	if m.namesErr != nil {
		return nil, m.namesErr
	}
	out := map[uuid.UUID]app.MemberName{}
	for _, id := range ids {
		out[id] = app.MemberName{DisplayName: "요청자"}
	}
	return out, nil
}

func (m rcMembers) LockActiveShared(context.Context, uuid.UUID) error { return m.lockErr }

type rcLogins struct{ err error }

func (l rcLogins) LoginIDsOf(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	if l.err != nil {
		return nil, l.err
	}
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		out[id] = "login_" + id.String()[:4]
	}
	return out, nil
}

type rcShares struct {
	app.Shares
	giving      []domain.Share
	givingErr   error
	createErr   error
	replaceErr  error
	existing    *domain.Share
	lockErr     error
	created     []domain.Share
	replaced    []domain.Share
	lockedCalls int
}

func (s *rcShares) ActiveBySharer(context.Context, uuid.UUID) ([]domain.Share, error) {
	return s.giving, s.givingErr
}

func (s *rcShares) LockActiveOfPair(context.Context, uuid.UUID, uuid.UUID) (domain.Share, error) {
	s.lockedCalls++
	if s.lockErr != nil {
		return domain.Share{}, s.lockErr
	}
	if s.existing == nil {
		return domain.Share{}, app.ErrNotFound
	}
	return *s.existing, nil
}

func (s *rcShares) Create(_ context.Context, sh domain.Share) error {
	s.created = append(s.created, sh)
	return s.createErr
}

func (s *rcShares) ReplaceScope(_ context.Context, sh domain.Share) error {
	s.replaced = append(s.replaced, sh)
	return s.replaceErr
}

type rcCats struct {
	list    []app.Category
	listErr error
	lockErr error
}

func (c rcCats) ListOwned(context.Context, uuid.UUID) ([]app.Category, error) {
	return c.list, c.listErr
}

func (c rcCats) LockSharedOwned(_ context.Context, _ uuid.UUID, ids []uuid.UUID) ([]app.Category, error) {
	if c.lockErr != nil {
		return nil, c.lockErr
	}
	var out []app.Category
	for _, cat := range c.list {
		for _, id := range ids {
			if cat.ID == id {
				out = append(out, cat)
			}
		}
	}
	return out, nil
}

func (rcCats) LockAllOwnedForUpdate(context.Context, uuid.UUID) ([]app.Category, error) {
	return nil, nil
}

type rcFixture struct {
	repo   *rcRepo
	shares *rcShares
	cats   rcCats
	mem    rcMembers
	logins app.LoginIDs
	zones  app.TimeZones
	clk    *rqClock
}

func newRcFixture() *rcFixture {
	return &rcFixture{
		repo:   &rcRepo{byID: map[uuid.UUID]domain.ShareRequest{}},
		shares: &rcShares{},
		cats:   rcCats{list: []app.Category{{ID: rcCat, Name: "업무", Initial: "업"}, {ID: rcCat2, Name: "출장", Initial: "출"}}},
		logins: rcLogins{},
		zones:  shZones{},
		clk:    &rqClock{now: rcT0},
	}
}

func (f *rcFixture) svc() *app.ReceivedService {
	return app.NewReceived(app.ReceivedDeps{
		Tx: rqTx{}, Requests: f.repo, Shares: f.shares, Members: f.mem, Categories: f.cats, Zones: f.zones,
		LoginIDs: f.logins, Clock: f.clk, CursorKey: app.DeriveCursorKey("test-secret"),
	})
}

// pending은 요청 시각 at의 대기 요청을 저장소에 넣는다.
func (f *rcFixture) pending(requester uuid.UUID, at time.Time) domain.ShareRequest {
	msg, _ := domain.NewRequestMessage("부탁합니다")
	r, err := domain.NewShareRequest(uuid.NewV7(), requester, rcMe, msg, at)
	if err != nil {
		panic(err)
	}
	f.repo.rows = append(f.repo.rows, r)
	f.repo.byID[r.ID] = r
	return r
}

func TestListReceived_Q218_Q205_PagesOf100WithAsOfInCursor(t *testing.T) {
	f := newRcFixture()
	for i := range app.ListLimit + 5 {
		f.pending(uuid.NewV7(), rcT0.Add(-time.Duration(i)*time.Minute))
	}
	svc := f.svc()
	first, err := svc.ListReceived(context.Background(), rcMe, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != app.ListLimit || first.NextCursor == "" || !first.AsOf.Equal(rcT0) {
		t.Fatalf("첫 쪽 %d건, 커서 %q, asOf %v, 기대 100건·커서 있음", len(first.Items), first.NextCursor, first.AsOf)
	}
	f.clk.now = rcT0.Add(30 * time.Minute) // 둘째 쪽은 시계가 움직여도 첫 쪽의 판정 시각을 쓴다.
	second, err := svc.ListReceived(context.Background(), rcMe, first.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Items) != 5 || second.NextCursor != "" || !second.AsOf.Equal(rcT0) || !f.repo.lastNow.Equal(rcT0) {
		t.Errorf("둘째 쪽 %d건, 커서 %q, asOf %v, 조회 시각 %v, 기대 5건·끝·첫 쪽 판정 시각", len(second.Items), second.NextCursor, second.AsOf, f.repo.lastNow)
	}
	if f.repo.lastCursor == nil || f.repo.lastCursor.ID != first.Items[len(first.Items)-1].ID {
		t.Errorf("저장소 커서 = %+v, 기대 첫 쪽 마지막 행", f.repo.lastCursor)
	}
	// 같은 커서를 다른 회원이 쓰면 거절한다.
	if _, err := svc.ListReceived(context.Background(), uuid.NewV7(), first.NextCursor); !errors.Is(err, app.ErrInvalidCursor) {
		t.Errorf("남의 커서 오류 = %v, 기대 INVALID_CURSOR", err)
	}
	// 보낸 요청 목록의 커서도 받은 목록에서는 쓸 수 없다(조회 조건 지문).
	if _, err := svc.ListReceived(context.Background(), rcMe, "e30"); !errors.Is(err, app.ErrInvalidCursor) {
		t.Errorf("지문 없는 커서 오류 = %v, 기대 INVALID_CURSOR", err)
	}
}

func TestListReceived_FR54_Q151_ExpiresSoonAndCurrentScopeAndNilLoginPort(t *testing.T) {
	f := newRcFixture()
	soon := f.pending(uuid.NewV7(), rcT0.Add(-145*time.Hour)) // 남은 23시간
	edge := f.pending(uuid.NewV7(), rcT0.Add(-144*time.Hour)) // 남은 정확히 24시간 = 곧 만료 아님
	later := f.pending(uuid.NewV7(), rcT0.Add(-time.Hour))    // 남은 167시간
	f.shares.giving = []domain.Share{{RequesterID: later.RequesterID, Scope: rcScope(t, rcCat2)}}
	f.logins = nil
	page, err := f.svc().ListReceived(context.Background(), rcMe, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 3 || page.Items[0].ID != soon.ID || !page.Items[0].ExpiresSoon || page.Items[1].ID != edge.ID || page.Items[1].ExpiresSoon {
		t.Fatalf("곧 만료 표시 = %+v", page.Items)
	}
	if page.Items[0].Requester.LoginID != nil {
		t.Errorf("로그인 포트가 없으면 loginId는 nil이다: %v", *page.Items[0].Requester.LoginID)
	}
	if page.Items[0].CurrentScope == nil || len(page.Items[0].CurrentScope) != 0 {
		t.Errorf("공유 중이 아니면 currentScope는 빈 목록이다: %#v", page.Items[0].CurrentScope)
	}
	if sc := page.Items[2].CurrentScope; len(sc) != 1 || sc[0].ID != rcCat2 || sc[0].Name != "출장" {
		t.Errorf("현재 범위 = %+v, 기대 {출장}", sc)
	}
	// 로그인 식별자는 포트가 있을 때만 준다.
	f.logins = rcLogins{}
	page, _ = f.svc().ListReceived(context.Background(), rcMe, "")
	if page.Items[0].Requester.LoginID == nil {
		t.Error("로그인 포트가 있으면 loginId가 있어야 한다(Q-89)")
	}
}

func TestListReceived_EmptyIsNotNil(t *testing.T) {
	page, err := newRcFixture().svc().ListReceived(context.Background(), rcMe, "")
	if err != nil || page.Items == nil || len(page.Items) != 0 || page.NextCursor != "" {
		t.Errorf("빈 목록 = %#v, %v", page, err)
	}
}

func TestReceived_PortErrorsAreWrapped(t *testing.T) {
	cases := map[string]func(f *rcFixture) error{
		"목록 조회": func(f *rcFixture) error {
			f.repo.listErr = errRc
			_, err := f.svc().ListReceived(context.Background(), rcMe, "")
			return err
		},
		"요청자 이름": func(f *rcFixture) error {
			f.pending(uuid.NewV7(), rcT0)
			f.mem.namesErr = errRc
			_, err := f.svc().ListReceived(context.Background(), rcMe, "")
			return err
		},
		"로그인 식별자": func(f *rcFixture) error {
			f.pending(uuid.NewV7(), rcT0)
			f.logins = rcLogins{err: errRc}
			_, err := f.svc().ListReceived(context.Background(), rcMe, "")
			return err
		},
		"공유 중 관계": func(f *rcFixture) error {
			f.pending(uuid.NewV7(), rcT0)
			f.shares.givingErr = errRc
			_, err := f.svc().ListReceived(context.Background(), rcMe, "")
			return err
		},
		"카테고리 목록": func(f *rcFixture) error {
			f.pending(uuid.NewV7(), rcT0)
			f.shares.giving = []domain.Share{{RequesterID: uuid.NewV7(), Scope: rcScope(t, rcCat)}}
			f.cats.listErr = errRc
			_, err := f.svc().ListReceived(context.Background(), rcMe, "")
			return err
		},
		"시간대": func(f *rcFixture) error {
			f.zones = failingZones{}
			_, err := f.svc().ListReceived(context.Background(), rcMe, "")
			return err
		},
		"건수": func(f *rcFixture) error {
			f.repo.countErr = errRc
			_, err := f.svc().CountPending(context.Background(), rcMe)
			return err
		},
		"승인 표시": func(f *rcFixture) error {
			r := f.pending(uuid.NewV7(), rcT0)
			f.repo.approveErr = errRc
			_, err := f.svc().Approve(context.Background(), rcMe, r.ID, []uuid.UUID{rcCat})
			return err
		},
		"관계 생성": func(f *rcFixture) error {
			r := f.pending(uuid.NewV7(), rcT0)
			f.shares.createErr = errRc
			_, err := f.svc().Approve(context.Background(), rcMe, r.ID, []uuid.UUID{rcCat})
			return err
		},
		"범위 교체": func(f *rcFixture) error {
			r := f.pending(uuid.NewV7(), rcT0)
			f.shares.existing = &domain.Share{ID: uuid.NewV7(), RequesterID: r.RequesterID, SharerID: rcMe, Status: domain.ShareActive, Scope: rcScope(t, rcCat)}
			f.shares.replaceErr = errRc
			_, err := f.svc().Approve(context.Background(), rcMe, r.ID, []uuid.UUID{rcCat2})
			return err
		},
		"승인 잠금": func(f *rcFixture) error {
			r := f.pending(uuid.NewV7(), rcT0)
			f.cats.lockErr = errRc
			_, err := f.svc().Approve(context.Background(), rcMe, r.ID, []uuid.UUID{rcCat})
			return err
		},
		"거절": func(f *rcFixture) error {
			f.repo.rejectErr = errRc
			return f.svc().Reject(context.Background(), rcMe, uuid.NewV7())
		},
		"거절 사유 조회": func(f *rcFixture) error {
			f.repo.rejectErr = app.ErrNotChanged
			f.repo.getErr = errRc
			return f.svc().Reject(context.Background(), rcMe, uuid.NewV7())
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			if err := run(newRcFixture()); !errors.Is(err, errRc) {
				t.Errorf("오류 = %v, 기대 감싼 포트 오류", err)
			}
		})
	}
}

type failingZones struct{}

func (failingZones) ZoneOf(context.Context, uuid.UUID) (app.Zone, error) { return app.Zone{}, errRc }

func TestApprove_BR42_BR43_OutcomeFollowsExistingActiveShare(t *testing.T) {
	f := newRcFixture()
	r := f.pending(uuid.NewV7(), rcT0)
	got, err := f.svc().Approve(context.Background(), rcMe, r.ID, []uuid.UUID{rcCat, rcCat, rcCat2})
	if err != nil {
		t.Fatal(err)
	}
	if got.Outcome != app.OutcomeCreated || len(f.shares.created) != 1 || len(f.shares.replaced) != 0 || got.ShareID != f.shares.created[0].ID {
		t.Fatalf("없을 때 승인 = %+v, 생성 %d·교체 %d", got, len(f.shares.created), len(f.shares.replaced))
	}
	if len(got.Scope) != 2 || got.Scope[0].Initial == "" {
		t.Errorf("승인 범위 = %+v, 기대 중복 제거 2개와 이니셜", got.Scope)
	}

	f2 := newRcFixture()
	r2 := f2.pending(uuid.NewV7(), rcT0)
	f2.shares.existing = &domain.Share{ID: uuid.NewV7(), RequesterID: r2.RequesterID, SharerID: rcMe, Status: domain.ShareActive, Scope: rcScope(t, rcCat)}
	got, err = f2.svc().Approve(context.Background(), rcMe, r2.ID, []uuid.UUID{rcCat2})
	if err != nil || got.Outcome != app.OutcomeScopeReplaced || got.ShareID != f2.shares.existing.ID || len(f2.shares.created) != 0 {
		t.Fatalf("있을 때 승인 = %+v, %v", got, err)
	}
	if sc := f2.shares.replaced[0].Scope; sc.Len() != 1 || !sc.Contains(rcCat2) || sc.Contains(rcCat) {
		t.Errorf("교체된 범위 = %v, 기대 {출장}만(합집합 아님)", sc.IDs())
	}
}

func TestApprove_Errors(t *testing.T) {
	ctx := context.Background()
	t.Run("빈 범위는 잠금 전에 거절한다", func(t *testing.T) {
		f := newRcFixture()
		r := f.pending(uuid.NewV7(), rcT0)
		_, err := f.svc().Approve(ctx, rcMe, r.ID, nil)
		var fe domain.FieldError
		if !errors.As(err, &fe) || fe.Code() != "SHARE_SCOPE_EMPTY" || f.shares.lockedCalls != 0 {
			t.Errorf("오류 = %v, 관계 잠금 %d회", err, f.shares.lockedCalls)
		}
	})
	t.Run("없는 요청은 404", func(t *testing.T) {
		_, err := newRcFixture().svc().Approve(ctx, rcMe, uuid.NewV7(), []uuid.UUID{rcCat})
		wantCode(t, err, "SHARE_REQUEST_NOT_FOUND", "not_found")
	})
	t.Run("동시 처리로 조건부 갱신이 지면 NOT_PENDING", func(t *testing.T) {
		f := newRcFixture()
		r := f.pending(uuid.NewV7(), rcT0)
		f.repo.approveErr = app.ErrNotChanged
		_, err := f.svc().Approve(ctx, rcMe, r.ID, []uuid.UUID{rcCat})
		if !errors.Is(err, domain.ErrShareRequestNotPending) {
			t.Errorf("오류 = %v", err)
		}
	})
	t.Run("범위 교체가 지면 NOT_PENDING", func(t *testing.T) {
		f := newRcFixture()
		r := f.pending(uuid.NewV7(), rcT0)
		f.shares.existing = &domain.Share{ID: uuid.NewV7(), RequesterID: r.RequesterID, SharerID: rcMe, Status: domain.ShareActive, Scope: rcScope(t, rcCat)}
		f.shares.replaceErr = app.ErrNotChanged
		_, err := f.svc().Approve(ctx, rcMe, r.ID, []uuid.UUID{rcCat2})
		if !errors.Is(err, domain.ErrShareRequestNotPending) {
			t.Errorf("오류 = %v", err)
		}
	})
	t.Run("철회된 기존 관계는 교체할 수 없다", func(t *testing.T) {
		f := newRcFixture()
		r := f.pending(uuid.NewV7(), rcT0)
		f.shares.existing = &domain.Share{ID: uuid.NewV7(), RequesterID: r.RequesterID, SharerID: rcMe, Status: domain.ShareRevoked}
		_, err := f.svc().Approve(ctx, rcMe, r.ID, []uuid.UUID{rcCat})
		if !errors.Is(err, domain.ErrShareAlreadyRevoked) {
			t.Errorf("오류 = %v", err)
		}
	})
	t.Run("카테고리가 없으면 409와 ID", func(t *testing.T) {
		f := newRcFixture()
		r := f.pending(uuid.NewV7(), rcT0)
		gone := uuid.NewV7()
		_, err := f.svc().Approve(ctx, rcMe, r.ID, []uuid.UUID{rcCat, gone})
		var cu app.CategoryUnavailableError
		if !errors.As(err, &cu) || len(cu.UnavailableCategoryIDs()) != 1 || cu.UnavailableCategoryIDs()[0] != gone {
			t.Errorf("오류 = %v", err)
		}
		if len(f.shares.created) != 0 {
			t.Error("실패한 승인이 관계를 만들었다")
		}
	})
}

func TestReject_AC61_BR36_ReasonsOfFailure(t *testing.T) {
	ctx := context.Background()
	f := newRcFixture()
	r := f.pending(uuid.NewV7(), rcT0)
	if err := f.svc().Reject(ctx, rcMe, r.ID); err != nil {
		t.Fatalf("거절 실패: %v", err)
	}
	f.repo.rejectErr = app.ErrNotChanged
	wantCode(t, f.svc().Reject(ctx, rcMe, uuid.NewV7()), "SHARE_REQUEST_NOT_FOUND", "not_found")
	if err := f.svc().Reject(ctx, rcMe, r.ID); !errors.Is(err, domain.ErrShareRequestNotPending) {
		t.Errorf("처리된 요청 = %v, 기대 NOT_PENDING", err)
	}
	f.clk.now = r.ExpiresAt
	if err := f.svc().Reject(ctx, rcMe, r.ID); !errors.Is(err, domain.ErrShareRequestExpired) {
		t.Errorf("기한 정각 = %v, 기대 EXPIRED", err)
	}
}

func TestCountPending_Q212(t *testing.T) {
	f := newRcFixture()
	f.repo.count = 7
	if n, err := f.svc().CountPending(context.Background(), rcMe); err != nil || n != 7 {
		t.Errorf("건수 = %d, %v", n, err)
	}
}

func TestNewReceived_DefaultsToUUIDv7(t *testing.T) {
	f := newRcFixture()
	r := f.pending(uuid.NewV7(), rcT0)
	got, err := f.svc().Approve(context.Background(), rcMe, r.ID, []uuid.UUID{rcCat})
	if err != nil || got.ShareID == (uuid.UUID{}) {
		t.Errorf("승인 = %+v, %v, 기대 새 ID", got, err)
	}
}

func rcScope(t *testing.T, ids ...uuid.UUID) domain.ShareScope {
	t.Helper()
	s, err := domain.NewShareScope(ids)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// signedCursor는 시험용 키로 서명한 커서를 만든다(위조 시험: 서명은 맞고 내용이 틀린 경우).
func signedCursor(payload string) string {
	body := base64.RawURLEncoding.EncodeToString([]byte(payload))
	m := hmac.New(sha256.New, app.DeriveCursorKey("test-secret"))
	m.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// 보낸·받은 요청 커서 공통: 서명·형식·지문이 맞지 않으면 모두 INVALID_CURSOR다(Q-205, Q-304).
func TestRequestCursors_Q205_Q304_ForgedOrBrokenCursorsAreInvalid(t *testing.T) {
	ctx := context.Background()
	f := newRcFixture()
	for i := range app.ListLimit + 1 {
		f.pending(uuid.NewV7(), rcT0.Add(-time.Duration(i)*time.Minute))
	}
	rec := newRqFixture(t)
	for i := 0; i < 101; i++ {
		rec.seed(rec.me, rec.kim01, rqT0.Add(time.Duration(i)*time.Minute), domain.ShareRequestApproved)
	}
	recvPage, err := f.svc().ListReceived(ctx, rcMe, "")
	if err != nil || recvPage.NextCursor == "" {
		t.Fatalf("받은 첫 쪽 = %+v, %v", recvPage, err)
	}
	sentPage, err := rec.svc.ListSent(ctx, rec.me, "")
	if err != nil || sentPage.NextCursor == "" {
		t.Fatalf("보낸 첫 쪽 = %+v, %v", sentPage, err)
	}
	id := uuid.NewV7().String()
	flip := func(c string) string { // 서명 한 글자를 바꾼다.
		b := []byte(c)
		if b[len(b)-1] == 'A' {
			b[len(b)-1] = 'B'
		} else {
			b[len(b)-1] = 'A'
		}
		return string(b)
	}
	// padFlip은 서명의 마지막 base64 글자를 남는 비트만 다른 글자로 바꾼다(32바이트 서명은 마지막 글자의 아래 2비트가
	// 버려진다). 느슨한 디코딩이면 같은 바이트로 읽혀 위조가 통과하므로, 엄격 디코딩으로 거부되어야 한다(Q-304).
	padFlip := func(c string) string {
		const alpha = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
		b := []byte(c)
		i := strings.IndexByte(alpha, b[len(b)-1])
		b[len(b)-1] = alpha[i^1]
		return string(b)
	}
	cases := map[string]struct {
		list   func(string) error
		cursor string
	}{}
	sent := func(c string) error { _, err := rec.svc.ListSent(ctx, rec.me, c); return err }
	recv := func(c string) error { _, err := f.svc().ListReceived(ctx, rcMe, c); return err }
	for name, list := range map[string]func(string) error{"보낸": sent, "받은": recv} {
		own := sentPage.NextCursor
		if name == "받은" {
			own = recvPage.NextCursor
		}
		for label, c := range map[string]string{
			"서명 없음":           strings.SplitN(own, ".", 2)[0],
			"서명 변조":           flip(own),
			"서명 끝 비트만 변조":     padFlip(own),
			"내용 변조 서명 그대로":    base64.RawURLEncoding.EncodeToString([]byte(`{"r":1,"i":"`+id+`","a":1,"f":"zz"}`)) + "." + strings.SplitN(own, ".", 2)[1],
			"base64 아님":       "!!!.!!!",
			"서명이 맞아도 JSON 아님": signedCursor("not json"),
			"서명이 맞아도 지문 다름":   signedCursor(`{"r":1,"i":"` + id + `","a":1,"f":"zz"}`),
			"서명이 맞아도 ID 손상":   signedCursor(`{"r":1,"i":"x","a":1,"f":"zz"}`),
			"본문 base64 아님":    "***." + strings.SplitN(own, ".", 2)[1],
		} {
			cases[name+" "+label] = struct {
				list   func(string) error
				cursor string
			}{list, c}
		}
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := tc.list(tc.cursor)
			if !errors.Is(err, app.ErrInvalidCursor) {
				t.Fatalf("err = %v, 기대 INVALID_CURSOR", err)
			}
			wantCode(t, err, "INVALID_CURSOR", "malformed")
		})
	}
	// 종류가 다른 목록의 서명된 커서도 쓸 수 없다(같은 회원이어도 지문이 다르다).
	if err := recv(sentPage.NextCursor); !errors.Is(err, app.ErrInvalidCursor) {
		t.Errorf("보낸 커서를 받은 목록에 쓰면 %v", err)
	}
}

func TestRequestCursors_Q304_MissingKeyIsServerErrorNotCursorError(t *testing.T) {
	ctx := context.Background()
	f := newRcFixture()
	for i := range app.ListLimit + 1 {
		f.pending(uuid.NewV7(), rcT0.Add(-time.Duration(i)*time.Minute))
	}
	noKey := app.NewReceived(app.ReceivedDeps{Tx: rqTx{}, Requests: f.repo, Shares: f.shares, Members: f.mem, Categories: f.cats, Zones: f.zones, Clock: f.clk})
	if _, err := noKey.ListReceived(ctx, rcMe, ""); err == nil || errors.Is(err, app.ErrInvalidCursor) {
		t.Errorf("키 없이 다음 쪽 커서를 만들면 설정 오류여야 한다: %v", err)
	}
	if _, err := noKey.ListReceived(ctx, rcMe, "a.b"); err == nil || errors.Is(err, app.ErrInvalidCursor) {
		t.Errorf("키 없이 커서를 읽으면 설정 오류여야 한다: %v", err)
	}
	rec := newRqFixture(t)
	for i := 0; i < 101; i++ {
		rec.seed(rec.me, rec.kim01, rqT0.Add(time.Duration(i)*time.Minute), domain.ShareRequestApproved)
	}
	sentNoKey := app.NewRequests(app.RequestsDeps{Tx: rqTx{}, Requests: rec.repo, Members: rec.members, Zones: *rec.zones, Clock: rec.clk})
	if _, err := sentNoKey.ListSent(ctx, rec.me, ""); err == nil || errors.Is(err, app.ErrInvalidCursor) {
		t.Errorf("키 없이 보낸 목록 다음 쪽 커서를 만들면 설정 오류여야 한다: %v", err)
	}
	if k := app.DeriveCursorKey("a"); len(k) != 32 || string(k) == string(app.DeriveCursorKey("b")) {
		t.Errorf("파생 키 = %x", k)
	}
}
