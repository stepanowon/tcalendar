package auth_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"testing"
	"testing/iotest"

	"tcalendar/backend/internal/platform/auth"
)

var base64URLNoPad = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

func TestSecret_NFR21_NewSecretFormatAndUniqueness(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		s, err := auth.NewSecret(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if !base64URLNoPad.MatchString(s) {
			t.Fatalf("secret = %q, want 43 chars of base64url without padding", s)
		}
		raw, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil || len(raw) != 32 {
			t.Fatalf("decode = %d bytes, %v", len(raw), err)
		}
		if seen[s] {
			t.Fatalf("중복 비밀: %q", s)
		}
		seen[s] = true
	}
}

func TestSecret_NFR21_NewSecretUsesGivenReader(t *testing.T) {
	data := bytes.Repeat([]byte{0xAB}, 64)
	a, err := auth.NewSecret(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	b, err := auth.NewSecret(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Errorf("같은 입력인데 결과가 다르다: %q %q", a, b)
	}
	if want := base64.RawURLEncoding.EncodeToString(data[:32]); a != want {
		t.Errorf("secret = %q, want %q", a, want)
	}
}

func TestSecret_NFR21_NewSecretReaderFailure(t *testing.T) {
	boom := errors.New("entropy exhausted")
	if s, err := auth.NewSecret(iotest.ErrReader(boom)); err == nil || s != "" {
		t.Errorf("NewSecret = (%q, %v), want error", s, err)
	}
	if s, err := auth.NewSecret(bytes.NewReader(make([]byte, 10))); err == nil || s != "" {
		t.Errorf("짧은 입력: NewSecret = (%q, %v), want error", s, err)
	}
}

func TestSecret_NFR21_HashSecretKnownVector(t *testing.T) {
	got := auth.HashSecret("abc")
	if len(got) != 32 {
		t.Fatalf("len = %d", len(got))
	}
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if hex.EncodeToString(got) != want {
		t.Errorf("SHA-256(abc) = %x", got)
	}
	if !bytes.Equal(auth.HashSecret("abc"), got) {
		t.Error("결정적이어야 한다")
	}
	if bytes.Equal(auth.HashSecret("abd"), got) {
		t.Error("다른 입력은 다른 해시여야 한다")
	}
}

func TestSecret_NFR21_EqualHash(t *testing.T) {
	a := auth.HashSecret("one")
	cases := []struct {
		name string
		x, y []byte
		want bool
	}{
		{"같음", a, auth.HashSecret("one"), true},
		{"다름", a, auth.HashSecret("two"), false},
		{"길이 다름", a, a[:16], false},
		{"nil과 빈 값", nil, []byte{}, true},
		{"빈 값과 해시", nil, a, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := auth.EqualHash(tc.x, tc.y); got != tc.want {
				t.Errorf("EqualHash = %v, want %v", got, tc.want)
			}
		})
	}
}
