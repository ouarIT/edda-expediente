<script lang="ts">
  import { vaultStore } from '../stores/vault-store.svelte';
  import { validateRecoveryKey } from '../validation';

  interface Props {
    onOpenRestore: () => void;
  }

  let { onOpenRestore }: Props = $props();

  let mode = $state<'password' | 'recovery'>('password');
  let password = $state('');
  let recoveryKey = $state('');
  let localError = $state('');

  function switchMode(next: 'password' | 'recovery') {
    mode = next;
    localError = '';
    vaultStore.clearError();
  }

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    localError = '';

    if (mode === 'password') {
      if (!password) {
        localError = 'Ingresa tu contraseña.';
        return;
      }
      const ok = await vaultStore.unlockWithPassword(password);
      if (ok) {
        password = '';
      }
      return;
    }

    const keyErr = validateRecoveryKey(recoveryKey);
    if (keyErr) {
      localError = keyErr;
      return;
    }
    const ok = await vaultStore.unlockWithRecoveryKey(recoveryKey);
    if (ok) {
      recoveryKey = '';
    }
  }
</script>

<div class="centered-stage">
  <div class="card card-narrow">
    <header class="brand-header">
      <h1>Edda</h1>
      <p>Ingresa para abrir tus expedientes</p>
    </header>

    {#if localError || vaultStore.error}
      <div class="alert alert-error" role="alert">{localError || vaultStore.error}</div>
    {/if}

    <div class="tabs" role="tablist" style="margin-bottom: 1rem;">
      <button
        type="button"
        role="tab"
        aria-selected={mode === 'password'}
        class={{ active: mode === 'password' }}
        onclick={() => switchMode('password')}
      >
        Contraseña
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={mode === 'recovery'}
        class={{ active: mode === 'recovery' }}
        onclick={() => switchMode('recovery')}
      >
        Llave de recuperación
      </button>
    </div>

    <form class="form-stack" onsubmit={handleSubmit}>
      {#if mode === 'password'}
        <label>
          Contraseña
          <input
            type="password"
            bind:value={password}
            autocomplete="current-password"
            required
          />
        </label>
      {:else}
        <label>
          Llave de recuperación
          <textarea
            bind:value={recoveryKey}
            placeholder="AGE-SECRET-KEY-1..."
            rows="3"
            required
          ></textarea>
        </label>
      {/if}

      <button type="submit" class="primary" disabled={vaultStore.isLoading}>
        {vaultStore.isLoading ? 'Abriendo...' : 'Abrir expedientes'}
      </button>
    </form>

    <hr class="divider" />
    <div class="btn-row" style="justify-content: space-between;">
      <button type="button" class="link-btn" onclick={onOpenRestore}>
        Restaurar un respaldo
      </button>
      <button
        type="button"
        class="link-btn"
        onclick={async () => {
          const picked = await vaultStore.pickDirectory('Abrir otra carpeta de bóveda', vaultStore.status.vault_dir);
          if (picked) {
            await vaultStore.switchVaultDir(picked);
          }
        }}
      >
        Abrir otra carpeta de bóveda...
      </button>
    </div>
  </div>
</div>
