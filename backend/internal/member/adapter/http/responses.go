package http

import (
	nethttp "net/http"

	"github.com/gin-gonic/gin"

	"tcalendar/backend/internal/member/app"
)

// signupAcceptedBody는 EP-10 202 본문이다. 이메일 사용 여부와 무관하게 같은 필드 구성이다(API 설계 2.11절, BR-54).
type signupAcceptedBody struct {
	LoginID  string `json:"loginId"`
	Email    string `json:"email"`
	TimeZone string `json:"timeZone"`
}

// respondSignupAccepted는 가입 요청의 존재 비노출 응답(202)을 쓰는 유일한 곳이다.
// 이메일을 아무도 안 쓰는 경우, 다른 활성 회원이 쓰는 경우, 안내 메일 한도를 넘은 경우가 모두 이 함수를 지나므로
// 상태 코드·본문·헤더가 같다(AC-66, AC-84, NFR-29). 분기 정보를 받지 않는 것이 의도다.
func respondSignupAccepted(c *gin.Context, res app.SignupResult) {
	c.JSON(nethttp.StatusAccepted, signupAcceptedBody{
		LoginID: res.LoginID, Email: res.Email, TimeZone: res.TimeZone,
	})
}

// respondNoContent는 본문 없는 성공(204)을 쓴다. 토큰·쿠키를 싣지 않는다(Q-114).
func respondNoContent(c *gin.Context) {
	c.Status(nethttp.StatusNoContent)
	c.Writer.WriteHeaderNow()
}
