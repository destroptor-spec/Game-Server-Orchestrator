package lgsm

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// Host key verification modes.
const (
	// HostKeyModeKnownHosts verifies the server key against a known_hosts file
	// and rejects unknown or changed keys. This is the secure default.
	HostKeyModeKnownHosts = "known_hosts"
	// HostKeyModeTOFU trusts the key on first use, recording it to the
	// known_hosts file, and rejects changes thereafter.
	HostKeyModeTOFU = "tofu"
	// HostKeyModeInsecure disables verification entirely. It must be opted into
	// explicitly and is unsafe outside trusted lab networks.
	HostKeyModeInsecure = "insecure"
)

// hostKeyMu serializes appends to the known_hosts file across concurrent TOFU
// connections so a partial write cannot corrupt the file.
var hostKeyMu sync.Mutex

// hostKeyCallback builds an ssh.HostKeyCallback for the given mode. For
// known_hosts and tofu modes it loads (and for tofu, lazily creates) the
// known_hosts file at path.
func hostKeyCallback(mode, path string) (ssh.HostKeyCallback, error) {
	switch mode {
	case HostKeyModeInsecure:
		return ssh.InsecureIgnoreHostKey(), nil
	case HostKeyModeTOFU:
		if path == "" {
			return nil, errors.New("ssh: known_hosts path required for tofu mode")
		}
		if err := ensureKnownHostsFile(path); err != nil {
			return nil, err
		}
		base, err := knownhosts.New(path)
		if err != nil {
			return nil, fmt.Errorf("ssh: load known_hosts: %w", err)
		}
		return tofuCallback(base, path), nil
	case HostKeyModeKnownHosts, "":
		if path == "" {
			return nil, errors.New("ssh: known_hosts path required; set LGSMGUI_SSH_KNOWN_HOSTS or use tofu/insecure mode")
		}
		callback, err := knownhosts.New(path)
		if err != nil {
			return nil, fmt.Errorf("ssh: load known_hosts %q: %w", path, err)
		}
		return callback, nil
	default:
		return nil, fmt.Errorf("ssh: unknown host key mode %q", mode)
	}
}

// tofuCallback wraps a known_hosts callback so that a previously unseen host is
// recorded and accepted, while a changed key is still rejected.
func tofuCallback(base ssh.HostKeyCallback, path string) ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		err := base(hostname, remote, key)
		if err == nil {
			return nil
		}
		var keyErr *knownhosts.KeyError
		if errors.As(err, &keyErr) && len(keyErr.Want) == 0 {
			// No record for this host yet: trust on first use.
			return appendKnownHost(path, hostname, remote, key)
		}
		return err
	}
}

func appendKnownHost(path, hostname string, remote net.Addr, key ssh.PublicKey) error {
	hostKeyMu.Lock()
	defer hostKeyMu.Unlock()

	addresses := []string{knownhosts.Normalize(hostname)}
	if remote != nil {
		if normalized := knownhosts.Normalize(remote.String()); normalized != addresses[0] {
			addresses = append(addresses, normalized)
		}
	}
	line := knownhosts.Line(addresses, key)

	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("ssh: open known_hosts for append: %w", err)
	}
	defer file.Close()
	if _, err := file.WriteString(line + "\n"); err != nil {
		return fmt.Errorf("ssh: append known_hosts: %w", err)
	}
	return nil
}

func ensureKnownHostsFile(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("ssh: stat known_hosts: %w", err)
	}
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("ssh: create known_hosts dir: %w", err)
		}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("ssh: create known_hosts: %w", err)
	}
	return file.Close()
}
