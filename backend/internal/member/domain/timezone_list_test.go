package domain_test

// 지원 시간대 목록 시험(BE-16, EP-25, Q-211, Q-136).
// 생성 파일이 원본(tzdata)과 같은지는 cmd/gentimezones의 시험이 맡는다.

import (
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"tcalendar/backend/internal/member/domain"
)

func TestSupportedTimeZones_EP25_SortedUniqueAndLoadable(t *testing.T) {
	names := domain.SupportedTimeZones()
	if len(names) < 300 {
		t.Fatalf("len = %d, 대표 이름이 너무 적다", len(names))
	}
	if !sort.StringsAreSorted(names) {
		t.Error("이름순이 아니다")
	}
	for i := 1; i < len(names); i++ {
		if names[i] == names[i-1] {
			t.Errorf("중복: %s", names[i])
		}
	}
	for _, n := range names {
		if _, err := time.LoadLocation(n); err != nil {
			t.Errorf("LoadLocation(%q): %v", n, err)
		}
		if err := domain.ValidateTimeZone(n); err != nil {
			t.Errorf("목록의 이름 %q를 입력으로 받지 못한다: %v", n, err)
		}
		if n == "Local" || len(n) > 64 || strings.TrimSpace(n) != n || n == "" {
			t.Errorf("부적절한 이름: %q", n)
		}
	}
}

func TestSupportedTimeZones_EP25_ContainsRepresentativeNames(t *testing.T) {
	names := domain.SupportedTimeZones()
	for _, want := range []string{"UTC", "Asia/Seoul", "America/New_York", "Europe/London", "Africa/Abidjan", "Asia/Kolkata", "Europe/Kyiv", "Australia/Sydney"} {
		if _, found := slices.BinarySearch(names, want); !found {
			t.Errorf("%s가 목록에 없다", want)
		}
	}
}

func TestSupportedTimeZones_Q211_ExcludesAliasesAndLocal(t *testing.T) {
	names := domain.SupportedTimeZones()
	excluded := []string{
		"Asia/Calcutta", "Asia/Saigon", "Asia/Katmandu", "Asia/Rangoon", "Europe/Kiev", "America/Buenos_Aires",
		"Australia/ACT", "Pacific/Samoa", "Local", "US/Eastern", "Etc/UTC", "GMT", "EST5EDT", "Japan", "",
	}
	for _, bad := range excluded {
		if slices.Contains(names, bad) {
			t.Errorf("%q는 목록에 없어야 한다", bad)
		}
	}
	for _, n := range names {
		if n != "UTC" && !strings.Contains(n, "/") {
			t.Errorf("지역 접두사가 없는 이름: %q", n)
		}
	}
}

func TestSupportedTimeZones_Q136_AliasesStillAcceptedAsInput(t *testing.T) {
	// 목록에서는 빠지지만 입력은 받는다(Q-136, Q-211). 받은 이름 그대로 저장한다.
	for _, alias := range []string{"Asia/Calcutta", "Europe/Kiev", "US/Eastern"} {
		if err := domain.ValidateTimeZone(alias); err != nil {
			t.Errorf("ValidateTimeZone(%q) = %v, 별칭도 받아야 한다", alias, err)
		}
	}
}

func TestSupportedTimeZones_EP25_ReturnsCopy(t *testing.T) {
	a := domain.SupportedTimeZones()
	first := a[0]
	a[0] = "Mutated/Zone"
	if b := domain.SupportedTimeZones(); b[0] != first {
		t.Fatalf("호출자의 수정이 목록에 영향을 줬다: %q", b[0])
	}
}
