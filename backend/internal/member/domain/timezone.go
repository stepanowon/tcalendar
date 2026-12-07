package domain

import (
	"time"
	_ "time/tzdata" // 시스템 tzdata에 기대지 않고 내장 데이터로 읽는다(Q-136).
)

// DefaultTimeZone은 시간대를 읽지 못할 때의 이름이다(Q-136).
const DefaultTimeZone = "UTC"

const timeZoneMaxLen = 64

// LoadTimeZone은 IANA 이름의 시간대를 내장 tzdata로 읽는다. 빈 값, 'Local', 읽지 못한 이름은 UTC다(Q-136).
func LoadTimeZone(name string) *time.Location {
	if err := ValidateTimeZone(name); err != nil {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// ValidateTimeZone은 내장 tzdata로 읽을 수 있는 IANA 이름(별칭 포함, 'Local' 제외, 1~64자)인지 검사한다.
// 실패하면 timeZone 필드의 TIME_ZONE_UNSUPPORTED 오류다(Q-83, Q-136).
func ValidateTimeZone(name string) error {
	if name == "" || len(name) > timeZoneMaxLen || name == "Local" {
		return newFieldError(FieldTimeZone, CodeTimeZoneUnsupported, nil)
	}
	if _, err := time.LoadLocation(name); err != nil {
		return newFieldError(FieldTimeZone, CodeTimeZoneUnsupported, nil)
	}
	return nil
}

// SupportedTimeZones는 선택지로 내보내는 지원 시간대의 대표 이름을 이름순으로 돌려준다(EP-25, Q-211).
// 별칭(예: Asia/Calcutta)은 입력으로는 받지만(ValidateTimeZone, Q-136) 목록에는 없다. 호출마다 복사본이다.
// 목록은 `go generate`(cmd/gentimezones)가 내장 tzdata 원본에서 만든다.
func SupportedTimeZones() []string {
	return append([]string(nil), supportedTimeZones...)
}
