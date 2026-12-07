// 공유 대상 찾기·공유 요청·보낸 요청·요청 취소 시험(BE-35). 기대 동작은 도메인 BR-08, BR-30~BR-34, BR-36, BR-38, Q-89, Q-90,
// PRD AC-51~AC-56·AC-62·AC-72, API 설계 EP-60~EP-62·EP-67, 데이터 모델 9.2절에서 옮겼다.
package app_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

var (
	rqT0   = time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	rqZone = app.Zone{Name: "America/New_York", Location: mustLoc("America/New_York")}
)

func mustLoc(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return l
}

// rqClock은 고정 시계다.
type rqClock struct{ now time.Time }

func (c *rqClock) Now() time.Time { return c.now }

type rqTx struct{}

func (rqTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

// rqMembers는 활성 회원만 로그인 식별자로 찾아진다(없는 것 = 탈퇴·인증 대기·부분 입력·이메일).
type rqMembers struct {
	app.Members
	rec      *rec
	byLogin  map[string]app.ActiveMember
	names    map[uuid.UUID]app.MemberName
	findErr  error
	lockErr  error
	namesErr error
	asked    []string
}

func (m *rqMembers) FindActiveByLoginID(_ context.Context, loginID string) (app.ActiveMember, error) {
	m.rec.add("members.Find")
	m.asked = append(m.asked, loginID)
	if m.findErr != nil {
		return app.ActiveMember{}, m.findErr
	}
	if a, ok := m.byLogin[loginID]; ok {
		return a, nil
	}
	return app.ActiveMember{}, fmt.Errorf("find: %w", app.ErrMemberNotFound)
}

func (m *rqMembers) LockActiveShared(context.Context, uuid.UUID) error {
	m.rec.add("members.LockActiveShared")
	return m.lockErr
}

func (m *rqMembers) DisplayNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]app.MemberName, error) {
	m.rec.add("members.DisplayNames")
	if m.namesErr != nil {
		return nil, m.namesErr
	}
	out := map[uuid.UUID]app.MemberName{}
	for _, id := range ids {
		if n, ok := m.names[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

type rqZones struct {
	rec *rec
	err error
}

func (z rqZones) ZoneOf(context.Context, uuid.UUID) (app.Zone, error) {
	z.rec.add("zones.ZoneOf")
	return rqZone, z.err
}

// rqRepo는 app.ShareRequests의 메모리 구현이다. 같은 쌍 PENDING 하나만 허용한다(uq_share_requests_pending_pair).
type rqRepo struct {
	app.ShareRequests
	rec                                      *rec
	rows                                     []domain.ShareRequest
	expireErr, createErr, sentErr, cancelErr error
	listErr                                  error
	listCalls                                []rqListCall
}

type rqListCall struct {
	cursor *app.SentCursor
	now    time.Time
}

func (r *rqRepo) ExpireOverdueOfPair(_ context.Context, requester, sharer uuid.UUID, now time.Time) (int64, error) {
	r.rec.add("requests.ExpireOverdueOfPair")
	if r.expireErr != nil {
		return 0, r.expireErr
	}
	var n int64
	for i := range r.rows {
		x := &r.rows[i]
		if x.RequesterID == requester && x.SharerID == sharer && x.Status == domain.ShareRequestPending && x.IsExpired(now) {
			_ = x.Expire()
			n++
		}
	}
	return n, nil
}

func (r *rqRepo) Create(_ context.Context, q domain.ShareRequest) (domain.ShareRequest, error) {
	r.rec.add("requests.Create")
	if r.createErr != nil {
		return domain.ShareRequest{}, r.createErr
	}
	for _, x := range r.rows {
		if x.RequesterID == q.RequesterID && x.SharerID == q.SharerID && x.Status == domain.ShareRequestPending {
			return domain.ShareRequest{}, app.ErrShareRequestAlreadyPending
		}
	}
	r.rows = append(r.rows, q)
	return q, nil
}

func (r *rqRepo) find(requester, id uuid.UUID) int {
	return slices.IndexFunc(r.rows, func(x domain.ShareRequest) bool { return x.ID == id && x.RequesterID == requester })
}

func (r *rqRepo) SentByID(_ context.Context, requester, id uuid.UUID) (domain.ShareRequest, error) {
	r.rec.add("requests.SentByID")
	if r.sentErr != nil {
		return domain.ShareRequest{}, r.sentErr
	}
	i := r.find(requester, id)
	if i < 0 {
		return domain.ShareRequest{}, fmt.Errorf("get: %w", app.ErrNotFound)
	}
	return r.rows[i], nil
}

func (r *rqRepo) Cancel(_ context.Context, requester, id uuid.UUID, now time.Time) (domain.ShareRequest, error) {
	r.rec.add("requests.Cancel")
	if r.cancelErr != nil {
		return domain.ShareRequest{}, r.cancelErr
	}
	i := r.find(requester, id)
	if i < 0 || r.rows[i].Status != domain.ShareRequestPending || r.rows[i].IsExpired(now) {
		return domain.ShareRequest{}, fmt.Errorf("cancel: %w", app.ErrNotChanged)
	}
	_ = r.rows[i].Cancel(now)
	return r.rows[i], nil
}

func (r *rqRepo) ListSent(_ context.Context, requester uuid.UUID, c *app.SentCursor, now time.Time) ([]app.SentRequest, error) {
	r.rec.add("requests.ListSent")
	r.listCalls = append(r.listCalls, rqListCall{cursor: c, now: now})
	if r.listErr != nil {
		return nil, r.listErr
	}
	var mine []domain.ShareRequest
	for _, x := range r.rows {
		if x.RequesterID == requester {
			mine = append(mine, x)
		}
	}
	slices.SortFunc(mine, func(a, b domain.ShareRequest) int {
		if c := b.RequestedAt.Compare(a.RequestedAt); c != 0 {
			return c
		}
		return strings.Compare(b.ID.String(), a.ID.String())
	})
	var out []app.SentRequest
	for _, x := range mine {
		if c != nil && (x.RequestedAt.After(c.RequestedAt) ||
			(x.RequestedAt.Equal(c.RequestedAt) && x.ID.String() >= c.ID.String())) {
			continue
		}
		out = append(out, app.SentRequest{ShareRequest: x, DisplayStatus: x.EffectiveStatus(now)})
		if len(out) == app.ListLimit+1 {
			break
		}
	}
	return out, nil
}

type rqFixture struct {
	svc            *app.RequestService
	rec            *rec
	repo           *rqRepo
	members        *rqMembers
	zones          *rqZones
	clk            *rqClock
	me, kim01, bob uuid.UUID
}

func newRqFixture(t *testing.T) *rqFixture {
	t.Helper()
	r := &rec{}
	f := &rqFixture{
		rec: r, repo: &rqRepo{rec: r}, clk: &rqClock{now: rqT0},
		me: uuid.NewV7(), kim01: uuid.NewV7(), bob: uuid.NewV7(),
	}
	f.members = &rqMembers{rec: r, byLogin: map[string]app.ActiveMember{
		"jisu_lee": {ID: f.me, LoginID: "jisu_lee", DisplayName: "이지수"},
		"kim01":    {ID: f.kim01, LoginID: "kim01", DisplayName: "김민호"},
		"bob_han":  {ID: f.bob, LoginID: "bob_han", DisplayName: "한도윤"},
	}, names: map[uuid.UUID]app.MemberName{
		f.kim01: {DisplayName: "김민호"}, f.bob: {DisplayName: "한도윤"},
	}}
	f.zones = &rqZones{rec: r}
	f.svc = app.NewRequests(app.RequestsDeps{
		Tx: rqTx{}, Requests: f.repo, Members: f.members, Zones: *f.zones, Clock: f.clk, CursorKey: app.DeriveCursorKey("test-secret"),
	})
	return f
}

func (f *rqFixture) seed(requester, sharer uuid.UUID, at time.Time, status domain.ShareRequestStatus) domain.ShareRequest {
	msg, _ := domain.NewRequestMessage("부탁합니다")
	q, err := domain.NewShareRequest(uuid.NewV7(), requester, sharer, msg, at)
	if err != nil {
		panic(err)
	}
	q.Status = status
	f.repo.rows = append(f.repo.rows, q)
	return q
}

func wantCode(t *testing.T, err error, code, kind string) {
	t.Helper()
	var ck codeKind
	if !errors.As(err, &ck) {
		t.Fatalf("err = %v, Code()/Kind()가 없다", err)
	}
	if ck.Code() != code || ck.Kind() != kind {
		t.Errorf("code=%q kind=%q, want %q/%q", ck.Code(), ck.Kind(), code, kind)
	}
}

func TestFindTarget_AC51_AC72_BR30_SameNotFoundForEveryNonActiveInput(t *testing.T) {
	f := newRqFixture(t)
	for _, input := range []string{"kim", "withdrawn_user", "pending_user", "kim01@example.com", "", "KIM01", "kim0"} {
		t.Run(input, func(t *testing.T) {
			_, err := f.svc.FindTarget(context.Background(), f.me, input)
			if !errors.Is(err, app.ErrShareTargetNotFound) {
				t.Fatalf("err = %v, want ErrShareTargetNotFound", err)
			}
			wantCode(t, err, "SHARE_TARGET_NOT_FOUND", "not_found")
		})
	}
}

func TestFindTarget_AC51_BR30_ExactMatchGivesDisplayNameOnly(t *testing.T) {
	f := newRqFixture(t)
	got, err := f.svc.FindTarget(context.Background(), f.me, "  kim01 ")
	if err != nil {
		t.Fatal(err)
	}
	if got.DisplayName != "김민호" {
		t.Errorf("DisplayName = %q", got.DisplayName)
	}
	if !slices.Equal(f.members.asked, []string{"kim01"}) {
		t.Errorf("조회한 식별자 = %q, 앞뒤 공백만 제거해 정확히 묻는다", f.members.asked)
	}
}

func TestFindTarget_BR32_SelfIsRuleError(t *testing.T) {
	f := newRqFixture(t)
	_, err := f.svc.FindTarget(context.Background(), f.me, "jisu_lee")
	if !errors.Is(err, domain.ErrSelfShareRequest) {
		t.Fatalf("err = %v", err)
	}
	wantCode(t, err, "SELF_SHARE_REQUEST", domain.KindRule)
}

func TestFindTarget_PortErrorIsWrappedNotHidden(t *testing.T) {
	f := newRqFixture(t)
	boom := errors.New("db down")
	f.members.findErr = boom
	_, err := f.svc.FindTarget(context.Background(), f.me, "kim01")
	if !errors.Is(err, boom) || errors.Is(err, app.ErrShareTargetNotFound) {
		t.Errorf("err = %v, 장애는 404로 숨기지 않는다", err)
	}
}

func TestSend_BR33_LocksTargetThenExpiresPairThenInserts(t *testing.T) {
	f := newRqFixture(t)
	one, err := f.svc.Send(context.Background(), f.me, "kim01", "  디자인 마감 일정을 맞추려고 합니다 ")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"members.Find", "members.LockActiveShared", "requests.ExpireOverdueOfPair", "requests.Create", "zones.ZoneOf"}
	if !slices.Equal(f.rec.calls, want) {
		t.Errorf("호출 순서 = %v, want %v", f.rec.calls, want)
	}
	v := one.Item
	if v.Status != domain.ShareRequestPending || v.Message != "디자인 마감 일정을 맞추려고 합니다" {
		t.Errorf("view = %+v", v)
	}
	if v.Sharer.DisplayName == nil || *v.Sharer.DisplayName != "김민호" || v.Sharer.Withdrawn {
		t.Errorf("sharer = %+v", v.Sharer)
	}
	if !v.RequestedAt.Equal(rqT0) || !v.ExpiresAt.Equal(rqT0.Add(168*time.Hour)) {
		t.Errorf("requestedAt=%v expiresAt=%v", v.RequestedAt, v.ExpiresAt)
	}
	if one.Zone.Name != "America/New_York" {
		t.Errorf("zone = %+v", one.Zone)
	}
}

func TestSend_AC53_BR33_SamePairPendingConflictsButReverseSucceeds(t *testing.T) {
	f := newRqFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Send(ctx, f.me, "kim01", "첫 요청"); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.Send(ctx, f.me, "kim01", "다시")
	if !errors.Is(err, app.ErrShareRequestAlreadyPending) {
		t.Fatalf("err = %v, want SHARE_REQUEST_ALREADY_PENDING", err)
	}
	wantCode(t, err, "SHARE_REQUEST_ALREADY_PENDING", domain.KindConflict)

	// 반대 방향은 별개다.
	g := app.NewRequests(app.RequestsDeps{Tx: rqTx{}, Requests: f.repo, Members: f.members, Zones: *f.zones, Clock: f.clk, CursorKey: app.DeriveCursorKey("test-secret")})
	if _, err := g.Send(ctx, f.kim01, "jisu_lee", "맞요청"); err != nil {
		t.Fatalf("B→A: %v", err)
	}
}

func TestSend_BR33_OverdueDeadPendingOfPairIsExpiredFirst(t *testing.T) {
	f := newRqFixture(t)
	old := f.seed(f.me, f.kim01, rqT0.Add(-169*time.Hour), domain.ShareRequestPending)
	if _, err := f.svc.Send(context.Background(), f.me, "kim01", "다시 부탁"); err != nil {
		t.Fatalf("기한 지난 대기 요청이 새 요청을 막았다: %v", err)
	}
	got := f.repo.rows[0]
	if got.ID != old.ID || got.Status != domain.ShareRequestExpired || got.ProcessedAt == nil || !got.ProcessedAt.Equal(old.ExpiresAt) {
		t.Errorf("이전 요청 = %+v, 처리 시각은 기한이어야 한다(Q-185)", got)
	}
}

func TestSend_BR32_SelfRequestRejectedBeforeAnyLock(t *testing.T) {
	f := newRqFixture(t)
	_, err := f.svc.Send(context.Background(), f.me, "jisu_lee", "나에게")
	if !errors.Is(err, domain.ErrSelfShareRequest) {
		t.Fatalf("err = %v", err)
	}
	if slices.Contains(f.rec.calls, "members.LockActiveShared") || slices.Contains(f.rec.calls, "requests.Create") {
		t.Errorf("호출 = %v", f.rec.calls)
	}
}

func TestSend_BR31_InvalidMessageFailsBeforeLookup(t *testing.T) {
	f := newRqFixture(t)
	for name, msg := range map[string]string{"공백만": "   ", "빈 값": "", "201자": strings.Repeat("가", 201)} {
		t.Run(name, func(t *testing.T) {
			_, err := f.svc.Send(context.Background(), f.me, "kim01", msg)
			var fe domain.FieldError
			if !errors.As(err, &fe) || fe.Field() != "message" {
				t.Fatalf("err = %v, want message field error", err)
			}
			if len(f.rec.calls) != 0 {
				t.Errorf("호출 = %v, 검증이 먼저다", f.rec.calls)
			}
		})
	}
	if _, err := f.svc.Send(context.Background(), f.me, "kim01", strings.Repeat("가", 200)); err != nil {
		t.Errorf("200자는 통과해야 한다: %v", err)
	}
}

func TestSend_BR30_UnknownTargetAndLockLossAreNotFound(t *testing.T) {
	f := newRqFixture(t)
	if _, err := f.svc.Send(context.Background(), f.me, "kim", "안녕"); !errors.Is(err, app.ErrShareTargetNotFound) {
		t.Errorf("없는 대상: %v", err)
	}
	// 조회 뒤 잠그기 전에 탈퇴했다.
	f.members.lockErr = fmt.Errorf("lock: %w", app.ErrMemberNotFound)
	if _, err := f.svc.Send(context.Background(), f.me, "kim01", "안녕"); !errors.Is(err, app.ErrShareTargetNotFound) {
		t.Errorf("잠금 중 탈퇴: %v", err)
	}
	if slices.Contains(f.rec.calls, "requests.Create") {
		t.Error("탈퇴한 대상에게 요청이 저장됐다")
	}
}

func TestSend_PortErrorsAreWrapped(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name  string
		setup func(f *rqFixture)
	}{
		{"find", func(f *rqFixture) { f.members.findErr = boom }},
		{"lock", func(f *rqFixture) { f.members.lockErr = boom }},
		{"expire", func(f *rqFixture) { f.repo.expireErr = boom }},
		{"create", func(f *rqFixture) { f.repo.createErr = boom }},
		{"zone", func(f *rqFixture) { f.zones.err = boom; f.svc = rebuild(f) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newRqFixture(t)
			tc.setup(f)
			if _, err := f.svc.Send(context.Background(), f.me, "kim01", "안녕"); !errors.Is(err, boom) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

// rebuild는 zones 설정을 바꾼 뒤 서비스를 다시 만든다(Deps가 값을 복사하므로).
func rebuild(f *rqFixture) *app.RequestService {
	return app.NewRequests(app.RequestsDeps{Tx: rqTx{}, Requests: f.repo, Members: f.members, Zones: *f.zones, Clock: f.clk, CursorKey: app.DeriveCursorKey("test-secret")})
}

func TestListSent_AC55_Q90_ShowsOverduePendingAsExpiredAndNamesSharers(t *testing.T) {
	f := newRqFixture(t)
	f.clk.now = rqT0.Add(200 * time.Hour)
	overdue := f.seed(f.me, f.kim01, rqT0, domain.ShareRequestPending)
	fresh := f.seed(f.me, f.bob, rqT0.Add(100*time.Hour), domain.ShareRequestPending)
	gone := uuid.NewV7() // 이름을 읽을 수 없는 공유자 = 탈퇴
	f.members.names[gone] = app.MemberName{Withdrawn: true}
	left := f.seed(f.me, gone, rqT0.Add(150*time.Hour), domain.ShareRequestApproved)

	page, err := f.svc.ListSent(context.Background(), f.me, "")
	if err != nil {
		t.Fatal(err)
	}
	if page.NextCursor != "" || len(page.Items) != 3 {
		t.Fatalf("page = %+v", page)
	}
	if page.Items[0].ID != left.ID || page.Items[1].ID != fresh.ID || page.Items[2].ID != overdue.ID {
		t.Errorf("정렬이 요청 시각 최신순이 아니다: %v", page.Items)
	}
	if !page.Items[0].Sharer.Withdrawn || page.Items[0].Sharer.DisplayName != nil || page.Items[0].Status != domain.ShareRequestApproved {
		t.Errorf("탈퇴 공유자·승인 상태 = %+v", page.Items[0])
	}
	if page.Items[1].Status != domain.ShareRequestPending || *page.Items[1].Sharer.DisplayName != "한도윤" {
		t.Errorf("대기 = %+v", page.Items[1])
	}
	if page.Items[2].Status != domain.ShareRequestExpired {
		t.Errorf("기한 지난 PENDING은 EXPIRED여야 한다: %+v", page.Items[2])
	}
	if !page.AsOf.Equal(f.clk.now) || page.Zone.Name != "America/New_York" {
		t.Errorf("asOf=%v zone=%v", page.AsOf, page.Zone)
	}
}

func TestListSent_Q205_CursorPagesWithoutOverlapAndKeepsAsOf(t *testing.T) {
	f := newRqFixture(t)
	for i := 0; i < 230; i++ {
		f.seed(f.me, f.kim01, rqT0.Add(time.Duration(i/2)*time.Minute), domain.ShareRequestApproved) // 같은 시각 2건씩
	}
	ctx := context.Background()
	seen := map[uuid.UUID]bool{}
	cursor := ""
	var sizes []int
	var asOfs []time.Time
	for pages := 0; pages < 5; pages++ {
		page, err := f.svc.ListSent(ctx, f.me, cursor)
		if err != nil {
			t.Fatal(err)
		}
		sizes = append(sizes, len(page.Items))
		asOfs = append(asOfs, page.AsOf)
		for _, it := range page.Items {
			if seen[it.ID] {
				t.Fatalf("중복 항목 %v", it.ID)
			}
			seen[it.ID] = true
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
		f.clk.now = f.clk.now.Add(time.Hour) // 시계가 가도 판정 시각은 첫 쪽의 것이다
	}
	if !slices.Equal(sizes, []int{100, 100, 30}) || len(seen) != 230 {
		t.Errorf("쪽 크기 = %v, 총 %d", sizes, len(seen))
	}
	for _, a := range asOfs {
		if !a.Equal(rqT0) {
			t.Errorf("asOf = %v, 첫 쪽 판정 시각 %v여야 한다(2.5절)", a, rqT0)
		}
	}
	if len(f.repo.listCalls) != 3 || f.repo.listCalls[0].cursor != nil || f.repo.listCalls[1].cursor == nil {
		t.Errorf("저장소 호출 = %+v", f.repo.listCalls)
	}
}

func TestListSent_Q205_InvalidCursorIs400(t *testing.T) {
	f := newRqFixture(t)
	for i := 0; i < 101; i++ {
		f.seed(f.me, f.kim01, rqT0.Add(time.Duration(i)*time.Minute), domain.ShareRequestApproved)
	}
	page, err := f.svc.ListSent(context.Background(), f.me, "")
	if err != nil || page.NextCursor == "" {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	for name, c := range map[string]string{
		"base64 아님": "!!!",
		"JSON 아님":   enc("not json"),
		"ID 손상":     enc(`{"r":1,"i":"x","a":1,"f":"zz"}`),
		"지문 다름":     enc(`{"r":1,"i":"` + uuid.NewV7().String() + `","a":1,"f":"zz"}`),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.svc.ListSent(context.Background(), f.me, c)
			if !errors.Is(err, app.ErrInvalidCursor) {
				t.Fatalf("err = %v", err)
			}
			wantCode(t, err, "INVALID_CURSOR", "malformed")
		})
	}
	// 다른 회원의 커서는 조건이 달라 쓸 수 없다.
	if _, err := f.svc.ListSent(context.Background(), f.kim01, page.NextCursor); !errors.Is(err, app.ErrInvalidCursor) {
		t.Errorf("남의 커서: %v", err)
	}
}

func TestListSent_PortErrorsAreWrapped(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name  string
		setup func(f *rqFixture)
	}{
		{"list", func(f *rqFixture) { f.repo.listErr = boom }},
		{"names", func(f *rqFixture) { f.members.namesErr = boom }},
		{"zone", func(f *rqFixture) { f.zones.err = boom; f.svc = rebuild(f) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newRqFixture(t)
			f.seed(f.me, f.kim01, rqT0, domain.ShareRequestPending)
			tc.setup(f)
			if _, err := f.svc.ListSent(context.Background(), f.me, ""); !errors.Is(err, boom) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestCancel_AC56_BR34_PendingBecomesCanceledApprovedIsRefused(t *testing.T) {
	f := newRqFixture(t)
	pending := f.seed(f.me, f.kim01, rqT0, domain.ShareRequestPending)
	approved := f.seed(f.me, f.bob, rqT0, domain.ShareRequestApproved)

	one, err := f.svc.Cancel(context.Background(), f.me, pending.ID)
	if err != nil {
		t.Fatal(err)
	}
	if one.Item.Status != domain.ShareRequestCanceled || one.Item.ID != pending.ID || *one.Item.Sharer.DisplayName != "김민호" {
		t.Errorf("item = %+v", one.Item)
	}
	_, err = f.svc.Cancel(context.Background(), f.me, approved.ID)
	if !errors.Is(err, domain.ErrShareRequestNotPending) {
		t.Fatalf("err = %v, want SHARE_REQUEST_NOT_PENDING", err)
	}
	wantCode(t, err, "SHARE_REQUEST_NOT_PENDING", domain.KindConflict)
	// 한 번 취소한 요청의 재취소도 대기 상태가 아니다(BR-36).
	if _, err := f.svc.Cancel(context.Background(), f.me, pending.ID); !errors.Is(err, domain.ErrShareRequestNotPending) {
		t.Errorf("재취소: %v", err)
	}
}

func TestCancel_AC62_BR35_ExpiryBoundary(t *testing.T) {
	f := newRqFixture(t)
	a := f.seed(f.me, f.kim01, rqT0, domain.ShareRequestPending)
	b := f.seed(f.me, f.bob, rqT0, domain.ShareRequestPending)
	stored := f.seed(f.me, uuid.NewV7(), rqT0, domain.ShareRequestExpired)
	deadline := rqT0.Add(168 * time.Hour)

	f.clk.now = deadline.Add(-time.Second)
	if _, err := f.svc.Cancel(context.Background(), f.me, a.ID); err != nil {
		t.Fatalf("기한 1초 전: %v", err)
	}
	f.clk.now = deadline
	_, err := f.svc.Cancel(context.Background(), f.me, b.ID)
	if !errors.Is(err, domain.ErrShareRequestExpired) {
		t.Fatalf("기한 정각: %v", err)
	}
	wantCode(t, err, "SHARE_REQUEST_EXPIRED", domain.KindConflict)
	if _, err := f.svc.Cancel(context.Background(), f.me, stored.ID); !errors.Is(err, domain.ErrShareRequestExpired) {
		t.Errorf("이미 EXPIRED로 저장된 요청: %v", err)
	}
}

func TestCancel_BR34_Q94_OthersAndMissingAreNotFound(t *testing.T) {
	f := newRqFixture(t)
	theirs := f.seed(f.bob, f.kim01, rqT0, domain.ShareRequestPending)
	for name, id := range map[string]uuid.UUID{"남의 것": theirs.ID, "없음": uuid.NewV7()} {
		t.Run(name, func(t *testing.T) {
			_, err := f.svc.Cancel(context.Background(), f.me, id)
			if !errors.Is(err, app.ErrShareRequestNotFound) {
				t.Fatalf("err = %v", err)
			}
			wantCode(t, err, "SHARE_REQUEST_NOT_FOUND", "not_found")
		})
	}
	if f.repo.rows[0].Status != domain.ShareRequestPending {
		t.Error("남의 요청이 취소됐다")
	}
}

func TestCancel_PortErrorsAreWrapped(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name  string
		setup func(f *rqFixture)
	}{
		{"cancel", func(f *rqFixture) { f.repo.cancelErr = boom }},
		{"read reason", func(f *rqFixture) { f.repo.sentErr = boom }},
		{"names", func(f *rqFixture) { f.members.namesErr = boom }},
		{"zone", func(f *rqFixture) { f.zones.err = boom; f.svc = rebuild(f) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newRqFixture(t)
			q := f.seed(f.me, f.kim01, rqT0, domain.ShareRequestPending)
			if tc.name == "read reason" {
				f.repo.rows[0].Status = domain.ShareRequestApproved // 취소가 0행이 되어 사유를 읽는다
			}
			tc.setup(f)
			if _, err := f.svc.Cancel(context.Background(), f.me, q.ID); !errors.Is(err, boom) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestNewRequests_DefaultsToUUIDv7(t *testing.T) {
	f := newRqFixture(t)
	one, err := f.svc.Send(context.Background(), f.me, "kim01", "안녕")
	if err != nil {
		t.Fatal(err)
	}
	if one.Item.ID == uuid.Nil() {
		t.Error("ID가 비었다")
	}
}
