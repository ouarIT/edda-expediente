# Stack Tecnológico y Arquitectura (`STACK.md`)

Este documento fija las decisiones técnicas oficiales de **Edda** (`edda-expediente`). Cualquier cambio al stack principal requiere actualización explícita en este archivo y registro en `CHANGELOG.md`.

---

## 1. Principios de diseño

1. **Local-first, cero servidor que administrar:** La aplicación corre en la computadora del psicólogo sin exigir VPS, Docker, Nginx, certificados TLS ni puertos abiertos en red.
2. **Sin Electron:** Se utiliza el WebView nativo del sistema operativo para mantener instaladores pequeños (5–20 MB) y menor consumo de memoria.
3. **Tecnologías maduras y auditables:** Cero criptografía casera. Todas las primitivas criptográficas, motor de base de datos y formatos de respaldo provienen de bibliotecas reconocidas.
4. **Cero CGO:** El backend debe compilar en Go puro para evitar fricción de toolchains C/OpenSSL en Windows y facilitar compilación reproducible en CI.
5. **Seguridad por defecto y portabilidad:** Bloqueo de primer arranque hasta configurar respaldo (o registrar aceptación explícita de riesgo) y exportación abierta desde el día 1.

---

## 2. Stack oficial

| Capa | Tecnología | Justificación |
|---|---|---|
| **Contenedor de escritorio** | **Wails v3** (`v3.0.0+`, estable desde oct. 2026) | Usa WebView2 (Windows) y WebKitGTK 6 (Linux). Comunicación por IPC interno sin abrir puertos HTTP. |
| **Backend** | **Go 1.26+** | Binario único, tipado fuerte, excelente soporte estándar y alta auditabilidad del código de seguridad/respaldos. |
| **Frontend** | **Svelte 5 + TypeScript + Vite** | Ligero, baja huella de memoria en WebView2, bundle mínimo sin dependencias pesadas innecesarias. |
| **Base de datos** | **SQLite** vía `github.com/ncruces/go-sqlite3` | Go puro (sin CGO), compila limpio para Windows y Linux. |
| **Cifrado en reposo (BD)** | **`ncruces/go-sqlite3/vfs/xts` (AES-XTS-256)** | Cifrado transparente a nivel de página de 4 KiB sin depender de SQLCipher/CGO. Llave DEK aleatoria de 64 bytes (512 bits). *Nota:* AES-XTS brinda confidencialidad pero no autentica integridad de páginas (cubierta por triggers, bitácora y `age` en respaldos). |
| **Jerarquía y derivación de llaves** | ***Envelope encryption* (2 *key slots*) + Argon2id (`golang.org/x/crypto/argon2`)** | *Slot 1* (`slot_password.bin`): KEK derivada con Argon2id cifra de forma autenticada (AES-256-GCM o XChaCha20-Poly1305) la DEK y una copia de la llave privada `age`. *Slot 2* (`slot_recovery.age`): la llave pública `age` de recuperación cifra una segunda copia de la DEK. Ver [ADR-0001](./docs/adr/0001-key-hierarchy-envelope-encryption.md). |
| **Respaldos cifrados** | **Snapshot en memoria (sin PHI en disco) + `filippo.io/age`** | Prototipo obligatorio en Hito 0 para validar si `VACUUM INTO` hereda `vfs/xts` o si se usa *SQLite Online Backup API* hacia `:memory:` (verificando encabezado `SQLite format 3\0`). Stream directo a `age` con llave pública, escritura atómica (`tmp + fsync + rename`) y restauración en memoria. Ver [ADR-0002](./docs/adr/0002-no-plaintext-phi-temp-files-backup-restore.md). |
| **Migraciones SQL** | Migraciones versionadas embebidas (`embed.FS`) | Control estricto de esquema; **siempre** precedidas por respaldo automático y con capacidad de rollback. |
| **Exportación portable** | PDF (resumen/expediente) + JSON estructurado | Garantiza cumplimiento del resguardo de 5 años (NOM-004) y derechos ARCO sin *vendor lock-in*. |
| **CI/CD y distribución** | **GitHub Actions** (acciones fijadas por SHA, permisos mínimos) + **Minisign** | Build reproducible en runner **Windows** y Linux, pruebas de ciclo completo, `govulncheck` y publicación de `SHA256SUMS.txt` firmado con Minisign (llave privada *offline*). Ver [ADR-0006](./docs/adr/0006-minisign-release-signing-and-github-repo.md). |

### Nota honesta sobre consumo de RAM en Windows
Wails v3 usa **WebView2**, que internamente está basado en Chromium (`msedgewebview2.exe`). El consumo típico en reposo en Windows será de **~50–100 MB de RAM** (30–50% menos que Electron, y ~10× menor tamaño de instalador), no de cero megabytes. En Linux (WebKitGTK) el consumo es menor.

---

## 3. Arquitectura de alto nivel

```mermaid
flowchart LR
    UI["Frontend Svelte (WebView2 / WebKitGTK)"] -- "IPC interno Wails v3" --> App["Backend Go"]
    App --> Auth["Argon2id + Bloqueo por inactividad"]
    App --> DB["SQLite (ncruces/go-sqlite3 + vfs/xts)"]
    App --> Audit["Bitácora inmutable (append-only)"]
    App --> BK["Respaldo: VACUUM INTO + age"]
    BK --> Dest["Carpeta sincronizada (Drive/OneDrive) o medio externo"]
    App --> Exp["Exportador portable (PDF + JSON)"]
    App --> Diag["Diagnóstico sin PHI (solo métricas/errores técnicos)"]
```

### Controles técnicos obligatorios y corte Hito 0 vs. MVP
> El corte gradual entre el *walking skeleton* del **Hito 0 (`v0.1.0`)** y el **MVP candidato a validación (`v1.0.0`)** está formalizado en [ADR-0003](./docs/adr/0003-milestone-0-walking-skeleton-vs-mvp.md). El modelo de un solo profesional titular y el manejo documental sin BLOBs se detallan en [ADR-0004](./docs/adr/0004-single-professional-vault-model.md) y [ADR-0005](./docs/adr/0005-paper-consent-metadata-only-in-mvp.md).

1. **Inmutabilidad clínica (`v1.0.0`):** Una nota de evolución cerrada/firmada **no se edita ni borra** (`UPDATE`/`DELETE` prohibidos a nivel de aplicación y triggers SQLite). Toda corrección se guarda como **adenda vinculada** con fecha, hora, autor y snapshot inmutable de nombre/cédula. *(En Hito 0 solo se permiten notas en borrador hasta activar estos triggers).*
2. **Bitácora de auditoría (`v1.0.0`):** Registro automático *append-only* de inicio/cierre de sesión, creación/consulta/adenda/exportación de expedientes, respaldos y restauraciones.
3. **Bloqueo de primer arranque (`v1.0.0`):** La aplicación no permite registrar pacientes hasta que el usuario:
   - Configure un destino de respaldo y complete exitosamente una **prueba de respaldo + restauración**, **o**
   - Acepte explícitamente por escrito la operación sin respaldo (registrado en bitácora + banner permanente visible).
4. **Llave de recuperación impresa (desde Hito 0):** Al crear la bóveda inicial, se genera un par X25519 de `age` y se entrega la llave privada (`AGE-SECRET-KEY-1...`) en formato imprimible para resguardo físico del profesional.
5. **Actualizaciones seguras (`v1.0.0`):** Antes de ejecutar cualquier migración de esquema, la app genera un respaldo verificado del archivo de base de datos; si la migración falla, restaura el estado previo automáticamente.
6. **Diagnóstico sin datos clínicos (`v1.0.0`):** Cualquier paquete de soporte/logs exportable debe estar sanitizado por diseño y jamás incluir nombres, CURP, diagnósticos ni notas de pacientes.
7. **Límites honestos de memoria y SO:** El borrado en memoria (*zeroize*) en Go es *best-effort* debido al *garbage collector*. Evitar archivos temporales en claro en disco no protege contra volcados de RAM del SO (`pagefile.sys`, hibernación), por lo que se documenta la necesidad de BitLocker/LUKS en el equipo.

---

## 4. Política de soporte de plataformas

| Plataforma | Nivel de soporte | Detalles |
|---|---|---|
| **Windows 10 / 11 (`amd64`)** | **Soporte oficial (Primario)** | Instalador NSIS/MSI, pruebas en CI de Windows y validación manual en VM limpia (incluyendo comportamiento de Defender y SmartScreen). |
| **Linux (`amd64`)** | **Best-effort ("funciona, sin garantía")** | Build en CI para pruebas de desarrollo; no se compromete soporte oficial de empaquetado para todas las distros en el MVP. |
| **macOS / Móvil** | **Fuera de alcance** | No contemplados en el alcance inicial. |

---

## 5. Explícitamente fuera de alcance (MVP)

Para controlar el alcance, reducir riesgos legales y enfocar el valor técnico, lo siguiente **NO** se construye en esta etapa:
- Grabación de audio/video de sesiones ni transcripción automática (IA o local).
- Servidor web público, multi-tenant en la nube o hosting administrado.
- Teleconsulta / videollamadas integradas.
- Facturación CFDI / pasarelas de pago.
- Integración HL7/FHIR con instituciones públicas o trámite de certificación ante la DGIS.
- Envío automático de correos o mensajes de WhatsApp con datos clínicos.
- Multiusuario local con cuentas/roles en una misma bóveda (diferido hasta diseñar aislamiento criptográfico real; ver [ADR-0004](./docs/adr/0004-single-professional-vault-model.md)).
- Almacenamiento de adjuntos escaneados como BLOBs en SQLite (en el MVP solo metadatos de referencia; escaneos como archivos `.age` independientes en `v1.1+`; ver [ADR-0005](./docs/adr/0005-paper-consent-metadata-only-in-mvp.md)).

---

## 6. Decisiones de arquitectura (ADRs)

Las decisiones técnicas vigentes están registradas en [docs/adr/README.md](./docs/adr/README.md).

---

## 7. Licencia

- **GNU Affero General Public License v3.0 (AGPLv3)**.
- No se utiliza PolyForm Small Business ni licencias comerciales cerradas en esta etapa; la prioridad es transparencia, auditabilidad y portafolio técnico abierto.
