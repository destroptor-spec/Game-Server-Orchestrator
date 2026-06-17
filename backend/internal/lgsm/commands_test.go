package lgsm

import (
	"errors"
	"testing"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

func TestValidateActionRequiresConfirmationForDangerousCommands(t *testing.T) {
	_, err := ValidateAction("force-update", domain.RoleOperator, false)
	if !errors.Is(err, ErrConfirmationNeeded) {
		t.Fatalf("expected confirmation error, got %v", err)
	}
}

func TestBuildScriptCommandQuotesInputs(t *testing.T) {
	command, err := BuildScriptCommand("/home/game servers/cs", "csgoserver", "start")
	if err != nil {
		t.Fatal(err)
	}
	expected := "cd '/home/game servers/cs' && ./'csgoserver' 'start'"
	if command != expected {
		t.Fatalf("expected %q, got %q", expected, command)
	}
}
