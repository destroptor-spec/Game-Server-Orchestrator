package ids

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
)

func New(prefix string) string {
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err != nil {
		return prefix + "_fallback"
	}
	id := base64.RawURLEncoding.EncodeToString(bytes)
	if prefix == "" {
		return strings.ToLower(id)
	}
	return prefix + "_" + strings.ToLower(id)
}
