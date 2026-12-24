import { describe, expect, test } from 'bun:test';
import { createPreviewBackend } from './ipc-client';

describe('createPreviewBackend', () => {
  test('runs complete Hito 0 synthetic flow without persistence', async () => {
    const backend = createPreviewBackend();

    expect((await backend.getStatus()).state).toBe('uninitialized');
    await expect(backend.listPatients()).rejects.toThrow();

    const init = await backend.initVault('clave-sintetica-01!');
    expect(init.recovery_key.startsWith('AGE-SECRET-KEY-1')).toBe(true);
    expect(init.status.state).toBe('unlocked');

    const prof = await backend.createProfessional({
      full_name: 'Profesional Prueba 01',
      professional_license: '00000001'
    });
    expect(prof.full_name).toBe('Profesional Prueba 01');

    const updatedProf = await backend.updateProfessional({
      full_name: 'Profesional Prueba Editado',
      professional_license: '00000002'
    });
    expect(updatedProf.id).toBe(prof.id);
    expect(updatedProf.professional_license).toBe('00000002');

    const patient = await backend.createPatient({
      full_name: 'Paciente Prueba 01',
      curp: 'XXXX010101HXXXXX01',
      birth_date: '1990-01-01'
    });
    expect(patient.folio).toMatch(/^EXP-\d{4}-0001$/);

    const note = await backend.createDraftNote({
      patient_id: patient.id,
      professional_id: prof.id,
      session_at_utc: '2026-12-24T18:00:00Z',
      content: 'Nota borrador sintetica de prueba.',
      plan_updates: 'Plan sintetico.'
    });
    expect(note.status).toBe('draft');

    const listedNotes = await backend.listNotesByPatient(patient.id);
    expect(listedNotes).toHaveLength(1);

    const backup = await backend.createBackup('/tmp/respaldos-prueba');
    expect(backup.backup_path).not.toContain('Paciente Prueba 01');
    expect(backup.backup_path.endsWith('.sqlite.age')).toBe(true);
    expect(backup.manifest_path.endsWith('.meta.json')).toBe(true);

    await backend.lock();
    expect((await backend.getStatus()).state).toBe('locked');
    await expect(backend.unlockWithPassword('clave-incorrecta')).rejects.toThrow();

    await backend.unlockWithPassword('clave-sintetica-01!');
    await backend.changePassword('clave-sintetica-02!');
    await backend.lock();
    await expect(backend.unlockWithPassword('clave-sintetica-01!')).rejects.toThrow();
    await backend.unlockWithRecoveryKey(init.recovery_key);
    await backend.lock();

    const restored = await backend.restoreBackup({
      backup_path: backup.backup_path,
      manifest_path: backup.manifest_path,
      recovery_key: init.recovery_key,
      target_vault_dir: '/tmp/restaurada-prueba',
      new_password: 'clave-restaurada-03!'
    });
    expect(restored.schema_version).toBe(1);
  });
});
