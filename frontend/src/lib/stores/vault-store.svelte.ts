import { getBackend } from '../ipc-client';
import type {
  BackupResult,
  CreateDraftNoteInput,
  CreatePatientInput,
  CreateProfessionalInput,
  EvolutionNote,
  Patient,
  Professional,
  RestoreRequest,
  RestoreResult,
  VaultStatus
} from '../types';

function toMessage(err: unknown): string {
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return 'Ocurrió un error inesperado.';
}

class VaultStore {
  status = $state<VaultStatus>({
    state: 'uninitialized',
    vault_dir: '',
    default_backup_dir: '',
    default_restore_dir: '',
    app_version: '0.1.0-dev',
    schema_version: 0,
    has_professional: false
  });
  isLoading = $state(false);
  error = $state('');
  pendingRecoveryKey = $state<string | null>(null);

  professional = $state<Professional | null>(null);
  patients = $state<Patient[]>([]);
  selectedPatientId = $state<string | null>(null);
  notes = $state<EvolutionNote[]>([]);
  lastBackup = $state<BackupResult | null>(null);
  lastRestore = $state<RestoreResult | null>(null);

  get isPreviewMode(): boolean {
    return getBackend().isPreviewMode;
  }

  get selectedPatient(): Patient | null {
    return this.patients.find((p) => p.id === this.selectedPatientId) ?? null;
  }

  clearError(): void {
    this.error = '';
  }

  async refreshStatus(): Promise<void> {
    this.isLoading = true;
    this.error = '';
    try {
      this.status = await getBackend().getStatus();
      if (this.status.state === 'unlocked') {
        await this.loadWorkspace();
      }
    } catch (err) {
      this.error = toMessage(err);
    } finally {
      this.isLoading = false;
    }
  }

  async initVault(masterPassword: string): Promise<boolean> {
    this.isLoading = true;
    this.error = '';
    try {
      const result = await getBackend().initVault(masterPassword);
      this.status = result.status;
      this.pendingRecoveryKey = result.recovery_key;
      return true;
    } catch (err) {
      this.error = toMessage(err);
      return false;
    } finally {
      this.isLoading = false;
    }
  }

  async acknowledgeRecoveryKey(): Promise<void> {
    this.pendingRecoveryKey = null;
    await this.loadWorkspace();
  }

  async unlockWithPassword(masterPassword: string): Promise<boolean> {
    this.isLoading = true;
    this.error = '';
    try {
      this.status = await getBackend().unlockWithPassword(masterPassword);
      await this.loadWorkspace();
      return true;
    } catch (err) {
      this.error = toMessage(err);
      return false;
    } finally {
      this.isLoading = false;
    }
  }

  async unlockWithRecoveryKey(recoveryKey: string): Promise<boolean> {
    this.isLoading = true;
    this.error = '';
    try {
      this.status = await getBackend().unlockWithRecoveryKey(recoveryKey.trim());
      await this.loadWorkspace();
      return true;
    } catch (err) {
      this.error = toMessage(err);
      return false;
    } finally {
      this.isLoading = false;
    }
  }

  async lock(): Promise<void> {
    this.isLoading = true;
    this.error = '';
    try {
      await getBackend().lock();
      this.pendingRecoveryKey = null;
      this.professional = null;
      this.patients = [];
      this.selectedPatientId = null;
      this.notes = [];
      this.lastBackup = null;
      this.lastRestore = null;
      this.status = await getBackend().getStatus();
    } catch (err) {
      this.error = toMessage(err);
    } finally {
      this.isLoading = false;
    }
  }

  async switchVaultDir(targetDir: string): Promise<boolean> {
    this.isLoading = true;
    this.error = '';
    try {
      this.pendingRecoveryKey = null;
      this.professional = null;
      this.patients = [];
      this.selectedPatientId = null;
      this.notes = [];
      this.lastBackup = null;
      this.lastRestore = null;
      this.status = await getBackend().switchVaultDir(targetDir.trim());
      return true;
    } catch (err) {
      this.error = toMessage(err);
      return false;
    } finally {
      this.isLoading = false;
    }
  }

  async changePassword(newPassword: string): Promise<boolean> {
    this.isLoading = true;
    this.error = '';
    try {
      await getBackend().changePassword(newPassword);
      return true;
    } catch (err) {
      this.error = toMessage(err);
      return false;
    } finally {
      this.isLoading = false;
    }
  }

  async loadWorkspace(): Promise<void> {
    const backend = getBackend();
    this.status = await backend.getStatus();
    if (this.status.has_professional) {
      this.professional = await backend.getProfessional();
    } else {
      this.professional = null;
    }
    this.patients = await backend.listPatients();
    if (this.patients.length > 0 && !this.patients.some((p) => p.id === this.selectedPatientId)) {
      await this.selectPatient(this.patients[0].id);
    } else if (this.selectedPatientId) {
      this.notes = await backend.listNotesByPatient(this.selectedPatientId);
    } else {
      this.notes = [];
    }
  }

  async createProfessional(input: CreateProfessionalInput): Promise<boolean> {
    this.isLoading = true;
    this.error = '';
    try {
      this.professional = await getBackend().createProfessional(input);
      this.status = await getBackend().getStatus();
      return true;
    } catch (err) {
      this.error = toMessage(err);
      return false;
    } finally {
      this.isLoading = false;
    }
  }

  async updateProfessional(input: CreateProfessionalInput): Promise<boolean> {
    this.isLoading = true;
    this.error = '';
    try {
      this.professional = await getBackend().updateProfessional(input);
      return true;
    } catch (err) {
      this.error = toMessage(err);
      return false;
    } finally {
      this.isLoading = false;
    }
  }

  async createPatient(input: CreatePatientInput): Promise<boolean> {
    this.isLoading = true;
    this.error = '';
    try {
      const created = await getBackend().createPatient(input);
      this.patients = await getBackend().listPatients();
      await this.selectPatient(created.id);
      return true;
    } catch (err) {
      this.error = toMessage(err);
      return false;
    } finally {
      this.isLoading = false;
    }
  }

  async selectPatient(patientId: string): Promise<void> {
    this.selectedPatientId = patientId;
    this.error = '';
    try {
      this.notes = await getBackend().listNotesByPatient(patientId);
    } catch (err) {
      this.error = toMessage(err);
    }
  }

  async createDraftNote(input: CreateDraftNoteInput): Promise<boolean> {
    this.isLoading = true;
    this.error = '';
    try {
      await getBackend().createDraftNote(input);
      this.notes = await getBackend().listNotesByPatient(input.patient_id);
      return true;
    } catch (err) {
      this.error = toMessage(err);
      return false;
    } finally {
      this.isLoading = false;
    }
  }

  async createBackup(destDir: string): Promise<boolean> {
    this.isLoading = true;
    this.error = '';
    try {
      this.lastBackup = await getBackend().createBackup(destDir.trim());
      return true;
    } catch (err) {
      this.error = toMessage(err);
      return false;
    } finally {
      this.isLoading = false;
    }
  }

  async restoreBackup(input: RestoreRequest): Promise<boolean> {
    this.isLoading = true;
    this.error = '';
    try {
      this.lastRestore = await getBackend().restoreBackup(input);
      return true;
    } catch (err) {
      this.error = toMessage(err);
      return false;
    } finally {
      this.isLoading = false;
    }
  }

  async pickDirectory(title: string, defaultDir?: string): Promise<string | null> {
    try {
      return await getBackend().pickDirectory(title, defaultDir);
    } catch (err) {
      this.error = toMessage(err);
      return null;
    }
  }

  async pickBackupFile(title: string): Promise<string | null> {
    try {
      return await getBackend().pickBackupFile(title);
    } catch (err) {
      this.error = toMessage(err);
      return null;
    }
  }

  async pickManifestFile(title: string): Promise<string | null> {
    try {
      return await getBackend().pickManifestFile(title);
    } catch (err) {
      this.error = toMessage(err);
      return null;
    }
  }
}

export const vaultStore = new VaultStore();
