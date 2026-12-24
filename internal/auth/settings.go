package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"edda-expediente/internal/crypto"
)

const settingsFilename = "settings.json"

// Settings stores non-sensitive local UI preferences (strictly zero PHI and zero secrets).
type Settings struct {
	ActiveVaultDir string `json:"active_vault_dir,omitempty"`
}

// DefaultSettingsPath returns the OS-standard path for Edda's PHI-free settings.json,
// intentionally kept separate from vault directories so restoring or switching vaults
// never deletes preferences.
func DefaultSettingsPath() (string, error) {
	return defaultSettingsPathFor(runtime.GOOS, os.Getenv, os.UserHomeDir)
}

func defaultSettingsPathFor(goos string, getenv func(string) string, homeDir func() (string, error)) (string, error) {
	if goos == "windows" {
		appData := strings.TrimSpace(getenv("APPDATA"))
		if appData == "" {
			return "", errors.New("auth: APPDATA environment variable is not set")
		}
		return filepath.Join(appData, windowsVaultDirName, settingsFilename), nil
	}

	if xdg := strings.TrimSpace(getenv("XDG_CONFIG_HOME")); xdg != "" && strings.HasPrefix(xdg, "/") {
		return filepath.Join(xdg, unixVaultDirName, settingsFilename), nil
	}

	home, err := homeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("auth: resolve home directory for settings: %w", err)
	}
	return filepath.Join(home, ".config", unixVaultDirName, settingsFilename), nil
}

// LoadSettings reads settings.json from path. If the file does not exist, it returns an empty Settings.
func LoadSettings(path string) (*Settings, error) {
	if strings.TrimSpace(path) == "" {
		return &Settings{}, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Settings{}, nil
		}
		return nil, fmt.Errorf("auth: read settings: %w", err)
	}
	var s Settings
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("auth: decode settings: %w", err)
	}
	return &s, nil
}

// SaveSettings atomically persists PHI-free settings.json to path.
func SaveSettings(path string, s *Settings) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("auth: settings path is required")
	}
	if s == nil {
		s = &Settings{}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("auth: create settings dir: %w", err)
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("auth: encode settings: %w", err)
	}
	if err := crypto.AtomicWriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("auth: write settings: %w", err)
	}
	return nil
}
