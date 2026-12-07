package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"
)

// errCursorKeyMissing은 커서 서명 키가 조립되지 않았다는 설정 오류다. 서버 오류(500)로 나간다.
var errCursorKeyMissing = errors.New("sharing request list: cursor key not configured")

// cursorKeyLabel은 커서 서명 키를 비밀 값에서 갈라 쓰는 용도 표시다.
const cursorKeyLabel = "tcalendar/sharing/request-cursor/v1"

// DeriveCursorKey는 조립 루트가 가진 비밀 값(예: JWT 서명 비밀)에서 보낸·받은 요청 목록 커서의 서명 키를 만든다(Q-205, Q-304).
// 비밀 값이 바뀌면 이전 커서는 INVALID_CURSOR가 된다.
func DeriveCursorKey(secret string) []byte {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(cursorKeyLabel))
	return m.Sum(nil)
}

// 커서 종류. 조건 지문에 들어가 보낸·받은 목록의 커서가 서로 쓰이지 않게 한다.
const (
	cursorKindSent     = "share-requests-sent"
	cursorKindReceived = "share-requests-received"
)

// requestCursorBody는 커서의 내용이다. F는 조회 조건(종류·회원)의 지문이라 다른 회원·다른 목록의 커서를 거른다(2.5절).
type requestCursorBody struct {
	R int64  `json:"r"` // 마지막 행 정렬 시각(UnixMicro): 보낸 목록은 요청 시각, 받은 목록은 기한
	I string `json:"i"` // 마지막 행 ID
	A int64  `json:"a"` // 첫 쪽 판정 시각(UnixMicro)
	F string `json:"f"` // 조건 지문
}

// requestCursorCodec은 커서를 만들고 읽는다. 형식은 base64url(JSON) + "." + base64url(HMAC-SHA256)이다.
type requestCursorCodec struct{ key []byte }

func cursorFingerprint(kind string, me uuid.UUID) string {
	sum := sha256.Sum256([]byte(kind + "|" + me.String()))
	return hex.EncodeToString(sum[:6])
}

func (c requestCursorCodec) mac(body string) []byte {
	m := hmac.New(sha256.New, c.key)
	m.Write([]byte(body))
	return m.Sum(nil)
}

func (c requestCursorCodec) encode(kind string, me uuid.UUID, at time.Time, id uuid.UUID, asOf time.Time) (string, error) {
	if len(c.key) == 0 {
		return "", errCursorKeyMissing
	}
	raw, err := json.Marshal(requestCursorBody{R: at.UnixMicro(), I: id.String(), A: asOf.UnixMicro(), F: cursorFingerprint(kind, me)})
	if err != nil { // 고정 구조라 일어나지 않는다.
		return "", fmt.Errorf("encode cursor: %w", err)
	}
	body := base64.RawURLEncoding.EncodeToString(raw)
	return body + "." + base64.RawURLEncoding.EncodeToString(c.mac(body)), nil
}

// decode는 커서를 읽는다. 서명·형식·조건 지문이 맞지 않으면 ErrInvalidCursor다.
func (c requestCursorCodec) decode(kind string, me uuid.UUID, s string) (at time.Time, id uuid.UUID, asOf time.Time, err error) {
	if len(c.key) == 0 {
		return at, id, asOf, errCursorKeyMissing
	}
	body, sig, ok := strings.Cut(s, ".")
	if !ok {
		return at, id, asOf, ErrInvalidCursor
	}
	got, derr := base64.RawURLEncoding.Strict().DecodeString(sig)
	if derr != nil || !hmac.Equal(got, c.mac(body)) {
		return at, id, asOf, ErrInvalidCursor
	}
	raw, derr := base64.RawURLEncoding.Strict().DecodeString(body)
	if derr != nil {
		return at, id, asOf, ErrInvalidCursor
	}
	var b requestCursorBody
	if json.Unmarshal(raw, &b) != nil || b.F != cursorFingerprint(kind, me) {
		return at, id, asOf, ErrInvalidCursor
	}
	id, derr = uuid.Parse(b.I)
	if derr != nil {
		return at, id, asOf, ErrInvalidCursor
	}
	return time.UnixMicro(b.R).UTC(), id, time.UnixMicro(b.A).UTC(), nil
}
