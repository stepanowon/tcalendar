package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"tcalendar/backend/internal/sharing/domain"
)

var (
	idReq   = uuid.MustParse("00000000-0000-7000-8000-000000000001")
	idShr   = uuid.MustParse("00000000-0000-7000-8000-000000000002")
	idReqID = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	catA    = uuid.MustParse("00000000-0000-7000-8000-00000000000a")
	catB    = uuid.MustParse("00000000-0000-7000-8000-00000000000b")
	catC    = uuid.MustParse("00000000-0000-7000-8000-00000000000c")

	t0 = time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
)

type coded interface {
	error
	Code() string
	Kind() string
}

type fielded interface {
	coded
	Field() string
	Params() map[string]any
}

func mustMsg(t *testing.T, s string) domain.RequestMessage {
	t.Helper()
	m, err := domain.NewRequestMessage(s)
	if err != nil {
		t.Fatalf("NewRequestMessage(%q): %v", s, err)
	}
	return m
}

func newReq(t *testing.T, now time.Time) domain.ShareRequest {
	t.Helper()
	r, err := domain.NewShareRequest(idReqID, idReq, idShr, mustMsg(t, "hello"), now)
	if err != nil {
		t.Fatalf("NewShareRequest: %v", err)
	}
	return r
}

func mustScope(t *testing.T, ids ...uuid.UUID) domain.ShareScope {
	t.Helper()
	s, err := domain.NewShareScope(ids)
	if err != nil {
		t.Fatalf("NewShareScope: %v", err)
	}
	return s
}

func newShare(t *testing.T, ids ...uuid.UUID) domain.Share {
	t.Helper()
	s, err := domain.NewShare(idReqID, idReq, idShr, mustScope(t, ids...), t0)
	if err != nil {
		t.Fatalf("NewShare: %v", err)
	}
	return s
}

func sameIDs(got, want []uuid.UUID) bool {
	if len(got) != len(want) {
		return false
	}
	for _, w := range want {
		found := false
		for _, g := range got {
			if g == w {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// 완료 조건 1: 메시지 길이 (AC-52, BR-31)
func TestNewRequestMessage_AC52_BR31_Length(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		wantCode string // 빈 문자열이면 통과
	}{
		{"0자", "", domain.CodeRequired},
		{"공백만", "   \t\n ", domain.CodeRequired},
		{"전각 공백만", "　　", domain.CodeRequired},
		{"1자", "a", ""},
		{"200자", strings.Repeat("a", 200), ""},
		{"201자", strings.Repeat("a", 201), domain.CodeLengthOutOfRange},
		{"한글 200자", strings.Repeat("가", 200), ""},
		{"한글 201자", strings.Repeat("가", 201), domain.CodeLengthOutOfRange},
		{"이모지 200개(코드 포인트 200, 바이트 800)", strings.Repeat("😀", 200), ""},
		{"이모지 201개", strings.Repeat("😀", 201), domain.CodeLengthOutOfRange},
		{"앞뒤 공백은 길이에 불포함(200자+공백)", "  " + strings.Repeat("a", 200) + "  ", ""},
		{"앞뒤 공백 제거 후에도 201자", " " + strings.Repeat("a", 201) + " ", domain.CodeLengthOutOfRange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := domain.NewRequestMessage(tt.in)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				if m.String() != strings.TrimSpace(tt.in) {
					t.Errorf("String() != trimmed input")
				}
				return
			}
			var fe fielded
			if !errors.As(err, &fe) {
				t.Fatalf("err = %v, want field error", err)
			}
			if fe.Field() != "message" || fe.Code() != tt.wantCode || fe.Kind() != "validation" {
				t.Errorf("got field=%q code=%q kind=%q", fe.Field(), fe.Code(), fe.Kind())
			}
			if fe.Error() == "" {
				t.Error("Error() empty")
			}
		})
	}
}

func TestNewRequestMessage_AC52_LengthParams(t *testing.T) {
	_, err := domain.NewRequestMessage(strings.Repeat("a", 201))
	var fe fielded
	if !errors.As(err, &fe) {
		t.Fatalf("err = %v", err)
	}
	p := fe.Params()
	if p["min"] != 1 || p["max"] != 200 {
		t.Errorf("params = %v", p)
	}
	p["min"] = 99 // 복사본이므로 원본에 영향 없다.
	if fe.Params()["min"] != 1 {
		t.Error("Params must return a copy")
	}
	_, err = domain.NewRequestMessage("")
	if !errors.As(err, &fe) || fe.Params() != nil {
		t.Errorf("REQUIRED params should be nil: %v", err)
	}
}

// 완료 조건 2: 만료 경계 (AC-62, BR-35)
func TestShareRequest_AC62_BR35_ExpiryBoundary(t *testing.T) {
	r := newReq(t, t0)
	if !r.ExpiresAt.Equal(t0.Add(168*time.Hour)) || domain.RequestLifetime != 168*time.Hour {
		t.Fatalf("ExpiresAt = %v", r.ExpiresAt)
	}
	tests := []struct {
		name        string
		now         time.Time
		wantExpired bool
	}{
		{"요청 직후", t0, false},
		{"+167h59m59s", t0.Add(167*time.Hour + 59*time.Minute + 59*time.Second), false},
		{"+167h59m59.999999999s", t0.Add(168*time.Hour - time.Nanosecond), false},
		{"+168h 정각", t0.Add(168 * time.Hour), true},
		{"+168h1s", t0.Add(168*time.Hour + time.Second), true},
		{"+30일", t0.Add(30 * 24 * time.Hour), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.IsExpired(tt.now); got != tt.wantExpired {
				t.Errorf("IsExpired = %v", got)
			}
			want := domain.ShareRequestPending
			if tt.wantExpired {
				want = domain.ShareRequestExpired
			}
			if got := r.EffectiveStatus(tt.now); got != want {
				t.Errorf("EffectiveStatus = %v, want %v", got, want)
			}
			c := r
			err := c.Approve(tt.now)
			if tt.wantExpired {
				if !errors.Is(err, domain.ErrShareRequestExpired) {
					t.Errorf("Approve err = %v, want expired", err)
				}
				if c.Status != domain.ShareRequestPending || c.ProcessedAt != nil {
					t.Error("expired Approve must not change state")
				}
			} else if err != nil {
				t.Errorf("Approve err = %v", err)
			}
		})
	}
}

func TestShareRequest_AC62_DSTIndependent(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	// 2026-03-08 02:00 뉴욕에서 봄 DST 시작. 요청 시각은 그 직전이다.
	start := time.Date(2026, 3, 7, 12, 0, 0, 0, ny)
	r := newReq(t, start)
	wantExp := start.UTC().Add(168 * time.Hour)
	if !r.ExpiresAt.Equal(wantExp) {
		t.Fatalf("ExpiresAt = %v, want %v", r.ExpiresAt, wantExp)
	}
	// 달력상 7일 뒤 같은 벽시계 시각은 DST 때문에 167시간 뒤이므로 아직 만료가 아니다.
	wallClock7d := time.Date(2026, 3, 14, 12, 0, 0, 0, ny)
	if d := wallClock7d.Sub(start); d != 167*time.Hour {
		t.Fatalf("test premise: %v", d)
	}
	if r.IsExpired(wallClock7d) {
		t.Error("must not expire at wall-clock +7d across DST (167h)")
	}
	if !r.IsExpired(start.Add(168 * time.Hour)) {
		t.Error("must expire at +168h absolute")
	}
	// 가을 DST 종료(2026-11-01)에도 168시간이 기준이다.
	fall := time.Date(2026, 10, 31, 12, 0, 0, 0, ny)
	r2 := newReq(t, fall)
	wall := time.Date(2026, 11, 7, 12, 0, 0, 0, ny)
	if d := wall.Sub(fall); d != 169*time.Hour {
		t.Fatalf("test premise: %v", d)
	}
	if !r2.IsExpired(wall) {
		t.Error("169h elapsed must be expired")
	}
	if r2.IsExpired(fall.Add(168*time.Hour - time.Second)) {
		t.Error("168h-1s must not be expired")
	}
}

// 완료 조건 3: 범위 교체 (AC-58, BR-43)
func TestShare_AC58_BR43_ReplaceScopeIsNotUnion(t *testing.T) {
	s := newShare(t, catA, catB)
	later := t0.Add(time.Hour)
	if err := s.ReplaceScope(mustScope(t, catB, catC), later); err != nil {
		t.Fatalf("ReplaceScope: %v", err)
	}
	if !sameIDs(s.Scope.IDs(), []uuid.UUID{catB, catC}) {
		t.Errorf("scope = %v, want {B,C}", s.Scope.IDs())
	}
	if s.Scope.Contains(catA) || s.Scope.Len() != 2 {
		t.Error("A must be removed")
	}
	if !s.UpdatedAt.Equal(later) || s.Status != domain.ShareActive {
		t.Errorf("UpdatedAt=%v Status=%v", s.UpdatedAt, s.Status)
	}
}

func TestShare_AC58_BR43_ReplaceScopeRejectsEmpty(t *testing.T) {
	s := newShare(t, catA, catB)
	err := s.ReplaceScope(domain.ShareScope{}, t0.Add(time.Hour))
	var fe fielded
	if !errors.As(err, &fe) || fe.Code() != "SHARE_SCOPE_EMPTY" || fe.Kind() != "validation" || fe.Field() != "categoryIds" {
		t.Fatalf("err = %v", err)
	}
	if !sameIDs(s.Scope.IDs(), []uuid.UUID{catA, catB}) || !s.UpdatedAt.Equal(t0) {
		t.Error("scope must be unchanged on rejection")
	}
}

func TestShare_BR43_ReplaceScopeOnRevoked(t *testing.T) {
	s := newShare(t, catA)
	if err := s.Revoke(domain.RevokeSharerCanceled, t0); err != nil {
		t.Fatal(err)
	}
	err := s.ReplaceScope(mustScope(t, catB), t0)
	if !errors.Is(err, domain.ErrShareAlreadyRevoked) {
		t.Fatalf("err = %v", err)
	}
	if s.Scope.Contains(catB) {
		t.Error("revoked share must not gain scope")
	}
}

func TestNewShareScope_BR37_DedupAndEmpty(t *testing.T) {
	s := mustScope(t, catB, catA, catB, catA)
	if s.Len() != 2 || s.IsEmpty() || !s.Contains(catA) || !s.Contains(catB) || s.Contains(catC) {
		t.Errorf("scope = %v", s.IDs())
	}
	// IDs는 복사본이다.
	ids := s.IDs()
	ids[0] = catC
	if s.Contains(catC) {
		t.Error("IDs must return a copy")
	}
	for _, in := range [][]uuid.UUID{nil, {}} {
		_, err := domain.NewShareScope(in)
		var fe fielded
		if !errors.As(err, &fe) || fe.Code() != "SHARE_SCOPE_EMPTY" || fe.Field() != "categoryIds" {
			t.Errorf("empty scope err = %v", err)
		}
	}
	in := []uuid.UUID{catB, catA}
	mustScope(t, in...)
	if in[0] != catB {
		t.Error("input slice must not be mutated")
	}
}

// 상태 전이 표 (6.1절)
func TestShareRequest_State61_Transitions(t *testing.T) {
	type op struct {
		name string
		do   func(r *domain.ShareRequest, now time.Time) error
		to   domain.ShareRequestStatus
	}
	ops := []op{
		{"Approve", func(r *domain.ShareRequest, n time.Time) error { return r.Approve(n) }, domain.ShareRequestApproved},
		{"Reject", func(r *domain.ShareRequest, n time.Time) error { return r.Reject(n) }, domain.ShareRequestRejected},
		{"Cancel", func(r *domain.ShareRequest, n time.Time) error { return r.Cancel(n) }, domain.ShareRequestCanceled},
		{"Expire", func(r *domain.ShareRequest, _ time.Time) error { return r.Expire() }, domain.ShareRequestExpired},
	}
	now := t0.Add(time.Hour)

	for _, o := range ops {
		t.Run("PENDING->"+string(o.to), func(t *testing.T) {
			r := newReq(t, t0)
			if err := o.do(&r, now); err != nil {
				t.Fatalf("err = %v", err)
			}
			if r.Status != o.to || r.ProcessedAt == nil {
				t.Fatalf("status=%v processedAt=%v", r.Status, r.ProcessedAt)
			}
			wantAt := now
			if o.name == "Expire" {
				wantAt = r.ExpiresAt // 실행 시각이 아니라 만료 시각(Q-185)
			}
			if !r.ProcessedAt.Equal(wantAt) {
				t.Errorf("ProcessedAt = %v, want %v", r.ProcessedAt, wantAt)
			}
		})
	}

	// 종료 상태에서는 모든 전이 금지: SHARE_REQUEST_NOT_PENDING(409)
	for _, first := range ops {
		for _, second := range ops {
			t.Run(string(first.to)+"->"+second.name+" 금지", func(t *testing.T) {
				r := newReq(t, t0)
				if err := first.do(&r, now); err != nil {
					t.Fatal(err)
				}
				at := *r.ProcessedAt
				err := second.do(&r, now.Add(time.Minute))
				var ce coded
				if !errors.Is(err, domain.ErrShareRequestNotPending) || !errors.As(err, &ce) {
					t.Fatalf("err = %v", err)
				}
				if ce.Code() != "SHARE_REQUEST_NOT_PENDING" || ce.Kind() != "conflict" {
					t.Errorf("code=%q kind=%q", ce.Code(), ce.Kind())
				}
				if r.Status != first.to || !r.ProcessedAt.Equal(at) {
					t.Error("state must not change")
				}
			})
		}
	}
}

func TestShareRequest_BR35_ExpiredPendingRejectsResponses(t *testing.T) {
	after := t0.Add(domain.RequestLifetime)
	for name, do := range map[string]func(*domain.ShareRequest) error{
		"Approve": func(r *domain.ShareRequest) error { return r.Approve(after) },
		"Reject":  func(r *domain.ShareRequest) error { return r.Reject(after) },
		"Cancel":  func(r *domain.ShareRequest) error { return r.Cancel(after) },
	} {
		t.Run(name, func(t *testing.T) {
			r := newReq(t, t0)
			err := do(&r)
			var ce coded
			if !errors.Is(err, domain.ErrShareRequestExpired) || !errors.As(err, &ce) {
				t.Fatalf("err = %v", err)
			}
			if ce.Code() != "SHARE_REQUEST_EXPIRED" || ce.Kind() != "conflict" {
				t.Errorf("code=%q kind=%q", ce.Code(), ce.Kind())
			}
			if r.Status != domain.ShareRequestPending {
				t.Error("state must not change")
			}
		})
	}
}

func TestShareRequest_BR36_EffectiveStatusOfProcessed(t *testing.T) {
	r := newReq(t, t0)
	if err := r.Approve(t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	// 처리된 요청은 시간이 지나도 상태가 바뀌지 않는다.
	if got := r.EffectiveStatus(t0.Add(500 * time.Hour)); got != domain.ShareRequestApproved {
		t.Errorf("EffectiveStatus = %v", got)
	}
}

func TestNewShareRequest_BR32_SelfRequest(t *testing.T) {
	_, err := domain.NewShareRequest(idReqID, idReq, idReq, mustMsg(t, "x"), t0)
	var ce coded
	if !errors.Is(err, domain.ErrSelfShareRequest) || !errors.As(err, &ce) {
		t.Fatalf("err = %v", err)
	}
	if ce.Code() != "SELF_SHARE_REQUEST" || ce.Kind() != "rule" {
		t.Errorf("code=%q kind=%q", ce.Code(), ce.Kind())
	}
	r := newReq(t, t0)
	if r.Status != domain.ShareRequestPending || r.ProcessedAt != nil || r.ID != idReqID ||
		r.RequesterID != idReq || r.SharerID != idShr || !r.RequestedAt.Equal(t0) || r.Message.String() != "hello" {
		t.Errorf("new request = %+v", r)
	}
}

func TestNewShare_BR37_Creation(t *testing.T) {
	s := newShare(t, catA)
	if s.Status != domain.ShareActive || s.RevokedAt != nil || s.RevokeReason != nil ||
		!s.StartedAt.Equal(t0) || s.RequesterID != idReq || s.SharerID != idShr {
		t.Errorf("share = %+v", s)
	}
	if _, err := domain.NewShare(idReqID, idReq, idReq, mustScope(t, catA), t0); !errors.Is(err, domain.ErrSelfShareRequest) {
		t.Errorf("self share err = %v", err)
	}
	_, err := domain.NewShare(idReqID, idReq, idShr, domain.ShareScope{}, t0)
	var fe fielded
	if !errors.As(err, &fe) || fe.Code() != "SHARE_SCOPE_EMPTY" {
		t.Errorf("empty scope err = %v", err)
	}
}

// 상태 전이 표 (6.2절)
func TestShare_State62_RevokeReasons(t *testing.T) {
	for _, reason := range []domain.RevokeReason{
		domain.RevokeSharerCanceled, domain.RevokeRequesterReleased,
		domain.RevokeScopeEmptied, domain.RevokeMemberWithdrawn,
	} {
		t.Run(string(reason), func(t *testing.T) {
			s := newShare(t, catA, catB)
			at := t0.Add(time.Hour)
			if err := s.Revoke(reason, at); err != nil {
				t.Fatal(err)
			}
			if s.Status != domain.ShareRevoked || s.RevokedAt == nil || !s.RevokedAt.Equal(at) ||
				s.RevokeReason == nil || *s.RevokeReason != reason || !s.UpdatedAt.Equal(at) {
				t.Errorf("share = %+v", s)
			}
			if !s.Scope.IsEmpty() {
				t.Error("revoked share scope should be cleared")
			}
			// 다시 철회 금지: 기존 사유·시각 유지
			err := s.Revoke(domain.RevokeSharerCanceled, at.Add(time.Hour))
			var ce coded
			if !errors.Is(err, domain.ErrShareAlreadyRevoked) || !errors.As(err, &ce) {
				t.Fatalf("err = %v", err)
			}
			if ce.Code() != "SHARE_ALREADY_REVOKED" || ce.Kind() != "conflict" {
				t.Errorf("code=%q kind=%q", ce.Code(), ce.Kind())
			}
			if *s.RevokeReason != reason || !s.RevokedAt.Equal(at) {
				t.Error("revoke info must be kept")
			}
		})
	}
}

func TestShare_BR47_RemoveCategory(t *testing.T) {
	later := t0.Add(time.Hour)

	t.Run("남는 카테고리가 있으면 철회하지 않는다", func(t *testing.T) {
		s := newShare(t, catA, catB)
		if revoked := s.RemoveCategory(catA, later); revoked {
			t.Fatal("revoked = true")
		}
		if s.Status != domain.ShareActive || !sameIDs(s.Scope.IDs(), []uuid.UUID{catB}) || !s.UpdatedAt.Equal(later) {
			t.Errorf("share = %+v", s)
		}
	})
	t.Run("마지막 카테고리를 빼면 SCOPE_EMPTIED로 철회한다", func(t *testing.T) {
		s := newShare(t, catA)
		if revoked := s.RemoveCategory(catA, later); !revoked {
			t.Fatal("revoked = false")
		}
		if s.Status != domain.ShareRevoked || s.RevokeReason == nil || *s.RevokeReason != domain.RevokeScopeEmptied ||
			s.RevokedAt == nil || !s.RevokedAt.Equal(later) {
			t.Errorf("share = %+v", s)
		}
	})
	t.Run("범위에 없는 카테고리는 무시한다", func(t *testing.T) {
		s := newShare(t, catA)
		if s.RemoveCategory(catC, later) || s.Status != domain.ShareActive || !s.UpdatedAt.Equal(t0) || s.Scope.Len() != 1 {
			t.Errorf("share = %+v", s)
		}
	})
	t.Run("이미 철회된 공유는 변경하지 않는다", func(t *testing.T) {
		s := newShare(t, catA, catB)
		if err := s.Revoke(domain.RevokeRequesterReleased, t0); err != nil {
			t.Fatal(err)
		}
		if s.RemoveCategory(catA, later) {
			t.Error("revoked = true")
		}
		if *s.RevokeReason != domain.RevokeRequesterReleased {
			t.Error("reason must stay")
		}
	})
}

// 열거 값 문자열 (4.4절, Q-270)
func TestEnums_Q270_Values(t *testing.T) {
	strs := map[string]string{
		string(domain.ShareRequestPending):     "PENDING",
		string(domain.ShareRequestApproved):    "APPROVED",
		string(domain.ShareRequestRejected):    "REJECTED",
		string(domain.ShareRequestCanceled):    "CANCELED",
		string(domain.ShareRequestExpired):     "EXPIRED",
		string(domain.ShareActive):             "ACTIVE",
		string(domain.ShareRevoked):            "REVOKED",
		string(domain.RevokeSharerCanceled):    "SHARER_CANCELED",
		string(domain.RevokeRequesterReleased): "REQUESTER_RELEASED",
		string(domain.RevokeScopeEmptied):      "SCOPE_EMPTIED",
		string(domain.RevokeMemberWithdrawn):   "MEMBER_WITHDRAWN",
	}
	for got, want := range strs {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestErrors_Codes(t *testing.T) {
	tests := []struct {
		err        error
		code, kind string
	}{
		{domain.ErrSelfShareRequest, "SELF_SHARE_REQUEST", "rule"},
		{domain.ErrShareRequestNotPending, "SHARE_REQUEST_NOT_PENDING", "conflict"},
		{domain.ErrShareRequestExpired, "SHARE_REQUEST_EXPIRED", "conflict"},
		{domain.ErrShareAlreadyRevoked, "SHARE_ALREADY_REVOKED", "conflict"},
	}
	for _, tt := range tests {
		var c coded
		if !errors.As(tt.err, &c) {
			t.Fatalf("%v: Code/Kind가 없다", tt.err)
		}
		if c.Code() != tt.code || c.Kind() != tt.kind || c.Error() == "" {
			t.Errorf("%v: code=%q kind=%q", c, c.Code(), c.Kind())
		}
	}
}
