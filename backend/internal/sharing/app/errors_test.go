package app_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"uuid"

	"tcalendar/backend/internal/sharing/app"
	"tcalendar/backend/internal/sharing/domain"
)

// codeKind는 platform/httpx가 오류에서 읽는 계약(Code, Kind)이다.
type codeKind interface {
	Code() string
	Kind() string
}

func TestErrShareRequestAlreadyPending_BR33_Is409Conflict(t *testing.T) {
	var ck codeKind
	if !errors.As(app.ErrShareRequestAlreadyPending, &ck) {
		t.Fatal("Code()/Kind()가 없다")
	}
	if ck.Code() != "SHARE_REQUEST_ALREADY_PENDING" || ck.Kind() != domain.KindConflict {
		t.Errorf("code=%q kind=%q, 기대 SHARE_REQUEST_ALREADY_PENDING/conflict", ck.Code(), ck.Kind())
	}
}

func TestCategoryUnavailableError_Q89_AC60_CarriesSortedUniqueIDs(t *testing.T) {
	a, b := uuid.NewV7(), uuid.NewV7()
	if a.String() > b.String() {
		a, b = b, a
	}
	cases := []struct {
		name string
		ids  []uuid.UUID
		want []string
	}{
		{"정렬하고 중복 제거", []uuid.UUID{b, a, b}, []string{a.String(), b.String()}},
		{"ID 없음(제약 경로)은 빈 배열", nil, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := app.NewCategoryUnavailableError(c.ids)
			if err.Code() != "SHARE_CATEGORY_UNAVAILABLE" || err.Kind() != domain.KindConflict {
				t.Errorf("code=%q kind=%q", err.Code(), err.Kind())
			}
			got, ok := err.ProblemExtensions()["unavailableCategoryIds"].([]string)
			if !ok || !slices.Equal(got, c.want) {
				t.Errorf("unavailableCategoryIds = %#v, 기대 %v", err.ProblemExtensions()["unavailableCategoryIds"], c.want)
			}
		})
	}
}

func TestCategoryUnavailableError_BR37_MatchesSentinelThroughWrapping(t *testing.T) {
	err := fmt.Errorf("approve: %w", app.NewCategoryUnavailableError([]uuid.UUID{uuid.NewV7()}))
	if !errors.Is(err, app.ErrShareCategoryUnavailable) {
		t.Error("ID가 있는 오류도 기준 값과 errors.Is가 참이어야 한다")
	}
	if errors.Is(errors.New("other"), app.ErrShareCategoryUnavailable) {
		t.Error("다른 오류가 기준 값과 같다")
	}
	var cu app.CategoryUnavailableError
	if !errors.As(err, &cu) || len(cu.UnavailableCategoryIDs()) != 1 {
		t.Errorf("errors.As로 ID를 꺼내지 못했다: %v", cu)
	}
}

func TestUnavailableOf_BR37_ReportsMissingAndForeignOnce(t *testing.T) {
	have, gone := uuid.NewV7(), uuid.NewV7()
	got := app.UnavailableOf([]uuid.UUID{have, gone, gone}, []app.Category{{ID: have}})
	if !slices.Equal(got, []uuid.UUID{gone}) {
		t.Errorf("UnavailableOf = %v, 기대 [%v]", got, gone)
	}
	if got := app.UnavailableOf([]uuid.UUID{have}, []app.Category{{ID: have}}); len(got) != 0 {
		t.Errorf("모두 잠겼는데 %v를 돌려줬다", got)
	}
}
