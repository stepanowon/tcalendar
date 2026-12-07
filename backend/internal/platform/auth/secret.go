package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"io"
)

const secretBytes = 32

// NewSecret은 rnd(nil이면 crypto/rand)에서 256비트를 읽어 base64url(무패딩) 문자열로 돌려준다.
func NewSecret(rnd io.Reader) (string, error) {
	if rnd == nil {
		rnd = rand.Reader
	}
	buf := make([]byte, secretBytes)
	if _, err := io.ReadFull(rnd, buf); err != nil {
		return "", fmt.Errorf("auth: read random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// HashSecret은 비밀 값의 SHA-256 해시를 돌려준다. 저장에는 이 해시만 쓴다(OPS-03).
func HashSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// EqualHash는 두 해시를 상수 시간으로 비교한다.
func EqualHash(a, b []byte) bool {
	return subtle.ConstantTimeCompare(a, b) == 1
}
