# Checklist de validación manual en VM Windows limpia — Hito 0 (`v0.1.0`)

Este documento define el criterio obligatorio de cierre del **Hito 0 (`v0.1.0`)** según [AGENTS.md](../../AGENTS.md) y [ADR-0003](../adr/0003-milestone-0-walking-skeleton-vs-mvp.md).

> **Regla obligatoria:** Usa **únicamente datos ficticios** (por ejemplo `Profesional Prueba 01`, `Paciente Prueba 01`, CURP sintética). **Nunca** captures ni uses datos de pacientes reales durante esta validación.

## Entorno de prueba requerido

- Máquina virtual o equipo con **Windows 10 o Windows 11 (`amd64`) limpio**:
  - Sin Go, sin Bun/Node, sin Git, sin Visual Studio ni herramientas de desarrollo.
  - Cuenta de usuario **estándar** (sin privilegios de administrador).
  - Windows Defender y SmartScreen habilitados en su configuración por defecto.

## Pasos de validación

### 1. Descarga y verificación de integridad
- [ ] Descargar `edda-setup-windows-amd64.exe` y `SHA256SUMS.txt` desde el artifact de CI o del draft release.
- [ ] Verificar hash en PowerShell:
  ```powershell
  Get-FileHash -Algorithm SHA256 .\edda-setup-windows-amd64.exe
  Get-Content .\SHA256SUMS.txt
  ```
- [ ] Confirmar que ambos SHA-256 coinciden exactamente.
- [ ] *(Cuando sea release `v0.1.0`)* Verificar firma Minisign offline (`SHA256SUMS.txt.minisig`).

### 2. Comportamiento de Windows Defender y SmartScreen
- [ ] Ejecutar `edda-setup-windows-amd64.exe`.
- [ ] Registrar el comportamiento exacto de SmartScreen / Defender (por ser binario sin certificado Authenticode, se espera aviso de *"Windows protegió su PC"* → *Más información* → *Ejecutar de todas formas*).
- [ ] Confirmar que Defender **no** pone en cuarentena el instalador ni `edda.exe`.

### 3. Instalación sin permisos de administrador
- [ ] Confirmar que instala en `%LOCALAPPDATA%\Programs\Edda` **sin** pedir elevación UAC.
- [ ] Confirmar que no hubo aviso de WebView2 faltante (o registrar versión si lo pidió).
- [ ] Confirmar acceso directo en el menú Inicio (y opcional en Escritorio).

### 4. Primer arranque y bóveda cifrada
- [ ] Abrir **Edda** y confirmar que aparece el banner: *"Hito 0 ... NO apto para expedientes ni datos reales"*.
- [ ] Confirmar que **no** aparece el aviso de *"Modo vista previa"*.
- [ ] Crear contraseña maestra de prueba.
- [ ] Verificar la pantalla de **llave de recuperación** (`AGE-SECRET-KEY-1...`), probar **Copiar llave** y vista previa de **Imprimir llave**.
- [ ] Confirmar que no deja continuar sin marcar el checkbox de confirmación.

### 5. Flujo vertical clínico (borrador)
- [ ] Registrar `Profesional Prueba 01` / cédula `00000001`.
- [ ] Probar **Editar perfil** (cambiar nombre/cédula, guardar y verificar persistencia).
- [ ] Registrar `Paciente Prueba 01` con fecha de nacimiento usando solo números (verificar guiones automáticos) y confirmar folio `EXP-YYYY-0001`.
- [ ] Crear una nota clínica en estado **Borrador** y verificar fecha/hora con zona horaria.
- [ ] Cerrar completamente Edda y volver a abrirla; desbloquear con contraseña y verificar que los datos persisten en `%LOCALAPPDATA%\Edda\vault.db`.

### 6. Respaldo cifrado sin PHI en claro
- [ ] Ir a la pestaña **Respaldos** y usar **Elegir carpeta...** (confirmar que se abre el explorador nativo de Windows).
- [ ] Guardar respaldo en `Documentos\Respaldos Edda`.
- [ ] Confirmar que se crearon `edda-backup_*_v1.sqlite.age` y `edda-backup_*_v1.meta.json`, **sin** el nombre del paciente en el nombre de archivo.
- [ ] Confirmar que no quedaron archivos `.tmp` huérfanos en la carpeta de respaldo ni en `%LOCALAPPDATA%\Edda`.

### 7. Desinstalación segura (preservar bóveda)
- [ ] Desinstalar **Edda** desde *Configuración → Aplicaciones*.
- [ ] Confirmar que `%LOCALAPPDATA%\Programs\Edda` se eliminó.
- [ ] Confirmar que **`%LOCALAPPDATA%\Edda\vault.db` SIGUE INTACTO** (no borrado por el desinstalador).

### 8. Restauración en carpeta limpia
- [ ] Reinstalar **Edda**.
- [ ] En la pantalla de desbloqueo, ir a **Restaurar un respaldo**.
- [ ] Elegir el archivo `.sqlite.age` con **Seleccionar...** y confirmar detección automática del `.meta.json`.
- [ ] Restaurar en una carpeta vacía nueva usando la llave de recuperación impresa y una **nueva contraseña**.
- [ ] Confirmar restauración exitosa sin errores.
- [ ] Abrir la bóveda restaurada sin sobrescribir `%LOCALAPPDATA%\Edda` usando el flag `--vault-dir`:
  ```powershell
  & "$env:LOCALAPPDATA\Programs\Edda\edda.exe" --vault-dir "C:\ruta\carpeta-restaurada"
  ```
- [ ] Confirmar que `Paciente Prueba 01` y su nota borrador están intactos.

### 9. Prueba de cambio de contraseña y llave de recuperación
- [ ] Bloquear la bóveda y desbloquear usando la **llave de recuperación**.
- [ ] En **Editar perfil**, cambiar la contraseña.
- [ ] Bloquear y confirmar que la contraseña anterior falla y la nueva funciona.

## Registro de validación

| Campo | Valor |
|---|---|
| Versión probada | `pendiente` |
| Commit / SHA | `pendiente` |
| Edición y build de Windows | `pendiente` |
| Versión de WebView2 | `pendiente` |
| Resultado SmartScreen / Defender | `pendiente` |
| Fecha de prueba | `pendiente` |
| Resultado global | **Pendiente de ejecución en VM limpia** |
