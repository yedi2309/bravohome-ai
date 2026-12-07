package security

import (
	"bytes"
	"strings"
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain/identity"
)

// fastParams acelera los tests que no comprueban los parámetros reales.
var fastParams = Argon2Params{Memory: 1024, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}

func TestArgon2idUsesNISTParameters(t *testing.T) {
	h, err := NewArgon2idHasher(DefaultArgon2Params)
	if err != nil {
		t.Fatal(err)
	}

	hash, err := h.Hash("correct horse battery staple")

	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected hash format %q", hash)
	}
	if h.NeedsRehash(hash) {
		t.Fatal("fresh hash should not need rehash")
	}
}

func TestArgon2idVerify(t *testing.T) {
	h, _ := NewArgon2idHasher(fastParams)
	hash, _ := h.Hash("una frase de paso larga ñ")
	other, _ := h.Hash("una frase de paso larga ñ")

	ok, err := h.Verify(hash, "una frase de paso larga ñ")
	bad, _ := h.Verify(hash, "una frase de paso larga n")

	if err != nil || !ok || bad {
		t.Fatalf("ok=%v bad=%v err=%v", ok, bad, err)
	}
	if hash == other {
		t.Fatal("salts must differ")
	}
}

func TestArgon2idRejectsMalformedOrAbusiveHashes(t *testing.T) {
	h, _ := NewArgon2idHasher(fastParams)
	for _, hash := range []string{
		"",
		"plain",
		"$2a$10$abcdefghijklmnopqrstuu",
		"$argon2i$v=19$m=1024,t=1,p=1$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=19$m=99999999,t=1,p=1$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=19$m=1024,t=1000,p=1$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=18$m=1024,t=1,p=1$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=19$m=1024,t=1,p=1$!!!$a2V5",
	} {
		if ok, err := h.Verify(hash, "x"); ok || err == nil {
			t.Errorf("%q: ok=%v err=%v", hash, ok, err)
		}
	}
}

func TestArgon2idRejectsWeakParameters(t *testing.T) {
	if _, err := NewArgon2idHasher(Argon2Params{Memory: 1024, Time: 1, Threads: 1, SaltLen: 4, KeyLen: 32}); err == nil {
		t.Fatal("expected error for short salt")
	}
}

func TestDummyVerifyDoesNotPanic(t *testing.T) {
	h, _ := NewArgon2idHasher(fastParams)
	h.DummyVerify("anything")
}

func TestOpaqueTokens(t *testing.T) {
	svc, err := NewOpaqueTokenService(bytes.Repeat([]byte("p"), 32))
	if err != nil {
		t.Fatal(err)
	}

	plain, hash, err := svc.NewSessionToken()
	plain2, _, _ := svc.NewSessionToken()

	if err != nil || len(plain) != 43 || len(hash) != 32 {
		t.Fatalf("plain=%q hash=%d err=%v", plain, len(hash), err)
	}
	if plain == plain2 {
		t.Fatal("tokens must be random")
	}
	if !bytes.Equal(svc.HashSessionToken(plain), hash) {
		t.Fatal("hash must be deterministic")
	}
	if strings.Contains(string(hash), plain) {
		t.Fatal("hash must not contain the token")
	}
}

func TestAPIKeyHMACDependsOnPepper(t *testing.T) {
	a, _ := NewOpaqueTokenService(bytes.Repeat([]byte("a"), 32))
	b, _ := NewOpaqueTokenService(bytes.Repeat([]byte("b"), 32))

	key, hash, err := a.NewAPIKey()

	if err != nil || !identity.LooksLikeAPIKey(key) || len(key) != 46 {
		t.Fatalf("key=%q err=%v", key, err)
	}
	if !bytes.Equal(a.HashAPIKey(key), hash) {
		t.Fatal("same pepper must give same HMAC")
	}
	if bytes.Equal(b.HashAPIKey(key), hash) {
		t.Fatal("a different pepper must give a different HMAC")
	}
	if bytes.Equal(a.HashSessionToken(key), hash) {
		t.Fatal("API keys must not be plain SHA-256")
	}
}

func TestTokenServiceRejectsShortPepper(t *testing.T) {
	if _, err := NewOpaqueTokenService(bytes.Repeat([]byte("p"), 31)); err == nil {
		t.Fatal("expected error")
	}
}

func TestPKCEChallengeRFC7636Vector(t *testing.T) {
	// Vector del apéndice B de RFC 7636.
	got, err := PKCEChallenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk")
	if err != nil || got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatalf("got %q err=%v", got, err)
	}
	if _, err := PKCEChallenge("short"); err == nil {
		t.Fatal("expected error for short verifier")
	}
}
