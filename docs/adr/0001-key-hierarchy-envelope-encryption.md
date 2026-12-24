# ADR-0001: Jerarquía de llaves con cifrado de sobre (*envelope encryption*) y dos *key slots*

- **Estado:** Aceptado (implementado y probado en CI Linux + Windows; validación en VM limpia pendiente)
- **Fecha:** 2026-12-23

## Contexto

**Edda** cifra su base de datos local SQLite en reposo mediante `ncruces/go-sqlite3/vfs/xts` (AES-XTS-256), protege el acceso con una contraseña maestra derivada mediante Argon2id (`golang.org/x/crypto/argon2`), cifra respaldos con `filippo.io/age` y genera una llave de recuperación impresa al crear la bóveda inicial.

Derivar directamente la llave XTS de SQLite a partir de la contraseña maestra impediría cambiar la contraseña sin re-cifrar toda la base de datos y dificultaría la recuperación limpia mediante la hoja impresa si el usuario olvida su contraseña.

## Decisión

Adoptar **cifrado de sobre (*envelope encryption*) con dos ranuras de llave (*key slots*) independientes**:

1. **DEK de SQLite (`vfs/xts`):**
   - Se genera una sola vez con entropía criptográfica pura (`crypto/rand`), verificando el tamaño exacto esperado por `vfs/xts` (64 bytes / 512 bits para AES-256-XTS).
   - Nunca se almacena en texto plano en disco.
2. ***Key Slot 1* — Contraseña maestra (`slot_password.bin`):**
   - Deriva una KEK mediante **Argon2id** con *salt* aleatorio.
   - Cifra de forma autenticada (AES-256-GCM o XChaCha20-Poly1305) **tanto la DEK como una copia obligatoria de la llave privada `age`** de la bóveda.
   - Almacena versión de formato, parámetros de Argon2id (acotados con límites mínimos de seguridad y límites máximos anti-DoS/OOM: 16–512 MiB, 1–16 iteraciones, 1–16 hilos), *salt* y AAD (datos asociados autenticados).
   - Toda actualización se realiza con escritura atómica (archivo temporal único por operación vía `os.CreateTemp` + `fsync` + `rename`).
   - Cambiar la contraseña maestra verifica que las llaves correspondan a `slot_recovery.age` y re-cifra `slot_password.bin` sin tocar `vault.db` ni invalidar la llave de recuperación impresa.
3. ***Key Slot 2* — Llave de recuperación impresa (`slot_recovery.age`) y respaldos `age`:**
   - Se genera un par de llaves X25519 de `age` por bóveda.
   - **Llave privada (`AGE-SECRET-KEY-1...`):** se entrega al usuario en formato imprimible para resguardo físico (permite recuperar la bóveda si olvida la contraseña) y se guarda cifrada dentro de `slot_password.bin` (permite descifrar respaldos con la contraseña si extravía la hoja impresa).
   - **Llave pública (`age1...`):** cifra una segunda copia de la DEK (`slot_recovery.age`) y cifra los respaldos automáticos en segundo plano sin requerir la contraseña nuevamente.
4. **Flujo obligatorio de restauración en máquina limpia:**
   - Ante pérdida o daño del equipo, el archivo `.sqlite.age` junto con la llave privada impresa bastan para: descifrar el respaldo en memoria → inicializar una bóveda nueva (**rotando solo la DEK AES-XTS y conservando la identidad `age` del respaldo**, para que la misma hoja impresa siga descifrando todos los respaldos futuros de la bóveda restaurada) con nueva contraseña maestra → importar el snapshot → verificar integridad.
   - Una eventual rotación de la llave `age` (por compromiso o extravío de la hoja impresa) se implementará como una acción explícita aparte que obliga a imprimir, confirmar y generar un nuevo respaldo inmediato.

## Consecuencias y límites de seguridad documentados

- **Integridad de páginas:** AES-XTS provee confidencialidad en reposo pero **no autentica integridad de páginas** frente a manipulación deliberada del archivo `vault.db`. La integridad se mitiga mediante triggers de inmutabilidad, bitácora *append-only* y el cifrado autenticado de `age` + hash SHA-256 en respaldos.
- **Borrado en memoria (*zeroize*):** El limpiado explícito de arreglos de bytes en Go se documenta honestamente como *best-effort*, ya que el *garbage collector* puede copiar o retener temporalmente bloques de memoria.
- **Dependencia de custodia:** Si el usuario pierde simultáneamente su contraseña maestra y su hoja de recuperación impresa, los datos son irrecuperables por diseño.
