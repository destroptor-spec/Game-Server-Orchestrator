package lgsm

import (
	"errors"
	"path"
	"path/filepath"
	"strings"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

var (
	ErrPathOutsideSandbox = errors.New("path escapes allowed instance root")
	ErrHiddenCredential   = errors.New("hidden credential files are blocked by default")
)

func CleanRelativePath(requested string) (string, error) {
	if requested == "" || requested == "." || requested == "/" {
		return ".", nil
	}
	if path.IsAbs(requested) || filepath.IsAbs(requested) {
		return "", ErrPathOutsideSandbox
	}
	clean := path.Clean(strings.ReplaceAll(requested, "\\", "/"))
	if clean == "." {
		return clean, nil
	}
	if strings.HasPrefix(clean, "../") || clean == ".." || strings.Contains(clean, "/../") {
		return "", ErrPathOutsideSandbox
	}
	return clean, nil
}

func ResolveAllowedPath(root domain.AllowedRoot, requested string, allowHiddenCredentials bool) (string, error) {
	clean, err := CleanRelativePath(requested)
	if err != nil {
		return "", err
	}
	if !allowHiddenCredentials && looksLikeHiddenCredential(clean) {
		return "", ErrHiddenCredential
	}
	if clean == "." {
		return path.Clean(root.Path), nil
	}
	return path.Clean(path.Join(root.Path, clean)), nil
}

func WritableRoot(root domain.AllowedRoot) bool {
	return !root.ReadOnly
}

func looksLikeHiddenCredential(clean string) bool {
	parts := strings.Split(clean, "/")
	for _, part := range parts {
		lower := strings.ToLower(part)
		if strings.HasPrefix(lower, ".ssh") || strings.HasPrefix(lower, ".gnupg") || strings.HasPrefix(lower, ".aws") {
			return true
		}
		if strings.Contains(lower, "id_rsa") || strings.Contains(lower, "id_ed25519") || strings.Contains(lower, "authorized_keys") {
			return true
		}
	}
	return false
}
