package localtime_test

import (
	"testing"
	"time"
	_ "time/tzdata" // 실행 환경 tzdata에 기대지 않는다(아키텍처 7.3절)

	"tcalendar/backend/internal/schedule/domain/localtime"
)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := localtime.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation(%q): %v", name, err)
	}
	return loc
}

func mustUTC(t *testing.T, s string) time.Time {
	t.Helper()
	got, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("시험 데이터 오류 %q: %v", s, err)
	}
	return got
}

func ldt(t *testing.T, s string) localtime.LocalDateTime {
	t.Helper()
	got, err := localtime.ParseLocalDateTime(s)
	if err != nil {
		t.Fatalf("ParseLocalDateTime(%q): %v", s, err)
	}
	return got
}

func TestLoadLocation_ADR06_IANA_식별자만_받는다(t *testing.T) {
	for _, name := range []string{"UTC", "Asia/Seoul", "America/New_York", "Australia/Lord_Howe"} {
		t.Run("유효 "+name, func(t *testing.T) {
			loc, err := localtime.LoadLocation(name)
			if err != nil {
				t.Fatalf("오류 없어야 함: %v", err)
			}
			if loc == nil || loc.String() != name {
				t.Errorf("loc = %v, want %s", loc, name)
			}
		})
	}
	for _, name := range []string{"", "Local", "Mars/Base", "asia/seoul/../x", "../etc/passwd", " Asia/Seoul"} {
		t.Run("거부 "+name, func(t *testing.T) {
			loc, err := localtime.LoadLocation(name)
			if err == nil {
				t.Fatalf("오류가 있어야 함, got %v", loc)
			}
			if loc != nil {
				t.Errorf("오류 시 loc은 nil이어야 함, got %v", loc)
			}
		})
	}
}

func TestParseLocalDateTime_BR22_형식_경계(t *testing.T) {
	valid := map[string]localtime.LocalDateTime{
		"2027-03-14T02:30": {Date: localtime.Date{Year: 2027, Month: time.March, Day: 14}, Hour: 2, Minute: 30},
		"2027-03-14T00:00": {Date: localtime.Date{Year: 2027, Month: time.March, Day: 14}, Hour: 0, Minute: 0},
		"2027-11-07T23:59": {Date: localtime.Date{Year: 2027, Month: time.November, Day: 7}, Hour: 23, Minute: 59},
		"2028-02-29T12:00": {Date: localtime.Date{Year: 2028, Month: time.February, Day: 29}, Hour: 12, Minute: 0},
	}
	for in, want := range valid {
		t.Run("유효 "+in, func(t *testing.T) {
			got, err := localtime.ParseLocalDateTime(in)
			if err != nil {
				t.Fatalf("오류 없어야 함: %v", err)
			}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
			if got.String() != in {
				t.Errorf("String() = %q, want %q", got.String(), in)
			}
		})
	}

	invalid := []string{
		"", "2027-03-14", "2027-03-14T", "2027-03-14T24:00", "2027-03-14T23:60", "2027-03-14T-1:00",
		"2027-03-14T2:30", "2027-03-14T02:3", "2027-03-14T02:30:00", "2027-03-14T02:30Z",
		"2027-03-14T02:30+09:00", "2027-03-14 02:30", " 2027-03-14T02:30", "2027-03-14T02:30 ",
		"2027-02-29T10:00", "2027-13-01T10:00", "2027-03-00T10:00", "2027-3-1T10:00",
		"2027-03-14T0230", "2027-03-14Tab:cd", "T02:30",
	}
	for _, in := range invalid {
		t.Run("거부 "+in, func(t *testing.T) {
			if got, err := localtime.ParseLocalDateTime(in); err == nil {
				t.Fatalf("오류가 있어야 함, got %+v", got)
			}
		})
	}
}

type resolveCase struct {
	name        string
	zone        string
	local       string
	wantInstant string
	wantShift   time.Duration
	ambiguous   bool
	nonexistent bool
}

func runResolveCases(t *testing.T, cases []resolveCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := localtime.Resolve(ldt(t, tc.local), mustLoc(t, tc.zone))
			want := mustUTC(t, tc.wantInstant)
			if !res.Instant.Equal(want) {
				t.Errorf("Instant = %s, want %s", res.Instant.UTC().Format(time.RFC3339), want.UTC().Format(time.RFC3339))
			}
			if res.Shift != tc.wantShift {
				t.Errorf("Shift = %v, want %v", res.Shift, tc.wantShift)
			}
			if res.Ambiguous != tc.ambiguous {
				t.Errorf("Ambiguous = %v, want %v", res.Ambiguous, tc.ambiguous)
			}
			if res.Nonexistent != tc.nonexistent {
				t.Errorf("Nonexistent = %v, want %v", res.Nonexistent, tc.nonexistent)
			}
		})
	}
}

func TestResolve_BR61_Q103_뉴욕_DST_시작_없는_시각은_전환_직전_오프셋으로_해석한다(t *testing.T) {
	runResolveCases(t, []resolveCase{
		// 02:30 EST로 해석하면 07:30Z = 03:30 EDT. 03:00이 아니다.
		{"AC-79 02:30 -> 03:30 EDT", "America/New_York", "2027-03-14T02:30", "2027-03-14T07:30:00Z", time.Hour, false, true},
		{"01:59 전환 직전 분은 그대로", "America/New_York", "2027-03-14T01:59", "2027-03-14T06:59:00Z", 0, false, false},
		{"02:00 없는 첫 분", "America/New_York", "2027-03-14T02:00", "2027-03-14T07:00:00Z", time.Hour, false, true},
		{"02:59 없는 마지막 분", "America/New_York", "2027-03-14T02:59", "2027-03-14T07:59:00Z", time.Hour, false, true},
		{"03:00 전환 직후는 그대로", "America/New_York", "2027-03-14T03:00", "2027-03-14T07:00:00Z", 0, false, false},
		{"03:30 존재하는 시각", "America/New_York", "2027-03-14T03:30", "2027-03-14T07:30:00Z", 0, false, false},
		{"전날 02:30은 영향 없음", "America/New_York", "2027-03-13T02:30", "2027-03-13T07:30:00Z", 0, false, false},
		{"다음 날 02:30은 EDT", "America/New_York", "2027-03-15T02:30", "2027-03-15T06:30:00Z", 0, false, false},
	})
}

func TestResolve_BR61_Q103_뉴욕_DST_종료_두_번_있는_시각은_앞의_시각으로_해석한다(t *testing.T) {
	runResolveCases(t, []resolveCase{
		// 앞의 01:30은 EDT(-04:00) = 05:30Z
		{"AC-79 01:30 -> 앞의 01:30 EDT", "America/New_York", "2027-11-07T01:30", "2027-11-07T05:30:00Z", 0, true, false},
		{"00:59 전환 전", "America/New_York", "2027-11-07T00:59", "2027-11-07T04:59:00Z", 0, false, false},
		{"01:00 중복 첫 분", "America/New_York", "2027-11-07T01:00", "2027-11-07T05:00:00Z", 0, true, false},
		{"01:59 중복 마지막 분", "America/New_York", "2027-11-07T01:59", "2027-11-07T05:59:00Z", 0, true, false},
		{"02:00 중복 끝, EST", "America/New_York", "2027-11-07T02:00", "2027-11-07T07:00:00Z", 0, false, false},
	})
}

func TestResolve_BR61_그_밖의_시간대(t *testing.T) {
	runResolveCases(t, []resolveCase{
		// 30분 전환: Lord_Howe는 +10:30 <-> +11:00
		{"Lord_Howe 시작 01:59 직전", "Australia/Lord_Howe", "2027-10-03T01:59", "2027-10-02T15:29:00Z", 0, false, false},
		{"Lord_Howe 시작 02:00 없음 30분", "Australia/Lord_Howe", "2027-10-03T02:00", "2027-10-02T15:30:00Z", 30 * time.Minute, false, true},
		{"Lord_Howe 시작 02:15 없음 30분", "Australia/Lord_Howe", "2027-10-03T02:15", "2027-10-02T15:45:00Z", 30 * time.Minute, false, true},
		{"Lord_Howe 시작 02:30 직후", "Australia/Lord_Howe", "2027-10-03T02:30", "2027-10-02T15:30:00Z", 0, false, false},
		{"Lord_Howe 종료 01:29 직전", "Australia/Lord_Howe", "2027-04-04T01:29", "2027-04-03T14:29:00Z", 0, false, false},
		{"Lord_Howe 종료 01:30 중복 앞", "Australia/Lord_Howe", "2027-04-04T01:30", "2027-04-03T14:30:00Z", 0, true, false},
		{"Lord_Howe 종료 01:59 중복 앞", "Australia/Lord_Howe", "2027-04-04T01:59", "2027-04-03T14:59:00Z", 0, true, false},
		{"Lord_Howe 종료 02:00 중복 끝", "Australia/Lord_Howe", "2027-04-04T02:00", "2027-04-03T15:30:00Z", 0, false, false},

		// 남반구 시드니: 10월에 시작(없는 시각), 4월에 종료(두 번 있는 시각)
		{"Sydney 10월 01:59", "Australia/Sydney", "2027-10-03T01:59", "2027-10-02T15:59:00Z", 0, false, false},
		{"Sydney 10월 02:00 없음", "Australia/Sydney", "2027-10-03T02:00", "2027-10-02T16:00:00Z", time.Hour, false, true},
		{"Sydney 10월 02:30 없음", "Australia/Sydney", "2027-10-03T02:30", "2027-10-02T16:30:00Z", time.Hour, false, true},
		{"Sydney 10월 03:00 직후", "Australia/Sydney", "2027-10-03T03:00", "2027-10-02T16:00:00Z", 0, false, false},
		{"Sydney 4월 01:59", "Australia/Sydney", "2027-04-04T01:59", "2027-04-03T14:59:00Z", 0, false, false},
		{"Sydney 4월 02:00 중복 앞", "Australia/Sydney", "2027-04-04T02:00", "2027-04-03T15:00:00Z", 0, true, false},
		{"Sydney 4월 02:30 중복 앞", "Australia/Sydney", "2027-04-04T02:30", "2027-04-03T15:30:00Z", 0, true, false},
		{"Sydney 4월 03:00 중복 끝", "Australia/Sydney", "2027-04-04T03:00", "2027-04-03T17:00:00Z", 0, false, false},
	})
}

// 칠레는 전환이 자정에 있어(시작: 토요일 24:00에 01:00으로) 그날 0시가 없는 시간대다.
// 아바나도 2027-03-14 00:00~00:59가 없다.
func TestResolve_BR61_자정_전환_시간대(t *testing.T) {
	runResolveCases(t, []resolveCase{
		{"Santiago 시작 직전 23:59", "America/Santiago", "2027-09-04T23:59", "2027-09-05T03:59:00Z", 0, false, false},
		{"Santiago 00:00 없음", "America/Santiago", "2027-09-05T00:00", "2027-09-05T04:00:00Z", time.Hour, false, true},
		{"Santiago 00:30 없음 -> 01:30 -03", "America/Santiago", "2027-09-05T00:30", "2027-09-05T04:30:00Z", time.Hour, false, true},
		{"Santiago 01:00 직후", "America/Santiago", "2027-09-05T01:00", "2027-09-05T04:00:00Z", 0, false, false},
		{"Santiago 종료 22:59", "America/Santiago", "2027-04-03T22:59", "2027-04-04T01:59:00Z", 0, false, false},
		{"Santiago 종료 23:30 중복 앞(-03)", "America/Santiago", "2027-04-03T23:30", "2027-04-04T02:30:00Z", 0, true, false},
		{"Santiago 종료 다음 날 00:00", "America/Santiago", "2027-04-04T00:00", "2027-04-04T04:00:00Z", 0, false, false},
		{"Havana 00:00 없음", "America/Havana", "2027-03-14T00:00", "2027-03-14T05:00:00Z", time.Hour, false, true},
		{"Havana 00:30 없음", "America/Havana", "2027-03-14T00:30", "2027-03-14T05:30:00Z", time.Hour, false, true},
		{"Havana 01:00 직후", "America/Havana", "2027-03-14T01:00", "2027-03-14T05:00:00Z", 0, false, false},
	})
}

func TestResolve_NFR40_전환이_없는_시간대(t *testing.T) {
	runResolveCases(t, []resolveCase{
		{"Seoul 뉴욕 전환일 02:30도 평범", "Asia/Seoul", "2027-03-14T02:30", "2027-03-13T17:30:00Z", 0, false, false},
		{"Seoul 11월 01:30", "Asia/Seoul", "2027-11-07T01:30", "2027-11-06T16:30:00Z", 0, false, false},
		{"Seoul 자정", "Asia/Seoul", "2027-01-01T00:00", "2026-12-31T15:00:00Z", 0, false, false},
		{"UTC 02:30", "UTC", "2027-03-14T02:30", "2027-03-14T02:30:00Z", 0, false, false},
		{"UTC 23:59", "UTC", "2027-11-07T23:59", "2027-11-07T23:59:00Z", 0, false, false},
		{"UTC 윤일", "UTC", "2028-02-29T00:00", "2028-02-29T00:00:00Z", 0, false, false},
	})
}

func TestResolve_ADR06_결과는_UTC_절대_시각이다(t *testing.T) {
	res := localtime.Resolve(ldt(t, "2027-03-14T02:30"), mustLoc(t, "America/New_York"))
	if res.Instant.Location() != time.UTC {
		t.Errorf("Instant 위치 = %v, want UTC(CODE-09)", res.Instant.Location())
	}
}

// ADR-06: 패키지는 time.Local과 실행 환경 TZ에 의존하지 않는다.
// 같은 기대값(고정 UTC 상수)을 TZ=UTC와 TZ=America/New_York 두 실행에서 모두 확인한다
// (CI 행렬, TEST-03). 이 시험은 추가로 프로세스 안에서 time.Local을 바꿔도 결과가 같음을 확인한다.
// time.Local은 전역이라 t.Parallel을 쓰지 않는다.
func TestResolve_ADR06_time_Local을_바꿔도_결과가_같다(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	seoul := mustLoc(t, "Asia/Seoul")
	utcInstant := mustUTC(t, "2027-03-14T07:30:00Z")

	compute := func() (springRes, fallRes localtime.Resolution, back localtime.LocalDateTime, offset string, start time.Time) {
		springRes = localtime.Resolve(ldt(t, "2027-03-14T02:30"), ny)
		fallRes = localtime.Resolve(ldt(t, "2027-11-07T01:30"), ny)
		back = localtime.ToLocal(utcInstant, ny)
		offset = localtime.FormatOffset(utcInstant, seoul)
		start = localtime.StartOfDay(mustDate(t, 2027, time.March, 14), ny)
		return
	}

	baseSpring, baseFall, baseBack, baseOffset, baseStart := compute()
	if want := mustUTC(t, "2027-03-14T07:30:00Z"); !baseSpring.Instant.Equal(want) {
		t.Fatalf("기준 계산이 상수와 다름: %s", baseSpring.Instant)
	}

	original := time.Local
	t.Cleanup(func() { time.Local = original })

	for _, name := range []string{"America/Los_Angeles", "Asia/Kolkata", "Australia/Lord_Howe", "UTC"} {
		time.Local = mustLoc(t, name)
		spring, fall, back, offset, start := compute()
		if !sameResolution(spring, baseSpring) {
			t.Errorf("Local=%s: 봄 전환 결과가 달라짐 %+v vs %+v", name, spring, baseSpring)
		}
		if !sameResolution(fall, baseFall) {
			t.Errorf("Local=%s: 가을 전환 결과가 달라짐 %+v vs %+v", name, fall, baseFall)
		}
		if back != baseBack {
			t.Errorf("Local=%s: ToLocal이 달라짐 %+v vs %+v", name, back, baseBack)
		}
		if offset != baseOffset {
			t.Errorf("Local=%s: 오프셋 문자열이 달라짐 %q vs %q", name, offset, baseOffset)
		}
		if !start.Equal(baseStart) {
			t.Errorf("Local=%s: StartOfDay가 달라짐 %s vs %s", name, start, baseStart)
		}
	}
}

func sameResolution(a, b localtime.Resolution) bool {
	return a.Instant.Equal(b.Instant) && a.Shift == b.Shift && a.Ambiguous == b.Ambiguous && a.Nonexistent == b.Nonexistent
}

func TestToLocal_AC87_AC88_같은_절대_시각을_보는_회원_시간대로_바꾼다(t *testing.T) {
	// BR-06 예: 서울 15:00 일정은 뉴욕 시간대에서 01:00(EST).
	instant := mustUTC(t, "2027-01-04T06:00:00Z")

	tests := []struct {
		name  string
		zone  string
		want  string
		wantO string
	}{
		{"서울", "Asia/Seoul", "2027-01-04T15:00", "2027-01-04T15:00:00+09:00"},
		{"뉴욕 EST", "America/New_York", "2027-01-04T01:00", "2027-01-04T01:00:00-05:00"},
		{"UTC", "UTC", "2027-01-04T06:00", "2027-01-04T06:00:00Z"},
		{"Lord_Howe 30분 오프셋", "Australia/Lord_Howe", "2027-01-04T17:00", "2027-01-04T17:00:00+11:00"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			loc := mustLoc(t, tc.zone)
			if got := localtime.ToLocal(instant, loc).String(); got != tc.want {
				t.Errorf("ToLocal = %s, want %s", got, tc.want)
			}
			if got := localtime.FormatOffset(instant, loc); got != tc.wantO {
				t.Errorf("FormatOffset = %s, want %s", got, tc.wantO)
			}
		})
	}
}

func TestToLocal_AC79_전환일_오프셋이_바뀐다(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	tests := []struct {
		name    string
		instant string
		want    string
		wantO   string
	}{
		{"전환 직전 EST", "2027-03-14T06:59:00Z", "2027-03-14T01:59", "2027-03-14T01:59:00-05:00"},
		{"AC-87 정해진 시작 03:30 EDT", "2027-03-14T07:30:00Z", "2027-03-14T03:30", "2027-03-14T03:30:00-04:00"},
		{"AC-79 앞의 01:30 EDT", "2027-11-07T05:30:00Z", "2027-11-07T01:30", "2027-11-07T01:30:00-04:00"},
		{"뒤의 01:30 EST", "2027-11-07T06:30:00Z", "2027-11-07T01:30", "2027-11-07T01:30:00-05:00"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			at := mustUTC(t, tc.instant)
			if got := localtime.ToLocal(at, ny).String(); got != tc.want {
				t.Errorf("ToLocal = %s, want %s", got, tc.want)
			}
			if got := localtime.FormatOffset(at, ny); got != tc.wantO {
				t.Errorf("FormatOffset = %s, want %s", got, tc.wantO)
			}
		})
	}
}

func TestToLocal_BR61_해석한_결과를_현지_일시로_되돌린다(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	res := localtime.Resolve(ldt(t, "2027-03-14T02:30"), ny)
	if got := localtime.ToLocal(res.Instant, ny).String(); got != "2027-03-14T03:30" {
		t.Errorf("없는 02:30의 해석 결과 = %s, want 2027-03-14T03:30", got)
	}
	// 존재하는 시각은 왕복해서 같아진다.
	in := ldt(t, "2027-06-15T09:45")
	if got := localtime.ToLocal(localtime.Resolve(in, ny).Instant, ny); got != in {
		t.Errorf("왕복 = %+v, want %+v", got, in)
	}
}

func TestStartOfDay_BR29_조회_기간은_보는_회원_시간대의_하루_경계다(t *testing.T) {
	tests := []struct {
		name string
		zone string
		date string
		want string
	}{
		{"서울 일반 날", "Asia/Seoul", "2027-03-14", "2027-03-13T15:00:00Z"},
		{"뉴욕 EST 일반 날", "America/New_York", "2027-01-04", "2027-01-04T05:00:00Z"},
		{"뉴욕 DST 시작일(0시는 EST)", "America/New_York", "2027-03-14", "2027-03-14T05:00:00Z"},
		{"뉴욕 DST 시작 다음 날(EDT)", "America/New_York", "2027-03-15", "2027-03-15T04:00:00Z"},
		{"뉴욕 DST 종료일(0시는 EDT)", "America/New_York", "2027-11-07", "2027-11-07T04:00:00Z"},
		{"UTC", "UTC", "2027-03-14", "2027-03-14T00:00:00Z"},
		{"Santiago 0시가 없는 날은 첫 순간", "America/Santiago", "2027-09-05", "2027-09-05T04:00:00Z"},
		{"Havana 0시가 없는 날은 첫 순간", "America/Havana", "2027-03-14", "2027-03-14T05:00:00Z"},
		{"Lord_Howe 반 시간 오프셋", "Australia/Lord_Howe", "2027-01-04", "2027-01-03T13:00:00Z"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d, err := localtime.ParseDate(tc.date)
			if err != nil {
				t.Fatal(err)
			}
			got := localtime.StartOfDay(d, mustLoc(t, tc.zone))
			if want := mustUTC(t, tc.want); !got.Equal(want) {
				t.Errorf("StartOfDay = %s, want %s", got.UTC().Format(time.RFC3339), want.UTC().Format(time.RFC3339))
			}
		})
	}
}

func TestStartOfDay_BR29_하루_길이는_전환일에_달라진다(t *testing.T) {
	tests := []struct {
		name string
		zone string
		date string
		want time.Duration
	}{
		{"뉴욕 DST 시작일 23시간", "America/New_York", "2027-03-14", 23 * time.Hour},
		{"뉴욕 DST 종료일 25시간", "America/New_York", "2027-11-07", 25 * time.Hour},
		{"뉴욕 평범한 날 24시간", "America/New_York", "2027-06-01", 24 * time.Hour},
		{"서울 24시간", "Asia/Seoul", "2027-03-14", 24 * time.Hour},
		{"Santiago 0시 공백 있는 날 23시간", "America/Santiago", "2027-09-05", 23 * time.Hour},
		{"Lord_Howe 시작일 23시간 30분", "Australia/Lord_Howe", "2027-10-03", 23*time.Hour + 30*time.Minute},
		{"Lord_Howe 종료일 24시간 30분", "Australia/Lord_Howe", "2027-04-04", 24*time.Hour + 30*time.Minute},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d, err := localtime.ParseDate(tc.date)
			if err != nil {
				t.Fatal(err)
			}
			loc := mustLoc(t, tc.zone)
			got := localtime.StartOfDay(d.AddDays(1), loc).Sub(localtime.StartOfDay(d, loc))
			if got != tc.want {
				t.Errorf("하루 길이 = %v, want %v", got, tc.want)
			}
		})
	}
}
