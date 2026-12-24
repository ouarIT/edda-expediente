package backup

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"edda-expediente/internal/crypto"
	"edda-expediente/internal/db"
	"edda-expediente/migrations"

	"filippo.io/age"
	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/ext/serdes"
	"github.com/ncruces/go-sqlite3/vfs/memdb"
)

var sqliteHeaderMagic = []byte("SQLite format 3\x00")

var (
	// ErrTargetDirNotEmpty is returned when RestoreToNewVault is pointed at a non-empty directory.
	ErrTargetDirNotEmpty = errors.New("backup: target vault directory must be empty")
	// ErrManifestRequired is returned when RestoreToNewVault is called without a manifest path.
	ErrManifestRequired = errors.New("backup: manifest path is required for verified restore")
	// ErrIncompatibleSchema is returned when a backup's schema version is invalid or newer than supported.
	ErrIncompatibleSchema = errors.New("backup: backup schema version is incompatible with this build")
)

// Manifest is written alongside every encrypted backup as *.meta.json (strictly without PHI).
type Manifest struct {
	BackupFilename string `json:"backup_filename"`
	SHA256         string `json:"sha256"`
	AppVersion     string `json:"app_version"`
	SchemaVersion  int    `json:"schema_version"`
	CreatedAtUTC   string `json:"created_at_utc"`
}

// Result summarizes an encrypted backup operation.
type Result struct {
	BackupPath   string
	ManifestPath string
	Manifest     Manifest
}

// CreateEncryptedBackup captures a consistent in-memory snapshot of vault using the SQLite
// Online Backup API (via serdes.Serialize, zero plaintext PHI temp files on disk), verifies
// that keys belong to the vault's recovery slot so the backup is guaranteed decryptable with
// the printed recovery key, streams the snapshot into a uniquely named age-encrypted file
// via atomic rename, and writes the matching PHI-free .meta.json manifest.
func CreateEncryptedBackup(vault *db.Vault, keys *crypto.VaultKeys, destDir string, appVersion string) (*Result, error) {
	if vault == nil {
		return nil, db.ErrVaultClosed
	}
	vaultDir := filepath.Dir(vault.Path())
	if err := crypto.VerifyVaultKeys(vaultDir, keys); err != nil {
		return nil, fmt.Errorf("backup: verify vault key binding: %w", err)
	}

	recipient, err := age.ParseX25519Recipient(keys.AgePublicKey)
	if err != nil {
		return nil, fmt.Errorf("backup: parse age public key: %w", err)
	}
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return nil, fmt.Errorf("backup: create destination dir: %w", err)
	}

	var (
		schemaVersion int
		snapshotBytes []byte
	)
	if err := vault.WithConn(func(conn *sqlite3.Conn) error {
		var err error
		schemaVersion, err = db.SchemaVersionConn(conn)
		if err != nil {
			return fmt.Errorf("backup: read schema version: %w", err)
		}
		if schemaVersion < 1 {
			return errors.New("backup: cannot back up unmigrated vault (schema_version < 1)")
		}
		if err := db.IntegrityCheckConn(conn); err != nil {
			return fmt.Errorf("backup: pre-backup integrity check failed: %w", err)
		}
		snapshotBytes, err = snapshotToMemory(conn)
		return err
	}); err != nil {
		return nil, err
	}
	defer crypto.ZeroizeBytes(snapshotBytes)

	if !bytes.HasPrefix(snapshotBytes, sqliteHeaderMagic) {
		return nil, errors.New("backup: snapshot does not start with valid SQLite format 3 header")
	}

	now := time.Now().UTC()
	stamp := now.Format("20060102T150405Z")
	uniqueSuffix, err := randomHex(4) // 8 hex chars to prevent same-second or concurrent collisions
	if err != nil {
		return nil, err
	}
	baseName := fmt.Sprintf("edda-backup_%s_%s_v%04d", stamp, uniqueSuffix, schemaVersion)
	backupFilename := baseName + ".sqlite.age"
	manifestFilename := baseName + ".meta.json"

	backupPath := filepath.Join(destDir, backupFilename)
	manifestPath := filepath.Join(destDir, manifestFilename)

	sumHex, err := writeAgeEncryptedAtomic(backupPath, recipient, snapshotBytes)
	if err != nil {
		return nil, err
	}

	manifest := Manifest{
		BackupFilename: backupFilename,
		SHA256:         sumHex,
		AppVersion:     appVersion,
		SchemaVersion:  schemaVersion,
		CreatedAtUTC:   now.Format(time.RFC3339),
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		_ = os.Remove(backupPath)
		return nil, fmt.Errorf("backup: encode manifest: %w", err)
	}
	manifestBytes = append(manifestBytes, '\n')

	if err := crypto.AtomicWriteFile(manifestPath, manifestBytes, 0o600); err != nil {
		// Remove orphaned .sqlite.age if its manifest could not be persisted.
		_ = os.Remove(backupPath)
		return nil, fmt.Errorf("backup: write manifest: %w", err)
	}

	return &Result{
		BackupPath:   backupPath,
		ManifestPath: manifestPath,
		Manifest:     manifest,
	}, nil
}

// RestoreToNewVault validates manifestPath and targetVaultDir (must be nonexistent or empty),
// decrypts backupPath into memory using ageSecretKey (zero plaintext PHI on disk), verifies
// SQLite header, integrity, and schema compatibility, stages a brand-new AES-256-XTS vault
// with fresh DEK + key slots in a staging directory, fsyncs, and moves everything into place
// with full rollback on error so an existing vault can never be damaged.
func RestoreToNewVault(
	backupPath string,
	manifestPath string,
	ageSecretKey string,
	targetVaultDir string,
	newMasterPassword []byte,
	argon2Params crypto.Argon2Params,
) (*crypto.VaultKeys, error) {
	if manifestPath == "" {
		return nil, ErrManifestRequired
	}
	if len(newMasterPassword) == 0 {
		return nil, errors.New("backup: new master password must not be empty")
	}
	if err := crypto.ValidateArgon2Params(argon2Params); err != nil {
		return nil, fmt.Errorf("backup: invalid argon2 params: %w", err)
	}

	dirExists, err := ensureTargetDirEmptyOrAbsent(targetVaultDir)
	if err != nil {
		return nil, err
	}

	manifest, err := VerifyManifest(backupPath, manifestPath)
	if err != nil {
		return nil, err
	}

	latestVersion, err := migrations.LatestVersion()
	if err != nil {
		return nil, fmt.Errorf("backup: determine latest schema version: %w", err)
	}
	if manifest.SchemaVersion < 1 || manifest.SchemaVersion > latestVersion {
		return nil, fmt.Errorf("%w: manifest=%d supported=1..%d", ErrIncompatibleSchema, manifest.SchemaVersion, latestVersion)
	}

	identity, err := age.ParseX25519Identity(ageSecretKey)
	if err != nil {
		return nil, fmt.Errorf("backup: parse age secret key: %w", err)
	}

	// Decrypt backup into memory. Note: memdb.Create takes ownership of plainBytes sectors,
	// so defer ZeroizeBytes BEFORE defer memdb.Delete (LIFO runs memdb.Delete first, then wipes).
	plainBytes, err := decryptBackupToMemory(backupPath, identity)
	if err != nil {
		return nil, err
	}
	defer crypto.ZeroizeBytes(plainBytes)

	if !bytes.HasPrefix(plainBytes, sqliteHeaderMagic) {
		return nil, errors.New("backup: decrypted snapshot does not have valid SQLite format 3 header")
	}

	memName, err := randomMemDBName("edda-restore")
	if err != nil {
		return nil, err
	}
	memdb.Create(memName, plainBytes)
	defer memdb.Delete(memName)

	memURI := "file:/" + memName + "?vfs=memdb"
	memConn, err := sqlite3.Open(memURI)
	if err != nil {
		return nil, fmt.Errorf("backup: open decrypted snapshot in memory: %w", err)
	}
	if err := db.IntegrityCheckConn(memConn); err != nil {
		_ = memConn.Close()
		return nil, fmt.Errorf("backup: decrypted snapshot integrity check failed: %w", err)
	}
	restoredSchemaVer, err := db.SchemaVersionConn(memConn)
	if err != nil {
		_ = memConn.Close()
		return nil, fmt.Errorf("backup: read restored schema version: %w", err)
	}
	if err := memConn.Close(); err != nil {
		return nil, fmt.Errorf("backup: close memory snapshot conn: %w", err)
	}

	if restoredSchemaVer < 1 || restoredSchemaVer > latestVersion {
		return nil, fmt.Errorf("%w: snapshot=%d supported=1..%d", ErrIncompatibleSchema, restoredSchemaVer, latestVersion)
	}
	if restoredSchemaVer != manifest.SchemaVersion {
		return nil, fmt.Errorf("backup: schema version mismatch between manifest (%d) and snapshot (%d)", manifest.SchemaVersion, restoredSchemaVer)
	}

	// All validations passed before creating anything in targetVaultDir.
	newKeys, err := crypto.GenerateVaultKeys()
	if err != nil {
		return nil, fmt.Errorf("backup: generate restored vault keys: %w", err)
	}

	committed := false
	createdTargetDir := false
	defer func() {
		if !committed {
			newKeys.Zeroize()
			if createdTargetDir {
				_ = os.RemoveAll(targetVaultDir)
			}
		}
	}()

	if !dirExists {
		if err := os.MkdirAll(targetVaultDir, 0o700); err != nil {
			return nil, fmt.Errorf("backup: create target vault dir: %w", err)
		}
		createdTargetDir = true
	}

	stagingDir, err := os.MkdirTemp(targetVaultDir, ".edda-restore-staging-*")
	if err != nil {
		return nil, fmt.Errorf("backup: create staging dir: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(stagingDir)
	}()

	stagedDBPath := filepath.Join(stagingDir, db.VaultFilename)
	dstVault, err := db.CreateEncrypted(stagedDBPath, newKeys.DEK)
	if err != nil {
		return nil, fmt.Errorf("backup: create staging xts vault: %w", err)
	}

	if err := dstVault.WithConn(func(conn *sqlite3.Conn) error {
		return conn.Restore("main", memURI)
	}); err != nil {
		_ = dstVault.Close()
		return nil, fmt.Errorf("backup: restore snapshot into xts vault: %w", err)
	}
	if err := dstVault.IntegrityCheck(); err != nil {
		_ = dstVault.Close()
		return nil, fmt.Errorf("backup: restored xts vault integrity check failed: %w", err)
	}
	stagedVer, err := dstVault.SchemaVersion()
	if err != nil {
		_ = dstVault.Close()
		return nil, fmt.Errorf("backup: verify staged schema version: %w", err)
	}
	if stagedVer != restoredSchemaVer {
		_ = dstVault.Close()
		return nil, fmt.Errorf("backup: staged schema version mismatch (%d != %d)", stagedVer, restoredSchemaVer)
	}
	if err := dstVault.Close(); err != nil {
		return nil, fmt.Errorf("backup: close staging xts vault: %w", err)
	}
	if err := crypto.SyncFile(stagedDBPath); err != nil {
		return nil, fmt.Errorf("backup: fsync staged vault.db: %w", err)
	}

	// Write slots into stagingDir only after staged vault.db is completely restored, verified, and fsynced.
	if err := crypto.WriteVaultSlots(stagingDir, newKeys, newMasterPassword, argon2Params); err != nil {
		return nil, fmt.Errorf("backup: write staged vault slots: %w", err)
	}

	// Atomically promote all three staged files into targetVaultDir, rolling back on any error.
	filenames := []string{
		db.VaultFilename,
		crypto.PasswordSlotFilename,
		crypto.RecoverySlotFilename,
	}
	for _, name := range filenames {
		dst := filepath.Join(targetVaultDir, name)
		if _, err := os.Stat(dst); err == nil {
			return nil, ErrTargetDirNotEmpty
		}
	}

	var moved []string
	for _, name := range filenames {
		src := filepath.Join(stagingDir, name)
		dst := filepath.Join(targetVaultDir, name)
		if err := crypto.RenameFile(src, dst); err != nil {
			for _, m := range moved {
				_ = os.Remove(m)
			}
			return nil, fmt.Errorf("backup: promote restored %s: %w", name, err)
		}
		moved = append(moved, dst)
	}

	_ = os.RemoveAll(stagingDir)
	crypto.SyncDirBestEffort(targetVaultDir)
	committed = true

	return newKeys, nil
}

// VerifyManifest validates manifest fields and checks that backupPath matches the recorded SHA-256.
func VerifyManifest(backupPath, manifestPath string) (*Manifest, error) {
	if manifestPath == "" {
		return nil, ErrManifestRequired
	}
	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("backup: read manifest: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(rawManifest, &m); err != nil {
		return nil, fmt.Errorf("backup: decode manifest: %w", err)
	}
	if m.BackupFilename == "" {
		return nil, errors.New("backup: manifest missing backup_filename")
	}
	if m.BackupFilename != filepath.Base(backupPath) {
		return nil, errors.New("backup: manifest backup_filename does not match backup file")
	}
	if m.SchemaVersion < 1 {
		return nil, errors.New("backup: manifest has invalid schema_version")
	}
	expectedSum, err := hex.DecodeString(m.SHA256)
	if err != nil || len(expectedSum) != sha256.Size {
		return nil, errors.New("backup: manifest has invalid sha256")
	}

	f, err := os.Open(backupPath)
	if err != nil {
		return nil, fmt.Errorf("backup: open backup for hash check: %w", err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, fmt.Errorf("backup: hash backup: %w", err)
	}
	actualSum := h.Sum(nil)
	if subtle.ConstantTimeCompare(actualSum, expectedSum) != 1 {
		return nil, errors.New("backup: SHA-256 mismatch against manifest")
	}
	return &m, nil
}

func ensureTargetDirEmptyOrAbsent(dir string) (exists bool, err error) {
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("backup: stat target vault dir: %w", err)
	}
	if !info.IsDir() {
		return true, errors.New("backup: target vault path is not a directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true, fmt.Errorf("backup: read target vault dir: %w", err)
	}
	if len(entries) > 0 {
		return true, ErrTargetDirNotEmpty
	}
	return true, nil
}

// snapshotToMemory uses serdes.Serialize, which internally invokes SQLite's Online Backup API
// (srcConn.Backup) directly into a single Go-owned byte slice without intermediate copies.
func snapshotToMemory(srcConn *sqlite3.Conn) ([]byte, error) {
	raw, err := serdes.Serialize(srcConn, "main")
	if err != nil {
		return nil, fmt.Errorf("backup: serialize online backup snapshot: %w", err)
	}
	return raw, nil
}

func decryptBackupToMemory(backupPath string, identity age.Identity) ([]byte, error) {
	f, err := os.Open(backupPath)
	if err != nil {
		return nil, fmt.Errorf("backup: open encrypted backup: %w", err)
	}
	defer f.Close()

	r, err := age.Decrypt(f, identity)
	if err != nil {
		return nil, errors.New("backup: failed to decrypt backup with provided key")
	}
	plain, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("backup: read decrypted stream: %w", err)
	}
	return plain, nil
}

func writeAgeEncryptedAtomic(destPath string, recipient age.Recipient, plaintext []byte) (string, error) {
	dir := filepath.Dir(destPath)
	f, err := os.CreateTemp(dir, "."+filepath.Base(destPath)+".*.tmp")
	if err != nil {
		return "", fmt.Errorf("backup: create tmp backup file: %w", err)
	}
	tmpPath := f.Name()

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("backup: chmod tmp backup: %w", err)
	}

	hasher := sha256.New()
	mw := io.MultiWriter(f, hasher)

	ageWriter, err := age.Encrypt(mw, recipient)
	if err != nil {
		_ = f.Close()
		return "", fmt.Errorf("backup: init age encryptor: %w", err)
	}
	if _, err := ageWriter.Write(plaintext); err != nil {
		_ = ageWriter.Close()
		_ = f.Close()
		return "", fmt.Errorf("backup: stream encrypt snapshot: %w", err)
	}
	if err := ageWriter.Close(); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("backup: finalize age stream: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("backup: fsync tmp backup: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("backup: close tmp backup: %w", err)
	}

	if err := crypto.RenameFile(tmpPath, destPath); err != nil {
		return "", fmt.Errorf("backup: atomic rename backup: %w", err)
	}
	cleanup = false

	crypto.SyncDirBestEffort(dir)
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func randomMemDBName(prefix string) (string, error) {
	suffix, err := randomHex(12)
	if err != nil {
		return "", err
	}
	return prefix + "-" + suffix, nil
}

func randomHex(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", fmt.Errorf("backup: generate random suffix: %w", err)
	}
	return hex.EncodeToString(b), nil
}
