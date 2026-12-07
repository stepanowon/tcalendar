// 드래그 이동(BE-28) 도메인 시험. 기대 동작은 BR-22, BR-23, BR-61, Q-87, Q-111, Q-140, PRD AC-28, AC-29, AC-80, AC-90에서 옮겼다.
// 시간대는 time.Local이 아니라 이름으로 읽는다.
package domain_test

import (
	"errors"
	"slices"
	"testing"

	"tcalendar/backend/internal/schedule/domain"
	"tcalendar/backend/internal/schedule/domain/localtime"
)

// moveCodes는 errors.Join으로 묶인 필드 오류를 "필드:코드" 목록으로 푼다.
func moveCodes(err error) []string {
	var out []string
	var walk func(error)
	walk = func(e error) {
		if j, ok := e.(interface{ Unwrap() []error }); ok {
			for _, inner := range j.Unwrap() {
				walk(inner)
			}
			return
		}
		var fe domain.FieldError
		if errors.As(e, &fe) {
			out = append(out, fe.Field()+":"+fe.Code())
		}
	}
	if err != nil {
		walk(err)
	}
	slices.Sort(out)
	return out
}

func TestSchedule_AC28_AC80_AC90_MovedPeriod(t *testing.T) {
	cases := []struct {
		name     string
		zone     string
		from     domain.ScheduleInput
		move     domain.MoveInput
		wantFrom string // 새 시작(보는 시간대 오프셋 포함), 실패하면 ""
		wantTo   string
		wantErr  []string
	}{
		{
			name: "AC-28 03-03 10:00~03-04 12:00을 3/5로 옮기면 03-05 10:00~03-06 12:00이다(BR-23)", zone: "Asia/Seoul",
			from: updInput("2027-03-03", "10:00", "2027-03-04", "12:00", nil), move: domain.MoveInput{StartDate: "2027-03-05", StartTime: "10:00"},
			wantFrom: "2027-03-05T10:00:00+09:00", wantTo: "2027-03-06T12:00:00+09:00",
		},
		{
			name: "시각을 바꿔 옮기면 길이를 유지한다(주·일뷰 15분 단위, Q-87)", zone: "Asia/Seoul",
			from: updInput("2027-03-03", "10:00", "2027-03-03", "11:30", nil), move: domain.MoveInput{StartDate: "2027-03-03", StartTime: "10:15"},
			wantFrom: "2027-03-03T10:15:00+09:00", wantTo: "2027-03-03T11:45:00+09:00",
		},
		{
			name: "AC-80 DST 시작을 걸친 22:00~04:00을 3/12로 옮기면 현지 시각이 유지되고 절대 길이는 6시간이다", zone: "America/New_York",
			from: updInput("2027-03-13", "22:00", "2027-03-14", "04:00", nil), move: domain.MoveInput{StartDate: "2027-03-12", StartTime: "22:00"},
			wantFrom: "2027-03-12T22:00:00-05:00", wantTo: "2027-03-13T04:00:00-05:00",
		},
		{
			name: "AC-90 A 02:30~04:00을 3/14로 옮기면 03:30~04:00이다(Q-111 (1))", zone: "America/New_York",
			from: updInput("2027-03-13", "02:30", "2027-03-13", "04:00", nil), move: domain.MoveInput{StartDate: "2027-03-14", StartTime: "02:30"},
			wantFrom: "2027-03-14T03:30:00-04:00", wantTo: "2027-03-14T04:00:00-04:00",
		},
		{
			name: "AC-90 B 02:30~03:15를 3/14로 옮기면 정한 시작 03:30이 종료보다 늦어 거부된다(Q-140)", zone: "America/New_York",
			from: updInput("2027-03-13", "02:30", "2027-03-13", "03:15", nil), move: domain.MoveInput{StartDate: "2027-03-14", StartTime: "02:30"},
			wantErr: []string{"period:START_AFTER_END"},
		},
		{
			name: "02:30~03:30을 3/14로 옮기면 길이 0이 되어 허용된다(Q-111)", zone: "America/New_York",
			from: updInput("2027-03-13", "02:30", "2027-03-13", "03:30", nil), move: domain.MoveInput{StartDate: "2027-03-14", StartTime: "02:30"},
			wantFrom: "2027-03-14T03:30:00-04:00", wantTo: "2027-03-14T03:30:00-04:00",
		},
		{
			name: "DST 끝에서 두 번 있는 시각은 앞의 것으로 정한다(BR-61)", zone: "America/New_York",
			from: updInput("2027-11-06", "01:30", "2027-11-06", "03:00", nil), move: domain.MoveInput{StartDate: "2027-11-07", StartTime: "01:30"},
			wantFrom: "2027-11-07T01:30:00-04:00", wantTo: "2027-11-07T03:00:00-05:00",
		},
		{
			name: "종일 일정은 시작일과 종료일을 같은 일수만큼 옮긴다", zone: "Asia/Seoul",
			from: updInput("2027-03-03", "", "2027-03-05", "", nil), move: domain.MoveInput{StartDate: "2027-03-10"},
			wantFrom: "2027-03-10", wantTo: "2027-03-12",
		},
		{
			name: "종일 일정은 월 경계를 넘어 옮길 수 있다", zone: "UTC",
			from: updInput("2027-02-27", "", "2027-02-28", "", nil), move: domain.MoveInput{StartDate: "2027-03-02"},
			wantFrom: "2027-03-02", wantTo: "2027-03-03",
		},
		{
			name: "Q-87 종일 일정에 시각을 주면 전환이라 거부한다", zone: "Asia/Seoul",
			from: updInput("2027-03-03", "", "2027-03-03", "", nil), move: domain.MoveInput{StartDate: "2027-03-04", StartTime: "10:00"},
			wantErr: []string{"startTime:ALL_DAY_CONVERSION_NOT_ALLOWED"},
		},
		{
			name: "Q-87 시각 일정에 시각이 없으면 전환이라 거부한다", zone: "Asia/Seoul",
			from: updInput("2027-03-03", "10:00", "2027-03-03", "11:00", nil), move: domain.MoveInput{StartDate: "2027-03-04"},
			wantErr: []string{"startTime:ALL_DAY_CONVERSION_NOT_ALLOWED"},
		},
		{
			name: "날짜가 없으면 REQUIRED, 시각 형식이 틀리면 FORMAT_INVALID이며 모아서 돌려준다", zone: "Asia/Seoul",
			from: updInput("2027-03-03", "10:00", "2027-03-03", "11:00", nil), move: domain.MoveInput{StartTime: "25:00"},
			wantErr: []string{"startDate:REQUIRED", "startTime:FORMAT_INVALID"},
		},
		{
			name: "날짜 형식이 틀리면 FORMAT_INVALID다", zone: "Asia/Seoul",
			from: updInput("2027-03-03", "", "2027-03-03", "", nil), move: domain.MoveInput{StartDate: "2027-3-4"},
			wantErr: []string{"startDate:FORMAT_INVALID"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			loc := mustLoc(t, tc.zone)
			s := updSchedule(t, tc.from, loc)
			before := s.Period
			p, err := s.MovedPeriod(tc.move, loc)
			if tc.wantErr != nil {
				if got := moveCodes(err); !slices.Equal(got, tc.wantErr) {
					t.Fatalf("errors = %v (%v), want %v", got, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var from, to string
			if p.AllDay {
				from, to = p.StartDate.String(), p.EndDate.String()
			} else {
				from, to = localtime.FormatOffset(p.StartAt, loc), localtime.FormatOffset(p.EndAt, loc)
			}
			if from != tc.wantFrom || to != tc.wantTo {
				t.Errorf("period = %s ~ %s, want %s ~ %s", from, to, tc.wantFrom, tc.wantTo)
			}
			if p.AllDay != before.AllDay {
				t.Error("이동은 종일 여부를 바꾸지 않는다")
			}
			if s.Period != before {
				t.Error("MovedPeriod는 일정 값을 바꾸지 않는다")
			}
		})
	}
}

func TestSchedule_AC29_BR23_RecurringIsNotMovable(t *testing.T) {
	loc := mustLoc(t, "Asia/Seoul")
	for name, in := range map[string]domain.ScheduleInput{
		"시각 반복": updInput("2027-03-03", "10:00", "2027-03-03", "11:00", weekly("WED")),
		"종일 반복": updInput("2027-03-03", "", "2027-03-03", "", daily("")),
	} {
		t.Run(name, func(t *testing.T) {
			s := updSchedule(t, in, loc)
			// 입력 오류가 함께 있어도 이동 불가가 먼저다.
			_, err := s.MovedPeriod(domain.MoveInput{}, loc)
			var coded interface{ Code() string }
			if !errors.Is(err, domain.ErrScheduleNotMovable) || !errors.As(err, &coded) || coded.Code() != "SCHEDULE_NOT_MOVABLE" {
				t.Fatalf("err = %v, want SCHEDULE_NOT_MOVABLE", err)
			}
		})
	}
}

func TestSchedule_MovedPeriod_NilLocation(t *testing.T) {
	s := updSchedule(t, updInput("2027-03-03", "10:00", "2027-03-03", "11:00", nil), mustLoc(t, "UTC"))
	if _, err := s.MovedPeriod(domain.MoveInput{StartDate: "2027-03-04", StartTime: "10:00"}, nil); !errors.Is(err, domain.ErrNilLocation) {
		t.Errorf("err = %v, want ErrNilLocation", err)
	}
}

func TestErrCompletionTargetMismatch_Contract(t *testing.T) {
	var coded interface {
		Code() string
		Kind() string
	}
	if !errors.As(domain.ErrCompletionTargetMismatch, &coded) || coded.Code() != "COMPLETION_TARGET_MISMATCH" || coded.Kind() != domain.KindRule {
		t.Errorf("err = %v", domain.ErrCompletionTargetMismatch)
	}
}
