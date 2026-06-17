package lgsm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

type SSHExecutor struct {
	timeout        time.Duration
	knownHostsPath string
	hostKeyMode    string
}

func NewSSHExecutor(timeout time.Duration, knownHostsPath, hostKeyMode string) *SSHExecutor {
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	if hostKeyMode == "" {
		hostKeyMode = HostKeyModeKnownHosts
	}
	return &SSHExecutor{timeout: timeout, knownHostsPath: knownHostsPath, hostKeyMode: hostKeyMode}
}

func (e *SSHExecutor) Run(ctx context.Context, request CommandRequest) (CommandResult, error) {
	started := time.Now().UTC()
	config, err := e.clientConfig(request)
	if err != nil {
		return CommandResult{ExitCode: 255, Started: started, Ended: time.Now().UTC()}, err
	}
	hostPort := fmt.Sprintf("%s:%d", request.Host.Address, request.Host.SSHPort)
	if request.Host.SSHPort == 0 {
		hostPort = request.Host.Address + ":22"
	}

	dialer := net.Dialer{Timeout: e.timeout}
	conn, err := dialer.DialContext(ctx, "tcp", hostPort)
	if err != nil {
		return CommandResult{ExitCode: 255, Started: started, Ended: time.Now().UTC()}, err
	}
	defer conn.Close()

	sshConn, chans, reqs, err := ssh.NewClientConn(conn, hostPort, config)
	if err != nil {
		return CommandResult{ExitCode: 255, Started: started, Ended: time.Now().UTC()}, err
	}
	client := ssh.NewClient(sshConn, chans, reqs)
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		return CommandResult{ExitCode: 255, Started: started, Ended: time.Now().UTC()}, err
	}
	defer session.Close()

	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr

	command := request.Command
	if request.WorkingDir != "" {
		command = "cd " + ShellQuote(request.WorkingDir) + " && " + command
	}

	done := make(chan error, 1)
	go func() { done <- session.Run(command) }()

	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGKILL)
		return CommandResult{ExitCode: 124, Stdout: stdout.String(), Stderr: stderr.String(), Started: started, Ended: time.Now().UTC()}, ctx.Err()
	case err := <-done:
		exitCode := 0
		if err != nil {
			var exitErr *ssh.ExitError
			if errors.As(err, &exitErr) {
				exitCode = exitErr.ExitStatus()
			} else {
				exitCode = 255
			}
		}
		return CommandResult{ExitCode: exitCode, Stdout: stdout.String(), Stderr: stderr.String(), Started: started, Ended: time.Now().UTC()}, err
	}
}

func (e *SSHExecutor) clientConfig(request CommandRequest) (*ssh.ClientConfig, error) {
	user := request.User
	if user == "" {
		user = request.Host.Username
	}
	if user == "" {
		return nil, fmt.Errorf("ssh username is required")
	}
	methods, err := authMethods(request.Host.CredentialRef)
	if err != nil {
		return nil, err
	}
	if len(methods) == 0 {
		return nil, fmt.Errorf("no ssh auth methods available")
	}
	hostKey, err := hostKeyCallback(e.hostKeyMode, e.knownHostsPath)
	if err != nil {
		return nil, err
	}
	return &ssh.ClientConfig{
		User:            user,
		Auth:            methods,
		HostKeyCallback: hostKey,
		Timeout:         e.timeout,
	}, nil
}

func authMethods(ref string) ([]ssh.AuthMethod, error) {
	ref = strings.TrimSpace(ref)
	methods := []ssh.AuthMethod{}

	switch {
	case strings.HasPrefix(ref, "passwordenv:"):
		value := os.Getenv(strings.TrimPrefix(ref, "passwordenv:"))
		if value == "" {
			return nil, fmt.Errorf("ssh password env var is empty")
		}
		methods = append(methods, ssh.Password(value))
	case strings.HasPrefix(ref, "keyenv:"):
		key := os.Getenv(strings.TrimPrefix(ref, "keyenv:"))
		if key == "" {
			return nil, fmt.Errorf("ssh key env var is empty")
		}
		signer, err := ssh.ParsePrivateKey([]byte(key))
		if err != nil {
			return nil, err
		}
		methods = append(methods, ssh.PublicKeys(signer))
	case strings.HasPrefix(ref, "keyfile:"):
		signer, err := signerFromFile(strings.TrimPrefix(ref, "keyfile:"))
		if err != nil {
			return nil, err
		}
		methods = append(methods, ssh.PublicKeys(signer))
	case ref == "agent" || ref == "":
		if method := agentAuthMethod(); method != nil {
			methods = append(methods, method)
		}
		for _, candidate := range defaultKeyFiles() {
			if signer, err := signerFromFile(candidate); err == nil {
				methods = append(methods, ssh.PublicKeys(signer))
			}
		}
	default:
		return nil, fmt.Errorf("unsupported ssh credential ref %q", ref)
	}

	return methods, nil
}

func signerFromFile(path string) (ssh.Signer, error) {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
	}
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ssh.ParsePrivateKey(key)
}

func agentAuthMethod() ssh.AuthMethod {
	sock := os.Getenv("SSH_AUTH_SOCK")
	if sock == "" {
		return nil
	}
	conn, err := net.Dial("unix", sock)
	if err != nil {
		return nil
	}
	return ssh.PublicKeysCallback(agent.NewClient(conn).Signers)
}

func defaultKeyFiles() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return []string{
		filepath.Join(home, ".ssh", "id_ed25519"),
		filepath.Join(home, ".ssh", "id_rsa"),
	}
}
