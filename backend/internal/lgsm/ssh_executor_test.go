package lgsm

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// startTestSSHServer launches an in-process SSH server that accepts a fixed
// password and runs exec requests with a canned response. It returns the
// listener address and the server's public host key.
func startTestSSHServer(t *testing.T, password string) (string, ssh.PublicKey) {
	t.Helper()
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("host key: %v", err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatalf("host signer: %v", err)
	}
	config := &ssh.ServerConfig{
		PasswordCallback: func(_ ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			if string(pw) == password {
				return &ssh.Permissions{}, nil
			}
			return nil, io.EOF
		},
	}
	config.AddHostKey(hostSigner)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go serveSSHConn(conn, config)
		}
	}()
	return listener.Addr().String(), hostSigner.PublicKey()
}

func serveSSHConn(conn net.Conn, config *ssh.ServerConfig) {
	sshConn, chans, reqs, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer sshConn.Close()
	go ssh.DiscardRequests(reqs)
	for newChan := range chans {
		if newChan.ChannelType() != "session" {
			_ = newChan.Reject(ssh.UnknownChannelType, "only sessions")
			continue
		}
		ch, chReqs, err := newChan.Accept()
		if err != nil {
			continue
		}
		go func() {
			for req := range chReqs {
				if req.Type != "exec" {
					_ = req.Reply(false, nil)
					continue
				}
				var msg struct{ Command string }
				_ = ssh.Unmarshal(req.Payload, &msg)
				_ = req.Reply(true, nil)
				exit := uint32(0)
				if strings.Contains(msg.Command, "fail") {
					exit = 7
				}
				_, _ = io.WriteString(ch, "ran: "+msg.Command+"\n")
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{exit}))
				_ = ch.Close()
			}
		}()
	}
}

func writeKnownHosts(t *testing.T, addr string, key ssh.PublicKey) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "known_hosts")
	line := knownhosts.Line([]string{knownhosts.Normalize(addr)}, key)
	if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
		t.Fatalf("write known_hosts: %v", err)
	}
	return path
}

func hostFor(t *testing.T, addr string) domain.Host {
	t.Helper()
	h, p, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split addr: %v", err)
	}
	port, _ := strconv.Atoi(p)
	return domain.Host{Address: h, SSHPort: port, Username: "tester", CredentialRef: "passwordenv:LGSM_TEST_SSH_PASS"}
}

func TestSSHExecutorRunsCommand(t *testing.T) {
	t.Setenv("LGSM_TEST_SSH_PASS", "secret")
	addr, hostKey := startTestSSHServer(t, "secret")
	knownHosts := writeKnownHosts(t, addr, hostKey)

	exec := NewSSHExecutor(5*time.Second, knownHosts, HostKeyModeKnownHosts)
	res, err := exec.Run(context.Background(), CommandRequest{Host: hostFor(t, addr), Command: "echo hi"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("exit = %d, want 0", res.ExitCode)
	}
	if !strings.Contains(res.Stdout, "ran: echo hi") {
		t.Fatalf("stdout = %q", res.Stdout)
	}
}

func TestSSHExecutorPropagatesExitCode(t *testing.T) {
	t.Setenv("LGSM_TEST_SSH_PASS", "secret")
	addr, hostKey := startTestSSHServer(t, "secret")
	knownHosts := writeKnownHosts(t, addr, hostKey)

	exec := NewSSHExecutor(5*time.Second, knownHosts, HostKeyModeKnownHosts)
	res, err := exec.Run(context.Background(), CommandRequest{Host: hostFor(t, addr), Command: "do fail"})
	if err == nil {
		t.Fatal("expected error for non-zero exit")
	}
	if res.ExitCode != 7 {
		t.Fatalf("exit = %d, want 7", res.ExitCode)
	}
}

func TestSSHExecutorRejectsUnknownHostKey(t *testing.T) {
	t.Setenv("LGSM_TEST_SSH_PASS", "secret")
	addr, _ := startTestSSHServer(t, "secret")

	// known_hosts records a different key than the server presents.
	_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
	otherSigner, _ := ssh.NewSignerFromKey(otherPriv)
	knownHosts := writeKnownHosts(t, addr, otherSigner.PublicKey())

	exec := NewSSHExecutor(5*time.Second, knownHosts, HostKeyModeKnownHosts)
	if _, err := exec.Run(context.Background(), CommandRequest{Host: hostFor(t, addr), Command: "echo hi"}); err == nil {
		t.Fatal("expected host key verification to reject the connection")
	}
}
