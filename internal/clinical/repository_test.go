package clinical

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"edda-expediente/internal/crypto"
	"edda-expediente/internal/db"

	"github.com/ncruces/go-sqlite3"
)

func openTestVault(t *testing.T) *db.Vault {
	t.Helper()
	dir := t.TempDir()
	dek := bytes.Repeat([]byte{0x91}, crypto.DEKSize)
	v, err := db.CreateEncrypted(filepath.Join(dir, db.VaultFilename), dek)
	if err != nil {
		t.Fatalf("CreateEncrypted: %v", err)
	}
	t.Cleanup(func() { _ = v.Close() })
	if err := v.Migrate(); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return v
}

func TestSingleProfessionalInvariantAppAndTrigger(t *testing.T) {
	vault := openTestVault(t)
	repo := NewRepository(vault)

	if _, err := repo.GetProfessional(); !errors.Is(err, ErrProfessionalNotFound) {
		t.Fatalf("expected ErrProfessionalNotFound before creation, got %v", err)
	}
	if _, err := repo.CreateProfessional("", "00000001"); err == nil {
		t.Fatal("expected error for empty professional name")
	}

	prof, err := repo.CreateProfessional("Profesional Prueba 01", "00000001")
	if err != nil {
		t.Fatalf("CreateProfessional failed: %v", err)
	}
	if !IsValidULID(prof.ID) {
		t.Fatalf("expected valid ULID, got %q", prof.ID)
	}
	gotProf, err := repo.GetProfessional()
	if err != nil {
		t.Fatalf("GetProfessional failed: %v", err)
	}
	if gotProf.ID != prof.ID || gotProf.ProfessionalLicense != prof.ProfessionalLicense {
		t.Fatalf("GetProfessional mismatch: got %+v, want %+v", gotProf, prof)
	}

	// UpdateProfessional must update name and license while preserving the same ID and created_at.
	updatedProf, err := repo.UpdateProfessional("Profesional Prueba Actualizado", "00009999")
	if err != nil {
		t.Fatalf("UpdateProfessional failed: %v", err)
	}
	if updatedProf.ID != prof.ID || updatedProf.CreatedAt != prof.CreatedAt {
		t.Fatalf("UpdateProfessional unexpectedly changed ID/created_at: %+v vs %+v", updatedProf, prof)
	}
	if updatedProf.FullName != "Profesional Prueba Actualizado" || updatedProf.ProfessionalLicense != "00009999" {
		t.Fatalf("UpdateProfessional did not persist new values: %+v", updatedProf)
	}
	if _, err := repo.UpdateProfessional("", "00009999"); err == nil {
		t.Fatal("expected error when updating professional with empty name")
	}

	// Second call via Repository must fail with ErrProfessionalAlreadyExists.
	if _, err := repo.CreateProfessional("Profesional Prueba 02", "00000002"); !errors.Is(err, ErrProfessionalAlreadyExists) {
		t.Fatalf("expected ErrProfessionalAlreadyExists, got %v", err)
	}

	// Direct SQL INSERT bypassing Repository must be blocked by trg_professionals_single_owner.
	err = vault.WithConn(func(conn *sqlite3.Conn) error {
		return conn.Exec(`INSERT INTO professionals (id, full_name, professional_license, created_at, updated_at)
			VALUES ('01ARZ3NDEKTSV4RRFFQ69G5FAV', 'Direct SQL Prof', '00000003', '2026-12-23T18:00:00Z', '2026-12-23T18:00:00Z');`)
	})
	if err == nil || !strings.Contains(err.Error(), "only one professional owner") {
		t.Fatalf("expected single-owner trigger error, got %v", err)
	}

	// Direct SQL DELETE must be blocked by trg_professionals_no_delete.
	err = vault.WithConn(func(conn *sqlite3.Conn) error {
		return conn.Exec(fmt.Sprintf(`DELETE FROM professionals WHERE id = '%s';`, prof.ID))
	})
	if err == nil || !strings.Contains(err.Error(), "cannot be deleted") {
		t.Fatalf("expected no-delete trigger error on professionals, got %v", err)
	}
}

func TestPatientsFolioSequenceAndConcurrency(t *testing.T) {
	vault := openTestVault(t)
	repo := NewRepository(vault)

	if _, err := repo.CreatePatient("", "XXXX010101HXXXXX01", "1990-01-01"); err == nil {
		t.Fatal("expected error for empty patient name")
	}
	if _, err := repo.CreatePatient("Paciente Prueba 01", "XXXX010101HXXXXX01", "not-a-date"); err == nil {
		t.Fatal("expected error for invalid birth_date")
	}

	const n = 20
	var wg sync.WaitGroup
	folios := make(chan string, n)
	errs := make(chan error, n)

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			p, err := repo.CreatePatient(fmt.Sprintf("Paciente Prueba %02d", idx+1), "XXXX010101HXXXXX01", "1990-01-01")
			if err != nil {
				errs <- err
				return
			}
			folios <- p.Folio
		}(i)
	}
	wg.Wait()
	close(folios)
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent CreatePatient failed: %v", err)
	}

	seen := make(map[string]bool)
	for f := range folios {
		if seen[f] {
			t.Fatalf("duplicate folio generated under concurrency: %s", f)
		}
		seen[f] = true
	}
	if len(seen) != n {
		t.Fatalf("expected %d unique folios, got %d", n, len(seen))
	}

	listed, err := repo.ListPatients()
	if err != nil {
		t.Fatalf("ListPatients failed: %v", err)
	}
	if len(listed) != n {
		t.Fatalf("ListPatients returned %d patients, want %d", len(listed), n)
	}

	// Non-existent patient must return ErrPatientNotFound without leaking anything.
	if _, err := repo.GetPatientByID("01ARZ3NDEKTSV4RRFFQ69G5FAV"); !errors.Is(err, ErrPatientNotFound) {
		t.Fatalf("expected ErrPatientNotFound, got %v", err)
	}
}

func TestDraftNoteValidationAndUTCNormalization(t *testing.T) {
	vault := openTestVault(t)
	repo := NewRepository(vault)

	prof, err := repo.CreateProfessional("Profesional Prueba 01", "00000001")
	if err != nil {
		t.Fatalf("CreateProfessional: %v", err)
	}
	patient, err := repo.CreatePatient("Paciente Prueba 01", "XXXX010101HXXXXX01", "1990-01-01")
	if err != nil {
		t.Fatalf("CreatePatient: %v", err)
	}

	// Reject malformed session_at timestamp.
	if _, err := repo.CreateDraftNote(patient.ID, prof.ID, "23/12/2026 12:00", "Contenido ficticio", ""); err == nil {
		t.Fatal("expected error for non-RFC3339 session_at")
	}

	// Normalize offset timestamp (-06:00) to canonical UTC (Z) and preserve chronological sort order.
	nLater, err := repo.CreateDraftNote(patient.ID, prof.ID, "2026-12-23T14:00:00-06:00", "Sesion 2 ficticia", "")
	if err != nil {
		t.Fatalf("CreateDraftNote nLater: %v", err)
	}
	if nLater.SessionAt != "2026-12-23T20:00:00Z" {
		t.Fatalf("expected normalized UTC 2026-12-23T20:00:00Z, got %s", nLater.SessionAt)
	}

	nEarlier, err := repo.CreateDraftNote(patient.ID, prof.ID, "2026-12-23T19:00:00Z", "Sesion 1 ficticia", "")
	if err != nil {
		t.Fatalf("CreateDraftNote nEarlier: %v", err)
	}

	notes, err := repo.ListNotesByPatient(patient.ID)
	if err != nil {
		t.Fatalf("ListNotesByPatient: %v", err)
	}
	if len(notes) != 2 || notes[0].ID != nEarlier.ID || notes[1].ID != nLater.ID {
		t.Fatalf("expected chronological order [%s, %s], got %+v", nEarlier.ID, nLater.ID, notes)
	}
}

// TestSchemaImmutabilityAndConstraintTriggers verifies the NOM-004 / NOM-024 database-level
// immutability and append-only triggers defined in migrations/0001_initial_schema.sql.
func TestSchemaImmutabilityAndConstraintTriggers(t *testing.T) {
	vault := openTestVault(t)
	repo := NewRepository(vault)

	prof, err := repo.CreateProfessional("Profesional Prueba 01", "00000001")
	if err != nil {
		t.Fatalf("CreateProfessional: %v", err)
	}
	patient, err := repo.CreatePatient("Paciente Prueba 01", "XXXX010101HXXXXX01", "1990-01-01")
	if err != nil {
		t.Fatalf("CreatePatient: %v", err)
	}
	draft, err := repo.CreateDraftNote(patient.ID, prof.ID, "2026-12-23T18:00:00Z", "Borrador inicial", "")
	if err != nil {
		t.Fatalf("CreateDraftNote: %v", err)
	}

	err = vault.WithConn(func(conn *sqlite3.Conn) error {
		// 1. Draft notes CAN be updated while still in 'draft' status.
		if err := conn.Exec(fmt.Sprintf(`UPDATE evolution_notes SET content = 'Borrador editado' WHERE id = '%s';`, draft.ID)); err != nil {
			return fmt.Errorf("expected draft update to succeed: %w", err)
		}

		// 2. Closing without signer snapshot MUST fail CHECK constraint.
		if err := conn.Exec(fmt.Sprintf(`UPDATE evolution_notes SET status = 'closed', closed_at = '2026-12-23T19:00:00Z' WHERE id = '%s';`, draft.ID)); err == nil {
			return errors.New("expected CHECK failure when closing without signer_full_name/signer_license")
		}

		// 3. Closing WITH complete signer snapshot succeeds.
		if err := conn.Exec(fmt.Sprintf(
			`UPDATE evolution_notes SET status = 'closed', closed_at = '2026-12-23T19:00:00Z', signer_full_name = '%s', signer_license = '%s' WHERE id = '%s';`,
			prof.FullName, prof.ProfessionalLicense, draft.ID,
		)); err != nil {
			return fmt.Errorf("expected valid close to succeed: %w", err)
		}

		// 4. Closed evolution_notes CANNOT be updated or deleted (NOM-004 5.11).
		if err := conn.Exec(fmt.Sprintf(`UPDATE evolution_notes SET content = 'Alterado' WHERE id = '%s';`, draft.ID)); err == nil || !strings.Contains(err.Error(), "immutable") {
			return fmt.Errorf("expected closed note UPDATE trigger abort, got %v", err)
		}
		if err := conn.Exec(fmt.Sprintf(`DELETE FROM evolution_notes WHERE id = '%s';`, draft.ID)); err == nil || !strings.Contains(err.Error(), "cannot be deleted") {
			return fmt.Errorf("expected closed note DELETE trigger abort, got %v", err)
		}

		// 5. note_addenda are immutable (no UPDATE, no DELETE).
		if err := conn.Exec(fmt.Sprintf(
			`INSERT INTO note_addenda (id, evolution_note_id, professional_id, reason, content, signer_full_name, signer_license, created_at)
			 VALUES ('01ARZ3NDEKTSV4RRFFQ69G5FA1', '%s', '%s', 'Aclaracion ficticia', 'Adenda ficticia', '%s', '%s', '2026-12-23T19:10:00Z');`,
			draft.ID, prof.ID, prof.FullName, prof.ProfessionalLicense,
		)); err != nil {
			return fmt.Errorf("insert addendum failed: %w", err)
		}
		if err := conn.Exec(`UPDATE note_addenda SET content = 'Alterado' WHERE id = '01ARZ3NDEKTSV4RRFFQ69G5FA1';`); err == nil || !strings.Contains(err.Error(), "immutable") {
			return fmt.Errorf("expected note_addenda UPDATE trigger abort, got %v", err)
		}
		if err := conn.Exec(`DELETE FROM note_addenda WHERE id = '01ARZ3NDEKTSV4RRFFQ69G5FA1';`); err == nil || !strings.Contains(err.Error(), "cannot be deleted") {
			return fmt.Errorf("expected note_addenda DELETE trigger abort, got %v", err)
		}

		// 6. audit_events actor CHECK and append-only triggers.
		if err := conn.Exec(`INSERT INTO audit_events (id, professional_id, actor_type, event_type, created_at)
			VALUES ('01ARZ3NDEKTSV4RRFFQ69G5FA2', NULL, 'professional', 'vault_unlock', '2026-12-23T19:00:00Z');`); err == nil {
			return errors.New("expected CHECK failure for professional actor with NULL professional_id")
		}
		if err := conn.Exec(`INSERT INTO audit_events (id, professional_id, actor_type, event_type, created_at)
			VALUES ('01ARZ3NDEKTSV4RRFFQ69G5FA2', NULL, 'system', 'vault_init', '2026-12-23T19:00:00Z');`); err != nil {
			return fmt.Errorf("insert system audit_event failed: %w", err)
		}
		if err := conn.Exec(`UPDATE audit_events SET event_type = 'tampered' WHERE id = '01ARZ3NDEKTSV4RRFFQ69G5FA2';`); err == nil || !strings.Contains(err.Error(), "append-only") {
			return fmt.Errorf("expected audit_events UPDATE trigger abort, got %v", err)
		}
		if err := conn.Exec(`DELETE FROM audit_events WHERE id = '01ARZ3NDEKTSV4RRFFQ69G5FA2';`); err == nil || !strings.Contains(err.Error(), "append-only") {
			return fmt.Errorf("expected audit_events DELETE trigger abort, got %v", err)
		}

		// 7. backup_runs CHECK constraints and append-only triggers.
		if err := conn.Exec(`INSERT INTO backup_runs (id, professional_id, actor_type, schema_version, sha256, status, created_at)
			VALUES ('01ARZ3NDEKTSV4RRFFQ69G5FA3', NULL, 'system', 1, 'deadbeef', 'invalid_status', '2026-12-23T19:00:00Z');`); err == nil {
			return errors.New("expected CHECK failure for invalid backup_runs status")
		}
		if err := conn.Exec(`INSERT INTO backup_runs (id, professional_id, actor_type, schema_version, sha256, status, created_at)
			VALUES ('01ARZ3NDEKTSV4RRFFQ69G5FA3', NULL, 'system', 1, 'deadbeef', 'verified', '2026-12-23T19:00:00Z');`); err != nil {
			return fmt.Errorf("insert backup_runs failed: %w", err)
		}
		if err := conn.Exec(`UPDATE backup_runs SET status = 'failed' WHERE id = '01ARZ3NDEKTSV4RRFFQ69G5FA3';`); err == nil || !strings.Contains(err.Error(), "append-only") {
			return fmt.Errorf("expected backup_runs UPDATE trigger abort, got %v", err)
		}
		if err := conn.Exec(`DELETE FROM backup_runs WHERE id = '01ARZ3NDEKTSV4RRFFQ69G5FA3';`); err == nil || !strings.Contains(err.Error(), "append-only") {
			return fmt.Errorf("expected backup_runs DELETE trigger abort, got %v", err)
		}

		// 8. informed_consents CHECK constraints and ON DELETE RESTRICT on patients.
		if err := conn.Exec(fmt.Sprintf(
			`INSERT INTO informed_consents (id, patient_id, professional_id, document_type, document_version, signed_at, physical_ref, status, created_at)
			 VALUES ('01ARZ3NDEKTSV4RRFFQ69G5FA4', '%s', '%s', 'invalid_type', '1.0', '2026-12-23T19:00:00Z', 'Carpeta A', 'signed', '2026-12-23T19:00:00Z');`,
			patient.ID, prof.ID,
		)); err == nil {
			return errors.New("expected CHECK failure for invalid informed_consents document_type")
		}
		if err := conn.Exec(fmt.Sprintf(`DELETE FROM patients WHERE id = '%s';`, patient.ID)); err == nil {
			return errors.New("expected ON DELETE RESTRICT failure when deleting patient with notes")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
