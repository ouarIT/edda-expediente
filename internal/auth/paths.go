package auth

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	windowsVaultDirName = "Edda"
	unixVaultDirName    = "edda"
	backupFolderName    = "Respaldos Edda"
)

// DefaultVaultDir returns the OS-standard local vault directory per CONVENTIONS.md:
//   - Windows: %LOCALAPPDATA%\Edda
//   - Linux/POSIX: $XDG_DATA_HOME/edda (or ~/.local/share/edda)
func DefaultVaultDir() (string, error) {
	return defaultVaultDirFor(runtime.GOOS, os.Getenv, os.UserHomeDir)
}

// DefaultBackupDir returns a user-friendly default folder for encrypted backups.
func DefaultBackupDir() (string, error) {
	return defaultBackupDirFor(os.UserHomeDir)
}

// SuggestRestoreDir returns a safe default destination for restoring a backup:
// vaultDir itself when uninitialized, or a dated sibling folder when a vault already exists.
func SuggestRestoreDir(vaultDir string, state State, now time.Time) string {
	if state == StateUninitialized {
		return vaultDir
	}
	stamp := now.UTC().Format("20060102")
	return vaultDir + "-Restaurada-" + stamp
}

func defaultBackupDirFor(homeDir func() (string, error)) (string, error) {
	home, err := homeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("auth: resolve home directory for backups: %w", err)
	}
	return filepath.Join(home, "Documents", backupFolderName), nil
}

func defaultVaultDirFor(goos string, getenv func(string) string, homeDir func() (string, error)) (string, error) {
	if goos == "windows" {
		localAppData := strings.TrimSpace(getenv("LOCALAPPDATA"))
		if localAppData == "" {
			return "", errors.New("auth: LOCALAPPDATA environment variable is not set")
		}
		return filepath.Join(localAppData, windowsVaultDirName), nil
	}

	if xdg := strings.TrimSpace(getenv("XDG_DATA_HOME")); xdg != "" && strings.HasPrefix(xdg, "/") {
		return filepath.Join(xdg, unixVaultDirName), nil
	}

	home, err := homeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("auth: resolve home directory: %w", err)
	}
	return filepath.Join(home, ".local", "share", unixVaultDirName), nil
}
