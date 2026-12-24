// TypeScript interfaces mirroring internal/app/service.go and internal/clinical DTOs.
// Using plain interfaces (no runtime classes) to align with Wails v3 binding conventions.

export type VaultState = 'uninitialized' | 'incomplete' | 'locked' | 'unlocked';

export interface VaultStatus {
  state: VaultState;
  vault_dir: string;
  default_backup_dir: string;
  default_restore_dir: string;
  app_version: string;
  schema_version: number;
  has_professional: boolean;
}

export interface InitVaultResult {
  recovery_key: string;
  status: VaultStatus;
}

export interface Professional {
  id: string;
  full_name: string;
  professional_license: string;
  created_at: string;
  updated_at: string;
}

export interface CreateProfessionalInput {
  full_name: string;
  professional_license: string;
}

export interface Patient {
  id: string;
  folio: string;
  full_name: string;
  curp?: string;
  birth_date?: string;
  created_at: string;
  updated_at: string;
}

export interface CreatePatientInput {
  full_name: string;
  curp: string;
  birth_date: string;
}

export interface EvolutionNote {
  id: string;
  patient_id: string;
  professional_id: string;
  session_at: string;
  status: 'draft' | 'closed';
  content: string;
  plan_updates?: string;
  created_at: string;
}

export interface CreateDraftNoteInput {
  patient_id: string;
  professional_id: string;
  session_at_utc: string;
  content: string;
  plan_updates: string;
}

export interface BackupResult {
  backup_path: string;
  manifest_path: string;
  sha256: string;
  schema_version: number;
  created_at_utc: string;
}

export interface RestoreRequest {
  backup_path: string;
  manifest_path: string;
  recovery_key: string;
  target_vault_dir: string;
  new_password: string;
  allow_missing_manifest?: boolean;
}

export interface RestoreResult {
  target_vault_dir: string;
  schema_version: number;
  manifest_verified: boolean;
  filename_mismatch: boolean;
  warnings?: string[];
}
