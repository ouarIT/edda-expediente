import * as DesktopService from '../bindings/edda-expediente/cmd/edda/desktopservice.js';
import type { EddaBackend } from './ipc-client';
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

function toVaultStatus(raw: {
  state: string;
  vault_dir: string;
  default_backup_dir: string;
  default_restore_dir: string;
  app_version: string;
  schema_version: number;
  has_professional: boolean;
}): VaultStatus {
  return {
    state: raw.state as VaultState,
    vault_dir: raw.vault_dir,
    default_backup_dir: raw.default_backup_dir,
    default_restore_dir: raw.default_restore_dir,
    app_version: raw.app_version,
    schema_version: raw.schema_version,
    has_professional: raw.has_professional
  };
}

function requireResult<T>(value: T | null, fallbackMessage: string): T {
  if (value === null || value === undefined) {
    throw new Error(fallbackMessage);
  }
  return value;
}

// Adapter connecting the UI's EddaBackend contract to Wails v3 generated IPC bindings.
export function createWailsBackend(): EddaBackend {
  return {
    isPreviewMode: false,

    async getStatus(): Promise<VaultStatus> {
      return toVaultStatus(await DesktopService.GetStatus());
    },

    async initVault(masterPassword: string): Promise<InitVaultResult> {
      const res = requireResult(
        await DesktopService.InitVault(masterPassword),
        'No se pudo inicializar la bóveda.'
      );
      return {
        recovery_key: res.recovery_key,
        status: toVaultStatus(res.status)
      };
    },

    async unlockWithPassword(masterPassword: string): Promise<VaultStatus> {
      const res = requireResult(
        await DesktopService.UnlockWithPassword(masterPassword),
        'No se pudo abrir la bóveda.'
      );
      return toVaultStatus(res);
    },

    async unlockWithRecoveryKey(recoveryKey: string): Promise<VaultStatus> {
      const res = requireResult(
        await DesktopService.UnlockWithRecoveryKey(recoveryKey),
        'No se pudo abrir la bóveda con la llave de recuperación.'
      );
      return toVaultStatus(res);
    },

    async changePassword(newPassword: string): Promise<void> {
      await DesktopService.ChangePassword(newPassword);
    },

    async lock(): Promise<void> {
      await DesktopService.Lock();
    },

    async switchVaultDir(targetDir: string): Promise<VaultStatus> {
      const res = requireResult(
        await DesktopService.SwitchVaultDir(targetDir),
        'No se pudo cambiar de bóveda.'
      );
      return toVaultStatus(res);
    },

    async getProfessional(): Promise<Professional> {
      return requireResult(
        await DesktopService.GetProfessional(),
        'No se encontró el perfil del profesional titular.'
      );
    },

    async createProfessional(input: CreateProfessionalInput): Promise<Professional> {
      return requireResult(
        await DesktopService.CreateProfessional(input),
        'No se pudo guardar el perfil profesional.'
      );
    },

    async updateProfessional(input: CreateProfessionalInput): Promise<Professional> {
      return requireResult(
        await DesktopService.UpdateProfessional(input),
        'No se pudo actualizar el perfil profesional.'
      );
    },

    async listPatients(): Promise<Patient[]> {
      return (await DesktopService.ListPatients()) ?? [];
    },

    async getPatient(id: string): Promise<Patient> {
      return requireResult(
        await DesktopService.GetPatient(id),
        'No se encontró el expediente solicitado.'
      );
    },

    async createPatient(input: CreatePatientInput): Promise<Patient> {
      return requireResult(
        await DesktopService.CreatePatient(input),
        'No se pudo registrar el paciente.'
      );
    },

    async listNotesByPatient(patientId: string): Promise<EvolutionNote[]> {
      const notes = (await DesktopService.ListNotesByPatient(patientId)) ?? [];
      return notes.map((n: {
        id: string;
        patient_id: string;
        professional_id: string;
        session_at: string;
        status: string;
        content: string;
        plan_updates?: string;
        created_at: string;
      }) => ({
        ...n,
        status: n.status === 'closed' ? 'closed' : 'draft'
      }));
    },

    async createDraftNote(input: CreateDraftNoteInput): Promise<EvolutionNote> {
      const note = requireResult(
        await DesktopService.CreateDraftNote(input),
        'No se pudo guardar la nota borrador.'
      );
      return {
        ...note,
        status: note.status === 'closed' ? 'closed' : 'draft'
      };
    },

    async createBackup(destDir: string): Promise<BackupResult> {
      return requireResult(
        await DesktopService.CreateBackup(destDir),
        'No se pudo generar el respaldo cifrado.'
      );
    },

    async restoreBackup(input: RestoreRequest): Promise<RestoreResult> {
      return requireResult(
        await DesktopService.RestoreBackup({
          ...input,
          allow_missing_manifest: Boolean(input.allow_missing_manifest)
        }),
        'No se pudo restaurar el respaldo.'
      );
    },

    async pickDirectory(title: string, defaultDir?: string): Promise<string | null> {
      const selected = await DesktopService.PickDirectory(title, defaultDir ?? '');
      return selected ? selected : null;
    },

    async pickBackupFile(title: string): Promise<string | null> {
      const selected = await DesktopService.PickBackupFile(title);
      return selected ? selected : null;
    },

    async pickManifestFile(title: string): Promise<string | null> {
      const selected = await DesktopService.PickManifestFile(title);
      return selected ? selected : null;
    }
  };
}
