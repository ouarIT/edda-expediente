package db

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/fstest"

	"edda-expediente/internal/crypto"

	"github.com/ncruces/go-sqlite3"
)

func TestCreateVsOpenEncryptedSemantics(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, VaultFilename)

	dek := bytes.Repeat([]byte{0xA5}, crypto.DEKSize)
	wrongDEK := bytes.Repeat([]byte{0x5A}, crypto.DEKSize)

	// OpenEncrypted MUST NOT silently create a missing vault.db.
	if _, err := OpenEncrypted(dbPath, dek); !errors.Is(err, ErrVaultNotFound) {
		t.Fatalf("expected ErrVaultNotFound on missing file, got %v", err)
	}
	if _, err := os.Stat(dbPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("OpenEncrypted must not create missing file on disk, stat err=%v", err)
	}

	// CreateEncrypted creates a brand-new encrypted database.
	vault, err := CreateEncrypted(dbPath, dek)
	if err != nil {
		t.Fatalf("CreateEncrypted failed: %v", err)
	}
	if err := vault.Migrate(); err != nil {
		_ = vault.Close()
		t.Fatalf("Migrate failed: %v", err)
	}
	if err := vault.IntegrityCheck(); err != nil {
		_ = vault.Close()
		t.Fatalf("IntegrityCheck failed: %v", err)
	}
	if err := vault.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// CreateEncrypted on an existing path must fail with ErrVaultAlreadyExists.
	if _, err := CreateEncrypted(dbPath, dek); !errors.Is(err, ErrVaultAlreadyExists) {
		t.Fatalf("expected ErrVaultAlreadyExists, got %v", err)
	}

	// Verify the file on disk is actually encrypted (must NOT have plaintext SQLite header).
	raw, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("read vault.db: %v", err)
	}
	if len(raw) < 16 {
		t.Fatalf("vault.db unexpectedly small: %d bytes", len(raw))
	}
	if bytes.HasPrefix(raw, []byte("SQLite format 3\x00")) {
		t.Fatal("vault.db starts with plaintext SQLite header; encryption at rest is NOT active")
	}

	// Opening with wrong key must fail.
	if badVault, err := OpenEncrypted(dbPath, wrongDEK); err == nil {
		_ = badVault.Close()
		t.Fatal("expected error opening encrypted vault with wrong DEK")
	}

	// Re-opening with right key must succeed and retain schema version.
	reopened, err := OpenEncrypted(dbPath, dek)
	if err != nil {
		t.Fatalf("reopen with valid DEK failed: %v", err)
	}
	defer reopened.Close()

	ver, err := reopened.SchemaVersion()
	if err != nil {
		t.Fatalf("SchemaVersion failed: %v", err)
	}
	if ver != 1 {
		t.Fatalf("expected schema version 1, got %d", ver)
	}
}

func TestMigrationEngineIdempotencyMultiVersionAndRollback(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, VaultFilename)
	dek := bytes.Repeat([]byte{0x33}, crypto.DEKSize)

	vault, err := CreateEncrypted(dbPath, dek)
	if err != nil {
		t.Fatalf("CreateEncrypted: %v", err)
	}
	defer vault.Close()

	// Idempotency on embedded migrations.
	if err := vault.Migrate(); err != nil {
		t.Fatalf("first Migrate failed: %v", err)
	}
	if err := vault.Migrate(); err != nil {
		t.Fatalf("second Migrate (idempotent) failed: %v", err)
	}

	// Multi-version migration with a failing 0003 migration: 0002 must apply, 0003 must roll back cleanly.
	fsys := fstest.MapFS{
		"0001_initial.sql": {Data: []byte("SELECT 1;")},
		"0002_add_table.sql": {Data: []byte(`
			CREATE TABLE test_v2_items (id INTEGER PRIMARY KEY, label TEXT NOT NULL);
			INSERT INTO test_v2_items (id, label) VALUES (1, 'ok');
		`)},
		"0003_broken.sql": {Data: []byte(`
			CREATE TABLE should_be_rolled_back (id INTEGER PRIMARY KEY);
			THIS IS INVALID SQL SYNTAX;
		`)},
	}

	if err := vault.migrateFromFS(fsys); err == nil {
		t.Fatal("expected migration 0003 to fail")
	}

	ver, err := vault.SchemaVersion()
	if err != nil {
		t.Fatalf("SchemaVersion after rollback: %v", err)
	}
	if ver != 2 {
		t.Fatalf("expected schema version 2 after 0003 rollback, got %d", ver)
	}

	// Verify 0002 persisted and 0003 table was rolled back.
	err = vault.WithConn(func(conn *sqlite3.Conn) error {
		stmt, _, err := conn.Prepare(`SELECT name FROM sqlite_master WHERE type='table' AND name='should_be_rolled_back';`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		if stmt.Step() {
			t.Fatal("table from rolled-back migration 0003 should not exist")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithConn check failed: %v", err)
	}

	// Downgrade protection: running a migration set whose max version (1) < DB version (2) must fail.
	olderFS := fstest.MapFS{
		"0001_initial.sql": {Data: []byte("SELECT 1;")},
	}
	if err := vault.migrateFromFS(olderFS); !errors.Is(err, ErrUnsupportedSchemaVersion) {
		t.Fatalf("expected ErrUnsupportedSchemaVersion, got %v", err)
	}
}

func TestBuildXTSURI(t *testing.T) {
	cases := []struct {
		name      string
		slashPath string
		want      string
	}{
		{
			name:      "unix_absolute",
			slashPath: "/tmp/edda/vault.db",
			want:      "file:/tmp/edda/vault.db?vfs=xts",
		},
		{
			name:      "windows_drive_path",
			slashPath: "C:/Users/RUNNER~1/AppData/Local/Temp/vault.db",
			want:      "file:C:/Users/RUNNER~1/AppData/Local/Temp/vault.db?vfs=xts",
		},
		{
			name:      "windows_spaces_and_special_chars",
			slashPath: "C:/Users/Nombre Prueba/Edda #1?%.db",
			want:      "file:C:/Users/Nombre%20Prueba/Edda%20%231%3F%25.db?vfs=xts",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := buildXTSURIFromSlash(tc.slashPath)
			if got != tc.want {
				t.Fatalf("buildXTSURIFromSlash(%q) = %q, want %q", tc.slashPath, got, tc.want)
			}
		})
	}
}

func TestVaultConcurrencySerialization(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, VaultFilename)
	dek := bytes.Repeat([]byte{0x77}, crypto.DEKSize)

	vault, err := CreateEncrypted(dbPath, dek)
	if err != nil {
		t.Fatalf("CreateEncrypted: %v", err)
	}
	defer vault.Close()

	if err := vault.Migrate(); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 16; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := vault.WithTx(func(conn *sqlite3.Conn) error {
				return conn.Exec(`INSERT INTO folio_sequences (year, last_seq) VALUES (2026, 1)
					ON CONFLICT(year) DO UPDATE SET last_seq = last_seq + 1;`)
			}); err != nil {
				errs <- err
			}
		}()
		go func() {
			defer wg.Done()
			if err := vault.IntegrityCheck(); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent vault access error: %v", err)
	}

	var seq int
	if err := vault.WithConn(func(conn *sqlite3.Conn) error {
		stmt, _, err := conn.Prepare(`SELECT last_seq FROM folio_sequences WHERE year = 2026;`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		if !stmt.Step() {
			return errors.New("missing sequence row")
		}
		seq = stmt.ColumnInt(0)
		return nil
	}); err != nil {
		t.Fatalf("read final sequence: %v", err)
	}
	if seq != 16 {
		t.Fatalf("expected final sequence 16, got %d", seq)
	}
}
