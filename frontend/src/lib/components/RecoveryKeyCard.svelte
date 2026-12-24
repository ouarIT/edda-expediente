<script lang="ts">
  interface Props {
    recoveryKey: string;
  }

  let { recoveryKey }: Props = $props();
  let copied = $state(false);

  async function copyKey() {
    try {
      await navigator.clipboard.writeText(recoveryKey);
      copied = true;
      setTimeout(() => {
        copied = false;
      }, 2500);
    } catch {
      copied = false;
    }
  }

  function printKey() {
    window.print();
  }
</script>

<section class="recovery-card" aria-label="Llave de recuperación">
  <h3>Llave de recuperación</h3>
  <p class="muted">
    Guarda esta llave en papel en un lugar seguro. Es la <strong>única</strong> forma de recuperar
    tus expedientes y tus respaldos si olvidas tu contraseña. No se volverá a mostrar.
  </p>
  <div class="recovery-key-box" data-testid="recovery-key">{recoveryKey}</div>
  <div class="btn-row no-print">
    <button type="button" onclick={printKey}>Imprimir llave</button>
    <button type="button" onclick={copyKey}>{copied ? 'Copiada' : 'Copiar llave'}</button>
  </div>
</section>
