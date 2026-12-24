<script lang="ts">
  import { vaultStore } from '../stores/vault-store.svelte';
  import { validateNewPassword } from '../validation';
  import RecoveryKeyCard from './RecoveryKeyCard.svelte';

  let password = $state('');
  let confirmation = $state('');
  let localError = $state('');
  let confirmedSaved = $state(false);

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    localError = '';
    const validationErr = validateNewPassword(password, confirmation);
    if (validationErr) {
      localError = validationErr;
      return;
    }
    const ok = await vaultStore.initVault(password);
    if (ok) {
      password = '';
      confirmation = '';
    }
  }

  async function handleContinue() {
    if (!confirmedSaved) {
      return;
    }
    await vaultStore.acknowledgeRecoveryKey();
  }
</script>

<div class="centered-stage">
  <div class="card card-narrow">
    <header class="brand-header no-print">
      <h1>Edda</h1>
      <p>Expediente clínico local y cifrado</p>
    </header>

    {#if localError || vaultStore.error}
      <div class="alert alert-error no-print" role="alert">{localError || vaultStore.error}</div>
    {/if}

    {#if vaultStore.pendingRecoveryKey}
      <h2 class="no-print">Resguarda tu llave de recuperación</h2>
      <RecoveryKeyCard recoveryKey={vaultStore.pendingRecoveryKey} />
      <div class="form-stack no-print">
        <label class="inline-check">
          <input type="checkbox" bind:checked={confirmedSaved} />
          <span>Confirmo que imprimí o resguardé mi llave de recuperación fuera de este equipo.</span>
        </label>
        <button
          type="button"
          class="primary"
          disabled={!confirmedSaved || vaultStore.isLoading}
          onclick={handleContinue}
        >
          Entrar a Edda
        </button>
      </div>
    {:else}
      <h2>Crear contraseña de acceso</h2>
      <p class="muted">
        Tus expedientes se guardarán cifrados en esta computadora y solo podrás abrirlos
        con esta contraseña o con tu llave de recuperación.
      </p>
      <form class="form-stack" onsubmit={handleSubmit}>
        <label>
          Contraseña
          <input
            type="password"
            bind:value={password}
            autocomplete="new-password"
            placeholder="Mínimo 8 caracteres"
            required
          />
        </label>
        <label>
          Confirmar contraseña
          <input
            type="password"
            bind:value={confirmation}
            autocomplete="new-password"
            placeholder="Repite la contraseña"
            required
          />
        </label>
        <button type="submit" class="primary" disabled={vaultStore.isLoading}>
          {vaultStore.isLoading ? 'Preparando bóveda...' : 'Crear bóveda'}
        </button>
      </form>
    {/if}
  </div>
</div>
