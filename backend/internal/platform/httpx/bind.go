package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"
)

// MaxBodyBytes는 요청 본문의 최대 크기다(1 MiB).
const MaxBodyBytes = 1 << 20

// BindJSON은 요청 본문을 JSON으로 읽어 dst에 넣는다. 모르는 필드는 무시한다(Q-201).
// Content-Type이 application/json이 아니거나, 본문이 비었거나 1 MiB를 넘거나, JSON이 깨졌거나
// 타입이 맞지 않으면 ErrMalformedRequest를 감싼 오류를 돌려준다. 값 검증은 하지 않는다.
func BindJSON(c *gin.Context, dst any) error {
	mt, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mt != "application/json" {
		return fmt.Errorf("%w: content type must be application/json", ErrMalformedRequest)
	}
	if c.Request.Body == nil {
		return fmt.Errorf("%w: empty body", ErrMalformedRequest)
	}
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, MaxBodyBytes))
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: %s", ErrMalformedRequest, describeDecodeError(err))
	}
	// JSON 값 하나만 허용한다. 뒤에 다른 내용이 있으면 깨진 요청이다.
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: unexpected data after JSON value", ErrMalformedRequest)
	}
	return nil
}

// describeDecodeError는 본문 값을 담지 않는 설명만 돌려준다.
func describeDecodeError(err error) string {
	var (
		syn    *json.SyntaxError
		typ    *json.UnmarshalTypeError
		tooBig *http.MaxBytesError
	)
	switch {
	case errors.Is(err, io.EOF):
		return "empty body"
	case errors.As(err, &tooBig):
		return "body too large"
	case errors.As(err, &syn):
		return "invalid JSON"
	case errors.As(err, &typ):
		return "type mismatch at " + typ.Field
	default:
		return "invalid JSON"
	}
}
