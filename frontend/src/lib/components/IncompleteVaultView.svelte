<script lang="ts">
  import { vaultStore } from '../stores/vault-store.svelte';

  interface Props {
    vaultDir: string;
    onOpenRestore: () => void;
  }

  let { vaultDir, onOpenRestore }: Props = $props();
</script>

<div class="centered-stage">
  <div class="card card-narrow">
    <header class="brand-header">
      <h1>Edda</h1>
      <p>No se pudo abrir la carpeta de expedientes</p>
    </header>
    <div class="alert alert-error" role="alert">
      Faltan archivos en la carpeta de datos. Por seguridad, Edda no reemplazará
      ni borrará nada automáticamente.
    </div>
    <p class="muted">Carpeta revisada:</p>
    <p class="mono">{vaultDir}</p>
    <div class="btn-row" style="margin-top: 1rem;">
      <button type="button" class="primary" onclick={onOpenRestore}>
        Restaurar un respaldo
      </button>
      <button
        type="button"
        onclick={async () => {
          const picked = await vaultStore.pickDirectory('Abrir otra carpeta de bóveda', vaultDir);
          if (picked) {
            await vaultStore.switchVaultDir(picked);
          }
        }}
      >
        Abrir otra carpeta...
      </button>
    </div>
  </div>
</div>
