# Changelog

Todos los cambios relevantes de este proyecto se documentan en este archivo.

El formato está basado en [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/),
y este proyecto adhiere a [Semantic Versioning](https://semver.org/lang/es/).

## [Unreleased]

### Added
- Empaquetado Windows per-user (`build/windows/installer.nsi`): instalador NSIS en español sin permisos de administrador (`%LOCALAPPDATA%\Programs\Edda`), verificación de WebView2, preservación obligatoria de la bóveda clínica (`%LOCALAPPDATA%\Edda`) al desinstalar, generación de `edda-setup-windows-amd64.exe` + `SHA256SUMS.txt` y artifact descargable en `.github/workflows/ci.yml`, más job `draft-release` en tags `v*` (manteniendo firma Minisign offline per ADR-0006) y checklist manual en `docs/validation/hito-0-windows-vm.md`.
- Integración de escritorio **Wails v3 (`v3.0.0`)**:
  - `cmd/edda/desktop_wails.go` (`DesktopService` con diálogos nativos `PickDirectory`, `PickBackupFile` y `PickManifestFile`, cierre limpio en `OnShutdown` llamando a `appSvc.Lock()` y ventana nativa de Edda) y `cmd/edda/desktop_headless.go` (mantiene `--self-check` funcionando con `CGO_ENABLED=0` en Linux).
  - `frontend/assets_embed.go` (`-tags desktop`) y `frontend/assets_stub.go` para no exigir `frontend/dist` al ejecutar `go test ./...`.
  - Bindings TypeScript generados con `wails3 generate bindings -ts -i -b` en `frontend/src/bindings/`, adaptador `frontend/src/lib/wails-adapter.ts` y detección dinámica de `/wails/runtime.js` en `frontend/src/main.ts` (conservando el modo vista previa en navegador).
  - Configuración base en `build/config.yml` con identificador `com.ouarit.edda`.
- `frontend/`: Implementadas las pantallas mínimas del Hito 0 en Svelte 5 + TypeScript usando `bun` (`frontend/bun.lock`), cliente IPC tipado (`ipc-client.ts`) con adaptador de vista previa en memoria, tarjeta imprimible para llave de recuperación (`@media print`), validaciones, formato de fechas UTC y pruebas unitarias con `bun test`.
- `.github/workflows/ci.yml`: Activado el job `frontend-verify` (`oven-sh/setup-bun` `v2.2.0` fijado por SHA, `bun install --frozen-lockfile`, `bun run check`, `bun test` y `bun run build`).
- `internal/auth`: Implementado gestor de sesión de bóveda (`Manager`, estados `uninitialized`/`incomplete`/`locked`/`unlocked`, `InitVault` con rollback ante fallo, `UnlockWithPassword`, `UnlockWithRecoveryKey`, `ChangePassword`, `Lock` idempotente con `Zeroize` y cierre limpio de SQLite, `WithSession` serializado y `DefaultVaultDir` para Windows `%LOCALAPPDATA%\Edda` y Linux/XDG) con pruebas unitarias e integración en Linux.
- `internal/app`: Implementada fachada de servicio de aplicación lista para bindings Wails v3 del Hito 0 (`ADR-0003`) con DTOs JSON sin PHI, notas estrictamente en borrador, respaldo cifrado y restauración en ruta limpia, más pruebas de ciclo completo y verificación de cero fuga de PHI en errores.
- `internal/clinical`: Agregados `GetProfessional` (`ErrProfessionalNotFound`) y `ListPatients` para soportar el flujo vertical del Hito 0.
- Definición inicial de gobernanza y documentación base del proyecto:
  - `README.md` con alcance, Hito 0 y tabla de madurez.
  - `STACK.md` fijando arquitectura local-first con Go 1.26+, Wails v3, Svelte 5, `ncruces/go-sqlite3` (`vfs/xts` AES-XTS-256) y `filippo.io/age`.
  - `COMPLIANCE_MX.md` con investigación normativa mexicana vigente (NOM-004-SSA3-2012, NOM-024-SSA3-2012, LFPDPPP 2025, Reforma LGS Salud Digital enero 2026, secreto profesional, NOM-046-SSA2-2005 y NOM-151-SCFI-2016) y matriz de responsabilidades.
  - `CONVENTIONS.md` con nomenclaturas de archivos, código, SQLite, respaldos, exportaciones, commits, ramas y versiones.
  - `AGENTS.md` con reglas de veracidad, seguridad clínica (cero fuga de PHI), inmutabilidad de notas y aislamiento laboral.
- Licencia oficial **GNU AGPLv3** (`LICENSE`) y `.gitignore` endurecido para prevenir commits accidentales de bases de datos, llaves o archivos con PHI.
- Seis Registros de Decisiones de Arquitectura (`docs/adr/0001` a `0006`) fijando:
  - `ADR-0001`: *Envelope encryption* con dos *key slots* (`slot_password.bin` con Argon2id + AEAD y `slot_recovery.age` con X25519).
  - `ADR-0002`: Respaldo y restauración sin temporales con PHI en claro en disco (prototipo en Hito 0 verificando encabezado `SQLite format 3\0` y escritura atómica).
  - `ADR-0003`: Corte entre Hito 0 (`v0.1.0`, *walking skeleton* con notas solo en borrador) y MVP candidato a validación (`v1.0.0`).
  - `ADR-0004`: Modelo de un solo profesional titular por bóveda (`professionals`, `ON DELETE RESTRICT`, snapshot inmutable del firmante).
  - `ADR-0005`: Consentimientos firmados en papel registrados solo como metadatos de referencia en MVP (sin BLOBs en SQLite).
  - `ADR-0006`: Firma de releases con Minisign (`SHA256SUMS.txt.minisig`) y repositorio en GitHub personal con Actions fijadas por SHA.
- Núcleo backend Go para el Hito 0 (`go.mod`, `cmd/edda` con `--self-check`, paquetes `internal/crypto`, `internal/db`, `internal/backup`, `internal/clinical`, `migrations/0001_initial_schema.sql` y motor dinámico `migrations/embed.go`), probado en Linux; stubs de arquitectura para `internal/auth`, `internal/audit`, `internal/diag`, `internal/exporter` y estructura base de `frontend/` (integración Wails v3, lockfile de frontend e instalador Windows aún pendientes).
- Workflow de CI en `.github/workflows/ci.yml` con permisos `contents: read`, acciones fijadas por SHA completo (ADR-0006), jobs separados para Linux (`go vet`, `CGO_ENABLED=0 go test`, `go test -race`, fuzz smoke tests, `govulncheck`, `--self-check`) y Windows (`CGO_ENABLED=0`, `go vet`, `go test`, build y `--self-check` + `SHA256SUMS.txt`).

### Changed
- UX de `frontend/` (revisión de Hito 0): máscara automática `AAAA-MM-DD` y rechazo de fechas futuras en fecha de nacimiento, normalización a mayúsculas de CURP, edición del perfil profesional titular (`UpdateProfessional` en `internal/clinical` e `internal/app`) en su propia vista junto con cambio de contraseña de acceso, separación entre **Respaldos** y **Restaurar un respaldo**, limpieza de estado de respaldo/restauración al bloquear, confirmación y limpieza de borrador al cambiar de paciente (evita mezclar notas entre expedientes), rutas predeterminadas seguras (`Documentos\Respaldos Edda` y `%LOCALAPPDATA%\Edda` vía `internal/auth`), botones de explorador de archivos/carpetas (simulados en vista previa hasta integrar Wails v3), detección automática del archivo de verificación `.meta.json` y limpieza de jerga técnica en etiquetas de UI.
- Actualizados `README.md`, `docs/adr/README.md` y `ADR-0003` para reflejar el estado real tras el run `51528525502`: núcleo backend y CI probados en Linux y Windows; `internal/auth` e `internal/app` probados en Linux (pendientes de CI de Windows); Wails v3, frontend e instalador en VM limpia pendientes.
- Actualizados `README.md`, `CONVENTIONS.md`, `docs/adr/README.md` y ADRs `0001`–`0003` para reflejar con veracidad el estado real: núcleo backend probado en Linux vs. integración Wails v3, frontend y validación en Windows pendientes.
- Renombrado del proyecto a **Edda** con slug de repositorio `edda-expediente`:
  - Actualizados `README.md`, `STACK.md`, `AGENTS.md`, `CONVENTIONS.md` y `COMPLIANCE_MX.md`.
  - Ajustadas las convenciones de rutas y archivos generados en `CONVENTIONS.md`: `cmd/edda/`, `%LOCALAPPDATA%\Edda\vault.db`, `edda-backup_<timestamp>_<id8>_v<schema>.*` y `edda-diag_*`.

### Fixed
- `cmd/edda` y `build/windows/installer.nsi` (revisión de Paso 5): cambiado a `application.BundledAssetFileServer` (con `DisableLogging: true`) para servir `/wails/runtime.js` en builds de producción, manejo silencioso de cancelación en diálogos nativos de Windows (`isDialogCancelled`), instancia única (`SingleInstanceOptions`), desactivación explícita de autofill/autoguardado de contraseñas en WebView2, flag `--vault-dir` para abrir bóvedas restauradas sin sobrescribir la actual, y endurecimiento de `installer.nsi` (`SetShellVarContext current`, `SetRegView 64`, `SetOutPath "$LOCALAPPDATA"` antes de `RMDir "$INSTDIR"`, metadatos `VIProductVersion`/`VIAddVersionKey`, detección de WebView2 en rama nativa de 64 bits y acentos Unicode en español).
- `.github/workflows/ci.yml`: lectura de versión vía `$env:GITHUB_REF` / `$env:GITHUB_REF_NAME` (evita interpolación directa en PowerShell), `$ErrorActionPreference = "Stop"` + `$PSNativeCommandUseErrorActionPreference = $true`, compilación de `edda.exe` con `-tags "desktop,production"` y paso de `/DAPP_VI_VERSION` numérico de 4 partes a `makensis`.
- `internal/db`: Validación explícita con `os.Lstat` (`ErrVaultSymlink`) para rechazar symlinks en `vault.db` (incluyendo symlinks rotos), canonicalización del directorio padre con `filepath.EvalSymlinks` y omisión de `sqlite3.OPEN_NOFOLLOW` solo en Windows (donde `ncruces/go-sqlite3` compara `link != path` y genera falsos `SQLITE_OK_SYMLINK` con `/` y nombres cortos 8.3 como `RUNNER~1`); agregada prueba `TestVaultSymlinkHandling`.
- `.github/workflows/ci.yml`: Actualizadas las acciones fijadas por SHA a `actions/checkout` `v7.0.1` y `actions/setup-go` `v7.1.0` para resolver las advertencias de deprecación de Node.js 20 y el error 400 del servicio de caché en Windows.
- `internal/db`: En `buildXTSURI`, se estableció `OmitHost: true` en `url.URL` para evitar que rutas Windows (`C:\...`) se serialicen como `file://C:/...` (interpretadas por SQLite como ruta UNC `//C:/...`); agregada prueba unitaria `TestBuildXTSURI`.
- `internal/crypto` e `internal/backup`: Agregado helper `RenameFile` (`rename_windows.go` / `rename_other.go` / `rename.go`) con reintentos acotados y *jitter* en Windows ante `ERROR_ACCESS_DENIED` y `ERROR_SHARING_VIOLATION` transitorios en reemplazos atómicos concurrentes (reutilizado en `AtomicWriteFile` y `internal/backup`); pendiente de validación en CI de Windows.
- `internal/backup`: `RestoreToNewVault` ahora exige directorio destino vacío o inexistente, valida manifiesto obligatorio y compatibilidad de esquema antes de tocar disco, ejecuta staging completo (`vault.db` + `fsync` + slots) y realiza rollback limpio ante cualquier fallo, evitando destruir bóvedas existentes.
- `internal/db`: Separación explícita entre `CreateEncrypted` (falla con `ErrVaultAlreadyExists` si ya existe) y `OpenEncrypted` (falla con `ErrVaultNotFound` y `OPEN_READWRITE` sin `OPEN_CREATE`, evitando crear silenciosamente una bóveda vacía).
- `internal/db`: Serialización mediante `sync.Mutex` (`WithConn` / `WithTx`) sin exponer la conexión SQLite cruda, y motor de migraciones dinámico multi-versión con protección contra downgrade y pruebas de rollback.
- `internal/backup`: Nombres de respaldo con sufijo aleatorio de 8 hex y archivos temporales únicos por operación (`os.CreateTemp`) para evitar colisiones concurrentes o dentro del mismo segundo; eliminación del `.sqlite.age` huérfano si falla la escritura del manifiesto; snapshot único en memoria vía `serdes.Serialize` sin copias redundantes sin limpiar.
- `internal/clinical`: Generación atómica de folios vía tabla `folio_sequences` en transacción (`WithTx`), validación/normalización estricta de `session_at` a RFC 3339 UTC y `birth_date`, y cumplimiento del invariante de un solo profesional titular tanto en código como mediante triggers SQLite (`trg_professionals_single_owner`, `trg_professionals_no_delete`).

### Security
- `go.mod`: Elevada la versión mínima de Go de `1.26.0` a `1.26.12` para corregir `GO-2026-4601` (y parches de seguridad posteriores de la rama 1.26) en el CI.
- `internal/crypto`: Cotas máximas y mínimas en parámetros Argon2id (16–512 MiB, 1–16 iteraciones, 1–16 hilos) para prevenir DoS/OOM con archivos `slot_password.bin` manipulados; verificación criptográfica de correspondencia con `slot_recovery.age` (`VerifyVaultKeys`) en `ChangeMasterPassword` y `CreateEncryptedBackup`; limpieza de `slot_password.bin` si falla la escritura de `slot_recovery.age`; archivos temporales únicos en `AtomicWriteFile`.
- `migrations/0001_initial_schema.sql`: Agregados triggers append-only en `backup_runs` y cobertura de pruebas automatizadas para todos los triggers de inmutabilidad (`evolution_notes`, `note_addenda`, `audit_events`, `backup_runs`, `professionals`) y restricciones `CHECK` / `ON DELETE RESTRICT`.
- Pruebas de seguridad ampliadas en `internal/crypto`, `internal/db`, `internal/clinical`, `internal/backup` y `cmd/edda`, incluyendo escaneo completo de árbol de directorios (bóveda origen, respaldos y bóveda restaurada) para verificar cero PHI en claro y cero `.tmp`, escenarios negativos de corrupción/manipulación/rollback y pruebas fuzz para parser de slots y ULID.
- Establecida política de cero datos reales en pruebas, prohibición de logs con PHI, inmutabilidad de notas firmadas (solo adendas) y respaldo cifrado verificado antes de migraciones.
