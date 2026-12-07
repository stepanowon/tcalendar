package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"

	"golang.org/x/crypto/argon2"
)

// argon2id 파라미터(ADR-11, 아키텍처 7.9절).
const (
	argonMemoryKiB = 19456
	argonTime      = 2
	argonThreads   = 1
	saltLen        = 16
	keyLen         = 32
)

// ErrInvalidHash는 PHC 문자열 형식이 올바르지 않음을 뜻한다.
var ErrInvalidHash = errors.New("invalid password hash format")

// Hasher는 동시 계산 수를 제한하는 argon2id 해시 도구이다.
type Hasher struct {
	rnd   io.Reader
	sem   chan struct{}
	dummy string
}

// NewHasher는 rnd(솔트 원천, nil이면 crypto/rand)와 동시 해시 수 상한으로 Hasher를 만든다. concurrency<=0이면 CPU 수이다.
func NewHasher(rnd io.Reader, concurrency int) *Hasher {
	if concurrency <= 0 {
		concurrency = runtime.NumCPU()
	}
	if rnd == nil {
		rnd = rand.Reader
	}
	h := &Hasher{rnd: rnd, sem: make(chan struct{}, concurrency)}
	// 더미 해시는 고정 솔트로 미리 계산한다(NFR-22). 난수 원천을 소비하지 않는다.
	salt := make([]byte, saltLen)
	h.dummy = encode(salt, argon2.IDKey([]byte("dummy-password"), salt, argonTime, argonMemoryKiB, argonThreads, keyLen),
		argonMemoryKiB, argonTime, argonThreads)
	return h
}

func (h *Hasher) acquire(ctx context.Context) error {
	select {
	case h.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *Hasher) release() { <-h.sem }

func encode(salt, key []byte, m, t, p uint32) string {
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, m, t, p, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// Hash는 비밀번호를 argon2id PHC 문자열로 해시한다.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	defer h.release()
	salt := make([]byte, saltLen)
	if _, err := io.ReadFull(h.rnd, salt); err != nil {
		return "", fmt.Errorf("auth: read salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, keyLen)
	return encode(salt, key, argonMemoryKiB, argonTime, argonThreads), nil
}

type phc struct {
	m, t    uint32
	p       uint8
	salt    []byte
	key     []byte
	version int
}

func parsePHC(encoded string) (phc, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return phc{}, ErrInvalidHash
	}
	var r phc
	if _, err := fmt.Sscanf(parts[2], "v=%d", &r.version); err != nil || r.version != argon2.Version {
		return phc{}, ErrInvalidHash
	}
	var p uint32
	if n, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &r.m, &r.t, &p); err != nil || n != 3 {
		return phc{}, ErrInvalidHash
	}
	if r.m == 0 || r.t == 0 || p == 0 || p > 255 || r.m > 1<<22 || r.t > 64 {
		return phc{}, ErrInvalidHash
	}
	r.p = uint8(p)
	var err error
	if r.salt, err = base64.RawStdEncoding.DecodeString(parts[4]); err != nil || len(r.salt) == 0 {
		return phc{}, ErrInvalidHash
	}
	if r.key, err = base64.RawStdEncoding.DecodeString(parts[5]); err != nil || len(r.key) == 0 {
		return phc{}, ErrInvalidHash
	}
	return r, nil
}

// Verify는 비밀번호가 encoded와 일치하는지 상수 시간으로 비교한다.
// 저장된 파라미터가 현재 파라미터보다 낮으면 needsRehash가 true이다(일치할 때만 의미 있다).
func (h *Hasher) Verify(ctx context.Context, password, encoded string) (ok, needsRehash bool, err error) {
	d, err := parsePHC(encoded)
	if err != nil {
		return false, false, err
	}
	if err := h.acquire(ctx); err != nil {
		return false, false, err
	}
	defer h.release()
	key := argon2.IDKey([]byte(password), d.salt, d.t, d.m, d.p, uint32(len(d.key)))
	if subtle.ConstantTimeCompare(key, d.key) != 1 {
		return false, false, nil
	}
	needsRehash = d.m < argonMemoryKiB || d.t < argonTime || d.p < argonThreads || len(d.key) < keyLen
	return true, needsRehash, nil
}

// VerifyDummy는 없는 식별자의 처리 시간을 맞추려고 더미 해시를 검증한다(NFR-22). 결과는 버린다.
func (h *Hasher) VerifyDummy(ctx context.Context, password string) {
	_, _, _ = h.Verify(ctx, password, h.dummy)
}
