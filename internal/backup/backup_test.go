package backup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"edda-expediente/internal/clinical"
	"edda-expediente/internal/crypto"
	"edda-expediente/internal/db"

	"filippo.io/age"
	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/ext/serdes"
	"github.com/ncruces/go-sqlite3/vfs/memdb"
)

func fastTestArgon2() crypto.Argon2Params {
	return crypto.Argon2Params{
		Time:      1,
		MemoryKiB: 16 * 1024,
		Threads:   1,
	}
}

func assertTreeHasNoPlaintextPHIOrTmp(t *testing.T, root string, forbiddenTokens []string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.Contains(d.Name(), "staging") {
				t.Errorf("leftover staging directory found: %s", path)
			}
			return nil
		}
		name := d.Name()
		if strings.HasSuffix(name, ".tmp") {
			t.Errorf("leftover temporary file found: %s", path)
		}
		for _, tok := range forbiddenTokens {
			if strings.Contains(name, tok) {
				t.Errorf("PHI token %q leaked into filename %s", tok, path)
			}
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, tok := range forbiddenTokens {
			if bytes.Contains(raw, []byte(tok)) {
				t.Errorf("plaintext PHI token %q found on disk in %s", tok, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir(%s): %v", root, err)
	}
}

func setupSyntheticVault(t *testing.T) (vaultDir string, keys *crypto.VaultKeys, vault *db.Vault, patient *clinical.Patient, note *clinical.EvolutionNote) {
	t.Helper()
	vaultDir = t.TempDir()
	password := []byte("clave-origen-ficticia-01!")

	var err error
	keys, err = crypto.InitVaultSlots(vaultDir, password, fastTestArgon2())
	if err != nil {
		t.Fatalf("InitVaultSlots: %v", err)
	}
	t.Cleanup(func() { keys.Zeroize() })

	vault, err = db.CreateEncrypted(filepath.Join(vaultDir, db.VaultFilename), keys.DEK)
	if err != nil {
		t.Fatalf("CreateEncrypted: %v", err)
	}
	t.Cleanup(func() { _ = vault.Close() })

	if err := vault.Migrate(); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	repo := clinical.NewRepository(vault)
	prof, err := repo.CreateProfessional("Profesional Prueba 01", "00000000")
	if err != nil {
		t.Fatalf("CreateProfessional: %v", err)
	}
	// Strictly synthetic test data per AGENTS.md.
	patient, err = repo.CreatePatient("Paciente Prueba 01", "XXXX010101HXXXXX01", "1990-01-01")
	if err != nil {
		t.Fatalf("CreatePatient: %v", err)
	}
	note, err = repo.CreateDraftNote(
		patient.ID,
		prof.ID,
		"2026-12-23T18:00:00Z",
		"Nota borrador ficticia para validacion de ciclo completo.",
		"Continuar seguimiento en siguiente sesion de prueba.",
	)
	if err != nil {
		t.Fatalf("CreateDraftNote: %v", err)
	}
	return vaultDir, keys, vault, patient, note
}

// TestFullCycleCreateBackupRestoreVerify validates the mandatory AGENTS.md cycle:
// create encrypted vault -> insert synthetic record + draft note -> encrypted age backup ->
// restore in clean directory with fresh DEK -> verify integrity & data, scanning EVERY file
// across origin, backup, and restored directories for zero plaintext PHI or leftover .tmp files.
func TestFullCycleCreateBackupRestoreVerify(t *testing.T) {
	originDir, originKeys, originVault, patient, draftNote := setupSyntheticVault(t)
	backupDir := t.TempDir()
	cleanMachineDir := t.TempDir()

	res, err := CreateEncryptedBackup(originVault, originKeys, backupDir, "0.1.0-dev")
	if err != nil {
		t.Fatalf("CreateEncryptedBackup failed: %v", err)
	}
	if err := originVault.Close(); err != nil {
		t.Fatalf("close origin vault: %v", err)
	}

	entries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatalf("read backupDir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected exactly 2 files (.sqlite.age and .meta.json), got %d", len(entries))
	}

	// Verify decrypted bytes start with SQLite format 3\0 header (ADR-0002 mandatory check).
	identity, err := age.ParseX25519Identity(originKeys.AgePrivateKey)
	if err != nil {
		t.Fatalf("parse origin age identity: %v", err)
	}
	decrypted, err := decryptBackupToMemory(res.BackupPath, identity)
	if err != nil {
		t.Fatalf("decryptBackupToMemory failed: %v", err)
	}
	if !bytes.HasPrefix(decrypted, sqliteHeaderMagic) {
		t.Fatal("decrypted backup does not begin with SQLite format 3\\0 header")
	}
	crypto.ZeroizeBytes(decrypted)

	// Restore on a clean machine directory using ONLY the backup file, manifest, and printed recovery key.
	newPassword := []byte("clave-nueva-maquina-02!")
	restoredKeys, err := RestoreToNewVault(
		res.BackupPath,
		res.ManifestPath,
		originKeys.AgePrivateKey,
		cleanMachineDir,
		newPassword,
		fastTestArgon2(),
	)
	if err != nil {
		t.Fatalf("RestoreToNewVault failed: %v", err)
	}
	defer restoredKeys.Zeroize()

	if bytes.Equal(restoredKeys.DEK, originKeys.DEK) {
		t.Fatal("restored vault must use a freshly generated DEK")
	}
	if restoredKeys.AgePrivateKey != originKeys.AgePrivateKey || restoredKeys.AgePublicKey != originKeys.AgePublicKey {
		t.Fatal("restored vault must preserve the backup's age identity so the printed recovery key stays valid")
	}

	// Scan ALL three directories (origin vault, backup dir, restored vault) for zero plaintext PHI and zero .tmp files.
	phiTokens := []string{
		"Paciente Prueba 01",
		"XXXX010101HXXXXX01",
		"Nota borrador ficticia",
		"Continuar seguimiento en siguiente sesion",
		"Profesional Prueba 01",
	}
	assertTreeHasNoPlaintextPHIOrTmp(t, originDir, phiTokens)
	assertTreeHasNoPlaintextPHIOrTmp(t, backupDir, phiTokens)
	assertTreeHasNoPlaintextPHIOrTmp(t, cleanMachineDir, phiTokens)

	// Unlock the restored vault from disk via Slot 1 password to simulate clean app restart.
	reunlocked, err := crypto.UnlockWithPassword(cleanMachineDir, newPassword)
	if err != nil {
		t.Fatalf("UnlockWithPassword on restored vault failed: %v", err)
	}
	defer reunlocked.Zeroize()

	restoredVault, err := db.OpenEncrypted(filepath.Join(cleanMachineDir, db.VaultFilename), reunlocked.DEK)
	if err != nil {
		t.Fatalf("OpenEncrypted on restored vault failed: %v", err)
	}
	defer restoredVault.Close()

	if err := restoredVault.IntegrityCheck(); err != nil {
		t.Fatalf("IntegrityCheck on restored vault failed: %v", err)
	}

	restoredRepo := clinical.NewRepository(restoredVault)
	gotPatient, err := restoredRepo.GetPatientByID(patient.ID)
	if err != nil {
		t.Fatalf("GetPatientByID after restore failed: %v", err)
	}
	if gotPatient.Folio != patient.Folio || gotPatient.FullName != patient.FullName {
		t.Fatalf("restored patient mismatch: got %+v, want %+v", gotPatient, patient)
	}

	gotNotes, err := restoredRepo.ListNotesByPatient(patient.ID)
	if err != nil {
		t.Fatalf("ListNotesByPatient after restore failed: %v", err)
	}
	if len(gotNotes) != 1 || gotNotes[0].ID != draftNote.ID || gotNotes[0].Status != "draft" || gotNotes[0].Content != draftNote.Content {
		t.Fatalf("restored notes mismatch: got %+v", gotNotes)
	}
}

func TestBackupRejectsUnboundAgeKey(t *testing.T) {
	_, _, originVault, _, _ := setupSyntheticVault(t)
	backupDir := t.TempDir()

	foreignKeys, err := crypto.GenerateVaultKeys()
	if err != nil {
		t.Fatalf("GenerateVaultKeys: %v", err)
	}
	defer foreignKeys.Zeroize()

	if _, err := CreateEncryptedBackup(originVault, foreignKeys, backupDir, "0.1.0-dev"); err == nil {
		t.Fatal("expected CreateEncryptedBackup to reject keys not bound to the vault's recovery slot")
	}

	entries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected no backup files written on key binding failure, got %d", len(entries))
	}
}

func TestRapidAndConcurrentBackupsNeverCollide(t *testing.T) {
	_, originKeys, originVault, _, _ := setupSyntheticVault(t)
	backupDir := t.TempDir()

	const count = 6
	var wg sync.WaitGroup
	results := make(chan string, count)
	errs := make(chan error, count)

	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := CreateEncryptedBackup(originVault, originKeys, backupDir, "0.1.0-dev")
			if err != nil {
				errs <- err
				return
			}
			results <- res.BackupPath
		}()
	}
	wg.Wait()
	close(results)
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent CreateEncryptedBackup failed: %v", err)
	}

	seen := make(map[string]bool)
	for p := range results {
		if seen[p] {
			t.Fatalf("collision detected in backup path: %s", p)
		}
		seen[p] = true
	}
	if len(seen) != count {
		t.Fatalf("expected %d distinct backups, got %d", count, len(seen))
	}

	entries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != count*2 {
		t.Fatalf("expected %d files (.sqlite.age + .meta.json), got %d", count*2, len(entries))
	}
}

func TestRestoreFailureModesAndExistingVaultPreservation(t *testing.T) {
	_, originKeys, originVault, _, _ := setupSyntheticVault(t)
	backupDir := t.TempDir()

	res, err := CreateEncryptedBackup(originVault, originKeys, backupDir, "0.1.0-dev")
	if err != nil {
		t.Fatalf("CreateEncryptedBackup: %v", err)
	}

	otherKeys, err := crypto.GenerateVaultKeys()
	if err != nil {
		t.Fatalf("GenerateVaultKeys: %v", err)
	}
	defer otherKeys.Zeroize()

	t.Run("missing_manifest_rejected_by_default", func(t *testing.T) {
		target := t.TempDir()
		if _, err := RestoreToNewVault(res.BackupPath, "", originKeys.AgePrivateKey, target, []byte("clave-prueba-01!"), fastTestArgon2()); !errors.Is(err, ErrManifestRequired) {
			t.Fatalf("expected ErrManifestRequired, got %v", err)
		}
	})

	t.Run("missing_manifest_allowed_with_explicit_opt_in", func(t *testing.T) {
		target := t.TempDir()
		rk, meta, err := RestoreToNewVaultWithOptions(RestoreOptions{
			BackupPath:           res.BackupPath,
			ManifestPath:         "",
			AgeSecretKey:         originKeys.AgePrivateKey,
			TargetVaultDir:       target,
			NewMasterPassword:    []byte("clave-prueba-01!"),
			Argon2Params:         fastTestArgon2(),
			AllowMissingManifest: true,
		})
		if err != nil {
			t.Fatalf("expected emergency restore without manifest to succeed, got %v", err)
		}
		defer rk.Zeroize()
		if meta.ManifestVerified {
			t.Fatal("expected ManifestVerified=false when restored without manifest")
		}
		if rk.AgePrivateKey != originKeys.AgePrivateKey {
			t.Fatal("expected preserved age identity on manifestless restore")
		}
	})

	t.Run("renamed_backup_with_matching_sha256_allowed_with_warning", func(t *testing.T) {
		renamedDir := t.TempDir()
		renamedPath := filepath.Join(renamedDir, "respaldo (1).sqlite.age")
		raw, err := os.ReadFile(res.BackupPath)
		if err != nil {
			t.Fatalf("read backup: %v", err)
		}
		if err := os.WriteFile(renamedPath, raw, 0o600); err != nil {
			t.Fatalf("write renamed backup: %v", err)
		}
		target := t.TempDir()
		rk, meta, err := RestoreToNewVaultWithOptions(RestoreOptions{
			BackupPath:        renamedPath,
			ManifestPath:      res.ManifestPath,
			AgeSecretKey:      originKeys.AgePrivateKey,
			TargetVaultDir:    target,
			NewMasterPassword: []byte("clave-prueba-01!"),
			Argon2Params:      fastTestArgon2(),
		})
		if err != nil {
			t.Fatalf("expected renamed backup with matching SHA-256 to succeed, got %v", err)
		}
		defer rk.Zeroize()
		if !meta.FilenameMismatch || !meta.ManifestVerified {
			t.Fatalf("expected FilenameMismatch=true and ManifestVerified=true, got %+v", meta)
		}
	})

	t.Run("wrong_recovery_key_leaves_target_clean", func(t *testing.T) {
		target := t.TempDir()
		if _, err := RestoreToNewVault(res.BackupPath, res.ManifestPath, otherKeys.AgePrivateKey, target, []byte("clave-prueba-01!"), fastTestArgon2()); err == nil {
			t.Fatal("expected error with wrong recovery key")
		}
		entries, _ := os.ReadDir(target)
		if len(entries) != 0 {
			t.Fatalf("expected clean target dir after failed restore, got %d entries", len(entries))
		}
	})

	t.Run("tampered_manifest_sha256_rejected", func(t *testing.T) {
		tamperedManifestPath := filepath.Join(t.TempDir(), "tampered.meta.json")
		badM := res.Manifest
		badM.SHA256 = strings.Repeat("0", 64)
		raw, _ := json.Marshal(badM)
		if err := os.WriteFile(tamperedManifestPath, raw, 0o600); err != nil {
			t.Fatalf("write tampered manifest: %v", err)
		}
		target := t.TempDir()
		if _, err := RestoreToNewVault(res.BackupPath, tamperedManifestPath, originKeys.AgePrivateKey, target, []byte("clave-prueba-01!"), fastTestArgon2()); err == nil {
			t.Fatal("expected error for tampered manifest SHA-256")
		}
	})

	t.Run("incompatible_future_schema_rejected", func(t *testing.T) {
		futureManifestPath := filepath.Join(t.TempDir(), "future.meta.json")
		futureM := res.Manifest
		futureM.SchemaVersion = 999
		raw, _ := json.Marshal(futureM)
		if err := os.WriteFile(futureManifestPath, raw, 0o600); err != nil {
			t.Fatalf("write future manifest: %v", err)
		}
		target := t.TempDir()
		if _, err := RestoreToNewVault(res.BackupPath, futureManifestPath, originKeys.AgePrivateKey, target, []byte("clave-prueba-01!"), fastTestArgon2()); !errors.Is(err, ErrIncompatibleSchema) {
			t.Fatalf("expected ErrIncompatibleSchema, got %v", err)
		}
	})

	t.Run("corrupted_backup_rejected", func(t *testing.T) {
		corruptDir := t.TempDir()
		corruptBackup := filepath.Join(corruptDir, filepath.Base(res.BackupPath))
		raw, err := os.ReadFile(res.BackupPath)
		if err != nil {
			t.Fatalf("read backup: %v", err)
		}
		// Truncate ciphertext and update manifest hash to force decryption failure rather than hash mismatch.
		truncated := raw[:len(raw)/2]
		if err := os.WriteFile(corruptBackup, truncated, 0o600); err != nil {
			t.Fatalf("write corrupt backup: %v", err)
		}
		sum := sha256.Sum256(truncated)
		m := res.Manifest
		m.SHA256 = hex.EncodeToString(sum[:])
		mBytes, _ := json.Marshal(m)
		corruptManifest := filepath.Join(corruptDir, "corrupt.meta.json")
		if err := os.WriteFile(corruptManifest, mBytes, 0o600); err != nil {
			t.Fatalf("write corrupt manifest: %v", err)
		}

		target := t.TempDir()
		if _, err := RestoreToNewVault(corruptBackup, corruptManifest, originKeys.AgePrivateKey, target, []byte("clave-prueba-01!"), fastTestArgon2()); err == nil {
			t.Fatal("expected error restoring truncated backup")
		}
		entries, _ := os.ReadDir(target)
		if len(entries) != 0 {
			t.Fatalf("expected clean target dir after corrupt restore, got %d entries", len(entries))
		}
	})

	t.Run("non_sqlite_payload_rejected", func(t *testing.T) {
		fakeDir := t.TempDir()
		fakeBackup := filepath.Join(fakeDir, "fake.sqlite.age")
		recipient, _ := age.ParseX25519Recipient(originKeys.AgePublicKey)
		sumHex, err := writeAgeEncryptedAtomic(fakeBackup, recipient, []byte("not a sqlite file at all"))
		if err != nil {
			t.Fatalf("writeAgeEncryptedAtomic: %v", err)
		}
		m := Manifest{
			BackupFilename: "fake.sqlite.age",
			SHA256:         sumHex,
			AppVersion:     "0.1.0-dev",
			SchemaVersion:  1,
			CreatedAtUTC:   "2026-12-23T18:00:00Z",
		}
		mBytes, _ := json.Marshal(m)
		fakeManifest := filepath.Join(fakeDir, "fake.meta.json")
		if err := os.WriteFile(fakeManifest, mBytes, 0o600); err != nil {
			t.Fatalf("write fake manifest: %v", err)
		}

		target := t.TempDir()
		if _, err := RestoreToNewVault(fakeBackup, fakeManifest, originKeys.AgePrivateKey, target, []byte("clave-prueba-01!"), fastTestArgon2()); err == nil {
			t.Fatal("expected error restoring non-SQLite payload")
		}
	})

	t.Run("occupied_target_vault_preserved_untouched", func(t *testing.T) {
		existingDir := t.TempDir()
		existingPwd := []byte("clave-existente-intocable-01!")
		existingKeys, err := crypto.InitVaultSlots(existingDir, existingPwd, fastTestArgon2())
		if err != nil {
			t.Fatalf("InitVaultSlots existing: %v", err)
		}
		defer existingKeys.Zeroize()

		existingVault, err := db.CreateEncrypted(filepath.Join(existingDir, db.VaultFilename), existingKeys.DEK)
		if err != nil {
			t.Fatalf("CreateEncrypted existing: %v", err)
		}
		if err := existingVault.Migrate(); err != nil {
			_ = existingVault.Close()
			t.Fatalf("Migrate existing: %v", err)
		}
		if err := existingVault.Close(); err != nil {
			t.Fatalf("Close existing: %v", err)
		}

		origSlot1, _ := os.ReadFile(filepath.Join(existingDir, crypto.PasswordSlotFilename))
		origSlot2, _ := os.ReadFile(filepath.Join(existingDir, crypto.RecoverySlotFilename))
		origDB, _ := os.ReadFile(filepath.Join(existingDir, db.VaultFilename))

		// Attempt restore into occupied directory: must fail with ErrTargetDirNotEmpty AND leave every byte untouched.
		if _, err := RestoreToNewVault(res.BackupPath, res.ManifestPath, originKeys.AgePrivateKey, existingDir, []byte("otra-clave"), fastTestArgon2()); !errors.Is(err, ErrTargetDirNotEmpty) {
			t.Fatalf("expected ErrTargetDirNotEmpty, got %v", err)
		}

		afterSlot1, _ := os.ReadFile(filepath.Join(existingDir, crypto.PasswordSlotFilename))
		afterSlot2, _ := os.ReadFile(filepath.Join(existingDir, crypto.RecoverySlotFilename))
		afterDB, _ := os.ReadFile(filepath.Join(existingDir, db.VaultFilename))
		if !bytes.Equal(origSlot1, afterSlot1) || !bytes.Equal(origSlot2, afterSlot2) || !bytes.Equal(origDB, afterDB) {
			t.Fatal("existing vault files were modified after rejected RestoreToNewVault")
		}
	})
}

// TestADR0002OnlineBackupAndVacuumIntoVerification verifies with strict assertions the ADR-0002
// snapshot behavior from an AES-XTS encrypted vault: Online Backup API (serdes.Serialize) MUST
// emit a readable plaintext SQLite image containing the synthetic data without requiring XTS keys,
// and we also assert deterministic behavior for VACUUM INTO memdb so regressions are caught.
func TestADR0002OnlineBackupAndVacuumIntoVerification(t *testing.T) {
	_, _, vault, patient, _ := setupSyntheticVault(t)

	// 1. Selected production mechanism: Online Backup API via serdes.Serialize.
	var snap []byte
	if err := vault.WithConn(func(conn *sqlite3.Conn) error {
		var err error
		snap, err = snapshotToMemory(conn)
		return err
	}); err != nil {
		t.Fatalf("Online Backup API snapshot failed: %v", err)
	}
	defer crypto.ZeroizeBytes(snap)

	if !bytes.HasPrefix(snap, sqliteHeaderMagic) {
		t.Fatal("Online Backup API snapshot missing plaintext SQLite format 3\\0 header")
	}

	verifySnapshotContainsPatient := func(t *testing.T, label string, raw []byte) {
		t.Helper()
		copied := append([]byte(nil), raw...)
		defer crypto.ZeroizeBytes(copied)

		memName, err := randomMemDBName("edda-verify-" + label)
		if err != nil {
			t.Fatalf("randomMemDBName: %v", err)
		}
		memdb.Create(memName, copied)
		defer memdb.Delete(memName)

		conn, err := sqlite3.Open("file:/" + memName + "?vfs=memdb")
		if err != nil {
			t.Fatalf("%s: open plaintext memdb failed: %v", label, err)
		}
		defer conn.Close()

		if err := db.IntegrityCheckConn(conn); err != nil {
			t.Fatalf("%s: PRAGMA integrity_check failed: %v", label, err)
		}
		stmt, _, err := conn.Prepare(`SELECT full_name FROM patients WHERE id = ?;`)
		if err != nil {
			t.Fatalf("%s: prepare query failed: %v", label, err)
		}
		defer stmt.Close()
		if err := stmt.BindText(1, patient.ID); err != nil {
			t.Fatalf("%s: bind failed: %v", label, err)
		}
		if !stmt.Step() {
			t.Fatalf("%s: expected synthetic patient row in snapshot", label)
		}
		if got := stmt.ColumnText(0); got != patient.FullName {
			t.Fatalf("%s: patient mismatch: got %q, want %q", label, got, patient.FullName)
		}
	}

	verifySnapshotContainsPatient(t, "online-backup", snap)

	// 2. Documented comparison with VACUUM INTO 'file:/...?vfs=memdb'.
	// If VACUUM INTO succeeds, assert it ALSO produces a valid plaintext SQLite image containing the row;
	// if a future SQLite/vfs change causes VACUUM INTO to inherit XTS or reject memdb, fail explicitly
	// so ADR-0002 assumptions are re-evaluated.
	memName, err := randomMemDBName("edda-vac-proto")
	if err != nil {
		t.Fatalf("randomMemDBName: %v", err)
	}
	defer memdb.Delete(memName)

	vacURI := "file:/" + memName + "?vfs=memdb"
	holder, err := sqlite3.Open(vacURI)
	if err != nil {
		t.Fatalf("open memdb holder for vacuum comparison: %v", err)
	}
	defer holder.Close()

	if err := vault.WithConn(func(conn *sqlite3.Conn) error {
		return conn.Exec("VACUUM INTO '" + vacURI + "';")
	}); err != nil {
		t.Fatalf("VACUUM INTO memdb behavior changed unexpectedly: %v", err)
	}
	vacRaw, err := serdes.Serialize(holder, "main")
	if err != nil {
		t.Fatalf("serialize VACUUM INTO memdb failed: %v", err)
	}
	defer crypto.ZeroizeBytes(vacRaw)

	if !bytes.HasPrefix(vacRaw, sqliteHeaderMagic) {
		t.Fatal("VACUUM INTO memdb did not produce plaintext SQLite format 3\\0 header")
	}
	verifySnapshotContainsPatient(t, "vacuum-into", vacRaw)
}
