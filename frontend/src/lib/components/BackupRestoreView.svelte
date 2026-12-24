<script lang="ts">
  import { vaultStore } from '../stores/vault-store.svelte';
  import { deriveManifestPath } from '../backup-path';
  import { validateNewPassword, validateRecoveryKey } from '../validation';
  import { formatUtcForDisplay } from '../date-format';

  interface Props {
    mode?: 'backup' | 'restore';
    onSwitchMode?: (mode: 'backup' | 'restore') => void;
    onBack?: () => void;
    onOpenedRestored?: () => void;
  }

  let { mode = 'backup', onSwitchMode, onBack, onOpenedRestored }: Props = $props();

  let backupDestDir = $state('');
  let backupPath = $state('');
  let manifestPath = $state('');
  let showManifestOverride = $state(false);
  let allowMissingManifest = $state(false);
  let targetVaultDir = $state('');
  let recoveryKey = $state('');
  let newPassword = $state('');
  let newPasswordConfirm = $state('');
  let localError = $state('');
  let initializedDefaults = false;

  const canCreateBackup = $derived(vaultStore.status.state === 'unlocked');

  $effect(() => {
    if (!initializedDefaults && (vaultStore.status.default_backup_dir || vaultStore.status.default_restore_dir)) {
      if (!backupDestDir && vaultStore.status.default_backup_dir) {
        backupDestDir = vaultStore.status.default_backup_dir;
      }
      if (!targetVaultDir && vaultStore.status.default_restore_dir) {
        targetVaultDir = vaultStore.status.default_restore_dir;
      }
      initializedDefaults = true;
    }
  });

  function switchMode(next: 'backup' | 'restore') {
    localError = '';
    vaultStore.clearError();
    onSwitchMode?.(next);
  }

  async function chooseBackupDestDir() {
    const picked = await vaultStore.pickDirectory('Elegir carpeta para guardar respaldos', backupDestDir);
    if (picked) {
      backupDestDir = picked;
    }
  }

  async function chooseBackupFile() {
    const picked = await vaultStore.pickBackupFile('Seleccionar archivo de respaldo');
    if (picked) {
      backupPath = picked;
      const detected = deriveManifestPath(picked);
      if (detected) {
        manifestPath = detected;
      }
    }
  }

  async function chooseManifestFile() {
    const picked = await vaultStore.pickManifestFile('Seleccionar archivo de verificación');
    if (picked) {
      manifestPath = picked;
    }
  }

  async function chooseRestoreDir() {
    const picked = await vaultStore.pickDirectory('Elegir carpeta de destino', targetVaultDir);
    if (picked) {
      targetVaultDir = picked;
    }
  }

  function handleBackupPathInput(value: string) {
    backupPath = value;
    if (!showManifestOverride) {
      const detected = deriveManifestPath(value);
      if (detected) {
        manifestPath = detected;
      }
    }
  }

  async function handleBackup(event: SubmitEvent) {
    event.preventDefault();
    localError = '';
    if (!backupDestDir.trim()) {
      localError = 'Elige la carpeta donde se guardará el respaldo.';
      return;
    }
    const ok = await vaultStore.createBackup(backupDestDir);
    if (ok && vaultStore.lastBackup) {
      backupPath = vaultStore.lastBackup.backup_path;
      manifestPath = vaultStore.lastBackup.manifest_path;
    }
  }

  async function handleRestore(event: SubmitEvent) {
    event.preventDefault();
    localError = '';
    const resolvedManifest = manifestPath.trim() || (allowMissingManifest ? '' : deriveManifestPath(backupPath));
    if (!backupPath.trim() || !targetVaultDir.trim()) {
      localError = 'Selecciona el archivo de respaldo y la carpeta de destino.';
      return;
    }
    if (!resolvedManifest && !allowMissingManifest) {
      localError = 'No se indicó archivo de verificación. Selecciónalo o marca la opción de restaurar sin él.';
      showManifestOverride = true;
      return;
    }
    const keyErr = validateRecoveryKey(recoveryKey);
    if (keyErr) {
      localError = keyErr;
      return;
    }
    const pwErr = validateNewPassword(newPassword, newPasswordConfirm);
    if (pwErr) {
      localError = pwErr;
      return;
    }
    const ok = await vaultStore.restoreBackup({
      backup_path: backupPath.trim(),
      manifest_path: resolvedManifest,
      recovery_key: recoveryKey.trim(),
      target_vault_dir: targetVaultDir.trim(),
      new_password: newPassword,
      allow_missing_manifest: allowMissingManifest
    });
    if (ok) {
      recoveryKey = '';
      newPassword = '';
      newPasswordConfirm = '';
    }
  }

  async function handleOpenRestoredVault() {
    if (!vaultStore.lastRestore) {
      return;
    }
    const ok = await vaultStore.switchVaultDir(vaultStore.lastRestore.target_vault_dir);
    if (ok) {
      onOpenedRestored?.();
    }
  }
</script>

<div class="workspace-body">
  {#if onBack}
    <div style="margin-bottom: 1rem;">
      <button type="button" onclick={onBack}>← Volver</button>
    </div>
  {:else if mode === 'restore' && onSwitchMode}
    <div style="margin-bottom: 1rem;">
      <button type="button" onclick={() => switchMode('backup')}>← Volver a respaldos</button>
    </div>
  {/if}

  {#if localError || vaultStore.error}
    <div class="alert alert-error" role="alert" style="max-width: 600px; margin: 0 auto 1rem;">
      {localError || vaultStore.error}
    </div>
  {/if}

  {#if mode === 'backup'}
    <section class="card card-narrow" style="margin: 0 auto; max-width: 600px;">
      <h2>Guardar respaldo cifrado</h2>
      {#if !canCreateBackup}
        <p class="muted">Abre tus expedientes para crear un respaldo nuevo.</p>
      {:else}
        <p class="muted">
          Guarda una copia protegida de tus expedientes en la carpeta que elijas,
          por ejemplo tu carpeta de OneDrive, Google Drive o una memoria USB.
        </p>
        <form class="form-stack" onsubmit={handleBackup}>
          <label>
            Carpeta para guardar el respaldo
            <div class="input-with-btn">
              <input
                type="text"
                bind:value={backupDestDir}
                placeholder="Documentos\Respaldos Edda"
                required
              />
              <button type="button" onclick={chooseBackupDestDir}>Elegir carpeta...</button>
            </div>
            {#if vaultStore.isPreviewMode}
              <span class="field-hint">
                En la versión de escritorio este botón abrirá el explorador de archivos de tu equipo.
              </span>
            {/if}
          </label>
          <button type="submit" class="primary" disabled={vaultStore.isLoading}>
            {vaultStore.isLoading ? 'Guardando respaldo...' : 'Guardar respaldo'}
          </button>
        </form>

        {#if vaultStore.lastBackup}
          <div class="alert alert-success" style="margin-top: 1rem;" role="status">
            <strong>Respaldo guardado y verificado</strong>
            <div class="mono" style="margin-top: 0.4rem;">{vaultStore.lastBackup.backup_path}</div>
            <div class="muted" style="margin-top: 0.25rem;">
              Fecha: {formatUtcForDisplay(vaultStore.lastBackup.created_at_utc)}
            </div>
          </div>
        {/if}

        {#if onSwitchMode}
          <hr class="divider" />
          <div class="btn-row">
            <span class="muted">¿Necesitas recuperar expedientes de un archivo anterior?</span>
            <button type="button" class="link-btn" onclick={() => switchMode('restore')}>
              Restaurar desde un respaldo
            </button>
          </div>
        {/if}
      {/if}
    </section>
  {:else}
    <section class="card card-narrow" style="margin: 0 auto; max-width: 600px;">
      <h2>Restaurar un respaldo</h2>
      <p class="muted">
        Recupera tus expedientes a partir de un respaldo guardado y tu llave de recuperación.
      </p>
      <form class="form-stack" onsubmit={handleRestore}>
        <label>
          Archivo de respaldo
          <div class="input-with-btn">
            <input
              type="text"
              value={backupPath}
              oninput={(e) => handleBackupPathInput(e.currentTarget.value)}
              placeholder="Selecciona tu archivo de respaldo"
              required
            />
            <button type="button" onclick={chooseBackupFile}>Seleccionar...</button>
          </div>
          {#if manifestPath && !showManifestOverride}
            <span class="field-hint">
              Archivo de verificación detectado automáticamente.
            </span>
          {/if}
        </label>

        <div>
          <button
            type="button"
            class="link-btn"
            onclick={() => (showManifestOverride = !showManifestOverride)}
          >
            {showManifestOverride ? 'Ocultar archivo de verificación' : 'Cambiar archivo de verificación'}
          </button>
        </div>

        {#if showManifestOverride}
          <label>
            Archivo de verificación
            <div class="input-with-btn">
              <input
                type="text"
                bind:value={manifestPath}
                placeholder="Se detecta junto al respaldo"
              />
              <button type="button" onclick={chooseManifestFile}>Seleccionar...</button>
            </div>
          </label>
          <label class="inline-check">
            <input type="checkbox" bind:checked={allowMissingManifest} />
            <span>
              Permitir restaurar sin archivo de verificación (si se perdió). Edda validará la integridad
              directamente al descifrar el respaldo.
            </span>
          </label>
        {/if}

        <label>
          Carpeta donde se restaurarán los expedientes
          <div class="input-with-btn">
            <input
              type="text"
              bind:value={targetVaultDir}
              placeholder="Carpeta vacía o nueva"
              required
            />
            <button type="button" onclick={chooseRestoreDir}>Cambiar carpeta...</button>
          </div>
          <span class="field-hint">
            Se sugiere una carpeta privada de tu usuario para no sobrescribir datos existentes.
          </span>
        </label>

        <label>
          Llave de recuperación
          <textarea
            bind:value={recoveryKey}
            rows="2"
            placeholder="AGE-SECRET-KEY-1..."
            required
          ></textarea>
        </label>

        <label>
          Nueva contraseña de acceso
          <input
            type="password"
            bind:value={newPassword}
            autocomplete="new-password"
            placeholder="Mínimo 8 caracteres"
            required
          />
        </label>

        <label>
          Confirmar nueva contraseña
          <input
            type="password"
            bind:value={newPasswordConfirm}
            autocomplete="new-password"
            required
          />
        </label>

        <button type="submit" class="primary" disabled={vaultStore.isLoading}>
          {vaultStore.isLoading ? 'Verificando y restaurando...' : 'Restaurar respaldo'}
        </button>
      </form>

      {#if vaultStore.lastRestore}
        <div class="alert alert-success" style="margin-top: 1rem;" role="status">
          <strong>Respaldo restaurado correctamente</strong>
          <div class="mono" style="margin-top: 0.35rem;">{vaultStore.lastRestore.target_vault_dir}</div>
          <div class="muted" style="margin-top: 0.25rem;">
            Tu llave de recuperación impresa sigue siendo válida para futuros respaldos.
          </div>
          {#if vaultStore.lastRestore.warnings && vaultStore.lastRestore.warnings.length > 0}
            <ul style="margin: 0.5rem 0 0; padding-left: 1.2rem;">
              {#each vaultStore.lastRestore.warnings as warning (warning)}
                <li>{warning}</li>
              {/each}
            </ul>
          {/if}
          <div class="btn-row" style="margin-top: 0.75rem;">
            <button
              type="button"
              class="primary"
              disabled={vaultStore.isLoading}
              onclick={handleOpenRestoredVault}
            >
              Abrir esta bóveda ahora
            </button>
          </div>
        </div>
      {/if}
    </section>
  {/if}
</div>
