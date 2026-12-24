package auth

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	windowsVaultDirName = "Edda"
	unixVaultDirName    = "edda"
)

// DefaultVaultDir returns the OS-standard local vault directory per CONVENTIONS.md:
//   - Windows: %LOCALAPPDATA%\Edda
//   - Linux/POSIX: $XDG_DATA_HOME/edda (or ~/.local/share/edda)
func DefaultVaultDir() (string, error) {
	return defaultVaultDirFor(runtime.GOOS, os.Getenv, os.UserHomeDir)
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
