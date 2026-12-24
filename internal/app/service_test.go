package app

import (
	"errors"
	"strings"
	"testing"

	"edda-expediente/internal/auth"
	"edda-expediente/internal/clinical"
	"edda-expediente/internal/crypto"
)

func testArgon2Params() crypto.Argon2Params {
	return crypto.Argon2Params{
		Time:      1,
		MemoryKiB: crypto.MinArgon2MemoryKiB,
		Threads:   1,
	}
}

func TestServiceFullCycleAndNoPHILeak(t *testing.T) {
	const (
		syntheticProfName    = "Profesional Prueba 01"
		syntheticProfLicense = "00000001"
		syntheticPatientName = "Paciente Prueba Sintetico 01"
		syntheticCURP        = "XXXX010101HXXXXX01"
		syntheticNoteContent = "Contenido clinico sintetico de prueba Hito 0."
	)

	originDir := t.TempDir()
	backupDir := t.TempDir()
	restoreDir := t.TempDir()

	originMgr, err := auth.NewManager(originDir, testArgon2Params())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	svc, err := NewService(originMgr, "0.1.0-test", testArgon2Params())
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	if st := svc.GetStatus(); st.State != string(auth.StateUninitialized) || st.HasProfessional {
		t.Fatalf("unexpected initial status: %+v", st)
	}

	// Operations while locked must fail cleanly.
	if _, err := svc.ListPatients(); !errors.Is(err, auth.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked, got %v", err)
	}

	// Init vault and capture printed recovery key.
	initRes, err := svc.InitVault("clave-maestra-sintetica-01!")
	if err != nil {
		t.Fatalf("InitVault: %v", err)
	}
	if !strings.HasPrefix(initRes.RecoveryKey, "AGE-SECRET-KEY-1") {
		t.Fatal("missing recovery key on InitVault")
	}
	if initRes.Status.State != string(auth.StateUnlocked) || initRes.Status.SchemaVersion != 1 || initRes.Status.HasProfessional {
		t.Fatalf("unexpected status after InitVault: %+v", initRes.Status)
	}

	// Empty lists must be non-nil slices (serialize as [] in JSON).
	emptyPatients, err := svc.ListPatients()
	if err != nil || emptyPatients == nil || len(emptyPatients) != 0 {
		t.Fatalf("expected empty non-nil patients slice, got %v (err=%v)", emptyPatients, err)
	}

	// Register professional owner.
	if _, err := svc.GetProfessional(); !errors.Is(err, clinical.ErrProfessionalNotFound) {
		t.Fatalf("expected ErrProfessionalNotFound, got %v", err)
	}
	prof, err := svc.CreateProfessional(CreateProfessionalInput{
		FullName:            syntheticProfName,
		ProfessionalLicense: syntheticProfLicense,
	})
	if err != nil {
		t.Fatalf("CreateProfessional: %v", err)
	}

	// Update owner profile and verify persistence.
	updatedProf, err := svc.UpdateProfessional(CreateProfessionalInput{
		FullName:            "Profesional Prueba Editado",
		ProfessionalLicense: "00000002",
	})
	if err != nil {
		t.Fatalf("UpdateProfessional: %v", err)
	}
	if updatedProf.ID != prof.ID || updatedProf.ProfessionalLicense != "00000002" {
		t.Fatalf("unexpected updated professional: %+v", updatedProf)
	}

	// Create patient and draft note.
	patient, err := svc.CreatePatient(CreatePatientInput{
		FullName:  syntheticPatientName,
		CURP:      syntheticCURP,
		BirthDate: "1990-01-01",
	})
	if err != nil {
		t.Fatalf("CreatePatient: %v", err)
	}
	note, err := svc.CreateDraftNote(CreateDraftNoteInput{
		PatientID:      patient.ID,
		ProfessionalID: prof.ID,
		SessionAtUTC:   "2026-12-24T06:00:00Z",
		Content:        syntheticNoteContent,
		PlanUpdates:    "Plan sintetico de prueba.",
	})
	if err != nil {
		t.Fatalf("CreateDraftNote: %v", err)
	}
	if note.Status != "draft" {
		t.Fatalf("expected draft status, got %q", note.Status)
	}

	// Verify status reflects owner profile.
	if st := svc.GetStatus(); !st.HasProfessional {
		t.Fatal("expected HasProfessional=true after CreateProfessional")
	}

	// Verify duplicate professional error contains no PHI.
	if _, err := svc.CreateProfessional(CreateProfessionalInput{
		FullName:            syntheticPatientName,
		ProfessionalLicense: "99999999",
	}); err == nil {
		t.Fatal("expected error creating second professional")
	} else {
		assertNoPHI(t, err.Error(), syntheticPatientName, syntheticCURP, syntheticNoteContent)
	}

	// Create encrypted backup.
	bkRes, err := svc.CreateBackup(backupDir)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	assertNoPHI(t, bkRes.BackupPath, syntheticPatientName, syntheticCURP, syntheticNoteContent)
	assertNoPHI(t, bkRes.ManifestPath, syntheticPatientName, syntheticCURP, syntheticNoteContent)

	// Lock origin vault cleanly before restore.
	if err := svc.Lock(); err != nil {
		t.Fatalf("Lock origin: %v", err)
	}
	if st := svc.GetStatus(); st.State != string(auth.StateLocked) {
		t.Fatalf("expected locked state, got %+v", st)
	}

	// Restore backup into clean directory while origin service is locked.
	restoredRes, err := svc.RestoreBackup(RestoreRequest{
		BackupPath:     bkRes.BackupPath,
		ManifestPath:   bkRes.ManifestPath,
		RecoveryKey:    initRes.RecoveryKey,
		TargetVaultDir: restoreDir,
		NewPassword:    "clave-restaurada-sintetica-02!",
	})
	if err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	if restoredRes.SchemaVersion != 1 {
		t.Fatalf("expected restored schema version 1, got %d", restoredRes.SchemaVersion)
	}

	// Open restored vault through a fresh Manager + Service and verify data integrity.
	restoreMgr, err := auth.NewManager(restoreDir, testArgon2Params())
	if err != nil {
		t.Fatalf("NewManager (restore): %v", err)
	}
	restoreSvc, err := NewService(restoreMgr, "0.1.0-test", testArgon2Params())
	if err != nil {
		t.Fatalf("NewService (restore): %v", err)
	}
	defer restoreSvc.Lock()

	if _, err := restoreSvc.UnlockWithPassword("clave-restaurada-sintetica-02!"); err != nil {
		t.Fatalf("UnlockWithPassword (restore): %v", err)
	}

	gotPatients, err := restoreSvc.ListPatients()
	if err != nil || len(gotPatients) != 1 || gotPatients[0].Folio != patient.Folio {
		t.Fatalf("unexpected restored patients: %+v (err=%v)", gotPatients, err)
	}
	gotNotes, err := restoreSvc.ListNotesByPatient(gotPatients[0].ID)
	if err != nil || len(gotNotes) != 1 || gotNotes[0].Content != syntheticNoteContent {
		t.Fatalf("unexpected restored notes: %+v (err=%v)", gotNotes, err)
	}
}

// TestREQ_BKP_001_OriginalRecoveryKeyRestoresBackupAfterOneRestore (case C-02) reproduces
// and guards against the P0 bug where restoring generated a brand-new age identity that was
// never shown to the user, making subsequent backups permanently unrecoverable with the printed key.
func TestREQ_BKP_001_OriginalRecoveryKeyRestoresBackupAfterOneRestore(t *testing.T) {
	originDir := t.TempDir()
	backup1Dir := t.TempDir()
	restore1Dir := t.TempDir()
	backup2Dir := t.TempDir()
	restore2Dir := t.TempDir()

	originMgr, err := auth.NewManager(originDir, testArgon2Params())
	if err != nil {
		t.Fatalf("NewManager (origin): %v", err)
	}
	originSvc, err := NewService(originMgr, "0.1.0-test", testArgon2Params())
	if err != nil {
		t.Fatalf("NewService (origin): %v", err)
	}

	initRes, err := originSvc.InitVault("clave-origen-01!")
	if err != nil {
		t.Fatalf("InitVault: %v", err)
	}
	originalRecoveryKey := initRes.RecoveryKey

	prof, err := originSvc.CreateProfessional(CreateProfessionalInput{
		FullName:            "Profesional Prueba 01",
		ProfessionalLicense: "00000001",
	})
	if err != nil {
		t.Fatalf("CreateProfessional: %v", err)
	}
	p1, err := originSvc.CreatePatient(CreatePatientInput{
		FullName:  "Paciente Prueba 01",
		CURP:      "XXXX010101HXXXXX01",
		BirthDate: "1990-01-01",
	})
	if err != nil {
		t.Fatalf("CreatePatient 1: %v", err)
	}

	bk1, err := originSvc.CreateBackup(backup1Dir)
	if err != nil {
		t.Fatalf("CreateBackup #1: %v", err)
	}
	if err := originSvc.Lock(); err != nil {
		t.Fatalf("Lock origin: %v", err)
	}

	// Restore #1 using the original printed recovery key.
	if _, err := originSvc.RestoreBackup(RestoreRequest{
		BackupPath:     bk1.BackupPath,
		ManifestPath:   bk1.ManifestPath,
		RecoveryKey:    originalRecoveryKey,
		TargetVaultDir: restore1Dir,
		NewPassword:    "clave-restaurada-02!",
	}); err != nil {
		t.Fatalf("RestoreBackup #1: %v", err)
	}

	// Open restored vault #1, add a second note, and take backup #2.
	r1Mgr, err := auth.NewManager(restore1Dir, testArgon2Params())
	if err != nil {
		t.Fatalf("NewManager (restore1): %v", err)
	}
	r1Svc, err := NewService(r1Mgr, "0.1.0-test", testArgon2Params())
	if err != nil {
		t.Fatalf("NewService (restore1): %v", err)
	}
	if _, err := r1Svc.UnlockWithPassword("clave-restaurada-02!"); err != nil {
		t.Fatalf("UnlockWithPassword (restore1): %v", err)
	}
	if err := r1Svc.Lock(); err != nil {
		t.Fatalf("Lock (restore1): %v", err)
	}
	if _, err := r1Svc.UnlockWithRecoveryKey(originalRecoveryKey); err != nil {
		t.Fatalf("UnlockWithRecoveryKey (restore1): %v", err)
	}
	const secondNoteContent = "Segunda nota creada despues de restaurar."
	if _, err := r1Svc.CreateDraftNote(CreateDraftNoteInput{
		PatientID:      p1.ID,
		ProfessionalID: prof.ID,
		SessionAtUTC:   "2026-12-24T19:00:00Z",
		Content:        secondNoteContent,
		PlanUpdates:    "Plan sintetico 2.",
	}); err != nil {
		t.Fatalf("CreateDraftNote after restore: %v", err)
	}

	bk2, err := r1Svc.CreateBackup(backup2Dir)
	if err != nil {
		t.Fatalf("CreateBackup #2: %v", err)
	}
	if err := r1Svc.Lock(); err != nil {
		t.Fatalf("Lock restore1: %v", err)
	}

	// Backup #2 MUST be decryptable and restorable using the ORIGINAL printed recovery key.
	if _, err := r1Svc.RestoreBackup(RestoreRequest{
		BackupPath:     bk2.BackupPath,
		ManifestPath:   bk2.ManifestPath,
		RecoveryKey:    originalRecoveryKey,
		TargetVaultDir: restore2Dir,
		NewPassword:    "clave-restaurada-03!",
	}); err != nil {
		t.Fatalf("RestoreBackup #2 with ORIGINAL recovery key failed: %v", err)
	}

	r2Mgr, err := auth.NewManager(restore2Dir, testArgon2Params())
	if err != nil {
		t.Fatalf("NewManager (restore2): %v", err)
	}
	r2Svc, err := NewService(r2Mgr, "0.1.0-test", testArgon2Params())
	if err != nil {
		t.Fatalf("NewService (restore2): %v", err)
	}
	defer r2Svc.Lock()

	if _, err := r2Svc.UnlockWithPassword("clave-restaurada-03!"); err != nil {
		t.Fatalf("UnlockWithPassword (restore2): %v", err)
	}
	notes, err := r2Svc.ListNotesByPatient(p1.ID)
	if err != nil || len(notes) != 1 || notes[0].Content != secondNoteContent {
		t.Fatalf("unexpected notes in restore2: %+v (err=%v)", notes, err)
	}
	if err := r2Svc.Lock(); err != nil {
		t.Fatalf("Lock (restore2): %v", err)
	}
	if _, err := r2Svc.UnlockWithRecoveryKey(originalRecoveryKey); err != nil {
		t.Fatalf("UnlockWithRecoveryKey (restore2): %v", err)
	}
}

func TestSwitchVaultDirPersistsAndAllowsManifestlessRestore(t *testing.T) {
	settingsPath := t.TempDir() + "/settings.json"
	originDir := t.TempDir()
	backupDir := t.TempDir()
	restoreDir := t.TempDir()

	mgr, err := auth.NewManager(originDir, testArgon2Params())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	svc, err := NewService(mgr, "0.1.0-test", testArgon2Params())
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	svc.SetSettingsPath(settingsPath)

	initRes, err := svc.InitVault("clave-origen-01!")
	if err != nil {
		t.Fatalf("InitVault: %v", err)
	}
	bk, err := svc.CreateBackup(backupDir)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}

	res, err := svc.RestoreBackup(RestoreRequest{
		BackupPath:           bk.BackupPath,
		ManifestPath:         "",
		RecoveryKey:          initRes.RecoveryKey,
		TargetVaultDir:       restoreDir,
		NewPassword:          "clave-restaurada-02!",
		AllowMissingManifest: true,
	})
	if err != nil {
		t.Fatalf("RestoreBackup without manifest: %v", err)
	}
	if res.ManifestVerified || len(res.Warnings) == 0 {
		t.Fatalf("expected warning and ManifestVerified=false, got %+v", res)
	}

	st, err := svc.SwitchVaultDir(restoreDir)
	if err != nil {
		t.Fatalf("SwitchVaultDir: %v", err)
	}
	if st.VaultDir != restoreDir || st.State != string(auth.StateLocked) {
		t.Fatalf("unexpected status after SwitchVaultDir: %+v", st)
	}

	loaded, err := auth.LoadSettings(settingsPath)
	if err != nil || loaded.ActiveVaultDir != restoreDir {
		t.Fatalf("expected persisted active_vault_dir=%q, got %+v (err=%v)", restoreDir, loaded, err)
	}
}

func assertNoPHI(t *testing.T, s string, forbidden ...string) {
	t.Helper()
	for _, token := range forbidden {
		if strings.Contains(s, token) {
			t.Fatalf("PHI leak detected in %q", s)
		}
	}
}
