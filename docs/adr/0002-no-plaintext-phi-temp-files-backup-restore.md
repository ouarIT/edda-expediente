# ADR-0002: Respaldo y restauración sin archivos temporales con PHI en claro en disco

- **Estado:** Aceptado (implementado y probado en CI Linux + Windows; Online Backup API vía `serdes.Serialize` seleccionada; validación en VM limpia pendiente)
- **Fecha:** 2026-12-23

## Contexto

Los respaldos cifrados deben producirse de forma consistente sin detener la aplicación y restaurarse de manera verificable en otra máquina. Si un mecanismo de respaldo escribe un snapshot SQLite sin cifrar en una ruta temporal del sistema de archivos antes de cifrarlo con `age`, se expone PHI en claro en el disco (especialmente riesgoso en SSD con *wear leveling*).

## Decisión

**Edda no escribirá archivos temporales con PHI en texto plano en disco**, ni durante el respaldo ni durante la restauración:

1. **Alcance en MVP:** Cada respaldo consiste en un único archivo cifrado `.sqlite.age` (sin adjuntos externos) acompañado de su manifiesto `.meta.json` sin PHI.
2. **Mecanismo de snapshot (prototipo verificado en Linux):**
   - El prototipo automatizado (`TestADR0002OnlineBackupAndVacuumIntoVerification`) validó en Linux que tanto la *SQLite Online Backup API* (`serdes.Serialize` sobre `ncruces/go-sqlite3`) como `VACUUM INTO 'file:/...?vfs=memdb'` producen una imagen SQLite en claro con encabezado `SQLite format 3\0` y datos íntegros sin requerir llaves XTS.
   - Se seleccionó la ***SQLite Online Backup API* vía `serdes.Serialize`** como mecanismo de producción porque serializa directamente en un único buffer Go en memoria (sin copias intermedias ni interpolación de URI en SQL) y se vincula criptográficamente contra `slot_recovery.age` de la bóveda antes de cifrar.
   - El snapshot en memoria se envía por *stream* directo al cifrador `age` usando la llave pública (`age1...`) verificada de la bóveda.
3. **Escritura atómica y nomenclatura ([CONVENTIONS.md](../../CONVENTIONS.md)):**
   - El respaldo cifrado se escribe primero en un temporal único por operación (`os.CreateTemp` en el directorio destino, evitando colisiones concurrentes).
   - Se ejecuta `fsync` sobre el archivo temporal y sincronización *best-effort* del directorio destino, seguido de renombrado atómico al nombre final `edda-backup_<YYYYMMDDTHHMMSSZ>_<id8>_v<schema>.sqlite.age` (sufijo aleatorio de 8 caracteres hexadecimales para evitar colisiones dentro del mismo segundo).
   - Se escribe atómicamente el manifiesto `edda-backup_<YYYYMMDDTHHMMSSZ>_<id8>_v<schema>.meta.json` con nombre de archivo, SHA-256 del `.age`, versión de app, versión de esquema y marca de tiempo UTC (sin PHI). Si falla la escritura del manifiesto, se elimina el `.sqlite.age` recién escrito para no dejar respaldos huérfanos.
4. **Restauración sin PHI en disco y con staging seguro:**
   - Validación del manifiesto (`SHA-256` y compatibilidad de `schema_version`) como flujo normal por defecto y verificación de que el directorio destino esté vacío o no exista (nunca sobrescribe ni daña una bóveda existente). Si el archivo `.sqlite.age` fue renombrado pero su `SHA-256` coincide, se permite restaurar con advertencia informativa. Si se perdió el `.meta.json`, se permite restauración de emergencia solo bajo confirmación explícita (`AllowMissingManifest`), apoyándose en el cifrado autenticado de `age`, encabezado `SQLite format 3\0`, `PRAGMA integrity_check` y `schema_version`.
   - Descifrado en memoria → verificación de encabezado `SQLite format 3\0`, `PRAGMA integrity_check` y versión de esquema → copia a `vault.db` cifrado con `vfs/xts` (con **DEK nueva y conservando la identidad `age` original** para no invalidar la llave impresa en respaldos posteriores) dentro de un subdirectorio de *staging* → verificación de integridad, cierre limpio y `fsync` → escritura de *key slots* en *staging* → promoción atómica al destino con *rollback* completo ante cualquier fallo.

## Límites conocidos (Disciplina de veracidad)

- Esta decisión garantiza que **Edda** no genera temporales con PHI en texto plano en disco.
- No impide que el sistema operativo vuelque páginas de RAM a disco (`pagefile.sys`, `hiberfil.sys` o *swap*). Mitigar esos vectores en el equipo del profesional requiere cifrado de disco completo del SO (BitLocker en Windows / LUKS en Linux) y se documentará explícitamente en la guía de seguridad.
