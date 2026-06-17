package crypto

import "testing"

func testCipher(t *testing.T) *Cipher {
	t.Helper()
	c, err := NewCipher("unit-test-master-key-0123456789")
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	return c
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	c := testCipher(t)
	plaintext := "super-secret-webhook-token"
	envelope, err := c.Encrypt(plaintext)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if envelope == plaintext {
		t.Fatal("envelope must not equal plaintext")
	}
	if !IsEncrypted(envelope) {
		t.Fatalf("expected envelope marker, got %q", envelope)
	}
	got, err := c.Decrypt(envelope)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if got != plaintext {
		t.Fatalf("round trip mismatch: got %q want %q", got, plaintext)
	}
}

func TestEncryptEmptyStaysEmpty(t *testing.T) {
	c := testCipher(t)
	envelope, err := c.Encrypt("")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if envelope != "" {
		t.Fatalf("empty input should stay empty, got %q", envelope)
	}
}

func TestEncryptUsesRandomNonce(t *testing.T) {
	c := testCipher(t)
	a, _ := c.Encrypt("same")
	b, _ := c.Encrypt("same")
	if a == b {
		t.Fatal("two encryptions of the same plaintext must differ")
	}
}

func TestDecryptPlaintextPassthrough(t *testing.T) {
	c := testCipher(t)
	got, err := c.Decrypt("not-an-envelope")
	if err != nil {
		t.Fatalf("Decrypt passthrough: %v", err)
	}
	if got != "not-an-envelope" {
		t.Fatalf("expected passthrough, got %q", got)
	}
}

func TestEncryptIfPlaintextIdempotent(t *testing.T) {
	c := testCipher(t)
	once, err := c.EncryptIfPlaintext("value")
	if err != nil {
		t.Fatalf("EncryptIfPlaintext: %v", err)
	}
	twice, err := c.EncryptIfPlaintext(once)
	if err != nil {
		t.Fatalf("EncryptIfPlaintext second: %v", err)
	}
	if once != twice {
		t.Fatal("re-encrypting an envelope must be a no-op")
	}
	got, _ := c.Decrypt(twice)
	if got != "value" {
		t.Fatalf("decrypt after idempotent encrypt: got %q", got)
	}
}

func TestDecryptWithWrongKeyFails(t *testing.T) {
	c := testCipher(t)
	envelope, _ := c.Encrypt("secret")
	other, err := NewCipher("a-completely-different-master-key")
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	if _, err := other.Decrypt(envelope); err == nil {
		t.Fatal("expected decryption with wrong key to fail")
	}
}

func TestValidateMasterKey(t *testing.T) {
	if err := ValidateMasterKey("short"); err == nil {
		t.Fatal("expected short key to be rejected")
	}
	if err := ValidateMasterKey("this-key-is-definitely-long-enough"); err != nil {
		t.Fatalf("expected long key to pass: %v", err)
	}
}

func TestRequireProductionMasterKey(t *testing.T) {
	if err := RequireProductionMasterKey(DevDefaultMasterKey); err == nil {
		t.Fatal("expected dev default key to be rejected in production")
	}
	if err := RequireProductionMasterKey("a-unique-production-master-key-value"); err != nil {
		t.Fatalf("expected unique key to pass: %v", err)
	}
}
