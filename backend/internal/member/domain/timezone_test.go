package domain_test

import (
	"testing"
	"time"

	"tcalendar/backend/internal/member/domain"
)

func TestTimeZone_Q136_Load(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"Asia/Seoul", "Asia/Seoul", "Asia/Seoul"},
		{"America/New_York", "America/New_York", "America/New_York"},
		{"UTC", "UTC", "UTC"},
		{"별칭도 읽음", "Asia/Calcutta", "Asia/Calcutta"},
		{"빈 값은 UTC", "", "UTC"},
		{"잘못된 이름은 UTC", "Mars/Olympus", "UTC"},
		{"Local은 UTC", "Local", "UTC"},
		{"65자 이름은 UTC", rep("a", 65), "UTC"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			loc := domain.LoadTimeZone(tc.in)
			if loc == nil || loc.String() != tc.want {
				t.Fatalf("Location=%v, 기대 %q", loc, tc.want)
			}
		})
	}
}

func TestTimeZone_BR06_LoadedOffsetIndependentOfHostTZ(t *testing.T) {
	// 호스트 TZ(UTC·America/New_York)와 무관하게 서울은 +09:00이다(TEST-03).
	_, off := fixedNow.In(domain.LoadTimeZone("Asia/Seoul")).Zone()
	if off != 9*60*60 {
		t.Fatalf("offset=%d", off)
	}
	_, off = fixedNow.In(domain.LoadTimeZone("America/New_York")).Zone()
	if off != -5*60*60 {
		t.Fatalf("offset=%d", off)
	}
	_ = time.UTC
}

func TestTimeZone_Q136_Validate(t *testing.T) {
	tests := []struct {
		name, in, code string
	}{
		{"지원", "Asia/Seoul", ""},
		{"별칭 지원", "Asia/Calcutta", ""},
		{"빈 값", "", domain.CodeTimeZoneUnsupported},
		{"잘못된 이름", "Not/AZone", domain.CodeTimeZoneUnsupported},
		{"Local 제외", "Local", domain.CodeTimeZoneUnsupported},
		{"64자 초과", rep("a", 65), domain.CodeTimeZoneUnsupported},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			wantFieldError(t, domain.ValidateTimeZone(tc.in), domain.FieldTimeZone, tc.code)
		})
	}
}
