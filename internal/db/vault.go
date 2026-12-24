package db

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"edda-expediente/internal/crypto"
	"edda-expediente/migrations"

	"github.com/ncruces/go-sqlite3"
	_ "github.com/ncruces/go-sqlite3/vfs/xts"
)

const (
	// VaultFilename is the encrypted SQLite file name inside the vault directory.
	VaultFilename = "vault.db"
)

var (
	// ErrVaultNotFound is returned by OpenEncrypted when vault.db does not exist on disk.
	ErrVaultNotFound = errors.New("db: vault database file not found")
	// ErrVaultAlreadyExists is returned by CreateEncrypted when vault.db already exists on disk.
	ErrVaultAlreadyExists = errors.New("db: vault database file already exists")
	// ErrVaultSymlink is returned when the vault database path itself is a symbolic link.
	ErrVaultSymlink = errors.New("db: vault path must not be a symlink")
	// ErrVaultClosed is returned when operating on a closed Vault.
	ErrVaultClosed = errors.New("db: vault is closed")
	// ErrUnsupportedSchemaVersion is returned when the database schema is newer than this build supports.
	ErrUnsupportedSchemaVersion = errors.New("db: database schema version is newer than supported")
)

// Vault wraps an open AES-256-XTS encrypted SQLite connection with mutex serialization.
type Vault struct {
	mu   sync.Mutex
	conn *sqlite3.Conn
	path string
}

// CreateEncrypted creates a brand-new AES-256-XTS encrypted SQLite database at path.
// It returns ErrVaultAlreadyExists if path already exists (or ErrVaultSymlink if path
// is a symbolic link, including dangling symlinks) so an existing vault can never be
// silently overwritten.
func CreateEncrypted(path string, dek []byte) (*Vault, error) {
	if len(dek) != crypto.DEKSize {
		return nil, fmt.Errorf("db: invalid DEK length %d (expected %d)", len(dek), crypto.DEKSize)
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("db: resolve path: %w", err)
	}

	if err := checkAbsentOrSymlink(absPath); err != nil {
		return nil, err
	}

	if err := os.MkdirAll(filepath.Dir(absPath), 0o700); err != nil {
		return nil, fmt.Errorf("db: create vault dir: %w", err)
	}

	canonPath, err := canonicalizeVaultParent(absPath)
	if err != nil {
		return nil, err
	}
	if err := checkAbsentOrSymlink(canonPath); err != nil {
		return nil, err
	}

	uri := buildXTSURI(canonPath)
	flags := sqlite3.OPEN_READWRITE | sqlite3.OPEN_CREATE | sqlite3.OPEN_URI
	flags = applyNoFollowFlag(flags)
	conn, err := sqlite3.OpenFlags(uri, flags)
	if err != nil {
		return nil, fmt.Errorf("db: create xts database: %w", err)
	}

	if err := initEncryptedConn(conn, dek); err != nil {
		_ = conn.Close()
		_ = os.Remove(canonPath)
		return nil, err
	}

	return &Vault{conn: conn, path: canonPath}, nil
}

// OpenEncrypted opens an EXISTING AES-256-XTS encrypted SQLite database at path.
// It returns ErrVaultNotFound if path does not exist (never silently creating a new empty DB)
// and ErrVaultSymlink if path is a symbolic link.
func OpenEncrypted(path string, dek []byte) (*Vault, error) {
	if len(dek) != crypto.DEKSize {
		return nil, fmt.Errorf("db: invalid DEK length %d (expected %d)", len(dek), crypto.DEKSize)
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("db: resolve path: %w", err)
	}

	if err := checkExistingRegularVault(absPath); err != nil {
		return nil, err
	}

	canonPath, err := canonicalizeVaultParent(absPath)
	if err != nil {
		return nil, err
	}
	if err := checkExistingRegularVault(canonPath); err != nil {
		return nil, err
	}

	uri := buildXTSURI(canonPath)
	// Intentionally omit OPEN_CREATE so SQLite itself refuses to create a missing file.
	flags := sqlite3.OPEN_READWRITE | sqlite3.OPEN_URI
	flags = applyNoFollowFlag(flags)
	conn, err := sqlite3.OpenFlags(uri, flags)
	if err != nil {
		return nil, fmt.Errorf("db: open xts database: %w", err)
	}

	if err := initEncryptedConn(conn, dek); err != nil {
		_ = conn.Close()
		return nil, err
	}

	return &Vault{conn: conn, path: canonPath}, nil
}

func checkAbsentOrSymlink(path string) error {
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return ErrVaultSymlink
		}
		return ErrVaultAlreadyExists
	}
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("db: stat vault path: %w", err)
	}
	return nil
}

func checkExistingRegularVault(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrVaultNotFound
		}
		return fmt.Errorf("db: stat vault path: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return ErrVaultSymlink
	}
	if info.IsDir() {
		return errors.New("db: vault path is a directory")
	}
	return nil
}

func canonicalizeVaultParent(absPath string) (string, error) {
	realDir, err := filepath.EvalSymlinks(filepath.Dir(absPath))
	if err != nil {
		return "", fmt.Errorf("db: resolve vault dir: %w", err)
	}
	return filepath.Join(realDir, filepath.Base(absPath)), nil
}

// applyNoFollowFlag adds sqlite3.OPEN_NOFOLLOW on non-Windows platforms for TOCTOU defense-in-depth.
// On Windows, ncruces/go-sqlite3's vfsOS.FullPathname checks raw link != path, so URI forward slashes
// or 8.3 short names (e.g. RUNNER~1) falsely return SQLITE_OK_SYMLINK and cause OPEN_NOFOLLOW to fail
// with bare SQLITE_CANTOPEN. Symlinks on vault.db itself are rejected via os.Lstat on all platforms.
func applyNoFollowFlag(flags sqlite3.OpenFlag) sqlite3.OpenFlag {
	if runtime.GOOS != "windows" {
		return flags | sqlite3.OPEN_NOFOLLOW
	}
	return flags
}

func buildXTSURI(absPath string) string {
	return buildXTSURIFromSlash(filepath.ToSlash(absPath))
}

func buildXTSURIFromSlash(slashPath string) string {
	return (&url.URL{
		Scheme:   "file",
		OmitHost: true,
		Path:     slashPath,
		RawQuery: "vfs=xts",
	}).String()
}

func initEncryptedConn(conn *sqlite3.Conn, dek []byte) error {
	if err := applyHexKey(conn, dek); err != nil {
		return err
	}
	if err := conn.Exec(`PRAGMA foreign_keys = ON; PRAGMA busy_timeout = 5000;`); err != nil {
		return fmt.Errorf("db: initialize pragmas (wrong key or corrupt db): %w", err)
	}
	if err := verifyReadable(conn); err != nil {
		return err
	}
	return nil
}

// WithConn executes fn while holding the vault mutex so concurrent IPC or background
// backup operations never interleave on the underlying SQLite connection.
func (v *Vault) WithConn(fn func(conn *sqlite3.Conn) error) error {
	if v == nil {
		return ErrVaultClosed
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.conn == nil {
		return ErrVaultClosed
	}
	return fn(v.conn)
}

// WithTx executes fn inside an atomic BEGIN IMMEDIATE transaction while holding the vault mutex.
// Any returned error or panic rolls back the transaction cleanly.
func (v *Vault) WithTx(fn func(conn *sqlite3.Conn) error) (err error) {
	if v == nil {
		return ErrVaultClosed
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.conn == nil {
		return ErrVaultClosed
	}

	if err := v.conn.Exec("BEGIN IMMEDIATE;"); err != nil {
		return fmt.Errorf("db: begin tx: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			_ = v.conn.Exec("ROLLBACK;")
			panic(r)
		}
		if err != nil {
			_ = v.conn.Exec("ROLLBACK;")
		}
	}()

	if err = fn(v.conn); err != nil {
		return err
	}
	if err = v.conn.Exec("COMMIT;"); err != nil {
		return fmt.Errorf("db: commit tx: %w", err)
	}
	return nil
}

// Path returns the absolute path of the encrypted vault database file.
func (v *Vault) Path() string {
	if v == nil {
		return ""
	}
	return v.path
}

// Close cleanly closes the SQLite handle (critical on Windows to release file locks).
func (v *Vault) Close() error {
	if v == nil {
		return nil
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.conn == nil {
		return nil
	}
	err := v.conn.Close()
	v.conn = nil
	if err != nil {
		return fmt.Errorf("db: close vault: %w", err)
	}
	return nil
}

// Migrate applies all pending embedded schema migrations in ascending version order.
func (v *Vault) Migrate() error {
	return v.migrateFromFS(migrations.FS)
}

func (v *Vault) migrateFromFS(fsys fs.FS) error {
	migs, err := migrations.ListFromFS(fsys)
	if err != nil {
		return err
	}
	if len(migs) == 0 {
		return nil
	}

	if v == nil {
		return ErrVaultClosed
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.conn == nil {
		return ErrVaultClosed
	}

	currentVersion, err := SchemaVersionConn(v.conn)
	if err != nil {
		return err
	}

	latestVersion := migs[len(migs)-1].Version
	if currentVersion > latestVersion {
		return fmt.Errorf("%w: vault=%d supported=%d", ErrUnsupportedSchemaVersion, currentVersion, latestVersion)
	}

	for _, m := range migs {
		if m.Version <= currentVersion {
			continue
		}
		if err := applySingleMigration(v.conn, m); err != nil {
			return err
		}
	}
	return nil
}

func applySingleMigration(conn *sqlite3.Conn, m migrations.Migration) error {
	if err := conn.Exec("BEGIN IMMEDIATE;"); err != nil {
		return fmt.Errorf("db: begin migration %04d tx: %w", m.Version, err)
	}

	rollback := func(cause error) error {
		_ = conn.Exec("ROLLBACK;")
		return cause
	}

	if err := conn.Exec(m.SQL); err != nil {
		return rollback(fmt.Errorf("db: execute migration %04d (%s): %w", m.Version, m.Name, err))
	}

	stmt, _, err := conn.Prepare(`INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (?, ?);`)
	if err != nil {
		return rollback(fmt.Errorf("db: prepare schema_migrations insert for %04d: %w", m.Version, err))
	}
	if err := stmt.BindInt(1, m.Version); err != nil {
		_ = stmt.Close()
		return rollback(fmt.Errorf("db: bind migration %04d version: %w", m.Version, err))
	}
	if err := stmt.BindText(2, time.Now().UTC().Format(time.RFC3339)); err != nil {
		_ = stmt.Close()
		return rollback(fmt.Errorf("db: bind migration %04d timestamp: %w", m.Version, err))
	}
	if err := stmt.Exec(); err != nil {
		_ = stmt.Close()
		return rollback(fmt.Errorf("db: record migration %04d: %w", m.Version, err))
	}
	if err := stmt.Close(); err != nil {
		return rollback(fmt.Errorf("db: close migration %04d stmt: %w", m.Version, err))
	}

	if err := conn.Exec("COMMIT;"); err != nil {
		return rollback(fmt.Errorf("db: commit migration %04d: %w", m.Version, err))
	}
	return nil
}

// SchemaVersion returns the highest applied migration version (0 if uninitialized).
func (v *Vault) SchemaVersion() (int, error) {
	var ver int
	err := v.WithConn(func(conn *sqlite3.Conn) error {
		var err error
		ver, err = SchemaVersionConn(conn)
		return err
	})
	return ver, err
}

// SchemaVersionConn returns the highest applied migration version on any SQLite connection.
func SchemaVersionConn(conn *sqlite3.Conn) (int, error) {
	stmt, _, err := conn.Prepare(`SELECT name FROM sqlite_master WHERE type='table' AND name='schema_migrations';`)
	if err != nil {
		return 0, fmt.Errorf("db: check schema_migrations table: %w", err)
	}
	hasTable := stmt.Step()
	if err := stmt.Err(); err != nil {
		_ = stmt.Close()
		return 0, fmt.Errorf("db: step sqlite_master: %w", err)
	}
	if err := stmt.Close(); err != nil {
		return 0, fmt.Errorf("db: close sqlite_master stmt: %w", err)
	}
	if !hasTable {
		return 0, nil
	}

	vStmt, _, err := conn.Prepare(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations;`)
	if err != nil {
		return 0, fmt.Errorf("db: query schema version: %w", err)
	}
	defer vStmt.Close()

	if !vStmt.Step() {
		return 0, fmt.Errorf("db: read schema version: %w", vStmt.Err())
	}
	return vStmt.ColumnInt(0), nil
}

// IntegrityCheck executes PRAGMA integrity_check and returns an error unless SQLite reports "ok".
func (v *Vault) IntegrityCheck() error {
	return v.WithConn(func(conn *sqlite3.Conn) error {
		return IntegrityCheckConn(conn)
	})
}

// IntegrityCheckConn executes PRAGMA integrity_check on any SQLite connection.
func IntegrityCheckConn(conn *sqlite3.Conn) error {
	stmt, _, err := conn.Prepare(`PRAGMA integrity_check;`)
	if err != nil {
		return fmt.Errorf("db: prepare integrity_check: %w", err)
	}
	defer stmt.Close()

	if !stmt.Step() {
		return fmt.Errorf("db: integrity_check returned no rows: %w", stmt.Err())
	}
	result := stmt.ColumnText(0)
	if result != "ok" {
		return fmt.Errorf("db: integrity_check failed: %s", result)
	}
	return nil
}

func applyHexKey(conn *sqlite3.Conn, dek []byte) error {
	hexKey := make([]byte, hex.EncodedLen(len(dek)))
	hex.Encode(hexKey, dek)
	defer crypto.ZeroizeBytes(hexKey)

	if err := conn.Exec(fmt.Sprintf("PRAGMA hexkey='%s';", string(hexKey))); err != nil {
		return fmt.Errorf("db: apply xts key: %w", err)
	}
	return nil
}

func verifyReadable(conn *sqlite3.Conn) error {
	stmt, _, err := conn.Prepare(`SELECT count(*) FROM sqlite_master;`)
	if err != nil {
		return fmt.Errorf("db: verify key readability: %w", err)
	}
	defer stmt.Close()
	if !stmt.Step() {
		return fmt.Errorf("db: key verification step failed: %w", stmt.Err())
	}
	return nil
}
