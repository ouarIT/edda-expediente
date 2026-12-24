# Reglas para Agentes de IA y Colaboradores (`AGENTS.md`)

Este archivo define las reglas obligatorias que cualquier agente de IA o colaborador humano debe seguir al diseñar, programar, documentar o probar **Edda** (`edda-expediente`).

---

## 1. Disciplina de veracidad (Obligatoria)

Nunca mezcles ni presentes como equivalentes estos tres estados en código, commits, README o reportes:

1. **Diseñado / Implementado:** El código existe, pero aún no se ha ejecutado en el entorno objetivo.
2. **Probado (CI / Laboratorio):** Se ejecutó con pruebas automatizadas o en entorno de desarrollo con datos ficticios.
3. **Validado (Entorno real objetivo):** Se probó en una máquina Windows limpia (sin herramientas de desarrollo) pasando el flujo completo de usuario final.

Reglas estrictas:
- **Nunca** afirmes que el software "cumple 100% con la ley mexicana" ni que está "certificado ante la NOM-024 / DGIS". Usa lenguaje preciso: *"alineado técnicamente a los requisitos de..."* o *"pendiente de validación jurídica"*.
- **Nunca** afirmes que la reforma de salud digital de enero de 2026 hace obligatorio el expediente electrónico para consultorios privados.
- Si algo no ha sido probado en Windows, indícalo explícitamente como **pendiente de prueba en Windows**.

---

## 2. Reglas de seguridad y privacidad clínica (Innegociables)

### Datos de prueba
- **PROHIBIDO** usar datos reales de pacientes, psicólogos reales sin consentimiento, o ejemplos reales de consultas en pruebas, fixtures, capturas o repositorio.
- Todo dato de prueba debe ser claramente ficticio (ej. `Paciente Prueba 01`, CURP sintética con formato válido pero inexistente).

### Cero fuga de PHI (Protected Health Information)
- **PROHIBIDO** escribir nombres de pacientes, CURP, teléfonos, correos, diagnósticos o contenido de notas clínicas en:
  - `stdout` / `stderr`
  - Archivos de log técnicos
  - Mensajes de error devueltos a la interfaz o al paquete de diagnóstico
  - Nombres de archivo de respaldos o exportaciones temporales (usar IDs opacos o UUID/ULID, nunca nombres de pacientes en rutas temporales).

### Integridad clínica (NOM-004 numeral 5.11)
- Las notas de evolución marcadas como **cerradas/firmadas** son **inmutables**.
- **PROHIBIDO** implementar endpoints o funciones IPC que hagan `UPDATE` del contenido clínico o `DELETE` físico de una nota cerrada.
- Toda corrección posterior debe registrarse como una **adenda** ligada a la nota original con `created_at` en UTC, autor y motivo.

### Criptografía y llaves
- **PROHIBIDO** implementar algoritmos criptográficos propios o simplificaciones (nada de XOR, AES-ECB, MD5/SHA1 para contraseñas, ni llaves hardcodeadas).
- Usar exclusivamente:
  - `ncruces/go-sqlite3/vfs/xts` (AES-XTS-256) para SQLite en reposo.
  - `golang.org/x/crypto/argon2` (Argon2id) para derivación de llaves.
  - `filippo.io/age` para cifrado de respaldos.
- Nunca guardar la contraseña maestra ni la llave en texto plano en disco, variables de entorno persistentes o archivos de configuración.
- Antes de ejecutar migraciones de base de datos o cerrar para actualizar, **siempre** cerrar limpiamente los handles de SQLite (evitar bloqueos de archivo en Windows).

---

## 3. Reglas de arquitectura y alcance

1. Respeta estrictamente el stack definido en [STACK.md](./STACK.md). No agregues dependencias CGO ni bibliotecas pesadas sin justificación escrita.
2. Mantén el backend **pequeño y auditable**: el dueño del repositorio debe poder leer y entender cada línea de los paquetes `internal/crypto`, `internal/backup`, `internal/db` y `internal/audit`.
3. **No** agregues funcionalidades fuera de alcance (grabación de audio, transcripción, IA integrada, teleconsulta, CFDI, servidores remotos).
4. Toda funcionalidad que toque persistencia o respaldos debe incluir **prueba automatizada de ciclo completo** (crear → respaldar cifrado → restaurar en ruta limpia → verificar integridad).

---

## 4. Aislamiento laboral y propiedad intelectual

- **PROHIBIDO** utilizar equipos, servidores, cuentas, infraestructura, repositorios, plantillas internas o contactos del empleador del autor para desarrollar, compilar, probar o distribuir este proyecto.
- No incluir referencias, credenciales, dominios ni configuraciones de entornos laborales o de terceros en el código o historial Git.

---

## 5. Flujo de trabajo y entregables

- Sigue estrictamente las nomenclaturas de [CONVENTIONS.md](./CONVENTIONS.md).
- Cada cambio relevante debe reflejarse en [CHANGELOG.md](./CHANGELOG.md) bajo `[Unreleased]`.
- Antes de dar por terminada cualquier tarea de código:
  1. Ejecuta pruebas unitarias y de integración (`go test ./...`).
  2. Verifica análisis estático / vulnerabilidades cuando aplique (`go vet ./...`, `govulncheck ./...`).
  3. Reporta con honestidad qué se probó en Linux y qué queda pendiente de probar en Windows.

---

## 6. Flujo para funciones nuevas

- Si te piden implementar algo que toque datos, cifrado, respaldos o acceso y no hay un requisito `aprobado` en `docs/requirements/`, no escribas código: propón los requisitos y pide aprobación.
- Al terminar, recuerda al autor que las pruebas van en una sesión nueva y entrégale el prompt, con los IDs de los requisitos, siguiendo [TESTING.md](./TESTING.md).
- Nunca marques un requisito como `aprobado` por tu cuenta.
