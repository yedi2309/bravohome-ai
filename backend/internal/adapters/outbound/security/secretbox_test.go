package security

import (
	"bytes"
	"errors"
	"testing"
)

func TestSecretBoxRoundTrip(t *testing.T) {
	box, err := NewSecretBox([]byte("a-pepper-of-at-least-thirty-two-bytes!!"))
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte(`{"provider":"anthropic","anthropicKey":"sk-ant-secret"}`)
	sealed, err := box.Seal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("sk-ant-secret")) {
		t.Fatal("sealed blob contains the plaintext")
	}
	again, _ := box.Seal(plain)
	if bytes.Equal(sealed, again) {
		t.Fatal("two seals of the same plaintext must differ (random nonce)")
	}
	got, err := box.Open(sealed)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("Open = %q, %v", got, err)
	}
}

func TestSecretBoxRejectsTamperingAndOtherKeys(t *testing.T) {
	box, _ := NewSecretBox([]byte("a-pepper-of-at-least-thirty-two-bytes!!"))
	other, _ := NewSecretBox([]byte("another-pepper-of-at-least-32-bytes!!!"))
	sealed, _ := box.Seal([]byte("secret"))

	flipped := bytes.Clone(sealed)
	flipped[len(flipped)-1] ^= 0x01
	version := bytes.Clone(sealed)
	version[0] = 2
	for name, blob := range map[string][]byte{
		"tampered": flipped, "version": version, "short": sealed[:5], "empty": nil,
	} {
		if _, err := box.Open(blob); !errors.Is(err, ErrSecretBox) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := other.Open(sealed); !errors.Is(err, ErrSecretBox) {
		t.Errorf("other key: err = %v", err)
	}
}

func TestSecretBoxNeedsLongSecret(t *testing.T) {
	if _, err := NewSecretBox([]byte("too-short")); err == nil {
		t.Fatal("a short secret must be rejected")
	}
}
