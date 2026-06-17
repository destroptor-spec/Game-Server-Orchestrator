package auth

import (
	"crypto/rand"
	"encoding/base64"
)

func NewToken(byteLength int) (string, error) {
	token := make([]byte, byteLength)
	if _, err := rand.Read(token); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(token), nil
}
