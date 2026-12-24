<script lang="ts">
  import { onMount } from 'svelte';
  import { vaultStore } from './lib/stores/vault-store.svelte';
  import StatusBanner from './lib/components/StatusBanner.svelte';
  import SetupVaultView from './lib/components/SetupVaultView.svelte';
  import UnlockVaultView from './lib/components/UnlockVaultView.svelte';
  import IncompleteVaultView from './lib/components/IncompleteVaultView.svelte';
  import WorkspaceView from './lib/components/WorkspaceView.svelte';
  import BackupRestoreView from './lib/components/BackupRestoreView.svelte';

  let showStandaloneRestore = $state(false);

  onMount(() => {
    void vaultStore.refreshStatus();
  });
</script>

<div class="app-shell">
  <StatusBanner
    isPreviewMode={vaultStore.isPreviewMode}
    appVersion={vaultStore.status.app_version}
  />

  {#if showStandaloneRestore}
    <BackupRestoreView
      mode="restore"
      onBack={() => {
        showStandaloneRestore = false;
        vaultStore.clearError();
      }}
      onOpenedRestored={() => {
        showStandaloneRestore = false;
      }}
    />
  {:else if vaultStore.status.state === 'uninitialized' || vaultStore.pendingRecoveryKey}
    <SetupVaultView />
  {:else if vaultStore.status.state === 'incomplete'}
    <IncompleteVaultView
      vaultDir={vaultStore.status.vault_dir}
      onOpenRestore={() => (showStandaloneRestore = true)}
    />
  {:else if vaultStore.status.state === 'locked'}
    <UnlockVaultView onOpenRestore={() => (showStandaloneRestore = true)} />
  {:else}
    <WorkspaceView />
  {/if}
</div>
