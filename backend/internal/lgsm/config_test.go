package lgsm

import "testing"

func TestParseConfigRedactsSecrets(t *testing.T) {
	entries := ParseConfig("defaultmap=\"de_nuke\"\nsteamuser=\"admin\"\n# note", true)
	redacted := RedactedEntries(entries, false)
	if redacted[1].Value != "********" {
		t.Fatalf("expected secret redaction, got %q", redacted[1].Value)
	}
	if redacted[0].Value != "de_nuke" {
		t.Fatalf("expected normal value to remain visible")
	}
}

func TestUpdateConfigValuePreservesAppend(t *testing.T) {
	rendered, err := UpdateConfigValue("defaultmap=\"de_dust2\"", "port", "27015")
	if err != nil {
		t.Fatal(err)
	}
	expected := "defaultmap=\"de_dust2\"\nport=\"27015\""
	if rendered != expected {
		t.Fatalf("expected %q, got %q", expected, rendered)
	}
}
