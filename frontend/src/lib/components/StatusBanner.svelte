<script lang="ts">
  interface Props {
    isPreviewMode: boolean;
    appVersion: string;
  }

  let { isPreviewMode, appVersion }: Props = $props();
</script>

<div class="banner no-print" role="status">
  <span>
    <strong>Hito 0 ({appVersion}):</strong> Prototipo técnico. NO apto para expedientes ni datos reales de pacientes.
  </span>
  {#if isPreviewMode}
    <span>
      <strong>Modo vista previa:</strong> los datos se guardan solo mientras esta pestaña esté abierta.
    </span>
  {/if}
</div>
