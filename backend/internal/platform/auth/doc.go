// Package auth는 Access Token(JWT), 인증 미들웨어용 Authenticator, Refresh Token 쿠키,
// 비밀번호 해시(argon2id), 무작위 비밀 값 생성을 둔다(8-project-principle 7.2절, OPS-03).
// 비밀 값(토큰, 비밀번호, 쿠키 값)은 오류 메시지와 로그에 넣지 않는다(OPS-06).
package auth
