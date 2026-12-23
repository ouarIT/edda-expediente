-- 0001_initial_schema.sql
-- Esquema base de Edda (edda-expediente).
-- Todas las fechas/horas se almacenan en RFC 3339 UTC.
-- Referencias: CONVENTIONS.md, ADR-0003, ADR-0004, ADR-0005.

PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at TEXT NOT NULL
);

-- Profesional titular unico por boveda (ADR-0004). Sin users/roles/credenciales.
CREATE TABLE IF NOT EXISTS professionals (
    id TEXT PRIMARY KEY,
    full_name TEXT NOT NULL,
    professional_license TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

-- Secuencia monotonica de folios por anio (EXP-YYYY-NNNN).
CREATE TABLE IF NOT EXISTS folio_sequences (
    year INTEGER PRIMARY KEY CHECK (year >= 2000 AND year <= 9999),
    last_seq INTEGER NOT NULL CHECK (last_seq >= 1)
);

CREATE TABLE IF NOT EXISTS patients (
    id TEXT PRIMARY KEY,
    folio TEXT NOT NULL UNIQUE,
    full_name TEXT NOT NULL,
    curp TEXT,
    birth_date TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS clinical_histories (
    id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL UNIQUE REFERENCES patients(id) ON DELETE RESTRICT,
    professional_id TEXT NOT NULL REFERENCES professionals(id) ON DELETE RESTRICT,
    reason_for_consultation TEXT NOT NULL,
    hereditary_history TEXT,
    pathological_history TEXT,
    non_pathological_history TEXT,
    evaluation_summary TEXT,
    diagnosis_cie10 TEXT,
    prognosis TEXT,
    therapeutic_plan TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS evolution_notes (
    id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL REFERENCES patients(id) ON DELETE RESTRICT,
    professional_id TEXT NOT NULL REFERENCES professionals(id) ON DELETE RESTRICT,
    session_at TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('draft', 'closed')),
    content TEXT NOT NULL,
    plan_updates TEXT,
    signer_full_name TEXT,
    signer_license TEXT,
    created_at TEXT NOT NULL,
    closed_at TEXT,
    CHECK (
        (status = 'draft' AND closed_at IS NULL)
        OR (status = 'closed' AND closed_at IS NOT NULL AND signer_full_name IS NOT NULL AND signer_license IS NOT NULL)
    )
);

CREATE TABLE IF NOT EXISTS note_addenda (
    id TEXT PRIMARY KEY,
    evolution_note_id TEXT NOT NULL REFERENCES evolution_notes(id) ON DELETE RESTRICT,
    professional_id TEXT NOT NULL REFERENCES professionals(id) ON DELETE RESTRICT,
    reason TEXT NOT NULL,
    content TEXT NOT NULL,
    signer_full_name TEXT NOT NULL,
    signer_license TEXT NOT NULL,
    created_at TEXT NOT NULL
);

-- Metadatos de consentimientos firmados en papel; sin BLOBs en SQLite (ADR-0005).
CREATE TABLE IF NOT EXISTS informed_consents (
    id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL REFERENCES patients(id) ON DELETE RESTRICT,
    professional_id TEXT NOT NULL REFERENCES professionals(id) ON DELETE RESTRICT,
    document_type TEXT NOT NULL CHECK (document_type IN ('informed_consent', 'privacy_notice')),
    document_version TEXT NOT NULL,
    signed_at TEXT NOT NULL,
    physical_ref TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('signed', 'revoked', 'superseded')),
    created_at TEXT NOT NULL
);

-- Bitacora append-only; professional_id nullable para eventos de sistema previos al onboarding.
CREATE TABLE IF NOT EXISTS audit_events (
    id TEXT PRIMARY KEY,
    professional_id TEXT REFERENCES professionals(id) ON DELETE RESTRICT,
    actor_type TEXT NOT NULL CHECK (actor_type IN ('professional', 'system')),
    event_type TEXT NOT NULL,
    entity_type TEXT,
    entity_id TEXT,
    metadata_json TEXT,
    created_at TEXT NOT NULL,
    CHECK (
        (actor_type = 'system' AND professional_id IS NULL)
        OR (actor_type = 'professional' AND professional_id IS NOT NULL)
    )
);

CREATE TABLE IF NOT EXISTS backup_runs (
    id TEXT PRIMARY KEY,
    professional_id TEXT REFERENCES professionals(id) ON DELETE RESTRICT,
    actor_type TEXT NOT NULL CHECK (actor_type IN ('professional', 'system')),
    schema_version INTEGER NOT NULL,
    sha256 TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('succeeded', 'verified', 'failed')),
    created_at TEXT NOT NULL,
    CHECK (
        (actor_type = 'system' AND professional_id IS NULL)
        OR (actor_type = 'professional' AND professional_id IS NOT NULL)
    )
);

-- Invariante de un solo profesional titular por boveda (ADR-0004).
CREATE TRIGGER IF NOT EXISTS trg_professionals_single_owner
BEFORE INSERT ON professionals
WHEN (SELECT COUNT(*) FROM professionals) >= 1
BEGIN
    SELECT RAISE(ABORT, 'only one professional owner is allowed per vault');
END;

CREATE TRIGGER IF NOT EXISTS trg_professionals_no_delete
BEFORE DELETE ON professionals
BEGIN
    SELECT RAISE(ABORT, 'professional owner profile cannot be deleted');
END;

-- Triggers de inmutabilidad clinica y de auditoria (NOM-004 5.11 / NOM-024).
CREATE TRIGGER IF NOT EXISTS trg_evolution_notes_no_update_closed
BEFORE UPDATE ON evolution_notes
WHEN OLD.status = 'closed'
BEGIN
    SELECT RAISE(ABORT, 'closed evolution notes are immutable');
END;

CREATE TRIGGER IF NOT EXISTS trg_evolution_notes_no_delete_closed
BEFORE DELETE ON evolution_notes
WHEN OLD.status = 'closed'
BEGIN
    SELECT RAISE(ABORT, 'closed evolution notes cannot be deleted');
END;

CREATE TRIGGER IF NOT EXISTS trg_note_addenda_no_update
BEFORE UPDATE ON note_addenda
BEGIN
    SELECT RAISE(ABORT, 'note addenda are immutable');
END;

CREATE TRIGGER IF NOT EXISTS trg_note_addenda_no_delete
BEFORE DELETE ON note_addenda
BEGIN
    SELECT RAISE(ABORT, 'note addenda cannot be deleted');
END;

CREATE TRIGGER IF NOT EXISTS trg_audit_events_no_update
BEFORE UPDATE ON audit_events
BEGIN
    SELECT RAISE(ABORT, 'audit events are append-only');
END;

CREATE TRIGGER IF NOT EXISTS trg_audit_events_no_delete
BEFORE DELETE ON audit_events
BEGIN
    SELECT RAISE(ABORT, 'audit events are append-only');
END;

CREATE TRIGGER IF NOT EXISTS trg_backup_runs_no_update
BEFORE UPDATE ON backup_runs
BEGIN
    SELECT RAISE(ABORT, 'backup runs are append-only');
END;

CREATE TRIGGER IF NOT EXISTS trg_backup_runs_no_delete
BEFORE DELETE ON backup_runs
BEGIN
    SELECT RAISE(ABORT, 'backup runs are append-only');
END;

CREATE INDEX IF NOT EXISTS idx_evolution_notes_patient_session
    ON evolution_notes(patient_id, session_at);
CREATE INDEX IF NOT EXISTS idx_note_addenda_note_created
    ON note_addenda(evolution_note_id, created_at);
CREATE INDEX IF NOT EXISTS idx_informed_consents_patient_type
    ON informed_consents(patient_id, document_type);
CREATE INDEX IF NOT EXISTS idx_audit_events_created
    ON audit_events(created_at);
