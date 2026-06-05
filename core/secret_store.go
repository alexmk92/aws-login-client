package core

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// We persist session blobs (small JSON, not the static long-lived keys) durably
// so later invocations - potentially in other shells/tabs - can reuse them. Each
// blob is keyed by an account name (e.g. base-session, active-session).
const secretService = "aws-login"

// secretStore persists keyed secret blobs durably across process invocations.
type secretStore interface {
	save(account, value string) error
	load(account string) (string, error)
}

// newSecretStore returns the most secure backend available for the platform.
// macOS uses the login Keychain via the `security` CLI; everywhere else (and if
// `security` is unavailable) we fall back to an owner-only file in ~/.aws.
func newSecretStore() secretStore {
	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("security"); err == nil {
			return keychainStore{}
		}
	}
	return fileStore{}
}

// keychainStore stores the secret in the macOS login Keychain.
type keychainStore struct{}

func (keychainStore) save(account, value string) error {
	// -U updates the item in place if it already exists (e.g. on re-login).
	cmd := exec.Command("security", "add-generic-password",
		"-a", account, "-s", secretService, "-w", value, "-U")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to store %s in keychain: %s: %w", account, strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (keychainStore) load(account string) (string, error) {
	cmd := exec.Command("security", "find-generic-password",
		"-a", account, "-s", secretService, "-w")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("no stored session found (run aws-login first)")
	}
	return strings.TrimSpace(string(out)), nil
}

// fileStore stores the secret in an owner-only (0600) file under ~/.aws.
type fileStore struct{}

func fileStorePath(account string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".aws", fmt.Sprintf(".aws-login-%s.json", account)), nil
}

func (fileStore) save(account, value string) error {
	path, err := fileStorePath(account)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(value), 0600)
}

func (fileStore) load(account string) (string, error) {
	path, err := fileStorePath(account)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("no stored session found (run aws-login first)")
	}
	return string(b), nil
}
