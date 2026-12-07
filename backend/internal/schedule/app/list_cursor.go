package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"tcalendar/backend/internal/schedule/domain"
)

// kindMalformed는 platform/httpx의 malformed 종류(400)와 같은 문자열이다(CODE-06). domain은 이 종류를 정의하지 않는다.
const kindMalformed = "malformed"

// ErrInvalidCursor는 커서가 손상됐거나 서명이 맞지 않거나 조회 조건과 다르다(400 INVALID_CURSOR, Q-205).
// 공유 컨텍스트의 같은 코드 오류와 코드 값이 같다(API 설계 7.1절).
var ErrInvalidCursor error = domain.NewRuleError("INVALID_CURSOR", kindMalformed, "invalid cursor")

// errCursorKeyMissing은 커서 서명 키가 조립되지 않았다는 설정 오류다. 서버 오류(500)로 나간다.
var errCursorKeyMissing = errors.New("schedule list: cursor key not configured")

// cursorKeyLabel은 커서 서명 키를 비밀 값에서 갈라 쓰는 용도 표시다(다른 용도의 HMAC과 키를 나눈다).
const cursorKeyLabel = "tcalendar/schedule-list-cursor/v1"

// DeriveCursorKey는 조립 루트가 가진 비밀 값(예: JWT 서명 비밀)에서 목록 커서 서명 키를 만든다.
// 같은 비밀 값에서 같은 키가 나오며, 비밀 값이 바뀌면 이전 커서는 INVALID_CURSOR가 된다(화면은 처음부터 다시 불러온다).
func DeriveCursorKey(secret string) []byte {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(cursorKeyLabel))
	return m.Sum(nil)
}

// cursorPayload는 커서에 담는 내용이다(API 설계 2.5절): 마지막 행의 정렬 키·ID, 첫 쪽의 판정 시각, 조건 지문.
type cursorPayload struct {
	S int64  `json:"s"`           // 마지막 행 정렬 시작(UnixMicro)
	E *int64 `json:"e,omitempty"` // 마지막 행 정렬 종료(UnixMicro). 없으면 종료 없음
	I string `json:"i"`           // 마지막 행 ID
	A int64  `json:"a"`           // 첫 쪽 판정 시각(UnixMicro)
	F string `json:"f"`           // 조건 지문
}

// cursorCodec은 커서를 만들고 읽는다. 형식은 base64url(JSON) + "." + base64url(HMAC-SHA256)이다.
type cursorCodec struct{ key []byte }

func (c cursorCodec) mac(body string) []byte {
	m := hmac.New(sha256.New, c.key)
	m.Write([]byte(body))
	return m.Sum(nil)
}

func (c cursorCodec) encode(cur ScheduleCursor, asOf time.Time, fingerprint string) (string, error) {
	if len(c.key) == 0 {
		return "", errCursorKeyMissing
	}
	p := cursorPayload{S: cur.Start.UnixMicro(), I: cur.ID.String(), A: asOf.UnixMicro(), F: fingerprint}
	if cur.End != nil {
		e := cur.End.UnixMicro()
		p.E = &e
	}
	raw, err := json.Marshal(p)
	if err != nil { // 고정 구조라 일어나지 않는다.
		return "", fmt.Errorf("encode cursor: %w", err)
	}
	body := base64.RawURLEncoding.EncodeToString(raw)
	return body + "." + base64.RawURLEncoding.EncodeToString(c.mac(body)), nil
}

// decode는 커서를 읽는다. 서명·형식·조건 지문이 맞지 않으면 ErrInvalidCursor다.
func (c cursorCodec) decode(s, fingerprint string) (ScheduleCursor, time.Time, error) {
	if len(c.key) == 0 {
		return ScheduleCursor{}, time.Time{}, errCursorKeyMissing
	}
	body, sig, ok := strings.Cut(s, ".")
	if !ok {
		return ScheduleCursor{}, time.Time{}, ErrInvalidCursor
	}
	got, err := base64.RawURLEncoding.Strict().DecodeString(sig)
	if err != nil || !hmac.Equal(got, c.mac(body)) {
		return ScheduleCursor{}, time.Time{}, ErrInvalidCursor
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(body)
	if err != nil {
		return ScheduleCursor{}, time.Time{}, ErrInvalidCursor
	}
	var p cursorPayload
	if err := json.Unmarshal(raw, &p); err != nil || p.F != fingerprint {
		return ScheduleCursor{}, time.Time{}, ErrInvalidCursor
	}
	id, err := uuid.Parse(p.I)
	if err != nil {
		return ScheduleCursor{}, time.Time{}, ErrInvalidCursor
	}
	cur := ScheduleCursor{Start: time.UnixMicro(p.S).UTC(), ID: id}
	if p.E != nil {
		e := time.UnixMicro(*p.E).UTC()
		cur.End = &e
	}
	return cur, time.UnixMicro(p.A).UTC(), nil
}

// listConditions는 조건 지문을 이루는 값이다. 요청이 보낸 조건 그대로이며(선택지에서 빠지는 값 포함),
// 같은 조건이 값의 순서·중복만 달라도 같은 지문이 되게 정렬·중복 제거한다.
type listConditions struct {
	viewer     uuid.UUID
	timeZone   string
	sort       ScheduleSort
	from, to   string
	statuses   []string
	sharers    []string
	categories []string
}

// fingerprint는 조건의 SHA-256 앞 12바이트(16진수)다. 회원·시간대·정렬·필터·기간이 달라지면 다른 커서로 본다.
func (c listConditions) fingerprint() string {
	canon := func(v []string) string {
		s := slices.Clone(v)
		slices.Sort(s)
		return strings.Join(slices.Compact(s), ",")
	}
	text := strings.Join([]string{
		"schedule-list/v1", c.viewer.String(), c.timeZone, string(c.sort), c.from, c.to,
		canon(c.statuses), canon(c.sharers), canon(c.categories),
	}, "|")
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:12])
}
