package auth

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"edda-expediente/internal/crypto"
	"edda-expediente/internal/db"
	"edda-expediente/migrations"
)

// State describes the lifecycle state of a vault directory and session.
type State string

const (
	// StateUninitialized means no vault database or key slots exist in the vault directory.
	StateUninitialized State = "uninitialized"
	// StateIncomplete means only a subset of vault files exist (fails closed; never overwrites).
	StateIncomplete State = "incomplete"
	// StateLocked means vault.db and both key slots exist, but the session is closed.
	StateLocked State = "locked"
	// StateUnlocked means the SQLite vault is open and keys are held in memory.
	StateUnlocked State = "unlocked"
)

var (
	// ErrVaultAlreadyInitialized is returned by InitVault when any vault artifacts already exist.
	ErrVaultAlreadyInitialized = errors.New("auth: vault is already initialized or incomplete")
	// ErrVaultNotInitialized is returned when trying to unlock a directory without a complete vault.
	ErrVaultNotInitialized = errors.New("auth: vault is not initialized")
	// ErrVaultIncomplete is returned when only part of the vault files exist on disk.
	ErrVaultIncomplete = errors.New("auth: vault directory is incomplete; restore from backup or inspect files")
	// ErrVaultLocked is returned when an operation requires an unlocked session.
	ErrVaultLocked = errors.New("auth: vault is locked")
	// ErrSessionAlreadyUnlocked is returned when trying to unlock an already unlocked session.
	ErrSessionAlreadyUnlocked = errors.New("auth: vault session is already unlocked")
)

// Manager owns the single unlocked Vault and VaultKeys in memory, serializing state
// transitions so Lock/Shutdown can never close SQLite or zeroize keys mid-operation.
type Manager struct {
	mu           sync.Mutex
	vaultDir     string
	argon2Params crypto.Argon2Params
	vault        *db.Vault
	keys         *crypto.VaultKeys
}

// NewManager creates a locked Manager targeting vaultDir with validated Argon2id parameters.
func NewManager(vaultDir string, params crypto.Argon2Params) (*Manager, error) {
	if vaultDir == "" {
		return nil, errors.New("auth: vault directory is required")
	}
	absDir, err := filepath.Abs(vaultDir)
	if err != nil {
		return nil, fmt.Errorf("auth: resolve vault directory: %w", err)
	}
	if err := crypto.ValidateArgon2Params(params); err != nil {
		return nil, err
	}
	return &Manager{
		vaultDir:     absDir,
		argon2Params: params,
	}, nil
}

// VaultDir returns the absolute path of the managed vault directory.
func (m *Manager) VaultDir() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.vaultDir
}

// SetVaultDir cleanly closes any open vault session (releasing Windows file locks
// and zeroizing keys) and switches the manager to point at vaultDir.
func (m *Manager) SetVaultDir(vaultDir string) error {
	if vaultDir == "" {
		return errors.New("auth: vault directory is required")
	}
	absDir, err := filepath.Abs(vaultDir)
	if err != nil {
		return fmt.Errorf("auth: resolve vault directory: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	var closeErr error
	if m.vault != nil {
		closeErr = m.vault.Close()
		m.vault = nil
	}
	if m.keys != nil {
		m.keys.Zeroize()
		m.keys = nil
	}
	m.vaultDir = absDir
	return closeErr
}

// State reports the current lifecycle state without exposing secrets or PHI.
func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stateLocked()
}

// IsUnlocked reports whether the vault session is currently unlocked.
func (m *Manager) IsUnlocked() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.vault != nil && m.keys != nil
}

// InitVault initializes a brand-new vault (Slot 1, Slot 2, AES-XTS SQLite DB, and schema),
// transitions to StateUnlocked, and returns the printed age recovery key ONCE.
// On any error, all partially created artifacts are cleaned up and keys are zeroized.
func (m *Manager) InitVault(masterPassword []byte) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.vault != nil || m.keys != nil {
		return "", ErrSessionAlreadyUnlocked
	}
	if state := m.stateLocked(); state != StateUninitialized {
		return "", ErrVaultAlreadyInitialized
	}
	if err := crypto.ValidateMasterPassword(masterPassword); err != nil {
		return "", err
	}

	keys, err := crypto.InitVaultSlots(m.vaultDir, masterPassword, m.argon2Params)
	if err != nil {
		return "", fmt.Errorf("auth: init vault slots: %w", err)
	}

	cleanupSlots := func() {
		_ = os.Remove(filepath.Join(m.vaultDir, crypto.PasswordSlotFilename))
		_ = os.Remove(filepath.Join(m.vaultDir, crypto.RecoverySlotFilename))
	}

	vaultPath := filepath.Join(m.vaultDir, db.VaultFilename)
	vault, err := db.CreateEncrypted(vaultPath, keys.DEK)
	if err != nil {
		cleanupSlots()
		keys.Zeroize()
		return "", fmt.Errorf("auth: create encrypted vault: %w", err)
	}

	if err := vault.Migrate(); err != nil {
		_ = vault.Close()
		_ = os.Remove(vaultPath)
		cleanupSlots()
		keys.Zeroize()
		return "", fmt.Errorf("auth: migrate new vault: %w", err)
	}

	recoveryKey := keys.AgePrivateKey
	m.vault = vault
	m.keys = keys
	return recoveryKey, nil
}

// UnlockWithPassword decrypts Slot 1 using masterPassword and opens the encrypted SQLite vault.
func (m *Manager) UnlockWithPassword(masterPassword []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.ensureCanUnlockLocked(); err != nil {
		return err
	}
	if len(masterPassword) == 0 {
		return errors.New("auth: master password must not be empty")
	}

	keys, err := crypto.UnlockWithPassword(m.vaultDir, masterPassword)
	if err != nil {
		return fmt.Errorf("auth: unlock with password: %w", err)
	}
	return m.openUnlockedLocked(keys)
}

// UnlockWithRecoveryKey decrypts Slot 2 using the printed age secret key and opens the vault.
func (m *Manager) UnlockWithRecoveryKey(ageSecretKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.ensureCanUnlockLocked(); err != nil {
		return err
	}
	if ageSecretKey == "" {
		return errors.New("auth: recovery key must not be empty")
	}

	keys, err := crypto.UnlockWithRecoveryKey(m.vaultDir, ageSecretKey)
	if err != nil {
		return fmt.Errorf("auth: unlock with recovery key: %w", err)
	}
	return m.openUnlockedLocked(keys)
}

// ChangePassword rotates the Slot 1 master password without modifying vault.db or Slot 2.
func (m *Manager) ChangePassword(newPassword []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.vault == nil || m.keys == nil {
		return ErrVaultLocked
	}
	if err := crypto.ChangeMasterPassword(m.vaultDir, m.keys, newPassword, m.argon2Params); err != nil {
		return fmt.Errorf("auth: change master password: %w", err)
	}
	return nil
}

// Lock cleanly closes the SQLite handle (releasing Windows file locks) and zeroizes in-memory keys.
// Lock is idempotent and safe to call from application shutdown hooks.
func (m *Manager) Lock() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var closeErr error
	if m.vault != nil {
		closeErr = m.vault.Close()
		m.vault = nil
	}
	if m.keys != nil {
		m.keys.Zeroize()
		m.keys = nil
	}
	return closeErr
}

// WithSession runs fn while holding the session mutex so Lock cannot close SQLite or
// wipe keys mid-operation. Callers must never retain vault or keys after fn returns.
func (m *Manager) WithSession(fn func(vault *db.Vault, keys *crypto.VaultKeys) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.vault == nil || m.keys == nil {
		return ErrVaultLocked
	}
	return fn(m.vault, m.keys)
}

func (m *Manager) ensureCanUnlockLocked() error {
	if m.vault != nil || m.keys != nil {
		return ErrSessionAlreadyUnlocked
	}
	switch m.stateLocked() {
	case StateUninitialized:
		return ErrVaultNotInitialized
	case StateIncomplete:
		return ErrVaultIncomplete
	case StateLocked:
		return nil
	default:
		return ErrSessionAlreadyUnlocked
	}
}

func (m *Manager) openUnlockedLocked(keys *crypto.VaultKeys) error {
	vaultPath := filepath.Join(m.vaultDir, db.VaultFilename)
	vault, err := db.OpenEncrypted(vaultPath, keys.DEK)
	if err != nil {
		keys.Zeroize()
		return fmt.Errorf("auth: open encrypted vault: %w", err)
	}

	if err := verifySchemaCompatible(vault); err != nil {
		_ = vault.Close()
		keys.Zeroize()
		return err
	}

	m.vault = vault
	m.keys = keys
	return nil
}

func verifySchemaCompatible(vault *db.Vault) error {
	migs, err := migrations.ListFromFS(migrations.FS)
	if err != nil {
		return fmt.Errorf("auth: load embedded migrations: %w", err)
	}
	if len(migs) == 0 {
		return nil
	}
	latestSupported := migs[len(migs)-1].Version

	ver, err := vault.SchemaVersion()
	if err != nil {
		return fmt.Errorf("auth: read schema version: %w", err)
	}
	if ver > latestSupported {
		return fmt.Errorf("%w: vault=%d supported=%d", db.ErrUnsupportedSchemaVersion, ver, latestSupported)
	}
	return nil
}

func (m *Manager) stateLocked() State {
	if m.vault != nil && m.keys != nil {
		return StateUnlocked
	}
	hasDB := pathPresent(filepath.Join(m.vaultDir, db.VaultFilename))
	hasSlot1 := pathPresent(filepath.Join(m.vaultDir, crypto.PasswordSlotFilename))
	hasSlot2 := pathPresent(filepath.Join(m.vaultDir, crypto.RecoverySlotFilename))

	if hasDB && hasSlot1 && hasSlot2 {
		return StateLocked
	}
	if !hasDB && !hasSlot1 && !hasSlot2 {
		return StateUninitialized
	}
	return StateIncomplete
}

func pathPresent(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
