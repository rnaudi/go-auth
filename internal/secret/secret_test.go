package secret

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

func TestNewURLRejectsInvalidSize(t *testing.T) {
	t.Parallel()

	for _, n := range []int{0, -1} {
		_, err := NewURL(n)
		if err == nil {
			t.Fatalf("NewURL(%d) error = nil, want non-nil", n)
		}
	}
}

func TestHashReturnsSHA256LookupValue(t *testing.T) {
	t.Parallel()

	got := Hash("secret")
	want := sha256.Sum256([]byte("secret"))
	if !bytes.Equal(got, want[:]) {
		t.Fatalf("Hash() = %x, want %x", got, want)
	}
}
