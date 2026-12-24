# Casos de prueba: REQ-BKP-001

## Identificación y estado

- **Requisito:** [REQ-BKP-001](../requirements/backup.md) — «La llave de recuperación impresa abre todo respaldo de esa bóveda, incluidos los creados después de una o varias restauraciones.»
- **Estado del requisito:** `aprobado` (aprobado por el autor; compuerta 1 de `TESTING.md` cumplida).
- **Estado de estos casos:** aprobados por el autor (compuerta 2 de `TESTING.md` cumplida).
- **Nivel de evidencia esperado al implementarse:** `Probado (CI/Laboratorio)` en Linux y Windows. No equivale a `Validado (entorno real)`.
- **Fuentes consultadas:** `TESTING.md`, `AGENTS.md`, `docs/requirements/backup.md`, `ADR-0001`, `ADR-0002` y firmas públicas de `internal/crypto`, `internal/backup`, `internal/auth` e `internal/app`.

## Alcance

Se prueba el **comportamiento observable** de la llave de recuperación impresa emitida al crear una bóveda (`AGE-SECRET-KEY-1...`, devuelta una sola vez por `InitVault` / `InitVaultResult.RecoveryKey`) al restaurar respaldos `.sqlite.age` de esa misma bóveda:

1. Respaldos creados antes de cualquier restauración.
2. Respaldos creados después de una restauración.
3. Respaldos creados después de varias restauraciones consecutivas.
4. Respaldos creados tras cambiar la contraseña maestra.
5. Rechazo con llave de otra bóveda, llave malformada o llave incorrecta tras restaurar, sin modificar el destino ni los archivos fuente.

Quedan fuera de estos casos (cubiertos por otros requisitos): recuperación íntegra de registros (`REQ-BKP-002`), rollback general ante fallos de restauración (`REQ-BKP-003`), alteración/truncamiento del respaldo (`REQ-BKP-004`), ausencia de PHI en claro (`REQ-BKP-005`) y apertura desde la interfaz (`REQ-BKP-006`). Las comprobaciones de «destino intacto» aquí solo verifican que un rechazo de llave no deje efectos secundarios.

### Nomenclatura del escenario

- `R`: cadena exacta de la llave de recuperación impresa obtenida al crear la bóveda original `V0`.
- `B_n`: respaldo cifrado (`.sqlite.age` + `.meta.json`) creado a partir de la bóveda `V_n`.
- `V_n`: bóveda restaurada en un directorio limpio mediante `R`.
- `T`: directorio destino limpio (inexistente o vacío) dentro de `t.TempDir()`.

## Tabla dado / cuando / entonces

| ID | Prueba (`TestREQ_BKP_001_...`) | Técnica (29119-4) | Dado | Cuando | Entonces |
|---|---|---|---|---|---|
| C-01 | `TestREQ_BKP_001_OriginalRecoveryKeyRestoresInitialBackup` | Partición válida / transición permitida | Bóveda `V0` inicializada con datos ficticios y llave impresa `R`; respaldo `B0` creado | Se restaura `B0` en `T` usando `R` y una contraseña maestra nueva válida | La restauración termina sin error; la bóveda restaurada se abre con la contraseña nueva y `R` sigue desbloqueándola como llave de recuperación |
| C-02 | `TestREQ_BKP_001_OriginalRecoveryKeyRestoresBackupAfterOneRestore` | Transición de estados | `V0` → respaldo `B0`; `B0` restaurado en `V1` con `R`; `B1` creado desde `V1` ya abierta | Se restaura `B1` en un directorio limpio usando la misma llave original `R` y otra contraseña nueva válida | La restauración de `B1` termina sin error; la bóveda resultante se abre con la contraseña nueva y con `R` |
| C-03 | `TestREQ_BKP_001_OriginalRecoveryKeyRestoresBackupChainAfterSeveralRestores` | Transición de estados / valor límite («varias») | Cadena de al menos tres ciclos: `V0` → `B0` → restaurar con `R` → `V1` → `B1` → restaurar con `R` → `V2` → `B2`, conservando siempre la misma `R` | Se restaura cada `B_i` con `R` en un directorio limpio distinto y se crea el siguiente respaldo desde la bóveda restaurada | Todos los ciclos de restauración terminan sin error; cada bóveda restaurada se abre con `R` y la cadena puede continuar |
| C-04 | `TestREQ_BKP_001_AllBackupsOfVaultOpenWithSameRecoveryKey` | Particiones de equivalencia / tabla de decisión | Varios respaldos `B0..Bn` (al menos tres) creados en momentos distintos de la misma bóveda y de sus restauraciones, conservando `R` | Se restaura cada `B_i` con `R` en un directorio limpio independiente | Cada restauración termina sin error; todas las bóvedas resultantes se abren con `R`; los archivos de respaldo y manifiestos fuente conservan su hash antes y después |
| C-05 | `TestREQ_BKP_001_EmptyVaultBackupOpensWithRecoveryKey` | Valor límite (cero registros) | Bóveda recién inicializada sin pacientes ni notas y llave `R`; respaldo `B_empty` | Se restaura `B_empty` con `R` en un directorio limpio | La restauración termina sin error y la bóveda restaurada se abre con `R` |
| C-06 | `TestREQ_BKP_001_RecoveryKeyStillOpensBackupsAfterPasswordChange` | Tabla de decisión / transición permitida | `V0` con llave `R`; se crea `B_antes`, se cambia la contraseña maestra y se crea `B_despues` | Se restauran `B_antes` y `B_despues` usando `R` en directorios limpios separados | Ambas restauraciones terminan sin error; las bóvedas resultantes se abren con `R` |
| C-07 | `TestREQ_BKP_001_RecoveryKeyFromAnotherVaultIsRejected` | Tabla de decisión (condición de identidad) / transición prohibida | Respaldo `BA` de la bóveda A con llave `RA`; bóveda B con llave `RB` distinta; destino `T` limpio | Se intenta restaurar `BA` usando `RB` | Se devuelve error; `T` no existe o permanece vacío sin archivos parciales ni de staging; `BA` y su manifiesto conservan su contenido |
| C-08 | `TestREQ_BKP_001_MalformedRecoveryKeyIsRejected` | Particiones inválidas / valores límite | Respaldo válido `B0`; destino `T` limpio por caso; llaves inválidas: vacía, solo espacios, prefijo `AGE-SECRET-KEY-1` truncado, suma de verificación alterada y cadena con formato de llave pública `age1...` | Se intenta restaurar `B0` con cada llave inválida como llave de recuperación | Cada intento devuelve error; `T` permanece ausente o vacío sin temporales ni staging; `B0` y su manifiesto no cambian |
| C-09 | `TestREQ_BKP_001_OtherVaultKeyIsRejectedAfterRestore` | Transición prohibida | `B0` restaurado en `V1` con `R`; respaldo `B1` creado desde `V1`; llave `R2` de otra bóveda | Se intenta restaurar `B0` y `B1` usando `R2` en destinos limpios | Ambos intentos devuelven error; los destinos quedan intactos; `V1` y los respaldos fuente no se modifican |
| C-10 | `TestREQ_BKP_001_FailedRestoreLeavesKeyAndDestinationUsable` | Transición de estados / reintento | Respaldo `B0` y llave `R`; destino `T` limpio | Primero se intenta restaurar `B0` en `T` con una llave inválida; tras fallar, se reintenta en el mismo `T` con `R` y contraseña nueva válida | El primer intento devuelve error y deja `T` intacto; el reintento con `R` termina sin error y la bóveda restaurada se abre con `R` |

## Tabla de decisión: aceptación de la llave de recuperación

| Llave presentada | Pertenece a la bóveda del respaldo | Respaldo creado tras restauración(es) | Resultado esperado | Casos |
|---|---|---|---|---|
| Válida | Sí | No | Acepta y restaura | C-01, C-05, C-06 |
| Válida | Sí | Sí (una o varias) | Acepta y restaura | C-02, C-03, C-04, C-06 |
| Válida | No (otra bóveda) | No o sí | Rechaza sin modificar destino ni fuente | C-07, C-09 |
| Malformada o inválida | No aplica | No aplica | Rechaza sin modificar destino ni fuente | C-08 |
| Válida | Sí | No aplica si el destino no está limpio | Fuera de este requisito (ver `REQ-BKP-003`) | — |

## Cobertura de caminos de rechazo

Cada grupo de éxito tiene al menos un rechazo que comprueba que no hubo modificación:

- **Respaldos originales y frontera vacía (C-01, C-05) y cambio de contraseña (C-06):** rechazo con llave de otra bóveda (C-07) y llave malformada (C-08).
- **Respaldos posteriores a una o varias restauraciones (C-02, C-03, C-04):** rechazo con llave de otra bóveda tras restaurar (C-09) y fallo previo seguido de reintento exitoso (C-10).

## Reglas de implementación de las pruebas (paso 3)

- Nombres de prueba con prefijo obligatorio `TestREQ_BKP_001_` según `TESTING.md`.
- Leer únicamente requisitos y firmas públicas; no acoplar asserts a funciones internas ni a detalles de formato no observables.
- Usar cifrado real (`age`, `Argon2id`, SQLite con `vfs/xts`), sistema de archivos real con `t.TempDir()`; sin mocks de cripto, SQLite ni sistema de archivos.
- Datos exclusivamente ficticios (`Paciente Prueba 01`, CURP sintética con formato válido pero inexistente); nunca PHI real.
- No calcular el resultado esperado con la misma función bajo prueba: `R` se conserva como dato opaco devuelto al crear la bóveda y se compara por igualdad exacta; las aserciones de rechazo verifican error y estado del sistema de archivos.
- Prohibido `t.Skip`, reintentos para ocultar fallos o relajar aserciones.
- Como el código ya existe, en el paso 3 el fallo debe demostrarse rompiendo temporalmente lo que la prueba protege (por ejemplo, que una restauración genere una identidad `age` nueva en lugar de conservar la original) y restaurando después el código; no se entrega ese cambio temporal.
- Las pruebas de esta tabla se implementaron en una sesión nueva del Agente de pruebas, tras la aprobación de `REQ-BKP-001` y de estos casos (compuertas 1 y 2 de `TESTING.md`). El estado del requisito solo lo cambia el autor.

## Puertas del autor

- [x] Aprobar `REQ-BKP-001` (`propuesto` → `aprobado`).
- [x] Aprobar esta tabla de casos (compuerta 2).
- [x] Autorizar el paso 3 en una sesión nueva del Agente de pruebas.
