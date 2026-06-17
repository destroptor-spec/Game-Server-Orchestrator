package lgsm

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

type CommandSpec struct {
	Action      string        `json:"action"`
	Short       string        `json:"short"`
	Description string        `json:"description"`
	Dangerous   bool          `json:"dangerous"`
	Roles       []domain.Role `json:"roles"`
}

var Commands = map[string]CommandSpec{
	"install":      {Action: "install", Short: "i", Description: "Interactive LGSM install", Dangerous: true, Roles: []domain.Role{domain.RoleAdmin}},
	"auto-install": {Action: "auto-install", Short: "ai", Description: "Automated LGSM install", Dangerous: true, Roles: []domain.Role{domain.RoleAdmin}},
	"start":        {Action: "start", Short: "st", Description: "Start the instance", Roles: []domain.Role{domain.RoleAdmin, domain.RoleOperator}},
	"stop":         {Action: "stop", Short: "sp", Description: "Stop the instance", Dangerous: true, Roles: []domain.Role{domain.RoleAdmin, domain.RoleOperator}},
	"restart":      {Action: "restart", Short: "r", Description: "Restart the instance", Dangerous: true, Roles: []domain.Role{domain.RoleAdmin, domain.RoleOperator}},
	"monitor":      {Action: "monitor", Short: "m", Description: "Run LinuxGSM monitor", Roles: []domain.Role{domain.RoleAdmin, domain.RoleOperator}},
	"update":       {Action: "update", Short: "u", Description: "Apply available game update", Roles: []domain.Role{domain.RoleAdmin, domain.RoleOperator}},
	"check-update": {Action: "check-update", Short: "cu", Description: "Check for available game update", Roles: []domain.Role{domain.RoleAdmin, domain.RoleOperator}},
	"force-update": {Action: "force-update", Short: "fu", Description: "Force a game update", Dangerous: true, Roles: []domain.Role{domain.RoleAdmin, domain.RoleOperator}},
	"validate":     {Action: "validate", Short: "v", Description: "Validate server files", Dangerous: true, Roles: []domain.Role{domain.RoleAdmin, domain.RoleOperator}},
	"backup":       {Action: "backup", Short: "b", Description: "Create LGSM backup", Roles: []domain.Role{domain.RoleAdmin, domain.RoleOperator}},
	"update-lgsm":  {Action: "update-lgsm", Short: "ul", Description: "Update LinuxGSM itself", Roles: []domain.Role{domain.RoleAdmin, domain.RoleOperator}},
	"test-alert":   {Action: "test-alert", Short: "ta", Description: "Send LGSM alert test", Roles: []domain.Role{domain.RoleAdmin, domain.RoleOperator}},
	"details":      {Action: "details", Short: "dt", Description: "Read LGSM details", Roles: []domain.Role{domain.RoleAdmin, domain.RoleOperator, domain.RoleViewer}},
}

var (
	ErrUnknownCommand     = errors.New("unknown LGSM command")
	ErrConfirmationNeeded = errors.New("dangerous action requires confirmation")
	ErrRoleDenied         = errors.New("role is not allowed to run this command")
)

func ValidateAction(action string, role domain.Role, confirmed bool) (CommandSpec, error) {
	spec, ok := Commands[action]
	if !ok {
		return CommandSpec{}, ErrUnknownCommand
	}
	if !roleAllowed(role, spec.Roles) {
		return CommandSpec{}, ErrRoleDenied
	}
	if spec.Dangerous && !confirmed {
		return CommandSpec{}, ErrConfirmationNeeded
	}
	return spec, nil
}

func BuildScriptCommand(installPath, scriptName, action string) (string, error) {
	if strings.TrimSpace(installPath) == "" || strings.TrimSpace(scriptName) == "" {
		return "", fmt.Errorf("install path and script name are required")
	}
	if _, ok := Commands[action]; !ok {
		return "", ErrUnknownCommand
	}
	return "cd " + ShellQuote(installPath) + " && ./" + ShellQuote(scriptName) + " " + ShellQuote(action), nil
}

func ShellQuote(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func roleAllowed(role domain.Role, allowed []domain.Role) bool {
	for _, candidate := range allowed {
		if role == candidate {
			return true
		}
	}
	return false
}
