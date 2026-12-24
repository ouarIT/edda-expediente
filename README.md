# Edda (`edda-expediente`)

**Edda** — Expediente clínico psicológico, local y cifrado.

Aplicación de escritorio **local-first** de código abierto para la gestión de expedientes clínicos psicológicos en consultorios particulares en México, diseñada con enfoque en privacidad, respaldos cifrados verificables y alineación técnica con la normativa mexicana vigente.

> **Estado actual:** Hito 0 completo en código (backend Go con cifrado de sobre, SQLite AES-XTS, esquema/triggers, sesión, servicio de aplicación, respaldo/restauración `age`, frontend Svelte 5 con `bun`, integración Wails v3 e instalador NSIS per-user) y CI pasando en **Linux, Frontend y Windows** (incluyendo build de producción `edda.exe` e instalador `edda-setup-windows-amd64.exe` en run `51539910140`). **Pendiente:** validación manual en **VM Windows limpia** ([checklist](./docs/validation/hito-0-windows-vm.md)) y controles de MVP (`v1.0.0`, incluyendo bitácora activa en `internal/audit`). **NO apto para expedientes reales ni pacientes reales.**

## Por qué «Edda»

El nombre toma referencia de las *Eddas*, los antiguos manuscritos nórdicos que preservaron relatos y memoria oral a lo largo del tiempo. Refleja el propósito del proyecto: resguardar de forma íntegra, ordenada y duradera la historia clínica de un consultorio sin depender de servidores externos.

## Objetivo del proyecto

1. **Meta técnica inicial (Hito 0 / MVP):** Un instalador `.exe` para Windows que, en una laptop limpia y sin intervención del desarrollador, permita:
   - Crear un expediente y una nota clínica con datos ficticios.
   - Generar un respaldo cifrado con `age`.
   - Restaurar ese respaldo en otra máquina de forma guiada y verificable.
2. **Propósito:** Proyecto de portafolio enfocado en ingeniería de confiabilidad, seguridad aplicada, operación reproducible y traducción de requisitos legales a controles técnicos, con vocación social para consultorios pequeños.

## Mapa de documentación

| Documento | Contenido |
|---|---|
| [STACK.md](./STACK.md) | Arquitectura, stack oficial, cifrado, respaldos, soporte de plataformas y fuera de alcance. |
| [COMPLIANCE_MX.md](./COMPLIANCE_MX.md) | Investigación del marco legal mexicano (NOM-004, NOM-024, LFPDPPP 2025, LGS 2026, secreto profesional) y matriz de responsabilidades. |
| [CONVENTIONS.md](./CONVENTIONS.md) | Nomenclaturas de archivos, código Go/Svelte, SQLite, respaldos, commits, ramas y versiones. |
| [AGENTS.md](./AGENTS.md) | Reglas obligatorias para agentes de IA y colaboradores (seguridad, veracidad, límites de alcance). |
| [docs/adr/README.md](./docs/adr/README.md) | Registros de Decisiones de Arquitectura (ADRs) vigentes. |
| [CHANGELOG.md](./CHANGELOG.md) | Historial de cambios siguiendo Keep a Changelog y SemVer. |

## Estado de madurez (Disciplina de veracidad)

| Componente | Estado | Notas |
|---|---|---|
| Documentación base, ADRs y mapa normativo | **Definido** | Pendiente de revisión legal formal para textos dirigidos a pacientes. |
| Cifrado de sobre (`internal/crypto`: Argon2id + XChaCha20-Poly1305 + `age` 2 slots) | **Probado en CI (Linux + Windows)** | Pruebas unitarias, manipulación de header/AAD, `RenameFile` con reintento NTFS y fuzzing pasando en Linux y `windows-latest`. |
| Base de datos cifrada (`internal/db`, `migrations`, `internal/clinical`: AES-XTS + triggers) | **Probado en CI (Linux + Windows)** | Pruebas de `CreateEncrypted`/`OpenEncrypted`, symlinks (`os.Lstat`), migraciones, concurrencia y triggers de inmutabilidad pasando en Linux y `windows-latest`. |
| Respaldo cifrado (`internal/backup`: Online Backup API + `age`) y restauración en ruta limpia | **Probado en CI (Linux + Windows)** | Ciclo completo + escaneo de cero PHI en claro en disco y pruebas de fallo/rollback pasando en Linux y `windows-latest`. |
| CI (`.github/workflows/ci.yml`: Linux + Windows sin CGO) | **Probado en CI (Linux + Windows)** | Go `1.26.12`, acciones fijadas por SHA (`checkout` `v7.0.1`, `setup-go` `v7.1.0`), `govulncheck`, `-race`, fuzzing y `--self-check` en verde sin warnings. |
| Sesión de bóveda y servicio de aplicación (`internal/auth`, `internal/app`) | **Probado en CI (Linux + Windows)** | Ciclo de vida (`uninitialized`/`incomplete`/`locked`/`unlocked`), `Zeroize`, DTOs sin PHI y fachada lista para bindings Wails v3 pasando en run `51531633657`. |
| Frontend Svelte 5 (`frontend/` con `bun`, `bun.lock` y pruebas) | **Probado en CI (Linux)** | Pantallas mínimas del Hito 0, llave imprimible, `svelte-check`, `bun test`, `vite build` y bindings Wails v3 pasando en `frontend-verify`. |
| Integración de escritorio Wails v3 (`cmd/edda`, `build/config.yml`) | **Probado en CI (Linux + Windows)** | Ventana nativa probada manualmente en CachyOS (GTK4/WebKitGTK 6) y binario GUI `edda.exe` (`-tags desktop`, `CGO_ENABLED=0`) compilado en `windows-latest` (run `51538444281`). |
| Bitácora de auditoría (`internal/audit`, tablas `audit_events` y `backup_runs`) | **Esquema probado / Pendiente MVP** | Tablas y triggers *append-only* cubiertos por pruebas en `0001_initial_schema.sql`; el registro activo desde la app corresponde al Control #2 (`v1.0.0`, Paso 7). |
| Empaquetado Windows (`.exe` NSIS) y validación en VM limpia | **Probado en CI / Pendiente VM** | Instalador per-user (`edda-setup-windows-amd64.exe`, 13.4 MB) generado y subido como artifact en run `51539910140`; **pendiente de validación manual en VM Windows limpia** ([hito-0-windows-vm.md](./docs/validation/hito-0-windows-vm.md)). |
| Certificación DGIS (NOM-024-SSA3-2012) | **No aplica / No certificado** | Proyecto comunitario; no cuenta con dictamen de la DGIS. |

## Licencia

Este proyecto se distribuye bajo la licencia **GNU Affero General Public License v3.0 (AGPLv3)**.  
El software se entrega "tal cual", sin garantías de ningún tipo y **no sustituye asesoría jurídica ni clínica**.
