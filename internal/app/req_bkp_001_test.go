package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"edda-expediente/internal/auth"
)

const (
	bkp001OriginPassword   = "clave-sintetica-original-01!"
	bkp001SyntheticProf    = "Profesional Prueba 01"
	bkp001SyntheticLicense = "00000001"
	bkp001SyntheticPatient = "Paciente Prueba 01"
	bkp001SyntheticCURP    = "XXXX010101HXXXXX01"
	bkp001SyntheticBirth   = "1990-01-01"
	// Synthetic age public key string (not a recovery key identity).
	bkp001PublicKeyFormat = "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p"
)

func bkp001NewService(t *testing.T, dir string) *Service {
	t.Helper()
	mgr, err := auth.NewManager(dir, testArgon2Params())
	if err != nil {
		t.Fatalf("NewManager(%s): %v", dir, err)
	}
	svc, err := NewService(mgr, "0.1.0-test", testArgon2Params())
	if err != nil {
		t.Fatalf("NewService(%s): %v", dir, err)
	}
	t.Cleanup(func() { _ = svc.Lock() })
	return svc
}

func bkp001InitVault(t *testing.T, dir, password string) (*Service, string) {
	t.Helper()
	svc := bkp001NewService(t, dir)
	initRes, err := svc.InitVault(password)
	if err != nil {
		t.Fatalf("InitVault: %v", err)
	}
	if initRes == nil || initRes.RecoveryKey == "" {
		t.Fatal("InitVault returned no recovery key")
	}
	return svc, initRes.RecoveryKey
}

func bkp001SeedData(t *testing.T, svc *Service) (professionalID, patientID string) {
	t.Helper()
	prof, err := svc.CreateProfessional(CreateProfessionalInput{
		FullName:            bkp001SyntheticProf,
		ProfessionalLicense: bkp001SyntheticLicense,
	})
	if err != nil {
		t.Fatalf("CreateProfessional: %v", err)
	}
	patient, err := svc.CreatePatient(CreatePatientInput{
		FullName:  bkp001SyntheticPatient,
		CURP:      bkp001SyntheticCURP,
		BirthDate: bkp001SyntheticBirth,
	})
	if err != nil {
		t.Fatalf("CreatePatient: %v", err)
	}
	return prof.ID, patient.ID
}

func bkp001CreateBackup(t *testing.T, svc *Service, destDir string) *BackupResult {
	t.Helper()
	res, err := svc.CreateBackup(destDir)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	if res == nil || res.BackupPath == "" || res.ManifestPath == "" {
		t.Fatalf("CreateBackup returned incomplete result: %+v", res)
	}
	return res
}

func bkp001Lock(t *testing.T, svc *Service) {
	t.Helper()
	if err := svc.Lock(); err != nil {
		t.Fatalf("Lock: %v", err)
	}
}

func bkp001MustRestore(t *testing.T, svc *Service, bk *BackupResult, recoveryKey, targetDir, newPassword string) *RestoreResult {
	t.Helper()
	res, err := svc.RestoreBackup(RestoreRequest{
		BackupPath:     bk.BackupPath,
		ManifestPath:   bk.ManifestPath,
		RecoveryKey:    recoveryKey,
		TargetVaultDir: targetDir,
		NewPassword:    newPassword,
	})
	if err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	if res == nil {
		t.Fatal("RestoreBackup returned nil result")
	}
	return res
}

// bkp001OpenWithPasswordAndRecoveryKey verifies that the restored vault opens with
// the new master password, then closes cleanly and unlocks with the printed recovery key.
// The returned Service is left unlocked with the recovery key.
func bkp001OpenWithPasswordAndRecoveryKey(t *testing.T, dir, password, recoveryKey string) *Service {
	t.Helper()
	svc := bkp001NewService(t, dir)
	if st, err := svc.UnlockWithPassword(password); err != nil {
		t.Fatalf("UnlockWithPassword: %v", err)
	} else if st == nil {
		t.Fatal("UnlockWithPassword returned nil status")
	}
	bkp001Lock(t, svc)
	if st, err := svc.UnlockWithRecoveryKey(recoveryKey); err != nil {
		t.Fatalf("UnlockWithRecoveryKey: %v", err)
	} else if st == nil {
		t.Fatal("UnlockWithRecoveryKey returned nil status")
	}
	return svc
}

func bkp001HashPath(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func bkp001HashFiles(t *testing.T, paths ...string) map[string]string {
	t.Helper()
	out := make(map[string]string, len(paths))
	for _, p := range paths {
		out[p] = bkp001HashPath(t, p)
	}
	return out
}

func bkp001SnapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		out[rel] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatalf("SnapshotTree(%s): %v", root, err)
	}
	return out
}

func bkp001AssertSnapshotUnchanged(t *testing.T, label string, before, after map[string]string) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("%s: entry count changed: before=%d after=%d", label, len(before), len(after))
	}
	for path, want := range before {
		got, ok := after[path]
		if !ok {
			t.Fatalf("%s: file disappeared: %s", label, path)
		}
		if got != want {
			t.Fatalf("%s: content changed: %s", label, path)
		}
	}
}

func bkp001AssertAbsentOrEmpty(t *testing.T, dir string) {
	t.Helper()
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatalf("stat target dir: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("target path exists but is not a directory: %s", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read target dir: %v", err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("target dir is not intact; leftover entries: %v", names)
	}
}

func bkp001AlterLastChar(s string) string {
	if len(s) == 0 {
		return "Q"
	}
	b := []byte(s)
	if b[len(b)-1] == 'Q' {
		b[len(b)-1] = 'P'
	} else {
		b[len(b)-1] = 'Q'
	}
	return string(b)
}

func TestREQ_BKP_001_OriginalRecoveryKeyRestoresInitialBackup(t *testing.T) {
	originSvc, recoveryKey := bkp001InitVault(t, t.TempDir(), bkp001OriginPassword)
	bkp001SeedData(t, originSvc)
	bk := bkp001CreateBackup(t, originSvc, t.TempDir())
	bkp001Lock(t, originSvc)

	restoreDir := filepath.Join(t.TempDir(), "restored")
	const newPassword = "clave-restaurada-sintetica-02!"
	bkp001MustRestore(t, originSvc, bk, recoveryKey, restoreDir, newPassword)
	bkp001OpenWithPasswordAndRecoveryKey(t, restoreDir, newPassword, recoveryKey)
}

func TestREQ_BKP_001_OriginalRecoveryKeyRestoresBackupChainAfterSeveralRestores(t *testing.T) {
	base := t.TempDir()
	currentSvc, recoveryKey := bkp001InitVault(t, filepath.Join(base, "v0"), bkp001OriginPassword)
	profID, patientID := bkp001SeedData(t, currentSvc)

	const cycles = 3
	for i := 0; i < cycles; i++ {
		bk := bkp001CreateBackup(t, currentSvc, filepath.Join(base, fmt.Sprintf("backup-%d", i)))
		bkp001Lock(t, currentSvc)

		target := filepath.Join(base, fmt.Sprintf("restored-%d", i))
		newPassword := fmt.Sprintf("clave-cadena-restaurada-%02d!", i+2)
		bkp001MustRestore(t, currentSvc, bk, recoveryKey, target, newPassword)
		nextSvc := bkp001OpenWithPasswordAndRecoveryKey(t, target, newPassword, recoveryKey)

		if _, err := nextSvc.CreateDraftNote(CreateDraftNoteInput{
			PatientID:      patientID,
			ProfessionalID: profID,
			SessionAtUTC:   fmt.Sprintf("2026-12-24T%02d:00:00Z", 10+i),
			Content:        fmt.Sprintf("Nota sintetica de cadena %d.", i),
			PlanUpdates:    "Plan sintetico de prueba.",
		}); err != nil {
			t.Fatalf("CreateDraftNote cycle %d: %v", i, err)
		}
		currentSvc = nextSvc
	}
}

func TestREQ_BKP_001_AllBackupsOfVaultOpenWithSameRecoveryKey(t *testing.T) {
	base := t.TempDir()
	originSvc, recoveryKey := bkp001InitVault(t, filepath.Join(base, "v0"), bkp001OriginPassword)
	profID, patientID := bkp001SeedData(t, originSvc)

	var backups []*BackupResult
	currentSvc := originSvc
	for i := 0; i < 3; i++ {
		bk := bkp001CreateBackup(t, currentSvc, filepath.Join(base, fmt.Sprintf("backup-%d", i)))
		backups = append(backups, bk)
		bkp001Lock(t, currentSvc)
		if i == 2 {
			break
		}
		target := filepath.Join(base, fmt.Sprintf("chain-v%d", i+1))
		newPassword := fmt.Sprintf("clave-cadena-equivalencias-%02d!", i+2)
		bkp001MustRestore(t, originSvc, bk, recoveryKey, target, newPassword)
		nextSvc := bkp001OpenWithPasswordAndRecoveryKey(t, target, newPassword, recoveryKey)
		if _, err := nextSvc.CreateDraftNote(CreateDraftNoteInput{
			PatientID:      patientID,
			ProfessionalID: profID,
			SessionAtUTC:   fmt.Sprintf("2026-12-24T%02d:00:00Z", 14+i),
			Content:        fmt.Sprintf("Nota sintetica de respaldo %d.", i),
			PlanUpdates:    "Plan sintetico de prueba.",
		}); err != nil {
			t.Fatalf("CreateDraftNote before backup %d: %v", i+1, err)
		}
		currentSvc = nextSvc
	}

	var sourcePaths []string
	for _, bk := range backups {
		sourcePaths = append(sourcePaths, bk.BackupPath, bk.ManifestPath)
	}
	before := bkp001HashFiles(t, sourcePaths...)

	for i, bk := range backups {
		target := filepath.Join(base, fmt.Sprintf("independent-restore-%d", i))
		newPassword := fmt.Sprintf("clave-independiente-restaurada-%02d!", i+2)
		bkp001MustRestore(t, originSvc, bk, recoveryKey, target, newPassword)
		bkp001OpenWithPasswordAndRecoveryKey(t, target, newPassword, recoveryKey)
	}

	after := bkp001HashFiles(t, sourcePaths...)
	bkp001AssertSnapshotUnchanged(t, "source backups/manifests", before, after)
}

func TestREQ_BKP_001_EmptyVaultBackupOpensWithRecoveryKey(t *testing.T) {
	originSvc, recoveryKey := bkp001InitVault(t, t.TempDir(), bkp001OriginPassword)
	bk := bkp001CreateBackup(t, originSvc, t.TempDir())
	bkp001Lock(t, originSvc)

	restoreDir := filepath.Join(t.TempDir(), "restored-empty")
	const newPassword = "clave-restaurada-vacia-02!"
	bkp001MustRestore(t, originSvc, bk, recoveryKey, restoreDir, newPassword)
	bkp001OpenWithPasswordAndRecoveryKey(t, restoreDir, newPassword, recoveryKey)
}

func TestREQ_BKP_001_RecoveryKeyStillOpensBackupsAfterPasswordChange(t *testing.T) {
	originSvc, recoveryKey := bkp001InitVault(t, t.TempDir(), bkp001OriginPassword)
	bkp001SeedData(t, originSvc)

	bkBefore := bkp001CreateBackup(t, originSvc, t.TempDir())
	const changedPassword = "clave-maestra-cambiada-02!"
	if err := originSvc.ChangePassword(changedPassword); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	bkAfter := bkp001CreateBackup(t, originSvc, t.TempDir())
	bkp001Lock(t, originSvc)

	targetBefore := filepath.Join(t.TempDir(), "restored-before")
	const passwordBefore = "clave-restaurada-antes-03!"
	bkp001MustRestore(t, originSvc, bkBefore, recoveryKey, targetBefore, passwordBefore)
	bkp001OpenWithPasswordAndRecoveryKey(t, targetBefore, passwordBefore, recoveryKey)

	targetAfter := filepath.Join(t.TempDir(), "restored-after")
	const passwordAfter = "clave-restaurada-despues-03!"
	bkp001MustRestore(t, originSvc, bkAfter, recoveryKey, targetAfter, passwordAfter)
	bkp001OpenWithPasswordAndRecoveryKey(t, targetAfter, passwordAfter, recoveryKey)
}

func TestREQ_BKP_001_RecoveryKeyFromAnotherVaultIsRejected(t *testing.T) {
	vaultA, keyA := bkp001InitVault(t, t.TempDir(), bkp001OriginPassword)
	bkp001SeedData(t, vaultA)
	bkA := bkp001CreateBackup(t, vaultA, t.TempDir())
	bkp001Lock(t, vaultA)

	vaultB, keyB := bkp001InitVault(t, t.TempDir(), "clave-boveda-b-sintetica-01!")
	bkp001Lock(t, vaultB)
	if keyA == keyB {
		t.Fatal("two independently initialized vaults returned the same recovery key")
	}

	before := bkp001HashFiles(t, bkA.BackupPath, bkA.ManifestPath)
	target := filepath.Join(t.TempDir(), "restore-target")
	if _, err := vaultA.RestoreBackup(RestoreRequest{
		BackupPath:     bkA.BackupPath,
		ManifestPath:   bkA.ManifestPath,
		RecoveryKey:    keyB,
		TargetVaultDir: target,
		NewPassword:    "clave-restaurada-rechazo-02!",
	}); err == nil {
		t.Fatal("RestoreBackup accepted a recovery key from another vault")
	}
	bkp001AssertAbsentOrEmpty(t, target)
	after := bkp001HashFiles(t, bkA.BackupPath, bkA.ManifestPath)
	bkp001AssertSnapshotUnchanged(t, "backup A/manifest", before, after)
}

func TestREQ_BKP_001_MalformedRecoveryKeyIsRejected(t *testing.T) {
	originSvc, recoveryKey := bkp001InitVault(t, t.TempDir(), bkp001OriginPassword)
	bkp001SeedData(t, originSvc)
	bk := bkp001CreateBackup(t, originSvc, t.TempDir())
	bkp001Lock(t, originSvc)

	before := bkp001HashFiles(t, bk.BackupPath, bk.ManifestPath)
	invalidKeys := []struct {
		name string
		key  string
	}{
		{name: "empty", key: ""},
		{name: "whitespace only", key: "   "},
		{name: "truncated prefix", key: "AGE-SECRET-KEY-1"},
		{name: "altered checksum", key: bkp001AlterLastChar(recoveryKey)},
		{name: "public key format", key: bkp001PublicKeyFormat},
	}
	for _, tc := range invalidKeys {
		t.Run(tc.name, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "restore-target")
			if _, err := originSvc.RestoreBackup(RestoreRequest{
				BackupPath:     bk.BackupPath,
				ManifestPath:   bk.ManifestPath,
				RecoveryKey:    tc.key,
				TargetVaultDir: target,
				NewPassword:    "clave-restaurada-malformada-02!",
			}); err == nil {
				t.Fatalf("RestoreBackup accepted malformed recovery key (%s)", tc.name)
			}
			bkp001AssertAbsentOrEmpty(t, target)
		})
	}
	after := bkp001HashFiles(t, bk.BackupPath, bk.ManifestPath)
	bkp001AssertSnapshotUnchanged(t, "source backup/manifest", before, after)
}

func TestREQ_BKP_001_OtherVaultKeyIsRejectedAfterRestore(t *testing.T) {
	base := t.TempDir()
	originSvc, recoveryKey := bkp001InitVault(t, filepath.Join(base, "v0"), bkp001OriginPassword)
	profID, patientID := bkp001SeedData(t, originSvc)
	bk0 := bkp001CreateBackup(t, originSvc, filepath.Join(base, "backup-0"))
	bkp001Lock(t, originSvc)

	v1Dir := filepath.Join(base, "v1")
	const v1Password = "clave-restaurada-v1-02!"
	bkp001MustRestore(t, originSvc, bk0, recoveryKey, v1Dir, v1Password)
	v1Svc := bkp001OpenWithPasswordAndRecoveryKey(t, v1Dir, v1Password, recoveryKey)
	if _, err := v1Svc.CreateDraftNote(CreateDraftNoteInput{
		PatientID:      patientID,
		ProfessionalID: profID,
		SessionAtUTC:   "2026-12-24T11:00:00Z",
		Content:        "Nota sintetica creada en V1.",
		PlanUpdates:    "Plan sintetico de prueba.",
	}); err != nil {
		t.Fatalf("CreateDraftNote in V1: %v", err)
	}
	bk1 := bkp001CreateBackup(t, v1Svc, filepath.Join(base, "backup-1"))
	bkp001Lock(t, v1Svc)

	otherSvc, otherKey := bkp001InitVault(t, filepath.Join(base, "other-vault"), "clave-otra-boveda-sintetica-01!")
	bkp001Lock(t, otherSvc)
	if otherKey == recoveryKey {
		t.Fatal("independent vault returned the same recovery key")
	}

	v1Before := bkp001SnapshotTree(t, v1Dir)
	sourcesBefore := bkp001HashFiles(t, bk0.BackupPath, bk0.ManifestPath, bk1.BackupPath, bk1.ManifestPath)

	for i, bk := range []*BackupResult{bk0, bk1} {
		target := filepath.Join(t.TempDir(), fmt.Sprintf("restore-rejected-%d", i))
		if _, err := originSvc.RestoreBackup(RestoreRequest{
			BackupPath:     bk.BackupPath,
			ManifestPath:   bk.ManifestPath,
			RecoveryKey:    otherKey,
			TargetVaultDir: target,
			NewPassword:    "clave-rechazo-tras-restaurar-02!",
		}); err == nil {
			t.Fatalf("RestoreBackup accepted another vault key for backup %d", i)
		}
		bkp001AssertAbsentOrEmpty(t, target)
	}

	v1After := bkp001SnapshotTree(t, v1Dir)
	bkp001AssertSnapshotUnchanged(t, "V1 tree", v1Before, v1After)
	sourcesAfter := bkp001HashFiles(t, bk0.BackupPath, bk0.ManifestPath, bk1.BackupPath, bk1.ManifestPath)
	bkp001AssertSnapshotUnchanged(t, "source backups/manifests", sourcesBefore, sourcesAfter)
}

func TestREQ_BKP_001_FailedRestoreLeavesKeyAndDestinationUsable(t *testing.T) {
	originSvc, recoveryKey := bkp001InitVault(t, t.TempDir(), bkp001OriginPassword)
	bkp001SeedData(t, originSvc)
	bk := bkp001CreateBackup(t, originSvc, t.TempDir())
	bkp001Lock(t, originSvc)

	target := filepath.Join(t.TempDir(), "restore-retry")
	const newPassword = "clave-reintento-sintetica-02!"
	if _, err := originSvc.RestoreBackup(RestoreRequest{
		BackupPath:     bk.BackupPath,
		ManifestPath:   bk.ManifestPath,
		RecoveryKey:    "AGE-SECRET-KEY-1",
		TargetVaultDir: target,
		NewPassword:    newPassword,
	}); err == nil {
		t.Fatal("first RestoreBackup with invalid key unexpectedly succeeded")
	}
	bkp001AssertAbsentOrEmpty(t, target)

	bkp001MustRestore(t, originSvc, bk, recoveryKey, target, newPassword)
	bkp001OpenWithPasswordAndRecoveryKey(t, target, newPassword, recoveryKey)
}
