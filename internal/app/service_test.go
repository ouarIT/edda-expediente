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

func assertNoPHI(t *testing.T, s string, forbidden ...string) {
	t.Helper()
	for _, token := range forbidden {
		if strings.Contains(s, token) {
			t.Fatalf("PHI leak detected in %q", s)
		}
	}
}
