# TESTING.md — Reglas de pruebas de Edda

Reglas estables para humanos y agentes. Aquí va **cómo** se prueba; **qué** debe cumplir el software vive en `docs/requirements/`.

## 1. Fuentes de verdad
En caso de conflicto, en este orden:
1. Requisitos en estado `aprobado` (`docs/requirements/`).
2. ADRs y reglas de seguridad de `AGENTS.md`.
3. El código. Nunca es fuente del resultado esperado.

Si dos fuentes se contradicen o falta un requisito, el agente se detiene y pregunta.

## 2. Flujo por cambio
| Paso | Responsable | Entrega | Puerta |
|---|---|---|---|
| 1. Requisito | Autor, con ayuda de un agente | `REQ-XXX-NNN` en `propuesto` | El autor lo aprueba |
| 2. Casos | Agente de pruebas | Tabla dado / cuando / entonces | El autor la aprueba |
| 3. Pruebas | Agente de pruebas, sesión nueva | Pruebas que fallan por la razón correcta | Fallo mostrado |
| 4. Código | Agente implementador | Código mínimo para pasar | No edita las pruebas |
| 5. Revisión | Agente revisor, sesión nueva | Huecos y tautologías | El autor decide |
| 6. CI | Automático | `go test -race`, `go vet`, `govulncheck` | En verde |

Para código ya existente, en el paso 3 el fallo se demuestra rompiendo temporalmente lo que la prueba protege.

## 3. Reglas para escribir pruebas
- Cada prueba nombra su requisito: `TestREQ_BKP_001_<comportamiento>`.
- El agente de pruebas lee requisitos y firmas públicas, no el cuerpo de las funciones.
- Se prueba comportamiento observable, no llamadas internas.
- Sin mocks de cripto, SQLite ni sistema de archivos cuando son lo que se prueba. Usar `t.TempDir()`.
- Cada caso de éxito tiene al menos un caso de rechazo, que además comprueba que nada quedó modificado.
- Prohibido calcular el resultado esperado con la misma función que se prueba.
- Prohibido `t.Skip`, reintentos o relajar un assert para pasar a verde.
- Solo datos ficticios (ver `AGENTS.md`).

## 4. Técnicas (según ISO/IEC/IEEE 29119-4)
- Entradas: particiones de equivalencia y valores límite.
- Estados de la bóveda: transición de estados, incluidas las prohibidas.
- Combinaciones de condiciones: tablas de decisión.
- Parsers de archivos: fuzzing.

## 5. Fuerza de las pruebas
- Mutation testing en `internal/crypto`, `backup`, `auth` y `db` antes de cada release.
- Cada mutante vivo se cubre con una prueba o se justifica por escrito.
- La cobertura es informativa; no es criterio de aceptación.

## 6. Niveles de evidencia
`Implementado`, `Probado (CI/Laboratorio)` y `Validado (entorno real)`, como define `AGENTS.md`. CI en verde no equivale a validado.

## 7. Cambios a este documento
- Ningún agente lo edita como parte de otra tarea.
- Cambia en un commit propio, sin código, con el motivo.
- Los requisitos no se borran ni se renumeran: se marcan `retirado` y se explica por qué.
