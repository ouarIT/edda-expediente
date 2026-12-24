// Package app provides the Wails-v3-ready application service facade for Hito 0 (ADR-0003).
// All exported methods use plain JSON-serializable DTOs and return sanitized errors with zero PHI.
package app

import (
	"errors"
	"fmt"
	"time"

	"edda-expediente/internal/auth"
	"edda-expediente/internal/backup"
	"edda-expediente/internal/clinical"
	"edda-expediente/internal/crypto"
	"edda-expediente/internal/db"
)

// Status summarizes vault lifecycle state without exposing secrets or PHI.
type Status struct {
	State            string `json:"state"`
	VaultDir         string `json:"vault_dir"`
	DefaultBackupDir string `json:"default_backup_dir"`
	DefaultRestoreDir string `json:"default_restore_dir"`
	AppVersion       string `json:"app_version"`
	SchemaVersion    int    `json:"schema_version"`
	HasProfessional  bool   `json:"has_professional"`
}

// InitVaultResult returns the initial status and the printed age recovery key ONCE.
type InitVaultResult struct {
	RecoveryKey string `json:"recovery_key"`
	Status      Status `json:"status"`
}

// CreateProfessionalInput contains the owner profile fields (ADR-0004).
type CreateProfessionalInput struct {
	FullName            string `json:"full_name"`
	ProfessionalLicense string `json:"professional_license"`
}

// CreatePatientInput contains the minimal Hito 0 patient record fields.
type CreatePatientInput struct {
	FullName  string `json:"full_name"`
	CURP      string `json:"curp"`
	BirthDate string `json:"birth_date"`
}

// CreateDraftNoteInput contains fields for a Hito 0 draft evolution note (ADR-0003).
type CreateDraftNoteInput struct {
	PatientID      string `json:"patient_id"`
	ProfessionalID string `json:"professional_id"`
	SessionAtUTC   string `json:"session_at_utc"`
	Content        string `json:"content"`
	PlanUpdates    string `json:"plan_updates"`
}

// BackupResult summarizes an encrypted backup without PHI.
type BackupResult struct {
	BackupPath    string `json:"backup_path"`
	ManifestPath  string `json:"manifest_path"`
	SHA256        string `json:"sha256"`
	SchemaVersion int    `json:"schema_version"`
	CreatedAtUTC  string `json:"created_at_utc"`
}

// RestoreRequest specifies parameters for restoring an encrypted backup into a clean directory.
type RestoreRequest struct {
	BackupPath           string `json:"backup_path"`
	ManifestPath         string `json:"manifest_path"`
	RecoveryKey          string `json:"recovery_key"`
	TargetVaultDir       string `json:"target_vault_dir"`
	NewPassword          string `json:"new_password"`
	AllowMissingManifest bool   `json:"allow_missing_manifest"`
}

// RestoreResult summarizes a verified restore without PHI.
type RestoreResult struct {
	TargetVaultDir   string   `json:"target_vault_dir"`
	SchemaVersion    int      `json:"schema_version"`
	ManifestVerified bool     `json:"manifest_verified"`
	FilenameMismatch bool     `json:"filename_mismatch"`
	Warnings         []string `json:"warnings,omitempty"`
}

// Service coordinates auth, clinical persistence, and encrypted backup/restore for Hito 0.
// Per ADR-0003, only draft evolution notes are supported (no close/sign, update, or delete).
type Service struct {
	auth         *auth.Manager
	appVersion   string
	argon2Params crypto.Argon2Params
	settingsPath string
}

// SetSettingsPath configures where SwitchVaultDir persists the active vault directory
// (settings.json contains strictly zero PHI and zero secrets).
func (s *Service) SetSettingsPath(path string) {
	s.settingsPath = path
}

// NewService constructs a Service bound to the supplied auth.Manager.
func NewService(authMgr *auth.Manager, appVersion string, params crypto.Argon2Params) (*Service, error) {
	if authMgr == nil {
		return nil, errors.New("app: auth manager is required")
	}
	if appVersion == "" {
		appVersion = "0.1.0-dev"
	}
	if err := crypto.ValidateArgon2Params(params); err != nil {
		return nil, err
	}
	return &Service{
		auth:         authMgr,
		appVersion:   appVersion,
		argon2Params: params,
	}, nil
}

// GetStatus returns the current vault status without PHI.
func (s *Service) GetStatus() Status {
	state := s.auth.State()
	vaultDir := s.auth.VaultDir()
	defaultBackupDir, _ := auth.DefaultBackupDir()
	st := Status{
		State:             string(state),
		VaultDir:          vaultDir,
		DefaultBackupDir:  defaultBackupDir,
		DefaultRestoreDir: auth.SuggestRestoreDir(vaultDir, state, time.Now().UTC()),
		AppVersion:        s.appVersion,
	}

	_ = s.auth.WithSession(func(vault *db.Vault, _ *crypto.VaultKeys) error {
		if ver, err := vault.SchemaVersion(); err == nil {
			st.SchemaVersion = ver
		}
		if _, err := clinical.NewRepository(vault).GetProfessional(); err == nil {
			st.HasProfessional = true
		}
		return nil
	})

	return st
}

// InitVault initializes a brand-new vault and returns the printed age recovery key ONCE.
func (s *Service) InitVault(masterPassword string) (*InitVaultResult, error) {
	pw := []byte(masterPassword)
	defer crypto.ZeroizeBytes(pw)

	recoveryKey, err := s.auth.InitVault(pw)
	if err != nil {
		return nil, err
	}

	return &InitVaultResult{
		RecoveryKey: recoveryKey,
		Status:      s.GetStatus(),
	}, nil
}

// UnlockWithPassword unlocks an existing vault using the master password.
func (s *Service) UnlockWithPassword(masterPassword string) (*Status, error) {
	pw := []byte(masterPassword)
	defer crypto.ZeroizeBytes(pw)

	if err := s.auth.UnlockWithPassword(pw); err != nil {
		return nil, err
	}
	st := s.GetStatus()
	return &st, nil
}

// UnlockWithRecoveryKey unlocks an existing vault using the printed age secret key.
func (s *Service) UnlockWithRecoveryKey(recoveryKey string) (*Status, error) {
	if err := s.auth.UnlockWithRecoveryKey(recoveryKey); err != nil {
		return nil, err
	}
	st := s.GetStatus()
	return &st, nil
}

// ChangePassword rotates the Slot 1 master password without touching vault.db or Slot 2.
func (s *Service) ChangePassword(newPassword string) error {
	pw := []byte(newPassword)
	defer crypto.ZeroizeBytes(pw)

	return s.auth.ChangePassword(pw)
}

// Lock closes SQLite cleanly and zeroizes in-memory keys. Safe to call on app shutdown.
func (s *Service) Lock() error {
	return s.auth.Lock()
}

// SwitchVaultDir cleanly locks the current vault, switches the active vault directory
// to targetDir, and persists active_vault_dir to settings.json when configured.
func (s *Service) SwitchVaultDir(targetDir string) (*Status, error) {
	if targetDir == "" {
		return nil, errors.New("app: target vault directory is required")
	}
	if err := s.auth.SetVaultDir(targetDir); err != nil {
		return nil, err
	}
	if s.settingsPath != "" {
		if err := auth.SaveSettings(s.settingsPath, &auth.Settings{ActiveVaultDir: s.auth.VaultDir()}); err != nil {
			return nil, fmt.Errorf("app: save active vault setting: %w", err)
		}
	}
	st := s.GetStatus()
	return &st, nil
}

// GetProfessional returns the vault owner profile, or clinical.ErrProfessionalNotFound if unset.
func (s *Service) GetProfessional() (*clinical.Professional, error) {
	var prof *clinical.Professional
	err := s.auth.WithSession(func(vault *db.Vault, _ *crypto.VaultKeys) error {
		var err error
		prof, err = clinical.NewRepository(vault).GetProfessional()
		return err
	})
	if err != nil {
		return nil, err
	}
	return prof, nil
}

// CreateProfessional registers the single vault owner profile (ADR-0004).
func (s *Service) CreateProfessional(input CreateProfessionalInput) (*clinical.Professional, error) {
	var prof *clinical.Professional
	err := s.auth.WithSession(func(vault *db.Vault, _ *crypto.VaultKeys) error {
		var err error
		prof, err = clinical.NewRepository(vault).CreateProfessional(input.FullName, input.ProfessionalLicense)
		return err
	})
	if err != nil {
		return nil, err
	}
	return prof, nil
}

// UpdateProfessional updates the single vault owner profile (name and license).
func (s *Service) UpdateProfessional(input CreateProfessionalInput) (*clinical.Professional, error) {
	var prof *clinical.Professional
	err := s.auth.WithSession(func(vault *db.Vault, _ *crypto.VaultKeys) error {
		var err error
		prof, err = clinical.NewRepository(vault).UpdateProfessional(input.FullName, input.ProfessionalLicense)
		return err
	})
	if err != nil {
		return nil, err
	}
	return prof, nil
}

// ListPatients returns all patients in the unlocked vault (never nil for JSON serialization).
func (s *Service) ListPatients() ([]clinical.Patient, error) {
	patients := []clinical.Patient{}
	err := s.auth.WithSession(func(vault *db.Vault, _ *crypto.VaultKeys) error {
		rows, err := clinical.NewRepository(vault).ListPatients()
		if err != nil {
			return err
		}
		if rows != nil {
			patients = rows
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return patients, nil
}

// GetPatient returns a patient record by opaque ULID.
func (s *Service) GetPatient(id string) (*clinical.Patient, error) {
	var p *clinical.Patient
	err := s.auth.WithSession(func(vault *db.Vault, _ *crypto.VaultKeys) error {
		var err error
		p, err = clinical.NewRepository(vault).GetPatientByID(id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// CreatePatient registers a new patient record with an atomically allocated annual folio.
func (s *Service) CreatePatient(input CreatePatientInput) (*clinical.Patient, error) {
	var p *clinical.Patient
	err := s.auth.WithSession(func(vault *db.Vault, _ *crypto.VaultKeys) error {
		var err error
		p, err = clinical.NewRepository(vault).CreatePatient(input.FullName, input.CURP, input.BirthDate)
		return err
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// ListNotesByPatient returns all evolution notes for a patient ordered chronologically (never nil).
func (s *Service) ListNotesByPatient(patientID string) ([]clinical.EvolutionNote, error) {
	notes := []clinical.EvolutionNote{}
	err := s.auth.WithSession(func(vault *db.Vault, _ *crypto.VaultKeys) error {
		rows, err := clinical.NewRepository(vault).ListNotesByPatient(patientID)
		if err != nil {
			return err
		}
		if rows != nil {
			notes = rows
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return notes, nil
}

// CreateDraftNote creates a new evolution note strictly in 'draft' status (ADR-0003).
func (s *Service) CreateDraftNote(input CreateDraftNoteInput) (*clinical.EvolutionNote, error) {
	var note *clinical.EvolutionNote
	err := s.auth.WithSession(func(vault *db.Vault, _ *crypto.VaultKeys) error {
		var err error
		note, err = clinical.NewRepository(vault).CreateDraftNote(
			input.PatientID,
			input.ProfessionalID,
			input.SessionAtUTC,
			input.Content,
			input.PlanUpdates,
		)
		return err
	})
	if err != nil {
		return nil, err
	}
	return note, nil
}

// CreateBackup creates a verified age-encrypted backup of the unlocked vault in destDir.
func (s *Service) CreateBackup(destDir string) (*BackupResult, error) {
	if destDir == "" {
		return nil, errors.New("app: backup destination directory is required")
	}

	var res *backup.Result
	err := s.auth.WithSession(func(vault *db.Vault, keys *crypto.VaultKeys) error {
		var err error
		res, err = backup.CreateEncryptedBackup(vault, keys, destDir, s.appVersion)
		return err
	})
	if err != nil {
		return nil, err
	}

	return &BackupResult{
		BackupPath:    res.BackupPath,
		ManifestPath:  res.ManifestPath,
		SHA256:        res.Manifest.SHA256,
		SchemaVersion: res.Manifest.SchemaVersion,
		CreatedAtUTC:  res.Manifest.CreatedAtUTC,
	}, nil
}

// RestoreBackup decrypts, verifies, and restores an encrypted backup into a clean target directory.
// It works even when the currently managed vault is locked or uninitialized.
func (s *Service) RestoreBackup(input RestoreRequest) (*RestoreResult, error) {
	if input.TargetVaultDir == "" {
		return nil, errors.New("app: target vault directory is required")
	}
	if input.RecoveryKey == "" {
		return nil, errors.New("app: recovery key is required")
	}
	if input.NewPassword == "" {
		return nil, errors.New("app: new master password is required")
	}

	pw := []byte(input.NewPassword)
	defer crypto.ZeroizeBytes(pw)

	restoredKeys, meta, err := backup.RestoreToNewVaultWithOptions(backup.RestoreOptions{
		BackupPath:           input.BackupPath,
		ManifestPath:         input.ManifestPath,
		AgeSecretKey:         input.RecoveryKey,
		TargetVaultDir:       input.TargetVaultDir,
		NewMasterPassword:    pw,
		Argon2Params:         s.argon2Params,
		AllowMissingManifest: input.AllowMissingManifest,
	})
	if err != nil {
		return nil, fmt.Errorf("app: restore backup: %w", err)
	}
	restoredKeys.Zeroize()

	var warnings []string
	if !meta.ManifestVerified {
		warnings = append(warnings, "Se restauró sin archivo de verificación (.meta.json). La autenticidad e integridad interna se verificaron directamente sobre el respaldo descifrado.")
	}
	if meta.FilenameMismatch {
		warnings = append(warnings, "El archivo de respaldo tenía un nombre distinto al original, pero su firma SHA-256 coincide con el archivo de verificación.")
	}

	return &RestoreResult{
		TargetVaultDir:   input.TargetVaultDir,
		SchemaVersion:    meta.SchemaVersion,
		ManifestVerified: meta.ManifestVerified,
		FilenameMismatch: meta.FilenameMismatch,
		Warnings:         warnings,
	}, nil
}
