package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"edda-expediente/internal/backup"
	"edda-expediente/internal/clinical"
	"edda-expediente/internal/crypto"
	"edda-expediente/internal/db"
)

// Version is overridden at build time via -ldflags "-X main.Version=...".
var Version = "0.1.0-dev"

func main() {
	selfCheck := flag.Bool("self-check", false, "ejecuta verificacion sintetica de ciclo completo (crear -> respaldar -> restaurar -> verificar)")
	flag.Parse()

	if *selfCheck {
		if err := runSelfCheck(os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "edda self-check failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// Hito 0 backend CLI entrypoint: Wails v3 desktop bootstrap and IPC bindings
	// are pending frontend lockfile/toolchain and Wails v3 integration.
	// Per AGENTS.md, never log PHI to stdout/stderr.
	fmt.Fprintf(os.Stdout, "Edda (edda-expediente) %s — nucleo backend Hito 0 (Wails v3 pendiente; no apto para datos reales)\n", Version)
}

// runSelfCheck executes an isolated full-cycle synthetic verification without writing PHI to stdout/stderr.
func runSelfCheck(out io.Writer) error {
	workDir, err := os.MkdirTemp("", "edda-self-check-*")
	if err != nil {
		return fmt.Errorf("create temp workspace: %w", err)
	}
	defer os.RemoveAll(workDir)

	originDir := filepath.Join(workDir, "origin")
	backupDir := filepath.Join(workDir, "backup")
	restoredDir := filepath.Join(workDir, "restored")

	params := crypto.Argon2Params{
		Time:      1,
		MemoryKiB: crypto.MinArgon2MemoryKiB,
		Threads:   1,
	}

	originKeys, err := crypto.InitVaultSlots(originDir, []byte("clave-verificacion-sintetica-01!"), params)
	if err != nil {
		return fmt.Errorf("init origin vault slots: %w", err)
	}
	defer originKeys.Zeroize()

	originVault, err := db.CreateEncrypted(filepath.Join(originDir, db.VaultFilename), originKeys.DEK)
	if err != nil {
		return fmt.Errorf("create origin vault: %w", err)
	}
	if err := originVault.Migrate(); err != nil {
		_ = originVault.Close()
		return fmt.Errorf("migrate origin vault: %w", err)
	}

	repo := clinical.NewRepository(originVault)
	prof, err := repo.CreateProfessional("Profesional Prueba 01", "00000000")
	if err != nil {
		_ = originVault.Close()
		return fmt.Errorf("create synthetic professional: %w", err)
	}
	patient, err := repo.CreatePatient("Paciente Prueba 01", "XXXX010101HXXXXX01", "1990-01-01")
	if err != nil {
		_ = originVault.Close()
		return fmt.Errorf("create synthetic patient: %w", err)
	}
	if _, err := repo.CreateDraftNote(
		patient.ID,
		prof.ID,
		"2026-12-23T18:00:00Z",
		"Nota borrador sintetica de verificacion tecnica.",
		"Plan sintetico de prueba.",
	); err != nil {
		_ = originVault.Close()
		return fmt.Errorf("create synthetic draft note: %w", err)
	}

	res, err := backup.CreateEncryptedBackup(originVault, originKeys, backupDir, Version)
	if err != nil {
		_ = originVault.Close()
		return fmt.Errorf("create encrypted backup: %w", err)
	}
	if err := originVault.Close(); err != nil {
		return fmt.Errorf("close origin vault: %w", err)
	}

	newPassword := []byte("clave-verificacion-sintetica-02!")
	restoredKeys, err := backup.RestoreToNewVault(
		res.BackupPath,
		res.ManifestPath,
		originKeys.AgePrivateKey,
		restoredDir,
		newPassword,
		params,
	)
	if err != nil {
		return fmt.Errorf("restore backup to clean dir: %w", err)
	}
	defer restoredKeys.Zeroize()

	unlocked, err := crypto.UnlockWithPassword(restoredDir, newPassword)
	if err != nil {
		return fmt.Errorf("unlock restored vault: %w", err)
	}
	defer unlocked.Zeroize()

	restoredVault, err := db.OpenEncrypted(filepath.Join(restoredDir, db.VaultFilename), unlocked.DEK)
	if err != nil {
		return fmt.Errorf("open restored vault: %w", err)
	}
	defer restoredVault.Close()

	if err := restoredVault.IntegrityCheck(); err != nil {
		return fmt.Errorf("integrity check on restored vault: %w", err)
	}

	restoredRepo := clinical.NewRepository(restoredVault)
	if _, err := restoredRepo.GetPatientByID(patient.ID); err != nil {
		return fmt.Errorf("verify restored patient: %w", err)
	}
	notes, err := restoredRepo.ListNotesByPatient(patient.ID)
	if err != nil || len(notes) != 1 {
		return fmt.Errorf("verify restored notes: count=%d err=%v", len(notes), err)
	}

	// Strictly PHI-free output.
	fmt.Fprintf(out, "edda self-check OK (version=%s schema=%d backup_sha256=%.12s...)\n",
		Version, res.Manifest.SchemaVersion, res.Manifest.SHA256)
	return nil
}
