package lgsm

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func testPublicKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	return signer.PublicKey()
}

const testHost = "test.example.com:22"

var testRemote = &net.TCPAddr{IP: net.ParseIP("192.0.2.10"), Port: 22}

func TestInsecureModeAcceptsAnyKey(t *testing.T) {
	cb, err := hostKeyCallback(HostKeyModeInsecure, "")
	if err != nil {
		t.Fatalf("callback: %v", err)
	}
	if err := cb(testHost, testRemote, testPublicKey(t)); err != nil {
		t.Fatalf("insecure mode should accept any key: %v", err)
	}
}

func TestKnownHostsRejectsUnknownAndChangedKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	known := testPublicKey(t)

	cb, err := hostKeyCallback(HostKeyModeKnownHosts, path)
	if err != nil {
		t.Fatalf("callback: %v", err)
	}
	if err := cb(testHost, testRemote, known); err == nil {
		t.Fatal("expected unknown host to be rejected")
	}

	line := knownhosts.Line([]string{knownhosts.Normalize(testHost)}, known)
	if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
		t.Fatalf("write known host: %v", err)
	}
	cb, err = hostKeyCallback(HostKeyModeKnownHosts, path)
	if err != nil {
		t.Fatalf("callback reload: %v", err)
	}
	if err := cb(testHost, testRemote, known); err != nil {
		t.Fatalf("expected known host to be accepted: %v", err)
	}
	if err := cb(testHost, testRemote, testPublicKey(t)); err == nil {
		t.Fatal("expected changed host key to be rejected")
	}
}

func TestTOFURecordsThenPins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "subdir", "known_hosts")
	first := testPublicKey(t)

	cb, err := hostKeyCallback(HostKeyModeTOFU, path)
	if err != nil {
		t.Fatalf("callback: %v", err)
	}
	if err := cb(testHost, testRemote, first); err != nil {
		t.Fatalf("tofu should accept first key: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read recorded file: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("tofu should have recorded the host key")
	}

	// A fresh callback (simulating a later connection) must reject a changed key.
	cb, err = hostKeyCallback(HostKeyModeTOFU, path)
	if err != nil {
		t.Fatalf("callback reload: %v", err)
	}
	if err := cb(testHost, testRemote, first); err != nil {
		t.Fatalf("tofu should accept the pinned key: %v", err)
	}
	if err := cb(testHost, testRemote, testPublicKey(t)); err == nil {
		t.Fatal("tofu should reject a changed key after first use")
	}
}

func TestUnknownModeErrors(t *testing.T) {
	if _, err := hostKeyCallback("bogus", "/tmp/x"); err == nil {
		t.Fatal("expected unknown mode to error")
	}
}
