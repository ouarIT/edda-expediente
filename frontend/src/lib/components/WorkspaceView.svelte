<script lang="ts">
  import { vaultStore } from '../stores/vault-store.svelte';
  import { formatUtcForDisplay, localDateTimeInputToUtcIso, nowLocalDateTimeInput } from '../date-format';
  import {
    formatBirthDateInput,
    normalizeCurpInput,
    validateDraftNoteContent,
    validateNewPassword,
    validatePatientInput,
    validateProfessionalInput
  } from '../validation';
  import BackupRestoreView from './BackupRestoreView.svelte';

  type WorkspaceTab = 'records' | 'backup' | 'restore' | 'profile';
  let activeTab = $state<WorkspaceTab>('records');
  let previousTab = $state<'records' | 'backup'>('records');

  // Owner setup / edit profile & password change
  let profName = $state('');
  let profLicense = $state('');
  let editProfName = $state('');
  let editProfLicense = $state('');
  let newPassword = $state('');
  let newPasswordConfirm = $state('');
  let passwordChanged = $state(false);

  // New patient form
  let showNewPatient = $state(false);
  let patientName = $state('');
  let patientCurp = $state('');
  let patientBirthDate = $state('');

  // New draft note form
  let noteSessionAt = $state(nowLocalDateTimeInput());
  let noteContent = $state('');
  let notePlan = $state('');

  let localError = $state('');

  function openEditProfile() {
    if (!vaultStore.professional) {
      return;
    }
    if (activeTab === 'records' || activeTab === 'backup') {
      previousTab = activeTab;
    }
    editProfName = vaultStore.professional.full_name;
    editProfLicense = vaultStore.professional.professional_license;
    newPassword = '';
    newPasswordConfirm = '';
    passwordChanged = false;
    activeTab = 'profile';
    localError = '';
    vaultStore.clearError();
  }

  function closeEditProfile() {
    activeTab = previousTab;
    newPassword = '';
    newPasswordConfirm = '';
    passwordChanged = false;
    localError = '';
    vaultStore.clearError();
  }

  async function handleChangePassword(event: SubmitEvent) {
    event.preventDefault();
    localError = '';
    passwordChanged = false;
    const err = validateNewPassword(newPassword, newPasswordConfirm);
    if (err) {
      localError = err;
      return;
    }
    const ok = await vaultStore.changePassword(newPassword);
    if (ok) {
      newPassword = '';
      newPasswordConfirm = '';
      passwordChanged = true;
    }
  }

  async function handleSelectPatient(patientId: string) {
    if (patientId === vaultStore.selectedPatientId) {
      return;
    }
    if (noteContent.trim() || notePlan.trim()) {
      const discard = window.confirm(
        'Tienes una nota sin guardar en este expediente. ¿Descartar el borrador y cambiar de paciente?'
      );
      if (!discard) {
        return;
      }
    }
    noteContent = '';
    notePlan = '';
    noteSessionAt = nowLocalDateTimeInput();
    localError = '';
    await vaultStore.selectPatient(patientId);
  }

  function selectTab(next: 'records' | 'backup') {
    activeTab = next;
    previousTab = next;
    localError = '';
    vaultStore.clearError();
  }

  async function handleCreateProfessional(event: SubmitEvent) {
    event.preventDefault();
    localError = '';
    const err = validateProfessionalInput(profName, profLicense);
    if (err) {
      localError = err;
      return;
    }
    const ok = await vaultStore.createProfessional({
      full_name: profName,
      professional_license: profLicense
    });
    if (ok) {
      profName = '';
      profLicense = '';
    }
  }

  async function handleUpdateProfessional(event: SubmitEvent) {
    event.preventDefault();
    localError = '';
    const err = validateProfessionalInput(editProfName, editProfLicense);
    if (err) {
      localError = err;
      return;
    }
    const ok = await vaultStore.updateProfessional({
      full_name: editProfName,
      professional_license: editProfLicense
    });
    if (ok) {
      activeTab = previousTab;
    }
  }

  function handleBirthDateInput(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const formatted = formatBirthDateInput(input.value);
    patientBirthDate = formatted;
    input.value = formatted;
  }

  function handleCurpInput(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const normalized = normalizeCurpInput(input.value);
    patientCurp = normalized;
    input.value = normalized;
  }

  async function handleCreatePatient(event: SubmitEvent) {
    event.preventDefault();
    localError = '';
    const err = validatePatientInput(patientName, patientBirthDate);
    if (err) {
      localError = err;
      return;
    }
    const ok = await vaultStore.createPatient({
      full_name: patientName,
      curp: patientCurp,
      birth_date: patientBirthDate
    });
    if (ok) {
      patientName = '';
      patientCurp = '';
      patientBirthDate = '';
      showNewPatient = false;
    }
  }

  async function handleCreateDraftNote(event: SubmitEvent) {
    event.preventDefault();
    localError = '';
    const patient = vaultStore.selectedPatient;
    const professional = vaultStore.professional;
    if (!patient || !professional) {
      localError = 'Completa primero tus datos profesionales y selecciona un paciente.';
      return;
    }
    const err = validateDraftNoteContent(noteContent);
    if (err) {
      localError = err;
      return;
    }

    let sessionAtUtc = '';
    try {
      sessionAtUtc = localDateTimeInputToUtcIso(noteSessionAt);
    } catch {
      localError = 'La fecha y hora de sesión no es válida.';
      return;
    }

    const ok = await vaultStore.createDraftNote({
      patient_id: patient.id,
      professional_id: professional.id,
      session_at_utc: sessionAtUtc,
      content: noteContent,
      plan_updates: notePlan
    });
    if (ok) {
      noteContent = '';
      notePlan = '';
      noteSessionAt = nowLocalDateTimeInput();
    }
  }
</script>

<header class="topbar no-print">
  <div class="topbar-title">
    <h1>Edda</h1>
    {#if vaultStore.professional}
      <span class="muted">{vaultStore.professional.full_name} · Céd. {vaultStore.professional.professional_license}</span>
      <button
        type="button"
        class="link-btn"
        aria-current={activeTab === 'profile' ? 'page' : undefined}
        onclick={openEditProfile}
      >
        Editar perfil
      </button>
    {/if}
  </div>

  <div class="btn-row">
    <nav class="tabs" aria-label="Secciones principales">
      <button
        type="button"
        class={{ active: activeTab === 'records' }}
        onclick={() => selectTab('records')}
      >
        Expedientes
      </button>
      <button
        type="button"
        class={{ active: activeTab === 'backup' || activeTab === 'restore' }}
        onclick={() => selectTab('backup')}
      >
        Respaldos
      </button>
    </nav>
    <button type="button" onclick={() => vaultStore.lock()} disabled={vaultStore.isLoading}>
      Bloquear
    </button>
  </div>
</header>

{#if activeTab === 'profile' && vaultStore.professional}
  <main class="workspace-body">
    {#if localError || vaultStore.error}
      <div class="alert alert-error" role="alert" style="max-width: 520px; margin: 0 auto 1rem;">
        {localError || vaultStore.error}
      </div>
    {/if}
    <section class="card card-narrow" style="margin: 0 auto;">
      <h2>Editar tus datos profesionales</h2>
      <p class="muted">
        Estos datos se usarán en las nuevas notas. Las notas ya cerradas conservan el nombre y
        la cédula con los que fueron firmadas.
      </p>
      <form class="form-stack" onsubmit={handleUpdateProfessional}>
        <label>
          Nombre completo
          <input type="text" bind:value={editProfName} required />
        </label>
        <label>
          Cédula profesional
          <input type="text" bind:value={editProfLicense} required />
        </label>
        <div class="btn-row">
          <button type="submit" class="primary" disabled={vaultStore.isLoading}>
            Guardar cambios
          </button>
          <button type="button" onclick={closeEditProfile}>Cancelar</button>
        </div>
      </form>

      <hr class="divider" />

      <h3>Cambiar contraseña de acceso</h3>
      <p class="muted">
        Útil especialmente si ingresaste con tu llave de recuperación. Tu llave de recuperación
        impresa seguirá funcionando igual.
      </p>
      {#if passwordChanged}
        <div class="alert alert-success" role="status">Contraseña actualizada correctamente.</div>
      {/if}
      <form class="form-stack" onsubmit={handleChangePassword}>
        <label>
          Nueva contraseña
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
        <div>
          <button type="submit" disabled={vaultStore.isLoading}>
            Actualizar contraseña
          </button>
        </div>
      </form>
    </section>
  </main>
{:else if activeTab === 'backup' || activeTab === 'restore'}
  <BackupRestoreView
    mode={activeTab}
    onSwitchMode={(next) => {
      activeTab = next;
      localError = '';
      vaultStore.clearError();
    }}
  />
{:else}
  <main class="workspace-body">
    {#if localError || vaultStore.error}
      <div class="alert alert-error" role="alert">{localError || vaultStore.error}</div>
    {/if}

    {#if !vaultStore.professional}
      <section class="card card-narrow" style="margin: 0 auto;">
        <h2>Tus datos profesionales</h2>
        <p class="muted">
          Estos datos identificarán tus expedientes y tus notas clínicas.
        </p>
        <form class="form-stack" onsubmit={handleCreateProfessional}>
          <label>
            Nombre completo
            <input type="text" bind:value={profName} placeholder="Nombre y apellidos" required />
          </label>
          <label>
            Cédula profesional
            <input type="text" bind:value={profLicense} placeholder="Número de cédula" required />
          </label>
          <button type="submit" class="primary" disabled={vaultStore.isLoading}>
            Guardar perfil
          </button>
        </form>
      </section>
    {:else}
      <div class="grid-two">
        <aside class="card">
          <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 0.75rem;">
            <h2 style="margin: 0;">Pacientes</h2>
            <button type="button" onclick={() => (showNewPatient = !showNewPatient)}>
              {showNewPatient ? 'Cancelar' : '+ Nuevo'}
            </button>
          </div>

          {#if showNewPatient}
            <form class="form-stack" style="margin-bottom: 1rem;" onsubmit={handleCreatePatient}>
              <label>
                Nombre completo
                <input type="text" bind:value={patientName} placeholder="Nombre y apellidos" required />
              </label>
              <label>
                CURP
                <input
                  type="text"
                  value={patientCurp}
                  oninput={handleCurpInput}
                  placeholder="Opcional"
                  maxlength="18"
                />
              </label>
              <label>
                Fecha de nacimiento
                <input
                  type="text"
                  inputmode="numeric"
                  value={patientBirthDate}
                  oninput={handleBirthDateInput}
                  placeholder="AAAA-MM-DD"
                  maxlength="10"
                />
                <span class="field-hint">Opcional. Escribe solo números y los guiones se agregan solos.</span>
              </label>
              <button type="submit" class="primary" disabled={vaultStore.isLoading}>
                Registrar paciente
              </button>
            </form>
            <hr class="divider" />
          {/if}

          {#if vaultStore.patients.length === 0}
            <p class="muted">Aún no hay expedientes registrados. Usa el botón <strong>+ Nuevo</strong> para agregar el primero.</p>
          {:else}
            <ul class="patient-list">
              {#each vaultStore.patients as patient (patient.id)}
                <li>
                  <button
                    type="button"
                    class={['patient-item', { selected: vaultStore.selectedPatientId === patient.id }]}
                    onclick={() => handleSelectPatient(patient.id)}
                  >
                    <strong>{patient.full_name}</strong>
                    <span class="muted">{patient.folio}</span>
                  </button>
                </li>
              {/each}
            </ul>
          {/if}
        </aside>

        <section class="card">
          {#if !vaultStore.selectedPatient}
            <h2>Selecciona o registra un expediente</h2>
            <p class="muted">
              Aquí podrás crear y consultar las notas de evolución de cada paciente.
            </p>
          {:else}
            <div style="display: flex; justify-content: space-between; align-items: baseline; flex-wrap: wrap; gap: 0.5rem;">
              <h2 style="margin: 0;">{vaultStore.selectedPatient.full_name}</h2>
              <span class="badge">{vaultStore.selectedPatient.folio}</span>
            </div>
            <p class="muted" style="margin-top: 0.25rem;">
              {#if vaultStore.selectedPatient.curp}
                CURP: {vaultStore.selectedPatient.curp}
              {/if}
              {#if vaultStore.selectedPatient.birth_date}
                {#if vaultStore.selectedPatient.curp} · {/if}
                Nacimiento: {vaultStore.selectedPatient.birth_date}
              {/if}
            </p>

            <hr class="divider" />

            <h3>Notas de evolución</h3>
            {#if vaultStore.notes.length === 0}
              <p class="muted">Sin notas todavía para este expediente.</p>
            {:else}
              <div class="note-list">
                {#each vaultStore.notes as note (note.id)}
                  <article class="note-item">
                    <div class="note-meta">
                      <span>Sesión: {formatUtcForDisplay(note.session_at)}</span>
                      <span class="badge badge-draft">Borrador</span>
                    </div>
                    <p class="note-body">{note.content}</p>
                    {#if note.plan_updates}
                      <p class="muted" style="margin: 0.45rem 0 0;">
                        <strong>Plan:</strong> {note.plan_updates}
                      </p>
                    {/if}
                  </article>
                {/each}
              </div>
            {/if}

            <hr class="divider" />

            <h3>Nueva nota</h3>
            <p class="muted">
              Las notas se guardan por ahora como borrador.
            </p>
            <form class="form-stack" onsubmit={handleCreateDraftNote}>
              <label>
                Fecha y hora de la sesión
                <input type="datetime-local" bind:value={noteSessionAt} />
              </label>
              <label>
                Contenido de la nota
                <textarea
                  bind:value={noteContent}
                  placeholder="Describe la evolución de la sesión..."
                  required
                ></textarea>
              </label>
              <label>
                Acuerdos o plan
                <input type="text" bind:value={notePlan} placeholder="Opcional" />
              </label>
              <div>
                <button type="submit" class="primary" disabled={vaultStore.isLoading}>
                  Guardar borrador
                </button>
              </div>
            </form>
          {/if}
        </section>
      </div>
    {/if}
  </main>
{/if}
