package auth_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"golang.org/x/crypto/argon2"

	"tcalendar/backend/internal/platform/auth"
)

const (
	phcPrefix = "$argon2id$v=19$m=19456,t=2,p=1$"
	password  = "correct horse battery staple"
)

// fixedRand는 결정적 솔트용 입력이다.
func fixedRand() *bytes.Reader { return bytes.NewReader(bytes.Repeat([]byte{7}, 256)) }

// blockingReader는 Read가 시작되면 started를 닫고 release가 닫힐 때까지 막힌 뒤 고정 바이트를 돌려준다.
type blockingReader struct {
	started chan struct{}
	release chan struct{}
}

func (b *blockingReader) Read(p []byte) (int, error) {
	select {
	case <-b.started:
	default:
		close(b.started)
	}
	<-b.release
	for i := range p {
		p[i] = 9
	}
	return len(p), nil
}

// phc는 x/crypto로 임의 파라미터의 PHC 문자열을 만든다.
func phc(pw string, m, t uint32, p uint8) string {
	salt := bytes.Repeat([]byte{3}, 16)
	key := argon2.IDKey([]byte(pw), salt, t, m, p, 32)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", m, t, p, enc.EncodeToString(salt), enc.EncodeToString(key))
}

func TestHasher_ADR11_HashFormatAndDeterminism(t *testing.T) {
	h := auth.NewHasher(fixedRand(), 2)
	enc, err := h.Hash(context.Background(), password)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, phcPrefix) {
		t.Fatalf("encoded = %q", enc)
	}
	parts := strings.Split(enc, "$")
	if len(parts) != 6 || parts[4] == "" || parts[5] == "" {
		t.Fatalf("PHC parts = %q", parts)
	}
	if strings.Contains(enc, "=") && strings.Contains(parts[4]+parts[5], "=") {
		t.Errorf("base64에 패딩이 있다: %q", enc)
	}

	again, err := auth.NewHasher(fixedRand(), 2).Hash(context.Background(), password)
	if err != nil {
		t.Fatal(err)
	}
	if again != enc {
		t.Errorf("같은 rnd인데 결과가 다르다:\n%s\n%s", enc, again)
	}

	// 솔트를 무작위로 두면 같은 비밀번호도 다른 해시가 된다.
	h2 := auth.NewHasher(iotest.OneByteReader(bytes.NewReader(bytes.Repeat([]byte{1, 2, 3, 4}, 64))), 1)
	other, err := h2.Hash(context.Background(), password)
	if err != nil {
		t.Fatal(err)
	}
	if other == enc {
		t.Error("다른 솔트는 다른 해시여야 한다")
	}
}

func TestHasher_ADR11_VerifyMatchesAndMismatches(t *testing.T) {
	ctx := context.Background()
	h := auth.NewHasher(fixedRand(), 2)
	enc, err := h.Hash(ctx, password)
	if err != nil {
		t.Fatal(err)
	}

	ok, rehash, err := h.Verify(ctx, password, enc)
	if err != nil || !ok || rehash {
		t.Errorf("맞는 비밀번호: ok=%v rehash=%v err=%v", ok, rehash, err)
	}
	ok, rehash, err = h.Verify(ctx, password+"x", enc)
	if err != nil || ok || rehash {
		t.Errorf("틀린 비밀번호: ok=%v rehash=%v err=%v", ok, rehash, err)
	}
}

func TestHasher_NFR21_LowerParametersNeedRehash(t *testing.T) {
	ctx := context.Background()
	h := auth.NewHasher(fixedRand(), 2)

	low := phc(password, 4096, 2, 1)
	ok, rehash, err := h.Verify(ctx, password, low)
	if err != nil || !ok || !rehash {
		t.Errorf("낮은 m: ok=%v rehash=%v err=%v", ok, rehash, err)
	}
	ok, rehash, err = h.Verify(ctx, "wrong", low)
	if err != nil || ok {
		t.Errorf("낮은 m, 틀린 비밀번호: ok=%v rehash=%v err=%v", ok, rehash, err)
	}
	// 외부 구현이 만든 현재 파라미터 PHC도 호환되며 재해시가 필요 없다.
	cur := phc(password, 19456, 2, 1)
	ok, rehash, err = h.Verify(ctx, password, cur)
	if err != nil || !ok || rehash {
		t.Errorf("현재 파라미터: ok=%v rehash=%v err=%v", ok, rehash, err)
	}
	if !strings.HasPrefix(cur, phcPrefix) {
		t.Fatalf("시험 도우미가 잘못됐다: %q", cur)
	}
}

func TestHasher_ADR11_VerifyRejectsMalformedEncodings(t *testing.T) {
	ctx := context.Background()
	h := auth.NewHasher(fixedRand(), 1)
	salt := base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 16))
	hash := base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{4}, 32))
	cases := map[string]string{
		"빈 문자열":           "",
		"PHC 아님":          "plaintext-password",
		"해시 부분 없음":        "$argon2id$v=19$m=19456,t=2,p=1$" + salt,
		"필드 부족":           "$argon2id$v=19$m=19456,t=2,p=1",
		"필드 과다":           "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "$" + hash + "$extra",
		"다른 알고리즘 argon2i": "$argon2i$v=19$m=19456,t=2,p=1$" + salt + "$" + hash,
		"다른 알고리즘 bcrypt":  "$2a$10$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234",
		"버전 불일치":          "$argon2id$v=16$m=19456,t=2,p=1$" + salt + "$" + hash,
		"버전 형식 오류":        "$argon2id$version19$m=19456,t=2,p=1$" + salt + "$" + hash,
		"파라미터 숫자 아님":      "$argon2id$v=19$m=abc,t=2,p=1$" + salt + "$" + hash,
		"파라미터 누락":         "$argon2id$v=19$m=19456,t=2$" + salt + "$" + hash,
		"솔트 base64 오류":    "$argon2id$v=19$m=19456,t=2,p=1$!!!$" + hash,
		"해시 base64 오류":    "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "$!!!",
		"패딩 있는 base64":    "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "==$" + hash,
		"솔트가 빈 값":         "$argon2id$v=19$m=19456,t=2,p=1$$" + hash,
		"해시가 빈 값":         "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "$",
	}
	for name, enc := range cases {
		t.Run(name, func(t *testing.T) {
			ok, rehash, err := h.Verify(ctx, password, enc)
			if err == nil || ok || rehash {
				t.Errorf("Verify = (%v, %v, %v), want error", ok, rehash, err)
			}
		})
	}
}

func TestHasher_ADR11_RandomSourceFailure(t *testing.T) {
	boom := errors.New("entropy exhausted")
	if enc, err := auth.NewHasher(iotest.ErrReader(boom), 1).Hash(context.Background(), password); err == nil || enc != "" {
		t.Errorf("Hash = (%q, %v), want error", enc, err)
	}
	if enc, err := auth.NewHasher(bytes.NewReader([]byte{1}), 1).Hash(context.Background(), password); err == nil || enc != "" {
		t.Errorf("짧은 입력: Hash = (%q, %v), want error", enc, err)
	}
	// 실패 뒤에도 세마포어 자리가 반납되어 다음 호출이 막히지 않는다.
	h := auth.NewHasher(iotest.ErrReader(boom), 1)
	for range 3 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, err := h.Hash(ctx, password)
		cancel()
		if errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("실패한 Hash가 세마포어를 반납하지 않았다")
		}
	}
}

func TestHasher_ADR11_VerifyDummyCompletes(t *testing.T) {
	h := auth.NewHasher(fixedRand(), 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.VerifyDummy(context.Background(), password)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("VerifyDummy가 끝나지 않는다")
	}
	// 빈 비밀번호와 취소된 컨텍스트에서도 패닉 없이 돌아온다.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h.VerifyDummy(ctx, "")
}

func TestHasher_NFR21_SemaphoreHonorsContextWhileWaiting(t *testing.T) {
	// 첫 Hash가 rnd 읽기에서 막혀 자리를 쥐고 있는 동안 두 번째 호출들은 ctx 오류로 끝나야 한다.
	holderRnd := &blockingReader{started: make(chan struct{}), release: make(chan struct{})}
	h := auth.NewHasher(holderRnd, 1)

	holderDone := make(chan error, 1)
	go func() {
		_, err := h.Hash(context.Background(), password)
		holderDone <- err
	}()
	select {
	case <-holderRnd.started:
	case <-time.After(10 * time.Second):
		t.Fatal("첫 Hash가 시작되지 않았다")
	}

	t.Run("이미 취소된 ctx", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := h.Hash(ctx, password); !errors.Is(err, context.Canceled) {
			t.Errorf("Hash err = %v, want context.Canceled", err)
		}
		if ok, _, err := h.Verify(ctx, password, phc(password, 4096, 2, 1)); ok || !errors.Is(err, context.Canceled) {
			t.Errorf("Verify = (%v, %v), want context.Canceled", ok, err)
		}
	})
	t.Run("대기 중 취소", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		res := make(chan error, 1)
		go func() {
			_, err := h.Hash(ctx, password)
			res <- err
		}()
		select {
		case err := <-res:
			t.Fatalf("자리가 없는데 Hash가 먼저 끝났다: %v", err)
		case <-time.After(100 * time.Millisecond):
		}
		cancel()
		select {
		case err := <-res:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("Hash err = %v, want context.Canceled", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("취소했는데 대기가 풀리지 않는다")
		}
	})
	t.Run("기한 초과", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		if _, err := h.Hash(ctx, password); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Hash err = %v, want context.DeadlineExceeded", err)
		}
	})

	close(holderRnd.release)
	select {
	case err := <-holderDone:
		if err != nil {
			t.Errorf("첫 Hash = %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("첫 Hash가 끝나지 않는다")
	}
	// 자리가 반납되어 다시 사용할 수 있다.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := h.Hash(ctx, password); err != nil {
		t.Errorf("반납 뒤 Hash = %v", err)
	}
}
