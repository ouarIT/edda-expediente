# Nomenclaturas y Convenciones (`CONVENTIONS.md`)

Este documento estandariza cómo se nombran archivos, código, tablas de base de datos, respaldos, exportaciones, ramas y commits en **Edda** (`edda-expediente`).

---

## 1. Estructura del repositorio

```text
edda-expediente/
├── AGENTS.md
├── CHANGELOG.md
├── COMPLIANCE_MX.md
├── CONVENTIONS.md
├── LICENSE                  # AGPLv3
├── README.md
├── STACK.md
├── cmd/
│   └── edda/                # Punto de entrada Wails v3 / CLI de verificación
├── internal/
│   ├── audit/               # Bitácora inmutable (append-only)
│   ├── auth/                # Argon2id, desbloqueo de bóveda, timeout
│   ├── backup/              # VACUUM INTO + age + verificación de restauración
│   ├── clinical/            # Pacientes, historia clínica, notas, adendas, consentimientos
│   ├── crypto/              # Manejo de llaves, recuperación imprimible
│   ├── db/                  # Conexión ncruces/go-sqlite3 (vfs/xts) y migraciones
│   ├── diag/                # Exportador de diagnóstico sanitizado (sin PHI)
│   └── exporter/            # Exportación portable PDF + JSON
├── migrations/              # SQL numerado: 0001_initial_schema.sql
├── frontend/                # Svelte 5 + TypeScript + Vite
│   └── src/
│       ├── lib/
│       │   ├── components/  # Componentes reutilizables (PascalCase.svelte)
│       │   └── stores/      # Estado reactivo (*.svelte.ts)
│       └── routes/          # Vistas principales
├── build/                   # Recursos de empaquetado (Windows NSIS/MSI, íconos)
├── docs/                    # Plantillas y decisiones de arquitectura
│   └── adr/                 # Architecture Decision Records (NNNN-descripcion.md)
└── .github/workflows/       # CI Windows (primario) y Linux (acciones fijadas por SHA)
```

---

## 2. Código y archivos

### Go (`cmd/`, `internal/`)
- **Paquetes:** `lowercase`, una sola palabra corta, sin guiones bajos (`audit`, `backup`, `clinical`, `crypto`).
- **Archivos:** `snake_case.go` y `snake_case_test.go`.
- **Identificadores exportados:** `PascalCase`; internos: `camelCase`. Acrónimos consistentes (`ID`, `CURP`, `UTC`, `PDF`, `JSON`, `PHI`).
- **Errores:** Siempre envolver con contexto técnico (`fmt.Errorf("backup: create snapshot: %w", err)`), **nunca** incluir datos de pacientes en strings de error.
- **Fechas y horas:** Internamente siempre **UTC** en formato **ISO 8601 / RFC 3339** (`2026-12-23T19:30:00Z`). La conversión a hora local (`America/Mexico_City` u otra del sistema) ocurre solo en la capa de presentación o al imprimir el PDF (indicando zona horaria explícita).

### Frontend (Svelte 5 + TypeScript)
- **Componentes Svelte:** `PascalCase.svelte` (ej. `EvolutionNoteForm.svelte`, `BackupBanner.svelte`).
- **Módulos TS / utilidades:** `kebab-case.ts` (ej. `date-format.ts`, `ipc-client.ts`).
- **Stores:** `kebab-case.svelte.ts`.
- **Idioma de UI:** Español de México (claro, profesional, sin jerga innecesaria de sistemas para el psicólogo).
- **Idioma del código:** Inglés para identificadores técnicos (`patient_id`, `CreateEvolutionNote`, `audit_events`) y español para documentos normativos/usuario (`COMPLIANCE_MX.md`, etiquetas de UI, plantillas clínicas).

---

## 3. Base de datos SQLite

- **Tablas:** `snake_case` en **plural** (`professionals`, `patients`, `clinical_histories`, `evolution_notes`, `note_addenda`, `informed_consents`, `audit_events`, `backup_runs`, `schema_migrations`).
  - **Modelo de profesional único (MVP):** Sin tablas `users` ni `roles` en `0001_initial_schema.sql`. La tabla `professionals` guarda `id` (ULID), `full_name`, `professional_license`, `created_at` y `updated_at`.
  - **Integridad de autoría:** `professional_id` usa `ON DELETE RESTRICT` (`NULL` permitido únicamente en `audit_events` y `backup_runs` para eventos de sistema previos al onboarding). `evolution_notes` y `note_addenda` guardan un snapshot inmutable de nombre y cédula del firmante al cerrar.
  - **Consentimientos sin BLOBs:** `informed_consents` almacena únicamente metadatos de referencia (con `document_type` restringido vía `CHECK` si agrupa consentimiento informado y aviso de privacidad). Prohibido almacenar BLOBs escaneados en SQLite.
- **Columnas:** `snake_case` en inglés:
  - Claves primarias: `id` usando **ULID** (ordenable cronológicamente, opaco, sin exponer conteo secuencial).
  - Claves foráneas: `<entidad_singular>_id` (`patient_id`, `evolution_note_id`).
  - Marcas de tiempo: `created_at`, `closed_at`, `signed_at` (TEXT en RFC 3339 UTC).
  - Campos de estado: `status` con valores restringidos vía `CHECK (...)` (ej. `'draft'`, `'closed'`).
- **Migraciones:** `migrations/NNNN_descripcion_corta.sql` (4 dígitos con ceros a la izquierda, ej. `0001_initial_schema.sql`, `0002_add_cie10_catalog.sql`).
  - Cada migración es inmutable una vez publicada en un tag; nunca se edita una migración ya liberada.
- **Restricciones de inmutabilidad:** Las tablas `evolution_notes` (cuando `status = 'closed'`), `note_addenda` y `audit_events` deben protegerse con triggers SQLite (`BEFORE UPDATE` / `BEFORE DELETE` con `RAISE(ABORT, ...)`).

---

## 4. Nomenclatura de archivos generados por la app

> **Regla de privacidad:** Ningún archivo de respaldo o diagnóstico debe contener el nombre del paciente ni diagnósticos en el nombre del archivo.

| Tipo de archivo | Formato de nombre | Ejemplo |
|---|---|---|
| **Base de datos local** | `vault.db` | `%LOCALAPPDATA%\Edda\vault.db` |
| **Ranura de contraseña (*Key Slot 1*)** | `slot_password.bin` | `%LOCALAPPDATA%\Edda\slot_password.bin` (DEK + llave privada `age` cifradas con KEK Argon2id) |
| **Ranura de recuperación (*Key Slot 2*)** | `slot_recovery.age` | `%LOCALAPPDATA%\Edda\slot_recovery.age` (DEK cifrada con llave pública `age`) |
| **Respaldo cifrado (atómico)** | `edda-backup_<YYYYMMDDTHHMMSSZ>_<id8>_v<schema>.sqlite.age` | Sufijo aleatorio de 8 hex evita colisiones en el mismo segundo; se escribe a temporal único (`os.CreateTemp`) + `fsync` + `rename` atómico |
| **Manifiesto de respaldo** | `edda-backup_<YYYYMMDDTHHMMSSZ>_<id8>_v<schema>.meta.json` | Contiene nombre de archivo, SHA-256 del `.age`, versión de app, versión de esquema y fecha UTC (sin PHI). |
| **Exportación de expediente (PDF)** | `expediente_<FOLIO>_<YYYYMMDD>.pdf` | `expediente_EXP-2026-0001_20261223.pdf` |
| **Exportación portable (JSON)** | `expediente_<FOLIO>_<YYYYMMDD>.json` | `expediente_EXP-2026-0001_20261223.json` |
| **Paquete de diagnóstico (sin PHI)** | `edda-diag_<YYYYMMDDTHHMMSSZ>.zip` | `edda-diag_20261223T195000Z.zip` |
| **Folio interno de expediente** | `EXP-<YYYY>-<NNNN>` | `EXP-2026-0001` (legible para el consultorio, independiente del ULID interno). |

---

## 5. Git, commits y versionado

### Ramas
- `main`: rama protegida, siempre compilable y con pruebas en verde.
- Ramas de trabajo: `<tipo>/<descripcion-kebab>`:
  - `feat/backup-age-restore`
  - `fix/windows-sqlite-lock`
  - `docs/compliance-mx-update`
  - `chore/ci-windows-runner`

### Commits (Conventional Commits)
Formato: `<tipo>(<alcance opcional>): <descripción imperativa en minúsculas>`

Tipos permitidos:
- `feat`: nueva funcionalidad
- `fix`: corrección de error
- `security`: corrección o endurecimiento de seguridad
- `docs`: documentación
- `test`: pruebas
- `refactor`: refactorización sin cambio funcional
- `ci`: cambios en pipelines de CI/CD
- `chore`: mantenimiento general

Ejemplos:
- `feat(backup): add age-encrypted snapshot and restore verification`
- `security(db): block update and delete on closed evolution notes via trigger`
- `docs(compliance): document LGS digital health reform 2026 scope`

### Versionado (SemVer 2.0.0)
- `v0.x.y`: desarrollo previo a validación real (`v0.1.0` = Hito 0 *walking skeleton* validado en Windows limpio; no apto para datos reales).
- `v1.0.0`: solo después de pruebas estables en Windows limpio, auditoría de respaldo/restauración y revisión legal de plantillas base.
- Todo release debe publicar archivo `SHA256SUMS.txt` y firma criptográfica **Minisign** (`SHA256SUMS.txt.minisig`, llave privada resguardada *offline*).
