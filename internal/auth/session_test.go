package auth

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"edda-expediente/internal/clinical"
	"edda-expediente/internal/crypto"
	"edda-expediente/internal/db"
)

func testArgon2Params() crypto.Argon2Params {
	return crypto.Argon2Params{
		Time:      1,
		MemoryKiB: crypto.MinArgon2MemoryKiB,
		Threads:   1,
	}
}

func TestDefaultVaultDirFor(t *testing.T) {
	t.Run("windows_localappdata", func(t *testing.T) {
		got, err := defaultVaultDirFor(
			"windows",
			func(k string) string {
				if k == "LOCALAPPDATA" {
					return `C:\Users\Prueba\AppData\Local`
				}
				return ""
			},
			func() (string, error) { return `C:\Users\Prueba`, nil },
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.HasSuffix(filepath.ToSlash(got), "/Edda") {
			t.Fatalf("expected path ending in /Edda, got %q", got)
		}
	})

	t.Run("windows_missing_localappdata", func(t *testing.T) {
		if _, err := defaultVaultDirFor("windows", func(string) string { return "" }, os.UserHomeDir); err == nil {
			t.Fatal("expected error when LOCALAPPDATA is unset")
		}
	})

	t.Run("linux_xdg_data_home", func(t *testing.T) {
		got, err := defaultVaultDirFor(
			"linux",
			func(k string) string {
				if k == "XDG_DATA_HOME" {
					return "/tmp/xdg-data"
				}
				return ""
			},
			func() (string, error) { return "/home/prueba", nil },
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if filepath.ToSlash(got) != "/tmp/xdg-data/edda" {
			t.Fatalf("got %q, want /tmp/xdg-data/edda", got)
		}
	})

	t.Run("linux_home_fallback", func(t *testing.T) {
		got, err := defaultVaultDirFor(
			"linux",
			func(string) string { return "" },
			func() (string, error) { return "/home/prueba", nil },
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if filepath.ToSlash(got) != "/home/prueba/.local/share/edda" {
			t.Fatalf("got %q, want /home/prueba/.local/share/edda", got)
		}
	})

	t.Run("default_backup_dir", func(t *testing.T) {
		got, err := defaultBackupDirFor(func() (string, error) { return "/home/prueba", nil })
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if filepath.ToSlash(got) != "/home/prueba/Documents/Respaldos Edda" {
			t.Fatalf("got %q, want /home/prueba/Documents/Respaldos Edda", got)
		}
	})

	t.Run("default_settings_path", func(t *testing.T) {
		winPath, err := defaultSettingsPathFor(
			"windows",
			func(k string) string {
				if k == "APPDATA" {
					return `C:\Users\Prueba\AppData\Roaming`
				}
				return ""
			},
			func() (string, error) { return `C:\Users\Prueba`, nil },
		)
		if err != nil || !strings.HasSuffix(filepath.ToSlash(winPath), "/Edda/settings.json") {
			t.Fatalf("unexpected windows settings path: %q (err=%v)", winPath, err)
		}

		linuxPath, err := defaultSettingsPathFor(
			"linux",
			func(k string) string {
				if k == "XDG_CONFIG_HOME" {
					return "/tmp/xdg-config"
				}
				return ""
			},
			func() (string, error) { return "/home/prueba", nil },
		)
		if err != nil || filepath.ToSlash(linuxPath) != "/tmp/xdg-config/edda/settings.json" {
			t.Fatalf("unexpected linux settings path: %q (err=%v)", linuxPath, err)
		}
	})

	t.Run("suggest_restore_dir", func(t *testing.T) {
		now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
		if got := SuggestRestoreDir("/home/prueba/.local/share/edda", StateUninitialized, now); got != "/home/prueba/.local/share/edda" {
			t.Fatalf("uninitialized restore dir = %q", got)
		}
		if got := SuggestRestoreDir("/home/prueba/.local/share/edda", StateLocked, now); got != "/home/prueba/.local/share/edda-Restaurada-20261224" {
			t.Fatalf("locked restore dir = %q", got)
		}
	})
}

func TestManagerLifecycleInitUnlockRotateRecoverAndLock(t *testing.T) {
	dir := t.TempDir()
	mgr, err := NewManager(dir, testArgon2Params())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	if got := mgr.State(); got != StateUninitialized {
		t.Fatalf("initial state = %q, want %q", got, StateUninitialized)
	}
	if mgr.IsUnlocked() {
		t.Fatal("expected locked manager initially")
	}

	// Unlock before init must fail with ErrVaultNotInitialized.
	if err := mgr.UnlockWithPassword([]byte("clave-01!")); !errors.Is(err, ErrVaultNotInitialized) {
		t.Fatalf("expected ErrVaultNotInitialized, got %v", err)
	}
	// WithSession while locked must fail with ErrVaultLocked.
	if err := mgr.WithSession(func(*db.Vault, *crypto.VaultKeys) error { return nil }); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked, got %v", err)
	}

	pwd1 := []byte("clave-sintetica-01!")
	recoveryKey, err := mgr.InitVault(pwd1)
	if err != nil {
		t.Fatalf("InitVault: %v", err)
	}
	if !strings.HasPrefix(recoveryKey, "AGE-SECRET-KEY-1") {
		t.Fatalf("unexpected recovery key prefix")
	}
	if got := mgr.State(); got != StateUnlocked {
		t.Fatalf("state after InitVault = %q, want %q", got, StateUnlocked)
	}

	// Double init must fail.
	if _, err := mgr.InitVault(pwd1); !errors.Is(err, ErrSessionAlreadyUnlocked) {
		t.Fatalf("expected ErrSessionAlreadyUnlocked, got %v", err)
	}

	// Write synthetic data through WithSession.
	err = mgr.WithSession(func(vault *db.Vault, _ *crypto.VaultKeys) error {
		repo := clinical.NewRepository(vault)
		_, err := repo.CreateProfessional("Profesional Prueba 01", "00000001")
		return err
	})
	if err != nil {
		t.Fatalf("create professional via session: %v", err)
	}

	// Lock is idempotent.
	if err := mgr.Lock(); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	if err := mgr.Lock(); err != nil {
		t.Fatalf("second Lock: %v", err)
	}
	if got := mgr.State(); got != StateLocked {
		t.Fatalf("state after Lock = %q, want %q", got, StateLocked)
	}

	// Wrong password must fail and leave session locked.
	if err := mgr.UnlockWithPassword([]byte("clave-incorrecta")); err == nil {
		t.Fatal("expected error with wrong password")
	}
	if got := mgr.State(); got != StateLocked {
		t.Fatalf("state after failed unlock = %q, want %q", got, StateLocked)
	}

	// Valid password unlocks and preserves data.
	if err := mgr.UnlockWithPassword(pwd1); err != nil {
		t.Fatalf("UnlockWithPassword: %v", err)
	}
	if err := mgr.WithSession(func(vault *db.Vault, _ *crypto.VaultKeys) error {
		prof, err := clinical.NewRepository(vault).GetProfessional()
		if err != nil {
			return err
		}
		if prof.FullName != "Profesional Prueba 01" {
			t.Fatalf("unexpected professional name")
		}
		return nil
	}); err != nil {
		t.Fatalf("verify professional after unlock: %v", err)
	}

	// Change password while unlocked.
	pwd2 := []byte("clave-sintetica-02!")
	if err := mgr.ChangePassword(pwd2); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if err := mgr.Lock(); err != nil {
		t.Fatalf("Lock after rotation: %v", err)
	}
	if err := mgr.UnlockWithPassword(pwd1); err == nil {
		t.Fatal("old password should fail after rotation")
	}
	if err := mgr.UnlockWithPassword(pwd2); err != nil {
		t.Fatalf("UnlockWithPassword with rotated password failed: %v", err)
	}
	if err := mgr.Lock(); err != nil {
		t.Fatalf("Lock before recovery: %v", err)
	}

	// Unlock via printed recovery key must still work after password rotation.
	if err := mgr.UnlockWithRecoveryKey(recoveryKey); err != nil {
		t.Fatalf("UnlockWithRecoveryKey: %v", err)
	}
	if err := mgr.Lock(); err != nil {
		t.Fatalf("final Lock: %v", err)
	}
}

func TestManagerDetectsIncompleteVault(t *testing.T) {
	dir := t.TempDir()
	// Create only slot_password.bin without vault.db or slot_recovery.age.
	if err := os.WriteFile(filepath.Join(dir, crypto.PasswordSlotFilename), []byte("partial"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	mgr, err := NewManager(dir, testArgon2Params())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	if got := mgr.State(); got != StateIncomplete {
		t.Fatalf("state = %q, want %q", got, StateIncomplete)
	}
	if _, err := mgr.InitVault([]byte("clave-01!")); !errors.Is(err, ErrVaultAlreadyInitialized) {
		t.Fatalf("InitVault on incomplete dir: expected ErrVaultAlreadyInitialized, got %v", err)
	}
	if err := mgr.UnlockWithPassword([]byte("clave-01!")); !errors.Is(err, ErrVaultIncomplete) {
		t.Fatalf("UnlockWithPassword on incomplete dir: expected ErrVaultIncomplete, got %v", err)
	}
}

func TestSettingsPersistenceAndSetVaultDir(t *testing.T) {
	settingsPath := filepath.Join(t.TempDir(), "cfg", "settings.json")
	empty, err := LoadSettings(settingsPath)
	if err != nil || empty.ActiveVaultDir != "" {
		t.Fatalf("expected empty settings on missing file, got %+v (err=%v)", empty, err)
	}

	dir1 := t.TempDir()
	dir2 := t.TempDir()
	if err := SaveSettings(settingsPath, &Settings{ActiveVaultDir: dir2}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	loaded, err := LoadSettings(settingsPath)
	if err != nil || loaded.ActiveVaultDir != dir2 {
		t.Fatalf("LoadSettings mismatch: got %+v, want %q (err=%v)", loaded, dir2, err)
	}

	mgr, err := NewManager(dir1, testArgon2Params())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	if _, err := mgr.InitVault([]byte("clave-sintetica-01!")); err != nil {
		t.Fatalf("InitVault: %v", err)
	}
	if err := mgr.SetVaultDir(dir2); err != nil {
		t.Fatalf("SetVaultDir: %v", err)
	}
	if mgr.IsUnlocked() {
		t.Fatal("SetVaultDir must lock the previous vault session")
	}
	if got := mgr.VaultDir(); got != dir2 {
		t.Fatalf("VaultDir = %q, want %q", got, dir2)
	}
	if got := mgr.State(); got != StateUninitialized {
		t.Fatalf("state after switching to empty dir2 = %q, want %q", got, StateUninitialized)
	}
}
