package auth

import (
	"net/http"
	"strconv"
)

const (
	// RefreshCookieName은 Refresh Token 쿠키 이름이다(Q-203).
	RefreshCookieName = "__Secure-tc_rt"
	// RefreshCookiePath는 Refresh Token 쿠키 경로이다.
	RefreshCookiePath = "/api/v1/auth/sessions"
	// refreshCookieMaxAge는 14일(초)이다.
	refreshCookieMaxAge = 14 * 24 * 60 * 60
)

// RefreshCookie는 Refresh Token의 Set-Cookie 헤더 값을 만드는 유일한 함수이다(OPS-03).
// value가 비어 있으면 삭제(Max-Age=0), 아니면 발급이다. 속성은 API 설계 2.2절 그대로이며 Domain은 없다.
func RefreshCookie(value string) string {
	maxAge := refreshCookieMaxAge
	if value == "" {
		maxAge = 0
	}
	return RefreshCookieName + "=" + value + "; HttpOnly; Secure; SameSite=Strict; Path=" +
		RefreshCookiePath + "; Max-Age=" + strconv.Itoa(maxAge)
}

// ReadRefreshCookie는 요청에서 Refresh Token 쿠키 값을 읽는다. 없거나 비어 있으면 false이다.
func ReadRefreshCookie(r *http.Request) (string, bool) {
	c, err := r.Cookie(RefreshCookieName)
	if err != nil || c.Value == "" {
		return "", false
	}
	return c.Value, true
}
