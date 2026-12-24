# ADR-0003: Corte de alcance entre Hito 0 (`v0.1.0`) y MVP candidato a validación (`v1.0.0`)

- **Estado:** Aceptado (núcleo backend y ciclo de respaldo/restauración probados en CI en Linux y Windows; integración Wails v3, frontend e instalador en VM limpia pendientes)
- **Fecha:** 2026-12-23

## Contexto

El proyecto define un Hito 0 enfocado en probar de extremo a extremo la viabilidad técnica en Windows limpio y un conjunto de seis controles obligatorios de seguridad, integridad y operación definidos en [STACK.md](../../STACK.md). Intentar construir todos los controles clínicos y de cumplimiento antes de validar la cadena técnica base (Wails v3 + Go sin CGO + `vfs/xts` + `age` + instalador Windows) retrasaría la detección de riesgos reales de plataforma.

## Decisión

Dividir la entrega en un **Hito 0 (`v0.1.0`) como *walking skeleton* vertical mínimo** seguido de iteraciones ordenadas hasta el **MVP (`v1.0.0` — candidato a validación)**:

### Hito 0 (`v0.1.0`) — Solo validación técnica (NO apto para datos reales)
1. Creación de bóveda con *envelope encryption* y generación de llave de recuperación impresa (Control #4 de [STACK.md](../../STACK.md)).
2. Desbloqueo y apertura de SQLite cifrado con `vfs/xts`.
3. Flujo vertical mínimo (`Svelte 5 ↔ IPC Wails v3 ↔ Go ↔ SQLite`): crear y leer 1 expediente ficticio y **1 nota clínica únicamente en estado borrador (`draft`)** — sin cerrar ni firmar aún hasta que existan la inmutabilidad por triggers y las adendas.
4. Prueba automatizada obligatoria de ciclo completo: crear → respaldar cifrado con `age` → restaurar en ruta limpia → verificar integridad.
5. Compilación reproducible en CI (Linux y Windows) e instalador básico para Windows validado en una VM limpia.

### Hitos siguientes hacia `v1.0.0` (candidato a validación)
- **Control #1:** Cierre/firma de notas con inmutabilidad (app + triggers SQLite) y flujo de adendas vinculadas.
- **Control #2:** Bitácora de auditoría *append-only* protegida con triggers.
- **Control #3:** Bloqueo de primer arranque hasta completar prueba de respaldo + restauración (o aceptación explícita de riesgo con banner permanente).
- **Control #5:** Migraciones de esquema versionadas precedidas por respaldo verificado y *rollback* automático ante fallas.
- **Control #6:** Paquete de diagnóstico sanitizado sin PHI.
- **Portabilidad clínica:** Exportación a PDF estructurado y JSON portable, catálogo CIE-10 y bloqueo por inactividad.

## Consecuencias

- Permite probar tempranamente la integración real en Windows limpio y verificar el mecanismo de snapshot sin PHI en disco (ADR-0002) antes de expandir el dominio clínico.
- Refuerza la disciplina de veracidad: `v0.1.0` se etiquetará explícitamente como prototipo técnico no apto para expedientes reales, y `v1.0.0` permanecerá como candidato hasta superar pruebas en Windows limpio, auditoría de respaldo/restauración y revisión legal de plantillas.
