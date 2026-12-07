package domain

import "errors"

// SignUp은 검증을 마친 가입 입력이다(EP-10).
type SignUp struct {
	LoginID     LoginID
	Email       Email
	DisplayName DisplayName
	Password    string // 평문. 해시 전까지만 쓰고 저장·기록하지 않는다
	// TimeZone은 적용할 시간대 이름이다. 없거나 지원하지 않으면 UTC다(BR-04, Q-83).
	TimeZone string
	// TimeZoneFallback은 입력 시간대가 있었지만 지원하지 않아 UTC로 바뀌었는지 나타낸다(SCR-02 안내).
	TimeZoneFallback bool
}

// ValidateSignUp은 모든 필드를 검사해 오류를 errors.Join으로 한 번에 돌려준다.
// timeZone은 오류가 아니라 UTC로 대체한다(EP-10).
func ValidateSignUp(loginID, email, displayName, password, timeZone string) (SignUp, error) {
	var errs []error
	var out SignUp

	id, err := NewLoginID(loginID)
	if err != nil {
		errs = append(errs, err)
	}
	out.LoginID = id
	if out.Email, err = NewEmail(email); err != nil {
		errs = append(errs, err)
	}
	if out.DisplayName, err = NewDisplayName(displayName); err != nil {
		errs = append(errs, err)
	}
	if id.String() != "" {
		err = ValidatePasswordFor(password, id)
	} else {
		err = ValidatePassword(password)
	}
	if err != nil {
		errs = append(errs, err)
	}
	out.Password = password

	out.TimeZone = DefaultTimeZone
	if timeZone != "" {
		if ValidateTimeZone(timeZone) == nil {
			out.TimeZone = timeZone
		} else {
			out.TimeZoneFallback = true
		}
	}
	if len(errs) > 0 {
		return SignUp{}, errors.Join(errs...)
	}
	return out, nil
}
