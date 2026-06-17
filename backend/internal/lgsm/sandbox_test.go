package lgsm

import (
	"errors"
	"testing"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

func TestCleanRelativePathRejectsTraversal(t *testing.T) {
	_, err := CleanRelativePath("../secrets")
	if !errors.Is(err, ErrPathOutsideSandbox) {
		t.Fatalf("expected traversal rejection, got %v", err)
	}
}

func TestResolveAllowedPathBlocksHiddenCredentials(t *testing.T) {
	root := domain.AllowedRoot{Name: "serverfiles", Path: "/home/cs/serverfiles"}
	_, err := ResolveAllowedPath(root, ".ssh/id_ed25519", false)
	if !errors.Is(err, ErrHiddenCredential) {
		t.Fatalf("expected hidden credential rejection, got %v", err)
	}
}

func TestResolveAllowedPathJoinsCleanPath(t *testing.T) {
	root := domain.AllowedRoot{Name: "config", Path: "/home/cs/lgsm/config-lgsm/csgoserver"}
	resolved, err := ResolveAllowedPath(root, "cfg/server.cfg", false)
	if err != nil {
		t.Fatal(err)
	}
	if resolved != "/home/cs/lgsm/config-lgsm/csgoserver/cfg/server.cfg" {
		t.Fatalf("unexpected path %q", resolved)
	}
}
