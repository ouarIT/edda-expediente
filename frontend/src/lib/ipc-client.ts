import type {
  BackupResult,
  CreateDraftNoteInput,
  CreatePatientInput,
  CreateProfessionalInput,
  EvolutionNote,
  InitVaultResult,
  Patient,
  Professional,
  RestoreRequest,
  RestoreResult,
  VaultState,
  VaultStatus
} from './types';

// Typed contract mirroring internal/app.Service.
// In Paso 4, Wails v3 generated bindings plug into setBackend() without modifying UI views.
export interface EddaBackend {
  readonly isPreviewMode: boolean;
  getStatus(): Promise<VaultStatus>;
  initVault(masterPassword: string): Promise<InitVaultResult>;
  unlockWithPassword(masterPassword: string): Promise<VaultStatus>;
  unlockWithRecoveryKey(recoveryKey: string): Promise<VaultStatus>;
  changePassword(newPassword: string): Promise<void>;
  lock(): Promise<void>;
  switchVaultDir(targetDir: string): Promise<VaultStatus>;
  getProfessional(): Promise<Professional>;
  createProfessional(input: CreateProfessionalInput): Promise<Professional>;
  updateProfessional(input: CreateProfessionalInput): Promise<Professional>;
  listPatients(): Promise<Patient[]>;
  getPatient(id: string): Promise<Patient>;
  createPatient(input: CreatePatientInput): Promise<Patient>;
  listNotesByPatient(patientId: string): Promise<EvolutionNote[]>;
  createDraftNote(input: CreateDraftNoteInput): Promise<EvolutionNote>;
  createBackup(destDir: string): Promise<BackupResult>;
  restoreBackup(input: RestoreRequest): Promise<RestoreResult>;
  pickDirectory(title: string, defaultDir?: string): Promise<string | null>;
  pickBackupFile(title: string): Promise<string | null>;
  pickManifestFile(title: string): Promise<string | null>;
}

let activeBackend: EddaBackend | null = null;

export function setBackend(backend: EddaBackend): void {
  activeBackend = backend;
}

export function getBackend(): EddaBackend {
  if (!activeBackend) {
    activeBackend = createPreviewBackend();
  }
  return activeBackend;
}

function makePreviewId(prefix: string, seq: number): string {
  return `${prefix}-${String(seq).padStart(6, '0')}`;
}

// Ephemeral in-memory backend for standalone browser previews and unit tests.
// Never persists to localStorage/sessionStorage and never logs PHI.
export function createPreviewBackend(): EddaBackend {
  let vaultDir = '~/edda-vista-previa';
  let state: VaultState = 'uninitialized';
  let password = '';
  let recoveryKey = '';
  let professional: Professional | null = null;
  let seq = 0;
  const patients: Patient[] = [];
  const notes: EvolutionNote[] = [];

  const statusSnapshot = (): VaultStatus => ({
    state,
    vault_dir: vaultDir,
    default_backup_dir: '~/Documents/Respaldos Edda',
    default_restore_dir:
      state === 'uninitialized'
        ? vaultDir
        : `${vaultDir}-Restaurada-${new Date().toISOString().slice(0, 10).replace(/-/g, '')}`,
    app_version: '0.1.0-dev',
    schema_version: state === 'uninitialized' ? 0 : 1,
    has_professional: professional !== null
  });

  const requireUnlocked = () => {
    if (state !== 'unlocked') {
      throw new Error('La bóveda está bloqueada.');
    }
  };

  return {
    isPreviewMode: true,
    async getStatus() {
      return statusSnapshot();
    },
    async initVault(masterPassword: string) {
      if (state !== 'uninitialized') {
        throw new Error('La bóveda ya fue inicializada.');
      }
      if (!masterPassword) {
        throw new Error('La contraseña maestra no puede estar vacía.');
      }
      password = masterPassword;
      recoveryKey = 'AGE-SECRET-KEY-1PREVIEWONLY000000000000000000000000000000000000000000';
      state = 'unlocked';
      return {
        recovery_key: recoveryKey,
        status: statusSnapshot()
      };
    },
    async unlockWithPassword(masterPassword: string) {
      if (state !== 'locked') {
        throw new Error('No hay una bóveda bloqueada para desbloquear.');
      }
      if (masterPassword !== password) {
        throw new Error('Contraseña incorrecta.');
      }
      state = 'unlocked';
      return statusSnapshot();
    },
    async unlockWithRecoveryKey(key: string) {
      if (state !== 'locked') {
        throw new Error('No hay una bóveda bloqueada para desbloquear.');
      }
      if (key.trim() !== recoveryKey) {
        throw new Error('Llave de recuperación inválida.');
      }
      state = 'unlocked';
      return statusSnapshot();
    },
    async changePassword(newPassword: string) {
      requireUnlocked();
      if (!newPassword) {
        throw new Error('La nueva contraseña no puede estar vacía.');
      }
      password = newPassword;
    },
    async lock() {
      if (state === 'unlocked') {
        state = 'locked';
      }
    },
    async switchVaultDir(targetDir: string) {
      if (!targetDir.trim()) {
        throw new Error('La carpeta de bóveda es obligatoria.');
      }
      vaultDir = targetDir.trim();
      state = 'locked';
      return statusSnapshot();
    },
    async getProfessional() {
      requireUnlocked();
      if (!professional) {
        throw new Error('clinical: professional owner not found');
      }
      return professional;
    },
    async createProfessional(input: CreateProfessionalInput) {
      requireUnlocked();
      if (professional) {
        throw new Error('Ya existe un profesional titular en esta bóveda.');
      }
      const now = new Date().toISOString();
      seq += 1;
      professional = {
        id: makePreviewId('PROF', seq),
        full_name: input.full_name.trim(),
        professional_license: input.professional_license.trim(),
        created_at: now,
        updated_at: now
      };
      return professional;
    },
    async updateProfessional(input: CreateProfessionalInput) {
      requireUnlocked();
      if (!professional) {
        throw new Error('No hay un perfil de profesional registrado.');
      }
      const fullName = input.full_name.trim();
      const license = input.professional_license.trim();
      if (!fullName || !license) {
        throw new Error('El nombre completo y la cédula profesional son obligatorios.');
      }
      professional = {
        ...professional,
        full_name: fullName,
        professional_license: license,
        updated_at: new Date().toISOString()
      };
      return professional;
    },
    async listPatients() {
      requireUnlocked();
      return [...patients];
    },
    async getPatient(id: string) {
      requireUnlocked();
      const found = patients.find((p) => p.id === id);
      if (!found) {
        throw new Error('Paciente no encontrado.');
      }
      return found;
    },
    async createPatient(input: CreatePatientInput) {
      requireUnlocked();
      const now = new Date().toISOString();
      seq += 1;
      const year = new Date().getUTCFullYear();
      const patient: Patient = {
        id: makePreviewId('PAT', seq),
        folio: `EXP-${year}-${String(patients.length + 1).padStart(4, '0')}`,
        full_name: input.full_name.trim(),
        curp: input.curp.trim(),
        birth_date: input.birth_date.trim(),
        created_at: now,
        updated_at: now
      };
      patients.unshift(patient);
      return patient;
    },
    async listNotesByPatient(patientId: string) {
      requireUnlocked();
      return notes.filter((n) => n.patient_id === patientId);
    },
    async createDraftNote(input: CreateDraftNoteInput) {
      requireUnlocked();
      const now = new Date().toISOString();
      seq += 1;
      const note: EvolutionNote = {
        id: makePreviewId('NOTE', seq),
        patient_id: input.patient_id,
        professional_id: input.professional_id,
        session_at: input.session_at_utc || now,
        status: 'draft',
        content: input.content,
        plan_updates: input.plan_updates,
        created_at: now
      };
      notes.push(note);
      return note;
    },
    async createBackup(destDir: string) {
      requireUnlocked();
      if (!destDir.trim()) {
        throw new Error('La carpeta destino del respaldo es obligatoria.');
      }
      const stamp = new Date().toISOString().replace(/[-:]/g, '').slice(0, 15) + 'Z';
      const base = `edda-backup_${stamp}_preview0_v1`;
      return {
        backup_path: `${destDir.replace(/\/$/, '')}/${base}.sqlite.age`,
        manifest_path: `${destDir.replace(/\/$/, '')}/${base}.meta.json`,
        sha256: '0000000000000000000000000000000000000000000000000000000000000000',
        schema_version: 1,
        created_at_utc: new Date().toISOString()
      };
    },
    async restoreBackup(input: RestoreRequest) {
      if (!input.target_vault_dir.trim()) {
        throw new Error('La carpeta destino de restauración es obligatoria.');
      }
      if (!input.recovery_key.trim().startsWith('AGE-SECRET-KEY-1')) {
        throw new Error('Llave de recuperación inválida.');
      }
      if (!input.new_password) {
        throw new Error('La nueva contraseña es obligatoria.');
      }
      const manifestVerified = Boolean(input.manifest_path.trim());
      if (!manifestVerified && !input.allow_missing_manifest) {
        throw new Error('Confirma que deseas restaurar sin archivo de verificación.');
      }
      const warnings = manifestVerified
        ? undefined
        : [
            'Se restauró sin archivo de verificación (.meta.json). La autenticidad e integridad interna se verificaron directamente sobre el respaldo descifrado.'
          ];
      return {
        target_vault_dir: input.target_vault_dir.trim(),
        schema_version: 1,
        manifest_verified: manifestVerified,
        filename_mismatch: false,
        warnings
      };
    },
    async pickDirectory(_title: string, defaultDir?: string) {
      return defaultDir?.trim() || '~/Documents/Respaldos Edda';
    },
    async pickBackupFile() {
      const stamp = new Date().toISOString().replace(/[-:]/g, '').slice(0, 15) + 'Z';
      return `~/Documents/Respaldos Edda/edda-backup_${stamp}_preview0_v1.sqlite.age`;
    },
    async pickManifestFile() {
      const stamp = new Date().toISOString().replace(/[-:]/g, '').slice(0, 15) + 'Z';
      return `~/Documents/Respaldos Edda/edda-backup_${stamp}_preview0_v1.meta.json`;
    }
  };
}
