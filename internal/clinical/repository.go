package clinical

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"edda-expediente/internal/db"

	"github.com/ncruces/go-sqlite3"
)

var (
	// ErrProfessionalAlreadyExists is returned when attempting to register a second professional owner (ADR-0004).
	ErrProfessionalAlreadyExists = errors.New("clinical: a professional owner already exists in this vault")
	// ErrProfessionalNotFound is returned when no professional owner has been registered yet.
	ErrProfessionalNotFound = errors.New("clinical: professional owner not found")
	// ErrPatientNotFound is returned when a patient ULID does not exist.
	ErrPatientNotFound = errors.New("clinical: patient not found")
)

// Professional represents the single vault owner profile (ADR-0004).
type Professional struct {
	ID                  string `json:"id"`
	FullName            string `json:"full_name"`
	ProfessionalLicense string `json:"professional_license"`
	CreatedAt           string `json:"created_at"`
	UpdatedAt           string `json:"updated_at"`
}

// Patient represents a minimal clinical record header for Hito 0.
type Patient struct {
	ID        string `json:"id"`
	Folio     string `json:"folio"`
	FullName  string `json:"full_name"`
	CURP      string `json:"curp,omitempty"`
	BirthDate string `json:"birth_date,omitempty"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// EvolutionNote represents a clinical session note.
// Per ADR-0003, Hito 0 only creates and reads draft notes; closing/signing and addenda
// are enabled in subsequent milestones alongside immutability workflows.
type EvolutionNote struct {
	ID             string `json:"id"`
	PatientID      string `json:"patient_id"`
	ProfessionalID string `json:"professional_id"`
	SessionAt      string `json:"session_at"`
	Status         string `json:"status"`
	Content        string `json:"content"`
	PlanUpdates    string `json:"plan_updates,omitempty"`
	CreatedAt      string `json:"created_at"`
}

// Repository provides Hito 0 persistence operations over an open encrypted Vault.
// Error strings intentionally never contain PHI.
type Repository struct {
	vault *db.Vault
}

// NewRepository constructs a Repository bound to an open Vault.
func NewRepository(vault *db.Vault) *Repository {
	return &Repository{vault: vault}
}

// CreateProfessional inserts the single vault owner professional profile (ADR-0004).
func (r *Repository) CreateProfessional(fullName, license string) (*Professional, error) {
	trimmedName := strings.TrimSpace(fullName)
	trimmedLicense := strings.TrimSpace(license)
	if trimmedName == "" || trimmedLicense == "" {
		return nil, errors.New("clinical: professional full name and license are required")
	}

	now := time.Now().UTC()
	id, err := NewULID(now)
	if err != nil {
		return nil, err
	}
	ts := now.Format(time.RFC3339)

	err = r.vault.WithTx(func(conn *sqlite3.Conn) error {
		checkStmt, _, err := conn.Prepare(`SELECT COUNT(*) FROM professionals;`)
		if err != nil {
			return fmt.Errorf("clinical: prepare professional count: %w", err)
		}
		if !checkStmt.Step() {
			stepErr := checkStmt.Err()
			_ = checkStmt.Close()
			return fmt.Errorf("clinical: count professionals: %w", stepErr)
		}
		count := checkStmt.ColumnInt(0)
		if err := checkStmt.Close(); err != nil {
			return fmt.Errorf("clinical: close professional count: %w", err)
		}
		if count >= 1 {
			return ErrProfessionalAlreadyExists
		}

		stmt, _, err := conn.Prepare(
			`INSERT INTO professionals (id, full_name, professional_license, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?);`,
		)
		if err != nil {
			return fmt.Errorf("clinical: prepare insert professional: %w", err)
		}
		defer stmt.Close()

		if err := stmt.BindText(1, id); err != nil {
			return fmt.Errorf("clinical: bind professional id: %w", err)
		}
		if err := stmt.BindText(2, trimmedName); err != nil {
			return fmt.Errorf("clinical: bind professional name: %w", err)
		}
		if err := stmt.BindText(3, trimmedLicense); err != nil {
			return fmt.Errorf("clinical: bind professional license: %w", err)
		}
		if err := stmt.BindText(4, ts); err != nil {
			return fmt.Errorf("clinical: bind professional created_at: %w", err)
		}
		if err := stmt.BindText(5, ts); err != nil {
			return fmt.Errorf("clinical: bind professional updated_at: %w", err)
		}
		if err := stmt.Exec(); err != nil {
			return fmt.Errorf("clinical: insert professional: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &Professional{
		ID:                  id,
		FullName:            trimmedName,
		ProfessionalLicense: trimmedLicense,
		CreatedAt:           ts,
		UpdatedAt:           ts,
	}, nil
}

// GetProfessional returns the single vault owner profile, or ErrProfessionalNotFound if unset.
func (r *Repository) GetProfessional() (*Professional, error) {
	var p *Professional
	err := r.vault.WithConn(func(conn *sqlite3.Conn) error {
		stmt, _, err := conn.Prepare(
			`SELECT id, full_name, professional_license, created_at, updated_at
			 FROM professionals
			 ORDER BY created_at ASC
			 LIMIT 1;`,
		)
		if err != nil {
			return fmt.Errorf("clinical: prepare get professional: %w", err)
		}
		defer stmt.Close()

		if !stmt.Step() {
			if err := stmt.Err(); err != nil {
				return fmt.Errorf("clinical: step get professional: %w", err)
			}
			return ErrProfessionalNotFound
		}

		p = &Professional{
			ID:                  stmt.ColumnText(0),
			FullName:            stmt.ColumnText(1),
			ProfessionalLicense: stmt.ColumnText(2),
			CreatedAt:           stmt.ColumnText(3),
			UpdatedAt:           stmt.ColumnText(4),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// UpdateProfessional updates the single vault owner profile (name and license).
// Existing closed notes and addenda preserve their own frozen signer snapshots.
func (r *Repository) UpdateProfessional(fullName, license string) (*Professional, error) {
	trimmedName := strings.TrimSpace(fullName)
	trimmedLicense := strings.TrimSpace(license)
	if trimmedName == "" || trimmedLicense == "" {
		return nil, errors.New("clinical: professional full name and license are required")
	}

	ts := time.Now().UTC().Format(time.RFC3339)
	var updated *Professional
	err := r.vault.WithTx(func(conn *sqlite3.Conn) error {
		readStmt, _, err := conn.Prepare(
			`SELECT id, created_at FROM professionals ORDER BY created_at ASC LIMIT 1;`,
		)
		if err != nil {
			return fmt.Errorf("clinical: prepare read professional for update: %w", err)
		}
		if !readStmt.Step() {
			stepErr := readStmt.Err()
			_ = readStmt.Close()
			if stepErr != nil {
				return fmt.Errorf("clinical: read professional for update: %w", stepErr)
			}
			return ErrProfessionalNotFound
		}
		id := readStmt.ColumnText(0)
		createdAt := readStmt.ColumnText(1)
		if err := readStmt.Close(); err != nil {
			return fmt.Errorf("clinical: close read professional stmt: %w", err)
		}

		updStmt, _, err := conn.Prepare(
			`UPDATE professionals
			 SET full_name = ?, professional_license = ?, updated_at = ?
			 WHERE id = ?;`,
		)
		if err != nil {
			return fmt.Errorf("clinical: prepare update professional: %w", err)
		}
		defer updStmt.Close()

		if err := updStmt.BindText(1, trimmedName); err != nil {
			return fmt.Errorf("clinical: bind updated professional name: %w", err)
		}
		if err := updStmt.BindText(2, trimmedLicense); err != nil {
			return fmt.Errorf("clinical: bind updated professional license: %w", err)
		}
		if err := updStmt.BindText(3, ts); err != nil {
			return fmt.Errorf("clinical: bind updated professional timestamp: %w", err)
		}
		if err := updStmt.BindText(4, id); err != nil {
			return fmt.Errorf("clinical: bind updated professional id: %w", err)
		}
		if err := updStmt.Exec(); err != nil {
			return fmt.Errorf("clinical: update professional: %w", err)
		}

		updated = &Professional{
			ID:                  id,
			FullName:            trimmedName,
			ProfessionalLicense: trimmedLicense,
			CreatedAt:           createdAt,
			UpdatedAt:           ts,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// CreatePatient atomically allocates the next annual folio (EXP-YYYY-NNNN) and inserts a patient record.
func (r *Repository) CreatePatient(fullName, curp, birthDate string) (*Patient, error) {
	trimmedName := strings.TrimSpace(fullName)
	trimmedCURP := strings.TrimSpace(curp)
	trimmedBirthDate := strings.TrimSpace(birthDate)

	if trimmedName == "" {
		return nil, errors.New("clinical: patient full name is required")
	}
	if trimmedBirthDate != "" {
		if _, err := time.Parse("2006-01-02", trimmedBirthDate); err != nil {
			return nil, errors.New("clinical: invalid birth_date format (expected YYYY-MM-DD)")
		}
	}

	now := time.Now().UTC()
	id, err := NewULID(now)
	if err != nil {
		return nil, err
	}
	ts := now.Format(time.RFC3339)

	var folio string
	err = r.vault.WithTx(func(conn *sqlite3.Conn) error {
		var err error
		folio, err = nextFolioTx(conn, now.Year())
		if err != nil {
			return err
		}

		stmt, _, err := conn.Prepare(
			`INSERT INTO patients (id, folio, full_name, curp, birth_date, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?);`,
		)
		if err != nil {
			return fmt.Errorf("clinical: prepare insert patient: %w", err)
		}
		defer stmt.Close()

		if err := stmt.BindText(1, id); err != nil {
			return fmt.Errorf("clinical: bind patient id: %w", err)
		}
		if err := stmt.BindText(2, folio); err != nil {
			return fmt.Errorf("clinical: bind patient folio: %w", err)
		}
		if err := stmt.BindText(3, trimmedName); err != nil {
			return fmt.Errorf("clinical: bind patient full_name: %w", err)
		}
		if err := stmt.BindText(4, trimmedCURP); err != nil {
			return fmt.Errorf("clinical: bind patient curp: %w", err)
		}
		if err := stmt.BindText(5, trimmedBirthDate); err != nil {
			return fmt.Errorf("clinical: bind patient birth_date: %w", err)
		}
		if err := stmt.BindText(6, ts); err != nil {
			return fmt.Errorf("clinical: bind patient created_at: %w", err)
		}
		if err := stmt.BindText(7, ts); err != nil {
			return fmt.Errorf("clinical: bind patient updated_at: %w", err)
		}
		if err := stmt.Exec(); err != nil {
			return fmt.Errorf("clinical: insert patient: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &Patient{
		ID:        id,
		Folio:     folio,
		FullName:  trimmedName,
		CURP:      trimmedCURP,
		BirthDate: trimmedBirthDate,
		CreatedAt: ts,
		UpdatedAt: ts,
	}, nil
}

// GetPatientByID fetches a patient record by opaque ULID.
func (r *Repository) GetPatientByID(id string) (*Patient, error) {
	var p *Patient
	err := r.vault.WithConn(func(conn *sqlite3.Conn) error {
		stmt, _, err := conn.Prepare(
			`SELECT id, folio, full_name, COALESCE(curp, ''), COALESCE(birth_date, ''), created_at, updated_at
			 FROM patients WHERE id = ?;`,
		)
		if err != nil {
			return fmt.Errorf("clinical: prepare get patient: %w", err)
		}
		defer stmt.Close()

		if err := stmt.BindText(1, id); err != nil {
			return fmt.Errorf("clinical: bind patient id: %w", err)
		}
		if !stmt.Step() {
			if err := stmt.Err(); err != nil {
				return fmt.Errorf("clinical: step get patient: %w", err)
			}
			return ErrPatientNotFound
		}

		p = &Patient{
			ID:        stmt.ColumnText(0),
			Folio:     stmt.ColumnText(1),
			FullName:  stmt.ColumnText(2),
			CURP:      stmt.ColumnText(3),
			BirthDate: stmt.ColumnText(4),
			CreatedAt: stmt.ColumnText(5),
			UpdatedAt: stmt.ColumnText(6),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// ListPatients returns all patients ordered by creation time descending (folio descending as tie-breaker).
func (r *Repository) ListPatients() ([]Patient, error) {
	var patients []Patient
	err := r.vault.WithConn(func(conn *sqlite3.Conn) error {
		stmt, _, err := conn.Prepare(
			`SELECT id, folio, full_name, COALESCE(curp, ''), COALESCE(birth_date, ''), created_at, updated_at
			 FROM patients
			 ORDER BY created_at DESC, folio DESC;`,
		)
		if err != nil {
			return fmt.Errorf("clinical: prepare list patients: %w", err)
		}
		defer stmt.Close()

		for stmt.Step() {
			patients = append(patients, Patient{
				ID:        stmt.ColumnText(0),
				Folio:     stmt.ColumnText(1),
				FullName:  stmt.ColumnText(2),
				CURP:      stmt.ColumnText(3),
				BirthDate: stmt.ColumnText(4),
				CreatedAt: stmt.ColumnText(5),
				UpdatedAt: stmt.ColumnText(6),
			})
		}
		if err := stmt.Err(); err != nil {
			return fmt.Errorf("clinical: iterate patients: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return patients, nil
}

// CreateDraftNote inserts a new evolution note strictly in 'draft' status (ADR-0003).
// sessionAtUTC must be empty (defaults to current UTC time) or a valid RFC 3339 timestamp,
// which is normalized to canonical UTC (Z) before persisting so chronological ordering holds.
func (r *Repository) CreateDraftNote(patientID, professionalID, sessionAtUTC, content, planUpdates string) (*EvolutionNote, error) {
	if patientID == "" || professionalID == "" {
		return nil, errors.New("clinical: patient_id and professional_id are required")
	}
	if strings.TrimSpace(content) == "" {
		return nil, errors.New("clinical: note content is required")
	}

	now := time.Now().UTC()
	normalizedSessionAt, err := normalizeSessionAtUTC(sessionAtUTC, now)
	if err != nil {
		return nil, err
	}

	id, err := NewULID(now)
	if err != nil {
		return nil, err
	}
	ts := now.Format(time.RFC3339)

	err = r.vault.WithTx(func(conn *sqlite3.Conn) error {
		stmt, _, err := conn.Prepare(
			`INSERT INTO evolution_notes
			 (id, patient_id, professional_id, session_at, status, content, plan_updates, created_at)
			 VALUES (?, ?, ?, ?, 'draft', ?, ?, ?);`,
		)
		if err != nil {
			return fmt.Errorf("clinical: prepare insert draft note: %w", err)
		}
		defer stmt.Close()

		if err := stmt.BindText(1, id); err != nil {
			return fmt.Errorf("clinical: bind note id: %w", err)
		}
		if err := stmt.BindText(2, patientID); err != nil {
			return fmt.Errorf("clinical: bind note patient_id: %w", err)
		}
		if err := stmt.BindText(3, professionalID); err != nil {
			return fmt.Errorf("clinical: bind note professional_id: %w", err)
		}
		if err := stmt.BindText(4, normalizedSessionAt); err != nil {
			return fmt.Errorf("clinical: bind note session_at: %w", err)
		}
		if err := stmt.BindText(5, content); err != nil {
			return fmt.Errorf("clinical: bind note content: %w", err)
		}
		if err := stmt.BindText(6, planUpdates); err != nil {
			return fmt.Errorf("clinical: bind note plan_updates: %w", err)
		}
		if err := stmt.BindText(7, ts); err != nil {
			return fmt.Errorf("clinical: bind note created_at: %w", err)
		}
		if err := stmt.Exec(); err != nil {
			return fmt.Errorf("clinical: insert draft note: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &EvolutionNote{
		ID:             id,
		PatientID:      patientID,
		ProfessionalID: professionalID,
		SessionAt:      normalizedSessionAt,
		Status:         "draft",
		Content:        content,
		PlanUpdates:    planUpdates,
		CreatedAt:      ts,
	}, nil
}

// ListNotesByPatient returns all evolution notes for a patient ordered chronologically.
func (r *Repository) ListNotesByPatient(patientID string) ([]EvolutionNote, error) {
	var notes []EvolutionNote
	err := r.vault.WithConn(func(conn *sqlite3.Conn) error {
		stmt, _, err := conn.Prepare(
			`SELECT id, patient_id, professional_id, session_at, status, content, COALESCE(plan_updates, ''), created_at
			 FROM evolution_notes
			 WHERE patient_id = ?
			 ORDER BY session_at ASC, created_at ASC;`,
		)
		if err != nil {
			return fmt.Errorf("clinical: prepare list notes: %w", err)
		}
		defer stmt.Close()

		if err := stmt.BindText(1, patientID); err != nil {
			return fmt.Errorf("clinical: bind patient_id: %w", err)
		}

		for stmt.Step() {
			notes = append(notes, EvolutionNote{
				ID:             stmt.ColumnText(0),
				PatientID:      stmt.ColumnText(1),
				ProfessionalID: stmt.ColumnText(2),
				SessionAt:      stmt.ColumnText(3),
				Status:         stmt.ColumnText(4),
				Content:        stmt.ColumnText(5),
				PlanUpdates:    stmt.ColumnText(6),
				CreatedAt:      stmt.ColumnText(7),
			})
		}
		if err := stmt.Err(); err != nil {
			return fmt.Errorf("clinical: iterate notes: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return notes, nil
}

func normalizeSessionAtUTC(raw string, fallback time.Time) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback.UTC().Format(time.RFC3339), nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, trimmed)
	if err != nil {
		return "", errors.New("clinical: invalid session_at timestamp (expected RFC 3339)")
	}
	return parsed.UTC().Format(time.RFC3339), nil
}

func nextFolioTx(conn *sqlite3.Conn, year int) (string, error) {
	stmt, _, err := conn.Prepare(
		`INSERT INTO folio_sequences (year, last_seq) VALUES (?, 1)
		 ON CONFLICT(year) DO UPDATE SET last_seq = last_seq + 1
		 RETURNING last_seq;`,
	)
	if err != nil {
		return "", fmt.Errorf("clinical: prepare folio sequence: %w", err)
	}
	defer stmt.Close()

	if err := stmt.BindInt(1, year); err != nil {
		return "", fmt.Errorf("clinical: bind folio year: %w", err)
	}
	if !stmt.Step() {
		return "", fmt.Errorf("clinical: allocate folio sequence: %w", stmt.Err())
	}
	seq := stmt.ColumnInt(0)
	return fmt.Sprintf("EXP-%04d-%04d", year, seq), nil
}
