# Requisitos: respaldo y restauración

Estados: `propuesto`, `aprobado`, `retirado`. Estado actual: `REQ-BKP-001` está `aprobado`; los demás permanecen `propuesto`.

| ID | Estado | Requisito |
|---|---|---|
| REQ-BKP-001 | aprobado | La llave de recuperación impresa abre todo respaldo de esa bóveda, incluidos los creados después de una o varias restauraciones. |
| REQ-BKP-002 | propuesto | Restaurar un respaldo válido recupera todos los registros sin cambios. |
| REQ-BKP-003 | propuesto | Una restauración fallida no modifica ninguna bóveda existente ni deja archivos parciales en el destino. |
| REQ-BKP-004 | propuesto | Un respaldo alterado o truncado, o una llave incorrecta, se rechazan. |
| REQ-BKP-005 | propuesto | Ni el respaldo, ni su manifiesto, ni los temporales contienen datos de pacientes en claro. |
| REQ-BKP-006 | propuesto | Tras restaurar, la usuaria puede abrir la bóveda restaurada desde la interfaz, sin usar la terminal. |
