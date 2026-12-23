# Registros de Decisiones de Arquitectura (ADRs)

Este directorio documenta las decisiones técnicas, de seguridad y de alcance tomadas en **Edda** (`edda-expediente`).

| ID | Título | Estado | Fecha |
|---|---|---|---|
| [ADR-0001](./0001-key-hierarchy-envelope-encryption.md) | Jerarquía de llaves con cifrado de sobre (*envelope encryption*) y dos *key slots* | Aceptado (probado en Linux; pendiente Windows) | 2026-12-23 |
| [ADR-0002](./0002-no-plaintext-phi-temp-files-backup-restore.md) | Respaldo y restauración sin archivos temporales con PHI en claro en disco | Aceptado (prototipo verificado en Linux; Online Backup API seleccionada; pendiente Windows) | 2026-12-23 |
| [ADR-0003](./0003-milestone-0-walking-skeleton-vs-mvp.md) | Corte de alcance entre Hito 0 (`v0.1.0`) y MVP candidato a validación (`v1.0.0`) | Aceptado (núcleo backend probado en Linux; Wails v3 e instalador Windows pendientes) | 2026-12-23 |
| [ADR-0004](./0004-single-professional-vault-model.md) | Modelo de un solo profesional titular por bóveda en el MVP | Aceptado | 2026-12-23 |
| [ADR-0005](./0005-paper-consent-metadata-only-in-mvp.md) | Registro documental de consentimientos en papel (solo metadatos, sin BLOBs en SQLite) | Aceptado | 2026-12-23 |
| [ADR-0006](./0006-minisign-release-signing-and-github-repo.md) | Firma de releases con Minisign y alojamiento en GitHub personal | Aceptado | 2026-12-23 |
