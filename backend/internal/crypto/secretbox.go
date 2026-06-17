// Package crypto provides authenticated symmetric encryption for secret
// material that must be stored at rest (SSH credentials, webhook secrets, bot
// tokens, SMTP passwords). Values are encrypted with AES-256-GCM using a key
// derived from the application master key.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

// DevDefaultMasterKey is the placeholder master key shipped for local
// development. Production deployments must override it.
const DevDefaultMasterKey = "dev-only-change-me-32-bytes-minimum"

// minMasterKeyLength is the minimum acceptable master key length in bytes.
const minMasterKeyLength = 16

// envelopePrefix marks a value as produced by this package so callers can
// distinguish encrypted material from plaintext that predates encryption.
const envelopePrefix = "enc:v1:"

// Cipher encrypts and decrypts secret values with a fixed derived key.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher derives a 256-bit AES key from the master key and returns a Cipher.
// The master key must satisfy ValidateMasterKey.
func NewCipher(masterKey string) (*Cipher, error) {
	if err := ValidateMasterKey(masterKey); err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(masterKey))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, fmt.Errorf("crypto: new aes cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("crypto: new gcm: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Encrypt returns an opaque, self-describing envelope string for the plaintext.
// Empty input returns an empty string so that optional secrets stay empty.
func (c *Cipher) Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("crypto: read nonce: %w", err)
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return envelopePrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt reverses Encrypt. A value that is not an encryption envelope is
// returned unchanged, which keeps plaintext written before encryption usable.
func (c *Cipher) Decrypt(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if !IsEncrypted(value) {
		return value, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, envelopePrefix))
	if err != nil {
		return "", fmt.Errorf("crypto: decode envelope: %w", err)
	}
	nonceSize := c.aead.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("crypto: ciphertext too short")
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plaintext, err := c.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("crypto: open: %w", err)
	}
	return string(plaintext), nil
}

// EncryptIfPlaintext encrypts the value only when it is not already an
// envelope, making it safe to call repeatedly on stored material.
func (c *Cipher) EncryptIfPlaintext(value string) (string, error) {
	if IsEncrypted(value) {
		return value, nil
	}
	return c.Encrypt(value)
}

// IsEncrypted reports whether value is an envelope produced by this package.
func IsEncrypted(value string) bool {
	return strings.HasPrefix(value, envelopePrefix)
}

// ValidateMasterKey rejects keys that are too short to provide meaningful
// protection. The dev default is allowed here (so memory/dry-run stays simple);
// production-mode rejection lives in RequireProductionMasterKey.
func ValidateMasterKey(masterKey string) error {
	if len(masterKey) < minMasterKeyLength {
		return fmt.Errorf("crypto: master key must be at least %d bytes", minMasterKeyLength)
	}
	return nil
}

// IsDevDefaultMasterKey reports whether the configured key is the shipped
// placeholder, using a constant-time comparison.
func IsDevDefaultMasterKey(masterKey string) bool {
	return subtle.ConstantTimeCompare([]byte(masterKey), []byte(DevDefaultMasterKey)) == 1
}

// RequireProductionMasterKey returns an error when a deployment that touches
// real secrets (SSH execution or a persistent database) is still using the
// development placeholder key.
func RequireProductionMasterKey(masterKey string) error {
	if IsDevDefaultMasterKey(masterKey) {
		return errors.New("crypto: LGSMGUI_APP_MASTER_KEY must be set to a unique value for ssh/postgres deployments")
	}
	return ValidateMasterKey(masterKey)
}
