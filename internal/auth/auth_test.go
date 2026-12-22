package auth

import "testing"

func TestTokenCipherRoundTrip(t *testing.T) {
	cipher, err := NewTokenCipher("super-secret-test-key-1234567890")
	if err != nil {
		t.Fatalf("NewTokenCipher failed: %v", err)
	}

	plain := "ya29.a0AfH6SM_example_token"
	enc, err := cipher.Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	if enc == plain || enc == "" {
		t.Fatalf("expected encrypted ciphertext distinct from plaintext, got %q", enc)
	}

	dec, err := cipher.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if dec != plain {
		t.Fatalf("got %q, want %q", dec, plain)
	}

	// Empty values stay empty.
	emptyEnc, err := cipher.Encrypt("")
	if err != nil || emptyEnc != "" {
		t.Fatalf("expected empty encrypt to return empty string, got %q, err=%v", emptyEnc, err)
	}

	// Decrypting with a different key must fail.
	otherCipher, err := NewTokenCipher("different-secret-key-0987654321")
	if err != nil {
		t.Fatalf("NewTokenCipher (other) failed: %v", err)
	}
	if _, err := otherCipher.Decrypt(enc); err == nil {
		t.Fatalf("expected decrypt with wrong key to fail")
	}
}

func TestHashTokenDeterministicAndOpaque(t *testing.T) {
	h1 := hashToken("raw-token-abc")
	h2 := hashToken("raw-token-abc")
	if h1 != h2 {
		t.Fatalf("expected deterministic hash")
	}
	if h1 == "raw-token-abc" || len(h1) != 64 {
		t.Fatalf("unexpected sha256 hex hash: %q", h1)
	}
}
